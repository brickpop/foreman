package messaging

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/brickpop/foreman/internal/home"
	"github.com/brickpop/foreman/internal/store"
)

// refusedField says err is a refusal of field ("" for the request as a
// whole), 409 EXISTS when exists, in one full sentence.
func refusedField(t *testing.T, err error, field string, exists bool) {
	t.Helper()
	var fe *home.FieldError
	got := ""
	if errors.As(err, &fe) {
		got = fe.Field
	}
	kind := home.ErrInvalid
	if exists {
		kind = home.ErrExists
	}
	msg := ""
	if err != nil {
		msg = home.Sentence(err)
	}
	if !errors.Is(err, kind) || got != field || msg == "" || !unicode.IsUpper([]rune(msg)[0]) && msg[0] != '"' || !strings.HasSuffix(msg, ".") || strings.Contains(msg, "@") {
		t.Errorf("%v: want a refusal of %q (exists %v), one sentence naming no instance id", err, field, exists)
	}
}

// at is a post id given as after.
func at(id int64) *int64 { return &id }

// topicNamed is the listed topic named name, and whether it was listed.
func topicNamed(list []Topic, name string) (Topic, bool) {
	for _, t := range list {
		if t.Name == name {
			return t, true
		}
	}
	return Topic{}, false
}

// The Topics page lists the project's topics and one deployment's DMs: the
// active one's by default, an earlier one's when named. Each with its count,
// last post, read position and the tags that wait in it.
func TestTheCEOListsTopics(t *testing.T) {
	f := newFixture(t)
	f.posted("mara@ledger", map[string]any{"topic": "cal", "text": "build cal", "tags": []string{"tove"}})
	f.posted("tove@ledger", map[string]any{"topic": "dm:mara+tove", "text": "a question\nabout \u202ecal"})
	if err := f.db.Deployments().Stop(ctx, "atlas@ledger", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Deployments().Deploy(ctx, "beacon", "ledger"); err != nil {
		t.Fatal(err)
	}
	f.setStatusIn("rhea@ledger", "beacon@ledger", "running")
	f.setStatusIn("tove@ledger", "beacon@ledger", "running")
	f.posted("rhea@ledger", map[string]any{"topic": "dm:rhea+tove", "text": "hello"})

	list, err := f.m.ListTopics(ctx, "ledger", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].Name != "dm:rhea+tove" || list[1].Name != "cal" {
		t.Fatalf("beacon's view %+v", list)
	}
	dm := list[0]
	if dm.Kind != "dm" || dm.DeploymentID != "beacon@ledger" || fmt.Sprint(dm.Members) != "[rhea@ledger tove@ledger]" || dm.Posts != 1 ||
		dm.Last.Author != "rhea@ledger" || dm.Last.Text != "hello" || dm.Last.At == "" || !dm.Unread || dm.ReadID != 0 || len(dm.Waiting) != 1 || dm.Waiting[0].Instance != "tove@ledger" {
		t.Errorf("beacon's DM %+v", dm)
	}
	card := list[1]
	if card.CardPath != "backlog/cal.md" || card.Members == nil || len(card.Members) != 0 || card.Title != "" || card.Waiting == nil || len(card.Waiting) != 0 {
		t.Errorf("the card's topic %+v: atlas's tags expired with it", card)
	}

	older, err := f.m.ListTopics(ctx, "ledger", "atlas@ledger")
	if err != nil {
		t.Fatal(err)
	}
	old, ok := topicNamed(older, "dm:mara+tove")
	if len(older) != 2 || !ok || old.Last.Text != "a question about cal" {
		t.Errorf("atlas's view %+v: its DM, its last post flat and stripped", older)
	}
	for _, c := range []struct{ project, deployment string }{{"nowhere", ""}, {"ledger", "atlas@relay"}, {"ledger", "nobody@ledger"}} {
		if _, err := f.m.ListTopics(ctx, c.project, c.deployment); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("%s %s: %v", c.project, c.deployment, err)
		}
	}
}

