package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/11DingKing/typhoon-response-go/internal/domain/alert"
	"github.com/11DingKing/typhoon-response-go/internal/domain/common"
)

func (s *Store) CreateAlert(ctx context.Context, value alert.Alert) error {
	labels, err := json.Marshal(value.Labels)
	if err != nil {
		return fmt.Errorf("encode alert labels: %w", err)
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO alerts(id,tenant_id,name,status,version,priority,region_code,owner_id,description,labels_json,started_at,deadline_at,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, value.ID, value.TenantID, value.Name, value.Status, value.Version, value.Priority, value.RegionCode, value.OwnerID, value.Description, string(labels), nullableTime(value.StartedAt), nullableTime(value.DeadlineAt), formatTime(value.CreatedAt), formatTime(value.UpdatedAt))
	if err != nil {
		return fmt.Errorf("create alert: %w", err)
	}
	return nil
}

func (s *Store) Alert(ctx context.Context, tenantID, id string) (alert.Alert, error) {
	if cached, ok := s.alertCache.Load(id); ok {
		value := cached.(*alert.Alert)
		if value.TenantID == tenantID {
			return *value, nil
		}
	}
	value, err := scanAlert(s.db.QueryRowContext(ctx, `SELECT id,tenant_id,name,status,version,priority,region_code,owner_id,description,labels_json,started_at,deadline_at,created_at,updated_at FROM alerts WHERE tenant_id=? AND id=?`, tenantID, id))
	if err == nil {
		copy := value
		s.alertCache.Store(id, &copy)
	}
	return value, err
}

func (s *Store) RememberAlert(value *alert.Alert) {
	s.alertCache.Store(value.ID, value)
}

func (s *Store) UpdateAlert(ctx context.Context, value alert.Alert, expectedVersion int64) error {
	labels, err := json.Marshal(value.Labels)
	if err != nil {
		return fmt.Errorf("encode alert labels: %w", err)
	}
	result, err := s.db.ExecContext(ctx, `UPDATE alerts SET name=?,status=?,version=?,priority=?,region_code=?,owner_id=?,description=?,labels_json=?,started_at=?,deadline_at=?,updated_at=? WHERE tenant_id=? AND id=? AND version=?`, value.Name, value.Status, value.Version, value.Priority, value.RegionCode, value.OwnerID, value.Description, string(labels), nullableTime(value.StartedAt), nullableTime(value.DeadlineAt), formatTime(value.UpdatedAt), value.TenantID, value.ID, expectedVersion)
	if err != nil {
		return fmt.Errorf("update alert: %w", err)
	}
	count, _ := result.RowsAffected()
	if count == 0 {
		return &common.VersionConflict{Entity: "alert", ID: value.ID, Expected: expectedVersion}
	}
	return nil
}

func (t *Tx) UpdateAlert(ctx context.Context, value alert.Alert, expectedVersion int64) error {
	labels, err := json.Marshal(value.Labels)
	if err != nil {
		return err
	}
	result, err := t.tx.ExecContext(ctx, `UPDATE alerts SET name=?,status=?,version=?,priority=?,region_code=?,owner_id=?,description=?,labels_json=?,started_at=?,deadline_at=?,updated_at=? WHERE tenant_id=? AND id=? AND version=?`, value.Name, value.Status, value.Version, value.Priority, value.RegionCode, value.OwnerID, value.Description, string(labels), nullableTime(value.StartedAt), nullableTime(value.DeadlineAt), formatTime(value.UpdatedAt), value.TenantID, value.ID, expectedVersion)
	if err != nil {
		return fmt.Errorf("update alert in transaction: %w", err)
	}
	count, _ := result.RowsAffected()
	if count == 0 {
		return &common.VersionConflict{Entity: "alert", ID: value.ID, Expected: expectedVersion}
	}
	return nil
}

func scanAlert(row *sql.Row) (alert.Alert, error) {
	var value alert.Alert
	var labels, created, updated string
	var started, deadline sql.NullString
	err := row.Scan(&value.ID, &value.TenantID, &value.Name, &value.Status, &value.Version, &value.Priority, &value.RegionCode, &value.OwnerID, &value.Description, &labels, &started, &deadline, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return alert.Alert{}, common.ErrNotFound
	}
	if err != nil {
		return alert.Alert{}, fmt.Errorf("scan alert: %w", err)
	}
	if err := json.Unmarshal([]byte(labels), &value.Labels); err != nil {
		return alert.Alert{}, fmt.Errorf("decode alert labels: %w", err)
	}
	if value.StartedAt, err = parseNullable(started); err != nil {
		return alert.Alert{}, err
	}
	if value.DeadlineAt, err = parseNullable(deadline); err != nil {
		return alert.Alert{}, err
	}
	if value.CreatedAt, err = parseTime(created); err != nil {
		return alert.Alert{}, err
	}
	if value.UpdatedAt, err = parseTime(updated); err != nil {
		return alert.Alert{}, err
	}
	return value, nil
}
