package api

import (
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
)

type moveStudentRequest struct {
	ClassID int64 `json:"classId"`
	Seat    int   `json:"seat"`
}

type studentMovedEvent struct {
	StudentID int64 `json:"studentId"`
	ClassID   int64 `json:"classId"`
	Seat      int   `json:"seat"`
}

type studentUpdatedResponse struct {
	OK      bool  `json:"ok"`
	ID      int64 `json:"id"`
	ClassID int64 `json:"classId"`
	Seat    int   `json:"seat"`
}

type releasedStudentOfflineEvent struct {
	ClassID     int64  `json:"classId"`
	StudentID   int64  `json:"studentId"`
	StudentName string `json:"studentName"`
	Seat        int    `json:"seat"`
}

type studentRemovedEvent struct {
	StudentID int64 `json:"studentId"`
}

type classesChangedEvent struct {
	ClassesChanged bool `json:"classesChanged"`
}

type classDeletedResponse struct {
	OK      bool  `json:"ok"`
	ID      int64 `json:"id"`
	MovedTo int64 `json:"movedTo"`
}

type exportClassRow struct {
	ID    int64  `json:"id"`
	Grade string `json:"grade"`
	Name  string `json:"name"`
	Room  string `json:"room"`
}

type exportStudentRow struct {
	ID        int64  `json:"id"`
	ClassID   int64  `json:"class_id"`
	SeatNo    int    `json:"seat_no"`
	StudentNo string `json:"student_no"`
	Name      string `json:"name"`
	Points    int    `json:"points"`
	Status    string `json:"status"`
}

type exportContentRow struct {
	ID      int64  `json:"id"`
	Title   string `json:"title"`
	Status  string `json:"status"`
	Version int    `json:"version"`
}

func (s *Server) handleStudentPlacement(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_student", "Student id is invalid.")
		return
	}
	var req moveStudentRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if limit := s.readSeatCount(r.Context()); req.Seat < 1 || req.Seat > limit {
		writeError(w, http.StatusBadRequest, "invalid_seat", "Seat must be between 1 and "+strconv.Itoa(limit)+".")
		return
	}
	var currentClass int64
	err := s.db.QueryRowContext(r.Context(), `SELECT class_id FROM student WHERE id = ?`, id).Scan(&currentClass)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "student_not_found", "Student not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not move the student.")
		return
	}
	var target int64
	err = s.db.QueryRowContext(r.Context(), `SELECT id FROM class WHERE id = ?`, req.ClassID).Scan(&target)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "class_not_found", "Class not found.")
		return
	}
	var taken int64
	_ = s.db.QueryRowContext(r.Context(),
		`SELECT id FROM student WHERE class_id = ? AND seat_no = ? AND id <> ?`,
		req.ClassID, req.Seat, id).Scan(&taken)
	if taken != 0 {
		writeError(w, http.StatusConflict, "seat_taken", "That seat is already taken.")
		return
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not move the student.")
		return
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(r.Context(),
		`UPDATE student SET class_id = ?, seat_no = ? WHERE id = ?`, req.ClassID, req.Seat, id,
	); err != nil {
		writeError(w, http.StatusConflict, "seat_taken", "That seat is already taken.")
		return
	}
	for _, statement := range []string{
		`UPDATE guide_assignment SET class_id = ? WHERE student_id = ?`,
		`UPDATE quiz_assignment SET class_id = ? WHERE student_id = ?`,
		`UPDATE message SET class_id = ? WHERE student_id = ?`,
		`UPDATE homework_submission SET class_id = ? WHERE student_id = ? AND homework_id IS NULL`,
	} {
		if _, err := tx.ExecContext(r.Context(), statement, req.ClassID, id); err != nil {
			slog.Error("move student records", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not move the student.")
			return
		}
	}
	if _, err := tx.ExecContext(r.Context(), `DELETE FROM session WHERE student_id = ?`, id); err != nil {
		slog.Error("clear moved student session", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not move the student.")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not move the student.")
		return
	}
	s.publish(r.Context(), "student.updated", studentMovedEvent{StudentID: id, ClassID: req.ClassID, Seat: req.Seat})
	writeJSON(w, http.StatusOK, studentUpdatedResponse{OK: true, ID: id, ClassID: req.ClassID, Seat: req.Seat})
}

func (s *Server) handleReleaseStudentSession(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_student", "Student id is invalid.")
		return
	}
	var (
		name    string
		seat    int
		classID int64
	)
	err := s.db.QueryRowContext(r.Context(),
		`SELECT name, seat_no, class_id FROM student WHERE id = ?`, id,
	).Scan(&name, &seat, &classID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "student_not_found", "Student not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not release the machine.")
		return
	}
	state, err := s.readClassroom(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not read the classroom.")
		return
	}
	if classID != state.Class.ID {
		writeError(w, http.StatusNotFound, "student_not_found", "Student is not in the current class.")
		return
	}
	if _, err := s.db.ExecContext(r.Context(),
		`DELETE FROM session WHERE role = 'student' AND student_id = ?`, id); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not release the machine.")
		return
	}
	s.publish(r.Context(), "student.offline", releasedStudentOfflineEvent{
		ClassID: classID, StudentID: id, StudentName: name, Seat: seat,
	})
	s.respondClassroom(w, r, sess)
}

