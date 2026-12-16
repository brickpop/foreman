// Package workflow is the Workflow block (wiki/product/architecture/building-blocks.md#7-workflow-workflow).
// Today it holds the team tools that write git and the knowledge base for an
// agent: switch, commit, merge and abort_merge in its own worktrees, handoff
// (a message naming a committed branch, which Foreman records) and contribute
// (a draft for the lead, in the project's shared files).
// Agents can't write git themselves: each repo's .git is read-only for them
// (wiki/product/architecture/sandboxes-and-git.md#agents-and-git).
package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/brickpop/foreman/internal/agentlink"
	"github.com/brickpop/foreman/internal/events"
	"github.com/brickpop/foreman/internal/fsroot"
	"github.com/brickpop/foreman/internal/git"
	"github.com/brickpop/foreman/internal/home"
	"github.com/brickpop/foreman/internal/messaging"
	"github.com/brickpop/foreman/internal/store"
	"github.com/brickpop/foreman/internal/teamtools"
)

// Git is what Workflow needs of the Git block.
type Git interface {
	Clean(ctx context.Context, dir string) (bool, error)
	Branch(ctx context.Context, dir string) (string, error)
	HasBranch(ctx context.Context, dir, branch string) bool
	HasRemoteBranch(ctx context.Context, dir, branch string) bool
	FetchRemotes(ctx context.Context, dir string) ([]git.RemoteChange, error)
	FastForward(ctx context.Context, dir, branch string) (int, error)
	Push(ctx context.Context, dir, branch string) error
	Origin(ctx context.Context, dir string) string
	Switch(ctx context.Context, dir, branch, base string) (bool, error)
	Name(ctx context.Context, dir, branch string) error
	Prepare(ctx context.Context, repo, worktree, branch, base string) error
	CommitAll(ctx context.Context, dir, message string, by git.Author) (string, error)
	Merge(ctx context.Context, dir, branch string, by git.Author) ([]string, error)
	Merging(ctx context.Context, dir string) (bool, error)
	AbortMerge(ctx context.Context, dir string) error
	Branches(ctx context.Context, dir, prefix string) ([]string, error)
	Contains(ctx context.Context, dir, into, branch string) (bool, error)
	Holders(ctx context.Context, dir, branch string) (local, upstream []string, err error)
	KeptHolding(ctx context.Context, dir, prefix, branch string) ([]string, error)
	Survives(ctx context.Context, dir, branch, from, ref string) (bool, error)
	Merged(ctx context.Context, dir, into, branch string) (bool, error)
	Squash(ctx context.Context, dir, target, onto, branch, head, message string) error
	MoveBranch(ctx context.Context, dir, branch, from, to string) error
	DropBranch(ctx context.Context, dir, branch, backup, def string) error
	DeleteBranch(ctx context.Context, dir, branch, backup string) error
	FreeBranch(ctx context.Context, frees []git.Free, branch, backup string, still func() error) error
	Discard(ctx context.Context, worktree, backup string) (bool, error)
	Freshen(ctx context.Context, worktree, def string) (bool, error)
	Detached(ctx context.Context, dir string) ([]string, error)
	PruneBackups(ctx context.Context, dir string, before time.Time) error
	Worktrees(ctx context.Context, dir string) (map[string]string, error)
	RemoveWorktree(ctx context.Context, repo, worktree, backup string, still func() error) error
	Uncommitted(ctx context.Context, worktree string) ([]string, error)
	Diff(ctx context.Context, dir, target, branch string) (string, error)
	Compare(ctx context.Context, dir, from, to string, lines int, paths ...string) (string, error)
	Resolve(ctx context.Context, dir, ref string) (string, error)
	PartedFrom(ctx context.Context, dir, target, head string) (string, error)
	SubmoduleURLs(ctx context.Context, dir, commit string) (map[string]git.SubmoduleURL, error)
	Keep(ctx context.Context, dir, ref, commit string) error
	SyncSubmodules(ctx context.Context, dir string, recursive bool) error
	DirtySubmodules(ctx context.Context, dir string) ([]string, error)
	SetSubmodule(ctx context.Context, dir, path, ref, url, message string, by git.Author) (string, error)
}

// Config is the projects, as loaded.
type Config interface {
	Project(id string) (home.Project, error)
	Projects() []home.Project
	// Sandbox is an agent's sandbox on a project: its worktrees' folder.
	Sandbox(project, agent string) string
}

// Wiki reads a project's wiki entries (the Wiki block).
type Wiki interface {
	// Title is an entry's title: wiki.ErrNotFound when there is no such entry.
	Title(project, path string) (string, error)
}

// Messages sends messages into their topics (Messaging).
type Messages interface {
	// Notify posts a notice from from (foreman, ceo) to an agent: in the topic
	// of the card card names, else in the project's foreman topic.
	Notify(ctx context.Context, deployment, from, to, card, text string) error
	// Answer delivers the CEO's answer to an escalation to the agent who asked.
	Answer(ctx context.Context, deployment, to, requestID, text string) error
	// Handoff posts a hand-off of branch to the agent to, in its card's topic
	// or their DM.
	Handoff(ctx context.Context, c teamtools.Caller, to, card, branch, summary string) (store.Message, error)
	// Contribute posts a contribution for the lead, in topic or a new topic.
	// write makes the draft and gives its path, once the topic is checked.
	Contribute(ctx context.Context, c teamtools.Caller, topic, title string, write func() (string, error)) (messaging.Contributed, error)
}

// Teams are the deployments a dismissed review's team runs in (the instance
// manager): the CEO may stop it with the close; a pull tells their lead.
type Teams interface {
	// Active reports whether the deployment still runs.
	Active(ctx context.Context, deployment string) (bool, error)
	// List returns the instances of every active deployment, each with when its
	// harness last reported (team()).
	List(ctx context.Context) ([]store.Instance, error)
	Stop(ctx context.Context, deployment string) error
	// Lead is the instance of the deployment's lead (agent@project).
	Lead(ctx context.Context, deployment string) (string, error)
}

// Deps are the blocks Workflow is assembled from.
type Deps struct {
	Git      Git
	Config   Config
	Messages Messages
	Teams    Teams
	// Actions keeps each git tool call and what it did (the Team traffic
	// panel); Publish announces it (team.action). Either may be nil.
	Actions store.Actions
	Publish func(events.Event)
	// WorkItems tracks hand-offs on their way to the lead branch (pipeline.changed).
	WorkItems store.WorkItems
	// MergeRequests are the leads' requests to merge into a target; Wiki names them
	// (the title of the entry that explains the work).
	MergeRequests store.MergeRequests
	Wiki          Wiki
	// Requests are what waits for the CEO: a review waiting on them (request.created, request.resolved).
	Requests store.Requests
	// Reviews group a lead branch's merge requests for the CEO; ReviewComments
	// are the CEO's comments on them.
	Reviews        store.Reviews
	ReviewComments store.ReviewComments
	Now            func() time.Time // the contributions' dates; time.Now when nil
}

// Workflow serves its team tools.
type Workflow struct {
	Deps
	answering sync.Mutex // the CEO's answers to requests, one at a time
}

// New returns the Workflow block.
func New(d Deps) *Workflow {
	if d.Now == nil {
		d.Now = time.Now
	}
	return &Workflow{Deps: d}
}

var _ teamtools.Block = (*Workflow)(nil)

