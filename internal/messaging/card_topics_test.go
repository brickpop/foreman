package messaging

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/brickpop/foreman/internal/store"
)

// A member posts in any card's topic of its project, never tagged there, an
// archived card's included, and contributes there; a teammate it tags waits
// for its answer.
func TestAMemberPostsInAnyCardTopic(t *testing.T) {
	f := newFixture(t)
	hq := f.m.Config.(config).hq
	if err := os.MkdirAll(filepath.Join(hq, "backlog", "archive"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hq, "backlog", "archive", "old.md"), []byte("---\ntype: task\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.posted("mara@ledger", map[string]any{"topic": "cal", "text": "a card's topic"})
	f.posted("mara@ledger", map[string]any{"topic": "old", "text": "an archived card's topic"})

	// A contribution goes there too.
	if got, err := f.m.Contribute(ctx, caller("tove"), "cal", "Cal note", func() (string, error) { return "/x.md", nil }); err != nil || got.Topic != "cal" {
		t.Errorf("a contribution to cal: %+v %v", got, err)
	}

	id := f.posted("tove@ledger", map[string]any{"topic": "cal", "text": "a blocker", "tags": []string{"mara"}})
	msg, err := f.db.Messages().Get(ctx, id)
	if err != nil || len(msg.Tags) != 1 || msg.Tags[0].Instance != "mara@ledger" || !msg.Tags[0].Waits {
		t.Errorf("the post's tags %+v %v", msg.Tags, err)
	}
	waiting, err := f.db.Messages().Waiting(ctx, "atlas@ledger", "mara@ledger")
	if err != nil || len(waiting) != 1 || waiting[0].ID != id {
		t.Errorf("mara waits on %+v %v", waiting, err)
	}
	f.posted("tove@ledger", map[string]any{"topic": "old", "text": "a correction"})
}

// What stays closed to a member: foreman, a free topic it was tagged in and
// answered (another agent's or the CEO's), a card's slug with no topic, a
// deleted card topic's name; and a stopped team posts nowhere.
func TestWhatStaysClosedToAMember(t *testing.T) {
	f := newFixture(t)
	// Tagged once in foreman: still Foreman's alone.
	if err := f.m.Notify(ctx, "atlas@ledger", store.FromForeman, "tove@ledger", "", "merged"); err != nil {
		t.Fatal(err)
	}
	f.refused("tove@ledger", "post", map[string]any{"topic": "foreman", "text": "x"}, "not_allowed")
	// Tagged once in the lead's free topic, and answered.
	f.posted("mara@ledger", map[string]any{"topic": "mara:plan", "text": "plan?", "tags": []string{"tove"}})
	f.posted("tove@ledger", map[string]any{"topic": "mara:plan", "text": "here"})
	f.refused("tove@ledger", "post", map[string]any{"topic": "mara:plan", "text": "and also"}, "not_allowed")
	// The CEO's free topic.
	ceoTopic, err := f.m.OpenTopic(ctx, "ledger", NewTopic{Title: "Q3"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.PostIn(ctx, "ledger", ceoTopic.ID, NewPost{Text: "plan it", Tags: []string{"mara@ledger"}}); err != nil {
		t.Fatal(err)
	}
	f.refused("tove@ledger", "post", map[string]any{"topic": ceoTopic.Name, "text": "x"}, "not_allowed")
	// A card with no topic, then a card topic deleted: neither opens.
	f.refused("tove@ledger", "post", map[string]any{"topic": "cal", "text": "x"}, "not_allowed")
	f.posted("mara@ledger", map[string]any{"topic": "cal", "text": "a card's topic"})
	if err := f.m.DeleteTopic(ctx, "ledger", f.topicID("cal")); err != nil {
		t.Fatal(err)
	}
	f.refused("tove@ledger", "post", map[string]any{"topic": "cal", "text": "x"}, "not_allowed")
	if _, err := f.db.Topics().ByName(ctx, "ledger", "", "cal"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("a member's post opened cal: %v", err)
	}
	// A stopped team.
	f.posted("mara@ledger", map[string]any{"topic": "cal", "text": "again"})
	if err := f.db.Deployments().Stop(ctx, "atlas@ledger", ""); err != nil {
		t.Fatal(err)
	}
	f.refused("tove@ledger", "post", map[string]any{"topic": "cal", "text": "x"}, "deployment_stopped")
}

// The post tool says where a member may post with the session prompt's
// clause, word for word.
func TestThePostToolNamesCardTopics(t *testing.T) {
	for _, tool := range newFixture(t).m.Tools() {
		if tool.Name == "post" && !strings.Contains(tool.Description, "in any card's topic") {
			t.Errorf("post: %q", tool.Description)
		}
	}
}
