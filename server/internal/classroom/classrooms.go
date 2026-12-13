package classroom

import (
	"context"
	"database/sql"
	"errors"
)

type Classroom struct {
	ID   int64  `json:"id,string"`
	Name string `json:"name"`
}

func (s *Store) createClassroom(ctx context.Context, actor int64, name string) (Classroom, error) {
	class := Classroom{Name: name}
	err := transact(ctx, s.db, func(tx *sql.Tx) error {
		var err error
		class.ID, err = insertID(ctx, tx, `INSERT INTO classrooms (name) VALUES (?)`, name)
		if err != nil {
			return err
		}
		return audit(ctx, tx, actor, "classroom.create", class.ID, class.ID)
	})
	return class, err
}

func (s *Store) listClassrooms(ctx context.Context, actor, after int64) ([]Classroom, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT c.id, c.name FROM classrooms c
		JOIN accounts a ON a.id = ? AND a.disabled_at IS NULL
		WHERE c.id > ? AND (a.role = 'admin' OR EXISTS (
			SELECT 1 FROM classroom_members m WHERE m.classroom_id = c.id AND m.account_id = a.id))
		ORDER BY c.id LIMIT 50`, actor, after)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	classes := []Classroom{}
	for rows.Next() {
		var class Classroom
		if err := rows.Scan(&class.ID, &class.Name); err != nil {
			return nil, err
		}
		classes = append(classes, class)
	}
	return classes, rows.Err()
}

// Serialize roster, enrollment and session mutations for a classroom.
func lockClass(ctx context.Context, tx *sql.Tx, classroomID int64) error {
	var id int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM classrooms WHERE id = ? FOR UPDATE`, classroomID).Scan(&id)
	return mapNoRows(err, errNotFound)
}

func checkClass(ctx context.Context, tx *sql.Tx, actor, classroomID int64, role Role) error {
	var id int64
	err := tx.QueryRowContext(ctx, `SELECT c.id FROM classrooms c JOIN accounts a ON a.id = ?
		WHERE c.id = ? AND a.disabled_at IS NULL AND (a.role = 'admin' OR (
			(? = '' OR a.role = ?) AND EXISTS (
				SELECT 1 FROM classroom_members m WHERE m.classroom_id = c.id AND m.account_id = a.id)))`,
		actor, classroomID, role, role).Scan(&id)
	return mapNoRows(err, errNotFound)
}

func (s *Store) addMember(ctx context.Context, actor, classroomID, accountID int64) error {
	return transact(ctx, s.db, func(tx *sql.Tx) error {
		if err := lockClass(ctx, tx, classroomID); err != nil {
			return err
		}
		if err := checkClass(ctx, tx, actor, classroomID, Admin); err != nil {
			return err
		}
		var member int64
		if err := tx.QueryRowContext(ctx, `SELECT id FROM accounts WHERE id = ? AND role <> 'admin' AND disabled_at IS NULL`,
			accountID).Scan(&member); err != nil {
			return mapNoRows(err, errNotFound)
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO classroom_members (classroom_id, account_id)
			VALUES (?, ?)`, classroomID, member)
		if errors.Is(uniqueConflict(err), errConflict) {
			return nil
		}
		if err != nil {
			return err
		}
		return audit(ctx, tx, actor, "classroom.member.add", member, classroomID)
	})
}

func (s *Store) removeMember(ctx context.Context, actor, classroomID, accountID int64) error {
	return transact(ctx, s.db, func(tx *sql.Tx) error {
		if err := lockClass(ctx, tx, classroomID); err != nil {
			return err
		}
		if err := checkClass(ctx, tx, actor, classroomID, Admin); err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, `DELETE FROM classroom_members WHERE classroom_id = ? AND account_id = ?`, classroomID, accountID)
		if err != nil {
			return err
		}
		if affected, err := result.RowsAffected(); err != nil || affected == 0 {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE devices SET revoked_at = CURRENT_TIMESTAMP(6)
			WHERE classroom_id = ? AND student_id = ? AND revoked_at IS NULL`, classroomID, accountID); err != nil {
			return err
		}
		return audit(ctx, tx, actor, "classroom.member.remove", accountID, classroomID)
	})
}
