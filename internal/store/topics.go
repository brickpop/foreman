package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// Topics (wiki/product/models/team-message.md): every message between agents
// belongs to one. Card, free and foreman topics belong to the project, so a
// card keeps its comments when the team changes; a DM belongs to its
// deployment, so a new team never inherits an old one's.

// Topic kinds.
const (
	TopicCard    = "card"
	TopicFree    = "free"
	TopicDM      = "dm"
	TopicForeman = "foreman"
)

// Topic is one conversation of a project.
type Topic struct {
	ID           int64
	ProjectID    string
	DeploymentID string // a DM's; "" for the project's topics
	Kind         string // card, free, dm, foreman
	Name         string // a card's slug, <opener>:<slug>, dm:<a>+<b>, foreman
	Title        string // a free topic's
	MemberA      string // a DM's two agents, instance ids, sorted
	MemberB      string
	OpenedBy     string
	CreatedAt    time.Time
	CEOReadID    int64
	Posts        int     // how many messages it holds
	Last         Message // its newest message, without tags; zero when it has none
	LastOther    int64   // its newest message by anyone but the CEO and Foreman (whose notices never make it unread); 0 when none
	UnreadForCEO int     // its messages after CEOReadID that answer a tag the CEO wrote
}

// ActiveAt is when t was last active: its newest message's time, or its
// creation when it has none. The CEO's list is sorted by it.
func (t Topic) ActiveAt() time.Time {
	if t.Last.ID != 0 {
		return t.Last.CreatedAt
	}
	return t.CreatedAt
}

// Topics is the topics table.
type Topics interface {
	// Get returns a topic by its id.
	Get(ctx context.Context, id int64) (Topic, error)
	// ByName returns the topic of the project named name: one of the
	// project's when deployment is "", else the deployment's DM.
	ByName(ctx context.Context, project, deployment, name string) (Topic, error)
	// Open stores a topic with no message (the CEO's, made before its first
	// post): ErrExists when its name is taken. t gets its id and time.
	Open(ctx context.Context, t *Topic) error
	// List returns every topic of the project, every deployment's DMs
	// included, the most recently active first (ActiveAt).
	List(ctx context.Context, project string) ([]Topic, error)
	// MarkRead moves the CEO's read position in a topic forward to upTo, at
	// most its newest message, and returns the position after; moved says it
	// changed.
	MarkRead(ctx context.Context, id, upTo int64) (readID int64, moved bool, err error)
	// Delete removes a topic of the project with its messages and their
	// tags, those still waiting or queued included, and its read position,
	// in one transaction: ErrNotFound when the project has no such topic.
	// With quietBefore set (the automatic delete), a topic active since then
	// is kept, and deleted is false.
	Delete(ctx context.Context, project string, id int64, quietBefore time.Time) (deleted bool, err error)
	// Quiet returns every project's topics last active (ActiveAt) before t,
	// the oldest first.
	Quiet(ctx context.Context, before time.Time) ([]Topic, error)
	// Sweep returns the automatic delete's clock: zero before its first run.
	Sweep(ctx context.Context) (Sweep, error)
	// SetSweep stores the automatic delete's clock.
	SetSweep(ctx context.Context, s Sweep) error
}

// Sweep is the automatic delete's clock (wiki/product/models/team-message.md):
// when it last ran, and until when it deletes nothing.
type Sweep struct {
	LastAt, HoldUntil time.Time
}

// Topics returns the topics table.
func (db *DB) Topics() Topics { return topics{db.sql} }

type topics struct{ db *sql.DB }

const topicColumns = "id, project_id, deployment_id, kind, name, title, member_a, member_b, opened_by, created_at, ceo_read_id"

// topicQuery reads topics with their message count, newest message and
// unread answers to the CEO.
var topicQuery = `SELECT ` + qualified("topics", topicColumns) + `,
	(SELECT COUNT(*) FROM team_messages WHERE topic_id = topics.id),
	(SELECT COALESCE(MAX(id), 0) FROM team_messages WHERE topic_id = topics.id AND from_instance NOT IN ('` + FromCEO + `', '` + FromForeman + `')),
	(SELECT COUNT(DISTINCT t.answered_by) FROM message_tags t JOIN team_messages q ON q.id = t.message_id
		WHERE q.topic_id = topics.id AND q.from_instance = '` + FromCEO + `' AND t.answered_by > COALESCE(topics.ceo_read_id, 0)),
	COALESCE(m.id, 0), m.deployment_id, m.from_instance, m.kind, m.body, m.created_at FROM topics ` + newest

// newest joins each topic's newest message, as m.
const newest = "LEFT JOIN team_messages m ON m.id = (SELECT MAX(id) FROM team_messages WHERE topic_id = topics.id)"

func (s topics) Get(ctx context.Context, id int64) (Topic, error) {
	return scanTopic(s.db.QueryRowContext(ctx, topicQuery+" WHERE topics.id = ?", id))
}

func (s topics) ByName(ctx context.Context, project, deployment, name string) (Topic, error) {
	return scanTopic(s.db.QueryRowContext(ctx, topicQuery+" WHERE topics.project_id = ? AND COALESCE(topics.deployment_id, '') = ? AND topics.name = ?", project, deployment, name))
}

// activeAt is Topic.ActiveAt in topicQuery, as a time: the stored text drops
// a time's trailing zeros, so it sorts wrong within a second.
const activeAt = "julianday(COALESCE(m.created_at, topics.created_at))"

func (s topics) Open(ctx context.Context, t *Topic) error {
	return addTopic(ctx, s.db, t)
}

