package service

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/11DingKing/typhoon-response-go/internal/clock"
	"github.com/11DingKing/typhoon-response-go/internal/domain/identity"
	"github.com/11DingKing/typhoon-response-go/internal/domain/response"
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

func TestResponseAdvanceFailureLeavesNoPartialEscalation(t *testing.T) {
	app, clk, session := privateApp(t)
	value, err := app.CreateResponse(context.Background(), session, "Coastal response", "CN-45", clk.Now().Add(6*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.Store().DB().ExecContext(context.Background(), "DROP TABLE outbox"); err != nil {
		t.Fatal(err)
	}
	if _, err := app.AdvanceResponse(context.Background(), session, value.ID, "request-advance"); err == nil {
		t.Fatal("advance unexpectedly succeeded")
	}
	stored, err := app.Store().Response(context.Background(), session.TenantID, value.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Status != response.StatusStandby {
		t.Fatalf("failed advance persisted status %s", stored.Status)
	}
	if stored.Version != value.Version {
		t.Fatalf("failed advance changed version from %d to %d", value.Version, stored.Version)
	}
}
