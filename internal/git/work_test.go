package git

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var tove = Author{Name: "Tove", Email: "tove@foreman.invalid"}

// worktrees makes a repo on main and a worktree of it per agent, each on its
// home branch, as a deploy does.
func worktrees(t *testing.T, agents ...string) (string, map[string]string) {
	t.Helper()
	ctx := testCtx(t)
	r := codeRepo(t, "main")
	wts := map[string]string{}
	// Guarded, as Foreman runs git in agents' worktrees.
	sandboxes := t.TempDir()
	guard(t, sandboxes, r)
	for _, a := range agents {
		wts[a] = filepath.Join(sandboxes, a, "api")
		if err := New().Prepare(ctx, r, wts[a], "wt/"+a+"/main", "main"); err != nil {
			t.Fatal(err)
		}
	}
	return r, wts
}

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	ctx := testCtx(t)
	out, err := run(ctx, dir, args...)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(out)
}

func TestSwitchCreatesFromMainThenComesBack(t *testing.T) {
	ctx := testCtx(t)
	r, wts := worktrees(t, "tove")
	g := New()
	// A tag of the CEO's named main, left behind: never taken for the branch.
	gitOut(t, r, "tag", "main")
	// main moves after the home branch was made: a new branch starts from it.
	write(t, filepath.Join(r, "NEWS"), "v2\n")
	if err := g.Commit(ctx, r, "news", "NEWS"); err != nil {
		t.Fatal(err)
	}
	created, err := g.Switch(ctx, wts["tove"], "wt/tove/LED-44", "main")
	if err != nil || !created {
		t.Fatalf("created %v, %v", created, err)
	}
	if b := branchOf(t, wts["tove"]); b != "wt/tove/LED-44" {
		t.Errorf("on %q", b)
	}
	if _, err := os.Stat(filepath.Join(wts["tove"], "NEWS")); err != nil {
		t.Error("the new branch didn't start from main as it is now")
	}
	if created, err := g.Switch(ctx, wts["tove"], "wt/tove/main", "main"); err != nil || created {
		t.Errorf("back home: created %v, %v", created, err)
	}
	// From any commit: a hash, or a branch of another agent's, not set as
	// its upstream.
	first := gitOut(t, r, "rev-parse", "refs/heads/main~1")
	if created, err := g.Switch(ctx, wts["tove"], "wt/tove/old", first[:8]); err != nil || !created || gitOut(t, wts["tove"], "rev-parse", "HEAD") != first {
		t.Errorf("from a hash: %v %v", created, err)
	}
	if _, err := g.Switch(ctx, wts["tove"], "wt/tove/on-top", "wt/tove/LED-44"); err != nil || gitOut(t, wts["tove"], "rev-parse", "HEAD") != gitOut(t, r, "rev-parse", "wt/tove/LED-44") {
		t.Errorf("from another branch: %v", err)
	}
	if up, err := run(ctx, wts["tove"], "rev-parse", "--abbrev-ref", "@{upstream}"); err == nil {
		t.Errorf("an upstream was set: %s", up)
	}
	g.Switch(ctx, wts["tove"], "wt/tove/main", "main")
	if b := branchOf(t, r); b != "main" {
		t.Errorf("the CEO's checkout moved to %q", b)
	}
}

func TestSwitchRefusals(t *testing.T) {
	ctx := testCtx(t)
	_, wts := worktrees(t, "tove")
	g := New()
	if _, err := g.Switch(ctx, wts["tove"], "wt/tove/bad..name", "main"); !errors.Is(err, ErrBadBranch) {
		t.Errorf("bad name: %v", err)
	}
	if _, err := g.Switch(ctx, wts["tove"], "-x", "main"); !errors.Is(err, ErrBadBranch) {
		t.Errorf("option-like name: %v", err)
	}
	// Untracked files count: switching would carry them along.
	write(t, filepath.Join(wts["tove"], "draft.go"), "package x\n")
	if _, err := g.Switch(ctx, wts["tove"], "wt/tove/other", "main"); !errors.Is(err, ErrUncommitted) {
		t.Errorf("with a new file: %v", err)
	}
	if b := branchOf(t, wts["tove"]); b != "wt/tove/main" {
		t.Errorf("moved to %q anyway", b)
	}
	if _, err := g.Switch(ctx, wts["tove"], "wt/tove/other", "trunk"); err == nil {
		os.Remove(filepath.Join(wts["tove"], "draft.go"))
		t.Error("no base branch or commit, yet no error")
	}
}

