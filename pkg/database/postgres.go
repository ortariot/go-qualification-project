package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"time"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	_ "github.com/jackc/pgx/v5/stdlib"
)

const (
	pingAttempts = 10
	pingTimeout  = 2 * time.Second
	pingInterval = 1 * time.Second
	maxOpenConns = 25
	connLifetime = 5 * time.Minute
)

func NewPostgresDB(dsn string) (*sql.DB, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	db.SetMaxOpenConns(maxOpenConns)
	db.SetConnMaxLifetime(connLifetime)

	var lastErr error
	for attempt := 1; attempt <= pingAttempts; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), pingTimeout)
		lastErr = db.PingContext(ctx)
		cancel()
		if lastErr == nil {
			return db, nil
		}
		log.Printf("postgres is not ready (attempt %d/%d): %v", attempt, pingAttempts, lastErr)
		time.Sleep(pingInterval)
	}
	db.Close()
	return nil, fmt.Errorf("postgres is not available: %w", lastErr)
}

func Migrate(db *sql.DB, dir string) error {
	if err := dropLegacySchemaMigrations(db); err != nil {
		return err
	}

	driver, err := postgres.WithInstance(db, &postgres.Config{})
	if err != nil {
		return fmt.Errorf("create migrate driver: %w", err)
	}

	absDir, err := filepath.Abs(dir)
	if err != nil {
		return fmt.Errorf("resolve migrations dir: %w", err)
	}

	m, err := migrate.NewWithDatabaseInstance("file://"+absDir, "postgres", driver)
	if err != nil {
		return fmt.Errorf("init migrate: %w", err)
	}

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("apply migrations: %w", err)
	}
	return nil
}

func dropLegacySchemaMigrations(db *sql.DB) error {
	var legacy bool
	err := db.QueryRow(`
		SELECT EXISTS (
			SELECT 1 FROM information_schema.tables
			WHERE table_schema = current_schema() AND table_name = 'schema_migrations'
		)
		AND NOT EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_schema = current_schema() AND table_name = 'schema_migrations'
			  AND column_name = 'dirty'
		)`).Scan(&legacy)
	if err != nil {
		return fmt.Errorf("inspect schema_migrations: %w", err)
	}
	if legacy {
		if _, err := db.Exec(`DROP TABLE schema_migrations`); err != nil {
			return fmt.Errorf("drop legacy schema_migrations: %w", err)
		}
		log.Println("dropped legacy schema_migrations table")
	}
	return nil
}
