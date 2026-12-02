package git

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// An agent can make its worktree's .gitmodules a symlink to any path on the
// host. set_submodule adding a submodule must not write through it: here to
// a missing file outside the worktree, which git config --file would create
// (as ~/.zshenv, say), holding the agent's url.
func TestSetSubmoduleNeverWritesThroughASymlinkedGitmodules(t *testing.T) {
	ctx := testCtx(t)
	_, libDir, _, _, wts := withSubmodule(t, "tove")
	wt := wts["tove"]
	victim := filepath.Join(t.TempDir(), "zshenv")
	plantGitmodules(t, wt, func(path string) error { return os.Symlink(victim, path) })

	_, err := local().SetSubmodule(ctx, wt, "lib/second", "v1", "file://"+libDir, "Add lib/second", tove)
	t.Logf("set_submodule: %v", err)
	if _, err := os.Lstat(victim); err == nil {
		t.Fatalf("set_submodule wrote %s through the worktree's .gitmodules:\n%s", victim, read(t, victim))
	}
}

// A symlinked .gitmodules names a host file holding valid config, or a FIFO
// stands in its place: Foreman's reads of the submodules (the sync) never
// parse the one nor hang on the other, and set_submodule adds nothing
// through either. Nothing outside the worktree changes.
func TestPlantedGitmodulesAreNeverReadOrWritten(t *testing.T) {
	for _, tc := range []struct {
		name  string
		plant func(t *testing.T, path, outside string) error
	}{
		{"symlink", func(t *testing.T, path, outside string) error {
			// Valid config, naming a submodule the branch doesn't have.
			write(t, outside, "[submodule \"bait\"]\n\tpath = lib/dep\n\turl = https://example.invalid/bait\n")
			return os.Symlink(outside, path)
		}},
		{"fifo", func(t *testing.T, path, outside string) error {
			return syscall.Mkfifo(path, 0o644)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := testCtx(t)
			_, libDir, _, _, wts := withSubmodule(t, "tove")
			wt, g := wts["tove"], local()
			if err := g.SyncSubmodules(ctx, wt, false); err != nil {
				t.Fatal(err)
			}
			outside := filepath.Join(t.TempDir(), "host-file")
			plantGitmodules(t, wt, func(path string) error { return tc.plant(t, path, outside) })
			before, _ := os.ReadFile(outside)

			// The reads: the sync's names and URLs come from the index, where
			// .gitmodules is what the branch committed.
			names, err := submoduleNames(ctx, wt)
			if err != nil || len(names) != 1 || names["lib/dep"] != "lib/dep" {
				t.Errorf("names %v, %v: not the committed .gitmodules", names, err)
			}
			urls, err := submoduleURLs(ctx, wt)
			if err != nil || len(urls) != 1 || urls["lib/dep"] != "file://"+libDir {
				t.Errorf("urls %v, %v: not the committed .gitmodules", urls, err)
			}
			if err := g.SyncSubmodules(ctx, wt, false); err != nil {
				t.Errorf("sync: %v", err)
			}
			// The write: refused, since .gitmodules isn't the committed one.
			if _, err := g.SetSubmodule(ctx, wt, "lib/second", "v1", "file://"+libDir, "Add lib/second", tove); err == nil {
				t.Error("set_submodule added a submodule over a planted .gitmodules")
			}
			if after, _ := os.ReadFile(outside); string(after) != string(before) {
				t.Errorf("the file outside the worktree changed:\n%s", after)
			}
			if got := gitOut(t, wt, "show", "HEAD:.gitmodules"); got != gitOut(t, wt, "show", ":.gitmodules") {
				t.Errorf("the index's .gitmodules changed:\n%s", gitOut(t, wt, "show", ":.gitmodules"))
			}
		})
	}
}

// plantGitmodules replaces the worktree's .gitmodules, as its agent can, with
// what plant makes at its path.
func plantGitmodules(t *testing.T, wt string, plant func(path string) error) {
	t.Helper()
	path := filepath.Join(wt, ".gitmodules")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := plant(path); err != nil {
		t.Fatal(err)
	}
}

// The worktree's file is put in place by rename: a symlink an agent swaps in
// after the check is replaced, and what it names is left as it was.
func TestRenameIntoReplacesASymlink(t *testing.T) {
	dir, outside := t.TempDir(), filepath.Join(t.TempDir(), "host-file")
	write(t, outside, "the CEO's\n")
	if err := os.Symlink(outside, filepath.Join(dir, ".gitmodules")); err != nil {
		t.Fatal(err)
	}
	if err := renameInto(dir, ".gitmodules", []byte("new\n")); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(filepath.Join(dir, ".gitmodules")); err != nil || !info.Mode().IsRegular() {
		t.Errorf("not a regular file: %v, %v", info, err)
	}
	if read(t, filepath.Join(dir, ".gitmodules")) != "new\n" || read(t, outside) != "the CEO's\n" {
		t.Error("written through the symlink")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("left behind: %v", entries)
	}
}

// An agent's own edit to .gitmodules, not committed, isn't lost to an added
// submodule: set_submodule refuses until it is committed. Then the add goes
// through, the worktree's file the index's.
func TestSetSubmoduleKeepsUncommittedGitmodulesEdits(t *testing.T) {
	ctx := testCtx(t)
	_, libDir, v1, _, wts := withSubmodule(t, "tove")
	wt, g := wts["tove"], local()
	edited := read(t, filepath.Join(wt, ".gitmodules")) + "\tbranch = main\n"
	write(t, filepath.Join(wt, ".gitmodules"), edited)
	if _, err := g.SetSubmodule(ctx, wt, "lib/second", "v1", "file://"+libDir, "Add", tove); !errors.Is(err, ErrGitmodulesChanged) {
		t.Fatalf("over an edit not committed: %v", err)
	}
	if read(t, filepath.Join(wt, ".gitmodules")) != edited {
		t.Error("the agent's edit was lost")
	}
	if _, err := g.CommitAll(ctx, wt, "track main", tove); err != nil {
		t.Fatal(err)
	}
	if _, err := g.SetSubmodule(ctx, wt, "lib/second", "v1", "file://"+libDir, "Add", tove); err != nil {
		t.Fatal(err)
	}
	if got := gitOut(t, wt, "rev-parse", "HEAD:lib/second"); got != v1 {
		t.Errorf("pinned %s", got)
	}
	committed := gitOut(t, wt, "show", "HEAD:.gitmodules")
	if got := read(t, filepath.Join(wt, ".gitmodules")); strings.TrimSpace(got) != committed || !strings.Contains(got, "branch = main") || !strings.Contains(got, "lib/second") {
		t.Errorf("the worktree's .gitmodules:\n%s\ncommitted:\n%s", got, committed)
	}
}