// object is a tool's input schema. With nothing required it leaves required
// out: JSON Schema wants an array there, and strict providers (Moonshot)
// refuse the null a nil slice marshals to.
func object(props string, required ...string) json.RawMessage {
	if len(required) == 0 {
		return json.RawMessage(`{"type":"object","properties":{` + props + `}}`)
	}
	req, _ := json.Marshal(required)
	return json.RawMessage(`{"type":"object","properties":{` + props + `},"required":` + string(req) + `}`)
}

var definitions = []agentlink.Tool{
	{Name: "open", Description: "Check one of the project's code repos out in your sandbox, at <sandbox>/<repo>, the first time you need its files: on the branch your other repos are on, or on no branch (at its default branch's head) while you're idle. Until then, read it through its git without opening it (git -C <repo path> show main:<file>). switch, merge and set_submodule open the repos they need on their own.",
		InputSchema: object(`"repo":{"type":"string","description":"The repo's name, e.g. api"}`, "repo")},
	{Name: "switch", Description: "Switch your open repos to one of your branches, and open those not open that have it. A new one is made from from (any branch, remote branch or commit) in every repo that has it, and from the repo's default branch where it hasn't or when from is left out. Commit first: a switch never carries changes along, except from no branch (idle) to a new one with no from, made where you are. With no repo open, open(repo) first.",
		InputSchema: object(`"branch":{"type":"string","description":"One of your branches: wt/<project>/<you>/<topic> for a member, lead/<project>/<team>/<topic> for the lead"},`+
			`"from":{"type":"string","description":"Only for a new branch: where its work starts, e.g. release/2.0, a teammate's branch or a commit; best where it will be merged into, or the review shows what it brings along"}`, "branch")},
	{Name: "commit", Description: "Commit everything you changed in each repo you name, on the branch checked out there, with that repo's message (git is read-only for you); repos you don't name are left as they are. After a merge with conflicts, committing a repo concludes its merge once no conflict markers are left.",
		InputSchema: object(`"commits":{"type":"array","minItems":1,"description":"One commit per repo","items":{"type":"object","properties":{`+
			`"repo":{"type":"string","description":"The repo's folder in your sandbox, e.g. api; hq for the project's HQ (the lead only)"},`+
			`"message":{"type":"string","description":"The commit message"}},"required":["repo","message"]}}`, "commits")},
	{Name: "merge", Description: "Merge any branch (the CEO's, the lead's, a teammate's, or a remote's that fetch() brought, e.g. origin/main) into yours, in every repo that has it, opening those not open. Not while you're on no branch: switch first. Conflict markers stay in the files: resolve them, then commit those repos to finish the merge, or abort_merge() to back out.",
		InputSchema: object(`"branch":{"type":"string","description":"The branch to merge in, e.g. main"}`, "branch")},
	{Name: "discard", Description: "Throw away what you changed and didn't commit, in each repo you name (all of them if none): its files go back to the branch as committed, new files removed (ignored ones stay). Foreman keeps a copy. After a merge, abort_merge() first.",
		InputSchema: object(`"repos":{"type":"array","items":{"type":"string"},"description":"Your repos' folders, e.g. api; all of them when left out"}`)},
	{Name: "abort_merge", Description: "Back out of an unfinished merge, in every repo where one is under way: your branch and files are as they were before it.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{}}`)},
	{Name: "set_submodule", Description: "Put a submodule of one of your repos (e.g. lib/forge-std) on a branch, tag or commit of its own repo, and commit that on your branch; with url, add the submodule first. What was changed in its files is discarded. During a merge it settles a submodule conflict instead, and committing the repo finishes the merge. Foreman fetches over https without credentials: a private repo needs the CEO.",
		InputSchema: object(`"repo":{"type":"string","description":"The repo's folder in your sandbox, e.g. contracts"},`+
			`"path":{"type":"string","description":"The submodule's path in that repo, e.g. lib/forge-std"},`+
			`"ref":{"type":"string","description":"A branch, tag or commit of the submodule's repo, e.g. v1.9.0"},`+
			`"url":{"type":"string","description":"Only to add a new submodule: its https URL"}`, "repo", "path", "ref")},
	{Name: "handoff", Description: "Pass finished, committed work on a branch of yours to a teammate (usually the lead): they get your summary and the branch, and Foreman records the hand-off. Commit first. Your part ends.",
		InputSchema: object(`"teammate":{"type":"string","description":"A teammate's name or id"},`+
			`"branch":{"type":"string","description":"wt/<project>/<you>/<topic>"},`+
			`"summary":{"type":"string","description":"The outcome: what was done, decisions, what is left open, how it was checked"}`, "teammate", "branch", "summary")},
	{Name: "contribute", Description: "Add a finding, a proposal or a note to the project's knowledge base without writing it yourself: Foreman saves it in the project's shared files, under contributions/, and posts it for the lead, who files it in the wiki: in topic if you give one, else in a new topic of yours.",
		InputSchema: object(`"kind":{"type":"string","enum":["finding","proposal","note"]},`+
			`"title":{"type":"string","description":"A short title"},`+
			`"body":{"type":"string","description":"The contribution, in Markdown"},`+
			`"topic":{"type":"string","description":"Optional, for members: the topic it belongs in, where you may post (never a DM); else your own topic for this title"}`, "kind", "title", "body")},
	{Name: "escalate", Description: "Ask the CEO: an approval (a project gate, e.g. a new dependency), a question only they can answer, or a finding. It returns at once with the request's id; the answer arrives in your session as a message. For an approval (or a question with wait), wait for it before that step, and keep working on anything else.",
		InputSchema: object(`"kind":{"type":"string","enum":["approval","question","finding"]},`+
			`"title":{"type":"string","description":"What you need from the CEO, in one short line (at most 120 characters), e.g. Add decimal.js for money?"},`+
			`"body":{"type":"string","description":"Optional: what the CEO needs to answer, in Markdown: the context, what you weighed, what you suggest and why. Name wiki entries or branches for the long parts"},`+
			`"options":{"type":"array","items":{"type":"string"},"description":"Answers to pick from, the first the one you suggest; the CEO may also write their own. An approval without them gets Approve and Deny"},`+
			`"wait":{"type":"boolean","description":"A question only: you can't go on with that step without the answer"}`, "kind", "title")},
	{Name: "request_merge", Description: "Ask the CEO to merge one of your lead branches into into, any branch of the CEO's (not an agent's wt/* or lead/*), in every repo where it has new commits: one merge request each, carrying the hand-offs merged into it. Every one of those repos must have that branch. Commit first. Call it again on the same branch to refresh it (after merging in the branch it goes into, say): the title and body you give then replace the earlier ones.",
		InputSchema: object(`"branch":{"type":"string","description":"lead/<project>/<team>/<topic>"},`+
			`"title":{"type":"string","description":"What the merge brings, in one short line (at most 120 characters), e.g. Export invoices as CSV"},`+
			`"body":{"type":"string","description":"Optional: what the CEO should know to review it, in Markdown: what changed and why, what to look at first, what was left out"},`+
			`"entry":{"type":"string","description":"The wiki entry explaining the work, usually its task card, e.g. backlog/export-csv.md"},`+
			`"into":{"type":"string","description":"The branch it merges into, which its diff is against, usually the one its work started from: each repo's default branch when left out (or, on a refresh, the one it goes to already)"},`+
			`"land":{"type":"string","description":"Optional: the name of a new branch it lands on instead, made from into when the CEO merges, e.g. f/export-csv: only under the project's landing prefixes (f/, feat/, fix/ unless the project names others). The CEO may land it under another name. To stack (main < f/a < f/b): once f/a is merged, request the next with into f/a and land f/b"}`, "branch", "title", "entry")},
	{Name: "withdraw_merge", Description: "Withdraw your open request to merge a lead branch, in every repo, before the CEO decides it: the work is superseded by another of your branches, or no longer wanted. The branch stays. The CEO's draft comments on it are lost.",
		InputSchema: object(`"branch":{"type":"string","description":"lead/<project>/<team>/<topic>, with a review open"},`+
			`"reason":{"type":"string","description":"Why, for the CEO"},`+
			`"superseded_by":{"type":"string","description":"Only when another of your lead branches, with its own review open, holds all of this one: that branch"}`, "branch", "reason")},
	{Name: "fetch", Description: "Fetch every remote of each repo: what was pushed upstream shows as its remote's branches (origin/main), which you merge in with merge(\"origin/main\"). Your branches and the CEO's don't move.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{}}`)},
	{Name: "prune", Description: "Delete your branches whose work is merged (all of it in one of the CEO's branches, or upstream) or superseded (all of it in another branch), in every repo; the lead also deletes its teammates' merged ones, and those superseded by another branch of the same teammate. A branch of your own named in branches goes even unmerged. Never one anyone has checked out, or one under review. Foreman keeps a copy of each for 30 days.",
		InputSchema: object(`"branches":{"type":"array","items":{"type":"string"},"description":"Optional: branches to delete even if not merged, each one of yours, e.g. wt/<project>/<you>/<topic> or lead/<project>/<team>/<topic>"}`)},
	{Name: "reviews", Description: "Where your reviews stand: the open ones and those decided in the last 7 days, each repo's state, and while changes are requested, the CEO's note and comments, each on its line now. Read-only.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{}}`)},
	{Name: "team", Description: "Where each teammate stands: its status, when its harness last reported, and each repo's branch with whether it holds uncommitted changes or a merge under way. Read-only; wakes nobody.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{}}`)},
}

// Tools implements teamtools.Block.
func (w *Workflow) Tools() []agentlink.Tool { return definitions }

// Call implements teamtools.Block.
func (w *Workflow) Call(ctx context.Context, c teamtools.Caller, name string, args json.RawMessage) agentlink.Result {
	var a struct {
		Branch   string   `json:"branch"`
		Teammate string   `json:"teammate"`
		Entry    string   `json:"entry"`
		Summary  string   `json:"summary"`
		Kind     string   `json:"kind"`
		Title    string   `json:"title"`
		Body     string   `json:"body"`
		Topic    string   `json:"topic"`
		Repo     string   `json:"repo"`
		Path     string   `json:"path"`
		Ref      string   `json:"ref"`
		URL      string   `json:"url"`
		Repos    []string `json:"repos"`
		Branches []string `json:"branches"`
		Reason   string   `json:"reason"`
		By       string   `json:"superseded_by"`
		From     string   `json:"from"`
		Into     string   `json:"into"`
		Land     string   `json:"land"`
		Name     string   `json:"name"`
		Options  []string `json:"options"`
		Wait     bool     `json:"wait"`
		Commits  []struct {
			Repo    string `json:"repo"`
			Message string `json:"message"`
		} `json:"commits"`
	}
	if res, ok := teamtools.Args(args, &a); !ok {
		return res
	}
	project, err := w.Config.Project(c.Deployment.ProjectID)
	if err != nil {
		return teamtools.Refusal("git_error", "the project: %v", err)
	}
	act := &store.TeamAction{DeploymentID: c.Deployment.ID, Instance: c.Instance.ID, Tool: name}
	t := tool{w: w, c: c, project: project.Usable(), all: project, act: act}
	var res agentlink.Result
	switch name {
	case "open":
		act.Repos = []store.ActionRepo{{Repo: strings.TrimSpace(a.Repo)}} // named even when refused
		res = t.openRepo(ctx, act.Repos[0].Repo)
	case "switch":
		act.Branch = strings.TrimSpace(a.Branch)
		res = t.switchTo(ctx, act.Branch, strings.TrimSpace(a.From))
	case "commit":
		for _, c := range a.Commits {
			act.Repos = append(act.Repos, store.ActionRepo{Repo: strings.TrimSpace(c.Repo), Message: strings.TrimSpace(c.Message)})
		}
		res = t.commit(ctx)
	case "merge":
		act.Branch = strings.TrimSpace(a.Branch)
		res = t.merge(ctx, act.Branch)
	case "abort_merge":
		res = t.abortMerge(ctx)
	case "discard":
		res = t.discard(ctx, a.Repos)
	case "set_submodule":
		res = t.setSubmodule(ctx, strings.TrimSpace(a.Repo), strings.TrimSpace(a.Path), strings.TrimSpace(a.Ref), strings.TrimSpace(a.URL))
	case "handoff":
		return t.handoff(ctx, a.Teammate, strings.TrimSpace(a.Branch), strings.TrimSpace(a.Summary))
	case "request_merge":
		act.Branch = strings.TrimSpace(a.Branch)
		res = t.requestMerge(ctx, act.Branch, strings.TrimSpace(a.Title), strings.TrimSpace(a.Body), strings.TrimSpace(a.Entry), strings.TrimSpace(a.Into), strings.TrimSpace(a.Land))
	case "fetch":
		res = t.fetch(ctx)
	case "prune":
		res = t.prune(ctx, a.Branches)
	case "reviews":
		return t.reviews(ctx) // read-only: not an action
	case "team":
		return t.team(ctx) // read-only: not an action
	case "withdraw_merge":
		act.Branch = strings.TrimSpace(a.Branch)
		res = t.withdrawMerge(ctx, act.Branch, strings.TrimSpace(a.Reason), strings.TrimSpace(a.By))
	case "escalate":
		return t.escalate(ctx, strings.TrimSpace(a.Kind), strings.TrimSpace(a.Title), strings.TrimSpace(a.Body), a.Options, a.Wait) // a request, not an action
	default: // contribute
		return t.contribute(ctx, strings.TrimSpace(a.Kind), strings.TrimSpace(a.Title), strings.TrimSpace(a.Body), strings.TrimSpace(a.Topic))
	}
	// The git tools (fetch too), request_merge and withdraw_merge are kept as actions, refusals included (a hand-off and a
	// contribution are messages already).
	if res.Error {
		act.Error = res.Text
	}
	w.record(ctx, *act)
	// A merge into a lead branch (or the commit that finishes one) may
	// integrate hand-offs: checked right then.
	if (name == "merge" || name == "commit") && c.Lead && !res.Error {
		t.integrate(ctx)
	}
	return res
}

// record keeps an action and announces it.
func (w *Workflow) record(ctx context.Context, a store.TeamAction) {
	if w.Actions == nil {
		return
	}
	saved, err := w.Actions.Add(ctx, a)
	if err != nil {
		slog.Warn("keeping an action", "instance", a.Instance, "tool", a.Tool, "err", err)
		return
	}
	if w.Publish != nil {
		w.Publish(events.Event{Type: "team.action", Data: saved})
	}
}

// tool is one call: the caller and its project, and, for a git tool, the
// action it records.
type tool struct {
	w       *Workflow
	c       teamtools.Caller
	project home.Project // with only the code repos agents can use (home.Project.Usable)
	all     home.Project // with every code repo
	act     *store.TeamAction
}

// repo is one of the caller's worktrees, or the project's live HQ.
type repo struct{ name, dir string }

// sandbox is the caller's sandbox, where Foreman's folder is now.
func (t tool) sandbox() string { return t.w.Config.Sandbox(t.project.ID, t.c.Instance.AgentID) }

// worktrees are the caller's worktrees.
func (t tool) worktrees() []repo {
	return worktreesIn(t.project, t.sandbox(), t.c.Instance.MountedRepos)
}

// worktreesIn are an agent's worktrees under its sandbox, one per code repo of
// the project that it has (a repo added since its deploy has none yet), of
// the repos agents can use (home.Project.Usable) and, unless mounted is nil
// (a Direct run), that its run mounted: the folder of another has no mount,
// so the agent may have put a symlink in its place, which Foreman's git, on
// the host, must never follow.
func worktreesIn(project home.Project, sandbox string, mounted []string) []repo {
	var repos []repo
	for _, r := range project.Usable().Repos {
		if mounted != nil && !slices.Contains(mounted, r.ID) {
			continue
		}
		dir := filepath.Join(sandbox, r.ID)
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			repos = append(repos, repo{r.ID, dir})
		}
	}
	return repos
}

// unopened are the project's code repos the caller has no worktree of yet: a
// repo its run didn't mount is one, whatever its folder holds.
func (t tool) unopened() []home.Repo {
	open := t.worktrees()
	var out []home.Repo
	for _, r := range t.project.Repos {
		if !slices.ContainsFunc(open, func(w repo) bool { return w.name == r.ID }) {
			out = append(out, r)
		}
	}
	return out
}

// current is the branch the caller's open worktrees are on: "" while it is
// idle (detached) or has none open. They move together, so the first says.
func (t tool) current(ctx context.Context) string {
	for _, r := range t.worktrees() {
		if on, err := t.w.Git.Branch(ctx, r.dir); err == nil && on != "" {
			return on
		}
	}
	return ""
}

// open makes the caller's worktree of a code repo, on branch (made from the
// repo's default when the repo lacks it), or detached at the default for ""
// (wiki/product/architecture/sandboxes-and-git.md#opening-a-repo).
// Its folder is there before, empty (Foreman mounts it at start): files the
// agent put in it are refused (*filledError), never mixed into a checkout.
// A repo added to the project since the run started has no mount, so the
// agent could swap its folder for a symlink: refused (*unmountedError) until
// a restart mounts it.
func (t tool) open(ctx context.Context, r home.Repo, branch string) (repo, error) {
	wt := repo{r.ID, filepath.Join(t.sandbox(), r.ID)}
	if m := t.c.Instance.MountedRepos; m != nil && !slices.Contains(m, r.ID) {
		return wt, &unmountedError{repo: r.ID}
	}
	if entries, err := fsroot.ReadDirIn(t.sandbox(), r.ID); err == nil && len(entries) > 0 {
		return wt, &filledError{repo: r.ID, dir: wt.dir}
	}
	if err := t.w.Git.Prepare(ctx, r.Path, wt.dir, branch, t.project.Default(r.ID)); err != nil {
		return wt, fmt.Errorf("opening %s: %w", r.ID, err)
	}
	return wt, nil
}

// stillClosed tells the agent which repos it hasn't opened, so it knows to
// open one its work needs (with a leading space; "" when all are open).
func (t tool) stillClosed() string {
	var names []string
	for _, r := range t.unopened() {
		names = append(names, r.ID)
	}
	if len(names) == 0 {
		return ""
	}
	return " Not open: " + strings.Join(names, ", ") + ": open(repo) any your work needs."
}

// idle refuses (ok false) an action that commits while a repo is on no
// branch: an idle worktree is detached, and a commit there would be on no
// branch at all.
func (t tool) idle(ctx context.Context, repos []repo, what string) (agentlink.Result, bool) {
	var detached []string
	for _, r := range repos {
		if on, err := t.w.Git.Branch(ctx, r.dir); err != nil {
			return gitError(err), false
		} else if on == "" {
			detached = append(detached, r.name)
		}
	}
	if len(detached) > 0 {
		return teamtools.Refusal("no_branch", "%s on no branch (idle): switch(<topic>) first, then %s; uncommitted changes come along to a new topic", strings.Join(detached, ", "), what), false
	}
	return agentlink.Result{}, true
}

func (t tool) hq() repo {
	return repo{"hq", t.project.Path}
}

// author is the caller, as its commits name it.
func (t tool) author() git.Author {
	return git.Author{Name: t.c.Name(), Email: t.c.Instance.AgentID + "@foreman.invalid"}
}

// own says whether branch is one of the caller's on its project:
// wt/<project>/<agent>/<topic> for a member, lead/<project>/<team>/<topic> for
// the lead.
func (t tool) own(branch string) (string, bool) {
	prefix := git.BranchPrefix(t.project.ID, t.c.Instance.AgentID, t.c.Team.ID, t.c.Lead)
	topic, ok := strings.CutPrefix(branch, prefix)
	return prefix + "<topic>", ok && topic != ""
}

func gitError(err error) agentlink.Result {
	return teamtools.Refusal("git_error", "%v", err)
}

// filledError: a repo's folder holds files of the agent's own before the
// repo is open.
type filledError struct{ repo, dir string }

func (e *filledError) Error() string { return e.dir + " holds files, but " + e.repo + " isn't open" }

// unmountedError: a repo added to the project, or located, after the caller's run
// started, so its folder has no mount in this run.
type unmountedError struct{ repo string }

func (e *unmountedError) Error() string { return e.repo + " has no mount in this run" }

// openError answers why a repo couldn't be opened.
func (t tool) openError(err error) agentlink.Result {
	var filled *filledError
	if errors.As(err, &filled) {
		return teamtools.Refusal("folder_taken", "%s holds files of your own, but %s isn't open yet: move them out of that folder, then open it", filled.dir, filled.repo)
	}
	var unmounted *unmountedError
	if errors.As(err, &unmounted) {
		return teamtools.Refusal("added_after_start", "%s became usable after you started (added to the project, or located on this machine), so it can't be opened until you restart: ask %s to restart you", unmounted.repo, t.restarter())
	}
	return gitError(err)
}

// restarter is whom the caller asks for a restart: only the CEO restarts an
// agent, and a member asks through its lead.
func (t tool) restarter() string {
	if t.c.Lead {
		return "the CEO"
	}
	return "the lead, who asks the CEO"
}

// dirty are the repos with changes or an unfinished merge.
func (t tool) dirty(ctx context.Context, repos []repo) ([]string, error) {
	var names []string
	for _, r := range repos {
		clean, err := t.w.Git.Clean(ctx, r.dir)
		if err != nil {
			return nil, err
		}
		if !clean {
			names = append(names, r.name)
		}
	}
	return names, nil
}

// unsettled refuses (ok false) when a repo has what the action would carry
// along or trip on: first files changed in a submodule, which no commit
// records, then uncommitted changes; why says what the action needs.
func (t tool) unsettled(ctx context.Context, repos []repo, why string) (agentlink.Result, bool) {
	var subs []string
	for _, r := range repos {
		paths, err := t.w.Git.DirtySubmodules(ctx, r.dir)
		if err != nil {
			return gitError(err), false
		}
		for _, p := range paths {
			subs = append(subs, r.name+"/"+p)
		}
	}
	if len(subs) > 0 {
		return teamtools.Refusal("submodule_changed", "files changed in the submodule %s, which no commit records: restore them, or put it on a commit with set_submodule(repo, path, ref), which discards them", strings.Join(subs, ", ")), false
	}
	if dirty, err := t.dirty(ctx, repos); err != nil {
		return gitError(err), false
	} else if len(dirty) > 0 {
		return teamtools.Refusal("uncommitted_changes", "commit first, in %s: %s", strings.Join(dirty, ", "), why), false
	}
	return agentlink.Result{}, true
}

// synced puts the repos' submodules at the commits their branch pins, after
// an action that moved it, and says where that failed: the action itself went
// through.
func (t tool) synced(ctx context.Context, repos []repo) string {
	var failed []string
	for _, r := range repos {
		if err := t.w.Git.SyncSubmodules(ctx, r.dir, t.project.Config.RecursiveSubmodules); err != nil {
			failed = append(failed, fmt.Sprintf("%s (%v)", r.name, err))
		}
	}
	if len(failed) == 0 {
		return ""
	}
	return " Its submodules couldn't be updated in " + strings.Join(failed, "; ") + ": tell the CEO if you need them."
}

func names(repos []repo) string {
	var n []string
	for _, r := range repos {
		n = append(n, r.name)
	}
	return strings.Join(n, ", ")
}

// openRepo is the open tool: the caller's worktree of a code repo, on the
// branch its other worktrees are on, or detached at the default while idle.
func (t tool) openRepo(ctx context.Context, name string) agentlink.Result {
	if res, ok := t.leftOut(name); !ok {
		return res
	}
	i := slices.IndexFunc(t.project.Repos, func(r home.Repo) bool { return r.ID == name })
	if i < 0 {
		var all []string
		for _, r := range t.project.Repos {
			all = append(all, r.ID)
		}
		return teamtools.Refusal("unknown_repo", "%q isn't a code repo of this project: they are %s", name, strings.Join(all, ", "))
	}
	r := t.project.Repos[i]
	dir := filepath.Join(t.sandbox(), r.ID)
	if !slices.ContainsFunc(t.unopened(), func(u home.Repo) bool { return u.ID == name }) {
		on, _ := t.w.Git.Branch(ctx, dir)
		return agentlink.Result{Text: fmt.Sprintf("%s is open already, at %s, %s.", name, dir, onBranch(on))}
	}
	branch := t.current(ctx)
	wt, err := t.open(ctx, r, branch)
	if err != nil {
		return t.openError(err)
	}
	t.act.Repos = []store.ActionRepo{{Repo: name, Branch: branch}}
	text := fmt.Sprintf("Opened %s at %s, %s.", name, wt.dir, onBranch(branch))
	if branch == "" {
		text += " Switch to a topic before you commit there."
	}
	return agentlink.Result{Text: text + t.synced(ctx, []repo{wt})}
}

// leftOut refuses a code repo of the project that agents can't use on this
// machine (not cloned here, missing, moved…), with why.
func (t tool) leftOut(name string) (agentlink.Result, bool) {
	i := slices.IndexFunc(t.all.Repos, func(r home.Repo) bool { return r.ID == name })
	if i < 0 || t.all.Repos[i].Ready() {
		return agentlink.Result{}, true
	}
	return teamtools.Refusal("repo_left_out", "%s is left out on this machine: %s. Once the CEO fixes that, it reaches you on your next start: ask %s to restart you then", name, t.all.Repos[i].Problem, t.restarter()), false
}

// onBranch says where a worktree is: on its branch, or idle on none.
func onBranch(branch string) string {
	if branch == "" {
		return "idle on no branch, at its default branch's head"
	}
	return "on " + branch
}

func (t tool) switchTo(ctx context.Context, branch, from string) agentlink.Result {
	if !git.ValidBranch(ctx, branch) {
		return teamtools.Refusal("bad_branch", "%q isn't a valid branch name", branch)
	}
	if pattern, ok := t.own(branch); !ok {
		return teamtools.Refusal("branch_not_allowed", "%s isn't one of your branches: yours are %s", branch, pattern)
	}
	repos := t.worktrees()
	// The repos not open yet that have the branch: they open on it.
	var closed []home.Repo
	for _, r := range t.unopened() {
		if t.w.Git.HasBranch(ctx, r.Path, branch) {
			closed = append(closed, r)
		}
	}
	if len(repos) == 0 && len(closed) == 0 {
		return teamtools.Refusal("no_repos", "none of your repos is open, and none has %s yet: open(repo) the repos the work is in first", branch)
	}
	// Where it starts, per repo: from where the repo has it, else the default.
	bases := map[string]string{}
	for _, r := range repos {
		bases[r.name] = t.project.Default(r.name)
		if from != "" {
			if _, err := t.w.Git.Resolve(ctx, r.dir, from); err == nil {
				bases[r.name] = from
			}
		}
	}
	if from != "" && len(repos) > 0 && !slices.ContainsFunc(repos, func(r repo) bool { return bases[r.name] == from }) {
		return teamtools.Refusal("no_such_ref", "none of your repos has %s: name a branch, a remote's branch (fetch() first) or a commit", from)
	}
	// An idle worktree going to a new branch from where it stands names it
	// there, keeping its changes: the agent started editing before its topic.
	naming := map[string]bool{}
	var moving []repo
	for _, r := range repos {
		on, err := t.w.Git.Branch(ctx, r.dir)
		if err != nil {
			return gitError(fmt.Errorf("%s: %w", r.name, err))
		}
		if on == "" && from == "" && !t.w.Git.HasBranch(ctx, r.dir, branch) {
			naming[r.name] = true
		} else {
			moving = append(moving, r)
		}
	}
	// Checked in every repo first, so a switch never stops halfway.
	if res, ok := t.unsettled(ctx, moving, "a switch never carries changes along"); !ok {
		return res
	}
	var created, opened []string
	for _, r := range repos {
		if naming[r.name] {
			if err := t.w.Git.Name(ctx, r.dir, branch); err != nil {
				return gitError(fmt.Errorf("%s: %w", r.name, err))
			}
			t.act.Repos = append(t.act.Repos, store.ActionRepo{Repo: r.name, Branch: branch, Created: true})
			created = append(created, fmt.Sprintf("%s (where it was idle, changes kept)", r.name))
			continue
		}
		base := bases[r.name]
		made, err := t.w.Git.Switch(ctx, r.dir, branch, base)
		if err != nil {
			return gitError(fmt.Errorf("%s: %w", r.name, err))
		}
		t.act.Repos = append(t.act.Repos, store.ActionRepo{Repo: r.name, Branch: branch, Created: made})
		if made {
			created = append(created, fmt.Sprintf("%s (from %s)", r.name, base))
		}
	}
	for _, r := range closed {
		wt, err := t.open(ctx, r, branch)
		if err != nil {
			return t.openError(err)
		}
		repos = append(repos, wt)
		opened = append(opened, r.ID)
		t.act.Repos = append(t.act.Repos, store.ActionRepo{Repo: r.ID, Branch: branch})
	}
	text := fmt.Sprintf("Switched %s to %s.", names(repos), branch)
	if len(created) > 0 {
		text += fmt.Sprintf(" New in %s.", strings.Join(created, ", "))
	} else if from != "" {
		text += fmt.Sprintf(" It existed already, so from (%s) changed nothing.", from)
	}
	if len(opened) > 0 {
		text += fmt.Sprintf(" Opened %s, which had it.", strings.Join(opened, ", "))
	}
	return agentlink.Result{Text: text + t.synced(ctx, repos) + t.stillClosed()}
}

// committable are the repos the caller may commit, by name: its worktrees,
// and for the lead the project's live HQ.
func (t tool) committable() map[string]repo {
	repos := t.worktrees()
	if t.c.Lead {
		repos = append(repos, t.hq())
	}
	byName := map[string]repo{}
	for _, r := range repos {
		byName[r.name] = r
	}
	return byName
}

// commit commits each repo the caller names (t.act.Repos), with its own
// message, and fills in what happened there. Every entry is checked before
// anything is committed.
func (t tool) commit(ctx context.Context) agentlink.Result {
	asked := t.act.Repos
	if len(asked) == 0 {
		return teamtools.Refusal("empty", "name at least one repo to commit, with its message")
	}
	repos := t.committable()
	seen := map[string]bool{}
	for i := range asked {
		a := &asked[i]
		a.Message = withoutAttribution(a.Message)
		if _, ok := repos[a.Repo]; !ok {
			if res, ok := t.leftOut(a.Repo); !ok {
				return res
			}
			if slices.ContainsFunc(t.unopened(), func(r home.Repo) bool { return r.ID == a.Repo }) {
				return teamtools.Refusal("not_open", "%s isn't open, so nothing changed there: open(%s) to work in it", a.Repo, a.Repo)
			}
			names := slices.Sorted(maps.Keys(repos))
			return teamtools.Refusal("unknown_repo", "%q isn't one of your repos: yours are %s", a.Repo, strings.Join(names, ", "))
		}
		if seen[a.Repo] {
			return teamtools.Refusal("repeated_repo", "%s is named twice: one commit per repo", a.Repo)
		}
		seen[a.Repo] = true
		if a.Message == "" {
			return teamtools.Refusal("empty", "give %s a commit message", a.Repo)
		}
	}
	var code []repo
	for _, a := range asked {
		if a.Repo != t.hq().name {
			code = append(code, repos[a.Repo])
		}
	}
	if res, ok := t.idle(ctx, code, "commit"); !ok {
		return res
	}
	var done, unchanged, conflicts, unsettled, nested, replaced []string
	for i := range asked {
		a := &asked[i]
		r := repos[a.Repo]
		sha, err := t.w.Git.CommitAll(ctx, r.dir, a.Message, t.author())
		var left *git.ConflictsError
		var sub *git.SubmoduleConflictError
		var inside *git.NestedReposError
		var instead *git.ReplacedSubmodulesError
		switch {
		case errors.Is(err, git.ErrNothingToCommit):
			unchanged = append(unchanged, r.name)
		case errors.As(err, &left):
			a.Conflicts = left.Files
			for _, f := range left.Files {
				conflicts = append(conflicts, r.name+"/"+f)
			}
		case errors.As(err, &sub):
			a.Conflicts = sub.Paths
			for _, p := range sub.Paths {
				unsettled = append(unsettled, r.name+"/"+p)
			}
		case errors.As(err, &inside):
			for _, p := range inside.Paths {
				nested = append(nested, r.name+"/"+p)
			}
		case errors.As(err, &instead):
			for _, p := range instead.Paths {
				replaced = append(replaced, r.name+"/"+p)
			}
		case err != nil:
			return gitError(fmt.Errorf("%s: %w", r.name, err))
		default:
			a.Branch, _ = t.w.Git.Branch(ctx, r.dir)
			a.Commit = sha
			done = append(done, fmt.Sprintf("%s (%s, %.8s)", r.name, a.Branch, sha))
		}
	}
	meanwhile := ""
	if len(done) > 0 {
		meanwhile = ". Committed meanwhile: " + strings.Join(done, ", ")
	}
	switch {
	case len(unsettled) > 0:
		return teamtools.Refusal("submodule_conflict", "the merge left the submodule %s on no commit: pick one with set_submodule(repo, path, ref), then commit again%s", strings.Join(unsettled, ", "), meanwhile)
	case len(nested) > 0:
		return teamtools.Refusal("nested_repo", "%s is a git repo inside your worktree, which a commit can't hold: delete it, or add it as a submodule with set_submodule(repo, path, ref, url)%s", strings.Join(nested, ", "), meanwhile)
	case len(replaced) > 0:
		return teamtools.Refusal("replaced_submodule", "%s is a submodule, but its folder holds files of your own, which a commit can't hold: put the submodule back with set_submodule(repo, path, ref), or delete the folder and its entry in .gitmodules to remove the submodule%s", strings.Join(replaced, ", "), meanwhile)
	case len(conflicts) > 0:
		return teamtools.Refusal("conflicts_left", "conflict markers are still in %s: resolve them, then commit again%s", strings.Join(conflicts, ", "), meanwhile)
	case len(done) == 0:
		return teamtools.Refusal("nothing_to_commit", "nothing changed in %s since your last commit", strings.Join(unchanged, ", "))
	}
	text := "Committed " + strings.Join(done, ", ") + "."
	if len(unchanged) > 0 {
		text += " Nothing changed in " + strings.Join(unchanged, ", ") + "."
	}
	return agentlink.Result{Text: text}
}

// withoutAttribution is an agent's commit message without the attribution a
// harness may add on its own: its Co-Authored-By lines, and the "🤖
// Generated with [Claude Code](…)" or "Generated with [Codex](…)" line. A
// commit carries its message alone (the CEO, 2026-10-29).
func withoutAttribution(message string) string {
	var kept []string
	for _, line := range strings.Split(message, "\n") {
		l := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "🤖")))
		if !strings.HasPrefix(l, "co-authored-by:") && !strings.HasPrefix(l, "generated with [claude code]") && !strings.HasPrefix(l, "generated with [codex]") {
			kept = append(kept, line)
		}
	}
	return strings.TrimRight(strings.Join(kept, "\n"), " \t\r\n")
}

