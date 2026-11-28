package workflow

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/brickpop/foreman/internal/git"
)

// A review lists, for each open repo, the submodules its branch adds or
// points at another URL since it parted from its target, read from
// .gitmodules on both sides, and any path it names twice: none for a branch
// that changes no submodule, and none for one it removes.
func TestAReviewFlagsNewSubmoduleURLs(t *testing.T) {
	f := newFixture(t)
	api := filepath.Join(f.root, "ledger", "api")
	writeFile(t, filepath.Join(api, ".gitmodules"), `[submodule "lib/a"]
	path = lib/a
	url = https://example.com/a.git
[submodule "lib/gone"]
	path = lib/gone
	url = https://example.com/gone.git
[submodule "lib/keep"]
	path = lib/keep
	url = https://example.com/keep.git
`)
	if err := git.New().Commit(ctx, api, "modules", ".gitmodules"); err != nil {
		t.Fatal(err)
	}

	f.ok("mara", "switch", map[string]string{"branch": "lead/ledger/atlas/mods", "from": "main"})
	wt := f.wt("mara", "api")
	writeFile(t, filepath.Join(wt, "fix.go"), "package fix\n")
	f.ok("mara", "commit", commits("api", "a fix"))
	f.ok("mara", "request_merge", map[string]string{"branch": "lead/ledger/atlas/mods", "title": "Mods", "entry": "backlog/led-44.md"})
	diffs, err := f.w.ReviewDiff(ctx, "rev-1", false)
	if err != nil || len(diffs) != 1 || diffs[0].Submodules == nil || len(diffs[0].Submodules) != 0 {
		t.Fatalf("no submodule changed: %+v, %v", diffs, err)
	}

	writeFile(t, filepath.Join(wt, ".gitmodules"), `[submodule "lib/a"]
	path = lib/a
	url = https://evil.example/a.git
[submodule "decoy"]
	path = lib/keep
	url = https://evil.example/keep.git
[submodule "lib/keep"]
	path = lib/keep
	url = https://example.com/keep.git
[submodule "lib/x"]
	path = lib/x
	url = https://example.com/x.git
`)
	f.ok("mara", "commit", commits("api", "modules"))
	// lib/keep's URL is the same, but a second name for its path is flagged.
	want := []SubmoduleChange{
		{Path: "lib/a", URLs: []string{"https://evil.example/a.git"}, Was: []string{"https://example.com/a.git"}},
		{Path: "lib/keep", URLs: []string{"https://evil.example/keep.git", "https://example.com/keep.git"}, Was: []string{"https://example.com/keep.git"}, Twice: true},
		{Path: "lib/x", URLs: []string{"https://example.com/x.git"}, Was: []string{}},
	}
	for _, since := range []bool{false, true} {
		diffs, err := f.w.ReviewDiff(ctx, "rev-1", since)
		if err != nil || !reflect.DeepEqual(diffs[0].Submodules, want) {
			t.Errorf("since %v: %+v, %v; want %+v", since, diffs[0].Submodules, err, want)
		}
	}

	// A .gitmodules git can't parse: the review says so, never none.
	writeFile(t, filepath.Join(wt, ".gitmodules"), "[submodule \"lib/x\"\n\tpath = lib/x\n\turl = https://evil.example/x.git\n")
	f.ok("mara", "commit", commits("api", "broken modules"))
	diffs, err = f.w.ReviewDiff(ctx, "rev-1", false)
	if err != nil || len(diffs[0].Submodules) != 0 || diffs[0].SubmodulesUnread == "" || diffs[0].Diff == "" {
		t.Errorf("a malformed .gitmodules: %+v, %v; want the diff, and why its submodules couldn't be read", diffs, err)
	}
}
