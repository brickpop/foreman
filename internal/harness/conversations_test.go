package harness

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestOnlyThisDeploymentsConversationContinues(t *testing.T) {
	dir := t.TempDir()
	save := func(name string) {
		t.Helper()
		path := filepath.Join(dir, "sessions", "-work-", name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("{}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	c := Conversations{Dir: dir, Glob: "sessions/*/*.jsonl"}
	if c.Continues() {
		t.Error("nothing saved, yet it continues")
	}
	save("last-deployment.jsonl")
	// Before any fresh start, whatever is there counts (a sandbox from before the list).
	if !c.Continues() {
		t.Error("a conversation without a fresh-start list doesn't continue")
	}
	if err := WriteFiles(dir, []File{c.FreshStart()}); err != nil {
		t.Fatal(err)
	}
	if c.Continues() {
		t.Error("the last deployment's conversation continues")
	}
	save("this-deployment.jsonl")
	if !c.Continues() {
		t.Error("this deployment's conversation doesn't continue")
	}
	// Files elsewhere in the dir aren't conversations.
	other := Conversations{Dir: dir, Glob: "projects/*/*.jsonl"}
	if other.Continues() {
		t.Error("another glob's files count")
	}
}

// The agent writes its config dir: a FIFO at the fresh-start list doesn't
// hang a launch, and a symlink out (the config dir itself, or a folder in
// it) puts no host file name in the list the agent can read.
func TestConversationsStayInTheConfigDir(t *testing.T) {
	harnessDir, outside := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(outside, "-host-"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "-host-", "host-secret.jsonl"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(harnessDir, "claude-code")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "projects")); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(dir, freshStart), 0o600); err != nil {
		t.Fatal(err)
	}
	c := Conversations{Dir: dir, Glob: "projects/*/*.jsonl"}
	done := make(chan bool, 1)
	go func() { done <- c.Continues() }()
	select {
	case continues := <-done:
		if continues {
			t.Error("a host file counts as a conversation")
		}
	case <-time.After(time.Second):
		t.Fatal("blocked on a FIFO")
	}
	if data := string(c.FreshStart().Data); data != "" {
		t.Errorf("the fresh-start list names %q", data)
	}
	// The config dir itself a symlink out: nothing listed either.
	linked := filepath.Join(harnessDir, "codex")
	if err := os.Symlink(outside, linked); err != nil {
		t.Fatal(err)
	}
	if data := string((Conversations{Dir: linked, Glob: "*/*.jsonl"}).FreshStart().Data); data != "" {
		t.Errorf("through a symlinked config dir: %q", data)
	}
}
