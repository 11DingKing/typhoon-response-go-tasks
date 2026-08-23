package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/11DingKing/typhoon-response-go/internal/domain/common"
	"github.com/11DingKing/typhoon-response-go/internal/domain/identity"
)

func (s *Store) CreateUser(ctx context.Context, user identity.User) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO users(id,tenant_id,email,name,role,password_salt,password_hash,disabled,created_at) VALUES(?,?,?,?,?,?,?,?,?)`, user.ID, user.TenantID, user.Email, user.Name, user.Role, user.PasswordSalt, user.PasswordHash, user.Disabled, formatTime(user.CreatedAt))
	if err != nil {
		return fmt.Errorf("create user: %w", err)
	}
	return nil
}

func (s *Store) UserByEmail(ctx context.Context, tenantID, email string) (identity.User, error) {
	var user identity.User
	var created string
	err := s.db.QueryRowContext(ctx, `SELECT id,tenant_id,email,name,role,password_salt,password_hash,disabled,created_at FROM users WHERE tenant_id=? AND email=?`, tenantID, email).Scan(&user.ID, &user.TenantID, &user.Email, &user.Name, &user.Role, &user.PasswordSalt, &user.PasswordHash, &user.Disabled, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return identity.User{}, common.ErrNotFound
	}
	if err != nil {
		return identity.User{}, fmt.Errorf("user by email: %w", err)
	}
	user.CreatedAt, err = parseTime(created)
	return user, err
}

func (s *Store) CreateSession(ctx context.Context, session identity.Session) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO sessions(id,user_id,tenant_id,role,token_hash,expires_at,revoked_at,created_at,last_seen_at) VALUES(?,?,?,?,?,?,?,?,?)`, session.ID, session.UserID, session.TenantID, session.Role, session.TokenHash, formatTime(session.ExpiresAt), nullableTime(session.RevokedAt), formatTime(session.CreatedAt), formatTime(session.LastSeenAt))
	if err != nil {
		return fmt.Errorf("create session: %w", err)
	}
	return nil
}

func (s *Store) SessionByToken(ctx context.Context, tokenHash string) (identity.Session, error) {
	var value identity.Session
	var expires, created, seen string
	var revoked sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT id,user_id,tenant_id,role,token_hash,expires_at,revoked_at,created_at,last_seen_at FROM sessions WHERE token_hash=?`, tokenHash).Scan(&value.ID, &value.UserID, &value.TenantID, &value.Role, &value.TokenHash, &expires, &revoked, &created, &seen)
	if errors.Is(err, sql.ErrNoRows) {
		return identity.Session{}, common.ErrNotFound
	}
	if err != nil {
		return identity.Session{}, fmt.Errorf("session by token: %w", err)
	}
	if value.ExpiresAt, err = parseTime(expires); err != nil {
		return identity.Session{}, err
	}
	if value.CreatedAt, err = parseTime(created); err != nil {
		return identity.Session{}, err
	}
	if value.LastSeenAt, err = parseTime(seen); err != nil {
		return identity.Session{}, err
	}
	value.RevokedAt, err = parseNullable(revoked)
	return value, err
}

func (s *Store) RevokeSession(ctx context.Context, id string, now time.Time) error {
	result, err := s.db.ExecContext(ctx, `UPDATE sessions SET revoked_at=? WHERE id=? AND revoked_at IS NULL`, formatTime(now), id)
	if err != nil {
		return fmt.Errorf("revoke session: %w", err)
	}
	count, _ := result.RowsAffected()
	if count == 0 {
		return common.ErrNotFound
	}
	return nil
}

func (s *Store) DeleteExpiredSessions(ctx context.Context, now time.Time) (int64, error) {
	result, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ? OR revoked_at IS NOT NULL`, formatTime(now))
	if err != nil {
		return 0, fmt.Errorf("delete expired sessions: %w", err)
	}
	return result.RowsAffected()
}

func (s *Store) DeleteInactiveSessions(ctx context.Context, expiresAt, idleBefore time.Time) (int64, error) {
	result, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ? OR revoked_at IS NOT NULL OR last_seen_at <= ?`, formatTime(expiresAt), formatTime(idleBefore))
	if err != nil {
		return 0, fmt.Errorf("delete inactive sessions: %w", err)
	}
	return result.RowsAffected()
}
