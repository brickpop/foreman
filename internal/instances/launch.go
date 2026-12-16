package instances

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/brickpop/foreman/internal/harness"
	"github.com/brickpop/foreman/internal/home"
	"github.com/brickpop/foreman/internal/prompt"
	"github.com/brickpop/foreman/internal/runner"
	"github.com/brickpop/foreman/internal/store"
)

// runsOn is what a project's agents run on: its profile's harness, its
// adapter, and the profile's folder (the harness's login).
type runsOn struct {
	profile string
	harness string
	adapter harness.Adapter
	login   string
}

// deployable checks what deploying needs: a valid team and project, and the
// project's profile, with an adapter for its harness and its credentials. The
// project comes back as its agents see it (home.Project.Usable).
func (m *Manager) deployable(ctx context.Context, teamID, projectID string) (home.Team, home.Project, runsOn, error) {
	var on runsOn
	team, err := m.Config.Team(teamID)
	if err != nil {
		return team, home.Project{}, on, fmt.Errorf("%w: team %s: %v", ErrInvalid, teamID, err)
	}
	project, err := m.Config.Checked(projectID)
	if err != nil {
		return team, project, on, fmt.Errorf("%w: project %s: %v", ErrInvalid, projectID, err)
	}
	if len(team.Problems) > 0 {
		return team, project, on, fmt.Errorf("%w: team %s has problems: %v", ErrInvalid, teamID, team.Problems)
	}
	if len(project.Problems) > 0 {
		return team, project, on, fmt.Errorf("%w: project %s has problems: %v", ErrInvalid, projectID, project.Problems)
	}
	// A repo agents can't use is left out (Usable), unless none is left: the
	// project would count as gone (ProjectsChanged), its team stopped.
	if usable := project.Usable(); len(usable.Repos) == 0 && len(project.Repos) > 0 {
		return team, project, on, fmt.Errorf("%w: none of project %s's code repos can be used here: %s", ErrInvalid, projectID, leftOut(project))
	}
	project = project.Usable()
	p, login, err := m.Profile(projectID)
	if err != nil {
		return team, project, on, fmt.Errorf("%w: project %s's profile: %v (Settings → Agents → Profiles, and its Project settings)", ErrInvalid, projectID, err)
	}
	on = runsOn{profile: p.Name, harness: p.Harness, adapter: m.Adapters[p.Harness], login: login}
	if on.adapter == nil {
		return team, project, on, fmt.Errorf("%w: profile %s's harness %q isn't supported yet", ErrInvalid, p.Name, p.Harness)
	}
	// Refused here, not when the agent starts, where it would only reach the log.
	if !on.adapter.Connected(login) {
		return team, project, on, fmt.Errorf("%w: profile %s isn't connected yet: Connect it under Settings → Agents → Profiles", ErrInvalid, p.Name)
	}
	return team, project, on, nil
}

// leftOut says which of the project's code repos agents can't use, and why.
func leftOut(p home.Project) string {
	var out []string
	for _, r := range p.Repos {
		if !r.Ready() {
			out = append(out, r.ID+" ("+r.Problem+")")
		}
	}
	return strings.Join(out, ", ")
}

