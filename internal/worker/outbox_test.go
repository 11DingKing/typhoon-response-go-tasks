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

func TestOutboxBatchFailureStaysPendingForRetry(t *testing.T) {
	ctx := context.Background()
	store, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "batch.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Date(2026, 8, 22, 0, 0, 0, 0, time.UTC)
	for _, id := range []string{"m1", "m2"} {
		if err := store.WithTx(ctx, func(tx *sqlite.Tx) error {
			return tx.Enqueue(ctx, sqlite.OutboxRecord{ID: id, TenantID: "tenant", Topic: "alert", AggregateID: id, Payload: `{"id":"` + id + `"}`, AvailableAt: now, CreatedAt: now})
		}); err != nil {
			t.Fatal(err)
		}
	}
	clk := clock.NewFake(now)
	sender := &fakeSender{fail: true}
	worker, err := NewOutbox(store, clk, sender, "w1", 10)
	if err != nil {
		t.Fatal(err)
	}
	if count, err := worker.RunOnce(ctx); count != 0 || err == nil {
		t.Fatalf("failed batch: %d %v", count, err)
	}
	for _, id := range []string{"m1", "m2"} {
		item, err := store.Outbox(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if item.Status == "delivered" {
			t.Fatalf("%s prematurely acknowledged: %s", id, item.Status)
		}
		if item.Attempts != 1 {
			t.Fatalf("%s attempts: %d", id, item.Attempts)
		}
	}
	clk.Advance(2 * time.Second)
	sender.fail = false
	if count, err := worker.RunOnce(ctx); count != 2 || err != nil {
		t.Fatalf("redelivery: %d %v", count, err)
	}
	for _, id := range []string{"m1", "m2"} {
		item, err := store.Outbox(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if item.Status != "delivered" {
			t.Fatalf("%s status: %s", id, item.Status)
		}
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
