package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/11DingKing/typhoon-response-go/internal/domain/common"
	"github.com/11DingKing/typhoon-response-go/internal/domain/shelter"
)

func (s *Store) CreateShelter(ctx context.Context, value shelter.Shelter) error {
	labels, err := json.Marshal(value.Labels)
	if err != nil {
		return fmt.Errorf("encode shelter labels: %w", err)
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO shelters(id,tenant_id,name,status,version,priority,region_code,owner_id,description,labels_json,started_at,deadline_at,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, value.ID, value.TenantID, value.Name, value.Status, value.Version, value.Priority, value.RegionCode, value.OwnerID, value.Description, string(labels), nullableTime(value.StartedAt), nullableTime(value.DeadlineAt), formatTime(value.CreatedAt), formatTime(value.UpdatedAt))
	if err != nil {
		return fmt.Errorf("create shelter: %w", err)
	}
	return nil
}

func (s *Store) Shelter(ctx context.Context, tenantID, id string) (shelter.Shelter, error) {
	return scanShelter(s.db.QueryRowContext(ctx, `SELECT id,tenant_id,name,status,version,priority,region_code,owner_id,description,labels_json,started_at,deadline_at,created_at,updated_at FROM shelters WHERE tenant_id=? AND id=?`, tenantID, id))
}

func (s *Store) UpdateShelter(ctx context.Context, value shelter.Shelter, expectedVersion int64) error {
	labels, err := json.Marshal(value.Labels)
	if err != nil {
		return fmt.Errorf("encode shelter labels: %w", err)
	}
	result, err := s.db.ExecContext(ctx, `UPDATE shelters SET name=?,status=?,version=?,priority=?,region_code=?,owner_id=?,description=?,labels_json=?,started_at=?,deadline_at=?,updated_at=? WHERE tenant_id=? AND id=? AND version=?`, value.Name, value.Status, value.Version, value.Priority, value.RegionCode, value.OwnerID, value.Description, string(labels), nullableTime(value.StartedAt), nullableTime(value.DeadlineAt), formatTime(value.UpdatedAt), value.TenantID, value.ID, expectedVersion)
	if err != nil {
		return fmt.Errorf("update shelter: %w", err)
	}
	count, _ := result.RowsAffected()
	if count == 0 {
		return &common.VersionConflict{Entity: "shelter", ID: value.ID, Expected: expectedVersion}
	}
	return nil
}

func (t *Tx) UpdateShelter(ctx context.Context, value shelter.Shelter, expectedVersion int64) error {
	labels, err := json.Marshal(value.Labels)
	if err != nil {
		return err
	}
	result, err := t.tx.ExecContext(ctx, `UPDATE shelters SET name=?,status=?,version=?,priority=?,region_code=?,owner_id=?,description=?,labels_json=?,started_at=?,deadline_at=?,updated_at=? WHERE tenant_id=? AND id=? AND version=?`, value.Name, value.Status, value.Version, value.Priority, value.RegionCode, value.OwnerID, value.Description, string(labels), nullableTime(value.StartedAt), nullableTime(value.DeadlineAt), formatTime(value.UpdatedAt), value.TenantID, value.ID, expectedVersion)
	if err != nil {
		return fmt.Errorf("update shelter in transaction: %w", err)
	}
	count, _ := result.RowsAffected()
	if count == 0 {
		return &common.VersionConflict{Entity: "shelter", ID: value.ID, Expected: expectedVersion}
	}
	return nil
}

func scanShelter(row *sql.Row) (shelter.Shelter, error) {
	var value shelter.Shelter
	var labels, created, updated string
	var started, deadline sql.NullString
	err := row.Scan(&value.ID, &value.TenantID, &value.Name, &value.Status, &value.Version, &value.Priority, &value.RegionCode, &value.OwnerID, &value.Description, &labels, &started, &deadline, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return shelter.Shelter{}, common.ErrNotFound
	}
	if err != nil {
		return shelter.Shelter{}, fmt.Errorf("scan shelter: %w", err)
	}
	if err := json.Unmarshal([]byte(labels), &value.Labels); err != nil {
		return shelter.Shelter{}, fmt.Errorf("decode shelter labels: %w", err)
	}
	if value.StartedAt, err = parseNullable(started); err != nil {
		return shelter.Shelter{}, err
	}
	if value.DeadlineAt, err = parseNullable(deadline); err != nil {
		return shelter.Shelter{}, err
	}
	if value.CreatedAt, err = parseTime(created); err != nil {
		return shelter.Shelter{}, err
	}
	if value.UpdatedAt, err = parseTime(updated); err != nil {
		return shelter.Shelter{}, err
	}
	return value, nil
}
