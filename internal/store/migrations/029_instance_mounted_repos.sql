-- The code repos mounted in an instance's current run, as a JSON list:
-- open refuses one that isn't, since it was added to the project after the
-- run started (wiki/product/architecture/sandboxes-and-git.md#mounts).
-- NULL for a Direct run (no mounts) and a run from before it was kept:
-- either opens every repo.
ALTER TABLE instances ADD COLUMN mounted_repos TEXT;
