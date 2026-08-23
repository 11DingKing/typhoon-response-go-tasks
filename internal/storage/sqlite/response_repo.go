package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/11DingKing/typhoon-response-go/internal/domain/common"
	"github.com/11DingKing/typhoon-response-go/internal/domain/response"
)

func (s *Store) CreateResponse(ctx context.Context, value response.Response) error {
	labels, err := json.Marshal(value.Labels)
	if err != nil {
		return fmt.Errorf("encode response labels: %w", err)
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO responses(id,tenant_id,name,status,version,priority,region_code,owner_id,description,labels_json,started_at,deadline_at,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, value.ID, value.TenantID, value.Name, value.Status, value.Version, value.Priority, value.RegionCode, value.OwnerID, value.Description, string(labels), nullableTime(value.StartedAt), nullableTime(value.DeadlineAt), formatTime(value.CreatedAt), formatTime(value.UpdatedAt))
	if err != nil {
		return fmt.Errorf("create response: %w", err)
	}
	return nil
}

func (s *Store) Response(ctx context.Context, tenantID, id string) (response.Response, error) {
	return scanResponse(s.db.QueryRowContext(ctx, `SELECT id,tenant_id,name,status,version,priority,region_code,owner_id,description,labels_json,started_at,deadline_at,created_at,updated_at FROM responses WHERE tenant_id=? AND id=?`, tenantID, id))
}

func (s *Store) UpdateResponse(ctx context.Context, value response.Response, expectedVersion int64) error {
	labels, err := json.Marshal(value.Labels)
	if err != nil {
		return fmt.Errorf("encode response labels: %w", err)
	}
	result, err := s.db.ExecContext(ctx, `UPDATE responses SET name=?,status=?,version=?,priority=?,region_code=?,owner_id=?,description=?,labels_json=?,started_at=?,deadline_at=?,updated_at=? WHERE tenant_id=? AND id=? AND version=?`, value.Name, value.Status, value.Version, value.Priority, value.RegionCode, value.OwnerID, value.Description, string(labels), nullableTime(value.StartedAt), nullableTime(value.DeadlineAt), formatTime(value.UpdatedAt), value.TenantID, value.ID, expectedVersion)
	if err != nil {
		return fmt.Errorf("update response: %w", err)
	}
	count, _ := result.RowsAffected()
	if count == 0 {
		return &common.VersionConflict{Entity: "response", ID: value.ID, Expected: expectedVersion}
	}
	return nil
}

func (t *Tx) UpdateResponse(ctx context.Context, value response.Response, expectedVersion int64) error {
	labels, err := json.Marshal(value.Labels)
	if err != nil {
		return err
	}
	result, err := t.tx.ExecContext(ctx, `UPDATE responses SET name=?,status=?,version=?,priority=?,region_code=?,owner_id=?,description=?,labels_json=?,started_at=?,deadline_at=?,updated_at=? WHERE tenant_id=? AND id=? AND version=?`, value.Name, value.Status, value.Version, value.Priority, value.RegionCode, value.OwnerID, value.Description, string(labels), nullableTime(value.StartedAt), nullableTime(value.DeadlineAt), formatTime(value.UpdatedAt), value.TenantID, value.ID, expectedVersion)
	if err != nil {
		return fmt.Errorf("update response in transaction: %w", err)
	}
	count, _ := result.RowsAffected()
	if count == 0 {
		return &common.VersionConflict{Entity: "response", ID: value.ID, Expected: expectedVersion}
	}
	return nil
}

func scanResponse(row *sql.Row) (response.Response, error) {
	var value response.Response
	var labels, created, updated string
	var started, deadline sql.NullString
	err := row.Scan(&value.ID, &value.TenantID, &value.Name, &value.Status, &value.Version, &value.Priority, &value.RegionCode, &value.OwnerID, &value.Description, &labels, &started, &deadline, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return response.Response{}, common.ErrNotFound
	}
	if err != nil {
		return response.Response{}, fmt.Errorf("scan response: %w", err)
	}
	if err := json.Unmarshal([]byte(labels), &value.Labels); err != nil {
		return response.Response{}, fmt.Errorf("decode response labels: %w", err)
	}
	if value.StartedAt, err = parseNullable(started); err != nil {
		return response.Response{}, err
	}
	if value.DeadlineAt, err = parseNullable(deadline); err != nil {
		return response.Response{}, err
	}
	if value.CreatedAt, err = parseTime(created); err != nil {
		return response.Response{}, err
	}
	if value.UpdatedAt, err = parseTime(updated); err != nil {
		return response.Response{}, err
	}
	return value, nil
}

func (s *Store) CommitResponseState(ctx context.Context, value response.Response, expectedVersion int64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.UpdateResponse(ctx, value, expectedVersion)
}
