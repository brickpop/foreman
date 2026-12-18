package instances

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/brickpop/foreman/internal/harness"
	"github.com/brickpop/foreman/internal/home"
	"github.com/brickpop/foreman/internal/profiles"
)

// Which profile each agent runs on (wiki/product/architecture/session-runner.md#which-profile-an-agent-runs-on):
// its project's override for it, set on the project's Team page, else the
// project's profile. One that can't run here is never replaced: the agent's
// start fails, saying why.

// Profiles are the CEO's profiles on this machine (profiles.Store).
type Profiles interface {
	// Get is a profile by name; profiles.ErrNotFound for none, or a name
	// that isn't one.
	Get(name string) (profiles.Profile, error)
	// Dir is a profile's folder: its harness's login.
	Dir(name string) string
}

// Why a profile can't run here.
const (
	whyMissing      = "missing"       // no profile of that name on this machine
	whyUnsupported  = "unsupported"   // its harness has no adapter
	whyNotConnected = "not-connected" // its harness finds no login in it
)

// runsOn is what one agent runs on: a profile, its harness and adapter, and
// the profile's folder (the harness's login). Wanted is the profile it is
// set to run on (wanted); why says why that one can't run here, "" when it
// can. When it can't, profile is "".
type runsOn struct {
	profile string
	harness string
	adapter harness.Adapter
	login   string

	wanted string
	why    string
}

// ready says whether the agent has a profile it can run on.
func (on runsOn) ready() bool { return on.profile != "" }

// runnable is profile as it would run here, or why it can't.
func (m *Manager) runnable(profile string) (runsOn, string) {
	// Get, never Dir alone: Dir maps a name that isn't one to the default's
	// folder.
	p, err := m.Profiles.Get(profile)
	if err != nil {
		if !errors.Is(err, profiles.ErrNotFound) {
			slog.Warn("reading a profile", "profile", profile, "err", err)
		}
		return runsOn{}, whyMissing
	}
	on := runsOn{profile: p.Name, harness: p.Harness, adapter: m.Adapters[p.Harness], login: m.Profiles.Dir(p.Name)}
	switch {
	case on.adapter == nil:
		return on, whyUnsupported
	case !on.adapter.Connected(on.login):
		return on, whyNotConnected
	}
	return on, ""
}

// runnableOnce is runnable, each profile read once: for a list of many
// instances (derive), one read and one warning per profile, not per agent.
func (m *Manager) runnableOnce() func(string) (runsOn, string) {
	type result struct {
		on  runsOn
		why string
	}
	seen := map[string]result{}
	return func(profile string) (runsOn, string) {
		r, ok := seen[profile]
		if !ok {
			r.on, r.why = m.runnable(profile)
			seen[profile] = r
		}
		return r.on, r.why
	}
}

// runsOn is what agent of team would start on now, on project.
func (m *Manager) runsOn(team home.Team, project home.Project, agent string) runsOn {
	return m.runsOnBy(m.runnable, team, project, agent)
}

// runsOnBy is runsOn, with runnable telling what each profile is.
func (m *Manager) runsOnBy(runnable func(string) (runsOn, string), team home.Team, project home.Project, agent string) runsOn {
	wanted := project.ProfileOf(team.ID, agent)
	on, why := runnable(wanted)
	on.wanted, on.why = wanted, why
	if why != "" {
		on.profile, on.adapter, on.login = "", nil, ""
	}
	return on
}

// Runnable says why profile can't run here (ErrCantRun), or nil: what a
// switch to it is checked against before anything is saved.
func (m *Manager) Runnable(profile string) error {
	if _, why := m.runnable(profile); why != "" {
		return fmt.Errorf("%w: %s", ErrCantRun, cantRun(profile, why))
	}
	return nil
}

// Preview is what deploying team on project would run each agent on, in
// the roster's order: what the deploy dialog shows.
// profile, when set, stands for the project's profile, as the dialog may
// pick another before Deploy saves it; a name that isn't one is ErrInvalid.
func (m *Manager) Preview(ctx context.Context, teamID, projectID, profile string) ([]PreviewAgent, error) {
	team, err := m.Config.Team(teamID)
	if err != nil {
		return nil, fmt.Errorf("%w: team %s: %v", ErrInvalid, teamID, err)
	}
	project, err := m.Config.Project(projectID)
	if err != nil {
		return nil, fmt.Errorf("%w: project %s: %v", ErrInvalid, projectID, err)
	}
	if profile != "" {
		if !profiles.Valid(profile) {
			return nil, fmt.Errorf("%w: %q isn't a profile name", ErrInvalid, profile)
		}
		project.Profile = profile
	}
	list := []PreviewAgent{}
	for _, agent := range team.Config.Roster() {
		on := m.runsOn(team, project, agent)
		row := PreviewAgent{Agent: agent, Wanted: on.wanted, Harness: on.harness, Why: on.why}
		if on.ready() {
			if row.Continues, err = m.continues(ctx, team, projectID, agent, on.harness); err != nil {
				return nil, err
			}
		}
		list = append(list, row)
	}
	return list, nil
}
