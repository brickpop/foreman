package git

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// machines: two clones of one HQ (a bare origin), as on two machines, each
// with one commit pushed.
func machines(t *testing.T) (g *CLI, a, b, origin string) {
	t.Helper()
	g = New()
	a = codeRepo(t, "main")
	origin = filepath.Join(t.TempDir(), "hq.git")
	mustRun(t, a, "clone", "--quiet", "--bare", a, origin)
	mustRun(t, a, "remote", "add", "origin", origin)
	mustRun(t, a, "fetch", "--quiet", "origin")
	b = filepath.Join(t.TempDir(), "b")
	mustRun(t, a, "clone", "--quiet", origin, b)
	return g, a, b, origin
}

// commitOn commits file with content in dir.
func commitOn(t *testing.T, dir, file, content string) string {
	t.Helper()
	write(t, filepath.Join(dir, file), content)
	mustRun(t, dir, "add", file)
	mustRun(t, dir, "commit", "--quiet", "-m", "edit "+file)
	return mustRun(t, dir, "rev-parse", "HEAD")
}

// The usual handover: one machine pushed, the other fast-forwards.
func TestPullFastForwards(t *testing.T) {
	ctx := testCtx(t)
	g, a, b, _ := machines(t)
	head := commitOn(t, a, "teams.toml", "atlas\n")
	if err := g.Push(ctx, a, "main"); err != nil {
		t.Fatal(err)
	}
	if err := g.Pull(ctx, b, "main"); err != nil {
		t.Fatal(err)
	}
	if got := mustRun(t, b, "rev-parse", "HEAD"); got != head {
		t.Errorf("b at %s, want %s", got, head)
	}
	if err := g.Pull(ctx, b, "main"); err != nil {
		t.Errorf("nothing new: %v", err)
	}
	// Uncommitted changes the fast-forward doesn't touch stay as they are.
	write(t, filepath.Join(b, "draft.md"), "mine\n")
	head = commitOn(t, a, "index.md", "home\n")
	if err := g.Push(ctx, a, "main"); err != nil {
		t.Fatal(err)
	}
	if err := g.Pull(ctx, b, "main"); err != nil {
		t.Fatal(err)
	}
	if got := mustRun(t, b, "rev-parse", "HEAD"); got != head {
		t.Errorf("b at %s, want %s", got, head)
	}
	if data, _ := os.ReadFile(filepath.Join(b, "draft.md")); string(data) != "mine\n" {
		t.Errorf("the uncommitted file: %q", data)
	}
}

// Both machines committed: a merge, by the CEO's git, then a push.
func TestPullMergesWhatBothDid(t *testing.T) {
	ctx := testCtx(t)
	g, a, b, _ := machines(t)
	theirs := commitOn(t, a, "a.md", "a\n")
	if err := g.Push(ctx, a, "main"); err != nil {
		t.Fatal(err)
	}
	ours := commitOn(t, b, "b.md", "b\n")
	if err := g.Push(ctx, b, "main"); err == nil {
		t.Error("pushed over origin's commits")
	}
	if err := g.Pull(ctx, b, "main"); err != nil {
		t.Fatal(err)
	}
	if parents := mustRun(t, b, "log", "-1", "--format=%P"); parents != ours+" "+theirs {
		t.Errorf("merge parents %q", parents)
	}
	if err := g.Push(ctx, b, "main"); err != nil {
		t.Errorf("push after the merge: %v", err)
	}
}

// A conflict leaves the HQ exactly as it was, saying which files.
func TestPullAbortsAConflict(t *testing.T) {
	ctx := testCtx(t)
	g, a, b, _ := machines(t)
	commitOn(t, a, "README", "from a\n")
	if err := g.Push(ctx, a, "main"); err != nil {
		t.Fatal(err)
	}
	ours := commitOn(t, b, "README", "from b\n")
	err := g.Pull(ctx, b, "main")
	if !errors.Is(err, ErrConflict) || !strings.Contains(err.Error(), "README") {
		t.Errorf("err %v", err)
	}
	if merging, _ := g.Merging(ctx, b); merging || mustRun(t, b, "rev-parse", "HEAD") != ours {
		t.Error("left mid-merge, or moved")
	}
	if clean, _ := g.Clean(ctx, b); !clean {
		t.Error("left changes behind")
	}
}

