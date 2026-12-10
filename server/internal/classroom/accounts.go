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
		WHERE disabled_at IS NULL AND id > $1 ORDER BY id LIMIT 50`, after)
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
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(-2)`); err != nil {
			return err
		}
		var id int64
		err := tx.QueryRowContext(ctx, `INSERT INTO accounts (username, role, password_hash)
			SELECT $1, 'admin', $2 WHERE NOT EXISTS (SELECT 1 FROM accounts WHERE role = 'admin')
			RETURNING id`, username, hash).Scan(&id)
		if err != nil {
			return uniqueConflict(mapNoRows(err, errConflict))
		}
		return audit(ctx, tx, id, "account.bootstrap", id, 0)
	})
}

func (s *Store) createAccount(ctx context.Context, actor int64, username string, role Role, hash string) (Account, error) {
	account := Account{Username: username, Role: role}
	err := transact(ctx, s.db, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `INSERT INTO accounts (username, role, password_hash)
			VALUES ($1, $2, $3) RETURNING id`, username, role, hash).Scan(&account.ID)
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
		err := tx.QueryRowContext(ctx, `SELECT role, disabled_at FROM accounts WHERE id = $1 FOR UPDATE`, id).Scan(&role, &disabled)
		if err != nil {
			return mapNoRows(err, errNotFound)
		}
		if role == Admin {
			return errForbidden
		}
		if disabled.Valid {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE accounts SET disabled_at = CURRENT_TIMESTAMP WHERE id = $1`, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM auth_sessions WHERE account_id = $1`, id); err != nil {
			return err
		}
		return audit(ctx, tx, actor, "account.disable", id, 0)
	})
}

func (s *Store) login(ctx context.Context, username, password, dummyHash string) (Login, error) {
	var login Login
	var stored string
	err := s.db.QueryRowContext(ctx, `SELECT id, username, role, password_hash
		FROM accounts WHERE username = $1 AND disabled_at IS NULL`, username).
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
		if err := tx.QueryRowContext(ctx, `SELECT id FROM accounts WHERE id = $1 AND disabled_at IS NULL FOR UPDATE`,
			login.Account.ID).Scan(&active); err != nil {
			return mapNoRows(err, errUnauthorized)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM auth_sessions WHERE account_id = $1 AND (
			expires_at <= CURRENT_TIMESTAMP OR token_hash IN (
			SELECT token_hash FROM auth_sessions WHERE account_id = $1 ORDER BY created_at DESC, token_hash OFFSET 7
		))`, active); err != nil {
			return err
		}
		return tx.QueryRowContext(ctx, `INSERT INTO auth_sessions (token_hash, account_id, expires_at)
			VALUES ($1, $2, CURRENT_TIMESTAMP + INTERVAL '8 hours') RETURNING expires_at`, digest, active).
			Scan(&login.ExpiresAt)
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
		WHERE s.token_hash = $1 AND s.expires_at > CURRENT_TIMESTAMP AND a.disabled_at IS NULL`, digest).
		Scan(&account.ID, &account.Username, &account.Role)
	return account, mapNoRows(err, errUnauthorized)
}

func (s *Store) logout(ctx context.Context, digest []byte) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM auth_sessions WHERE token_hash = $1`, digest)
	return err
}