func TestCommitAllTakesEverythingAsTheAgent(t *testing.T) {
	ctx := testCtx(t)
	_, wts := worktrees(t, "tove")
	wt := wts["tove"]
	write(t, filepath.Join(wt, "cal.go"), "package cal\n")
	write(t, filepath.Join(wt, "README"), "changed\n")
	sha, err := New().CommitAll(ctx, wt, "cal v0", tove)
	if err != nil {
		t.Fatal(err)
	}
	if head := gitOut(t, wt, "rev-parse", "HEAD"); head != sha {
		t.Errorf("returned %s, HEAD is %s", sha, head)
	}
	show := gitOut(t, wt, "show", "--name-only", "--format=%s|%an <%ae>|%cn", "HEAD")
	if !strings.Contains(show, "cal v0|Tove <tove@foreman.invalid>|Tove") || !strings.Contains(show, "cal.go") || !strings.Contains(show, "README") {
		t.Errorf("HEAD = %q", show)
	}
	if b := gitOut(t, wt, "branch", "--show-current"); b != "wt/tove/main" {
		t.Errorf("committed on %q", b)
	}
	if _, err := New().CommitAll(ctx, wt, "again", tove); !errors.Is(err, ErrNothingToCommit) {
		t.Errorf("nothing changed: %v", err)
	}
}

func TestCommitAsTakesOneFileAsTheAgent(t *testing.T) {
	ctx := testCtx(t)
	dir := repo(t)
	write(t, filepath.Join(dir, "inbox", "note.md"), "hi\n")
	write(t, filepath.Join(dir, "lead-draft.md"), "unfinished\n")
	if err := New().CommitAs(ctx, dir, "contribution", tove, "inbox/note.md"); err != nil {
		t.Fatal(err)
	}
	show := gitOut(t, dir, "show", "--name-only", "--format=%an", "HEAD")
	if !strings.Contains(show, "Tove") || strings.Contains(show, "lead-draft.md") {
		t.Errorf("HEAD = %q", show)
	}
}

// Tove and Mara both change one line; Mara merges Tove's branch in.
func conflict(t *testing.T) (map[string]string, *CLI) {
	t.Helper()
	ctx := testCtx(t)
	_, wts := worktrees(t, "tove", "mara")
	g := New()
	write(t, filepath.Join(wts["tove"], "README"), "tove's line\n")
	write(t, filepath.Join(wts["mara"], "README"), "mara's line\n")
	write(t, filepath.Join(wts["tove"], "my file.txt"), "a space in the name\n")
	write(t, filepath.Join(wts["mara"], "my file.txt"), "another\n")
	for _, a := range []string{"tove", "mara"} {
		if _, err := g.CommitAll(ctx, wts[a], a+"'s change", Author{Name: a, Email: a + "@foreman.invalid"}); err != nil {
			t.Fatal(err)
		}
	}
	return wts, g
}

