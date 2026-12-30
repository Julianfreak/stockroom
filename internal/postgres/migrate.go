package postgres

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"

	"github.com/golang-migrate/migrate/v4"
	migratepostgres "github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/source/iofs"
)

//go:embed migrations/*.sql
var migrations embed.FS

// runMigrations applies all pending versioned migrations using
// golang-migrate. Its PostgreSQL driver serializes concurrent migrators with
// a session-level advisory lock and records progress in schema_migrations.
func runMigrations(ctx context.Context, databaseURL string) error {
	db, err := sql.Open("postgres", databaseURL)
	if err != nil {
		return fmt.Errorf("open migration connection: %w", err)
	}

	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return fmt.Errorf("connect migration database: %w", err)
	}

	sourceDriver, err := iofs.New(migrations, "migrations")
	if err != nil {
		_ = db.Close()
		return fmt.Errorf("load embedded migrations: %w", err)
	}
	databaseDriver, err := migratepostgres.WithInstance(db, &migratepostgres.Config{})
	if err != nil {
		_ = db.Close()
		return fmt.Errorf("initialize migration database driver: %w", err)
	}
	migrator, err := migrate.NewWithInstance("iofs", sourceDriver, "postgres", databaseDriver)
	if err != nil {
		_ = db.Close()
		return fmt.Errorf("initialize migrator: %w", err)
	}

	upErr := migrator.Up()
	if errors.Is(upErr, migrate.ErrNoChange) {
		upErr = nil
	}
	sourceErr, databaseErr := migrator.Close()
	if upErr != nil {
		return fmt.Errorf("apply database migrations: %w", upErr)
	}
	if err := errors.Join(sourceErr, databaseErr); err != nil {
		return fmt.Errorf("close migrator: %w", err)
	}
	return nil
}
