-- Topics (wiki/product/models/team-message.md): every message between agents
-- belongs to a topic, and who a message reaches moves to message_tags, one
-- row per agent. Nothing is lost:
-- - each old message's recipient and delivery state becomes its one tag, an
--   ask's waiting for its reply (answered_by);
-- - messages between two agents go to their deployment's DM for the pair;
-- - answers (the CEO's, to an escalation) keep no topic;
-- - anything else (Foreman's or the CEO's notices) goes to the project's
--   foreman topic;
-- - ask and reply become post; an answer's request stays as request_id.
-- The old rows are kept aside first: team_messages is made again (SQLite
-- can't drop its columns and CHECK), and message_tags references it.

CREATE TEMP TABLE old_messages AS SELECT * FROM team_messages;

CREATE TABLE topics (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id    TEXT NOT NULL,   -- as deployments.project_id: a deployment's project row may be gone, its messages kept
    deployment_id TEXT REFERENCES deployments (id),     -- set for a DM only
    kind          TEXT NOT NULL CHECK (kind IN ('card', 'free', 'dm', 'foreman')),
    name          TEXT NOT NULL,   -- a card's slug, <opener>:<slug>, dm:<a>+<b>, foreman
    title         TEXT,            -- a free topic's
    member_a      TEXT,            -- a DM's two agents, instance ids, sorted by agent id
    member_b      TEXT,
    opened_by     TEXT NOT NULL,
    created_at    TEXT NOT NULL,
    ceo_read_id   INTEGER          -- the newest message the CEO has read in it
);
CREATE UNIQUE INDEX topics_name ON topics (project_id, COALESCE(deployment_id, ''), name);

-- The foreman topic of each project with a message that goes there.
INSERT INTO topics (project_id, kind, name, opened_by, created_at)
SELECT d.project_id, 'foreman', 'foreman', 'foreman', MIN(m.created_at)
FROM old_messages m JOIN deployments d ON d.id = m.deployment_id
WHERE m.kind != 'answer' AND NOT (m.from_instance LIKE '_%@_%' AND m.to_instance LIKE '_%@_%')
GROUP BY d.project_id;

-- One DM per deployment for each pair of agents that wrote to each other,
-- opened by whoever wrote first. Its two agents are sorted by agent id (an id
-- may hold a hyphen, which sorts before the @ of an instance id).
INSERT INTO topics (project_id, deployment_id, kind, name, member_a, member_b, opened_by, created_at)
SELECT d.project_id, p.deployment_id, 'dm',
       'dm:' || substr(p.a, 1, instr(p.a, '@') - 1) || '+' || substr(p.b, 1, instr(p.b, '@') - 1),
       p.a, p.b, p.from_instance, MIN(p.created_at)
FROM (SELECT deployment_id,
             CASE WHEN substr(from_instance, 1, instr(from_instance, '@') - 1) <= substr(to_instance, 1, instr(to_instance, '@') - 1)
                  THEN from_instance ELSE to_instance END AS a,
             CASE WHEN substr(from_instance, 1, instr(from_instance, '@') - 1) <= substr(to_instance, 1, instr(to_instance, '@') - 1)
                  THEN to_instance ELSE from_instance END AS b,
             from_instance, created_at
      FROM old_messages
      WHERE kind != 'answer' AND from_instance LIKE '_%@_%' AND to_instance LIKE '_%@_%') p
JOIN deployments d ON d.id = p.deployment_id
GROUP BY p.deployment_id, p.a, p.b;

CREATE TABLE team_messages_new (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    deployment_id TEXT NOT NULL REFERENCES deployments (id),  -- the project's active one when written
    topic_id      INTEGER REFERENCES topics (id),
    ref           TEXT,                                       -- a message from before topics: its msg-N
    from_instance TEXT NOT NULL,                              -- an instance, or foreman / ceo
    kind          TEXT NOT NULL CHECK (kind IN ('post', 'handoff', 'contribute', 'notice', 'answer')),
    request_id    TEXT,                                       -- the Inbox request it is about (an answer's)
    body          TEXT NOT NULL,
    artifact_ref  TEXT,
    back          INTEGER NOT NULL DEFAULT 0 CHECK (back BETWEEN 0 AND 10),
    created_at    TEXT NOT NULL,
    CHECK (topic_id IS NOT NULL OR kind = 'answer')
);
INSERT INTO team_messages_new (id, deployment_id, topic_id, ref, from_instance, kind, request_id, body, artifact_ref, created_at)
SELECT m.id, m.deployment_id,
       CASE
         WHEN m.kind = 'answer' THEN NULL
         WHEN m.from_instance LIKE '_%@_%' AND m.to_instance LIKE '_%@_%' THEN
           (SELECT t.id FROM topics t WHERE t.kind = 'dm' AND t.deployment_id = m.deployment_id
              AND ((t.member_a = m.from_instance AND t.member_b = m.to_instance) OR (t.member_a = m.to_instance AND t.member_b = m.from_instance)))
         ELSE
           (SELECT t.id FROM topics t JOIN deployments d ON d.project_id = t.project_id
              WHERE t.kind = 'foreman' AND d.id = m.deployment_id)
       END,
       m.ref, m.from_instance,
       CASE WHEN m.kind IN ('ask', 'reply') THEN 'post' ELSE m.kind END,
       CASE WHEN m.kind = 'answer' THEN m.in_reply_to END,
       m.body, m.artifact_ref, m.created_at
FROM old_messages m;
DROP TABLE team_messages;
ALTER TABLE team_messages_new RENAME TO team_messages;
CREATE INDEX team_messages_topic ON team_messages (topic_id, id);

CREATE TABLE message_tags (
    message_id   INTEGER NOT NULL REFERENCES team_messages (id),
    instance     TEXT NOT NULL,
    waits        INTEGER NOT NULL,   -- 1: waits for an answer; 0: only delivers
    state        TEXT NOT NULL DEFAULT 'queued' CHECK (state IN ('queued', 'delivered', 'expired', 'failed')),
    reason       TEXT,
    delivered_at TEXT,
    answered_by  INTEGER REFERENCES team_messages (id),
    PRIMARY KEY (message_id, instance)
);
CREATE INDEX message_tags_queued ON message_tags (instance, state);

INSERT INTO message_tags (message_id, instance, waits, state, reason, delivered_at, answered_by)
SELECT o.id, o.to_instance, o.kind = 'ask', o.state, o.reason, o.delivered_at,
       CASE WHEN o.kind = 'ask' THEN
         (SELECT r.id FROM old_messages r WHERE r.deployment_id = o.deployment_id AND r.kind = 'reply' AND r.in_reply_to = o.ref ORDER BY r.id LIMIT 1)
       END
FROM old_messages o;

-- The CEO has read what was there.
UPDATE topics SET ceo_read_id = (SELECT MAX(id) FROM team_messages WHERE topic_id = topics.id);

DROP TABLE old_messages;
