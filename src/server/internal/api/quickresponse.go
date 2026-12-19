package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

type quickResponseRequest struct {
	Question        string   `json:"question"`
	Options         []string `json:"options"`
	CorrectIndex    int      `json:"correctIndex"`
	DurationSeconds int      `json:"durationSeconds"`
}

type quickAnswerRequest struct {
	OptionIndex int `json:"optionIndex"`
}

type quickResponseRow struct {
	ID              int64
	ClassID         int64
	Question        string
	Options         []string
	CorrectIndex    int
	DurationSeconds int
	Status          string
	StartedAt       string
	EndsAt          string
	EndedAt         string
}

type quickAnswerInfo struct {
	StudentID   int64  `json:"studentId"`
	StudentName string `json:"studentName"`
	OptionIndex int    `json:"optionIndex"`
	Correct     int    `json:"correct"`
	AnsweredAt  string `json:"answeredAt"`
}

type quickResponseBasePayload struct {
	ID              int64    `json:"id"`
	Question        string   `json:"question"`
	Options         []string `json:"options"`
	DurationSeconds int      `json:"durationSeconds"`
	Status          string   `json:"status"`
	StartedAt       string   `json:"startedAt"`
	EndsAt          string   `json:"endsAt"`
	EndedAt         string   `json:"endedAt,omitempty"`
}

type quickResponseTeacherPayload struct {
	quickResponseBasePayload
	CorrectIndex int               `json:"correctIndex"`
	Counts       []int             `json:"counts"`
	Answers      []quickAnswerInfo `json:"answers"`
}

type quickResponseStudentPayload struct {
	quickResponseBasePayload
	Selected     *int   `json:"selected,omitempty"`
	AnsweredAt   string `json:"answeredAt,omitempty"`
	CorrectIndex *int   `json:"correctIndex,omitempty"`
	Result       string `json:"result,omitempty"`
}

type quickResponseTeacherResponse struct {
	Response quickResponseTeacherPayload `json:"response"`
}

type quickResponseStudentResponse struct {
	Response quickResponseStudentPayload `json:"response"`
}

type quickResponseEmptyResponse struct {
	Response *quickResponseStudentPayload `json:"response"`
}

type quickResponseHistoryResponse struct {
	Items []quickResponseTeacherPayload `json:"items"`
}

type quickResponseClassEvent struct {
	ID      int64 `json:"id"`
	ClassID int64 `json:"classId"`
}

type quickResponseAnsweredEvent struct {
	ID        int64 `json:"id"`
	StudentID int64 `json:"studentId"`
}

type quickResponseAnswerResponse struct {
	OK         bool   `json:"ok"`
	Selected   int    `json:"selected"`
	AnsweredAt string `json:"answeredAt"`
}

func loadQuickResponse(ctx context.Context, db *sql.DB, id int64) (quickResponseRow, error) {
	var (
		row     quickResponseRow
		options []byte
		endedAt sql.NullString
	)
	err := db.QueryRowContext(ctx,
		`SELECT id, class_id, question, options_json, correct_index, duration_seconds,
		        status, started_at, ends_at, ended_at
		   FROM quick_response WHERE id = ?`, id,
	).Scan(&row.ID, &row.ClassID, &row.Question, &options, &row.CorrectIndex,
		&row.DurationSeconds, &row.Status, &row.StartedAt, &row.EndsAt, &endedAt)
	if err != nil {
		return row, err
	}
	_ = json.Unmarshal(options, &row.Options)
	row.EndedAt = endedAt.String
	return row, nil
}

func (s *Server) latestQuickResponse(ctx context.Context, classID int64) (quickResponseRow, error) {
	var id int64
	err := s.db.QueryRowContext(ctx,
		`SELECT id FROM quick_response WHERE class_id = ? ORDER BY id DESC LIMIT 1`, classID).Scan(&id)
	if err != nil {
		return quickResponseRow{}, err
	}
	return loadQuickResponse(ctx, s.db, id)
}

