package maintenance

import (
	"context"
	"log/slog"
	"time"
)

const (
	DefaultIdempotencyCleanupInterval  = time.Hour
	DefaultIdempotencyCleanupBatchSize = 500
	purgeTimeout                       = 30 * time.Second
)

// ExpiredIdempotencyPurger removes expired idempotency records.
type ExpiredIdempotencyPurger interface {
	PurgeExpiredIdempotencyRequests(ctx context.Context, batchSize int) (int64, error)
}

// IdempotencyCleanupWorker periodically removes expired idempotency records.
type IdempotencyCleanupWorker struct {
	purger    ExpiredIdempotencyPurger
	interval  time.Duration
	batchSize int
	logger    *slog.Logger
}

func NewIdempotencyCleanupWorker(
	purger ExpiredIdempotencyPurger,
	interval time.Duration,
	batchSize int,
	logger *slog.Logger,
) *IdempotencyCleanupWorker {
	if logger == nil {
		logger = slog.Default()
	}
	return &IdempotencyCleanupWorker{
		purger:    purger,
		interval:  interval,
		batchSize: batchSize,
		logger:    logger,
	}
}

// Run purges expired records immediately and then on every interval until the
// context is canceled.
func (w *IdempotencyCleanupWorker) Run(ctx context.Context) {
	w.purge(ctx)

	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.purge(ctx)
		}
	}
}

func (w *IdempotencyCleanupWorker) purge(ctx context.Context) {
	purgeCtx, cancel := context.WithTimeout(ctx, purgeTimeout)
	defer cancel()
	deleted, err := w.purger.PurgeExpiredIdempotencyRequests(purgeCtx, w.batchSize)
	if err != nil {
		if ctx.Err() == nil {
			w.logger.Error("purge expired idempotency requests", "error", err)
		}
		return
	}
	if deleted > 0 {
		w.logger.Info("purged expired idempotency requests", "count", deleted)
	}
}
