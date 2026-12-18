package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/brickpop/foreman/internal/home"
	"github.com/brickpop/foreman/internal/instances"
	"github.com/brickpop/foreman/internal/store"
)

// The profile a project's agents run on, and an agent's override of it
// (wiki/product/features/project-team.md): each change is checked, saved,
// and then puts the agents it switched to sleep, in that order. A stop that
// fails leaves the change saved: NOT_STOPPED says which agent still runs on
// its old profile.

func switchRoutes(mux *http.ServeMux, c Config, a Agents) {
	mux.HandleFunc("PUT /api/projects/{id}/profile", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Profile string `json:"profile"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "BAD_REQUEST", "expected {profile}")
			return
		}
		project := r.PathValue("id")
		dep, team, err := deployedOn(r.Context(), c, a, project)
		if err != nil {
			writeProject(w, nil, err)
			return
		}
		// With no team deployed, the name alone is checked: the CEO may pick
		// a profile before connecting it.
		if dep.ID != "" && !runnable(w, a, req.Profile) {
			return
		}
		var roster []string
		if dep.ID != "" {
			roster = team.Config.Roster()
		}
		p, switched, err := c.SetProfile(r.Context(), project, req.Profile, dep.TeamID, roster)
		if err != nil {
			writeProject(w, p, err)
			return
		}
		writeSwitched(w, r.Context(), a, dep.ID, switched, p)
	})
	mux.HandleFunc("PUT /api/projects/{id}/agents/{agent}/profile", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Profile string `json:"profile"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "BAD_REQUEST", "expected {profile}")
			return
		}
		project := r.PathValue("id")
		dep, team, err := deployedOn(r.Context(), c, a, project)
		if err != nil {
			writeProject(w, nil, err)
			return
		}
		if dep.ID == "" {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "No team is deployed on this project")
			return
		}
		// The roster's id, never the URL's: the URL only picks one of them.
		agent := ""
		for _, id := range team.Config.Roster() {
			if strings.EqualFold(id, r.PathValue("agent")) {
				agent = id
			}
		}
		if agent == "" {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "No such agent on the deployed team")
			return
		}
		// "" clears the override, always: the project's profile then decides.
		if req.Profile != "" && !runnable(w, a, req.Profile) {
			return
		}
		p, switched, err := c.SetAgentProfile(r.Context(), project, dep.TeamID, agent, req.Profile)
		if err != nil {
			writeProject(w, p, err)
			return
		}
		writeSwitched(w, r.Context(), a, dep.ID, switched, p)
	})
}

// deployedOn is the project's active deployment and its team; a zero
// deployment when none is. home.ErrNotFound for no such project.
func deployedOn(ctx context.Context, c Config, a Agents, project string) (store.Deployment, home.Team, error) {
	if _, err := c.Project(project); err != nil {
		return store.Deployment{}, home.Team{}, err
	}
	deps, err := a.DeploymentsIn(ctx, store.DeploymentActive)
	if err != nil {
		return store.Deployment{}, home.Team{}, err
	}
	for _, d := range deps {
		if d.ProjectID == project {
			team, err := c.Team(d.TeamID)
			return d, team, err
		}
	}
	return store.Deployment{}, home.Team{}, nil
}

// runnable refuses a profile that can't run here (400 INVALID, with why), and
// reports whether it can.
func runnable(w http.ResponseWriter, a Agents, profile string) bool {
	err := a.Runnable(profile)
	switch {
	case err == nil:
		return true
	case errors.Is(err, instances.ErrCantRun):
		writeError(w, http.StatusBadRequest, "INVALID", strings.TrimPrefix(err.Error(), instances.ErrCantRun.Error()+": ")+" (Settings → Agents → Profiles)")
	default:
		writeError(w, http.StatusInternalServerError, "INTERNAL", err.Error())
	}
	return false
}

// writeSwitched puts the agents a saved change switched to sleep, then
// answers with the project: 500 NOT_STOPPED when one couldn't be stopped.
func writeSwitched(w http.ResponseWriter, ctx context.Context, a Agents, deployment string, switched []string, p home.Project) {
	if deployment != "" && len(switched) > 0 {
		err := a.Switched(ctx, deployment, switched)
		switch {
		case errors.Is(err, instances.ErrNotStopped):
			writeError(w, http.StatusInternalServerError, "NOT_STOPPED", "Saved. "+strings.TrimPrefix(err.Error(), instances.ErrNotStopped.Error()+": "))
			return
		case err != nil:
			writeError(w, http.StatusInternalServerError, "INTERNAL", "Saved, but its agents weren't stopped: "+err.Error())
			return
		}
	}
	writeJSON(w, http.StatusOK, p)
}
