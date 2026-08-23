package reservation

import (
	"fmt"
	"time"

	"github.com/11DingKing/typhoon-response-go/internal/domain/common"
)

var transitions = map[Status]map[Status]bool{
	StatusHeld:      {StatusConfirmed: true},
	StatusConfirmed: {StatusReleased: true},
	StatusReleased:  {StatusCancelled: true},
}

type TransitionPolicy struct {
	RequireOwner    bool
	RequireDeadline bool
	MinimumPriority int
	AllowedRegions  map[string]bool
}

func (p TransitionPolicy) Check(value Reservation, target Status, now time.Time) error {
	if !transitions[value.Status][target] {
		return &common.StateError{Entity: "shelter reservation", From: string(value.Status), To: string(target)}
	}
	if p.RequireOwner && value.OwnerID == "" {
		return &common.FieldError{Field: "owner_id", Rule: "required before transition"}
	}
	if p.RequireDeadline && value.DeadlineAt == nil {
		return &common.FieldError{Field: "deadline_at", Rule: "required before transition"}
	}
	if value.Priority < p.MinimumPriority {
		return &common.FieldError{Field: "priority", Rule: fmt.Sprintf("must be at least %d", p.MinimumPriority)}
	}
	if len(p.AllowedRegions) > 0 && !p.AllowedRegions[value.RegionCode] {
		return common.ErrForbidden
	}
	if value.DeadlineAt != nil && now.UTC().After(*value.DeadlineAt) {
		return common.ErrExpired
	}
	return nil
}

func (v *Reservation) Transition(target Status, policy TransitionPolicy, now time.Time) error {
	if err := pcheck(policy, *v, target, now); err != nil {
		return err
	}
	if v.StartedAt == nil {
		started := now.UTC()
		v.StartedAt = &started
	}
	v.Status = target
	v.bump(now)
	return v.Validate()
}

func pcheck(policy TransitionPolicy, value Reservation, target Status, now time.Time) error {
	return policy.Check(value, target, now)
}

func Next(status Status) (Status, bool) {
	for candidate := range transitions[status] {
		return candidate, true
	}
	return "", false
}

func CanTransition(from, to Status) bool { return transitions[from][to] }

func Path(from, to Status) ([]Status, bool) {
	if from == to {
		return []Status{from}, true
	}
	visited := map[Status]bool{from: true}
	type node struct {
		status Status
		path   []Status
	}
	queue := []node{{from, []Status{from}}}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		for next := range transitions[current.status] {
			if visited[next] {
				continue
			}
			path := append(append([]Status{}, current.path...), next)
			if next == to {
				return path, true
			}
			visited[next] = true
			queue = append(queue, node{next, path})
		}
	}
	return nil, false
}
