package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/brickpop/foreman/internal/git"
	"github.com/brickpop/foreman/internal/store"
)

// Cleaning up removes only what is safe of what agents no longer running
// left: a clean worktree, and a wt/ branch its target holds that nothing has
// checked out, idle (on no branch) or not. Work not committed, work in no
// target, and a running agent's worktrees all stay, each kept one said why.
func TestCleanUpRemovesOnlyWhatIsSafe(t *testing.T) {
	f := newFixture(t)
	f.teams.instances = []store.Instance{{ID: "mara@ledger", AgentID: "mara", DeploymentID: "atlas@ledger", Status: "running"}}
	api := filepath.Join(f.root, "ledger", "api")
	writeFile(t, filepath.Join(f.wt("tove", "web"), "draft.txt"), "not committed\n")
	// ivo's, idle: api clean, web with an edit.
	f.ok("ivo", "open", map[string]string{"repo": "api"})
	f.ok("ivo", "open", map[string]string{"repo": "web"})
	writeFile(t, filepath.Join(f.wt("ivo", "web"), "idea.txt"), "not committed\n")
	// Work of tove's no target holds.
	writeFile(t, filepath.Join(api, "LED-1"), "fix\n")
	if err := git.New().Commit(ctx, api, "fix", "LED-1"); err != nil {
		t.Fatal(err)
	}
	f.git(api, "branch", "wt/ledger/tove/led-1", "HEAD")
	f.git(api, "reset", "-q", "--hard", "HEAD~1")

	got, err := f.w.CleanUp(ctx, "ledger", false)
	if err != nil {
		t.Fatal(err)
	}
	line := func(list []Cleaned) []string {
		var out []string
		for _, c := range list {
			out = append(out, strings.TrimSpace(c.Agent+" "+c.Repo+" "+c.What+" "+c.Branch+" "+c.Why))
		}
		return out
	}
	if want := []string{"ivo api worktree", "tove api branch wt/ledger/tove/main", "tove api worktree wt/ledger/tove/main"}; !reflect.DeepEqual(line(got.Removed), want) {
		t.Errorf("removed %q\nwant    %q", line(got.Removed), want)
	}
	if want := []string{
		"ivo web worktree  it holds changes not committed",
		"tove api branch wt/ledger/tove/led-1 not all of it is merged",
		"tove web branch wt/ledger/tove/main it is checked out",
		"tove web worktree wt/ledger/tove/main it holds changes not committed",
	}; !reflect.DeepEqual(line(got.Kept), want) {
		t.Errorf("kept %q\nwant %q", line(got.Kept), want)
	}
	if f.opened("ivo", "api") || !f.opened("ivo", "web") {
		t.Error("ivo's idle api should be gone, its web with the edit kept")
	}
	if _, err := os.Stat(f.wt("tove", "api")); !os.IsNotExist(err) {
		t.Errorf("tove's api worktree is still there: %v", err)
	}
	if data, _ := os.ReadFile(filepath.Join(f.wt("tove", "web"), "draft.txt")); string(data) != "not committed\n" {
		t.Errorf("tove's work went: %q", data)
	}
	for _, r := range []string{"api", "web"} {
		if _, err := os.Stat(f.wt("mara", r)); err != nil {
			t.Errorf("the running lead's %s worktree: %v", r, err)
		}
	}
	if !strings.Contains(f.git(api, "for-each-ref", "refs/foreman/cleaned/"), "wt/ledger/tove/main") {
		t.Error("the dropped branch's head wasn't kept aside")
	}
	if strings.Contains(f.git(api, "branch", "--list", "wt/ledger/tove/*"), "main") {
		t.Error("wt/ledger/tove/main is still in api")
	}
}

