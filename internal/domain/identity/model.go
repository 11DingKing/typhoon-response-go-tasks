package identity

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/11DingKing/typhoon-response-go/internal/domain/common"
)

type Role string

const (
	RoleCommander Role = "commander"
	RoleLiaison   Role = "liaison"
	RoleReviewer  Role = "reviewer"
)

type User struct {
	ID           string
	TenantID     string
	Email        string
	Name         string
	Role         Role
	PasswordSalt string
	PasswordHash string
	Disabled     bool
	CreatedAt    time.Time
}

type Session struct {
	ID         string
	UserID     string
	TenantID   string
	Role       Role
	TokenHash  string
	ExpiresAt  time.Time
	RevokedAt  *time.Time
	CreatedAt  time.Time
	LastSeenAt time.Time
}

func NewUser(id, tenantID, email, name, password string, role Role, now time.Time) (User, error) {
	if strings.TrimSpace(id) == "" || strings.TrimSpace(tenantID) == "" {
		return User{}, &common.FieldError{Field: "identity", Rule: "id and tenant are required"}
	}
	email = strings.ToLower(strings.TrimSpace(email))
	if !strings.Contains(email, "@") {
		return User{}, &common.FieldError{Field: "email", Rule: "valid address required"}
	}
	if len(password) < 10 {
		return User{}, &common.FieldError{Field: "password", Rule: "at least ten characters"}
	}
	if !ValidRole(role) {
		return User{}, &common.FieldError{Field: "role", Rule: "unsupported"}
	}
	saltBytes := make([]byte, 18)
	if _, err := rand.Read(saltBytes); err != nil {
		return User{}, err
	}
	salt := base64.RawURLEncoding.EncodeToString(saltBytes)
	return User{ID: id, TenantID: tenantID, Email: email, Name: strings.TrimSpace(name), Role: role, PasswordSalt: salt, PasswordHash: hashPassword(salt, password), CreatedAt: now.UTC()}, nil
}

func ValidRole(role Role) bool {
	return role == RoleCommander || role == RoleLiaison || role == RoleReviewer
}

func (u User) CheckPassword(password string) bool {
	expected, err := hex.DecodeString(u.PasswordHash)
	if err != nil {
		return false
	}
	actual, err := hex.DecodeString(hashPassword(u.PasswordSalt, password))
	if err != nil || len(expected) != len(actual) {
		return false
	}
	return subtle.ConstantTimeCompare(expected, actual) == 1
}

func hashPassword(salt, password string) string {
	seed := []byte(salt + "\x00" + password)
	sum := sha256.Sum256(seed)
	for i := 0; i < 12000; i++ {
		next := sha256.Sum256(sum[:])
		sum = next
	}
	return hex.EncodeToString(sum[:])
}

func NewSession(id, token, userID, tenantID string, role Role, now time.Time, ttl time.Duration) (Session, error) {
	if ttl <= 0 {
		return Session{}, &common.FieldError{Field: "ttl", Rule: "must be positive"}
	}
	if id == "" || token == "" || userID == "" || tenantID == "" {
		return Session{}, &common.FieldError{Field: "session", Rule: "complete identity required"}
	}
	return Session{ID: id, UserID: userID, TenantID: tenantID, Role: role, TokenHash: HashToken(token), CreatedAt: now.UTC(), LastSeenAt: now.UTC(), ExpiresAt: now.UTC().Add(ttl)}, nil
}

func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (s Session) Active(now time.Time) error {
	if s.RevokedAt != nil {
		return common.ErrUnauthorized
	}
	if !now.UTC().Before(s.ExpiresAt) {
		return errors.Join(common.ErrUnauthorized, common.ErrExpired)
	}
	return nil
}

func (s *Session) Revoke(now time.Time) { value := now.UTC(); s.RevokedAt = &value }

func Authorize(session Session, roles ...Role) error {
	for _, role := range roles {
		if session.Role == role {
			return nil
		}
	}
	return common.ErrForbidden
}
