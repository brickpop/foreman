package server

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/brickpop/foreman/internal/events"
	"github.com/brickpop/foreman/internal/home"
)

type fakeConfig struct {
	projects     []home.Project
	teams        []home.Team
	settings     home.SettingsFile
	instructions home.Instructions
	removed      *[]string // RemoveProject's calls, when set
}

func (f fakeConfig) Projects() []home.Project { return f.projects }
func (f fakeConfig) Project(id string) (home.Project, error) {
	for _, p := range f.projects {
		if p.ID == id {
			return p, nil
		}
	}
	return home.Project{}, home.ErrNotFound
}
func (f fakeConfig) Teams() []home.Team { return f.teams }
func (f fakeConfig) Team(id string) (home.Team, error) {
	for _, t := range f.teams {
		if t.ID == id {
			return t, nil
		}
	}
	return home.Team{}, home.ErrNotFound
}
func (f fakeConfig) Settings() home.SettingsFile { return f.settings }
func (f fakeConfig) SaveSettings(context.Context, home.Settings, string) (string, error) {
	return "", nil
}
func (f fakeConfig) Instructions() home.Instructions { return f.instructions }
func (f fakeConfig) SaveInstructions(context.Context, string, string) (home.Instructions, error) {
	return home.Instructions{}, nil
}
func (f fakeConfig) SaveTeam(context.Context, home.TeamConfig, string) (home.Team, error) {
	return home.Team{}, nil
}

// The project routes answer by name: "bad" is invalid, "taken" exists, "busy"
// is deployed; the project they return says what was called, in Problems.
// NewProject takes over "kept".
func (f fakeConfig) NewProject(_ context.Context, id, name, clone string) (home.Project, bool, error) {
	p, err := f.changed("NewProject", "", id, name+" clone="+clone)
	return p, id != "kept", err
}
func (f fakeConfig) RenameRepo(_ context.Context, project, repo, name string) (home.Project, error) {
	return f.changed("RenameRepo", project, name, repo)
}
func (f fakeConfig) RemoveProject(_ context.Context, id string, deleteHQ, deleteWorktrees bool) error {
	_, err := f.changed("RemoveProject", "", id, "")
	if err == nil && f.removed != nil {
		*f.removed = append(*f.removed, fmt.Sprint(id, " deleteHQ=", deleteHQ, " deleteWorktrees=", deleteWorktrees))
	}
	return err
}

// Browse lists /home/ceo/dev (the start folder) and below; anything else is
// outside it.
func (f fakeConfig) Browse(path, project string) (home.Folder, error) {
	if path == "" {
		path = "/home/ceo/dev"
	}
	if !strings.HasPrefix(path, "/home/ceo/dev") {
		return home.Folder{}, fmt.Errorf("%w: %s is outside /home/ceo/dev", home.ErrInvalid, path)
	}
	folder := home.Folder{Path: path, Entries: []home.FolderEntry{{Name: "app", Path: path + "/app", Repo: true}}}
	if project == "ledger" && path == "/home/ceo/dev/app" {
		folder.Added = "api"
	}
	return folder, nil
}
func (f fakeConfig) AddRepo(_ context.Context, project, name, path, def string) (home.Project, error) {
	return f.changed("AddRepo", project, name, path+" default="+def)
}
func (f fakeConfig) SetRepoDefault(_ context.Context, project, name, branch string) (home.Project, error) {
	return f.changed("SetRepoDefault", project, branch, name)
}

