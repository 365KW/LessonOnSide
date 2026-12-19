package api

import (
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type studentRosterItem struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Seat       int    `json:"seat"`
	Machine    string `json:"machine"`
	Hostname   string `json:"hostname"`
	Points     int    `json:"points"`
	Status     string `json:"status"`
	LastSeenAt string `json:"lastSeenAt"`
	CreatedAt  string `json:"createdAt"`
}

type studentsResponse struct {
	Students []studentRosterItem `json:"students"`
}

type studentUpdatedEvent struct {
	StudentID   int64  `json:"studentId"`
	StudentName string `json:"studentName"`
	Seat        int    `json:"seat"`
}

type studentUpdateResponse struct {
	OK      bool              `json:"ok"`
	Student studentRosterItem `json:"student"`
}

func (s *Server) handleStudents(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	state, err := s.readClassroom(r.Context())
	if err != nil {
		slog.Error("read classroom for students", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not read the classroom.")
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
			slog.Error("resolve class for students", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the student list.")
			return
		}
		classID = parsed
	}
	rows, err := s.db.QueryContext(r.Context(),
		`SELECT st.id, st.name, st.seat_no, COALESCE(m.label, ''), COALESCE(mi.hostname, ''),
		        st.points, st.status, COALESCE(st.last_seen_at, ''), st.created_at
		   FROM student st
		   LEFT JOIN machine m ON m.seat_no = st.seat_no
		   LEFT JOIN machine_identity mi ON mi.seat_no = st.seat_no
		  WHERE st.class_id = ?
		  ORDER BY st.seat_no`,
		classID,
	)
	if err != nil {
		slog.Error("list students", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the student list.")
		return
	}
	defer rows.Close()

	students := make([]studentRosterItem, 0, 60)
	for rows.Next() {
		var item studentRosterItem
		if err := rows.Scan(&item.ID, &item.Name, &item.Seat, &item.Machine, &item.Hostname,
			&item.Points, &item.Status, &item.LastSeenAt, &item.CreatedAt); err != nil {
			slog.Error("scan student", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the student list.")
			return
		}
		students = append(students, item)
	}
	if err := rows.Err(); err != nil {
		slog.Error("iterate students", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the student list.")
		return
	}
	writeJSON(w, http.StatusOK, studentsResponse{Students: students})
}

func (s *Server) handleUpdateStudent(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid_student", "Student id is invalid.")
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len([]rune(name)) > 80 {
		writeError(w, http.StatusBadRequest, "invalid_name", "Student name must be 1 to 80 characters.")
		return
	}

	state, err := s.readClassroom(r.Context())
	if err != nil {
		slog.Error("read classroom for student update", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not read the classroom.")
		return
	}

	var (
		classID int64
		seat    int
	)
	err = s.db.QueryRowContext(r.Context(),
		`SELECT class_id, seat_no FROM student WHERE id = ?`, id,
	).Scan(&classID, &seat)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && classID != state.Class.ID) {
		writeError(w, http.StatusNotFound, "student_not_found", "Student is not in the current class.")
		return
	}
	if err != nil {
		slog.Error("load student", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not update the student.")
		return
	}

	var existing int64
	err = s.db.QueryRowContext(r.Context(),
		`SELECT id FROM student WHERE class_id = ? AND lower(name) = lower(?) AND id <> ? LIMIT 1`,
		classID, name, id,
	).Scan(&existing)
	if err == nil {
		writeError(w, http.StatusConflict, "name_taken", "That student name is already registered in this class.")
		return
	}
	if !errors.Is(err, sql.ErrNoRows) {
		slog.Error("check student name", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not update the student.")
		return
	}

	if _, err := s.db.ExecContext(r.Context(),
		`UPDATE student SET name = ? WHERE id = ?`, name, id,
	); err != nil {
		slog.Error("update student name", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not update the student.")
		return
	}

	s.publish(r.Context(), "student.updated", studentUpdatedEvent{
		StudentID:   id,
		StudentName: name,
		Seat:        seat,
	})
	writeJSON(w, http.StatusOK, studentUpdateResponse{
		OK:      true,
		Student: studentRosterItem{ID: id, Name: name, Seat: seat},
	})
}

type studentHistoryStudent struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Seat       int    `json:"seat"`
	ClassID    int64  `json:"classId"`
	ClassName  string `json:"className"`
	Points     int    `json:"points"`
	Status     string `json:"status"`
	LastSeenAt string `json:"lastSeenAt"`
	CreatedAt  string `json:"createdAt"`
}

type studentHistorySession struct {
	Machine    string `json:"machine"`
	LoginTime  string `json:"loginTime"`
	LastSeenAt string `json:"lastSeenAt"`
}

type studentHistoryMute struct {
	Until  string `json:"until"`
	Reason string `json:"reason"`
}

type studentHistoryGuide struct {
	Title       string `json:"title"`
	AssignedAt  string `json:"assignedAt"`
	Completed   bool   `json:"completed"`
	SubmittedAt string `json:"submittedAt"`
}

type studentHistoryQuiz struct {
	Title       string `json:"title"`
	AssignedAt  string `json:"assignedAt"`
	Score       *int   `json:"score"`
	SubmittedAt string `json:"submittedAt"`
}

type studentHistoryTyping struct {
	Title       string  `json:"title"`
	Wpm         float64 `json:"wpm"`
	Correct     int     `json:"correct"`
	Errors      int     `json:"errors"`
	ElapsedMs   int     `json:"elapsedMs"`
	SubmittedAt string  `json:"submittedAt"`
}

type studentHistoryResponse struct {
	Student studentHistoryStudent  `json:"student"`
	Session *studentHistorySession `json:"session"`
	Mute    *studentHistoryMute    `json:"mute"`
	Guides  []studentHistoryGuide  `json:"guides"`
	Quizzes []studentHistoryQuiz   `json:"quizzes"`
	Typing  []studentHistoryTyping `json:"typing"`
}

func (s *Server) handleStudentHistory(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid_student", "Student id is invalid.")
		return
	}

	var student studentHistoryStudent
	err = s.db.QueryRowContext(r.Context(),
		`SELECT st.id, st.name, st.seat_no, st.class_id, c.name, st.points, st.status,
		        COALESCE(st.last_seen_at, ''), st.created_at
		   FROM student st JOIN class c ON c.id = st.class_id
		  WHERE st.id = ?`, id,
	).Scan(&student.ID, &student.Name, &student.Seat, &student.ClassID, &student.ClassName,
		&student.Points, &student.Status, &student.LastSeenAt, &student.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "student_not_found", "Student not found.")
		return
	}
	if err != nil {
		slog.Error("load student history", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the student history.")
		return
	}

	var currentSession *studentHistorySession
	var machine, loginTime, lastSeenAt string
	err = s.db.QueryRowContext(r.Context(),
		`SELECT machine_label, created_at, last_seen_at
		   FROM session
		  WHERE student_id = ? AND role = 'student'
		  ORDER BY last_seen_at DESC LIMIT 1`, id,
	).Scan(&machine, &loginTime, &lastSeenAt)
	if err == nil {
		currentSession = &studentHistorySession{Machine: machine, LoginTime: loginTime, LastSeenAt: lastSeenAt}
	} else if !errors.Is(err, sql.ErrNoRows) {
		slog.Error("load student session", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the student history.")
		return
	}

	var currentMute *studentHistoryMute
	var until sql.NullString
	var reason string
	err = s.db.QueryRowContext(r.Context(),
		`SELECT until, reason FROM mute WHERE student_id = ?`, id,
	).Scan(&until, &reason)
	if err == nil {
		if until.Valid && until.String != "" {
			if parsed, parseErr := time.Parse(time.RFC3339, until.String); parseErr == nil && parsed.After(time.Now().UTC()) {
				currentMute = &studentHistoryMute{Until: until.String, Reason: reason}
			}
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		slog.Error("load student mute", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the student history.")
		return
	}

	guides := make([]studentHistoryGuide, 0)
	guideRows, err := s.db.QueryContext(r.Context(),
		`SELECT ga.title, ga.assigned_at, COALESCE(gp.completed, 0), COALESCE(gp.submitted_at, '')
		   FROM guide_assignment ga
		   LEFT JOIN guide_progress gp ON gp.assignment_id = ga.id AND gp.student_id = ?
		  WHERE ga.student_id = ? OR (ga.student_id IS NULL AND ga.class_id = ?)
		  ORDER BY ga.assigned_at DESC LIMIT 50`,
		id, id, student.ClassID,
	)
	if err != nil {
		slog.Error("load guide history", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the student history.")
		return
	}
	for guideRows.Next() {
		var (
			item      studentHistoryGuide
			completed int
		)
		if err := guideRows.Scan(&item.Title, &item.AssignedAt, &completed, &item.SubmittedAt); err != nil {
			guideRows.Close()
			slog.Error("scan guide history", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the student history.")
			return
		}
		item.Completed = completed != 0
		guides = append(guides, item)
	}
	guideRows.Close()
	if err := guideRows.Err(); err != nil {
		slog.Error("iterate guide history", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the student history.")
		return
	}

	quizzes := make([]studentHistoryQuiz, 0)
	quizRows, err := s.db.QueryContext(r.Context(),
		`SELECT qa.title, qa.assigned_at, qr.score, COALESCE(qr.submitted_at, '')
		   FROM quiz_assignment qa
		   LEFT JOIN quiz_result qr ON qr.assignment_id = qa.id AND qr.student_id = ?
		  WHERE qa.student_id = ? OR (qa.student_id IS NULL AND qa.class_id = ?)
		  ORDER BY qa.assigned_at DESC LIMIT 50`,
		id, id, student.ClassID,
	)
	if err != nil {
		slog.Error("load quiz history", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the student history.")
		return
	}
	for quizRows.Next() {
		var (
			item  studentHistoryQuiz
			score sql.NullInt64
		)
		if err := quizRows.Scan(&item.Title, &item.AssignedAt, &score, &item.SubmittedAt); err != nil {
			quizRows.Close()
			slog.Error("scan quiz history", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the student history.")
			return
		}
		if score.Valid {
			value := int(score.Int64)
			item.Score = &value
		}
		quizzes = append(quizzes, item)
	}
	quizRows.Close()
	if err := quizRows.Err(); err != nil {
		slog.Error("iterate quiz history", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the student history.")
		return
	}

	typing := make([]studentHistoryTyping, 0)
	typingRows, err := s.db.QueryContext(r.Context(),
		`SELECT ts.title, tr.wpm, tr.correct, tr.errors, tr.elapsed_ms, tr.submitted_at
		   FROM typing_result tr JOIN typing_session ts ON ts.id = tr.session_id
		  WHERE tr.student_id = ?
		  ORDER BY tr.submitted_at DESC LIMIT 50`, id,
	)
	if err != nil {
		slog.Error("load typing history", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the student history.")
		return
	}
	for typingRows.Next() {
		var item studentHistoryTyping
		if err := typingRows.Scan(&item.Title, &item.Wpm, &item.Correct, &item.Errors,
			&item.ElapsedMs, &item.SubmittedAt); err != nil {
			typingRows.Close()
			slog.Error("scan typing history", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the student history.")
			return
		}
		typing = append(typing, item)
	}
	typingRows.Close()
	if err := typingRows.Err(); err != nil {
		slog.Error("iterate typing history", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the student history.")
		return
	}

	writeJSON(w, http.StatusOK, studentHistoryResponse{
		Student: student,
		Session: currentSession,
		Mute:    currentMute,
		Guides:  guides,
		Quizzes: quizzes,
		Typing:  typing,
	})
}