func (s *Server) finishQuickResponse(ctx context.Context, id int64) {
	var (
		classID int64
		correct int
		status  string
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT class_id, correct_index, status FROM quick_response WHERE id = ?`, id,
	).Scan(&classID, &correct, &status)
	if err != nil || status != "live" {
		return
	}
	stamp := now()
	if _, err := s.db.ExecContext(ctx,
		`UPDATE quick_answer SET correct = CASE WHEN option_index = ? THEN 1 ELSE 0 END
		  WHERE response_id = ?`, correct, id,
	); err != nil {
		slog.Error("judge quick answers", "error", err)
	}
	result, err := s.db.ExecContext(ctx,
		`UPDATE quick_response SET status = 'ended', ended_at = ? WHERE id = ? AND status = 'live'`, stamp, id)
	if err != nil {
		slog.Error("finish quick response", "error", err)
		return
	}
	if rows, _ := result.RowsAffected(); rows > 0 {
		s.publish(ctx, "quick-response.ended", quickResponseClassEvent{ID: id, ClassID: classID})
	}
}

func (s *Server) settleQuickResponse(ctx context.Context, row quickResponseRow) quickResponseRow {
	if row.Status != "live" {
		return row
	}
	ends, err := time.Parse(time.RFC3339, row.EndsAt)
	if err != nil || time.Now().Before(ends) {
		return row
	}
	s.finishQuickResponse(ctx, row.ID)
	updated, err := loadQuickResponse(ctx, s.db, row.ID)
	if err != nil {
		return row
	}
	return updated
}

func (s *Server) quickCounts(ctx context.Context, responseID int64) ([]quickAnswerInfo, []int, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT qa.student_id, st.name, qa.option_index, COALESCE(qa.correct, -1), qa.answered_at
		   FROM quick_answer qa JOIN student st ON st.id = qa.student_id
		  WHERE qa.response_id = ? ORDER BY qa.answered_at, qa.student_id`, responseID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	answers := make([]quickAnswerInfo, 0, 60)
	counts := make([]int, 0, 6)
	for rows.Next() {
		var item quickAnswerInfo
		if err := rows.Scan(&item.StudentID, &item.StudentName, &item.OptionIndex,
			&item.Correct, &item.AnsweredAt); err != nil {
			return nil, nil, err
		}
		for len(counts) <= item.OptionIndex {
			counts = append(counts, 0)
		}
		counts[item.OptionIndex]++
		answers = append(answers, item)
	}
	return answers, counts, rows.Err()
}

func quickResponseBase(row quickResponseRow) quickResponseBasePayload {
	return quickResponseBasePayload{
		ID:              row.ID,
		Question:        row.Question,
		Options:         row.Options,
		DurationSeconds: row.DurationSeconds,
		Status:          row.Status,
		StartedAt:       row.StartedAt,
		EndsAt:          row.EndsAt,
		EndedAt:         row.EndedAt,
	}
}

func (s *Server) writeQuickResponse(w http.ResponseWriter, r *http.Request, sess session, row quickResponseRow) {
	if sess.Role == "teacher" {
		answers, counts, err := s.quickCounts(r.Context(), row.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not load answers.")
			return
		}
		payload := quickResponseTeacherPayload{
			quickResponseBasePayload: quickResponseBase(row),
			CorrectIndex:             row.CorrectIndex,
			Counts:                   counts,
			Answers:                  answers,
		}
		writeJSON(w, http.StatusOK, quickResponseTeacherResponse{Response: payload})
		return
	}
	payload := quickResponseStudentPayload{quickResponseBasePayload: quickResponseBase(row)}
	var (
		option  int
		correct sql.NullInt64
		stamp   string
	)
	err := s.db.QueryRowContext(r.Context(),
		`SELECT option_index, correct, answered_at FROM quick_answer
		  WHERE response_id = ? AND student_id = ?`, row.ID, sess.StudentID,
	).Scan(&option, &correct, &stamp)
	if err == nil {
		selected := option
		payload.Selected = &selected
		payload.AnsweredAt = stamp
	} else if !errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the answer.")
		return
	}
	if row.Status == "ended" {
		correctIndex := row.CorrectIndex
		payload.CorrectIndex = &correctIndex
		result := "missed"
		if err == nil {
			if correct.Int64 == 1 {
				result = "correct"
			} else {
				result = "wrong"
			}
		}
		payload.Result = result
	}
	writeJSON(w, http.StatusOK, quickResponseStudentResponse{Response: payload})
}

