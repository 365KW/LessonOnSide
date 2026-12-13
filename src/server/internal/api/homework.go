package api

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	defaultHomeworkMaxMB   = 10
	maxHomeworkMaxMB       = 100
	homeworkMaxSizeSetting = "homework_max_size_mb"
)

var errHomeworkFileTooLarge = errors.New("homework file too large")

type homeworkInfo struct {
	ID             int64  `json:"id"`
	ClassID        int64  `json:"classId"`
	Title          string `json:"title"`
	Status         string `json:"status"`
	CreatedAt      string `json:"createdAt"`
	UpdatedAt      string `json:"updatedAt"`
	SubmittedCount int    `json:"submittedCount"`
	StudentCount   int    `json:"studentCount"`
}

type homeworkSubmissionInfo struct {
	ID          int64  `json:"id"`
	HomeworkID  *int64 `json:"homeworkId,omitempty"`
	StudentID   int64  `json:"studentId"`
	StudentName string `json:"studentName,omitempty"`
	Seat        int    `json:"seat,omitempty"`
	Filename    string `json:"filename"`
	Size        int64  `json:"size"`
	Mime        string `json:"mime"`
	SubmittedAt string `json:"submittedAt"`
}

func (s *Server) homeworkMaxMB(ctx context.Context) int {
	value := s.readSetting(ctx, homeworkMaxSizeSetting, defaultHomeworkMaxMB)
	if value < 1 || value > maxHomeworkMaxMB {
		return defaultHomeworkMaxMB
	}
	return value
}

func (s *Server) loadHomework(ctx context.Context, id int64) (homeworkInfo, error) {
	var item homeworkInfo
	err := s.db.QueryRowContext(ctx,
		`SELECT id, class_id, title, status, created_at, updated_at
		   FROM homework WHERE id = ?`, id,
	).Scan(&item.ID, &item.ClassID, &item.Title, &item.Status,
		&item.CreatedAt, &item.UpdatedAt)
	return item, err
}

func (s *Server) classIDFromQuery(w http.ResponseWriter, r *http.Request, raw string) (int64, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		state, err := s.readClassroom(r.Context())
		if err != nil {
			slog.Error("read classroom for homework", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not read the classroom.")
			return 0, false
		}
		return state.Class.ID, true
	}
	parsed, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || parsed <= 0 {
		writeError(w, http.StatusBadRequest, "invalid_class", "Class id is invalid.")
		return 0, false
	}
	var exists int64
	err = s.db.QueryRowContext(r.Context(), `SELECT id FROM class WHERE id = ?`, parsed).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "class_not_found", "Class not found.")
		return 0, false
	}
	if err != nil {
		slog.Error("resolve class for homework", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the homework.")
		return 0, false
	}
	return parsed, true
}

