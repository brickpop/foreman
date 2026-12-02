package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Two branches that each changed something: the merge is a commit of its
// own, by the author, with git merge's message, and both changes arrive.
func TestMergeMakesAMergeCommit(t *testing.T) {
	ctx := testCtx(t)
	_, wts := worktrees(t, "tove", "mara")
	g := New()
	mara := Author{Name: "Mara", Email: "mara@foreman.invalid"}
	write(t, filepath.Join(wts["tove"], "cal.go"), "package cal\n")
	write(t, filepath.Join(wts["mara"], "pay.go"), "package pay\n")
	for a, by := range map[string]Author{"tove": tove, "mara": mara} {
		if _, err := g.CommitAll(ctx, wts[a], a+"'s file", by); err != nil {
			t.Fatal(err)
		}
	}
	before := gitOut(t, wts["mara"], "rev-parse", "HEAD")
	if files, err := g.Merge(ctx, wts["mara"], "refs/heads/wt/tove/main", mara); err != nil || files != nil {
		t.Fatalf("%v, %v", files, err)
	}
	wt := wts["mara"]
	if got := gitOut(t, wt, "log", "-1", "--format=%P|%an <%ae>|%s"); got != before+" "+gitOut(t, wt, "rev-parse", "wt/tove/main")+"|Mara <mara@foreman.invalid>|Merge branch 'wt/tove/main' into wt/mara/main" {
		t.Errorf("the merge commit: %s", got)
	}
	if b := branchOf(t, wt); b != "wt/mara/main" {
		t.Errorf("on %q", b)
	}
	for _, f := range []string{"cal.go", "pay.go"} {
		if _, err := os.Stat(filepath.Join(wt, f)); err != nil {
			t.Errorf("%s isn't in the worktree", f)
		}
	}
	if clean, err := g.Clean(ctx, wt); err != nil || !clean {
		t.Errorf("not clean after the merge: %v, %v", clean, err)
	}
	if merging, _ := g.Merging(ctx, wt); merging {
		t.Error("a clean merge left a merge open")
	}
}

// A conflict leaves git merge's markers, and the merge open on the index:
// unmerged names the files, and abort puts everything back.
func TestMergeConflictMarkersThenAbort(t *testing.T) {
	ctx := testCtx(t)
	wts, g := conflict(t)
	mara := Author{Name: "Mara", Email: "mara@foreman.invalid"}
	wt := wts["mara"]
	before := gitOut(t, wt, "rev-parse", "HEAD")
	files, err := g.Merge(ctx, wt, "wt/tove/main", mara)
	if err != nil || strings.Join(files, "|") != "README|my file.txt" {
		t.Fatalf("conflicts %q, %v", files, err)
	}
	if got := read(t, filepath.Join(wt, "README")); got != "<<<<<<< HEAD\nmara's line\n=======\ntove's line\n>>>>>>> wt/tove/main\n" {
		t.Errorf("README:\n%s", got)
	}
	if left, err := g.unmerged(ctx, wt); err != nil || !slices.Equal(left, files) {
		t.Errorf("unmerged %q, %v", left, err)
	}
	if got := gitOut(t, wt, "rev-parse", "MERGE_HEAD"); got != gitOut(t, wt, "rev-parse", "wt/tove/main") {
		t.Errorf("MERGE_HEAD %s", got)
	}
	if err := g.AbortMerge(ctx, wt); err != nil {
		t.Fatal(err)
	}
	if clean, err := g.Clean(ctx, wt); err != nil || !clean || gitOut(t, wt, "rev-parse", "HEAD") != before {
		t.Errorf("after the abort: clean %v, %v", clean, err)
	}
	if got := read(t, filepath.Join(wt, "README")); got != "mara's line\n" {
		t.Errorf("README after the abort: %q", got)
	}
}

