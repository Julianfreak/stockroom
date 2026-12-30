DELETE FROM idempotency_requests
WHERE outcome IN ('decremented', 'insufficient_stock', 'not_found');

ALTER TABLE idempotency_requests
    DROP CONSTRAINT IF EXISTS idempotency_requests_outcome_extended_check;
ALTER TABLE idempotency_requests
    DROP CONSTRAINT IF EXISTS idempotency_requests_item_extended_check;

ALTER TABLE idempotency_requests
    ADD CONSTRAINT idempotency_requests_outcome_check
    CHECK (outcome IN ('pending', 'created', 'conflict'));
ALTER TABLE idempotency_requests
    ADD CONSTRAINT idempotency_requests_check
    CHECK (
        (outcome = 'created' AND item IS NOT NULL)
        OR (outcome IN ('pending', 'conflict') AND item IS NULL)
    );