func (s *Server) handleHomeworkList(w http.ResponseWriter, r *http.Request, sess session) {
	if sess.Role == "student" {
		s.listStudentHomework(w, r, sess)
		return
	}
	if !requireTeacher(w, sess) {
		return
	}
	classID, ok := s.classIDFromQuery(w, r, r.URL.Query().Get("classId"))
	if !ok {
		return
	}

	rows, err := s.db.QueryContext(r.Context(),
		`SELECT h.id, h.class_id, h.title, h.status, h.created_at, h.updated_at,
		        (SELECT COUNT(*) FROM homework_submission hs WHERE hs.homework_id = h.id),
		        (SELECT COUNT(*) FROM student st WHERE st.class_id = h.class_id)
		   FROM homework h
		  WHERE h.class_id = ?
		  ORDER BY h.id DESC`, classID,
	)
	if err != nil {
		slog.Error("list homework", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the homework.")
		return
	}
	defer rows.Close()

	list := make([]homeworkInfo, 0, 16)
	for rows.Next() {
		var item homeworkInfo
		if err := rows.Scan(&item.ID, &item.ClassID, &item.Title, &item.Status,
			&item.CreatedAt, &item.UpdatedAt, &item.SubmittedCount, &item.StudentCount); err != nil {
			slog.Error("scan homework", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the homework.")
			return
		}
		list = append(list, item)
	}
	if err := rows.Err(); err != nil {
		slog.Error("iterate homework", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the homework.")
		return
	}

	freeRows, err := s.db.QueryContext(r.Context(),
		`SELECT hs.id, hs.student_id, st.name, st.seat_no, hs.filename, hs.size, hs.mime, hs.submitted_at
		   FROM homework_submission hs JOIN student st ON st.id = hs.student_id
		  WHERE hs.homework_id IS NULL AND hs.class_id = ?
		  ORDER BY st.seat_no`, classID,
	)
	if err != nil {
		slog.Error("list free homework submissions", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the homework.")
		return
	}
	defer freeRows.Close()
	free := make([]homeworkSubmissionInfo, 0, 16)
	for freeRows.Next() {
		var item homeworkSubmissionInfo
		if err := freeRows.Scan(&item.ID, &item.StudentID, &item.StudentName, &item.Seat,
			&item.Filename, &item.Size, &item.Mime, &item.SubmittedAt); err != nil {
			slog.Error("scan free homework submission", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the homework.")
			return
		}
		free = append(free, item)
	}
	if err := freeRows.Err(); err != nil {
		slog.Error("iterate free homework submissions", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the homework.")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"homework":         list,
		"freeSubmissions":  free,
		"defaultMaxSizeMb": s.homeworkMaxMB(r.Context()),
	})
}

func (s *Server) listStudentHomework(w http.ResponseWriter, r *http.Request, sess session) {
	classID := s.sessionClassID(r.Context(), sess)
	if classID == 0 {
		writeError(w, http.StatusNotFound, "class_not_found", "Class not found.")
		return
	}
	rows, err := s.db.QueryContext(r.Context(),
		`SELECT h.id, h.class_id, h.title, h.status, h.created_at, h.updated_at,
		        hs.id, hs.filename, hs.size, hs.mime, hs.submitted_at
		   FROM homework h
		   LEFT JOIN homework_submission hs ON hs.homework_id = h.id AND hs.student_id = ?
		  WHERE h.class_id = ? AND (h.status = 'open' OR hs.id IS NOT NULL)
		  ORDER BY h.id DESC`, sess.StudentID, classID,
	)
	if err != nil {
		slog.Error("list student homework", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the homework.")
		return
	}
	defer rows.Close()

	list := make([]map[string]any, 0, 16)
	for rows.Next() {
		var (
			item      homeworkInfo
			subID     sql.NullInt64
			filename  sql.NullString
			size      sql.NullInt64
			mimeType  sql.NullString
			submitted sql.NullString
		)
		if err := rows.Scan(&item.ID, &item.ClassID, &item.Title, &item.Status,
			&item.CreatedAt, &item.UpdatedAt, &subID, &filename, &size, &mimeType, &submitted); err != nil {
			slog.Error("scan student homework", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the homework.")
			return
		}
		var submission *homeworkSubmissionInfo
		if subID.Valid {
			submission = &homeworkSubmissionInfo{
				ID: subID.Int64, StudentID: sess.StudentID, Filename: filename.String,
				Size: size.Int64, Mime: mimeType.String, SubmittedAt: submitted.String,
			}
		}
		list = append(list, map[string]any{
			"id": item.ID, "classId": item.ClassID, "title": item.Title,
			"status":    item.Status,
			"createdAt": item.CreatedAt, "updatedAt": item.UpdatedAt,
			"submitted": subID.Valid, "submission": submission,
		})
	}
	if err := rows.Err(); err != nil {
		slog.Error("iterate student homework", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the homework.")
		return
	}

	var free *homeworkSubmissionInfo
	var (
		freeID    int64
		filename  string
		size      int64
		mimeType  string
		submitted string
	)
	err = s.db.QueryRowContext(r.Context(),
		`SELECT id, filename, size, mime, submitted_at
		   FROM homework_submission
		  WHERE homework_id IS NULL AND class_id = ? AND student_id = ?`,
		classID, sess.StudentID,
	).Scan(&freeID, &filename, &size, &mimeType, &submitted)
	if err == nil {
		free = &homeworkSubmissionInfo{
			ID: freeID, StudentID: sess.StudentID, Filename: filename,
			Size: size, Mime: mimeType, SubmittedAt: submitted,
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		slog.Error("load free homework submission", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the homework.")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"homework":         list,
		"freeSubmission":   free,
		"defaultMaxSizeMb": s.homeworkMaxMB(r.Context()),
	})
}

func (s *Server) handleCreateHomework(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	var req struct {
		Title string `json:"title"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	title := strings.TrimSpace(req.Title)
	if title == "" || len([]rune(title)) > 200 {
		writeError(w, http.StatusBadRequest, "invalid_title", "Homework title must be 1 to 200 characters.")
		return
	}
	state, err := s.readClassroom(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not read the classroom.")
		return
	}
	stamp := now()
	result, err := s.db.ExecContext(r.Context(),
		`INSERT INTO homework(class_id, title, status, created_by, created_at, updated_at)
		 VALUES (?, ?, 'open', ?, ?, ?)`,
		state.Class.ID, title, sess.TeacherID, stamp, stamp,
	)
	if err != nil {
		slog.Error("create homework", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not create the homework.")
		return
	}
	id, _ := result.LastInsertId()
	s.publish(r.Context(), "homework.updated", map[string]any{
		"homeworkId": id, "classId": state.Class.ID, "action": "created",
	})
	item, err := s.loadHomework(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not create the homework.")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) handleUpdateHomework(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_homework", "Homework id is invalid.")
		return
	}
	var req struct {
		Title  *string `json:"title"`
		Status *string `json:"status"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	item, err := s.loadHomework(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "homework_not_found", "Homework not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not update the homework.")
		return
	}
	if req.Title != nil {
		title := strings.TrimSpace(*req.Title)
		if title == "" || len([]rune(title)) > 200 {
			writeError(w, http.StatusBadRequest, "invalid_title", "Homework title must be 1 to 200 characters.")
			return
		}
		item.Title = title
	}
	if req.Status != nil {
		status := strings.TrimSpace(*req.Status)
		if status != "open" && status != "closed" {
			writeError(w, http.StatusBadRequest, "invalid_status", "Homework status must be open or closed.")
			return
		}
		item.Status = status
	}
	if _, err := s.db.ExecContext(r.Context(),
		`UPDATE homework SET title = ?, status = ?, updated_at = ? WHERE id = ?`,
		item.Title, item.Status, now(), id,
	); err != nil {
		slog.Error("update homework", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not update the homework.")
		return
	}
	s.publish(r.Context(), "homework.updated", map[string]any{
		"homeworkId": id, "classId": item.ClassID, "action": "updated", "status": item.Status,
	})
	item, _ = s.loadHomework(r.Context(), id)
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) handleDeleteHomework(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_homework", "Homework id is invalid.")
		return
	}
	item, err := s.loadHomework(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "homework_not_found", "Homework not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not delete the homework.")
		return
	}

	rows, err := s.db.QueryContext(r.Context(),
		`SELECT stored_name FROM homework_submission WHERE homework_id = ?`, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not delete the homework.")
		return
	}
	stored := make([]string, 0, 16)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not delete the homework.")
			return
		}
		stored = append(stored, name)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not delete the homework.")
		return
	}

	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not delete the homework.")
		return
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(r.Context(),
		`DELETE FROM homework_submission WHERE homework_id = ?`, id); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not delete the homework.")
		return
	}
	if _, err := tx.ExecContext(r.Context(), `DELETE FROM homework WHERE id = ?`, id); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not delete the homework.")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not delete the homework.")
		return
	}
	for _, name := range stored {
		if path, ok := s.homeworkFilePath(name); ok {
			_ = os.Remove(path)
		}
	}
	s.publish(r.Context(), "homework.updated", map[string]any{
		"homeworkId": id, "classId": item.ClassID, "action": "deleted",
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id})
}

func (s *Server) handleHomeworkSubmissions(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_homework", "Homework id is invalid.")
		return
	}
	item, err := s.loadHomework(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "homework_not_found", "Homework not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the submissions.")
		return
	}

	rows, err := s.db.QueryContext(r.Context(),
		`SELECT st.id, st.name, st.seat_no,
		        hs.id, COALESCE(hs.filename, ''), COALESCE(hs.size, 0),
		        COALESCE(hs.mime, ''), COALESCE(hs.submitted_at, '')
		   FROM student st
		   LEFT JOIN homework_submission hs ON hs.homework_id = ? AND hs.student_id = st.id
		  WHERE st.class_id = ?
		  ORDER BY st.seat_no`, id, item.ClassID,
	)
	if err != nil {
		slog.Error("list homework submissions", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the submissions.")
		return
	}
	defer rows.Close()

	list := make([]map[string]any, 0, 60)
	for rows.Next() {
		var (
			studentID int64
			name      string
			seat      int
			subID     sql.NullInt64
			filename  string
			size      int64
			mimeType  string
			submitted string
		)
		if err := rows.Scan(&studentID, &name, &seat, &subID, &filename, &size, &mimeType, &submitted); err != nil {
			slog.Error("scan homework submission", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the submissions.")
			return
		}
		entry := map[string]any{
			"studentId": studentID, "studentName": name, "seat": seat,
			"submitted": subID.Valid,
		}
		if subID.Valid {
			entry["submissionId"] = subID.Int64
			entry["filename"] = filename
			entry["size"] = size
			entry["mime"] = mimeType
			entry["submittedAt"] = submitted
		}
		list = append(list, entry)
	}
	if err := rows.Err(); err != nil {
		slog.Error("iterate homework submissions", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the submissions.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"homework": item, "submissions": list})
}

func (s *Server) handleHomeworkSubmit(w http.ResponseWriter, r *http.Request, sess session) {
	if sess.Role != "student" {
		writeError(w, http.StatusForbidden, "forbidden", "Student account required.")
		return
	}

	var (
		homeworkID *int64
		classID    int64
		maxMB      int
		title      string
	)
	if raw := r.PathValue("id"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			writeError(w, http.StatusBadRequest, "invalid_homework", "Homework id is invalid.")
			return
		}
		item, err := s.loadHomework(r.Context(), id)
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "homework_not_found", "Homework not found.")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the homework.")
			return
		}
		if item.ClassID != s.sessionClassID(r.Context(), sess) {
			writeError(w, http.StatusNotFound, "homework_not_found", "Homework not found.")
			return
		}
		if item.Status != "open" {
			writeError(w, http.StatusConflict, "homework_closed", "This homework is closed.")
			return
		}
		homeworkID = &id
		classID = item.ClassID
		title = item.Title
	} else {
		classID = s.sessionClassID(r.Context(), sess)
		if classID == 0 {
			writeError(w, http.StatusNotFound, "class_not_found", "Class not found.")
			return
		}
	}
	maxMB = s.homeworkMaxMB(r.Context())

	limit := int64(maxMB) << 20
	r.Body = http.MaxBytesReader(w, r.Body, limit+(1<<20))
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "file_too_large", "The file is larger than the limit.")
			return
		}
		writeError(w, http.StatusBadRequest, "invalid_file", "Send one file in the file field.")
		return
	}
	defer r.MultipartForm.RemoveAll()

	files := r.MultipartForm.File["file"]
	if len(files) != 1 {
		writeError(w, http.StatusBadRequest, "invalid_file", "Send exactly one file.")
		return
	}
	header := files[0]
	if header.Size > limit {
		writeError(w, http.StatusRequestEntityTooLarge, "file_too_large", "The file is larger than the limit.")
		return
	}
	filename := cleanHomeworkFilename(header.Filename)
	stored, mimeType, size, err := s.storeHomeworkFile(header, limit)
	if errors.Is(err, errHomeworkFileTooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, "file_too_large", "The file is larger than the limit.")
		return
	}
	if err != nil {
		slog.Error("store homework file", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not save the file.")
		return
	}

	submissionID, oldStored, err := s.saveHomeworkSubmission(r.Context(), homeworkID, classID, sess.StudentID,
		filename, stored, size, mimeType)
	if err != nil {
		if path, ok := s.homeworkFilePath(stored); ok {
			_ = os.Remove(path)
		}
		slog.Error("save homework submission", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not save the submission.")
		return
	}
	if oldStored != "" && oldStored != stored {
		if path, ok := s.homeworkFilePath(oldStored); ok {
			_ = os.Remove(path)
		}
	}

	payload := map[string]any{
		"homeworkId": 0, "classId": classID, "studentId": sess.StudentID, "action": "submitted",
	}
	if homeworkID != nil {
		payload["homeworkId"] = *homeworkID
	}
	if title != "" {
		payload["title"] = title
	}
	s.publish(r.Context(), "homework.updated", payload)

	writeJSON(w, http.StatusOK, homeworkSubmissionInfo{
		ID: submissionID, HomeworkID: homeworkID, StudentID: sess.StudentID,
		Filename: filename, Size: size, Mime: mimeType, SubmittedAt: now(),
	})
}

func (s *Server) saveHomeworkSubmission(ctx context.Context, homeworkID *int64, classID, studentID int64,
	filename, stored string, size int64, mimeType string) (int64, string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, "", err
	}
	defer tx.Rollback()

	var (
		existingID     int64
		existingStored string
	)
	if homeworkID != nil {
		err = tx.QueryRowContext(ctx,
			`SELECT id, stored_name FROM homework_submission WHERE homework_id = ? AND student_id = ?`,
			*homeworkID, studentID,
		).Scan(&existingID, &existingStored)
	} else {
		err = tx.QueryRowContext(ctx,
			`SELECT id, stored_name FROM homework_submission
			  WHERE homework_id IS NULL AND class_id = ? AND student_id = ?`,
			classID, studentID,
		).Scan(&existingID, &existingStored)
	}
	stamp := now()
	if err == nil {
		if _, err := tx.ExecContext(ctx,
			`UPDATE homework_submission
			    SET class_id = ?, filename = ?, stored_name = ?, size = ?, mime = ?, submitted_at = ?
			  WHERE id = ?`,
			classID, filename, stored, size, mimeType, stamp, existingID,
		); err != nil {
			return 0, "", err
		}
	} else if errors.Is(err, sql.ErrNoRows) {
		var homeworkValue any
		if homeworkID != nil {
			homeworkValue = *homeworkID
		}
		result, err := tx.ExecContext(ctx,
			`INSERT INTO homework_submission(homework_id, class_id, student_id, filename, stored_name, size, mime, submitted_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			homeworkValue, classID, studentID, filename, stored, size, mimeType, stamp,
		)
		if err != nil {
			return 0, "", err
		}
		existingID, _ = result.LastInsertId()
		existingStored = ""
	} else {
		return 0, "", err
	}
	if err := tx.Commit(); err != nil {
		return 0, "", err
	}
	return existingID, existingStored, nil
}

func (s *Server) handleHomeworkFile(w http.ResponseWriter, r *http.Request, sess session) {
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_submission", "Submission id is invalid.")
		return
	}
	var (
		studentID int64
		filename  string
		stored    string
		mimeType  string
	)
	err := s.db.QueryRowContext(r.Context(),
		`SELECT student_id, filename, stored_name, mime FROM homework_submission WHERE id = ?`, id,
	).Scan(&studentID, &filename, &stored, &mimeType)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "submission_not_found", "Submission not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the submission.")
		return
	}
	if sess.Role == "student" && sess.StudentID != studentID {
		writeError(w, http.StatusNotFound, "submission_not_found", "Submission not found.")
		return
	}
	if sess.Role != "student" && !requireTeacher(w, sess) {
		return
	}
	path, ok := s.homeworkFilePath(stored)
	if !ok {
		writeError(w, http.StatusNotFound, "submission_not_found", "Submission not found.")
		return
	}
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		writeError(w, http.StatusNotFound, "submission_not_found", "Submission not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the file.")
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the file.")
		return
	}
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}
	w.Header().Set("Content-Type", mimeType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
	http.ServeContent(w, r, filename, info.ModTime(), file)
}

func cleanHomeworkFilename(name string) string {
	clean := strings.TrimSpace(strings.ReplaceAll(name, "\\", "/"))
	clean = filepath.Base(clean)
	clean = strings.TrimSpace(clean)
	if clean == "" || clean == "." || clean == ".." {
		clean = "file"
	}
	runes := []rune(clean)
	if len(runes) > 200 {
		clean = string(runes[:200])
	}
	return clean
}

func homeworkStoredName(original string) string {
	ext := strings.ToLower(filepath.Ext(filepath.Base(original)))
	safe := len(ext) >= 2 && len(ext) <= 12
	if safe {
		for _, r := range ext[1:] {
			if !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')) {
				safe = false
				break
			}
		}
	}
	if !safe {
		ext = ""
	}
	random := make([]byte, 12)
	if _, err := rand.Read(random); err != nil {
		return fmt.Sprintf("%d%s", time.Now().UTC().UnixNano(), ext)
	}
	return fmt.Sprintf("%d-%s%s", time.Now().UTC().UnixNano(), hex.EncodeToString(random), ext)
}

func (s *Server) homeworkFilePath(stored string) (string, bool) {
	if stored == "" || stored != filepath.Base(stored) ||
		strings.ContainsAny(stored, `/\`) || stored == "." || stored == ".." {
		return "", false
	}
	return filepath.Join(s.homeworkDir, stored), true
}

func (s *Server) storeHomeworkFile(header *multipart.FileHeader, limit int64) (string, string, int64, error) {
	if err := os.MkdirAll(s.homeworkDir, 0o755); err != nil {
		return "", "", 0, err
	}
	src, err := header.Open()
	if err != nil {
		return "", "", 0, err
	}
	defer src.Close()

	stored := homeworkStoredName(header.Filename)
	path, ok := s.homeworkFilePath(stored)
	if !ok {
		return "", "", 0, errors.New("invalid stored file name")
	}
	dst, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", "", 0, err
	}
	written, copyErr := io.Copy(dst, io.LimitReader(src, limit+1))
	closeErr := dst.Close()
	if copyErr != nil {
		_ = os.Remove(path)
		return "", "", 0, copyErr
	}
	if closeErr != nil {
		_ = os.Remove(path)
		return "", "", 0, closeErr
	}
	if written > limit {
		_ = os.Remove(path)
		return "", "", 0, errHomeworkFileTooLarge
	}
	mimeType := strings.TrimSpace(header.Header.Get("Content-Type"))
	if mimeType == "" {
		mimeType = mime.TypeByExtension(filepath.Ext(header.Filename))
	}
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}
	return stored, mimeType, written, nil
}
