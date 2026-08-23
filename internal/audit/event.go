package audit

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/11DingKing/typhoon-response-go/internal/domain/common"
)

type Event struct {
	ID         string            `json:"id"`
	TenantID   string            `json:"tenant_id"`
	ActorID    string            `json:"actor_id"`
	ObjectType string            `json:"object_type"`
	ObjectID   string            `json:"object_id"`
	Action     string            `json:"action"`
	Result     string            `json:"result"`
	RequestID  string            `json:"request_id"`
	Details    map[string]string `json:"details"`
	CreatedAt  time.Time         `json:"created_at"`
}

func New(id, tenantID, actorID, objectType, objectID, action, result, requestID string, details map[string]string, now time.Time) (Event, error) {
	e := Event{ID: strings.TrimSpace(id), TenantID: strings.TrimSpace(tenantID), ActorID: strings.TrimSpace(actorID), ObjectType: strings.TrimSpace(objectType), ObjectID: strings.TrimSpace(objectID), Action: strings.TrimSpace(action), Result: strings.TrimSpace(result), RequestID: strings.TrimSpace(requestID), Details: clone(details), CreatedAt: now.UTC()}
	if err := e.Validate(); err != nil {
		return Event{}, err
	}
	return e, nil
}

func (e Event) Validate() error {
	if e.ID == "" || e.TenantID == "" || e.ActorID == "" {
		return &common.FieldError{Field: "audit_identity", Rule: "required"}
	}
	if e.ObjectType == "" || e.ObjectID == "" || e.Action == "" || e.Result == "" {
		return &common.FieldError{Field: "audit_object", Rule: "required"}
	}
	if e.RequestID == "" {
		return &common.FieldError{Field: "request_id", Rule: "required"}
	}
	return nil
}

func (e Event) JSON() ([]byte, error) {
	if err := e.Validate(); err != nil {
		return nil, err
	}
	return json.Marshal(e)
}

func Parse(data []byte) (Event, error) {
	var e Event
	if err := json.Unmarshal(data, &e); err != nil {
		return Event{}, errors.Join(common.ErrInvalid, err)
	}
	if err := e.Validate(); err != nil {
		return Event{}, err
	}
	e.Details = clone(e.Details)
	return e, nil
}

func clone(input map[string]string) map[string]string {
	output := make(map[string]string, len(input))
	for key, value := range input {
		output[key] = value
	}
	return output
}