// With uncommitted changes, only a fast-forward: a merge could lose them
// (git can't always put them back after an abort).
func TestPullNeverMergesOverUncommittedChanges(t *testing.T) {
	ctx := testCtx(t)
	g, a, b, _ := machines(t)
	commitOn(t, a, "a.md", "a\n")
	if err := g.Push(ctx, a, "main"); err != nil {
		t.Fatal(err)
	}
	ours := commitOn(t, b, "b.md", "b\n")
	write(t, filepath.Join(b, "b.md"), "editing\n")
	if err := g.Pull(ctx, b, "main"); !errors.Is(err, ErrUncommitted) {
		t.Errorf("err %v", err)
	}
	if mustRun(t, b, "rev-parse", "HEAD") != ours {
		t.Error("moved")
	}
	if data, _ := os.ReadFile(filepath.Join(b, "b.md")); string(data) != "editing\n" {
		t.Errorf("the edit: %q", data)
	}
	// A fast-forward over a file being edited: git refuses, touching nothing.
	_, c, d, _ := machines(t)
	commitOn(t, c, "README", "new\n")
	if err := g.Push(ctx, c, "main"); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(d, "README"), "editing\n")
	if err := g.Pull(ctx, d, "main"); err == nil {
		t.Error("fast-forwarded over an edited file")
	}
	if data, _ := os.ReadFile(filepath.Join(d, "README")); string(data) != "editing\n" {
		t.Errorf("the edit: %q", data)
	}
}

func TestPullAndPushEdges(t *testing.T) {
	ctx := testCtx(t)
	g := New()
	alone := codeRepo(t, "main")
	if err := g.Pull(ctx, alone, "main"); !errors.Is(err, ErrNoRemote) {
		t.Errorf("pull with no origin: %v", err)
	}
	if err := g.Push(ctx, alone, "main"); !errors.Is(err, ErrNoRemote) {
		t.Errorf("push with no origin: %v", err)
	}
	// A new, empty origin: nothing to pull, and the push makes its main.
	empty := filepath.Join(t.TempDir(), "empty.git")
	mustRun(t, alone, "init", "--quiet", "--bare", empty)
	mustRun(t, alone, "remote", "add", "origin", empty)
	if err := g.Pull(ctx, alone, "main"); err != nil {
		t.Errorf("an empty origin: %v", err)
	}
	if err := g.Push(ctx, alone, "main"); err != nil {
		t.Fatal(err)
	}
	if got := mustRun(t, empty, "rev-parse", "main"); got != mustRun(t, alone, "rev-parse", "main") {
		t.Errorf("origin's main %s", got)
	}
	// Not on the branch: never merged into another.
	_, a, b, _ := machines(t)
	commitOn(t, a, "a.md", "a\n")
	if err := g.Push(ctx, a, "main"); err != nil {
		t.Fatal(err)
	}
	mustRun(t, b, "checkout", "--quiet", "-b", "draft")
	if err := g.Pull(ctx, b, "main"); err == nil || !strings.Contains(err.Error(), "isn't on main") {
		t.Errorf("on another branch: %v", err)
	}
	// An origin that can't be reached fails, never hangs.
	mustRun(t, b, "checkout", "--quiet", "main")
	mustRun(t, b, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "gone.git"))
	if err := g.Pull(ctx, b, "main"); err == nil {
		t.Error("pull from nowhere: no error")
	}
	if err := g.Push(ctx, b, "main"); err == nil {
		t.Error("push to nowhere: no error")
	}
}

