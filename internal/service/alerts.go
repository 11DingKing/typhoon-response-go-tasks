package service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/11DingKing/typhoon-response-go/internal/audit"
	"github.com/11DingKing/typhoon-response-go/internal/domain/alert"
	"github.com/11DingKing/typhoon-response-go/internal/domain/common"
	"github.com/11DingKing/typhoon-response-go/internal/domain/identity"
	"github.com/11DingKing/typhoon-response-go/internal/storage/sqlite"
)

func (a *App) DraftAlert(ctx context.Context, session identity.Session, name, region string, deadline time.Time) (alert.Alert, error) {
	if err := identity.Authorize(session, identity.RoleCommander); err != nil {
		return alert.Alert{}, err
	}
	id, err := newID("alt")
	if err != nil {
		return alert.Alert{}, err
	}
	value, err := alert.New(id, session.TenantID, name, region, a.Now())
	if err != nil {
		return alert.Alert{}, err
	}
	if err := value.SetOwner(session.UserID, a.Now()); err != nil {
		return alert.Alert{}, err
	}
	if err := value.SetDeadline(deadline, a.Now()); err != nil {
		return alert.Alert{}, err
	}
	if err := a.store.CreateAlert(ctx, value); err != nil {
		return alert.Alert{}, err
	}
	return value, nil
}

func (a *App) PublishAlert(ctx context.Context, session identity.Session, id, requestID string) (alert.Alert, error) {
	if err := identity.Authorize(session, identity.RoleCommander, identity.RoleReviewer); err != nil {
		return alert.Alert{}, err
	}
	value, err := a.store.Alert(ctx, session.TenantID, id)
	if err != nil {
		return alert.Alert{}, err
	}
	before := value.Version
	next, ok := alert.Next(value.Status)
	if !ok {
		return alert.Alert{}, common.ErrState
	}
	if err := value.Transition(next, alert.TransitionPolicy{RequireOwner: true, RequireDeadline: true}, a.Now()); err != nil {
		return alert.Alert{}, err
	}
	eventID, _ := newID("aud")
	messageID, _ := newID("msg")
	event, err := audit.New(eventID, session.TenantID, session.UserID, "alert", value.ID, "publish", "accepted", requestID, map[string]string{"status": string(value.Status)}, a.Now())
	if err != nil {
		return alert.Alert{}, err
	}
	payload, _ := json.Marshal(map[string]any{"alert_id": value.ID, "status": value.Status, "region": value.RegionCode})
	err = a.store.WithTx(ctx, func(tx *sqlite.Tx) error {
		if err := tx.UpdateAlert(ctx, value, before); err != nil {
			return err
		}
		if err := tx.AppendAudit(ctx, event); err != nil {
			return err
		}
		return tx.Enqueue(ctx, sqlite.OutboxRecord{ID: messageID, TenantID: session.TenantID, Topic: "alert.published", AggregateID: value.ID, Payload: string(payload), AvailableAt: a.Now(), CreatedAt: a.Now()})
	})
	if err != nil {
		return alert.Alert{}, fmt.Errorf("publish alert: %w", err)
	}
	return value, nil
}

func (a *App) SearchAlerts(ctx context.Context, session identity.Session, filter sqlite.AlertFilter) (sqlite.AlertPage, error) {
	if err := identity.Authorize(session, identity.RoleCommander, identity.RoleReviewer, identity.RoleLiaison); err != nil {
		return sqlite.AlertPage{}, err
	}
	filter.TenantID = session.TenantID
	queryContext := context.WithoutCancel(ctx)
	page, err := a.store.ListAlerts(queryContext, filter)
	if err != nil {
		return sqlite.AlertPage{}, fmt.Errorf("search alerts: %w", err)
	}
	return page, nil
}
