package sqlite

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/11DingKing/typhoon-response-go/internal/audit"
)

func (t *Tx) AppendAudit(ctx context.Context, event audit.Event) error {
	details, err := json.Marshal(event.Details)
	if err != nil {
		return fmt.Errorf("encode audit details: %w", err)
	}
	_, err = t.tx.ExecContext(ctx, `INSERT INTO audit_events(id,tenant_id,actor_id,object_type,object_id,action,result,request_id,details_json,created_at) VALUES(?,?,?,?,?,?,?,?,?,?)`, event.ID, event.TenantID, event.ActorID, event.ObjectType, event.ObjectID, event.Action, event.Result, event.RequestID, string(details), formatTime(event.CreatedAt))
	if err != nil {
		return fmt.Errorf("append audit: %w", err)
	}
	return nil
}

func (s *Store) AuditCount(ctx context.Context, tenantID, objectType, objectID string) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_events WHERE tenant_id=? AND object_type=? AND object_id=?`, tenantID, objectType, objectID).Scan(&count)
	return count, err
}

func (s *Store) AuditResults(ctx context.Context, tenantID, objectType, objectID string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT result FROM audit_events WHERE tenant_id=? AND object_type=? AND object_id=? ORDER BY created_at,id`, tenantID, objectType, objectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var values []string
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, rows.Err()
}
