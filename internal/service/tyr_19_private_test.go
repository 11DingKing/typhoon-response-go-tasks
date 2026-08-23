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

func TestDispatchApprovalRequiresAssignedIncidentAndPreservesRequestedState(t *testing.T) {
	app, clk, commander := privateApp(t)
	responseValue, err := app.CreateResponse(context.Background(), commander, "Joint response", "CN-45", clk.Now().Add(8*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	incident, err := app.ReportIncident(context.Background(), commander, responseValue.ID, "", "isolated village", 5, "incident")
	if err != nil {
		t.Fatal(err)
	}
	dispatch, err := app.RequestDispatch(context.Background(), commander, responseValue.ID, incident.ID, "boat", 2, "river bend", "dispatch")
	if err != nil {
		t.Fatal(err)
	}
	reviewer := commander
	reviewer.Role = identity.RoleReviewer
	if _, err := app.ApproveDispatch(context.Background(), reviewer, dispatch.ID, "approval"); !errors.Is(err, common.ErrState) {
		t.Fatalf("approval without assigned incident error = %v", err)
	}
	stored, err := app.Store().Dispatch(context.Background(), commander.TenantID, dispatch.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Status != "requested" || stored.Version != dispatch.Version {
		t.Fatalf("ineligible dispatch changed %#v", stored)
	}
}
