package workflow

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/brickpop/foreman/internal/git"
)

// web left out at start (not mounted), located while the
// agent runs; the agent swapped its web folder for a symlink to a CEO repo.
// No tool may run git in the CEO repo through it.
func TestALeftOutRepoSwappedForASymlinkReachesNoHostRepo(t *testing.T) {
	f := newFixture(t)
	git.Guard(git.Agents{Sandboxes: filepath.Join(f.root, "ledger", ".sandboxes"), Repos: func() []string {
		return []string{filepath.Join(f.root, "ledger", "api"), filepath.Join(f.root, "ledger", "web")}
	}})
	t.Cleanup(func() { git.Guard(git.Agents{}) })
	f.mounted = map[string][]string{"tove": {"api"}, "mara": {"api"}}

	victim := filepath.Join(f.root, "victim")
	f.git(f.root, "init", "-q", "-b", "main", victim)
	writeFile(t, filepath.Join(victim, "a"), "a\n")
	f.git(victim, "add", "a")
	f.git(victim, "-c", "user.name=x", "-c", "user.email=x@x", "commit", "-qm", "a")
	writeFile(t, filepath.Join(victim, "a"), "ceo's unsaved work\n")
	writeFile(t, filepath.Join(victim, "untracked"), "ceo's file\n")
	before := f.git(victim, "for-each-ref")

	for _, agent := range []string{"tove", "mara"} {
		if err := os.RemoveAll(f.wt(agent, "web")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(victim, f.wt(agent, "web")); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(f.wt(agent, "api"), "x.go"), "package x\n")
	}
	calls := []struct {
		agent, tool string
		args        any
	}{
		{"tove", "switch", map[string]string{"branch": "wt/ledger/tove/evil"}},
		{"tove", "commit", commits("web", "evil")},
		{"tove", "commit", commits("api", "x", "web", "evil")},
		{"tove", "discard", map[string]any{"repos": []string{"web"}}},
		{"tove", "discard", map[string]any{}},
		{"tove", "merge", map[string]string{"branch": "main"}},
		{"tove", "set_submodule", map[string]any{"repo": "web", "path": "lib/x", "ref": "main"}},
		{"tove", "handoff", map[string]any{"teammate": "mara", "branch": "wt/ledger/tove/evil", "summary": "s"}},
		{"mara", "switch", map[string]string{"branch": "lead/ledger/atlas/evil"}},
		{"mara", "merge", map[string]string{"branch": "wt/ledger/tove/evil"}},
		{"mara", "fetch", map[string]any{}},
		{"mara", "prune", map[string]any{"branches": []string{"wt/ledger/tove/evil"}}},
		{"mara", "discard", map[string]any{}},
	}
	for _, c := range calls {
		res := f.call(c.agent, c.tool, c.args)
		t.Logf("%s %s: error=%v %.200s", c.agent, c.tool, res.Error, strings.ReplaceAll(res.Text, "\n", " | "))
	}
	if got, _ := os.ReadFile(filepath.Join(victim, "a")); string(got) != "ceo's unsaved work\n" {
		t.Errorf("victim's tracked file changed: %q", got)
	}
	if _, err := os.Stat(filepath.Join(victim, "untracked")); err != nil {
		t.Errorf("victim's untracked file gone: %v", err)
	}
	if after := f.git(victim, "for-each-ref"); after != before {
		t.Errorf("victim's refs changed:\n%s\n->\n%s", before, after)
	}
	if on := f.git(victim, "branch", "--show-current"); on != "main" {
		t.Errorf("victim moved to %s", on)
	}
	if st := f.git(victim, "status", "--porcelain"); st != "M a\n?? untracked" && st != " M a\n?? untracked" {
		t.Logf("victim status: %q", st)
	}
}
