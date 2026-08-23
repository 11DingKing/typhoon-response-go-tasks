package service

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/11DingKing/typhoon-response-go/internal/clock"
	"github.com/11DingKing/typhoon-response-go/internal/storage/sqlite"
)

type App struct {
	store      *sqlite.Store
	clock      clock.Clock
	sessionTTL time.Duration
}

func New(store *sqlite.Store, clk clock.Clock, sessionTTL time.Duration) (*App, error) {
	if store == nil || clk == nil {
		return nil, errors.New("store and clock are required")
	}
	if sessionTTL <= 0 {
		return nil, errors.New("session ttl must be positive")
	}
	return &App{store: store, clock: clk, sessionTTL: sessionTTL}, nil
}

func (a *App) Store() *sqlite.Store { return a.store }
func (a *App) Now() time.Time       { return a.clock.Now().UTC() }

func newID(prefix string) (string, error) {
	data := make([]byte, 12)
	if _, err := rand.Read(data); err != nil {
		return "", fmt.Errorf("random id: %w", err)
	}
	return prefix + "_" + hex.EncodeToString(data), nil
}
