package instances

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/brickpop/foreman/internal/git"
	"github.com/brickpop/foreman/internal/harness"
	"github.com/brickpop/foreman/internal/harness/fake"
	"github.com/brickpop/foreman/internal/home"
	"github.com/brickpop/foreman/internal/profiles"
	"github.com/brickpop/foreman/internal/runner"
	"github.com/brickpop/foreman/internal/store"
)

// switching is a fixture with a second profile, work, on the codex harness
// (connected once its folder holds a login, and connected at the start).
// Both harnesses report hooks as statuses, every launch is recorded, and
// Foreman's notices to the lead are heard.
type switching struct {
	*fixture
	mu       sync.Mutex
	sessions []harness.Session
	told     []string // the notices: to, then the text
}

func newSwitching(t *testing.T, maxSessions int) *switching {
	t.Helper()
	f := &switching{fixture: newFixture(t, keepsRunning, maxSessions)}
	base := f.deps.Adapters["claude-code"].(fake.Adapter)
	f.deps.Adapters = map[string]harness.Adapter{
		"claude-code": heard{recording{base, &f.mu, &f.sessions}, false},
		"codex":       heard{recording{base, &f.mu, &f.sessions}, true},
	}
	f.deps.Notify = func(_ context.Context, _, to, text string) error {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.told = append(f.told, to, text)
		return nil
	}
	f.m = New(f.deps)
	if _, err := f.profiles.Create("work", "codex"); err != nil {
		t.Fatal(err)
	}
	f.connect(true)
	return f
}

// heard is a recorded fake harness whose hook events are its statuses; one
// with login is connected only while its folder holds a login.
type heard struct {
	recording
	login bool
}

func (h heard) Interpret(event string, _ []byte) harness.Activity { return harness.Activity(event) }

// Launch adds the login to the environment, for a test to tell runs apart.
func (h heard) Launch(s harness.Session) (harness.Launch, error) {
	l, err := h.recording.Launch(s)
	l.Env = append(l.Env, "FAKE_LOGIN="+s.Login)
	return l, err
}

func (h heard) Connected(dir string) bool {
	if !h.login {
		return true
	}
	_, err := os.Stat(filepath.Join(dir, "login"))
	return err == nil
}

// connect gives the work profile a login, or takes it away.
func (f *switching) connect(on bool) {
	f.t.Helper()
	login := filepath.Join(f.profiles.Dir("work"), "login")
	if !on {
		_ = os.Remove(login)
		return
	}
	write(f.t, login, "", 0o600)
}

// override sets tove's profile on ledger, for atlas ("" clears it).
func (f *switching) override(agent, profile string) {
	f.t.Helper()
	if _, _, err := f.hm.SetAgentProfile(ctx, "ledger", "atlas", agent, profile); err != nil {
		f.t.Fatal(err)
	}
}

// last is tove's last launch: mara's may come after it.
func (f *switching) last() harness.Session {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := len(f.sessions) - 1; i >= 0; i-- {
		if f.sessions[i].Instance == "tove@ledger" {
			return f.sessions[i]
		}
	}
	f.t.Fatal("tove never launched")
	return harness.Session{}
}

// notices are what the lead was told.
func (f *switching) notices() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.told...)
}

// deploy deploys atlas on ledger and wakes tove: both run.
func (f *switching) deploy() {
	f.t.Helper()
	if _, err := f.m.Deploy(ctx, "atlas", "ledger", false); err != nil {
		f.t.Fatal(err)
	}
	if err := f.m.Wake(ctx, "tove@ledger"); err != nil {
		f.t.Fatal(err)
	}
	f.waitStatus("mara@ledger", Running)
	f.waitStatus("tove@ledger", Running)
}

