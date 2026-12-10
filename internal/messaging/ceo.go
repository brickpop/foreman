package messaging

import (
	"context"
	"errors"
	"os"
	"path"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/brickpop/foreman/internal/events"
	"github.com/brickpop/foreman/internal/home"
	"github.com/brickpop/foreman/internal/store"
	"github.com/brickpop/foreman/internal/teamtools"
)

// The CEO's side of topics (wiki/product/architecture/api.md#topics): what
// the Topics page lists and reads, and the CEO's own topics and posts. A
// topic is looked up within its project: another project's is not found.

// ceo is how the CEO shows as an author, an opener and a reader.
const ceo = store.FromCEO

// invalid is a refusal of the CEO's request (home.ErrInvalid), about field
// ("" for the request as a whole): one full sentence, saying what to do.
func invalid(field, format string, a ...any) error {
	err := home.Refuse(home.ErrInvalid, format, a...)
	if field == "" {
		return err
	}
	return home.OnField(field, err)
}

// taken is the refusal of a topic whose name exists already.
func taken(field string, t store.Topic) error {
	sentence := "A topic named %s exists already: write in it, or pick another title."
	if field == "card" {
		sentence = "The card %s has a topic already: write in it."
	}
	return &TakenError{Err: home.OnField(field, home.Refuse(home.ErrExists, sentence, t.Name)), Topic: t.ID}
}

// TakenError is the refusal of a topic whose name is taken: the topic that
// has it (0 when it can't be found), so the UI can offer to open it.
type TakenError struct {
	Err   error
	Topic int64
}

func (e *TakenError) Error() string { return e.Err.Error() }
func (e *TakenError) Unwrap() error { return e.Err }

// Details is what the API's error adds: the topic, when there is one.
func (e *TakenError) Details() map[string]any {
	if e.Topic == 0 {
		return nil
	}
	return map[string]any{"topic": e.Topic}
}

// ListTopics is the project's card, free and foreman topics, and the DMs of
// one deployment: deployment, or the active one when it is "". The most
// recently active first (activeAt). store.ErrNotFound for an unknown project, or a
// deployment of another project.
func (m *Messenger) ListTopics(ctx context.Context, project, deployment string) ([]Topic, error) {
	dep, err := m.deploymentOf(ctx, project, deployment)
	if err != nil {
		return nil, err
	}
	list, err := m.Topics.List(ctx, project)
	if err != nil {
		return nil, err
	}
	waiting, err := m.waitingByTopic(ctx, dep.ID)
	if err != nil {
		return nil, err
	}
	root, _ := m.hq(project) // no HQ: no card is found
	if root != nil {
		defer root.Close()
	}
	out := []Topic{}
	for _, t := range list {
		if t.Kind == store.TopicDM && t.DeploymentID != dep.ID {
			continue
		}
		out = append(out, apiTopic(t, waiting[t.ID], cardPath(root, t)))
	}
	return out, nil
}

// TopicPosts is a page of a topic's posts, oldest first: the newest, those
// after the post after (from the first post when after is 0), or those just
// before the post before. A nil after and a 0 before are left out.
func (m *Messenger) TopicPosts(ctx context.Context, project string, topic int64, after *int64, before int64) (PostsPage, error) {
	switch {
	case after != nil && before != 0:
		return PostsPage{}, invalid("", "Give after or before, not both.")
	case after != nil && *after < 0 || before < 0:
		return PostsPage{}, invalid("", "After and before are the ids of posts.")
	}
	t, err := m.topicIn(ctx, project, topic)
	if err != nil {
		return PostsPage{}, err
	}
	var list []store.Message
	if after != nil {
		list, err = m.Messages.After(ctx, t.ID, *after, PostsPerPage)
	} else {
		list, err = m.Messages.Posts(ctx, t.ID, before, PostsPerPage)
		slices.Reverse(list)
	}
	if err != nil {
		return PostsPage{}, err
	}
	exists := func(after, before int64) (bool, error) {
		n, err := m.Messages.Count(ctx, t.ID, after, before)
		return n > 0, err
	}
	page := PostsPage{Posts: []Post{}}
	switch {
	case len(list) > 0:
		if page.Older, err = exists(0, list[0].ID); err == nil {
			page.Newer, err = exists(list[len(list)-1].ID, 0)
		}
	case after != nil:
		page.Older, err = exists(0, *after+1)
	case before != 0:
		page.Newer, err = exists(before-1, 0)
	}
	if err != nil {
		return PostsPage{}, err
	}
	teams := map[string]home.Team{}
	for _, msg := range list {
		page.Posts = append(page.Posts, m.apiPost(ctx, teams, msg))
	}
	return page, nil
}

