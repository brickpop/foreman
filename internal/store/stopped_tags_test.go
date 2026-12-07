package store

import "testing"

// 033 makes message_tags again to allow stopped: every row comes through as
// it was, and a tag can then be stopped while it waits, once.
func TestTagsCanBeStopped(t *testing.T) {
	path, raw := atVersion(t, 32)
	exec := func(q string) {
		t.Helper()
		if _, err := raw.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	exec(`INSERT INTO projects (id, created_at) VALUES ('ledger', '2026-11-01T00:00:00Z')`)
	exec(`INSERT INTO deployments (id, team_id, project_id, status, created_at) VALUES ('atlas@ledger', 'atlas', 'ledger', 'active', '2026-11-10T00:00:00Z')`)
	exec(`INSERT INTO topics (id, project_id, kind, name, opened_by, created_at) VALUES (1, 'ledger', 'free', 'ceo:plan', 'ceo', '2026-11-10T00:00:00Z')`)
	exec(`INSERT INTO team_messages (id, deployment_id, topic_id, from_instance, kind, body, created_at) VALUES
		(1, 'atlas@ledger', 1, 'ceo', 'post', 'plan?', '2026-11-11T09:00:00Z'),
		(2, 'atlas@ledger', 1, 'tove@ledger', 'post', 'here', '2026-11-11T09:01:00Z')`)
	exec(`INSERT INTO message_tags (message_id, instance, waits, state, reason, delivered_at, answered_by) VALUES
		(1, 'tove@ledger', 1, 'delivered', NULL, '2026-11-11T09:00:05Z', 2),
		(1, 'ivo@ledger', 1, 'queued', NULL, NULL, NULL),
		(1, 'mara@ledger', 1, 'failed', 'its session is gone', NULL, NULL),
		(2, 'ceo', 0, 'expired', 'stopped', NULL, NULL)`)
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := Open(ctx, path) // applies 033
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	msg, err := db.Messages().Get(ctx, 1)
	if err != nil || len(msg.Tags) != 3 {
		t.Fatalf("%+v %v", msg, err)
	}
	byAgent := map[string]Tag{}
	for _, tag := range msg.Tags {
		byAgent[tag.Instance] = tag
	}
	if tag := byAgent["tove@ledger"]; tag.State != MessageDelivered || tag.AnsweredBy != 2 || tag.DeliveredAt.IsZero() {
		t.Errorf("tove %+v", tag)
	}
	if tag := byAgent["mara@ledger"]; tag.State != MessageFailed || tag.Reason != "its session is gone" {
		t.Errorf("mara %+v", tag)
	}
	if answer, _ := db.Messages().Get(ctx, 2); len(answer.Tags) != 1 || answer.Tags[0].State != MessageExpired || answer.Tags[0].Waits {
		t.Errorf("the answer's tag %+v", answer.Tags)
	}

	for _, c := range []struct {
		instance string
		want     bool
	}{
		{"ivo@ledger", true},   // waiting, queued: stopped
		{"ivo@ledger", false},  // stopped already
		{"tove@ledger", false}, // answered
		{"mara@ledger", true},  // failed, still unanswered: it waits on, so it can stop
		{"nobody@ledger", false},
	} {
		if got, err := db.Messages().StopWaiting(ctx, 1, c.instance); err != nil || got != c.want {
			t.Errorf("stop %s: %v %v, want %v", c.instance, got, err, c.want)
		}
	}
	if queued, _ := db.Messages().Queued(ctx, "atlas@ledger", "ivo@ledger"); len(queued) != 0 {
		t.Errorf("a stopped tag is still queued: %+v", queued)
	}
	if waiting, _ := db.Messages().Waiting(ctx, "atlas@ledger", "ivo@ledger"); len(waiting) != 0 {
		t.Errorf("a stopped tag still waits: %+v", waiting)
	}
	// A delivery under way can't undo it.
	if err := db.Messages().SetState(ctx, "ivo@ledger", []int64{1}, MessageDelivered, ""); err != nil {
		t.Fatal(err)
	}
	msg, _ = db.Messages().Get(ctx, 1)
	for _, tag := range msg.Tags {
		if tag.Instance == "ivo@ledger" && tag.State != MessageStopped {
			t.Errorf("after a delivery: %+v", tag)
		}
	}
}
