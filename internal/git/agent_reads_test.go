package git

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// quickly fails the test when f takes longer than a second: a read that
// waits on a FIFO would block forever.
func quickly(t *testing.T, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { f(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("blocked")
	}
}

// What Foreman reads in a worktree the agent writes, a submodule's .git file
// and its folder, it reads inside the worktree: a FIFO there is passed over
// at once, and a symlink out is never followed.
func TestWorktreeReadsNeverBlockNorLeave(t *testing.T) {
	wt, outside := t.TempDir(), t.TempDir()
	host := filepath.Join(outside, "git")
	write(t, host, "gitdir: "+outside+"\n")
	write(t, filepath.Join(outside, "file"), "the CEO's")
	for _, sub := range []string{"fifo", "linked", "plain"} {
		if err := os.Mkdir(filepath.Join(wt, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := syscall.Mkfifo(filepath.Join(wt, "fifo", ".git"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(host, filepath.Join(wt, "linked", ".git")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(wt, "plain", ".git"), "gitdir: "+wt+"\n")
	if err := syscall.Mkfifo(filepath.Join(wt, "pipe"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(wt, "out")); err != nil {
		t.Fatal(err)
	}
	quickly(t, func() {
		for _, sub := range []string{"fifo", "linked"} {
			if target, ok := gitFile(wt, filepath.Join(wt, sub)); ok {
				t.Errorf("%s/.git read: %q", sub, target)
			}
		}
		if target, ok := gitFile(wt, filepath.Join(wt, "plain")); !ok || target == "" {
			t.Errorf("a plain .git file: %q %v", target, ok)
		}
		for _, sub := range []string{"pipe", "out"} {
			if emptyOrMissing(wt, filepath.Join(wt, sub)) {
				t.Errorf("%s counts as an empty folder", sub)
			}
		}
		if !emptyOrMissing(wt, filepath.Join(wt, "none")) || emptyOrMissing(wt, filepath.Join(wt, "plain")) {
			t.Error("a missing folder is empty or missing, one with a file isn't")
		}
	})
}
