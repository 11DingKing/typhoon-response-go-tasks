package httpapi

import (
	"net/http"
	"time"

	"github.com/11DingKing/typhoon-response-go/internal/middleware"
	"github.com/11DingKing/typhoon-response-go/internal/service"
)

type API struct {
	app *service.App
	mux *http.ServeMux
}

func New(app *service.App) http.Handler {
	api := &API{app: app, mux: http.NewServeMux()}
	api.routes()
	return middleware.Recover(middleware.RequestID(api.mux))
}

func (a *API) routes() {
	a.mux.HandleFunc("GET /livez", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "live"})
	})
	a.mux.HandleFunc("GET /readyz", a.ready)
	a.mux.HandleFunc("POST /v1/login", a.login)
	a.mux.HandleFunc("POST /v1/session/inspect", a.inspectSession)
	a.mux.Handle("POST /v1/logout", middleware.Authenticate(a.app, http.HandlerFunc(a.logout)))
	a.mux.Handle("POST /v1/alerts", middleware.Authenticate(a.app, http.HandlerFunc(a.createAlert)))
	a.mux.Handle("POST /v1/alerts/{id}/publish", middleware.Authenticate(a.app, http.HandlerFunc(a.publishAlert)))
	a.mux.Handle("POST /v1/responses", middleware.Authenticate(a.app, http.HandlerFunc(a.createResponse)))
	a.mux.Handle("POST /v1/responses/{id}/advance", middleware.Authenticate(a.app, http.HandlerFunc(a.advanceResponse)))
	a.mux.Handle("POST /v1/shelters", middleware.Authenticate(a.app, http.HandlerFunc(a.createShelter)))
	a.mux.Handle("POST /v1/shelters/{id}/open", middleware.Authenticate(a.app, http.HandlerFunc(a.openShelter)))
	a.mux.Handle("POST /v1/reservations", middleware.Authenticate(a.app, http.HandlerFunc(a.reserveShelter)))
	a.mux.Handle("POST /v1/incidents", middleware.Authenticate(a.app, http.HandlerFunc(a.reportIncident)))
	a.mux.Handle("POST /v1/incidents/{id}/assign", middleware.Authenticate(a.app, http.HandlerFunc(a.assignIncident)))
	a.mux.Handle("POST /v1/dispatches", middleware.Authenticate(a.app, http.HandlerFunc(a.requestDispatch)))
	a.mux.Handle("POST /v1/dispatches/{id}/approve", middleware.Authenticate(a.app, http.HandlerFunc(a.approveDispatch)))
}

func (a *API) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := timeLimited(r, 2*time.Second)
	defer cancel()
	if err := a.app.Store().Ping(ctx); err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}
