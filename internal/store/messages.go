package store

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// Message states: a tag's (wiki/product/architecture/protocol.md#messages).
const (
	MessageQueued    = "queued"
	MessageDelivered = "delivered"
	MessageExpired   = "expired"
	MessageFailed    = "failed"
	// MessageStopped is a tag of the CEO's that the CEO stopped waiting on:
	// it ends unanswered, and is never delivered from then on.
	MessageStopped = "stopped"
)

// stillWaits is the condition of a tag that waits for its agent's answer.
const stillWaits = "waits = 1 AND answered_by IS NULL AND state NOT IN ('expired', 'stopped')"

// KindContribute is a contribution's kind: the one message in a topic that
// answers no tag, so its author still answers with a post.
const KindContribute = "contribute"

// Message is one message of a topic (wiki/product/models/team-message.md):
// a post, a handoff, a contribution or a notice; or the CEO's answer to an
// escalation, the one message with no topic.
type Message struct {
	ID           int64
	DeploymentID string // the project's active one when it was written: its author's team
	TopicID      int64  // 0 for an answer
	Ref          string // a message from before topics: its msg-N
	From         string // an instance, or foreman / ceo
	Kind         string // post, handoff, contribute, notice, answer
	RequestID    string // the Inbox request it is about (an answer's escalation)
	Body         string
	Artifact     string // a branch or a wiki path
	Back         int    // how many earlier posts its readers need
	CreatedAt    time.Time
	Tags         []Tag // whom it reaches, in the order they were added
	ForCEO       bool  // it answers a tag the CEO wrote
}

// Tag is one agent a message reaches.
type Tag struct {
	MessageID   int64
	Instance    string
	Waits       bool // waits for an answer; else it only delivers
	State       string
	Reason      string
	DeliveredAt time.Time
	AnsweredBy  int64 // the message that answered it
}

// Waiting reports whether the tag still waits for its agent's answer.
func (t Tag) Waiting() bool {
	return t.Waits && t.AnsweredBy == 0 && t.State != MessageExpired && t.State != MessageStopped
}

// NewMessage is a message to store with its tags (Message.Tags), and, when
// Open is set, the topic to make with it (Message.TopicID is then ignored).
type NewMessage struct {
	Message
	Open *Topic
}

// Messages is the team_messages table, with each message's tags.
type Messages interface {
	// Add stores a message, its tags queued, in one transaction. A message in
	// a topic answers every tag its author waits on there, from its own
	// deployment, and reaches those tags' authors (an agent each) as a tag
	// that doesn't wait, besides its own tags. Every message in the topic
	// answers, except a contribution. Open's topic is made first:
	// ErrExists when its name is taken. ErrNotFound when its topic is gone
	// (deleted since the caller found it).
	Add(ctx context.Context, m NewMessage) (Message, error)
	// Get returns a message by its id.
	Get(ctx context.Context, id int64) (Message, error)
	// Posts returns up to limit messages of a topic, newest first, with ids
	// below before (0: up to the newest).
	Posts(ctx context.Context, topic, before int64, limit int) ([]Message, error)
	// After returns up to limit messages of a topic with ids after after,
	// oldest first.
	After(ctx context.Context, topic, after int64, limit int) ([]Message, error)
	// Count is how many messages of a topic have an id between after and
	// before, both left out (0: no bound).
	Count(ctx context.Context, topic, after, before int64) (int, error)
	// LastOwn is the newest message of a topic by instance in deployment;
	// 0 when it wrote none.
	LastOwn(ctx context.Context, topic int64, deployment, instance string) (int64, error)
	// Waiting returns the messages of a deployment that wait on instance's
	// answer, oldest first.
	Waiting(ctx context.Context, deployment, instance string) ([]Message, error)
	// AllWaiting returns the messages of a deployment that wait on any
	// agent's answer, oldest first: the CEO's view.
	AllWaiting(ctx context.Context, deployment string) ([]Message, error)
	// Queued returns the messages of a deployment with a tag of instance
	// still to deliver, oldest first.
	Queued(ctx context.Context, deployment, instance string) ([]Message, error)
	// SetState moves instance's tags on messages to a state; delivered also
	// stamps the time. A stopped tag stays stopped, but for one superseded
	// (ReasonSuperseded) moved back to queued.
	SetState(ctx context.Context, instance string, ids []int64, state, reason string) error
	// Supersede stops instance's tags that a newer post waits on instead:
	// a tag still waiting, already delivered (or failed), whose post's
	// author has since tagged instance again in the same topic, from the
	// same deployment. Only the newest post waits. A queued tag is left to
	// its delivery, then superseded.
	Supersede(ctx context.Context, instance string) error
	// StopWaiting ends instance's tag on the message while it still waits
	// (stopped: unanswered, never delivered from then on), and the older
	// ones of the same author in its topic that still wait on instance.
	// stopped says it did, false for a tag that no longer waits or doesn't
	// exist.
	StopWaiting(ctx context.Context, message int64, instance string) (stopped bool, err error)
	// Expire ends what waits in a deployment: its queued tags, and its tags
	// still waiting for an answer. It returns those messages.
	Expire(ctx context.Context, deploymentID, reason string) ([]Message, error)
}