// RepoBranches lists a repo on master below /home/ceo/dev, as Browse does.
func (f fakeConfig) RepoBranches(_ context.Context, path string) (home.Branches, error) {
	if !strings.HasPrefix(path, "/home/ceo/dev/") {
		return home.Branches{}, fmt.Errorf("%w: %s is outside /home/ceo/dev", home.ErrInvalid, path)
	}
	return home.Branches{Branches: []string{"feature", "master"}, Current: "feature"}, nil
}
func (f fakeConfig) NewRepo(_ context.Context, project, name, path string) (home.Project, error) {
	return f.changed("NewRepo", project, name, path)
}
func (f fakeConfig) CloneRepo(_ context.Context, project, name, remote, def string) (home.Project, error) {
	return f.changed("CloneRepo", project, name, remote+" default="+def)
}
func (f fakeConfig) BringHere(_ context.Context, id string) (home.Project, error) {
	return f.changed("BringHere", id, "", "")
}
func (f fakeConfig) CloneMissingRepo(_ context.Context, project, name string) (home.Project, error) {
	return f.changed("CloneMissingRepo", project, name, "")
}
func (f fakeConfig) LocateRepo(_ context.Context, project, name, path string) (home.Project, error) {
	return f.changed("LocateRepo", project, name, path)
}
func (f fakeConfig) RemoveRepo(_ context.Context, project, name string) (home.Project, error) {
	return f.changed("RemoveRepo", project, name, "")
}
func (f fakeConfig) SetProfile(_ context.Context, project, profile, _ string, _ []string) (home.Project, []string, error) {
	p, err := f.changed("SetProfile", project, profile, "")
	return p, nil, err
}
func (f fakeConfig) SetAgentProfile(_ context.Context, project, _, agent, profile string) (home.Project, []string, error) {
	p, err := f.changed("SetAgentProfile", project, profile, agent)
	return p, nil, err
}
func (f fakeConfig) SetName(_ context.Context, project, name string) (home.Project, error) {
	return f.changed("SetName", project, name, "")
}
func (f fakeConfig) SetHidden(_ context.Context, project string, hidden bool) (home.Project, error) {
	return f.changed("SetHidden", project, fmt.Sprint(hidden), "")
}

// An HQ from before the scaffold: its wiki.toml is missing.
func (f fakeConfig) Missing(project string) ([]home.Missing, error) {
	if project == "ledger" {
		return []home.Missing{{File: "wiki.toml", Required: true}}, nil
	}
	return nil, home.ErrNotFound
}
func (f fakeConfig) Scaffold(_ context.Context, project string) error {
	_, err := f.Missing(project)
	return err
}
func (f fakeConfig) changed(call, project, name, path string) (home.Project, error) {
	if project != "" && project != "ledger" {
		return home.Project{}, home.ErrNotFound
	}
	switch name {
	case "bad":
		return home.Project{}, fmt.Errorf("%w: a repo name is lowercase", home.ErrInvalid)
	case "taken":
		return home.Project{}, fmt.Errorf("%w: ledger has a repo taken already", home.ErrExists)
	case "busy":
		return home.Project{}, fmt.Errorf("%w: stop the team on ledger before removing busy", home.ErrDeployed)
	case "bad-name":
		return home.Project{}, &home.FieldError{Field: "name", Err: fmt.Errorf("%w: A name is one line.", home.ErrInvalid)}
	case "taken-name":
		return home.Project{}, &home.FieldError{Field: "name", Err: fmt.Errorf("%w: Another repo shows as “Web” already: pick another name.", home.ErrExists)}
	case "bad-id":
		return home.Project{}, &home.FieldError{Field: "id", Err: fmt.Errorf("%w: A project id is lowercase letters.", home.ErrInvalid)}
	}
	return home.Project{ID: project, Problems: []string{call, name, path}}, nil
}

var config = fakeConfig{
	projects:     []home.Project{{ID: "ledger", Repos: []home.Repo{{ID: "ledger-api", Name: "Ledger API", Path: "/home/ceo/dev/ledger-api"}}, Version: "v1", Problems: []string{"checks: x"}}},
	teams:        []home.Team{{ID: "atlas", Config: home.TeamConfig{Name: "Atlas"}}},
	settings:     home.SettingsFile{Settings: home.DefaultSettings(), Version: "v2"},
	instructions: home.Instructions{Text: "Answer in Catalan.\n", Version: "v4"},
}

func withConfig(bus Events) http.Handler {
	return New(Options{Guard: openGuard{}, Home: fakeHome("/home/ceo/.foreman"), Config: config, Events: bus, UI: builtUI})
}