func (s *Server) handleDeleteStudent(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_student", "Student id is invalid.")
		return
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not delete the student.")
		return
	}
	defer tx.Rollback()
	statements := []string{
		`DELETE FROM guide_progress WHERE student_id = ?`,
		`DELETE FROM guide_assignment WHERE student_id = ?`,
		`DELETE FROM quiz_result WHERE student_id = ?`,
		`DELETE FROM quiz_assignment WHERE student_id = ?`,
		`DELETE FROM message WHERE student_id = ?`,
		`DELETE FROM mute WHERE student_id = ?`,
		`DELETE FROM registration_use WHERE student_id = ?`,
		`DELETE FROM typing_result WHERE student_id = ?`,
		`DELETE FROM quick_answer WHERE student_id = ?`,
		`DELETE FROM homework_submission WHERE student_id = ?`,
		`DELETE FROM session WHERE student_id = ?`,
	}
	for _, statement := range statements {
		if _, err := tx.ExecContext(r.Context(), statement, id); err != nil {
			slog.Error("delete student dependents", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not delete the student.")
			return
		}
	}
	result, err := tx.ExecContext(r.Context(), `DELETE FROM student WHERE id = ?`, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not delete the student.")
		return
	}
	if rows, _ := result.RowsAffected(); rows == 0 {
		writeError(w, http.StatusNotFound, "student_not_found", "Student not found.")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not delete the student.")
		return
	}
	s.publish(r.Context(), "student.removed", studentRemovedEvent{StudentID: id})
	writeJSON(w, http.StatusOK, okIDResponse{OK: true, ID: id})
}

func (s *Server) handleDeleteClass(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_class", "Class id is invalid.")
		return
	}
	state, err := s.readClassroom(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not read the classroom.")
		return
	}
	if id == state.Class.ID {
		writeError(w, http.StatusConflict, "current_class", "Switch to another class before deleting this one.")
		return
	}
	moveTo, _ := pathIDQuery(r, "moveTo")
	if moveTo == id {
		writeError(w, http.StatusBadRequest, "invalid_target", "Choose a different class.")
		return
	}
	if moveTo != 0 {
		var exists int64
		err := s.db.QueryRowContext(r.Context(), `SELECT id FROM class WHERE id = ?`, moveTo).Scan(&exists)
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "class_not_found", "Target class not found.")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not delete the class.")
			return
		}
	}

	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not delete the class.")
		return
	}
	defer tx.Rollback()

	if moveTo != 0 {
		var conflicts int
		if err := tx.QueryRowContext(r.Context(),
			`SELECT COUNT(*) FROM student a JOIN student b
			   ON b.class_id = ? AND b.seat_no = a.seat_no
			  WHERE a.class_id = ?`, moveTo, id).Scan(&conflicts); err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not delete the class.")
			return
		}
		if conflicts > 0 {
			writeError(w, http.StatusConflict, "seat_conflict", "The target class already uses those seats.")
			return
		}
		for _, statement := range []string{
			`UPDATE student SET class_id = ? WHERE class_id = ?`,
			`UPDATE guide_assignment SET class_id = ? WHERE class_id = ?`,
			`UPDATE quiz_assignment SET class_id = ? WHERE class_id = ?`,
			`UPDATE message SET class_id = ? WHERE class_id = ?`,
			`UPDATE typing_session SET class_id = ? WHERE class_id = ?`,
			`UPDATE quick_response SET class_id = ? WHERE class_id = ?`,
			`UPDATE homework SET class_id = ? WHERE class_id = ?`,
			`UPDATE homework_submission SET class_id = ? WHERE class_id = ?`,
		} {
			if _, err := tx.ExecContext(r.Context(), statement, moveTo, id); err != nil {
				slog.Error("move class records", "error", err)
				writeError(w, http.StatusInternalServerError, "internal_error", "Could not delete the class.")
				return
			}
		}
		if _, err := tx.ExecContext(r.Context(), `DELETE FROM session WHERE class_id = ?`, id); err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not delete the class.")
			return
		}
		for _, statement := range []string{
			`DELETE FROM registration_use WHERE code_id IN (SELECT id FROM access_code WHERE class_id = ?)`,
			`DELETE FROM access_code WHERE class_id = ?`,
		} {
			if _, err := tx.ExecContext(r.Context(), statement, id); err != nil {
				writeError(w, http.StatusInternalServerError, "internal_error", "Could not delete the class.")
				return
			}
		}
	} else {
		var references int
		if err := tx.QueryRowContext(r.Context(),
			`SELECT (SELECT COUNT(*) FROM student WHERE class_id = ?) +
			        (SELECT COUNT(*) FROM guide_assignment WHERE class_id = ?) +
			        (SELECT COUNT(*) FROM quiz_assignment WHERE class_id = ?) +
			        (SELECT COUNT(*) FROM message WHERE class_id = ?) +
			        (SELECT COUNT(*) FROM typing_session WHERE class_id = ?) +
			        (SELECT COUNT(*) FROM quick_response WHERE class_id = ?) +
			        (SELECT COUNT(*) FROM homework WHERE class_id = ?) +
			        (SELECT COUNT(*) FROM homework_submission WHERE class_id = ?) +
			        (SELECT COUNT(*) FROM access_code WHERE class_id = ?) +
			        (SELECT COUNT(*) FROM session WHERE class_id = ?)`,
			id, id, id, id, id, id, id, id, id, id).Scan(&references); err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not delete the class.")
			return
		}
		if references > 0 {
			writeError(w, http.StatusConflict, "class_in_use", "This class still has students, sessions, codes or content history.")
			return
		}
	}
	if _, err := tx.ExecContext(r.Context(), `DELETE FROM class WHERE id = ?`, id); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not delete the class.")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not delete the class.")
		return
	}
	s.publish(r.Context(), "classroom.updated", classesChangedEvent{ClassesChanged: true})
	writeJSON(w, http.StatusOK, classDeletedResponse{OK: true, ID: id, MovedTo: moveTo})
}

