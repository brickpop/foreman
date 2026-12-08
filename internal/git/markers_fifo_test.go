package git

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// Proof (Audy, 2026-12-02): commit checks each conflicted file for markers
// with os.ReadFile, which follows a symlink and blocks on a FIFO with no time
// limit. An agent that puts a FIFO where a conflicted file was makes its
// commit block forever, holding the lock every agent of the repo shares.
func TestCommitNeverBlocksOnAFIFOInAConflict(t *testing.T) {
	wts, g := conflict(t)
	wt := wts["mara"]
	if files, err := g.Merge(testCtx(t), wt, "wt/tove/main", Author{Name: "Mara", Email: "mara@x"}); err != nil || len(files) == 0 {
		t.Fatalf("no conflict: %v %v", files, err)
	}
	readme := filepath.Join(wt, "README")
	if err := os.Remove(readme); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(readme, 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := g.CommitAll(ctx, wt, "resolved", Author{Name: "Mara", Email: "mara@x"}); done <- err }()
	select {
	case err := <-done:
		t.Logf("commit returned: %v", err)
	case <-time.After(8 * time.Second):
		t.Error("commit still blocked 8 s on a FIFO at a conflicted path, past its 3 s context")
		// Unblock it so the test can end: open the FIFO's write side.
		if f, err := os.OpenFile(readme, os.O_WRONLY, 0); err == nil {
			f.Close()
		}
	}
}
