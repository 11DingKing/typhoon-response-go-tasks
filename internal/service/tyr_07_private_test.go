package service

import (
	"context"
	"errors"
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

func TestCancelledIncidentBatchCreatesNoEventsOrAudit(t *testing.T) {
	app, clk, session := privateApp(t)
	responseValue, err := app.CreateResponse(context.Background(), session, "Joint response", "CN-45", clk.Now().Add(6*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	results, err := app.ReportIncidentBatch(ctx, session, []BatchIncidentInput{{ResponseID: responseValue.ID, Title: "blocked road", Severity: 4, RequestID: "request-one"}})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, results=%#v", err, results)
	}
	var incidents, audits int
	if err := app.Store().DB().QueryRowContext(context.Background(), "SELECT COUNT(*) FROM incidents WHERE response_id=?", responseValue.ID).Scan(&incidents); err != nil {
		t.Fatal(err)
	}
	if err := app.Store().DB().QueryRowContext(context.Background(), "SELECT COUNT(*) FROM audit_events WHERE object_type='incident'").Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if incidents != 0 || audits != 0 {
		t.Fatalf("cancelled batch persisted incidents=%d audits=%d", incidents, audits)
	}
}
