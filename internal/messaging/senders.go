package messaging

import (
	"context"
	"errors"
	"strings"

	"github.com/brickpop/foreman/internal/agentlink"
	"github.com/brickpop/foreman/internal/store"
	"github.com/brickpop/foreman/internal/teamtools"
)

// What the rest of Foreman sends through Messaging, each into its topic
// (wiki/product/models/team-message.md): Foreman's notices, the CEO's answers
// to escalations, and the handoff and contribute tools' posts.

// Refused is a send the caller isn't allowed: Result is the refusal its tool
// answers with.
type Refused struct{ Result agentlink.Result }

func (r *Refused) Error() string { return r.Result.Text }

// Notify posts a notice from from (Foreman, or the CEO) to the agent to, in
// deployment: in the topic of the card card names (a slug, or a backlog path)
// when there is one, else in the project's foreman topic. It doesn't wait.
func (m *Messenger) Notify(ctx context.Context, deployment, from, to, card, text string) error {
	dep, err := m.Deployments.Get(ctx, deployment)
	if err != nil {
		return err
	}
	open := &store.Topic{ProjectID: dep.ProjectID, Kind: store.TopicForeman, Name: store.TopicForeman, OpenedBy: store.FromForeman}
	if slug := cardSlug(card); slug != "" && m.cardExists(dep.ProjectID, slug) {
		open = &store.Topic{ProjectID: dep.ProjectID, Kind: store.TopicCard, Name: slug, OpenedBy: store.FromForeman}
	}
	_, err = m.sendOpening(ctx, store.NewMessage{Message: store.Message{DeploymentID: deployment, From: from, Kind: "notice", Body: text,
		Tags: []store.Tag{{Instance: to}}}, Open: open})
	return err
}

// Answer delivers the CEO's answer to an escalation (requestID) to the agent
// who asked, in full: the one message with no topic.
func (m *Messenger) Answer(ctx context.Context, deployment, to, requestID, text string) error {
	_, err := m.Send(ctx, store.NewMessage{Message: store.Message{DeploymentID: deployment, From: ceo, Kind: "answer", RequestID: requestID, Body: text,
		Tags: []store.Tag{{Instance: to}}}})
	return err
}

// Handoff posts the caller's hand-off of branch to the agent to: in the
// topic of the card it implements (card, as the work item names it) when
// there is one, else in their DM, made if needed. It may always post there,
// it answers the caller's waiting tags there, and it reaches to without
// waiting.
func (m *Messenger) Handoff(ctx context.Context, c teamtools.Caller, to, card, branch, summary string) (store.Message, error) {
	if teamtools.TooLong(summary, MaxPost) {
		return store.Message{}, &Refused{SummaryTooLong()}
	}
	if HasControl(summary) {
		return store.Message{}, &Refused{teamtools.Refusal("bad_args", "a summary holds no control characters: only line breaks and tabs")}
	}
	project := c.Deployment.ProjectID
	var open *store.Topic
	if slug := cardSlug(card); slug != "" && m.cardExists(project, slug) {
		open = &store.Topic{ProjectID: project, Kind: store.TopicCard, Name: slug, OpenedBy: c.Instance.ID}
	} else {
		open = dmOf(c, to)
	}
	return m.sendOpening(ctx, store.NewMessage{Message: store.Message{DeploymentID: c.Deployment.ID, From: c.Instance.ID, Kind: "handoff",
		Body: summary, Artifact: branch, Tags: []store.Tag{{Instance: to}}}, Open: open})
}

// dmOf is the DM of the caller and the agent to, sorted by agent id (an
// id may hold a hyphen, which sorts before the @ of an instance id).
func dmOf(c teamtools.Caller, to string) *store.Topic {
	a, b := c.Instance.AgentID, strings.Split(to, "@")[0]
	if b < a {
		a, b = b, a
	}
	project := c.Deployment.ProjectID
	return &store.Topic{ProjectID: project, DeploymentID: c.Deployment.ID, Kind: store.TopicDM,
		Name: "dm:" + a + "+" + b, MemberA: a + "@" + project, MemberB: b + "@" + project, OpenedBy: c.Instance.ID}
}

// Contribute posts a member's contribution for its lead: "Contribution:
// <title>" with the draft's path as its link, in topic when one is given
// (where it may post, never a DM: the lead reads it), else in the member's
// own topic for that title, <own-id>:<slug of the title>, opened the first
// time; it may always post there. The topic is checked before write makes
// the draft and gives its path, so a refused contribution leaves nothing. It
// reaches the lead without waiting, and answers no tag: a member tagged in
// topic still answers there with a post, and Contributed says which tag it
// still owes.
func (m *Messenger) Contribute(ctx context.Context, c teamtools.Caller, topic, title string, write func() (string, error)) (Contributed, error) {
	if HasControl(title) {
		return Contributed{}, &Refused{teamtools.Refusal("bad_args", "a title holds no control characters")}
	}
	var out Contributed
	n := store.NewMessage{Message: store.Message{DeploymentID: c.Deployment.ID, From: c.Instance.ID, Kind: store.KindContribute,
		Tags: []store.Tag{{Instance: c.LeadInstance()}}}}
	if topic != "" {
		t, err := m.find(ctx, c, topic)
		if err != nil {
			return Contributed{}, &Refused{unknownTopic(topic)}
		}
		if t.Kind == store.TopicDM {
			return Contributed{}, &Refused{teamtools.Refusal("not_allowed", "a contribution goes where your lead reads it, never in a DM")}
		}
		waiting, err := m.waitingIn(ctx, c, t.ID)
		if err != nil {
			return Contributed{}, err
		}
		if res, ok := mayPost(c, t, len(waiting) > 0); !ok {
			return Contributed{}, &Refused{res}
		}
		n.TopicID, out.Topic = t.ID, t.Name
	} else {
		name := freeName(c.Instance.AgentID, title)
		out.Topic = name
		switch t, err := m.Topics.ByName(ctx, c.Deployment.ProjectID, "", name); {
		case err == nil:
			n.TopicID = t.ID
		case errors.Is(err, store.ErrNotFound):
			n.Open = &store.Topic{ProjectID: c.Deployment.ProjectID, Kind: store.TopicFree, Name: name, Title: title, OpenedBy: c.Instance.ID}
		default:
			return Contributed{}, err
		}
	}
	path, err := write()
	if err != nil {
		return Contributed{}, err
	}
	// The draft's path is the link, read by agents; the text, which the CEO
	// sees too, names only the title: nothing in Foreman opens the draft.
	n.Body, n.Artifact = "Contribution: "+title, path
	msg, err := m.sendOpening(ctx, n)
	if err != nil {
		return Contributed{}, err
	}
	out.Message = msg
	// Filed and posted: no error from here on, so the author never files it
	// twice. A tag owed that can't be read leaves Owes at 0.
	if waiting, err := m.waitingIn(ctx, c, msg.TopicID); err == nil && len(waiting) > 0 {
		out.Owes = waiting[0].ID
	}
	return out, nil
}

// Contributed is a contribution as posted: its message, its topic's name, and
// the oldest message whose tag its author still owes an answer there (0:
// none), which the contribution didn't answer.
type Contributed struct {
	store.Message
	Topic string
	Owes  int64
}

// SummaryTooLong refuses a handoff summary over MaxPost.
func SummaryTooLong() agentlink.Result {
	return teamtools.Refusal("too_long", "a summary is at most %s characters: link the wiki or the branch for documents", thousands(MaxPost))
}