// Messages returns the team_messages table.
func (db *DB) Messages() Messages { return messages{db.sql} }

type messages struct{ db *sql.DB }

// FromCEO is the author of the CEO's messages.
const FromCEO = "ceo"

// FromForeman is the author of Foreman's notices (a merge, a moved branch): they never make a
// topic unread for the CEO.
const FromForeman = "foreman"

const messageColumns = "id, deployment_id, topic_id, ref, from_instance, kind, request_id, body, artifact_ref, back, created_at"

func (s messages) Add(ctx context.Context, n NewMessage) (Message, error) {
	tx, err := s.db.BeginTx(ctx, nil) // immediate: answers and tags read and written as one
	if err != nil {
		return Message{}, err
	}
	defer func() { _ = tx.Rollback() }()
	m := n.Message
	if n.Open != nil {
		if err := addTopic(ctx, tx, n.Open); err != nil {
			return Message{}, err
		}
		m.TopicID = n.Open.ID
	}
	m.CreatedAt = time.Now().UTC()
	res, err := tx.ExecContext(ctx, "INSERT INTO team_messages (deployment_id, topic_id, from_instance, kind, request_id, body, artifact_ref, back, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
		m.DeploymentID, nullID(m.TopicID), m.From, m.Kind, nullText(m.RequestID), m.Body, nullText(m.Artifact), m.Back, timeText(m.CreatedAt))
	if err != nil {
		return Message{}, topicGone(ctx, tx, m.TopicID, err)
	}
	if m.ID, err = res.LastInsertId(); err != nil {
		return Message{}, err
	}
	tags := m.Tags
	// Every message in the topic answers, except a contribution.
	if m.TopicID != 0 && m.Kind != KindContribute {
		authors, forCEO, err := answer(ctx, tx, m)
		if err != nil {
			return Message{}, err
		}
		m.ForCEO = forCEO
		for _, a := range authors {
			if !slices.ContainsFunc(tags, func(t Tag) bool { return t.Instance == a }) {
				tags = append(tags, Tag{Instance: a})
			}
		}
	}
	m.Tags = nil
	for _, t := range tags {
		t.MessageID, t.State, t.Reason, t.DeliveredAt, t.AnsweredBy = m.ID, MessageQueued, "", time.Time{}, 0
		if _, err := tx.ExecContext(ctx, "INSERT INTO message_tags (message_id, instance, waits, state) VALUES (?, ?, ?, ?)", t.MessageID, t.Instance, t.Waits, t.State); err != nil {
			return Message{}, err
		}
		m.Tags = append(m.Tags, t)
		if t.Waits {
			if _, err := tx.ExecContext(ctx, supersede, t.Instance, t.Instance); err != nil {
				return Message{}, err
			}
		}
	}
	return m, tx.Commit()
}

