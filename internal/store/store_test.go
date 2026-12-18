package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"
)

var ctx = context.Background()

func open(t *testing.T) *DB {
	t.Helper()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func version(t *testing.T, db *sql.DB) int {
	t.Helper()
	var v int
	if err := db.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

// --- opening and migrations --------------------------------------------------

func TestOpenCreatesTheSchemaAndReopensWithTheData(t *testing.T) {
	// Home folders may have spaces and characters a SQLite URI treats specially.
	path := filepath.Join(t.TempDir(), "my work#space?x=1 100%", "state.db")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	db, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("state.db not where asked: %v", err)
	}
	// The schema version is the number of migrations: no constant to bump.
	if files, _ := fs.Glob(migrationFiles, "migrations/*.sql"); version(t, db.sql) != len(files) || len(files) == 0 {
		t.Errorf("version %d after the first open, %d migrations", version(t, db.sql), len(files))
	}
	var mode string
	_ = db.sql.QueryRow("PRAGMA journal_mode").Scan(&mode)
	if mode != "wal" {
		t.Errorf("journal mode %q, want wal", mode)
	}
	if _, err := db.Deployments().Deploy(ctx, "atlas", "ledger"); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	again, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer again.Close()
	if _, err := again.Deployments().Get(ctx, "atlas@ledger"); err != nil {
		t.Errorf("data lost on reopen: %v", err)
	}
}

func TestANewerDatabaseIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.db")
	db, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = db.sql.Exec("PRAGMA user_version = 99")
	_ = db.Close()
	if _, err := Open(ctx, path); !errors.Is(err, ErrTooNew) {
		t.Errorf("open of a newer database: %v", err)
	}
}

func rawDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "x.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func migrations(files ...string) fstest.MapFS {
	fsys := fstest.MapFS{}
	for i := 0; i < len(files); i += 2 {
		fsys["migrations/"+files[i]] = &fstest.MapFile{Data: []byte(files[i+1])}
	}
	return fsys
}

// Each step applies only what is new: a database at version 1 gets 2 and 3.
func TestMigrationsApplyFromEveryEarlierVersion(t *testing.T) {
	all := []string{
		"001_a.sql", "CREATE TABLE a (x INTEGER);",
		"002_b.sql", "CREATE TABLE b (x INTEGER);",
		"003_a_y.sql", "ALTER TABLE a ADD COLUMN y TEXT;",
	}
	for from := 0; from <= 3; from++ {
		db := rawDB(t)
		if err := migrate(ctx, db, migrations(all[:2*from]...)); err != nil {
			t.Fatalf("to %d: %v", from, err)
		}
		if err := migrate(ctx, db, migrations(all...)); err != nil {
			t.Fatalf("from %d: %v", from, err)
		}
		if v := version(t, db); v != 3 {
			t.Errorf("from %d: version %d", from, v)
		}
		if _, err := db.Exec("INSERT INTO a (x, y) VALUES (1, 'y'); INSERT INTO b (x) VALUES (1)"); err != nil {
			t.Errorf("from %d: schema incomplete: %v", from, err)
		}
	}
}

// A failing migration leaves the database at the last good version, with
// nothing of the failed one applied.
func TestAFailedMigrationIsRolledBack(t *testing.T) {
	db := rawDB(t)
	err := migrate(ctx, db, migrations(
		"001_a.sql", "CREATE TABLE a (x INTEGER);",
		"002_bad.sql", "CREATE TABLE b (x INTEGER); THIS IS NOT SQL;",
	))
	if err == nil || !strings.Contains(err.Error(), "002_bad.sql") {
		t.Fatalf("err = %v, want one naming 002_bad.sql", err)
	}
	if v := version(t, db); v != 1 {
		t.Errorf("version %d, want 1", v)
	}
	if _, err := db.Exec("INSERT INTO b (x) VALUES (1)"); err == nil {
		t.Error("half of the failed migration was applied")
	}
}

func TestMigrationsMustBeNumberedWithoutGaps(t *testing.T) {
	err := migrate(ctx, rawDB(t), migrations(
		"001_a.sql", "CREATE TABLE a (x INTEGER);",
		"003_c.sql", "CREATE TABLE c (x INTEGER);",
	))
	if err == nil || !strings.Contains(err.Error(), "out of sequence") {
		t.Errorf("a gap was accepted: %v", err)
	}
}

// --- deployments -------------------------------------------------------------

// The lookups every list of reviews or of a pipeline runs, once per row, read an
// index: a scan of the whole table each made listing the reviews grow with the
// square of their number.
func TestHotLookupsUseAnIndex(t *testing.T) {
	db := open(t)
	for _, q := range []string{
		"SELECT * FROM merge_requests WHERE review_id = 'rev-1'",
		"SELECT * FROM merge_requests WHERE project_id = 'p'",
		"SELECT * FROM requests WHERE status = 'open' AND kind = 'review' AND review_id = 'rev-1'",
		"SELECT * FROM work_items w WHERE w.deployment_id = 'a@p' AND w.branch = 'b'",
		"SELECT * FROM review_comments WHERE review_id = 'rev-1'",
	} {
		rows, err := db.sql.Query("EXPLAIN QUERY PLAN " + q)
		if err != nil {
			t.Fatal(err)
		}
		var plan []string
		for rows.Next() {
			var id, parent, unused int
			var detail string
			if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
				t.Fatal(err)
			}
			plan = append(plan, detail)
		}
		_ = rows.Close()
		if !slices.ContainsFunc(plan, func(d string) bool { return strings.Contains(d, "USING INDEX") }) {
			t.Errorf("%s scans: %v", q, plan)
		}
	}
}

func TestDeployStopAndRedeploy(t *testing.T) {
	deps := open(t).Deployments()
	before := time.Now().Add(-time.Second)
	d, err := deps.Deploy(ctx, "atlas", "ledger")
	if err != nil {
		t.Fatal(err)
	}
	if d.ID != "atlas@ledger" || d.Status != DeploymentActive || d.CreatedAt.Before(before) || !d.StoppedAt.IsZero() {
		t.Errorf("deployed %+v", d)
	}
	if _, err := deps.Deploy(ctx, "atlas", "ledger"); !errors.Is(err, ErrActive) {
		t.Errorf("second deploy while active: %v", err)
	}

	if err := deps.Stop(ctx, d.ID, ""); err != nil {
		t.Fatal(err)
	}
	stopped, _ := deps.Get(ctx, d.ID)
	if stopped.Status != DeploymentStopped || stopped.StoppedAt.IsZero() {
		t.Errorf("stopped %+v", stopped)
	}
	if err := deps.Stop(ctx, d.ID, ""); err != nil {
		t.Errorf("stopping twice: %v", err)
	}
	if again, _ := deps.Get(ctx, d.ID); !again.StoppedAt.Equal(stopped.StoppedAt) {
		t.Error("stopping twice moved stopped_at")
	}

	// Re-deploying reactivates the same row: same id and creation.
	r, err := deps.Deploy(ctx, "atlas", "ledger")
	if err != nil {
		t.Fatal(err)
	}
	if r.ID != d.ID || r.Status != DeploymentActive || !r.CreatedAt.Equal(d.CreatedAt) || !r.StoppedAt.IsZero() {
		t.Errorf("redeployed %+v, first %+v", r, d)
	}
}

