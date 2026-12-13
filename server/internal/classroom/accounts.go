package classroom

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type Role string

const (
	Admin   Role = "admin"
	Teacher Role = "teacher"
	Student Role = "student"
	Display Role = "display"
)

func (r Role) valid() bool {
	return r == Admin || r == Teacher || r == Student || r == Display
}

type Account struct {
	ID       int64  `json:"id,string"`
	Username string `json:"username"`
	Role     Role   `json:"role"`
}

type Credential struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

type Login struct {
	Credential
	Account Account `json:"account"`
}

func (s *Store) listAccounts(ctx context.Context, after int64) ([]Account, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, username, role FROM accounts
		WHERE disabled_at IS NULL AND id > ? ORDER BY id LIMIT 50`, after)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	accounts := []Account{}
	for rows.Next() {
		var account Account
		if err := rows.Scan(&account.ID, &account.Username, &account.Role); err != nil {
			return nil, err
		}
		accounts = append(accounts, account)
	}
	return accounts, rows.Err()
}

func (s *Store) Bootstrap(ctx context.Context, username, password string) error {
	username = usernameValue(username)
	if !usernamePattern.MatchString(username) || !validPassword(password) {
		return errInvalid
	}
	hash := hashPassword(password)
	return transact(ctx, s.db, func(tx *sql.Tx) error {
		var schema string
		if err := tx.QueryRowContext(ctx, `SELECT name FROM schema_migrations
			WHERE name = 'migrations/001_initial.sql' FOR UPDATE`).Scan(&schema); err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM accounts WHERE role = 'admin')`).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return errConflict
		}
		id, err := insertID(ctx, tx, `INSERT INTO accounts (username, role, password_hash)
			VALUES (?, 'admin', ?)`, username, hash)
		if err != nil {
			return uniqueConflict(err)
		}
		return audit(ctx, tx, id, "account.bootstrap", id, 0)
	})
}

func (s *Store) createAccount(ctx context.Context, actor int64, username string, role Role, hash string) (Account, error) {
	account := Account{Username: username, Role: role}
	err := transact(ctx, s.db, func(tx *sql.Tx) error {
		var err error
		account.ID, err = insertID(ctx, tx, `INSERT INTO accounts (username, role, password_hash)
			VALUES (?, ?, ?)`, username, role, hash)
		if err != nil {
			return uniqueConflict(err)
		}
		return audit(ctx, tx, actor, "account.create", account.ID, 0)
	})
	return account, err
}

func (s *Store) disableAccount(ctx context.Context, actor, id int64) error {
	return transact(ctx, s.db, func(tx *sql.Tx) error {
		var role Role
		var disabled sql.NullTime
		err := tx.QueryRowContext(ctx, `SELECT role, disabled_at FROM accounts WHERE id = ? FOR UPDATE`, id).Scan(&role, &disabled)
		if err != nil {
			return mapNoRows(err, errNotFound)
		}
		if role == Admin {
			return errForbidden
		}
		if disabled.Valid {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE accounts SET disabled_at = CURRENT_TIMESTAMP(6) WHERE id = ?`, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM auth_sessions WHERE account_id = ?`, id); err != nil {
			return err
		}
		return audit(ctx, tx, actor, "account.disable", id, 0)
	})
}

func (s *Store) login(ctx context.Context, username, password, dummyHash string) (Login, error) {
	var login Login
	var stored string
	err := s.db.QueryRowContext(ctx, `SELECT id, username, role, password_hash
		FROM accounts WHERE username = ? AND disabled_at IS NULL`, username).
		Scan(&login.Account.ID, &login.Account.Username, &login.Account.Role, &stored)
	if errors.Is(err, sql.ErrNoRows) {
		verifyPassword(password, dummyHash)
		return login, errUnauthorized
	}
	if err != nil {
		return login, err
	}
	if !verifyPassword(password, stored) {
		return login, errUnauthorized
	}
	token, digest := newCredential(userPrefix)
	err = transact(ctx, s.db, func(tx *sql.Tx) error {
		var active int64
		if err := tx.QueryRowContext(ctx, `SELECT id FROM accounts WHERE id = ? AND disabled_at IS NULL FOR UPDATE`,
			login.Account.ID).Scan(&active); err != nil {
			return mapNoRows(err, errUnauthorized)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM auth_sessions WHERE account_id = ? AND expires_at <= CURRENT_TIMESTAMP(6)`, active); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE s FROM auth_sessions s JOIN (
			SELECT token_hash FROM auth_sessions WHERE account_id = ?
			ORDER BY created_at DESC, token_hash LIMIT 18446744073709551615 OFFSET 7
		) older ON older.token_hash = s.token_hash`, active); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO auth_sessions (token_hash, account_id, expires_at)
			VALUES (?, ?, CURRENT_TIMESTAMP(6) + INTERVAL 8 HOUR)`, digest, active); err != nil {
			return err
		}
		return tx.QueryRowContext(ctx, `SELECT expires_at FROM auth_sessions WHERE token_hash = ?`, digest).Scan(&login.ExpiresAt)
	})
	if err == nil {
		login.Token = token
	}
	return login, err
}

func (s *Store) authenticate(ctx context.Context, digest []byte) (Account, error) {
	var account Account
	err := s.db.QueryRowContext(ctx, `SELECT a.id, a.username, a.role FROM accounts a
		JOIN auth_sessions s ON s.account_id = a.id
		WHERE s.token_hash = ? AND s.expires_at > CURRENT_TIMESTAMP(6) AND a.disabled_at IS NULL`, digest).
		Scan(&account.ID, &account.Username, &account.Role)
	return account, mapNoRows(err, errUnauthorized)
}

func (s *Store) logout(ctx context.Context, digest []byte) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM auth_sessions WHERE token_hash = ?`, digest)
	return err
}