// pinned makes tove's and ilya's branches move lib/dep apart from v1: tove's
// to v2, ilya's to v3, a commit after v2 (a fast-forward of tove's pin), made
// in lib, or with elsewhere only in a clone of lib Foreman knows nothing of,
// which it returns. Only tove's worktree is synced: ilya's pin may be one
// Foreman can't fetch.
func pinned(t *testing.T, elsewhere bool) (wts map[string]string, v3, store string) {
	t.Helper()
	ctx := testCtx(t)
	_, libDir, _, v2, wts := withSubmodule(t, "tove", "ilya")
	g := local()
	store = libDir
	if elsewhere {
		store = filepath.Join(t.TempDir(), "elsewhere")
		if out, err := exec.Command("git", "clone", "--quiet", libDir, store).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	write(t, filepath.Join(store, "lib.sol"), "v3\n")
	if err := New().Commit(ctx, store, "v3", "lib.sol"); err != nil {
		t.Fatal(err)
	}
	v3 = gitOut(t, store, "rev-parse", "HEAD")
	if err := g.SyncSubmodules(ctx, wts["tove"], false); err != nil {
		t.Fatal(err)
	}
	// Foreman's copy of lib for tove's worktree, which holds the commits
	// fetched there: v3 too, unless it is elsewhere.
	if !elsewhere {
		copy := filepath.Join(gitOut(t, wts["tove"], "rev-parse", "--absolute-git-dir"), "modules", "lib", "dep")
		if out, err := exec.Command("git", "--git-dir="+copy, "fetch", "--quiet", libDir, v3).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	if _, err := g.SetSubmodule(ctx, wts["tove"], "lib/dep", v2, "", "to v2", tove); err != nil {
		t.Fatal(err)
	}
	gitOut(t, wts["ilya"], "update-index", "--cacheinfo", "160000,"+v3+",lib/dep")
	gitOut(t, wts["ilya"], "-c", "user.name=Ilya", "-c", "user.email=ilya@x", "commit", "--quiet", "-m", "to v3")
	return wts, v3, store
}

// plantModule points tove's lib/dep at a git folder of the agent's making, whose
// object store also reads those named by alternates, if any.
func plantModule(t *testing.T, wt string, alternates ...string) {
	t.Helper()
	planted := filepath.Join(filepath.Dir(wt), "planted")
	if out, err := exec.Command("git", "init", "--quiet", "--bare", planted).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if len(alternates) > 0 {
		write(t, filepath.Join(planted, "objects", "info", "alternates"), strings.Join(alternates, "\n")+"\n")
	}
	if err := os.Remove(filepath.Join(wt, "lib", "dep", ".git")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(wt, "lib", "dep", ".git"), "gitdir: "+planted+"\n")
}

// Both sides moved a pin, one a fast-forward of the other: git resolves it
// from Foreman's copy of the submodule, never the one the worktree's .git
// names (here an empty repo, where the commits aren't).
func TestMergeResolvesAPinFastForwardFromForemansCopy(t *testing.T) {
	ctx := testCtx(t)
	wts, v3, _ := pinned(t, false)
	wt := wts["tove"]
	plantModule(t, wt)
	if files, err := local().Merge(ctx, wt, "wt/ilya/main", tove); err != nil || files != nil {
		t.Fatalf("%v, %v", files, err)
	}
	if got := gitOut(t, wt, "rev-parse", "HEAD:lib/dep"); got != v3 {
		t.Errorf("lib/dep at %s, want %s", got, v3)
	}
	if parents := strings.Fields(gitOut(t, wt, "log", "-1", "--format=%P")); len(parents) != 2 {
		t.Errorf("not a merge commit: %v", parents)
	}
}

// The commit a pin moves to is only in an object store the agent's planted
// git folder names through its alternates: git must not read them, so the
// pins conflict. Run from the agent's worktree, as git merge runs, git takes
// it for the work tree, opens the planted folder and finds the commit: the
// check below shows this setup catches a merge that does.
func TestMergeNeverReadsAPlantedSubmoduleRepo(t *testing.T) {
	ctx := testCtx(t)
	wts, _, elsewhere := pinned(t, true)
	wt := wts["tove"]
	plantModule(t, wt, filepath.Join(elsewhere, ".git", "objects"))

	record := gitOut(t, wt, "rev-parse", "--absolute-git-dir")
	trap := exec.Command("git", "-C", wt, "--git-dir="+record, "merge-tree", "--write-tree", "HEAD", "wt/ilya/main")
	trap.Env = append(os.Environ(), "GIT_NO_LAZY_FETCH=1")
	if out, err := trap.CombinedOutput(); err != nil {
		t.Fatalf("the setup doesn't catch git reading the planted folder: merge-tree from the worktree: %v %s", err, out)
	}

	files, err := local().Merge(ctx, wt, "wt/ilya/main", tove)
	if err != nil || !slices.Equal(files, []string{"lib/dep"}) {
		t.Fatalf("conflicts %v, %v: the merge read the planted folder", files, err)
	}
}

// A merge that fails after it was applied to the worktree, clean (moving
// HEAD fails) or conflicted (writing the merge files fails), puts the
// worktree back: clean, at the commit it was on, with no merge open, so
// nothing half-merged can be committed.
func TestAFailedMergePutsTheWorktreeBack(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, wts map[string]string, g *CLI)
		block string // made in the worktree's git folder, so a step fails
		dir   bool
	}{
		{"clean", func(t *testing.T, wts map[string]string, g *CLI) {
			ctx := testCtx(t)
			write(t, filepath.Join(wts["tove"], "cal.go"), "package cal\n")
			write(t, filepath.Join(wts["mara"], "pay.go"), "package pay\n")
			for a, by := range map[string]Author{"tove": tove, "mara": {Name: "Mara", Email: "mara@foreman.invalid"}} {
				if _, err := g.CommitAll(ctx, wts[a], a+"'s file", by); err != nil {
					t.Fatal(err)
				}
			}
		}, "HEAD.lock", false},
		{"conflicted", nil, "MERGE_MSG", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := testCtx(t)
			var wts map[string]string
			var g *CLI
			if tc.setup != nil {
				_, wts = worktrees(t, "tove", "mara")
				g = New()
				tc.setup(t, wts, g)
			} else {
				wts, g = conflict(t)
			}
			wt := wts["mara"]
			before, files := gitOut(t, wt, "rev-parse", "HEAD"), gitOut(t, wt, "ls-files", "-s")
			blocked := filepath.Join(gitOut(t, wt, "rev-parse", "--absolute-git-dir"), tc.block)
			if tc.dir {
				if err := os.Mkdir(blocked, 0o755); err != nil {
					t.Fatal(err)
				}
			} else {
				write(t, blocked, "")
			}
			if _, err := g.Merge(ctx, wt, "wt/tove/main", Author{Name: "Mara", Email: "mara@foreman.invalid"}); err == nil {
				t.Fatal("the merge didn't fail")
			}
			if err := os.Remove(blocked); err != nil {
				t.Fatal(err)
			}
			if merging, _ := g.Merging(ctx, wt); merging {
				t.Error("a merge was left open")
			}
			if clean, err := g.Clean(ctx, wt); err != nil || !clean {
				t.Errorf("not clean: %v, %v", clean, err)
			}
			if gitOut(t, wt, "rev-parse", "HEAD") != before || gitOut(t, wt, "ls-files", "-s") != files {
				t.Error("not back at the commit it was on")
			}
			for _, f := range []string{"cal.go", "MERGE_MSG"} {
				if _, err := os.Stat(filepath.Join(wt, f)); err == nil {
					t.Errorf("%s was left in the worktree", f)
				}
			}
			if tc.setup == nil && read(t, filepath.Join(wt, "README")) != "mara's line\n" {
				t.Errorf("README: %q", read(t, filepath.Join(wt, "README")))
			}
		})
	}
}
