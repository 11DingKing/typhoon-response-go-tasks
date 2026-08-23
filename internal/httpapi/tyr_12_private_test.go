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

func TestExpiredSessionKeepsTypedErrorThroughHTTPMapping(t *testing.T) {
	store, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "http.db"))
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
	clk.Advance(2 * time.Hour)
	payload, err := json.Marshal(map[string]string{"token": login.Token})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/v1/session/inspect", bytes.NewReader(payload))
	response := httptest.NewRecorder()
	New(app).ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("expired session status = %d body=%s", response.Code, response.Body.String())
	}
	var body errorBody
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Error.Code != "unauthorized" {
		t.Fatalf("error code = %q", body.Error.Code)
	}
}
