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

type enrollmentRequestInfo struct {
	ID          int64  `json:"id"`
	Hostname    string `json:"hostname"`
	Fingerprint string `json:"fingerprint"`
	IP          string `json:"ip"`
	CreatedAt   string `json:"createdAt"`
}

type enrollmentRequestBody struct {
	Hostname    string `json:"hostname"`
	Fingerprint string `json:"fingerprint"`
}

type approveEnrollmentRequest struct {
	Seat int `json:"seat"`
}

type enrollmentRequestedEvent struct {
	ID       int64  `json:"id"`
	Hostname string `json:"hostname"`
}

type enrollmentRequestedResponse struct {
	ID     int64  `json:"id"`
	Status string `json:"status"`
}

type enrollmentApprovedMachineEvent struct {
	Seat               int    `json:"seat"`
	Hostname           string `json:"hostname"`
	FingerprintChanged bool   `json:"fingerprintChanged"`
}

type enrollmentResolvedEvent struct {
	ID     int64  `json:"id"`
	Status string `json:"status"`
	Seat   int    `json:"seat,omitempty"`
}

func (s *Server) handleEnrollmentRequest(w http.ResponseWriter, r *http.Request) {
	if !s.login.allow("enroll:" + clientIP(r)) {
		w.Header().Set("Retry-After", "60")
		writeError(w, http.StatusTooManyRequests, "too_many_attempts", "Too many requests. Wait a minute.")
		return
	}
	var req enrollmentRequestBody
	if !decodeJSON(w, r, &req) {
		return
	}
	hostname := strings.TrimSpace(req.Hostname)
	fingerprint := strings.ToLower(strings.TrimSpace(req.Fingerprint))
	if hostname == "" || fingerprint == "" {
		writeError(w, http.StatusBadRequest, "missing_machine",
			"Computer name and fingerprint are required.")
		return
	}
	if len([]rune(hostname)) > 100 || len(fingerprint) > 128 {
		writeError(w, http.StatusBadRequest, "invalid_machine", "Computer identity is invalid.")
		return
	}

	var id int64
	err := s.db.QueryRowContext(r.Context(),
		`SELECT id FROM enrollment_request WHERE fingerprint = ? AND status = 'pending'`,
		fingerprint,
	).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		result, err := s.db.ExecContext(r.Context(),
			`INSERT INTO enrollment_request(hostname, fingerprint, ip, created_at)
			 VALUES (?, ?, ?, ?)`,
			hostname, fingerprint, clientIP(r), now(),
		)
		if err != nil {
			slog.Error("create enrollment request", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not send the request.")
			return
		}
		id, _ = result.LastInsertId()
		s.publish(r.Context(), "enrollment.requested", enrollmentRequestedEvent{
			ID:       id,
			Hostname: hostname,
		})
	} else if err != nil {
		slog.Error("find enrollment request", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not send the request.")
		return
	}
	writeJSON(w, http.StatusOK, enrollmentRequestedResponse{ID: id, Status: "pending"})
}

func (s *Server) listEnrollmentRequests(ctx context.Context) ([]enrollmentRequestInfo, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, hostname, fingerprint, ip, created_at
		   FROM enrollment_request WHERE status = 'pending' ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]enrollmentRequestInfo, 0, 8)
	for rows.Next() {
		var item enrollmentRequestInfo
		if err := rows.Scan(&item.ID, &item.Hostname, &item.Fingerprint, &item.IP, &item.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

func (s *Server) handleApproveEnrollment(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid_request", "Request id is invalid.")
		return
	}
	var req approveEnrollmentRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if limit := s.readSeatCount(r.Context()); req.Seat < 1 || req.Seat > limit {
		writeError(w, http.StatusBadRequest, "invalid_seat", "Seat must be between 1 and "+strconv.Itoa(limit)+".")
		return
	}
	if err := s.ensureSeatRows(r.Context(), req.Seat); err != nil {
		slog.Error("ensure seat rows", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not approve the request.")
		return
	}

	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		slog.Error("approve enrollment tx", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not approve the request.")
		return
	}
	defer tx.Rollback()

	var (
		hostname    string
		fingerprint string
		ip          string
		status      string
	)
	err = tx.QueryRowContext(r.Context(),
		`SELECT hostname, fingerprint, ip, status FROM enrollment_request WHERE id = ?`, id,
	).Scan(&hostname, &fingerprint, &ip, &status)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "request_not_found", "Request not found.")
		return
	}
	if err != nil {
		slog.Error("load enrollment request", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not approve the request.")
		return
	}
	if status != "pending" {
		writeError(w, http.StatusConflict, "request_resolved", "This request was already handled.")
		return
	}

	stamp := now()
	if _, err := tx.ExecContext(r.Context(),
		`UPDATE machine_identity SET hostname = ''
		  WHERE lower(hostname) = lower(?) AND hostname <> '' AND seat_no <> ?`,
		hostname, req.Seat,
	); err != nil {
		slog.Error("clear duplicate hostname", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not approve the request.")
		return
	}
	if _, err := tx.ExecContext(r.Context(),
		`UPDATE machine_identity SET fingerprint = NULL, fingerprint_updated_at = NULL
		  WHERE fingerprint = ? AND seat_no <> ?`,
		fingerprint, req.Seat,
	); err != nil {
		slog.Error("clear duplicate fingerprint", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not approve the request.")
		return
	}
	if _, err := tx.ExecContext(r.Context(),
		`UPDATE machine_identity
		    SET hostname = ?, fingerprint = ?, fingerprint_updated_at = ?,
		        enrolled_at = COALESCE(enrolled_at, ?), last_ip = ?
		  WHERE seat_no = ?`,
		hostname, fingerprint, stamp, stamp, ip, req.Seat,
	); err != nil {
		slog.Error("map approved machine", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not approve the request.")
		return
	}
	if _, err := tx.ExecContext(r.Context(),
		`UPDATE enrollment_request
		    SET status = 'approved', seat_no = ?, resolved_at = ?, resolved_by = ?
		  WHERE id = ?`,
		req.Seat, stamp, sess.TeacherID, id,
	); err != nil {
		slog.Error("resolve enrollment request", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not approve the request.")
		return
	}
	if err := tx.Commit(); err != nil {
		slog.Error("approve enrollment commit", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not approve the request.")
		return
	}

	s.publish(r.Context(), "machine.updated", enrollmentApprovedMachineEvent{
		Seat: req.Seat, Hostname: hostname, FingerprintChanged: true,
	})
	s.publish(r.Context(), "enrollment.resolved", enrollmentResolvedEvent{
		ID: id, Status: "approved", Seat: req.Seat,
	})
	writeJSON(w, http.StatusOK, machineIdentityInfo{
		Seat:                 req.Seat,
		Hostname:             hostname,
		Fingerprint:          fingerprint,
		FingerprintUpdatedAt: stamp,
	})
}

func (s *Server) handleRejectEnrollment(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid_request", "Request id is invalid.")
		return
	}
	result, err := s.db.ExecContext(r.Context(),
		`UPDATE enrollment_request
		    SET status = 'rejected', resolved_at = ?, resolved_by = ?
		  WHERE id = ? AND status = 'pending'`,
		now(), sess.TeacherID, id,
	)
	if err != nil {
		slog.Error("reject enrollment request", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not reject the request.")
		return
	}
	if rows, _ := result.RowsAffected(); rows == 0 {
		var exists int64
		err := s.db.QueryRowContext(r.Context(),
			`SELECT id FROM enrollment_request WHERE id = ?`, id).Scan(&exists)
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "request_not_found", "Request not found.")
			return
		}
		writeError(w, http.StatusConflict, "request_resolved", "This request was already handled.")
		return
	}
	s.publish(r.Context(), "enrollment.resolved", enrollmentResolvedEvent{
		ID: id, Status: "rejected",
	})
	writeJSON(w, http.StatusOK, okIDResponse{OK: true, ID: id})
}