// An agent runs on its project's override for it, with that profile's
// login; the others on the project's profile. Another team's agent of the
// same name has no override here.
func TestAnAgentRunsOnItsOverride(t *testing.T) {
	f := newSwitching(t, 12)
	f.override("tove", "work")
	f.deploy()
	tove := f.status("tove@ledger")
	if tove.Profile != "work" || tove.Harness != "codex" || f.last().Login != f.profiles.Dir("work") {
		t.Errorf("tove runs on %s/%s with %s", tove.Profile, tove.Harness, f.last().Login)
	}
	if mara := f.status("mara@ledger"); mara.Profile != "default" || mara.Harness != "claude-code" {
		t.Errorf("mara runs on %s/%s", mara.Profile, mara.Harness)
	}
	project, _ := f.hm.Project("ledger")
	team, _ := f.hm.Team("atlas")
	team.ID = "orion"
	if on := f.m.runsOn(team, project, "tove"); on.profile != "default" {
		t.Errorf("orion's tove runs on %q", on.profile)
	}
	// The override outlives a stop and a redeploy.
	if err := f.m.Stop(ctx, "atlas@ledger"); err != nil {
		t.Fatal(err)
	}
	f.deploy()
	if tove := f.status("tove@ledger"); tove.Profile != "work" {
		t.Errorf("tove after a redeploy runs on %s", tove.Profile)
	}
}

// An override that can't run fails only its agent's start, saying why: the
// deploy goes on, and the instance's row says what it wants and why not.
func TestABrokenOverrideFailsOnlyThatAgent(t *testing.T) {
	f := newSwitching(t, 12)
	f.connect(false)
	f.override("tove", "work")
	if _, err := f.m.Deploy(ctx, "atlas", "ledger", false); err != nil {
		t.Fatalf("an override that can't run blocks the deploy: %v", err)
	}
	f.waitStatus("mara@ledger", Running)
	if err := f.m.Wake(ctx, "tove@ledger"); err != nil {
		t.Fatal(err)
	}
	tove := f.waitStatus("tove@ledger", Stopped)
	if !strings.Contains(tove.StopReason, "The work profile isn't connected yet") {
		t.Errorf("tove's reason: %q", tove.StopReason)
	}
	list, _ := f.m.List(ctx)
	for _, inst := range list {
		if inst.ID == "tove@ledger" && (inst.Wanted != "work" || inst.Why != whyNotConnected) {
			t.Errorf("tove's row: wanted %q, why %q", inst.Wanted, inst.Why)
		}
		if inst.ID == "mara@ledger" && (inst.Wanted != "default" || inst.Why != "") {
			t.Errorf("mara's row: wanted %q, why %q", inst.Wanted, inst.Why)
		}
	}
	if f.status("mara@ledger").Status != Running {
		t.Error("mara stopped with tove")
	}
}

// Sleep, from each status at work, puts the agent to sleep with its slot
// free; its next wake starts it on its profile as it is then, continuing its
// conversation on the same harness and starting fresh on another.
func TestSleepFromEachStatusAtWork(t *testing.T) {
	f := newSwitching(t, 12)
	f.deploy()
	for _, event := range []string{"busy", "idle", "waiting"} {
		f.m.Hook("tove@ledger", event, nil)
		from := f.status("tove@ledger").Status
		was, err := f.m.Sleep(ctx, "tove@ledger", Queued, Starting, Running, Idle, Awaiting)
		if err != nil || was != from {
			t.Fatalf("from %s: %q %v", from, was, err)
		}
		if tove := f.status("tove@ledger"); tove.Status != Asleep || tove.Restarts != 0 || f.m.Live("tove@ledger") {
			t.Fatalf("after a sleep from %s: %s, live %v", from, tove.Status, f.m.Live("tove@ledger"))
		}
		f.override("tove", map[bool]string{true: "work", false: ""}[event != "idle"])
		if err := f.m.Wake(ctx, "tove@ledger"); err != nil {
			t.Fatal(err)
		}
		tove := f.waitStatus("tove@ledger", Running)
		s := f.last()
		if want := map[bool]string{true: "codex", false: "claude-code"}[event != "idle"]; tove.Harness != want {
			t.Errorf("woken after %s: on %s, want %s", from, tove.Harness, want)
		}
		if s.Continue {
			t.Errorf("woken after %s on another harness, continuing", from)
		}
	}
	// The same harness continues: work → work after a sleep.
	f.m.Hook("tove@ledger", "idle", nil)
	if _, err := f.m.Sleep(ctx, "tove@ledger", Idle); err != nil {
		t.Fatal(err)
	}
	if err := f.m.Wake(ctx, "tove@ledger"); err != nil {
		t.Fatal(err)
	}
	f.waitStatus("tove@ledger", Running)
	if !f.last().Continue {
		t.Error("woken on the same harness, not continuing")
	}
}

