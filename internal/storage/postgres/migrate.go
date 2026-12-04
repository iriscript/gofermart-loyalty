package postgres

import (
	"embed"
	"errors"
	"fmt"
	"net/url"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// RunMigrations applies all embedded migrations to the database at dsn.
func RunMigrations(dsn string) error {
	migrateDSN, err := toMigrateDSN(dsn)
	if err != nil {
		return err
	}

	src, err := iofs.New(migrationsFS, "migrations")
	if err != nil {
		return fmt.Errorf("open embedded migrations: %w", err)
	}

	m, err := migrate.NewWithSourceInstance("iofs", src, migrateDSN)
	if err != nil {
		return fmt.Errorf("init migrator: %w", err)
	}
	defer m.Close()

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("apply migrations: %w", err)
	}

	return nil
}

func toMigrateDSN(dsn string) (string, error) {
	if dsn == "" {
		return "", fmt.Errorf("database uri is not configured")
	}

	u, err := url.Parse(dsn)
	if err != nil {
		return "", fmt.Errorf("parse database uri: %w", err)
	}

	u.Scheme = "pgx5"
	return u.String(), nil
}
