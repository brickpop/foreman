-- An agent's profile is its project's override for it, kept here with the
-- project's own profile (wiki/product/models/project-config.md#the-project-record):
-- the columns that an early, unreleased version of per-agent profiles added in 036 are dropped first, each where it exists (store.go,
-- dropsOf), and Foreman's questions about a profile are deleted here.
DELETE FROM requests WHERE kind = 'question' AND source = 'foreman';
-- The profile an agent of a team runs on when that team is deployed on the
-- project; no row: the project's profile.
CREATE TABLE agent_profiles (
    project_id TEXT NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    team_id    TEXT NOT NULL COLLATE NOCASE,
    agent      TEXT NOT NULL COLLATE NOCASE,
    profile    TEXT NOT NULL,
    PRIMARY KEY (project_id, team_id, agent)
);
