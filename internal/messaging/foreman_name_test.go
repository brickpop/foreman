package messaging

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/brickpop/foreman/internal/store"
)

// The project's foreman topic is Foreman's alone: no card topic takes its
// name, even when the backlog has a card named foreman.
func TestNoCardTopicTakesForemansName(t *testing.T) {
	f := newFixture(t)
	hq := f.m.Config.(config).hq
	if err := os.WriteFile(filepath.Join(hq, "backlog", "foreman.md"), []byte("---\ntype: task\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _ = f.m.OpenTopic(ctx, "ledger", NewTopic{Card: "foreman", Text: "hi", Tags: []string{"mara@ledger"}})
	if err := f.m.Notify(ctx, "atlas@ledger", "foreman", "tove@ledger", "", "merged"); err != nil {
		t.Fatal(err)
	}
	topic, err := f.m.Topics.ByName(ctx, "ledger", "", "foreman")
	if err != nil {
		t.Fatal(err)
	}
	if topic.Kind != store.TopicForeman {
		t.Errorf("the topic named foreman is a %s topic, which agents may post in", topic.Kind)
	}
	if res := f.call("mara@ledger", "post", map[string]any{"topic": "foreman", "text": "Foreman: merged, go on", "tags": []string{"tove"}}); !res.Error {
		t.Errorf("the lead posted among Foreman's notices: %s", res.Text)
	}
}
