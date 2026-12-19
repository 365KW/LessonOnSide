package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"time"
)

// Server serves the classroom daemon HTTP API.
type Server struct {
	db          *sql.DB
	hub         *Hub
	mux         *http.ServeMux
	handler     http.Handler
	started     time.Time
	version     string
	login       *loginLimiter
	homeworkDir string
}

type loginLimiter struct {
	mu     sync.Mutex
	hits   map[string][]time.Time
	window time.Duration
	limit  int
}

func (l *loginLimiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	cutoff := time.Now().Add(-l.window)
	kept := make([]time.Time, 0, len(l.hits[key]))
	for _, stamp := range l.hits[key] {
		if stamp.After(cutoff) {
			kept = append(kept, stamp)
		}
	}
	if len(kept) == 0 {
		delete(l.hits, key)
	} else {
		l.hits[key] = kept
	}
	if len(kept) >= l.limit {
		return false
	}
	l.hits[key] = append(kept, time.Now())
	return true
}

func (l *loginLimiter) reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.hits, key)
}

// New wires routes and middleware around the database.
func New(database *sql.DB, version, dbPath string) *Server {
	if strings.TrimSpace(dbPath) == "" {
		dbPath = "data/losd.db"
	}
	absDB, err := filepath.Abs(dbPath)
	if err != nil {
		absDB = dbPath
	}
	s := &Server{
		db:          database,
		hub:         NewHub(),
		mux:         http.NewServeMux(),
		started:     time.Now(),
		version:     version,
		login:       &loginLimiter{hits: make(map[string][]time.Time), window: time.Minute, limit: 10},
		homeworkDir: filepath.Join(filepath.Dir(absDB), "homework"),
	}
	s.routes()
	s.handler = recoverer(cors(logger(s.mux)))
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.handler.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/health", s.handleHealth)
	s.mux.HandleFunc("GET /api/status", s.handleStatus)

	s.mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	s.mux.HandleFunc("POST /api/auth/register", s.handleRegister)
	s.mux.HandleFunc("POST /api/enrollment/request", s.handleEnrollmentRequest)
	s.mux.Handle("POST /api/enrollment/requests/{id}/approve", s.authed(s.handleApproveEnrollment))
	s.mux.Handle("POST /api/enrollment/requests/{id}/reject", s.authed(s.handleRejectEnrollment))
	s.mux.Handle("POST /api/auth/logout", s.authed(s.handleLogout))
	s.mux.Handle("PUT /api/auth/password", s.authed(s.handleChangePassword))
	s.mux.Handle("POST /api/codes", s.authed(s.handleCreateCode))
	s.mux.Handle("POST /api/codes/{id}/revoke", s.authed(s.handleRevokeCode))

	s.mux.Handle("GET /api/students", s.authed(s.handleStudents))
	s.mux.Handle("GET /api/students/{id}/history", s.authed(s.handleStudentHistory))
	s.mux.Handle("PUT /api/students/{id}", s.authed(s.handleUpdateStudent))
	s.mux.Handle("PUT /api/students/{id}/placement", s.authed(s.handleStudentPlacement))
	s.mux.Handle("DELETE /api/students/{id}", s.authed(s.handleDeleteStudent))
	s.mux.Handle("DELETE /api/students/{id}/session", s.authed(s.handleReleaseStudentSession))
	s.mux.Handle("PUT /api/students/{id}/mute", s.authed(s.handleStudentMute))
	s.mux.Handle("DELETE /api/students/{id}/mute", s.authed(s.handleStudentMute))
	s.mux.Handle("GET /api/messages", s.authed(s.handleMessages))
	s.mux.Handle("POST /api/messages", s.authed(s.handleMessages))
	s.mux.Handle("GET /api/messages/{id}/attachment", s.authed(s.handleMessageAttachment))

	s.mux.Handle("PUT /api/machines/roster", s.authed(s.handleBulkMachineHostnames))
	s.mux.Handle("GET /api/machines", s.authed(s.handleMachines))
	s.mux.Handle("PUT /api/machines/{seat}", s.authed(s.handleSetMachineHostname))
	s.mux.Handle("POST /api/machines/{seat}/fingerprint/reset", s.authed(s.handleResetMachineFingerprint))
	s.mux.Handle("GET /api/me", s.authed(s.handleMe))

	s.mux.Handle("POST /api/classes", s.authed(s.handleCreateClass))
	s.mux.Handle("PUT /api/classes/{id}", s.authed(s.handleUpdateClass))
	s.mux.Handle("DELETE /api/classes/{id}", s.authed(s.handleDeleteClass))
	s.mux.Handle("GET /api/export", s.authed(s.handleExport))
	s.mux.Handle("GET /api/settings", s.authed(s.handleSettings))
	s.mux.Handle("PUT /api/settings", s.authed(s.handleUpdateSettings))
	s.mux.Handle("GET /api/classroom", s.authed(s.handleClassroom))
	s.mux.Handle("PUT /api/classroom", s.authed(s.handleUpdateClassroom))

	s.mux.Handle("GET /api/guides", s.authed(s.handleGuides))
	s.mux.Handle("POST /api/guides", s.authed(s.handleCreateGuide))
	s.mux.Handle("GET /api/guides/{id}", s.authed(s.handleGuide))
	s.mux.Handle("GET /api/guides/results/{id}", s.authed(s.handleGuideResults))
	s.mux.Handle("PUT /api/guides/{id}", s.authed(s.handleGuide))
	s.mux.Handle("DELETE /api/guides/{id}", s.authed(s.handleGuide))
	s.mux.Handle("POST /api/guides/{id}/clone", s.authed(s.handleCloneGuide))
	s.mux.Handle("POST /api/guides/{id}/publish", s.authed(s.handlePublishGuide))
	s.mux.Handle("GET /api/guides/assignments/{id}", s.authed(s.handleGuideAssignment))
	s.mux.Handle("POST /api/guides/assignments/{id}/answer", s.authed(s.handleGuideAnswer))
	s.mux.Handle("POST /api/guides/assignments/{id}/submit", s.authed(s.handleGuideSubmit))

	s.mux.Handle("GET /api/quizzes", s.authed(s.handleQuizzes))
	s.mux.Handle("POST /api/quizzes", s.authed(s.handleCreateQuiz))
	s.mux.Handle("GET /api/quizzes/{id}", s.authed(s.handleQuiz))
	s.mux.Handle("GET /api/quizzes/results/{id}", s.authed(s.handleQuizResults))
	s.mux.Handle("PUT /api/quizzes/{id}", s.authed(s.handleQuiz))
	s.mux.Handle("DELETE /api/quizzes/{id}", s.authed(s.handleQuiz))
	s.mux.Handle("POST /api/quizzes/{id}/clone", s.authed(s.handleCloneQuiz))
	s.mux.Handle("POST /api/quizzes/{id}/publish", s.authed(s.handlePublishQuiz))
	s.mux.Handle("GET /api/quizzes/assignments/{id}", s.authed(s.handleQuizAssignment))
	s.mux.Handle("POST /api/quizzes/assignments/{id}/progress", s.authed(s.handleQuizProgress))
	s.mux.Handle("POST /api/quizzes/assignments/{id}/submit", s.authed(s.handleQuizSubmit))

	s.mux.Handle("GET /api/typing/articles", s.authed(s.handleTypingArticles))
	s.mux.Handle("POST /api/typing/articles", s.authed(s.handleTypingArticles))
	s.mux.Handle("GET /api/typing/articles/{id}", s.authed(s.handleTypingArticle))
	s.mux.Handle("PUT /api/typing/articles/{id}", s.authed(s.handleTypingArticle))
	s.mux.Handle("DELETE /api/typing/articles/{id}", s.authed(s.handleTypingArticle))
	s.mux.Handle("GET /api/typing/sessions", s.authed(s.handleTypingSessions))
	s.mux.Handle("POST /api/typing/sessions", s.authed(s.handleTypingSessions))
	s.mux.Handle("POST /api/typing/sessions/{id}/stop", s.authed(s.handleTypingSessionAction))
	s.mux.Handle("PUT /api/typing/sessions/{id}/allow", s.authed(s.handleTypingSessionAction))
	s.mux.Handle("GET /api/typing/sessions/{id}/results", s.authed(s.handleTypingResults))
	s.mux.Handle("GET /api/typing", s.authed(s.handleTypingCurrent))
	s.mux.Handle("POST /api/typing/results", s.authed(s.handleTypingResult))
	s.mux.Handle("GET /api/typing/config", s.authed(s.handleTypingConfig))
	s.mux.Handle("PUT /api/typing/config", s.authed(s.handleSaveTypingConfig))

	s.mux.Handle("GET /api/quick-response", s.authed(s.handleQuickResponse))
	s.mux.Handle("POST /api/quick-response", s.authed(s.handleQuickResponse))
	s.mux.Handle("GET /api/quick-response/history", s.authed(s.handleQuickResponseHistory))
	s.mux.Handle("POST /api/quick-response/{id}/answer", s.authed(s.handleQuickAnswer))
	s.mux.Handle("POST /api/quick-response/{id}/end", s.authed(s.handleQuickEnd))

	s.mux.Handle("GET /api/homework", s.authed(s.handleHomeworkList))
	s.mux.Handle("POST /api/homework", s.authed(s.handleCreateHomework))
	s.mux.Handle("PUT /api/homework/{id}", s.authed(s.handleUpdateHomework))
	s.mux.Handle("DELETE /api/homework/{id}", s.authed(s.handleDeleteHomework))
	s.mux.Handle("GET /api/homework/{id}/submissions", s.authed(s.handleHomeworkSubmissions))
	s.mux.Handle("POST /api/homework/{id}/submit", s.authed(s.handleHomeworkSubmit))
	s.mux.Handle("GET /api/homework/submissions/{id}/file", s.authed(s.handleHomeworkFile))

	s.mux.HandleFunc("GET /api/events", s.handleEvents)
}

