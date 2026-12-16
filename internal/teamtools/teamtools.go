// Package teamtools is the team-tools router
// (wiki/product/architecture/team-tools.md): it serves each instance exactly
// the tools its role is offered (prompt.Offered, which the session prompt
// describes too), knows the caller only from its token, and hands each call
// to the block that owns the tool (Messaging, Workflow).
package teamtools

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/brickpop/foreman/internal/agentlink"
	"github.com/brickpop/foreman/internal/home"
	"github.com/brickpop/foreman/internal/prompt"
	"github.com/brickpop/foreman/internal/store"
)

// Caller is who calls a tool: its instance, deployment and team.
type Caller struct {
	Instance   store.Instance
	Deployment store.Deployment
	Team       home.Team
	Lead       bool
}

// Block serves some of the team tools.
type Block interface {
	// Tools are its tools, as the harness sees them.
	Tools() []agentlink.Tool
	// Call runs one of its tools for a caller of an active deployment that
	// is offered it.
	Call(ctx context.Context, c Caller, name string, args json.RawMessage) agentlink.Result
}

// Config is the team files and projects, as loaded.
type Config interface {
	Team(id string) (home.Team, error)
	Project(id string) (home.Project, error)
}

// Router serves the team tools of every block.
type Router struct {
	Instances   store.Instances
	Deployments store.Deployments
	Config      Config
	Blocks      []Block
}

var _ agentlink.Tools = (*Router)(nil)

// MaxBody caps the text an agent sends to a teammate (a request, an output, a
// summary): it lands in their conversation, so longer work belongs in a branch
// or a wiki entry, named.
const MaxBody = 8000

// MaxTitle caps a title (a contribution's, a request's, a merge request's):
// one line a list shows whole. The rest goes in a body.
const MaxTitle = 120

// BadTitle says whether a title isn't one line of at most MaxTitle characters.
func BadTitle(title string) bool {
	return TooLong(title, MaxTitle) || strings.ContainsAny(title, "\r\n")
}

// MaxContribution caps a contribution's body: it becomes a wiki file, not a
// terminal line, so a whole design record fits.
const MaxContribution = 32000

// TooLong says whether s is over max characters (not bytes: "→" is one).
func TooLong(s string, limit int) bool { return utf8.RuneCountInString(s) > limit }

// Cut is s at most limit characters long, ending in "…" when it was cut.
func Cut(s string, limit int) string {
	if r := []rune(s); len(r) > limit {
		return strings.TrimSpace(string(r[:limit-1])) + "…"
	}
	return s
}

// Refusal is a tool error the agent reads: a code, then what to do.
func Refusal(code, format string, a ...any) agentlink.Result {
	return agentlink.Result{Text: code + ": " + fmt.Sprintf(format, a...), Error: true}
}

// List implements agentlink.Tools: the tools the instance's role is offered,
// in prompt.Offered's order.
func (r *Router) List(instance string) []agentlink.Tool {
	c, err := r.caller(context.Background(), instance)
	if err != nil {
		return nil
	}
	var tools []agentlink.Tool
	for _, name := range r.offered(c) {
		if t, _, ok := r.find(name); ok {
			tools = append(tools, t)
		}
	}
	return tools
}

// offered are the tools the caller gets: its role's, those needing a code
// repo only while its project has one agents can use.
func (r *Router) offered(c Caller) []string {
	p, err := r.Config.Project(c.Deployment.ProjectID)
	return prompt.Offered(c.Lead, err != nil || len(p.Usable().Repos) > 0)
}

// Call implements agentlink.Tools.
func (r *Router) Call(ctx context.Context, instance, name string, args json.RawMessage) agentlink.Result {
	c, err := r.caller(ctx, instance)
	if err != nil {
		return Refusal("unknown_caller", "%v", err)
	}
	tool, block, ok := r.find(name)
	if !ok || !slices.Contains(r.offered(c), name) {
		return Refusal("unknown_tool", "%q isn't one of your tools", name)
	}
	if c.Deployment.Status != store.DeploymentActive {
		return Refusal("deployment_stopped", "this deployment was stopped")
	}
	if len(args) == 0 {
		args = json.RawMessage("{}")
	}
	if res, ok := fitsSchema(tool, args); !ok {
		return res
	}
	return block.Call(ctx, c, name, args)
}

