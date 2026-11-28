-- One open review request per review (wiki/product/models/request.md): the
-- duplicates a race could make are settled, the oldest kept, and the store
-- refuses another from now on.
UPDATE requests SET status = 'resolved', answer = 'duplicate',
    resolved_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
    WHERE kind = 'review' AND status = 'open' AND review_id IS NOT NULL AND seq NOT IN (
        SELECT MIN(seq) FROM requests WHERE kind = 'review' AND status = 'open' AND review_id IS NOT NULL GROUP BY review_id);
CREATE UNIQUE INDEX requests_open_review ON requests (review_id) WHERE kind = 'review' AND status = 'open';
