package api

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
)

type classInfo struct {
	ID       int64            `json:"id"`
	Grade    string           `json:"grade"`
	Name     string           `json:"name"`
	Room     string           `json:"room"`
	Students map[int64]string `json:"students,omitempty"`
	Status   map[int64]string `json:"status,omitempty"`
}

type seatInfo struct {
	Seat                 int    `json:"seat"`
	Machine              string `json:"machine"`
	Hostname             string `json:"hostname,omitempty"`
	Fingerprint          string `json:"fingerprint,omitempty"`
	FingerprintUpdatedAt string `json:"fingerprintUpdatedAt,omitempty"`
	SignedIn             bool   `json:"signedIn"`
	StudentID            int64  `json:"studentId,omitempty"`
	StudentName          string `json:"studentName,omitempty"`
	LoginTime            string `json:"loginTime,omitempty"`
}

type presenceInfo struct {
	ClassID     int64  `json:"classId"`
	ClassName   string `json:"className"`
	StudentID   int64  `json:"studentId"`
	StudentName string `json:"studentName"`
	Seat        int    `json:"seat"`
	Machine     string `json:"machine"`
	LoginTime   string `json:"loginTime"`
	OccupiedBy  string `json:"occupiedBy"`
}

type classroomSnapshot struct {
	Class              classInfo               `json:"class"`
	SeatCount          int                     `json:"seatCount"`
	SeatColumns        int                     `json:"seatColumns"`
	SeatRows           int                     `json:"seatRows"`
	LessonTopic        string                  `json:"lessonTopic"`
	LessonActive       bool                    `json:"lessonActive"`
	LessonStartedAt    string                  `json:"lessonStartedAt,omitempty"`
	UpdatedAt          string                  `json:"updatedAt"`
	Classes            []classInfo             `json:"classes,omitempty"`
	Seats              []seatInfo              `json:"seats,omitempty"`
	Presence           []presenceInfo          `json:"presence,omitempty"`
	Self               *seatInfo               `json:"self,omitempty"`
	EnrollmentRequests []enrollmentRequestInfo `json:"enrollmentRequests,omitempty"`
}

type classroomState struct {
	Class           classInfo
	SeatCount       int
	SeatColumns     int
	SeatRows        int
	LessonTopic     string
	LessonActive    bool
	LessonStartedAt string
	UpdatedAt       string
}

func (s *Server) readSetting(ctx context.Context, key string, fallback int) int {
	var value string
	if err := s.db.QueryRowContext(ctx,
		`SELECT value FROM app_setting WHERE key = ?`, key).Scan(&value); err != nil {
		return fallback
	}
	n, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return n
}

func (s *Server) readStringSetting(ctx context.Context, key string) string {
	var value string
	if err := s.db.QueryRowContext(ctx,
		`SELECT value FROM app_setting WHERE key = ?`, key).Scan(&value); err != nil {
		return ""
	}
	return value
}