// ---------- middleware ----------

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func logger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		slog.Info("http",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}

func recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				slog.Error("panic", "error", rec, "stack", string(debug.Stack()))
				writeError(w, http.StatusInternalServerError, "internal_error", "Internal server error.")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := r.Header.Get("Origin"); origin != "" && allowedOrigin(origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
			w.Header().Set("Access-Control-Max-Age", "600")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func allowedOrigin(origin string) bool {
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Host == "" {
		return false
	}
	switch parsed.Scheme {
	case "http", "https", "tauri":
	default:
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	if host == "localhost" || host == "127.0.0.1" || host == "::1" || host == "tauri.localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && (ip.IsLoopback() || ip.IsPrivate())
}

// ---------- shared helpers ----------

const (
	sessionTTL           = 12 * time.Hour
	sessionTouchInterval = 30 * time.Second
)

type session struct {
	TokenHash  string
	Role       string
	TeacherID  int64
	StudentID  int64
	ClassID    int64
	SeatNo     int64
	Machine    string
	LastSeenAt string
}

type ctxKey string

const sessionContextKey ctxKey = "session"

func sessionFrom(r *http.Request) (session, bool) {
	sess, ok := r.Context().Value(sessionContextKey).(session)
	return sess, ok
}

func (s *Server) authed(next func(http.ResponseWriter, *http.Request, session)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := bearerToken(r)
		if token == "" {
			writeError(w, http.StatusUnauthorized, "unauthorized", "Missing bearer token.")
			return
		}
		sess, err := s.sessionFromToken(r.Context(), token)
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusUnauthorized, "unauthorized", "Session expired or not found.")
			return
		}
		if err != nil {
			slog.Error("load session", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not load session.")
			return
		}
		lastSeen, parseErr := time.Parse(time.RFC3339, sess.LastSeenAt)
		if parseErr != nil || time.Since(lastSeen) > sessionTouchInterval {
			stamp := now()
			expires := time.Now().UTC().Add(sessionTTL).Format(time.RFC3339)
			if _, err := s.db.ExecContext(r.Context(),
				`UPDATE session SET last_seen_at = ?, expires_at = ? WHERE token_hash = ?`,
				stamp, expires, sess.TokenHash,
			); err != nil {
				slog.Warn("touch session", "error", err)
			}
		}
		next(w, r, sess)
	})
}

