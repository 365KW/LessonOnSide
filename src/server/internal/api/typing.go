package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strings"
	"time"
)

type typingArticleInfo struct {
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	Language  string `json:"language"`
	UpdatedAt string `json:"updatedAt"`
}

type typingArticleRequest struct {
	Title    string `json:"title"`
	Body     string `json:"body"`
	Language string `json:"language"`
}

type typingSessionInfo struct {
	ID              int64  `json:"id"`
	ClassID         int64  `json:"classId"`
	ArticleID       int64  `json:"articleId,omitempty"`
	Title           string `json:"title"`
	Mode            string `json:"mode"`
	DurationMinutes int    `json:"durationMinutes"`
	Allowed         bool   `json:"allowed"`
	StartedAt       string `json:"startedAt"`
	EndedAt         string `json:"endedAt,omitempty"`
	CreatedAt       string `json:"createdAt"`
}

type typingStartRequest struct {
	ArticleID       int64  `json:"articleId"`
	Mode            string `json:"mode"`
	DurationMinutes int    `json:"durationMinutes"`
}

type typingResultRequest struct {
	SessionID int64  `json:"sessionId"`
	Text      string `json:"text"`
}

type typingResultInfo struct {
	StudentID   int64   `json:"studentId"`
	StudentName string  `json:"studentName"`
	WPM         float64 `json:"wpm"`
	Correct     int     `json:"correct"`
	Errors      int     `json:"errors"`
	ElapsedMS   int     `json:"elapsedMs"`
	SubmittedAt string  `json:"submittedAt"`
}

func typingExpired(startedAt string, minutes int) bool {
	if startedAt == "" || minutes <= 0 {
		return false
	}
	start, err := time.Parse(time.RFC3339, startedAt)
	return err == nil && time.Now().UTC().After(start.Add(time.Duration(minutes)*time.Minute))
}