func (t tool) merge(ctx context.Context, branch string) agentlink.Result {
	if !git.ValidBranch(ctx, branch) {
		return teamtools.Refusal("bad_branch", "%q isn't a valid branch name", branch)
	}
	// A local branch, else the remote-tracking one a fetch() made (origin/main),
	// named in full so git never guesses between the two.
	// Every code repo that has it, open or not: one not open opens for it.
	var repos []repo
	var closed []home.Repo
	refs := map[string]string{}
	for _, r := range t.project.Repos {
		switch {
		case t.w.Git.HasBranch(ctx, r.Path, branch):
			refs[r.ID] = "refs/heads/" + branch
		case t.w.Git.HasRemoteBranch(ctx, r.Path, branch):
			refs[r.ID] = "refs/remotes/" + branch
		default:
			continue
		}
		if slices.ContainsFunc(t.unopened(), func(u home.Repo) bool { return u.ID == r.ID }) {
			closed = append(closed, r)
		} else {
			repos = append(repos, repo{r.ID, filepath.Join(t.sandbox(), r.ID)})
		}
	}
	if len(repos) == 0 && len(closed) == 0 {
		return teamtools.Refusal("branch_not_found", "no branch %q in your repos", branch)
	}
	// Into the branch the caller is on: never while idle, on none.
	into := t.current(ctx)
	if into == "" {
		return teamtools.Refusal("no_branch", "you're on no branch (idle): switch(<topic>) first, then merge %s into it", branch)
	}
	if res, ok := t.idle(ctx, repos, "merge"); !ok {
		return res
	}
	if res, ok := t.unsettled(ctx, repos, "a merge never mixes with unsaved work"); !ok {
		return res
	}
	for _, r := range closed {
		wt, err := t.open(ctx, r, into)
		if err != nil {
			return t.openError(err)
		}
		repos = append(repos, wt)
	}
	var merged, conflicted []string
	for _, r := range repos {
		files, err := t.w.Git.Merge(ctx, r.dir, refs[r.name], t.author())
		if err != nil {
			return gitError(fmt.Errorf("%s: %w", r.name, err))
		}
		into, _ := t.w.Git.Branch(ctx, r.dir)
		t.act.Repos = append(t.act.Repos, store.ActionRepo{Repo: r.name, Branch: into, Conflicts: files})
		if len(files) > 0 {
			conflicted = append(conflicted, fmt.Sprintf("%s (%s)", r.name, strings.Join(files, ", ")))
		} else {
			merged = append(merged, r.name)
		}
	}
	var text []string
	if len(merged) > 0 {
		text = append(text, fmt.Sprintf("Merged %s into %s.", branch, strings.Join(merged, ", ")))
	}
	if len(conflicted) > 0 {
		text = append(text, fmt.Sprintf("Conflicts in %s: resolve the markers (a submodule: pick its commit with set_submodule), then commit those repos to finish the merge, or abort_merge() to back out.", strings.Join(conflicted, "; ")))
	}
	return agentlink.Result{Text: strings.Join(text, " ") + t.synced(ctx, repos)}
}