func TestDeploymentLookupsAndRules(t *testing.T) {
	deps := open(t).Deployments()
	if _, err := deps.Get(ctx, "nobody@nowhere"); !errors.Is(err, ErrNotFound) {
		t.Errorf("get unknown: %v", err)
	}
	if err := deps.Stop(ctx, "nobody@nowhere", ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("stop unknown: %v", err)
	}
	for _, pair := range [][2]string{{"atlas", "relay"}, {"atlas", "ledger"}} {
		if _, err := deps.Deploy(ctx, pair[0], pair[1]); err != nil {
			t.Fatal(err)
		}
	}
	// One team per project: another is refused until the first stops.
	if _, err := deps.Deploy(ctx, "build", "ledger"); !errors.Is(err, ErrProjectTaken) {
		t.Errorf("a second team on ledger: %v", err)
	}
	if err := deps.Stop(ctx, "atlas@ledger", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := deps.Deploy(ctx, "build", "ledger"); err != nil {
		t.Fatal(err)
	}
	// Nor can the first come back while the second is there.
	if _, err := deps.Deploy(ctx, "atlas", "ledger"); !errors.Is(err, ErrProjectTaken) {
		t.Errorf("atlas back on ledger beside build: %v", err)
	}
	list, err := deps.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, d := range list {
		ids = append(ids, d.ID)
	}
	if got := strings.Join(ids, ","); got != "atlas@ledger,atlas@relay,build@ledger" {
		t.Errorf("List = %s", got)
	}
}

// The index holds the invariant even past Deploy's check: a second active
// deployment on a project can't be written at all.
func TestOneActiveDeploymentPerProjectInTheSchema(t *testing.T) {
	db := open(t)
	if _, err := db.Deployments().Deploy(ctx, "atlas", "ledger"); err != nil {
		t.Fatal(err)
	}
	insert := "INSERT INTO deployments (id, team_id, project_id, created_at, status) VALUES (?, ?, 'ledger', '2026-10-31T00:00:00Z', ?)"
	if _, err := db.sql.Exec(insert, "build@ledger", "build", DeploymentActive); err == nil {
		t.Error("a second active deployment on ledger was written")
	}
	if _, err := db.sql.Exec(insert, "orion@ledger", "orion", DeploymentStopped); err != nil {
		t.Errorf("a stopped one beside it: %v", err)
	}
}

// Two simultaneous deploys of one pair: exactly one wins, the other is told.
func TestConcurrentDeploysOfOnePair(t *testing.T) {
	deps := open(t).Deployments()
	const n = 64
	errs := make(chan error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := deps.Deploy(ctx, "atlas", "ledger")
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	won := 0
	for err := range errs {
		switch {
		case err == nil:
			won++
		case !errors.Is(err, ErrActive):
			t.Errorf("unexpected error: %v", err)
		}
	}
	if won != 1 {
		t.Errorf("%d deploys succeeded, want 1", won)
	}
}

// --- instances ---------------------------------------------------------------

func deployed(t *testing.T, db *DB, team, project string) {
	t.Helper()
	if _, err := db.Deployments().Deploy(ctx, team, project); err != nil {
		t.Fatal(err)
	}
}

func TestInstanceRoundTripsEveryField(t *testing.T) {
	db := open(t)
	deployed(t, db, "atlas", "ledger")
	at := time.Date(2026, 10, 14, 9, 30, 0, 123456789, time.UTC)
	full := Instance{
		ID: "mara@ledger", DeploymentID: "atlas@ledger", AgentID: "mara", Status: "running",
		Task: "LED-44", PID: 4242, PtyID: "c0ffee",
		Harness: "claude-code", Profile: "work", HarnessSessionID: "s-1", StartedAt: at, Restarts: 2,
		StopReason: "app has no branch main", PromptHash: "9f2c", MountedRepos: []string{"app", "lib"},
	}
	bare := Instance{ID: "tove@ledger", DeploymentID: "atlas@ledger", AgentID: "tove", Status: "starting",
		Harness: "claude-code"}
	// A run that mounted no repo is not one from before they were kept.
	none := Instance{ID: "ines@ledger", DeploymentID: "atlas@ledger", AgentID: "ines", Status: "starting",
		Harness: "claude-code", MountedRepos: []string{}}
	for _, want := range []Instance{full, bare, none} {
		if err := db.Instances().Put(ctx, want); err != nil {
			t.Fatal(err)
		}
		got, err := db.Instances().Get(ctx, want.ID)
		if err != nil {
			t.Fatal(err)
		}
		if !got.StartedAt.Equal(want.StartedAt) {
			t.Errorf("started %v, want %v", got.StartedAt, want.StartedAt)
		}
		got.StartedAt, want.StartedAt = time.Time{}, time.Time{}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %+v\nwant %+v", got, want)
		}
	}
}

func TestPutReplacesTheWholeInstance(t *testing.T) {
	db := open(t)
	deployed(t, db, "atlas", "ledger")
	inst := Instance{ID: "mara@ledger", DeploymentID: "atlas@ledger", AgentID: "mara", Status: "running", Task: "LED-44",
		Harness: "claude-code"}
	_ = db.Instances().Put(ctx, inst)
	inst.Status, inst.Task, inst.Restarts = "stopped", "", 1
	if err := db.Instances().Put(ctx, inst); err != nil {
		t.Fatal(err)
	}
	got, _ := db.Instances().Get(ctx, inst.ID)
	if got.Status != "stopped" || got.Task != "" || got.Restarts != 1 {
		t.Errorf("after replace %+v", got)
	}
}

func TestInstanceRules(t *testing.T) {
	db := open(t)
	deployed(t, db, "atlas", "ledger")
	ok := Instance{ID: "mara@ledger", DeploymentID: "atlas@ledger", AgentID: "mara", Status: "running", Harness: "claude-code"}
	for name, bad := range map[string]func(Instance) Instance{
		"unknown deployment": func(i Instance) Instance { i.DeploymentID = "ghost@ledger"; return i },
		"unknown status":     func(i Instance) Instance { i.Status = "napping"; return i },
		"negative restarts":  func(i Instance) Instance { i.Restarts = -1; return i },
	} {
		if err := db.Instances().Put(ctx, bad(ok)); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if _, err := db.Instances().Get(ctx, "nobody@ledger"); !errors.Is(err, ErrNotFound) {
		t.Errorf("get unknown: %v", err)
	}
}

func TestListReturnsOneDeploymentsInstances(t *testing.T) {
	db := open(t)
	deployed(t, db, "atlas", "ledger")
	deployed(t, db, "atlas", "relay")
	for _, i := range []Instance{
		{ID: "tove@ledger", DeploymentID: "atlas@ledger"},
		{ID: "mara@ledger", DeploymentID: "atlas@ledger"},
		{ID: "mara@relay", DeploymentID: "atlas@relay"},
	} {
		i.AgentID, i.Status, i.Harness = "a", "idle", "claude-code"
		if err := db.Instances().Put(ctx, i); err != nil {
			t.Fatal(err)
		}
	}
	list, err := db.Instances().List(ctx, "atlas@ledger")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].ID != "mara@ledger" || list[1].ID != "tove@ledger" {
		t.Errorf("List = %+v", list)
	}
	if none, _ := db.Instances().List(ctx, "build@ledger"); len(none) != 0 {
		t.Errorf("List of an unknown deployment = %+v", none)
	}
}

// WAL: readers are never blocked by a write in progress.
func TestReadsDoNotWaitForAWrite(t *testing.T) {
	db := open(t)
	deployed(t, db, "atlas", "ledger")
	tx, err := db.sql.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec("UPDATE deployments SET stop_reason = 'changing' WHERE id = 'atlas@ledger'"); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		d, err := db.Deployments().Get(ctx, "atlas@ledger")
		if err == nil && d.StopReason != "" {
			err = errors.New("read saw an uncommitted write: " + d.StopReason)
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(time.Second):
		t.Fatal("a read waited for the open write")
	}
}

// --- team messages ------------------------------------------------------------

func deployTwo(t *testing.T, db *DB) {
	t.Helper()
	for _, p := range []string{"ledger", "relay"} {
		if _, err := db.Deployments().Deploy(ctx, "atlas", p); err != nil {
			t.Fatal(err)
		}
	}
}

// deployTopics deploys atlas on ledger and relay, their projects made.
func deployTopics(t *testing.T, db *DB) {
	t.Helper()
	for _, p := range []string{"ledger", "relay"} {
		if err := db.Projects().Create(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	deployTwo(t, db)
}

func post(t *testing.T, m Messages, n NewMessage) Message {
	t.Helper()
	msg, err := m.Add(ctx, n)
	if err != nil {
		t.Fatal(err)
	}
	return msg
}

func tagList(tags []Tag) []string {
	var out []string
	for _, t := range tags {
		out = append(out, fmt.Sprintf("%s waits=%v %s", t.Instance, t.Waits, t.State))
	}
	return out
}

// A message is stored with its tags, queued, and its topic made with it when
// asked; each agent's queue is its own deployment's.
func TestAMessageAndItsTags(t *testing.T) {
	db := open(t)
	deployTopics(t, db)
	m := db.Messages()
	dm := &Topic{ProjectID: "ledger", DeploymentID: "atlas@ledger", Kind: TopicDM, Name: "dm:mara+tove", MemberA: "mara@ledger", MemberB: "tove@ledger", OpenedBy: "mara@ledger"}
	ask := post(t, m, NewMessage{Message: Message{DeploymentID: "atlas@ledger", From: "mara@ledger", Kind: "post", Body: "build cal", Back: 2,
		Tags: []Tag{{Instance: "tove@ledger", Waits: true}}}, Open: dm})
	if ask.TopicID == 0 || ask.TopicID != dm.ID || ask.CreatedAt.IsZero() || ask.Ref != "" {
		t.Errorf("stored %+v", ask)
	}
	got, err := m.Get(ctx, ask.ID)
	if err != nil || got.Body != "build cal" || got.Back != 2 || !slices.Equal(tagList(got.Tags), []string{"tove@ledger waits=true queued"}) {
		t.Errorf("get %+v %v", got, err)
	}
	if topic, err := db.Topics().ByName(ctx, "ledger", "atlas@ledger", "dm:mara+tove"); err != nil || topic.ID != dm.ID || topic.MemberB != "tove@ledger" {
		t.Errorf("topic %+v %v", topic, err)
	}
	if q, _ := m.Queued(ctx, "atlas@ledger", "tove@ledger"); len(q) != 1 || q[0].ID != ask.ID {
		t.Errorf("queued for tove: %+v", q)
	}
	if q, _ := m.Queued(ctx, "atlas@relay", "tove@ledger"); len(q) != 0 {
		t.Errorf("queued in another deployment: %+v", q)
	}
	if err := m.SetState(ctx, "tove@ledger", []int64{ask.ID}, MessageDelivered, ""); err != nil {
		t.Fatal(err)
	}
	if got, _ := m.Get(ctx, ask.ID); got.Tags[0].State != MessageDelivered || got.Tags[0].DeliveredAt.IsZero() || !got.Tags[0].Waiting() {
		t.Errorf("delivered: %+v", got.Tags)
	}
	if q, _ := m.Queued(ctx, "atlas@ledger", "tove@ledger"); len(q) != 0 {
		t.Errorf("still queued: %+v", q)
	}
	if w, _ := m.Waiting(ctx, "atlas@ledger", "tove@ledger"); len(w) != 1 || w[0].ID != ask.ID {
		t.Errorf("waiting on tove: %+v", w)
	}
}

// A message in a topic answers every tag its author waits on there, from its
// own deployment only, and reaches the agents who tagged it (not the CEO),
// with a tag that doesn't wait.
func TestAnAnswerEndsTheTagsAndReachesTheirAuthors(t *testing.T) {
	db := open(t)
	if err := db.Projects().Create(ctx, "ledger"); err != nil {
		t.Fatal(err)
	}
	for _, team := range []string{"core", "atlas"} {
		if _, err := db.Deployments().Deploy(ctx, team, "ledger"); err != nil {
			t.Fatal(err)
		}
		if team == "core" {
			if err := db.Deployments().Stop(ctx, "core@ledger", ""); err != nil {
				t.Fatal(err)
			}
		}
	}
	m := db.Messages()
	card := &Topic{ProjectID: "ledger", Kind: TopicCard, Name: "cal", OpenedBy: "mara@ledger"}
	old := post(t, m, NewMessage{Message: Message{DeploymentID: "core@ledger", From: "lena@ledger", Kind: "post", Body: "old team",
		Tags: []Tag{{Instance: "tove@ledger", Waits: true}}}, Open: card})
	byMara := post(t, m, NewMessage{Message: Message{DeploymentID: "atlas@ledger", TopicID: card.ID, From: "mara@ledger", Kind: "post", Body: "review",
		Tags: []Tag{{Instance: "tove@ledger", Waits: true}}}})
	byCEO := post(t, m, NewMessage{Message: Message{DeploymentID: "atlas@ledger", TopicID: card.ID, From: "ceo", Kind: "post", Body: "and this",
		Tags: []Tag{{Instance: "tove@ledger", Waits: true}}}})
	ans := post(t, m, NewMessage{Message: Message{DeploymentID: "atlas@ledger", TopicID: card.ID, From: "tove@ledger", Kind: "post", Body: "done",
		Tags: []Tag{{Instance: "ivo@ledger", Waits: true}}}})
	if !slices.Equal(tagList(ans.Tags), []string{"ivo@ledger waits=true queued", "mara@ledger waits=false queued"}) {
		t.Errorf("the answer reaches %v", tagList(ans.Tags))
	}
	for msg, want := range map[int64]int64{byMara.ID: ans.ID, byCEO.ID: ans.ID, old.ID: 0} {
		if got, _ := m.Get(ctx, msg); got.Tags[0].AnsweredBy != want {
			t.Errorf("#%d answered by %d, want %d", msg, got.Tags[0].AnsweredBy, want)
		}
	}
	if w, _ := m.Waiting(ctx, "atlas@ledger", "tove@ledger"); len(w) != 0 {
		t.Errorf("still waiting on tove: %+v", w)
	}
	// Answered once: a second post answers nothing and reaches no one.
	again := post(t, m, NewMessage{Message: Message{DeploymentID: "atlas@ledger", TopicID: card.ID, From: "tove@ledger", Kind: "post", Body: "also"}})
	if len(again.Tags) != 0 {
		t.Errorf("a post answering nothing reaches %v", tagList(again.Tags))
	}
	if n, _ := m.LastOwn(ctx, card.ID, "atlas@ledger", "tove@ledger"); n != again.ID {
		t.Errorf("tove's last: %d", n)
	}
}

// A taken name is refused; a DM's name is its deployment's, a card's or a
// free topic's the project's.
func TestTopicNames(t *testing.T) {
	db := open(t)
	deployTopics(t, db)
	m := db.Messages()
	open := func(dep string, topic Topic) error {
		_, err := m.Add(ctx, NewMessage{Message: Message{DeploymentID: dep, From: "mara@ledger", Kind: "post", Body: "x"}, Open: &topic})
		return err
	}
	if err := open("atlas@ledger", Topic{ProjectID: "ledger", Kind: TopicFree, Name: "mara:plan", OpenedBy: "mara@ledger"}); err != nil {
		t.Fatal(err)
	}
	if err := open("atlas@ledger", Topic{ProjectID: "ledger", Kind: TopicFree, Name: "mara:plan", OpenedBy: "mara@ledger"}); !errors.Is(err, ErrExists) {
		t.Errorf("a taken name: %v", err)
	}
	if err := open("atlas@relay", Topic{ProjectID: "relay", Kind: TopicFree, Name: "mara:plan", OpenedBy: "mara@relay"}); err != nil {
		t.Errorf("the same name in another project: %v", err)
	}
	dm := Topic{ProjectID: "ledger", DeploymentID: "atlas@ledger", Kind: TopicDM, Name: "dm:mara+tove", MemberA: "mara@ledger", MemberB: "tove@ledger", OpenedBy: "mara@ledger"}
	if err := open("atlas@ledger", dm); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Add(ctx, NewMessage{Message: Message{DeploymentID: "atlas@ledger", From: "x", Kind: "post", Body: "x"}, Open: &dm}); !errors.Is(err, ErrExists) {
		t.Errorf("a DM made twice: %v", err)
	}
	if _, err := db.Topics().ByName(ctx, "ledger", "", "dm:mara+tove"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a DM found among the project's topics: %v", err)
	}
	list, _ := db.Topics().List(ctx, "ledger")
	if len(list) != 2 || list[0].Name != "dm:mara+tove" || list[0].Last.ID == 0 {
		t.Errorf("list %+v", list)
	}
}

// A topic opened alone holds no message, and is active since its creation;
// its name is unique against a topic a message opened, both ways.
func TestATopicOpenedAlone(t *testing.T) {
	db := open(t)
	deployTopics(t, db)
	empty := Topic{ProjectID: "ledger", Kind: TopicFree, Name: "ceo:plan", Title: "Plan", OpenedBy: "ceo"}
	if err := db.Topics().Open(ctx, &empty); err != nil || empty.ID == 0 {
		t.Fatalf("%+v %v", empty, err)
	}
	got, err := db.Topics().Get(ctx, empty.ID)
	if err != nil || got.Posts != 0 || got.Last.ID != 0 || got.Title != "Plan" || !got.ActiveAt().Equal(got.CreatedAt) || got.CreatedAt.IsZero() {
		t.Errorf("%+v %v", got, err)
	}
	again := Topic{ProjectID: "ledger", Kind: TopicFree, Name: "ceo:plan", OpenedBy: "ceo"}
	if err := db.Topics().Open(ctx, &again); !errors.Is(err, ErrExists) {
		t.Errorf("opened twice: %v", err)
	}
	byPost := Topic{ProjectID: "ledger", Kind: TopicFree, Name: "mara:x", OpenedBy: "mara@ledger"}
	if _, err := db.Messages().Add(ctx, NewMessage{Message: Message{DeploymentID: "atlas@ledger", From: "mara@ledger", Kind: "post", Body: "x"}, Open: &byPost}); err != nil {
		t.Fatal(err)
	}
	clash := Topic{ProjectID: "ledger", Kind: TopicFree, Name: "mara:x", OpenedBy: "ceo"}
	if err := db.Topics().Open(ctx, &clash); !errors.Is(err, ErrExists) {
		t.Errorf("a name a message's topic has: %v", err)
	}
	if _, err := db.Messages().Add(ctx, NewMessage{Message: Message{DeploymentID: "atlas@ledger", From: "mara@ledger", Kind: "post", Body: "x"}, Open: &Topic{ProjectID: "ledger", Kind: TopicFree, Name: "ceo:plan", OpenedBy: "mara@ledger"}}); !errors.Is(err, ErrExists) {
		t.Errorf("a message opening the empty topic's name: %v", err)
	}
}

// The list sorts by when a topic was last active, as a time: within one
// second, 10:00:05.3 comes before 10:00:05, though its text sorts first.
// The same time sorts the newer topic first.
func TestTopicsSortByTimeNotText(t *testing.T) {
	db := open(t)
	deployTopics(t, db)
	for _, c := range []struct{ name, at string }{
		{"ceo:later", "2026-12-10T10:00:05.3Z"},
		{"ceo:earlier", "2026-12-10T10:00:05Z"},
		{"ceo:tied-old", "2026-12-10T09:00:00Z"},
		{"ceo:tied-new", "2026-12-10T09:00:00Z"},
	} {
		if _, err := db.sql.ExecContext(ctx, "INSERT INTO topics (project_id, kind, name, opened_by, created_at) VALUES ('ledger', 'free', ?, 'ceo', ?)", c.name, c.at); err != nil {
			t.Fatal(err)
		}
	}
	list, err := db.Topics().List(ctx, "ledger")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for i, topic := range list {
		names = append(names, topic.Name)
		if i > 0 && topic.ActiveAt().After(list[i-1].ActiveAt()) {
			t.Errorf("%s sorts after %s, though more recent", topic.Name, list[i-1].Name)
		}
	}
	if want := []string{"ceo:later", "ceo:earlier", "ceo:tied-new", "ceo:tied-old"}; !slices.Equal(names, want) {
		t.Errorf("order %q, want %q", names, want)
	}
}

// count is how many rows q finds.
func count(t *testing.T, db *DB, q string, args ...any) int {
	t.Helper()
	var n int
	if err := db.sql.QueryRowContext(ctx, q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// A deleted topic goes with its posts, every tag of them (queued, waiting,
// answered) and its read position; another topic keeps its own. Only the
// topic's project can delete it.
func TestDeletingATopic(t *testing.T) {
	db := open(t)
	deployTopics(t, db)
	m := db.Messages()
	plan := &Topic{ProjectID: "ledger", Kind: TopicFree, Name: "ceo:plan", Title: "Plan", OpenedBy: "ceo"}
	ask := post(t, m, NewMessage{Message: Message{DeploymentID: "atlas@ledger", From: "ceo", Kind: "post", Body: "plan?",
		Tags: []Tag{{Instance: "tove@ledger", Waits: true}, {Instance: "ivo@ledger", Waits: true}}}, Open: plan})
	if err := m.SetState(ctx, "tove@ledger", []int64{ask.ID}, MessageDelivered, ""); err != nil {
		t.Fatal(err)
	}
	reply := post(t, m, NewMessage{Message: Message{DeploymentID: "atlas@ledger", TopicID: plan.ID, From: "tove@ledger", Kind: "post", Body: "here"}})
	if _, _, err := db.Topics().MarkRead(ctx, plan.ID, reply.ID); err != nil {
		t.Fatal(err)
	}
	other := &Topic{ProjectID: "ledger", Kind: TopicFree, Name: "ceo:other", OpenedBy: "ceo"}
	kept := post(t, m, NewMessage{Message: Message{DeploymentID: "atlas@ledger", From: "ceo", Kind: "post", Body: "x",
		Tags: []Tag{{Instance: "tove@ledger", Waits: true}}}, Open: other})

	if _, err := db.Topics().Delete(ctx, "relay", plan.ID, time.Time{}); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted from another project: %v", err)
	}
	if got, err := db.Topics().Get(ctx, plan.ID); err != nil || got.Posts != 2 {
		t.Fatalf("after another project's delete: %+v %v", got, err)
	}
	deleted, err := db.Topics().Delete(ctx, "ledger", plan.ID, time.Time{})
	if err != nil || !deleted {
		t.Fatalf("deleted %v: %v", deleted, err)
	}
	if _, err := db.Topics().Get(ctx, plan.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("the topic stays: %v", err)
	}
	if n := count(t, db, "SELECT COUNT(*) FROM team_messages WHERE topic_id = ?", plan.ID); n != 0 {
		t.Errorf("%d posts stay", n)
	}
	if n := count(t, db, "SELECT COUNT(*) FROM message_tags WHERE message_id IN (?, ?)", ask.ID, reply.ID); n != 0 {
		t.Errorf("%d tags stay", n)
	}
	if queued, err := m.Queued(ctx, "atlas@ledger", "ivo@ledger"); err != nil || len(queued) != 0 {
		t.Errorf("a queued tag of the topic still delivers: %v %v", queued, err)
	}
	if got, err := db.Topics().Get(ctx, other.ID); err != nil || got.Posts != 1 || got.Last.ID != kept.ID {
		t.Errorf("the other topic: %+v %v", got, err)
	}
	if n := count(t, db, "SELECT COUNT(*) FROM message_tags WHERE message_id = ?", kept.ID); n != 1 {
		t.Errorf("the other topic has %d tags", n)
	}
	if _, err := db.Topics().Delete(ctx, "ledger", plan.ID, time.Time{}); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted twice: %v", err)
	}
}

// A tag elsewhere that points into the topic (which an answer never makes)
// fails the delete as a whole: the topic keeps every post.
func TestADeleteThatBreaksAForeignKeyChangesNothing(t *testing.T) {
	db := open(t)
	deployTopics(t, db)
	m := db.Messages()
	gone := &Topic{ProjectID: "ledger", Kind: TopicFree, Name: "ceo:gone", OpenedBy: "ceo"}
	inGone := post(t, m, NewMessage{Message: Message{DeploymentID: "atlas@ledger", From: "ceo", Kind: "post", Body: "x"}, Open: gone})
	other := &Topic{ProjectID: "ledger", Kind: TopicFree, Name: "ceo:other", OpenedBy: "ceo"}
	post(t, m, NewMessage{Message: Message{DeploymentID: "atlas@ledger", From: "ceo", Kind: "post", Body: "y",
		Tags: []Tag{{Instance: "tove@ledger", Waits: true}}}, Open: other})
	if _, err := db.sql.ExecContext(ctx, "UPDATE message_tags SET answered_by = ?", inGone.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Topics().Delete(ctx, "ledger", gone.ID, time.Time{}); err == nil {
		t.Fatal("deleted, though a tag elsewhere points into it")
	}
	if got, err := db.Topics().Get(ctx, gone.ID); err != nil || got.Posts != 1 {
		t.Errorf("after the failed delete: %+v %v", got, err)
	}
}

// A message to a topic deleted since it was found is ErrNotFound; another
// foreign key failing stays its own error.
func TestAMessageToAGoneTopic(t *testing.T) {
	db := open(t)
	deployTopics(t, db)
	m := db.Messages()
	gone := &Topic{ProjectID: "ledger", Kind: TopicFree, Name: "ceo:gone", OpenedBy: "ceo"}
	post(t, m, NewMessage{Message: Message{DeploymentID: "atlas@ledger", From: "ceo", Kind: "post", Body: "x"}, Open: gone})
	kept := &Topic{ProjectID: "ledger", Kind: TopicFree, Name: "ceo:kept", OpenedBy: "ceo"}
	post(t, m, NewMessage{Message: Message{DeploymentID: "atlas@ledger", From: "ceo", Kind: "post", Body: "x"}, Open: kept})
	if _, err := db.Topics().Delete(ctx, "ledger", gone.ID, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Add(ctx, NewMessage{Message: Message{DeploymentID: "atlas@ledger", TopicID: gone.ID, From: "ceo", Kind: "post", Body: "y"}}); !errors.Is(err, ErrNotFound) {
		t.Errorf("to the deleted topic: %v", err)
	}
	_, err := m.Add(ctx, NewMessage{Message: Message{DeploymentID: "nobody@ledger", TopicID: kept.ID, From: "ceo", Kind: "post", Body: "y"}})
	if err == nil || errors.Is(err, ErrNotFound) {
		t.Errorf("an unknown deployment: %v", err)
	}
}

// Quiet finds every project's topics last active before a time, the oldest
// first, an empty one by its creation, not one with a post dated later;
// the automatic delete keeps a topic that got a post since.
func TestQuietTopics(t *testing.T) {
	db := open(t)
	deployTopics(t, db)
	for _, c := range []struct{ project, name, at string }{
		{"ledger", "ceo:old-empty", "2026-10-01T00:00:00Z"},
		{"relay", "ceo:older-empty", "2026-09-01T00:00:00Z"},
		{"ledger", "ceo:new-empty", "2026-11-20T00:00:00Z"},
		{"ledger", "ceo:old-busy", "2026-09-15T00:00:00Z"},
		{"ledger", "ceo:future", "2026-09-10T00:00:00Z"},
	} {
		if _, err := db.sql.ExecContext(ctx, "INSERT INTO topics (project_id, kind, name, opened_by, created_at) VALUES (?, 'free', ?, 'ceo', ?)", c.project, c.name, c.at); err != nil {
			t.Fatal(err)
		}
	}
	busy, err := db.Topics().ByName(ctx, "ledger", "", "ceo:old-busy")
	if err != nil {
		t.Fatal(err)
	}
	future, err := db.Topics().ByName(ctx, "ledger", "", "ceo:future")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []struct {
		topic int64
		at    string
	}{{busy.ID, "2026-11-25T00:00:00Z"}, {future.ID, "2027-06-01T00:00:00Z"}} {
		if _, err := db.sql.ExecContext(ctx, "INSERT INTO team_messages (deployment_id, topic_id, from_instance, kind, body, created_at) VALUES ('atlas@ledger', ?, 'ceo', 'post', 'x', ?)", p.topic, p.at); err != nil {
			t.Fatal(err)
		}
	}
	before := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	quiet, err := db.Topics().Quiet(ctx, before)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, q := range quiet {
		names = append(names, q.Name)
	}
	if want := []string{"ceo:older-empty", "ceo:old-empty"}; !slices.Equal(names, want) {
		t.Fatalf("quiet %q, want %q", names, want)
	}
	if deleted, err := db.Topics().Delete(ctx, "ledger", busy.ID, before); err != nil || deleted {
		t.Errorf("a topic with a newer post: deleted %v, %v", deleted, err)
	}
	old := quiet[1]
	post(t, db.Messages(), NewMessage{Message: Message{DeploymentID: "atlas@ledger", TopicID: old.ID, From: "ceo", Kind: "post", Body: "since"}})
	if deleted, err := db.Topics().Delete(ctx, "ledger", old.ID, before); err != nil || deleted {
		t.Errorf("a post since the pass: deleted %v, %v", deleted, err)
	}
	if deleted, err := db.Topics().Delete(ctx, "relay", quiet[0].ID, before); err != nil || !deleted {
		t.Errorf("a quiet topic: deleted %v, %v", deleted, err)
	}
}

// The automatic delete's clock is empty until its first run, then keeps
// what it was last given.
func TestTheSweepClock(t *testing.T) {
	db := open(t)
	if got, err := db.Topics().Sweep(ctx); err != nil || got != (Sweep{}) {
		t.Fatalf("before a run: %+v %v", got, err)
	}
	for _, s := range []Sweep{
		{LastAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), HoldUntil: time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)},
		{LastAt: time.Date(2026, 12, 2, 0, 0, 0, 5, time.UTC), HoldUntil: time.Date(2026, 12, 2, 0, 0, 0, 5, time.UTC)},
	} {
		if err := db.Topics().SetSweep(ctx, s); err != nil {
			t.Fatal(err)
		}
		if got, err := db.Topics().Sweep(ctx); err != nil || !got.LastAt.Equal(s.LastAt) || !got.HoldUntil.Equal(s.HoldUntil) {
			t.Errorf("got %+v %v, want %+v", got, err, s)
		}
	}
}

// Stopping a team ends what waits in it: a tag still queued, and one waiting
// for an answer, in that deployment only. A new team's agent with the same
// id gets none of it (Audy, 2026-12-06).
func TestExpiryEndsOneDeploymentsTags(t *testing.T) {
	db := open(t)
	if err := db.Projects().Create(ctx, "p"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Deployments().Deploy(ctx, "a", "p"); err != nil {
		t.Fatal(err)
	}
	m := db.Messages()
	dm := &Topic{ProjectID: "p", DeploymentID: "a@p", Kind: TopicDM, Name: "dm:archy+leady", MemberA: "archy@p", MemberB: "leady@p", OpenedBy: "leady@p"}
	queued := post(t, m, NewMessage{Message: Message{DeploymentID: "a@p", From: "leady@p", Kind: "post", Body: "design it",
		Tags: []Tag{{Instance: "archy@p", Waits: true}}}, Open: dm})
	delivered := post(t, m, NewMessage{Message: Message{DeploymentID: "a@p", TopicID: dm.ID, From: "leady@p", Kind: "post", Body: "and that",
		Tags: []Tag{{Instance: "archy@p", Waits: true}}}})
	if err := m.SetState(ctx, "archy@p", []int64{delivered.ID}, MessageDelivered, ""); err != nil {
		t.Fatal(err)
	}
	if err := db.Deployments().Stop(ctx, "a@p", ""); err != nil {
		t.Fatal(err)
	}
	expired, err := m.Expire(ctx, "a@p", "deployment_stopped")
	if err != nil || len(expired) != 2 {
		t.Fatalf("expired %+v %v", expired, err)
	}
	for _, msg := range expired {
		if msg.Tags[0].State != MessageExpired || msg.Tags[0].Reason != "deployment_stopped" || msg.Tags[0].Waiting() {
			t.Errorf("#%d: %+v", msg.ID, msg.Tags)
		}
	}
	if _, err := db.Deployments().Deploy(ctx, "b", "p"); err != nil {
		t.Fatal(err)
	}
	if q, _ := m.Queued(ctx, "b@p", "archy@p"); len(q) != 0 {
		t.Errorf("team b's archy gets team a's tag: %+v", q)
	}
	if got, _ := m.Get(ctx, queued.ID); got.Tags[0].State != MessageExpired {
		t.Errorf("team a's tag: %+v", got.Tags)
	}
}

// Posts reads a topic newest first, through an id; Count counts between two.
func TestPostsAndCount(t *testing.T) {
	db := open(t)
	deployTopics(t, db)
	m := db.Messages()
	free := &Topic{ProjectID: "ledger", Kind: TopicFree, Name: "mara:x", OpenedBy: "mara@ledger"}
	var ids []int64
	for i := range 5 {
		n := NewMessage{Message: Message{DeploymentID: "atlas@ledger", TopicID: free.ID, From: "mara@ledger", Kind: "post", Body: fmt.Sprint(i)}}
		if i == 0 {
			n.Open = free
		}
		ids = append(ids, post(t, m, n).ID)
	}
	got, _ := m.Posts(ctx, free.ID, ids[3], 2)
	if len(got) != 2 || got[0].ID != ids[2] || got[1].ID != ids[1] {
		t.Errorf("posts before #%d: %+v", ids[3], got)
	}
	if got, _ := m.Posts(ctx, free.ID, ids[0], 2); len(got) != 0 {
		t.Errorf("posts before the first: %+v", got)
	}
	if got, _ := m.Posts(ctx, free.ID, 0, 1); len(got) != 1 || got[0].ID != ids[4] {
		t.Errorf("the newest: %+v", got)
	}
	if n, _ := m.Count(ctx, free.ID, ids[0], 0); n != 4 {
		t.Errorf("after the first: %d", n)
	}
	if n, _ := m.Count(ctx, free.ID, 0, ids[2]); n != 2 {
		t.Errorf("before the third: %d", n)
	}
}

// Every kind is kept; only an answer has no topic; back is 0 to 10.
func TestMessageRules(t *testing.T) {
	db := open(t)
	deployTopics(t, db)
	m := db.Messages()
	free := &Topic{ProjectID: "ledger", Kind: TopicFree, Name: "mara:x", OpenedBy: "mara@ledger"}
	post(t, m, NewMessage{Message: Message{DeploymentID: "atlas@ledger", From: "mara@ledger", Kind: "post", Body: "x"}, Open: free})
	for _, kind := range []string{"post", "handoff", "contribute", "notice"} {
		if _, err := m.Add(ctx, NewMessage{Message: Message{DeploymentID: "atlas@ledger", TopicID: free.ID, From: "ceo", Kind: kind, Body: "x"}}); err != nil {
			t.Errorf("%s: %v", kind, err)
		}
	}
	if msg, err := m.Add(ctx, NewMessage{Message: Message{DeploymentID: "atlas@ledger", From: "ceo", Kind: "answer", RequestID: "req-1", Body: "x",
		Tags: []Tag{{Instance: "mara@ledger"}}}}); err != nil || msg.TopicID != 0 || msg.RequestID != "req-1" {
		t.Errorf("an answer: %+v %v", msg, err)
	}
	for what, n := range map[string]Message{
		"a post with no topic": {DeploymentID: "atlas@ledger", From: "a", Kind: "post", Body: "x"},
		"unknown deployment":   {DeploymentID: "nobody@ledger", TopicID: free.ID, From: "a", Kind: "post", Body: "x"},
		"unknown kind":         {DeploymentID: "atlas@ledger", TopicID: free.ID, From: "a", Kind: "ask", Body: "x"},
		"back over 10":         {DeploymentID: "atlas@ledger", TopicID: free.ID, From: "a", Kind: "post", Body: "x", Back: 11},
	} {
		if _, err := m.Add(ctx, NewMessage{Message: n}); err == nil {
			t.Errorf("%s accepted", what)
		}
	}
}

// actionsOf is a deployment's actions, oldest first.
func actionsOf(db *DB, deployment string) ([]TeamAction, error) {
	rows, err := db.sql.QueryContext(ctx, "SELECT id, deployment_id, instance, tool, branch, repos, error, created_at FROM team_actions WHERE deployment_id = ? ORDER BY id", deployment)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []TeamAction{}
	for rows.Next() {
		var a TeamAction
		var branch, errText, created sql.NullString
		var repos string
		if err := rows.Scan(&a.ID, &a.DeploymentID, &a.Instance, &a.Tool, &branch, &repos, &errText, &created); err != nil {
			return nil, err
		}
		a.Branch, a.Error = branch.String, errText.String
		if err := json.Unmarshal([]byte(repos), &a.Repos); err != nil {
			return nil, err
		}
		if a.CreatedAt, err = parseTime(created); err != nil {
			return nil, err
		}
		list = append(list, a)
	}
	return list, rows.Err()
}

func TestActions(t *testing.T) {
	db := open(t)
	if _, err := db.Deployments().Deploy(ctx, "atlas", "ledger"); err != nil {
		t.Fatal(err)
	}
	a := db.Actions()
	if list, err := actionsOf(db, "atlas@ledger"); err != nil || len(list) != 0 {
		t.Fatalf("empty: %v %v", list, err)
	}
	commit, err := a.Add(ctx, TeamAction{DeploymentID: "atlas@ledger", Instance: "tove@ledger", Tool: "commit",
		Repos: []ActionRepo{{Repo: "api", Message: "cal v0", Branch: "wt/tove/main", Commit: "1a2b3c4d"}}})
	if err != nil || commit.ID == 0 || commit.CreatedAt.IsZero() {
		t.Fatalf("%+v %v", commit, err)
	}
	if _, err := a.Add(ctx, TeamAction{DeploymentID: "atlas@ledger", Instance: "tove@ledger", Tool: "switch", Branch: "main", Error: "branch_not_allowed: …"}); err != nil {
		t.Fatal(err)
	}
	list, err := actionsOf(db, "atlas@ledger")
	if err != nil || len(list) != 2 {
		t.Fatalf("%v %v", list, err)
	}
	if got := list[0]; len(got.Repos) != 1 || got.Repos[0].Message != "cal v0" || got.Repos[0].Commit != "1a2b3c4d" || got.Error != "" {
		t.Errorf("commit %+v", got)
	}
	if got := list[1]; got.Tool != "switch" || got.Branch != "main" || got.Error == "" || got.Repos == nil {
		t.Errorf("refused switch %+v", got)
	}
	if _, err := a.Add(ctx, TeamAction{DeploymentID: "nope", Instance: "x", Tool: "commit"}); err == nil {
		t.Error("an action of no deployment was stored")
	}
}

func TestWorkItems(t *testing.T) {
	db := open(t)
	deps := db.Deployments()
	for _, p := range []struct{ team, project string }{{"orion", "ledger"}, {"atlas", "ledger"}, {"atlas", "relay"}} {
		if _, err := deps.Deploy(ctx, p.team, p.project); err != nil {
			t.Fatal(err)
		}
		if p.team == "orion" { // a project has one team at a time
			if err := deps.Stop(ctx, "orion@ledger", ""); err != nil {
				t.Fatal(err)
			}
		}
	}
	items := db.WorkItems()
	w, err := items.Save(ctx, WorkItem{DeploymentID: "atlas@ledger", AuthorInstance: "tove@ledger", Branch: "wt/tove/LED-44", Stage: StageHanded})
	if err != nil || w.ID != "wi-1" {
		t.Fatalf("saved %+v %v", w, err)
	}
	if _, err := items.Save(ctx, WorkItem{DeploymentID: "orion@ledger", AuthorInstance: "lumen@ledger", Branch: "wt/lumen/x"}); err != nil {
		t.Fatal(err)
	}
	if _, err := items.Save(ctx, WorkItem{DeploymentID: "atlas@relay", AuthorInstance: "tove@relay", Branch: "wt/tove/y"}); err != nil {
		t.Fatal(err)
	}
	// One work item per branch of a deployment.
	if _, err := items.Save(ctx, WorkItem{DeploymentID: "atlas@ledger", AuthorInstance: "tove@ledger", Branch: "wt/tove/LED-44"}); err == nil {
		t.Error("a second work item for the same branch")
	}
	w.Stage, w.Note, w.ChecksStatus, w.CardRef = StageIntegrated, "tests pass", "pass", "backlog/LED-44.md"
	if _, err := items.Save(ctx, w); err != nil {
		t.Fatal(err)
	}
	got, err := items.Find(ctx, "atlas@ledger", "wt/tove/LED-44")
	if err != nil || got != w {
		t.Errorf("found %+v %v, want %+v", got, err, w)
	}
	if _, err := items.Find(ctx, "atlas@ledger", "wt/tove/nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("an unknown branch: %v", err)
	}
	for _, id := range []string{"wi-99", "x-1", "wi-"} {
		if _, err := items.Save(ctx, WorkItem{ID: id, DeploymentID: "atlas@ledger", Branch: "b"}); !errors.Is(err, ErrNotFound) {
			t.Errorf("saving %s: %v", id, err)
		}
	}
	ids := func(list []WorkItem, err error) []string {
		var out []string
		for _, w := range list {
			out = append(out, w.ID)
		}
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if got := ids(items.ForProject(ctx, "ledger")); !slices.Equal(got, []string{"wi-1", "wi-2"}) {
		t.Errorf("project ledger: %v", got)
	}
	if got := ids(items.ForDeployment(ctx, "atlas@relay")); !slices.Equal(got, []string{"wi-3"}) {
		t.Errorf("deployment atlas@relay: %v", got)
	}
}

func TestMergeRequests(t *testing.T) {
	db := open(t)
	if _, err := db.Deployments().Deploy(ctx, "atlas", "ledger"); err != nil {
		t.Fatal(err)
	}
	mrs := db.MergeRequests()
	m, err := mrs.Save(ctx, MergeRequest{ProjectID: "ledger", DeploymentID: "atlas@ledger", AuthorInstance: "mara@ledger", Repo: "api", Branch: "lead/atlas/integration", Entry: "backlog/led-44.md"})
	if err != nil || m.ID != "mr-1" || m.State != MergeOpen || m.CreatedAt.IsZero() {
		t.Fatalf("saved %+v %v", m, err)
	}
	// One open per (project, repo, branch); another repo or branch is another.
	if _, err := mrs.Save(ctx, MergeRequest{ProjectID: "ledger", AuthorInstance: "mara@ledger", Repo: "api", Branch: "lead/atlas/integration"}); err == nil {
		t.Error("a second open merge request for the same branch")
	}
	if _, err := mrs.Save(ctx, MergeRequest{ProjectID: "ledger", AuthorInstance: "mara@ledger", Repo: "web", Branch: "lead/atlas/integration"}); err != nil {
		t.Fatal(err)
	}
	if got, err := mrs.OpenFor(ctx, "ledger", "api", "lead/atlas/integration"); err != nil || got.ID != "mr-1" {
		t.Errorf("open for api: %+v %v", got, err)
	}
	// A review is found by any of its branch's open merge requests.
	m.ReviewID = "rev-1"
	if m, err = mrs.Save(ctx, m); err != nil {
		t.Fatal(err)
	}
	if id, err := mrs.OpenReview(ctx, "ledger", "lead/atlas/integration"); err != nil || id != "rev-1" {
		t.Errorf("open review %q %v", id, err)
	}
	if id, err := mrs.OpenReview(ctx, "ledger", "lead/atlas/other"); err != nil || id != "" {
		t.Errorf("no open review %q %v", id, err)
	}
	if list, _ := mrs.ForReview(ctx, "rev-1"); len(list) != 1 || list[0].ID != "mr-1" {
		t.Errorf("for review %+v", list)
	}
	m.State, m.MergedAt, m.Conflicting, m.Note = MergeMerged, time.Date(2026, 10, 17, 12, 0, 0, 0, time.UTC), true, "x"
	m.ReviewedHead, m.Head, m.Base = "abc123", "def456", "abc000"
	m.Target, m.Landing = "release/2", "f/x"
	if _, err := mrs.Save(ctx, m); err != nil {
		t.Fatal(err)
	}
	got, err := mrs.Get(ctx, "mr-1")
	if err != nil || got.State != MergeMerged || !got.MergedAt.Equal(m.MergedAt) || !got.Conflicting || got.Entry != "backlog/led-44.md" || got.ReviewID != "rev-1" || got.ReviewedHead != "abc123" || got.Head != "def456" || got.Base != "abc000" || got.Target != "release/2" || got.Landing != "f/x" {
		t.Errorf("got %+v %v", got, err)
	}
	// A merged one is no longer the branch's open review.
	if id, _ := mrs.OpenReview(ctx, "ledger", "lead/atlas/integration"); id != "" {
		t.Errorf("open review after the merge %q", id)
	}
	// Once merged, the branch can be requested again.
	if _, err := mrs.OpenFor(ctx, "ledger", "api", "lead/atlas/integration"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a merged one is not open: %v", err)
	}
	if _, err := mrs.Save(ctx, MergeRequest{ProjectID: "ledger", AuthorInstance: "mara@ledger", Repo: "api", Branch: "lead/atlas/integration"}); err != nil {
		t.Errorf("requested again after the merge: %v", err)
	}
	if list, _ := mrs.ForProject(ctx, "ledger"); len(list) != 3 {
		t.Errorf("project: %d", len(list))
	}
	if list, _ := mrs.Open(ctx); len(list) != 2 {
		t.Errorf("open: %d", len(list))
	}
	for _, id := range []string{"mr-9", "wi-1", ""} {
		if _, err := mrs.Get(ctx, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("get %q: %v", id, err)
		}
	}
}

func TestRequests(t *testing.T) {
	db := open(t)
	reqs := db.Requests()
	r, err := reqs.Save(ctx, Request{Kind: "review", ProjectID: "ledger", DeploymentID: "atlas@ledger", InstanceID: "mara@ledger",
		Summary: "Mara wants it merged", Source: "agent", ReviewID: "rev-1", Links: []Link{{Label: "branch", Href: "x"}}})
	if err != nil || r.ID != "req-1" || r.Status != RequestOpen || r.CreatedAt.IsZero() {
		t.Fatalf("saved %+v %v", r, err)
	}
	if _, err := reqs.Save(ctx, Request{Kind: "review", ProjectID: "ledger", Summary: "other", Body: "Line one.\n\nLine two.", Source: "agent", ReviewID: "rev-2"}); err != nil {
		t.Fatal(err)
	}
	got, err := reqs.ForReview(ctx, "rev-1")
	if err != nil || got.ID != "req-1" || got.Body != "" || got.Options == nil || len(got.Links) != 1 || got.Links[0].Label != "branch" {
		t.Errorf("for rev-1: %+v %v", got, err)
	}
	r.Status, r.Answer, r.ResolvedAt = RequestResolved, "merged", time.Now().UTC()
	if _, err := reqs.Save(ctx, r); err != nil {
		t.Fatal(err)
	}
	if _, err := reqs.ForReview(ctx, "rev-1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a resolved review is not open: %v", err)
	}
	if open, _ := reqs.Open(ctx); len(open) != 1 || open[0].ID != "req-2" || open[0].Body != "Line one.\n\nLine two." {
		t.Errorf("open %+v", open)
	}
	if _, err := reqs.Save(ctx, Request{ID: "req-9", Kind: "review", Summary: "x", Source: "agent"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("an unknown id: %v", err)
	}
}

// --- projects -------------------------------------------------------------------

// The records moved to projects.toml: a database from before keeps each
// project's row, its profile and its repos' paths.
func TestRecordsLeaveTheDatabase(t *testing.T) {
	db := migratedTo(t, 26)
	if _, err := db.Exec(`INSERT INTO projects (id, name, hidden, profile, created_at) VALUES ('ledger', 'The ledger', 1, 'work', '2026-11-01T00:00:00Z');
		INSERT INTO project_repos (project_id, name, path, root_commit, default_branch) VALUES ('ledger', 'api', '/home/ceo/dev/api', 'c0ffee', 'trunk');`); err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db, migrationFiles); err != nil {
		t.Fatal(err)
	}
	list, err := projects{db}.List(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("%+v %v", list, err)
	}
	if got := list[0]; got.ID != "ledger" || got.Profile != "work" || got.CreatedAt.IsZero() ||
		!reflect.DeepEqual(got.Repos, []RepoRecord{{Name: "api", Path: "/home/ceo/dev/api"}}) {
		t.Errorf("%+v", got)
	}
}

func TestProjectsAndTheirRepos(t *testing.T) {
	p := open(t).Projects()
	if list, err := p.List(ctx); err != nil || len(list) != 0 {
		t.Fatalf("empty: %v %v", list, err)
	}
	for _, id := range []string{"ledger", "aragon"} {
		if err := p.Create(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	// A Mac takes Ledger and ledger for one folder.
	if err := p.Create(ctx, "Ledger"); !errors.Is(err, ErrExists) {
		t.Errorf("a name in another case: %v", err)
	}
	app := RepoRecord{Name: "app", Path: "/home/ceo/dev/aragon/app"}
	sdk := RepoRecord{Name: "sdk", Path: "/home/ceo/dev/aragon/sdk"}
	for _, r := range []RepoRecord{app, sdk} {
		if err := p.SetRepoPath(ctx, "aragon", r.Name, r.Path); err != nil {
			t.Fatal(err)
		}
	}
	// One repo in two projects.
	if err := p.SetRepoPath(ctx, "ledger", app.Name, app.Path); err != nil {
		t.Errorf("a repo in a second project: %v", err)
	}
	if err := p.SetRepoPath(ctx, "aragon", "app2", app.Path); !errors.Is(err, ErrExists) {
		t.Errorf("the same path under another name: %v", err)
	}
	if err := p.SetProfile(ctx, "aragon", "work"); err != nil {
		t.Fatal(err)
	}
	list, err := p.List(ctx)
	if err != nil || len(list) != 2 {
		t.Fatalf("%v %v", list, err)
	}
	if aragon := list[0]; aragon.ID != "aragon" || aragon.Profile != "work" || aragon.CreatedAt.IsZero() ||
		!reflect.DeepEqual(aragon.Repos, []RepoRecord{app, sdk}) {
		t.Errorf("aragon: %+v", aragon)
	}
	if list[1].Profile != "" || len(list[1].Repos) != 1 {
		t.Errorf("ledger: %+v", list[1])
	}

	// Located: the same name, in any case, gets the new path, in that
	// project only.
	if err := p.SetRepoPath(ctx, "aragon", "APP", "/home/ceo/src/app"); err != nil {
		t.Fatal(err)
	}
	if err := p.SetRepoPath(ctx, "aragon", "app", sdk.Path); !errors.Is(err, ErrExists) {
		t.Errorf("onto another repo's path: %v", err)
	}
	if err := p.RemoveRepo(ctx, "aragon", "sdk"); err != nil {
		t.Fatal(err)
	}
	if err := p.RemoveRepo(ctx, "aragon", "sdk"); err != nil {
		t.Errorf("removed twice, as on a machine that never had it: %v", err)
	}
	list, _ = p.List(ctx)
	if !reflect.DeepEqual(list[0].Repos, []RepoRecord{{Name: "app", Path: "/home/ceo/src/app"}}) || !reflect.DeepEqual(list[1].Repos, []RepoRecord{app}) {
		t.Errorf("after locate and remove: %+v", list)
	}
}

// A project made on another machine has no row here until this machine
// gives it something of its own: a profile, or where a repo is.
func TestAProjectFromAnotherMachine(t *testing.T) {
	p := open(t).Projects()
	if err := p.SetProfile(ctx, "relay", "work"); err != nil {
		t.Fatal(err)
	}
	if err := p.SetRepoPath(ctx, "ledger", "api", "/home/ceo/dev/api"); err != nil {
		t.Fatal(err)
	}
	if err := p.SetProfile(ctx, "ledger", "personal"); err != nil {
		t.Fatal(err)
	}
	list, err := p.List(ctx)
	if err != nil || len(list) != 2 {
		t.Fatalf("%+v %v", list, err)
	}
	if list[0].ID != "ledger" || list[0].Profile != "personal" || len(list[0].Repos) != 1 || list[1].ID != "relay" || list[1].Profile != "work" {
		t.Errorf("%+v", list)
	}
	if err := p.Create(ctx, "ledger"); !errors.Is(err, ErrExists) {
		t.Errorf("Create after: %v", err)
	}
}

// An agent's override is kept per project, team and agent, matched in any
// case; "" removes it. It goes with its project.
func TestAgentProfiles(t *testing.T) {
	db := open(t)
	p := db.Projects()
	for _, o := range [][4]string{
		{"ledger", "atlas", "revy", "codex"},
		{"ledger", "atlas", "tove", "default"},
		{"ledger", "orion", "revy", "work"},
		{"ledger", "atlas", "Revy", "work"}, // the same row
		{"relay", "atlas", "revy", "codex"}, // makes relay's row
	} {
		if err := p.SetAgentProfile(ctx, o[0], o[1], o[2], o[3]); err != nil {
			t.Fatal(err)
		}
	}
	list, err := p.List(ctx)
	if err != nil || len(list) != 2 {
		t.Fatalf("%+v %v", list, err)
	}
	want := map[string]map[string]string{"atlas": {"Revy": "work", "tove": "default"}, "orion": {"revy": "work"}}
	if !reflect.DeepEqual(list[0].AgentProfiles, want) || list[1].AgentProfiles["atlas"]["revy"] != "codex" {
		t.Errorf("overrides %+v", list)
	}
	// A case-only change keeps one row, spelled as last saved.
	if err := p.SetAgentProfile(ctx, "ledger", "Orion", "REVY", "codex"); err != nil {
		t.Fatal(err)
	}
	if list, _ = p.List(ctx); !reflect.DeepEqual(list[0].AgentProfiles["Orion"], map[string]string{"REVY": "codex"}) || list[0].AgentProfiles["orion"] != nil {
		t.Errorf("after a case-only change: %+v", list[0].AgentProfiles)
	}
	if err := p.SetAgentProfile(ctx, "ledger", "atlas", "REVY", ""); err != nil {
		t.Fatal(err)
	}
	if err := p.SetAgentProfile(ctx, "nowhere", "atlas", "revy", ""); err != nil {
		t.Errorf("clearing what isn't there: %v", err)
	}
	if list, _ = p.List(ctx); len(list) != 2 || !reflect.DeepEqual(list[0].AgentProfiles["atlas"], map[string]string{"tove": "default"}) {
		t.Errorf("after a clear: %+v", list)
	}
	if err := p.Remove(ctx, "ledger"); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := db.sql.QueryRowContext(ctx, "SELECT COUNT(*) FROM agent_profiles WHERE project_id = 'ledger'").Scan(&left); err != nil || left != 0 {
		t.Errorf("%d overrides outlived their project (%v)", left, err)
	}
}

// earlyUnreleased036 and lastUnreleased036 are 036 as an early, unreleased version of per-agent profiles
// ran it, first without stand_in_for and proposed_for, then with them.
const (
	earlyUnreleased036 = `ALTER TABLE instances ADD COLUMN model TEXT NOT NULL DEFAULT '';
ALTER TABLE instances ADD COLUMN stand_in TEXT NOT NULL DEFAULT '';
ALTER TABLE instances ADD COLUMN held INTEGER NOT NULL DEFAULT 0;
ALTER TABLE requests ADD COLUMN proposed_profile TEXT NOT NULL DEFAULT '';
ALTER TABLE requests ADD COLUMN proposed_harness TEXT NOT NULL DEFAULT '';`
	lastUnreleased036 = earlyUnreleased036 + `
ALTER TABLE instances ADD COLUMN stand_in_for TEXT NOT NULL DEFAULT '';
ALTER TABLE requests ADD COLUMN proposed_for TEXT NOT NULL DEFAULT '';`
)

// 037 on a database of an early, unreleased version of per-agent profiles (at either version of
// 036, with Foreman's question open), on one at the 036 that ships (a
// comment), and on a fresh one give the same schema: its columns gone, the instances and requests as
// before, Foreman's questions about a profile removed, the rest kept.
func TestTheUnreleasedMigrationEndsWhereAFreshOneDoes(t *testing.T) {
	// upTo migrates db with the files up to last ("" for all), 036 replaced
	// by early when given.
	upTo := func(db *sql.DB, last, early string) {
		t.Helper()
		fsys := fstest.MapFS{}
		names, _ := fs.Glob(migrationFiles, "migrations/*.sql")
		for _, name := range names {
			if last != "" && filepath.Base(name) > last {
				break
			}
			data, _ := fs.ReadFile(migrationFiles, name)
			if early != "" && strings.HasPrefix(filepath.Base(name), "036_") {
				data = []byte(early)
			}
			fsys[name] = &fstest.MapFile{Data: data}
		}
		if err := migrate(ctx, db, fsys); err != nil {
			t.Fatal(err)
		}
	}
	schema := func(db *sql.DB, table string) string {
		t.Helper()
		q := "SELECT name || ' ' || type FROM pragma_table_info(?) ORDER BY cid"
		if table == "" {
			q = "SELECT name || ': ' || sql FROM sqlite_master WHERE sql IS NOT NULL AND ? = '' ORDER BY name"
		}
		rows, err := db.QueryContext(ctx, q, table)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				t.Fatal(err)
			}
			out = append(out, s)
		}
		return strings.Join(out, "\n")
	}
	fresh := rawDB(t)
	upTo(fresh, "", "")
	before := rawDB(t)
	upTo(before, "035_z", "")
	for _, table := range []string{"instances", "requests"} {
		if a, b := schema(fresh, table), schema(before, table); a != b {
			t.Errorf("%s now:\n%s\nbefore 036:\n%s", table, a, b)
		}
	}

	for name, early := range map[string]string{"the early 036": earlyUnreleased036, "the last 036": lastUnreleased036, "the 036 that ships": ""} {
		old := rawDB(t)
		upTo(old, "036_z", early)
		if early == "" {
			if a, b := schema(old, ""), schema(before, ""); a != b {
				t.Errorf("the 036 that ships changed the schema:\n%s", a)
			}
		}
		for _, q := range []string{
			"INSERT INTO requests (kind, summary, body, options, source, status, created_at, links) VALUES ('question', 'Revy can''t run on codex', '', '[]', 'foreman', 'open', '2026-12-17T10:00:00Z', '[]')",
			"INSERT INTO requests (kind, summary, body, options, source, status, created_at, links) VALUES ('question', 'EUR or USD?', '', '[]', 'agent', 'open', '2026-12-17T10:00:00Z', '[]')",
		} {
			if _, err := old.ExecContext(ctx, q); err != nil {
				t.Fatal(err)
			}
		}
		upTo(old, "", "")
		if a, b := schema(old, ""), schema(fresh, ""); a != b {
			t.Errorf("after %s, the schema:\n%s\nthe fresh one's:\n%s", name, a, b)
		}
		reqs, err := requests{old}.Open(ctx)
		if err != nil || len(reqs) != 1 || reqs[0].Summary != "EUR or USD?" {
			t.Errorf("after %s, the requests left: %+v %v", name, reqs, err)
		}
	}
}

// Renaming a repo moves the open merge requests on it; closed ones keep the
// name they had.
func TestRenameRepo(t *testing.T) {
	db := open(t)
	p := db.Projects()
	if err := p.Create(ctx, "ledger"); err != nil {
		t.Fatal(err)
	}
	for _, r := range []RepoRecord{{Name: "api", Path: "/h/api"}, {Name: "web", Path: "/h/web"}} {
		if err := p.SetRepoPath(ctx, "ledger", r.Name, r.Path); err != nil {
			t.Fatal(err)
		}
	}
	mrs := db.MergeRequests()
	open, _ := mrs.Save(ctx, MergeRequest{ProjectID: "ledger", AuthorInstance: "mara@ledger", Repo: "api", Branch: "lead/atlas/integration"})
	closed, _ := mrs.Save(ctx, MergeRequest{ProjectID: "ledger", AuthorInstance: "mara@ledger", Repo: "api", Branch: "lead/atlas/old", State: MergeMerged})
	other, _ := mrs.Save(ctx, MergeRequest{ProjectID: "relay", AuthorInstance: "kai@relay", Repo: "api", Branch: "lead/orion/integration"})
	if err := p.RenameRepo(ctx, "ledger", "api", "ledger-api"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		id, want string
	}{{open.ID, "ledger-api"}, {closed.ID, "api"}, {other.ID, "api"}} {
		if got, _ := mrs.Get(ctx, c.id); got.Repo != c.want {
			t.Errorf("%s: repo %q, want %q", c.id, got.Repo, c.want)
		}
	}
	list, _ := p.List(ctx)
	if names := []string{list[0].Repos[0].Name, list[0].Repos[1].Name}; names[0] != "ledger-api" || names[1] != "web" {
		t.Errorf("repos %v", names)
	}
	if err := p.RenameRepo(ctx, "ledger", "ledger-api", "WEB"); !errors.Is(err, ErrExists) {
		t.Errorf("onto another repo's name, in another case: %v", err)
	}
	if err := p.RenameRepo(ctx, "ledger", "gone", "x"); !errors.Is(err, ErrNotFound) {
		t.Errorf("no such repo: %v", err)
	}
	if got, _ := mrs.Get(ctx, open.ID); got.Repo != "ledger-api" {
		t.Error("a refused rename changed a merge request")
	}
}

// Removing a project deletes it and its whole history, and nothing of
// another project's; the name can then start clean.
func TestRemoveDeletesAProjectsHistory(t *testing.T) {
	db := open(t)
	p := db.Projects()
	for _, id := range []string{"ledger", "relay"} {
		if err := p.Create(ctx, id); err != nil {
			t.Fatal(err)
		}
		if err := p.SetRepoPath(ctx, id, "api", "/h/"+id); err != nil {
			t.Fatal(err)
		}
		dep, err := db.Deployments().Deploy(ctx, "atlas", id)
		if err != nil {
			t.Fatal(err)
		}
		inst := "mara@" + id
		if err := db.Instances().Put(ctx, Instance{ID: inst, DeploymentID: dep.ID, AgentID: "mara", Status: "asleep", Harness: "fake"}); err != nil {
			t.Fatal(err)
		}
		dm := &Topic{ProjectID: id, DeploymentID: dep.ID, Kind: TopicDM, Name: "dm:mara+tove", MemberA: inst, MemberB: "tove@" + id, OpenedBy: inst}
		if _, err := db.Messages().Add(ctx, NewMessage{Message: Message{DeploymentID: dep.ID, From: inst, Kind: "post", Body: "b",
			Tags: []Tag{{Instance: "tove@" + id, Waits: true}}}, Open: dm}); err != nil {
			t.Fatal(err)
		}
		card := &Topic{ProjectID: id, Kind: TopicCard, Name: "cal", OpenedBy: inst}
		if _, err := db.Messages().Add(ctx, NewMessage{Message: Message{DeploymentID: dep.ID, From: inst, Kind: "post", Body: "b"}, Open: card}); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Actions().Add(ctx, TeamAction{DeploymentID: dep.ID, Instance: inst, Tool: "commit"}); err != nil {
			t.Fatal(err)
		}
		if _, err := db.WorkItems().Save(ctx, WorkItem{DeploymentID: dep.ID, AuthorInstance: inst, Branch: "wt/mara/x"}); err != nil {
			t.Fatal(err)
		}
		mr, err := db.MergeRequests().Save(ctx, MergeRequest{ProjectID: id, DeploymentID: dep.ID, AuthorInstance: inst, Repo: "api", Branch: "lead/atlas/integration"})
		if err != nil {
			t.Fatal(err)
		}
		rev, err := db.Reviews().Save(ctx, Review{ProjectID: id, Branch: mr.Branch})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.ReviewComments().Save(ctx, ReviewComment{ReviewID: rev.ID, Body: "b"}); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Requests().Save(ctx, Request{Kind: "review", ProjectID: id, DeploymentID: dep.ID, Summary: "s", Source: "agent", ReviewID: rev.ID}); err != nil {
			t.Fatal(err)
		}
	}
	if err := p.Remove(ctx, "ledger"); err != nil {
		t.Fatal(err)
	}
	for table, want := range map[string]int{"projects": 1, "project_repos": 1, "deployments": 1, "instances": 1, "team_messages": 2, "message_tags": 1, "topics": 2,
		"team_actions": 1, "work_items": 1, "merge_requests": 1, "requests": 1, "reviews": 1, "review_comments": 1} {
		var n int
		if err := db.sql.QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != want {
			t.Errorf("%s has %d rows, want relay's %d", table, n, want)
		}
	}
	if err := p.Remove(ctx, "ledger"); !errors.Is(err, ErrNotFound) {
		t.Errorf("removed twice: %v", err)
	}
	// Added again: a new deployment, not the old one revived.
	if err := p.Create(ctx, "ledger"); err != nil {
		t.Fatal(err)
	}
	dep, err := db.Deployments().Deploy(ctx, "atlas", "ledger")
	if err != nil {
		t.Fatal(err)
	}
	if insts, _ := db.Instances().List(ctx, dep.ID); len(insts) != 0 {
		t.Errorf("the old instances came back: %+v", insts)
	}
}

// Foreman's own stop keeps its reason; the CEO's later Stop doesn't replace
// it, and a redeploy clears it.
func TestStopReason(t *testing.T) {
	deps := open(t).Deployments()
	d, _ := deps.Deploy(ctx, "atlas", "ledger")
	if err := deps.Stop(ctx, d.ID, "its project is gone"); err != nil {
		t.Fatal(err)
	}
	if err := deps.Stop(ctx, d.ID, ""); err != nil {
		t.Fatal(err)
	}
	if got, _ := deps.Get(ctx, d.ID); got.StopReason != "its project is gone" {
		t.Errorf("reason %q", got.StopReason)
	}
	r, _ := deps.Deploy(ctx, "atlas", "ledger")
	if r.StopReason != "" {
		t.Errorf("redeployed with reason %q", r.StopReason)
	}
}

func TestReviewsAndTheirComments(t *testing.T) {
	db := open(t)
	revs, comments := db.Reviews(), db.ReviewComments()
	r, err := revs.Save(ctx, Review{ProjectID: "ledger", Branch: "lead/atlas/integration"})
	if err != nil || r.ID != "rev-1" || r.CreatedAt.IsZero() || !r.ChangesRequestedAt.IsZero() {
		t.Fatalf("saved %+v %v", r, err)
	}
	r.ChangesRequestedAt = time.Date(2026, 10, 21, 9, 0, 0, 0, time.UTC)
	r.ChangesNote = "round it"
	r.WithdrawnAt, r.WithdrawnReason, r.SupersededBy = time.Date(2026, 10, 22, 9, 0, 0, 0, time.UTC), "all of it is in lead/atlas/big", "rev-9"
	if _, err := revs.Save(ctx, r); err != nil {
		t.Fatal(err)
	}
	if got, err := revs.Get(ctx, "rev-1"); err != nil || !got.ChangesRequestedAt.Equal(r.ChangesRequestedAt) || got.Branch != r.Branch ||
		!got.WithdrawnAt.Equal(r.WithdrawnAt) || got.WithdrawnReason != r.WithdrawnReason || got.SupersededBy != "rev-9" || got.ChangesNote != "round it" {
		t.Errorf("got %+v %v", got, err)
	}
	if _, err := revs.Save(ctx, Review{ProjectID: "other", Branch: "lead/x/y"}); err != nil {
		t.Fatal(err)
	}
	if list, _ := revs.ForProject(ctx, r.ProjectID); len(list) != 1 || list[0].ID != "rev-1" {
		t.Errorf("of its project %+v", list)
	}
	if list, _ := revs.ForProject(ctx, "other"); len(list) != 1 || list[0].ID != "rev-2" || !list[0].WithdrawnAt.IsZero() || list[0].SupersededBy != "" {
		t.Errorf("of the other %+v", list)
	}

	line, err := comments.Save(ctx, ReviewComment{ReviewID: "rev-1", Repo: "api", Path: "a.go", Side: "new", Line: 12, Commit: "c0ffee", Snippet: "x := 1", Body: "why 1?"})
	if err != nil || line.ID != "com-1" || line.State != CommentDraft || line.CreatedAt.IsZero() {
		t.Fatalf("saved %+v %v", line, err)
	}
	if _, err := comments.Save(ctx, ReviewComment{ReviewID: "rev-1", Body: "general"}); err != nil {
		t.Fatal(err)
	}
	if _, err := comments.Save(ctx, ReviewComment{ReviewID: "rev-2", Body: "elsewhere"}); err != nil {
		t.Fatal(err)
	}
	line.State, line.SentAt = CommentSent, time.Now().UTC()
	if _, err := comments.Save(ctx, line); err != nil {
		t.Fatal(err)
	}
	got, err := comments.ForReview(ctx, "rev-1")
	if err != nil || len(got) != 2 || got[0].State != CommentSent || got[0].SentAt.IsZero() || got[0].Line != 12 || got[0].Snippet != "x := 1" || got[1].Repo != "" {
		t.Errorf("for rev-1 %+v %v", got, err)
	}
	if err := comments.Delete(ctx, "com-2"); err != nil {
		t.Fatal(err)
	}
	if _, err := comments.Get(ctx, "com-2"); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted: %v", err)
	}
	for _, id := range []string{"com-9", "rev-1", ""} {
		if err := comments.Delete(ctx, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("delete %q: %v", id, err)
		}
	}
	if _, err := revs.Get(ctx, "mr-1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a merge request id is no review: %v", err)
	}
}

// Open merge requests from before reviews: one review per branch, their review
// requests merged into one; closed ones keep none.
func TestOpenMergeRequestsFromBeforeGetAReviewPerBranch(t *testing.T) {
	db := migratedTo(t, 4)
	const at = "2026-10-20T00:00:00Z"
	if _, err := db.Exec(`
		INSERT INTO merge_requests (project_id, author_instance, repo, branch, state, created_at) VALUES
			('ledger', 'mara@ledger', 'api', 'lead/atlas/integration', 'open', '` + at + `'),
			('ledger', 'mara@ledger', 'web', 'lead/atlas/integration', 'open', '` + at + `'),
			('ledger', 'mara@ledger', 'api', 'lead/atlas/old', 'merged', '` + at + `'),
			('ledger', 'mara@ledger', 'api', 'lead/atlas/v2', 'open', '` + at + `');
		INSERT INTO requests (kind, project_id, summary, options, source, status, created_at, merge_request_id, links) VALUES
			('review', 'ledger', 'api', '[]', 'agent', 'open', '` + at + `', 'mr-1', '[]'),
			('review', 'ledger', 'web', '[]', 'agent', 'open', '` + at + `', 'mr-2', '[]'),
			('review', 'ledger', 'old', '[]', 'agent', 'resolved', '` + at + `', 'mr-3', '[]'),
			('review', 'ledger', 'v2', '[]', 'agent', 'open', '` + at + `', 'mr-4', '[]');`); err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db, migrationFiles); err != nil {
		t.Fatal(err)
	}
	mrs := mergeRequests{db}
	for id, want := range map[string]string{"mr-1": "rev-1", "mr-2": "rev-1", "mr-3": "", "mr-4": "rev-2"} {
		if m, err := mrs.Get(ctx, id); err != nil || m.ReviewID != want {
			t.Errorf("%s in %q, want %q (%v)", id, m.ReviewID, want, err)
		}
	}
	open, err := requests{db}.Open(ctx)
	if err != nil || len(open) != 2 || open[0].ID != "req-1" || open[0].ReviewID != "rev-1" || open[1].ReviewID != "rev-2" {
		t.Errorf("open requests %+v %v", open, err)
	}
	if list, _ := (reviews{db}).ForProject(ctx, "ledger"); len(list) != 2 || list[0].Branch != "lead/atlas/integration" || list[1].Branch != "lead/atlas/v2" {
		t.Errorf("reviews %+v", list)
	}
}

// migratedTo is a database with the first n of the real migrations applied,
// to fill with rows from before the next ones.
func migratedTo(t *testing.T, n int) *sql.DB {
	t.Helper()
	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil || len(names) < n {
		t.Fatalf("%d migrations: %v", len(names), err)
	}
	first := fstest.MapFS{}
	for _, name := range names[:n] {
		data, err := fs.ReadFile(migrationFiles, name)
		if err != nil {
			t.Fatal(err)
		}
		first[name] = &fstest.MapFile{Data: data}
	}
	db := rawDB(t)
	if err := migrate(ctx, db, first); err != nil {
		t.Fatal(err)
	}
	return db
}

// A merge request from before targets merges into its repo's default branch
// as it was then; one on a repo the project no longer has, into main.
func TestMergeRequestsFromBeforeTargetsGoToTheDefault(t *testing.T) {
	db := migratedTo(t, 13)
	const at = "2026-10-20T00:00:00Z"
	if _, err := db.Exec(`
		INSERT INTO projects (id, created_at) VALUES ('ledger', '` + at + `');
		INSERT INTO project_repos (project_id, name, path, root_commit, main) VALUES ('ledger', 'api', '/h/api', 'a', 'master');
		INSERT INTO merge_requests (project_id, author_instance, repo, branch, state, created_at) VALUES
			('ledger', 'mara@ledger', 'API', 'lead/atlas/one', 'open', '` + at + `'),
			('ledger', 'mara@ledger', 'gone', 'lead/atlas/two', 'merged', '` + at + `');`); err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db, migrationFiles); err != nil {
		t.Fatal(err)
	}
	mrs := mergeRequests{db}
	for id, want := range map[string]string{"mr-1": "master", "mr-2": "main"} {
		if m, err := mrs.Get(ctx, id); err != nil || m.Target != want {
			t.Errorf("%s into %q, want %q (%v)", id, m.Target, want, err)
		}
	}
}

