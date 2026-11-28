package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func repo(t *testing.T) string {
	t.Helper()
	ctx := testCtx(t)
	// No identity from the machine running the tests (TestMain): the fallback must work.
	dir := t.TempDir()
	if err := (New()).Init(ctx, dir, "main"); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestCommitTakesOnlyTheNamedFiles(t *testing.T) {
	ctx := testCtx(t)
	dir := repo(t)
	write(t, filepath.Join(dir, "teams", "atlas.toml"), "team = 'atlas'\n")
	write(t, filepath.Join(dir, "scratch.txt"), "not mine\n")
	if err := (New()).Commit(ctx, dir, "Atlas: saved in the UI", "teams/atlas.toml"); err != nil {
		t.Fatal(err)
	}
	files, _ := run(ctx, dir, "show", "--name-only", "--format=%s|%an", "HEAD")
	if !strings.Contains(files, "Atlas: saved in the UI|Foreman") || !strings.Contains(files, "teams/atlas.toml") || strings.Contains(files, "scratch.txt") {
		t.Errorf("HEAD = %q", files)
	}
	if status, _ := run(ctx, dir, "status", "--porcelain"); !strings.Contains(status, "?? scratch.txt") {
		t.Errorf("the other file was touched: %q", status)
	}
}

func TestCommittingUnchangedFilesSaysSo(t *testing.T) {
	ctx := testCtx(t)
	dir := repo(t)
	write(t, filepath.Join(dir, "settings.toml"), "port = 8888\n")
	if err := (New()).Commit(ctx, dir, "first", "settings.toml"); err != nil {
		t.Fatal(err)
	}
	if err := (New()).Commit(ctx, dir, "again", "settings.toml"); !errors.Is(err, ErrNothingToCommit) {
		t.Errorf("second commit: %v", err)
	}
}

// A hook planted in the repo never runs on the host.
func TestHooksNeverRun(t *testing.T) {
	ctx := testCtx(t)
	dir := repo(t)
	marker := filepath.Join(t.TempDir(), "hook-ran")
	write(t, filepath.Join(dir, ".git", "hooks", "pre-commit"), "#!/bin/sh\ntouch "+marker+"\n")
	write(t, filepath.Join(dir, ".git", "hooks", "post-commit"), "#!/bin/sh\ntouch "+marker+"\n")
	_ = os.Chmod(filepath.Join(dir, ".git", "hooks", "pre-commit"), 0o755)
	_ = os.Chmod(filepath.Join(dir, ".git", "hooks", "post-commit"), 0o755)
	// A hooks path set in the repo's own config is overridden too.
	if _, err := run(ctx, dir, "config", "core.hooksPath", ".git/hooks"); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "f"), "x\n")
	if err := (New()).Commit(ctx, dir, "m", "f"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("a hook ran")
	}
}

func TestInitIsIdempotent(t *testing.T) {
	ctx := testCtx(t)
	dir := repo(t)
	write(t, filepath.Join(dir, "f"), "x\n")
	if err := (New()).Commit(ctx, dir, "m", "f"); err != nil {
		t.Fatal(err)
	}
	if err := (New()).Init(ctx, dir, "main"); err != nil {
		t.Fatal(err)
	}
	if log, _ := run(ctx, dir, "log", "--oneline"); !strings.Contains(log, "m") {
		t.Errorf("re-init lost history: %q", log)
	}
}

