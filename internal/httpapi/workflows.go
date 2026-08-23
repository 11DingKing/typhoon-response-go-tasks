package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/11DingKing/typhoon-response-go/internal/middleware"
)

func timeLimited(r *http.Request, timeout time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), timeout)
}
func session(r *http.Request) (value interface{}, ok bool) {
	value, ok = middleware.SessionFrom(r.Context())
	return
}

func (a *API) createAlert(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name, Region string
		Deadline     time.Time
	}
	if !decode(w, r, &in) {
		return
	}
	s, _ := middleware.SessionFrom(r.Context())
	value, err := a.app.DraftAlert(r.Context(), s, in.Name, in.Region, in.Deadline)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, value)
}
func (a *API) publishAlert(w http.ResponseWriter, r *http.Request) {
	s, _ := middleware.SessionFrom(r.Context())
	value, err := a.app.PublishAlert(r.Context(), s, r.PathValue("id"), middleware.RequestIDFrom(r.Context()))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}
func (a *API) createResponse(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name, Region string
		Deadline     time.Time
	}
	if !decode(w, r, &in) {
		return
	}
	s, _ := middleware.SessionFrom(r.Context())
	value, err := a.app.CreateResponse(r.Context(), s, in.Name, in.Region, in.Deadline)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, value)
}
func (a *API) advanceResponse(w http.ResponseWriter, r *http.Request) {
	s, _ := middleware.SessionFrom(r.Context())
	value, err := a.app.AdvanceResponse(r.Context(), s, r.PathValue("id"), middleware.RequestIDFrom(r.Context()))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}
func (a *API) createShelter(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name, Region string
		Capacity     int
	}
	if !decode(w, r, &in) {
		return
	}
	s, _ := middleware.SessionFrom(r.Context())
	value, err := a.app.CreateShelter(r.Context(), s, in.Name, in.Region, in.Capacity)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, value)
}
func (a *API) openShelter(w http.ResponseWriter, r *http.Request) {
	s, _ := middleware.SessionFrom(r.Context())
	value, err := a.app.OpenShelter(r.Context(), s, r.PathValue("id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}
func (a *API) reserveShelter(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ShelterID, ResponseID, Group string
		People                       int
	}
	if !decode(w, r, &in) {
		return
	}
	s, _ := middleware.SessionFrom(r.Context())
	value, err := a.app.ReserveShelter(r.Context(), s, in.ShelterID, in.ResponseID, in.Group, in.People, middleware.RequestIDFrom(r.Context()))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, value)
}
func (a *API) reportIncident(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ResponseID, ShelterID, Title string
		Severity                     int
	}
	if !decode(w, r, &in) {
		return
	}
	s, _ := middleware.SessionFrom(r.Context())
	value, err := a.app.ReportIncident(r.Context(), s, in.ResponseID, in.ShelterID, in.Title, in.Severity, middleware.RequestIDFrom(r.Context()))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, value)
}
func (a *API) assignIncident(w http.ResponseWriter, r *http.Request) {
	var in struct{ Assignee string }
	if !decode(w, r, &in) {
		return
	}
	s, _ := middleware.SessionFrom(r.Context())
	value, err := a.app.AssignIncident(r.Context(), s, r.PathValue("id"), in.Assignee, middleware.RequestIDFrom(r.Context()))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}
func (a *API) requestDispatch(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ResponseID, IncidentID, ResourceType, Destination string
		Quantity                                          int
	}
	if !decode(w, r, &in) {
		return
	}
	s, _ := middleware.SessionFrom(r.Context())
	value, err := a.app.RequestDispatch(r.Context(), s, in.ResponseID, in.IncidentID, in.ResourceType, in.Quantity, in.Destination, middleware.RequestIDFrom(r.Context()))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, value)
}
func (a *API) approveDispatch(w http.ResponseWriter, r *http.Request) {
	s, _ := middleware.SessionFrom(r.Context())
	value, err := a.app.ApproveDispatch(r.Context(), s, r.PathValue("id"), middleware.RequestIDFrom(r.Context()))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}
