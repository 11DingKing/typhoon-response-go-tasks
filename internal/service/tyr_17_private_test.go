package service

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/11DingKing/typhoon-response-go/internal/clock"
	"github.com/11DingKing/typhoon-response-go/internal/domain/common"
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

func TestShelterCannotCloseWhileTransferGroupsRemainActive(t *testing.T) {
	app, clk, session := privateApp(t)
	responseValue, err := app.CreateResponse(context.Background(), session, "Evacuation", "CN-45", clk.Now().Add(8*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	shelterValue, err := app.CreateShelter(context.Background(), session, "Harbor school", "CN-45", 20)
	if err != nil {
		t.Fatal(err)
	}
	opened, err := app.OpenShelter(context.Background(), session, shelterValue.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.ReserveShelter(context.Background(), session, opened.ID, responseValue.ID, "coastal-village", 8, "hold-one"); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Store().DB().ExecContext(context.Background(), "UPDATE shelters SET status='restricted' WHERE id=?", opened.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := app.CloseShelter(context.Background(), session, opened.ID); !errors.Is(err, common.ErrState) {
		t.Fatalf("close with active group error = %v", err)
	}
	_, reserved, status, _, err := app.Store().ShelterCapacity(context.Background(), session.TenantID, opened.ID)
	if err != nil {
		t.Fatal(err)
	}
	if status != "restricted" || reserved != 8 {
		t.Fatalf("shelter status=%s reserved=%d", status, reserved)
	}
}