// Commits by the CEO's identity (a save, a squash merge) follow the CEO's git
// config: signed when it says so, failing rather than landing unsigned when
// the key can't sign. Agents' commits are never signed (the CEO, 2026-11-06).
func TestOnlyTheCEOsCommitsAreSigned(t *testing.T) {
	ctx := testCtx(t)
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("no ssh-keygen to make a signing key")
	}
	g, dir := mergeFixture(t)
	key := filepath.Join(t.TempDir(), "key")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", key).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	config := func(kv ...string) {
		for i := 0; i < len(kv); i += 2 {
			mustRun(t, dir, "config", kv[i], kv[i+1])
		}
	}
	signed := func(rev string) bool { return strings.Contains(mustRun(t, dir, "cat-file", "-p", rev), "gpgsig") }
	config("user.name", "CEO", "user.email", "ceo@x", "gpg.format", "ssh", "user.signingkey", key)

	// Not asked to sign: nothing is.
	head := mustRun(t, dir, "rev-parse", "lead/atlas/x")
	if err := g.Squash(ctx, dir, "main", "main", "lead/atlas/x", head, "unsigned"); err != nil || signed("main") {
		t.Errorf("a squash without commit.gpgsign: signed %v, %v", signed("main"), err)
	}

	config("commit.gpgsign", "true")
	write(t, filepath.Join(dir, "notes"), "n\n")
	if err := g.Commit(ctx, dir, "a save", "notes"); err != nil || !signed("HEAD") {
		t.Errorf("the CEO's save: signed %v, %v", signed("HEAD"), err)
	}
	mustRun(t, dir, "checkout", "-q", "lead/atlas/x")
	change(t, g, dir, "agent.go", "package a\n", Author{Name: "tove", Email: "tove@ledger"})
	if signed("HEAD") {
		t.Error("an agent's commit was signed with the CEO's key")
	}
	mustRun(t, dir, "checkout", "-q", "main")
	head = mustRun(t, dir, "rev-parse", "lead/atlas/x")
	if err := g.Squash(ctx, dir, "main", "main", "lead/atlas/x", head, "signed"); err != nil || !signed("main") {
		t.Errorf("the CEO's squash: signed %v, %v", signed("main"), err)
	}

	// A key that can't sign: the merge fails, main stays.
	config("user.signingkey", filepath.Join(t.TempDir(), "gone"))
	mustRun(t, dir, "checkout", "-q", "lead/atlas/x")
	change(t, g, dir, "more.go", "package a\n", Author{Name: "tove", Email: "tove@ledger"})
	mustRun(t, dir, "checkout", "-q", "main")
	before := mustRun(t, dir, "rev-parse", "main")
	head = mustRun(t, dir, "rev-parse", "lead/atlas/x")
	if err := g.Squash(ctx, dir, "main", "main", "lead/atlas/x", head, "no key"); err == nil || mustRun(t, dir, "rev-parse", "main") != before {
		t.Errorf("merged without a signature: %v", err)
	}
}

// codeRepo makes a repo with one commit on main, like a code repo the CEO cloned.
func codeRepo(t *testing.T, branch string) string {
	t.Helper()
	ctx := testCtx(t)
	dir := repo(t)
	if branch != "main" {
		if _, err := run(ctx, dir, "checkout", "--quiet", "-b", branch); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(dir, "README"), "hello\n")
	if err := New().Commit(ctx, dir, "first", "README"); err != nil {
		t.Fatal(err)
	}
	return dir
}

func branchOf(t *testing.T, dir string) string {
	t.Helper()
	ctx := testCtx(t)
	out, err := run(ctx, dir, "branch", "--show-current")
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(out)
}

func TestPrepareMakesAWorktreeOnANewBranch(t *testing.T) {
	ctx := testCtx(t)
	r := codeRepo(t, "main")
	wt := filepath.Join(t.TempDir(), "sandboxes", "mara", "api")
	if err := New().Prepare(ctx, r, wt, "wt/mara/main", "main"); err != nil {
		t.Fatal(err)
	}
	if b := branchOf(t, wt); b != "wt/mara/main" {
		t.Errorf("branch %q", b)
	}
	if data, _ := os.ReadFile(filepath.Join(wt, "README")); string(data) != "hello\n" {
		t.Errorf("worktree content %q", data)
	}
	if b := branchOf(t, r); b != "main" {
		t.Errorf("the CEO's checkout moved to %q", b)
	}
}

// An idle worktree owns no branch: detached at the default branch's head, so any number of
// agents idle on it at once, and no branch is made.
func TestPrepareMakesADetachedWorktree(t *testing.T) {
	ctx := testCtx(t)
	r := codeRepo(t, "main")
	g := New()
	before := strings.Fields(mustRun(t, r, "for-each-ref", "--format=%(refname)", "refs/heads/"))
	for _, agent := range []string{"mara", "tove"} {
		wt := filepath.Join(t.TempDir(), agent, "api")
		if err := g.Prepare(ctx, r, wt, "", "main"); err != nil {
			t.Fatal(err)
		}
		if b := branchOf(t, wt); b != "" {
			t.Errorf("%s on %q", agent, b)
		}
		if mustRun(t, wt, "rev-parse", "HEAD") != mustRun(t, r, "rev-parse", "main") {
			t.Errorf("%s not at main", agent)
		}
	}
	if after := strings.Fields(mustRun(t, r, "for-each-ref", "--format=%(refname)", "refs/heads/")); !slices.Equal(before, after) {
		t.Errorf("branches made: %v", after)
	}
	if trees, err := g.Detached(ctx, r); err != nil || len(trees) != 2 {
		t.Errorf("detached %v %v", trees, err)
	}
	for _, bad := range [][2]string{{"", "-x"}, {"-x", "main"}} {
		if err := g.Prepare(ctx, r, filepath.Join(t.TempDir(), "x"), bad[0], bad[1]); !errors.Is(err, ErrBadBranch) {
			t.Errorf("%q from %q: %v", bad[0], bad[1], err)
		}
	}
}

