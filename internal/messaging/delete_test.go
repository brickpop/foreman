package messaging

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/brickpop/foreman/internal/store"
)

// topicID is the id of the project's topic named name.
func (f *fixture) topicID(name string) int64 {
	f.t.Helper()
	deployment := ""
	if strings.HasPrefix(name, "dm:") {
		deployment = "atlas@ledger"
	}
	t, err := f.db.Topics().ByName(ctx, "ledger", deployment, name)
	if err != nil {
		f.t.Fatalf("%s: %v", name, err)
	}
	return t.ID
}

// The CEO deletes a topic where an agent still owes an answer: its tag goes
// with it, so it is never typed and no one waits on it. Only the topic's
// project can delete it, once.
func TestTheCEODeletesATopic(t *testing.T) {
	f := newFixture(t)
	f.posted("mara@ledger", map[string]any{"topic": "cal", "text": "draft it", "tags": []string{"tove"}})
	cal := f.topicID("cal")
	if err := f.m.DeleteTopic(ctx, "relay", cal); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("deleted from another project: %v", err)
	}
	if err := f.m.DeleteTopic(ctx, "ledger", cal); err != nil {
		t.Fatal(err)
	}
	if got := f.published("topic.deleted"); len(got) != 1 || got[0].Data.(TopicDeletedEvent) != (TopicDeletedEvent{ProjectID: "ledger", TopicID: cal}) {
		t.Errorf("topic.deleted %+v", got)
	}
	if list, err := f.m.ListTopics(ctx, "ledger", ""); err != nil || len(list) != 0 {
		t.Errorf("the CEO's list %+v %v", list, err)
	}
	if got := f.ok("mara@ledger", "topics", nil); strings.Contains(got, "cal") {
		t.Errorf("mara still sees cal:\n%s", got)
	}
	f.setStatus("tove@ledger", "idle")
	f.m.Deliver("tove@ledger")
	if got := f.s.of("tove@ledger"); got != "" {
		t.Errorf("the deleted topic's tag was typed: %q", got)
	}
	if err := f.m.DeleteTopic(ctx, "ledger", cal); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("deleted twice: %v", err)
	}
}

// A post to a deleted topic's name does what a post to a name no topic has
// does: the DM's member, the owner, the lead in a card's topic and Foreman's
// notices open it again, with no history; a member can't open a card's
// topic or another agent's.
func TestAPostToADeletedTopicsName(t *testing.T) {
	f := newFixture(t)
	if err := f.m.Notify(ctx, "atlas@ledger", store.FromForeman, "mara@ledger", "", "merged"); err != nil {
		t.Fatal(err)
	}
	f.posted("tove@ledger", map[string]any{"topic": "dm:mara+tove", "text": "hi"})
	f.posted("tove@ledger", map[string]any{"topic": "tove:notes", "text": "notes"})
	f.posted("mara@ledger", map[string]any{"topic": "mara:plan", "text": "plan"})
	f.posted("mara@ledger", map[string]any{"topic": "cal", "text": "cal"})
	for _, name := range []string{"foreman", "dm:mara+tove", "tove:notes", "mara:plan", "cal"} {
		if err := f.m.DeleteTopic(ctx, "ledger", f.topicID(name)); err != nil {
			t.Fatal(err)
		}
	}
	f.refused("tove@ledger", "post", map[string]any{"topic": "cal", "text": "x"}, "not_allowed")
	f.refused("tove@ledger", "post", map[string]any{"topic": "mara:plan", "text": "x"}, "not_allowed")

	if err := f.m.Notify(ctx, "atlas@ledger", store.FromForeman, "mara@ledger", "", "merged again"); err != nil {
		t.Fatal(err)
	}
	f.posted("tove@ledger", map[string]any{"topic": "dm:mara+tove", "text": "again"})
	f.posted("tove@ledger", map[string]any{"topic": "tove:notes", "text": "again"})
	f.posted("mara@ledger", map[string]any{"topic": "cal", "text": "again"})
	for _, name := range []string{"foreman", "dm:mara+tove", "tove:notes", "cal"} {
		topic, err := f.db.Topics().Get(ctx, f.topicID(name))
		if err != nil || topic.Posts != 1 {
			t.Errorf("%s opened again: %+v %v", name, topic, err)
		}
	}
	if got := f.ok("mara@ledger", "topics", nil); !strings.Contains(got, "dm:mara+tove") || !strings.Contains(got, "waiting on you") {
		t.Errorf("the DM's new post doesn't tag mara:\n%s", got)
	}
}

// deletesFirst deletes a message's topic just before storing it: a post
// racing the topic's delete.
type deletesFirst struct {
	store.Messages
	topics store.Topics
}