// Asked to, Clean up removes worktrees holding changes not committed too,
// saying which files, each kept under refs/foreman/cleaned/ where git can
// bring it back. A running agent's stay, uncommitted or not.
func TestCleanUpRemovesUncommittedWorkWhenAsked(t *testing.T) {
	f := newFixture(t)
	f.teams.instances = []store.Instance{{ID: "mara@ledger", AgentID: "mara", DeploymentID: "atlas@ledger", Status: "running"}}
	web := filepath.Join(f.root, "ledger", "web")
	writeFile(t, filepath.Join(f.wt("tove", "web"), "notes", "draft.txt"), "not committed\n")
	writeFile(t, filepath.Join(f.wt("mara", "web"), "lead.txt"), "the lead's\n")
	f.ok("ivo", "open", map[string]string{"repo": "web"})
	writeFile(t, filepath.Join(f.wt("ivo", "web"), "idea.txt"), "idle, not committed\n")

	got, err := f.w.CleanUp(ctx, "ledger", true)
	if err != nil {
		t.Fatal(err)
	}
	byAgent := map[string]Cleaned{}
	for _, c := range got.Removed {
		if c.What == "worktree" && c.Repo == "web" {
			byAgent[c.Agent] = c
		}
	}
	for agent, file := range map[string]string{"tove": "notes/draft.txt", "ivo": "idea.txt"} {
		c := byAgent[agent]
		if !reflect.DeepEqual(c.Files, []string{file}) || !strings.HasPrefix(c.Backup, "refs/foreman/cleaned/") || !strings.HasSuffix(c.Backup, "/"+agent+"/web") {
			t.Errorf("%s's web: %+v", agent, c)
			continue
		}
		if _, err := os.Stat(f.wt(agent, "web")); !os.IsNotExist(err) {
			t.Errorf("%s's web worktree is still there: %v", agent, err)
		}
		if kept := f.git(web, "show", c.Backup+":"+file); !strings.Contains(kept, "not committed") {
			t.Errorf("%s's %s isn't kept: %q", agent, file, kept)
		}
	}
	for _, c := range append(got.Removed, got.Kept...) {
		if c.Agent == "mara" {
			t.Errorf("the running lead's: %+v", c)
		}
	}
	if data, _ := os.ReadFile(filepath.Join(f.wt("mara", "web"), "lead.txt")); string(data) != "the lead's\n" {
		t.Errorf("the running lead's work: %q", data)
	}
	// Clean worktrees go as they always do, with nothing to list.
	for _, c := range got.Removed {
		if c.What == "worktree" && c.Repo == "api" && (c.Files != nil || c.Backup != "") {
			t.Errorf("a clean worktree: %+v", c)
		}
	}
}

// An agent running on another project doesn't hold what it left here: its
// branches here carry this project, so they're this project's to clean.
func TestCleanUpIgnoresAgentsRunningElsewhere(t *testing.T) {
	f := newFixture(t)
	f.teams.instances = []store.Instance{{ID: "mara@suite", AgentID: "mara", DeploymentID: "atlas@suite", Status: "running"}}
	got, err := f.w.CleanUp(ctx, "ledger", false)
	if err != nil {
		t.Fatal(err)
	}
	removed := 0
	for _, c := range got.Removed {
		if c.Agent == "mara" && c.What == "worktree" {
			removed++
		}
	}
	if removed != 2 {
		t.Errorf("mara's worktrees here: removed %d of 2\n%+v", removed, got)
	}
	for _, r := range []string{"api", "web"} {
		if _, err := os.Stat(f.wt("mara", r)); !os.IsNotExist(err) {
			t.Errorf("mara's %s worktree is still there: %v", r, err)
		}
	}
}

