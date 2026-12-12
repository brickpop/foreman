package messaging

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/brickpop/foreman/internal/agentlink"
	"github.com/brickpop/foreman/internal/store"
	"github.com/brickpop/foreman/internal/teamtools"
)

// post is the post tool (wiki/product/architecture/team-tools.md): one rule
// for where a member writes, a topic where it is tagged and hasn't answered,
// any card's topic, a DM of its own, or a topic it opens; the lead writes in
// any topic it sees but foreman. Its tags wait for an answer, but for a tag
// of an author it answers, a mention; its post answers its own waiting tags
// there, and reaches their authors.
func (m *Messenger) post(ctx context.Context, c teamtools.Caller, name, text string, tagged []string, backArg *int, artifact string) agentlink.Result {
	back := 0
	if backArg != nil {
		back = *backArg
	}
	switch {
	case strings.TrimSpace(text) == "":
		return teamtools.Refusal("bad_args", "give the post's text")
	case teamtools.TooLong(text, MaxPost):
		return teamtools.Refusal("too_long", "a post is at most %s characters: keep to what the reader needs, and link the wiki or a branch for documents", thousands(MaxPost))
	case HasControl(text):
		return teamtools.Refusal("bad_args", "a post holds no control characters: only line breaks and tabs")
	case back < 0 || back > MaxBack:
		return teamtools.Refusal("bad_args", "back is 0 to %d: how many posts before this one its readers need", MaxBack)
	case artifact != "" && (m.Artifact == nil || !m.Artifact(ctx, c.Deployment.ProjectID, artifact)):
		return teamtools.Refusal("bad_artifact", "%s is no branch of your repos and no entry of the wiki", artifact)
	}
	var tags []store.Tag
	for _, who := range tagged {
		instance, res, ok := c.Teammate(who)
		if !ok {
			return res
		}
		if !slices.ContainsFunc(tags, func(t store.Tag) bool { return t.Instance == instance }) {
			tags = append(tags, store.Tag{Instance: instance, Waits: true})
		}
	}
	topic, err := m.find(ctx, c, name)
	var open *store.Topic
	switch {
	case errors.Is(err, store.ErrNotFound):
		var res agentlink.Result
		var ok bool
		if open, res, ok = m.opening(ctx, c, name); !ok {
			return res
		}
		topic = *open
	case err != nil:
		return teamtools.Refusal("internal", "%v", err)
	}
	waiting, err := m.waitingIn(ctx, c, topic.ID)
	if err != nil {
		return teamtools.Refusal("internal", "%v", err)
	}
	if open == nil {
		if res, ok := mayPost(c, topic, len(waiting) > 0); !ok {
			return res
		}
	}
	mentionAskers(tags, waiting)
	if topic.Kind == store.TopicDM {
		// Nobody else can read a DM: a tag of a third agent would wait forever.
		for _, t := range tags {
			if t.Instance != topic.MemberA && t.Instance != topic.MemberB {
				return teamtools.Refusal("not_allowed", "a DM tags only its two agents: %s isn't in %s", nameOf(c.Team, t.Instance), topic.Name)
			}
		}
	}
	switch {
	case topic.Kind == store.TopicDM && len(tags) == 0 && len(waiting) == 0:
		// A DM tags the other agent, unless the post is an answer there.
		other := topic.MemberA
		if other == c.Instance.ID {
			other = topic.MemberB
		}
		tags = append(tags, store.Tag{Instance: other, Waits: true})
	case open != nil && topic.Kind == store.TopicFree && !c.Lead:
		// A member's own topic is for its lead to see.
		if lead := c.LeadInstance(); !slices.ContainsFunc(tags, func(t store.Tag) bool { return t.Instance == lead }) {
			tags = append(tags, store.Tag{Instance: lead, Waits: true})
		}
	}
	msg, err := m.Send(ctx, store.NewMessage{Message: store.Message{DeploymentID: c.Deployment.ID, TopicID: topic.ID, From: c.Instance.ID,
		Kind: "post", Body: text, Back: back, Artifact: artifact, Tags: tags}, Open: open})
	if errors.Is(err, store.ErrExists) {
		return teamtools.Refusal("exists", "%s was opened meanwhile: post there again", name)
	}
	if errors.Is(err, store.ErrNotFound) { // deleted since it was found
		return unknownTopic(name)
	}
	if err != nil {
		return teamtools.Refusal("internal", "%v", err)
	}
	return agentlink.Result{Text: fmt.Sprintf("#%d posted in %s: %s.", msg.ID, topic.Name, reach(c, msg))}
}

// mayPost says whether the caller may post in topic, which exists and it
// sees; waiting says it has tags waiting there. Any card's topic is open to
// every member: who posts there is the lead's to manage (the CEO, 2026-12-12).
func mayPost(c teamtools.Caller, topic store.Topic, waiting bool) (agentlink.Result, bool) {
	switch {
	case topic.Kind == store.TopicForeman:
		return teamtools.Refusal("not_allowed", "foreman is Foreman's: no one posts in it"), false
	case c.Lead, waiting, topic.Kind == store.TopicDM, topic.Kind == store.TopicCard:
		return agentlink.Result{}, true
	case strings.HasPrefix(topic.Name, c.Instance.AgentID+":"):
		return teamtools.Refusal("exists", "%s exists: you post in it again when you're tagged there; for something new, open another topic", topic.Name), false
	}
	return teamtools.Refusal("not_allowed", "you post in %s only when you're tagged there and haven't answered; "+
		"else in your DMs, or in a topic you open, %s:<slug>", topic.Name, c.Instance.AgentID), false
}

// waitingIn is the messages whose tags wait on the caller's answer in topic,
// oldest first (none for a topic not made yet), from its own deployment.
func (m *Messenger) waitingIn(ctx context.Context, c teamtools.Caller, topic int64) ([]store.Message, error) {
	if topic == 0 {
		return nil, nil
	}
	list, err := m.Messages.Waiting(ctx, c.Deployment.ID, c.Instance.ID)
	var in []store.Message
	for _, msg := range list {
		if msg.TopicID == topic {
			in = append(in, msg)
		}
	}
	return in, err
}

// mentionAskers makes a tag of whoever the post answers a mention: the post
// reaches the asker as any answer does, and nothing waits on them (the CEO,
// 2026-12-09). Tags of anyone else still wait.
func mentionAskers(tags []store.Tag, answered []store.Message) {
	for i := range tags {
		if slices.ContainsFunc(answered, func(msg store.Message) bool { return msg.From == tags[i].Instance }) {
			tags[i].Waits = false
		}
	}
}

// reach says whom a post reaches, and why.
func reach(c teamtools.Caller, msg store.Message) string {
	if len(msg.Tags) == 0 {
		return "it reaches no one, and is there to be read"
	}
	var each []string
	for _, t := range msg.Tags {
		why := "tag"
		if !t.Waits {
			why = "answer"
		}
		each = append(each, fmt.Sprintf("%s (%s)", nameOf(c.Team, t.Instance), why))
	}
	return "it reaches " + strings.Join(each, ", ")
}
