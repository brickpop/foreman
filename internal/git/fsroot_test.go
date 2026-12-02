package git

import (
	"os"
	"path/filepath"
	"testing"
)

// In an agent's worktree, Foreman's own file work stays in the agent's
// sandbox: a sync (as a switch or a start runs it) with lib a symlink the
// agent made to a folder outside creates nothing there.
func TestSyncNeverWritesThroughASymlinkedFolder(t *testing.T) {
	ctx := testCtx(t)
	_, _, _, _, wts := withSubmodule(t, "tove")
	wt := wts["tove"]
	victim := t.TempDir()
	if err := os.RemoveAll(filepath.Join(wt, "lib")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, filepath.Join(wt, "lib")); err != nil {
		t.Fatal(err)
	}
	err := local().SyncSubmodules(ctx, wt, false)
	t.Logf("sync: %v", err)
	if entries, _ := os.ReadDir(victim); len(entries) != 0 {
		t.Errorf("the sync wrote outside the sandbox: %v", entries)
	}
}

// Inside the sandbox, a path is relative to the agent's sandbox, so a
// symlink between its folders still can't lead out of it.
func TestRootOfIsTheAgentsSandbox(t *testing.T) {
	sandboxes := t.TempDir()
	guard(t, sandboxes)
	real, _ := filepath.EvalSymlinks(sandboxes)
	for top, want := range map[string][2]string{
		filepath.Join(sandboxes, "ledger", "tove", "api"):        {filepath.Join(real, "ledger", "tove"), "api"},
		filepath.Join(sandboxes, "ledger", "tove"):               {filepath.Join(real, "ledger", "tove"), "."},
		filepath.Join(sandboxes, "ledger", "tove", "api", "lib"): {filepath.Join(real, "ledger", "tove"), "api/lib"},
	} {
		dir, base, err := rootOf(top)
		if err != nil || dir != want[0] || base != want[1] {
			t.Errorf("%s: %s %s %v, want %v", top, dir, base, err, want)
		}
	}
	if _, _, err := rootOf(filepath.Join(sandboxes, "ledger")); err == nil {
		t.Error("a project's folder of sandboxes is no agent's sandbox")
	}
	outside := t.TempDir()
	if dir, base, err := rootOf(outside); err != nil || dir != outside || base != "." {
		t.Errorf("outside the sandboxes: %s %s %v", dir, base, err)
	}
}
