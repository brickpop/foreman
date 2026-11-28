package home

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

// Proofs (Audy, msg-881): refusals that still show a submitted credential.

// A URL Go can't parse (a password with a bad escape or a space) falls to
// the scp-like branch, whose refusal quotes its path, credentials and all.
func TestUnparsableURLRefusalHidesCredentials(t *testing.T) {
	h := loaded(t, nil)
	if _, _, err := h.NewProject(ctx, "ledger", "", ""); err != nil {
		t.Fatal(err)
	}
	for _, remote := range []string{
		"https://fixture:fake-s3cret%zz@host.invalid/me/x.git",
		"https://fixture:fake-s3cret x@host.invalid/me/x.git",
	} {
		_, err := h.CloneRepo(ctx, "ledger", "x", remote, "")
		if err == nil || strings.Contains(err.Error(), "fake-s3cret") {
			t.Errorf("%s: %v", remote, err)
		}
	}
}

// A token in the query string (?private_token=) is in git's own message.
func TestCloneFailureHidesQueryToken(t *testing.T) {
	h := loaded(t, nil)
	if _, _, err := h.NewProject(ctx, "ledger", "", ""); err != nil {
		t.Fatal(err)
	}
	remote := "https://127.0.0.1:1/me/x.git?private_token=fake-s3cret"
	_, err := h.CloneRepo(ctx, "ledger", "x", remote, "")
	if err == nil || strings.Contains(err.Error(), "fake-s3cret") {
		t.Errorf("%s: %v", remote, err)
	}
}

// Restore's refusals after a clone that worked quote the URL as submitted.
func TestRestoreRefusalHidesCredentials(t *testing.T) {
	fresh := loaded(t, nil)
	root := t.TempDir()
	trunk := served(t, root, "acme/trunk.git", "trunk")
	config := filepath.Join(t.TempDir(), "gitconfig")
	writeFile(t, config, "[url \""+trunk+"\"]\n\tinsteadOf = https://fixture:fake-s3cret@git.example.invalid/acme/trunk.git\n")
	t.Setenv("GIT_CONFIG_GLOBAL", config)
	fresh.Sync(ctx)
	err := fresh.Restore(ctx, "https://fixture:fake-s3cret@git.example.invalid/acme/trunk.git")
	if !errors.Is(err, ErrInvalid) || strings.Contains(err.Error(), "fake-s3cret") {
		t.Errorf("restore: %v", err)
	}
}