// A topic's posts come 50 at a time, always oldest first: the newest, those
// after a post, those just before one; older and newer say what is left.
func TestTopicPostsPages(t *testing.T) {
	f := newFixture(t)
	first := f.posted("mara@ledger", map[string]any{"topic": "cal", "text": "post 1", "tags": []string{"tove"}})
	for i := 2; i <= 120; i++ {
		f.posted("mara@ledger", map[string]any{"topic": "cal", "text": fmt.Sprintf("post %d", i)})
	}
	msg, _ := f.db.Messages().Get(ctx, first)
	topic := msg.TopicID
	ids := func(p PostsPage) string {
		if len(p.Posts) == 0 {
			return fmt.Sprintf("none %v %v", p.Older, p.Newer)
		}
		return fmt.Sprintf("%d-%d (%d) %v %v", p.Posts[0].ID-first+1, p.Posts[len(p.Posts)-1].ID-first+1, len(p.Posts), p.Older, p.Newer)
	}
	for _, c := range []struct {
		after  *int64
		before int64
		want   string
	}{
		{nil, 0, "71-120 (50) true false"},
		{nil, first + 70, "21-70 (50) true true"},
		{nil, first + 10, "1-10 (10) false true"},
		{at(0), 0, "1-50 (50) false true"}, // a topic never read opens at its first post
		{at(first + 99), 0, "101-120 (20) true false"},
		{at(first + 9), 0, "11-60 (50) true true"},
		{at(first + 119), 0, "none true false"},
		{nil, first, "none false true"},
	} {
		page, err := f.m.TopicPosts(ctx, "ledger", topic, c.after, c.before)
		if err != nil || ids(page) != c.want {
			t.Errorf("after %v before %d: %s %v, want %s", c.after, c.before, ids(page), err, c.want)
		}
	}
	empty, err := f.m.TopicPosts(ctx, "ledger", topic, at(first+500), 0)
	if err != nil || empty.Posts == nil {
		t.Errorf("an empty page %+v %v: posts are [], never null", empty, err)
	}
	_, err = f.m.TopicPosts(ctx, "ledger", topic, at(first), first+5)
	refusedField(t, err, "", false)
	_, err = f.m.TopicPosts(ctx, "ledger", topic, at(0), first+5)
	refusedField(t, err, "", false)
	_, err = f.m.TopicPosts(ctx, "ledger", topic, at(-1), 0)
	refusedField(t, err, "", false)
	for _, project := range []string{"relay", "nowhere"} {
		if _, err := f.m.TopicPosts(ctx, project, topic, nil, 0); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("a topic of ledger asked in %s: %v", project, err)
		}
	}
	if _, err := f.m.TopicPosts(ctx, "ledger", topic+99, nil, 0); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("no such topic: %v", err)
	}
	none, err := f.m.TopicPosts(ctx, "ledger", f.emptyTopic(), at(0), 0)
	if err != nil || ids(none) != "none false false" {
		t.Errorf("after 0 in a topic with no posts: %s %v, want none false false", ids(none), err)
	}
}

