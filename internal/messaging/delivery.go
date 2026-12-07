package messaging

import (
	"context"
	"fmt"
	"strings"

	"github.com/brickpop/foreman/internal/home"
	"github.com/brickpop/foreman/internal/store"
)

// deliveryLines are the lines that deliver messages to the instance id, one
// each (wiki/product/architecture/protocol.md#messages): a post's line names
// it, its topic, its author and why it reaches id, quotes its start, and
// says how to read it, or that the line holds all of it. The CEO's answer to
// an escalation is the CEO's own text, typed in full.
func (m *Messenger) deliveryLines(ctx context.Context, team home.Team, id string, msgs []store.Message) []string {
	names := map[int64]string{}
	var lines []string
	for _, msg := range msgs {
		if msg.Kind == "answer" {
			// The CEO's own text, in full: its lines kept, nothing typed as a key.
			lines = append(lines, strings.Split(clean(msg.Body), "\n")...)
			continue
		}
		if _, ok := names[msg.TopicID]; !ok {
			names[msg.TopicID] = "a topic"
			if t, err := m.Topics.Get(ctx, msg.TopicID); err == nil {
				names[msg.TopicID] = t.Name
			}
		}
		lines = append(lines, deliveryLine(team, id, names[msg.TopicID], msg))
	}
	return lines
}

// deliveryLine is one message's line for the instance id. Everything outside
// the quotes is the server's: the author, why it reaches id, the topic.
func deliveryLine(team home.Team, id, topic string, msg store.Message) string {
	quote, whole := preview(msg.Body)
	// The quote as it is: its double quotes are single already, so it can't end early.
	head := fmt.Sprintf("#%d in %s from %s (%s): \"%s\"", msg.ID, topic, nameOf(team, msg.From), reason(msg, id), quote)
	if msg.Kind == store.KindContribute && msg.Artifact != "" {
		// Its draft holds all of it, to file without a read: a path Foreman
		// wrote, not its author.
		return head + ". Draft: " + msg.Artifact
	}
	if whole && msg.Back == 0 && msg.Artifact == "" {
		return head + " (whole post)"
	}
	return head + ". Read it with " + readHint(msg) + "."
}

// reason is why msg reaches id: a tag on a post, an answer to id's own tag,
// or the message's kind (handoff, contribute, notice).
func reason(msg store.Message, id string) string {
	if msg.Kind != "post" {
		return msg.Kind
	}
	for _, t := range msg.Tags {
		if t.Instance == id && !t.Waits {
			return "answer"
		}
	}
	return "tag"
}

// readHint is the read that gives what msg needs: the post, and the earlier
// posts its sender asked for.
func readHint(msg store.Message) string {
	if msg.Back == 0 {
		return fmt.Sprintf("read(\"#%d\")", msg.ID)
	}
	return fmt.Sprintf("read(\"#%d\", back: %d)", msg.ID, msg.Back)
}
