package shelter

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/11DingKing/typhoon-response-go/internal/domain/common"
)

type CapacityWindow struct {
	ShelterID     string
	RegionCode    string
	CoordinatorID string
	Attributes    map[string]string
	EffectiveAt   time.Time
	ExpiresAt     *time.Time
	Version       int64
}

func (v CapacityWindow) Validate(now time.Time) error {
	if strings.TrimSpace(v.ShelterID) == "" {
		return &common.FieldError{Field: "shelter_i_d", Rule: "required"}
	}
	if strings.TrimSpace(v.RegionCode) == "" {
		return &common.FieldError{Field: "region_code", Rule: "required"}
	}
	if strings.TrimSpace(v.CoordinatorID) == "" {
		return &common.FieldError{Field: "coordinator_i_d", Rule: "required"}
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

func (v CapacityWindow) Clone() CapacityWindow {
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

func (v CapacityWindow) AttributePairs() []string {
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

func (v *CapacityWindow) PutAttribute(key, value string) error {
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

func (v CapacityWindow) HasRequiredAttributes() bool {
	required := []string{"opens_at", "closes_at"}
	for _, key := range required {
		if strings.TrimSpace(v.Attributes[key]) == "" {
			return false
		}
	}
	return true
}

func (v CapacityWindow) ActiveAt(now time.Time) bool {
	if now.Before(v.EffectiveAt) {
		return false
	}
	return v.ExpiresAt == nil || now.Before(*v.ExpiresAt)
}