// A worktree already there is the agent's: it is left as it is, on whatever
// branch, with its uncommitted work.
func TestPrepareReusesAnExistingWorktree(t *testing.T) {
	ctx := testCtx(t)
	r := codeRepo(t, "main")
	wt := filepath.Join(t.TempDir(), "mara")
	g := New()
	if err := g.Prepare(ctx, r, wt, "wt/mara/main", "main"); err != nil {
		t.Fatal(err)
	}
	if _, err := run(ctx, wt, "checkout", "--quiet", "-b", "wt/mara/led-44"); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(wt, "work.txt"), "in progress\n")
	if err := g.Prepare(ctx, r, wt, "wt/mara/main", "main"); err != nil {
		t.Fatal(err)
	}
	if b := branchOf(t, wt); b != "wt/mara/led-44" {
		t.Errorf("reuse switched the branch to %q", b)
	}
	if _, err := os.Stat(filepath.Join(wt, "work.txt")); err != nil {
		t.Error("reuse lost the uncommitted work")
	}
}

// The agent's branch survives its worktree: a new worktree picks it up as it
// was, not reset to main.
func TestPrepareChecksOutAnExistingBranch(t *testing.T) {
	ctx := testCtx(t)
	r := codeRepo(t, "main")
	g := New()
	first := filepath.Join(t.TempDir(), "mara")
	if err := g.Prepare(ctx, r, first, "wt/mara/main", "main"); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(first, "done.txt"), "x\n")
	if err := g.Commit(ctx, first, "work", "done.txt"); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(first); err != nil {
		t.Fatal(err)
	}
	again := filepath.Join(t.TempDir(), "mara")
	if err := g.Prepare(ctx, r, again, "wt/mara/main", "main"); err != nil {
		t.Fatalf("after the old folder was deleted: %v", err)
	}
	if _, err := os.Stat(filepath.Join(again, "done.txt")); err != nil {
		t.Error("the branch's commit is missing: it was recreated from main")
	}
}

func TestPrepareRefusals(t *testing.T) {
	ctx := testCtx(t)
	g := New()
	r := codeRepo(t, "main")

	// The CEO has the branch checked out in their own checkout.
	if _, err := run(ctx, r, "checkout", "--quiet", "-b", "wt/mara/main"); err != nil {
		t.Fatal(err)
	}
	if err := g.Prepare(ctx, r, filepath.Join(t.TempDir(), "x"), "wt/mara/main", "main"); err == nil {
		t.Error("a branch checked out elsewhere was checked out again")
	}

	master := codeRepo(t, "master")
	if err := g.Prepare(ctx, master, filepath.Join(t.TempDir(), "x"), "wt/mara/main", "main"); err == nil || !strings.Contains(err.Error(), "pick it in the project's Repos") {
		t.Errorf("a repo without its default branch: %v", err)
	}
	if err := g.Prepare(ctx, master, filepath.Join(t.TempDir(), "x"), "wt/mara/main", "master"); err != nil {
		t.Errorf("with its own default branch named: %v", err)
	}

	empty := repo(t)
	if err := g.Prepare(ctx, empty, filepath.Join(t.TempDir(), "x"), "wt/mara/main", "main"); err == nil {
		t.Error("a repo without commits")
	}
	if err := g.Prepare(ctx, t.TempDir(), filepath.Join(t.TempDir(), "x"), "wt/mara/main", "main"); err == nil {
		t.Error("a folder that isn't a repo")
	}
	other := codeRepo(t, "main")
	if err := g.Prepare(ctx, r, other, "wt/tove/main", "main"); err == nil || !strings.Contains(err.Error(), "another repo") {
		t.Errorf("a checkout of another repo in the way: %v", err)
	}
}

