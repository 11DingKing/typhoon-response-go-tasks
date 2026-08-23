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

func testApp(t *testing.T) (*App, *clock.Fake, identity.Session) {
	t.Helper()
	ctx := context.Background()
	store, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "service.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	clk := clock.NewFake(time.Date(2026, 8, 22, 0, 0, 0, 0, time.UTC))
	app, err := New(store, clk, 12*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	user, err := app.RegisterUser(ctx, "agency", "duty@example.com", "Duty", "strong-password", identity.RoleCommander)
	if err != nil {
		t.Fatal(err)
	}
	return app, clk, identity.Session{ID: "direct", UserID: user.ID, TenantID: user.TenantID, Role: user.Role, ExpiresAt: clk.Now().Add(time.Hour)}
}

func TestLoginLogoutAndExpiry(t *testing.T) {
	app, clk, _ := testApp(t)
	ctx := context.Background()
	result, err := app.Login(ctx, "agency", "duty@example.com", "strong-password")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.Authenticate(ctx, result.Token); err != nil {
		t.Fatal(err)
	}
	if err := app.Logout(ctx, result.Session); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Authenticate(ctx, result.Token); !errors.Is(err, common.ErrUnauthorized) {
		t.Fatalf("revocation: %v", err)
	}
	again, err := app.Login(ctx, "agency", "duty@example.com", "strong-password")
	if err != nil {
		t.Fatal(err)
	}
	clk.Advance(13 * time.Hour)
	if _, err := app.Authenticate(ctx, again.Token); !errors.Is(err, common.ErrExpired) {
		t.Fatalf("expiry: %v", err)
	}
}

func TestAlertResponseAndAuditFlows(t *testing.T) {
	app, clk, session := testApp(t)
	ctx := context.Background()
	alertValue, err := app.DraftAlert(ctx, session, "Typhoon alert", "CN-45", clk.Now().Add(6*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	published, err := app.PublishAlert(ctx, session, alertValue.ID, "req-1")
	if err != nil {
		t.Fatal(err)
	}
	if string(published.Status) != "confirming" {
		t.Fatalf("status: %s", published.Status)
	}
	count, err := app.store.AuditCount(ctx, session.TenantID, "alert", alertValue.ID)
	if err != nil || count != 1 {
		t.Fatalf("audit %d %v", count, err)
	}
	responseValue, err := app.CreateResponse(ctx, session, "Joint response", "CN-45", clk.Now().Add(8*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	advanced, err := app.AdvanceResponse(ctx, session, responseValue.ID, "req-2")
	if err != nil {
		t.Fatal(err)
	}
	if string(advanced.Status) != "active" {
		t.Fatalf("response: %s", advanced.Status)
	}
}

func TestShelterCapacityAndIncidentWorkflow(t *testing.T) {
	app, _, session := testApp(t)
	ctx := context.Background()
	shelterValue, err := app.CreateShelter(ctx, session, "Harbor school", "CN-45", 10)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.OpenShelter(ctx, session, shelterValue.ID); err != nil {
		t.Fatal(err)
	}
	responseValue, err := app.CreateResponse(ctx, session, "Response", "CN-45", app.Now().Add(8*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	reservation, err := app.ReserveShelter(ctx, session, shelterValue.ID, responseValue.ID, "village-a", 7, "req-3")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.ReserveShelter(ctx, session, shelterValue.ID, responseValue.ID, "village-b", 5, "req-4"); !errors.Is(err, common.ErrCapacity) {
		t.Fatalf("capacity: %v", err)
	}
	if err := app.ReleaseReservation(ctx, session, reservation.ID); err != nil {
		t.Fatal(err)
	}
	incident, err := app.ReportIncident(ctx, session, responseValue.ID, shelterValue.ID, "roof damage", 4, "req-5")
	if err != nil {
		t.Fatal(err)
	}
	assigned, err := app.AssignIncident(ctx, session, incident.ID, "crew-1", "req-6")
	if err != nil {
		t.Fatal(err)
	}
	if assigned.Status != "assigned" {
		t.Fatalf("incident: %s", assigned.Status)
	}
}

func TestDuplicateTransferGroupDoesNotConsumeCapacity(t *testing.T) {
	app, _, session := testApp(t)
	ctx := context.Background()
	shelterValue, err := app.CreateShelter(ctx, session, "Harbor school", "CN-45", 20)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.OpenShelter(ctx, session, shelterValue.ID); err != nil {
		t.Fatal(err)
	}
	responseValue, err := app.CreateResponse(ctx, session, "Response", "CN-45", app.Now().Add(8*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.ReserveShelter(ctx, session, shelterValue.ID, responseValue.ID, "village-a", 7, "req-1"); err != nil {
		t.Fatal(err)
	}
	// Re-applying for the same transfer group must fail. With ample capacity it
	// reaches the UNIQUE(response_id, group_name) constraint rather than the
	// capacity guard, which is the path that previously leaked reserved seats.
	if _, err := app.ReserveShelter(ctx, session, shelterValue.ID, responseValue.ID, "village-a", 7, "req-2"); err == nil {
		t.Fatal("duplicate group accepted")
	}
	capacity, reserved, _, _, err := app.store.ShelterCapacity(ctx, session.TenantID, shelterValue.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reserved != 7 {
		t.Fatalf("capacity leaked by duplicate reservation: reserved=%d/%d", reserved, capacity)
	}
	// A real distinct transfer group must still be able to claim the remaining seats.
	if _, err := app.ReserveShelter(ctx, session, shelterValue.ID, responseValue.ID, "village-b", 13, "req-3"); err != nil {
		t.Fatalf("subsequent reservation: %v", err)
	}
}
