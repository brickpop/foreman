package workflow

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strings"

	"github.com/brickpop/foreman/internal/git"
	"github.com/brickpop/foreman/internal/home"
	"github.com/brickpop/foreman/internal/instances"
)

// Cleanup is what a cleanup did on a project (CleanUp, DeleteBranches): what
// went, what stayed with why, and the repos it couldn't work in, so the CEO
// sees what is left to do by hand. Each list is [] on the wire, never null.
type Cleanup struct {
	Removed []Cleaned `json:"removed"`
	Kept    []Cleaned `json:"kept"`
	Failed  []Failed  `json:"failed"`
}

// newCleanup is an empty Cleanup, its lists ready to encode as [].
func newCleanup() Cleanup {
	return Cleanup{Removed: []Cleaned{}, Kept: []Cleaned{}, Failed: []Failed{}}
}

// Failed is a repo a cleanup couldn't read, so it tried nothing more there:
// what it had removed there before stays in Removed.
type Failed struct {
	Repo string `json:"repo"`
	Why  string `json:"why"` // a short sentence for the user
}

// Short sentences for the user, in Kept and Failed: never git's output, a
// path or a command (those go to the log).
const (
	whyUnread     = "Foreman couldn't read this repo"
	whyNotDeleted = "git couldn't delete it"
	whyNotRemoved = "git couldn't remove its worktree"
	whyNotFreed   = "git couldn't free it"
)

// logged logs a cleanup's error in full, with what it was about, and gives
// the short sentence the user sees instead.
func logged(why string, err error, project, repo, branch string) string {
	slog.Warn("cleanup", "project", project, "repo", repo, "branch", branch, "err", err)
	return why
}

// Cleaned is one worktree or branch of an agent, in one code repo.
type Cleaned struct {
	Agent  string `json:"agent"`
	Repo   string `json:"repo"`
	What   string `json:"what"`   // "worktree", "branch", or "detached": a worktree left idle at its commit (the branch cleanup's free)
	Branch string `json:"branch"` // the branch, or the worktree's
	Why    string `json:"why,omitempty"`
	// Of a worktree removed with changes not committed (CleanUp's
	// uncommitted): those files, and the ref they are kept under a while.
	Files  []string `json:"files,omitempty"`
	Backup string   `json:"backup,omitempty"`
}

// CleanUp removes, on a project, what the agents of earlier teams left
// (wiki/product/features/project-team.md#earlier-teams): only what is
// safe. A worktree goes when it holds nothing not committed (git refuses
// otherwise), or with uncommitted, its changes first kept under
// refs/foreman/cleaned/ for a while (the CEO, 2026-11-05: their choice, off
// by default); never while a merge is under way. A wt/<project>/<agent>/* branch goes
// when all of it has landed (landed) and nothing has it checked out,
// its head kept under refs/foreman/cleaned/ for a while. An agent at work on
// this project (instances.AtWork: up or on its way up) is left alone, checked
// again before each worktree goes; an asleep or stopped one is not, nor one
// at work on another project, as its branches there carry that project.
// Everything else is kept, and listed with why.
func (w *Workflow) CleanUp(ctx context.Context, projectID string, uncommitted bool) (Cleanup, error) {
	p, err := w.Config.Project(projectID)
	if err != nil {
		return Cleanup{}, err
	}
	running := map[string]bool{}
	if w.Teams != nil {
		list, err := w.Teams.List(ctx)
		if err != nil {
			return Cleanup{}, err
		}
		for _, i := range list {
			if strings.HasSuffix(i.DeploymentID, "@"+p.ID) && instances.AtWork(i.Status) {
				running[i.AgentID] = true
			}
		}
	}
	out := newCleanup()
	for _, r := range p.Repos {
		w.cleanUpIn(ctx, p, r, running, uncommitted, &out)
	}
	// In a steady order: the worktrees come from a map.
	for _, list := range [][]Cleaned{out.Removed, out.Kept} {
		slices.SortFunc(list, func(a, b Cleaned) int {
			return strings.Compare(a.Agent+" "+a.Repo+" "+a.What+" "+a.Branch, b.Agent+" "+b.Repo+" "+b.What+" "+b.Branch)
		})
	}
	return out, nil
}