// An agent of the project that isn't at work (asleep, never started, or
// stopped) doesn't hold its worktrees; one up or on its way up does.
func TestCleanUpTakesOnlyAgentsAtWorkAsRunning(t *testing.T) {
	for status, cleaned := range map[string]bool{
		"asleep": true, "stopped": true,
		"running": false, "idle": false, "starting": false, "queued": false, "awaiting": false,
	} {
		t.Run(status, func(t *testing.T) {
			f := newFixture(t)
			f.teams.instances = []store.Instance{{ID: "mara@ledger", AgentID: "mara", DeploymentID: "atlas@ledger", Status: status}}
			if _, err := f.w.CleanUp(ctx, "ledger", false); err != nil {
				t.Fatal(err)
			}
			for _, r := range []string{"api", "web"} {
				_, err := os.Stat(f.wt("mara", r))
				if gone := os.IsNotExist(err); gone != cleaned {
					t.Errorf("mara's %s worktree gone: %v, want %v", r, gone, cleaned)
				}
			}
		})
	}
}

// wakesAtRemoval is a Git where the agent wakes as a worktree removal is
// asked for, after every check made before it.
type wakesAtRemoval struct {
	Git
	wake func()
}

func (g wakesAtRemoval) RemoveWorktree(ctx context.Context, repo, worktree, backup string, still func() error) error {
	g.wake()
	return g.Git.RemoveWorktree(ctx, repo, worktree, backup, still)
}

// An asleep agent woken while Clean up runs keeps its worktrees, its changes
// not committed too, even asked to remove those: the check runs under the
// repo's lock, just before each removal, as a start opens worktrees.
func TestCleanUpStopsAtAnAgentThatWakes(t *testing.T) {
	f := newFixture(t)
	f.teams.instances = []store.Instance{{ID: "mara@ledger", AgentID: "mara", DeploymentID: "atlas@ledger", Status: "asleep"}}
	writeFile(t, filepath.Join(f.wt("mara", "web"), "draft.txt"), "not committed\n")
	f.w.Git = wakesAtRemoval{f.w.Git, func() { f.teams.instances[0].Status = "starting" }}
	got, err := f.w.CleanUp(ctx, "ledger", true)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range got.Removed {
		if c.Agent == "mara" && c.What == "worktree" {
			t.Errorf("removed %+v", c)
		}
	}
	kept := 0
	for _, c := range got.Kept {
		if c.Agent == "mara" && c.What == "worktree" && c.Why == "mara started meanwhile" {
			kept++
		}
	}
	if kept != 2 {
		t.Errorf("kept %+v", got.Kept)
	}
	if data, _ := os.ReadFile(filepath.Join(f.wt("mara", "web"), "draft.txt")); string(data) != "not committed\n" {
		t.Errorf("mara's work went: %q", data)
	}
	if refs := f.git(filepath.Join(f.root, "ledger", "web"), "for-each-ref", "refs/foreman/cleaned/"); strings.Contains(refs, "mara") {
		t.Errorf("a backup of what stayed: %q", refs)
	}
}

// breaks is a Git where a repo's reads fail once something has changed: as a
// disk or a lock failing midway. Its errors carry a path and git's words, as
// git's do, which never reach the user.
type breaks struct {
	Git
	repo    string // the repo whose reads fail
	broken  *bool  // set once a branch is deleted or freed
	reading string // what fails: "worktrees" or "branches"
}

func (g breaks) fail(dir, what string) error {
	if *g.broken && dir == g.repo && what == g.reading {
		return fmt.Errorf("git %s: exit status 128: fatal: %s/.git/index.lock: File exists", what, dir)
	}
	return nil
}

func (g breaks) Worktrees(ctx context.Context, dir string) (map[string]string, error) {
	if err := g.fail(dir, "worktrees"); err != nil {
		return nil, err
	}
	return g.Git.Worktrees(ctx, dir)
}

func (g breaks) Branches(ctx context.Context, dir, prefix string) ([]string, error) {
	if err := g.fail(dir, "branches"); err != nil {
		return nil, err
	}
	return g.Git.Branches(ctx, dir, prefix)
}

func (g breaks) DeleteBranch(ctx context.Context, dir, branch, backup string) error {
	err := g.Git.DeleteBranch(ctx, dir, branch, backup)
	*g.broken = *g.broken || err == nil
	return err
}

