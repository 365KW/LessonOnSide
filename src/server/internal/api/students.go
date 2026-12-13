package api

import (
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
)

type studentRosterItem struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Seat      int    `json:"seat"`
	Machine   string `json:"machine"`
	Hostname  string `json:"hostname"`
	CreatedAt string `json:"createdAt"`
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
	rows, err := s.db.QueryContext(r.Context(),
		`SELECT st.id, st.name, st.seat_no, COALESCE(m.label, ''), COALESCE(mi.hostname, ''), st.created_at
		   FROM student st
		   LEFT JOIN machine m ON m.seat_no = st.seat_no
		   LEFT JOIN machine_identity mi ON mi.seat_no = st.seat_no
		  WHERE st.class_id = ?
		  ORDER BY st.seat_no`,
		state.Class.ID,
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
		if err := rows.Scan(&item.ID, &item.Name, &item.Seat, &item.Machine, &item.Hostname, &item.CreatedAt); err != nil {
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
	writeJSON(w, http.StatusOK, map[string]any{"students": students})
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

	s.publish(r.Context(), "student.updated", map[string]any{
		"studentId":   id,
		"studentName": name,
		"seat":        seat,
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"student": studentRosterItem{ID: id, Name: name, Seat: seat},
	})
}
