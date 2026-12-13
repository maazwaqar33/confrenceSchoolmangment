package classroom

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"database/sql/driver"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
)

var (
	errUnauthorized = errors.New("missing or invalid credentials")
	errForbidden    = errors.New("permission denied")
	errNotFound     = errors.New("resource not found")
	errConflict     = errors.New("resource already exists or is inactive")
	errInvalid      = errors.New("invalid request")
)

type Store struct{ db *sql.DB }

func Open(ctx context.Context, dsn, caFile string) (*Store, error) {
	config, err := mysql.ParseDSN(dsn)
	if err != nil {
		return nil, errors.New("invalid MySQL connection file")
	}
	if config.User == "" || config.DBName == "" || config.MultiStatements || config.InterpolateParams {
		return nil, errors.New("MySQL requires a named user and database with prepared statements")
	}
	switch config.Net {
	case "unix":
		if !strings.HasPrefix(config.Addr, "/") {
			return nil, errors.New("MySQL requires an absolute Unix socket path")
		}
	case "tcp", "tcp4", "tcp6":
		host, _, err := net.SplitHostPort(config.Addr)
		if err != nil || host == "" || config.AllowFallbackToPlaintext ||
			(config.TLSConfig != "" && config.TLSConfig != "true") {
			return nil, errors.New("TCP MySQL requires verified TLS and a named host")
		}
		config.TLS = &tls.Config{MinVersion: tls.VersionTLS12, ServerName: host}
		if caFile != "" {
			cert, err := os.ReadFile(caFile)
			roots := x509.NewCertPool()
			if err != nil || !roots.AppendCertsFromPEM(cert) {
				return nil, errors.New("could not load MySQL CA file")
			}
			config.TLS.RootCAs = roots
		}
	default:
		return nil, errors.New("MySQL requires a Unix socket or verified TCP")
	}
	config.ParseTime, config.Loc = true, time.UTC
	config.Params = map[string]string{"time_zone": "'+00:00'", "innodb_lock_wait_timeout": "5",
		"sql_mode": "'STRICT_ALL_TABLES,NO_ENGINE_SUBSTITUTION'"}
	config.Timeout = 5 * time.Second
	connector, err := mysql.NewConnector(config)
	if err != nil {
		return nil, errors.New("could not configure MySQL connection")
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(16)
	db.SetMaxIdleConns(4)
	db.SetConnMaxIdleTime(5 * time.Minute)
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		var dbError *mysql.MySQLError
		if errors.As(err, &dbError) {
			return nil, fmt.Errorf("connect to MySQL: error %d", dbError.Number)
		}
		return nil, errors.New("connect to MySQL failed")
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
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	const lockName = "SHA2(CONCAT(DATABASE(), '.classroom_migrate'), 256)"
	var locked sql.NullBool
	if err := conn.QueryRowContext(ctx, "SELECT GET_LOCK("+lockName+", 5)").Scan(&locked); err != nil {
		return err
	}
	if !locked.Valid || !locked.Bool {
		return errBusy
	}
	defer func() {
		release, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if _, err := conn.ExecContext(release, "DO RELEASE_LOCK("+lockName+")"); err != nil {
			_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		}
	}()
	if _, err := conn.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		name VARCHAR(191) PRIMARY KEY, checksum CHAR(64) NOT NULL,
		applied_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6)) ENGINE=InnoDB`); err != nil {
		return err
	}
	// MySQL commits DDL separately. Each schema statement must be safe to rerun.
	for _, name := range files {
		body, err := migrations.ReadFile(name)
		if err != nil {
			return err
		}
		checksum := fmt.Sprintf("%x", sha256.Sum256(body))
		var existing string
		err = conn.QueryRowContext(ctx, `SELECT checksum FROM schema_migrations WHERE name = ?`, name).Scan(&existing)
		if err == nil {
			if existing != checksum {
				return fmt.Errorf("applied migration %s differs from the embedded migration", name)
			}
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		for statement := range strings.SplitSeq(string(body), ";") {
			if statement = strings.TrimSpace(statement); statement != "" {
				if _, err := conn.ExecContext(ctx, statement); err != nil {
					return fmt.Errorf("apply %s: %w", name, err)
				}
			}
		}
		if _, err := conn.ExecContext(ctx, `INSERT INTO schema_migrations (name, checksum) VALUES (?, ?)`, name, checksum); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) Ready(ctx context.Context) error {
	var ok bool
	return s.db.QueryRowContext(ctx, `SELECT TRUE FROM schema_migrations WHERE name = 'migrations/003_device_presence.sql'`).Scan(&ok)
}

func transact(ctx context.Context, db *sql.DB, operation func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := operation(tx); err != nil {
		return transactionError(err)
	}
	return transactionError(tx.Commit())
}

func transactionError(err error) error {
	var dbError *mysql.MySQLError
	if errors.As(err, &dbError) && (dbError.Number == 1205 || dbError.Number == 1213) {
		return errBusy
	}
	return err
}

func insertID(ctx context.Context, tx *sql.Tx, statement string, args ...any) (int64, error) {
	result, err := tx.ExecContext(ctx, statement, args...)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

func audit(ctx context.Context, tx *sql.Tx, actor int64, action string, target, classroomID int64) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO audit_events (actor_id, action, target_id, classroom_id)
		VALUES (?, ?, ?, NULLIF(?, 0))`, actor, action, target, classroomID)
	return err
}

func mapNoRows(err, replacement error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return replacement
	}
	return err
}

func uniqueConflict(err error) error {
	var dbError *mysql.MySQLError
	if errors.As(err, &dbError) && dbError.Number == 1062 {
		return errConflict
	}
	return err
}
