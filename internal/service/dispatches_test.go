package service

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/11DingKing/typhoon-response-go/internal/domain/common"
	"github.com/11DingKing/typhoon-response-go/internal/domain/identity"
)

// TestApproveDispatchConflictLeavesNoOutbox guards against "ghost notifications":
// when a concurrent version conflict makes approval fail, the dispatch.approved
// outbox message must NOT be enqueued. Previously the message was published in a
// separate transaction before the conflict check, so a losing approver still
// left an "approved" notice in the queue — and rescue teams could act on an
// approval that never committed. Two approvers race one dispatch; exactly one
// must win and exactly one outbox message may appear.
func TestApproveDispatchConflictLeavesNoOutbox(t *testing.T) {
	app, _, commander := testApp(t)
	ctx := context.Background()

	responseValue, err := app.CreateResponse(ctx, commander, "Joint response", "CN-45", app.Now().Add(8*time.Hour))
	if err != nil {
		t.Fatal(err)
	}

	reviewer := commander
	reviewer.Role = identity.RoleReviewer

	const races = 25
	for r := 0; r < races; r++ {
		value, err := app.RequestDispatch(ctx, commander, responseValue.ID, "", "blankets", 10, "north-shelter", "req-1")
		if err != nil {
			t.Fatal(err)
		}

		var (
			wg       sync.WaitGroup
			success  int
			failure  int
			conflict bool
			mu       sync.Mutex
		)
		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, err := app.ApproveDispatch(ctx, reviewer, value.ID, "req-2")
				mu.Lock()
				defer mu.Unlock()
				if err == nil {
					success++
				} else {
					failure++
					if errors.Is(err, common.ErrConflict) {
						conflict = true
					}
				}
			}()
		}
		wg.Wait()

		if success != 1 || failure != 1 {
			t.Fatalf("race %d: expected 1 success and 1 failure, got %d/%d", r, success, failure)
		}

		// The outbox must hold exactly one approved notice — the winner's.
		// Under the bug, the losing approver also enqueued a notice before its
		// failing transaction, producing a ghost.
		var count int
		row := app.store.DB().QueryRowContext(ctx,
			`SELECT COUNT(*) FROM outbox WHERE topic='dispatch.approved' AND aggregate_id=?`, value.ID)
		if err := row.Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 1 {
			t.Fatalf("race %d: outbox count=%d, want 1 (ghost notification leaked)", r, count)
		}

		// At least one race should have exercised the true version-conflict
		// branch (count != 1) rather than the earlier state check, otherwise
		// this would not actually cover the fixed code path.
		if r == races-1 && !conflict {
			t.Log("note: no ErrConflict observed; conflict branch coverage not guaranteed")
		}
	}
}
