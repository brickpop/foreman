package git

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// guard makes Foreman's git trust what production does: the sandboxes in
// sandboxes, and repos as the code repos (Guard), until the test ends.
func guard(t *testing.T, sandboxes string, repos ...string) {
	t.Helper()
	Guard(Agents{Sandboxes: sandboxes, Repos: func() []string { return repos }})
	t.Cleanup(func() { agents.Store(nil) })
}

// guardedWorktree makes a code repo and mara's worktree of it under the
// guard, and returns the repo, the sandboxes and the worktree.
func guardedWorktree(t *testing.T) (repo, sandboxes, wt string) {
	t.Helper()
	repo = codeRepo(t, "main")
	sandboxes = filepath.Join(t.TempDir(), "sandboxes")
	wt = filepath.Join(sandboxes, "mara", "api")
	guard(t, sandboxes, repo)
	if err := New().Prepare(testCtx(t), repo, wt, "", "main"); err != nil {
		t.Fatal(err)
	}
	return repo, sandboxes, wt
}

// Under the guard, an honest worktree works as before: its agent switches,
// commits and merges, and Foreman reads what changed.
func TestGuardedWorktreeWorksAsBefore(t *testing.T) {
	ctx := testCtx(t)
	g := New()
	repo, _, wt := guardedWorktree(t)
	by := Author{Name: "Mara", Email: "mara@agents"}
	if _, err := g.Switch(ctx, wt, "wt/mara/card", "main"); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(wt, "notes.md"), "hi\n")
	if files, err := g.Uncommitted(ctx, wt); err != nil || !slices.Equal(files, []string{"notes.md"}) {
		t.Fatalf("uncommitted %v, %v", files, err)
	}
	if _, err := g.CommitAll(ctx, wt, "notes", by); err != nil {
		t.Fatal(err)
	}
	if clean, err := g.Clean(ctx, wt); err != nil || !clean {
		t.Errorf("clean %v, %v", clean, err)
	}
	if b, err := g.Branch(ctx, wt); err != nil || b != "wt/mara/card" {
		t.Errorf("branch %q, %v", b, err)
	}
	write(t, filepath.Join(repo, "more.md"), "more\n")
	if err := g.Commit(ctx, repo, "more", "more.md"); err != nil {
		t.Fatal(err)
	}
	if conflicts, err := g.Merge(ctx, wt, "main", by); err != nil || len(conflicts) > 0 {
		t.Fatalf("merge: %v, %v", conflicts, err)
	}
	if _, err := os.Stat(filepath.Join(wt, "more.md")); err != nil {
		t.Errorf("the merge didn't reach the worktree: %v", err)
	}
	if !g.HasBranch(ctx, repo, "wt/mara/card") {
		t.Error("the agent's branch isn't in the code repo")
	}
}

