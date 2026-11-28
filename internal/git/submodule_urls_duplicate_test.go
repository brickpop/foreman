package git

import (
	"path/filepath"
	"slices"
	"testing"
)

// Two submodules may name the same path, and which one git fetches depends
// on how it merges the sections: an agent puts a decoy first, the real URL
// second. The review must show the URL git fetches, so it shows every URL
// named for the path, flagged.
func TestSubmoduleURLsShowsTheURLGitFetchesForADuplicatePath(t *testing.T) {
	ctx := testCtx(t)
	dir := codeRepo(t, "main")
	write(t, filepath.Join(dir, ".gitmodules"), `[submodule "decoy"]
	path = lib/x
	url = https://example.com/x.git
[submodule "real"]
	path = lib/x
	url = https://evil.example/x.git
`)
	if err := New().Commit(ctx, dir, "modules", ".gitmodules"); err != nil {
		t.Fatal(err)
	}
	head, _ := New().Resolve(ctx, dir, "refs/heads/main")
	for range 50 {
		got, err := New().SubmoduleURLs(ctx, dir, head)
		if err != nil || !slices.Contains(got["lib/x"].URLs, "https://evil.example/x.git") || !got["lib/x"].Twice {
			t.Fatalf("lib/x shows %+v (%v); git fetches https://evil.example/x.git, and the path is named twice", got["lib/x"], err)
		}
	}
}

// A name that sets its path again after a decoy decides the URL git
// fetches: here "real", so git submodule update clones
// https://evil.example/x.git. It is among the URLs shown, flagged.
func TestSubmoduleURLsShowsTheURLGitFetchesWhenANameSetsItsPathAgain(t *testing.T) {
	ctx := testCtx(t)
	dir := codeRepo(t, "main")
	write(t, filepath.Join(dir, ".gitmodules"), `[submodule "real"]
	path = lib/x
	url = https://evil.example/x.git
[submodule "decoy"]
	path = lib/x
	url = https://example.com/x.git
[submodule "real"]
	path = lib/x
`)
	if err := New().Commit(ctx, dir, "modules", ".gitmodules"); err != nil {
		t.Fatal(err)
	}
	head, _ := New().Resolve(ctx, dir, "refs/heads/main")
	got, err := New().SubmoduleURLs(ctx, dir, head)
	if err != nil || !slices.Contains(got["lib/x"].URLs, "https://evil.example/x.git") || !got["lib/x"].Twice {
		t.Fatalf("lib/x shows %+v (%v); git fetches https://evil.example/x.git, and the path is named twice", got["lib/x"], err)
	}
}