// emptyTopic is a new topic of ledger with no posts, written straight to the
// database: Foreman opens every topic with its first post.
func (f *fixture) emptyTopic() int64 {
	f.t.Helper()
	db, err := sql.Open("sqlite", "file:"+f.dbPath)
	if err != nil {
		f.t.Fatal(err)
	}
	defer db.Close()
	res, err := db.ExecContext(ctx, "INSERT INTO topics (project_id, kind, name, title, opened_by, created_at) VALUES ('ledger', 'free', 'ceo:empty', 'Empty', 'ceo', '2026-12-07T00:00:00Z')")
	if err != nil {
		f.t.Fatal(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		f.t.Fatal(err)
	}
	return id
}

// A post as the page shows it: who wrote it and as what, its text stripped
// of hidden characters, its typed link, its tags and how they ended.
func TestAPostAsThePageShowsIt(t *testing.T) {
	f := newFixture(t)
	ask := f.posted("mara@ledger", map[string]any{"topic": "cal", "text": "build \u200bcal", "tags": []string{"tove"}, "artifact": "spec/x.md", "back": 2})
	answer := f.posted("tove@ledger", map[string]any{"topic": "cal", "text": "done", "artifact": "wt/ledger/tove/cal"})
	msg, _ := f.db.Messages().Get(ctx, ask)
	page, err := f.m.TopicPosts(ctx, "ledger", msg.TopicID, nil, 0)
	if err != nil || len(page.Posts) != 2 {
		t.Fatalf("%+v %v", page, err)
	}
	p, a := page.Posts[0], page.Posts[1]
	if p.ID != ask || p.Author != "mara@ledger" || p.AuthorKind != "lead" || p.DeploymentID != "atlas@ledger" || p.Kind != "post" || p.Text != "build cal" ||
		p.Back != 2 || p.WikiPath != "spec/x.md" || p.Branch != "" || p.At == "" || len(p.Tags) != 1 {
		t.Errorf("the lead's post %+v", p)
	}
	if tag := p.Tags[0]; tag.Instance != "tove@ledger" || !tag.Waits || tag.AnsweredBy != answer || tag.State == "" {
		t.Errorf("its tag %+v", tag)
	}
	if a.AuthorKind != "member" || a.Branch != "wt/ledger/tove/cal" || a.WikiPath != "" || len(a.Tags) != 1 || a.Tags[0].Instance != "mara@ledger" || a.Tags[0].Waits {
		t.Errorf("the answer %+v: it reaches the lead, without waiting", a)
	}
}

// The CEO opens a free topic, ceo:<slug of its title>, or a card's, with no
// post: the CEO's list shows it, active since its creation, and every other
// tab hears of it (topic.opened); agents don't list it, and read it as "No
// posts yet". Its first post goes in as any other. A name taken is refused
// with the topic that has it.
func TestTheCEOOpensATopic(t *testing.T) {
	f := newFixture(t)
	before := time.Now().UTC().Add(-time.Second)
	topic, err := f.m.OpenTopic(ctx, "ledger", NewTopic{Title: " Café: the Q3 plan "})
	if err != nil {
		t.Fatal(err)
	}
	active, _ := time.Parse(time.RFC3339Nano, topic.ActiveAt)
	if topic.Name != "ceo:cafe-the-q3-plan" || topic.Kind != "free" || topic.Title != "Café: the Q3 plan" || topic.Posts != 0 || topic.Unread ||
		topic.Last != nil || len(topic.Waiting) != 0 || active.Before(before) {
		t.Errorf("topic %+v", topic)
	}
	if got := f.published("topic.opened"); len(got) != 1 || got[0].Data.(TopicOpenedEvent) != (TopicOpenedEvent{ProjectID: "ledger", TopicID: topic.ID}) {
		t.Errorf("topic.opened %+v", got)
	}
	if got := f.published("topic.post"); len(got) != 0 {
		t.Errorf("topic.post %+v for a topic with no post", got)
	}
	if list, _ := f.m.ListTopics(ctx, "ledger", ""); len(list) != 1 || list[0].ID != topic.ID || list[0].ActiveAt != topic.ActiveAt {
		t.Errorf("the CEO's list %+v", list)
	}
	if got := f.ok("mara@ledger", "topics", nil); strings.Contains(got, "ceo:cafe") {
		t.Errorf("agents list the empty topic:\n%s", got)
	}
	if got := f.ok("mara@ledger", "read", map[string]any{"target": "ceo:cafe-the-q3-plan"}); got != "No posts yet in ceo:cafe-the-q3-plan." {
		t.Errorf("read %q", got)
	}

	f.setStatus("tove@ledger", "idle")
	if _, err := f.m.PostIn(ctx, "ledger", topic.ID, NewPost{Text: "draft it", Tags: []string{"tove@ledger"}}); err != nil {
		t.Fatal(err)
	}
	f.eventually("delivered", func() bool { return f.s.of("tove@ledger") != "" })
	if got := f.s.of("tove@ledger"); !strings.HasPrefix(got, `#1 in ceo:cafe-the-q3-plan from the CEO (tag): "draft it"`) {
		t.Errorf("typed %q", got)
	}
	if got := f.ok("mara@ledger", "topics", nil); !strings.Contains(got, "ceo:cafe-the-q3-plan · free · last post") {
		t.Errorf("agents don't list it once it has a post:\n%s", got)
	}

	_, err = f.m.OpenTopic(ctx, "ledger", NewTopic{Title: "Cafe the Q3 plan!"})
	refusedField(t, err, "title", true)
	var taken *TakenError
	if !errors.As(err, &taken) || taken.Topic != topic.ID {
		t.Errorf("a taken title %v: want the topic %d", err, topic.ID)
	}
	card, err := f.m.OpenTopic(ctx, "ledger", NewTopic{Card: "cal"})
	if err != nil || card.Name != "cal" || card.Kind != "card" || card.CardPath != "backlog/cal.md" || card.Title != "" || card.Posts != 0 {
		t.Errorf("card %+v %v", card, err)
	}
	_, err = f.m.OpenTopic(ctx, "ledger", NewTopic{Card: "cal"})
	refusedField(t, err, "card", true)
	if !errors.As(err, &taken) || taken.Topic != card.ID {
		t.Errorf("a taken card %v: want the topic %d", err, card.ID)
	}

	ok := NewTopic{Title: "Plan"}
	for _, c := range []struct {
		change func(*NewTopic)
		field  string
	}{
		{func(n *NewTopic) { n.Card = "cal" }, "title"},
		{func(n *NewTopic) { n.Title = "  " }, "title"},
		{func(n *NewTopic) { n.Title = strings.Repeat("x", 81) }, "title"},
		{func(n *NewTopic) { n.Title = "two\nlines" }, "title"},
		{func(n *NewTopic) { n.Title = "a \x1b[2J title" }, "title"},
		{func(n *NewTopic) { n.Title, n.Card = "", "nope" }, "card"},
		{func(n *NewTopic) { n.Title, n.Card = "", "../secrets" }, "card"},
	} {
		n := ok
		c.change(&n)
		_, err := f.m.OpenTopic(ctx, "ledger", n)
		refusedField(t, err, c.field, false)
	}
	if list, _ := f.m.ListTopics(ctx, "ledger", ""); len(list) != 2 {
		t.Errorf("a refusal opened a topic: %+v", list)
	}
	if _, err := f.m.OpenTopic(ctx, "nowhere", ok); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("an unknown project: %v", err)
	}
}

