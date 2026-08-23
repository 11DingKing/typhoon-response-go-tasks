package reservation

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/11DingKing/typhoon-response-go/internal/domain/common"
)

type Status string

const (
	StatusHeld      Status = "held"
	StatusConfirmed Status = "confirmed"
	StatusReleased  Status = "released"
	StatusCancelled Status = "cancelled"
)

type Reservation struct {
	ID          string
	TenantID    string
	Name        string
	Status      Status
	Version     int64
	Priority    int
	RegionCode  string
	OwnerID     string
	Description string
	Labels      map[string]string
	StartedAt   *time.Time
	DeadlineAt  *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func New(id, tenantID, name, regionCode string, now time.Time) (Reservation, error) {
	value := Reservation{
		ID: id, TenantID: tenantID, Name: strings.TrimSpace(name), RegionCode: strings.TrimSpace(regionCode),
		Status: StatusHeld, Version: 1, Labels: map[string]string{}, CreatedAt: now.UTC(), UpdatedAt: now.UTC(),
	}
	if err := value.Validate(); err != nil {
		return Reservation{}, err
	}
	return value, nil
}

func (v Reservation) Validate() error {
	if strings.TrimSpace(v.ID) == "" {
		return &common.FieldError{Field: "id", Rule: "required"}
	}
	if strings.TrimSpace(v.TenantID) == "" {
		return &common.FieldError{Field: "tenant_id", Rule: "required"}
	}
	if strings.TrimSpace(v.Name) == "" {
		return &common.FieldError{Field: "name", Rule: "required"}
	}
	if strings.TrimSpace(v.RegionCode) == "" {
		return &common.FieldError{Field: "region_code", Rule: "required"}
	}
	if v.Version < 1 {
		return &common.FieldError{Field: "version", Rule: "must be positive"}
	}
	if v.Priority < 0 || v.Priority > 5 {
		return &common.FieldError{Field: "priority", Rule: "must be between zero and five"}
	}
	if v.DeadlineAt != nil && v.DeadlineAt.Before(v.CreatedAt) {
		return &common.FieldError{Field: "deadline_at", Rule: "cannot precede creation"}
	}
	if _, ok := transitions[v.Status]; !ok && v.Status != StatusCancelled {
		return &common.FieldError{Field: "status", Rule: fmt.Sprintf("unknown status %q", v.Status)}
	}
	return nil
}

func (v Reservation) Clone() Reservation {
	copy := v
	copy.Labels = make(map[string]string, len(v.Labels))
	for key, value := range v.Labels {
		copy.Labels[key] = value
	}
	if v.StartedAt != nil {
		value := *v.StartedAt
		copy.StartedAt = &value
	}
	if v.DeadlineAt != nil {
		value := *v.DeadlineAt
		copy.DeadlineAt = &value
	}
	return copy
}

func (v *Reservation) SetOwner(ownerID string, now time.Time) error {
	ownerID = strings.TrimSpace(ownerID)
	if ownerID == "" {
		return &common.FieldError{Field: "owner_id", Rule: "required"}
	}
	if v.Status == StatusCancelled {
		return &common.StateError{Entity: "shelter reservation", From: string(v.Status), To: "owned"}
	}
	v.OwnerID = ownerID
	v.bump(now)
	return nil
}

func (v *Reservation) SetPriority(priority int, now time.Time) error {
	if priority < 0 || priority > 5 {
		return &common.FieldError{Field: "priority", Rule: "must be between zero and five"}
	}
	if v.Status == StatusCancelled {
		return &common.StateError{Entity: "shelter reservation", From: string(v.Status), To: "prioritized"}
	}
	v.Priority = priority
	v.bump(now)
	return nil
}

func (v *Reservation) SetDeadline(deadline time.Time, now time.Time) error {
	deadline = deadline.UTC()
	if !deadline.After(now.UTC()) {
		return &common.FieldError{Field: "deadline_at", Rule: "must be in the future"}
	}
	v.DeadlineAt = &deadline
	v.bump(now)
	return nil
}

func (v *Reservation) PutLabel(key, value string, now time.Time) error {
	key, value = strings.TrimSpace(key), strings.TrimSpace(value)
	if key == "" || value == "" {
		return &common.FieldError{Field: "label", Rule: "key and value are required"}
	}
	if v.Labels == nil {
		v.Labels = map[string]string{}
	}
	v.Labels[key] = value
	v.bump(now)
	return nil
}

func (v Reservation) LabelPairs() []string {
	keys := make([]string, 0, len(v.Labels))
	for key := range v.Labels {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	pairs := make([]string, 0, len(keys))
	for _, key := range keys {
		pairs = append(pairs, key+"="+v.Labels[key])
	}
	return pairs
}

func (v Reservation) IsTerminal() bool { return v.Status == StatusCancelled }
func (v Reservation) IsOverdue(now time.Time) bool {
	return v.DeadlineAt != nil && now.UTC().After(*v.DeadlineAt) && !v.IsTerminal()
}
func (v *Reservation) bump(now time.Time) { v.Version++; v.UpdatedAt = now.UTC() }
