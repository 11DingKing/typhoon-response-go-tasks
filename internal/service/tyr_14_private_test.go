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

func TestIncidentAssignmentRollsBackWhenAuditWriteFails(t *testing.T) {
	app, clk, session := privateApp(t)
	responseValue, err := app.CreateResponse(context.Background(), session, "Joint response", "CN-45", clk.Now().Add(8*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	incident, err := app.ReportIncident(context.Background(), session, responseValue.ID, "", "blocked road", 4, "report-request")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.Store().DB().ExecContext(context.Background(), "DROP TABLE audit_events"); err != nil {
		t.Fatal(err)
	}
	if _, err := app.AssignIncident(context.Background(), session, incident.ID, "crew-one", "assign-request"); err == nil {
		t.Fatal("assignment unexpectedly succeeded")
	}
	stored, err := app.Store().Incident(context.Background(), session.TenantID, incident.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Status != "reported" || stored.AssigneeID != "" || stored.Version != incident.Version {
		t.Fatalf("failed assignment persisted %#v", stored)
	}
}