// goneAfterTaken is the topics table, whose name is taken on Open and gone
// by the lookup after: a topic removed in between.
type goneAfterTaken struct{ store.Topics }

func (goneAfterTaken) Open(context.Context, *store.Topic) error { return store.ErrExists }
func (goneAfterTaken) ByName(context.Context, string, string, string) (store.Topic, error) {
	return store.Topic{}, store.ErrNotFound
}

// A name taken, its topic gone by the lookup that follows: still taken (a
// 409), with no topic to open, never an error of Foreman's.
func TestATakenNameWhoseTopicWent(t *testing.T) {
	f := newFixture(t)
	f.m.Topics = goneAfterTaken{f.db.Topics()}
	_, err := f.m.OpenTopic(ctx, "ledger", NewTopic{Title: "Plan"})
	refusedField(t, err, "title", true)
	var taken *TakenError
	if !errors.As(err, &taken) || taken.Topic != 0 || taken.Details() != nil {
		t.Errorf("%v: want no topic", err)
	}
}

// The list is sorted by activeAt: a topic opened just now comes before one
// whose last post is older, and drops below it once that topic has a newer
// post.
func TestTopicsSortByActivity(t *testing.T) {
	f := newFixture(t)
	f.posted("mara@ledger", map[string]any{"topic": "cal", "text": "first"})
	time.Sleep(5 * time.Millisecond)
	if _, err := f.m.OpenTopic(ctx, "ledger", NewTopic{Title: "Plan"}); err != nil {
		t.Fatal(err)
	}
	names := func() []string {
		list, _ := f.m.ListTopics(ctx, "ledger", "")
		var out []string
		for _, topic := range list {
			out = append(out, topic.Name)
		}
		return out
	}
	if got := names(); !slices.Equal(got, []string{"ceo:plan", "cal"}) {
		t.Errorf("order %q: the empty topic opened last comes first", got)
	}
	time.Sleep(5 * time.Millisecond)
	f.posted("mara@ledger", map[string]any{"topic": "cal", "text": "second"})
	if got := names(); !slices.Equal(got, []string{"cal", "ceo:plan"}) {
		t.Errorf("order %q: cal posted in since", got)
	}
}

// With 81 characters, a title is too long; with 80, it isn't; its slug is cut
// between words.
func TestTheCEOsTitleLength(t *testing.T) {
	f := newFixture(t)
	title := strings.Repeat("word ", 16) // 80 characters, with the last space
	topic, err := f.m.OpenTopic(ctx, "ledger", NewTopic{Title: title})
	if err != nil || len(topic.Name) > len("ceo:")+maxSlug || strings.HasSuffix(topic.Name, "-") {
		t.Errorf("%+v %v", topic, err)
	}
}

