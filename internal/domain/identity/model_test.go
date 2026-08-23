package identity

import (
	"errors"
	"testing"
	"time"

	"github.com/11DingKing/typhoon-response-go/internal/domain/common"
)

func TestUserPasswordAndSessionLifecycle(t *testing.T) {
	now := time.Date(2026, 8, 22, 0, 0, 0, 0, time.UTC)
	user, err := NewUser("u1", "agency", "Duty@Example.com", "Duty", "strong-password", RoleCommander, now)
	if err != nil {
		t.Fatal(err)
	}
	if user.Email != "duty@example.com" || !user.CheckPassword("strong-password") || user.CheckPassword("wrong-password") {
		t.Fatal("password contract failed")
	}
	session, err := NewSession("s1", "secret", user.ID, user.TenantID, user.Role, now, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if err := session.Active(now.Add(30 * time.Minute)); err != nil {
		t.Fatalf("active: %v", err)
	}
	if err := session.Active(now.Add(2 * time.Hour)); !errors.Is(err, common.ErrExpired) {
		t.Fatalf("expired: %v", err)
	}
	session.Revoke(now.Add(time.Minute))
	if err := session.Active(now.Add(2 * time.Minute)); !errors.Is(err, common.ErrUnauthorized) {
		t.Fatalf("revoked: %v", err)
	}
}

func TestAuthorizationDistinguishesRoles(t *testing.T) {
	s := Session{Role: RoleLiaison}
	if err := Authorize(s, RoleLiaison); err != nil {
		t.Fatal(err)
	}
	if err := Authorize(s, RoleCommander, RoleReviewer); !errors.Is(err, common.ErrForbidden) {
		t.Fatalf("expected forbidden: %v", err)
	}
}

func TestIdentityValidation(t *testing.T) {
	now := time.Now()
	cases := []struct {
		name, id, email, password string
		role                      Role
	}{
		{"missing id", "", "a@example.com", "strong-pass", RoleCommander},
		{"bad email", "u", "bad", "strong-pass", RoleCommander},
		{"short password", "u", "a@example.com", "short", RoleCommander},
		{"bad role", "u", "a@example.com", "strong-pass", Role("bad")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := NewUser(tc.id, "tenant", tc.email, "name", tc.password, tc.role, now); !errors.Is(err, common.ErrInvalid) {
				t.Fatalf("error: %v", err)
			}
		})
	}
}
