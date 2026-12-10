package messaging

import (
	"context"
	"errors"
	"path"
	"strings"

	"github.com/brickpop/foreman/internal/agentlink"
	"github.com/brickpop/foreman/internal/store"
	"github.com/brickpop/foreman/internal/teamtools"
)

// An agent sees its project's card, free and foreman topics, and the DMs it
// is in, of its own deployment: not its teammates' DMs, the lead's included.
// It finds names and posts only within that view.

// inView says whether the caller sees topic t.
func inView(c teamtools.Caller, t store.Topic) bool {
	if t.ProjectID != c.Deployment.ProjectID {
		return false
	}
	if t.Kind == store.TopicDM {
		return t.DeploymentID == c.Deployment.ID && (t.MemberA == c.Instance.ID || t.MemberB == c.Instance.ID)
	}
	return true
}

// find is the topic named name in the caller's view: store.ErrNotFound when
// there is none, or the caller doesn't see it.
func (m *Messenger) find(ctx context.Context, c teamtools.Caller, name string) (store.Topic, error) {
	deployment := ""
	if strings.HasPrefix(name, "dm:") {
		deployment = c.Deployment.ID
	}
	t, err := m.Topics.ByName(ctx, c.Deployment.ProjectID, deployment, name)
	if err != nil {
		return store.Topic{}, err
	}
	if !inView(c, t) {
		return store.Topic{}, store.ErrNotFound
	}
	return t, nil
}

// opening is the topic the caller opens by posting to name, a name no topic
// has: a DM of its own (dm:<a>+<b>), a topic of its own (<own-id>:<slug>), or,
// for the lead, a card's (its slug, the card in the backlog). Anything else
// is refused, saying why.
func (m *Messenger) opening(ctx context.Context, c teamtools.Caller, name string) (*store.Topic, agentlink.Result, bool) {
	me, project := c.Instance.AgentID, c.Deployment.ProjectID
	topic := &store.Topic{ProjectID: project, Name: name, OpenedBy: c.Instance.ID}
	switch {
	case name == store.TopicForeman:
		return nil, teamtools.Refusal("not_allowed", "foreman is Foreman's: no one posts in it"), false
	case strings.HasPrefix(name, "dm:"):
		a, b, ok := strings.Cut(strings.TrimPrefix(name, "dm:"), "+")
		if !ok || a == "" || b == "" || strings.Contains(b, "+") {
			return nil, teamtools.Refusal("bad_name", "a DM is dm:<a>+<b>: two agent ids, sorted"), false
		}
		if a == me || b == me {
			other := a
			if a == me {
				other = b
			}
			if _, ok := c.Team.Config.Agents[other]; !ok || other == me {
				return nil, teamtools.Refusal("bad_name", "%s isn't a teammate of yours", other), false
			}
		}
		if a > b {
			return nil, teamtools.Refusal("bad_name", "a DM names its two agents sorted: dm:%s+%s", b, a), false
		}
		if a != me && b != me {
			return nil, unknownTopic(name), false
		}
		topic.Kind, topic.DeploymentID = store.TopicDM, c.Deployment.ID
		topic.MemberA, topic.MemberB = a+"@"+project, b+"@"+project
		return topic, agentlink.Result{}, true
	case strings.Contains(name, ":"):
		prefix, slug, _ := strings.Cut(name, ":")
		if prefix != me {
			return nil, teamtools.Refusal("not_allowed", "you open topics as %s:<slug>, yours", me), false
		}
		if !validSlug(slug) {
			return nil, badName(), false
		}
		topic.Kind = store.TopicFree
		return topic, agentlink.Result{}, true
	}
	if !validSlug(name) {
		return nil, badName(), false
	}
	if !c.Lead {
		return nil, teamtools.Refusal("not_allowed", "a card's topic is opened by your lead: post in your DM with them, or open %s:<slug>", me), false
	}
	if !m.cardExists(project, name) {
		return nil, unknownTopic(name), false
	}
	topic.Kind = store.TopicCard
	return topic, agentlink.Result{}, true
}

func badName() agentlink.Result {
	return teamtools.Refusal("bad_name", "a topic is a card's slug, <your-id>:<slug> or dm:<a>+<b>; a slug is lowercase letters and digits, single hyphens between them, at most %d characters", maxSlug)
}

func unknownTopic(name string) agentlink.Result {
	return teamtools.Refusal("unknown_topic", "no topic %s that you can read", name)
}

// cardExists says whether the project's backlog has the card slug, or had it
// (archived).
func (m *Messenger) cardExists(project, slug string) bool {
	root, err := m.hq(project)
	if err != nil {
		return false
	}
	defer root.Close()
	return findCard(root, slug) != ""
}

// cardSlug is the card a reference names (its slug, or its path in the
// wiki, backlog/<slug>.md); "" when it names none.
func cardSlug(ref string) string {
	ref = strings.TrimPrefix(strings.TrimSpace(ref), "/")
	if dir, file := path.Split(ref); strings.HasSuffix(file, ".md") && (dir == "backlog/" || dir == "backlog/archive/") {
		ref = strings.TrimSuffix(file, ".md")
	}
	if !validSlug(ref) {
		return ""
	}
	return ref
}

// sendOpening sends n, whose topic is open (opened by another message
// meanwhile) or to open: on a race for its name, the topic is looked up and
// the message sent there; a topic found but deleted since is opened again.
func (m *Messenger) sendOpening(ctx context.Context, n store.NewMessage) (store.Message, error) {
	if n.Open != nil {
		if t, err := m.Topics.ByName(ctx, n.Open.ProjectID, n.Open.DeploymentID, n.Open.Name); err == nil {
			found := n
			found.Open, found.TopicID = nil, t.ID
			msg, err := m.Send(ctx, found)
			if !errors.Is(err, store.ErrNotFound) {
				return msg, err
			}
		}
	}
	msg, err := m.Send(ctx, n)
	if errors.Is(err, store.ErrExists) && n.Open != nil {
		t, lookup := m.Topics.ByName(ctx, n.Open.ProjectID, n.Open.DeploymentID, n.Open.Name)
		if lookup != nil {
			return msg, err
		}
		n.Open, n.TopicID = nil, t.ID
		return m.Send(ctx, n)
	}
	return msg, err
}
