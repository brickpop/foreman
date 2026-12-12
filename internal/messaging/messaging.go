// Package messaging is the Messaging block (wiki/product/architecture/building-blocks.md#6-messaging-messaging):
// the team tools that carry messages between the agents of one project, every
// one in a topic (post, read, topics), and their delivery: one plain line per
// message typed into each tagged agent's session when it is idle, the post
// itself read with read (wiki/product/architecture/protocol.md#messages).
package messaging

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/brickpop/foreman/internal/agentlink"
	"github.com/brickpop/foreman/internal/events"
	"github.com/brickpop/foreman/internal/home"
	"github.com/brickpop/foreman/internal/store"
	"github.com/brickpop/foreman/internal/teamtools"
)

// Config is the team files and projects, as loaded.
type Config interface {
	Team(id string) (home.Team, error)
	Project(id string) (home.Project, error)
}

// Sessions is what Messaging needs of the instance manager.
type Sessions interface {
	// Wake starts an asleep instance; any other is left as it is.
	Wake(ctx context.Context, id string) error
	// Type writes into an instance's terminal, as if typed.
	Type(id string, p []byte) error
	// Newline is the keystroke that starts a new line in the instance's
	// harness without sending.
	Newline(id string) string
}

// Deps are the blocks Messaging is assembled from.
type Deps struct {
	Messages    store.Messages
	Topics      store.Topics
	Instances   store.Instances
	Deployments store.Deployments
	Config      Config
	Sessions    Sessions
	Publish     func(events.Event)
	// Artifact says whether ref is a link a post may carry in the project: a
	// branch one of its repos has, or an entry of its wiki. nil: none is.
	Artifact func(ctx context.Context, project, ref string) bool
	// Delivered hears each message typed into a tagged agent's session
	// (Workflow: a hand-off's work item moves to "lead reviewing"). May be nil.
	Delivered func(ctx context.Context, msg store.Message)
	// Pause is how long to wait between typing a delivery and pressing Enter,
	// so the harness doesn't take the Enter as part of a paste.
	Pause time.Duration
	// Hold is how long messages wait on the CEO's draft, counted only while
	// the CEO isn't typing (Quiet since the last key); Tick is the countdown's
	// step. Zero means the defaults: 20 s, 5 s (so the CEO isn't rushed), 250 ms.
	Hold, Quiet, Tick time.Duration
	// Retry is how often Run tries what waits again (Sweep). Zero: a minute.
	Retry time.Duration
	// Blocked is why agents can't start now (Podman away, Foreman restoring
	// them), nil when they can: Run skips its sweep meanwhile, since the
	// sweep when they can again covers it. nil: never blocked.
	Blocked func() error
}

// Messenger serves the messaging tools and delivers their messages.
type Messenger struct {
	Deps
	delivering sync.Mutex // one delivery at a time: a line is never typed into another
	mu         sync.Mutex // guards drafts
	drafts     map[string]*draft
}

// New returns a messenger.
func New(d Deps) *Messenger {
	if d.Hold == 0 {
		d.Hold = 20 * time.Second
	}
	if d.Quiet == 0 {
		d.Quiet = 5 * time.Second
	}
	if d.Tick == 0 {
		d.Tick = 250 * time.Millisecond
	}
	if d.Retry == 0 {
		d.Retry = time.Minute
	}
	return &Messenger{Deps: d, drafts: map[string]*draft{}}
}

func (m *Messenger) now() time.Time { return time.Now() }

var _ teamtools.Block = (*Messenger)(nil)

