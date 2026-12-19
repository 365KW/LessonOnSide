package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strconv"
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
	EnMin           int    `json:"enMin"`
	EnMax           int    `json:"enMax"`
	ZhMin           int    `json:"zhMin"`
	ZhMax           int    `json:"zhMax"`
	CharsPerLine    int    `json:"charsPerLine"`
	Allowed         bool   `json:"allowed"`
	StartedAt       string `json:"startedAt"`
	EndedAt         string `json:"endedAt,omitempty"`
	CreatedAt       string `json:"createdAt"`
}

type typingStartRequest struct {
	ArticleID       int64  `json:"articleId"`
	Mode            string `json:"mode"`
	DurationMinutes int    `json:"durationMinutes"`
	EnMin           int    `json:"enMin"`
	EnMax           int    `json:"enMax"`
	ZhMin           int    `json:"zhMin"`
	ZhMax           int    `json:"zhMax"`
	CharsPerLine    int    `json:"charsPerLine"`
}

type typingResultRequest struct {
	SessionID int64  `json:"sessionId"`
	ArticleID int64  `json:"articleId"`
	Text      string `json:"text"`
}

type typingResultInfo struct {
	StudentID   int64   `json:"studentId"`
	StudentName string  `json:"studentName"`
	Seat        int     `json:"seat"`
	Submitted   bool    `json:"submitted"`
	WPM         float64 `json:"wpm"`
	Correct     int     `json:"correct"`
	Errors      int     `json:"errors"`
	ElapsedMS   int     `json:"elapsedMs"`
	SubmittedAt string  `json:"submittedAt"`
}

type typingEndedEvent struct {
	SessionID int64 `json:"sessionId"`
}

type typingStartedEvent struct {
	SessionID int64  `json:"sessionId"`
	ClassID   int64  `json:"classId"`
	Title     string `json:"title"`
}

type typingUpdatedEvent struct {
	SessionID int64 `json:"sessionId"`
	Allowed   bool  `json:"allowed"`
}

type typingResultEvent struct {
	SessionID int64   `json:"sessionId"`
	StudentID int64   `json:"studentId"`
	WPM       float64 `json:"wpm"`
}

type typingArticlesResponse struct {
	Articles []typingArticleInfo `json:"articles"`
}

type typingSessionsResponse struct {
	Sessions []typingSessionInfo `json:"sessions"`
}

type typingAllowResponse struct {
	OK      bool `json:"ok"`
	Allowed bool `json:"allowed"`
}

type typingEndedResponse struct {
	OK      bool   `json:"ok"`
	EndedAt string `json:"endedAt"`
}

type typingResultsResponse struct {
	Results []typingResultInfo `json:"results"`
}

type typingInactiveResponse struct {
	Active bool `json:"active"`
}

type typingActiveResponse struct {
	Active   bool                 `json:"active"`
	Session  typingSessionInfo    `json:"session"`
	Article  typingArticleInfo    `json:"article"`
	Articles *[]typingArticleInfo `json:"articles,omitempty"`
	Result   *typingResultInfo    `json:"result,omitempty"`
}

type typingResultResponse struct {
	OK          bool    `json:"ok"`
	WPM         float64 `json:"wpm"`
	SubmittedAt string  `json:"submittedAt"`
	Passed      bool    `json:"passed"`
	StandardMin int     `json:"standardMin"`
	StandardMax int     `json:"standardMax"`
}

type typingConfigEmptyResponse struct{}

func typingExpired(startedAt string, minutes int) bool {
	if startedAt == "" || minutes <= 0 {
		return false
	}
	start, err := time.Parse(time.RFC3339, startedAt)
	return err == nil && time.Now().UTC().After(start.Add(time.Duration(minutes)*time.Minute))
}

func clampSetting(value, min, max, fallback int) int {
	if value <= 0 {
		return fallback
	}
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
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
			s.publish(ctx, "typing.ended", typingEndedEvent{SessionID: id})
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
		s.publish(ctx, "typing.ended", typingEndedEvent{SessionID: id})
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
	writeJSON(w, http.StatusOK, typingArticlesResponse{Articles: list})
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
		writeJSON(w, http.StatusOK, okIDResponse{OK: true, ID: id})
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
		writeJSON(w, http.StatusOK, okIDResponse{OK: true, ID: id})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
	}
}

