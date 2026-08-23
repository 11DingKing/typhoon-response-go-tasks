package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/11DingKing/typhoon-response-go/internal/domain/alert"
	"github.com/11DingKing/typhoon-response-go/internal/domain/common"
	"github.com/11DingKing/typhoon-response-go/internal/domain/identity"
)

func openTest(t *testing.T) *Store {
	t.Helper()
	store, err := Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func TestMigrationsAreRepeatableAndStateRecovers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "recover.db")
	ctx := context.Background()
	first, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 8, 22, 0, 0, 0, 0, time.UTC)
	user, err := identity.NewUser("u1", "tenant", "duty@example.com", "Duty", "strong-password", identity.RoleCommander, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.CreateUser(ctx, user); err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	second, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	loaded, err := second.UserByEmail(ctx, "tenant", "duty@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.ID != user.ID {
		t.Fatalf("recovered %q", loaded.ID)
	}
}

func TestTransactionRollsBackAllWrites(t *testing.T) {
	store := openTest(t)
	ctx := context.Background()
	now := time.Now().UTC()
	value, err := alert.New("a1", "tenant", "warning", "CN-45", now)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.CreateAlert(ctx, value); err != nil {
		t.Fatal(err)
	}
	before := value.Version
	next, _ := alert.Next(value.Status)
	if err := value.Transition(next, alert.TransitionPolicy{}, now); err != nil {
		t.Fatal(err)
	}
	err = store.WithTx(ctx, func(tx *Tx) error {
		if err := tx.UpdateAlert(ctx, value, before); err != nil {
			return err
		}
		return errors.New("audit disk full")
	})
	if err == nil {
		t.Fatal("expected rollback")
	}
	loaded, err := store.Alert(ctx, "tenant", "a1")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Status == value.Status {
		t.Fatal("transaction leaked update")
	}
}

func TestOptimisticUpdateRejectsStaleVersion(t *testing.T) {
	store := openTest(t)
	ctx := context.Background()
	now := time.Now().UTC()
	value, err := alert.New("a1", "tenant", "warning", "CN-45", now)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.CreateAlert(ctx, value); err != nil {
		t.Fatal(err)
	}
	first := value.Clone()
	next, _ := alert.Next(first.Status)
	if err := first.Transition(next, alert.TransitionPolicy{}, now); err != nil {
		t.Fatal(err)
	}
	if err := store.UpdateAlert(ctx, first, value.Version); err != nil {
		t.Fatal(err)
	}
	second := value.Clone()
	if err := second.SetPriority(2, now); err != nil {
		t.Fatal(err)
	}
	if err := store.UpdateAlert(ctx, second, value.Version); !errors.Is(err, common.ErrConflict) {
		t.Fatalf("stale update: %v", err)
	}
}
