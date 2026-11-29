package workflow

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/brickpop/foreman/internal/git"
	"github.com/brickpop/foreman/internal/home"
	"github.com/brickpop/foreman/internal/instances"
	"github.com/brickpop/foreman/internal/store"
)

// The CEO's Fetch, Pull and Push on a repo's page (wiki/product/features/repos.md#syncing-with-origin):
// with their own git, on their own branches only; agents' branches move only
// through their tools. A pull is a fast-forward or nothing, and waits until
// the project's team is idle, since it moves the branch agents start from.

var (
	// ErrBusy means an agent of the project is at work: a pull waits for it.
	ErrBusy = errors.New("workflow: the team is at work")
	// ErrNotSynced means git couldn't reach origin, or refused: its reason,
	// without any secret its URL holds.
	ErrNotSynced = errors.New("workflow: not synced")
)

// Synced is what a fetch, a pull or a push did, for the toast.
type Synced struct {
	Pulled int `json:"pulled"` // commits a pull brought in
}

// FetchRepo fetches every remote of one of the project's repos (its HQ is
// "hq"), as the lead's fetch() does: only the remote-tracking branches move.
func (w *Workflow) FetchRepo(ctx context.Context, project, repo string) (Synced, error) {
	_, dir, err := w.syncedRepo(project, repo, "")
	if err != nil {
		return Synced{}, err
	}
	_, err = w.Git.FetchRemotes(ctx, dir)
	return Synced{}, w.notSynced(ctx, dir, err)
}

// PullBranch brings origin's branch into the CEO's, a fast-forward only,
// once no agent of the project is at work. When that moves the default
// branch, the idle desks follow it and the lead is told.
func (w *Workflow) PullBranch(ctx context.Context, project, repo, branch string) (Synced, error) {
	p, dir, err := w.syncedRepo(project, repo, branch)
	if err != nil {
		return Synced{}, err
	}
	deployment, err := w.idle(ctx, project)
	if err != nil {
		return Synced{}, err
	}
	pulled, err := w.Git.FastForward(ctx, dir, branch)
	if err != nil {
		return Synced{}, w.notSynced(ctx, dir, err)
	}
	if pulled > 0 && branch == p.Default(repo) {
		if repo != "hq" {
			w.freshenDesks(ctx, project, dir, branch)
		}
		w.tellLead(ctx, deployment, fmt.Sprintf("From Foreman: the CEO pulled %s from origin in %s: %s. Merge it into your branch with merge(%q) when you need it.", branch, repo, plural(pulled, "new commit"), branch))
	}
	return Synced{Pulled: pulled}, nil
}

// PushBranch pushes the CEO's branch to origin, never forcing.
func (w *Workflow) PushBranch(ctx context.Context, project, repo, branch string) (Synced, error) {
	_, dir, err := w.syncedRepo(project, repo, branch)
	if err != nil {
		return Synced{}, err
	}
	return Synced{}, w.notSynced(ctx, dir, w.Git.Push(ctx, dir, branch))
}

// syncedRepo is the project and the folder of a repo agents can use, or its
// HQ; branch, when given, must be the CEO's.
func (w *Workflow) syncedRepo(project, repo, branch string) (home.Project, string, error) {
	p, err := w.Config.Project(project)
	if err != nil {
		return home.Project{}, "", err
	}
	dir, ok := p.RepoDir(repo)
	if !ok {
		return home.Project{}, "", home.ErrNotFound
	}
	if git.AgentBranch(branch) {
		return home.Project{}, "", fmt.Errorf("%w: %s is an agent's branch: only your branches are pulled and pushed", ErrInvalid, branch)
	}
	return p, dir, nil
}

// idle refuses while an agent of the project is at work (busy, or on its way
// up), and returns the project's active deployment, "" for none.
func (w *Workflow) idle(ctx context.Context, project string) (string, error) {
	insts, err := w.Teams.List(ctx)
	if err != nil {
		return "", err
	}
	deployment := ""
	var busy []string
	for _, inst := range insts {
		if !strings.HasSuffix(inst.ID, "@"+project) {
			continue
		}
		deployment = inst.DeploymentID
		if inst.Status != instances.Idle && instances.AtWork(inst.Status) {
			busy = append(busy, inst.AgentID+" is "+inst.Status)
		}
	}
	if len(busy) > 0 {
		return "", fmt.Errorf("%w: %s. Pull once the team is idle", ErrBusy, strings.Join(busy, ", "))
	}
	return deployment, nil
}

// tellLead sends the lead of a running deployment a notice; nothing without one.
func (w *Workflow) tellLead(ctx context.Context, deployment, text string) {
	if deployment == "" {
		return
	}
	lead, err := w.Teams.Lead(ctx, deployment)
	if err == nil {
		_, err = w.Messages.Send(ctx, store.TeamMessage{DeploymentID: deployment, FromInstance: "foreman", ToInstance: lead, Kind: "notice", Body: text})
	}
	if err != nil {
		slog.Warn("telling the lead", "deployment", deployment, "err", err)
	}
}

// notSynced is git's refusal as the CEO reads it: ErrNotSynced, with no
// secret from the remote's URL; nil stays nil.
func (w *Workflow) notSynced(ctx context.Context, dir string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, git.ErrNoRemote) {
		return fmt.Errorf("%w: the repo has no origin", ErrNotSynced)
	}
	text := strings.TrimPrefix(err.Error(), "git: ")
	return fmt.Errorf("%w: %s", ErrNotSynced, git.Redact(text, w.Git.Origin(ctx, dir)))
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