func TestMergeLeavesConflictsThenCommitConcludesIt(t *testing.T) {
	ctx := testCtx(t)
	wts, g := conflict(t)
	mara := Author{Name: "Mara", Email: "mara@foreman.invalid"}
	files, err := g.Merge(ctx, wts["mara"], "wt/tove/main", mara)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(files, "|") != "README|my file.txt" {
		t.Errorf("conflicts %q", files)
	}
	// While markers remain, commit refuses and names the files.
	var left *ConflictsError
	if _, err := g.CommitAll(ctx, wts["mara"], "merged", mara); !errors.As(err, &left) || len(left.Files) != 2 {
		t.Fatalf("with markers: %v", err)
	}
	// A second merge or a switch is refused while the merge is unfinished.
	if _, err := g.Merge(ctx, wts["mara"], "wt/tove/main", mara); !errors.Is(err, ErrUncommitted) {
		t.Errorf("merge mid-merge: %v", err)
	}
	if _, err := g.Switch(ctx, wts["mara"], "wt/mara/x", "main"); !errors.Is(err, ErrUncommitted) {
		t.Errorf("switch mid-merge: %v", err)
	}
	write(t, filepath.Join(wts["mara"], "README"), "both lines\n")
	if _, err := g.CommitAll(ctx, wts["mara"], "merged", mara); !errors.As(err, &left) || strings.Join(left.Files, "|") != "my file.txt" {
		t.Fatalf("one file left: %v", err)
	}
	write(t, filepath.Join(wts["mara"], "my file.txt"), "resolved\n")
	if _, err := g.CommitAll(ctx, wts["mara"], "merged", mara); err != nil {
		t.Fatal(err)
	}
	if parents := strings.Fields(gitOut(t, wts["mara"], "rev-list", "--parents", "-n1", "HEAD")); len(parents) != 3 {
		t.Errorf("not a merge commit: %v", parents)
	}
	if n, err := g.Ahead(ctx, wts["mara"], "wt/tove/main", "wt/mara/main"); err != nil || n != 0 {
		t.Errorf("tove's work not in mara's branch: %d, %v", n, err)
	}
}

// Deleting a conflicted file resolves it too.
func TestCommitConcludesAMergeResolvedByDeleting(t *testing.T) {
	ctx := testCtx(t)
	wts, g := conflict(t)
	mara := Author{Name: "Mara", Email: "mara@foreman.invalid"}
	if _, err := g.Merge(ctx, wts["mara"], "wt/tove/main", mara); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(wts["mara"], "README"), "resolved\n")
	os.Remove(filepath.Join(wts["mara"], "my file.txt"))
	if _, err := g.CommitAll(ctx, wts["mara"], "merged", mara); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(wts["mara"], "my file.txt")); err == nil {
		t.Error("the deleted file came back")
	}
}

func TestMergeIsCleanWithoutConflicts(t *testing.T) {
	ctx := testCtx(t)
	r, wts := worktrees(t, "tove", "mara")
	g := New()
	write(t, filepath.Join(wts["tove"], "cal.go"), "package cal\n")
	if _, err := g.CommitAll(ctx, wts["tove"], "cal", tove); err != nil {
		t.Fatal(err)
	}
	mara := Author{Name: "Mara", Email: "mara@foreman.invalid"}
	if files, err := g.Merge(ctx, wts["mara"], "wt/tove/main", mara); err != nil || files != nil {
		t.Fatalf("%v, %v", files, err)
	}
	if _, err := os.Stat(filepath.Join(wts["mara"], "cal.go")); err != nil {
		t.Error("tove's file didn't arrive")
	}
	// Up to date: nothing happens, no error.
	if files, err := g.Merge(ctx, wts["mara"], "wt/tove/main", mara); err != nil || files != nil {
		t.Errorf("again: %v, %v", files, err)
	}
	if n, _ := g.Ahead(ctx, r, "wt/tove/main", "main"); n != 1 {
		t.Errorf("ahead of main: %d", n)
	}
	write(t, filepath.Join(wts["mara"], "wip"), "x\n")
	if _, err := g.Merge(ctx, wts["mara"], "main", mara); !errors.Is(err, ErrUncommitted) {
		t.Errorf("with changes: %v", err)
	}
}

func TestHasBranch(t *testing.T) {
	ctx := testCtx(t)
	_, wts := worktrees(t, "tove")
	g := New()
	if !g.HasBranch(ctx, wts["tove"], "main") || !g.HasBranch(ctx, wts["tove"], "wt/tove/main") || g.HasBranch(ctx, wts["tove"], "wt/tove/none") {
		t.Error("wrong answer")
	}
}

