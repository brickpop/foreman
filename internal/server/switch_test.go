package server

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/brickpop/foreman/internal/home"
	"github.com/brickpop/foreman/internal/instances"
	"github.com/brickpop/foreman/internal/store"
)

// switchConfig keeps ledger's profiles as home does: atlas (mara, Revy) is
// deployed on it; web has no team. Each save is logged, and returns the
// agents whose profile it changed.
type switchConfig struct {
	fakeConfig
	log *[]string
	p   map[string]*home.Project
}

func (c switchConfig) Project(id string) (home.Project, error) {
	if p, ok := c.p[id]; ok {
		return *p, nil
	}
	return home.Project{}, home.ErrNotFound
}

func (c switchConfig) SetProfile(_ context.Context, project, profile, team string, roster []string) (home.Project, []string, error) {
	p := c.p[project]
	if strings.Contains(profile, "/") {
		return home.Project{}, nil, fmt.Errorf("%w: %q is not a profile name", home.ErrInvalid, profile)
	}
	*c.log = append(*c.log, "save "+project+" "+profile)
	old := *p
	p.Profile = profile
	var switched []string
	for _, a := range roster {
		if old.ProfileOf(team, a) != p.ProfileOf(team, a) {
			switched = append(switched, a)
		}
	}
	return *p, switched, nil
}

func (c switchConfig) SetAgentProfile(_ context.Context, project, team, agent, profile string) (home.Project, []string, error) {
	p := c.p[project]
	*c.log = append(*c.log, "save "+team+"/"+agent+" "+profile)
	before := p.ProfileOf(team, agent)
	if p.AgentProfiles[team] == nil {
		p.AgentProfiles[team] = map[string]string{}
	}
	if profile == "" {
		delete(p.AgentProfiles[team], agent)
	} else {
		p.AgentProfiles[team][agent] = profile
	}
	if before == p.ProfileOf(team, agent) {
		return *p, nil, nil
	}
	return *p, []string{agent}, nil
}

// switchAgents: codex can't run here; stopping "stuck" fails.
type switchAgents struct {
	*fakeAgents
	log *[]string
}

func (a switchAgents) DeploymentsIn(_ context.Context, status string) ([]store.Deployment, error) {
	return []store.Deployment{{ID: "atlas@ledger", TeamID: "atlas", ProjectID: "ledger", Status: status}}, nil
}

func (a switchAgents) Runnable(profile string) error {
	if profile == "codex" {
		return fmt.Errorf("%w: The codex profile isn't connected yet", instances.ErrCantRun)
	}
	return nil
}

func (a switchAgents) Switched(_ context.Context, deployment string, agents []string) error {
	*a.log = append(*a.log, "stop "+deployment+" "+strings.Join(agents, ","))
	for _, agent := range agents {
		if agent == "stuck" {
			return fmt.Errorf("%w: Stuck couldn't be stopped (podman isn't answering): it runs on its old profile until it stops.", instances.ErrNotStopped)
		}
	}
	return nil
}

func switchServer() (http.Handler, *[]string) {
	log := &[]string{}
	team := home.Team{ID: "atlas", Config: home.TeamConfig{Lead: "mara", Order: []string{"mara", "revy", "stuck"},
		Agents: map[string]home.Soul{"mara": {Name: "Mara"}, "revy": {Name: "Revy"}, "stuck": {Name: "Stuck"}}}}
	c := switchConfig{fakeConfig: fakeConfig{teams: []home.Team{team}}, log: log, p: map[string]*home.Project{
		"ledger": {ID: "ledger", Profile: "default", AgentProfiles: map[string]map[string]string{"atlas": {"stuck": "work"}}},
		"web":    {ID: "web", Profile: "default", AgentProfiles: map[string]map[string]string{}},
	}}
	return New(Options{Guard: openGuard{}, Home: fakeHome("/home/ceo/.foreman"), Config: c, Agents: switchAgents{&fakeAgents{}, log}, UI: builtUI}), log
}