func (t tool) handoff(ctx context.Context, teammate, branch, summary string) agentlink.Result {
	to, res, ok := t.c.Teammate(teammate)
	if !ok {
		return res
	}
	if pattern, own := t.own(branch); !own {
		return teamtools.Refusal("branch_not_allowed", "you hand off only your own branches, %s", pattern)
	}
	if summary == "" {
		return teamtools.Refusal("empty", "give the outcome in summary")
	}
	if teamtools.TooLong(summary, messaging.MaxPost) {
		return messaging.SummaryTooLong()
	}
	// Nothing pending: what is handed off is exactly what is committed.
	if res, ok := t.unsettled(ctx, t.worktrees(), "a hand-off is your committed work"); !ok {
		return res
	}
	found, news := false, false
	for _, r := range t.worktrees() {
		if !t.w.Git.HasBranch(ctx, r.dir, branch) {
			continue
		}
		found = true
		news = news || !t.w.landed(ctx, t.project, r.name, r.dir, branch)
	}
	switch {
	case !found:
		return teamtools.Refusal("branch_not_found", "no branch %q in your repos", branch)
	case !news:
		return teamtools.Refusal("nothing_new", "%s changes nothing that its repos' default branch, or a branch merges went into, doesn't have", branch)
	}
	card := ""
	if item, err := t.w.WorkItems.Find(ctx, t.c.Deployment.ID, branch); err == nil {
		card = item.CardRef
	}
	msg, err := t.w.Messages.Handoff(ctx, t.c, to, card, branch, summary)
	var refused *messaging.Refused
	if errors.As(err, &refused) {
		return refused.Result
	}
	if err != nil {
		return teamtools.Refusal("internal", "%v", err)
	}
	t.handed(ctx, branch)
	name := t.c.Team.Config.Agents[strings.Split(to, "@")[0]].Name
	return agentlink.Result{Text: fmt.Sprintf("#%d: %s handed to %s. Your part ends here.", msg.ID, branch, name)}
}

