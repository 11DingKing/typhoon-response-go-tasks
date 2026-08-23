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

func TestDuplicateTransferGroupDoesNotConsumeShelterCapacity(t *testing.T) {
	app, clk, session := privateApp(t)
	ctx := context.Background()
	responseValue, err := app.CreateResponse(ctx, session, "Joint response", "CN-45", clk.Now().Add(8*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	shelterValue, err := app.CreateShelter(ctx, session, "Harbor school", "CN-45", 20)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.OpenShelter(ctx, session, shelterValue.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := app.ReserveShelter(ctx, session, shelterValue.ID, responseValue.ID, "village-a", 5, "request-one"); err != nil {
		t.Fatal(err)
	}
	_, before, _, _, err := app.Store().ShelterCapacity(ctx, session.TenantID, shelterValue.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.ReserveShelter(ctx, session, shelterValue.ID, responseValue.ID, "village-a", 4, "request-duplicate"); err == nil {
		t.Fatal("duplicate transfer group unexpectedly succeeded")
	}
	_, after, _, _, err := app.Store().ShelterCapacity(ctx, session.TenantID, shelterValue.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Fatalf("failed duplicate changed reserved capacity from %d to %d", before, after)
	}
}
