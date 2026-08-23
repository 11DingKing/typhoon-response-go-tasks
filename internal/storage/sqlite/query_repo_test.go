package sqlite

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/11DingKing/typhoon-response-go/internal/audit"
	"github.com/11DingKing/typhoon-response-go/internal/domain/alert"
	"github.com/11DingKing/typhoon-response-go/internal/domain/common"
	"github.com/11DingKing/typhoon-response-go/internal/domain/response"
	"github.com/11DingKing/typhoon-response-go/internal/domain/shelter"
)

func createAlertFixture(t *testing.T, store *Store, tenant, id, region string, priority int, now time.Time) alert.Alert {
	t.Helper()
	value, err := alert.New(id, tenant, "Warning "+id, region, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := value.SetPriority(priority, now); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateAlert(context.Background(), value); err != nil {
		t.Fatal(err)
	}
	return value
}

func TestListAlertsFiltersPaginatesAndCountsTheSameSet(t *testing.T) {
	store := openTest(t)
	now := time.Date(2026, 8, 22, 0, 0, 0, 0, time.UTC)
	createAlertFixture(t, store, "agency-a", "a1", "CN-44", 1, now)
	createAlertFixture(t, store, "agency-a", "a2", "CN-45", 4, now.Add(time.Minute))
	createAlertFixture(t, store, "agency-a", "a3", "CN-45", 3, now.Add(2*time.Minute))
	createAlertFixture(t, store, "agency-a", "a4", "CN-45", 5, now.Add(3*time.Minute))
	createAlertFixture(t, store, "agency-b", "b1", "CN-45", 5, now.Add(4*time.Minute))

	page, err := store.ListAlerts(context.Background(), AlertFilter{
		TenantID:    "agency-a",
		RegionCode:  "CN-45",
		MinPriority: 3,
		Page:        Page{Limit: 2, Offset: 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 3 {
		t.Fatalf("total = %d, want 3", page.Total)
	}
	if len(page.Items) != 2 {
		t.Fatalf("items = %d, want 2", len(page.Items))
	}
	if page.Items[0].ID != "a4" || page.Items[1].ID != "a2" {
		t.Fatalf("priority order = %#v", page.Items)
	}

	second, err := store.ListAlerts(context.Background(), AlertFilter{
		TenantID:    "agency-a",
		RegionCode:  "CN-45",
		MinPriority: 3,
		Page:        Page{Limit: 2, Offset: 2},
	})
	if err != nil {
		t.Fatal(err)
	}
	if second.Total != page.Total {
		t.Fatalf("count drift: first=%d second=%d", page.Total, second.Total)
	}
	if len(second.Items) != 1 || second.Items[0].ID != "a3" {
		t.Fatalf("second page = %#v", second.Items)
	}
	for _, item := range append(page.Items, second.Items...) {
		if item.ID == "b1" {
			t.Fatal("cross-tenant alert leaked into result")
		}
	}
}

func TestListAlertsAppliesStatusAndTimeFilters(t *testing.T) {
	store := openTest(t)
	now := time.Date(2026, 8, 22, 1, 0, 0, 0, time.UTC)
	draft := createAlertFixture(t, store, "agency", "draft", "CN-46", 2, now)
	published := createAlertFixture(t, store, "agency", "published", "CN-46", 3, now.Add(time.Hour))
	publishedVersion := published.Version
	next, ok := alert.Next(published.Status)
	if !ok {
		t.Fatal("fixture status has no next transition")
	}
	if err := published.Transition(next, alert.TransitionPolicy{}, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := store.UpdateAlert(context.Background(), published, publishedVersion); err != nil {
		t.Fatal(err)
	}
	cutoff := now.Add(30 * time.Minute)
	page, err := store.ListAlerts(context.Background(), AlertFilter{
		TenantID:     "agency",
		Statuses:     []string{string(published.Status)},
		CreatedAfter: &cutoff,
		Page:         Page{Limit: 10},
	})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || len(page.Items) != 1 || page.Items[0].ID != published.ID {
		t.Fatalf("filtered page = %#v, draft=%s", page, draft.ID)
	}
}

func TestListAlertsRejectsInvalidFilters(t *testing.T) {
	store := openTest(t)
	cases := []AlertFilter{
		{TenantID: "", Page: Page{Limit: 10}},
		{TenantID: "agency", Page: Page{Limit: 0}},
		{TenantID: "agency", Page: Page{Limit: 101}},
		{TenantID: "agency", Page: Page{Limit: 10, Offset: -1}},
		{TenantID: "agency", MinPriority: 6, Page: Page{Limit: 10}},
		{TenantID: "agency", Statuses: []string{"draft", "draft"}, Page: Page{Limit: 10}},
		{TenantID: "agency", Statuses: []string{""}, Page: Page{Limit: 10}},
	}
	for index, filter := range cases {
		t.Run(fmt.Sprintf("case_%d", index), func(t *testing.T) {
			if _, err := store.ListAlerts(context.Background(), filter); !errors.Is(err, common.ErrInvalid) {
				t.Fatalf("error = %v, want invalid", err)
			}
		})
	}
}

func TestRegionReadinessCombinesRelatedPersistentState(t *testing.T) {
	store := openTest(t)
	ctx := context.Background()
	now := time.Date(2026, 8, 22, 2, 0, 0, 0, time.UTC)

	warning := createAlertFixture(t, store, "agency", "a1", "CN-45", 4, now)
	warningVersion := warning.Version
	nextAlert, _ := alert.Next(warning.Status)
	if err := warning.Transition(nextAlert, alert.TransitionPolicy{}, now); err != nil {
		t.Fatal(err)
	}
	if err := store.UpdateAlert(ctx, warning, warningVersion); err != nil {
		t.Fatal(err)
	}

	responseValue, err := response.New("r1", "agency", "Joint response", "CN-45", now)
	if err != nil {
		t.Fatal(err)
	}
	nextResponse, _ := response.Next(responseValue.Status)
	if err := responseValue.Transition(nextResponse, response.TransitionPolicy{}, now); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateResponse(ctx, responseValue); err != nil {
		t.Fatal(err)
	}

	shelterValue, err := shelter.New("s1", "agency", "Harbor school", "CN-45", now)
	if err != nil {
		t.Fatal(err)
	}
	nextShelter, _ := shelter.Next(shelterValue.Status)
	if err := shelterValue.Transition(nextShelter, shelter.TransitionPolicy{}, now); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateShelter(ctx, shelterValue); err != nil {
		t.Fatal(err)
	}
	if _, err := store.DB().ExecContext(ctx, `UPDATE shelters SET capacity=100,reserved=35 WHERE id='s1'`); err != nil {
		t.Fatal(err)
	}

	if err := store.WithTx(ctx, func(tx *Tx) error {
		return tx.InsertIncident(ctx, IncidentRecord{
			ID: "i1", TenantID: "agency", ResponseID: responseValue.ID,
			Title: "Blocked road", Severity: 4, Status: "reported", Version: 1,
			CreatedAt: now, UpdatedAt: now,
		})
	}); err != nil {
		t.Fatal(err)
	}

	readiness, err := store.RegionReadiness(ctx, "agency", "CN-45")
	if err != nil {
		t.Fatal(err)
	}
	if readiness.PublishedAlerts != 1 {
		t.Fatalf("published alerts = %d", readiness.PublishedAlerts)
	}
	if readiness.ActiveResponses != 1 {
		t.Fatalf("active responses = %d", readiness.ActiveResponses)
	}
	if readiness.OpenShelters != 1 || readiness.AvailablePlaces != 65 {
		t.Fatalf("shelter readiness = %#v", readiness)
	}
	if readiness.UnresolvedEvents != 1 {
		t.Fatalf("unresolved events = %d", readiness.UnresolvedEvents)
	}
}

func TestRegionReadinessIsTenantScoped(t *testing.T) {
	store := openTest(t)
	now := time.Now().UTC()
	createAlertFixture(t, store, "agency-a", "a1", "CN-45", 5, now)
	createAlertFixture(t, store, "agency-b", "b1", "CN-45", 5, now)
	value, err := store.RegionReadiness(context.Background(), "agency-c", "CN-45")
	if err != nil {
		t.Fatal(err)
	}
	if value.PublishedAlerts != 0 || value.ActiveResponses != 0 || value.OpenShelters != 0 || value.UnresolvedEvents != 0 {
		t.Fatalf("unexpected cross-tenant state: %#v", value)
	}
}

func TestAuditEventReturnsOnlyRequestedTenant(t *testing.T) {
	store := openTest(t)
	ctx := context.Background()
	now := time.Now().UTC()
	eventA, err := audit.New("audit-a", "agency-a", "actor", "alert", "a1", "publish", "accepted", "request-a", nil, now)
	if err != nil {
		t.Fatal(err)
	}
	eventB, err := audit.New("audit-b", "agency-b", "actor", "alert", "b1", "publish", "accepted", "request-b", nil, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.WithTx(ctx, func(tx *Tx) error {
		if err := tx.AppendAudit(ctx, eventA); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, eventB)
	}); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.AuditEvent(ctx, "agency-a", "audit-a")
	if err != nil {
		t.Fatal(err)
	}
	if loaded["request_id"] != "request-a" || loaded["object_id"] != "a1" {
		t.Fatalf("audit = %#v", loaded)
	}
	if _, err := store.AuditEvent(ctx, "agency-a", "audit-b"); !errors.Is(err, common.ErrNotFound) {
		t.Fatalf("cross-tenant audit = %v", err)
	}
}

func TestConcurrentCapacityReservationPreservesInvariant(t *testing.T) {
	store := openTest(t)
	ctx := context.Background()
	now := time.Now().UTC()
	value, err := shelter.New("s1", "agency", "Shelter", "CN-45", now)
	if err != nil {
		t.Fatal(err)
	}
	next, _ := shelter.Next(value.Status)
	if err := value.Transition(next, shelter.TransitionPolicy{}, now); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateShelter(ctx, value); err != nil {
		t.Fatal(err)
	}
	if _, err := store.DB().ExecContext(ctx, `UPDATE shelters SET capacity=10 WHERE id='s1'`); err != nil {
		t.Fatal(err)
	}

	start := make(chan struct{})
	results := make(chan error, 2)
	var ready sync.WaitGroup
	ready.Add(2)
	reserve := func(id string) {
		ready.Done()
		<-start
		err := store.WithTx(ctx, func(tx *Tx) error {
			if err := tx.ReserveCapacity(ctx, "agency", "s1", 7); err != nil {
				return err
			}
			return tx.InsertReservation(ctx, ReservationRecord{
				ID: id, TenantID: "agency", ShelterID: "s1", ResponseID: "missing-response",
				GroupName: id, People: 7, Status: "held", Version: 1,
				CreatedAt: now, UpdatedAt: now,
			})
		})
		results <- err
	}
	go reserve("r1")
	go reserve("r2")
	ready.Wait()
	close(start)

	var capacityErrors, persistenceErrors int
	for range 2 {
		err := <-results
		if errors.Is(err, common.ErrCapacity) {
			capacityErrors++
		} else if err != nil {
			persistenceErrors++
		}
	}
	if capacityErrors+persistenceErrors != 2 {
		t.Fatalf("expected both reservations to fail without response fixtures: capacity=%d persistence=%d", capacityErrors, persistenceErrors)
	}
	capacity, reserved, _, _, err := store.ShelterCapacity(ctx, "agency", "s1")
	if err != nil {
		t.Fatal(err)
	}
	if reserved != 0 || capacity != 10 {
		t.Fatalf("rollback leaked capacity: %d/%d", reserved, capacity)
	}
}

func TestIdempotencyIdentityIncludesMethodPathAndActor(t *testing.T) {
	store := openTest(t)
	ctx := context.Background()
	now := time.Now().UTC()
	first := IdempotencyRecord{
		TenantID: "agency", ActorID: "actor-a", Method: "POST", Path: "/v1/reservations",
		Key: "key-1", RequestHash: "hash-a", ResponseJSON: `{"reservation_id":"r1"}`,
		ExpiresAt: now.Add(time.Hour),
	}
	if err := store.WithTx(ctx, func(tx *Tx) error { return tx.SaveIdempotency(ctx, first) }); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.Idempotency(ctx, "agency", "actor-a", "POST", "/v1/reservations", "key-1", now)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.RequestHash != "hash-a" || loaded.ResponseJSON != first.ResponseJSON {
		t.Fatalf("loaded = %#v", loaded)
	}
	misses := [][5]string{
		{"agency", "actor-b", "POST", "/v1/reservations", "key-1"},
		{"agency", "actor-a", "DELETE", "/v1/reservations", "key-1"},
		{"agency", "actor-a", "POST", "/v1/incidents", "key-1"},
	}
	for _, key := range misses {
		if _, err := store.Idempotency(ctx, key[0], key[1], key[2], key[3], key[4], now); !errors.Is(err, common.ErrNotFound) {
			t.Fatalf("identity %#v returned %v", key, err)
		}
	}
	if _, err := store.Idempotency(ctx, "agency", "actor-a", "POST", "/v1/reservations", "key-1", now.Add(2*time.Hour)); !errors.Is(err, common.ErrExpired) {
		t.Fatalf("expiry = %v", err)
	}
}