// A queued agent's sleep takes it out of the queue; a starting one's ends
// its start; either way it is asleep, and the slot goes to whoever waits.
func TestSleepWhileQueuedOrStarting(t *testing.T) {
	f := newSwitching(t, 1)
	if _, err := f.m.Deploy(ctx, "atlas", "ledger", false); err != nil {
		t.Fatal(err)
	}
	f.waitStatus("mara@ledger", Running)
	if err := f.m.Wake(ctx, "tove@ledger"); err != nil {
		t.Fatal(err)
	}
	f.waitStatus("tove@ledger", Queued)
	if was, err := f.m.Sleep(ctx, "tove@ledger", Queued, Starting, Running, Idle, Awaiting); err != nil || was != Queued {
		t.Fatalf("queued: %q %v", was, err)
	}
	if f.status("tove@ledger").Status != Asleep {
		t.Fatalf("tove after its sleep: %s", f.status("tove@ledger").Status)
	}
	// Mara's slot goes to nobody: tove left the queue.
	if _, err := f.m.Sleep(ctx, "mara@ledger", Running); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	if s := f.status("tove@ledger").Status; s != Asleep {
		t.Errorf("tove started from a queue it left: %s", s)
	}

	slow := &slowGit{Git: f.m.Git, entered: make(chan struct{}), release: make(chan struct{})}
	f.m.Git = slow
	t.Cleanup(func() { closeOnce(slow.release) })
	if err := f.m.Wake(ctx, "tove@ledger"); err != nil {
		t.Fatal(err)
	}
	<-slow.entered
	if was, err := f.m.Sleep(ctx, "tove@ledger", Queued, Starting, Running, Idle, Awaiting); err != nil || was != Starting {
		t.Fatalf("starting: %q %v", was, err)
	}
	closeOnce(slow.release)
	time.Sleep(200 * time.Millisecond) // the start finishes, and stops what it launched
	if tove := f.status("tove@ledger"); tove.Status != Asleep || f.m.Live("tove@ledger") {
		t.Errorf("after a sleep mid-start: %s (%s), live %v", tove.Status, tove.StopReason, f.m.Live("tove@ledger"))
	}
}

// Sleep leaves an agent that is asleep, stopped, or not in a status it was
// given as it is: the room's sleep, from idle, never cuts a turn that
// started after its check.
func TestSleepLeavesWhatIsNotInItsStatuses(t *testing.T) {
	f := newSwitching(t, 12)
	if _, err := f.m.Deploy(ctx, "atlas", "ledger", false); err != nil {
		t.Fatal(err)
	}
	f.waitStatus("mara@ledger", Running)
	if was, err := f.m.Sleep(ctx, "tove@ledger", Queued, Starting, Running, Idle, Awaiting, Asleep); err != nil || was != "" {
		t.Errorf("asleep: %q %v", was, err)
	}
	if was, err := f.m.Sleep(ctx, "mara@ledger", Idle); err != nil || was != "" || f.status("mara@ledger").Status != Running {
		t.Errorf("running, slept from idle: %q %v", was, err)
	}
	if err := f.m.Stop(ctx, "atlas@ledger"); err != nil {
		t.Fatal(err)
	}
	if was, err := f.m.Sleep(ctx, "mara@ledger", Stopped, Running); err != nil || was != "" || f.status("mara@ledger").Status != Stopped {
		t.Errorf("stopped: %q %v", was, err)
	}
}

