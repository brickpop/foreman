package git

import (
	"os"
	"path/filepath"
	"testing"
)

// Proof (Audy, 2026-12-02): linkSubmodule writes the submodule's .git link
// through a symlink the agent put in its path, so Foreman creates a .git
// file in any folder the CEO can write (here "victim", for ~ say).
func TestLinkSubmoduleNeverWritesOutsideTheWorktree(t *testing.T) {
	ctx := testCtx(t)
	root := t.TempDir()
	wt, victim := filepath.Join(root, "wt"), filepath.Join(root, "victim")
	for _, d := range []string{wt, victim} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(victim, filepath.Join(wt, "lib")); err != nil {
		t.Fatal(err)
	}
	_ = linkSubmodule(ctx, wt, filepath.Join(root, "record", "modules", "dep"), filepath.Join(wt, "lib", "dep"), "https://example.invalid/dep")
	if _, err := os.Lstat(filepath.Join(victim, "dep", ".git")); err == nil {
		t.Error("linkSubmodule wrote a .git link outside the worktree, through a symlinked folder")
	}
}
