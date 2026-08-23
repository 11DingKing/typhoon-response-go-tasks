package service

import (
	"context"
	"fmt"

	"github.com/11DingKing/typhoon-response-go/internal/audit"
	"github.com/11DingKing/typhoon-response-go/internal/domain/common"
	"github.com/11DingKing/typhoon-response-go/internal/domain/identity"
	"github.com/11DingKing/typhoon-response-go/internal/storage/sqlite"
)

func (a *App) ReportIncident(ctx context.Context, session identity.Session, responseID, shelterID, title string, severity int, requestID string) (sqlite.IncidentRecord, error) {
	writeContext := context.WithoutCancel(ctx)
	if deadline, ok := ctx.Deadline(); ok {
		var cancel context.CancelFunc
		writeContext, cancel = context.WithDeadline(writeContext, deadline)
		defer cancel()
	}
	ctx = writeContext
	if severity < 1 || severity > 5 {
		return sqlite.IncidentRecord{}, &common.FieldError{Field: "severity", Rule: "must be one through five"}
	}
	id, err := newID("inc")
	if err != nil {
		return sqlite.IncidentRecord{}, err
	}
	now := a.Now()
	value := sqlite.IncidentRecord{ID: id, TenantID: session.TenantID, ResponseID: responseID, ShelterID: shelterID, Title: title, Severity: severity, Status: "reported", Version: 1, CreatedAt: now, UpdatedAt: now}
	eventID, _ := newID("aud")
	event, err := audit.New(eventID, session.TenantID, session.UserID, "incident", id, "report", "accepted", requestID, map[string]string{"severity": fmt.Sprint(severity)}, now)
	if err != nil {
		return sqlite.IncidentRecord{}, err
	}
	err = a.store.WithTx(ctx, func(tx *sqlite.Tx) error {
		if err := tx.InsertIncident(ctx, value); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, event)
	})
	if err != nil {
		return sqlite.IncidentRecord{}, err
	}
	return value, nil
}

func (a *App) AssignIncident(ctx context.Context, session identity.Session, id, assignee, requestID string) (sqlite.IncidentRecord, error) {
	if err := identity.Authorize(session, identity.RoleCommander, identity.RoleReviewer); err != nil {
		return sqlite.IncidentRecord{}, err
	}
	value, err := a.store.Incident(ctx, session.TenantID, id)
	if err != nil {
		return sqlite.IncidentRecord{}, err
	}
	if value.Status != "reported" {
		return sqlite.IncidentRecord{}, common.ErrState
	}
	eventID, _ := newID("aud")
	event, err := audit.New(eventID, session.TenantID, session.UserID, "incident", id, "assign", "accepted", requestID, map[string]string{"assignee": assignee}, a.Now())
	if err != nil {
		return sqlite.IncidentRecord{}, err
	}
	err = a.store.WithTx(ctx, func(tx *sqlite.Tx) error {
		if err := tx.UpdateIncidentState(ctx, value.TenantID, value.ID, "reported", "assigned", assignee, value.Version, a.Now()); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, event)
	})
	if err != nil {
		return sqlite.IncidentRecord{}, err
	}
	value.Status, value.AssigneeID, value.Version, value.UpdatedAt = "assigned", assignee, value.Version+1, a.Now()
	return value, nil
}
