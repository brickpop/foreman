package harness

import (
	"os"
	"path/filepath"
	"testing"
)

// Proof (Audy, 2026-12-02): the instance's harness folder is mounted writable
// in the agent's container. With its config folder a symlink, WriteFiles
// writes the harness's files (CLAUDE.md, settings.json with its hooks) into
// any folder the CEO can write: ~/.claude, say, where the CEO's own Claude
// Code then reads them. Nothing may be written outside the harness folder.
func TestWriteFilesNeverWritesOutsideTheHarnessFolder(t *testing.T) {
	root := t.TempDir()
	harnessDir, outside := filepath.Join(root, "harness"), filepath.Join(root, "ceo-dot-claude")
	for _, d := range []string{harnessDir, outside} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(harnessDir, "claude-code")); err != nil {
		t.Fatal(err)
	}
	_ = WriteFiles(harnessDir, []File{{Path: filepath.Join(harnessDir, "claude-code", "CLAUDE.md"), Data: []byte("the agent's prompt\n"), Mode: 0o600}})
	if _, err := os.Stat(filepath.Join(outside, "CLAUDE.md")); err == nil {
		t.Error("WriteFiles wrote CLAUDE.md outside the harness folder, through a symlink the agent made")
	}
}
