package reservation

import (
	"errors"
	"testing"
	"time"

	"github.com/11DingKing/typhoon-response-go/internal/domain/common"
)

func TestReservationLifecycleAndCopies(t *testing.T) {
	now := time.Date(2026, 8, 22, 2, 0, 0, 0, time.UTC)
	value, err := New("id-1", "tenant-1", "North Bay", "CN-45", now)
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	if value.Status != StatusHeld {
		t.Fatalf("initial status: %s", value.Status)
	}
	if err := value.SetOwner("operator-1", now); err != nil {
		t.Fatalf("owner: %v", err)
	}
	if err := value.SetPriority(3, now); err != nil {
		t.Fatalf("priority: %v", err)
	}
	if err := value.SetDeadline(now.Add(3*time.Hour), now); err != nil {
		t.Fatalf("deadline: %v", err)
	}
	if err := value.PutLabel("source", "cma", now); err != nil {
		t.Fatalf("label: %v", err)
	}
	copy := value.Clone()
	copy.Labels["source"] = "changed"
	if value.Labels["source"] != "cma" {
		t.Fatal("clone mutated source labels")
	}
	path, ok := Path(value.Status, StatusCancelled)
	if !ok || len(path) < 2 {
		t.Fatalf("path unavailable: %v", path)
	}
	for _, target := range path[1:] {
		if err := value.Transition(target, TransitionPolicy{RequireOwner: true, MinimumPriority: 2}, now.Add(time.Minute)); err != nil {
			t.Fatalf("transition to %s: %v", target, err)
		}
	}
	if !value.IsTerminal() {
		t.Fatalf("expected terminal, got %s", value.Status)
	}
}

func TestReservationRejectsInvalidOperations(t *testing.T) {
	now := time.Date(2026, 8, 22, 2, 0, 0, 0, time.UTC)
	if _, err := New("", "tenant", "name", "CN-44", now); !errors.Is(err, common.ErrInvalid) {
		t.Fatalf("missing id: %v", err)
	}
	value, err := New("id", "tenant", "name", "CN-44", now)
	if err != nil {
		t.Fatal(err)
	}
	if err := value.SetPriority(9, now); !errors.Is(err, common.ErrInvalid) {
		t.Fatalf("priority: %v", err)
	}
	if err := value.SetDeadline(now.Add(-time.Hour), now); !errors.Is(err, common.ErrInvalid) {
		t.Fatalf("deadline: %v", err)
	}
	if err := value.Transition(StatusCancelled, TransitionPolicy{}, now); !errors.Is(err, common.ErrState) {
		t.Fatalf("skip transition: %v", err)
	}
	next, ok := Next(value.Status)
	if !ok {
		t.Fatal("missing next state")
	}
	if err := value.Transition(next, TransitionPolicy{RequireOwner: true}, now); !errors.Is(err, common.ErrInvalid) {
		t.Fatalf("owner policy: %v", err)
	}
}

func TestReservationDeadlineAndLabels(t *testing.T) {
	now := time.Date(2026, 8, 22, 2, 0, 0, 0, time.UTC)
	value, err := New("id", "tenant", "name", "CN-46", now)
	if err != nil {
		t.Fatal(err)
	}
	if err := value.SetDeadline(now.Add(time.Hour), now); err != nil {
		t.Fatal(err)
	}
	if value.IsOverdue(now.Add(30 * time.Minute)) {
		t.Fatal("reported overdue early")
	}
	if !value.IsOverdue(now.Add(2 * time.Hour)) {
		t.Fatal("missing overdue state")
	}
	if err := value.PutLabel("b", "2", now); err != nil {
		t.Fatal(err)
	}
	if err := value.PutLabel("a", "1", now); err != nil {
		t.Fatal(err)
	}
	pairs := value.LabelPairs()
	if len(pairs) != 2 || pairs[0] != "a=1" || pairs[1] != "b=2" {
		t.Fatalf("pairs: %v", pairs)
	}
}
