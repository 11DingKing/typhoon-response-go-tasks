package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/11DingKing/typhoon-response-go/internal/clock"
	"github.com/11DingKing/typhoon-response-go/internal/domain/identity"
	"github.com/11DingKing/typhoon-response-go/internal/service"
	"github.com/11DingKing/typhoon-response-go/internal/storage/sqlite"
)

func TestCancelledRequestDoesNotAuthenticateOrEnterHandler(t *testing.T) {
	store, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "auth.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	clk := clock.NewFake(time.Date(2026, 8, 22, 2, 0, 0, 0, time.UTC))
	app, err := service.New(store, clk, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.RegisterUser(context.Background(), "agency", "duty@example.com", "Duty", "strong-password", identity.RoleCommander); err != nil {
		t.Fatal(err)
	}
	login, err := app.Login(context.Background(), "agency", "duty@example.com", "strong-password")
	if err != nil {
		t.Fatal(err)
	}
	var entered atomic.Bool
	handler := Authenticate(app, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { entered.Store(true); w.WriteHeader(http.StatusNoContent) }))
	requestContext, cancel := context.WithCancel(context.Background())
	cancel()
	request := httptest.NewRequest(http.MethodPost, "/protected", nil).WithContext(requestContext)
	request.Header.Set("Authorization", "Bearer "+login.Token)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if entered.Load() {
		t.Fatal("cancelled request entered protected handler")
	}
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
}