func (d deletesFirst) Add(ctx context.Context, n store.NewMessage) (store.Message, error) {
	if n.TopicID != 0 {
		if _, err := d.topics.Delete(ctx, "ledger", n.TopicID, time.Time{}); err != nil {
			return store.Message{}, err
		}
	}
	return d.Messages.Add(ctx, n)
}

// A post to a topic deleted since it was found: an agent's is refused as an
// unknown topic, the CEO's is not found, and a hand-off or Foreman's notice
// opens the topic again.
func TestAPostRacingADelete(t *testing.T) {
	f := newFixture(t)
	f.posted("mara@ledger", map[string]any{"topic": "cal", "text": "x"})
	if err := f.m.Notify(ctx, "atlas@ledger", store.FromForeman, "mara@ledger", "", "merged"); err != nil {
		t.Fatal(err)
	}
	ceoTopic, err := f.m.OpenTopic(ctx, "ledger", NewTopic{Title: "Plan"})
	if err != nil {
		t.Fatal(err)
	}
	f.m.Messages = deletesFirst{Messages: f.db.Messages(), topics: f.db.Topics()}
	oldCal := f.topicID("cal")
	if _, err := f.m.Handoff(ctx, caller("tove"), "mara@ledger", "cal", "wt/ledger/tove/cal", "done"); err != nil {
		t.Fatal(err)
	}
	if again, err := f.db.Topics().ByName(ctx, "ledger", "", "cal"); err != nil || again.ID == oldCal || again.Posts != 1 {
		t.Errorf("the hand-off opened cal again: %+v %v", again, err)
	}
	f.refused("mara@ledger", "post", map[string]any{"topic": "cal", "text": "y"}, "unknown_topic")
	if _, err := f.m.PostIn(ctx, "ledger", ceoTopic.ID, NewPost{Text: "y", Tags: []string{"mara@ledger"}}); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("the CEO's post: %v", err)
	}
	old := f.topicID("foreman")
	if err := f.m.Notify(ctx, "atlas@ledger", store.FromForeman, "mara@ledger", "", "merged again"); err != nil {
		t.Fatal(err)
	}
	if again, err := f.db.Topics().ByName(ctx, "ledger", "", "foreman"); err != nil || again.ID == old || again.Posts != 1 {
		t.Errorf("foreman opened again: %+v %v", again, err)
	}
}

// The automatic delete takes a topic quiet for 30 days and a minute, an
// empty one by its creation, and keeps one quiet for 29 days; each delete
// sends topic.deleted and logs one line.
func TestTheAutomaticDelete(t *testing.T) {
	f := newFixture(t)
	logs := captureLogs(t)
	start := time.Now()
	f.posted("mara@ledger", map[string]any{"topic": "cal", "text": "draft it", "tags": []string{"tove"}})
	empty, err := f.m.OpenTopic(ctx, "ledger", NewTopic{Title: "Plan"})
	if err != nil {
		t.Fatal(err)
	}
	run := func(at time.Time) {
		t.Helper()
		if err := f.db.Topics().SetSweep(ctx, store.Sweep{LastAt: at.Add(-time.Hour), HoldUntil: at.Add(-time.Hour)}); err != nil {
			t.Fatal(err)
		}
		if err := f.m.DeleteQuiet(ctx, at); err != nil {
			t.Fatal(err)
		}
	}
	run(start.Add(29 * 24 * time.Hour))
	if list, _ := f.m.ListTopics(ctx, "ledger", ""); len(list) != 2 || len(f.published("topic.deleted")) != 0 {
		t.Fatalf("quiet for 29 days: %+v", list)
	}
	run(start.Add(QuietFor + time.Minute))
	if list, _ := f.m.ListTopics(ctx, "ledger", ""); len(list) != 0 {
		t.Errorf("quiet for 30 days: %+v", list)
	}
	got := f.published("topic.deleted")
	if len(got) != 2 || got[0].Data.(TopicDeletedEvent).TopicID == got[1].Data.(TopicDeletedEvent).TopicID ||
		(got[0].Data.(TopicDeletedEvent).TopicID != empty.ID && got[1].Data.(TopicDeletedEvent).TopicID != empty.ID) {
		t.Errorf("topic.deleted %+v", got)
	}
	if n := strings.Count(logs.String(), "deleted a quiet topic"); n != 2 {
		t.Errorf("%d lines logged:\n%s", n, logs)
	}
	if !strings.Contains(logs.String(), "name=cal") || !strings.Contains(logs.String(), "posts=1") {
		t.Errorf("the line misses the topic:\n%s", logs)
	}
}

