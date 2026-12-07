-- A contribution's text names its title only: "<title>, in <path>." showed a
-- host path the CEO can't open. Its path stays its link (artifact_ref), which
-- agents read. Only a text still in the old shape changes.
UPDATE team_messages
SET body = 'Contribution: ' || substr(body, 1, length(body) - length(', in ' || artifact_ref || '.'))
WHERE kind = 'contribute' AND artifact_ref IS NOT NULL
  AND length(body) > length(', in ' || artifact_ref || '.')
  AND substr(body, length(body) - length(', in ' || artifact_ref || '.') + 1) = ', in ' || artifact_ref || '.';
