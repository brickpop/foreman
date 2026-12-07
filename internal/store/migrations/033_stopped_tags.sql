-- A tag gains the state stopped: the CEO stopped waiting on its own tag, which
-- ends unanswered and is never delivered. SQLite can't change a CHECK, so the
-- table is made again, every row copied as it is.
CREATE TABLE message_tags_new (
    message_id   INTEGER NOT NULL REFERENCES team_messages (id),
    instance     TEXT NOT NULL,
    waits        INTEGER NOT NULL,   -- 1: waits for an answer; 0: only delivers
    state        TEXT NOT NULL DEFAULT 'queued' CHECK (state IN ('queued', 'delivered', 'expired', 'failed', 'stopped')),
    reason       TEXT,
    delivered_at TEXT,
    answered_by  INTEGER REFERENCES team_messages (id),
    PRIMARY KEY (message_id, instance)
);
INSERT INTO message_tags_new (message_id, instance, waits, state, reason, delivered_at, answered_by)
SELECT message_id, instance, waits, state, reason, delivered_at, answered_by FROM message_tags ORDER BY rowid;
DROP TABLE message_tags;
ALTER TABLE message_tags_new RENAME TO message_tags;
CREATE INDEX message_tags_queued ON message_tags (instance, state);
