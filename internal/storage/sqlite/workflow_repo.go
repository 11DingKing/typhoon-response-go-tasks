package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/11DingKing/typhoon-response-go/internal/domain/common"
)

type ReservationRecord struct {
	ID, TenantID, ShelterID, ResponseID, GroupName, Status string
	People                                                 int
	Version                                                int64
	CreatedAt, UpdatedAt                                   time.Time
}
type IncidentRecord struct {
	ID, TenantID, ResponseID, ShelterID, Title, Status, AssigneeID string
	Severity                                                       int
	Version                                                        int64
	CreatedAt, UpdatedAt                                           time.Time
}
type DispatchRecord struct {
	ID, TenantID, ResponseID, IncidentID, ResourceType, Status, Destination string
	Quantity                                                                int
	Version                                                                 int64
	CreatedAt, UpdatedAt                                                    time.Time
}

func (t *Tx) ReserveCapacity(ctx context.Context, tenantID, shelterID string, people int) error {
	if people <= 0 {
		return &common.FieldError{Field: "people", Rule: "must be positive"}
	}
	result, err := t.tx.ExecContext(ctx, `UPDATE shelters SET reserved=reserved+?, version=version+1, updated_at=? WHERE tenant_id=? AND id=? AND status='open' AND reserved+?<=capacity`, people, formatTime(time.Now()), tenantID, shelterID, people)
	if err != nil {
		return fmt.Errorf("reserve capacity: %w", err)
	}
	count, _ := result.RowsAffected()
	if count == 0 {
		return common.ErrCapacity
	}
	return nil
}

func (t *Tx) ReleaseCapacity(ctx context.Context, tenantID, shelterID string, people int) error {
	result, err := t.tx.ExecContext(ctx, `UPDATE shelters SET reserved=reserved-?, version=version+1, updated_at=? WHERE tenant_id=? AND id=? AND reserved>=?`, people, formatTime(time.Now()), tenantID, shelterID, people)
	if err != nil {
		return fmt.Errorf("release capacity: %w", err)
	}
	count, _ := result.RowsAffected()
	if count == 0 {
		return common.ErrConflict
	}
	return nil
}

func (t *Tx) InsertReservation(ctx context.Context, value ReservationRecord) error {
	_, err := t.tx.ExecContext(ctx, `INSERT INTO reservations(id,tenant_id,shelter_id,response_id,group_name,people,status,version,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?)`, value.ID, value.TenantID, value.ShelterID, value.ResponseID, value.GroupName, value.People, value.Status, value.Version, formatTime(value.CreatedAt), formatTime(value.UpdatedAt))
	if err != nil {
		return fmt.Errorf("insert reservation: %w", err)
	}
	return nil
}

func (s *Store) Reservation(ctx context.Context, tenantID, id string) (ReservationRecord, error) {
	var value ReservationRecord
	var created, updated string
	err := s.db.QueryRowContext(ctx, `SELECT id,tenant_id,shelter_id,response_id,group_name,people,status,version,created_at,updated_at FROM reservations WHERE tenant_id=? AND id=?`, tenantID, id).Scan(&value.ID, &value.TenantID, &value.ShelterID, &value.ResponseID, &value.GroupName, &value.People, &value.Status, &value.Version, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return ReservationRecord{}, common.ErrNotFound
	}
	if err != nil {
		return ReservationRecord{}, fmt.Errorf("reservation: %w", err)
	}
	value.CreatedAt, err = parseTime(created)
	if err != nil {
		return ReservationRecord{}, err
	}
	value.UpdatedAt, err = parseTime(updated)
	return value, err
}