// OpenTopic is the CEO opening a topic, with no post: a free topic,
// ceo:<slug of the title>, or a card's. Its posts go through PostIn. A name
// taken is refused with the topic that has it (TakenError).
func (m *Messenger) OpenTopic(ctx context.Context, project string, n NewTopic) (Topic, error) {
	if _, err := m.Config.Project(project); err != nil {
		return Topic{}, store.ErrNotFound
	}
	title, card := strings.TrimSpace(n.Title), strings.TrimSpace(n.Card)
	open := &store.Topic{ProjectID: project, OpenedBy: ceo}
	field := "title"
	switch {
	case title != "" && card != "":
		return Topic{}, invalid("title", "Give a title or a card, not both.")
	case card != "":
		field = "card"
		if !m.cardExists(project, card) {
			return Topic{}, invalid("card", "There is no card %s in the backlog: it may have moved or been removed.", card)
		}
		open.Kind, open.Name = store.TopicCard, card
	case title == "":
		return Topic{}, invalid("title", "Give the topic a title.")
	case teamtools.TooLong(title, MaxTopicTitle) || strings.ContainsAny(title, "\r\n"):
		return Topic{}, invalid("title", "Keep the title to one line of at most %d characters.", MaxTopicTitle)
	case HasControl(title):
		return Topic{}, invalid("title", "Take the control characters out of the title.")
	default:
		open.Kind, open.Name, open.Title = store.TopicFree, freeName(ceo, title), title
	}
	// A name taken, before or by a race with another opening, is refused
	// with the topic that has it.
	err := m.Topics.Open(ctx, open)
	if errors.Is(err, store.ErrExists) {
		t, err := m.Topics.ByName(ctx, project, "", open.Name)
		if err != nil {
			t = store.Topic{Name: open.Name} // gone since: taken all the same, with no topic to open
		}
		return Topic{}, taken(field, t)
	}
	if err != nil {
		return Topic{}, err
	}
	m.publish("topic.opened", TopicOpenedEvent{ProjectID: project, TopicID: open.ID})
	t, err := m.Topics.Get(ctx, open.ID)
	if err != nil {
		return Topic{}, err
	}
	root, _ := m.hq(project)
	if root != nil {
		defer root.Close()
	}
	return apiTopic(t, nil, cardPath(root, t)), nil
}

// PostIn is the CEO's post in a topic of the project.
func (m *Messenger) PostIn(ctx context.Context, project string, topic int64, n NewPost) (Post, error) {
	t, err := m.topicIn(ctx, project, topic)
	if err != nil {
		return Post{}, err
	}
	if t.Kind == store.TopicForeman {
		// No agent may answer there: a tag would wait forever.
		return Post{}, invalid("", "Foreman's topic only holds its notices: write in another topic.")
	}
	dep, err := m.deploymentOf(ctx, project, "")
	if err != nil {
		return Post{}, err
	}
	tags, err := m.ceoTags(ctx, dep, t, n)
	if err != nil {
		return Post{}, err
	}
	msg, err := m.Send(ctx, store.NewMessage{Message: store.Message{DeploymentID: dep.ID, TopicID: t.ID, From: ceo, Kind: "post", Body: n.Text, Back: n.Back, Tags: tags}})
	if err != nil {
		return Post{}, err
	}
	return m.apiPost(ctx, map[string]home.Team{}, msg), nil
}