var definitions = []agentlink.Tool{
	{Name: "post", Description: "Post in a topic: work for a teammate (tag them), the answer to your tags there (an answer needs no tag), or a finding. " +
		"At most 4,000 characters, no longer than it needs: put the whole answer in it, and link the wiki or a branch only for documents. You post where you're tagged and haven't answered, in any card's topic, in your DMs (dm:<a>+<b>), or in a topic you open, <your-id>:<slug>.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{` +
			`"topic":{"type":"string","description":"The topic's name: a card's slug, <opener>:<slug>, or dm:<a>+<b> (two agent ids, sorted)"},` +
			`"text":{"type":"string","description":"The post: the whole answer, finding or request, in Markdown (shown formatted: use lists, code and tables where they help)"},` +
			`"tags":{"type":"array","items":{"type":"string"},"description":"Teammates (names or ids) who must act on it; each answers in the topic. Tagging the author of a post you answer only mentions them: nothing waits on them"},` +
			`"back":{"type":"integer","minimum":0,"maximum":10,"description":"How many posts before this one its readers need (0 when it stands alone)"},` +
			`"artifact":{"type":"string","description":"Optional: a branch or a wiki path with the work"}},` +
			`"required":["topic","text"]}`)},
	{Name: "read", Description: "Read posts: read(\"#1234\") is that post, with back: N the N before it too; read(topic) is its newest post (back: N as well); " +
		"read(topic, since: \"mine\") is what came after your own last post there.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{` +
			`"target":{"type":"string","description":"A post, #1234, or a topic's name"},` +
			`"back":{"type":"integer","minimum":0,"description":"How many posts before it to read too"},` +
			`"since":{"type":"string","enum":["mine"],"description":"With a topic: the posts after your own last one"}},` +
			`"required":["target"]}`)},
	{Name: "topics", Description: "List the topics you can read, most recent first: each one's last post and the tags waiting on you there.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{}}`)},
}

// Tools implements teamtools.Block.
func (m *Messenger) Tools() []agentlink.Tool { return definitions }

// Call implements teamtools.Block.
func (m *Messenger) Call(ctx context.Context, c teamtools.Caller, name string, args json.RawMessage) agentlink.Result {
	var a struct {
		Topic    string   `json:"topic"`
		Text     string   `json:"text"`
		Tags     []string `json:"tags"`
		Back     *int     `json:"back"`
		Artifact string   `json:"artifact"`
		Target   string   `json:"target"`
		Since    string   `json:"since"`
	}
	if res, ok := teamtools.Args(args, &a); !ok {
		return res
	}
	switch name {
	case "post":
		return m.post(ctx, c, strings.TrimSpace(a.Topic), a.Text, a.Tags, a.Back, strings.TrimSpace(a.Artifact))
	case "read":
		return m.read(ctx, c, strings.TrimSpace(a.Target), a.Back, strings.TrimSpace(a.Since))
	default: // topics
		return m.topics(ctx, c)
	}
}

// Send stores a message with its tags, tells the UI (topic.post), then
// delivers it to each tagged agent when it is idle.
func (m *Messenger) Send(ctx context.Context, n store.NewMessage) (store.Message, error) {
	msg, err := m.Messages.Add(ctx, n)
	if err != nil {
		return msg, err
	}
	m.publishPost(ctx, msg)
	for _, t := range msg.Tags {
		go m.Deliver(t.Instance)
	}
	return msg, nil
}

// Deliver gives an instance what waits for it in its deployment, if it is
// idle: everything queued, one line each, in one turn. An asleep instance is
// woken first; its messages follow once it is idle.
func (m *Messenger) Deliver(id string) {
	m.delivering.Lock()
	defer m.delivering.Unlock()
	ctx := context.Background()
	inst, err := m.Instances.Get(ctx, id)
	if err != nil {
		return
	}
	queued, err := m.Messages.Queued(ctx, inst.DeploymentID, id)
	if err != nil {
		return
	}
	if len(queued) == 0 {
		m.recount(id, 0) // they went another way (expired): the notice goes
		return
	}
	switch inst.Status {
	case "asleep":
		if err := m.Sessions.Wake(ctx, id); err != nil {
			slog.Warn("waking for a message", "instance", id, "err", err)
		}
		return
	case "idle":
	default:
		m.recount(id, len(queued))
		return // its next idle brings them
	}
	dep, err := m.Deployments.Get(ctx, inst.DeploymentID)
	if err != nil {
		return
	}
	team, err := m.Config.Team(dep.TeamID)
	if err != nil {
		return
	}
	// The CEO is writing in its prompt: the messages wait, unless the
	// countdown ran out, when they go after the draft, marked as unfinished.
	wait, after := m.hold(id, len(queued))
	if wait {
		return
	}
	lines := m.deliveryLines(ctx, team, id, queued)
	if after {
		lines = append([]string{"", "", "---", "", draftNote, ""}, lines...)
	}
	ids := make([]int64, len(queued))
	for i, msg := range queued {
		ids[i] = msg.ID
	}
	// Marked first, so a second idle while this is typed finds nothing to send.
	if err := m.Messages.SetState(ctx, id, ids, store.MessageDelivered, ""); err != nil {
		return
	}
	if err := m.typeLines(id, lines); err != nil {
		slog.Warn("delivering", "instance", id, "err", err)
		_ = m.Messages.SetState(ctx, id, ids, store.MessageQueued, "")
		return
	}
	m.forget(id) // the prompt was sent: a draft before the delivery went with it
	// Typed: an older post's tag that one of these waits on instead ends.
	if err := m.Messages.Supersede(ctx, id); err != nil {
		slog.Warn("delivering: superseding older tags", "instance", id, "err", err)
	}
	for _, msg := range queued {
		if got, err := m.Messages.Get(ctx, msg.ID); err == nil && m.Delivered != nil {
			m.Delivered(ctx, got)
		}
	}
}

