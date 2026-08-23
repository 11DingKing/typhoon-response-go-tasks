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

type fakeSender struct {
	calls int
	fail  bool
}

func (f *fakeSender) Send(ctx context.Context, topic, payload string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f.calls++
	if f.fail {
		return errors.New("gateway unavailable")
	}
	return nil
}

func TestOutboxDeliveryAndRetry(t *testing.T) {
	ctx := context.Background()
	store, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "worker.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Date(2026, 8, 22, 0, 0, 0, 0, time.UTC)
	if err := store.WithTx(ctx, func(tx *sqlite.Tx) error {
		return tx.Enqueue(ctx, sqlite.OutboxRecord{ID: "m1", TenantID: "tenant", Topic: "alert", AggregateID: "a1", Payload: `{"id":"a1"}`, AvailableAt: now, CreatedAt: now})
	}); err != nil {
		t.Fatal(err)
	}
	clk := clock.NewFake(now)
	sender := &fakeSender{fail: true}
	worker, err := NewOutbox(store, clk, sender, "w1", 10)
	if err != nil {
		t.Fatal(err)
	}
	if count, err := worker.RunOnce(ctx); count != 0 || err == nil {
		t.Fatalf("failed delivery: %d %v", count, err)
	}
	item, err := store.Outbox(ctx, "m1")
	if err != nil {
		t.Fatal(err)
	}
	if item.Status != "pending" || item.Attempts != 1 {
		t.Fatalf("retry state: %+v", item)
	}
	clk.Advance(2 * time.Second)
	sender.fail = false
	if count, err := worker.RunOnce(ctx); count != 1 || err != nil {
		t.Fatalf("delivery: %d %v", count, err)
	}
	item, err = store.Outbox(ctx, "m1")
	if err != nil {
		t.Fatal(err)
	}
	if item.Status != "delivered" {
		t.Fatalf("status: %s", item.Status)
	}
}

func TestOutboxHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	store, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "cancel.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	sender := &fakeSender{}
	worker, err := NewOutbox(store, clock.NewFake(time.Now()), sender, "w1", 10)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := worker.RunOnce(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
}
