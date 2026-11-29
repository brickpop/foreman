package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/brickpop/foreman/internal/home"
	"github.com/brickpop/foreman/internal/store"
	"github.com/brickpop/foreman/internal/workflow"
)

type fakePipeline struct{}

// errBroken is a cleanup that failed before changing anything, worded as git
// words it: a path and its stderr.
var errBroken = errors.New("git worktree list: exit status 128: fatal: /home/ceo/dev/api/.git: not a git repository")

func (fakePipeline) Pipeline(_ context.Context, project string) (workflow.Pipeline, error) {
	return workflow.Pipeline{WorkItems: []store.WorkItem{{ID: "wi-1", Branch: "wt/tove/" + project}}, MergeRequests: []store.MergeRequest{}}, nil
}

// CleanUp: ledger's tove's worktree goes, with its draft only when asked.
func (fakePipeline) CleanUp(_ context.Context, project string, uncommitted bool) (workflow.Cleanup, error) {
	if project == "broken" {
		return workflow.Cleanup{}, errBroken
	}
	if project != "ledger" {
		return workflow.Cleanup{}, home.ErrNotFound
	}
	c := workflow.Cleaned{Agent: "tove", Repo: "api", What: "worktree", Branch: "wt/tove/main"}
	if uncommitted {
		c.Files = []string{"draft.txt"}
	}
	return workflow.Cleanup{Removed: []workflow.Cleaned{c}}, nil
}

// CleanupBranches and DeleteBranches: ledger has repo api.
func (fakePipeline) CleanupBranches(_ context.Context, project string) ([]workflow.CleanupBranch, error) {
	if project != "ledger" {
		return nil, home.ErrNotFound
	}
	return []workflow.CleanupBranch{{Repo: "api", Branch: "wt/ledger/tove/x", Agents: true, State: workflow.Merged}}, nil
}

func (f fakePipeline) DeleteBranches(ctx context.Context, project string, picks []workflow.BranchPick) (workflow.Cleanup, error) {
	if project == "broken" {
		return workflow.Cleanup{}, errBroken
	}
	if _, err := f.CleanupBranches(ctx, project); err != nil {
		return workflow.Cleanup{}, err
	}
	var done workflow.Cleanup
	for _, b := range picks {
		done.Removed = append(done.Removed, workflow.Cleaned{Repo: b.Repo, What: "branch", Branch: b.Branch})
	}
	return done, nil
}

// FetchRepo, PullBranch and PushBranch: ledger has repo api; tove is at
// work on it while the branch is "busy", and origin moved on for "diverged".
func (fakePipeline) FetchRepo(_ context.Context, project, repo string) (workflow.Synced, error) {
	if project != "ledger" || repo != "api" {
		return workflow.Synced{}, home.ErrNotFound
	}
	return workflow.Synced{}, nil
}

func (f fakePipeline) PullBranch(ctx context.Context, project, repo, branch string) (workflow.Synced, error) {
	switch branch {
	case "wt/ledger/tove/x":
		return workflow.Synced{}, fmt.Errorf("%w: an agent's branch", workflow.ErrInvalid)
	case "busy":
		return workflow.Synced{}, fmt.Errorf("%w: tove is running", workflow.ErrBusy)
	case "diverged":
		return workflow.Synced{}, fmt.Errorf("%w: main and origin/main each have commits of their own", workflow.ErrNotSynced)
	}
	_, err := f.FetchRepo(ctx, project, repo)
	return workflow.Synced{Pulled: 2}, err
}

func (f fakePipeline) PushBranch(ctx context.Context, project, repo, branch string) (workflow.Synced, error) {
	_, err := f.FetchRepo(ctx, project, repo)
	return workflow.Synced{}, err
}

