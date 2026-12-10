package classroom

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
)

var (
	errUnauthorized = errors.New("missing or invalid credentials")
	errForbidden    = errors.New("permission denied")
	errNotFound     = errors.New("resource not found")
	errConflict     = errors.New("resource already exists or is inactive")
	errInvalid      = errors.New("invalid request")
)

type Store struct{ db *sql.DB }

func Open(ctx context.Context, databaseURL string) (*Store, error) {
	if databaseURL == "" {
		return nil, errors.New("CLASSROOM_DATABASE_URL is required")
	}
	config, err := pgx.ParseConfig(databaseURL)
	if err != nil {
		return nil, errors.New("invalid CLASSROOM_DATABASE_URL")
	}
	if len(config.Fallbacks) != 0 {
		return nil, errors.New("PostgreSQL requires one host with no connection fallback")
	}
	if !strings.HasPrefix(config.Host, "/") {
		if config.TLSConfig == nil || config.TLSConfig.InsecureSkipVerify || config.TLSConfig.ServerName == "" {
			return nil, errors.New("TCP PostgreSQL connections require sslmode=verify-full")
		}
		config.TLSConfig.MinVersion = tls.VersionTLS12
	}
	config.RuntimeParams["search_path"] = "classroom,pg_catalog"
	db := sql.OpenDB(stdlib.GetConnector(*config))
	db.SetMaxOpenConns(16)
	db.SetMaxIdleConns(4)
	db.SetConnMaxIdleTime(5 * time.Minute)
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("connect to PostgreSQL: %w", err)
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

//go:embed migrations/*.sql
var migrations embed.FS

func (s *Store) Migrate(ctx context.Context) error {
	files, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		return err
	}
	return transact(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(-1)`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `CREATE SCHEMA IF NOT EXISTS classroom`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
			name text PRIMARY KEY, checksum text NOT NULL, applied_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP)`); err != nil {
			return err
		}
		for _, name := range files {
			body, err := migrations.ReadFile(name)
			if err != nil {
				return err
			}
			checksum := fmt.Sprintf("%x", sha256.Sum256(body))
			var existing string
			err = tx.QueryRowContext(ctx, `SELECT checksum FROM schema_migrations WHERE name = $1`, name).Scan(&existing)
			if err == nil {
				if existing != checksum {
					return fmt.Errorf("applied migration %s differs from the embedded migration", name)
				}
				continue
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			if _, err := tx.ExecContext(ctx, string(body)); err != nil {
				return fmt.Errorf("apply %s: %w", name, err)
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (name, checksum) VALUES ($1, $2)`, name, checksum); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) Ready(ctx context.Context) error {
	var ok bool
	return s.db.QueryRowContext(ctx, `SELECT TRUE FROM schema_migrations WHERE name = 'migrations/001_initial.sql'`).Scan(&ok)
}

func transact(ctx context.Context, db *sql.DB, operation func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := operation(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func audit(ctx context.Context, tx *sql.Tx, actor int64, action string, target, classroomID int64) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO audit_events (actor_id, action, target_id, classroom_id)
		VALUES ($1, $2, $3, NULLIF($4::bigint, 0))`, actor, action, target, classroomID)
	return err
}

func mapNoRows(err, replacement error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return replacement
	}
	return err
}

func uniqueConflict(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return errConflict
	}
	return err
}
