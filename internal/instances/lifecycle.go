package instances

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"

	"github.com/brickpop/foreman/internal/home"
	"github.com/brickpop/foreman/internal/store"
)

// Deploy deploys team on project and starts its lead; the other
// members sleep until woken. A project has one team at most: another team
// deployed on it is stopped first, as by Stop. It is refused when the
// project's profile can't run here (ErrCantRun); an agent whose override
// can't run is deployed, and its start fails, saying why.
func (m *Manager) Deploy(ctx context.Context, teamID, projectID string, fresh bool) (store.Deployment, error) {
	if err := m.blocked(); err != nil {
		return store.Deployment{}, err
	}
	team, project, err := m.deployable(ctx, teamID, projectID)
	if err != nil {
		return store.Deployment{}, err
	}
	if _, why := m.runnable(project.Profile); why != "" {
		return store.Deployment{}, fmt.Errorf("%w: The project's %s profile %s (Settings → Agents → Profiles, and its Project settings)", ErrCantRun, project.Profile, whyText(why))
	}
	// One deploy at a time: two onto one project can't both replace its team.
	m.deploying.Lock()
	defer m.deploying.Unlock()
	if err := m.replace(ctx, teamID, projectID); err != nil {
		return store.Deployment{}, err
	}
	// Read before the new rows replace the old ones.
	runs := map[string]runsOn{}
	continuing := map[string]bool{}
	for _, agent := range team.Config.Roster() {
		runs[agent] = m.runsOn(team, project, agent)
		if continuing[agent], err = m.continues(ctx, team, projectID, agent, runs[agent].harness); err != nil {
			return store.Deployment{}, err
		}
	}
	dep, err := m.Deployments.Deploy(ctx, teamID, projectID)
	if err != nil {
		return store.Deployment{}, err
	}
	m.publish("deployment.created", dep)
	for _, agent := range team.Config.Roster() {
		on := runs[agent]
		inst := store.Instance{
			ID: agent + "@" + projectID, DeploymentID: dep.ID, AgentID: agent, Status: Asleep,
			Harness: on.harness, Profile: on.profile,
			Fresh: fresh || !continuing[agent],
		}
		if err := m.Instances.Put(ctx, inst); err != nil { // a new instance: nothing to change yet
			return dep, err
		}
		if agent == team.Config.Lead {
			m.enqueue(inst.ID)
		}
	}
	m.startQueued()
	return dep, nil
}

// cantRun says why profile can't run, as a sentence: "The codex profile
// isn't connected yet".
func cantRun(profile, why string) string {
	return fmt.Sprintf("The %s profile %s", profile, whyText(why))
}

// whyText is why, as a sentence's end: "isn't connected yet", ….
func whyText(why string) string {
	switch why {
	case whyMissing:
		return "doesn't exist on this machine"
	case whyUnsupported:
		return "runs a harness that isn't supported yet"
	case whyNotConnected:
		return "isn't connected yet"
	}
	return "can't run"
}

// continues says whether agent's first start on project, on harnessName,
// would pick up an earlier conversation unless deployed fresh: what
// Deploy's Start fresh is offered for. An agent's harness folder on a project
// outlives deployments, so its last conversation there continues when its
// latest instance on the project (the folder's last user) was of this team,
// on this harness, and started. Agent ids are unique within a team only:
// another team's agent of the same id never picks it up.
func (m *Manager) continues(ctx context.Context, team home.Team, projectID, agent, harnessName string) (bool, error) {
	last, err := m.Instances.Get(ctx, agent+"@"+projectID)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if last.Fresh || last.Harness != harnessName {
		return false, nil
	}
	dep, err := m.Deployments.Get(ctx, last.DeploymentID)
	if err != nil {
		return false, err
	}
	return dep.TeamID == team.ID, nil
}

// replace stops every other team's active deployment on project.
func (m *Manager) replace(ctx context.Context, teamID, projectID string) error {
	deps, err := m.Deployments.List(ctx)
	if err != nil {
		return err
	}
	for _, d := range deps {
		if d.ProjectID == projectID && d.TeamID != teamID && d.Status == store.DeploymentActive {
			if err := m.stop(ctx, d.ID, ""); err != nil {
				return err
			}
		}
	}
	return nil
}

