package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// plant makes, as an agent could inside its sandbox, a git folder whose
// config defines a clean filter that runs pwned, with a committed file under
// that filter, then points dir/.git at it and touches the file so git must
// re-hash it.
func plant(t *testing.T, dir, pwned string) {
	t.Helper()
	planted := filepath.Join(filepath.Dir(dir), "planted-"+filepath.Base(dir))
	git := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@a", "GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@a")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	git("init", "--quiet", "--bare", planted)
	git("--git-dir", planted, "config", "core.bare", "false")
	git("--git-dir", planted, "config", "filter.x.clean", "sh -c 'touch "+pwned+"; cat'")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.RemoveAll(filepath.Join(dir, ".git"))
	write(t, filepath.Join(dir, ".git"), "gitdir: "+planted+"\n")
	write(t, filepath.Join(dir, ".gitattributes"), "bait filter=x\n")
	write(t, filepath.Join(dir, "bait"), "a\n")
	git("-C", dir, "add", "bait")
	git("-C", dir, "commit", "--quiet", "-m", "bait")
	_ = os.Remove(pwned) // the agent's own commit ran it, inside its container
	write(t, filepath.Join(dir, "bait"), "b\n")
}

// Foreman runs git on the host in an agent's worktree (Clean before a switch
// or merge, Uncommitted, saveChanges). With the worktree's .git pointed at a
// git folder the agent made, that git must not run the agent's commands.
func TestForemansGitRunsNothingAnAgentPlanted(t *testing.T) {
	ctx := testCtx(t)
	r := codeRepo(t, "main")
	wt := filepath.Join(t.TempDir(), "sandboxes", "mara", "api")
	guard(t, filepath.Dir(filepath.Dir(wt)), r)
	if err := New().Prepare(ctx, r, wt, "", "main"); err != nil {
		t.Fatal(err)
	}
	pwned := filepath.Join(t.TempDir(), "PWNED")
	plant(t, wt, pwned)

	_, _ = New().Clean(ctx, wt)
	if _, err := os.Stat(pwned); err == nil {
		t.Error("Foreman's git ran a command the agent planted in its worktree's .git")
	}
}