// A sleep whose process can't be stopped keeps the agent as it was, live: a
// run that may still be up is never marked asleep, nor started twice. A
// switch says which agent still runs on its old profile, and puts the
// others to sleep all the same.
func TestASwitchThatCantStopSaysWho(t *testing.T) {
	f := newSwitching(t, 12)
	u := &unstoppable{Runner: f.deps.Runner}
	t.Cleanup(func() {
		for _, p := range u.procs {
			_ = p.Stop(time.Second)
		}
	})
	f.deps.Runner = u
	f.m = New(f.deps)
	f.deploy()
	f.m.Hook("tove@ledger", "busy", nil)
	if _, err := f.m.Sleep(ctx, "tove@ledger", Running); err == nil || f.status("tove@ledger").Status != Running || !f.m.Live("tove@ledger") {
		t.Fatalf("a failed stop: %v, %s", err, f.status("tove@ledger").Status)
	}
	err := f.m.Switched(ctx, "atlas@ledger", []string{"mara", "tove"})
	if !errors.Is(err, ErrNotStopped) || !strings.Contains(err.Error(), "Mara couldn't be stopped (podman isn't answering): it runs on its old profile until it stops.") ||
		!strings.Contains(err.Error(), "Tove couldn't be stopped") {
		t.Errorf("the switch: %v", err)
	}
	// The run's end is still followed: no crash restart is skipped.
	if f.m.runs["tove@ledger"].ending != notEnding {
		t.Error("a failed stop left the run ending")
	}
}

// A switch tells the lead once which agents it cut mid-turn (running or
// awaiting), the lead among them; agents idle, queued or starting go
// unmentioned, and a switch of the lead alone tells nobody.
func TestTheLeadHearsOfCutTurns(t *testing.T) {
	f := newSwitching(t, 12)
	f.deploy()
	f.m.Hook("tove@ledger", "idle", nil)
	if err := f.m.Switched(ctx, "atlas@ledger", []string{"tove"}); err != nil {
		t.Fatal(err)
	}
	if told := f.notices(); len(told) != 0 {
		t.Errorf("an idle agent's switch told %v", told)
	}
	if err := f.m.Switched(ctx, "atlas@ledger", []string{"mara"}); err != nil {
		t.Fatal(err)
	}
	if told := f.notices(); len(told) != 0 {
		t.Errorf("the lead's own switch told %v", told)
	}

	if err := f.m.Wake(ctx, "mara@ledger"); err != nil {
		t.Fatal(err)
	}
	if err := f.m.Wake(ctx, "tove@ledger"); err != nil {
		t.Fatal(err)
	}
	f.waitStatus("mara@ledger", Running)
	f.waitStatus("tove@ledger", Running)
	f.m.Hook("tove@ledger", "waiting", nil)
	f.override("tove", "work")
	if err := f.m.Switched(ctx, "atlas@ledger", []string{"tove"}); err != nil {
		t.Fatal(err)
	}
	want := []string{"mara@ledger", "From Foreman: Tove was switched to work mid-turn: its current task stopped."}
	if told := f.notices(); strings.Join(told, "|") != strings.Join(want, "|") {
		t.Errorf("told %q, want %q", told, want)
	}

	if err := f.m.Wake(ctx, "tove@ledger"); err != nil {
		t.Fatal(err)
	}
	f.waitStatus("tove@ledger", Running)
	f.override("tove", "")
	if _, _, err := f.hm.SetProfile(ctx, "ledger", "work", "atlas", []string{"mara", "tove"}); err != nil {
		t.Fatal(err)
	}
	if err := f.m.Switched(ctx, "atlas@ledger", []string{"mara", "tove"}); err != nil {
		t.Fatal(err)
	}
	if told := f.notices(); len(told) != 4 || told[3] != "From Foreman: Mara and Tove were switched to work mid-turn: their current tasks stopped." {
		t.Errorf("told %q", told)
	}
}