func (g breaks) FreeBranch(ctx context.Context, frees []git.Free, branch, backup string, still func() error) error {
	err := g.Git.FreeBranch(ctx, frees, branch, backup, still)
	*g.broken = *g.broken || err == nil
	return err
}

func (g breaks) RemoveWorktree(ctx context.Context, repo, worktree, backup string, still func() error) error {
	err := g.Git.RemoveWorktree(ctx, repo, worktree, backup, still)
	*g.broken = *g.broken || err == nil
	return err
}

// shown checks no why the user sees holds a path or git's words.
func shown(t *testing.T, f *fixture, done Cleanup) {
	t.Helper()
	var whys []string
	for _, c := range done.Kept {
		whys = append(whys, c.Why)
	}
	for _, x := range done.Failed {
		whys = append(whys, x.Why)
	}
	for _, why := range whys {
		if strings.Contains(why, f.root) || strings.Contains(why, "fatal") || strings.Contains(why, "exit status") {
			t.Errorf("a why with a path or git's words: %q", why)
		}
	}
}

// A repo the branch cleanup can't read after earlier work changed something
// is reported failed, and what was done stays reported: in an earlier repo,
// or by a free group.
func TestBranchCleanupReportsWhatItDidBeforeARepoFailed(t *testing.T) {
	for _, tc := range []struct {
		name  string
		picks []BranchPick
		want  []string // removed, as repo what branch
	}{
		{"an earlier repo", []BranchPick{{Repo: "api", Branch: "wt/ledger/tove/done"}, {Repo: "web", Branch: "wt/ledger/tove/done"}},
			[]string{"api branch wt/ledger/tove/done"}},
		{"a free group", []BranchPick{{Repo: "api", Branch: toveMain}, {Repo: "web", Branch: toveMain}, {Repo: "web", Branch: "wt/ledger/tove/done"}},
			[]string{"api branch " + toveMain, "api detached " + toveMain, "web branch " + toveMain, "web detached " + toveMain}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			for _, r := range []string{"api", "web"} {
				f.git(filepath.Join(f.root, "ledger", r), "branch", "wt/ledger/tove/done", mainOf(r))
			}
			web := filepath.Join(f.root, "ledger", "web")
			f.w.Git = breaks{Git: f.w.Git, repo: web, broken: new(bool), reading: "worktrees"}
			done, err := f.w.DeleteBranches(ctx, "ledger", tc.picks)
			if err != nil {
				t.Fatal(err)
			}
			var removed []string
			for _, c := range done.Removed {
				removed = append(removed, c.Repo+" "+c.What+" "+c.Branch)
			}
			if !reflect.DeepEqual(removed, tc.want) {
				t.Errorf("removed %q, want %q", removed, tc.want)
			}
			if want := []Failed{{Repo: "web", Why: "Foreman couldn't read this repo"}}; !reflect.DeepEqual(done.Failed, want) {
				t.Errorf("failed %+v", done.Failed)
			}
			if f.git(web, "branch", "--list", "wt/ledger/tove/done") == "" {
				t.Error("web's pick went, in a repo it couldn't read")
			}
			shown(t, f, done)
		})
	}
}

