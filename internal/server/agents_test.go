package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/brickpop/foreman/internal/home"
	"github.com/brickpop/foreman/internal/instances"
	"github.com/brickpop/foreman/internal/store"
)

type fakeAgents struct {
	list      []store.Instance
	deployed  []deployRequest
	stopped   []string
	woken     []string
	restarted []string
}

func (f *fakeAgents) Deploy(_ context.Context, team, project string, fresh bool) (store.Deployment, error) {
	switch project {
	case "busy":
		return store.Deployment{}, store.ErrActive
	case "broken":
		return store.Deployment{}, fmt.Errorf("%w: project broken has problems", instances.ErrInvalid)
	case "early":
		return store.Deployment{}, fmt.Errorf("%w: podman isn't running", instances.ErrNotReady)
	case "elsewhere":
		return store.Deployment{}, fmt.Errorf("%w: The project's codex profile isn't connected yet", instances.ErrCantRun)
	}
	f.deployed = append(f.deployed, deployRequest{team, project, fresh})
	return store.Deployment{ID: team + "@" + project, Status: store.DeploymentActive}, nil
}

// Preview: on ledger, revy's override codex isn't connected; mara runs on
// the project's and continues.
func (f *fakeAgents) Preview(_ context.Context, team, project, profile string) ([]instances.PreviewAgent, error) {
	switch {
	case team == "nope":
		return nil, fmt.Errorf("%w: team nope: no such team", instances.ErrInvalid)
	case profile == "../x":
		return nil, fmt.Errorf("%w: %q isn't a profile name", instances.ErrInvalid, profile)
	case profile == "spare":
		return []instances.PreviewAgent{{Agent: "mara", Wanted: "spare", Harness: "codex"}}, nil
	case project == "ledger":
		return []instances.PreviewAgent{
			{Agent: "mara", Wanted: "default", Harness: "claude-code", Continues: true},
			{Agent: "revy", Wanted: "codex", Harness: "codex", Why: "not-connected"},
		}, nil
	}
	return []instances.PreviewAgent{}, nil
}

func (f *fakeAgents) Stop(_ context.Context, id string) error {
	if id == "nope@x" {
		return store.ErrNotFound
	}
	f.stopped = append(f.stopped, id)
	return nil
}

func (f *fakeAgents) List(context.Context) ([]store.Instance, error) { return f.list, nil }

func (f *fakeAgents) Runnable(string) error { return nil }
func (f *fakeAgents) Switched(context.Context, string, []string) error {
	return nil
}

func withAgents(a Agents) http.Handler {
	return New(Options{Guard: openGuard{}, Home: fakeHome("/home/ceo/.foreman"), Agents: a, UI: builtUI})
}

func send(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
	return w
}

func TestInstancesAreListedWithTheirStatus(t *testing.T) {
	h := withAgents(&fakeAgents{list: []store.Instance{{ID: "mara@ledger", Status: "running", Harness: "claude-code"}}})
	var got []map[string]any
	decodeBody(t, get(t, h, "/api/instances"), &got)
	if len(got) != 1 || got[0]["id"] != "mara@ledger" || got[0]["status"] != "running" {
		t.Errorf("instances %v", got)
	}
	if _, internal := got[0]["sandboxPath"]; !internal {
		t.Error("expected the instance's fields")
	}
	empty := withAgents(&fakeAgents{list: []store.Instance{}})
	if w := get(t, empty, "/api/instances"); strings.TrimSpace(w.Body.String()) != "[]" {
		t.Errorf("no instances must be an empty list: %q", w.Body.String())
	}
}

func TestDeployAndStop(t *testing.T) {
	a := &fakeAgents{}
	h := withAgents(a)
	w := send(h, "POST", "/api/deployments", `{"team":"atlas","project":"ledger"}`)
	var dep map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &dep)
	if w.Code != http.StatusCreated || dep["id"] != "atlas@ledger" || len(a.deployed) != 1 || a.deployed[0] != (deployRequest{"atlas", "ledger", false}) {
		t.Errorf("deploy: %d %s %+v", w.Code, w.Body, a.deployed)
	}
	if w := send(h, "POST", "/api/deployments", `{"team":"orion","project":"ledger","fresh":true}`); w.Code != http.StatusCreated || a.deployed[1] != (deployRequest{"orion", "ledger", true}) {
		t.Errorf("deploy fresh: %d %+v", w.Code, a.deployed)
	}
	if w := send(h, "DELETE", "/api/deployments/atlas@ledger", ""); w.Code != http.StatusNoContent || len(a.stopped) != 1 {
		t.Errorf("stop: %d %+v", w.Code, a.stopped)
	}
}

