package dispatch

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/11DingKing/typhoon-response-go/internal/domain/common"
)

type DeliveryReceipt struct {
	DispatchID  string
	ReceiverID  string
	IncidentID  string
	Attributes  map[string]string
	EffectiveAt time.Time
	ExpiresAt   *time.Time
	Version     int64
}

func (v DeliveryReceipt) Validate(now time.Time) error {
	if strings.TrimSpace(v.DispatchID) == "" {
		return &common.FieldError{Field: "dispatch_i_d", Rule: "required"}
	}
	if strings.TrimSpace(v.ReceiverID) == "" {
		return &common.FieldError{Field: "receiver_i_d", Rule: "required"}
	}
	if strings.TrimSpace(v.IncidentID) == "" {
		return &common.FieldError{Field: "incident_i_d", Rule: "required"}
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

func (v DeliveryReceipt) Clone() DeliveryReceipt {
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

func (v DeliveryReceipt) AttributePairs() []string {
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

func (v *DeliveryReceipt) PutAttribute(key, value string) error {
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

func (v DeliveryReceipt) HasRequiredAttributes() bool {
	required := []string{"received_at", "proof_ref"}
	for _, key := range required {
		if strings.TrimSpace(v.Attributes[key]) == "" {
			return false
		}
	}
	return true
}

func (v DeliveryReceipt) ActiveAt(now time.Time) bool {
	if now.Before(v.EffectiveAt) {
		return false
	}
	return v.ExpiresAt == nil || now.Before(*v.ExpiresAt)
}