// cleanUpIn is CleanUp in one code repo. A repo it can't read goes in
// out.Failed, and the run moves on: what it removed there before stays.
func (w *Workflow) cleanUpIn(ctx context.Context, p home.Project, r home.Repo, running map[string]bool, uncommitted bool, out *Cleanup) {
	// Backups pruned only where something was removed, as deleteIn does.
	removed := len(out.Removed)
	defer func() {
		if len(out.Removed) > removed {
			w.pruneBackups(ctx, r.Path)
		}
	}()
	keep := func(c Cleaned, why string) { c.Why = why; out.Kept = append(out.Kept, c) }
	failed := func(err error) {
		out.Failed = append(out.Failed, Failed{Repo: r.ID, Why: logged(whyUnread, err, p.ID, r.ID, "")})
	}
	trees, err := w.Git.Worktrees(ctx, r.Path)
	if err != nil {
		failed(err)
		return
	}
	// Those on a branch, by branch, and the idle ones, on none ("").
	type tree struct{ branch, dir string }
	var all []tree
	for branch, dir := range trees {
		all = append(all, tree{branch, dir})
	}
	idle, err := w.Git.Detached(ctx, r.Path)
	if err != nil {
		failed(err)
		return
	}
	for _, dir := range idle {
		all = append(all, tree{"", dir})
	}
	agents := map[string]bool{}
	for _, t := range all {
		branch, dir := t.branch, t.dir
		agent := home.WorktreeAgent(dir, func(agent string) string { return w.Config.Sandbox(p.ID, agent) })
		if agent == "" || running[agent] {
			continue
		}
		agents[agent] = true
		c := Cleaned{Agent: agent, Repo: r.ID, What: "worktree", Branch: branch}
		if merging, err := w.Git.Merging(ctx, dir); err != nil {
			keep(c, logged(whyNotRemoved, err, p.ID, r.ID, branch))
			continue
		} else if merging {
			keep(c, "a merge is under way in it")
			continue
		}
		// Under the repo's lock, as a start opens worktrees: woken
		// meanwhile, its worktrees are in use again.
		still := func() error {
			if _, at, err := w.atWork(ctx, p.ID, agent); err != nil || at {
				return cmp.Or(err, errStarted)
			}
			return nil
		}
		err := w.Git.RemoveWorktree(ctx, r.Path, dir, "", still)
		if errors.Is(err, git.ErrUncommitted) && uncommitted {
			c.Files, c.Backup, err = w.removeUncommitted(ctx, r.Path, dir, agent+"/"+r.ID, still)
		}
		if errors.Is(err, errStarted) {
			keep(c, agent+" started meanwhile")
			continue
		}
		switch {
		case errors.Is(err, git.ErrUncommitted):
			keep(c, "it holds changes not committed")
		case err != nil:
			keep(c, logged(whyNotRemoved, err, p.ID, r.ID, branch))
		default:
			out.Removed = append(out.Removed, c)
			delete(trees, branch)
		}
	}
	for _, agent := range slices.Sorted(maps.Keys(agents)) {
		branches, err := w.Git.Branches(ctx, r.Path, git.BranchPrefix(p.ID, agent, "", false))
		if err != nil {
			failed(err)
			return
		}
		for _, b := range branches {
			c := Cleaned{Agent: agent, Repo: r.ID, What: "branch", Branch: b}
			if _, checkedOut := trees[b]; checkedOut {
				keep(c, "it is checked out")
				continue
			}
			if !w.landed(ctx, p, r.ID, r.Path, b) {
				keep(c, "not all of it is merged")
				continue
			}
			if err := w.Git.DeleteBranch(ctx, r.Path, b, git.BackupRef("cleaned", w.Now(), b)); errors.Is(err, git.ErrCheckedOut) {
				keep(c, "it is checked out")
				continue
			} else if err != nil {
				keep(c, logged(whyNotDeleted, err, p.ID, r.ID, b))
				continue
			}
			out.Removed = append(out.Removed, c)
		}
	}
}

// removeUncommitted removes a worktree that holds changes not committed:
// first listed, then kept under a backup ref, so nothing is lost for a
// while, as one step under the repo's lock (still checked first). A change
// git can't keep (in a submodule, say) keeps the worktree: ErrUncommitted.
func (w *Workflow) removeUncommitted(ctx context.Context, repo, dir, path string, still func() error) ([]string, string, error) {
	files, err := w.Git.Uncommitted(ctx, dir)
	if err != nil {
		return nil, "", err
	}
	backup := git.BackupRef("cleaned", w.Now(), path)
	return files, backup, w.Git.RemoveWorktree(ctx, repo, dir, backup, still)
}
