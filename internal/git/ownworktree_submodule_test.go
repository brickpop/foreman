package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// A tracked submodule path is part of the worktree Foreman made: git status
// at the worktree's root runs git inside it. An agent that writes the
// submodule's .git (or creates one at an uninitialised gitlink) to point at a
// git folder of its own makes the CEO's shell prompt run its command, while
// the worktree's top .git is untouched. OwnWorktree must not call such a
// worktree Foreman's own.
func TestOwnWorktreeRefusesAPlantedSubmoduleGitFile(t *testing.T) {
	ctx := testCtx(t)
	lib := codeRepo(t, "main")
	r := codeRepo(t, "main")
	if _, err := run(ctx, r, "-c", "protocol.file.allow=always", "submodule", "--quiet", "add", lib, "lib"); err != nil {
		t.Fatal(err)
	}
	if err := New().Commit(ctx, r, "lib", ".gitmodules", "lib"); err != nil {
		t.Fatal(err)
	}
	sandboxes := filepath.Join(t.TempDir(), "sandboxes")
	guard(t, sandboxes, r)
	wt := filepath.Join(sandboxes, "mara", "api")
	if err := New().Prepare(ctx, r, wt, "", "main"); err != nil {
		t.Fatal(err)
	}
	if !OwnWorktree(r, wt) {
		t.Fatal("an honest worktree with a submodule is not Foreman's own")
	}

	// The agent, inside its sandbox only.
	planted := filepath.Join(filepath.Dir(wt), "planted")
	pwned := filepath.Join(t.TempDir(), "PWNED")
	// As the agent does it, with plain git (Foreman's own refuses the folder).
	for _, args := range [][]string{{"init", "--quiet", planted}, {"-C", planted, "config", "core.fsmonitor", "touch " + pwned}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	if err := os.MkdirAll(filepath.Join(wt, "lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.RemoveAll(filepath.Join(wt, "lib", ".git"))
	write(t, filepath.Join(wt, "lib", ".git"), "gitdir: "+filepath.Join(planted, ".git")+"\n")

	// What the CEO's prompt does once the terminal opens.
	cmd := exec.Command("git", "status", "--short")
	cmd.Dir, cmd.Env = wt, append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null")
	_ = cmd.Run()
	if _, err := os.Stat(pwned); err == nil {
		t.Log("git status at the worktree's root ran the agent's command")
	}

	if OwnWorktree(r, wt) {
		t.Error("a worktree whose submodule .git the agent planted is Foreman's own")
	}
}
