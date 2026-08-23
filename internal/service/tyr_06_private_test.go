package service

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/11DingKing/typhoon-response-go/internal/clock"
	"github.com/11DingKing/typhoon-response-go/internal/domain/alert"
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

func TestCancelledAlertSearchStopsBeforeRowsAndReturnsContextError(t *testing.T) {
	app, _, session := privateApp(t)
	value, err := alert.New("alert-one", session.TenantID, "Coastal warning", "CN-45", app.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Store().CreateAlert(context.Background(), value); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	page, err := app.SearchAlerts(ctx, session, sqlite.AlertFilter{Page: sqlite.Page{Limit: 10}})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context cancellation; page=%#v", err, page)
	}
}