// Before 015 a repo's default branch was a column, its other targets apart,
// and comments had no target: a comment was read on its merge request's
// target.
func TestTargetsFromBeforeOneList(t *testing.T) {
	db := migratedTo(t, 14)
	const at = "2026-11-01T00:00:00Z"
	if _, err := db.Exec(`
		INSERT INTO projects (id, created_at) VALUES ('ledger', '` + at + `');
		INSERT INTO project_repos (project_id, name, path, root_commit, default_branch) VALUES ('ledger', 'api', '/h/api', 'a', 'master');
		INSERT INTO repo_targets (project_id, repo, name, made_by, from_commit, created_at) VALUES ('ledger', 'api', 'release', 'mara@ledger', 'c0ffee', '` + at + `');
		INSERT INTO merge_requests (project_id, author_instance, repo, branch, state, created_at, review_id, target) VALUES
			('ledger', 'mara@ledger', 'api', 'lead/atlas/one', 'open', '` + at + `', 'rev-1', 'release');
		INSERT INTO review_comments (review_id, repo, path, side, line, body, created_at) VALUES
			('rev-1', 'api', 'a.go', 'old', 3, 'why', '` + at + `'),
			('rev-1', '', '', '', 0, 'general', '` + at + `');`); err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db, migrationFiles); err != nil {
		t.Fatal(err)
	}
	comments, err := reviewComments{db}.ForReview(ctx, "rev-1")
	if err != nil || len(comments) != 2 || comments[0].Target != "release" || comments[1].Target != "" {
		t.Errorf("%+v %v", comments, err)
	}
}

