package postgres

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/lib/pq"
)

const expectedMigrationVersion = 4

func TestOpenMigratesEmptyDatabase(t *testing.T) {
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

	assertMigrationVersion(t, ctx, store.db, expectedMigrationVersion)
	for _, table := range []string{
		"inventory_items",
		"idempotency_requests",
		"inventory_item_images",
		"schema_migrations",
	} {
		var exists bool
		if err := store.db.QueryRowContext(ctx,
			`SELECT to_regclass($1) IS NOT NULL`, table).Scan(&exists); err != nil {
			t.Fatalf("check table %q: %v", table, err)
		}
		if !exists {
			t.Errorf("table %q does not exist after migrations", table)
		}
	}

	reopened, err := Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("second Open() error = %v", err)
	}
	t.Cleanup(func() {
		if err := reopened.Close(); err != nil {
			t.Errorf("close reopened store: %v", err)
		}
	})
	assertMigrationVersion(t, ctx, reopened.db, expectedMigrationVersion)
}

func TestOpenSerializesConcurrentMigrations(t *testing.T) {
	databaseURL := newTemporaryDatabase(t)
	const workers = 6

	type result struct {
		store *Store
		err   error
	}
	start := make(chan struct{})
	results := make(chan result, workers)
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			store, err := Open(ctx, databaseURL)
			results <- result{store: store, err: err}
		}()
	}
	close(start)
	wg.Wait()
	close(results)

	var stores []*Store
	for res := range results {
		if res.err != nil {
			t.Errorf("concurrent Open() error = %v", res.err)
			continue
		}
		store := res.store
		stores = append(stores, store)
		t.Cleanup(func() {
			if err := store.Close(); err != nil {
				t.Errorf("close concurrent store: %v", err)
			}
		})
	}
	if len(stores) != workers {
		t.Fatalf("successful concurrent Open() calls = %d, want %d", len(stores), workers)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	assertMigrationVersion(t, ctx, stores[0].db, expectedMigrationVersion)
}

func assertMigrationVersion(t *testing.T, ctx context.Context, db *sql.DB, want uint) {
	t.Helper()
	var version uint
	var dirty bool
	if err := db.QueryRowContext(ctx,
		`SELECT version, dirty FROM schema_migrations`).Scan(&version, &dirty); err != nil {
		t.Fatalf("read schema_migrations: %v", err)
	}
	if version != want {
		t.Errorf("migration version = %d, want %d", version, want)
	}
	if dirty {
		t.Error("schema_migrations is dirty after migrations")
	}
}

func newTemporaryDatabase(t *testing.T) string {
	t.Helper()
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set TEST_DATABASE_URL to run PostgreSQL integration tests")
	}

	parsedURL, err := url.Parse(databaseURL)
	if err != nil {
		t.Fatalf("parse TEST_DATABASE_URL: %v", err)
	}
	randomID := make([]byte, 6)
	if _, err := rand.Read(randomID); err != nil {
		t.Fatalf("generate temporary database name: %v", err)
	}
	databaseName := "stockroom_migrate_" + hex.EncodeToString(randomID)

	adminURL := *parsedURL
	adminURL.Path = "/postgres"
	adminDB, err := sql.Open("postgres", adminURL.String())
	if err != nil {
		t.Fatalf("open admin database connection: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		cleanupDB, err := sql.Open("postgres", adminURL.String())
		if err != nil {
			t.Errorf("open admin database connection for cleanup: %v", err)
			return
		}
		defer func() { _ = cleanupDB.Close() }()
		if _, err := cleanupDB.ExecContext(cleanupCtx,
			"DROP DATABASE IF EXISTS "+pq.QuoteIdentifier(databaseName)+" WITH (FORCE)"); err != nil {
			t.Errorf("drop temporary database %q: %v", databaseName, err)
		}
	})

	createCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := adminDB.PingContext(createCtx); err != nil {
		_ = adminDB.Close()
		t.Fatalf("connect admin database: %v", err)
	}
	if _, err := adminDB.ExecContext(createCtx,
		"CREATE DATABASE "+pq.QuoteIdentifier(databaseName)); err != nil {
		_ = adminDB.Close()
		t.Fatalf("create temporary database %q: %v", databaseName, err)
	}
	if err := adminDB.Close(); err != nil {
		t.Fatalf("close admin database connection: %v", err)
	}

	targetURL := *parsedURL
	targetURL.Path = "/" + databaseName
	return targetURL.String()
}
