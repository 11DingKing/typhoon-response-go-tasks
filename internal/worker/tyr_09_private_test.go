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

type failingNotificationSender struct{}

func (*failingNotificationSender) Send(context.Context, string, string) error {
	return errors.New("gateway unavailable")
}

func TestFailedNotificationIsNeverAcknowledgedAsDelivered(t *testing.T) {
	store, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "worker.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Date(2026, 8, 22, 2, 0, 0, 0, time.UTC)
	if err := store.WithTx(context.Background(), func(tx *sqlite.Tx) error {
		for _, id := range []string{"message-one", "message-two"} {
			if err := tx.Enqueue(context.Background(), sqlite.OutboxRecord{ID: id, TenantID: "agency", Topic: "alert", AggregateID: "a1", Payload: `{"id":"a1"}`, AvailableAt: now, CreatedAt: now}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	worker, err := NewOutbox(store, clock.NewFake(now), &failingNotificationSender{}, "worker-one", 10)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := worker.RunOnce(context.Background()); err == nil {
		t.Fatal("failed gateway unexpectedly reported success")
	}
	for _, id := range []string{"message-one", "message-two"} {
		item, err := store.Outbox(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if item.Status == "delivered" {
			t.Fatalf("failed notification %s was acknowledged as delivered", id)
		}
		if item.Status != "pending" || item.Attempts != 1 {
			t.Fatalf("retry state for %s = %#v", id, item)
		}
	}
}