func (s topics) Delete(ctx context.Context, project string, id int64, quietBefore time.Time) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil) // immediate: no post lands between the check and the delete
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	var one int
	err = tx.QueryRowContext(ctx, "SELECT 1 FROM topics WHERE id = ? AND project_id = ?", id, project).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	if err != nil {
		return false, err
	}
	if !quietBefore.IsZero() {
		var quiet bool
		if err := tx.QueryRowContext(ctx, "SELECT "+activeAt+" < julianday(?) FROM topics "+newest+" WHERE topics.id = ?", timeText(quietBefore), id).Scan(&quiet); err != nil || !quiet {
			return false, err
		}
	}
	// Nothing outside the topic points into it (an answer answers within its
	// topic); if something did, a foreign key fails and nothing goes.
	for _, q := range []string{
		"DELETE FROM message_tags WHERE message_id IN (SELECT id FROM team_messages WHERE topic_id = ?)",
		"DELETE FROM team_messages WHERE topic_id = ?",
		"DELETE FROM topics WHERE id = ?",
	} {
		if _, err := tx.ExecContext(ctx, q, id); err != nil {
			return false, err
		}
	}
	return true, tx.Commit()
}

func (s topics) Quiet(ctx context.Context, before time.Time) ([]Topic, error) {
	return s.list(ctx, topicQuery+" WHERE "+activeAt+" < julianday(?) ORDER BY "+activeAt+", topics.id", timeText(before))
}

func (s topics) Sweep(ctx context.Context) (Sweep, error) {
	var last, hold sql.NullString
	err := s.db.QueryRowContext(ctx, "SELECT last_at, hold_until FROM topic_sweep WHERE id = 1").Scan(&last, &hold)
	if errors.Is(err, sql.ErrNoRows) {
		return Sweep{}, nil
	}
	if err != nil {
		return Sweep{}, err
	}
	var sw Sweep
	if sw.LastAt, err = parseTime(last); err != nil {
		return Sweep{}, err
	}
	sw.HoldUntil, err = parseTime(hold)
	return sw, err
}

func (s topics) SetSweep(ctx context.Context, sw Sweep) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO topic_sweep (id, last_at, hold_until) VALUES (1, ?, ?)
		ON CONFLICT (id) DO UPDATE SET last_at = excluded.last_at, hold_until = excluded.hold_until`, timeText(sw.LastAt), timeText(sw.HoldUntil))
	return err
}

func (s topics) List(ctx context.Context, project string) ([]Topic, error) {
	return s.list(ctx, topicQuery+" WHERE topics.project_id = ? ORDER BY "+activeAt+" DESC, topics.id DESC", project)
}

// list runs a topicQuery that returns many topics.
func (s topics) list(ctx context.Context, q string, args ...any) ([]Topic, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Topic{}
	for rows.Next() {
		t, err := scanTopic(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, t)
	}
	return list, rows.Err()
}

func (s topics) MarkRead(ctx context.Context, id, upTo int64) (int64, bool, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE topics SET ceo_read_id = MIN(?, (SELECT MAX(id) FROM team_messages WHERE topic_id = topics.id))
		WHERE id = ? AND COALESCE(ceo_read_id, 0) < MIN(?, COALESCE((SELECT MAX(id) FROM team_messages WHERE topic_id = topics.id), 0))`, upTo, id, upTo)
	if err != nil {
		return 0, false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, false, err
	}
	var read sql.NullInt64
	if err := s.db.QueryRowContext(ctx, "SELECT ceo_read_id FROM topics WHERE id = ?", id).Scan(&read); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, false, ErrNotFound
		}
		return 0, false, err
	}
	return read.Int64, n > 0, nil
}

// qualified is columns, each prefixed with table.
func qualified(table, columns string) string {
	return table + "." + strings.ReplaceAll(columns, ", ", ", "+table+".")
}

// addTopic stores a new topic, in a transaction or not: ErrExists when its
// name is taken.
func addTopic(ctx context.Context, tx interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, t *Topic) error {
	t.CreatedAt = time.Now().UTC()
	res, err := tx.ExecContext(ctx, "INSERT INTO topics (project_id, deployment_id, kind, name, title, member_a, member_b, opened_by, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
		t.ProjectID, nullText(t.DeploymentID), t.Kind, t.Name, nullText(t.Title), nullText(t.MemberA), nullText(t.MemberB), t.OpenedBy, timeText(t.CreatedAt))
	if err != nil {
		return unique(err)
	}
	t.ID, err = res.LastInsertId()
	return err
}

func scanTopic(row interface{ Scan(...any) error }) (Topic, error) {
	var t Topic
	var deployment, title, a, b, created sql.NullString
	var lastDeployment, lastFrom, lastKind, lastBody, lastAt sql.NullString
	var read sql.NullInt64
	err := row.Scan(&t.ID, &t.ProjectID, &deployment, &t.Kind, &t.Name, &title, &a, &b, &t.OpenedBy, &created, &read,
		&t.Posts, &t.LastOther, &t.UnreadForCEO, &t.Last.ID, &lastDeployment, &lastFrom, &lastKind, &lastBody, &lastAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Topic{}, ErrNotFound
	}
	if err != nil {
		return Topic{}, err
	}
	t.DeploymentID, t.Title, t.MemberA, t.MemberB, t.CEOReadID = deployment.String, title.String, a.String, b.String, read.Int64
	if t.Last.ID != 0 {
		t.Last.TopicID, t.Last.DeploymentID, t.Last.From, t.Last.Kind, t.Last.Body = t.ID, lastDeployment.String, lastFrom.String, lastKind.String, lastBody.String
	}
	if t.CreatedAt, err = parseTime(created); err != nil {
		return Topic{}, err
	}
	t.Last.CreatedAt, err = parseTime(lastAt)
	return t, err
}
