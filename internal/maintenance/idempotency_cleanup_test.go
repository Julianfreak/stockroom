package maintenance

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"
)

type fakePurger struct {
	calls     atomic.Int64
	deleted   int64
	err       error
	batchSize atomic.Int64
	called    chan struct{}
}

func (f *fakePurger) PurgeExpiredIdempotencyRequests(_ context.Context, batchSize int) (int64, error) {
	f.calls.Add(1)
	f.batchSize.Store(int64(batchSize))
	if f.called != nil {
		select {
		case f.called <- struct{}{}:
		default:
		}
	}
	return f.deleted, f.err
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestIdempotencyCleanupWorkerPurgesImmediatelyAndStopsOnCancel(t *testing.T) {
	purger := &fakePurger{deleted: 2, called: make(chan struct{}, 1)}
	worker := NewIdempotencyCleanupWorker(purger, time.Hour, 100, discardLogger())

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		worker.Run(ctx)
	}()

	select {
	case <-purger.called:
	case <-time.After(time.Second):
		t.Fatal("worker did not purge immediately")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("worker did not stop after context cancellation")
	}

	if calls := purger.calls.Load(); calls != 1 {
		t.Errorf("purge calls = %d, want 1", calls)
	}
	if batchSize := purger.batchSize.Load(); batchSize != 100 {
		t.Errorf("batch size = %d, want 100", batchSize)
	}
}

func TestIdempotencyCleanupWorkerContinuesAfterErrors(t *testing.T) {
	purger := &fakePurger{
		err:    errors.New("database unavailable"),
		called: make(chan struct{}, 2),
	}
	worker := NewIdempotencyCleanupWorker(purger, 5*time.Millisecond, 50, discardLogger())

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		worker.Run(ctx)
	}()

	for attempt := 1; attempt <= 2; attempt++ {
		select {
		case <-purger.called:
		case <-time.After(time.Second):
			t.Fatalf("worker did not perform purge attempt %d", attempt)
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("worker did not stop after context cancellation")
	}
}
