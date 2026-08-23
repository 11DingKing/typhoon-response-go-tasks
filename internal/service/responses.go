package service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/11DingKing/typhoon-response-go/internal/audit"
	"github.com/11DingKing/typhoon-response-go/internal/domain/common"
	"github.com/11DingKing/typhoon-response-go/internal/domain/identity"
	"github.com/11DingKing/typhoon-response-go/internal/domain/response"
	"github.com/11DingKing/typhoon-response-go/internal/storage/sqlite"
)

func (a *App) CreateResponse(ctx context.Context, session identity.Session, name, region string, deadline time.Time) (response.Response, error) {
	if err := identity.Authorize(session, identity.RoleCommander); err != nil {
		return response.Response{}, err
	}
	id, err := newID("rsp")
	if err != nil {
		return response.Response{}, err
	}
	value, err := response.New(id, session.TenantID, name, region, a.Now())
	if err != nil {
		return response.Response{}, err
	}
	if err := value.SetOwner(session.UserID, a.Now()); err != nil {
		return response.Response{}, err
	}
	if err := value.SetPriority(2, a.Now()); err != nil {
		return response.Response{}, err
	}
	if err := value.SetDeadline(deadline, a.Now()); err != nil {
		return response.Response{}, err
	}
	if err := a.store.CreateResponse(ctx, value); err != nil {
		return response.Response{}, err
	}
	return value, nil
}

func (a *App) AdvanceResponse(ctx context.Context, session identity.Session, id, requestID string) (response.Response, error) {
	if err := identity.Authorize(session, identity.RoleCommander, identity.RoleReviewer); err != nil {
		return response.Response{}, err
	}
	value, err := a.store.Response(ctx, session.TenantID, id)
	if err != nil {
		return response.Response{}, err
	}
	before := value.Version
	next, ok := response.Next(value.Status)
	if !ok {
		return response.Response{}, fmt.Errorf("response terminal")
	}
	if err := value.Transition(next, response.TransitionPolicy{RequireOwner: true, RequireDeadline: true, MinimumPriority: 2}, a.Now()); err != nil {
		return response.Response{}, err
	}
	eventID, _ := newID("aud")
	messageID, _ := newID("msg")
	event, err := audit.New(eventID, session.TenantID, session.UserID, "response", value.ID, "advance", "accepted", requestID, map[string]string{"status": string(value.Status)}, a.Now())
	if err != nil {
		return response.Response{}, err
	}
	payload, _ := json.Marshal(map[string]any{"response_id": value.ID, "status": value.Status})
	err = a.store.WithTx(ctx, func(tx *sqlite.Tx) error {
		if err := tx.UpdateResponse(ctx, value, before); err != nil {
			return err
		}
		if err := tx.AppendAudit(ctx, event); err != nil {
			return err
		}
		return tx.Enqueue(ctx, sqlite.OutboxRecord{ID: messageID, TenantID: value.TenantID, Topic: "response.changed", AggregateID: value.ID, Payload: string(payload), AvailableAt: a.Now(), CreatedAt: a.Now()})
	})
	if err != nil {
		return response.Response{}, fmt.Errorf("advance response: %w", err)
	}
	return value, nil
}

func (a *App) CloseResponse(ctx context.Context, session identity.Session, id string) (response.Response, error) {
	if err := identity.Authorize(session, identity.RoleCommander, identity.RoleReviewer); err != nil {
		return response.Response{}, err
	}
	value, err := a.store.Response(ctx, session.TenantID, id)
	if err != nil {
		return response.Response{}, err
	}
	if value.Status != response.StatusEscalated {
		return response.Response{}, fmt.Errorf("response not ready to close: %w", common.ErrState)
	}
	if err := a.store.CloseResponseState(ctx, value.TenantID, value.ID, value.Version, a.Now()); err != nil {
		return response.Response{}, err
	}
	value.Status, value.Version, value.UpdatedAt = response.StatusClosed, value.Version+1, a.Now()
	return value, nil
}
