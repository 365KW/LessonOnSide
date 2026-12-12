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
	writeJSON(w, code, map[string]any{
		"service": "losd",
		"status":  status,
		"version": s.version,
		"uptime":  time.Since(s.started).Round(time.Second).String(),
		"time":    now(),
		"sqlite": map[string]any{
			"ok":      sqliteOK,
			"version": sqliteVersion,
		},
		"clients": map[string]any{
			"sessions": sessions,
			"sse":      s.hub.Count(),
		},
	})
}