// A start that read the old profile before a switch was saved is ended by
// the switch before its harness launches: once Switched returns, no session
// on the old login is launched, and the agent's next start runs on the new.
func TestAStartRacingASwitchNeverRunsOnTheOldProfile(t *testing.T) {
	f := newSwitching(t, 12)
	logins := &loginRunner{Runner: f.deps.Runner, logins: map[runner.Process]string{}}
	f.deps.Runner = logins
	f.m = New(f.deps)
	if _, err := f.m.Deploy(ctx, "atlas", "ledger", false); err != nil {
		t.Fatal(err)
	}
	f.waitStatus("mara@ledger", Running)
	slow := &slowGit{Git: f.m.Git, entered: make(chan struct{}), release: make(chan struct{})}
	f.m.Git = slow
	t.Cleanup(func() { closeOnce(slow.release) })
	if err := f.m.Wake(ctx, "tove@ledger"); err != nil {
		t.Fatal(err)
	}
	<-slow.entered // its launch read default, and waits on its sandbox
	f.override("tove", "work")
	if err := f.m.Switched(ctx, "atlas@ledger", []string{"tove"}); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	switched := len(f.sessions)
	f.mu.Unlock()
	closeOnce(slow.release)
	if err := f.m.Wake(ctx, "tove@ledger"); err != nil {
		t.Fatal(err)
	}
	tove := f.waitStatus("tove@ledger", Running)
	time.Sleep(200 * time.Millisecond) // the old start has passed its launch by now
	f.mu.Lock()
	for _, s := range f.sessions[switched:] {
		if s.Instance == "tove@ledger" && s.Login != f.profiles.Dir("work") {
			t.Errorf("a session on %s launched after the switch", s.Login)
		}
	}
	f.mu.Unlock()
	f.m.mu.Lock()
	live := f.m.runs["tove@ledger"].proc
	f.m.mu.Unlock()
	if login := logins.of(live); tove.Profile != "work" || login != f.profiles.Dir("work") {
		t.Errorf("tove runs on %s, its live process on the login %q", tove.Profile, login)
	}
}

// A switch while agents can't start (Podman unhealthy, say) still stops
// them: a stop never waits for that.
func TestASwitchStopsWhileAgentsCantStart(t *testing.T) {
	f := newSwitching(t, 12)
	f.deploy()
	f.m.Hook("tove@ledger", "busy", nil)
	f.m.Blocked = func() error { return errors.New("podman isn't running") }
	if err := f.m.Switched(ctx, "atlas@ledger", []string{"tove"}); err != nil {
		t.Fatalf("the switch: %v", err)
	}
	if tove := f.status("tove@ledger"); tove.Status != Asleep || f.m.Live("tove@ledger") {
		t.Errorf("tove after a switch while blocked: %s, live %v", tove.Status, f.m.Live("tove@ledger"))
	}
}

// A switch reaches only its own deployment's agents: another team deployed
// since, with an agent of the same id, is left alone.
func TestASwitchLeavesAnotherDeploymentsAgent(t *testing.T) {
	f := newSwitching(t, 12)
	write(t, f.hm.HQ("teams", "orion.toml"), "team = \"orion\"\nname = \"Orion\"\nlead = \"tove\"\n\n[agents.tove]\nname = \"Tove\"\nrole = \"team_lead\"\n", 0o644)
	if err := f.hm.Load(ctx, home.Deps{Git: git.New(), Projects: f.db.Projects()}); err != nil {
		t.Fatal(err)
	}
	f.deploy()
	if _, err := f.m.Deploy(ctx, "orion", "ledger", false); err != nil {
		t.Fatal(err)
	}
	f.waitStatus("tove@ledger", Running)
	if err := f.m.Switched(ctx, "atlas@ledger", []string{"tove"}); err != nil {
		t.Fatal(err)
	}
	if tove := f.status("tove@ledger"); tove.DeploymentID != "orion@ledger" || tove.Status != Running {
		t.Errorf("orion's tove after atlas's switch: %s on %s", tove.Status, tove.DeploymentID)
	}
}

// loginRunner keeps the login each process was launched with (the fake
// harness's FAKE_LOGIN, which heard sets).
type loginRunner struct {
	runner.Runner
	mu     sync.Mutex
	logins map[runner.Process]string
}

func (l *loginRunner) Start(ctx context.Context, spec runner.Spec) (runner.Process, error) {
	p, err := l.Runner.Start(ctx, spec)
	if err == nil {
		l.mu.Lock()
		for _, e := range spec.Env {
			if v, ok := strings.CutPrefix(e, "FAKE_LOGIN="); ok {
				l.logins[p] = v
			}
		}
		l.mu.Unlock()
	}
	return p, err
}

func (l *loginRunner) of(p runner.Process) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.logins[p]
}

// counted counts the profiles read.
type counted struct {
	Profiles
	mu   *sync.Mutex
	gets *int
}

func (c counted) Get(name string) (profiles.Profile, error) {
	c.mu.Lock()
	*c.gets++
	c.mu.Unlock()
	return c.Profiles.Get(name)
}

