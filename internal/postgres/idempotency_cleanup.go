package postgres

import (
	"context"
	"errors"
	"fmt"
)

// PurgeExpiredIdempotencyRequests removes expired idempotency records in
// bounded batches. FOR UPDATE SKIP LOCKED avoids blocking or being blocked by
// in-flight claims while the background worker cleans up old keys.
func (s *Store) PurgeExpiredIdempotencyRequests(ctx context.Context, batchSize int) (int64, error) {
	if batchSize <= 0 {
		return 0, errors.New("idempotency purge batch size must be positive")
	}

	var total int64
	for {
		result, err := s.db.ExecContext(ctx, `
			WITH expired AS (
				SELECT idempotency_key
				FROM idempotency_requests
				WHERE expires_at <= CURRENT_TIMESTAMP
				ORDER BY expires_at
				LIMIT $1
				FOR UPDATE SKIP LOCKED
			)
			DELETE FROM idempotency_requests
			WHERE idempotency_key IN (SELECT idempotency_key FROM expired)`, batchSize)
		if err != nil {
			return total, fmt.Errorf("purge expired idempotency requests: %w", err)
		}
		deleted, err := result.RowsAffected()
		if err != nil {
			return total, fmt.Errorf("count purged idempotency requests: %w", err)
		}
		total += deleted
		if deleted < int64(batchSize) {
			return total, nil
		}
	}
}