var kinds = []string{"finding", "proposal", "note"}

// Contributions is the folder of the project's shared files that contribute
// writes to.
const Contributions = "contributions"

func (t tool) contribute(ctx context.Context, kind, title, body, topic string) agentlink.Result {
	switch {
	case !slices.Contains(kinds, kind):
		return teamtools.Refusal("bad_kind", "kind is finding, proposal or note")
	case title == "" || body == "":
		return teamtools.Refusal("empty", "give a title and a body")
	case teamtools.BadTitle(title):
		return teamtools.Refusal("too_long", "a title is one line of at most %d characters", teamtools.MaxTitle)
	case teamtools.TooLong(body, teamtools.MaxContribution):
		return teamtools.Refusal("too_long", "a body is at most %d characters: split it into separate contributions, one subject each", teamtools.MaxContribution)
	}
	// A draft for the lead to file in the wiki or drop, so not in git: the
	// project's shared files, which every agent reads (the CEO, 2026-11-18).
	shared := filepath.Join(t.project.Files, home.FilesShared)
	content := fmt.Sprintf("---\ntype: note\nkind: %s\nauthor: %s\ndeployment: %s\n---\n\n# %s\n\n%s\n",
		kind, t.c.Instance.AgentID, t.c.Deployment.ID, title, body)
	write := func() (string, error) {
		file, err := create(shared, Contributions, fmt.Sprintf("%s-%s-%s", t.w.Now().Format("2006-01-02"), t.c.Instance.AgentID, messaging.SlugOf(title)), content)
		return filepath.Join(shared, Contributions, file), err
	}
	var path string
	if t.c.Lead {
		// The lead writes the wiki itself: its draft tells no one.
		if topic != "" {
			return teamtools.Refusal("bad_args", "topic is for members' contributions: yours reach no one, so give none")
		}
		var err error
		if path, err = write(); err != nil {
			return gitError(err)
		}
	} else {
		var writeErr error
		msg, err := t.w.Messages.Contribute(ctx, t.c, topic, title, func() (string, error) {
			path, err := write()
			writeErr = err
			return path, err
		})
		var refused *messaging.Refused
		switch {
		case errors.As(err, &refused):
			return refused.Result
		case writeErr != nil:
			return gitError(writeErr)
		case err != nil:
			return teamtools.Refusal("internal", "%v", err)
		}
		text := fmt.Sprintf("Filed %s, posted as #%d in %s.", msg.Artifact, msg.ID, msg.Topic)
		if msg.Owes != 0 {
			// A contribution answers no one: without this, its author's tag waits on.
			text += fmt.Sprintf(" This answers no one: answer #%d in %s with post().", msg.Owes, msg.Topic)
		}
		return agentlink.Result{Text: text}
	}
	return agentlink.Result{Text: "Filed " + path + "."}
}

