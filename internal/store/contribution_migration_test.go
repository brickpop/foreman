package store

import "testing"

// A contribution posted before 032 named its draft's host path in its text:
// the text keeps only the title, the path stays its link. Nothing else changes,
// a text not in that shape included, and running it again changes nothing.
func TestTheContributionTextMigrationDropsTheHostPath(t *testing.T) {
	path, raw := atVersion(t, 31)
	exec := func(q string) {
		t.Helper()
		if _, err := raw.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	exec(`INSERT INTO projects (id, created_at) VALUES ('ledger', '2026-11-01T00:00:00Z')`)
	exec(`INSERT INTO deployments (id, team_id, project_id, status, created_at) VALUES ('atlas@ledger', 'atlas', 'ledger', 'active', '2026-11-10T00:00:00Z')`)
	exec(`INSERT INTO topics (id, project_id, kind, name, opened_by, created_at) VALUES (1, 'ledger', 'free', 'tove:flaky', 'tove@ledger', '2026-11-10T00:00:00Z')`)
	exec(`INSERT INTO team_messages (id, deployment_id, topic_id, from_instance, kind, body, artifact_ref, created_at) VALUES
		(1, 'atlas@ledger', 1, 'tove@ledger', 'contribute', 'Flaky, in a way, test, in /home/ceo/files/shared/contributions/x.md.', '/home/ceo/files/shared/contributions/x.md', '2026-11-11T09:00:00Z'),
		(2, 'atlas@ledger', 1, 'tove@ledger', 'contribute', 'Contribution: Flaky test', '/y.md', '2026-11-11T09:01:00Z'),
		(3, 'atlas@ledger', 1, 'tove@ledger', 'contribute', 'Something else, in /other.md.', '/z.md', '2026-11-11T09:02:00Z'),
		(4, 'atlas@ledger', 1, 'tove@ledger', 'post', 'Done, in /home/ceo/x.md.', '/home/ceo/x.md', '2026-11-11T09:03:00Z')`)
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := Open(ctx, path) // applies 032
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for id, want := range map[int64][2]string{
		1: {"Contribution: Flaky, in a way, test", "/home/ceo/files/shared/contributions/x.md"},
		2: {"Contribution: Flaky test", "/y.md"},
		3: {"Something else, in /other.md.", "/z.md"},
		4: {"Done, in /home/ceo/x.md.", "/home/ceo/x.md"},
	} {
		m, err := db.Messages().Get(ctx, id)
		if err != nil || m.Body != want[0] || m.Artifact != want[1] {
			t.Errorf("message %d: %q %q %v, want %q %q", id, m.Body, m.Artifact, err, want[0], want[1])
		}
	}
}
