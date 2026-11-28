package home

import (
	"strings"
	"testing"
)

// Proof (Audy, msg-953): a password holding #, ? or / ends Redact's
// authority early, so it isn't found, and the refusal quotes it.
func TestRefusalHidesPasswordWithDelimiters(t *testing.T) {
	h := loaded(t, nil)
	if _, _, err := h.NewProject(ctx, "ledger", "", ""); err != nil {
		t.Fatal(err)
	}
	for _, remote := range []string{
		"https://fixture:fake#s3cret@127.0.0.1:1/me/x.git",
		"https://fixture:fake?s3cret@127.0.0.1:1/me/x.git",
		"https://fixture:fake/s3cret@127.0.0.1:1/me/x.git",
	} {
		_, err := h.CloneRepo(ctx, "ledger", "x", remote, "")
		if err == nil || strings.Contains(err.Error(), "s3cret") {
			t.Errorf("%s: %v", remote, err)
		}
	}
}
