// Package store is the Postgres persistence layer: the player stash, match
// history, and the embedded schema migrations.
package store

import (
	"context"
	"embed"
	"fmt"
	"sort"

	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// Store owns a Postgres connection pool.
type Store struct {
	pool *pgxpool.Pool
}

// Open connects to Postgres and applies any pending migrations.
func Open(ctx context.Context, url string) (*Store, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	s := &Store{pool: pool}
	if err := s.migrate(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return s, nil
}

// Close releases the connection pool.
func (s *Store) Close() { s.pool.Close() }

// migrate applies every embedded migration not yet recorded as applied.
func (s *Store) migrate(ctx context.Context) error {
	_, err := s.pool.Exec(ctx,
		`CREATE TABLE IF NOT EXISTS schema_migrations (version TEXT PRIMARY KEY)`)
	if err != nil {
		return err
	}
	entries, err := migrationFS.ReadDir("migrations")
	if err != nil {
		return err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	for _, name := range names {
		var exists bool
		err := s.pool.QueryRow(ctx,
			`SELECT exists(SELECT 1 FROM schema_migrations WHERE version=$1)`,
			name).Scan(&exists)
		if err != nil {
			return err
		}
		if exists {
			continue
		}
		sqlBytes, err := migrationFS.ReadFile("migrations/" + name)
		if err != nil {
			return err
		}
		// Apply the migration and record its version in one transaction, so a
		// crash mid-migration cannot leave the schema half-applied. Postgres
		// has transactional DDL, so this is safe for CREATE TABLE etc.
		tx, err := s.pool.Begin(ctx)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, string(sqlBytes)); err != nil {
			tx.Rollback(ctx)
			return fmt.Errorf("migration %s: %w", name, err)
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO schema_migrations (version) VALUES ($1)`, name); err != nil {
			tx.Rollback(ctx)
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
	}
	return nil
}

// truncateForTest empties the mutable tables so integration tests are
// repeatable. The item_catalog (seed data) is left intact.
func (s *Store) truncateForTest(ctx context.Context) error {
	_, err := s.pool.Exec(ctx,
		`TRUNCATE player_stash, match_result, match_history, telemetry RESTART IDENTITY CASCADE`)
	return err
}

// TruncateForTest empties the mutable tables so integration tests are
// repeatable. Exported for use from other packages' tests.
func (s *Store) TruncateForTest(ctx context.Context) error {
	return s.truncateForTest(ctx)
}