// Wake starts an asleep instance (the CEO's Start, or work arriving for it),
// or, on the CEO's Start again, a stopped one of an active deployment: both
// pick up their conversation. An instance that is up or on its way is left as
// it is.
func (m *Manager) Wake(ctx context.Context, id string) error {
	inst, err := m.Instances.Get(ctx, id)
	if err != nil {
		return err
	}
	if inst.Status != Asleep && inst.Status != Stopped {
		return nil
	}
	if dep, err := m.Deployments.Get(ctx, inst.DeploymentID); err != nil || dep.Status != store.DeploymentActive {
		return nil // a stopped deployment's instances start only with a redeploy
	}
	if err := m.blocked(); err != nil {
		return err
	}
	if err := m.resetRestarts(ctx, id); err != nil {
		return err
	}
	m.enqueue(id)
	m.startQueued()
	return nil
}

// Restart stops a running instance and starts it again at once (the CEO's
// Restart, a Reload), on its profile as it is now, continuing its
// conversation unless the harness changed. One that isn't up is left as it
// is: it starts on that profile anyway.
func (m *Manager) Restart(ctx context.Context, id string) error {
	inst, err := m.Instances.Get(ctx, id)
	if err != nil {
		return err
	}
	switch inst.Status {
	case Starting, Running, Idle, Awaiting:
	default:
		return nil
	}
	if err := m.blocked(); err != nil {
		return err
	}
	if _, err := m.halt(id); err != nil {
		return err
	}
	if err := m.resetRestarts(ctx, id); err != nil {
		return err
	}
	m.enqueue(id)
	m.startQueued()
	return nil
}

// Sleep stops an instance that is at work (AtWork) in one of the statuses
// from, and puts it to sleep: a delivery or the CEO's Start wakes it, on its
// profile as it is then. The status is checked again here, under the store's
// lock, then the run is stopped (halt): two steps, as a stop takes seconds
// and mustn't hold that lock. For the room, which sleeps from idle, its
// sealed terminal closes the gap: no input starts a turn in between. For a
// profile change, any status at work is meant to stop, so a change in
// between needs nothing. It returns the status it put to
// sleep from, "" when it did nothing. When its process can't be stopped, it
// keeps its status and returns the error: a run that may still be up is
// never marked asleep. It never waits for agents to be able to start
// (blocked): a stop needs none of that.
func (m *Manager) Sleep(ctx context.Context, id string, from ...string) (string, error) {
	var was string
	err := m.change(ctx, id, func(inst *store.Instance) bool {
		if slices.Contains(from, inst.Status) && AtWork(inst.Status) {
			was = inst.Status
		}
		return false // a check: the stop comes after, outside the store's lock
	})
	if err != nil || was == "" {
		return "", err
	}
	if r, err := m.halt(id); err != nil {
		// Its process may still run: it stays as it is, and its end is
		// followed as if nobody had asked.
		m.mu.Lock()
		if m.runs[id] == r {
			r.ending = notEnding
		}
		m.mu.Unlock()
		return "", err
	}
	err = m.change(ctx, id, func(inst *store.Instance) bool {
		m.mu.Lock()
		_, running := m.runs[id]
		queued := slices.Contains(m.queue, id)
		m.mu.Unlock()
		if running || queued || !AtWork(inst.Status) {
			return false // started again (a Restart) or stopped meanwhile
		}
		inst.Status, inst.Restarts = Asleep, 0
		return true
	})
	if err != nil {
		return "", err
	}
	m.startQueued() // its slot goes to whoever waits
	return was, nil
}

