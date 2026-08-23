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

func TestOutboxCancellationReleasesLeaseWithoutRetrying(t *testing.T) {
	store, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "release.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Date(2026, 8, 22, 0, 0, 0, 0, time.UTC)
	if err := store.WithTx(context.Background(), func(tx *sqlite.Tx) error {
		return tx.Enqueue(context.Background(), sqlite.OutboxRecord{ID: "urgent", TenantID: "tenant", Topic: "alert", AggregateID: "a1", Payload: `{"id":"a1"}`, AvailableAt: now, CreatedAt: now})
	}); err != nil {
		t.Fatal(err)
	}
	clk := clock.NewFake(now)
	ctx, cancel := context.WithCancel(context.Background())
	sender := &cancellingSender{cancel: cancel}
	worker, err := NewOutbox(store, clk, sender, "w1", 10)
	if err != nil {
		t.Fatal(err)
	}
	// The sender cancels the delivery context once the message has been leased,
	// exercising the cancellation release path on a real leased row.
	if _, err := worker.RunOnce(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	item, err := store.Outbox(context.Background(), "urgent")
	if err != nil {
		t.Fatal(err)
	}
	if item.Status != "pending" {
		t.Fatalf("status should be pending for handoff, got %q", item.Status)
	}
	if item.LeaseOwner != "" {
		t.Fatalf("lease owner should be cleared, got %q", item.LeaseOwner)
	}
	if item.Attempts != 0 {
		t.Fatalf("cancellation must not consume a retry attempt, got %d", item.Attempts)
	}
	// Another worker must be able to pick it up immediately (no lease TTL wait).
	second, err := NewOutbox(store, clk, &fakeSender{}, "w2", 10)
	if err != nil {
		t.Fatal(err)
	}
	if count, err := second.RunOnce(context.Background()); count != 1 || err != nil {
		t.Fatalf("handoff: %d %v", count, err)
	}
	item, err = store.Outbox(context.Background(), "urgent")
	if err != nil {
		t.Fatal(err)
	}
	if item.Status != "delivered" || item.Attempts != 0 {
		t.Fatalf("delivered without retry: %+v", item)
	}
}

type cancellingSender struct {
	cancel context.CancelFunc
}

func (c *cancellingSender) Send(ctx context.Context, topic, payload string) error {
	// The message is now leased to this worker. Cancel the delivery context to
	// simulate a shutdown/interruption and surface the dangling-lease path.
	c.cancel()
	<-ctx.Done()
	return ctx.Err()
}
