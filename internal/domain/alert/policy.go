package alert

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/11DingKing/typhoon-response-go/internal/domain/common"
)

type RegionConfirmation struct {
	AlertID     string
	RegionCode  string
	ConfirmedBy string
	Attributes  map[string]string
	EffectiveAt time.Time
	ExpiresAt   *time.Time
	Version     int64
}

func (v RegionConfirmation) Validate(now time.Time) error {
	if strings.TrimSpace(v.AlertID) == "" {
		return &common.FieldError{Field: "alert_i_d", Rule: "required"}
	}
	if strings.TrimSpace(v.RegionCode) == "" {
		return &common.FieldError{Field: "region_code", Rule: "required"}
	}
	if strings.TrimSpace(v.ConfirmedBy) == "" {
		return &common.FieldError{Field: "confirmed_by", Rule: "required"}
	}
	if v.Version < 1 {
		return &common.FieldError{Field: "version", Rule: "must be positive"}
	}
	if v.EffectiveAt.IsZero() {
		return &common.FieldError{Field: "effective_at", Rule: "required"}
	}
	if v.ExpiresAt != nil && !v.ExpiresAt.After(v.EffectiveAt) {
		return &common.FieldError{Field: "expires_at", Rule: "must follow effective_at"}
	}
	if v.ExpiresAt != nil && !now.Before(*v.ExpiresAt) {
		return common.ErrExpired
	}
	return nil
}

func (v RegionConfirmation) Clone() RegionConfirmation {
	copy := v
	copy.Attributes = make(map[string]string, len(v.Attributes))
	for key, value := range v.Attributes {
		copy.Attributes[key] = value
	}
	if v.ExpiresAt != nil {
		value := *v.ExpiresAt
		copy.ExpiresAt = &value
	}
	return copy
}

func (v RegionConfirmation) AttributePairs() []string {
	keys := make([]string, 0, len(v.Attributes))
	for key := range v.Attributes {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	pairs := make([]string, 0, len(keys))
	for _, key := range keys {
		pairs = append(pairs, fmt.Sprintf("%s=%s", key, v.Attributes[key]))
	}
	return pairs
}

func (v *RegionConfirmation) PutAttribute(key, value string) error {
	key, value = strings.TrimSpace(key), strings.TrimSpace(value)
	if key == "" || value == "" {
		return common.ErrInvalid
	}
	if v.Attributes == nil {
		v.Attributes = map[string]string{}
	}
	v.Attributes[key] = value
	v.Version++
	return nil
}

func (v RegionConfirmation) HasRequiredAttributes() bool {
	required := []string{"confirmed_at", "source_revision"}
	for _, key := range required {
		if strings.TrimSpace(v.Attributes[key]) == "" {
			return false
		}
	}
	return true
}

func (v RegionConfirmation) ActiveAt(now time.Time) bool {
	if now.Before(v.EffectiveAt) {
		return false
	}
	return v.ExpiresAt == nil || now.Before(*v.ExpiresAt)
}
