package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/11DingKing/typhoon-response-go/internal/domain/common"
	"github.com/11DingKing/typhoon-response-go/internal/domain/identity"
)

type LoginResult struct {
	Token   string
	Session identity.Session
	User    identity.User
}

func (a *App) RegisterUser(ctx context.Context, tenantID, email, name, password string, role identity.Role) (identity.User, error) {
	id, err := newID("usr")
	if err != nil {
		return identity.User{}, err
	}
	user, err := identity.NewUser(id, tenantID, email, name, password, role, a.Now())
	if err != nil {
		return identity.User{}, err
	}
	if err := a.store.CreateUser(ctx, user); err != nil {
		return identity.User{}, fmt.Errorf("register user: %w", err)
	}
	return user, nil
}

func (a *App) Login(ctx context.Context, tenantID, email, password string) (LoginResult, error) {
	user, err := a.store.UserByEmail(ctx, tenantID, strings.ToLower(strings.TrimSpace(email)))
	if err != nil {
		if errors.Is(err, common.ErrNotFound) {
			return LoginResult{}, common.ErrUnauthorized
		}
		return LoginResult{}, err
	}
	if user.Disabled || !user.CheckPassword(password) {
		return LoginResult{}, common.ErrUnauthorized
	}
	sessionID, err := newID("ses")
	if err != nil {
		return LoginResult{}, err
	}
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return LoginResult{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(tokenBytes)
	session, err := identity.NewSession(sessionID, token, user.ID, user.TenantID, user.Role, a.Now(), a.sessionTTL)
	if err != nil {
		return LoginResult{}, err
	}
	if err := a.store.CreateSession(ctx, session); err != nil {
		return LoginResult{}, fmt.Errorf("persist session: %w", err)
	}
	return LoginResult{Token: token, Session: session, User: user}, nil
}

func (a *App) Authenticate(ctx context.Context, token string) (identity.Session, error) {
	if strings.TrimSpace(token) == "" {
		return identity.Session{}, common.ErrUnauthorized
	}
	session, err := a.store.SessionByToken(ctx, identity.HashToken(token))
	if err != nil {
		if errors.Is(err, common.ErrNotFound) {
			return identity.Session{}, common.ErrUnauthorized
		}
		return identity.Session{}, err
	}
	if err := session.Active(a.Now()); err != nil {
		return identity.Session{}, err
	}
	return session, nil
}

func (a *App) Logout(ctx context.Context, session identity.Session) error {
	if err := session.Active(a.Now()); err != nil {
		return err
	}
	if err := a.store.RevokeSession(ctx, session.ID, a.Now()); err != nil {
		return fmt.Errorf("logout: %w", err)
	}
	return nil
}

func (a *App) CleanupSessions(ctx context.Context, idleBefore time.Time) (int64, error) {
	removed, err := a.store.DeleteInactiveSessions(ctx, a.Now(), idleBefore)
	if err != nil {
		return 0, fmt.Errorf("cleanup sessions: %w", err)
	}
	return removed, nil
}
