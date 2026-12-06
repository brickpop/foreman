package server

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/brickpop/foreman/internal/instances"
)

type fakeMessages struct {
	line  string // instance: text
	pause string // instance: paused
	sent  string
}

func (f *fakeMessages) Line(instance, text string) error {
	if instance == "asleep@ledger" {
		return instances.ErrNotRunning
	}
	f.line = instance + ": " + text
	return nil
}

func (f *fakeMessages) SendNow(instance string) { f.sent = instance }

func (f *fakeMessages) PauseCountdown(instance string, paused bool) {
	f.pause = fmt.Sprintf("%s: %v", instance, paused)
}

// Messages are in topics: the old list of a deployment's messages is gone.
func TestNoListOfADeploymentsMessages(t *testing.T) {
	h := New(Options{Guard: openGuard{}, Home: fakeHome("/home/ceo/.foreman"), Messages: &fakeMessages{}, UI: builtUI})
	if w := get(t, h, "/api/messages?deployment=atlas%40ledger"); w.Code == http.StatusOK && strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") {
		t.Errorf("still served: %s", w.Body)
	}
}

func TestTheCEOsLineAndTheCountdown(t *testing.T) {
	f := &fakeMessages{}
	h := New(Options{Guard: openGuard{}, Home: fakeHome("/home/ceo/.foreman"), Messages: f, UI: builtUI})
	do := func(method, path, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		return w
	}
	if w := do(http.MethodPost, "/api/instances/mara%40ledger/line", `{"text":"hi\nthere"}`); w.Code != http.StatusNoContent || f.line != "mara@ledger: hi\nthere" {
		t.Errorf("%d %q", w.Code, f.line)
	}
	if w := do(http.MethodPost, "/api/instances/asleep%40ledger/line", `{"text":"hi"}`); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "NOT_RUNNING") {
		t.Errorf("not running: %d %s", w.Code, w.Body)
	}
	if w := do(http.MethodPut, "/api/instances/mara%40ledger/countdown", `{"paused":true}`); w.Code != http.StatusNoContent || f.pause != "mara@ledger: true" {
		t.Errorf("%d %q", w.Code, f.pause)
	}
	if w := do(http.MethodPost, "/api/instances/mara%40ledger/send-now", ""); w.Code != http.StatusNoContent || f.sent != "mara@ledger" {
		t.Errorf("send now: %d %q", w.Code, f.sent)
	}
	if w := do(http.MethodPost, "/api/instances/mara%40ledger/line", `nope`); w.Code != http.StatusBadRequest {
		t.Errorf("bad body: %d", w.Code)
	}
}
