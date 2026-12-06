package main

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/brickpop/foreman/internal/home"
	"github.com/brickpop/foreman/internal/userdata"
)

// Foreman takes no folder: it runs from its home. A folder given (an old
// habit) is refused before anything is made.
func TestAFolderArgumentIsRefused(t *testing.T) {
	home := filepath.Join(t.TempDir(), "home")
	err := run([]string{"--no-open", "--home", home, "~/dev"}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "foreman takes no folder (~/dev)") {
		t.Errorf("%v", err)
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Error("the home was made anyway")
	}
}

func TestRelativeProgramsResolveAgainstTheStartFolder(t *testing.T) {
	cwd, _ := os.Getwd()
	for in, want := range map[string]string{
		".dev/fakeharness": filepath.Join(cwd, ".dev/fakeharness"),
		"./x":              filepath.Join(cwd, "x"),
		"bash":             "bash", // left to the PATH lookup
		"/usr/bin/env":     "/usr/bin/env",
	} {
		if got, err := resolveProgram(in); err != nil || got != want {
			t.Errorf("resolveProgram(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}

// The fake harness runs on the host only, so a Foreman on Podman refuses it
// before starting anything.
func TestFakeHarnessNeedsTheDirectEngine(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	err := run([]string{"--no-open", "--home", t.TempDir(), "--fake-harness", "/bin/true"}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "drop --fake-harness") {
		t.Errorf("on podman: %v", err)
	}
}

// --port wins over settings.toml's port, which serves when no flag is given.
func TestThePortFlagWinsOverTheSetting(t *testing.T) {
	if p := portOf("9000", 7000); p != "9000" {
		t.Errorf("flag and setting: %q", p)
	}
	if p := portOf("", 7000); p != "7000" {
		t.Errorf("setting alone: %q", p)
	}
}

func TestTheAgentPortIsTheNextOne(t *testing.T) {
	if p, err := nextPort("8888"); err != nil || p != "8889" {
		t.Errorf("8888: %q %v", p, err)
	}
	for _, bad := range []string{"65535", "0", "x", ""} {
		if _, err := nextPort(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

// A signal stops serving, puts the signals back (so a second Ctrl-C ends
// Foreman at once) and only then runs the shutdown.
func TestServeUntilShutsDownOnASignal(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	quit, signal := context.WithCancel(context.Background())
	released, shutdown := false, false
	var out bytes.Buffer
	done := make(chan error, 1)
	go func() {
		done <- serveUntil(quit, func() { released = true }, &out, &http.Server{Handler: http.NotFoundHandler()}, l, func() {
			if !released {
				t.Error("the shutdown ran before the signals were released")
			}
			if _, err := http.Get("http://" + l.Addr().String()); err == nil {
				t.Error("still serving during the shutdown")
			}
			shutdown = true
		})
	}()
	if _, err := http.Get("http://" + l.Addr().String()); err != nil {
		t.Fatalf("not serving: %v", err)
	}
	signal()
	if err := <-done; err != nil || !shutdown {
		t.Errorf("err %v, shutdown %v", err, shutdown)
	}
	if !bytes.Contains(out.Bytes(), []byte("Ctrl-C again")) {
		t.Errorf("printed %q", out.String())
	}
}

// Serving that fails returns its error, with no shutdown: nothing to stop.
func TestServeUntilReturnsAServingError(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_ = l.Close()
	err = serveUntil(context.Background(), func() {}, &bytes.Buffer{}, &http.Server{}, l, func() { t.Error("shut down") })
	if err == nil || errors.Is(err, http.ErrServerClosed) {
		t.Errorf("err %v", err)
	}
}

// One Foreman per machine: a second one says where the first serves, and
// touches nothing (no Foreman's HQ made, no port taken).
func TestASecondForemanPointsAtTheFirst(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	home, folder := filepath.Join(os.Getenv("HOME"), ".foreman"), filepath.Join(os.Getenv("HOME"), "foreman")
	first, err := userdata.TakeLock(home)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Release()
	if err := first.Announce("http://127.0.0.1:8888/?token=abc"); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run([]string{"--no-open", "--home", home}, &out); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); !strings.Contains(got, "already running") || !strings.Contains(got, "http://127.0.0.1:8888/?token=abc") {
		t.Errorf("%q", got)
	}
	if _, err := os.Stat(folder); !os.IsNotExist(err) {
		t.Error("the second one made Foreman's folder")
	}
}

// --version answers before anything else runs: no git check, no home, no lock.
func TestVersionFlag(t *testing.T) {
	t.Setenv("PATH", "") // no git: it must not be needed
	var out strings.Builder
	if err := run([]string{"--version"}, &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != "foreman dev\n" {
		t.Errorf("printed %q", out.String())
	}
}

// A post's link is an entry of the project's wiki or a branch of one of its
// repos, the HQ's included; a name ending in .md is never a branch's, so
// the page can tell the two apart.
func TestWhatAPostMayLink(t *testing.T) {
	src := linkSources{
		title: func(_, path string) (string, error) {
			if path == "spec/x.md" {
				return "X", nil
			}
			return "", home.ErrNotFound
		},
		project: func(string) (home.Project, error) {
			return home.Project{Here: true, Path: "/hq", Repos: []home.Repo{{ID: "api", Path: "/api"}, {ID: "web", Path: "/web", Problem: "missing"}}}, nil
		},
		hasBranch: func(_ context.Context, dir, branch string) bool {
			return (dir == "/api" && (branch == "wt/tove/cal" || branch == "notes.md")) || (dir == "/hq" && branch == "lead/plan") || dir == "/web"
		},
	}
	for ref, want := range map[string]bool{
		"spec/x.md": true, "wt/tove/cal": true, "lead/plan": true,
		"notes.md": false, "spec/y.md": false, "wt/tove/other": false, "../x": false,
	} {
		if got := linkable(context.Background(), src, "ledger", ref); got != want {
			t.Errorf("%s: %v, want %v", ref, got, want)
		}
	}
}