func TestSyncWithOrigin(t *testing.T) {
	h := New(Options{Guard: openGuard{}, Home: fakeHome("/home/ceo/.foreman"), Pipeline: fakePipeline{}, UI: builtUI})
	var done workflow.Synced
	decodeBody(t, send(h, "POST", "/api/projects/ledger/repos/api/pull", `{"branch":"main"}`), &done)
	if done.Pulled != 2 {
		t.Errorf("pulled %+v", done)
	}
	for _, c := range []struct {
		method, path, body string
		code               int
		error              string
	}{
		{"POST", "/api/projects/ledger/repos/api/fetch", "", http.StatusOK, ""},
		{"POST", "/api/projects/ledger/repos/api/push", `{"branch":"main"}`, http.StatusOK, ""},
		{"POST", "/api/projects/ledger/repos/api/push", `{}`, http.StatusBadRequest, "expected {branch}"},
		{"POST", "/api/projects/ledger/repos/api/pull", `{"branch":"wt/ledger/tove/x"}`, http.StatusBadRequest, "an agent's branch"},
		{"POST", "/api/projects/ledger/repos/api/pull", `{"branch":"busy"}`, http.StatusConflict, "tove is running"},
		{"POST", "/api/projects/ledger/repos/api/pull", `{"branch":"diverged"}`, http.StatusConflict, "main and origin/main each have commits of their own"},
		{"POST", "/api/projects/ledger/repos/nope/fetch", "", http.StatusNotFound, "No such project or repo"},
	} {
		w := send(h, c.method, c.path, c.body)
		var body struct{ Error string }
		_ = json.Unmarshal(w.Body.Bytes(), &body)
		if w.Code != c.code || body.Error != c.error {
			t.Errorf("%s %s: %d %q", c.path, c.body, w.Code, body.Error)
		}
	}
}

func TestCleanupBranches(t *testing.T) {
	h := New(Options{Guard: openGuard{}, Home: fakeHome("/home/ceo/.foreman"), Pipeline: fakePipeline{}, UI: builtUI})
	var list []workflow.CleanupBranch
	decodeBody(t, get(t, h, "/api/projects/ledger/branch-cleanup"), &list)
	if len(list) != 1 || list[0].Repo != "api" || list[0].Branch != "wt/ledger/tove/x" || list[0].State != workflow.Merged {
		t.Errorf("branches %+v", list)
	}
	var done workflow.Cleanup
	decodeBody(t, send(h, "POST", "/api/projects/ledger/branch-cleanup", `{"branches":[{"repo":"api","branch":"wt/ledger/tove/x"}]}`), &done)
	if len(done.Removed) != 1 || done.Removed[0].Repo != "api" || done.Removed[0].Branch != "wt/ledger/tove/x" {
		t.Errorf("deleted %+v", done)
	}
	if w := send(h, "GET", "/api/projects/nope/branch-cleanup", ""); w.Code != http.StatusNotFound {
		t.Errorf("no such project: %d", w.Code)
	}
	if w := send(h, "POST", "/api/projects/nope/branch-cleanup", `{"branches":[]}`); w.Code != http.StatusNotFound {
		t.Errorf("delete in no such project: %d", w.Code)
	}
	for _, body := range []string{`{"branches":`, `{"branches":["wt/ledger/tove/x"]}`} {
		if w := send(h, "POST", "/api/projects/ledger/branch-cleanup", body); w.Code != http.StatusBadRequest {
			t.Errorf("%s: %d", body, w.Code)
		}
	}
	// The per-repo routes are gone: the cleanup is the project's.
	if w := send(h, "GET", "/api/projects/ledger/repos/api/branch-cleanup", ""); w.Code == http.StatusOK {
		t.Error("the per-repo route still answers")
	}
}