func TestDeployErrors(t *testing.T) {
	h := withAgents(&fakeAgents{})
	for _, tc := range []struct {
		method, path, body string
		status             int
		code               string
	}{
		{"POST", "/api/deployments", `not json`, 400, "BAD_REQUEST"},
		{"POST", "/api/deployments", `{"project":"ledger"}`, 400, "BAD_REQUEST"},
		{"POST", "/api/deployments", `{"team":"atlas","project":"busy"}`, 409, "ALREADY_DEPLOYED"},
		{"POST", "/api/deployments", `{"team":"atlas","project":"broken"}`, 400, "CANT_DEPLOY"},
		{"POST", "/api/deployments", `{"team":"atlas","project":"early"}`, 409, "NOT_READY"},
		{"POST", "/api/instances/early@ledger/wake", ``, 409, "NOT_READY"},
		{"DELETE", "/api/deployments/nope@x", ``, 404, "NOT_FOUND"},
		{"POST", "/api/deployments", `{"team":"atlas","project":"elsewhere"}`, 400, "INVALID"},
		{"GET", "/api/deployments/preview?team=atlas", ``, 400, "BAD_REQUEST"},
		{"GET", "/api/deployments/preview?team=nope&project=ledger", ``, 400, "INVALID"},
	} {
		w := send(h, tc.method, tc.path, tc.body)
		var body map[string]string
		_ = json.Unmarshal(w.Body.Bytes(), &body)
		if w.Code != tc.status || body["code"] != tc.code {
			t.Errorf("%s %s %s: %d %s", tc.method, tc.path, tc.body, w.Code, w.Body)
		}
	}
}

// DeploymentsIn: atlas active on ledger, orion on billing, build on relay,
// atlas stopped on relay.
func (f *fakeAgents) DeploymentsIn(_ context.Context, status string) ([]store.Deployment, error) {
	if status == store.DeploymentStopped {
		return []store.Deployment{{ID: "atlas@relay", ProjectID: "relay", Status: status}}, nil
	}
	return []store.Deployment{
		{ID: "atlas@ledger", ProjectID: "ledger", Status: status},
		{ID: "orion@billing", ProjectID: "billing", Status: status},
		{ID: "build@relay", ProjectID: "relay", Status: status},
	}, nil
}

func TestDeploymentsAreListed(t *testing.T) {
	h := withAgents(&fakeAgents{})
	var list []map[string]any
	decodeBody(t, get(t, h, "/api/deployments"), &list)
	if len(list) != 3 || list[0]["id"] != "atlas@ledger" || list[0]["status"] != "active" {
		t.Errorf("deployments %v", list)
	}
	decodeBody(t, get(t, h, "/api/deployments?status=stopped"), &list)
	if len(list) != 1 || list[0]["id"] != "atlas@relay" {
		t.Errorf("stopped %v", list)
	}
	if w := send(h, "GET", "/api/deployments?status=gone", ""); w.Code != http.StatusBadRequest {
		t.Errorf("a bad status: %d", w.Code)
	}
}

func (f *fakeAgents) Prompt(_ context.Context, id string) (string, error) {
	if id != "mara@ledger" {
		return "", store.ErrNotFound
	}
	return "# You are Mara", nil
}

func TestInstancePrompt(t *testing.T) {
	h := withAgents(&fakeAgents{})
	var body map[string]string
	decodeBody(t, get(t, h, "/api/instances/mara@ledger/prompt"), &body)
	if body["prompt"] != "# You are Mara" {
		t.Errorf("prompt %v", body)
	}
	if w := get(t, h, "/api/instances/nobody@ledger/prompt"); w.Code != http.StatusNotFound {
		t.Errorf("unknown instance: %d", w.Code)
	}
}

func (f *fakeAgents) Wake(_ context.Context, id string) error {
	if id == "early@ledger" {
		return fmt.Errorf("%w: podman isn't running", instances.ErrNotReady)
	}
	if id != "tove@ledger" {
		return store.ErrNotFound
	}
	f.woken = append(f.woken, id)
	return nil
}

func (f *fakeAgents) Restart(_ context.Context, id string) error {
	if id != "mara@ledger" {
		return store.ErrNotFound
	}
	f.restarted = append(f.restarted, id)
	return nil
}

