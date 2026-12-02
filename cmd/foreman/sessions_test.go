package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/brickpop/foreman/internal/runner"
	"github.com/brickpop/foreman/internal/runner/direct"
	"github.com/brickpop/foreman/internal/server"
	"github.com/brickpop/foreman/internal/sessionlog"
	"github.com/brickpop/foreman/internal/terminal"
)

// newTestSessions runs real processes (the Direct engine) and logs them in a
// temporary folder; opened counts the logs opened.
func newTestSessions(t *testing.T, r runner.Runner) (s *sessions, opened *int) {
	t.Helper()
	logs := sessionlog.Dir{Root: t.TempDir()}
	opened = new(int)
	return newSessions(r, func(instance string) (terminal.Log, error) {
		*opened++
		return logs.Open(instance)
	}), opened
}

func sh(script string) runner.Spec { return runner.Spec{Command: []string{"/bin/sh", "-c", script}} }

func waitExit(t *testing.T, s *sessions, instance string) {
	t.Helper()
	s.mu.Lock()
	term := s.terms[instance]
	s.mu.Unlock()
	select {
	case <-term.Done():
	case <-time.After(5 * time.Second):
		t.Fatalf("%s never exited", instance)
	}
}

func TestSessionsStartRules(t *testing.T) {
	s, opened := newTestSessions(t, direct.Runner{})
	ctx := context.Background()
	if _, err := s.Attach("nobody"); !errors.Is(err, server.ErrNoTerminal) {
		t.Errorf("attach unknown: %v", err)
	}
	befores := 0
	before := func() error { befores++; return nil }
	if err := s.start(ctx, "x", sh("read line"), before); err != nil {
		t.Fatal(err)
	}
	// A second start (another tab) finds it running: what runs just before
	// a start doesn't, so a live session's records stay.
	if err := s.start(ctx, "x", sh("true"), before); !errors.Is(err, errRunning) {
		t.Errorf("second start while running: %v", err)
	}
	if befores != 1 {
		t.Errorf("before ran %d times, want once", befores)
	}
	a, err := s.Attach("x")
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if err := a.Input([]byte("go\r")); err != nil {
		t.Fatal(err)
	}
	waitExit(t, s, "x")
	if code, exited := a.Exit(); !exited || code != 0 {
		t.Errorf("Exit = %d, %v", code, exited)
	}
	// After an exit the instance can run again, in a new terminal with a new log.
	if err := s.start(ctx, "x", sh("true"), nil); err != nil {
		t.Fatalf("restart after exit: %v", err)
	}
	if *opened != 2 {
		t.Errorf("opened %d logs, want 2", *opened)
	}
}

func TestSessionsFailedStartLeavesNothingBehind(t *testing.T) {
	s, _ := newTestSessions(t, direct.Runner{})
	if err := s.start(context.Background(), "x", runner.Spec{}, nil); err == nil {
		t.Fatal("start of an empty command succeeded")
	}
	if _, err := s.Attach("x"); !errors.Is(err, server.ErrNoTerminal) {
		t.Errorf("a failed start left an instance behind: %v", err)
	}
	noLog := newSessions(direct.Runner{}, func(string) (terminal.Log, error) { return nil, errors.New("disk full") })
	if err := noLog.start(context.Background(), "x", sh("true"), nil); err == nil {
		t.Error("start succeeded without a log")
	}
}

func TestStopAllEndsTheTerminalsThatRun(t *testing.T) {
	s, _ := newTestSessions(t, direct.Runner{})
	ctx := context.Background()
	for _, id := range []string{"a", "b"} {
		if err := s.start(ctx, id, sh("read line"), nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.start(ctx, "done", sh("true"), nil); err != nil {
		t.Fatal(err)
	}
	waitExit(t, s, "done")
	s.stopAll()
	for _, id := range []string{"a", "b"} {
		waitExit(t, s, id)
	}
}