// create writes a new file named base.md in the folder sub of shared, the
// project's shared files (base-2.md, … when taken), never over another, and
// returns its name. Every agent writes shared: a symlink there must never lead
// the agent's text to a host folder, so it goes through an os.Root at shared.
func create(shared, sub, base, content string) (string, error) {
	if err := os.MkdirAll(shared, 0o755); err != nil {
		return "", err
	}
	root, err := os.OpenRoot(shared)
	if err != nil {
		return "", err
	}
	defer root.Close()
	if err := root.MkdirAll(sub, 0o755); err != nil {
		return "", err
	}
	for n := 1; n < 100; n++ {
		name := base + ".md"
		if n > 1 {
			name = fmt.Sprintf("%s-%d.md", base, n)
		}
		err := fsroot.Create(root, filepath.Join(sub, name), []byte(content), 0o644)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		return name, err
	}
	return "", fmt.Errorf("too many contributions named %s", base)
}

func (t tool) abortMerge(ctx context.Context) agentlink.Result {
	var aborted []string
	for _, r := range t.worktrees() {
		merging, err := t.w.Git.Merging(ctx, r.dir)
		if err != nil {
			return gitError(err)
		}
		if !merging {
			continue
		}
		if err := t.w.Git.AbortMerge(ctx, r.dir); err != nil {
			return gitError(fmt.Errorf("%s: %w", r.name, err))
		}
		aborted = append(aborted, r.name)
		into, _ := t.w.Git.Branch(ctx, r.dir)
		t.act.Repos = append(t.act.Repos, store.ActionRepo{Repo: r.name, Branch: into})
	}
	if len(aborted) == 0 {
		return teamtools.Refusal("no_merge", "no merge is under way in your repos")
	}
	return agentlink.Result{Text: fmt.Sprintf("Merge aborted in %s: your branch is as it was before it.", strings.Join(aborted, ", ")) + t.synced(ctx, t.worktrees())}
}

