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

func TestLogoutAndSessionCleanupConvergeOnRevokedState(t *testing.T) {
	store, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "sessions.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	clk := clock.NewFake(time.Date(2026, 8, 22, 12, 0, 0, 0, time.UTC))
	app, err := New(store, clk, 12*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.RegisterUser(context.Background(), "agency", "duty@example.com", "Duty", "strong-password", identity.RoleCommander); err != nil {
		t.Fatal(err)
	}
	login, err := app.Login(context.Background(), "agency", "duty@example.com", "strong-password")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.DB().ExecContext(context.Background(), "UPDATE sessions SET last_seen_at=? WHERE id=?", clk.Now().Add(-4*time.Hour).Format(time.RFC3339Nano), login.Session.ID); err != nil {
		t.Fatal(err)
	}
	cleanupDone := make(chan error, 1)
	go func() {
		_, cleanupErr := app.CleanupSessions(context.Background(), clk.Now().Add(-time.Hour))
		cleanupDone <- cleanupErr
	}()
	if err := <-cleanupDone; err != nil {
		t.Fatal(err)
	}
	if err := app.Logout(context.Background(), login.Session); err != nil {
		t.Fatalf("logout after cleanup must be idempotent: %v", err)
	}
}
