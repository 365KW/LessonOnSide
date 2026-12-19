package api

import (
	"context"
	"log/slog"
	"net/http"
	"time"
)

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	sqliteOK := true
	var sqliteVersion string
	if err := s.db.QueryRowContext(ctx, `SELECT sqlite_version()`).Scan(&sqliteVersion); err != nil {
		sqliteOK = false
		slog.Warn("health: sqlite check failed", "error", err)
	}

	var sessions int
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM session`).Scan(&sessions)

	status := "ok"
	code := http.StatusOK
	if !sqliteOK {
		status = "degraded"
		code = http.StatusServiceUnavailable
	}
	writeJSON(w, code, healthResponse{
		Service: "losd",
		Status:  status,
		Version: s.version,
		Uptime:  time.Since(s.started).Round(time.Second).String(),
		Time:    now(),
		SQLite:  healthSQLite{OK: sqliteOK, Version: sqliteVersion},
		Clients: healthClients{Sessions: sessions, SSE: s.hub.Count()},
	})
}

type healthResponse struct {
	Service string        `json:"service"`
	Status  string        `json:"status"`
	Version string        `json:"version"`
	Uptime  string        `json:"uptime"`
	Time    string        `json:"time"`
	SQLite  healthSQLite  `json:"sqlite"`
	Clients healthClients `json:"clients"`
}

type healthSQLite struct {
	OK      bool   `json:"ok"`
	Version string `json:"version"`
}

type healthClients struct {
	Sessions int `json:"sessions"`
	SSE      int `json:"sse"`
}