func TestAbortMergePutsTheBranchBack(t *testing.T) {
	ctx := testCtx(t)
	wts, g := conflict(t)
	mara := Author{Name: "Mara", Email: "mara@foreman.invalid"}
	if err := g.AbortMerge(ctx, wts["mara"]); !errors.Is(err, ErrNoMerge) {
		t.Errorf("no merge yet: %v", err)
	}
	before := gitOut(t, wts["mara"], "rev-parse", "HEAD")
	if _, err := g.Merge(ctx, wts["mara"], "wt/tove/main", mara); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(wts["mara"], "README"), "half resolved\n")
	if err := g.AbortMerge(ctx, wts["mara"]); err != nil {
		t.Fatal(err)
	}
	if clean, err := g.Clean(ctx, wts["mara"]); err != nil || !clean {
		t.Errorf("not clean after the abort: %v, %v", clean, err)
	}
	if after := gitOut(t, wts["mara"], "rev-parse", "HEAD"); after != before {
		t.Error("the branch moved")
	}
	if data, _ := os.ReadFile(filepath.Join(wts["mara"], "README")); string(data) != "mara's line\n" {
		t.Errorf("README is %q", data)
	}
}

func TestBranchesAndContains(t *testing.T) {
	ctx := testCtx(t)
	dir := repo(t)
	g := New()
	write(t, filepath.Join(dir, "a"), "a\n")
	if err := g.Commit(ctx, dir, "first", "a"); err != nil {
		t.Fatal(err)
	}
	for _, b := range []string{"lead/atlas/integration", "lead/atlas/x", "lead/atlasy/z", "wt/tove/LED-44"} {
		run(ctx, dir, "branch", b)
	}
	if got, err := g.Branches(ctx, dir, "lead/atlas/"); err != nil || !slices.Equal(got, []string{"lead/atlas/integration", "lead/atlas/x"}) {
		t.Errorf("branches %v %v", got, err)
	}
	if got, _ := g.Branches(ctx, dir, "lead/nobody/"); len(got) != 0 {
		t.Errorf("no such branches: %v", got)
	}
	// Tove commits on her branch: the lead's doesn't contain it until merged.
	run(ctx, dir, "checkout", "-q", "wt/tove/LED-44")
	write(t, filepath.Join(dir, "b"), "b\n")
	if err := g.Commit(ctx, dir, "tove", "b"); err != nil {
		t.Fatal(err)
	}
	if in, err := g.Contains(ctx, dir, "lead/atlas/integration", "wt/tove/LED-44"); err != nil || in {
		t.Errorf("before the merge: %v %v", in, err)
	}
	run(ctx, dir, "checkout", "-q", "lead/atlas/integration")
	if _, err := run(ctx, dir, "-c", "user.name=t", "-c", "user.email=t@t", "merge", "-q", "--no-ff", "-m", "merge", "wt/tove/LED-44"); err != nil {
		t.Fatal(err)
	}
	if in, err := g.Contains(ctx, dir, "lead/atlas/integration", "wt/tove/LED-44"); err != nil || !in {
		t.Errorf("after the merge: %v %v", in, err)
	}
	if _, err := g.Contains(ctx, dir, "lead/atlas/integration", "wt/tove/nope"); err == nil {
		t.Error("an unknown branch is an error, not 'not contained'")
	}
}

