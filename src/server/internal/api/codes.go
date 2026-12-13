package api

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"lessononside/losd/internal/auth"
)

const codeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

type accessCodeResponse struct {
	ID        int64  `json:"id"`
	Kind      string `json:"kind"`
	Code      string `json:"code"`
	ClassID   int64  `json:"classId"`
	ClassName string `json:"className"`
	ExpiresAt string `json:"expiresAt"`
	CreatedAt string `json:"createdAt"`
}

type createCodeRequest struct {
	TTLMinutes int `json:"ttlMinutes"`
}

func (s *Server) handleCreateCode(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	var req createCodeRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	ttl := req.TTLMinutes
	if ttl <= 0 {
		ttl = 15
	}
	if ttl > 1440 {
		ttl = 1440
	}
	state, err := s.readClassroom(r.Context())
	if err != nil {
		slog.Error("read classroom for code", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not read the classroom.")
		return
	}

	code := newAccessCode()
	created := now()
	expires := time.Now().UTC().Add(time.Duration(ttl) * time.Minute).Format(time.RFC3339)
	result, err := s.db.ExecContext(r.Context(),
		`INSERT INTO access_code(kind, code, class_id, expires_at, created_by, created_at)
		 VALUES ('enroll', ?, ?, ?, ?, ?)`,
		code, state.Class.ID, expires, sess.TeacherID, created,
	)
	if err != nil {
		slog.Error("create access code", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not create the code.")
		return
	}
	id, _ := result.LastInsertId()
	writeJSON(w, http.StatusOK, accessCodeResponse{
		ID:        id,
		Kind:      "enroll",
		Code:      code,
		ClassID:   state.Class.ID,
		ClassName: state.Class.Name,
		ExpiresAt: expires,
		CreatedAt: created,
	})
}

func (s *Server) handleRevokeCode(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid_code", "Code id is invalid.")
		return
	}
	result, err := s.db.ExecContext(r.Context(),
		`UPDATE access_code SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, now(), id)
	if err != nil {
		slog.Error("revoke access code", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not discard the code.")
		return
	}
	if rows, _ := result.RowsAffected(); rows == 0 {
		var exists int64
		err := s.db.QueryRowContext(r.Context(), `SELECT id FROM access_code WHERE id = ?`, id).Scan(&exists)
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "code_not_found", "Code not found.")
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id})
}

type registerRequest struct {
	Code        string   `json:"code"`
	Name        string   `json:"name"`
	Password    string   `json:"password"`
	Hostname    string   `json:"hostname"`
	Fingerprint string   `json:"fingerprint"`
	Previous    []string `json:"previous"`
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	if !s.login.allow("register:" + clientIP(r)) {
		w.Header().Set("Retry-After", "60")
		writeError(w, http.StatusTooManyRequests, "too_many_attempts", "Too many attempts. Wait a minute.")
		return
	}
	var req registerRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	code := normalizeCode(req.Code)
	name := strings.TrimSpace(req.Name)
	if code == "" || name == "" || req.Password == "" {
		writeError(w, http.StatusBadRequest, "missing_fields", "Code, name and password are required.")
		return
	}
	if length := len([]rune(req.Password)); length < 4 || length > 200 {
		writeError(w, http.StatusBadRequest, "weak_password", "Password must be 4 to 200 characters.")
		return
	}
	if len([]rune(name)) > 80 {
		writeError(w, http.StatusBadRequest, "name_too_long", "Student name is too long.")
		return
	}

	state, err := s.readClassroom(r.Context())
	if err != nil {
		slog.Error("read classroom for register", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not read the classroom.")
		return
	}

	var (
		codeID    int64
		classID   int64
		className string
	)
	err = s.db.QueryRowContext(r.Context(),
		`SELECT ac.id, ac.class_id, c.name
		   FROM access_code ac JOIN class c ON c.id = ac.class_id
		  WHERE ac.code = ? AND ac.kind = 'enroll' AND ac.revoked_at IS NULL AND ac.expires_at > ?`,
		code, now(),
	).Scan(&codeID, &classID, &className)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusUnauthorized, "invalid_code", "Registration code is invalid or expired.")
		return
	}
	if err != nil {
		slog.Error("load registration code", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not verify the code.")
		return
	}
	if classID != state.Class.ID {
		writeError(w, http.StatusConflict, "wrong_class",
			"The code is for another class. Ask the teacher to switch the class.")
		return
	}

	machine, code, message, err := s.verifyMachine(r.Context(), req.Hostname, req.Fingerprint, req.Previous, clientIP(r))
	if err != nil {
		slog.Error("verify register machine", "error", err)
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
	if machine.Seat > state.SeatCount {
		writeError(w, http.StatusBadRequest, "invalid_seat", "That machine is not part of this classroom.")
		return
	}

	var alreadyUsed int64
	err = s.db.QueryRowContext(r.Context(),
		`SELECT id FROM registration_use WHERE code_id = ? AND seat_no = ?`,
		codeID, machine.Seat,
	).Scan(&alreadyUsed)
	if err == nil {
		writeError(w, http.StatusConflict, "code_used_on_machine",
			"This code has already been used on this machine. Ask the teacher for a new code.")
		return
	}
	if !errors.Is(err, sql.ErrNoRows) {
		slog.Error("check code use", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not check the registration code.")
		return
	}

	var occupiedBy string
	err = s.db.QueryRowContext(r.Context(),
		`SELECT name FROM student WHERE class_id = ? AND seat_no = ?`,
		classID, machine.Seat,
	).Scan(&occupiedBy)
	if err == nil {
		writeError(w, http.StatusConflict, "seat_registered",
			"This machine is already registered to "+occupiedBy+". Ask the teacher to reset it.")
		return
	}
	if !errors.Is(err, sql.ErrNoRows) {
		slog.Error("check seat registration", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not check the machine.")
		return
	}

	var existingID int64
	err = s.db.QueryRowContext(r.Context(),
		`SELECT id FROM student WHERE class_id = ? AND lower(name) = lower(?) LIMIT 1`,
		classID, name,
	).Scan(&existingID)
	if err == nil {
		writeError(w, http.StatusConflict, "name_taken", "That student name is already registered in this class.")
		return
	}
	if !errors.Is(err, sql.ErrNoRows) {
		slog.Error("check student name", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not check the student name.")
		return
	}

	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		slog.Error("hash student password", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not register the student.")
		return
	}
	loginTime := now()
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		slog.Error("registration tx", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not register this machine.")
		return
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(r.Context(),
		`INSERT INTO student(class_id, seat_no, student_no, name, password_hash, created_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		classID, machine.Seat, fmt.Sprintf("R%d-%02d", classID, machine.Seat), name, hash, loginTime,
	)
	if err != nil {
		slog.Error("insert registered student", "error", err)
		writeError(w, http.StatusConflict, "registration_conflict", "Could not register this machine.")
		return
	}
	studentID, _ := result.LastInsertId()
	if _, err := tx.ExecContext(r.Context(),
		`INSERT INTO registration_use(code_id, seat_no, student_id, used_at) VALUES (?, ?, ?, ?)`,
		codeID, machine.Seat, studentID, loginTime,
	); err != nil {
		slog.Error("insert code use", "error", err)
		writeError(w, http.StatusConflict, "code_used_on_machine",
			"This code has already been used on this machine. Ask the teacher for a new code.")
		return
	}
	if err := tx.Commit(); err != nil {
		slog.Error("commit registration", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not register this machine.")
		return
	}

	token := newToken()
	if err := s.createSession(r.Context(), session{
		TokenHash: hashToken(token),
		Role:      "student",
		StudentID: studentID,
		ClassID:   classID,
		SeatNo:    int64(machine.Seat),
		Machine:   machine.Label,
	}, loginTime); err != nil {
		slog.Error("create register session", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not start the session.")
		return
	}

	s.publish(r.Context(), "student.online", map[string]any{
		"class":       className,
		"classId":     classID,
		"studentId":   studentID,
		"studentName": name,
		"seat":        machine.Seat,
		"machine":     machine.Label,
		"loginTime":   loginTime,
		"occupiedBy":  name,
	})

	snapshot, err := s.snapshotFor(r.Context(), session{
		Role: "student", StudentID: studentID, ClassID: classID, SeatNo: int64(machine.Seat), Machine: machine.Label,
	})
	if err != nil {
		slog.Error("registered student snapshot", "error", err)
	}
	s.login.reset("register:" + clientIP(r))
	writeJSON(w, http.StatusOK, loginResponse{
		Token: token,
		Role:  "student",
		User: studentUser{
			ID:        studentID,
			Name:      name,
			ClassID:   classID,
			ClassName: className,
			Seat:      machine.Seat,
			Machine:   machine.Label,
			LoginTime: loginTime,
		},
		Classroom: snapshot,
	})
}

func newAccessCode() string {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		panic("crypto/rand unavailable: " + err.Error())
	}
	out := make([]byte, len(buf))
	for i, b := range buf {
		out[i] = codeAlphabet[int(b)%len(codeAlphabet)]
	}
	return string(out)
}

func normalizeCode(value string) string {
	value = strings.ToUpper(strings.TrimSpace(value))
	value = strings.ReplaceAll(value, "-", "")
	value = strings.ReplaceAll(value, " ", "")
	return value
}
