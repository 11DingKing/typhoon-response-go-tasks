package worker

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/11DingKing/typhoon-response-go/internal/clock"
	"github.com/11DingKing/typhoon-response-go/internal/storage/sqlite"
)

type leaseCancellationSender struct{ started chan struct{} }

func (s *leaseCancellationSender) Send(ctx context.Context, _, _ string) error {
	close(s.started)
	<-ctx.Done()
	return ctx.Err()
}

func TestCancelledDeliveryReleasesLeaseWithoutConsumingRetryBudget(t *testing.T) {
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
	sender := &leaseCancellationSender{started: make(chan struct{})}
	worker, err := NewOutbox(store, clock.NewFake(now), sender, "worker-one", 10)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { _, runErr := worker.RunOnce(ctx); done <- runErr }()
	<-sender.started
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("worker error = %v", err)
	}
	item, err := store.Outbox(context.Background(), "message-one")
	if err != nil {
		t.Fatal(err)
	}
	if item.Status != "pending" || item.Attempts != 0 || item.LeaseOwner != "" {
		t.Fatalf("cancelled lease state = %#v", item)
	}
}