func (s *Server) writeStringSetting(ctx context.Context, key, value string) error {
	if value == "" {
		_, err := s.db.ExecContext(ctx, `DELETE FROM app_setting WHERE key = ?`, key)
		return err
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO app_setting(key, value) VALUES (?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

func (s *Server) readSettings(ctx context.Context) map[string]string {
	rows, err := s.db.QueryContext(ctx, `SELECT key, value FROM app_setting`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	settings := make(map[string]string, 8)
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			continue
		}
		settings[key] = value
	}
	return settings
}

func settingInt(settings map[string]string, key string, fallback, min, max int) int {
	raw, ok := settings[key]
	if !ok {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < min || n > max {
		return fallback
	}
	return n
}

func (s *Server) readSeatCount(ctx context.Context) int {
	n := s.readSeatRows(ctx) * s.readSeatColumns(ctx)
	if n < 1 || n > 60 {
		return 60
	}
	return n
}

func (s *Server) readSeatColumns(ctx context.Context) int {
	n := s.readSetting(ctx, "seat_columns", 10)
	if n < 1 || n > 20 {
		return 10
	}
	return n
}

func (s *Server) readSeatRows(ctx context.Context) int {
	n := s.readSetting(ctx, "seat_rows", 6)
	if n < 1 || n > 30 {
		return 6
	}
	return n
}

func (s *Server) readClassroom(ctx context.Context) (classroomState, error) {
	var st classroomState
	err := s.db.QueryRowContext(ctx,
		`SELECT c.id, c.grade, c.name, c.room,
		        cs.lesson_topic, cs.lesson_active, cs.updated_at
		   FROM classroom_state cs JOIN class c ON c.id = cs.class_id
		  WHERE cs.id = 1`,
	).Scan(&st.Class.ID, &st.Class.Grade, &st.Class.Name, &st.Class.Room,
		&st.LessonTopic, &st.LessonActive, &st.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		err = s.db.QueryRowContext(ctx,
			`SELECT id, grade, name, room FROM class ORDER BY id LIMIT 1`,
		).Scan(&st.Class.ID, &st.Class.Grade, &st.Class.Name, &st.Class.Room)
		if err != nil {
			return st, err
		}
		st.UpdatedAt = now()
		_, err = s.db.ExecContext(ctx,
			`INSERT INTO classroom_state(id, class_id, lesson_topic, lesson_active, updated_at)
			 VALUES (1, ?, '', 0, ?)`, st.Class.ID, st.UpdatedAt,
		)
	}
	settings := s.readSettings(ctx)
	st.SeatColumns = settingInt(settings, "seat_columns", 10, 1, 20)
	st.SeatRows = settingInt(settings, "seat_rows", 6, 1, 30)
	st.SeatCount = st.SeatRows * st.SeatColumns
	if st.SeatCount < 1 || st.SeatCount > 60 {
		st.SeatCount = 60
	}
	st.LessonStartedAt = settings["lesson_started_at"]
	return st, err
}

func (s *Server) snapshotFor(ctx context.Context, viewer session) (*classroomSnapshot, error) {
	st, err := s.readClassroom(ctx)
	if err != nil {
		return nil, err
	}
	snap := &classroomSnapshot{
		Class:           st.Class,
		SeatCount:       st.SeatCount,
		SeatColumns:     st.SeatColumns,
		SeatRows:        st.SeatRows,
		LessonTopic:     st.LessonTopic,
		LessonActive:    st.LessonActive,
		LessonStartedAt: st.LessonStartedAt,
		UpdatedAt:       st.UpdatedAt,
	}

	if viewer.Role == "teacher" {
		classes, err := s.listClasses(ctx)
		if err != nil {
			return nil, err
		}
		snap.Classes = classes
		for _, c := range classes {
			if c.ID == st.Class.ID {
				snap.Class = c
				break
			}
		}

		presence, err := s.listPresence(ctx, st.Class.ID)
		if err != nil {
			return nil, err
		}
		snap.Presence = presence
		bySeat := make(map[int]presenceInfo, len(presence))
		for _, p := range presence {
			bySeat[p.Seat] = p
		}

		seats, err := s.listSeats(ctx, st.SeatCount, bySeat)
		if err != nil {
			return nil, err
		}
		snap.Seats = seats
		requests, err := s.listEnrollmentRequests(ctx)
		if err != nil {
			return nil, err
		}
		snap.EnrollmentRequests = requests
		return snap, nil
	}

	self, err := s.studentSeat(ctx, viewer.StudentID)
	if err != nil {
		return nil, err
	}
	snap.Self = self
	return snap, nil
}

func (s *Server) listClasses(ctx context.Context) ([]classInfo, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, grade, name, room FROM class ORDER BY id`)
	if err != nil {
		return nil, err
	}

	classes := make([]classInfo, 0, 4)
	index := make(map[int64]int, 4)
	for rows.Next() {
		var c classInfo
		if err := rows.Scan(&c.ID, &c.Grade, &c.Name, &c.Room); err != nil {
			rows.Close()
			return nil, err
		}
		index[c.ID] = len(classes)
		classes = append(classes, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	roster, err := s.db.QueryContext(ctx,
		`SELECT class_id, id, name, status FROM student ORDER BY class_id, seat_no`)
	if err != nil {
		return nil, err
	}
	defer roster.Close()
	for roster.Next() {
		var (
			classID int64
			id      int64
			name    string
			status  string
		)
		if err := roster.Scan(&classID, &id, &name, &status); err != nil {
			return nil, err
		}
		pos, ok := index[classID]
		if !ok {
			continue
		}
		if classes[pos].Students == nil {
			classes[pos].Students = make(map[int64]string)
			classes[pos].Status = make(map[int64]string)
		}
		classes[pos].Students[id] = name
		classes[pos].Status[id] = status
	}
	return classes, roster.Err()
}

func (s *Server) listPresence(ctx context.Context, classID int64) ([]presenceInfo, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT se.class_id, c.name, st.id, st.name, se.seat_no,
		        COALESCE(m.label, se.machine_label), se.created_at
		   FROM session se
		   JOIN student st ON st.id = se.student_id
		   JOIN class c ON c.id = se.class_id
		   LEFT JOIN machine m ON m.seat_no = se.seat_no
		  WHERE se.role = 'student' AND se.class_id = ?
		    AND (se.expires_at IS NULL OR se.expires_at > ?)
		  ORDER BY se.seat_no`,
		classID, now(),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	presence := make([]presenceInfo, 0, 60)
	for rows.Next() {
		var p presenceInfo
		if err := rows.Scan(&p.ClassID, &p.ClassName, &p.StudentID, &p.StudentName,
			&p.Seat, &p.Machine, &p.LoginTime); err != nil {
			return nil, err
		}
		p.OccupiedBy = p.StudentName
		presence = append(presence, p)
	}
	return presence, rows.Err()
}

func (s *Server) listSeats(ctx context.Context, seatCount int, presence map[int]presenceInfo) ([]seatInfo, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT m.seat_no, m.label,
		        COALESCE(mi.hostname, ''), COALESCE(mi.fingerprint, ''), COALESCE(mi.fingerprint_updated_at, '')
		   FROM machine m LEFT JOIN machine_identity mi ON mi.seat_no = m.seat_no
		  ORDER BY m.seat_no`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	limit := seatCount
	if limit <= 0 {
		limit = 60
	}
	seats := make([]seatInfo, 0, limit)
	for rows.Next() {
		var (
			seat        int
			machine     string
			hostname    string
			fingerprint string
			updatedAt   string
		)
		if err := rows.Scan(&seat, &machine, &hostname, &fingerprint, &updatedAt); err != nil {
			return nil, err
		}
		if seat > limit {
			continue
		}
		info := seatInfo{
			Seat:                 seat,
			Machine:              machine,
			Hostname:             hostname,
			Fingerprint:          fingerprint,
			FingerprintUpdatedAt: updatedAt,
		}
		if p, ok := presence[seat]; ok {
			info.SignedIn = true
			info.StudentID = p.StudentID
			info.StudentName = p.StudentName
			info.LoginTime = p.LoginTime
		}
		seats = append(seats, info)
	}
	return seats, rows.Err()
}

func (s *Server) studentSeat(ctx context.Context, studentID int64) (*seatInfo, error) {
	var (
		seat    int
		machine string
		name    string
		logged  string
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT COALESCE(se.seat_no, st.seat_no), COALESCE(se.machine_label, m.label, ''), st.name, COALESCE(se.created_at, '')
		   FROM student st
		   LEFT JOIN machine m ON m.seat_no = st.seat_no
		   LEFT JOIN session se ON se.student_id = st.id AND se.role = 'student'
		  WHERE st.id = ?`, studentID,
	).Scan(&seat, &machine, &name, &logged)
	if err != nil {
		return nil, err
	}
	info := &seatInfo{Seat: seat, Machine: machine}
	if logged != "" {
		info.SignedIn = true
		info.StudentID = studentID
		info.StudentName = name
		info.LoginTime = logged
	}
	return info, nil
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	state, err := s.readClassroom(r.Context())
	if err != nil {
		slog.Error("classroom status", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not read the classroom.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"class": map[string]any{
			"id":   state.Class.ID,
			"name": state.Class.Name,
		},
		"lessonActive": state.LessonActive,
	})
}

func (s *Server) handleClassroom(w http.ResponseWriter, r *http.Request, sess session) {
	snap, err := s.snapshotFor(r.Context(), sess)
	if err != nil {
		slog.Error("classroom snapshot", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the classroom.")
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

type updateClassroomRequest struct {
	ClassID     *int64  `json:"classId"`
	ClassName   *string `json:"className"`
	LessonTopic *string `json:"lessonTopic"`
	SeatColumns *int    `json:"seatColumns"`
	SeatRows    *int    `json:"seatRows"`
}

func (s *Server) handleUpdateClassroom(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	var req updateClassroomRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	st, err := s.readClassroom(r.Context())
	if err != nil {
		slog.Error("read classroom", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not read the classroom.")
		return
	}

	next := st.Class
	classChanged := false
	if req.ClassID != nil || req.ClassName != nil {
		var (
			id   int64
			name string
		)
		switch {
		case req.ClassName != nil:
			name = strings.TrimSpace(*req.ClassName)
			err = s.db.QueryRowContext(r.Context(),
				`SELECT id, name FROM class WHERE lower(name) = lower(?)`, name).Scan(&id, &name)
		case req.ClassID != nil:
			id = *req.ClassID
			err = s.db.QueryRowContext(r.Context(),
				`SELECT id, name FROM class WHERE id = ?`, id).Scan(&id, &name)
		}
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "class_not_found", "Class not found.")
			return
		}
		if err != nil {
			slog.Error("resolve class", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not switch the class.")
			return
		}
		if id != st.Class.ID {
			next = classInfo{ID: id, Name: name}
			classChanged = true
		}
	}
	if req.LessonTopic != nil {
		st.LessonTopic = strings.TrimSpace(*req.LessonTopic)
	}
	if req.SeatColumns != nil && (*req.SeatColumns < 1 || *req.SeatColumns > 20) {
		writeError(w, http.StatusBadRequest, "invalid_seat_columns", "Seat columns must be between 1 and 20.")
		return
	}
	if req.SeatRows != nil && (*req.SeatRows < 1 || *req.SeatRows > 30) {
		writeError(w, http.StatusBadRequest, "invalid_seat_rows", "Seat rows must be between 1 and 30.")
		return
	}
	layoutChanged := req.SeatRows != nil || req.SeatColumns != nil
	nextRows, nextColumns := st.SeatRows, st.SeatColumns
	if req.SeatRows != nil {
		nextRows = *req.SeatRows
	}
	if req.SeatColumns != nil {
		nextColumns = *req.SeatColumns
	}
	nextSeatCount := st.SeatCount
	if layoutChanged {
		if nextRows*nextColumns > 60 {
			writeError(w, http.StatusBadRequest, "invalid_seat_layout", "The seat layout cannot have more than 60 seats.")
			return
		}
		nextSeatCount = nextRows * nextColumns
	}
	if nextSeatCount < st.SeatCount {
		var seated int
		if err := s.db.QueryRowContext(r.Context(),
			`SELECT COUNT(*) FROM student WHERE seat_no > ?`, nextSeatCount).Scan(&seated); err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not save the seat count.")
			return
		}
		if seated > 0 {
			writeError(w, http.StatusConflict, "seat_in_use",
				"Students still sit on the removed seats. Move them to another class or seat first.")
			return
		}
	}

	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not save the classroom.")
		return
	}
	defer tx.Rollback()

	if classChanged {
		// A different class always starts closed; old student sessions
		// must sign in again against the new class roster.
		if _, err := tx.ExecContext(r.Context(), `DELETE FROM session WHERE role = 'student'`); err != nil {
			slog.Error("clear student sessions", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not switch the class.")
			return
		}
		if _, err := tx.ExecContext(r.Context(),
			`DELETE FROM app_setting WHERE key = 'lesson_started_at'`); err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not switch the class.")
			return
		}
		st.LessonActive = false
	}
	saveSetting := func(key string, value int) error {
		_, err := tx.ExecContext(r.Context(),
			`INSERT INTO app_setting(key, value) VALUES (?, ?)
			 ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, strconv.Itoa(value))
		return err
	}
	if req.SeatColumns != nil {
		if err := saveSetting("seat_columns", *req.SeatColumns); err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not save the seat layout.")
			return
		}
		st.SeatColumns = *req.SeatColumns
	}
	if req.SeatRows != nil {
		if err := saveSetting("seat_rows", *req.SeatRows); err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not save the seat layout.")
			return
		}
		st.SeatRows = *req.SeatRows
	}
	if layoutChanged {
		st.SeatCount = nextSeatCount
	}

	if _, err := tx.ExecContext(r.Context(),
		`UPDATE classroom_state SET class_id = ?, lesson_topic = ?, lesson_active = ?, updated_at = ? WHERE id = 1`,
		next.ID, st.LessonTopic, boolInt(st.LessonActive), now(),
	); err != nil {
		slog.Error("update classroom", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not save the classroom.")
		return
	}
	if err := tx.Commit(); err != nil {
		slog.Error("commit classroom", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not save the classroom.")
		return
	}
	if classChanged {
		s.endLiveActivities(r.Context(), st.Class.ID)
	}

	s.publish(r.Context(), "classroom.updated", map[string]any{
		"classId":      next.ID,
		"className":    next.Name,
		"lessonTopic":  st.LessonTopic,
		"lessonActive": st.LessonActive,
		"seatCount":    st.SeatCount,
		"seatColumns":  st.SeatColumns,
		"seatRows":     st.SeatRows,
	})
	s.respondClassroom(w, r, sess)
}

func (s *Server) handleStartLesson(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	s.setLessonActive(w, r, sess, true)
}

func (s *Server) handleEndLesson(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	s.setLessonActive(w, r, sess, false)
}

func (s *Server) setLessonActive(w http.ResponseWriter, r *http.Request, sess session, active bool) {
	st, err := s.readClassroom(r.Context())
	if err != nil {
		slog.Error("read classroom", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not read the classroom.")
		return
	}
	if st.LessonActive != active {
		if active {
			if err := s.writeStringSetting(r.Context(), "lesson_started_at", now()); err != nil {
				slog.Error("save lesson start", "error", err)
				writeError(w, http.StatusInternalServerError, "internal_error", "Could not change the lesson state.")
				return
			}
		} else if err := s.writeStringSetting(r.Context(), "lesson_started_at", ""); err != nil {
			slog.Error("clear lesson start", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not change the lesson state.")
			return
		}
		if _, err := s.db.ExecContext(r.Context(),
			`UPDATE classroom_state SET lesson_active = ?, updated_at = ? WHERE id = 1`,
			boolInt(active), now(),
		); err != nil {
			slog.Error("set lesson active", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not change the lesson state.")
			return
		}
		if !active {
			s.endLiveActivities(r.Context(), st.Class.ID)
		}
		typeName := "lesson.ended"
		if active {
			typeName = "lesson.started"
		}
		s.publish(r.Context(), typeName, map[string]any{
			"classId":     st.Class.ID,
			"className":   st.Class.Name,
			"lessonTopic": st.LessonTopic,
		})
	}
	s.respondClassroom(w, r, sess)
}

func (s *Server) respondClassroom(w http.ResponseWriter, r *http.Request, sess session) {
	snap, err := s.snapshotFor(r.Context(), sess)
	if err != nil {
		slog.Error("classroom snapshot", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the classroom.")
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) endLiveActivities(ctx context.Context, classID int64) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id FROM quick_response WHERE class_id = ? AND status = 'live'`, classID)
	if err == nil {
		var ids []int64
		for rows.Next() {
			var id int64
			if rows.Scan(&id) == nil {
				ids = append(ids, id)
			}
		}
		rows.Close()
		for _, id := range ids {
			s.finishQuickResponse(ctx, id)
		}
	}
	s.endLiveTyping(ctx, classID)
}

func requireTeacher(w http.ResponseWriter, sess session) bool {
	if sess.Role != "teacher" {
		writeError(w, http.StatusForbidden, "forbidden", "Teacher account required.")
		return false
	}
	return true
}

func (s *Server) requireLessonActive(w http.ResponseWriter, r *http.Request) bool {
	state, err := s.readClassroom(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not read the classroom.")
		return false
	}
	if !state.LessonActive {
		writeError(w, http.StatusConflict, "lesson_inactive", "The lesson is not open.")
		return false
	}
	return true
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
