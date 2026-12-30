package postgres

import (
	"context"
	"crypto/sha256"
	"errors"
	"testing"
	"time"

	"github.com/Julianfreak/stockroom/internal/inventory"
)

func TestCommittedPendingIdempotencyRecordsReturnInProgress(t *testing.T) {
	databaseURL := newTemporaryDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	store, err := Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})

	requestHash := sha256.Sum256([]byte("pending request"))
	const createKey = "pending-create"
	const decrementKey = "pending-decrement"
	for _, key := range []string{createKey, decrementKey} {
		if _, err := store.db.ExecContext(ctx, `
			INSERT INTO idempotency_requests
				(idempotency_key, request_hash, outcome, item, expires_at)
			VALUES ($1, $2, 'pending', NULL, CURRENT_TIMESTAMP + INTERVAL '1 hour')`,
			key, requestHash[:]); err != nil {
			t.Fatalf("insert pending record %q: %v", key, err)
		}
	}

	_, err = store.CreateIdempotently(ctx, createKey, requestHash, inventory.Item{
		SKU: "pending-sku", Name: "Pending item", Quantity: 1,
	})
	if !errors.Is(err, inventory.ErrIdempotencyInProgress) {
		t.Errorf("pending create error = %v, want %v", err, inventory.ErrIdempotencyInProgress)
	}

	_, err = store.DecrementIdempotently(ctx, decrementKey, requestHash, "pending-sku", 1)
	if !errors.Is(err, inventory.ErrIdempotencyInProgress) {
		t.Errorf("pending decrement error = %v, want %v", err, inventory.ErrIdempotencyInProgress)
	}

	changedHash := sha256.Sum256([]byte("different request"))
	_, err = store.CreateIdempotently(ctx, createKey, changedHash, inventory.Item{
		SKU: "pending-sku", Name: "Pending item", Quantity: 1,
	})
	if !errors.Is(err, inventory.ErrIdempotencyKeyReuse) {
		t.Errorf("pending create with changed payload error = %v, want %v", err, inventory.ErrIdempotencyKeyReuse)
	}
}

func TestPurgeExpiredIdempotencyRequestsRemovesOnlyExpiredKeysInBatches(t *testing.T) {
	databaseURL := newTemporaryDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	store, err := Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})

	requestHash := sha256.Sum256([]byte("cleanup request"))
	insert := func(key string, expired bool) {
		t.Helper()
		expiresAt := "CURRENT_TIMESTAMP + INTERVAL '1 hour'"
		if expired {
			expiresAt = "CURRENT_TIMESTAMP - INTERVAL '1 hour'"
		}
		if _, err := store.db.ExecContext(ctx, `
			INSERT INTO idempotency_requests
				(idempotency_key, request_hash, outcome, item, expires_at)
			VALUES ($1, $2, 'pending', NULL, `+expiresAt+`)`,
			key, requestHash[:]); err != nil {
			t.Fatalf("insert idempotency record %q: %v", key, err)
		}
	}
	insert("active-key", false)
	insert("expired-1", true)
	insert("expired-2", true)
	insert("expired-3", true)

	if _, err := store.PurgeExpiredIdempotencyRequests(ctx, 0); err == nil {
		t.Error("purge with zero batch size error = nil, want validation error")
	}

	deleted, err := store.PurgeExpiredIdempotencyRequests(ctx, 2)
	if err != nil {
		t.Fatalf("purge expired idempotency requests: %v", err)
	}
	if deleted != 3 {
		t.Errorf("deleted rows = %d, want 3", deleted)
	}

	var remaining int
	if err := store.db.QueryRowContext(ctx,
		`SELECT count(*) FROM idempotency_requests`).Scan(&remaining); err != nil {
		t.Fatalf("count remaining idempotency records: %v", err)
	}
	if remaining != 1 {
		t.Errorf("remaining idempotency records = %d, want 1", remaining)
	}
	var activeExists bool
	if err := store.db.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM idempotency_requests WHERE idempotency_key = 'active-key'
		)`).Scan(&activeExists); err != nil {
		t.Fatalf("check active idempotency record: %v", err)
	}
	if !activeExists {
		t.Error("active idempotency record was deleted")
	}

	deleted, err = store.PurgeExpiredIdempotencyRequests(ctx, 10)
	if err != nil {
		t.Fatalf("second purge: %v", err)
	}
	if deleted != 0 {
		t.Errorf("second purge deleted rows = %d, want 0", deleted)
	}
}
