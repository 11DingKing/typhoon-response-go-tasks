package common

import (
	"errors"
	"fmt"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrConflict     = errors.New("conflict")
	ErrInvalid      = errors.New("invalid input")
	ErrUnauthorized = errors.New("unauthorized")
	ErrForbidden    = errors.New("forbidden")
	ErrExpired      = errors.New("expired")
	ErrCapacity     = errors.New("capacity exceeded")
	ErrState        = errors.New("invalid state transition")
)

type FieldError struct {
	Field string
	Rule  string
}

func (e *FieldError) Error() string { return fmt.Sprintf("%s: %s", e.Field, e.Rule) }
func (e *FieldError) Unwrap() error { return ErrInvalid }

type VersionConflict struct {
	Entity   string
	ID       string
	Expected int64
}

func (e *VersionConflict) Error() string {
	return fmt.Sprintf("%s %s version no longer equals %d", e.Entity, e.ID, e.Expected)
}
func (e *VersionConflict) Unwrap() error { return ErrConflict }

type StateError struct {
	Entity string
	From   string
	To     string
}

func (e *StateError) Error() string {
	return fmt.Sprintf("%s cannot move from %s to %s", e.Entity, e.From, e.To)
}
func (e *StateError) Unwrap() error { return ErrState }

func Classify(err error) string {
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, ErrUnauthorized):
		return "unauthorized"
	case errors.Is(err, ErrForbidden):
		return "forbidden"
	case errors.Is(err, ErrNotFound):
		return "not_found"
	case errors.Is(err, ErrConflict):
		return "conflict"
	case errors.Is(err, ErrCapacity):
		return "capacity"
	case errors.Is(err, ErrExpired):
		return "expired"
	case errors.Is(err, ErrInvalid), errors.Is(err, ErrState):
		return "invalid"
	default:
		return "internal"
	}
}