// launch does the work of a start: image, worktrees, prompt, harness files,
// process.
func (m *Manager) launch(ctx context.Context, id string) (runner.Process, error) {
	inst, err := m.Instances.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	dep, err := m.Deployments.Get(ctx, inst.DeploymentID)
	if err != nil {
		return nil, err
	}
	team, project, on, err := m.deployable(ctx, dep.TeamID, dep.ProjectID)
	if err != nil {
		return nil, err
	}
	adapter := on.adapter
	// The project's profile as it is now: a change reaches the agent here.
	// Another harness can't continue this one's conversation: the run starts
	// fresh.
	switched := inst.Harness != on.harness
	if switched || inst.Profile != on.profile {
		inst.Harness, inst.Profile = on.harness, on.profile
		err := m.change(ctx, id, func(i *store.Instance) bool {
			i.Harness, i.Profile = on.harness, on.profile
			return true
		})
		if err != nil {
			return nil, err
		}
	}
	// Where Foreman's folder is now: the only sandbox its git guards.
	sandbox := project.Sandbox(inst.AgentID)
	lead := inst.AgentID == team.Config.Lead

	if err := os.MkdirAll(sandbox, 0o755); err != nil {
		return nil, err
	}
	opens := slices.Contains(m.tools(lead, len(project.Repos) > 0), "open")
	var mounts []runner.Mount
	mounts = append(mounts, runner.Mount{Source: sandbox, Target: sandbox})
	// Each code repo's worktree folder is a mount of its own, made if the
	// agent hasn't opened the repo yet (open fills it later): the agent can
	// then neither rename it nor put a symlink in its place, which would
	// send Foreman's git, on the host, to write wherever the symlink points
	// (EBUSY on a mount point).
	realSandbox, err := filepath.EvalSymlinks(sandbox)
	if err != nil {
		return nil, err
	}
	mounted := []string{} // kept on the instance: open refuses any other repo (not on Direct)
	// Inside the sandbox, only through it (os.Root): the agent writes it.
	box, err := os.OpenRoot(sandbox)
	if err != nil {
		return nil, err
	}
	defer box.Close()
	for _, repo := range project.Repos {
		worktree := filepath.Join(sandbox, repo.ID)
		// A symlink or a file the agent left in its place (the agent is
		// stopped now) goes, never followed: mounted, a symlink would put
		// any folder of the CEO's in the container, writable.
		if info, err := box.Lstat(repo.ID); err == nil && !info.IsDir() {
			if err := box.Remove(repo.ID); err != nil {
				return nil, err
			}
		}
		if err := box.MkdirAll(repo.ID, 0o755); err != nil {
			return nil, err
		}
		if real, err := filepath.EvalSymlinks(worktree); err != nil || real != filepath.Join(realSandbox, repo.ID) {
			// Left out of mounted_repos too: open will refuse it as added after
			// the start, and this line says why.
			slog.Warn("not mounting a repo folder that leads out of its sandbox; open will refuse the repo until a restart mounts it", "instance", inst.ID, "repo", repo.ID, "folder", worktree)
			continue
		}
		mounts = append(mounts, runner.Mount{Source: worktree, Target: worktree})
		mounted = append(mounted, repo.ID)
	}
	var gitDirs []string // the folders whose .git is mounted on its own, which git must trust
	for _, repo := range project.Repos {
		repoDir, worktree := repo.Path, filepath.Join(sandbox, repo.ID)
		// Only the repos it opened have a worktree: one is made when the agent
		// needs it (wiki/product/architecture/sandboxes-and-git.md#opening-a-repo).
		// Those it has are relinked if their repo moved, and caught up when idle.
		// An agent with no team tools can't open one: it gets them all, idle.
		_, err := os.Stat(filepath.Join(worktree, ".git"))
		if err == nil || !opens {
			if err := m.Git.Prepare(ctx, repoDir, worktree, "", repo.Default); err != nil {
				return nil, err
			}
			// An agent starts without a submodule that can't be fetched (offline,
			// a private repo) rather than not at all: its next switch or merge
			// tries again, and says so.
			if err := m.Git.SyncSubmodules(ctx, worktree, project.Config.RecursiveSubmodules); err != nil {
				slog.Warn("checking out the submodules", "instance", inst.ID, "repo", repo.ID, "err", err)
			}
		}
		// Agents read git; only Foreman writes it. At its real path, which the
		// worktree's link names, and through which an agent reads a repo it
		// hasn't opened.
		real, err := filepath.EvalSymlinks(repoDir)
		if err != nil {
			return nil, err
		}
		mounts = append(mounts, runner.Mount{Source: filepath.Join(real, ".git"), Target: filepath.Join(real, ".git"), ReadOnly: true})
		gitDirs = append(gitDirs, real)
	}
	// The project's HQ, live, writable for the lead only; its .git read-only
	// for all. At its real path, as everything else: a path an agent names is
	// one the CEO can open (the CEO, 2026-11-02).
	mounts = append(mounts, runner.Mount{Source: project.Path, Target: project.Path, ReadOnly: !lead})
	if _, err := os.Stat(filepath.Join(project.Path, ".git")); err == nil {
		mounts = append(mounts, runner.Mount{Source: filepath.Join(project.Path, ".git"), Target: filepath.Join(project.Path, ".git"), ReadOnly: true})
	}

	// The project's files, whatever team is on it: the CEO's for the agents,
	// read-only; the agents' own, writable by every one of them.
	if err := project.MakeFiles(); err != nil {
		return nil, err
	}
	inbox, shared := filepath.Join(project.Files, home.FilesInbox), filepath.Join(project.Files, home.FilesShared)
	mounts = append(mounts,
		runner.Mount{Source: inbox, Target: inbox, ReadOnly: true},
		runner.Mount{Source: shared, Target: shared})

	// The harness's own files, private, outside the sandbox.
	dir := project.HarnessDir(inst.AgentID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	mounts = append(mounts, runner.Mount{Source: dir, Target: dir})

	text := m.compose(inst, dep, team, project)
	hash := promptHash(text)
	if m.Direct {
		mounted = nil // no mounts: open takes every repo
	}
	if hash != inst.PromptHash || !slices.Equal(mounted, inst.MountedRepos) || (mounted == nil) != (inst.MountedRepos == nil) {
		err := m.change(ctx, id, func(i *store.Instance) bool {
			i.PromptHash, i.MountedRepos = hash, mounted
			return true
		})
		if err != nil {
			return nil, err
		}
		inst.PromptHash, inst.MountedRepos = hash, mounted // as Started reads it
	}
	session := harness.Session{
		Instance: id, Sandbox: sandbox, Dir: dir, Prompt: text, Login: on.login,
		// Every start picks up the agent's last conversation on the project,
		// a redeploy's first too, unless deploy said fresh (Start fresh, another
		// team or harness last) or the harness changed since.
		Continue: !inst.Fresh && !switched,
	}
	if m.Agent.Host != "" {
		mounts = append(mounts, runner.Mount{Source: m.Agent.Host, Target: m.Agent.Path, ReadOnly: true})
		session.Link = harness.Link{Program: m.Agent.Path, Env: []string{
			"FOREMAN_AGENT_URL=" + m.Agent.URL, "FOREMAN_AGENT_TOKEN=" + m.Agent.Token(id),
		}}
	}
	l, err := adapter.Launch(session)
	if err != nil {
		return nil, err
	}
	if err := harness.WriteFiles(dir, l.Files); err != nil {
		return nil, err
	}
	image, err := m.Images.Ensure(ctx, project.ID)
	if err != nil {
		return nil, err
	}
	// PROJECT_HQ names the HQ where it is mounted, the same on the host: the
	// wiki's root (its AGENTS.md runs `wiki --root "$PROJECT_HQ"`), whatever
	// the machine's folders (the CEO, 2026-11-16). FOREMAN_URL is where the
	// CEO opens Foreman: the lead links wiki entries there. An agent running
	// when Foreman's port changes keeps the old one until it restarts.
	env := append(slices.Clone(l.Env), "PROJECT_HQ="+project.Path, "FOREMAN_URL="+m.URL)
	if !m.Direct {
		env = append(env, gitTrust(gitDirs)...)
	}
	// No process of the instance runs: launch starts it only when it isn't up.
	if l.Before != nil {
		if err := l.Before(); err != nil {
			return nil, err
		}
	}
	proc, err := m.Runner.Start(ctx, runner.Spec{
		Name: m.processName(id), Image: image, Command: l.Command, Dir: sandbox, Env: env,
		Mounts: append(mounts, l.Mounts...),
		Labels: map[string]string{"foreman.instance": id, "foreman.deployment": dep.ID, HomeLabel: m.Home},
	})
	// A session continuing its conversation knows already.
	if err == nil && !session.Continue && m.Started != nil {
		m.Started(ctx, inst, lead)
	}
	return proc, err
}

// gitTrust is the environment that lets git in a container read the repos
// whose .git is mounted on its own. Podman makes the folder that holds each
// one, owned by the container's root, and git refuses a repo in a folder of
// another user ("dubious ownership"). One safe.directory per repo, at its
// exact path, so git trusts nothing else; the CEO's ~/.gitconfig is left as
// it is. A container's mounts and environment are both set at its start, so
// the two always match. A harness's own environment (Launch's Env) must set
// no GIT_CONFIG_* variable: these come after it and would replace it.
func gitTrust(dirs []string) []string {
	if len(dirs) == 0 {
		return nil
	}
	env := []string{fmt.Sprintf("GIT_CONFIG_COUNT=%d", len(dirs))}
	for i, dir := range dirs {
		env = append(env, fmt.Sprintf("GIT_CONFIG_KEY_%d=safe.directory", i), fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", i, dir))
	}
	return env
}

// compose is an instance's session prompt: launch writes it, Prompt shows it.
// It names only the code repos agents can use.
func (m *Manager) compose(inst store.Instance, dep store.Deployment, team home.Team, project home.Project) string {
	project = project.Usable()
	return prompt.Compose(prompt.Input{
		Agent: inst.AgentID, Team: team.Config, Project: project.ID, Sandbox: project.Sandbox(inst.AgentID), HQ: project.Path, Files: project.Files, Config: project.Config, Repos: project.Repos,
		Tools:        m.tools(inst.AgentID == team.Config.Lead, len(project.Repos) > 0),
		Instructions: m.Config.Instructions().Text,
	})
}

// promptHash tells one composed prompt from another, so a run's can be
// compared with what its instance would get now (behind).
func promptHash(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// derive fills what is worked out on each list, never stored: each
// instance's sandbox, where Foreman's folder is now; and Behind, for the
// live instances whose run started on an older prompt than the one composed
// now: a team, project or settings change since, which reaches them at their
// next start, or at once on the CEO's Reload
// (wiki/product/models/team-definition.md#reload). A run with no hash (from
// before it was kept) counts: nothing says it is on the current prompt.
func (m *Manager) derive(dep store.Deployment, insts []store.Instance) {
	project, err := m.Config.Project(dep.ProjectID)
	if err != nil {
		return
	}
	for i := range insts {
		insts[i].SandboxPath = project.Sandbox(insts[i].AgentID)
	}
	team, err := m.Config.Team(dep.TeamID)
	if err != nil {
		return
	}
	for i, inst := range insts {
		switch inst.Status {
		case Running, Idle, Awaiting:
			insts[i].Behind = promptHash(m.compose(inst, dep, team, project)) != inst.PromptHash
		}
	}
}

// tools are the team tools an instance gets: none without foreman-agent; the
// git ones only while its project has a code repo.
func (m *Manager) tools(lead, code bool) []string {
	if m.Agent.Host == "" {
		return nil
	}
	return prompt.Offered(lead, code)
}
