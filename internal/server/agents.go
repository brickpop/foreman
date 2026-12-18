package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/brickpop/foreman/internal/home"
	"github.com/brickpop/foreman/internal/instances"
	"github.com/brickpop/foreman/internal/store"
)

// Agents deploys teams and lists their instances (implemented by the
// instance manager).
type Agents interface {
	// Deploy deploys team on project; fresh starts every agent on a new
	// conversation instead of continuing its last one there
	// (instances.ErrCantRun when the project's profile can't run here).
	Deploy(ctx context.Context, team, project string, fresh bool) (store.Deployment, error)
	// Preview is what each agent would run on, deployed there, and whether
	// it would continue its earlier conversation; profile, when set, stands
	// for the project's (instances.ErrInvalid for an unknown team or
	// project, or a profile name that isn't one).
	Preview(ctx context.Context, team, project, profile string) ([]instances.PreviewAgent, error)
	Stop(ctx context.Context, deployment string) error
	List(ctx context.Context) ([]store.Instance, error)
	// DeploymentsIn lists the deployments with status (active or stopped).
	DeploymentsIn(ctx context.Context, status string) ([]store.Deployment, error)
	// Prompt is an instance's session prompt, exactly as composed for its harness.
	Prompt(ctx context.Context, instance string) (string, error)
	// Wake starts an asleep instance; any other is left as it is.
	Wake(ctx context.Context, instance string) error
	// Restart stops a running instance and starts it again, on its profile
	// as it is now; one that isn't up is left as it is.
	Restart(ctx context.Context, instance string) error
	// Runnable says why a profile can't run here (instances.ErrCantRun), or
	// nil.
	Runnable(profile string) error
	// Switched puts the agents of a deployment that a profile change
	// switched to sleep, and tells the lead about cut turns
	// (instances.ErrNotStopped when one couldn't be stopped).
	Switched(ctx context.Context, deployment string, agents []string) error
	// Shell is the command for a shell in a live instance's container, in
	// its sandbox, for the CEO to copy; the server never runs it.
	Shell(ctx context.Context, instance string) (string, error)
}

// deployRequest is the body of POST /api/deployments.
type deployRequest struct {
	Team    string `json:"team"`
	Project string `json:"project"`
	Fresh   bool   `json:"fresh"`
}