func decodeBody(t *testing.T, w *httptest.ResponseRecorder, v any) {
	t.Helper()
	if w.Code != http.StatusOK && w.Code != http.StatusCreated {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	if err := json.Unmarshal(w.Body.Bytes(), v); err != nil {
		t.Fatalf("%v: %s", err, w.Body)
	}
}

func TestConfigEndpoints(t *testing.T) {
	h := withConfig(events.New())
	var projects []map[string]any
	decodeBody(t, get(t, h, "/api/projects"), &projects)
	if len(projects) != 1 || projects[0]["id"] != "ledger" || projects[0]["version"] != "v1" || projects[0]["problems"] == nil {
		t.Errorf("projects %v", projects)
	}
	// A repo is {id, name, …}, as a project is: agents get the id only.
	if repos := projects[0]["repos"].([]any); len(repos) != 1 || !reflect.DeepEqual(repos[0], map[string]any{
		"id": "ledger-api", "name": "Ledger API", "path": "/home/ceo/dev/ledger-api", "defaultBranch": "", "remote": "", "problem": "",
	}) {
		t.Errorf("repos %v", repos)
	}
	var team map[string]any
	decodeBody(t, get(t, h, "/api/teams/atlas"), &team)
	if team["config"].(map[string]any)["name"] != "Atlas" {
		t.Errorf("team %v", team)
	}
	var settings map[string]any
	decodeBody(t, get(t, h, "/api/settings"), &settings)
	if settings["version"] != "v2" || settings["settings"].(map[string]any)["port"] != float64(8888) {
		t.Errorf("settings %v", settings)
	}
	var teams []any
	decodeBody(t, get(t, h, "/api/teams"), &teams)
	if len(teams) != 1 {
		t.Errorf("teams %v", teams)
	}
}

func TestUnknownIdsAre404InTheErrorFormat(t *testing.T) {
	h := withConfig(events.New())
	for _, path := range []string{"/api/projects/nope", "/api/teams/nope"} {
		w := get(t, h, path)
		var body map[string]string
		_ = json.Unmarshal(w.Body.Bytes(), &body)
		if w.Code != http.StatusNotFound || body["code"] != "NOT_FOUND" || body["error"] == "" {
			t.Errorf("%s: %d %s", path, w.Code, w.Body)
		}
	}
}

// readEvent reads the data of one server-sent event, skipping comments.
func readEvent(t *testing.T, r *bufio.Reader) string {
	t.Helper()
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			t.Fatalf("stream ended: %v", err)
		}
		if data, ok := strings.CutPrefix(strings.TrimRight(line, "\n"), "data: "); ok {
			return data
		}
	}
}

func TestEventsStreamWhatIsPublished(t *testing.T) {
	bus := events.New()
	srv := httptest.NewServer(withConfig(bus))
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Errorf("Content-Type %q", ct)
	}
	r := bufio.NewReader(resp.Body)
	if line, _ := r.ReadString('\n'); !strings.HasPrefix(line, ":") {
		t.Fatalf("first line %q: the stream must open at once", line)
	}
	bus.Publish(events.Event{Type: "config.changed", Data: home.Change{Kind: "team", ID: "atlas", Version: "v3"}})
	if data := readEvent(t, r); data != `{"type":"config.changed","data":{"object":"team","id":"atlas","version":"v3"}}` {
		t.Errorf("got %s", data)
	}
}

// endedSubscription is a bus that has already dropped its subscriber, as it
// does with one that fell behind.
type endedSubscription struct{}

func (endedSubscription) Subscribe() (<-chan events.Event, func()) {
	ch := make(chan events.Event)
	close(ch)
	return ch, func() {}
}

// When the bus drops the subscription, the stream ends, so the browser
// reconnects and refetches.
func TestEventsStreamEndsWithItsSubscription(t *testing.T) {
	srv := httptest.NewServer(withConfig(endedSubscription{}))
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	done := make(chan struct{})
	go func() { _, _ = io.Copy(io.Discard, resp.Body); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("the stream outlived its subscription")
	}
}