// discard puts the caller's worktrees named (all when none) back to their
// branch as committed; what it throws away is kept under
// refs/foreman/discarded/ (wiki/product/architecture/sandboxes-and-git.md#backups).
func (t tool) discard(ctx context.Context, asked []string) agentlink.Result {
	repos := t.worktrees()
	if len(repos) == 0 {
		return teamtools.Refusal("no_repos", "you have no worktree in this project")
	}
	if len(asked) > 0 {
		var chosen []repo
		for _, name := range asked {
			name = strings.TrimSpace(name)
			i := slices.IndexFunc(repos, func(r repo) bool { return r.name == name })
			if res, ok := t.leftOut(name); !ok {
				return res
			}
			if i < 0 {
				return teamtools.Refusal("unknown_repo", "%q isn't one of your repos: yours are %s", name, names(repos))
			}
			if slices.Contains(chosen, repos[i]) {
				return teamtools.Refusal("repeated_repo", "%s is named twice", name)
			}
			chosen = append(chosen, repos[i])
		}
		repos = chosen
	}
	// Checked in every repo first, so a discard never stops halfway.
	var merging []string
	for _, r := range repos {
		if m, err := t.w.Git.Merging(ctx, r.dir); err != nil {
			return gitError(err)
		} else if m {
			merging = append(merging, r.name)
		}
	}
	if len(merging) > 0 {
		return teamtools.Refusal("merge_under_way", "a merge is under way in %s: abort_merge() first", strings.Join(merging, ", "))
	}
	at := t.w.Now()
	var done []string
	for _, r := range repos {
		branch, _ := t.w.Git.Branch(ctx, r.dir)
		saved, err := t.w.Git.Discard(ctx, r.dir, git.BackupRef("discarded", at, t.c.Instance.AgentID+"/"+r.name))
		if err != nil {
			return gitError(fmt.Errorf("%s: %w", r.name, err))
		}
		if saved {
			done = append(done, r.name)
			t.act.Repos = append(t.act.Repos, store.ActionRepo{Repo: r.name, Branch: branch})
			t.w.pruneBackups(ctx, r.dir)
		}
	}
	if len(done) == 0 {
		return agentlink.Result{Text: fmt.Sprintf("Nothing to discard in %s: it's as committed.", names(repos))}
	}
	return agentlink.Result{Text: fmt.Sprintf("Discarded what wasn't committed in %s: back to the branch as committed. Foreman kept a copy.", strings.Join(done, ", ")) + t.synced(ctx, repos)}
}

