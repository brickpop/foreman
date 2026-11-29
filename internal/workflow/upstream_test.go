package workflow

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/brickpop/foreman/internal/home"
	"github.com/brickpop/foreman/internal/store"
)

// withOrigin gives ledger's api an origin (a bare clone), and returns a
// second clone of it: another machine pushing there.
func (f *fixture) withOrigin() (other string) {
	f.t.Helper()
	api := filepath.Join(f.root, "ledger", "api")
	origin := filepath.Join(f.t.TempDir(), "api.git")
	f.git(api, "clone", "--quiet", "--bare", api, origin)
	f.git(api, "remote", "add", "origin", origin)
	f.git(api, "fetch", "--quiet", "origin")
	other = filepath.Join(f.t.TempDir(), "other")
	f.git(api, "clone", "--quiet", origin, other)
	return other
}

// commitAt commits a new file in dir, as someone else, and returns its hash.
func (f *fixture) commitAt(dir, file string) string {
	f.t.Helper()
	writeFile(f.t, filepath.Join(dir, file), file+"\n")
	f.git(dir, "add", file)
	f.git(dir, "-c", "user.name=CEO", "-c", "user.email=ceo@example.com", "commit", "--quiet", "-m", "add "+file)
	return f.git(dir, "rev-parse", "HEAD")
}

func (f *fixture) running(statuses map[string]string) {
	f.teams.instances = nil
	for agent, status := range statuses {
		f.teams.instances = append(f.teams.instances, store.Instance{ID: agent + "@ledger", DeploymentID: "atlas@ledger", AgentID: agent, Status: status})
	}
}

// A pull of the default branch, the team idle: a fast-forward, the idle
// desks follow it, and the lead is told.
func TestPullDefaultBranch(t *testing.T) {
	f := newFixture(t)
	other := f.withOrigin()
	desk := f.wt("tove", "api")
	f.git(desk, "switch", "--quiet", "--detach", "main")
	f.commitAt(other, "one.md")
	head := f.commitAt(other, "two.md")
	f.git(other, "push", "--quiet", "origin", "main")
	f.running(map[string]string{"mara": "idle", "tove": "asleep"})

	got, err := f.w.PullBranch(ctx, "ledger", "api", "main")
	if err != nil || got.Pulled != 2 {
		t.Fatalf("pull: %+v, %v", got, err)
	}
	api := filepath.Join(f.root, "ledger", "api")
	if at := f.git(api, "rev-parse", "main"); at != head {
		t.Errorf("main at %s, want %s", at, head)
	}
	if at := f.git(desk, "rev-parse", "HEAD"); at != head {
		t.Errorf("the idle desk stayed at %s", at)
	}
	if len(f.m.sent) != 1 || f.m.sent[0].ToInstance != "mara@ledger" || !strings.Contains(f.m.sent[0].Body, "pulled main from origin in api: 2 new commits") {
		t.Errorf("told %+v", f.m.sent)
	}

	// Nothing new: nothing said.
	if got, err := f.w.PullBranch(ctx, "ledger", "api", "main"); err != nil || got.Pulled != 0 || len(f.m.sent) != 1 {
		t.Errorf("again: %+v, %v, %d sent", got, err, len(f.m.sent))
	}
}

// Another branch of the CEO's moves alone: no desk, no lead told.
func TestPullAnotherBranchTellsNobody(t *testing.T) {
	f := newFixture(t)
	other := f.withOrigin()
	f.git(other, "switch", "--quiet", "-c", "release")
	f.commitAt(other, "r.md")
	f.git(other, "push", "--quiet", "origin", "release")
	api := filepath.Join(f.root, "ledger", "api")
	f.git(api, "branch", "release")
	if got, err := f.w.PullBranch(ctx, "ledger", "api", "release"); err != nil || got.Pulled != 1 {
		t.Fatalf("pull: %+v, %v", got, err)
	}
	if len(f.m.sent) != 0 {
		t.Errorf("told %+v", f.m.sent)
	}
}