// Since 021 there is no list of targets: the targets are forgotten, and
// merge requests keep the branch they go into.
func TestOnlyTheDefaultBranchOfTheTargets(t *testing.T) {
	db := migratedTo(t, 20)
	const at = "2026-11-05T00:00:00Z"
	if _, err := db.Exec(`
		INSERT INTO projects (id, created_at) VALUES ('ledger', '` + at + `');
		INSERT INTO project_repos (project_id, name, path, root_commit) VALUES ('ledger', 'api', '/h/api', 'a'), ('ledger', 'web', '/h/web', 'b');
		INSERT INTO repo_targets (project_id, repo, name, made_by, from_commit, created_at, is_default) VALUES
			('ledger', 'api', 'release', 'mara@ledger', 'c0ffee', '` + at + `', 0),
			('ledger', 'api', 'trunk', '', '', '` + at + `', 1);
		INSERT INTO merge_requests (project_id, author_instance, repo, branch, state, created_at, target) VALUES
			('ledger', 'mara@ledger', 'api', 'lead/atlas/one', 'open', '` + at + `', 'release');`); err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db, migrationFiles); err != nil {
		t.Fatal(err)
	}
	if m, err := (mergeRequests{db}).Get(ctx, "mr-1"); err != nil || m.Target != "release" {
		t.Errorf("into %q (%v)", m.Target, err)
	}
	if _, err := db.Exec("SELECT 1 FROM repo_targets"); err == nil {
		t.Error("repo_targets is still there")
	}
}

