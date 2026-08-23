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

func TestResponseCloseRequiresAllIncidentsAndDispatchesSettled(t *testing.T) {
	app, clk, session := privateApp(t)
	value, err := app.CreateResponse(context.Background(), session, "Joint response", "CN-45", clk.Now().Add(8*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	value, err = app.AdvanceResponse(context.Background(), session, value.ID, "activate")
	if err != nil {
		t.Fatal(err)
	}
	value, err = app.AdvanceResponse(context.Background(), session, value.ID, "escalate")
	if err != nil {
		t.Fatal(err)
	}
	incident, err := app.ReportIncident(context.Background(), session, value.ID, "", "bridge closure", 5, "incident")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.RequestDispatch(context.Background(), session, value.ID, incident.ID, "pump", 2, "west bank", "dispatch"); err != nil {
		t.Fatal(err)
	}
	if _, err := app.CloseResponse(context.Background(), session, value.ID); !errors.Is(err, common.ErrState) {
		t.Fatalf("close with unresolved work error = %v", err)
	}
	stored, err := app.Store().Response(context.Background(), session.TenantID, value.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Status != "escalated" {
		t.Fatalf("response closed with unresolved work: %s", stored.Status)
	}
}