// A pull waits while an agent of the project is at work; idle, asleep and
// stopped ones don't count.
func TestPullWaitsForTheTeam(t *testing.T) {
	f := newFixture(t)
	f.withOrigin()
	for _, status := range []string{"running", "starting", "queued", "awaiting"} {
		f.running(map[string]string{"mara": "idle", "tove": status})
		if _, err := f.w.PullBranch(ctx, "ledger", "api", "main"); !errors.Is(err, ErrBusy) || !strings.Contains(err.Error(), "tove is "+status) {
			t.Errorf("tove %s: %v", status, err)
		}
	}
	f.running(map[string]string{"mara": "idle", "tove": "stopped"})
	if _, err := f.w.PullBranch(ctx, "ledger", "api", "main"); err != nil {
		t.Errorf("idle team: %v", err)
	}
	// Push and fetch don't move what agents start from: no wait.
	f.running(map[string]string{"tove": "running"})
	if _, err := f.w.PushBranch(ctx, "ledger", "api", "main"); err != nil {
		t.Errorf("push while at work: %v", err)
	}
	if _, err := f.w.FetchRepo(ctx, "ledger", "api"); err != nil {
		t.Errorf("fetch while at work: %v", err)
	}
}

// Only the CEO's branches: an agent's is refused, pulled or pushed.
func TestSyncRefusesAgentBranches(t *testing.T) {
	f := newFixture(t)
	f.withOrigin()
	for _, branch := range []string{"wt/ledger/tove/main", "lead/ledger/atlas/integration"} {
		if _, err := f.w.PullBranch(ctx, "ledger", "api", branch); !errors.Is(err, ErrInvalid) {
			t.Errorf("pull %s: %v", branch, err)
		}
		if _, err := f.w.PushBranch(ctx, "ledger", "api", branch); !errors.Is(err, ErrInvalid) {
			t.Errorf("push %s: %v", branch, err)
		}
	}
	if _, err := f.w.PushBranch(ctx, "ledger", "nope", "main"); !errors.Is(err, home.ErrNotFound) {
		t.Errorf("no such repo: %v", err)
	}
}

// Push sends the branch, never forcing; diverged, a pull refuses and makes
// no merge.
func TestPushAndDiverged(t *testing.T) {
	f := newFixture(t)
	other := f.withOrigin()
	api := filepath.Join(f.root, "ledger", "api")
	ours := f.commitAt(api, "ours.md")
	if _, err := f.w.PushBranch(ctx, "ledger", "api", "main"); err != nil {
		t.Fatal(err)
	}
	f.git(other, "pull", "--quiet", "--ff-only")
	if at := f.git(other, "rev-parse", "HEAD"); at != ours {
		t.Errorf("origin has %s, want %s", at, ours)
	}
	f.commitAt(other, "theirs.md")
	f.git(other, "push", "--quiet", "origin", "main")
	mine := f.commitAt(api, "mine.md")
	if _, err := f.w.PushBranch(ctx, "ledger", "api", "main"); !errors.Is(err, ErrNotSynced) {
		t.Errorf("push over origin's commits: %v", err)
	}
	if _, err := f.w.PullBranch(ctx, "ledger", "api", "main"); !errors.Is(err, ErrNotSynced) || !strings.Contains(err.Error(), "each have commits of their own") {
		t.Errorf("diverged: %v", err)
	}
	if at := f.git(api, "rev-parse", "main"); at != mine {
		t.Errorf("main moved to %s", at)
	}
}

// git's refusal never shows the secret an origin's URL holds.
func TestSyncHidesTheOriginsSecret(t *testing.T) {
	f := newFixture(t)
	api := filepath.Join(f.root, "ledger", "api")
	f.git(api, "remote", "add", "origin", "https://me:hunter2@127.0.0.1:1/api.git")
	for name, run := range map[string]func() error{
		"fetch": func() error { _, err := f.w.FetchRepo(ctx, "ledger", "api"); return err },
		"pull":  func() error { _, err := f.w.PullBranch(ctx, "ledger", "api", "main"); return err },
		"push":  func() error { _, err := f.w.PushBranch(ctx, "ledger", "api", "main"); return err },
	} {
		if err := run(); !errors.Is(err, ErrNotSynced) || strings.Contains(err.Error(), "hunter2") {
			t.Errorf("%s: %v", name, err)
		}
	}
	// No origin at all.
	f.git(api, "remote", "remove", "origin")
	if _, err := f.w.PushBranch(ctx, "ledger", "api", "main"); !errors.Is(err, ErrNotSynced) || !strings.Contains(err.Error(), "no origin") {
		t.Errorf("no origin: %v", err)
	}
}