func (s *Server) endLiveTyping(ctx context.Context, classID int64) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id FROM typing_session WHERE class_id = ? AND ended_at IS NULL`, classID)
	if err != nil {
		return
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	stamp := now()
	for _, id := range ids {
		result, err := s.db.ExecContext(ctx,
			`UPDATE typing_session SET ended_at = ? WHERE id = ? AND ended_at IS NULL`, stamp, id)
		if err != nil {
			continue
		}
		if rows, _ := result.RowsAffected(); rows > 0 {
			s.publish(ctx, "typing.ended", map[string]any{"sessionId": id})
		}
	}
}

func (s *Server) settleTypingSession(ctx context.Context, id int64, startedAt string, minutes int, endedAt *string) {
	if *endedAt != "" || !typingExpired(startedAt, minutes) {
		return
	}
	stamp := now()
	result, err := s.db.ExecContext(ctx,
		`UPDATE typing_session SET ended_at = ? WHERE id = ? AND ended_at IS NULL`, stamp, id)
	if err != nil {
		slog.Warn("settle typing session", "error", err)
		return
	}
	*endedAt = stamp
	if rows, _ := result.RowsAffected(); rows > 0 {
		s.publish(ctx, "typing.ended", map[string]any{"sessionId": id})
	}
}

func (s *Server) handleTypingArticles(w http.ResponseWriter, r *http.Request, sess session) {
	if r.Method == http.MethodPost {
		if !requireTeacher(w, sess) {
			return
		}
		var req typingArticleRequest
		if !decodeJSON(w, r, &req) {
			return
		}
		title := strings.TrimSpace(req.Title)
		body := strings.TrimSpace(req.Body)
		language := strings.ToLower(strings.TrimSpace(req.Language))
		if title == "" || body == "" {
			writeError(w, http.StatusBadRequest, "invalid_article", "Title and article text are required.")
			return
		}
		if language != "zh" {
			language = "en"
		}
		stamp := now()
		result, err := s.db.ExecContext(r.Context(),
			`INSERT INTO typing_article(title, body, language, created_by, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?)`,
			title, body, language, sess.TeacherID, stamp, stamp,
		)
		if err != nil {
			slog.Error("create typing article", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not save the article.")
			return
		}
		id, _ := result.LastInsertId()
		writeJSON(w, http.StatusOK, typingArticleInfo{ID: id, Title: title, Body: body, Language: language, UpdatedAt: stamp})
		return
	}

	rows, err := s.db.QueryContext(r.Context(),
		`SELECT id, title, body, language, updated_at FROM typing_article ORDER BY id`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load articles.")
		return
	}
	defer rows.Close()
	list := make([]typingArticleInfo, 0, 16)
	for rows.Next() {
		var item typingArticleInfo
		if err := rows.Scan(&item.ID, &item.Title, &item.Body, &item.Language, &item.UpdatedAt); err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not load articles.")
			return
		}
		list = append(list, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load articles.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"articles": list})
}

func (s *Server) handleTypingArticle(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_article", "Article id is invalid.")
		return
	}
	switch r.Method {
	case http.MethodGet:
		var item typingArticleInfo
		err := s.db.QueryRowContext(r.Context(),
			`SELECT id, title, body, language, updated_at FROM typing_article WHERE id = ?`, id,
		).Scan(&item.ID, &item.Title, &item.Body, &item.Language, &item.UpdatedAt)
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "article_not_found", "Article not found.")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the article.")
			return
		}
		writeJSON(w, http.StatusOK, item)
	case http.MethodPut:
		var req typingArticleRequest
		if !decodeJSON(w, r, &req) {
			return
		}
		title := strings.TrimSpace(req.Title)
		body := strings.TrimSpace(req.Body)
		language := strings.ToLower(strings.TrimSpace(req.Language))
		if title == "" || body == "" {
			writeError(w, http.StatusBadRequest, "invalid_article", "Title and article text are required.")
			return
		}
		if language != "zh" {
			language = "en"
		}
		result, err := s.db.ExecContext(r.Context(),
			`UPDATE typing_article SET title = ?, body = ?, language = ?, updated_at = ? WHERE id = ?`,
			title, body, language, now(), id,
		)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not save the article.")
			return
		}
		if rows, _ := result.RowsAffected(); rows == 0 {
			writeError(w, http.StatusNotFound, "article_not_found", "Article not found.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id})
	case http.MethodDelete:
		result, err := s.db.ExecContext(r.Context(), `DELETE FROM typing_article WHERE id = ?`, id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not delete the article.")
			return
		}
		if rows, _ := result.RowsAffected(); rows == 0 {
			writeError(w, http.StatusNotFound, "article_not_found", "Article not found.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
	}
}

func (s *Server) handleTypingSessions(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	if r.Method == http.MethodPost {
		if !s.requireLessonActive(w, r) {
			return
		}
		var req typingStartRequest
		if !decodeJSON(w, r, &req) {
			return
		}
		mode := strings.ToLower(strings.TrimSpace(req.Mode))
		if mode != "free" && mode != "finger" {
			mode = "fixed"
		}
		if req.DurationMinutes <= 0 {
			req.DurationMinutes = 10
		}
		if req.DurationMinutes > 60 {
			writeError(w, http.StatusBadRequest, "invalid_duration", "Duration must be 1 to 60 minutes.")
			return
		}
		var article typingArticleInfo
		err := s.db.QueryRowContext(r.Context(),
			`SELECT id, title, body, language FROM typing_article WHERE id = ?`, req.ArticleID,
		).Scan(&article.ID, &article.Title, &article.Body, &article.Language)
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "article_not_found", "Article not found.")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not start typing.")
			return
		}
		state, err := s.readClassroom(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not start typing.")
			return
		}
		s.endLiveTyping(r.Context(), state.Class.ID)
		snapshot, _ := json.Marshal(article)
		stamp := now()
		result, err := s.db.ExecContext(r.Context(),
			`INSERT INTO typing_session(class_id, article_id, title, snapshot_json, mode, duration_minutes, allowed, started_at, created_by, created_at)
			 VALUES (?, ?, ?, ?, ?, ?, 1, ?, ?, ?)`,
			state.Class.ID, article.ID, article.Title, snapshot, mode, req.DurationMinutes, stamp, sess.TeacherID, stamp,
		)
		if err != nil {
			slog.Error("start typing session", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not start typing.")
			return
		}
		id, _ := result.LastInsertId()
		s.publish(r.Context(), "typing.started", map[string]any{"sessionId": id, "classId": state.Class.ID, "title": article.Title})
		writeJSON(w, http.StatusOK, typingSessionInfo{
			ID: id, ClassID: state.Class.ID, ArticleID: article.ID, Title: article.Title,
			Mode: mode, DurationMinutes: req.DurationMinutes, Allowed: true, StartedAt: stamp, CreatedAt: stamp,
		})
		return
	}

	state, err := s.readClassroom(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load typing history.")
		return
	}
	rows, err := s.db.QueryContext(r.Context(),
		`SELECT id, class_id, COALESCE(article_id, 0), title, mode, duration_minutes, allowed,
		        COALESCE(started_at, ''), COALESCE(ended_at, ''), created_at
		   FROM typing_session WHERE class_id = ? ORDER BY id DESC LIMIT 50`, state.Class.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load typing history.")
		return
	}
	defer rows.Close()
	list := make([]typingSessionInfo, 0, 16)
	for rows.Next() {
		var item typingSessionInfo
		var allowed int
		if err := rows.Scan(&item.ID, &item.ClassID, &item.ArticleID, &item.Title, &item.Mode,
			&item.DurationMinutes, &allowed, &item.StartedAt, &item.EndedAt, &item.CreatedAt); err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not load typing history.")
			return
		}
		item.Allowed = allowed == 1
		list = append(list, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load typing history.")
		return
	}
	rows.Close()
	for index := range list {
		s.settleTypingSession(r.Context(), list[index].ID, list[index].StartedAt,
			list[index].DurationMinutes, &list[index].EndedAt)
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessions": list})
}

func (s *Server) handleTypingSessionAction(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_session", "Session id is invalid.")
		return
	}
	if strings.HasSuffix(r.URL.Path, "/allow") {
		var req struct {
			Allowed bool `json:"allowed"`
		}
		if !decodeJSON(w, r, &req) {
			return
		}
		result, err := s.db.ExecContext(r.Context(),
			`UPDATE typing_session SET allowed = ? WHERE id = ?`, boolInt(req.Allowed), id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not change typing.")
			return
		}
		if rows, _ := result.RowsAffected(); rows == 0 {
			writeError(w, http.StatusNotFound, "session_not_found", "Typing session not found.")
			return
		}
		s.publish(r.Context(), "typing.updated", map[string]any{"sessionId": id, "allowed": req.Allowed})
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "allowed": req.Allowed})
		return
	}
	if strings.HasSuffix(r.URL.Path, "/stop") {
		stamp := now()
		result, err := s.db.ExecContext(r.Context(),
			`UPDATE typing_session SET ended_at = ? WHERE id = ? AND ended_at IS NULL`, stamp, id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not stop typing.")
			return
		}
		if rows, _ := result.RowsAffected(); rows == 0 {
			writeError(w, http.StatusNotFound, "session_not_found", "Typing session not found or already stopped.")
			return
		}
		s.publish(r.Context(), "typing.ended", map[string]any{"sessionId": id})
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "endedAt": stamp})
		return
	}
	writeError(w, http.StatusNotFound, "not_found", "Not found.")
}

func (s *Server) handleTypingResults(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_session", "Session id is invalid.")
		return
	}
	var (
		startedAt string
		endedAt   string
		minutes   int
	)
	if err := s.db.QueryRowContext(r.Context(),
		`SELECT COALESCE(started_at, ''), duration_minutes, COALESCE(ended_at, '')
		   FROM typing_session WHERE id = ?`, id,
	).Scan(&startedAt, &minutes, &endedAt); err == nil {
		s.settleTypingSession(r.Context(), id, startedAt, minutes, &endedAt)
	}
	rows, err := s.db.QueryContext(r.Context(),
		`SELECT tr.student_id, st.name, tr.wpm, tr.correct, tr.errors, tr.elapsed_ms, tr.submitted_at
		   FROM typing_result tr JOIN student st ON st.id = tr.student_id
		  WHERE tr.session_id = ? ORDER BY tr.wpm DESC`,
		id,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load results.")
		return
	}
	defer rows.Close()
	list := make([]typingResultInfo, 0, 60)
	for rows.Next() {
		var item typingResultInfo
		if err := rows.Scan(&item.StudentID, &item.StudentName, &item.WPM, &item.Correct,
			&item.Errors, &item.ElapsedMS, &item.SubmittedAt); err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not load results.")
			return
		}
		list = append(list, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load results.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": list})
}

func (s *Server) handleTypingCurrent(w http.ResponseWriter, r *http.Request, sess session) {
	if sess.Role != "student" {
		writeError(w, http.StatusForbidden, "forbidden", "Student account required.")
		return
	}
	classID := s.sessionClassID(r.Context(), sess)
	var (
		item     typingSessionInfo
		snapshot []byte
		allowed  int
	)
	err := s.db.QueryRowContext(r.Context(),
		`SELECT id, class_id, COALESCE(article_id, 0), title, snapshot_json, mode, duration_minutes, allowed,
		        COALESCE(started_at, ''), COALESCE(ended_at, ''), created_at
		   FROM typing_session
		  WHERE class_id = ? AND ended_at IS NULL
		  ORDER BY id DESC LIMIT 1`, classID,
	).Scan(&item.ID, &item.ClassID, &item.ArticleID, &item.Title, &snapshot, &item.Mode,
		&item.DurationMinutes, &allowed, &item.StartedAt, &item.EndedAt, &item.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		writeJSON(w, http.StatusOK, map[string]any{"active": false})
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load typing.")
		return
	}
	s.settleTypingSession(r.Context(), item.ID, item.StartedAt, item.DurationMinutes, &item.EndedAt)
	if item.EndedAt != "" {
		writeJSON(w, http.StatusOK, map[string]any{"active": false})
		return
	}
	item.Allowed = allowed == 1
	var article typingArticleInfo
	_ = json.Unmarshal(snapshot, &article)
	var result typingResultInfo
	hasResult := false
	err = s.db.QueryRowContext(r.Context(),
		`SELECT wpm, correct, errors, elapsed_ms, submitted_at FROM typing_result
		  WHERE session_id = ? AND student_id = ?`, item.ID, sess.StudentID,
	).Scan(&result.WPM, &result.Correct, &result.Errors, &result.ElapsedMS, &result.SubmittedAt)
	if err == nil {
		hasResult = true
	}
	out := map[string]any{"active": true, "session": item, "article": article}
	if hasResult {
		out["result"] = result
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleTypingResult(w http.ResponseWriter, r *http.Request, sess session) {
	if sess.Role != "student" {
		writeError(w, http.StatusForbidden, "forbidden", "Student account required.")
		return
	}
	if !s.requireLessonActive(w, r) {
		return
	}
	var req typingResultRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	classID := s.sessionClassID(r.Context(), sess)
	var (
		sessionClass int64
		snapshot     []byte
		allowed      int
		startedAt    string
		duration     int
	)
	err := s.db.QueryRowContext(r.Context(),
		`SELECT class_id, snapshot_json, allowed, COALESCE(started_at, ''), duration_minutes
		   FROM typing_session WHERE id = ? AND ended_at IS NULL`, req.SessionID,
	).Scan(&sessionClass, &snapshot, &allowed, &startedAt, &duration)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && sessionClass != classID) {
		writeError(w, http.StatusNotFound, "session_not_found", "Typing session not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not save the result.")
		return
	}
	if typingExpired(startedAt, duration) {
		writeError(w, http.StatusConflict, "typing_expired", "Typing time is over.")
		return
	}
	if allowed != 1 {
		writeError(w, http.StatusForbidden, "typing_locked", "Typing is locked by the teacher.")
		return
	}
	var article typingArticleInfo
	_ = json.Unmarshal(snapshot, &article)
	target := []rune(article.Body)
	typed := []rune(req.Text)
	if len(typed) > len(target) {
		writeError(w, http.StatusBadRequest, "invalid_result", "Typing result is invalid.")
		return
	}
	correct, wrong := 0, 0
	for index, char := range typed {
		if char == target[index] {
			correct++
		} else {
			wrong++
		}
	}
	elapsed := duration * 60000
	if start, err := time.Parse(time.RFC3339, startedAt); err == nil {
		elapsed = int(time.Since(start).Milliseconds())
	}
	if elapsed < 1000 {
		elapsed = 1000
	}
	if maximum := duration * 60000; elapsed > maximum {
		elapsed = maximum
	}
	minutes := float64(elapsed) / 60000
	units := float64(correct)
	if article.Language != "zh" {
		units = units / 5
	}
	wpm := 0.0
	if minutes > 0 {
		wpm = math.Round(units/minutes*10) / 10
	}
	stamp := now()
	result, err := s.db.ExecContext(r.Context(),
		`INSERT INTO typing_result(session_id, student_id, wpm, correct, errors, elapsed_ms, submitted_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(session_id, student_id) DO NOTHING`,
		req.SessionID, sess.StudentID, wpm, correct, wrong, elapsed, stamp,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not save the result.")
		return
	}
	if rows, _ := result.RowsAffected(); rows == 0 {
		var (
			existingWPM float64
			existingAt  string
		)
		_ = s.db.QueryRowContext(r.Context(),
			`SELECT wpm, submitted_at FROM typing_result WHERE session_id = ? AND student_id = ?`,
			req.SessionID, sess.StudentID).Scan(&existingWPM, &existingAt)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "wpm": existingWPM, "submittedAt": existingAt})
		return
	}
	s.publish(r.Context(), "typing.result", map[string]any{"sessionId": req.SessionID, "studentId": sess.StudentID, "wpm": wpm})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "wpm": wpm, "submittedAt": stamp})
}