// The CEO posts in any topic of the team on the project, tagging its agents
// (in a DM, only its two); never in foreman, where no agent may answer, nor
// in an earlier team's DM.
func TestTheCEOPosts(t *testing.T) {
	f := newFixture(t)
	f.posted("mara@ledger", map[string]any{"topic": "dm:mara+tove", "text": "build cal"})
	if err := f.m.Notify(ctx, "atlas@ledger", "foreman", "mara@ledger", "", "the nightly build failed"); err != nil {
		t.Fatal(err)
	}
	list, _ := f.m.ListTopics(ctx, "ledger", "")
	dm, _ := topicNamed(list, "dm:mara+tove")
	foreman, _ := topicNamed(list, "foreman")

	post, err := f.m.PostIn(ctx, "ledger", dm.ID, NewPost{Text: "status?", Tags: []string{"tove@ledger", "tove@ledger"}})
	if err != nil || post.Author != "ceo" || post.AuthorKind != "ceo" || post.Kind != "post" || len(post.Tags) != 1 || !post.Tags[0].Waits {
		t.Fatalf("%+v %v", post, err)
	}
	answer := f.posted("tove@ledger", map[string]any{"topic": "dm:mara+tove", "text": "on it"})
	page, _ := f.m.TopicPosts(ctx, "ledger", dm.ID, nil, 0)
	if got := page.Posts[1]; got.ID != post.ID || got.Tags[0].AnsweredBy != answer {
		t.Errorf("the CEO's post %+v: Tove's next post answers it", got)
	}
	if got := page.Posts[2]; len(got.Tags) != 1 || got.Tags[0].Instance != "mara@ledger" {
		t.Errorf("the answer %+v: it answers Mara's tag alone, nothing goes back to the CEO", got)
	}

	if _, err := f.m.PostIn(ctx, "ledger", dm.ID, NewPost{Text: strings.Repeat("é", MaxPost), Tags: []string{"tove@ledger"}}); err != nil {
		t.Errorf("a post of %d characters: %v", MaxPost, err)
	}
	_, err = f.m.PostIn(ctx, "ledger", dm.ID, NewPost{Text: strings.Repeat("é", MaxPost+1), Tags: []string{"tove@ledger"}})
	refusedField(t, err, "text", false)
	_, err = f.m.PostIn(ctx, "ledger", dm.ID, NewPost{Text: "and you?", Tags: []string{"ivo@ledger"}})
	refusedField(t, err, "tags", false)
	_, err = f.m.PostIn(ctx, "ledger", foreman.ID, NewPost{Text: "noted", Tags: []string{"mara@ledger"}})
	refusedField(t, err, "", false)
	if _, err := f.m.PostIn(ctx, "relay", dm.ID, NewPost{Text: "hi", Tags: []string{"tove@ledger"}}); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("a topic of another project: %v", err)
	}

	if err := f.db.Deployments().Stop(ctx, "atlas@ledger", ""); err != nil {
		t.Fatal(err)
	}
	_, err = f.m.PostIn(ctx, "ledger", dm.ID, NewPost{Text: "still there?", Tags: []string{"tove@ledger"}})
	refusedField(t, err, "tags", false)
	if _, err := f.db.Deployments().Deploy(ctx, "beacon", "ledger"); err != nil {
		t.Fatal(err)
	}
	f.setStatusIn("tove@ledger", "beacon@ledger", "running")
	_, err = f.m.PostIn(ctx, "ledger", dm.ID, NewPost{Text: "still there?", Tags: []string{"tove@ledger"}})
	refusedField(t, err, "tags", false)
}

// The read position moves forward only, never past the newest post; each
// move is told to the UI. Only others' posts are unread: the CEO's own post
// moves nothing.
func TestTheCEOsReadPosition(t *testing.T) {
	f := newFixture(t)
	first := f.posted("mara@ledger", map[string]any{"topic": "cal", "text": "one", "tags": []string{"tove"}})
	second := f.posted("mara@ledger", map[string]any{"topic": "cal", "text": "two"})
	msg, _ := f.db.Messages().Get(ctx, first)
	topic := msg.TopicID
	readID := func() int64 {
		list, _ := f.m.ListTopics(ctx, "ledger", "")
		t, _ := topicNamed(list, "cal")
		return t.ReadID
	}
	for _, c := range []struct{ upTo, want int64 }{{first, first}, {second + 50, second}, {first, second}, {second, second}} {
		if err := f.m.MarkRead(ctx, "ledger", topic, c.upTo); err != nil || readID() != c.want {
			t.Errorf("up to %d: read %d %v, want %d", c.upTo, readID(), err, c.want)
		}
	}
	if got := f.published("topic.read"); len(got) != 2 || got[1].Data.(TopicReadEvent) != (TopicReadEvent{ProjectID: "ledger", TopicID: topic, ReadID: second}) {
		t.Errorf("topic.read %+v, want one per move", got)
	}
	refusedField(t, f.m.MarkRead(ctx, "ledger", topic, 0), "upTo", false)
	if err := f.m.MarkRead(ctx, "relay", topic, second); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("a topic of another project: %v", err)
	}
	unread := func() bool {
		list, _ := f.m.ListTopics(ctx, "ledger", "")
		t, _ := topicNamed(list, "cal")
		return t.Unread
	}
	if _, err := f.m.PostIn(ctx, "ledger", topic, NewPost{Text: "thanks", Tags: []string{"mara@ledger"}}); err != nil || readID() != second || unread() {
		t.Errorf("after the CEO's post: read %d, unread %v, %v: its own post is never unread, and moves nothing", readID(), unread(), err)
	}
	f.posted("mara@ledger", map[string]any{"topic": "cal", "text": "three"})
	if _, err := f.m.PostIn(ctx, "ledger", topic, NewPost{Text: "noted", Tags: []string{"mara@ledger"}}); err != nil || !unread() {
		t.Errorf("Mara's post before the CEO's stays unread: %v %v", unread(), err)
	}
}