func agentRoutes(mux *http.ServeMux, a Agents) {
	mux.HandleFunc("GET /api/instances", func(w http.ResponseWriter, r *http.Request) {
		list, err := a.List(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, list)
	})
	mux.HandleFunc("GET /api/instances/{id}/prompt", func(w http.ResponseWriter, r *http.Request) {
		text, err := a.Prompt(r.Context(), r.PathValue("id"))
		switch {
		case errors.Is(err, store.ErrNotFound):
			writeError(w, http.StatusNotFound, "NOT_FOUND", "No such instance")
		case err != nil:
			writeError(w, http.StatusInternalServerError, "INTERNAL", err.Error())
		default:
			writeJSON(w, http.StatusOK, map[string]string{"prompt": text})
		}
	})
	mux.HandleFunc("GET /api/instances/{id}/shell", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		command, err := a.Shell(r.Context(), id)
		switch {
		case errors.Is(err, store.ErrNotFound):
			writeError(w, http.StatusNotFound, "NOT_FOUND", fmt.Sprintf("There is no agent %s.", id))
		case errors.Is(err, home.ErrNotFound):
			writeError(w, http.StatusNotFound, "NOT_FOUND", fmt.Sprintf("%s's project isn't in Foreman any more.", id))
		case errors.Is(err, instances.ErrNoContainer):
			writeError(w, http.StatusConflict, "NO_CONTAINER", "Agents run without containers on this machine (engine = \"direct\"), so there is no container shell to copy.")
		case errors.Is(err, instances.ErrNotRunning):
			writeError(w, http.StatusConflict, "NOT_RUNNING", fmt.Sprintf("%s isn't running: its container exists only while it runs.", id))
		case errors.Is(err, instances.ErrUnquotable):
			writeError(w, http.StatusConflict, "UNQUOTABLE", "The command can't be quoted safely: its folder holds a quote, a backslash or a control character.")
		case err != nil:
			writeError(w, http.StatusInternalServerError, "INTERNAL", err.Error())
		default:
			writeJSON(w, http.StatusOK, map[string]string{"command": command})
		}
	})
	for _, action := range []struct {
		path string
		do   func(context.Context, string) error
	}{
		// Closures, not method values: a method value of a nil Agents panics here.
		{"wake", func(ctx context.Context, id string) error { return a.Wake(ctx, id) }},
		{"restart", func(ctx context.Context, id string) error { return a.Restart(ctx, id) }},
	} {
		mux.HandleFunc("POST /api/instances/{id}/"+action.path, func(w http.ResponseWriter, r *http.Request) {
			err := action.do(r.Context(), r.PathValue("id"))
			switch {
			case errors.Is(err, store.ErrNotFound):
				writeError(w, http.StatusNotFound, "NOT_FOUND", "No such instance")
			case errors.Is(err, instances.ErrNotReady):
				writeError(w, http.StatusConflict, "NOT_READY", err.Error())
			case err != nil:
				writeError(w, http.StatusInternalServerError, "INTERNAL", err.Error())
			default:
				w.WriteHeader(http.StatusNoContent)
			}
		})
	}
	mux.HandleFunc("GET /api/deployments", func(w http.ResponseWriter, r *http.Request) {
		status := r.URL.Query().Get("status")
		switch status {
		case "":
			status = store.DeploymentActive
		case store.DeploymentActive, store.DeploymentStopped:
		default:
			writeError(w, http.StatusBadRequest, "BAD_REQUEST", "expected ?status=active or stopped")
			return
		}
		list, err := a.DeploymentsIn(r.Context(), status)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, list)
	})
	mux.HandleFunc("GET /api/deployments/preview", func(w http.ResponseWriter, r *http.Request) {
		team, project := r.URL.Query().Get("team"), r.URL.Query().Get("project")
		if team == "" || project == "" {
			writeError(w, http.StatusBadRequest, "BAD_REQUEST", "expected ?team=&project=")
			return
		}
		agents, err := a.Preview(r.Context(), team, project, r.URL.Query().Get("profile"))
		switch {
		case errors.Is(err, instances.ErrInvalid):
			writeError(w, http.StatusBadRequest, "INVALID", err.Error())
		case err != nil:
			writeError(w, http.StatusInternalServerError, "INTERNAL", err.Error())
		default:
			writeJSON(w, http.StatusOK, map[string][]instances.PreviewAgent{"agents": agents})
		}
	})
	mux.HandleFunc("POST /api/deployments", func(w http.ResponseWriter, r *http.Request) {
		var req deployRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "BAD_REQUEST", "expected {team, project, fresh}")
			return
		}
		if req.Team == "" || req.Project == "" {
			writeError(w, http.StatusBadRequest, "BAD_REQUEST", "team and project are required")
			return
		}
		dep, err := a.Deploy(r.Context(), req.Team, req.Project, req.Fresh)
		switch {
		case errors.Is(err, store.ErrActive):
			writeError(w, http.StatusConflict, "ALREADY_DEPLOYED", "This team is already deployed on this project")
		case errors.Is(err, instances.ErrNotReady):
			writeError(w, http.StatusConflict, "NOT_READY", err.Error())
		case errors.Is(err, instances.ErrCantRun):
			writeError(w, http.StatusBadRequest, "INVALID", err.Error())
		case errors.Is(err, instances.ErrInvalid):
			writeError(w, http.StatusBadRequest, "CANT_DEPLOY", err.Error())
		case err != nil:
			writeError(w, http.StatusInternalServerError, "INTERNAL", err.Error())
		default:
			writeJSON(w, http.StatusCreated, dep)
		}
	})
	mux.HandleFunc("DELETE /api/deployments/{id}", func(w http.ResponseWriter, r *http.Request) {
		err := a.Stop(r.Context(), r.PathValue("id"))
		switch {
		case errors.Is(err, store.ErrNotFound):
			writeError(w, http.StatusNotFound, "NOT_FOUND", "No such deployment")
		case err != nil:
			writeError(w, http.StatusInternalServerError, "INTERNAL", err.Error())
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	})
}