func (s *Server) handleQuickResponse(w http.ResponseWriter, r *http.Request, sess session) {
	if r.Method == http.MethodPost {
		if !requireTeacher(w, sess) {
			return
		}
		var req quickResponseRequest
		if !decodeJSON(w, r, &req) {
			return
		}
		question := strings.TrimSpace(req.Question)
		if question == "" || len([]rune(question)) > 500 {
			writeError(w, http.StatusBadRequest, "invalid_question", "Question is required.")
			return
		}
		options := make([]string, 0, len(req.Options))
		for _, option := range req.Options {
			clean := strings.TrimSpace(option)
			if clean == "" || len([]rune(clean)) > 200 {
				writeError(w, http.StatusBadRequest, "invalid_option", "Every option needs text.")
				return
			}
			options = append(options, clean)
		}
		if len(options) < 2 || len(options) > 6 {
			writeError(w, http.StatusBadRequest, "invalid_options", "Use two to six options.")
			return
		}
		if req.CorrectIndex < 0 || req.CorrectIndex >= len(options) {
			writeError(w, http.StatusBadRequest, "invalid_correct", "Choose the correct option.")
			return
		}
		if req.DurationSeconds == 0 {
			req.DurationSeconds = 20
		}
		if req.DurationSeconds < 5 || req.DurationSeconds > 300 {
			writeError(w, http.StatusBadRequest, "invalid_duration", "Duration must be 5 to 300 seconds.")
			return
		}
		state, err := s.readClassroom(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not start the quick response.")
			return
		}
		var previous int64
		if err := s.db.QueryRowContext(r.Context(),
			`SELECT id FROM quick_response WHERE class_id = ? AND status = 'live' ORDER BY id DESC LIMIT 1`,
			state.Class.ID).Scan(&previous); err == nil {
			s.finishQuickResponse(r.Context(), previous)
		}
		raw, _ := json.Marshal(options)
		start := time.Now().UTC()
		ends := start.Add(time.Duration(req.DurationSeconds) * time.Second)
		result, err := s.db.ExecContext(r.Context(),
			`INSERT INTO quick_response(class_id, question, options_json, correct_index,
			   duration_seconds, status, started_at, ends_at, created_by)
			 VALUES (?, ?, ?, ?, ?, 'live', ?, ?, ?)`,
			state.Class.ID, question, raw, req.CorrectIndex, req.DurationSeconds,
			start.Format(time.RFC3339), ends.Format(time.RFC3339), sess.TeacherID,
		)
		if err != nil {
			slog.Error("start quick response", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not start the quick response.")
			return
		}
		id, _ := result.LastInsertId()
		s.publish(r.Context(), "quick-response.started", quickResponseClassEvent{ID: id, ClassID: state.Class.ID})
		row, err := loadQuickResponse(r.Context(), s.db, id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not start the quick response.")
			return
		}
		s.writeQuickResponse(w, r, sess, row)
		return
	}

	classID := sess.ClassID
	if sess.Role != "teacher" {
		classID = s.sessionClassID(r.Context(), sess)
	} else {
		state, err := s.readClassroom(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not read the classroom.")
			return
		}
		classID = state.Class.ID
	}
	row, err := s.latestQuickResponse(r.Context(), classID)
	if errors.Is(err, sql.ErrNoRows) {
		writeJSON(w, http.StatusOK, quickResponseEmptyResponse{})
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the quick response.")
		return
	}
	row = s.settleQuickResponse(r.Context(), row)
	s.writeQuickResponse(w, r, sess, row)
}

func (s *Server) handleQuickResponseHistory(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	state, err := s.readClassroom(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the quick response history.")
		return
	}
	classID := state.Class.ID
	if latest, err := s.latestQuickResponse(r.Context(), classID); err == nil {
		s.settleQuickResponse(r.Context(), latest)
	}
	rows, err := s.db.QueryContext(r.Context(),
		`SELECT id FROM quick_response
		  WHERE class_id = ? AND status = 'ended'
		  ORDER BY started_at DESC, id DESC LIMIT 30`, classID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the quick response history.")
		return
	}
	ids := make([]int64, 0, 30)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the quick response history.")
			return
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the quick response history.")
		return
	}
	rows.Close()
	items := make([]quickResponseTeacherPayload, 0, len(ids))
	for _, id := range ids {
		row, err := loadQuickResponse(r.Context(), s.db, id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the quick response history.")
			return
		}
		answers, counts, err := s.quickCounts(r.Context(), row.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the quick response history.")
			return
		}
		items = append(items, quickResponseTeacherPayload{
			quickResponseBasePayload: quickResponseBase(row),
			CorrectIndex:             row.CorrectIndex,
			Counts:                   counts,
			Answers:                  answers,
		})
	}
	writeJSON(w, http.StatusOK, quickResponseHistoryResponse{Items: items})
}

