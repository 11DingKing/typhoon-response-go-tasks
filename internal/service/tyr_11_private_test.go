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

func TestFailedAlertPublishCannotPolluteRepositoryCache(t *testing.T) {
	app, clk, session := privateApp(t)
	value, err := app.DraftAlert(context.Background(), session, "Coastal warning", "CN-45", clk.Now().Add(6*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.Store().DB().ExecContext(context.Background(), "DROP TABLE audit_events"); err != nil {
		t.Fatal(err)
	}
	if _, err := app.PublishAlert(context.Background(), session, value.ID, "cache-failure"); err == nil {
		t.Fatal("publish unexpectedly succeeded")
	}
	loaded, err := app.Store().Alert(context.Background(), session.TenantID, value.ID)
	if err != nil {
		t.Fatal(err)
	}
	var persisted string
	if err := app.Store().DB().QueryRowContext(context.Background(), "SELECT status FROM alerts WHERE id=?", value.ID).Scan(&persisted); err != nil {
		t.Fatal(err)
	}
	if string(loaded.Status) != persisted {
		t.Fatalf("repository returned status %s while durable status is %s", loaded.Status, persisted)
	}
	if persisted != "draft" {
		t.Fatalf("transaction left durable status %s", persisted)
	}
}