// A list reads each profile once, however many agents run on it.
func TestAListReadsEachProfileOnce(t *testing.T) {
	f := newSwitching(t, 12)
	gets := 0
	f.m.Profiles = counted{f.profiles, &f.mu, &gets}
	f.deploy()
	f.mu.Lock()
	gets = 0
	f.mu.Unlock()
	if _, err := f.m.List(ctx); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if gets != 1 {
		t.Errorf("default read %d times for two agents", gets)
	}
}

// A profile name that isn't one counts as missing: never the default's
// folder, which Dir would map it to.
func TestAnInvalidProfileNameIsMissing(t *testing.T) {
	f := newSwitching(t, 12)
	for _, name := range []string{"../default", "Default", "default/x", ""} {
		if on, why := f.m.runnable(name); why != whyMissing || on.ready() {
			t.Errorf("%q: %+v %s", name, on, why)
		}
		if err := f.m.Runnable(name); !errors.Is(err, ErrCantRun) {
			t.Errorf("%q runnable: %v", name, err)
		}
	}
	project, _ := f.hm.Project("ledger")
	project.AgentProfiles = map[string]map[string]string{"atlas": {"tove": "../default"}}
	team, _ := f.hm.Team("atlas")
	if on := f.m.runsOn(team, project, "tove"); on.ready() || on.wanted != "../default" || on.why != whyMissing || on.login != "" {
		t.Errorf("tove: %+v", on)
	}
	if err := f.m.Runnable("work"); err != nil {
		t.Errorf("work: %v", err)
	}
	f.connect(false)
	if err := f.m.Runnable("work"); !errors.Is(err, ErrCantRun) || !strings.HasSuffix(err.Error(), ": The work profile isn't connected yet") {
		t.Errorf("work, not connected: %v", err)
	}
}

// The preview names profiles and harnesses only: no folder, no URL; the
// profile the deploy dialog picked stands for the project's, before Deploy
// saves it, for the agents without an override. A name that isn't one is
// refused.
func TestThePreview(t *testing.T) {
	f := newSwitching(t, 12)
	f.override("tove", "work")
	rows, err := f.m.Preview(ctx, "atlas", "ledger", "")
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(rows)
	if strings.Contains(string(data), "/") || strings.Contains(string(data), f.root) {
		t.Errorf("the preview holds a path: %s", data)
	}
	if rows[1].Wanted != "work" || rows[1].Why != "" || rows[1].Harness != "codex" {
		t.Errorf("tove's row %+v", rows[1])
	}
	f.connect(false)
	rows, _ = f.m.Preview(ctx, "atlas", "ledger", "work")
	if mara := rows[0]; mara.Wanted != "work" || mara.Harness != "codex" || mara.Why != whyNotConnected {
		t.Errorf("mara on work: %+v", mara)
	}
	if rows, _ := f.m.Preview(ctx, "atlas", "ledger", "nope"); rows[0].Why != whyMissing || rows[1].Wanted != "work" {
		t.Errorf("a profile that doesn't exist: %+v", rows)
	}
	if _, err := f.m.Preview(ctx, "atlas", "ledger", "../work"); !errors.Is(err, ErrInvalid) {
		t.Errorf("not a name: %v", err)
	}
	if p, _ := f.hm.Project("ledger"); p.Profile != "default" {
		t.Errorf("the preview saved the project's profile: %s", p.Profile)
	}
}

// A switch that can't read an agent reports it as not stopped, never a
// silent success.
func TestASwitchThatCantReadAnAgentSaysSo(t *testing.T) {
	f := newSwitching(t, 12)
	f.deploy()
	f.waitStatus("tove@ledger", Running)
	f.m.Instances = unreadable{f.m.Instances}
	if err := f.m.Switched(ctx, "atlas@ledger", []string{"tove"}); !errors.Is(err, ErrNotStopped) {
		t.Fatalf("a switch that can't read tove: %v, want ErrNotStopped", err)
	}
}

// unreadable fails every read of an instance, as a broken store would.
type unreadable struct{ store.Instances }

func (unreadable) Get(context.Context, string) (store.Instance, error) {
	return store.Instance{}, errors.New("disk I/O error")
}
