package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"lessononside/losd/internal/auth"
)

type loginRequest struct {
	Role        string   `json:"role"`
	Username    string   `json:"username"`
	Password    string   `json:"password"`
	Class       string   `json:"class"`
	Name        string   `json:"name"`
	Seat        int      `json:"seat"`
	Hostname    string   `json:"hostname"`
	Fingerprint string   `json:"fingerprint"`
	Previous    []string `json:"previous"`
}

type teacherUser struct {
	ID          int64  `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
}

type studentUser struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	ClassID   int64  `json:"classId"`
	ClassName string `json:"className"`
	Seat      int    `json:"seat"`
	Machine   string `json:"machine"`
	LoginTime string `json:"loginTime"`
}

type teacherLoginResponse struct {
	Token string      `json:"token"`
	Role  string      `json:"role"`
	User  teacherUser `json:"user"`
}

type studentLoginResponse struct {
	Token     string             `json:"token"`
	Role      string             `json:"role"`
	User      studentUser        `json:"user"`
	Classroom *classroomSnapshot `json:"classroom,omitempty"`
}

type meTeacherResponse struct {
	Role string      `json:"role"`
	User teacherUser `json:"user"`
}

type meStudentResponse struct {
	Role      string             `json:"role"`
	User      studentUser        `json:"user"`
	Classroom *classroomSnapshot `json:"classroom"`
}

type teacherOnlineEvent struct {
	TeacherID   int64  `json:"teacherId"`
	DisplayName string `json:"displayName"`
}

type studentOnlineEvent struct {
	Class       string `json:"class"`
	ClassID     int64  `json:"classId"`
	StudentID   int64  `json:"studentId"`
	StudentName string `json:"studentName"`
	Seat        int    `json:"seat"`
	Machine     string `json:"machine"`
	LoginTime   string `json:"loginTime"`
	OccupiedBy  string `json:"occupiedBy"`
}

type studentOfflineEvent struct {
	ClassID     int64  `json:"classId"`
	StudentID   int64  `json:"studentId"`
	StudentName string `json:"studentName"`
	Seat        int64  `json:"seat"`
	Machine     string `json:"machine"`
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if !s.login.allow(clientIP(r)) {
		w.Header().Set("Retry-After", "60")
		writeError(w, http.StatusTooManyRequests, "too_many_attempts", "Too many sign-in attempts. Wait a minute.")
		return
	}
	var req loginRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Password) == "" {
		writeError(w, http.StatusBadRequest, "missing_password", "Password is required.")
		return
	}
	if strings.EqualFold(strings.TrimSpace(req.Role), "student") {
		s.loginStudent(w, r, req)
		return
	}
	s.loginTeacher(w, r, req)
}

func (s *Server) loginTeacher(w http.ResponseWriter, r *http.Request, req loginRequest) {
	username := strings.TrimSpace(req.Username)
	if username == "" {
		writeError(w, http.StatusBadRequest, "missing_username", "Username is required.")
		return
	}

	var (
		id          int64
		displayName string
		hash        string
		disabled    bool
	)
	err := s.db.QueryRowContext(r.Context(),
		`SELECT id, display_name, password_hash, disabled FROM teacher WHERE lower(username) = lower(?)`,
		username,
	).Scan(&id, &displayName, &hash, &disabled)
	if errors.Is(err, sql.ErrNoRows) {
		dummyVerify(req.Password)
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "Wrong username or password.")
		return
	}
	if err != nil {
		slog.Error("teacher login", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not sign in.")
		return
	}
	if !verifyPassword(req.Password, hash) {
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "Wrong username or password.")
		return
	}
	if disabled {
		writeError(w, http.StatusForbidden, "account_disabled", "This teacher account is disabled.")
		return
	}

	if _, err := s.db.ExecContext(r.Context(), `DELETE FROM session WHERE role = 'teacher'`); err != nil {
		slog.Error("rotate teacher session", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not sign in.")
		return
	}
	token := newToken()
	if err := s.createSession(r.Context(), session{
		TokenHash: hashToken(token),
		Role:      "teacher",
		TeacherID: id,
	}); err != nil {
		slog.Error("create teacher session", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not sign in.")
		return
	}
	_, _ = s.db.ExecContext(r.Context(), `UPDATE teacher SET last_seen_at = ? WHERE id = ?`, now(), id)
	s.publish(r.Context(), "teacher.online", teacherOnlineEvent{TeacherID: id, DisplayName: displayName})
	s.login.reset(clientIP(r))

	writeJSON(w, http.StatusOK, teacherLoginResponse{
		Token: token,
		Role:  "teacher",
		User:  teacherUser{ID: id, Username: username, DisplayName: displayName},
	})
}

func (s *Server) loginStudent(w http.ResponseWriter, r *http.Request, req loginRequest) {
	className := strings.TrimSpace(req.Class)
	studentName := strings.TrimSpace(req.Name)
	if studentName == "" {
		writeError(w, http.StatusBadRequest, "missing_identity", "Student name is required.")
		return
	}

	state, err := s.readClassroom(r.Context())
	if err != nil {
		slog.Error("read classroom for student login", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not read classroom state.")
		return
	}
	if className == "" {
		className = state.Class.Name
	}
	if !strings.EqualFold(state.Class.Name, className) {
		writeError(w, http.StatusConflict, "wrong_class",
			"Wrong class. Find the teacher to switch the teaching class.")
		return
	}

	var (
		studentID   int64
		password    string
		studentSeat int
	)
	err = s.db.QueryRowContext(r.Context(),
		`SELECT id, password_hash, seat_no FROM student
		  WHERE class_id = ? AND lower(name) = lower(?) AND status = 'active'
		  LIMIT 1`,
		state.Class.ID, studentName,
	).Scan(&studentID, &password, &studentSeat)
	if errors.Is(err, sql.ErrNoRows) {
		dummyVerify(req.Password)
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "Student is not in the current class. Ask the teacher to switch the class.")
		return
	}
	if err != nil {
		slog.Error("student login lookup", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not sign in.")
		return
	}
	if !verifyPassword(req.Password, password) {
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "Wrong student name or password.")
		return
	}

	machine, code, message, err := s.verifyMachine(r.Context(), req.Hostname, req.Fingerprint, req.Previous, clientIP(r))
	if err != nil {
		slog.Error("verify login machine", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not verify this computer.")
		return
	}
	if code != "" {
		status := http.StatusConflict
		if code == "missing_machine" || code == "invalid_machine" {
			status = http.StatusBadRequest
		}
		writeError(w, status, code, message)
		return
	}
	var occupiedBy string
	err = s.db.QueryRowContext(r.Context(),
		`SELECT st.name FROM session se
		   JOIN student st ON st.id = se.student_id
		  WHERE se.role = 'student' AND se.class_id = ? AND se.seat_no = ?
		    AND se.student_id <> ?
		    AND (se.expires_at IS NULL OR se.expires_at > ?)
		  LIMIT 1`,
		state.Class.ID, machine.Seat, studentID, now(),
	).Scan(&occupiedBy)
	if err == nil {
		writeError(w, http.StatusConflict, "seat_occupied",
			"Machine is already signed in by "+occupiedBy+". Ask the teacher to release it.")
		return
	}
	if !errors.Is(err, sql.ErrNoRows) {
		slog.Error("check seat occupancy", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not check machine occupancy.")
		return
	}

	// A student has one live session: signing in again rotates the token.
	if _, err := s.db.ExecContext(r.Context(),
		`DELETE FROM session WHERE role = 'student' AND student_id = ?`, studentID,
	); err != nil {
		slog.Error("rotate student session", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not sign in.")
		return
	}

	loginTime := now()
	token := newToken()
	if err := s.createSession(r.Context(), session{
		TokenHash: hashToken(token),
		Role:      "student",
		StudentID: studentID,
		ClassID:   state.Class.ID,
		SeatNo:    int64(machine.Seat),
		Machine:   machine.Label,
	}, loginTime); err != nil {
		slog.Error("create student session", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not sign in.")
		return
	}
	_, _ = s.db.ExecContext(r.Context(), `UPDATE student SET last_seen_at = ? WHERE id = ?`, loginTime, studentID)
	s.publish(r.Context(), "student.online", studentOnlineEvent{
		Class:       state.Class.Name,
		ClassID:     state.Class.ID,
		StudentID:   studentID,
		StudentName: studentName,
		Seat:        machine.Seat,
		Machine:     machine.Label,
		LoginTime:   loginTime,
		OccupiedBy:  studentName,
	})

	snapshot, err := s.snapshotFor(r.Context(), session{
		Role: "student", StudentID: studentID, ClassID: state.Class.ID, SeatNo: int64(machine.Seat), Machine: machine.Label,
	})
	if err != nil {
		slog.Error("student snapshot", "error", err)
	}
	s.login.reset(clientIP(r))
	writeJSON(w, http.StatusOK, studentLoginResponse{
		Token: token,
		Role:  "student",
		User: studentUser{
			ID:        studentID,
			Name:      studentName,
			ClassID:   state.Class.ID,
			ClassName: state.Class.Name,
			Seat:      studentSeat,
			Machine:   machine.Label,
			LoginTime: loginTime,
		},
		Classroom: snapshot,
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request, sess session) {
	if _, err := s.db.ExecContext(r.Context(), `DELETE FROM session WHERE token_hash = ?`, sess.TokenHash); err != nil {
		slog.Error("logout", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not sign out.")
		return
	}
	if sess.Role == "student" {
		var name string
		_ = s.db.QueryRowContext(r.Context(), `SELECT name FROM student WHERE id = ?`, sess.StudentID).Scan(&name)
		s.publish(r.Context(), "student.offline", studentOfflineEvent{
			ClassID:     sess.ClassID,
			StudentID:   sess.StudentID,
			StudentName: name,
			Seat:        sess.SeatNo,
			Machine:     sess.Machine,
		})
	}
	writeJSON(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request, sess session) {
	var req struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if length := len([]rune(req.NewPassword)); length < 8 || length > 200 {
		writeError(w, http.StatusBadRequest, "weak_new_password", "New password must be 8 to 200 characters.")
		return
	}
	var (
		accountID int64
		lookup    string
		update    string
		revoke    string
		args      []interface{}
	)
	switch sess.Role {
	case "teacher":
		accountID = sess.TeacherID
		lookup = `SELECT password_hash FROM teacher WHERE id = ?`
		update = `UPDATE teacher SET password_hash = ? WHERE id = ?`
		revoke = `DELETE FROM session WHERE role = 'teacher' AND token_hash <> ?`
		args = []interface{}{sess.TokenHash}
	case "student":
		accountID = sess.StudentID
		lookup = `SELECT password_hash FROM student WHERE id = ?`
		update = `UPDATE student SET password_hash = ? WHERE id = ?`
		revoke = `DELETE FROM session WHERE role = 'student' AND student_id = ? AND token_hash <> ?`
		args = []interface{}{accountID, sess.TokenHash}
	default:
		writeError(w, http.StatusForbidden, "forbidden", "Account required.")
		return
	}
	var hash string
	if err := s.db.QueryRowContext(r.Context(), lookup, accountID).Scan(&hash); err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized", "Account not found.")
		return
	}
	if !verifyPassword(req.CurrentPassword, hash) {
		writeError(w, http.StatusUnauthorized, "invalid_current_password", "Current password is wrong.")
		return
	}
	newHash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not change the password.")
		return
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not change the password.")
		return
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(r.Context(), update, newHash, accountID); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not change the password.")
		return
	}
	if _, err := tx.ExecContext(r.Context(), revoke, args...); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not change the password.")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not change the password.")
		return
	}
	writeJSON(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request, sess session) {
	if sess.Role == "teacher" {
		var u teacherUser
		err := s.db.QueryRowContext(r.Context(),
			`SELECT id, username, display_name FROM teacher WHERE id = ?`, sess.TeacherID,
		).Scan(&u.ID, &u.Username, &u.DisplayName)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "unauthorized", "Teacher account not found.")
			return
		}
		writeJSON(w, http.StatusOK, meTeacherResponse{Role: "teacher", User: u})
		return
	}

	var u studentUser
	err := s.db.QueryRowContext(r.Context(),
		`SELECT st.id, st.name, st.class_id, c.name, st.seat_no
		   FROM student st JOIN class c ON c.id = st.class_id
		  WHERE st.id = ?`, sess.StudentID,
	).Scan(&u.ID, &u.Name, &u.ClassID, &u.ClassName, &u.Seat)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized", "Student account not found.")
		return
	}
	u.Machine = sess.Machine
	snapshot, _ := s.snapshotFor(r.Context(), sess)
	writeJSON(w, http.StatusOK, meStudentResponse{Role: "student", User: u, Classroom: snapshot})
}

func (s *Server) createSession(ctx context.Context, sess session, createdAt ...string) error {
	stamp := now()
	if len(createdAt) > 0 && createdAt[0] != "" {
		stamp = createdAt[0]
	}
	expires := time.Now().UTC().Add(sessionTTL).Format(time.RFC3339)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO session(token_hash, role, teacher_id, student_id, class_id, seat_no, machine_label, created_at, last_seen_at, expires_at)
		 VALUES (?, ?, NULLIF(?, 0), NULLIF(?, 0), NULLIF(?, 0), NULLIF(?, 0), ?, ?, ?, ?)`,
		sess.TokenHash, sess.Role, sess.TeacherID, sess.StudentID, sess.ClassID, sess.SeatNo,
		sess.Machine, stamp, stamp, expires,
	)
	return err
}

func newToken() string {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		panic("crypto/rand unavailable: " + err.Error())
	}
	return hex.EncodeToString(buf)
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func verifyPassword(password, hash string) bool {
	return auth.VerifyPassword(password, hash)
}

var (
	dummyPasswordOnce sync.Once
	dummyPasswordHash string
)

func dummyVerify(password string) {
	dummyPasswordOnce.Do(func() {
		dummyPasswordHash, _ = auth.HashPassword("lessononside-dummy-password")
	})
	verifyPassword(password, dummyPasswordHash)
}
