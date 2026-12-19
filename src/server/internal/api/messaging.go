package api

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const maxAttachmentBytes = 5 << 20

type messageInfo struct {
	ID             int64  `json:"id"`
	From           string `json:"from"`
	Body           string `json:"body"`
	AttachmentName string `json:"attachmentName,omitempty"`
	CreatedAt      string `json:"createdAt"`
	Read           bool   `json:"read"`
}

type messageThreadInfo struct {
	StudentID   int64  `json:"studentId"`
	StudentName string `json:"studentName"`
	Last        string `json:"last"`
	LastAt      string `json:"lastAt"`
	Unread      int    `json:"unread"`
	MutedUntil  string `json:"mutedUntil,omitempty"`
}

type sendMessageRequest struct {
	StudentID      int64  `json:"studentId"`
	Body           string `json:"body"`
	AttachmentName string `json:"attachmentName"`
	AttachmentData string `json:"attachmentData"`
}

type muteRequest struct {
	Minutes int    `json:"minutes"`
	Reason  string `json:"reason"`
}

type messageStudentRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type messageConversationResponse struct {
	Student    messageStudentRef `json:"student"`
	Messages   []messageInfo     `json:"messages"`
	MutedUntil string            `json:"mutedUntil"`
}

type messageThreadsResponse struct {
	Threads []messageThreadInfo `json:"threads"`
}

type messageNewEvent struct {
	ID        int64  `json:"id"`
	StudentID int64  `json:"studentId"`
	From      string `json:"from"`
}

type muteUpdatedEvent struct {
	StudentID int64  `json:"studentId"`
	Until     string `json:"until"`
}

type muteResponse struct {
	OK         bool   `json:"ok"`
	MutedUntil string `json:"mutedUntil"`
}

