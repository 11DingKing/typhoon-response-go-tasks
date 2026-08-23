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

func TestIdempotencyKeyCannotReplayAcrossReservationScopes(t *testing.T) {
	app, clk, session := privateApp(t)
	responseOne, err := app.CreateResponse(context.Background(), session, "Eastern response", "CN-44", clk.Now().Add(8*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	responseTwo, err := app.CreateResponse(context.Background(), session, "Western response", "CN-45", clk.Now().Add(9*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	shelterOne, err := app.CreateShelter(context.Background(), session, "Harbor school", "CN-44", 30)
	if err != nil {
		t.Fatal(err)
	}
	shelterTwo, err := app.CreateShelter(context.Background(), session, "County hall", "CN-45", 30)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.OpenShelter(context.Background(), session, shelterOne.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := app.OpenShelter(context.Background(), session, shelterTwo.ID); err != nil {
		t.Fatal(err)
	}
	first, err := app.ReserveShelter(context.Background(), session, shelterOne.ID, responseOne.ID, "group-east", 5, "same-key")
	if err != nil {
		t.Fatal(err)
	}
	second, err := app.ReserveShelter(context.Background(), session, shelterTwo.ID, responseTwo.ID, "group-west", 7, "same-key")
	if err != nil {
		t.Fatal(err)
	}
	if second.ID == first.ID || second.ResponseID != responseTwo.ID || second.ShelterID != shelterTwo.ID {
		t.Fatalf("cross-scope replay first=%#v second=%#v", first, second)
	}
}