// A team of twelve starts at once on one repo: every worktree is made.
func TestConcurrentPreparesOnOneRepo(t *testing.T) {
	ctx := testCtx(t)
	r := codeRepo(t, "main")
	g := New()
	base := t.TempDir()
	var wg sync.WaitGroup
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			agent := fmt.Sprintf("agent%d", i)
			errs <- g.Prepare(ctx, r, filepath.Join(base, agent), "wt/"+agent+"/main", "main")
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Error(err)
		}
	}
}

func TestChanged(t *testing.T) {
	ctx := testCtx(t)
	dir := repo(t)
	g := New()
	write(t, filepath.Join(dir, "wiki", "a.md"), "a\n")
	write(t, filepath.Join(dir, "wiki", "b.md"), "b\n")
	if err := g.Commit(ctx, dir, "first", "wiki/a.md", "wiki/b.md"); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "wiki", "b.md"), "b, edited\n")
	write(t, filepath.Join(dir, "wiki", "new.md"), "new\n")
	// Asked from a folder inside the repo, as the wiki block does.
	wiki := filepath.Join(dir, "wiki")
	for file, want := range map[string]bool{"a.md": false, "b.md": true, "new.md": true} {
		if got, err := g.Changed(ctx, wiki, file); err != nil || got != want {
			t.Errorf("Changed(%s) = %v %v, want %v", file, got, err, want)
		}
	}
}

// Foreman reads some of git's messages: they must not depend on the CEO's
// language (a Catalan git hid "local changes" from MergeInto).
func TestGitSpeaksEnglish(t *testing.T) {
	ctx := testCtx(t)
	t.Setenv("LC_ALL", "ca_ES.UTF-8")
	t.Setenv("LANG", "ca_ES.UTF-8")
	t.Setenv("GIT_OPTIONAL_LOCKS", "1") // nor on the CEO's environment
	// The last setting of a variable wins.
	last := map[string]string{}
	for _, kv := range command(ctx, ".", "status").Env {
		k, v, _ := strings.Cut(kv, "=")
		last[k] = v
	}
	if last["LC_ALL"] != "C" || last["GIT_OPTIONAL_LOCKS"] != "0" {
		t.Errorf("LC_ALL=%q GIT_OPTIONAL_LOCKS=%q", last["LC_ALL"], last["GIT_OPTIONAL_LOCKS"])
	}
}

// Reading a worktree never writes its index: status takes no optional lock
// (index.lock), so Foreman's reads can't collide with an agent's own git, nor
// leave a lock behind.
func TestReadsNeverWriteTheIndex(t *testing.T) {
	ctx := testCtx(t)
	dir := repo(t)
	write(t, filepath.Join(dir, "a.txt"), "a\n")
	if err := (New()).Commit(ctx, dir, "a", "a.txt"); err != nil {
		t.Fatal(err)
	}
	// The file's stat changes, not its content: a status with optional locks
	// would refresh the index, writing it.
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(filepath.Join(dir, "a.txt"), later, later); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(filepath.Join(dir, ".git", "index"))
	clean, err := (New()).Clean(ctx, dir)
	if err != nil || !clean {
		t.Fatalf("clean %v %v", clean, err)
	}
	after, _ := os.ReadFile(filepath.Join(dir, ".git", "index"))
	if !bytes.Equal(before, after) {
		t.Error("status rewrote the index")
	}
}

// A cancelled git gets SIGTERM, on which git removes its lock files; a kill
// would leave them.
func TestACancelledGitIsTerminated(t *testing.T) {
	ctx := testCtx(t)
	dir := repo(t)
	cctx, cancel := context.WithCancel(ctx)
	cmd := command(cctx, dir, "hash-object", "--stdin")
	in, err := cmd.StdinPipe() // never closed: git waits
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	cancel()
	_ = cmd.Wait()
	ws, ok := cmd.ProcessState.Sys().(syscall.WaitStatus)
	if !ok || !ws.Signaled() || ws.Signal() != syscall.SIGTERM {
		t.Errorf("ended %v", cmd.ProcessState)
	}
}

// git's housekeeping after a commit stays inside the command, under the
// repo's lock: never a detached process holding the repo's locks.
func TestHousekeepingNeverDetaches(t *testing.T) {
	ctx := testCtx(t)
	dir := repo(t)
	trace := filepath.Join(t.TempDir(), "trace.json")
	t.Setenv("GIT_TRACE2_EVENT", trace)
	write(t, filepath.Join(dir, "a"), "a\n")
	if err := New().Commit(ctx, dir, "a", "a"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), `"--detach"`) {
		t.Error("git ran its housekeeping detached")
	}
	// Older Git has no detach option: maintenance already runs in the foreground.
	help, _ := exec.Command("git", "maintenance", "run", "-h").CombinedOutput()
	if strings.Contains(string(help), "--detach") && strings.Contains(string(data), `"maintenance"`) && !strings.Contains(string(data), `"--no-detach"`) {
		t.Error("maintenance ran without --no-detach")
	}
}