// A post for the CEO answers one of its tags (or several, and counts once):
// topic.post and the page say so, and the topic counts it until the CEO
// reads it. An answer to an agent's tag, the CEO's own post and a
// contribution aren't for the CEO.
func TestAPostForTheCEO(t *testing.T) {
	f := newFixture(t)
	f.posted("mara@ledger", map[string]any{"topic": "cal", "text": "build it", "tags": []string{"tove"}})
	list, _ := f.m.ListTopics(ctx, "ledger", "")
	cal, _ := topicNamed(list, "cal")
	ceoPost, err := f.m.PostIn(ctx, "ledger", cal.ID, NewPost{Text: "and the tests?", Tags: []string{"tove@ledger", "ivo@ledger"}})
	if err != nil || ceoPost.ForCEO {
		t.Fatalf("the CEO's post %+v %v", ceoPost, err)
	}
	counted := func() int {
		list, _ := f.m.ListTopics(ctx, "ledger", "")
		t, _ := topicNamed(list, "cal")
		return t.UnreadForCEO
	}
	if _, err := f.m.PostIn(ctx, "ledger", cal.ID, NewPost{Text: "and the docs?", Tags: []string{"tove@ledger"}}); err != nil {
		t.Fatal(err)
	}
	answer := f.posted("tove@ledger", map[string]any{"topic": "cal", "text": "on it"}) // Mara's tag and both of the CEO's: one post for the CEO
	if got := f.published("topic.post"); !got[len(got)-1].Data.(TopicPostEvent).Post.ForCEO {
		t.Errorf("topic.post %+v: Tove's answer is for the CEO", got[len(got)-1].Data)
	}
	f.posted("mara@ledger", map[string]any{"topic": "cal", "text": "and the docs?", "tags": []string{"tove"}})
	f.posted("tove@ledger", map[string]any{"topic": "cal", "text": "docs done"}) // answers Mara's tag alone
	write := func() (string, error) { return "/files/shared/contributions/x.md", nil }
	if _, err := f.m.Contribute(ctx, caller("ivo"), "cal", "Notes", write); err != nil {
		t.Fatal(err)
	}
	if n := counted(); n != 1 {
		t.Errorf("%d for the CEO unread, want Tove's answer", n)
	}
	ivo := f.posted("ivo@ledger", map[string]any{"topic": "cal", "text": "tests pass"})
	page, _ := f.m.TopicPosts(ctx, "ledger", cal.ID, nil, 0)
	for _, p := range page.Posts {
		if want := p.ID == answer || p.ID == ivo; p.ForCEO != want {
			t.Errorf("#%d %q: forCeo %v", p.ID, p.Text, p.ForCEO)
		}
	}
	if n := counted(); n != 2 {
		t.Errorf("%d for the CEO unread, want 2", n)
	}
	if err := f.m.MarkRead(ctx, "ledger", cal.ID, answer); err != nil || counted() != 1 {
		t.Errorf("read up to Tove's answer: %d left %v", counted(), err)
	}
	if err := f.m.MarkRead(ctx, "ledger", cal.ID, ivo); err != nil || counted() != 0 {
		t.Errorf("read to the end: %d left %v", counted(), err)
	}
}

// Every post stored in a topic, an agent's included, reaches the UI as
// topic.post, the post as the page shows it.
func TestEveryPostIsPublished(t *testing.T) {
	f := newFixture(t)
	id := f.posted("mara@ledger", map[string]any{"topic": "dm:mara+tove", "text": "build cal"})
	if err := f.m.Answer(ctx, "atlas@ledger", "mara@ledger", "req-1", "yes"); err != nil {
		t.Fatal(err)
	}
	got := f.published("topic.post")
	if len(got) != 1 {
		t.Fatalf("topic.post %+v: an answer has no topic, so no event", got)
	}
	e := got[0].Data.(TopicPostEvent)
	if e.ProjectID != "ledger" || e.TopicID == 0 || e.Post.ID != id || e.Post.Text != "build cal" || e.Post.AuthorKind != "lead" || len(e.Post.Tags) != 1 {
		t.Errorf("event %+v", e)
	}
}