func (s *Server) handleTypingSessions(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	if r.Method == http.MethodPost {
		var req typingStartRequest
		if !decodeJSON(w, r, &req) {
			return
		}
		mode := strings.ToLower(strings.TrimSpace(req.Mode))
		if mode != "free" && mode != "finger" && mode != "article" {
			mode = "fixed"
		}
		if req.DurationMinutes <= 0 {
			req.DurationMinutes = 10
		}
		if req.DurationMinutes > 60 {
			writeError(w, http.StatusBadRequest, "invalid_duration", "Duration must be 1 to 60 minutes.")
			return
		}
		enMin := clampSetting(req.EnMin, 1, 999, 80)
		enMax := clampSetting(req.EnMax, 1, 999, 120)
		if enMax < enMin {
			enMax = enMin
		}
		zhMin := clampSetting(req.ZhMin, 1, 999, 10)
		zhMax := clampSetting(req.ZhMax, 1, 999, 20)
		if zhMax < zhMin {
			zhMax = zhMin
		}
		charsPerLine := clampSetting(req.CharsPerLine, 10, 200, 80)
		var article typingArticleInfo
		hasArticle := false
		if req.ArticleID > 0 {
			err := s.db.QueryRowContext(r.Context(),
				`SELECT id, title, body, language FROM typing_article WHERE id = ?`, req.ArticleID,
			).Scan(&article.ID, &article.Title, &article.Body, &article.Language)
			if errors.Is(err, sql.ErrNoRows) {
				if mode != "free" && mode != "article" {
					writeError(w, http.StatusNotFound, "article_not_found", "Article not found.")
					return
				}
			} else if err != nil {
				writeError(w, http.StatusInternalServerError, "internal_error", "Could not start typing.")
				return
			} else {
				hasArticle = true
			}
		} else if mode != "free" && mode != "article" {
			writeError(w, http.StatusNotFound, "article_not_found", "Article not found.")
			return
		}
		if !hasArticle {
			title := "Free typing"
			if mode == "article" {
				// Students pick an article from the library in this mode.
				title = "Free article"
			}
			article = typingArticleInfo{Title: title, Language: "en"}
		}
		articleValue := sql.NullInt64{Int64: article.ID, Valid: hasArticle}
		state, err := s.readClassroom(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not start typing.")
			return
		}
		s.endLiveTyping(r.Context(), state.Class.ID)
		snapshot, _ := json.Marshal(article)
		stamp := now()
		tx, err := s.db.BeginTx(r.Context(), nil)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not start typing.")
			return
		}
		defer tx.Rollback()
		result, err := tx.ExecContext(r.Context(),
			`INSERT INTO typing_session(class_id, article_id, title, snapshot_json, mode, duration_minutes, allowed, started_at, created_by, created_at)
			 VALUES (?, ?, ?, ?, ?, ?, 1, ?, ?, ?)`,
			state.Class.ID, articleValue, article.Title, snapshot, mode, req.DurationMinutes, stamp, sess.TeacherID, stamp,
		)
		if err != nil {
			slog.Error("start typing session", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not start typing.")
			return
		}
		id, _ := result.LastInsertId()
		if _, err := tx.ExecContext(r.Context(),
			`INSERT INTO typing_session_config(session_id, en_min, en_max, zh_min, zh_max, chars_per_line)
			 VALUES (?, ?, ?, ?, ?, ?)`,
			id, enMin, enMax, zhMin, zhMax, charsPerLine,
		); err != nil {
			slog.Error("start typing session config", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not start typing.")
			return
		}
		if err := tx.Commit(); err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not start typing.")
			return
		}
		s.publish(r.Context(), "typing.started", typingStartedEvent{SessionID: id, ClassID: state.Class.ID, Title: article.Title})
		writeJSON(w, http.StatusOK, typingSessionInfo{
			ID: id, ClassID: state.Class.ID, ArticleID: article.ID, Title: article.Title,
			Mode: mode, DurationMinutes: req.DurationMinutes, Allowed: true, StartedAt: stamp, CreatedAt: stamp,
			EnMin: enMin, EnMax: enMax, ZhMin: zhMin, ZhMax: zhMax,
			CharsPerLine: charsPerLine,
		})
		return
	}

	state, err := s.readClassroom(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load typing history.")
		return
	}
	classID := state.Class.ID
	if raw := strings.TrimSpace(r.URL.Query().Get("classId")); raw != "" {
		parsed, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || parsed <= 0 {
			writeError(w, http.StatusBadRequest, "invalid_class", "Class id is invalid.")
			return
		}
		var exists int64
		err = s.db.QueryRowContext(r.Context(), `SELECT id FROM class WHERE id = ?`, parsed).Scan(&exists)
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "class_not_found", "Class not found.")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not load typing history.")
			return
		}
		classID = parsed
	}
	rows, err := s.db.QueryContext(r.Context(),
		`SELECT ts.id, ts.class_id, COALESCE(ts.article_id, 0), ts.title, ts.mode, ts.duration_minutes, ts.allowed,
		        COALESCE(ts.started_at, ''), COALESCE(ts.ended_at, ''), ts.created_at,
		        COALESCE(c.en_min, 80), COALESCE(c.en_max, 120),
		        COALESCE(c.zh_min, 10), COALESCE(c.zh_max, 20),
		        COALESCE(c.chars_per_line, 80)
		   FROM typing_session ts
		   LEFT JOIN typing_session_config c ON c.session_id = ts.id
		  WHERE ts.class_id = ? ORDER BY ts.id DESC LIMIT 50`, classID)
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
			&item.DurationMinutes, &allowed, &item.StartedAt, &item.EndedAt, &item.CreatedAt,
			&item.EnMin, &item.EnMax, &item.ZhMin, &item.ZhMax,
			&item.CharsPerLine); err != nil {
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
	writeJSON(w, http.StatusOK, typingSessionsResponse{Sessions: list})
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
		s.publish(r.Context(), "typing.updated", typingUpdatedEvent{SessionID: id, Allowed: req.Allowed})
		writeJSON(w, http.StatusOK, typingAllowResponse{OK: true, Allowed: req.Allowed})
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
		s.publish(r.Context(), "typing.ended", typingEndedEvent{SessionID: id})
		writeJSON(w, http.StatusOK, typingEndedResponse{OK: true, EndedAt: stamp})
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
		classID   int64
		startedAt string
		endedAt   string
		minutes   int
	)
	err := s.db.QueryRowContext(r.Context(),
		`SELECT class_id, COALESCE(started_at, ''), duration_minutes, COALESCE(ended_at, '')
		   FROM typing_session WHERE id = ?`, id,
	).Scan(&classID, &startedAt, &minutes, &endedAt)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "session_not_found", "Typing session not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load results.")
		return
	}
	s.settleTypingSession(r.Context(), id, startedAt, minutes, &endedAt)
	// Include the whole class roster, not just students who already submitted:
	// a student who has not started typing still has to show up in the records.
	rows, err := s.db.QueryContext(r.Context(),
		`SELECT st.id, st.name, st.seat_no, COALESCE(tr.wpm, 0), COALESCE(tr.correct, 0),
		        COALESCE(tr.errors, 0), COALESCE(tr.elapsed_ms, 0), COALESCE(tr.submitted_at, ''),
		        CASE WHEN tr.student_id IS NULL THEN 0 ELSE 1 END
		   FROM student st
		   LEFT JOIN typing_result tr ON tr.student_id = st.id AND tr.session_id = ?
		  WHERE st.class_id = ?
		  ORDER BY (tr.student_id IS NULL), tr.wpm DESC, st.seat_no`,
		id, classID,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load results.")
		return
	}
	defer rows.Close()
	list := make([]typingResultInfo, 0, 60)
	for rows.Next() {
		var (
			item      typingResultInfo
			submitted int
		)
		if err := rows.Scan(&item.StudentID, &item.StudentName, &item.Seat, &item.WPM, &item.Correct,
			&item.Errors, &item.ElapsedMS, &item.SubmittedAt, &submitted); err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not load results.")
			return
		}
		item.Submitted = submitted == 1
		list = append(list, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load results.")
		return
	}
	writeJSON(w, http.StatusOK, typingResultsResponse{Results: list})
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
		`SELECT ts.id, ts.class_id, COALESCE(ts.article_id, 0), ts.title, ts.snapshot_json, ts.mode,
		        ts.duration_minutes, ts.allowed, COALESCE(ts.started_at, ''), COALESCE(ts.ended_at, ''),
		        ts.created_at, COALESCE(c.en_min, 80),
		        COALESCE(c.en_max, 120), COALESCE(c.zh_min, 10), COALESCE(c.zh_max, 20),
		        COALESCE(c.chars_per_line, 80)
		   FROM typing_session ts
		   LEFT JOIN typing_session_config c ON c.session_id = ts.id
		  WHERE ts.class_id = ? AND ts.ended_at IS NULL
		  ORDER BY ts.id DESC LIMIT 1`, classID,
	).Scan(&item.ID, &item.ClassID, &item.ArticleID, &item.Title, &snapshot, &item.Mode,
		&item.DurationMinutes, &allowed, &item.StartedAt, &item.EndedAt, &item.CreatedAt,
		&item.EnMin, &item.EnMax, &item.ZhMin, &item.ZhMax, &item.CharsPerLine)
	if errors.Is(err, sql.ErrNoRows) {
		writeJSON(w, http.StatusOK, typingInactiveResponse{Active: false})
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load typing.")
		return
	}
	s.settleTypingSession(r.Context(), item.ID, item.StartedAt, item.DurationMinutes, &item.EndedAt)
	if item.EndedAt != "" {
		writeJSON(w, http.StatusOK, typingInactiveResponse{Active: false})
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
	out := typingActiveResponse{Active: true, Session: item, Article: article}
	if item.Mode != "fixed" {
		rows, err := s.db.QueryContext(r.Context(),
			`SELECT id, title, body, language, updated_at FROM typing_article ORDER BY id`)
		if err == nil {
			list := make([]typingArticleInfo, 0, 16)
			for rows.Next() {
				var entry typingArticleInfo
				if rows.Scan(&entry.ID, &entry.Title, &entry.Body, &entry.Language, &entry.UpdatedAt) == nil {
					list = append(list, entry)
				}
			}
			rows.Close()
			out.Articles = &list
		}
	}
	if hasResult {
		out.Result = &result
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleTypingResult(w http.ResponseWriter, r *http.Request, sess session) {
	if sess.Role != "student" {
		writeError(w, http.StatusForbidden, "forbidden", "Student account required.")
		return
	}
	var req typingResultRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	classID := s.sessionClassID(r.Context(), sess)
	var (
		sessionClass               int64
		snapshot                   []byte
		allowed                    int
		startedAt                  string
		duration                   int
		mode                       string
		enMin, enMax, zhMin, zhMax int
	)
	err := s.db.QueryRowContext(r.Context(),
		`SELECT ts.class_id, ts.snapshot_json, ts.allowed, COALESCE(ts.started_at, ''), ts.duration_minutes, ts.mode,
		        COALESCE(c.en_min, 80), COALESCE(c.en_max, 120), COALESCE(c.zh_min, 10),
		        COALESCE(c.zh_max, 20)
		   FROM typing_session ts
		   LEFT JOIN typing_session_config c ON c.session_id = ts.id
		  WHERE ts.id = ? AND ts.ended_at IS NULL`, req.SessionID,
	).Scan(&sessionClass, &snapshot, &allowed, &startedAt, &duration, &mode,
		&enMin, &enMax, &zhMin, &zhMax)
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
	if mode != "free" {
		if mode == "article" && req.ArticleID == 0 {
			writeError(w, http.StatusNotFound, "article_not_found", "Article not found.")
			return
		}
		if mode == "fixed" || req.ArticleID == 0 {
			_ = json.Unmarshal(snapshot, &article)
		} else {
			err := s.db.QueryRowContext(r.Context(),
				`SELECT id, title, body, language, updated_at FROM typing_article WHERE id = ?`, req.ArticleID,
			).Scan(&article.ID, &article.Title, &article.Body, &article.Language, &article.UpdatedAt)
			if errors.Is(err, sql.ErrNoRows) {
				writeError(w, http.StatusNotFound, "article_not_found", "Article not found.")
				return
			}
			if err != nil {
				writeError(w, http.StatusInternalServerError, "internal_error", "Could not save the result.")
				return
			}
		}
	}
	normalized := strings.NewReplacer("\r\n", " ", "\n", " ").Replace(article.Body)
	target := []rune(normalized)
	typed := []rune(strings.NewReplacer("\r\n", " ", "\n", " ").Replace(req.Text))
	correct, wrong := 0, 0
	if len(target) == 0 {
		correct = len(typed)
	} else {
		for index, char := range typed {
			if index < len(target) && char == target[index] {
				correct++
			} else {
				wrong++
			}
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
	language := article.Language
	if language != "zh" && language != "en" {
		language = "en"
	}
	if mode == "free" {
		language = "en"
		for _, char := range typed {
			if char >= 0x2E80 {
				language = "zh"
				break
			}
		}
	}
	units := float64(correct)
	if language != "zh" {
		units = units / 5
	}
	wpm := 0.0
	if minutes > 0 {
		wpm = math.Round(units/minutes*10) / 10
	}
	standardMin, standardMax := enMin, enMax
	if language == "zh" {
		standardMin, standardMax = zhMin, zhMax
	}
	passed := wpm >= float64(standardMin)
	stamp := now()
	query := `INSERT INTO typing_result(session_id, student_id, wpm, correct, errors, elapsed_ms, submitted_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(session_id, student_id) DO NOTHING`
	if mode == "free" {
		query = `INSERT INTO typing_result(session_id, student_id, wpm, correct, errors, elapsed_ms, submitted_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(session_id, student_id) DO UPDATE SET
		   wpm = excluded.wpm, correct = excluded.correct, errors = excluded.errors,
		   elapsed_ms = excluded.elapsed_ms, submitted_at = excluded.submitted_at`
	}
	result, err := s.db.ExecContext(r.Context(), query,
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
		existingPassed := existingWPM >= float64(standardMin)
		writeJSON(w, http.StatusOK, typingResultResponse{
			OK: true, WPM: existingWPM, SubmittedAt: existingAt, Passed: existingPassed,
			StandardMin: standardMin, StandardMax: standardMax,
		})
		return
	}
	s.publish(r.Context(), "typing.result", typingResultEvent{SessionID: req.SessionID, StudentID: sess.StudentID, WPM: wpm})
	writeJSON(w, http.StatusOK, typingResultResponse{
		OK: true, WPM: wpm, SubmittedAt: stamp, Passed: passed,
		StandardMin: standardMin, StandardMax: standardMax,
	})
}

type typingConfigRequest struct {
	ArticleID       int64  `json:"articleId"`
	Mode            string `json:"mode"`
	DurationMinutes int    `json:"durationMinutes"`
	EnMin           int    `json:"enMin"`
	EnMax           int    `json:"enMax"`
	ZhMin           int    `json:"zhMin"`
	ZhMax           int    `json:"zhMax"`
	CharsPerLine    int    `json:"charsPerLine"`
}

func typingConfigKey(classID int64) string {
	return "typing_config_" + strconv.FormatInt(classID, 10)
}

func (s *Server) handleTypingConfig(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	state, err := s.readClassroom(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the typing configuration.")
		return
	}
	value := s.readStringSetting(r.Context(), typingConfigKey(state.Class.ID))
	var config typingConfigRequest
	if value == "" || json.Unmarshal([]byte(value), &config) != nil {
		writeJSON(w, http.StatusOK, typingConfigEmptyResponse{})
		return
	}
	writeJSON(w, http.StatusOK, config)
}

func (s *Server) handleSaveTypingConfig(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	var req typingConfigRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	state, err := s.readClassroom(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not save the typing configuration.")
		return
	}
	raw, err := json.Marshal(req)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not save the typing configuration.")
		return
	}
	if err := s.writeStringSetting(r.Context(), typingConfigKey(state.Class.ID), string(raw)); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not save the typing configuration.")
		return
	}
	writeJSON(w, http.StatusOK, req)
}