// Shell gives tove's command; each refusal names its own case.
func (f *fakeAgents) Shell(_ context.Context, id string) (string, error) {
	switch id {
	case "tove@ledger":
		return "podman exec -it --user 1000:1000 -w /w/tove 'abc-tove@ledger' bash", nil
	case "direct@ledger":
		return "", instances.ErrNoContainer
	case "asleep@ledger":
		return "", instances.ErrNotRunning
	case "orphan@gone":
		return "", home.ErrNotFound
	case "odd@ledger":
		return "", fmt.Errorf("%w: a quote", instances.ErrUnquotable)
	}
	return "", store.ErrNotFound
}

// The command comes back as text to copy; every case without one is refused
// with a sentence.
func TestShellCommandRoute(t *testing.T) {
	h := withAgents(&fakeAgents{})
	var got map[string]string
	decodeBody(t, get(t, h, "/api/instances/tove@ledger/shell"), &got)
	if got["command"] != "podman exec -it --user 1000:1000 -w /w/tove 'abc-tove@ledger' bash" {
		t.Errorf("command: %v", got)
	}
	for _, tc := range []struct {
		id, code string
		status   int
	}{
		{"nobody@ledger", "NOT_FOUND", http.StatusNotFound},
		{"orphan@gone", "NOT_FOUND", http.StatusNotFound}, // its project removed
		{"direct@ledger", "NO_CONTAINER", http.StatusConflict},
		{"asleep@ledger", "NOT_RUNNING", http.StatusConflict},
		{"odd@ledger", "UNQUOTABLE", http.StatusConflict},
	} {
		w := get(t, h, "/api/instances/"+tc.id+"/shell")
		var body struct{ Code, Error string }
		_ = json.Unmarshal(w.Body.Bytes(), &body)
		if w.Code != tc.status || body.Code != tc.code || !strings.HasSuffix(body.Error, ".") {
			t.Errorf("%s: %d %s; want %d %s, a sentence", tc.id, w.Code, w.Body, tc.status, tc.code)
		}
	}
}

func TestWake(t *testing.T) {
	a := &fakeAgents{}
	h := withAgents(a)
	if w := send(h, "POST", "/api/instances/tove@ledger/wake", ""); w.Code != http.StatusNoContent || len(a.woken) != 1 {
		t.Errorf("wake: %d %+v", w.Code, a.woken)
	}
	if w := send(h, "POST", "/api/instances/nobody@ledger/wake", ""); w.Code != http.StatusNotFound {
		t.Errorf("unknown instance: %d", w.Code)
	}
}

func TestRestart(t *testing.T) {
	a := &fakeAgents{}
	h := withAgents(a)
	if w := send(h, "POST", "/api/instances/mara@ledger/restart", ""); w.Code != http.StatusNoContent || len(a.restarted) != 1 || len(a.woken) != 0 {
		t.Errorf("restart: %d %+v %+v", w.Code, a.restarted, a.woken)
	}
	if w := send(h, "POST", "/api/instances/nobody@ledger/restart", ""); w.Code != http.StatusNotFound {
		t.Errorf("unknown instance: %d", w.Code)
	}
}

// The preview is one row per agent, exactly the contract's fields, and no
// path or URL; none is an empty list, never null.
func TestPreview(t *testing.T) {
	h := withAgents(&fakeAgents{})
	w := get(t, h, "/api/deployments/preview?team=atlas&project=ledger")
	want := `{"agents":[` +
		`{"agent":"mara","wanted":"default","harness":"claude-code","why":"","continues":true},` +
		`{"agent":"revy","wanted":"codex","harness":"codex","why":"not-connected","continues":false}]}`
	if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != want {
		t.Errorf("preview: %d %s", w.Code, w.Body)
	}
	// The profile the dialog picked stands for the project's.
	if w := get(t, h, "/api/deployments/preview?team=atlas&project=ledger&profile=spare"); !strings.Contains(w.Body.String(), `"wanted":"spare"`) {
		t.Errorf("with a profile: %s", w.Body)
	}
	if w := get(t, h, "/api/deployments/preview?team=atlas&project=ledger&profile=..%2Fx"); w.Code != http.StatusBadRequest {
		t.Errorf("a profile that isn't a name: %d", w.Code)
	}
	if w := get(t, h, "/api/deployments/preview?team=atlas&project=fresh"); strings.TrimSpace(w.Body.String()) != `{"agents":[]}` {
		t.Errorf("none: %s", w.Body)
	}
	if w := get(t, h, "/api/deployments/continuing?team=atlas&project=ledger"); w.Code == http.StatusOK && strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") {
		t.Errorf("the continuing route still answers: %s", w.Body)
	}
}