// A repo the branch cleanup can't read from the start fails alone: its
// picks aren't tried, and the other repos are cleaned. Only a picked repo is
// reported. A free group with a sibling there stays whole, kept with why.
func TestBranchCleanupGoesOnPastARepoItCantRead(t *testing.T) {
	done := "wt/ledger/tove/done"
	for _, tc := range []struct {
		name    string
		picks   []BranchPick
		removed []string // as repo what branch
		kept    []string // as repo branch: why
		failed  []Failed
	}{
		{"picked", []BranchPick{{Repo: "api", Branch: done}, {Repo: "web", Branch: done}},
			[]string{"api branch " + done}, nil, []Failed{{Repo: "web", Why: "Foreman couldn't read this repo"}}},
		{"not picked", []BranchPick{{Repo: "api", Branch: done}},
			[]string{"api branch " + done}, nil, []Failed{}},
		{"a free group", []BranchPick{{Repo: "api", Branch: toveMain}, {Repo: "web", Branch: toveMain}, {Repo: "api", Branch: done}},
			[]string{"api branch " + done},
			[]string{"api " + toveMain + ": Foreman couldn't read web", "web " + toveMain + ": Foreman couldn't read web"},
			[]Failed{{Repo: "web", Why: "Foreman couldn't read this repo"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			for _, r := range []string{"api", "web"} {
				f.git(filepath.Join(f.root, "ledger", r), "branch", done, mainOf(r))
			}
			web := filepath.Join(f.root, "ledger", "web")
			broken := true
			f.w.Git = breaks{Git: f.w.Git, repo: web, broken: &broken, reading: "worktrees"}
			got, err := f.w.DeleteBranches(ctx, "ledger", tc.picks)
			if err != nil {
				t.Fatal(err)
			}
			var removed, kept []string
			for _, c := range got.Removed {
				removed = append(removed, c.Repo+" "+c.What+" "+c.Branch)
			}
			for _, c := range got.Kept {
				kept = append(kept, c.Repo+" "+c.Branch+": "+c.Why)
			}
			if !reflect.DeepEqual(removed, tc.removed) || !reflect.DeepEqual(kept, tc.kept) || !reflect.DeepEqual(got.Failed, tc.failed) {
				t.Errorf("removed %q\nkept %q\nfailed %+v", removed, kept, got.Failed)
			}
			for _, b := range []string{done, toveMain} {
				if f.git(web, "branch", "--list", b) == "" {
					t.Errorf("web's %s went, in a repo it couldn't read", b)
				}
			}
			shown(t, f, got)
		})
	}
}

// Clean up goes on past a repo it can't read: here api's branches, after its
// worktrees went. What went in api stays reported; web is cleaned.
func TestCleanUpReportsWhatItDidBeforeARepoFailed(t *testing.T) {
	f := newFixture(t)
	api := filepath.Join(f.root, "ledger", "api")
	f.w.Git = breaks{Git: f.w.Git, repo: api, broken: new(bool), reading: "branches"}
	done, err := f.w.CleanUp(ctx, "ledger", false)
	if err != nil {
		t.Fatal(err)
	}
	var removed []string
	for _, c := range done.Removed {
		removed = append(removed, c.Agent+" "+c.Repo+" "+c.What)
	}
	for _, want := range []string{"tove api worktree", "tove web worktree"} {
		if !slices.Contains(removed, want) {
			t.Errorf("removed %q, want %q in it", removed, want)
		}
	}
	if slices.Contains(removed, "tove api branch") {
		t.Errorf("api's branches were deleted, though it couldn't read them: %q", removed)
	}
	if want := []Failed{{Repo: "api", Why: "Foreman couldn't read this repo"}}; !reflect.DeepEqual(done.Failed, want) {
		t.Errorf("failed %+v", done.Failed)
	}
	shown(t, f, done)
}

// A run with nothing to do sends empty lists, never null: the UI reads their
// length.
func TestACleanupWithNothingToDoSendsEmptyLists(t *testing.T) {
	f := newFixture(t)
	f.teams.instances = []store.Instance{
		{ID: "mara@ledger", AgentID: "mara", DeploymentID: "atlas@ledger", Status: "running"},
		{ID: "tove@ledger", AgentID: "tove", DeploymentID: "atlas@ledger", Status: "running"},
	}
	cleaned, err := f.w.CleanUp(ctx, "ledger", false)
	if err != nil {
		t.Fatal(err)
	}
	deleted, err := f.w.DeleteBranches(ctx, "ledger", nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, done := range map[string]Cleanup{"cleanup": cleaned, "branch cleanup": deleted} {
		data, _ := json.Marshal(done)
		if string(data) != `{"removed":[],"kept":[],"failed":[]}` {
			t.Errorf("%s: %s", name, data)
		}
	}
}