// Settle ends an open request once: whichever way comes second (the CEO's
// dismissal, then the agent moving on) finds it closed, and changes nothing.
func TestSettleEndsAnOpenRequestOnce(t *testing.T) {
	db := open(t)
	reqs := db.Requests()
	r, err := reqs.Save(ctx, Request{Kind: "question", Source: "harness", Summary: "Overwrite?"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := reqs.Settle(ctx, r.ID, RequestDismissed, "")
	if err != nil || got.Status != RequestDismissed || got.ResolvedAt.IsZero() || got.Summary != "Overwrite?" {
		t.Fatalf("settled %+v %v", got, err)
	}
	if _, err := reqs.Settle(ctx, r.ID, RequestResolved, "answered in its session"); !errors.Is(err, ErrNotFound) {
		t.Errorf("settled twice: %v", err)
	}
	if open, _ := reqs.Open(ctx); len(open) != 0 {
		t.Errorf("open %+v", open)
	}
	for _, id := range []string{"req-9", "rev-1", ""} {
		if _, err := reqs.Settle(ctx, id, RequestResolved, ""); !errors.Is(err, ErrNotFound) {
			t.Errorf("%q: %v", id, err)
		}
	}
}

// Dropping the stored sandbox path keeps every instance: a database from
// before it opens with its instances as they were, but the path.
func TestInstancesSurviveTheSandboxPathsGoing(t *testing.T) {
	sqlDB := rawDB(t)
	before := fstest.MapFS{}
	names, _ := fs.Glob(migrationFiles, "migrations/*.sql")
	for _, name := range names {
		if filepath.Base(name) >= "028_" {
			break // the database as it was before 028
		}
		data, _ := fs.ReadFile(migrationFiles, name)
		before[name] = &fstest.MapFile{Data: data}
	}
	if err := migrate(ctx, sqlDB, before); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.Exec(`INSERT INTO deployments (id, team_id, project_id, status, created_at) VALUES ('atlas@ledger', 'atlas', 'ledger', 'active', '2026-11-01T00:00:00Z');
		INSERT INTO instances (id, deployment_id, agent_id, status, sandbox_path, harness) VALUES ('mara@ledger', 'atlas@ledger', 'mara', 'asleep', '/old/worktrees/ledger/mara', 'claude-code')`); err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, sqlDB, migrationFiles); err != nil {
		t.Fatal(err)
	}
	got, err := instances{sqlDB}.Get(ctx, "mara@ledger")
	if err != nil || got.AgentID != "mara" || got.Status != "asleep" || got.Harness != "claude-code" || got.MountedRepos != nil {
		t.Errorf("after the migration: %+v, %v", got, err)
	}
}

// 030 settles the duplicate open review requests a race made, the oldest of
// each review kept, then the store refuses a second open one (ErrExists);
// closed ones and other kinds are left alone.
func TestOneOpenReviewRequestPerReview(t *testing.T) {
	sqlDB := rawDB(t)
	before := fstest.MapFS{}
	names, _ := fs.Glob(migrationFiles, "migrations/*.sql")
	for _, name := range names {
		if filepath.Base(name) >= "030_" {
			break
		}
		data, _ := fs.ReadFile(migrationFiles, name)
		before[name] = &fstest.MapFile{Data: data}
	}
	if err := migrate(ctx, sqlDB, before); err != nil {
		t.Fatal(err)
	}
	reqs := requests{sqlDB}
	for _, r := range []Request{
		{Kind: "review", ReviewID: "rev-1", Summary: "oldest"}, // req-1
		{Kind: "review", ReviewID: "rev-1", Summary: "twice"},
		{Kind: "review", ReviewID: "rev-1", Summary: "thrice"},
		{Kind: "review", ReviewID: "rev-2", Summary: "alone"}, // req-4
		{Kind: "question", Summary: "a question"},             // req-5
	} {
		r.Source = "agent"
		if _, err := reqs.Save(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	if err := migrate(ctx, sqlDB, migrationFiles); err != nil {
		t.Fatal(err)
	}
	open, err := reqs.Open(ctx)
	var ids []string
	for _, r := range open {
		ids = append(ids, r.ID)
	}
	if err != nil || strings.Join(ids, ",") != "req-1,req-4,req-5" {
		t.Errorf("open %v %v", ids, err)
	}
	if got, err := reqs.ForReview(ctx, "rev-1"); err != nil || got.Summary != "oldest" {
		t.Errorf("rev-1's: %+v %v", got, err)
	}
	if _, err := reqs.Save(ctx, Request{Kind: "review", ReviewID: "rev-1", Source: "agent"}); !errors.Is(err, ErrExists) {
		t.Errorf("a second open one: %v", err)
	}
	if _, err := reqs.Settle(ctx, "req-1", RequestResolved, "merged"); err != nil {
		t.Fatal(err)
	}
	if _, err := reqs.Save(ctx, Request{Kind: "review", ReviewID: "rev-1", Source: "agent"}); err != nil {
		t.Errorf("open again once the first is settled: %v", err)
	}
}