func pathIDQuery(r *http.Request, name string) (int64, bool) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return 0, false
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	return value, err == nil && value > 0
}

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	type exportData struct {
		GeneratedAt string             `json:"generatedAt"`
		Classes     []exportClassRow   `json:"classes"`
		Students    []exportStudentRow `json:"students"`
		Guides      []exportContentRow `json:"guides"`
		Quizzes     []exportContentRow `json:"quizzes"`
	}
	dumpClasses := func() ([]exportClassRow, error) {
		rows, err := s.db.QueryContext(r.Context(), `SELECT id, grade, name, room FROM class ORDER BY id`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := make([]exportClassRow, 0, 16)
		for rows.Next() {
			var item exportClassRow
			if err := rows.Scan(&item.ID, &item.Grade, &item.Name, &item.Room); err != nil {
				return nil, err
			}
			out = append(out, item)
		}
		return out, rows.Err()
	}
	dumpStudents := func() ([]exportStudentRow, error) {
		rows, err := s.db.QueryContext(r.Context(),
			`SELECT id, class_id, seat_no, student_no, name, points, status FROM student ORDER BY class_id, seat_no`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := make([]exportStudentRow, 0, 16)
		for rows.Next() {
			var item exportStudentRow
			if err := rows.Scan(&item.ID, &item.ClassID, &item.SeatNo, &item.StudentNo,
				&item.Name, &item.Points, &item.Status); err != nil {
				return nil, err
			}
			out = append(out, item)
		}
		return out, rows.Err()
	}
	dumpContent := func(query string) ([]exportContentRow, error) {
		rows, err := s.db.QueryContext(r.Context(), query)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := make([]exportContentRow, 0, 16)
		for rows.Next() {
			var item exportContentRow
			if err := rows.Scan(&item.ID, &item.Title, &item.Status, &item.Version); err != nil {
				return nil, err
			}
			out = append(out, item)
		}
		return out, rows.Err()
	}
	classes, err := dumpClasses()
	if err != nil {
		slog.Error("export classes", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not export data.")
		return
	}
	students, err := dumpStudents()
	if err != nil {
		slog.Error("export students", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not export data.")
		return
	}
	guides, err := dumpContent(`SELECT id, title, status, version FROM guide ORDER BY id`)
	if err != nil {
		slog.Error("export guides", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not export data.")
		return
	}
	quizzes, err := dumpContent(`SELECT id, title, status, version FROM quiz ORDER BY id`)
	if err != nil {
		slog.Error("export quizzes", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not export data.")
		return
	}
	writeJSON(w, http.StatusOK, exportData{
		GeneratedAt: now(),
		Classes:     classes,
		Students:    students,
		Guides:      guides,
		Quizzes:     quizzes,
	})
}
