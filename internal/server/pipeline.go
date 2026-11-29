package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/brickpop/foreman/internal/home"
	"github.com/brickpop/foreman/internal/workflow"
)

// Pipeline is a project's work on its way to its targets (implemented by Workflow);
// the CEO decides in Reviews.
type Pipeline interface {
	Pipeline(ctx context.Context, project string) (workflow.Pipeline, error)
	// CleanUp removes what agents no longer running left on a project, only
	// what is safe, and says what it kept (home.ErrNotFound: no such project).
	CleanUp(ctx context.Context, project string, uncommitted bool) (workflow.Cleanup, error)
	// CleanupBranches lists the branches of the project's code repos the CEO
	// may delete (the Repos section's branch cleanup); DeleteBranches deletes
	// the pick (home.ErrNotFound: no such project).
	CleanupBranches(ctx context.Context, project string) ([]workflow.CleanupBranch, error)
	DeleteBranches(ctx context.Context, project string, branches []workflow.BranchPick) (workflow.Cleanup, error)
	// FetchRepo, PullBranch and PushBranch sync one of the project's repos
	// (its HQ is "hq") with origin, the CEO's branches only (the Repos
	// page's Fetch, Pull and Push).
	FetchRepo(ctx context.Context, project, repo string) (workflow.Synced, error)
	PullBranch(ctx context.Context, project, repo, branch string) (workflow.Synced, error)
	PushBranch(ctx context.Context, project, repo, branch string) (workflow.Synced, error)
}

func pipelineRoutes(mux *http.ServeMux, p Pipeline) {
	mux.HandleFunc("GET /api/pipeline", func(w http.ResponseWriter, r *http.Request) {
		project := r.URL.Query().Get("project")
		if project == "" {
			writeError(w, http.StatusBadRequest, "BAD_REQUEST", "expected ?project=<id>")
			return
		}
		list, err := p.Pipeline(r.Context(), project)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, list)
	})
	mux.HandleFunc("POST /api/projects/{id}/cleanup", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Uncommitted bool `json:"uncommitted"`
		}
		if !decode(w, r, &req, "expected {uncommitted}") {
			return
		}
		done, err := p.CleanUp(r.Context(), r.PathValue("id"), req.Uncommitted)
		writeCleanup(w, r, done, err)
	})
	mux.HandleFunc("GET /api/projects/{id}/branch-cleanup", func(w http.ResponseWriter, r *http.Request) {
		list, err := p.CleanupBranches(r.Context(), r.PathValue("id"))
		writeFound(w, list, err, "project")
	})
	mux.HandleFunc("POST /api/projects/{id}/branch-cleanup", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Branches []workflow.BranchPick `json:"branches"`
		}
		if !decode(w, r, &req, "expected {branches: [{repo, branch}]}") {
			return
		}
		done, err := p.DeleteBranches(r.Context(), r.PathValue("id"), req.Branches)
		writeCleanup(w, r, done, err)
	})
	mux.HandleFunc("POST /api/projects/{id}/repos/{repo}/fetch", func(w http.ResponseWriter, r *http.Request) {
		done, err := p.FetchRepo(r.Context(), r.PathValue("id"), r.PathValue("repo"))
		writeSynced(w, done, err)
	})
	mux.HandleFunc("POST /api/projects/{id}/repos/{repo}/pull", func(w http.ResponseWriter, r *http.Request) {
		syncBranch(w, r, p.PullBranch)
	})
	mux.HandleFunc("POST /api/projects/{id}/repos/{repo}/push", func(w http.ResponseWriter, r *http.Request) {
		syncBranch(w, r, p.PushBranch)
	})
}

// syncBranch pulls or pushes the request's {branch}.
func syncBranch(w http.ResponseWriter, r *http.Request, sync func(ctx context.Context, project, repo, branch string) (workflow.Synced, error)) {
	var req struct {
		Branch string `json:"branch"`
	}
	if !decode(w, r, &req, "expected {branch}") {
		return
	}
	if req.Branch == "" {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "expected {branch}")
		return
	}
	done, err := sync(r.Context(), r.PathValue("id"), r.PathValue("repo"), req.Branch)
	writeSynced(w, done, err)
}

// writeSynced answers a fetch, pull or push: what git refused, or the team
// at work, is the CEO's to read.
func writeSynced(w http.ResponseWriter, done workflow.Synced, err error) {
	switch {
	case errors.Is(err, workflow.ErrInvalid):
		writeError(w, http.StatusBadRequest, "INVALID", strings.TrimPrefix(err.Error(), workflow.ErrInvalid.Error()+": "))
	case errors.Is(err, workflow.ErrBusy):
		writeError(w, http.StatusConflict, "BUSY", strings.TrimPrefix(err.Error(), workflow.ErrBusy.Error()+": "))
	case errors.Is(err, workflow.ErrNotSynced):
		writeError(w, http.StatusConflict, "NOT_SYNCED", strings.TrimPrefix(err.Error(), workflow.ErrNotSynced.Error()+": "))
	default:
		writeFound(w, done, err, "project or repo")
	}
}

// writeCleanup answers a cleanup with what it did, a repo it couldn't read
// included (Failed). An error means it changed nothing: the user gets a
// sentence, the log the full error (git's output, paths).
func writeCleanup(w http.ResponseWriter, r *http.Request, done workflow.Cleanup, err error) {
	switch {
	case errors.Is(err, home.ErrNotFound):
		writeError(w, http.StatusNotFound, "NOT_FOUND", "No such project")
	case err != nil:
		slog.Error("cleanup", "project", r.PathValue("id"), "err", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL", "Foreman couldn't read the project's repos")
	default:
		writeJSON(w, http.StatusOK, done)
	}
}