// setSubmodule puts a submodule of one of the caller's worktrees on ref
// (adding it from url first), committed on its branch, or staged during a
// merge (wiki/product/architecture/sandboxes-and-git.md#submodules).
func (t tool) setSubmodule(ctx context.Context, name, path, ref, url string) agentlink.Result {
	if res, ok := t.leftOut(name); !ok {
		return res
	}
	i := slices.IndexFunc(t.project.Repos, func(r home.Repo) bool { return r.ID == name })
	switch {
	case i < 0:
		var all []string
		for _, r := range t.project.Repos {
			all = append(all, r.ID)
		}
		return teamtools.Refusal("unknown_repo", "%q isn't one of your code repos: yours are %s", name, strings.Join(all, ", "))
	case path == "" || ref == "":
		return teamtools.Refusal("empty", "give the submodule's path and the ref to put it on")
	}
	// Committed on the caller's branch: never while idle. A repo not open
	// opens on that branch.
	into := t.current(ctx)
	if into == "" {
		return teamtools.Refusal("no_branch", "you're on no branch (idle): switch(<topic>) first, then set the submodule")
	}
	r := repo{name, filepath.Join(t.sandbox(), name)}
	if slices.ContainsFunc(t.unopened(), func(u home.Repo) bool { return u.ID == name }) {
		var err error
		if r, err = t.open(ctx, t.project.Repos[i], into); err != nil {
			return t.openError(err)
		}
	} else if res, ok := t.idle(ctx, []repo{r}, "set the submodule"); !ok {
		return res
	}
	message := fmt.Sprintf("Move submodule %s to %s", path, ref)
	if url != "" {
		message = fmt.Sprintf("Add submodule %s at %s (%s)", path, ref, url)
	}
	sha, err := t.w.Git.SetSubmodule(ctx, r.dir, path, ref, url, message, t.author())
	if errors.Is(err, git.ErrNothingToCommit) {
		return agentlink.Result{Text: fmt.Sprintf("%s was on %s already in %s: what was changed in its files is discarded, nothing to commit.", path, ref, r.name)}
	}
	switch {
	case errors.Is(err, git.ErrBadPath):
		return teamtools.Refusal("bad_path", "%q isn't a path inside %s", path, r.name)
	case errors.Is(err, git.ErrNotSubmodule):
		return teamtools.Refusal("not_a_submodule", "%s isn't a submodule of %s: give its url to add one", path, r.name)
	case errors.Is(err, git.ErrSubmoduleExists):
		return teamtools.Refusal("path_taken", "%s already holds something in %s: leave out url to move a submodule there", path, r.name)
	case errors.Is(err, git.ErrGitmodulesChanged):
		return teamtools.Refusal("uncommitted_changes", "%s's .gitmodules has changes not committed: commit or discard them first", r.name)
	case errors.Is(err, git.ErrBadURL):
		return teamtools.Refusal("bad_url", "%v", err)
	case errors.Is(err, git.ErrUnknownRef):
		return teamtools.Refusal("unknown_ref", "%s's repo has no branch, tag or commit %q", path, ref)
	case errors.Is(err, git.ErrNeedsCredentials):
		return teamtools.Refusal("needs_credentials", "%s needs credentials, and Foreman fetches without the CEO's: ask the CEO to add it", path)
	case err != nil:
		return gitError(fmt.Errorf("%s: %w", r.name, err))
	}
	branch, _ := t.w.Git.Branch(ctx, r.dir)
	t.act.Branch = branch
	t.act.Repos = append(t.act.Repos, store.ActionRepo{Repo: r.name, Branch: branch, Message: message, Commit: sha})
	text := fmt.Sprintf("Committed in %s (%s, %.8s): %s.", r.name, branch, sha, message)
	if sha == "" {
		text = fmt.Sprintf("%s is on %s in %s: commit %s to finish the merge.", path, ref, r.name, r.name)
	}
	// Its own submodules, when the project wants them.
	return agentlink.Result{Text: text + t.synced(ctx, []repo{r})}
}
