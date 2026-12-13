package classroom

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

var (
	errQuizClosed    = errors.New("the quiz deadline has passed")
	errQuizSubmitted = errors.New("a different submission was already accepted")
)

type quizQuestion struct {
	Prompt  string   `json:"prompt"`
	Options []string `json:"options"`
}

type markedQuestion struct {
	quizQuestion
	Correct *int `json:"correct"`
}

type quizInput struct {
	Title           string           `json:"title"`
	DurationSeconds int              `json:"duration_seconds"`
	Questions       []markedQuestion `json:"questions"`
}

func (q *quizInput) normalize() bool {
	q.Title = strings.TrimSpace(q.Title)
	if q.Title == "" || utf8.RuneCountInString(q.Title) > 120 || q.DurationSeconds < 15 || q.DurationSeconds > 3600 ||
		len(q.Questions) < 1 || len(q.Questions) > 10 {
		return false
	}
	for i := range q.Questions {
		question := &q.Questions[i]
		question.Prompt = strings.TrimSpace(question.Prompt)
		if question.Prompt == "" || utf8.RuneCountInString(question.Prompt) > 240 || len(question.Options) < 2 || len(question.Options) > 4 ||
			question.Correct == nil || *question.Correct < 0 || *question.Correct >= len(question.Options) {
			return false
		}
		for j, option := range question.Options {
			option = strings.TrimSpace(option)
			if option == "" || utf8.RuneCountInString(option) > 120 || slices.Contains(question.Options[:j], option) {
				return false
			}
			question.Options[j] = option
		}
	}
	return true
}

type quizReceipt struct {
	SubmittedAt time.Time `json:"submitted_at"`
	Score       *int      `json:"score,omitempty"`
}

type quizView struct {
	ID        int64          `json:"id,string"`
	Title     string         `json:"title"`
	Questions []quizQuestion `json:"questions"`
	ClosesAt  time.Time      `json:"closes_at"`
	Receipt   *quizReceipt   `json:"receipt,omitempty"`
}

type quizSnapshot struct {
	ServerTime time.Time `json:"server_time"`
	Quiz       *quizView `json:"quiz"`
}

func readQuiz(ctx context.Context, db rowQueryer, session int64, actor Account) (quizSnapshot, error) {
	var snapshot quizSnapshot
	var quiz quizView
	var marked []markedQuestion
	var payload []byte
	var id sql.NullInt64
	var title sql.NullString
	var closesAt, submittedAt sql.NullTime
	var score sql.NullInt64
	err := db.QueryRowContext(ctx, `SELECT UTC_TIMESTAMP(6), q.id, q.title, q.questions, q.closes_at, s.submitted_at, s.score
		FROM (SELECT 1) AS clock LEFT JOIN quizzes q ON q.id = (SELECT id FROM quizzes WHERE session_id = ? ORDER BY id DESC LIMIT 1)
		LEFT JOIN quiz_submissions s ON s.quiz_id = q.id AND s.student_id = ?`, session, actor.ID).
		Scan(&snapshot.ServerTime, &id, &title, &payload, &closesAt, &submittedAt, &score)
	if err != nil || !id.Valid {
		return snapshot, err
	}
	if err := json.Unmarshal(payload, &marked); err != nil {
		return snapshot, err
	}
	quiz.ID, quiz.Title, quiz.ClosesAt = id.Int64, title.String, closesAt.Time
	quiz.Questions = make([]quizQuestion, len(marked))
	for i, question := range marked {
		quiz.Questions[i] = question.quizQuestion
	}
	if submittedAt.Valid {
		quiz.Receipt = &quizReceipt{SubmittedAt: submittedAt.Time}
		if !snapshot.ServerTime.Before(quiz.ClosesAt) {
			grade := int(score.Int64)
			quiz.Receipt.Score = &grade
		}
	}
	snapshot.Quiz = &quiz
	return snapshot, nil
}

func (a *api) currentQuiz(w http.ResponseWriter, r *http.Request, actor Account) error {
	if actor.Role != Teacher && actor.Role != Student {
		return errForbidden
	}
	classroom, session, err := classIDs(r, "sessionID")
	if err != nil {
		return err
	}
	ctx := r.Context()
	if err := checkMediaSession(ctx, a.store.db, classroom, session, actor); err != nil {
		return err
	}
	snapshot, err := readQuiz(ctx, a.store.db, session, actor)
	return reply(w, http.StatusOK, snapshot, err)
}