// MarkRead moves the CEO's read position in a topic forward to upTo, never
// past its newest post, and tells the UI when it moved.
func (m *Messenger) MarkRead(ctx context.Context, project string, topic, upTo int64) error {
	if upTo <= 0 {
		return invalid("upTo", "Give upTo as the id of a post in the topic.")
	}
	t, err := m.topicIn(ctx, project, topic)
	if err != nil {
		return err
	}
	read, moved, err := m.Topics.MarkRead(ctx, t.ID, upTo)
	if err != nil || !moved {
		return err
	}
	m.publish("topic.read", TopicReadEvent{ProjectID: project, TopicID: t.ID, ReadID: read})
	return nil
}

// StopWaiting ends the CEO's own tag of instance on post, in topic of
// project, while it waits: the tag is stopped, unanswered, and its agent is
// neither woken nor told (a queued one is never delivered). Stopping one that
// is stopped already gives the post as it is. It returns the post.
func (m *Messenger) StopWaiting(ctx context.Context, project string, topic, post int64, instance string) (Post, error) {
	t, err := m.topicIn(ctx, project, topic)
	if err != nil {
		return Post{}, err
	}
	msg, err := m.Messages.Get(ctx, post)
	switch {
	case err != nil:
		return Post{}, err
	case msg.TopicID != t.ID:
		return Post{}, store.ErrNotFound
	case msg.From != ceo:
		return Post{}, invalid("instance", "You can stop waiting only on your own posts.")
	}
	i := slices.IndexFunc(msg.Tags, func(tag store.Tag) bool { return tag.Instance == instance && tag.Waits })
	switch {
	case i < 0:
		return Post{}, invalid("instance", "This post doesn't wait on that agent.")
	case msg.Tags[i].State == store.MessageStopped:
		return m.apiPost(ctx, map[string]home.Team{}, msg), nil
	case !msg.Tags[i].Waiting():
		return Post{}, invalid("instance", "This tag has ended already: there is nothing to stop waiting on.")
	}
	// Never in the middle of a delivery, which has read the tag as queued: it
	// is stopped before that delivery reads it, or after it was typed.
	m.delivering.Lock()
	_, err = m.Messages.StopWaiting(ctx, msg.ID, instance)
	m.delivering.Unlock()
	if err != nil {
		return Post{}, err
	}
	if msg, err = m.Messages.Get(ctx, post); err != nil {
		return Post{}, err
	}
	// What waits for the agent shrank: a notice over the CEO's draft says so.
	if queued, err := m.Messages.Queued(ctx, msg.DeploymentID, instance); err == nil {
		m.recount(instance, len(queued))
	}
	m.publishPost(ctx, msg)
	return m.apiPost(ctx, map[string]home.Team{}, msg), nil
}