func TestPipeline(t *testing.T) {
	h := New(Options{Guard: openGuard{}, Home: fakeHome("/home/ceo/.foreman"), Pipeline: fakePipeline{}, UI: builtUI})
	var p struct {
		WorkItems     []store.WorkItem     `json:"workItems"`
		MergeRequests []store.MergeRequest `json:"mergeRequests"`
	}
	decodeBody(t, get(t, h, "/api/pipeline?project=ledger"), &p)
	if len(p.WorkItems) != 1 || p.WorkItems[0].Branch != "wt/tove/ledger" || p.MergeRequests == nil {
		t.Errorf("pipeline %+v", p)
	}
	if w := send(h, "GET", "/api/pipeline", ""); w.Code != http.StatusBadRequest {
		t.Errorf("without a project: %d", w.Code)
	}
	for body, files := range map[string]int{`{}`: 0, `{"uncommitted":false}`: 0, `{"uncommitted":true}`: 1} {
		var done workflow.Cleanup
		decodeBody(t, send(h, "POST", "/api/projects/ledger/cleanup", body), &done)
		if len(done.Removed) != 1 || done.Removed[0].Agent != "tove" || len(done.Removed[0].Files) != files {
			t.Errorf("cleanup with %s: %+v", body, done)
		}
	}
	for _, body := range []string{"", `{"uncommitted":"yes"}`} {
		if w := send(h, "POST", "/api/projects/ledger/cleanup", body); w.Code != http.StatusBadRequest {
			t.Errorf("cleanup with %q: %d", body, w.Code)
		}
	}
	if w := send(h, "POST", "/api/projects/nope/cleanup", "{}"); w.Code != http.StatusNotFound {
		t.Errorf("cleanup of no project: %d", w.Code)
	}
	// The CEO decides in a review: the merge request's own decisions are gone.
	for _, path := range []string{"/api/merge-requests/mr-1/merge", "/api/merge-requests/mr-1/reject"} {
		if w := send(h, "POST", path, "{}"); w.Code != http.StatusNotFound {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
}

type fakeRequests struct{}

func (fakeRequests) OpenRequests(context.Context) ([]store.Request, error) {
	return []store.Request{{ID: "req-1", Kind: "review", ReviewID: "rev-1"}}, nil
}

// Answer: req-2 is open, req-3 answered already; "?" is no answer.
func (fakeRequests) Answer(_ context.Context, id, answer string) (store.Request, error) {
	switch {
	case answer == "?":
		return store.Request{}, fmt.Errorf("%w: write an answer", workflow.ErrInvalid)
	case id != "req-2":
		return store.Request{}, workflow.ErrAnswered
	}
	return store.Request{ID: id, Status: store.RequestResolved, Answer: answer}, nil
}

// Dismiss: req-2 is open, req-1 a review, anything else closed already.
func (fakeRequests) Dismiss(_ context.Context, id string) (store.Request, error) {
	switch id {
	case "req-2":
		return store.Request{ID: id, Status: store.RequestDismissed}, nil
	case "req-1":
		return store.Request{}, fmt.Errorf("%w: a review is decided on its page", workflow.ErrInvalid)
	}
	return store.Request{}, workflow.ErrAnswered
}

func TestRequests(t *testing.T) {
	h := New(Options{Guard: openGuard{}, Home: fakeHome("/home/ceo/.foreman"), Requests: fakeRequests{}, UI: builtUI})
	var list []store.Request
	decodeBody(t, get(t, h, "/api/requests"), &list)
	if len(list) != 1 || list[0].ReviewID != "rev-1" {
		t.Errorf("requests %+v", list)
	}
	var answered store.Request
	decodeBody(t, send(h, "POST", "/api/requests/req-2/resolve", `{"answer":"Approve"}`), &answered)
	if answered.Answer != "Approve" || answered.Status != store.RequestResolved {
		t.Errorf("answered %+v", answered)
	}
	for body, code := range map[string]int{`{"answer":"?"}`: http.StatusBadRequest, `{"answer":`: http.StatusBadRequest} {
		if w := send(h, "POST", "/api/requests/req-2/resolve", body); w.Code != code {
			t.Errorf("%s: %d", body, w.Code)
		}
	}
	if w := send(h, "POST", "/api/requests/req-3/resolve", `{"answer":"Approve"}`); w.Code != http.StatusConflict {
		t.Errorf("answered already: %d", w.Code)
	}
	var dismissed store.Request
	decodeBody(t, send(h, "POST", "/api/requests/req-2/dismiss", ""), &dismissed)
	if dismissed.Status != store.RequestDismissed {
		t.Errorf("dismissed %+v", dismissed)
	}
	for id, code := range map[string]int{"req-1": http.StatusBadRequest, "req-3": http.StatusConflict} {
		if w := send(h, "POST", "/api/requests/"+id+"/dismiss", ""); w.Code != code {
			t.Errorf("dismiss %s: %d", id, w.Code)
		}
	}
}

// A cleanup that fails before changing anything is a 500 whose message is a
// sentence for the user: git's output and paths go to the log only.
func TestCleanupErrorsAreSentences(t *testing.T) {
	h := New(Options{Guard: openGuard{}, Home: fakeHome("/home/ceo/.foreman"), Pipeline: fakePipeline{}, UI: builtUI})
	for path, body := range map[string]string{
		"/api/projects/broken/cleanup":        `{}`,
		"/api/projects/broken/branch-cleanup": `{"branches":[]}`,
	} {
		w := send(h, "POST", path, body)
		var e struct{ Code, Error string }
		_ = json.Unmarshal(w.Body.Bytes(), &e)
		if w.Code != http.StatusInternalServerError || e.Code != "INTERNAL" || e.Error != "Foreman couldn't read the project's repos" {
			t.Errorf("%s: %d %+v", path, w.Code, e)
		}
	}
}
