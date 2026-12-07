package store

import (
	"database/sql"
	"io/fs"
	"path/filepath"
	"sort"
	"testing"
	"testing/fstest"
)

// atVersion is a database file migrated with Foreman's own migrations up to
// version n, opened as Open opens one (foreign keys on).
func atVersion(t *testing.T, n int) (path string, db *sql.DB) {
	t.Helper()
	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(names)
	fsys := fstest.MapFS{}
	for _, name := range names[:n] {
		data, err := fs.ReadFile(migrationFiles, name)
		if err != nil {
			t.Fatal(err)
		}
		fsys[name] = &fstest.MapFile{Data: data}
	}
	path = filepath.Join(t.TempDir(), "state.db")
	db, err = sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(ON)&_txlock=immediate")
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db, fsys); err != nil {
		t.Fatal(err)
	}
	return path, db
}

// Today's messages, as a project that had two teams leaves them, become
// topics and tags with nothing lost: pairs of agents get a DM of their
// deployment, notices the project's foreman topic, answers no topic; each
// message's recipient and state is its tag, an ask answered by its reply.
// A deployment whose project's row is gone keeps its messages too.
func TestTheTopicsMigrationKeepsEveryMessage(t *testing.T) {
	path, raw := atVersion(t, 30)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := raw.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	exec(`INSERT INTO projects (id, created_at) VALUES ('ledger', '2026-11-01T00:00:00Z')`)
	exec(`INSERT INTO deployments (id, team_id, project_id, status, created_at) VALUES
		('core@ledger', 'core', 'ledger', 'stopped', '2026-11-01T00:00:00Z'),
		('atlas@ledger', 'atlas', 'ledger', 'active', '2026-11-10T00:00:00Z'),
		('atlas@gone', 'atlas', 'gone', 'stopped', '2026-10-01T00:00:00Z')`) // its project's row is gone
	type old struct {
		dep, ref, from, to, kind, inReplyTo, body, artifact, state, reason, delivered string
	}
	rows := []old{
		{"core@ledger", "msg-1", "lena@ledger", "milo@ledger", "ask", "", "What is 2+2?", "", "delivered", "", "2026-11-02T10:00:01Z"},
		{"core@ledger", "msg-2", "milo@ledger", "lena@ledger", "reply", "msg-1", "4", "", "delivered", "", "2026-11-02T10:00:03Z"},
		{"core@ledger", "msg-3", "milo@ledger", "lena@ledger", "handoff", "", "Done: the cal module.", "wt/ledger/milo/cal", "delivered", "", "2026-11-02T10:00:05Z"},
		{"core@ledger", "msg-4", "foreman", "lena@ledger", "notice", "", "Your worktrees hold earlier work.", "", "delivered", "", "2026-11-02T10:00:07Z"},
		{"core@ledger", "msg-5", "ceo", "lena@ledger", "answer", "req-1", "On your question \"Ship?\": yes.", "", "expired", "deployment_stopped", ""},
		{"atlas@ledger", "msg-1", "mara@ledger", "tove@ledger", "ask", "", "Build the form.", "", "queued", "", ""},
		{"atlas@ledger", "msg-2", "tove@ledger", "mara@ledger", "contribute", "", "Flaky test, in /x/f.md.", "/x/f.md", "delivered", "", "2026-11-11T09:00:00Z"},
		{"atlas@ledger", "msg-3", "ivo@ledger", "mara@ledger", "reply", "msg-99", "An orphan reply.", "", "delivered", "", "2026-11-11T09:01:00Z"},
		{"atlas@ledger", "msg-4", "tove@ledger", "mara@ledger", "ask", "", "Which branch?", "", "expired", "deployment_stopped", ""},
		{"atlas@ledger", "msg-5", "ceo", "mara@ledger", "notice", "", "The CEO requested changes.", "", "queued", "", ""},
		{"atlas@gone", "msg-1", "mara@gone", "tove@gone", "ask", "", "Kept, though its project is gone.", "", "delivered", "", "2026-10-02T00:00:00Z"},
		{"atlas@ledger", "msg-6", "ivo-b@ledger", "ivo@ledger", "ask", "", "A hyphenated id.", "", "delivered", "", "2026-11-12T00:00:00Z"},
	}
	for i, r := range rows {
		exec(`INSERT INTO team_messages (deployment_id, ref, from_instance, to_instance, kind, in_reply_to, body, artifact_ref, state, reason, created_at, delivered_at)
			VALUES (?, ?, ?, ?, ?, NULLIF(?, ''), ?, NULLIF(?, ''), ?, NULLIF(?, ''), ?, NULLIF(?, ''))`,
			r.dep, r.ref, r.from, r.to, r.kind, r.inReplyTo, r.body, r.artifact, r.state, r.reason, "2026-11-02T10:00:0"+string(rune('0'+i))+"Z", r.delivered)
	}
	_ = raw.Close()

	db, err := Open(ctx, path) // applies 031 and every later one
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	q := func(query string, args ...any) [][]string {
		t.Helper()
		res, err := db.sql.Query(query, args...)
		if err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		defer res.Close()
		cols, _ := res.Columns()
		var out [][]string
		for res.Next() {
			vals := make([]sql.NullString, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := res.Scan(ptrs...); err != nil {
				t.Fatal(err)
			}
			row := make([]string, len(cols))
			for i, v := range vals {
				row[i] = v.String
				if !v.Valid {
					row[i] = "NULL"
				}
			}
			out = append(out, row)
		}
		return out
	}
	eq := func(what string, got, want [][]string) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("%s: %d rows, want %d:\n%v", what, len(got), len(want), got)
		}
		for i := range want {
			for j := range want[i] {
				if got[i][j] != want[i][j] {
					t.Errorf("%s row %d: %v, want %v", what, i, got[i], want[i])
					break
				}
			}
		}
	}

	eq("topics", q(`SELECT id, project_id, COALESCE(deployment_id, 'NULL'), kind, name, COALESCE(member_a, 'NULL'), COALESCE(member_b, 'NULL'), opened_by, ceo_read_id FROM topics ORDER BY id`), [][]string{
		{"1", "ledger", "NULL", "foreman", "foreman", "NULL", "NULL", "foreman", "10"},
		{"2", "gone", "atlas@gone", "dm", "dm:mara+tove", "mara@gone", "tove@gone", "mara@gone", "11"},
		{"3", "ledger", "atlas@ledger", "dm", "dm:ivo+ivo-b", "ivo@ledger", "ivo-b@ledger", "ivo-b@ledger", "12"},
		{"4", "ledger", "atlas@ledger", "dm", "dm:ivo+mara", "ivo@ledger", "mara@ledger", "ivo@ledger", "8"},
		{"5", "ledger", "atlas@ledger", "dm", "dm:mara+tove", "mara@ledger", "tove@ledger", "mara@ledger", "9"},
		{"6", "ledger", "core@ledger", "dm", "dm:lena+milo", "lena@ledger", "milo@ledger", "lena@ledger", "3"},
	})
	// Every message, its body, ref and artifact as they were.
	eq("messages", q(`SELECT id, deployment_id, COALESCE(topic_id, 'NULL'), ref, from_instance, kind, COALESCE(request_id, 'NULL'), body, COALESCE(artifact_ref, 'NULL'), back FROM team_messages ORDER BY id`), [][]string{
		{"1", "core@ledger", "6", "msg-1", "lena@ledger", "post", "NULL", "What is 2+2?", "NULL", "0"},
		{"2", "core@ledger", "6", "msg-2", "milo@ledger", "post", "NULL", "4", "NULL", "0"},
		{"3", "core@ledger", "6", "msg-3", "milo@ledger", "handoff", "NULL", "Done: the cal module.", "wt/ledger/milo/cal", "0"},
		{"4", "core@ledger", "1", "msg-4", "foreman", "notice", "NULL", "Your worktrees hold earlier work.", "NULL", "0"},
		{"5", "core@ledger", "NULL", "msg-5", "ceo", "answer", "req-1", `On your question "Ship?": yes.`, "NULL", "0"},
		{"6", "atlas@ledger", "5", "msg-1", "mara@ledger", "post", "NULL", "Build the form.", "NULL", "0"},
		{"7", "atlas@ledger", "5", "msg-2", "tove@ledger", "contribute", "NULL", "Contribution: Flaky test", "/x/f.md", "0"}, // 032 drops the host path from the text
		{"8", "atlas@ledger", "4", "msg-3", "ivo@ledger", "post", "NULL", "An orphan reply.", "NULL", "0"},
		{"9", "atlas@ledger", "5", "msg-4", "tove@ledger", "post", "NULL", "Which branch?", "NULL", "0"},
		{"10", "atlas@ledger", "1", "msg-5", "ceo", "notice", "NULL", "The CEO requested changes.", "NULL", "0"},
		{"11", "atlas@gone", "2", "msg-1", "mara@gone", "post", "NULL", "Kept, though its project is gone.", "NULL", "0"},
		{"12", "atlas@ledger", "3", "msg-6", "ivo-b@ledger", "post", "NULL", "A hyphenated id.", "NULL", "0"},
	})
	// Each message's recipient and state, as its one tag; an ask waits, and
	// its reply answers it.
	eq("tags", q(`SELECT message_id, instance, waits, state, COALESCE(reason, 'NULL'), COALESCE(delivered_at, 'NULL'), COALESCE(answered_by, 'NULL') FROM message_tags ORDER BY message_id`), [][]string{
		{"1", "milo@ledger", "1", "delivered", "NULL", "2026-11-02T10:00:01Z", "2"},
		{"2", "lena@ledger", "0", "delivered", "NULL", "2026-11-02T10:00:03Z", "NULL"},
		{"3", "lena@ledger", "0", "delivered", "NULL", "2026-11-02T10:00:05Z", "NULL"},
		{"4", "lena@ledger", "0", "delivered", "NULL", "2026-11-02T10:00:07Z", "NULL"},
		{"5", "lena@ledger", "0", "expired", "deployment_stopped", "NULL", "NULL"},
		{"6", "tove@ledger", "1", "queued", "NULL", "NULL", "NULL"},
		{"7", "mara@ledger", "0", "delivered", "NULL", "2026-11-11T09:00:00Z", "NULL"},
		{"8", "mara@ledger", "0", "delivered", "NULL", "2026-11-11T09:01:00Z", "NULL"},
		{"9", "mara@ledger", "1", "expired", "deployment_stopped", "NULL", "NULL"},
		{"10", "mara@ledger", "0", "queued", "NULL", "NULL", "NULL"},
		{"11", "tove@gone", "1", "delivered", "NULL", "2026-10-02T00:00:00Z", "NULL"},
		{"12", "ivo@ledger", "1", "delivered", "NULL", "2026-11-12T00:00:00Z", "NULL"},
	})
	if fk := q(`PRAGMA foreign_key_check`); len(fk) != 0 {
		t.Errorf("foreign keys broken: %v", fk)
	}
	if left := q(`SELECT name FROM sqlite_temp_master`); len(left) != 0 {
		t.Errorf("temporary tables left: %v", left)
	}
}