// Removing a worktree takes its folder and keeps its branch; one with work not
// committed, even a new file, stays as it is.
func TestRemoveWorktree(t *testing.T) {
	ctx := testCtx(t)
	r := codeRepo(t, "main")
	g := New()
	clean, dirty := filepath.Join(t.TempDir(), "mara", "api"), filepath.Join(t.TempDir(), "tove", "api")
	for _, wt := range []struct{ dir, branch string }{{clean, "wt/mara/main"}, {dirty, "wt/tove/main"}} {
		if err := g.Prepare(ctx, r, wt.dir, wt.branch, "main"); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(dirty, "draft.txt"), "not committed\n")
	if err := g.RemoveWorktree(ctx, r, clean, "", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(clean); !os.IsNotExist(err) {
		t.Errorf("the folder stayed: %v", err)
	}
	if !g.HasBranch(ctx, r, "wt/mara/main") {
		t.Error("its branch went with it")
	}
	if err := g.RemoveWorktree(ctx, r, dirty, "", nil); !errors.Is(err, ErrUncommitted) {
		t.Errorf("%v, want ErrUncommitted", err)
	}
	if data, _ := os.ReadFile(filepath.Join(dirty, "draft.txt")); string(data) != "not committed\n" {
		t.Errorf("the work went: %q", data)
	}
	// Locked by the CEO: it stays.
	locked := filepath.Join(t.TempDir(), "kai", "api")
	if err := g.Prepare(ctx, r, locked, "wt/kai/main", "main"); err != nil {
		t.Fatal(err)
	}
	if _, err := run(ctx, r, "worktree", "lock", locked); err != nil {
		t.Fatal(err)
	}
	if err := g.RemoveWorktree(ctx, r, locked, "", nil); err == nil {
		t.Error("removed a locked worktree")
	}
	// Its folder deleted by hand: git forgets it.
	gone := filepath.Join(t.TempDir(), "ana", "api")
	if err := g.Prepare(ctx, r, gone, "wt/ana/main", "main"); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(gone); err != nil {
		t.Fatal(err)
	}
	if err := g.RemoveWorktree(ctx, r, gone, "", nil); err != nil {
		t.Errorf("a folder gone: %v", err)
	}
	if trees, _ := g.Worktrees(ctx, r); trees["wt/ana/main"] != "" {
		t.Error("still listed")
	}
}

// Holding the repo's lock, still says no first: nothing changes, changes not
// committed included. With a backup, they are kept under it, then it goes.
func TestRemoveWorktreeAsksStillAndKeepsChanges(t *testing.T) {
	ctx := testCtx(t)
	r := codeRepo(t, "main")
	g := New()
	dirty := filepath.Join(t.TempDir(), "tove", "api")
	if err := g.Prepare(ctx, r, dirty, "wt/tove/main", "main"); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dirty, "draft.txt"), "not committed\n")
	const backup = "refs/foreman/cleaned/x/tove/api"
	started := errors.New("tove started meanwhile")
	if err := g.RemoveWorktree(ctx, r, dirty, backup, func() error { return started }); !errors.Is(err, started) {
		t.Errorf("%v, want still's error", err)
	}
	if data, _ := os.ReadFile(filepath.Join(dirty, "draft.txt")); string(data) != "not committed\n" {
		t.Errorf("still said no, and the work went: %q", data)
	}
	if _, err := run(ctx, r, "rev-parse", "--verify", "--quiet", backup); err == nil {
		t.Error("still said no, and a backup was made")
	}
	if err := g.RemoveWorktree(ctx, r, dirty, backup, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dirty); !os.IsNotExist(err) {
		t.Errorf("the folder stayed: %v", err)
	}
	if out, _ := run(ctx, r, "show", backup+":draft.txt"); out != "not committed\n" {
		t.Errorf("kept %q", out)
	}
}