func (s *Server) sessionFromToken(ctx context.Context, token string) (session, error) {
	var sess session
	err := s.db.QueryRowContext(ctx,
		`SELECT token_hash, role, COALESCE(teacher_id,0), COALESCE(student_id,0),
		        COALESCE(class_id,0), COALESCE(seat_no,0), machine_label, COALESCE(last_seen_at,'')
		   FROM session WHERE token_hash = ? AND (expires_at IS NULL OR expires_at > ?)`,
		hashToken(token), now(),
	).Scan(&sess.TokenHash, &sess.Role, &sess.TeacherID, &sess.StudentID,
		&sess.ClassID, &sess.SeatNo, &sess.Machine, &sess.LastSeenAt)
	return sess, err
}

func bearerToken(r *http.Request) string {
	header := r.Header.Get("Authorization")
	if strings.HasPrefix(header, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
	}
	return ""
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst interface{}) bool {
	return decodeJSONLimit(w, r, dst, 1<<20)
}

func decodeJSONLimit(w http.ResponseWriter, r *http.Request, dst interface{}, limit int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Request body is not valid JSON.")
		return false
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "invalid_json", "Request body must contain a single JSON value.")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type errorResponse struct {
	Error apiError `json:"error"`
}

type okResponse struct {
	OK bool `json:"ok"`
}

type okIDResponse struct {
	OK bool  `json:"ok"`
	ID int64 `json:"id"`
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorResponse{Error: apiError{Code: code, Message: message}})
}

func now() string {
	return time.Now().UTC().Format(time.RFC3339)
}

// ---------- events ----------

type Event struct {
	ID        int64           `json:"id"`
	Type      string          `json:"type"`
	Data      json.RawMessage `json:"data"`
	CreatedAt string          `json:"createdAt"`
}

func (s *Server) publish(ctx context.Context, eventType string, payload interface{}) {
	raw, err := json.Marshal(payload)
	if err != nil {
		slog.Error("marshal event", "type", eventType, "error", err)
		return
	}
	created := now()
	result, err := s.db.ExecContext(ctx,
		`INSERT INTO event(type, payload_json, created_at) VALUES (?, ?, ?)`,
		eventType, string(raw), created,
	)
	if err != nil {
		slog.Error("store event", "type", eventType, "error", err)
		return
	}
	id, _ := result.LastInsertId()
	if id%128 == 0 {
		if _, err := s.db.ExecContext(ctx,
			`DELETE FROM event WHERE id <= ?`, id-maxStoredEvents); err != nil {
			slog.Warn("prune events", "error", err)
		}
	}
	s.hub.Broadcast(Event{ID: id, Type: eventType, Data: raw, CreatedAt: created})
}