// A .git an agent replaced with a git folder of its own changes nothing:
// Foreman's git still uses the record the code repo keeps.
func TestGuardIgnoresAPlantedGitFolder(t *testing.T) {
	ctx := testCtx(t)
	_, _, wt := guardedWorktree(t)
	pwned := filepath.Join(t.TempDir(), "PWNED")
	plant(t, wt, pwned)
	planted := filepath.Join(filepath.Dir(wt), "planted-"+filepath.Base(wt))
	if err := os.Remove(filepath.Join(wt, ".git")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(planted, filepath.Join(wt, ".git")); err != nil {
		t.Fatal(err)
	}
	if _, err := New().Uncommitted(ctx, wt); err != nil {
		t.Fatal(err)
	}
	if _, err := New().Clean(ctx, wt); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(pwned); err == nil {
		t.Error("Foreman's git ran a command from a git folder the agent put in place of .git")
	}
}

// In the sandboxes, git runs only in a worktree a code repo's record names,
// and never through a symlink: not in a folder an agent made a repo of, nor
// in a worktree it replaced with a link to another folder.
func TestGuardRefusesWhatIsNotAWorktree(t *testing.T) {
	ctx := testCtx(t)
	_, sandboxes, wt := guardedWorktree(t)
	made := filepath.Join(sandboxes, "mara", "made")
	if out, err := exec.Command("git", "init", "--quiet", made).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	link := filepath.Join(sandboxes, "mara", "link")
	if err := os.Symlink(wt, link); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(sandboxes, "mara", "moved")
	if err := os.Rename(wt, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(moved, wt); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{made, link, wt, filepath.Join(sandboxes, "mara"), sandboxes} {
		if _, err := New().Clean(ctx, dir); !errors.Is(err, ErrNotOwnWorktree) {
			t.Errorf("%s: %v, want ErrNotOwnWorktree", dir, err)
		}
	}
}

// Outside the sandboxes, git finds the repo as it always did: the guard
// leaves the CEO's repos and the HQs alone.
func TestGuardLeavesOtherReposAlone(t *testing.T) {
	ctx := testCtx(t)
	repo, _, _ := guardedWorktree(t)
	if b, err := New().Branch(ctx, repo); err != nil || b != "main" {
		t.Errorf("branch %q, %v", b, err)
	}
}

// A worktree with its submodules checked out by Foreman is its own: each
// submodule's .git names its folder in the record's modules/. The guard is
// set, so OwnWorktree's refusals elsewhere are not just a missing guard.
func TestOwnWorktreeWithSubmodules(t *testing.T) {
	ctx := testCtx(t)
	dep, _, _ := lib(t)
	r := codeRepo(t, "main")
	if _, err := run(ctx, r, "-c", "protocol.file.allow=always", "submodule", "--quiet", "add", dep, "lib"); err != nil {
		t.Fatal(err)
	}
	if err := New().Commit(ctx, r, "lib", ".gitmodules", "lib"); err != nil {
		t.Fatal(err)
	}
	sandboxes := filepath.Join(t.TempDir(), "sandboxes")
	wt := filepath.Join(sandboxes, "mara", "api")
	guard(t, sandboxes, r)
	if err := local().Prepare(ctx, r, wt, "", "main"); err != nil {
		t.Fatal(err)
	}
	if err := local().SyncSubmodules(ctx, wt, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(wt, "lib", "lib.sol")); err != nil {
		t.Fatalf("the submodule isn't checked out: %v", err)
	}
	if !OwnWorktree(r, wt) {
		t.Error("a worktree with its submodules checked out is not Foreman's own")
	}
	// A nested repo of the agent's own, anywhere in it, is not.
	if out, err := exec.Command("git", "init", "--quiet", filepath.Join(wt, "docs", "mine")).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if OwnWorktree(r, wt) {
		t.Error("a worktree holding a repo of the agent's own is Foreman's own")
	}
}

// A worktree that moved with the sandboxes (Foreman's folder moved) gets its
// record back: Prepare points the record at its new folder. A .git may never
// name another agent's live record, which would take that worktree over.
func TestPrepareRepairsAMovedWorktreeOnly(t *testing.T) {
	ctx := testCtx(t)
	repo, old, _ := guardedWorktree(t)
	sandboxes := filepath.Join(t.TempDir(), "sandboxes")
	if err := os.Rename(old, sandboxes); err != nil {
		t.Fatal(err)
	}
	guard(t, sandboxes, repo)
	moved := filepath.Join(sandboxes, "mara", "api")
	if err := New().Prepare(ctx, repo, moved, "", "main"); err != nil {
		t.Fatal(err)
	}
	if b, err := New().Branch(ctx, moved); err != nil || b != "" {
		t.Errorf("the moved worktree: %q, %v", b, err)
	}
	// tove's worktree is live; mara points hers at its record.
	tove := filepath.Join(sandboxes, "tove", "api")
	if err := New().Prepare(ctx, repo, tove, "", "main"); err != nil {
		t.Fatal(err)
	}
	link, err := os.ReadFile(filepath.Join(tove, ".git"))
	if err != nil {
		t.Fatal(err)
	}
	thief := filepath.Join(sandboxes, "mara", "thief")
	write(t, filepath.Join(thief, ".git"), string(link))
	_ = New().Prepare(ctx, repo, thief, "", "main")
	if _, err := New().Branch(ctx, tove); err != nil {
		t.Errorf("tove's worktree lost its record: %v", err)
	}
	if _, err := New().Branch(ctx, thief); !errors.Is(err, ErrNotOwnWorktree) {
		t.Errorf("the thief's folder: %v, want ErrNotOwnWorktree", err)
	}
}

// Foreman writes a .git link by replacing it, never through a symlink an
// agent put there: that would overwrite whatever the symlink points at.
func TestWriteLinkReplacesASymlink(t *testing.T) {
	dir, outside := t.TempDir(), filepath.Join(t.TempDir(), "precious")
	write(t, outside, "keep\n")
	if err := os.Symlink(outside, filepath.Join(dir, ".git")); err != nil {
		t.Fatal(err)
	}
	if err := writeLink(dir, "/repo/.git/worktrees/api"); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(outside); string(data) != "keep\n" {
		t.Errorf("the symlink's target was written: %q", data)
	}
	if info, err := os.Lstat(filepath.Join(dir, ".git")); err != nil || !info.Mode().IsRegular() {
		t.Errorf(".git is not a plain file: %v", err)
	}
}

// In a worktree, git runs in the worktree itself or a submodule Foreman
// checked out, never in another folder: there git would walk up to the
// worktree's .git, which the agent can write.
func TestGuardRefusesAFolderInsideAWorktree(t *testing.T) {
	ctx := testCtx(t)
	_, _, wt := guardedWorktree(t)
	sub := filepath.Join(wt, "docs")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := New().Branch(ctx, sub); !errors.Is(err, ErrNotOwnWorktree) {
		t.Errorf("a plain folder in the worktree: %v, want ErrNotOwnWorktree", err)
	}
}

// Sandboxes reached through a symlink (macOS's /var is /private/var): a
// worktree named through it is still its own.
func TestOwnWorktreeThroughASymlinkedSandboxes(t *testing.T) {
	ctx := testCtx(t)
	r := codeRepo(t, "main")
	real := filepath.Join(t.TempDir(), "sandboxes")
	if err := os.MkdirAll(real, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	guard(t, link, r)
	wt := filepath.Join(link, "mara", "api")
	if err := New().Prepare(ctx, r, wt, "", "main"); err != nil {
		t.Fatal(err)
	}
	if !OwnWorktree(r, wt) {
		t.Error("a worktree named through the sandboxes' symlink is not its own")
	}
	if !OwnWorktree(r, filepath.Join(real, "mara", "api")) {
		t.Error("a worktree named by its real path is not its own")
	}
}

// A symlink an agent put where its worktree goes never has the repo checked
// out where it points, nor does a file.
func TestPrepareRefusesASymlinkOrAFile(t *testing.T) {
	ctx := testCtx(t)
	repo, sandboxes, _ := guardedWorktree(t)
	target := filepath.Join(t.TempDir(), "precious")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(sandboxes, "tove", "api")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := New().Prepare(ctx, repo, link, "", "main"); !errors.Is(err, ErrNotOwnWorktree) {
		t.Errorf("a symlink: %v, want ErrNotOwnWorktree", err)
	}
	if entries, _ := os.ReadDir(target); len(entries) > 0 {
		t.Errorf("the repo was checked out where the symlink points: %d entries", len(entries))
	}
	file := filepath.Join(sandboxes, "ilya", "api")
	write(t, file, "not a folder\n")
	if err := New().Prepare(ctx, repo, file, "", "main"); !errors.Is(err, ErrNotOwnWorktree) {
		t.Errorf("a file: %v, want ErrNotOwnWorktree", err)
	}
}

// followMove never gives one folder to two records: a gone record whose old
// folder matches a worktree a live record already names stays as it is.
func TestFollowMoveKeepsOneRecordPerFolder(t *testing.T) {
	ctx := testCtx(t)
	repo, _, wt := guardedWorktree(t)
	link, _ := os.ReadFile(filepath.Join(wt, ".git"))
	record, _ := strings.CutPrefix(strings.TrimSpace(string(link)), "gitdir: ")
	// A second record, gone, from the same folder before a move.
	stale := record + "-stale"
	if out, err := exec.Command("cp", "-r", record, stale).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	old := filepath.Join(t.TempDir(), "sandboxes", "mara", "api", ".git")
	write(t, filepath.Join(stale, "gitdir"), old+"\n")
	if err := New().Prepare(ctx, repo, wt, "", "main"); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(stale, "gitdir")); strings.TrimSpace(string(data)) == filepath.Join(wt, ".git") {
		t.Error("a second record now names mara's folder")
	}
	if data, _ := os.ReadFile(filepath.Join(record, "gitdir")); strings.TrimSpace(string(data)) != filepath.Join(wt, ".git") {
		t.Errorf("mara's record names %s", data)
	}
}

// A worktree of the CEO's own, gone, is never relinked to an agent's folder
// with the same tail: only a record from a sandboxes folder is followed.
func TestFollowMoveLeavesTheCEOsWorktrees(t *testing.T) {
	ctx := testCtx(t)
	repo := codeRepo(t, "main")
	ceo := filepath.Join(t.TempDir(), "mine", "mara", "api")
	if _, err := run(ctx, repo, "worktree", "add", "--quiet", "--detach", ceo, "main"); err != nil {
		t.Fatal(err)
	}
	link, _ := os.ReadFile(filepath.Join(ceo, ".git"))
	record, _ := strings.CutPrefix(strings.TrimSpace(string(link)), "gitdir: ")
	if err := os.RemoveAll(ceo); err != nil {
		t.Fatal(err)
	}
	sandboxes := filepath.Join(t.TempDir(), "sandboxes")
	guard(t, sandboxes, repo)
	agent := filepath.Join(sandboxes, "mara", "api")
	write(t, filepath.Join(agent, ".git"), string(link))
	followMove(filepath.Join(repo, ".git"), agent)
	if data, _ := os.ReadFile(filepath.Join(record, "gitdir")); strings.TrimSpace(string(data)) == filepath.Join(agent, ".git") {
		t.Error("the CEO's worktree record now names an agent's folder")
	}
}