func (s *Store) ShelterCapacity(ctx context.Context, tenantID, id string) (capacity, reserved int, status string, version int64, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT capacity,reserved,status,version FROM shelters WHERE tenant_id=? AND id=?`, tenantID, id).Scan(&capacity, &reserved, &status, &version)
	if errors.Is(err, sql.ErrNoRows) {
		err = common.ErrNotFound
	}
	return
}

func (t *Tx) InsertIncident(ctx context.Context, value IncidentRecord) error {
	_, err := t.tx.ExecContext(ctx, `INSERT INTO incidents(id,tenant_id,response_id,shelter_id,title,severity,status,assignee_id,version,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?)`, value.ID, value.TenantID, value.ResponseID, nullString(value.ShelterID), value.Title, value.Severity, value.Status, nullString(value.AssigneeID), value.Version, formatTime(value.CreatedAt), formatTime(value.UpdatedAt))
	if err != nil {
		return fmt.Errorf("insert incident: %w", err)
	}
	return nil
}

func (s *Store) Incident(ctx context.Context, tenantID, id string) (IncidentRecord, error) {
	var value IncidentRecord
	var shelter, assignee sql.NullString
	var created, updated string
	err := s.db.QueryRowContext(ctx, `SELECT id,tenant_id,response_id,shelter_id,title,severity,status,assignee_id,version,created_at,updated_at FROM incidents WHERE tenant_id=? AND id=?`, tenantID, id).Scan(&value.ID, &value.TenantID, &value.ResponseID, &shelter, &value.Title, &value.Severity, &value.Status, &assignee, &value.Version, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return IncidentRecord{}, common.ErrNotFound
	}
	if err != nil {
		return IncidentRecord{}, err
	}
	value.ShelterID, value.AssigneeID = shelter.String, assignee.String
	value.CreatedAt, err = parseTime(created)
	if err != nil {
		return IncidentRecord{}, err
	}
	value.UpdatedAt, err = parseTime(updated)
	return value, err
}

func (t *Tx) UpdateIncidentState(ctx context.Context, tenantID, id, from, to, assignee string, expected int64, now time.Time) error {
	result, err := t.tx.ExecContext(ctx, `UPDATE incidents SET status=?,assignee_id=?,version=version+1,updated_at=? WHERE tenant_id=? AND id=? AND status=? AND version=?`, to, nullString(assignee), formatTime(now), tenantID, id, from, expected)
	if err != nil {
		return fmt.Errorf("update incident: %w", err)
	}
	count, _ := result.RowsAffected()
	if count == 0 {
		return &common.VersionConflict{Entity: "incident", ID: id, Expected: expected}
	}
	return nil
}

func (t *Tx) InsertDispatch(ctx context.Context, value DispatchRecord) error {
	_, err := t.tx.ExecContext(ctx, `INSERT INTO dispatches(id,tenant_id,response_id,incident_id,resource_type,quantity,status,destination,version,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?)`, value.ID, value.TenantID, value.ResponseID, nullString(value.IncidentID), value.ResourceType, value.Quantity, value.Status, value.Destination, value.Version, formatTime(value.CreatedAt), formatTime(value.UpdatedAt))
	if err != nil {
		return fmt.Errorf("insert dispatch: %w", err)
	}
	return nil
}

func (s *Store) Dispatch(ctx context.Context, tenantID, id string) (DispatchRecord, error) {
	var value DispatchRecord
	var incident sql.NullString
	var created, updated string
	err := s.db.QueryRowContext(ctx, `SELECT id,tenant_id,response_id,incident_id,resource_type,quantity,status,destination,version,created_at,updated_at FROM dispatches WHERE tenant_id=? AND id=?`, tenantID, id).Scan(&value.ID, &value.TenantID, &value.ResponseID, &incident, &value.ResourceType, &value.Quantity, &value.Status, &value.Destination, &value.Version, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return DispatchRecord{}, common.ErrNotFound
	}
	if err != nil {
		return DispatchRecord{}, err
	}
	value.IncidentID = incident.String
	value.CreatedAt, err = parseTime(created)
	if err != nil {
		return DispatchRecord{}, err
	}
	value.UpdatedAt, err = parseTime(updated)
	return value, err
}

func nullString(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func (s *Store) DispatchIncidentContext(ctx context.Context, tenantID, dispatchID string) (IncidentRecord, error) {
	var value IncidentRecord
	var created, updated string
	err := s.db.QueryRowContext(ctx, `SELECT i.id,i.tenant_id,i.response_id,i.title,i.severity,i.status,COALESCE(i.assignee_id,''),i.version,i.created_at,i.updated_at FROM incidents i JOIN dispatches d ON d.incident_id=i.id WHERE d.tenant_id=? AND d.id=?`, tenantID, dispatchID).Scan(&value.ID, &value.TenantID, &value.ResponseID, &value.Title, &value.Severity, &value.Status, &value.AssigneeID, &value.Version, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return IncidentRecord{}, common.ErrNotFound
	}
	if err != nil {
		return IncidentRecord{}, fmt.Errorf("dispatch incident context: %w", err)
	}
	value.CreatedAt, err = parseTime(created)
	if err != nil {
		return IncidentRecord{}, err
	}
	value.UpdatedAt, err = parseTime(updated)
	if err != nil {
		return IncidentRecord{}, err
	}
	return value, nil
}
