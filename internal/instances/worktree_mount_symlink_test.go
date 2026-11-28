package instances

import (
	"os"
	"path/filepath"
	"testing"
)

// An agent can leave a symlink where an unopened repo's folder goes: while
// that folder is not yet a mount of its own (a repo added while the team
// runs, or a sandbox from before this change), it is a plain name in the
// sandbox. Its next launch must not mount the symlink's target, a folder
// anywhere on the CEO's machine, into its container, nor check a worktree
// out there.
func TestALaunchNeverMountsWhereASandboxSymlinkPoints(t *testing.T) {
	f := newFixture(t, keepsRunning, 12)
	rec := &specs{}
	f.deps.Runner = rec
	f.m = New(f.deps)

	// The CEO's folder the agent wants, outside every sandbox.
	secret := filepath.Join(f.root, "ceo-home")
	if err := os.MkdirAll(secret, 0o755); err != nil {
		t.Fatal(err)
	}
	mara := f.hm.Sandbox("ledger", "mara")
	if err := os.MkdirAll(mara, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(mara, "ledger-api")); err != nil {
		t.Fatal(err)
	}

	if _, err := f.m.Deploy(ctx, "atlas", "ledger", false); err != nil {
		t.Fatal(err)
	}
	f.waitStatus("mara@ledger", Running)
	for _, m := range rec.last().Mounts {
		if real, err := filepath.EvalSymlinks(m.Source); err == nil && real != m.Source && !m.ReadOnly {
			t.Errorf("mounted %s, a symlink to %s, writable", m.Source, real)
		}
	}
	if entries, _ := os.ReadDir(secret); len(entries) > 0 {
		t.Errorf("Foreman wrote %d entries into the symlink's target", len(entries))
	}
}
