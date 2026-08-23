package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/11DingKing/typhoon-response-go/internal/audit"
	"github.com/11DingKing/typhoon-response-go/internal/domain/common"
	"github.com/11DingKing/typhoon-response-go/internal/domain/identity"
	"github.com/11DingKing/typhoon-response-go/internal/domain/shelter"
	"github.com/11DingKing/typhoon-response-go/internal/storage/sqlite"
)

func (a *App) CreateShelter(ctx context.Context, session identity.Session, name, region string, capacity int) (shelter.Shelter, error) {
	if err := identity.Authorize(session, identity.RoleCommander, identity.RoleLiaison); err != nil {
		return shelter.Shelter{}, err
	}
	if capacity < 1 {
		return shelter.Shelter{}, &common.FieldError{Field: "capacity", Rule: "must be positive"}
	}
	id, err := newID("shl")
	if err != nil {
		return shelter.Shelter{}, err
	}
	value, err := shelter.New(id, session.TenantID, name, region, a.Now())
	if err != nil {
		return shelter.Shelter{}, err
	}
	value.Description = fmt.Sprintf("capacity:%d", capacity)
	if err := a.store.CreateShelter(ctx, value); err != nil {
		return shelter.Shelter{}, err
	}
	_, err = a.store.DB().ExecContext(ctx, `UPDATE shelters SET capacity=? WHERE id=?`, capacity, value.ID)
	return value, err
}

func (a *App) OpenShelter(ctx context.Context, session identity.Session, id string) (shelter.Shelter, error) {
	value, err := a.store.Shelter(ctx, session.TenantID, id)
	if err != nil {
		return shelter.Shelter{}, err
	}
	before := value.Version
	next, ok := shelter.Next(value.Status)
	if !ok {
		return shelter.Shelter{}, common.ErrState
	}
	if err := value.Transition(next, shelter.TransitionPolicy{}, a.Now()); err != nil {
		return shelter.Shelter{}, err
	}
	if err := a.store.UpdateShelter(ctx, value, before); err != nil {
		return shelter.Shelter{}, err
	}
	return value, nil
}

func (a *App) ReserveShelter(ctx context.Context, session identity.Session, shelterID, responseID, group string, people int, requestID string) (sqlite.ReservationRecord, error) {
	if err := identity.Authorize(session, identity.RoleCommander, identity.RoleLiaison); err != nil {
		return sqlite.ReservationRecord{}, err
	}
	if requestID != "" {
		cached, err := a.store.IdempotencyByKey(ctx, session.TenantID, requestID, a.Now())
		if err == nil {
			var replay sqlite.ReservationRecord
			if err := json.Unmarshal([]byte(cached.ResponseJSON), &replay); err != nil {
				return sqlite.ReservationRecord{}, err
			}
			return replay, nil
		}
		if !errors.Is(err, common.ErrNotFound) {
			return sqlite.ReservationRecord{}, err
		}
	}
	id, err := newID("rsv")
	if err != nil {
		return sqlite.ReservationRecord{}, err
	}
	now := a.Now()
	value := sqlite.ReservationRecord{ID: id, TenantID: session.TenantID, ShelterID: shelterID, ResponseID: responseID, GroupName: group, People: people, Status: "held", Version: 1, CreatedAt: now, UpdatedAt: now}
	encoded, err := json.Marshal(value)
	if err != nil {
		return sqlite.ReservationRecord{}, err
	}
	eventID, _ := newID("aud")
	event, err := audit.New(eventID, session.TenantID, session.UserID, "reservation", id, "hold", "accepted", requestID, map[string]string{"shelter_id": shelterID}, now)
	if err != nil {
		return sqlite.ReservationRecord{}, err
	}
	err = a.store.WithTx(ctx, func(tx *sqlite.Tx) error {
		if err := tx.ReserveCapacity(ctx, session.TenantID, shelterID, people); err != nil {
			return err
		}
		if err := tx.InsertReservation(ctx, value); err != nil {
			return err
		}
		if requestID != "" {
			if err := tx.SaveIdempotency(ctx, sqlite.IdempotencyRecord{TenantID: session.TenantID, ActorID: session.UserID, Method: "POST", Path: "/v1/reservations/" + responseID, Key: requestID, RequestHash: shelterID + ":" + group, ResponseJSON: string(encoded), ExpiresAt: now.Add(24 * time.Hour)}); err != nil {
				return err
			}
		}
		return tx.AppendAudit(ctx, event)
	})
	if err != nil {
		return sqlite.ReservationRecord{}, fmt.Errorf("reserve shelter: %w", err)
	}
	return value, nil
}

func (a *App) ReleaseReservation(ctx context.Context, session identity.Session, id string) error {
	value, err := a.store.Reservation(ctx, session.TenantID, id)
	if err != nil {
		return err
	}
	if value.Status == "released" || value.Status == "cancelled" {
		return common.ErrState
	}
	return a.store.WithTx(ctx, func(tx *sqlite.Tx) error {
		if err := tx.ReleaseCapacity(ctx, session.TenantID, value.ShelterID, value.People); err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, `UPDATE reservations SET status='released',version=version+1,updated_at=? WHERE id=? AND version=?`, time.Now().UTC().Format(time.RFC3339Nano), id, value.Version)
		if err != nil {
			return err
		}
		count, _ := result.RowsAffected()
		if count != 1 {
			return common.ErrConflict
		}
		return nil
	})
}