func (s *Server) mutedUntil(ctx context.Context, studentID int64) string {
	var until sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT until FROM mute WHERE student_id = ?`, studentID).Scan(&until)
	if err != nil || !until.Valid || until.String == "" {
		return ""
	}
	parsed, err := time.Parse(time.RFC3339, until.String)
	if err != nil || !parsed.After(time.Now().UTC()) {
		return ""
	}
	return until.String
}

func (s *Server) viewerClassID(ctx context.Context, sess session) int64 {
	if sess.Role == "student" {
		return s.sessionClassID(ctx, sess)
	}
	state, err := s.readClassroom(ctx)
	if err != nil {
		return 0
	}
	return state.Class.ID
}

func (s *Server) handleMessages(w http.ResponseWriter, r *http.Request, sess session) {
	if r.Method == http.MethodPost {
		s.sendMessage(w, r, sess)
		return
	}
	classID := s.viewerClassID(r.Context(), sess)
	var studentID int64
	if sess.Role == "student" {
		studentID = sess.StudentID
	} else {
		studentID, _ = strconv.ParseInt(r.URL.Query().Get("studentId"), 10, 64)
	}
	if sess.Role == "teacher" && studentID == 0 {
		s.listMessageThreads(w, r, classID)
		return
	}

	var (
		name   string
		status string
	)
	err := s.db.QueryRowContext(r.Context(),
		`SELECT name, status FROM student WHERE id = ? AND class_id = ?`, studentID, classID,
	).Scan(&name, &status)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "student_not_found", "Student not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load messages.")
		return
	}

	if sess.Role == "teacher" {
		_, _ = s.db.ExecContext(r.Context(),
			`UPDATE message SET read_at = ? WHERE student_id = ? AND sender_role = 'student' AND read_at IS NULL`,
			now(), studentID)
	} else {
		_, _ = s.db.ExecContext(r.Context(),
			`UPDATE message SET read_at = ? WHERE student_id = ? AND sender_role = 'teacher' AND read_at IS NULL`,
			now(), studentID)
	}

	rows, err := s.db.QueryContext(r.Context(),
		`SELECT id, sender_role, body, attachment_name, created_at, read_at FROM (
		   SELECT id, sender_role, body, attachment_name, created_at, read_at
		     FROM message WHERE student_id = ? ORDER BY id DESC LIMIT 500
		 ) ORDER BY id`, studentID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load messages.")
		return
	}
	defer rows.Close()
	list := make([]messageInfo, 0, 32)
	for rows.Next() {
		var (
			item   messageInfo
			readAt sql.NullString
		)
		if err := rows.Scan(&item.ID, &item.From, &item.Body, &item.AttachmentName, &item.CreatedAt, &readAt); err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not load messages.")
			return
		}
		item.Read = readAt.Valid
		list = append(list, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load messages.")
		return
	}
	writeJSON(w, http.StatusOK, messageConversationResponse{
		Student:    messageStudentRef{ID: studentID, Name: name},
		Messages:   list,
		MutedUntil: s.mutedUntil(r.Context(), studentID),
	})
}

func (s *Server) listMessageThreads(w http.ResponseWriter, r *http.Request, classID int64) {
	rows, err := s.db.QueryContext(r.Context(),
		`SELECT st.id, st.name,
		        COALESCE((SELECT m.body FROM message m WHERE m.student_id = st.id ORDER BY m.id DESC LIMIT 1), ''),
		        COALESCE((SELECT m.created_at FROM message m WHERE m.student_id = st.id ORDER BY m.id DESC LIMIT 1), ''),
		        (SELECT COUNT(*) FROM message m WHERE m.student_id = st.id AND m.sender_role = 'student' AND m.read_at IS NULL),
		        COALESCE((SELECT mu.until FROM mute mu WHERE mu.student_id = st.id), '')
		   FROM student st
		  WHERE st.class_id = ? AND st.status = 'active'
		  ORDER BY st.seat_no`, classID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load threads.")
		return
	}
	defer rows.Close()
	threads := make([]messageThreadInfo, 0, 60)
	for rows.Next() {
		var item messageThreadInfo
		if err := rows.Scan(&item.StudentID, &item.StudentName, &item.Last, &item.LastAt, &item.Unread, &item.MutedUntil); err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not load threads.")
			return
		}
		if item.MutedUntil != "" {
			if parsed, err := time.Parse(time.RFC3339, item.MutedUntil); err != nil || !parsed.After(time.Now().UTC()) {
				item.MutedUntil = ""
			}
		}
		threads = append(threads, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load threads.")
		return
	}
	writeJSON(w, http.StatusOK, messageThreadsResponse{Threads: threads})
}

func (s *Server) sendMessage(w http.ResponseWriter, r *http.Request, sess session) {
	var req sendMessageRequest
	if !decodeJSONLimit(w, r, &req, 8<<20) {
		return
	}
	body := strings.TrimSpace(req.Body)
	attachmentName := strings.TrimSpace(req.AttachmentName)
	var attachment []byte
	if req.AttachmentData != "" {
		decoded, err := base64.StdEncoding.DecodeString(req.AttachmentData)
		if err != nil || len(decoded) == 0 || len(decoded) > maxAttachmentBytes {
			writeError(w, http.StatusBadRequest, "invalid_attachment", "Attachment must be valid base64 under 5 MB.")
			return
		}
		attachment = decoded
		if attachmentName == "" {
			attachmentName = "attachment"
		}
	} else {
		attachmentName = ""
	}
	if len([]rune(attachmentName)) > 200 {
		writeError(w, http.StatusBadRequest, "invalid_attachment", "Attachment name is too long.")
		return
	}
	if body == "" && len(attachment) == 0 {
		writeError(w, http.StatusBadRequest, "empty_message", "Write a message or attach a file.")
		return
	}
	if len([]rune(body)) > 4000 {
		writeError(w, http.StatusBadRequest, "message_too_long", "Message is too long.")
		return
	}

	classID := s.viewerClassID(r.Context(), sess)
	var studentID int64
	if sess.Role == "student" {
		studentID = sess.StudentID
		if until := s.mutedUntil(r.Context(), studentID); until != "" {
			writeError(w, http.StatusForbidden, "muted", "You are muted until "+until+".")
			return
		}
	} else {
		studentID = req.StudentID
		if studentID == 0 {
			writeError(w, http.StatusBadRequest, "missing_student", "Choose a student.")
			return
		}
	}

	var exists int64
	err := s.db.QueryRowContext(r.Context(),
		`SELECT id FROM student WHERE id = ? AND class_id = ?`, studentID, classID,
	).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "student_not_found", "Student not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not send the message.")
		return
	}

	var senderID int64
	if sess.Role == "student" {
		senderID = sess.StudentID
	} else {
		senderID = sess.TeacherID
	}
	stamp := now()
	result, err := s.db.ExecContext(r.Context(),
		`INSERT INTO message(class_id, sender_role, sender_id, student_id, body, attachment_name, attachment_data, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		classID, sess.Role, senderID, studentID, body, attachmentName, attachment, stamp,
	)
	if err != nil {
		slog.Error("send message", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not send the message.")
		return
	}
	id, _ := result.LastInsertId()
	s.publish(r.Context(), "message.new", messageNewEvent{ID: id, StudentID: studentID, From: sess.Role})
	writeJSON(w, http.StatusOK, messageInfo{
		ID: id, From: sess.Role, Body: body, AttachmentName: attachmentName,
		CreatedAt: stamp, Read: false,
	})
}

func (s *Server) handleMessageAttachment(w http.ResponseWriter, r *http.Request, sess session) {
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_message", "Message id is invalid.")
		return
	}
	var (
		studentID int64
		name      string
		data      []byte
	)
	err := s.db.QueryRowContext(r.Context(),
		`SELECT student_id, attachment_name, attachment_data FROM message WHERE id = ?`, id,
	).Scan(&studentID, &name, &data)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "attachment_not_found", "Attachment not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the attachment.")
		return
	}
	if len(data) == 0 {
		writeError(w, http.StatusNotFound, "attachment_not_found", "Attachment not found.")
		return
	}
	if sess.Role == "student" && sess.StudentID != studentID {
		writeError(w, http.StatusNotFound, "attachment_not_found", "Attachment not found.")
		return
	}
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": name})
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", disposition)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleStudentMute(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_student", "Student id is invalid.")
		return
	}
	state, err := s.readClassroom(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not read the classroom.")
		return
	}
	var exists int64
	err = s.db.QueryRowContext(r.Context(),
		`SELECT id FROM student WHERE id = ? AND class_id = ?`, id, state.Class.ID,
	).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "student_not_found", "Student not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not update the mute.")
		return
	}

	if r.Method == http.MethodDelete {
		if _, err := s.db.ExecContext(r.Context(), `DELETE FROM mute WHERE student_id = ?`, id); err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not update the mute.")
			return
		}
		s.publish(r.Context(), "mute.updated", muteUpdatedEvent{StudentID: id, Until: ""})
		writeJSON(w, http.StatusOK, muteResponse{OK: true, MutedUntil: ""})
		return
	}

	var req muteRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Minutes < 1 || req.Minutes > 1440 {
		writeError(w, http.StatusBadRequest, "invalid_minutes", "Mute must be 1 to 1440 minutes.")
		return
	}
	until := time.Now().UTC().Add(time.Duration(req.Minutes) * time.Minute).Format(time.RFC3339)
	if _, err := s.db.ExecContext(r.Context(),
		`INSERT INTO mute(student_id, until, reason, created_by, created_at)
		 VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(student_id) DO UPDATE SET
		   until = excluded.until, reason = excluded.reason,
		   created_by = excluded.created_by, created_at = excluded.created_at`,
		id, until, strings.TrimSpace(req.Reason), sess.TeacherID, now(),
	); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not update the mute.")
		return
	}
	s.publish(r.Context(), "mute.updated", muteUpdatedEvent{StudentID: id, Until: until})
	writeJSON(w, http.StatusOK, muteResponse{OK: true, MutedUntil: until})
}
