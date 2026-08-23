package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/11DingKing/typhoon-response-go/internal/clock"
	"github.com/11DingKing/typhoon-response-go/internal/domain/identity"
	"github.com/11DingKing/typhoon-response-go/internal/service"
	"github.com/11DingKing/typhoon-response-go/internal/storage/sqlite"
)

func apiForTest(t *testing.T) (http.Handler, *service.App) {
	t.Helper()
	store, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "api.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	app, err := service.New(store, clock.NewFake(time.Date(2026, 8, 22, 0, 0, 0, 0, time.UTC)), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.RegisterUser(context.Background(), "agency", "duty@example.com", "Duty", "strong-password", identity.RoleCommander); err != nil {
		t.Fatal(err)
	}
	return New(app), app
}

func TestHealthAndUnifiedErrors(t *testing.T) {
	handler, _ := apiForTest(t)
	for _, path := range []string{"/livez", "/readyz"} {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, response.Code, response.Body.String())
		}
		if response.Header().Get("X-Request-ID") == "" {
			t.Fatal("missing request id")
		}
	}
	request := httptest.NewRequest(http.MethodPost, "/v1/alerts", bytes.NewBufferString(`{"name":"alert"}`))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized: %d", response.Code)
	}
}

func TestLoginAndAuthenticatedAlertCreation(t *testing.T) {
	handler, _ := apiForTest(t)
	payload := bytes.NewBufferString(`{"tenant_id":"agency","email":"duty@example.com","password":"strong-password"}`)
	request := httptest.NewRequest(http.MethodPost, "/v1/login", payload)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("login: %d %s", response.Code, response.Body.String())
	}
	var login map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &login); err != nil {
		t.Fatal(err)
	}
	token, _ := login["token"].(string)
	deadline := time.Date(2026, 8, 22, 4, 0, 0, 0, time.UTC)
	body, _ := json.Marshal(map[string]any{"Name": "warning", "Region": "CN-45", "Deadline": deadline})
	request = httptest.NewRequest(http.MethodPost, "/v1/alerts", bytes.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+token)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", response.Code, response.Body.String())
	}
}