// The CEO stops waiting on its own tag: the tag ends stopped, unanswered;
// the topic waits on no one; the agent is never woken nor told, though the
// tag was still queued; every viewer hears of it. Stopping it again changes
// nothing. An agent's tag, an answered one, a stranger or another topic's
// post can't be stopped.
func TestTheCEOStopsWaiting(t *testing.T) {
	f := newFixture(t)
	f.posted("mara@ledger", map[string]any{"topic": "cal", "text": "build cal", "tags": []string{"tove"}})
	list, _ := f.m.ListTopics(ctx, "ledger", "")
	cal, _ := topicNamed(list, "cal")
	post, err := f.m.PostIn(ctx, "ledger", cal.ID, NewPost{Text: "and the tests?", Tags: []string{"tove@ledger"}})
	if err != nil || post.Tags[0].State != store.MessageQueued { // tove is running
		t.Fatalf("%+v %v", post, err)
	}
	f.events = nil
	got, err := f.m.StopWaiting(ctx, "ledger", cal.ID, post.ID, "tove@ledger")
	if err != nil || len(got.Tags) != 1 || got.Tags[0].State != "stopped" || !got.Tags[0].Waits || got.Tags[0].AnsweredBy != 0 {
		t.Fatalf("stopped: %+v %v", got, err)
	}
	if len(f.events) != 1 || f.events[0].Type != "topic.post" {
		t.Errorf("events %+v, want one topic.post", f.events)
	}
	list, _ = f.m.ListTopics(ctx, "ledger", "")
	if cal, _ = topicNamed(list, "cal"); len(cal.Waiting) != 1 || cal.Waiting[0].Instance != "tove@ledger" {
		// Mara's tag of tove still waits; the CEO's doesn't.
		t.Errorf("waiting %+v, want only Mara's tag of tove", cal.Waiting)
	}
	f.setStatus("tove@ledger", "idle")
	f.m.Deliver("tove@ledger")
	if typed := f.s.of("tove@ledger"); strings.Contains(typed, "and the tests?") {
		t.Errorf("the stopped tag reached tove: %q", typed)
	}
	// Tove's next post answers Mara's tag, never the stopped one.
	f.posted("tove@ledger", map[string]any{"topic": "cal", "text": "done"})
	page, _ := f.m.TopicPosts(ctx, "ledger", cal.ID, nil, 0)
	for _, p := range page.Posts {
		if p.ID == post.ID && (p.Tags[0].State != "stopped" || p.Tags[0].AnsweredBy != 0) {
			t.Errorf("the stopped tag after tove's post: %+v", p.Tags[0])
		}
	}
	// An agent reading it sees the tag stopped, not waiting.
	if read := f.ok("tove@ledger", "read", map[string]any{"target": fmt.Sprintf("#%d", post.ID)}); !strings.Contains(read, "(stopped)") {
		t.Errorf("read: %q", read)
	}
	if again, err := f.m.StopWaiting(ctx, "ledger", cal.ID, post.ID, "tove@ledger"); err != nil || again.Tags[0].State != "stopped" {
		t.Errorf("stopped twice: %+v %v", again, err)
	}

	// What can't be stopped.
	answered, _ := f.m.PostIn(ctx, "ledger", cal.ID, NewPost{Text: "and docs?", Tags: []string{"tove@ledger"}})
	f.posted("tove@ledger", map[string]any{"topic": "cal", "text": "docs too"})
	_, err = f.m.StopWaiting(ctx, "ledger", cal.ID, answered.ID, "tove@ledger")
	refusedField(t, err, "instance", false)
	agents := f.posted("mara@ledger", map[string]any{"topic": "cal", "text": "and lint", "tags": []string{"tove"}})
	_, err = f.m.StopWaiting(ctx, "ledger", cal.ID, agents, "tove@ledger")
	refusedField(t, err, "instance", false)
	_, err = f.m.StopWaiting(ctx, "ledger", cal.ID, post.ID, "ivo@ledger")
	refusedField(t, err, "instance", false)
	other, _ := f.m.OpenTopic(ctx, "ledger", NewTopic{Title: "Elsewhere"})
	if _, err := f.m.StopWaiting(ctx, "ledger", other.ID, post.ID, "tove@ledger"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("a post of another topic: %v", err)
	}
	if _, err := f.m.StopWaiting(ctx, "relay", cal.ID, post.ID, "tove@ledger"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("a topic of another project: %v", err)
	}
}