func (s *Server) handleQuickAnswer(w http.ResponseWriter, r *http.Request, sess session) {
	if sess.Role != "student" {
		writeError(w, http.StatusForbidden, "forbidden", "Student account required.")
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_response", "Quick response id is invalid.")
		return
	}
	var req quickAnswerRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	row, err := loadQuickResponse(r.Context(), s.db, id)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "response_not_found", "Quick response not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not answer.")
		return
	}
	classID := s.sessionClassID(r.Context(), sess)
	if row.ClassID != classID {
		writeError(w, http.StatusNotFound, "response_not_found", "Quick response not found.")
		return
	}
	row = s.settleQuickResponse(r.Context(), row)
	if row.Status != "live" {
		writeError(w, http.StatusConflict, "response_closed", "The quick response has ended.")
		return
	}
	if req.OptionIndex < 0 || req.OptionIndex >= len(row.Options) {
		writeError(w, http.StatusBadRequest, "invalid_option", "Choose one of the options.")
		return
	}
	var existing int
	err = s.db.QueryRowContext(r.Context(),
		`SELECT option_index FROM quick_answer WHERE response_id = ? AND student_id = ?`,
		id, sess.StudentID).Scan(&existing)
	if err == nil {
		writeError(w, http.StatusConflict, "already_answered", "Your answer is already locked.")
		return
	}
	if !errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not answer.")
		return
	}
	stamp := now()
	if _, err := s.db.ExecContext(r.Context(),
		`INSERT INTO quick_answer(response_id, student_id, option_index, answered_at)
		 VALUES (?, ?, ?, ?)`, id, sess.StudentID, req.OptionIndex, stamp,
	); err != nil {
		writeError(w, http.StatusConflict, "already_answered", "Your answer is already locked.")
		return
	}
	s.publish(r.Context(), "quick-response.answered", quickResponseAnsweredEvent{ID: id, StudentID: sess.StudentID})
	writeJSON(w, http.StatusOK, quickResponseAnswerResponse{OK: true, Selected: req.OptionIndex, AnsweredAt: stamp})
}

func (s *Server) handleQuickEnd(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_response", "Quick response id is invalid.")
		return
	}
	row, err := loadQuickResponse(r.Context(), s.db, id)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "response_not_found", "Quick response not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not end the quick response.")
		return
	}
	state, err := s.readClassroom(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not read the classroom.")
		return
	}
	if row.ClassID != state.Class.ID {
		writeError(w, http.StatusNotFound, "response_not_found", "Quick response not found.")
		return
	}
	s.finishQuickResponse(r.Context(), id)
	row, err = loadQuickResponse(r.Context(), s.db, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not end the quick response.")
		return
	}
	s.writeQuickResponse(w, r, sess, row)
}
