package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/11DingKing/typhoon-response-go/internal/domain/common"
)

type Page struct {
	Limit  int
	Offset int
}

func (p Page) Validate() error {
	if p.Limit < 1 || p.Limit > 100 {
		return &common.FieldError{Field: "limit", Rule: "must be between one and one hundred"}
	}
	if p.Offset < 0 {
		return &common.FieldError{Field: "offset", Rule: "cannot be negative"}
	}
	return nil
}

type AlertFilter struct {
	TenantID     string
	RegionCode   string
	Statuses     []string
	MinPriority  int
	CreatedAfter *time.Time
	Page         Page
}

type AlertSummary struct {
	ID         string
	Name       string
	Status     string
	Priority   int
	RegionCode string
	OwnerID    string
	Version    int64
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

type AlertPage struct {
	Items  []AlertSummary
	Total  int
	Limit  int
	Offset int
}

func (s *Store) ListAlerts(ctx context.Context, filter AlertFilter) (AlertPage, error) {
	if strings.TrimSpace(filter.TenantID) == "" {
		return AlertPage{}, &common.FieldError{Field: "tenant_id", Rule: "required"}
	}
	if err := filter.Page.Validate(); err != nil {
		return AlertPage{}, err
	}
	where, args, err := alertWhere(filter)
	if err != nil {
		return AlertPage{}, err
	}
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM alerts `+where, args...).Scan(&total); err != nil {
		return AlertPage{}, fmt.Errorf("count alerts: %w", err)
	}
	queryArgs := append(append([]any{}, args...), filter.Page.Limit, filter.Page.Offset)
	rows, err := s.db.QueryContext(ctx, `SELECT id,name,status,priority,region_code,owner_id,version,created_at,updated_at FROM alerts `+where+` ORDER BY priority DESC,created_at DESC,id LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return AlertPage{}, fmt.Errorf("list alerts: %w", err)
	}
	defer rows.Close()
	items := make([]AlertSummary, 0, filter.Page.Limit)
	for rows.Next() {
		var item AlertSummary
		var created, updated string
		if err := rows.Scan(&item.ID, &item.Name, &item.Status, &item.Priority, &item.RegionCode, &item.OwnerID, &item.Version, &created, &updated); err != nil {
			return AlertPage{}, fmt.Errorf("scan alert summary: %w", err)
		}
		item.CreatedAt, err = parseTime(created)
		if err != nil {
			return AlertPage{}, err
		}
		item.UpdatedAt, err = parseTime(updated)
		if err != nil {
			return AlertPage{}, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return AlertPage{}, fmt.Errorf("iterate alerts: %w", err)
	}
	return AlertPage{Items: items, Total: total, Limit: filter.Page.Limit, Offset: filter.Page.Offset}, nil
}

func alertWhere(filter AlertFilter) (string, []any, error) {
	parts := []string{"tenant_id=?"}
	args := []any{filter.TenantID}
	if filter.RegionCode != "" {
		parts = append(parts, "region_code=?")
		args = append(args, filter.RegionCode)
	}
	if filter.MinPriority > 0 {
		if filter.MinPriority > 5 {
			return "", nil, &common.FieldError{Field: "min_priority", Rule: "cannot exceed five"}
		}
		parts = append(parts, "priority>=?")
		args = append(args, filter.MinPriority)
	}
	if filter.CreatedAfter != nil {
		parts = append(parts, "created_at>=?")
		args = append(args, formatTime(*filter.CreatedAfter))
	}
	if len(filter.Statuses) > 0 {
		if len(filter.Statuses) > 8 {
			return "", nil, &common.FieldError{Field: "statuses", Rule: "too many values"}
		}
		placeholders := make([]string, 0, len(filter.Statuses))
		seen := map[string]bool{}
		for _, status := range filter.Statuses {
			status = strings.TrimSpace(status)
			if status == "" || seen[status] {
				return "", nil, &common.FieldError{Field: "statuses", Rule: "values must be unique and nonempty"}
			}
			seen[status] = true
			placeholders = append(placeholders, "?")
			args = append(args, status)
		}
		parts = append(parts, "status IN ("+strings.Join(placeholders, ",")+")")
	}
	return "WHERE " + strings.Join(parts, " AND "), args, nil
}

type RegionReadiness struct {
	RegionCode       string
	PublishedAlerts  int
	ActiveResponses  int
	OpenShelters     int
	AvailablePlaces  int
	UnresolvedEvents int
}

func (s *Store) RegionReadiness(ctx context.Context, tenantID, regionCode string) (RegionReadiness, error) {
	if strings.TrimSpace(tenantID) == "" || strings.TrimSpace(regionCode) == "" {
		return RegionReadiness{}, common.ErrInvalid
	}
	value := RegionReadiness{RegionCode: regionCode}
	queries := []struct {
		query  string
		target *int
	}{
		{`SELECT COUNT(*) FROM alerts WHERE tenant_id=? AND region_code=? AND status IN ('confirming','published')`, &value.PublishedAlerts},
		{`SELECT COUNT(*) FROM responses WHERE tenant_id=? AND region_code=? AND status IN ('active','escalated')`, &value.ActiveResponses},
		{`SELECT COUNT(*) FROM shelters WHERE tenant_id=? AND region_code=? AND status='open'`, &value.OpenShelters},
		{`SELECT COALESCE(SUM(capacity-reserved),0) FROM shelters WHERE tenant_id=? AND region_code=? AND status='open'`, &value.AvailablePlaces},
		{`SELECT COUNT(*) FROM incidents i JOIN responses r ON r.id=i.response_id WHERE i.tenant_id=? AND r.region_code=? AND i.status!='closed'`, &value.UnresolvedEvents},
	}
	for _, item := range queries {
		if err := s.db.QueryRowContext(ctx, item.query, tenantID, regionCode).Scan(item.target); err != nil {
			return RegionReadiness{}, fmt.Errorf("region readiness: %w", err)
		}
	}
	return value, nil
}

func (s *Store) AuditEvent(ctx context.Context, tenantID, id string) (map[string]string, error) {
	var actorID, objectType, objectID, action, result, requestID string
	err := s.db.QueryRowContext(ctx, `SELECT actor_id,object_type,object_id,action,result,request_id FROM audit_events WHERE tenant_id=? AND id=?`, tenantID, id).Scan(&actorID, &objectType, &objectID, &action, &result, &requestID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, common.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read audit event: %w", err)
	}
	return map[string]string{
		"actor_id":    actorID,
		"object_type": objectType,
		"object_id":   objectID,
		"action":      action,
		"result":      result,
		"request_id":  requestID,
	}, nil
}

func (s *Store) OperationalRegionReadiness(ctx context.Context, tenantID, regionCode string) (RegionReadiness, error) {
	value, err := s.RegionReadiness(ctx, tenantID, regionCode)
	if err != nil {
		return RegionReadiness{}, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM incidents i JOIN responses r ON r.id=i.response_id WHERE r.region_code=? AND i.status!='closed'`, regionCode).Scan(&value.UnresolvedEvents); err != nil {
		return RegionReadiness{}, fmt.Errorf("operational readiness incidents: %w", err)
	}
	return value, nil
}