// typeLines types lines into an instance's prompt, joined by its harness's
// newline keystroke, then sends them with Enter. Each newline and the Enter
// come after a pause, typed on their own, so the harness takes them as keys,
// not as part of a paste.
func (m *Messenger) typeLines(id string, lines []string) error {
	for i, line := range lines {
		if line != "" {
			if err := m.Sessions.Type(id, []byte(line)); err != nil {
				return err
			}
		}
		if i < len(lines)-1 {
			time.Sleep(m.Pause)
			if err := m.Sessions.Type(id, []byte(m.Sessions.Newline(id))); err != nil {
				return err
			}
		}
	}
	time.Sleep(m.Pause)
	return m.Sessions.Type(id, []byte("\r"))
}

// splitLines is text as lines, whatever its line endings.
func splitLines(text string) []string {
	return strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
}

// StatusChanged hears every instance status: an idle one gets its messages,
// and one that went to sleep (a clean exit) with messages waiting is woken
// for them. A stopped one isn't: its messages wait for the CEO's Start again.
func (m *Messenger) StatusChanged(id, status string) {
	switch status {
	case "starting", "stopped", "asleep", "queued":
		m.forget(id) // a new session starts with an empty prompt
	}
	if status == "idle" || status == "asleep" {
		go m.Deliver(id)
	}
}

// DeploymentStopped expires what still waits in it: tags still to deliver,
// and tags still waiting for an answer.
func (m *Messenger) DeploymentStopped(deployment string) {
	if _, err := m.Messages.Expire(context.Background(), deployment, "deployment_stopped"); err != nil {
		slog.Warn("expiring messages", "deployment", deployment, "err", err)
	}
}

// Sweep delivers to every idle instance with messages waiting, and wakes
// every asleep one: at startup, after the instances are restored, when Podman
// is back, and from Run.
func (m *Messenger) Sweep(ctx context.Context) error {
	deps, err := m.Deployments.List(ctx)
	if err != nil {
		return err
	}
	for _, dep := range deps {
		if dep.Status != store.DeploymentActive {
			continue
		}
		insts, err := m.Instances.List(ctx, dep.ID)
		if err != nil {
			return err
		}
		for _, inst := range insts {
			m.Deliver(inst.ID)
		}
	}
	return nil
}

// Run sweeps every Retry until ctx ends. A message waits on an event (its
// recipient idle, or asleep) that may not come again: a wake that failed
// (Podman away for a moment), a delivery whose typing failed, a read that
// failed. Each is tried again here, at most Retry later.
func (m *Messenger) Run(ctx context.Context) {
	tick := time.NewTicker(m.Retry)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if m.Blocked != nil && m.Blocked() != nil {
				continue
			}
			if err := m.Sweep(ctx); err != nil {
				slog.Warn("delivering what waits", "err", err)
			}
		}
	}
}

// nameOf is how an instance or a sender is named to agents.
func nameOf(team home.Team, instance string) string {
	switch instance {
	case store.FromForeman:
		return "Foreman"
	case store.FromCEO:
		return "the CEO"
	}
	agent, _, _ := strings.Cut(instance, "@")
	if soul, ok := team.Config.Agents[agent]; ok {
		return soul.Name
	}
	return agent
}