// An agent's profile: checked, saved, then its agent stopped, in that order;
// the roster's id is used whatever the URL's case. "" clears it, "default"
// is one; an unchanged value stops nobody.
func TestAnAgentsProfileIsSavedThenItStops(t *testing.T) {
	h, log := switchServer()
	for _, tc := range []struct{ body, path, want string }{
		{`{"profile":"work"}`, "revy", "save atlas/revy work|stop atlas@ledger revy"},
		{`{"profile":"work"}`, "REVY", "save atlas/revy work"}, // unchanged
		{`{"profile":""}`, "Revy", "save atlas/revy |stop atlas@ledger revy"},
		{`{"profile":"default"}`, "revy", "save atlas/revy default"}, // the project's is default: no switch, kept as an override
	} {
		*log = nil
		w := send(h, http.MethodPut, "/api/projects/ledger/agents/"+tc.path+"/profile", tc.body)
		if w.Code != http.StatusOK || strings.Join(*log, "|") != tc.want {
			t.Errorf("%s %s: %d %s, log %q, want %q", tc.path, tc.body, w.Code, w.Body, *log, tc.want)
		}
	}
	var p home.Project
	decodeBody(t, send(h, http.MethodPut, "/api/projects/ledger/agents/revy/profile", `{"profile":"work"}`), &p)
	if p.AgentProfiles["atlas"]["revy"] != "work" {
		t.Errorf("the answer's overrides: %v", p.AgentProfiles)
	}
}

// What can't be done is refused before anything is saved or stopped; a stop
// that fails leaves the value saved, and says who still runs on the old one.
func TestAnAgentsProfileRefusals(t *testing.T) {
	h, log := switchServer()
	for _, tc := range []struct {
		path, body string
		status     int
		want       string
	}{
		{"/api/projects/ledger/agents/revy/profile", `{"profile":"codex"}`, 400, `{"code":"INVALID","error":"The codex profile isn't connected yet (Settings → Agents → Profiles)"}`},
		{"/api/projects/ledger/agents/nobody/profile", `{"profile":"work"}`, 404, `"NOT_FOUND"`},
		{"/api/projects/ledger/agents/..%2Fx/profile", `{"profile":"work"}`, 404, `"NOT_FOUND"`},
		{"/api/projects/web/agents/revy/profile", `{"profile":"work"}`, 404, `"No team is deployed on this project"`},
		{"/api/projects/nope/agents/revy/profile", `{"profile":"work"}`, 404, `"NOT_FOUND"`},
		{"/api/projects/ledger/agents/revy/profile", `{"profile":`, 400, `"BAD_REQUEST"`},
	} {
		*log = nil
		w := send(h, http.MethodPut, tc.path, tc.body)
		if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.want) || len(*log) != 0 {
			t.Errorf("%s %s: %d %s, log %q", tc.path, tc.body, w.Code, w.Body, *log)
		}
	}
	*log = nil
	w := send(h, http.MethodPut, "/api/projects/ledger/agents/stuck/profile", `{"profile":""}`)
	if w.Code != http.StatusInternalServerError || !strings.Contains(w.Body.String(), `"code":"NOT_STOPPED"`) ||
		!strings.Contains(w.Body.String(), `Saved. Stuck couldn't be stopped (podman isn't answering): it runs on its old profile until it stops.`) ||
		strings.Join(*log, "|") != "save atlas/stuck |stop atlas@ledger stuck" {
		t.Errorf("a failed stop: %d %s, log %q", w.Code, w.Body, *log)
	}
}

// The project's profile, with a team deployed: checked, saved, then only its
// agents on it (no override) stopped. With none deployed, only the name is
// checked (home's), and nothing stops.
func TestTheProjectsProfileStopsOnlyItsAgents(t *testing.T) {
	h, log := switchServer()
	w := send(h, http.MethodPut, "/api/projects/ledger/profile", `{"profile":"work"}`)
	if w.Code != http.StatusOK || strings.Join(*log, "|") != "save ledger work|stop atlas@ledger mara,revy" {
		t.Errorf("the switch: %d %s, log %q", w.Code, w.Body, *log)
	}
	*log = nil
	if w := send(h, http.MethodPut, "/api/projects/ledger/profile", `{"profile":"codex"}`); w.Code != http.StatusBadRequest || len(*log) != 0 {
		t.Errorf("a profile that can't run: %d %s, log %q", w.Code, w.Body, *log)
	}
	if w := send(h, http.MethodPut, "/api/projects/web/profile", `{"profile":"codex"}`); w.Code != http.StatusOK || strings.Join(*log, "|") != "save web codex" {
		t.Errorf("no team deployed: %d %s, log %q", w.Code, w.Body, *log)
	}
	*log = nil
	for path, want := range map[string]int{"/api/projects/web/profile": 400, "/api/projects/nope/profile": 404} {
		if w := send(h, http.MethodPut, path, `{"profile":"../x"}`); w.Code != want || len(*log) != 0 {
			t.Errorf("%s: %d %s, log %q", path, w.Code, w.Body, *log)
		}
	}
}
