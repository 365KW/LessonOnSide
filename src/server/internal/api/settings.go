package api

import (
	"net/http"
	"strconv"
)

type appSettingsInfo struct {
	HomeworkMaxSizeMb int `json:"homeworkMaxSizeMb"`
}

func (s *Server) currentSettings(r *http.Request) appSettingsInfo {
	return appSettingsInfo{HomeworkMaxSizeMb: s.homeworkMaxMB(r.Context())}
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	writeJSON(w, http.StatusOK, s.currentSettings(r))
}

func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	var req struct {
		HomeworkMaxSizeMb *int `json:"homeworkMaxSizeMb"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.HomeworkMaxSizeMb != nil {
		if *req.HomeworkMaxSizeMb < 1 || *req.HomeworkMaxSizeMb > maxHomeworkMaxMB {
			writeError(w, http.StatusBadRequest, "invalid_max_size", "File size limit must be between 1 and 100 MB.")
			return
		}
		if err := s.writeStringSetting(r.Context(), homeworkMaxSizeSetting, strconv.Itoa(*req.HomeworkMaxSizeMb)); err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not save the settings.")
			return
		}
	}
	s.publish(r.Context(), "settings.updated", map[string]any{
		"homeworkMaxSizeMb": s.homeworkMaxMB(r.Context()),
	})
	writeJSON(w, http.StatusOK, s.currentSettings(r))
}
