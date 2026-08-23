package worker

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/11DingKing/typhoon-response-go/internal/clock"
	"github.com/11DingKing/typhoon-response-go/internal/storage/sqlite"
)

type blockingSender struct {
	started chan struct{}
	release chan struct{}
}

func (s *blockingSender) Send(ctx context.Context, _, _ string) error {
	close(s.started)
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-s.release:
		return nil
	}
}

func TestOutboxRejectsSecondRunWhileFirstOwnsSender(t *testing.T) {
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
	sender := &blockingSender{started: make(chan struct{}), release: make(chan struct{})}
	worker, err := NewOutbox(store, clock.NewFake(now), sender, "worker-one", 10)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { _, runErr := worker.RunOnce(context.Background()); done <- runErr }()
	<-sender.started
	_, secondErr := worker.RunOnce(context.Background())
	if secondErr == nil || !strings.Contains(secondErr.Error(), "already running") {
		t.Fatalf("second run error = %v", secondErr)
	}
	close(sender.release)
	if err := <-done; err != nil {
		t.Fatalf("first run: %v", err)
	}
}
