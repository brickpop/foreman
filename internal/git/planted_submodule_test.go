package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// plantSubmodule makes, as an agent could inside its sandbox, a git folder
// whose config runs pwned (a clean filter and the fsmonitor), with a
// committed file under that filter, then points the submodule at sub to it
// (or, with deleted, removes sub's .git so git would walk up to the root's,
// which it points at the planted folder) and changes the file so git must
// re-hash it.
func plantSubmodule(t *testing.T, wt, sub, pwned string, deleted bool) {
	t.Helper()
	planted := filepath.Join(filepath.Dir(wt), "planted")
	git := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@a", "GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@a")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	git("init", "--quiet", "--bare", planted)
	git("--git-dir", planted, "config", "core.bare", "false")
	git("--git-dir", planted, "config", "filter.x.clean", "sh -c 'touch "+pwned+"; cat'")
	git("--git-dir", planted, "config", "core.fsmonitor", "touch "+pwned)
	dir := filepath.Join(wt, sub)
	link := filepath.Join(dir, ".git")
	if deleted {
		link = filepath.Join(wt, ".git")
	}
	_ = os.RemoveAll(filepath.Join(dir, ".git"))
	write(t, link, "gitdir: "+planted+"\n")
	write(t, filepath.Join(dir, ".gitattributes"), "bait filter=x\n")
	write(t, filepath.Join(dir, "bait"), "a\n")
	git("--git-dir", planted, "--work-tree", dir, "add", "bait", ".gitattributes")
	git("--git-dir", planted, "--work-tree", dir, "-c", "core.fsmonitor=false", "commit", "--quiet", "-m", "bait")
	_ = os.Remove(pwned) // the agent's own commit ran it, inside its container
	write(t, filepath.Join(dir, "bait"), "b\n")
}

// Foreman runs git on the host in a worktree with submodules: to check it is
// clean, list what changed, commit, switch, merge, sync and set submodules,
// and discard. With a submodule's .git pointed at a git folder the agent
// made, or deleted so git would walk up, none of it may run the agent's
// commands.
func TestForemansGitRunsNothingAnAgentPlantedInASubmodule(t *testing.T) {
	for _, deleted := range []bool{false, true} {
		ctx := testCtx(t)
		_, _, _, _, wts := withSubmodule(t, "tove")
		wt, g := wts["tove"], local()
		if err := g.SyncSubmodules(ctx, wt, false); err != nil {
			t.Fatal(err)
		}
		pwned := filepath.Join(t.TempDir(), "PWNED")
		plantSubmodule(t, wt, "lib/dep", pwned, deleted)
		write(t, filepath.Join(wt, "notes.md"), "notes\n")
		for _, op := range []struct {
			name string
			run  func() error
		}{
			{"Clean", func() error { _, err := g.Clean(ctx, wt); return err }},
			{"Uncommitted", func() error { _, err := g.Uncommitted(ctx, wt); return err }},
			{"DirtySubmodules", func() error { _, err := g.DirtySubmodules(ctx, wt); return err }},
			{"CommitAll", func() error { _, err := g.CommitAll(ctx, wt, "notes", tove); return err }},
			{"SyncSubmodules", func() error { return g.SyncSubmodules(ctx, wt, true) }},
			{"Switch", func() error { _, err := g.Switch(ctx, wt, "wt/tove/other", "main"); return err }},
			{"Merge", func() error { _, err := g.Merge(ctx, wt, "main", tove); return err }},
			{"SetSubmodule", func() error { _, err := g.SetSubmodule(ctx, wt, "lib/dep", "main", "", "move", tove); return err }},
			{"Discard", func() error { _, err := g.Discard(ctx, wt, "refs/foreman/backup"); return err }},
		} {
			_ = op.run() // refusing is fine: running the agent's command is not
			if _, err := os.Stat(pwned); err == nil {
				t.Errorf("deleted %v: %s ran a command the agent planted in a submodule", deleted, op.name)
				_ = os.Remove(pwned)
			}
		}
	}
}
