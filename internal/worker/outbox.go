package worker

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/11DingKing/typhoon-response-go/internal/clock"
	"github.com/11DingKing/typhoon-response-go/internal/storage/sqlite"
)

type Sender interface {
	Send(context.Context, string, string) error
}

type Outbox struct {
	store              *sqlite.Store
	clock              clock.Clock
	sender             Sender
	owner              string
	batch, maxAttempts int
	leaseTTL           time.Duration
	mu                 sync.Mutex
	running            bool
}

func NewOutbox(store *sqlite.Store, clk clock.Clock, sender Sender, owner string, batch int) (*Outbox, error) {
	if store == nil || clk == nil || sender == nil || owner == "" || batch <= 0 {
		return nil, errors.New("invalid outbox worker configuration")
	}
	return &Outbox{store: store, clock: clk, sender: sender, owner: owner, batch: batch, maxAttempts: 5, leaseTTL: 30 * time.Second}, nil
}

func (w *Outbox) RunOnce(ctx context.Context) (int, error) {
	w.mu.Lock()
	if w.running {
		w.mu.Unlock()
		return 0, errors.New("outbox worker already running")
	}
	w.running = true
	w.mu.Unlock()
	defer func() { w.mu.Lock(); w.running = false; w.mu.Unlock() }()
	items, err := w.store.LeaseOutbox(ctx, w.owner, w.clock.Now(), w.leaseTTL, w.batch)
	if err != nil {
		return 0, err
	}
	processed := 0
	var joined error
	for _, item := range items {
		if err := ctx.Err(); err != nil {
			return processed, errors.Join(joined, err)
		}
		err := w.sender.Send(ctx, item.Topic, item.Payload)
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			// The delivery was cancelled, but we must still release the lease so another
			// worker can pick up the (often urgent) notification without waiting for the
			// full lease TTL to expire. The caller's ctx is already cancelled and would
			// abort the release write, so use a fresh bounded context. This path only
			// clears ownership; it must not consume a retry attempt.
			releaseCtx, releaseCancel := context.WithTimeout(context.Background(), 5*time.Second)
			releaseErr := w.store.ReleaseCancelledOutbox(releaseCtx, w.owner, item.ID, w.clock.Now())
			releaseCancel()
			if releaseErr != nil {
				joined = errors.Join(joined, releaseErr)
			}
			return processed, errors.Join(joined, err)
		}
		if err == nil {
			if completeErr := w.store.CompleteOutbox(ctx, w.owner, item.ID, w.clock.Now()); completeErr != nil {
				joined = errors.Join(joined, completeErr)
				continue
			}
			processed++
			continue
		}
		if failErr := w.store.FailOutbox(ctx, w.owner, item.ID, err.Error(), w.clock.Now(), w.maxAttempts); failErr != nil {
			joined = errors.Join(joined, failErr)
		} else {
			joined = errors.Join(joined, fmt.Errorf("deliver %s: %w", item.ID, err))
		}
	}
	return processed, joined
}

func (w *Outbox) Run(ctx context.Context, interval time.Duration) error {
	if interval <= 0 {
		return errors.New("worker interval must be positive")
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			_, _ = w.RunOnce(ctx)
		}
	}
}