// Holders lists every other branch, local or a remote's, whose history has
// all of a branch: where its commits are.
func TestHolders(t *testing.T) {
	ctx := testCtx(t)
	dir := repo(t)
	g := New()
	write(t, filepath.Join(dir, "a"), "a\n")
	if err := g.Commit(ctx, dir, "first", "a"); err != nil {
		t.Fatal(err)
	}
	for _, b := range []string{"release/1.0", "feature/x", "lead/atlas/integration", "wt/tove/LED-44"} {
		run(ctx, dir, "branch", b)
	}
	run(ctx, dir, "checkout", "-q", "wt/tove/LED-44")
	write(t, filepath.Join(dir, "b"), "b\n")
	if err := g.Commit(ctx, dir, "tove", "b"); err != nil {
		t.Fatal(err)
	}
	if local, up, err := g.Holders(ctx, dir, "wt/tove/LED-44"); err != nil || len(local)+len(up) != 0 {
		t.Errorf("before any merge: %v %v %v", local, up, err)
	}
	run(ctx, dir, "update-ref", "refs/heads/lead/atlas/integration", "wt/tove/LED-44")
	run(ctx, dir, "update-ref", "refs/remotes/origin/main", "wt/tove/LED-44")
	run(ctx, dir, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	if local, up, err := g.Holders(ctx, dir, "wt/tove/LED-44"); err != nil || !slices.Equal(local, []string{"lead/atlas/integration"}) || !slices.Equal(up, []string{"origin/main"}) {
		t.Errorf("held by the lead's branch and upstream's main, not itself: %v %v %v", local, up, err)
	}
	if local, up, _ := g.Holders(ctx, dir, "release/1.0"); !slices.Equal(local, []string{"feature/x", "lead/atlas/integration", "main", "wt/tove/LED-44"}) || !slices.Equal(up, []string{"origin/main"}) {
		t.Errorf("an older commit: %v %v", local, up)
	}
	if _, _, err := g.Holders(ctx, dir, "wt/tove/nope"); err == nil {
		t.Error("an unknown branch is an error, not held by none")
	}
	if _, _, err := g.Holders(ctx, dir, "-x"); !errors.Is(err, ErrBadBranch) {
		t.Errorf("option-like: %v", err)
	}
}

func TestBranchPrefix(t *testing.T) {
	for _, tc := range []struct {
		project, agent, team string
		lead                 bool
		prefix               string
	}{
		{"ledger", "tove", "atlas", false, "wt/ledger/tove/"},
		{"ledger", "mara", "atlas", true, "lead/ledger/atlas/"},
		{"suite", "mara", "atlas", true, "lead/suite/atlas/"},
	} {
		if got := BranchPrefix(tc.project, tc.agent, tc.team, tc.lead); got != tc.prefix {
			t.Errorf("prefix %+v: %q", tc, got)
		}
	}
}

// An idle worktree with edits names its topic where it stands, the edits kept; a worktree on a
// branch, or a name taken, is refused and nothing moves.
func TestName(t *testing.T) {
	ctx := testCtx(t)
	r := codeRepo(t, "main")
	g := New()
	wt := filepath.Join(t.TempDir(), "tove")
	if err := g.Prepare(ctx, r, wt, "", "main"); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(wt, "README"), "edited while idle\n")
	if err := g.Name(ctx, wt, "wt/tove/LED-1"); err != nil {
		t.Fatal(err)
	}
	if on, _ := g.Branch(ctx, wt); on != "wt/tove/LED-1" {
		t.Errorf("on %q", on)
	}
	if data, _ := os.ReadFile(filepath.Join(wt, "README")); string(data) != "edited while idle\n" {
		t.Errorf("the edit was lost: %q", data)
	}
	if err := g.Name(ctx, wt, "wt/tove/LED-2"); !errors.Is(err, ErrNotDetached) {
		t.Errorf("on a branch: %v", err)
	}
	other := filepath.Join(t.TempDir(), "mara")
	if err := g.Prepare(ctx, r, other, "", "main"); err != nil {
		t.Fatal(err)
	}
	if err := g.Name(ctx, other, "wt/tove/LED-1"); !errors.Is(err, ErrBranchExists) {
		t.Errorf("taken: %v", err)
	}
	if on, _ := g.Branch(ctx, other); on != "" {
		t.Errorf("moved to %q", on)
	}
	if err := g.Name(ctx, other, "-x"); !errors.Is(err, ErrBadBranch) {
		t.Errorf("option-like: %v", err)
	}
}

// A conflicted file the agent replaced with a symlink out is never read: a
// host file's conflict markers don't count (nor show whether it has any).
func TestCommitNeverReadsThroughASymlinkInAConflict(t *testing.T) {
	ctx := testCtx(t)
	wts, g := conflict(t)
	wt, mara := wts["mara"], Author{Name: "Mara", Email: "mara@x"}
	if _, err := g.Merge(ctx, wt, "wt/tove/main", mara); err != nil {
		t.Fatal(err)
	}
	host := filepath.Join(t.TempDir(), "host.txt")
	write(t, host, "<<<<<<< ours\nthe CEO's\n>>>>>>> theirs\n")
	write(t, filepath.Join(wt, "my file.txt"), "resolved\n")
	if err := os.Remove(filepath.Join(wt, "README")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(host, filepath.Join(wt, "README")); err != nil {
		t.Fatal(err)
	}
	var left *ConflictsError
	if _, err := g.CommitAll(ctx, wt, "resolved", mara); errors.As(err, &left) {
		t.Errorf("read the host file through the symlink: %v", left.Files)
	}
}