// ceoTags checks the CEO's post n in topic t, of the project whose active
// deployment is dep, and returns its tags: each one waits for its agent's
// answer.
func (m *Messenger) ceoTags(ctx context.Context, dep store.Deployment, t store.Topic, n NewPost) ([]store.Tag, error) {
	switch {
	case strings.TrimSpace(n.Text) == "":
		return nil, invalid("text", "Write the post.")
	case teamtools.TooLong(n.Text, MaxPost):
		return nil, invalid("text", "Keep the post to %s characters: link the wiki or a branch for documents.", thousands(MaxPost))
	case HasControl(n.Text):
		return nil, invalid("text", "Take the control characters out of the post: only line breaks and tabs can stay.")
	case n.Back < 0 || n.Back > MaxBack:
		return nil, invalid("back", "Give back from 0 to %d: how many earlier posts its readers need.", MaxBack)
	case len(n.Tags) == 0:
		return nil, invalid("tags", "Tag at least one agent: a post reaches only the agents it tags.")
	case dep.ID == "":
		return nil, invalid("tags", "No team is on the project, so there is no one to tag: deploy a team first.")
	case t.Kind == store.TopicDM && t.DeploymentID != dep.ID:
		return nil, invalid("tags", "This DM belongs to an earlier team, whose agents can't answer: write in a topic of the current team.")
	}
	insts, err := m.Instances.List(ctx, dep.ID)
	if err != nil {
		return nil, err
	}
	team, _ := m.Config.Team(dep.TeamID) // no team file: agents named by their ids
	var tags []store.Tag
	for _, who := range n.Tags {
		switch {
		case !slices.ContainsFunc(insts, func(i store.Instance) bool { return i.ID == who }):
			return nil, invalid("tags", "Tag only agents of the team on the project: %s isn't one.", nameOf(team, who))
		case t.Kind == store.TopicDM && who != t.MemberA && who != t.MemberB:
			return nil, invalid("tags", "%s isn't in this DM: tag %s or %s, its two agents.", nameOf(team, who), nameOf(team, t.MemberA), nameOf(team, t.MemberB))
		case !slices.ContainsFunc(tags, func(tag store.Tag) bool { return tag.Instance == who }):
			tags = append(tags, store.Tag{Instance: who, Waits: true})
		}
	}
	return tags, nil
}

// deploymentOf is the project's deployment id, or its active one when id is
// "" (the zero deployment when no team is on it). store.ErrNotFound for an
// unknown project, or a deployment of another project.
func (m *Messenger) deploymentOf(ctx context.Context, project, id string) (store.Deployment, error) {
	if _, err := m.Config.Project(project); err != nil {
		return store.Deployment{}, store.ErrNotFound
	}
	if id != "" {
		dep, err := m.Deployments.Get(ctx, id)
		if err == nil && dep.ProjectID != project {
			err = store.ErrNotFound
		}
		return dep, err
	}
	deps, err := m.Deployments.List(ctx)
	if err != nil {
		return store.Deployment{}, err
	}
	for _, dep := range deps {
		if dep.ProjectID == project && dep.Status == store.DeploymentActive {
			return dep, nil
		}
	}
	return store.Deployment{}, nil
}

// topicIn is the topic id of the project: store.ErrNotFound when it is
// another project's.
func (m *Messenger) topicIn(ctx context.Context, project string, id int64) (store.Topic, error) {
	t, err := m.Topics.Get(ctx, id)
	if err == nil && t.ProjectID != project {
		return store.Topic{}, store.ErrNotFound
	}
	return t, err
}

// waitingByTopic is the tags of a deployment that wait for an answer, by
// topic.
func (m *Messenger) waitingByTopic(ctx context.Context, deployment string) (map[int64][]TopicWaiting, error) {
	by := map[int64][]TopicWaiting{}
	if deployment == "" {
		return by, nil
	}
	list, err := m.Messages.AllWaiting(ctx, deployment)
	if err != nil {
		return nil, err
	}
	for _, msg := range list {
		for _, tag := range msg.Tags {
			if tag.Waiting() {
				by[msg.TopicID] = append(by[msg.TopicID], TopicWaiting{Instance: tag.Instance, Since: timeText(msg.CreatedAt), MessageID: msg.ID})
			}
		}
	}
	return by, nil
}

// apiTopic is a topic as the API shows it.
func apiTopic(t store.Topic, waiting []TopicWaiting, cardPath string) Topic {
	out := Topic{ID: t.ID, Name: t.Name, Kind: t.Kind, Title: flat(clean(t.Title)), CardPath: cardPath, DeploymentID: t.DeploymentID,
		Members: []string{}, ActiveAt: timeText(t.ActiveAt()), Posts: t.Posts, UnreadForCEO: t.UnreadForCEO, Unread: t.LastOther > t.CEOReadID, ReadID: t.CEOReadID, Waiting: []TopicWaiting{}}
	if t.Kind == store.TopicDM {
		out.Members = []string{t.MemberA, t.MemberB}
	}
	if t.Last.ID != 0 {
		out.Last = &TopicLast{Author: t.Last.From, Text: short(t.Last.Body), At: timeText(t.Last.CreatedAt)}
	}
	if waiting != nil {
		out.Waiting = waiting
	}
	return out
}