func (a *api) publishQuiz(w http.ResponseWriter, r *http.Request, actor Account) error {
	classroom, session, err := classIDs(r, "sessionID")
	if err != nil {
		return err
	}
	body, err := decode[quizInput](w, r)
	if err != nil {
		return err
	}
	if !body.normalize() {
		return errInvalid
	}
	payload, err := json.Marshal(body.Questions)
	if err != nil {
		return err
	}
	ctx := r.Context()
	var snapshot quizSnapshot
	err = transact(ctx, a.store.db, func(tx *sql.Tx) error {
		if err := lockClass(ctx, tx, classroom); err != nil {
			return err
		}
		if err := checkMediaSession(ctx, tx, classroom, session, actor); err != nil {
			return err
		}
		var count int
		var available bool
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(MAX(closes_at) <= UTC_TIMESTAMP(6), TRUE)
			FROM quizzes WHERE session_id = ?`, session).Scan(&count, &available); err != nil {
			return err
		}
		if !available || count >= 100 {
			return errConflict
		}
		id, err := insertID(ctx, tx, `INSERT INTO quizzes (session_id, title, questions, closes_at)
			VALUES (?, ?, ?, TIMESTAMPADD(SECOND, ?, UTC_TIMESTAMP(6)))`, session, body.Title, payload, body.DurationSeconds)
		if err != nil {
			return err
		}
		if snapshot, err = readQuiz(ctx, tx, session, actor); err != nil {
			return err
		}
		return audit(ctx, tx, actor.ID, "quiz.publish", id, classroom)
	})
	if err == nil {
		a.quizzes.notify(session)
	}
	return reply(w, http.StatusCreated, snapshot, err)
}

func (a *api) submitQuiz(w http.ResponseWriter, r *http.Request, actor Account) error {
	classroom, session, err := classIDs(r, "sessionID")
	if err != nil {
		return err
	}
	id, err := routeID(r, "quizID")
	if err != nil {
		return err
	}
	body, err := decode[struct {
		Answers []*int `json:"answers"`
	}](w, r)
	if err != nil {
		return err
	}
	answers := make([]int, len(body.Answers))
	for i, answer := range body.Answers {
		if answer == nil {
			return errInvalid
		}
		answers[i] = *answer
	}
	ctx := r.Context()
	status := http.StatusOK
	var receipt quizReceipt
	err = transact(ctx, a.store.db, func(tx *sql.Tx) error {
		if err := lockClass(ctx, tx, classroom); err != nil {
			return err
		}
		if err := checkMediaSession(ctx, tx, classroom, session, actor); err != nil {
			return err
		}
		var questions []byte
		var deadline, now time.Time
		if err := tx.QueryRowContext(ctx, `SELECT questions, closes_at, UTC_TIMESTAMP(6) FROM quizzes WHERE id = ? AND session_id = ?`,
			id, session).Scan(&questions, &deadline, &now); err != nil {
			return mapNoRows(err, errNotFound)
		}
		var prior []byte
		var score int
		err := tx.QueryRowContext(ctx, `SELECT answers, score, submitted_at FROM quiz_submissions WHERE quiz_id = ? AND student_id = ?`,
			id, actor.ID).Scan(&prior, &score, &receipt.SubmittedAt)
		if err == nil {
			var stored []int
			if err := json.Unmarshal(prior, &stored); err != nil {
				return err
			}
			if !slices.Equal(answers, stored) {
				return errQuizSubmitted
			}
			if !now.Before(deadline) {
				receipt.Score = &score
			}
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if !now.Before(deadline) {
			return errQuizClosed
		}
		var marked []markedQuestion
		if err := json.Unmarshal(questions, &marked); err != nil {
			return err
		}
		if len(marked) != len(answers) {
			return errInvalid
		}
		for i, answer := range answers {
			if answer < 0 || answer >= len(marked[i].Options) {
				return errInvalid
			}
			if answer == *marked[i].Correct {
				score++
			}
		}
		payload, err := json.Marshal(answers)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO quiz_submissions (quiz_id, student_id, answers, score, submitted_at) VALUES (?, ?, ?, ?, ?)`,
			id, actor.ID, payload, score, now)
		receipt.SubmittedAt, status = now, http.StatusCreated
		return err
	})
	return reply(w, status, receipt, err)
}

func (a *api) checkQuizHistory(ctx context.Context, classroom, session int64, actor Account) error {
	var id int64
	err := a.store.db.QueryRowContext(ctx, `SELECT s.id FROM classroom_sessions s
		JOIN classroom_members m ON m.classroom_id = s.classroom_id JOIN accounts a ON a.id = m.account_id
		WHERE s.id = ? AND s.classroom_id = ? AND a.id = ? AND a.role = 'teacher' AND a.disabled_at IS NULL`,
		session, classroom, actor.ID).Scan(&id)
	return mapNoRows(err, errNotFound)
}

