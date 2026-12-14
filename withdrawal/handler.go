package withdrawal

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
)

const Path = "/instances/{instanceID}/members/{member_id}/withdrawal"

type ServicesFor func(ctx context.Context, instanceID string) (Services, bool)

type Handler struct {
	Services ServicesFor
	Caller   func(r *http.Request) string
	Eraser   Eraser
}

func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	services, found := h.Services(r.Context(), r.PathValue("instanceID"))
	if !found {
		reply(w, http.StatusNotFound, "not found")
		return
	}
	outcome, err := h.Eraser.Withdraw(r.Context(), services, h.Caller(r), r.PathValue("member_id"))
	switch {
	case errors.Is(err, ErrNotResponsible):
		reply(w, http.StatusNotFound, "not found")
	case err != nil:
		reply(w, http.StatusInternalServerError, "the withdrawal did not finish, try again")
	case outcome == AlreadyDone:
		reply(w, http.StatusOK, "already done")
	default:
		reply(w, http.StatusOK, "erased")
	}
}

func reply(w http.ResponseWriter, status int, text string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	key := "status"
	if status >= http.StatusBadRequest {
		key = "error"
	}
	_ = json.NewEncoder(w).Encode(map[string]string{key: text})
}