// apiPost is a message as the API shows it. Its typed link is a branch for
// a handoff, and for a post a wiki entry when it ends in .md, else a branch;
// a contribution's draft has none (its path is a host file, which the CEO
// can't open from Foreman): its text names its title.
func (m *Messenger) apiPost(ctx context.Context, teams map[string]home.Team, msg store.Message) Post {
	team := m.teamOf(ctx, teams, msg.DeploymentID)
	p := Post{ID: msg.ID, TopicID: msg.TopicID, Author: msg.From, AuthorKind: authorKind(team, msg.From), DeploymentID: msg.DeploymentID,
		Kind: msg.Kind, Text: clean(msg.Body), Back: msg.Back, RequestID: msg.RequestID, At: timeText(msg.CreatedAt), Tags: []PostTag{}, ForCEO: msg.ForCEO}
	switch {
	case msg.Kind == "handoff", msg.Kind == "post" && !strings.HasSuffix(msg.Artifact, ".md"):
		p.Branch = msg.Artifact
	case msg.Kind == "post":
		p.WikiPath = msg.Artifact
	}
	for _, t := range msg.Tags {
		p.Tags = append(p.Tags, PostTag{Instance: t.Instance, Waits: t.Waits, State: t.State, Reason: t.Reason, AnsweredBy: t.AnsweredBy})
	}
	return p
}

// authorKind is who wrote a post: ceo, foreman, or the lead or a member of
// its own team.
func authorKind(team home.Team, from string) string {
	agent, _, ok := strings.Cut(from, "@")
	switch {
	case !ok:
		return from // ceo, foreman
	case agent == team.Config.Lead:
		return "lead"
	}
	return "member"
}

// publishPost tells the UI of a message stored in a topic.
func (m *Messenger) publishPost(ctx context.Context, msg store.Message) {
	if m.Publish == nil || msg.TopicID == 0 {
		return
	}
	t, err := m.Topics.Get(ctx, msg.TopicID)
	if err != nil {
		return
	}
	m.Publish(events.Event{Type: "topic.post", Data: TopicPostEvent{ProjectID: t.ProjectID, TopicID: t.ID, Post: m.apiPost(ctx, map[string]home.Team{}, msg)}})
}

func (m *Messenger) publish(typ string, data any) {
	if m.Publish != nil {
		m.Publish(events.Event{Type: typ, Data: data})
	}
}

// short is a post's first characters, on one line.
func short(text string) string {
	c := flat(clean(text))
	if utf8.RuneCountInString(c) > previewLength {
		c = string([]rune(c)[:previewLength])
	}
	return c
}

func timeText(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// hq opens the project's HQ, where its cards are: every card is looked up
// inside it, which the lead writes.
func (m *Messenger) hq(project string) (*os.Root, error) {
	p, err := m.Config.Project(project)
	if err != nil {
		return nil, err
	}
	return os.OpenRoot(p.Path)
}

// cardPath is a card topic's card in the HQ open at root,
// backlog/<slug>.md or backlog/archive/<slug>.md: "" when it is neither, or
// t is no card's topic.
func cardPath(root *os.Root, t store.Topic) string {
	if root == nil || t.Kind != store.TopicCard {
		return ""
	}
	return findCard(root, t.Name)
}

// findCard is the card slug's path in the HQ open at root: "" when there is
// none. No card is named foreman: that topic is Foreman's alone.
func findCard(root *os.Root, slug string) string {
	if !validSlug(slug) || slug == store.TopicForeman {
		return ""
	}
	for _, rel := range []string{path.Join("backlog", slug+".md"), path.Join("backlog", "archive", slug+".md")} {
		if info, err := root.Lstat(rel); err == nil && info.Mode().IsRegular() {
			return rel
		}
	}
	return ""
}