func (r *Router) find(name string) (agentlink.Tool, Block, bool) {
	for _, b := range r.Blocks {
		for _, t := range b.Tools() {
			if t.Name == name {
				return t, b, true
			}
		}
	}
	return agentlink.Tool{}, nil, false
}

func (r *Router) caller(ctx context.Context, instance string) (Caller, error) {
	inst, err := r.Instances.Get(ctx, instance)
	if err != nil {
		return Caller{}, err
	}
	dep, err := r.Deployments.Get(ctx, inst.DeploymentID)
	if err != nil {
		return Caller{}, err
	}
	team, err := r.Config.Team(dep.TeamID)
	if err != nil {
		return Caller{}, err
	}
	return Caller{Instance: inst, Deployment: dep, Team: team, Lead: inst.AgentID == team.Config.Lead}, nil
}

// fitsSchema refuses arguments the tool doesn't take, naming those it does. A
// harness loads the tool list when its session starts and keeps it, so a
// session that outlived a Foreman update calls with the old arguments
// (2026-11-04: escalate's summary, renamed title): told the current ones, the
// agent calls again without a restart. Only the top level is checked; the
// blocks check the values.
func fitsSchema(tool agentlink.Tool, args json.RawMessage) (agentlink.Result, bool) {
	var schema struct {
		Properties map[string]json.RawMessage `json:"properties"`
		Required   []string                   `json:"required"`
	}
	var given map[string]json.RawMessage
	if json.Unmarshal(tool.InputSchema, &schema) != nil || schema.Properties == nil || json.Unmarshal(args, &given) != nil {
		return agentlink.Result{}, true
	}
	var unknown []string
	for k := range given {
		if _, ok := schema.Properties[k]; !ok {
			unknown = append(unknown, k)
		}
	}
	if len(unknown) == 0 {
		return agentlink.Result{}, true
	}
	slices.Sort(unknown)
	var takes []string
	for k := range schema.Properties {
		if slices.Contains(schema.Required, k) {
			k += " (required)"
		}
		takes = append(takes, k)
	}
	slices.Sort(takes)
	if len(takes) == 0 {
		takes = []string{"nothing"}
	}
	return Refusal("unknown_arguments", "%s doesn't take %s. It takes: %s. Your tool list may be older than Foreman's (it changed since your session started): call it again with these.",
		tool.Name, strings.Join(unknown, ", "), strings.Join(takes, ", ")), false
}

// Args decodes a tool's arguments, or says why it can't.
func Args(args json.RawMessage, into any) (agentlink.Result, bool) {
	if err := json.Unmarshal(args, into); err != nil {
		return Refusal("bad_arguments", "%v", err), false
	}
	return agentlink.Result{}, true
}

// Teammate resolves a teammate, by id or name, to its instance in the
// caller's deployment, or says why it can't.
func (c Caller) Teammate(teammate string) (string, agentlink.Result, bool) {
	want := strings.TrimSpace(teammate)
	var names []string
	for _, id := range c.Team.Config.Roster() {
		soul := c.Team.Config.Agents[id]
		if strings.EqualFold(want, id) || strings.EqualFold(want, soul.Name) {
			if id == c.Instance.AgentID {
				return "", Refusal("self", "that is you"), false
			}
			return id + "@" + c.Deployment.ProjectID, agentlink.Result{}, true
		}
		if id != c.Instance.AgentID {
			names = append(names, soul.Name)
		}
	}
	return "", Refusal("unknown_teammate", "no %q on this team; your teammates: %s", want, strings.Join(names, ", ")), false
}

// Name is how the caller is named to its teammates.
func (c Caller) Name() string { return c.Team.Config.Agents[c.Instance.AgentID].Name }

// LeadInstance is the instance of the caller's lead.
func (c Caller) LeadInstance() string { return c.Team.Config.Lead + "@" + c.Deployment.ProjectID }
