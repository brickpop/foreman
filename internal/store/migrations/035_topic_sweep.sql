-- The automatic delete of quiet topics keeps its clock here, one row: when it
-- last ran, and until when it deletes nothing (after Foreman was off, or the
-- clock jumped), so the CEO sees what is there first.
CREATE TABLE topic_sweep (
    id         INTEGER PRIMARY KEY CHECK (id = 1),
    last_at    TEXT NOT NULL,
    hold_until TEXT NOT NULL
);