// halt ends the instance's run, if any, at someone's request, and takes it
// out of the queue: whoever asked sets the status that follows, and crash
// recovery leaves it alone. Its slot is free at once, also mid-start, so a
// start right after begins a new run; the old run's late end then changes
// nothing. When its process can't be stopped, halt returns the run and the
// error, its slot still held.
func (m *Manager) halt(id string) (*run, error) {
	m.mu.Lock()
	m.queue = slices.DeleteFunc(m.queue, func(q string) bool { return q == id })
	m.mu.Unlock()
	r := m.end(id)
	if r == nil {
		return nil, nil
	}
	if r.proc != nil {
		if err := r.proc.Stop(stopGrace); err != nil {
			return r, err
		}
	}
	m.release(id, r)
	return r, nil
}

// blocked is why agents can't start now, wrapping ErrNotReady, or nil.
func (m *Manager) blocked() error {
	m.mu.Lock()
	closing := m.closing
	m.mu.Unlock()
	if closing {
		return fmt.Errorf("%w: foreman is stopping", ErrNotReady)
	}
	if m.Blocked == nil {
		return nil
	}
	if err := m.Blocked(); err != nil {
		return fmt.Errorf("%w: %v", ErrNotReady, err)
	}
	return nil
}

// Stop stops a deployment's instances and marks it stopped (the CEO's Stop).
// Their worktrees stay on disk.
func (m *Manager) Stop(ctx context.Context, deploymentID string) error {
	return m.stop(ctx, deploymentID, "")
}

// stop is Stop, with why when Foreman stops it on its own.
func (m *Manager) stop(ctx context.Context, deploymentID, reason string) error {
	dep, err := m.Deployments.Get(ctx, deploymentID)
	if err != nil {
		return err
	}
	insts, err := m.Instances.List(ctx, deploymentID)
	if err != nil {
		return err
	}
	for _, inst := range insts {
		if r, err := m.halt(inst.ID); err != nil {
			slog.Warn("stopping an instance", "instance", inst.ID, "err", err)
			m.release(inst.ID, r) // stopped all the same: its slot is free
		}
		m.setStatus(ctx, inst.ID, Stopped)
	}
	if err := m.Deployments.Stop(ctx, deploymentID, reason); err != nil {
		return err
	}
	if dep.Status == store.DeploymentActive {
		dep.StopReason = reason
	}
	dep.Status = store.DeploymentStopped
	m.publish("deployment.stopped", dep)
	// A rescan follows what waited for the team to stop: a repo renamed on
	// another machine (home.Home.follow).
	if _, err := m.Config.Checked(dep.ProjectID); err != nil {
		slog.Warn("checking a stopped deployment's project", "project", dep.ProjectID, "err", err)
	}
	m.startQueued() // its slots go to whoever waits
	return nil
}

// Shutdown stops every instance's process as Foreman exits, all at once, each
// with the usual grace. Each goes to sleep, not to stopped: work or the CEO's
// Start wakes it on a later run, continuing its conversation. One whose stop
// fails (Podman not answering) keeps its status, so the next start re-attaches
// it as after a crash. Nothing starts after it
// (wiki/product/architecture/agent-runtime.md#recovery).
func (m *Manager) Shutdown(ctx context.Context) {
	m.mu.Lock()
	m.closing = true
	ids := m.queue
	m.queue = nil
	running := map[string]*run{}
	for id, r := range m.runs {
		// A start under way sees it and stops what it launched.
		r.ending = endAsked
		ids = append(ids, id)
		if r.proc != nil {
			running[id] = r
		}
	}
	m.mu.Unlock()
	var stops sync.WaitGroup
	var failedMu sync.Mutex
	failed := map[string]bool{}
	for id, r := range running {
		stops.Go(func() {
			if err := r.proc.Stop(stopGrace); err != nil {
				slog.Warn("stopping an instance; the next start re-attaches it", "instance", id, "err", err)
				failedMu.Lock()
				failed[id] = true
				failedMu.Unlock()
				return
			}
			// Its terminal has read the end (and closed its log), and the slot
			// is free, before Shutdown returns: its watcher would do both later.
			<-r.term.Done()
			m.release(id, r)
		})
	}
	stops.Wait()
	m.Wait()
	for _, id := range ids {
		if !failed[id] {
			m.setStatus(ctx, id, Asleep)
		}
	}
}
