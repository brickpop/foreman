package instances

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/brickpop/foreman/internal/home"
	"github.com/brickpop/foreman/internal/store"
)

// A change to an agent's profile, or to its project's, puts the agents it
// switches to sleep: their next use starts them on the new profile
// (wiki/product/architecture/session-runner.md#which-profile-an-agent-runs-on).
// The change is saved first, so a start after it reads the new profile, and
// a run that read the old one is ended here.

// ErrNotStopped means a profile change was saved, but an agent it switched
// couldn't be stopped: it runs on its old profile until it stops.
var ErrNotStopped = errors.New("instances: an agent couldn't be stopped")

// Switched puts the agents of a deployment that a profile change switched
// to sleep (only that deployment's instances), from any status at work, and tells the lead about those whose
// turn it cut (running, or awaiting the user). An agent that can't be
// stopped keeps running, and is named in the ErrNotStopped returned; the
// others are put to sleep all the same.
func (m *Manager) Switched(ctx context.Context, deployment string, agents []string) error {
	dep, err := m.Deployments.Get(ctx, deployment)
	if err != nil {
		return err
	}
	team, err := m.Config.Team(dep.TeamID)
	if err != nil {
		return err
	}
	project, err := m.Config.Project(dep.ProjectID)
	if err != nil {
		return err
	}
	var cut, failed []string
	for _, agent := range agents {
		// The id is shared across deployments: one deployed since is left
		// alone, as its agents read their profile afresh. Any other error
		// is a stop that failed, never a silent skip.
		inst, err := m.Instances.Get(ctx, agent+"@"+dep.ProjectID)
		if errors.Is(err, store.ErrNotFound) || (err == nil && inst.DeploymentID != dep.ID) {
			continue
		}
		if err != nil {
			slog.Warn("reading a switched agent", "instance", agent+"@"+dep.ProjectID, "err", err)
			failed = append(failed, fmt.Sprintf("%s couldn't be stopped (%v): it runs on its old profile until it stops.", nameOf(team, agent), err))
			continue
		}
		was, err := m.Sleep(ctx, agent+"@"+dep.ProjectID, Queued, Starting, Running, Idle, Awaiting)
		if err != nil {
			slog.Warn("stopping a switched agent", "instance", agent+"@"+dep.ProjectID, "err", err)
			failed = append(failed, fmt.Sprintf("%s couldn't be stopped (%v): it runs on its old profile until it stops.", nameOf(team, agent), err))
			continue
		}
		if was == Running || was == Awaiting {
			cut = append(cut, agent)
		}
	}
	m.tellLead(ctx, dep.ID, team, project, cut)
	if len(failed) > 0 {
		return fmt.Errorf("%w: %s", ErrNotStopped, strings.Join(failed, " "))
	}
	return nil
}

// tellLead tells the deployment's lead which agents a switch cut mid-turn,
// in one notice, the lead among them too: the notice is what wakes it on its
// new profile, and it knows then which tasks stopped. When the lead is the
// only one, the CEO just confirmed that cut: nothing is sent. All of them
// switched to one profile: an agent's own, or the project's for those on it.
func (m *Manager) tellLead(ctx context.Context, deployment string, team home.Team, project home.Project, cut []string) {
	if m.Notify == nil || len(cut) == 0 || (len(cut) == 1 && cut[0] == team.Config.Lead) {
		return
	}
	names := make([]string, len(cut))
	for i, agent := range cut {
		names[i] = nameOf(team, agent)
	}
	to := project.ProfileOf(team.ID, cut[0])
	text := fmt.Sprintf("From Foreman: %s was switched to %s mid-turn: its current task stopped.", names[0], to)
	if len(names) > 1 {
		text = fmt.Sprintf("From Foreman: %s were switched to %s mid-turn: their current tasks stopped.", list(names), to)
	}
	if err := m.Notify(ctx, deployment, team.Config.Lead+"@"+project.ID, text); err != nil {
		slog.Warn("telling the lead about a switch", "deployment", deployment, "err", err)
	}
}

// nameOf is an agent's name, else its id.
func nameOf(team home.Team, agent string) string {
	return cmp.Or(team.Config.Agents[agent].Name, agent)
}

// list is names as a sentence reads them: "Revy, Fronty and Tove".
func list(names []string) string {
	if len(names) == 1 {
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}
