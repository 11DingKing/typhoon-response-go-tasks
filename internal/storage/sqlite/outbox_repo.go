package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/11DingKing/typhoon-response-go/internal/domain/common"
)

type OutboxRecord struct {
	ID, TenantID, Topic, AggregateID, Payload, Status, LeaseOwner, LastError string
	Attempts                                                                 int
	AvailableAt, CreatedAt                                                   time.Time
	LeaseUntil, DeliveredAt                                                  *time.Time
}

func (t *Tx) Enqueue(ctx context.Context, value OutboxRecord) error {
	_, err := t.tx.ExecContext(ctx, `INSERT INTO outbox(id,tenant_id,topic,aggregate_id,payload_json,status,attempts,available_at,lease_owner,lease_until,last_error,created_at,delivered_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`, value.ID, value.TenantID, value.Topic, value.AggregateID, value.Payload, "pending", 0, formatTime(value.AvailableAt), nil, nil, "", formatTime(value.CreatedAt), nil)
	if err != nil {
		return fmt.Errorf("enqueue outbox: %w", err)
	}
	return nil
}

func (s *Store) LeaseOutbox(ctx context.Context, owner string, now time.Time, ttl time.Duration, limit int) ([]OutboxRecord, error) {
	if owner == "" || ttl <= 0 || limit <= 0 {
		return nil, common.ErrInvalid
	}
	var leased []OutboxRecord
	err := s.WithTx(ctx, func(tx *Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT id,tenant_id,topic,aggregate_id,payload_json,status,attempts,available_at,created_at FROM outbox WHERE (status='pending' OR (status='leased' AND lease_until<=?)) AND available_at<=? ORDER BY available_at,id LIMIT ?`, formatTime(now), formatTime(now), limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var item OutboxRecord
			var available, created string
			if err := rows.Scan(&item.ID, &item.TenantID, &item.Topic, &item.AggregateID, &item.Payload, &item.Status, &item.Attempts, &available, &created); err != nil {
				return err
			}
			item.AvailableAt, err = parseTime(available)
			if err != nil {
				return err
			}
			item.CreatedAt, err = parseTime(created)
			if err != nil {
				return err
			}
			leased = append(leased, item)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		until := now.Add(ttl)
		for index := range leased {
			result, err := tx.ExecContext(ctx, `UPDATE outbox SET status='leased',lease_owner=?,lease_until=? WHERE id=? AND (status='pending' OR lease_until<=?)`, owner, formatTime(until), leased[index].ID, formatTime(now))
			if err != nil {
				return err
			}
			count, _ := result.RowsAffected()
			if count != 1 {
				return common.ErrConflict
			}
			leased[index].Status, leased[index].LeaseOwner, leased[index].LeaseUntil = "leased", owner, &until
		}
		return nil
	})
	return leased, err
}

func (s *Store) CompleteOutbox(ctx context.Context, owner, id string, now time.Time) error {
	result, err := s.db.ExecContext(ctx, `UPDATE outbox SET status='delivered',delivered_at=?,lease_owner=NULL,lease_until=NULL WHERE id=? AND status='leased' AND lease_owner=?`, formatTime(now), id, owner)
	if err != nil {
		return fmt.Errorf("complete outbox: %w", err)
	}
	count, _ := result.RowsAffected()
	if count == 0 {
		return common.ErrConflict
	}
	return nil
}

func (s *Store) FailOutbox(ctx context.Context, owner, id, message string, now time.Time, maxAttempts int) error {
	var attempts int
	err := s.db.QueryRowContext(ctx, `SELECT attempts FROM outbox WHERE id=? AND status='leased' AND lease_owner=?`, id, owner).Scan(&attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return common.ErrConflict
	}
	if err != nil {
		return err
	}
	attempts++
	status := "pending"
	available := now.Add(time.Duration(attempts*attempts) * time.Second)
	if attempts >= maxAttempts {
		status = "dead"
	}
	_, err = s.db.ExecContext(ctx, `UPDATE outbox SET status=?,attempts=?,available_at=?,lease_owner=NULL,lease_until=NULL,last_error=? WHERE id=? AND lease_owner=?`, status, attempts, formatTime(available), message, id, owner)
	return err
}

func (s *Store) Outbox(ctx context.Context, id string) (OutboxRecord, error) {
	var item OutboxRecord
	var available, created string
	var lease, delivered sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT id,tenant_id,topic,aggregate_id,payload_json,status,attempts,available_at,COALESCE(lease_owner,''),lease_until,last_error,created_at,delivered_at FROM outbox WHERE id=?`, id).Scan(&item.ID, &item.TenantID, &item.Topic, &item.AggregateID, &item.Payload, &item.Status, &item.Attempts, &available, &item.LeaseOwner, &lease, &item.LastError, &created, &delivered)
	if errors.Is(err, sql.ErrNoRows) {
		return OutboxRecord{}, common.ErrNotFound
	}
	if err != nil {
		return OutboxRecord{}, err
	}
	item.AvailableAt, err = parseTime(available)
	if err != nil {
		return OutboxRecord{}, err
	}
	item.CreatedAt, err = parseTime(created)
	if err != nil {
		return OutboxRecord{}, err
	}
	item.LeaseUntil, err = parseNullable(lease)
	if err != nil {
		return OutboxRecord{}, err
	}
	item.DeliveredAt, err = parseNullable(delivered)
	return item, err
}

func (s *Store) ReleaseCancelledOutbox(ctx context.Context, owner, id string, now time.Time) error {
	result, err := s.db.ExecContext(ctx, `UPDATE outbox SET status='pending',available_at=?,lease_owner=NULL,lease_until=NULL,last_error='' WHERE id=? AND status='leased' AND lease_owner=?`, formatTime(now), id, owner)
	if err != nil {
		return fmt.Errorf("release cancelled outbox: %w", err)
	}
	count, _ := result.RowsAffected()
	if count != 1 {
		return common.ErrConflict
	}
	return nil
}
