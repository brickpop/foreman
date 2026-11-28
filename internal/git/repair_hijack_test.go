package git

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// An agent can write a .git file in a folder of its sandbox where it has no
// worktree yet, naming another agent's worktree record. A launch then calls
// Prepare on that folder (its .git exists). The guard refuses the folder, so
// Prepare falls back to `git worktree repair`, run from the code repo
// outside the guard. Repair must not hand the other agent's record (its
// branch, its index) to the folder the agent planted.
func TestPrepareNeverHandsAnotherAgentsRecordToAPlantedFolder(t *testing.T) {
	ctx := testCtx(t)
	repo, sandboxes, victim := guardedWorktree(t)
	if err := New().Prepare(ctx, repo, victim, "wt/mara/work", "main"); err != nil {
		t.Fatal(err)
	}
	link, err := os.ReadFile(filepath.Join(victim, ".git"))
	if err != nil {
		t.Fatal(err)
	}
	record, _ := strings.CutPrefix(strings.TrimSpace(string(link)), "gitdir: ")
	named := func() string {
		data, _ := os.ReadFile(filepath.Join(record, "gitdir"))
		return strings.TrimSpace(string(data))
	}
	before := named()

	// tove, inside its own sandbox only.
	planted := filepath.Join(sandboxes, "tove", "api")
	write(t, filepath.Join(planted, ".git"), string(link))

	// tove's next launch: its folder has a .git, so launch prepares it.
	_ = New().Prepare(ctx, repo, planted, "", "main")

	if after := named(); after != before {
		t.Errorf("mara's record now names %s, not %s", after, before)
	}
	if out, err := run(ctx, planted, "branch", "--show-current"); err == nil {
		t.Errorf("Foreman's git runs tove's folder on %q", strings.TrimSpace(out))
	}
	if _, err := run(ctx, victim, "status", "--porcelain"); err != nil {
		t.Errorf("mara's own worktree is refused: %v", err)
	}
}
