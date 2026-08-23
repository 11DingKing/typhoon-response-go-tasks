package service

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/11DingKing/typhoon-response-go/internal/clock"
	"github.com/11DingKing/typhoon-response-go/internal/domain/identity"
	"github.com/11DingKing/typhoon-response-go/internal/storage/sqlite"
)

func privateApp(t *testing.T) (*App, *clock.Fake, identity.Session) {
	t.Helper()
	ctx := context.Background()
	store, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "private.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	clk := clock.NewFake(time.Date(2026, 8, 22, 2, 0, 0, 0, time.UTC))
	app, err := New(store, clk, 12*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	user, err := app.RegisterUser(ctx, "agency", "commander@example.com", "Commander", "strong-password", identity.RoleCommander)
	if err != nil {
		t.Fatal(err)
	}
	return app, clk, identity.Session{ID: "direct", UserID: user.ID, TenantID: user.TenantID, Role: user.Role, ExpiresAt: clk.Now().Add(time.Hour)}
}

func TestDispatchConflictCannotPublishApprovalNotification(t *testing.T) {
	app, clk, commander := privateApp(t)
	ctx := context.Background()
	responseValue, err := app.CreateResponse(ctx, commander, "Joint response", "CN-45", clk.Now().Add(8*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	dispatchValue, err := app.RequestDispatch(ctx, commander, responseValue.ID, "", "water", 20, "Harbor school", "request-dispatch")
	if err != nil {
		t.Fatal(err)
	}
	reviewer := commander
	reviewer.Role = identity.RoleReviewer
	if _, err := app.Store().DB().ExecContext(ctx, `CREATE TRIGGER block_dispatch_approval BEFORE UPDATE ON dispatches BEGIN SELECT RAISE(ABORT, 'approval conflict'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := app.ApproveDispatch(ctx, reviewer, dispatchValue.ID, "request-approve"); err == nil {
		t.Fatal("approval unexpectedly succeeded")
	}
	var count int
	if err := app.Store().DB().QueryRowContext(ctx, "SELECT COUNT(*) FROM outbox WHERE aggregate_id=?", dispatchValue.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("failed approval published %d notification(s)", count)
	}
}