// With no clock yet, the first run deletes nothing, logs why, and holds 30
// days; the next held run logs nothing new, and a gap that moves the hold
// logs again.
func TestTheFirstAutomaticRunHolds(t *testing.T) {
	f := newFixture(t)
	logs := captureLogs(t)
	f.posted("mara@ledger", map[string]any{"topic": "cal", "text": "x"})
	at := time.Now().Add(60 * 24 * time.Hour)
	if err := f.m.DeleteQuiet(ctx, at); err != nil {
		t.Fatal(err)
	}
	if list, _ := f.m.ListTopics(ctx, "ledger", ""); len(list) != 1 {
		t.Errorf("deleted on the first run: %+v", list)
	}
	if s, err := f.db.Topics().Sweep(ctx); err != nil || !s.LastAt.Equal(at.UTC()) || !s.HoldUntil.Equal(at.UTC().Add(QuietFor)) {
		t.Errorf("clock %+v %v", s, err)
	}
	if err := f.m.DeleteQuiet(ctx, at.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(logs.String(), "not deleting quiet topics"); n != 1 {
		t.Errorf("%d lines logged:\n%s", n, logs)
	}
	if err := f.m.DeleteQuiet(ctx, at.Add(3*24*time.Hour)); err != nil { // a gap inside the hold moves it
		t.Fatal(err)
	}
	if n := strings.Count(logs.String(), "not deleting quiet topics"); n != 2 {
		t.Errorf("%d lines logged after a gap:\n%s", n, logs)
	}
}

// captureLogs sends the default logger to a buffer for the test.
func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(before) })
	return &buf
}

var day0 = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

// hourly runs the clock guard every hour from from to to, and returns the
// runs that may delete.
func hourly(s *store.Sweep, from, to time.Time) []time.Time {
	var allowed []time.Time
	for now := from; !now.After(to); now = now.Add(time.Hour) {
		var held string
		*s, held = sweep(*s, now)
		if held == "" {
			allowed = append(allowed, now)
		}
	}
	return allowed
}

func days(n float64) time.Duration { return time.Duration(n * 24 * float64(time.Hour)) }

// The clock guard: after a gap of over a day, nothing goes for as long as
// the gap lasted, at most 30 days; a shorter gap holds nothing.
func TestTheClockGuard(t *testing.T) {
	for _, c := range []struct {
		name     string
		clock    store.Sweep
		from     time.Time
		firstRun time.Time // the first run that may delete
	}{
		{"never ran", store.Sweep{}, day0, day0.Add(QuietFor)},
		{"off 2.5 days", store.Sweep{LastAt: day0}, day0.Add(days(2.5)), day0.Add(days(5))},
		{"off 20 hours", store.Sweep{LastAt: day0}, day0.Add(20 * time.Hour), day0.Add(20 * time.Hour)},
		{"off 60 days", store.Sweep{LastAt: day0}, day0.Add(days(60)), day0.Add(days(90))},
		{"the clock went back 5 days", store.Sweep{LastAt: day0, HoldUntil: day0}, day0.Add(-days(5)), day0.Add(-days(5)).Add(QuietFor)},
	} {
		s := c.clock
		allowed := hourly(&s, c.from, c.from.Add(days(40)))
		if len(allowed) == 0 || !allowed[0].Equal(c.firstRun) {
			first := "none"
			if len(allowed) > 0 {
				first = allowed[0].String()
			}
			t.Errorf("%s: first delete %s, want %s", c.name, first, c.firstRun)
		}
	}
}

// A second gap inside a hold adds to it, never shortens it.
func TestASecondGapAddsToTheHold(t *testing.T) {
	s := store.Sweep{LastAt: day0}
	hourly(&s, day0.Add(days(10)), day0.Add(days(12)))
	if want := day0.Add(days(20)); !s.HoldUntil.Equal(want) {
		t.Fatalf("hold until %s, want %s", s.HoldUntil, want)
	}
	hourly(&s, day0.Add(days(13.5)), day0.Add(days(13.5)))
	if want := day0.Add(days(21.5)); !s.HoldUntil.Equal(want) {
		t.Errorf("hold until %s after a second gap, want %s", s.HoldUntil, want)
	}
}

// Off 3 days every week for 6 weeks, a topic quiet for 31 days is still
// deleted on a day Foreman runs (Revy, msg-1043).
func TestAWeeklyGapStillDeletes(t *testing.T) {
	s := store.Sweep{LastAt: day0.Add(-time.Hour)}
	quietSince := day0
	deleted := false
	for week := range 6 {
		from := day0.Add(days(float64(7 * week)))
		for _, at := range hourly(&s, from, from.Add(days(4))) {
			deleted = deleted || at.Sub(quietSince) > days(31)
		}
	}
	if !deleted {
		t.Error("never deleted")
	}
}
