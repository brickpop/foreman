package server

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/brickpop/foreman/internal/instances"
)

// Messages is what the CEO's session controls need of Messaging.
type Messages interface {
	// Line types the CEO's line into an agent's session and sends it.
	Line(instance, text string) error
	// PauseCountdown pauses or resumes the countdown of messages waiting on
	// the CEO's draft in an agent's terminal.
	PauseCountdown(instance string, paused bool)
	// SendNow releases messages held on the draft, as countdown expiry does.
	SendNow(instance string)
}

func messageRoutes(mux *http.ServeMux, m Messages) {
	mux.HandleFunc("POST /api/instances/{id}/send-now", func(w http.ResponseWriter, r *http.Request) {
		m.SendNow(r.PathValue("id"))
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /api/instances/{id}/line", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Text string `json:"text"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "BAD_REQUEST", "expected {text}")
			return
		}
		switch err := m.Line(r.PathValue("id"), req.Text); {
		case errors.Is(err, instances.ErrNotRunning):
			writeError(w, http.StatusConflict, "NOT_RUNNING", "the agent isn't running")
		case err != nil:
			writeError(w, http.StatusInternalServerError, "INTERNAL", err.Error())
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	})
	mux.HandleFunc("PUT /api/instances/{id}/countdown", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Paused bool `json:"paused"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "BAD_REQUEST", "expected {paused}")
			return
		}
		m.PauseCountdown(r.PathValue("id"), req.Paused)
		w.WriteHeader(http.StatusNoContent)
	})
}
