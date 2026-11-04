// Package migrations embeds the accounts database migrations and applies them
// with golang-migrate.
package migrations

import (
	"context"
	"embed"
	"errors"
	"strings"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5"
)

//go:embed *.sql
var files embed.FS

// baselineVersion is the migration that matches the schema databases had
// before migrations existed (when schema.sql ran as a docker init script).
const baselineVersion = 1

// Up applies all pending migrations to the database at databaseURL.
func Up(ctx context.Context, databaseURL string) error {
	src, err := iofs.New(files, ".")
	if err != nil {
		return err
	}
	m, err := migrate.NewWithSourceInstance("iofs", src, pgx5URL(databaseURL))
	if err != nil {
		return err
	}
	defer m.Close()

	if err := baseline(ctx, m, databaseURL); err != nil {
		return err
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return err
	}
	return nil
}

// baseline marks a database created by the old schema.sql as already being at
// baselineVersion, so the init migration isn't run against existing tables.
func baseline(ctx context.Context, m *migrate.Migrate, databaseURL string) error {
	_, _, err := m.Version()
	if !errors.Is(err, migrate.ErrNilVersion) {
		return err
	}
	exists, err := legacySchemaExists(ctx, databaseURL)
	if err != nil || !exists {
		return err
	}
	return m.Force(baselineVersion)
}

// legacySchemaExists reports whether the tables from the pre-migrations
// schema.sql are already present.
func legacySchemaExists(ctx context.Context, databaseURL string) (bool, error) {
	conn, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		return false, err
	}
	defer conn.Close(ctx)
	var exists bool
	err = conn.QueryRow(ctx, "SELECT to_regclass('public.users') IS NOT NULL").Scan(&exists)
	return exists, err
}

// pgx5URL swaps the postgres scheme for the one golang-migrate's pgx/v5 driver registers.
func pgx5URL(databaseURL string) string {
	for _, prefix := range []string{"postgresql://", "postgres://"} {
		if rest, ok := strings.CutPrefix(databaseURL, prefix); ok {
			return "pgx5://" + rest
		}
	}
	return databaseURL
}
