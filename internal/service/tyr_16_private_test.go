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

func TestRegionReadinessNeverAggregatesAnotherTenantIncidents(t *testing.T) {
	app, clk, session := privateApp(t)
	foreign := identity.Session{ID: "foreign", UserID: "foreign-user", TenantID: "other-agency", Role: identity.RoleCommander, ExpiresAt: clk.Now().Add(time.Hour)}
	responseValue, err := app.CreateResponse(context.Background(), foreign, "Foreign response", "CN-45", clk.Now().Add(8*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.ReportIncident(context.Background(), foreign, responseValue.ID, "", "foreign blocked road", 4, "foreign-report"); err != nil {
		t.Fatal(err)
	}
	readiness, err := app.RegionReadiness(context.Background(), session, "CN-45")
	if err != nil {
		t.Fatal(err)
	}
	if readiness.UnresolvedEvents != 0 {
		t.Fatalf("agency readiness includes %d foreign unresolved incidents", readiness.UnresolvedEvents)
	}
}
