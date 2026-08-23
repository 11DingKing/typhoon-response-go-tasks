package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/11DingKing/typhoon-response-go/internal/domain/common"
	"github.com/11DingKing/typhoon-response-go/internal/middleware"
)

type errorBody struct {
	Error struct {
		Code      string `json:"code"`
		Message   string `json:"message"`
		RequestID string `json:"request_id"`
	} `json:"error"`
}

func decode(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeError(w, r, errors.Join(common.ErrInvalid, err))
		return false
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeError(w, r, common.ErrInvalid)
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	code := common.Classify(err)
	status := http.StatusInternalServerError
	switch code {
	case "unauthorized":
		status = http.StatusUnauthorized
	case "forbidden":
		status = http.StatusForbidden
	case "not_found":
		status = http.StatusNotFound
	case "conflict", "capacity":
		status = http.StatusConflict
	case "invalid", "expired":
		status = http.StatusUnprocessableEntity
	}
	var body errorBody
	body.Error.Code, body.Error.Message, body.Error.RequestID = code, publicMessage(code), middleware.RequestIDFrom(r.Context())
	writeJSON(w, status, body)
}

func publicMessage(code string) string {
	switch code {
	case "unauthorized":
		return "authentication required"
	case "forbidden":
		return "operation is not permitted"
	case "not_found":
		return "resource was not found"
	case "conflict":
		return "resource changed concurrently"
	case "capacity":
		return "shelter capacity is unavailable"
	case "invalid":
		return "request is invalid"
	case "expired":
		return "request has expired"
	default:
		return "internal error"
	}
}
