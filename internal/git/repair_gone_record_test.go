package git

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// After the CEO moves Foreman's folder, every worktree record names a folder
// that is gone, so repairRecord accepts any of them. The record must still
// be the one of the worktree being prepared, never the one another agent's
// .git names: tove, starting first, must not take mara's record (her branch
// and index), and mara must still start on hers.
func TestAMovedFolderNeverHandsAnotherAgentsRecordToAPlantedFolder(t *testing.T) {
	ctx := testCtx(t)
	repo := codeRepo(t, "main")
	old := filepath.Join(t.TempDir(), "sandboxes")
	guard(t, old, repo)
	mara, tove := filepath.Join(old, "mara", "api"), filepath.Join(old, "tove", "api")
	if err := New().Prepare(ctx, repo, mara, "wt/mara/work", "main"); err != nil {
		t.Fatal(err)
	}
	if err := New().Prepare(ctx, repo, tove, "wt/tove/work", "main"); err != nil {
		t.Fatal(err)
	}
	maraLink, err := os.ReadFile(filepath.Join(mara, ".git"))
	if err != nil {
		t.Fatal(err)
	}
	record, _ := strings.CutPrefix(strings.TrimSpace(string(maraLink)), "gitdir: ")

	// tove, in its own sandbox, before Foreman stops: its .git names mara's
	// record.
	write(t, filepath.Join(tove, ".git"), string(maraLink))

	// The CEO moves Foreman's folder, and Foreman starts again on it.
	moved := filepath.Join(t.TempDir(), "sandboxes")
	if err := os.Rename(old, moved); err != nil {
		t.Fatal(err)
	}
	guard(t, moved, repo)
	mara, tove = filepath.Join(moved, "mara", "api"), filepath.Join(moved, "tove", "api")

	// tove starts first.
	_ = New().Prepare(ctx, repo, tove, "wt/tove/work", "main")
	data, _ := os.ReadFile(filepath.Join(record, "gitdir"))
	if named := strings.TrimSpace(string(data)); named == filepath.Join(tove, ".git") {
		t.Errorf("mara's record now names tove's folder")
	}
	if out, err := run(ctx, tove, "branch", "--show-current"); err == nil && strings.TrimSpace(out) == "wt/mara/work" {
		t.Errorf("Foreman's git runs tove's folder on mara's branch")
	}
	if err := New().Prepare(ctx, repo, mara, "wt/mara/work", "main"); err != nil {
		t.Errorf("mara can't start: %v", err)
	}
}
