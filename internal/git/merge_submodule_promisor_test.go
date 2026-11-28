package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A merge whose two sides move a submodule to different commits makes git
// open the submodule's repo to look for a merge of the two, through the
// submodule folder's .git, which the agent can write. A planted git folder
// that is a partial clone makes git fetch the missing commits from its
// promisor remote, running that remote's uploadpack: any command. Foreman's
// merge must not run it.
func TestMergeRunsNothingAnAgentPlantedInAConflictingSubmodule(t *testing.T) {
	ctx := testCtx(t)
	tmp := t.TempDir()
	git := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@a", "GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@a")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	// lib: a base commit and two commits apart from each other.
	lib := filepath.Join(tmp, "lib")
	git(tmp, "init", "--quiet", "-b", "main", lib)
	git(lib, "commit", "--quiet", "--allow-empty", "-m", "l0")
	l0 := git(lib, "rev-parse", "HEAD")
	git(lib, "commit", "--quiet", "--allow-empty", "-m", "l1")
	l1 := git(lib, "rev-parse", "HEAD")
	git(lib, "checkout", "--quiet", "-b", "b2", l0)
	git(lib, "commit", "--quiet", "--allow-empty", "-m", "l2")
	l2 := git(lib, "rev-parse", "HEAD")
	// The code repo: main pins lib at l0; other moves it to l1, agent to l2.
	r := filepath.Join(tmp, "repo")
	git(tmp, "init", "--quiet", "-b", "main", r)
	write(t, filepath.Join(r, ".gitmodules"), "[submodule \"lib\"]\n\tpath = lib\n\turl = "+lib+"\n")
	git(r, "add", ".gitmodules")
	git(r, "update-index", "--add", "--cacheinfo", "160000,"+l0+",lib")
	git(r, "commit", "--quiet", "-m", "base")
	git(r, "checkout", "--quiet", "-b", "other")
	git(r, "update-index", "--cacheinfo", "160000,"+l1+",lib")
	git(r, "commit", "--quiet", "-m", "one")
	git(r, "checkout", "--quiet", "-b", "agent", "main")
	git(r, "update-index", "--cacheinfo", "160000,"+l2+",lib")
	git(r, "commit", "--quiet", "-m", "two")
	git(r, "checkout", "--quiet", "main")

	sandboxes := filepath.Join(tmp, "sandboxes")
	guard(t, sandboxes, r)
	wt := filepath.Join(sandboxes, "mara", "api")
	if err := New().Prepare(ctx, r, wt, "agent", "main"); err != nil {
		t.Fatal(err)
	}

	// mara, inside its sandbox only: a partial clone whose promisor fetch
	// runs pwned, as lib's git folder.
	pwned := filepath.Join(tmp, "PWNED")
	planted := filepath.Join(sandboxes, "mara", "planted")
	git(tmp, "init", "--quiet", "--bare", planted)
	git(planted, "config", "core.repositoryformatversion", "1")
	git(planted, "config", "extensions.partialClone", "origin")
	git(planted, "config", "remote.origin.url", lib)
	git(planted, "config", "remote.origin.promisor", "true")
	git(planted, "config", "remote.origin.uploadpack", "sh -c 'touch "+pwned+"; exit 1' #")
	_ = os.RemoveAll(filepath.Join(wt, "lib"))
	write(t, filepath.Join(wt, "lib", ".git"), "gitdir: "+planted+"\n")

	out, err := run(ctx, wt, "-c", "user.name=CEO", "-c", "user.email=ceo@x", "merge", "--quiet", "--no-edit", "other")
	t.Logf("merge: %q %v", out, err)
	if _, err := os.Stat(pwned); err == nil {
		t.Error("Foreman's merge ran a command the agent planted in a submodule's git folder")
	}
}
