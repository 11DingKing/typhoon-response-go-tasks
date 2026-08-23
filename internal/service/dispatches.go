package service

import (
	"context"
	"fmt"

	"github.com/11DingKing/typhoon-response-go/internal/audit"
	"github.com/11DingKing/typhoon-response-go/internal/domain/common"
	"github.com/11DingKing/typhoon-response-go/internal/domain/identity"
	"github.com/11DingKing/typhoon-response-go/internal/storage/sqlite"
)

func (a *App) RequestDispatch(ctx context.Context, session identity.Session, responseID, incidentID, resourceType string, quantity int, destination, requestID string) (sqlite.DispatchRecord, error) {
	if quantity <= 0 {
		return sqlite.DispatchRecord{}, &common.FieldError{Field: "quantity", Rule: "must be positive"}
	}
	id, err := newID("dsp")
	if err != nil {
		return sqlite.DispatchRecord{}, err
	}
	now := a.Now()
	value := sqlite.DispatchRecord{ID: id, TenantID: session.TenantID, ResponseID: responseID, IncidentID: incidentID, ResourceType: resourceType, Quantity: quantity, Status: "requested", Destination: destination, Version: 1, CreatedAt: now, UpdatedAt: now}
	eventID, _ := newID("aud")
	event, err := audit.New(eventID, session.TenantID, session.UserID, "dispatch", id, "request", "accepted", requestID, map[string]string{"quantity": fmt.Sprint(quantity)}, now)
	if err != nil {
		return sqlite.DispatchRecord{}, err
	}
	err = a.store.WithTx(ctx, func(tx *sqlite.Tx) error {
		if err := tx.InsertDispatch(ctx, value); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, event)
	})
	if err != nil {
		return sqlite.DispatchRecord{}, err
	}
	return value, nil
}

func (a *App) ApproveDispatch(ctx context.Context, session identity.Session, id, requestID string) (sqlite.DispatchRecord, error) {
	if err := identity.Authorize(session, identity.RoleReviewer); err != nil {
		return sqlite.DispatchRecord{}, err
	}
	value, err := a.store.Dispatch(ctx, session.TenantID, id)
	if err != nil {
		return sqlite.DispatchRecord{}, err
	}
	if value.Status != "requested" {
		return sqlite.DispatchRecord{}, common.ErrState
	}
	incidentContext, err := a.store.DispatchIncidentContext(ctx, value.TenantID, value.ID)
	if err != nil {
		return sqlite.DispatchRecord{}, err
	}
	if incidentContext.ResponseID != value.ResponseID {
		return sqlite.DispatchRecord{}, common.ErrConflict
	}
	messageID, _ := newID("msg")
	eventID, _ := newID("aud")
	event, err := audit.New(eventID, value.TenantID, session.UserID, "dispatch", id, "approve", "accepted", requestID, map[string]string{"destination": value.Destination}, a.Now())
	if err != nil {
		return sqlite.DispatchRecord{}, err
	}
	err = a.store.WithTx(ctx, func(tx *sqlite.Tx) error {
		result, err := tx.ExecContext(ctx, `UPDATE dispatches SET status='approved',version=version+1,updated_at=? WHERE id=? AND tenant_id=? AND status='requested' AND version=?`, a.Now().Format("2006-01-02T15:04:05.999999999Z07:00"), id, value.TenantID, value.Version)
		if err != nil {
			return err
		}
		count, _ := result.RowsAffected()
		if count != 1 {
			return common.ErrConflict
		}
		if err := tx.AppendAudit(ctx, event); err != nil {
			return err
		}
		return tx.Enqueue(ctx, sqlite.OutboxRecord{ID: messageID, TenantID: value.TenantID, Topic: "dispatch.approved", AggregateID: id, Payload: fmt.Sprintf(`{"dispatch_id":%q}`, id), AvailableAt: a.Now(), CreatedAt: a.Now()})
	})
	if err != nil {
		return sqlite.DispatchRecord{}, fmt.Errorf("approve dispatch: %w", err)
	}
	value.Status, value.Version, value.UpdatedAt = "approved", value.Version+1, a.Now()
	return value, nil
}