// topicGone is ErrNotFound when err is a foreign key failing because the
// message's topic is gone (deleted since the caller found it), else err.
func topicGone(ctx context.Context, tx *sql.Tx, topic int64, err error) error {
	var e *sqlite.Error
	if topic == 0 || !errors.As(err, &e) || e.Code() != sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY {
		return err
	}
	var one int
	if errors.Is(tx.QueryRowContext(ctx, "SELECT 1 FROM topics WHERE id = ?", topic).Scan(&one), sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// ReasonSuperseded is the reason of a tag stopped because a newer post of
// its author waits instead. Unlike the CEO's own stop, it can be taken back:
// a delivery whose typing fails queues it again (SetState).
const ReasonSuperseded = "superseded"

// supersede stops the tags of an instance (the first and second argument)
// that a newer post of the same author, topic and deployment waits on
// instead, once they are no longer queued (Messages.Supersede).
const supersede = `UPDATE message_tags SET state = 'stopped', reason = '` + ReasonSuperseded + `'
	WHERE instance = ? AND state != 'queued' AND ` + stillWaits + `
	AND EXISTS (SELECT 1 FROM team_messages o
		JOIN team_messages n ON n.topic_id = o.topic_id AND n.from_instance = o.from_instance AND n.deployment_id = o.deployment_id AND n.id > o.id
		JOIN message_tags nt ON nt.message_id = n.id AND nt.instance = ? AND nt.waits = 1
		WHERE o.id = message_tags.message_id)`

func (s messages) Supersede(ctx context.Context, instance string) error {
	_, err := s.db.ExecContext(ctx, supersede, instance, instance)
	return err
}

// answer marks m as the answer to every tag its author waits on in m's
// topic, from m's deployment, and returns those tags' authors that are agents
// (an answer to the CEO's or Foreman's tag reaches no one), and forCEO when
// one of the tags is the CEO's.
func answer(ctx context.Context, tx *sql.Tx, m Message) (authors []string, forCEO bool, err error) {
	rows, err := tx.QueryContext(ctx, `UPDATE message_tags SET answered_by = ?
		WHERE instance = ? AND `+stillWaits+`
		AND message_id IN (SELECT id FROM team_messages WHERE topic_id = ? AND deployment_id = ? AND id != ?)
		RETURNING message_id`, m.ID, m.From, m.TopicID, m.DeploymentID, m.ID)
	if err != nil {
		return nil, false, err
	}
	var answered []any
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, false, err
		}
		answered = append(answered, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(answered) == 0 {
		return nil, false, err
	}
	rows, err = tx.QueryContext(ctx, "SELECT from_instance FROM team_messages WHERE id IN ("+placeholders(len(answered))+") GROUP BY from_instance ORDER BY MIN(id)", answered...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	for rows.Next() {
		var a string
		if err := rows.Scan(&a); err != nil {
			return nil, false, err
		}
		forCEO = forCEO || a == FromCEO
		if strings.Contains(a, "@") && a != m.From && !slices.Contains(authors, a) {
			authors = append(authors, a)
		}
	}
	return authors, forCEO, rows.Err()
}

func (s messages) Get(ctx context.Context, id int64) (Message, error) {
	list, err := s.query(ctx, "SELECT "+messageColumns+" FROM team_messages WHERE id = ?", id)
	if err != nil {
		return Message{}, err
	}
	if len(list) == 0 {
		return Message{}, ErrNotFound
	}
	return list[0], nil
}

func (s messages) Posts(ctx context.Context, topic, before int64, limit int) ([]Message, error) {
	if before == 0 {
		return s.query(ctx, "SELECT "+messageColumns+" FROM team_messages WHERE topic_id = ? ORDER BY id DESC LIMIT ?", topic, limit)
	}
	return s.query(ctx, "SELECT "+messageColumns+" FROM team_messages WHERE topic_id = ? AND id < ? ORDER BY id DESC LIMIT ?", topic, before, limit)
}

func (s messages) After(ctx context.Context, topic, after int64, limit int) ([]Message, error) {
	return s.query(ctx, "SELECT "+messageColumns+" FROM team_messages WHERE topic_id = ? AND id > ? ORDER BY id LIMIT ?", topic, after, limit)
}

func (s messages) Count(ctx context.Context, topic, after, before int64) (int, error) {
	q, args := "SELECT COUNT(*) FROM team_messages WHERE topic_id = ? AND id > ?", []any{topic, after}
	if before != 0 {
		q, args = q+" AND id < ?", append(args, before)
	}
	var n int
	err := s.db.QueryRowContext(ctx, q, args...).Scan(&n)
	return n, err
}

func (s messages) LastOwn(ctx context.Context, topic int64, deployment, instance string) (int64, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, "SELECT COALESCE(MAX(id), 0) FROM team_messages WHERE topic_id = ? AND deployment_id = ? AND from_instance = ?", topic, deployment, instance).Scan(&id)
	return id, err
}

func (s messages) Waiting(ctx context.Context, deployment, instance string) ([]Message, error) {
	return s.query(ctx, `SELECT `+messageColumns+` FROM team_messages WHERE deployment_id = ? AND id IN
		(SELECT message_id FROM message_tags WHERE instance = ? AND `+stillWaits+`) ORDER BY id`, deployment, instance)
}

func (s messages) AllWaiting(ctx context.Context, deployment string) ([]Message, error) {
	return s.query(ctx, `SELECT `+messageColumns+` FROM team_messages WHERE deployment_id = ? AND id IN
		(SELECT message_id FROM message_tags WHERE `+stillWaits+`) ORDER BY id`, deployment)
}

func (s messages) Queued(ctx context.Context, deployment, instance string) ([]Message, error) {
	return s.query(ctx, `SELECT `+messageColumns+` FROM team_messages WHERE deployment_id = ? AND id IN
		(SELECT message_id FROM message_tags WHERE instance = ? AND state = 'queued') ORDER BY id`, deployment, instance)
}

func (s messages) SetState(ctx context.Context, instance string, ids []int64, state, reason string) error {
	var delivered any
	if state == MessageDelivered {
		delivered = timeText(time.Now())
	}
	for _, id := range ids {
		// A stopped tag stays stopped: a delivery under way when the CEO
		// stopped it changes nothing. But a tag a newer post superseded
		// while its delivery was being typed is queued again when that
		// typing failed: it was never delivered.
		if _, err := s.db.ExecContext(ctx, `UPDATE message_tags SET state = ?, reason = ?, delivered_at = COALESCE(?, delivered_at)
			WHERE message_id = ? AND instance = ? AND (state != 'stopped' OR (? = 'queued' AND reason = '`+ReasonSuperseded+`'))`,
			state, nullText(reason), delivered, id, instance, state); err != nil {
			return err
		}
	}
	return nil
}

func (s messages) StopWaiting(ctx context.Context, message int64, instance string) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, "UPDATE message_tags SET state = 'stopped', reason = NULL WHERE message_id = ? AND instance = ? AND "+stillWaits, message, instance)
	if err != nil {
		return false, err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return false, err
	}
	// The older tags of instance from the same author in the topic, which
	// this one superseded (still queued, so not yet stopped): nothing waits
	// behind it. The CEO's stop, so final like the first: no reason.
	if _, err := tx.ExecContext(ctx, `UPDATE message_tags SET state = 'stopped', reason = NULL
		WHERE instance = ? AND `+stillWaits+`
		AND message_id IN (SELECT o.id FROM team_messages o JOIN team_messages n
			ON n.topic_id = o.topic_id AND n.from_instance = o.from_instance AND n.deployment_id = o.deployment_id AND o.id < n.id
			WHERE n.id = ?)`, instance, message); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

func (s messages) Expire(ctx context.Context, deploymentID, reason string) ([]Message, error) {
	rows, err := s.db.QueryContext(ctx, `UPDATE message_tags SET state = 'expired', reason = ?
		WHERE (state = 'queued' OR (`+stillWaits+`))
		AND message_id IN (SELECT id FROM team_messages WHERE deployment_id = ?)
		RETURNING message_id`, reason, deploymentID)
	if err != nil {
		return nil, err
	}
	var ids []any
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		if !slices.Contains(ids, any(id)) {
			ids = append(ids, id)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(ids) == 0 {
		return []Message{}, err
	}
	return s.query(ctx, "SELECT "+messageColumns+" FROM team_messages WHERE id IN ("+placeholders(len(ids))+") ORDER BY id", ids...)
}

// query reads messages, each with its tags.
func (s messages) query(ctx context.Context, q string, args ...any) ([]Message, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	list := []Message{}
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		list = append(list, m)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(list) == 0 {
		return list, err
	}
	if err := s.tags(ctx, list); err != nil {
		return nil, err
	}
	return list, s.forCEO(ctx, list)
}

// forCEO marks the messages that answer a tag the CEO wrote.
func (s messages) forCEO(ctx context.Context, list []Message) error {
	ids := make([]any, len(list))
	at := map[int64]int{}
	for i, m := range list {
		ids[i], at[m.ID] = m.ID, i
	}
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT t.answered_by FROM message_tags t JOIN team_messages q ON q.id = t.message_id
		WHERE q.from_instance = ? AND t.answered_by IN (`+placeholders(len(ids))+`)`, append([]any{FromCEO}, ids...)...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return err
		}
		list[at[id]].ForCEO = true
	}
	return rows.Err()
}

// tags fills in each message's tags.
func (s messages) tags(ctx context.Context, list []Message) error {
	ids := make([]any, len(list))
	at := map[int64]int{}
	for i, m := range list {
		ids[i], at[m.ID] = m.ID, i
	}
	rows, err := s.db.QueryContext(ctx, "SELECT message_id, instance, waits, state, reason, delivered_at, answered_by FROM message_tags WHERE message_id IN ("+placeholders(len(ids))+") ORDER BY rowid", ids...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var t Tag
		var reason, delivered sql.NullString
		var answered sql.NullInt64
		if err := rows.Scan(&t.MessageID, &t.Instance, &t.Waits, &t.State, &reason, &delivered, &answered); err != nil {
			return err
		}
		t.Reason, t.AnsweredBy = reason.String, answered.Int64
		if t.DeliveredAt, err = parseTime(delivered); err != nil {
			return err
		}
		m := &list[at[t.MessageID]]
		m.Tags = append(m.Tags, t)
	}
	return rows.Err()
}

func scanMessage(row interface{ Scan(...any) error }) (Message, error) {
	var m Message
	var topic sql.NullInt64
	var ref, request, artifact, created sql.NullString
	err := row.Scan(&m.ID, &m.DeploymentID, &topic, &ref, &m.From, &m.Kind, &request, &m.Body, &artifact, &m.Back, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return Message{}, ErrNotFound
	}
	if err != nil {
		return Message{}, err
	}
	m.TopicID, m.Ref, m.RequestID, m.Artifact = topic.Int64, ref.String, request.String, artifact.String
	m.CreatedAt, err = parseTime(created)
	return m, err
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?, ", n), ", ")
}

// nullID stores 0 as NULL.
func nullID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}
