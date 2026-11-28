-- An instance's sandbox is derived from Foreman's folder, the project and the
-- agent (home.Project.Sandbox): a stored copy went stale when the folder moved.
ALTER TABLE instances DROP COLUMN sandbox_path;
