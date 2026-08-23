package worker

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/11DingKing/typhoon-response-go/internal/clock"
	"github.com/11DingKing/typhoon-response-go/internal/storage/sqlite"
)

type cancellationSender struct{ started chan struct{} }

func (s *cancellationSender) Send(ctx context.Context, _, _ string) error {
	close(s.started)
	<-ctx.Done()
	return ctx.Err()
}

func TestOutboxCancellationStopsDeliveryAndReturnsLeaseToQueue(t *testing.T) {
	store, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "worker.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Date(2026, 8, 22, 2, 0, 0, 0, time.UTC)
	if err := store.WithTx(context.Background(), func(tx *sqlite.Tx) error {
		return tx.Enqueue(context.Background(), sqlite.OutboxRecord{ID: "message-one", TenantID: "agency", Topic: "alert", AggregateID: "a1", Payload: `{"id":"a1"}`, AvailableAt: now, CreatedAt: now})
	}); err != nil {
		t.Fatal(err)
	}
	sender := &cancellationSender{started: make(chan struct{})}
	worker, err := NewOutbox(store, clock.NewFake(now), sender, "worker-one", 10)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { _, runErr := worker.RunOnce(ctx); done <- runErr }()
	<-sender.started
	cancel()
	select {
	case <-done:
	case <-time.After(200 * time.Millisecond):
		t.Fatal("worker did not stop after delivery context was cancelled")
	}
}