func (a *api) quizHistory(w http.ResponseWriter, r *http.Request, actor Account) error {
	classroom, session, err := classIDs(r, "sessionID")
	if err != nil {
		return err
	}
	ctx := r.Context()
	if err := a.checkQuizHistory(ctx, classroom, session, actor); err != nil {
		return err
	}
	rows, err := a.store.db.QueryContext(ctx, `SELECT id, title, closes_at FROM quizzes WHERE session_id = ? ORDER BY id DESC LIMIT 100`, session)
	if err != nil {
		return err
	}
	defer rows.Close()
	type summary struct {
		ID       int64     `json:"id,string"`
		Title    string    `json:"title"`
		ClosesAt time.Time `json:"closes_at"`
	}
	quizzes := make([]summary, 0)
	for rows.Next() {
		var quiz summary
		if err := rows.Scan(&quiz.ID, &quiz.Title, &quiz.ClosesAt); err != nil {
			return err
		}
		quizzes = append(quizzes, quiz)
	}
	return reply(w, http.StatusOK, quizzes, rows.Err())
}

func (a *api) quizResults(w http.ResponseWriter, r *http.Request, actor Account) error {
	classroom, session, err := classIDs(r, "sessionID")
	if err != nil {
		return err
	}
	id, err := routeID(r, "quizID")
	if err != nil {
		return err
	}
	after, err := afterID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	if err := a.checkQuizHistory(ctx, classroom, session, actor); err != nil {
		return err
	}
	var count int
	if err := a.store.db.QueryRowContext(ctx, `SELECT JSON_LENGTH(questions) FROM quizzes WHERE id = ? AND session_id = ?`,
		id, session).Scan(&count); err != nil {
		return mapNoRows(err, errNotFound)
	}
	type result struct {
		StudentID int64  `json:"student_id,string"`
		Username  string `json:"username"`
		Score     int    `json:"score"`
	}
	rows, err := a.store.db.QueryContext(ctx, `SELECT s.student_id, a.username, s.score FROM quiz_submissions s
		JOIN accounts a ON a.id = s.student_id WHERE s.quiz_id = ? AND s.student_id > ? ORDER BY s.student_id LIMIT 50`, id, after)
	if err != nil {
		return err
	}
	defer rows.Close()
	entries := make([]result, 0, 50)
	for rows.Next() {
		var entry result
		if err := rows.Scan(&entry.StudentID, &entry.Username, &entry.Score); err != nil {
			return err
		}
		entries = append(entries, entry)
	}
	return reply(w, http.StatusOK, map[string]any{"question_count": count, "submissions": entries}, rows.Err())
}

func (a *api) quizEvents(w http.ResponseWriter, r *http.Request, actor Account) error {
	classroom, session, err := classIDs(r, "sessionID")
	if err != nil {
		return err
	}
	if err := checkMediaSession(r.Context(), a.store.db, classroom, session, actor); err != nil {
		return err
	}
	updates, ok := a.quizzes.follow(session)
	if !ok {
		return errBusy
	}
	defer a.quizzes.unfollow(session, updates)
	socket, err := websocket.Accept(w, r, nil)
	if err != nil {
		return nil
	}
	defer socket.CloseNow()
	socket.SetReadLimit(512)
	lifetime, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 15*time.Minute)
	defer cancel()
	ctx := socket.CloseRead(lifetime)
	digest, _ := bearer(r, userPrefix)
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	lastID, lastClosed := int64(-1), false
	for {
		op, stop := context.WithTimeout(ctx, 5*time.Second)
		_, tokenErr := a.store.authenticate(op, digest)
		accessErr := checkMediaSession(op, a.store.db, classroom, session, actor)
		if tokenErr != nil || accessErr != nil {
			stop()
			if errors.Is(tokenErr, errUnauthorized) || errors.Is(accessErr, errNotFound) {
				_ = socket.Close(websocket.StatusPolicyViolation, "classroom access ended")
			}
			return nil
		}
		snapshot, err := readQuiz(op, a.store.db, session, actor)
		id, closed := int64(0), false
		if snapshot.Quiz != nil {
			id, closed = snapshot.Quiz.ID, !snapshot.ServerTime.Before(snapshot.Quiz.ClosesAt)
		}
		if err == nil && (id != lastID || closed != lastClosed) {
			err = wsjson.Write(op, socket, snapshot)
			lastID, lastClosed = id, closed
		}
		stop()
		if err != nil {
			return nil
		}
		select {
		case <-updates:
		case <-tick.C:
			ping, stop := context.WithTimeout(ctx, 5*time.Second)
			err := socket.Ping(ping)
			stop()
			if err != nil {
				return nil
			}
		case <-ctx.Done():
			return nil
		}
	}
}
