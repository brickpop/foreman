package store

import (
	"strings"
	"testing"
)

// 034 indexes the tags by the message that answered them: looking up which
// messages answer the CEO's tags searches that index, never scans the tags.
func TestAnswersAreLookedUpByIndex(t *testing.T) {
	db := open(t)
	rows, err := db.sql.QueryContext(ctx, `EXPLAIN QUERY PLAN SELECT DISTINCT t.answered_by FROM message_tags t
		JOIN team_messages q ON q.id = t.message_id WHERE q.from_instance = ? AND t.answered_by IN (?, ?)`, FromCEO, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, detail)
	}
	if got := strings.Join(plan, "\n"); !strings.Contains(got, "USING INDEX message_tags_answered") {
		t.Errorf("the plan:\n%s", got)
	}
}
