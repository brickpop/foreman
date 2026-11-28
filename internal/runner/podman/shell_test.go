package podman

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/brickpop/foreman/internal/runner"
)

// The command enters the running container as the agent's user (by uid,
// no name lookup), in the
// folder, with the image's own env and bash by absolute path (never one an
// agent put first on the PATH) and no home, so none of the agent's dotfiles, without the agent's
// team-tool link, and nothing else: no --privileged, no --env-host. A part
// with a space or a shell character is single-quoted.
func TestShellCommand(t *testing.T) {
	t.Setenv("FOREMAN_PODMAN_SOCKET", "")
	got, err := ShellCommand("3fa2c1-tove@ledger", "/Users/ceo/foreman/worktrees/ledger/tove/my site")
	want := "podman exec -it --user 1000:1000 -w '/Users/ceo/foreman/worktrees/ledger/tove/my site' foreman-3fa2c1-tove-ledger /usr/bin/env -u FOREMAN_AGENT_TOKEN -u FOREMAN_AGENT_URL HOME=/nonexistent /bin/bash --norc --noprofile"
	if err != nil || got != want {
		t.Errorf("got %q, %v\nwant %q", got, err, want)
	}
	t.Setenv("FOREMAN_PODMAN_SOCKET", "/run/user/1000/podman/podman.sock")
	got, _ = ShellCommand("c", "/w")
	if want := "podman --url unix:///run/user/1000/podman/podman.sock exec -it --user 1000:1000 -w /w foreman-c /usr/bin/env -u FOREMAN_AGENT_TOKEN -u FOREMAN_AGENT_URL HOME=/nonexistent /bin/bash --norc --noprofile"; got != want {
		t.Errorf("with a socket: %q, want %q", got, want)
	}
}

// What single quotes can't hold in every shell is refused, never escaped:
// a quote, a backslash (fish reads it inside quotes), a newline, any
// control character.
func TestShellCommandRefusesWhatItCantQuote(t *testing.T) {
	t.Setenv("FOREMAN_PODMAN_SOCKET", "")
	for _, dir := range []string{"/w/it's", `/w/a\b`, "/w/a\nb", "/w/a\rb", "/w/a\x1bb", "/w/a\x00b", "/w/a\u0085b"} {
		if got, err := ShellCommand("c", dir); !errors.Is(err, ErrUnquotable) {
			t.Errorf("%q: %q, %v; want ErrUnquotable", dir, got, err)
		}
	}
}

// The copied command names the container Start creates for the same process
// name (an instance's, as launch passes it): one function names both.
func TestShellCommandNamesTheContainerStartMakes(t *testing.T) {
	t.Setenv("FOREMAN_PODMAN_SOCKET", "")
	for _, name := range []string{"3fa2c1-tove@ledger", "a8c4e1-leady@productivity", "c'; rm -rf ~; '"} {
		created := (&Runner{}).createSpec(runner.Spec{Name: name}).Name
		got, err := ShellCommand(name, "/w")
		if err != nil {
			t.Fatalf("%q: %v", name, err)
		}
		words := strings.Fields(got)
		if container := words[slices.Index(words, "-w")+2]; container != created {
			t.Errorf("%q: the command names %q, Start makes %q: %s", name, container, created, got)
		}
	}
}

// Shell characters are inside the quotes: $, `, ;, &, |, *, spaces, and a
// leading dash or tilde never reach the shell bare.
func TestQuote(t *testing.T) {
	for in, want := range map[string]string{
		"plain/path.git": "plain/path.git",
		"$(touch x)":     "'$(touch x)'",
		"a`b`":           "'a`b`'",
		"a;b&c|d*":       "'a;b&c|d*'",
		"~/x":            "'~/x'",
		"tove@ledger":    "'tove@ledger'",
		"":               "''",
	} {
		if got, err := quote(in); err != nil || got != want {
			t.Errorf("%q: %q, %v; want %q", in, got, err, want)
		}
	}
}