// A ref moved with no identity anywhere is recorded as Foreman's fallback
// address: git never makes one up from the hostname, which costs a lookup per
// command. A configured user.email still wins.
func TestReflogNamesTheFallbackAddressWithoutAnIdentity(t *testing.T) {
	ctx := testCtx(t)
	dir := codeRepo(t, "main")
	if _, err := run(ctx, dir, "checkout", "--quiet", "-b", "other"); err != nil {
		t.Fatal(err)
	}
	if got := gitOut(t, dir, "log", "-g", "-1", "--format=%ge", "HEAD"); got != fallbackEmail {
		t.Errorf("reflog by %q, want %q", got, fallbackEmail)
	}

	gitOut(t, dir, "config", "user.email", "ceo@example.com")
	if _, err := run(ctx, dir, "checkout", "--quiet", "main"); err != nil {
		t.Fatal(err)
	}
	if got := gitOut(t, dir, "log", "-g", "-1", "--format=%ge", "HEAD"); got != "ceo@example.com" {
		t.Errorf("reflog by %q, want the configured ceo@example.com", got)
	}
}

// Only the worktree Prepare made is Foreman's own: a .git an agent rewrote
// (to a git folder of its own, to another agent's record, as a symlink or a
// folder) is not, whatever it points at. A worktree linked with relative
// paths (worktree.useRelativePaths) still is.
func TestOwnWorktree(t *testing.T) {
	ctx := testCtx(t)
	r := codeRepo(t, "main")
	sandboxes := filepath.Join(t.TempDir(), "sandboxes")
	guard(t, sandboxes, r)
	wt, other := filepath.Join(sandboxes, "mara", "api"), filepath.Join(sandboxes, "tove", "api")
	for _, dir := range []string{wt, other} {
		if err := New().Prepare(ctx, r, dir, "", "main"); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(wt, ".git")
	made, err := os.ReadFile(link)
	if err != nil {
		t.Fatal(err)
	}
	if !OwnWorktree(r, wt) || !OwnWorktree(r, other) {
		t.Fatal("a worktree Prepare made is not Foreman's own")
	}
	if OwnWorktree(codeRepo(t, "main"), wt) {
		t.Error("a worktree of another repo is Foreman's own")
	}
	record, _ := strings.CutPrefix(strings.TrimSpace(string(made)), "gitdir: ")
	planted := filepath.Join(sandboxes, "mara", "planted")
	if _, err := run(ctx, t.TempDir(), "init", "--quiet", planted); err != nil {
		t.Fatal(err)
	}
	otherLink, _ := os.ReadFile(filepath.Join(other, ".git"))
	for name, plant := range map[string]func() error{
		"a git folder of its own":   func() error { return os.WriteFile(link, []byte("gitdir: "+filepath.Join(planted, ".git")+"\n"), 0o644) },
		"another agent's record":    func() error { return os.WriteFile(link, otherLink, 0o644) },
		"no gitdir line":            func() error { return os.WriteFile(link, []byte(record+"\n"), 0o644) },
		"a symlink to the record":   func() error { return os.Symlink(filepath.Join(other, ".git"), link) },
		"a git folder in its place": func() error { return os.Mkdir(link, 0o755) },
		"none":                      func() error { return nil },
	} {
		if err := os.RemoveAll(link); err != nil {
			t.Fatal(err)
		}
		if err := plant(); err != nil {
			t.Fatal(err)
		}
		if OwnWorktree(r, wt) {
			t.Errorf("%s: Foreman's own", name)
		}
	}
	// As git 2.48's worktree.useRelativePaths writes them, both ways.
	relRecord, _ := filepath.Rel(wt, record)
	relBack, _ := filepath.Rel(record, link)
	_ = os.RemoveAll(link)
	write(t, link, "gitdir: "+relRecord+"\n")
	write(t, filepath.Join(record, "gitdir"), relBack+"\n")
	if !OwnWorktree(r, wt) {
		t.Error("a worktree linked with relative paths is not Foreman's own")
	}
}

// An agent's repo folder exists before it opens the repo (Foreman mounts it
// at start): opening makes the worktree in that empty folder, under the
// guard as Foreman runs it.
func TestPrepareFillsAnEmptyFolder(t *testing.T) {
	ctx := testCtx(t)
	r := codeRepo(t, "main")
	sandboxes := filepath.Join(t.TempDir(), "sandboxes")
	guard(t, sandboxes, r)
	wt := filepath.Join(sandboxes, "mara", "api")
	if err := os.MkdirAll(wt, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := New().Prepare(ctx, r, wt, "wt/mara/card", "main"); err != nil {
		t.Fatal(err)
	}
	if b := branchOf(t, wt); b != "wt/mara/card" {
		t.Errorf("branch %q", b)
	}
}