// Pull on the Repos page: a fast-forward only, in the checkout that has the
// branch, its uncommitted changes left alone, or of the ref alone when no
// checkout has it.
func TestFastForward(t *testing.T) {
	ctx := testCtx(t)
	g, a, b, _ := machines(t)
	if n, err := g.FastForward(ctx, b, "main"); n != 0 || err != nil {
		t.Errorf("nothing new: %d, %v", n, err)
	}
	commitOn(t, a, "one.md", "1\n")
	head := commitOn(t, a, "two.md", "2\n")
	if err := g.Push(ctx, a, "main"); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(b, "draft.md"), "mine\n")
	if n, err := g.FastForward(ctx, b, "main"); n != 2 || err != nil {
		t.Fatalf("checked out: %d, %v", n, err)
	}
	if got := mustRun(t, b, "rev-parse", "HEAD"); got != head {
		t.Errorf("b at %s, want %s", got, head)
	}
	if data, _ := os.ReadFile(filepath.Join(b, "draft.md")); string(data) != "mine\n" {
		t.Errorf("the uncommitted file: %q", data)
	}

	// A branch no checkout has: only its ref moves; the checkout stays.
	mustRun(t, a, "switch", "--quiet", "-c", "release")
	release := commitOn(t, a, "r.md", "r\n")
	if err := g.Push(ctx, a, "release"); err != nil {
		t.Fatal(err)
	}
	mustRun(t, b, "fetch", "--quiet", "origin")
	mustRun(t, b, "branch", "release", head)
	if n, err := g.FastForward(ctx, b, "release"); n != 1 || err != nil {
		t.Fatalf("not checked out: %d, %v", n, err)
	}
	if got := mustRun(t, b, "rev-parse", "release"); got != release {
		t.Errorf("release at %s, want %s", got, release)
	}
	if got := mustRun(t, b, "symbolic-ref", "--short", "HEAD"); got != "main" {
		t.Errorf("the checkout moved to %s", got)
	}
}

// Each side with commits of its own: refused, nothing moved, no merge made.
func TestFastForwardRefusesDiverged(t *testing.T) {
	ctx := testCtx(t)
	g, a, b, _ := machines(t)
	commitOn(t, a, "a.md", "a\n")
	if err := g.Push(ctx, a, "main"); err != nil {
		t.Fatal(err)
	}
	ours := commitOn(t, b, "b.md", "b\n")
	if _, err := g.FastForward(ctx, b, "main"); !errors.Is(err, ErrDiverged) {
		t.Errorf("diverged: %v", err)
	}
	if got := mustRun(t, b, "rev-parse", "HEAD"); got != ours {
		t.Errorf("b moved to %s", got)
	}
}

// A change the fast-forward would overwrite: git refuses, nothing moved.
func TestFastForwardKeepsAChangeInTheWay(t *testing.T) {
	ctx := testCtx(t)
	g, a, b, _ := machines(t)
	commitOn(t, a, "README", "from a\n")
	if err := g.Push(ctx, a, "main"); err != nil {
		t.Fatal(err)
	}
	before := mustRun(t, b, "rev-parse", "HEAD")
	write(t, filepath.Join(b, "README"), "mine\n")
	if _, err := g.FastForward(ctx, b, "main"); err == nil {
		t.Error("overwrote an uncommitted change")
	}
	if got := mustRun(t, b, "rev-parse", "HEAD"); got != before {
		t.Errorf("b moved to %s", got)
	}
	if data, _ := os.ReadFile(filepath.Join(b, "README")); string(data) != "mine\n" {
		t.Errorf("the change: %q", data)
	}
}

func TestFastForwardWithoutOrigin(t *testing.T) {
	g := New()
	if _, err := g.FastForward(testCtx(t), codeRepo(t, "main"), "main"); !errors.Is(err, ErrNoRemote) {
		t.Errorf("no origin: %v", err)
	}
}

// Upstream reads origin's branch as last fetched: nothing is downloaded.
func TestUpstream(t *testing.T) {
	ctx := testCtx(t)
	g, a, b, _ := machines(t)
	if ahead, behind, ok, err := g.Upstream(ctx, b, "main"); !ok || ahead != 0 || behind != 0 || err != nil {
		t.Errorf("in step: %d %d %v %v", ahead, behind, ok, err)
	}
	commitOn(t, a, "a.md", "a\n")
	if err := g.Push(ctx, a, "main"); err != nil {
		t.Fatal(err)
	}
	commitOn(t, b, "b1.md", "b\n")
	commitOn(t, b, "b2.md", "b\n")
	if _, behind, _, _ := g.Upstream(ctx, b, "main"); behind != 0 {
		t.Errorf("not fetched yet, behind %d", behind)
	}
	mustRun(t, b, "fetch", "--quiet", "origin")
	if ahead, behind, ok, err := g.Upstream(ctx, b, "main"); !ok || ahead != 2 || behind != 1 || err != nil {
		t.Errorf("diverged: %d %d %v %v", ahead, behind, ok, err)
	}
	mustRun(t, b, "branch", "local")
	if _, _, ok, err := g.Upstream(ctx, b, "local"); ok || err != nil {
		t.Errorf("origin hasn't it: %v %v", ok, err)
	}
}