func TestPromptTemplateOfAnAgent(t *testing.T) {
	c := config
	c.teams = []home.Team{{ID: "atlas", Config: home.TeamConfig{
		Name: "Atlas", Lead: "mara", Agents: map[string]home.Soul{"mara": {Name: "Mara", Role: "team_lead"}},
	}}}
	h := New(Options{Guard: openGuard{}, Home: fakeHome("/home/ceo/.foreman"), Config: c, UI: builtUI})
	var body map[string]string
	decodeBody(t, get(t, h, "/api/teams/atlas/agents/mara/prompt"), &body)
	if !strings.Contains(body["prompt"], "Project: {project}\n") || !strings.Contains(body["prompt"], "{hq}/backlog/index.md") || !strings.Contains(body["prompt"], "Answer in Catalan.") {
		t.Errorf("template %q", body["prompt"])
	}
	for _, path := range []string{"/api/teams/atlas/agents/ghost/prompt", "/api/teams/nope/agents/mara/prompt"} {
		if w := get(t, h, path); w.Code != http.StatusNotFound {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
}

// savingConfig is a config whose settings and instructions can be saved.
type savingConfig struct {
	fakeConfig
	saved        *home.Settings
	team         *home.TeamConfig
	instructions *string
	refuse       error
}

func (s savingConfig) SaveInstructions(_ context.Context, text, version string) (home.Instructions, error) {
	if s.refuse != nil {
		return home.Instructions{}, s.refuse
	}
	*s.instructions = text
	return home.Instructions{Text: text, Version: "v5"}, nil
}

// The instructions save as typed, an empty text included; a stale version
// is a conflict, and a body without the text is refused, never read as
// clearing them.
func TestSaveInstructions(t *testing.T) {
	var saved string
	h := New(Options{Guard: openGuard{}, Home: fakeHome("/home/ceo/.foreman"), Config: savingConfig{fakeConfig: config, instructions: &saved}, UI: builtUI})
	var got home.Instructions
	decodeBody(t, get(t, h, "/api/instructions"), &got)
	if got != config.instructions {
		t.Errorf("read %+v", got)
	}
	for _, text := range []string{"# Rules\n\nBe brief.\n", ""} {
		body, _ := json.Marshal(map[string]string{"text": text, "version": "v4"})
		w := send(h, "PUT", "/api/instructions", string(body))
		if decodeBody(t, w, &got); w.Code != http.StatusOK || saved != text || got.Version != "v5" {
			t.Errorf("save %q: %d %+v, saved %q", text, w.Code, got, saved)
		}
	}
	saved = "kept"
	if w := send(h, "PUT", "/api/instructions", `{"version":"v4"}`); w.Code != http.StatusBadRequest || saved != "kept" {
		t.Errorf("no text: %d", w.Code)
	}
	h = New(Options{Guard: openGuard{}, Home: fakeHome("/home/ceo/.foreman"), Config: savingConfig{fakeConfig: config, refuse: home.ErrConflict}, UI: builtUI})
	if w := send(h, "PUT", "/api/instructions", `{"text":"x","version":"v1"}`); w.Code != http.StatusConflict {
		t.Errorf("stale: %d %s", w.Code, w.Body)
	}
}

// SaveTeam records what it was given, as the home would save it.
func (s savingConfig) SaveTeam(_ context.Context, c home.TeamConfig, version string) (home.Team, error) {
	if s.refuse != nil {
		return home.Team{}, s.refuse
	}
	*s.team = c
	return home.Team{ID: c.Team, Config: c, Version: "v4"}, nil
}

func (s savingConfig) SaveSettings(_ context.Context, v home.Settings, version string) (string, error) {
	if s.refuse != nil {
		return "", s.refuse
	}
	*s.saved = v
	return "v3", nil
}

func TestSaveSettings(t *testing.T) {
	var saved home.Settings
	h := New(Options{Guard: openGuard{}, Home: fakeHome("/home/ceo/.foreman"), Config: savingConfig{fakeConfig: config, saved: &saved}, UI: builtUI})
	w := send(h, "PUT", "/api/settings", `{"settings":{"maxSessions":4,"port":8888},"version":"v2"}`)
	if w.Code != http.StatusOK || saved.MaxSessions != 4 {
		t.Errorf("save: %d %s %+v", w.Code, w.Body, saved)
	}
	for _, tc := range []struct {
		refuse error
		status int
	}{
		{home.ErrConflict, http.StatusConflict},
		{&home.InvalidError{Problems: []string{"port: 0 is not a port"}}, http.StatusBadRequest},
	} {
		h := New(Options{Guard: openGuard{}, Home: fakeHome("/home/ceo/.foreman"), Config: savingConfig{fakeConfig: config, saved: &saved, refuse: tc.refuse}, UI: builtUI})
		if w := send(h, "PUT", "/api/settings", `{"settings":{},"version":"v2"}`); w.Code != tc.status {
			t.Errorf("%v: %d %s", tc.refuse, w.Code, w.Body)
		}
	}
	if w := send(h, "PUT", "/api/settings", `nope`); w.Code != http.StatusBadRequest {
		t.Errorf("bad body: %d", w.Code)
	}
}

func TestSaveSoul(t *testing.T) {
	agents := map[string]home.Soul{"mara": {Name: "Mara"}, "tove": {Name: "Tove"}}
	c := fakeConfig{teams: []home.Team{{ID: "atlas", Config: home.TeamConfig{Team: "atlas", Agents: agents, Order: []string{"tove", "mara"}}}}}
	var team home.TeamConfig
	h := New(Options{Guard: openGuard{}, Home: fakeHome("/home/ceo/.foreman"), Config: savingConfig{fakeConfig: c, team: &team}, UI: builtUI})

	w := send(h, "PUT", "/api/teams/atlas/agents/tove", `{"soul":{"name":"Tove","personality":"Careful."},"version":"v3"}`)
	if w.Code != http.StatusOK || team.Agents["tove"].Personality != "Careful." || team.Agents["mara"].Name != "Mara" {
		t.Fatalf("save: %d %s %+v", w.Code, w.Body, team)
	}
	if strings.Join(team.Order, ",") != "tove,mara" {
		t.Errorf("the roster order was lost: %v", team.Order)
	}
	// The home's own team is never changed in place.
	if agents["tove"].Personality != "" {
		t.Error("the loaded team was changed before the save")
	}

	for path, status := range map[string]int{
		"/api/teams/atlas/agents/nobody": http.StatusNotFound,
		"/api/teams/orion/agents/tove":   http.StatusNotFound,
	} {
		if w := send(h, "PUT", path, `{"soul":{},"version":"v3"}`); w.Code != status {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
	if w := send(h, "PUT", "/api/teams/atlas/agents/tove", `nope`); w.Code != http.StatusBadRequest {
		t.Errorf("bad body: %d", w.Code)
	}
	for _, tc := range []struct {
		refuse error
		status int
	}{
		{home.ErrConflict, http.StatusConflict},
		{&home.InvalidError{Problems: []string{"agents.tove.name: required"}}, http.StatusBadRequest},
	} {
		h := New(Options{Guard: openGuard{}, Home: fakeHome("/home/ceo/.foreman"), Config: savingConfig{fakeConfig: c, team: &team, refuse: tc.refuse}, UI: builtUI})
		if w := send(h, "PUT", "/api/teams/atlas/agents/tove", `{"soul":{},"version":"v3"}`); w.Code != tc.status {
			t.Errorf("%v: %d %s", tc.refuse, w.Code, w.Body)
		}
	}
}

func TestProjectRoutes(t *testing.T) {
	h := withConfig(events.New())
	send := func(method, path, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		return w
	}
	for _, tc := range []struct {
		method, path, body string
		call               []string
	}{
		{http.MethodPost, "/api/projects", `{"id":"aragon"}`, []string{"NewProject", "aragon", " clone="}},
		{http.MethodPost, "/api/projects", `{"id":"aragon","name":"Aragon · DAO"}`, []string{"NewProject", "aragon", "Aragon · DAO clone="}},
		{http.MethodPost, "/api/projects/ledger/repos", `{"name":"web","path":"/home/ceo/dev/web"}`, []string{"AddRepo", "web", "/home/ceo/dev/web default="}},
		{http.MethodPost, "/api/projects/ledger/repos", `{"name":"web","path":"/home/ceo/dev/web","defaultBranch":"master"}`, []string{"AddRepo", "web", "/home/ceo/dev/web default=master"}},
		{http.MethodPut, "/api/projects/ledger/repos/web/default", `{"branch":"master"}`, []string{"SetRepoDefault", "master", "web"}},
		{http.MethodPost, "/api/projects/ledger/repos", `{"name":"web","path":"/home/ceo/dev/web","new":true}`, []string{"NewRepo", "web", "/home/ceo/dev/web"}},
		{http.MethodPut, "/api/projects/ledger/repos/web", `{"path":"/home/ceo/src/web"}`, []string{"LocateRepo", "web", "/home/ceo/src/web"}},
		{http.MethodPost, "/api/projects/ledger/repos", `{"name":"web","clone":"git@github.com:me/web.git","defaultBranch":"trunk"}`, []string{"CloneRepo", "web", "git@github.com:me/web.git default=trunk"}},
		{http.MethodPut, "/api/projects/ledger/repos/web", `{"clone":true}`, []string{"CloneMissingRepo", "web", ""}},
		{http.MethodPost, "/api/projects/ledger/bring", ``, []string{"BringHere", "", ""}},
		{http.MethodDelete, "/api/projects/ledger/repos/web", ``, []string{"RemoveRepo", "web", ""}},
		{http.MethodPut, "/api/projects/ledger/name", `{"name":"Ledger v2"}`, []string{"SetName", "Ledger v2", ""}},
		{http.MethodPut, "/api/projects/ledger/name", `{"name":""}`, []string{"SetName", "", ""}},
		{http.MethodPut, "/api/projects/ledger/hidden", `{"hidden":true}`, []string{"SetHidden", "true", ""}},
		{http.MethodPut, "/api/projects/ledger/hidden", `{"hidden":false}`, []string{"SetHidden", "false", ""}},
		{http.MethodPost, "/api/projects", `{"id":"aragon","clone":"git@github.com:aragon/project.git"}`, []string{"NewProject", "aragon", " clone=git@github.com:aragon/project.git"}},
		{http.MethodPut, "/api/projects/ledger/repos/web/name", `{"name":"site"}`, []string{"RenameRepo", "site", "web"}},
	} {
		var p home.Project
		decodeBody(t, send(tc.method, tc.path, tc.body), &p)
		if strings.Join(p.Problems, "|") != strings.Join(tc.call, "|") {
			t.Errorf("%s %s: called %v, want %v", tc.method, tc.path, p.Problems, tc.call)
		}
	}
	// A new HQ is created (201); one left there is taken over (200).
	for name, status := range map[string]int{"aragon": http.StatusCreated, "kept": http.StatusOK} {
		if w := send(http.MethodPost, "/api/projects", `{"id":"`+name+`"}`); w.Code != status {
			t.Errorf("new project %s: %d, want %d", name, w.Code, status)
		}
	}
	// What an HQ lacks, and creating it.
	var missing []home.Missing
	decodeBody(t, get(t, h, "/api/projects/ledger/scaffold"), &missing)
	if len(missing) != 1 || missing[0].File != "wiki.toml" || !missing[0].Required {
		t.Errorf("missing %v", missing)
	}
	if w := send(http.MethodPost, "/api/projects/ledger/scaffold", ""); w.Code != http.StatusOK {
		t.Errorf("scaffold: %d %s", w.Code, w.Body)
	}
	for _, w := range []*httptest.ResponseRecorder{get(t, h, "/api/projects/nope/scaffold"), send(http.MethodPost, "/api/projects/nope/scaffold", "")} {
		if w.Code != http.StatusNotFound {
			t.Errorf("an unknown project's scaffold: %d %s", w.Code, w.Body)
		}
	}
	for _, tc := range []struct {
		method, path, body string
		status             int
		want               string
	}{
		{http.MethodPost, "/api/projects", `{"id":"bad"}`, http.StatusBadRequest, `{"code":"INVALID","error":"a repo name is lowercase"}`},
		{http.MethodPost, "/api/projects/ledger/repos", `{"name":"taken","path":"/x"}`, http.StatusConflict, `{"code":"EXISTS","error":"ledger has a repo taken already"}`},
		{http.MethodDelete, "/api/projects/ledger/repos/busy", ``, http.StatusConflict, `{"code":"DEPLOYED","error":"stop the team on ledger before removing busy"}`},
		{http.MethodPost, "/api/projects/nope/repos", `{"name":"x","path":"/x"}`, http.StatusNotFound, `"NOT_FOUND"`},
		{http.MethodPost, "/api/projects/nope/bring", ``, http.StatusNotFound, `"NOT_FOUND"`},
		{http.MethodPost, "/api/projects", `not json`, http.StatusBadRequest, `"BAD_REQUEST"`},
		{http.MethodPut, "/api/projects/ledger/repos/web", `{"path":`, http.StatusBadRequest, `"BAD_REQUEST"`},
		{http.MethodGet, "/api/candidates", ``, http.StatusNotFound, `"NOT_FOUND"`},
		{http.MethodPut, "/api/projects/ledger/repos/web/name", `{"name":"busy"}`, http.StatusConflict, `"DEPLOYED"`},
		{http.MethodDelete, "/api/projects/busy", ``, http.StatusConflict, `{"code":"DEPLOYED","error":"stop the team on ledger before removing busy"}`},
		{http.MethodGet, "/api/folders?path=/etc", ``, http.StatusBadRequest, `{"code":"INVALID","error":"/etc is outside /home/ceo/dev"}`},
		{http.MethodGet, "/api/folders/branches?path=/etc", ``, http.StatusBadRequest, `{"code":"INVALID","error":"/etc is outside /home/ceo/dev"}`},
		{http.MethodPut, "/api/projects/ledger/repos/web/default", `nope`, http.StatusBadRequest, `"BAD_REQUEST"`},
		{http.MethodPut, "/api/projects/ledger/hidden", `{}`, http.StatusBadRequest, `"BAD_REQUEST"`}, // never a missing field read as false
		{http.MethodPut, "/api/projects/ledger/name", `{}`, http.StatusBadRequest, `"BAD_REQUEST"`},   // never a missing field read as clearing it
		{http.MethodPut, "/api/projects/nope/name", `{"name":"x"}`, http.StatusNotFound, `"NOT_FOUND"`},
		{http.MethodPut, "/api/projects/nope/hidden", `{"hidden":true}`, http.StatusNotFound, `"NOT_FOUND"`},
		{http.MethodPost, "/api/projects/ledger/migrate", `{"workspace":"/w"}`, http.StatusNotFound, ``}, // gone with workspaces
		{http.MethodGet, "/api/folders/workspace?name=x", ``, http.StatusNotFound, ``},
		{http.MethodGet, "/api/preferences", ``, http.StatusNotFound, ``}, // merged into the settings
	} {
		if w := send(tc.method, tc.path, tc.body); w.Code != tc.status || !strings.Contains(w.Body.String(), tc.want) {
			t.Errorf("%s %s %s: %d %s", tc.method, tc.path, tc.body, w.Code, w.Body)
		}
	}
}

// A refusal of a name or an id says which request field it is about
// (details.field), on every project and repo endpoint that takes one; every
// other refusal has no details.
func TestNameRefusalsCarryTheirField(t *testing.T) {
	h := withConfig(events.New())
	type answer struct {
		Code    string
		Error   string
		Details *struct{ Field string }
	}
	for _, tc := range []struct {
		method, path, body string
		status             int
		field              string // "": no details
	}{
		{http.MethodPost, "/api/projects", `{"id":"bad-id"}`, http.StatusBadRequest, "id"},
		{http.MethodPut, "/api/projects/ledger/name", `{"name":"bad-name"}`, http.StatusBadRequest, "name"},
		{http.MethodPut, "/api/projects/ledger/name", `{"name":"taken-name"}`, http.StatusConflict, "name"},
		{http.MethodPost, "/api/projects/ledger/repos", `{"name":"bad-name","path":"/home/ceo/dev/web"}`, http.StatusBadRequest, "name"},
		{http.MethodPost, "/api/projects/ledger/repos", `{"name":"taken-name","path":"/home/ceo/dev/web"}`, http.StatusConflict, "name"},
		{http.MethodPost, "/api/projects/ledger/repos", `{"name":"taken-name","path":"/home/ceo/dev/web","new":true}`, http.StatusConflict, "name"},
		{http.MethodPost, "/api/projects/ledger/repos", `{"name":"taken-name","clone":"git@github.com:me/web.git"}`, http.StatusConflict, "name"},
		{http.MethodPut, "/api/projects/ledger/repos/web/name", `{"name":"bad-name"}`, http.StatusBadRequest, "name"},
		// Not about a field: no details.
		{http.MethodPost, "/api/projects/ledger/repos", `{"name":"bad","path":"/x"}`, http.StatusBadRequest, ""},
		{http.MethodPost, "/api/projects/ledger/repos", `{"name":"taken","path":"/x"}`, http.StatusConflict, ""},
		{http.MethodPut, "/api/projects/ledger/repos/web/name", `{"name":"busy"}`, http.StatusConflict, ""},
		{http.MethodPut, "/api/projects/nope/name", `{"name":"x"}`, http.StatusNotFound, ""},
	} {
		w := send(h, tc.method, tc.path, tc.body)
		var a answer
		_ = json.Unmarshal(w.Body.Bytes(), &a)
		got := ""
		if a.Details != nil {
			got = a.Details.Field
		}
		if w.Code != tc.status || got != tc.field || (tc.field == "" && strings.Contains(w.Body.String(), "details")) {
			t.Errorf("%s %s %s: %d %s, want %d with field %q", tc.method, tc.path, tc.body, w.Code, w.Body, tc.status, tc.field)
		}
	}
}

// Removing a project answers 204, its HQ and its agents' worktrees deleted
// only when asked; the browser lists a folder, the start folder when none is
// given.
func TestRemoveProjectAndBrowseRoutes(t *testing.T) {
	var removed []string
	c := config
	c.removed = &removed
	h := New(Options{Guard: openGuard{}, Home: fakeHome("/home/ceo/.foreman"), Config: c, UI: builtUI})
	for _, path := range []string{"/api/projects/ledger", "/api/projects/relay?deleteHQ=true", "/api/projects/books?deleteWorktrees=true"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, path, nil))
		if w.Code != http.StatusNoContent {
			t.Errorf("DELETE %s: %d %s", path, w.Code, w.Body)
		}
	}
	if strings.Join(removed, ", ") != "ledger deleteHQ=false deleteWorktrees=false, relay deleteHQ=true deleteWorktrees=false, books deleteHQ=false deleteWorktrees=true" {
		t.Errorf("removed %v", removed)
	}
	for path, want := range map[string]string{"/api/folders": "/home/ceo/dev", "/api/folders?path=/home/ceo/dev/aragon": "/home/ceo/dev/aragon"} {
		var f home.Folder
		decodeBody(t, get(t, h, path), &f)
		if f.Path != want || len(f.Entries) != 1 || !f.Entries[0].Repo {
			t.Errorf("%s: %+v", path, f)
		}
	}
	var added home.Folder
	if decodeBody(t, get(t, h, "/api/folders?path=/home/ceo/dev/app&project=ledger"), &added); added.Added != "api" {
		t.Errorf("for a project: %+v", added)
	}
	var b home.Branches
	decodeBody(t, get(t, h, "/api/folders/branches?path=/home/ceo/dev/poc"), &b)
	if len(b.Branches) != 2 || b.Current != "feature" {
		t.Errorf("branches: %+v", b)
	}
}
