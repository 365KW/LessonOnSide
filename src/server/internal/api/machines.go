package api

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
)

type machineLookup struct {
	Seat        int
	Label       string
	Fingerprint string
}

type machineFingerprintChangedEvent struct {
	Seat               int  `json:"seat"`
	FingerprintChanged bool `json:"fingerprintChanged"`
}

type machineHostnameEvent struct {
	Seat     int    `json:"seat"`
	Hostname string `json:"hostname"`
}

type machineHostnameResponse struct {
	OK       bool   `json:"ok"`
	Seat     int    `json:"seat"`
	Hostname string `json:"hostname"`
}

type machineRosterEvent struct {
	Roster bool `json:"roster"`
}

type machineBulkResponse struct {
	OK    bool `json:"ok"`
	Count int  `json:"count"`
}

type machineFingerprintResetEvent struct {
	Seat             int  `json:"seat"`
	FingerprintReset bool `json:"fingerprintReset"`
}

type machineSeatResponse struct {
	OK   bool `json:"ok"`
	Seat int  `json:"seat"`
}

type machinesResponse struct {
	Machines []machineIdentityInfo `json:"machines"`
}

func (s *Server) ensureSeatRows(ctx context.Context, count int) error {
	if count < 1 {
		return nil
	}
	if count > 60 {
		count = 60
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for seat := 1; seat <= count; seat++ {
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO machine(seat_no, label) VALUES (?, ?)`,
			seat, fmt.Sprintf("Machine %02d", seat),
		); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO machine_identity(seat_no, hostname) VALUES (?, '')`, seat,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Server) machineByHostname(ctx context.Context, hostname string) (machineLookup, error) {
	var m machineLookup
	err := s.db.QueryRowContext(ctx,
		`SELECT mi.seat_no, m.label, COALESCE(mi.fingerprint, '')
		   FROM machine_identity mi JOIN machine m ON m.seat_no = mi.seat_no
		  WHERE lower(mi.hostname) = lower(?) AND mi.hostname <> ''
		  LIMIT 1`,
		strings.TrimSpace(hostname),
	).Scan(&m.Seat, &m.Label, &m.Fingerprint)
	return m, err
}

// verifyMachine maps a computer name to a seat and enrolls the first
// fingerprint seen for that computer. A changed fingerprint must be cleared by
// the teacher before the client can use the seat again.
func (s *Server) verifyMachine(ctx context.Context, hostname, fingerprint string, previous []string, ip string) (machineLookup, string, string, error) {
	hostname = strings.TrimSpace(hostname)
	fingerprint = strings.ToLower(strings.TrimSpace(fingerprint))
	if hostname == "" || fingerprint == "" {
		return machineLookup{}, "missing_machine",
			"Open the desktop app on the classroom computer and try again.", nil
	}
	if len(fingerprint) > 128 || len(previous) > 10 {
		return machineLookup{}, "invalid_machine", "Computer fingerprint is invalid.", nil
	}
	for _, old := range previous {
		if len(strings.TrimSpace(old)) > 128 {
			return machineLookup{}, "invalid_machine", "Computer fingerprint is invalid.", nil
		}
	}

	m, err := s.machineByHostname(ctx, hostname)
	if errors.Is(err, sql.ErrNoRows) {
		return machineLookup{}, "machine_not_enrolled",
			"This computer is not enrolled. Ask the teacher to add its computer name.", nil
	}
	if err != nil {
		return machineLookup{}, "", "", err
	}

	switch {
	case m.Fingerprint == "":
		var other int
		err := s.db.QueryRowContext(ctx,
			`SELECT seat_no FROM machine_identity
			  WHERE fingerprint = ? AND seat_no <> ? LIMIT 1`,
			fingerprint, m.Seat,
		).Scan(&other)
		if err == nil {
			return machineLookup{}, "fingerprint_conflict",
				"This computer identity is already assigned to another seat.", nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return machineLookup{}, "", "", err
		}
		if _, err := s.db.ExecContext(ctx,
			`UPDATE machine_identity
			    SET fingerprint = ?, fingerprint_updated_at = ?,
			        enrolled_at = COALESCE(enrolled_at, ?), last_ip = ?
			  WHERE seat_no = ?`,
			fingerprint, now(), now(), ip, m.Seat,
		); err != nil {
			return machineLookup{}, "", "", err
		}
		m.Fingerprint = fingerprint
		s.publish(ctx, "machine.updated", machineFingerprintChangedEvent{
			Seat: m.Seat, FingerprintChanged: true,
		})
	case !strings.EqualFold(m.Fingerprint, fingerprint):
		knownOld := false
		for _, old := range previous {
			if strings.EqualFold(strings.TrimSpace(old), m.Fingerprint) {
				knownOld = true
				break
			}
		}
		if !knownOld {
			_, _ = s.db.ExecContext(ctx,
				`UPDATE machine_identity SET last_ip = ? WHERE seat_no = ?`, ip, m.Seat)
			return machineLookup{}, "fingerprint_mismatch",
				"This computer's hardware changed. Ask the teacher to reset it.", nil
		}
		if _, err := s.db.ExecContext(ctx,
			`UPDATE machine_identity
			    SET fingerprint = ?, fingerprint_updated_at = ?, last_ip = ?
			  WHERE seat_no = ?`,
			fingerprint, now(), ip, m.Seat,
		); err != nil {
			return machineLookup{}, "", "", err
		}
		m.Fingerprint = fingerprint
		s.publish(ctx, "machine.updated", machineFingerprintChangedEvent{
			Seat: m.Seat, FingerprintChanged: true,
		})
	default:
		_, _ = s.db.ExecContext(ctx,
			`UPDATE machine_identity SET last_ip = ? WHERE seat_no = ?`, ip, m.Seat)
	}
	return m, "", "", nil
}

func (s *Server) handleSetMachineHostname(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	seat, ok := s.seatPath(r.Context(), w, r)
	if !ok {
		return
	}
	if err := s.ensureSeatRows(r.Context(), seat); err != nil {
		slog.Error("ensure seat rows", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not save the computer name.")
		return
	}
	var req struct {
		Hostname string `json:"hostname"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	hostname := strings.TrimSpace(req.Hostname)
	if len([]rune(hostname)) > 100 {
		writeError(w, http.StatusBadRequest, "hostname_too_long", "Computer name is too long.")
		return
	}
	if hostname != "" {
		var other int
		err := s.db.QueryRowContext(r.Context(),
			`SELECT seat_no FROM machine_identity
			  WHERE lower(hostname) = lower(?) AND hostname <> '' AND seat_no <> ?`,
			hostname, seat,
		).Scan(&other)
		if err == nil {
			writeError(w, http.StatusConflict, "hostname_taken", "That computer name is already assigned to another seat.")
			return
		}
		if !errors.Is(err, sql.ErrNoRows) {
			slog.Error("check hostname", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not save the computer name.")
			return
		}
	}

	var current string
	err := s.db.QueryRowContext(r.Context(),
		`SELECT hostname FROM machine_identity WHERE seat_no = ?`, seat,
	).Scan(&current)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "seat_not_found", "Seat not found.")
		return
	}
	if err != nil {
		slog.Error("load hostname", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not save the computer name.")
		return
	}

	if _, err := s.db.ExecContext(r.Context(),
		`UPDATE machine_identity
		    SET hostname = ?,
		        fingerprint = CASE WHEN lower(hostname) <> lower(?) THEN NULL ELSE fingerprint END,
		        fingerprint_updated_at = CASE WHEN lower(hostname) <> lower(?) THEN NULL ELSE fingerprint_updated_at END
		  WHERE seat_no = ?`,
		hostname, hostname, hostname, seat,
	); err != nil {
		slog.Error("set hostname", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not save the computer name.")
		return
	}
	s.publish(r.Context(), "machine.updated", machineHostnameEvent{Seat: seat, Hostname: hostname})
	writeJSON(w, http.StatusOK, machineHostnameResponse{OK: true, Seat: seat, Hostname: hostname})
}

func (s *Server) handleBulkMachineHostnames(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	var req struct {
		Hostnames []string `json:"hostnames"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if limit := s.readSeatCount(r.Context()); len(req.Hostnames) == 0 || len(req.Hostnames) > limit {
		writeError(w, http.StatusBadRequest, "invalid_roster", "Provide 1 to "+strconv.Itoa(limit)+" computer names.")
		return
	}
	seen := make(map[string]int, len(req.Hostnames))
	for index, value := range req.Hostnames {
		hostname := strings.TrimSpace(value)
		if len([]rune(hostname)) > 100 {
			writeError(w, http.StatusBadRequest, "hostname_too_long", "Computer name is too long.")
			return
		}
		if hostname == "" {
			continue
		}
		key := strings.ToLower(hostname)
		if other, exists := seen[key]; exists {
			writeError(w, http.StatusConflict, "hostname_duplicate",
				"Computer names must be unique (seats "+strconv.Itoa(other+1)+" and "+strconv.Itoa(index+1)+").")
			return
		}
		seen[key] = index
	}

	if err := s.ensureSeatRows(r.Context(), s.readSeatCount(r.Context())); err != nil {
		slog.Error("ensure seat rows", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not save the computer roster.")
		return
	}

	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		slog.Error("bulk hostname tx", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not save the computer roster.")
		return
	}
	defer tx.Rollback()

	for index, value := range req.Hostnames {
		hostname := strings.TrimSpace(value)
		if _, err := tx.ExecContext(r.Context(),
			`UPDATE machine_identity
			    SET hostname = '',
			        fingerprint = CASE WHEN lower(hostname) <> lower(?) THEN NULL ELSE fingerprint END,
			        fingerprint_updated_at = CASE WHEN lower(hostname) <> lower(?) THEN NULL ELSE fingerprint_updated_at END
			  WHERE seat_no = ?`,
			hostname, hostname, index+1,
		); err != nil {
			slog.Error("bulk hostname clear", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not save the computer roster.")
			return
		}
	}
	for index, value := range req.Hostnames {
		if _, err := tx.ExecContext(r.Context(),
			`UPDATE machine_identity SET hostname = ? WHERE seat_no = ?`,
			strings.TrimSpace(value), index+1,
		); err != nil {
			slog.Error("bulk hostname assign", "error", err)
			writeError(w, http.StatusConflict, "hostname_taken", "Computer names must be unique.")
			return
		}
	}
	if err := tx.Commit(); err != nil {
		slog.Error("bulk hostname commit", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not save the computer roster.")
		return
	}
	s.publish(r.Context(), "machine.updated", machineRosterEvent{Roster: true})
	writeJSON(w, http.StatusOK, machineBulkResponse{OK: true, Count: len(req.Hostnames)})
}

func (s *Server) handleResetMachineFingerprint(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	seat, ok := s.seatPath(r.Context(), w, r)
	if !ok {
		return
	}
	if err := s.ensureSeatRows(r.Context(), seat); err != nil {
		slog.Error("ensure seat rows", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not reset the fingerprint.")
		return
	}
	result, err := s.db.ExecContext(r.Context(),
		`UPDATE machine_identity
		    SET fingerprint = NULL, fingerprint_updated_at = NULL
		  WHERE seat_no = ?`, seat)
	if err != nil {
		slog.Error("reset fingerprint", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not reset the fingerprint.")
		return
	}
	if rows, _ := result.RowsAffected(); rows == 0 {
		writeError(w, http.StatusNotFound, "seat_not_found", "Seat not found.")
		return
	}
	s.publish(r.Context(), "machine.updated", machineFingerprintResetEvent{Seat: seat, FingerprintReset: true})
	writeJSON(w, http.StatusOK, machineSeatResponse{OK: true, Seat: seat})
}

type machineIdentityInfo struct {
	Seat                 int    `json:"seat"`
	Machine              string `json:"machine"`
	Hostname             string `json:"hostname"`
	Fingerprint          string `json:"fingerprint"`
	FingerprintUpdatedAt string `json:"fingerprintUpdatedAt"`
}

func (s *Server) handleMachines(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	rows, err := s.db.QueryContext(r.Context(),
		`SELECT m.seat_no, m.label,
		        COALESCE(mi.hostname, ''), COALESCE(mi.fingerprint, ''), COALESCE(mi.fingerprint_updated_at, '')
		   FROM machine m LEFT JOIN machine_identity mi ON mi.seat_no = m.seat_no
		  ORDER BY m.seat_no`)
	if err != nil {
		slog.Error("list machines", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the machines.")
		return
	}
	defer rows.Close()

	machines := make([]machineIdentityInfo, 0, 60)
	for rows.Next() {
		var item machineIdentityInfo
		if err := rows.Scan(&item.Seat, &item.Machine, &item.Hostname, &item.Fingerprint, &item.FingerprintUpdatedAt); err != nil {
			slog.Error("scan machine", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the machines.")
			return
		}
		machines = append(machines, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the machines.")
		return
	}
	writeJSON(w, http.StatusOK, machinesResponse{Machines: machines})
}

func (s *Server) seatPath(ctx context.Context, w http.ResponseWriter, r *http.Request) (int, bool) {
	seat, err := strconv.Atoi(r.PathValue("seat"))
	limit := s.readSeatCount(ctx)
	if err != nil || seat < 1 || seat > limit {
		writeError(w, http.StatusBadRequest, "invalid_seat", "Seat must be between 1 and "+strconv.Itoa(limit)+".")
		return 0, false
	}
	return seat, true
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}
