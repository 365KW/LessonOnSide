package api

import (
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
)

type createClassRequest struct {
	Name  string `json:"name"`
	Grade string `json:"grade"`
	Room  string `json:"room"`
}

type updateClassRequest struct {
	Name  *string `json:"name"`
	Grade *string `json:"grade"`
	Room  *string `json:"room"`
}

type classCreatedEvent struct {
	ClassesChanged bool   `json:"classesChanged"`
	ClassName      string `json:"className"`
}

type classUpdatedEvent struct {
	ClassID   int64  `json:"classId"`
	ClassName string `json:"className"`
}

func (s *Server) handleCreateClass(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	var req createClassRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len([]rune(name)) > 80 {
		writeError(w, http.StatusBadRequest, "invalid_name", "Class name must be 1 to 80 characters.")
		return
	}
	grade := strings.TrimSpace(req.Grade)
	room := strings.TrimSpace(req.Room)

	var existing int64
	err := s.db.QueryRowContext(r.Context(),
		`SELECT id FROM class WHERE lower(name) = lower(?)`, name,
	).Scan(&existing)
	if err == nil {
		writeError(w, http.StatusConflict, "class_exists", "A class with that name already exists.")
		return
	}
	if !errors.Is(err, sql.ErrNoRows) {
		slog.Error("check class name", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not create the class.")
		return
	}

	result, err := s.db.ExecContext(r.Context(),
		`INSERT INTO class(grade, name, room, created_at) VALUES (?, ?, ?, ?)`,
		grade, name, room, now(),
	)
	if err != nil {
		slog.Error("create class", "error", err)
		writeError(w, http.StatusConflict, "class_exists", "A class with that name already exists.")
		return
	}
	id, _ := result.LastInsertId()
	s.publish(r.Context(), "classroom.updated", classCreatedEvent{
		ClassesChanged: true,
		ClassName:      name,
	})
	writeJSON(w, http.StatusOK, classInfo{
		ID:    id,
		Grade: grade,
		Name:  name,
		Room:  room,
	})
}

func (s *Server) handleUpdateClass(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid_class", "Class id is invalid.")
		return
	}
	var req updateClassRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	var current classInfo
	err = s.db.QueryRowContext(r.Context(),
		`SELECT id, grade, name, room FROM class WHERE id = ?`, id,
	).Scan(&current.ID, &current.Grade, &current.Name, &current.Room)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "class_not_found", "Class not found.")
		return
	}
	if err != nil {
		slog.Error("load class", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not update the class.")
		return
	}

	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" || len([]rune(name)) > 80 {
			writeError(w, http.StatusBadRequest, "invalid_name", "Class name must be 1 to 80 characters.")
			return
		}
		var other int64
		err := s.db.QueryRowContext(r.Context(),
			`SELECT id FROM class WHERE lower(name) = lower(?) AND id <> ?`, name, id,
		).Scan(&other)
		if err == nil {
			writeError(w, http.StatusConflict, "class_exists", "A class with that name already exists.")
			return
		}
		if !errors.Is(err, sql.ErrNoRows) {
			slog.Error("check class name", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not update the class.")
			return
		}
		current.Name = name
	}
	if req.Grade != nil {
		current.Grade = strings.TrimSpace(*req.Grade)
	}
	if req.Room != nil {
		current.Room = strings.TrimSpace(*req.Room)
	}

	if _, err := s.db.ExecContext(r.Context(),
		`UPDATE class SET grade = ?, name = ?, room = ? WHERE id = ?`,
		current.Grade, current.Name, current.Room, id,
	); err != nil {
		slog.Error("update class", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not update the class.")
		return
	}

	s.publish(r.Context(), "classroom.updated", classUpdatedEvent{
		ClassID:   id,
		ClassName: current.Name,
	})
	writeJSON(w, http.StatusOK, current)
}