// stopsDuringDelivery is the messages table, whose Queued, the moment a
// delivery reads what waits, has the CEO stop waiting on post's tag of id,
// giving it a moment to finish; it notes what the agent had been typed when
// the stop returned.
type stopsDuringDelivery struct {
	store.Messages
	m          *Messenger
	topic      int64
	post       int64
	typed      func() string
	typedAtEnd string
	stopped    chan struct{}
}

func (s *stopsDuringDelivery) Queued(ctx context.Context, deployment, instance string) ([]store.Message, error) {
	list, err := s.Messages.Queued(ctx, deployment, instance)
	if s.stopped == nil {
		s.stopped = make(chan struct{})
		go func() {
			defer close(s.stopped)
			if _, err := s.m.StopWaiting(ctx, "ledger", s.topic, s.post, instance); err == nil {
				s.typedAtEnd = s.typed()
			}
		}()
		select {
		case <-s.stopped:
		case <-time.After(100 * time.Millisecond):
		}
	}
	return list, err
}

// A stop and a delivery never interleave (Archy): a tag the delivery has
// read as queued is stopped only once it was typed; one stopped before a
// delivery is never typed.
func TestAStopNeverRacesADelivery(t *testing.T) {
	f := newFixture(t)
	f.posted("mara@ledger", map[string]any{"topic": "cal", "text": "build cal", "tags": []string{"tove"}})
	list, _ := f.m.ListTopics(ctx, "ledger", "")
	cal, _ := topicNamed(list, "cal")
	post, err := f.m.PostIn(ctx, "ledger", cal.ID, NewPost{Text: "and the tests?", Tags: []string{"tove@ledger"}})
	if err != nil {
		t.Fatal(err)
	}
	msgs := &stopsDuringDelivery{Messages: f.db.Messages(), topic: cal.ID, post: post.ID, typed: func() string { return f.s.of("tove@ledger") }}
	m := New(Deps{Messages: msgs, Topics: f.db.Topics(), Instances: f.db.Instances(), Deployments: f.db.Deployments(), Config: config{}, Sessions: f.s})
	msgs.m = m
	f.setStatus("tove@ledger", "idle")
	m.Deliver("tove@ledger")
	<-msgs.stopped
	typed := f.s.of("tove@ledger")
	if strings.Contains(typed, "and the tests?") && !strings.Contains(msgs.typedAtEnd, "and the tests?") {
		t.Errorf("typed after the stop returned: at the stop %q, then %q", msgs.typedAtEnd, typed)
	}
	if got, _ := f.db.Messages().Get(ctx, post.ID); got.Tags[0].State != store.MessageStopped {
		t.Errorf("the tag %+v, want stopped", got.Tags[0])
	}
}

// Foreman's notices (a merge, a moved branch) never make a topic unread for the CEO, in a topic
// with posts or one that holds only notices; an agent's post still does.
func TestForemansNoticesAreNeverUnread(t *testing.T) {
	f := newFixture(t)
	first := f.posted("mara@ledger", map[string]any{"topic": "cal", "text": "built", "tags": []string{"tove"}})
	msg, _ := f.db.Messages().Get(ctx, first)
	unread := func(name string) (bool, bool) {
		list, _ := f.m.ListTopics(ctx, "ledger", "")
		t, ok := topicNamed(list, name)
		return t.Unread, ok
	}
	if err := f.m.MarkRead(ctx, "ledger", msg.TopicID, first); err != nil {
		t.Fatal(err)
	}
	// One into cal, one into the foreman topic, which holds only notices.
	for _, card := range []string{"backlog/cal.md", ""} {
		if err := f.m.Notify(ctx, "atlas@ledger", store.FromForeman, "mara@ledger", card, "merged into main"); err != nil {
			t.Fatal(err)
		}
	}
	if u, ok := unread("cal"); !ok || u {
		t.Errorf("cal after a notice: unread %v (listed %v), want read", u, ok)
	}
	if u, ok := unread(store.TopicForeman); !ok || u {
		t.Errorf("a topic of only notices: unread %v (listed %v), want listed and read", u, ok)
	}
	f.posted("mara@ledger", map[string]any{"topic": "cal", "text": "and one more thing"})
	if u, _ := unread("cal"); !u {
		t.Error("Mara's post after the notice isn't unread")
	}
}
