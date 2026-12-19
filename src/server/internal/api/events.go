package api

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const maxStoredEvents = 5000

// Hub fans daemon events out to connected SSE clients. Slow clients drop
// live events instead of blocking the writer; they can replay by event id.
type Hub struct {
	mu     sync.Mutex
	nextID int
	subs   map[int]chan Event
}

func NewHub() *Hub {
	return &Hub{subs: make(map[int]chan Event)}
}

func (h *Hub) Subscribe() (int, <-chan Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.nextID++
	id := h.nextID
	ch := make(chan Event, 64)
	h.subs[id] = ch
	return id, ch
}

func (h *Hub) Unsubscribe(id int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if ch, ok := h.subs[id]; ok {
		delete(h.subs, id)
		close(ch)
	}
}

func (h *Hub) Broadcast(ev Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, ch := range h.subs {
		select {
		case ch <- ev:
		default:
			// Drop for this client; replay via ?since= covers the gap.
		}
	}
}

func (h *Hub) Count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs)
}

// Close releases every subscriber so open SSE handlers can return during
// server shutdown.
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for id, ch := range h.subs {
		delete(h.subs, id)
		close(ch)
	}
}

func (s *Server) CloseEvents() {
	s.hub.Close()
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	token := bearerToken(r)
	if token == "" {
		// EventSource cannot set headers, so SSE may pass the token in the query.
		token = strings.TrimSpace(r.URL.Query().Get("token"))
	}
	if token == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized", "Missing bearer token.")
		return
	}
	sess, err := s.sessionFromToken(r.Context(), token)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized", "Session expired or not found.")
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming_unsupported", "Streaming is not supported.")
		return
	}

	subID, events := s.hub.Subscribe()
	defer s.hub.Unsubscribe(subID)

	rawSince := r.URL.Query().Get("since")
	if rawSince == "" {
		rawSince = r.Header.Get("Last-Event-ID")
	}
	var since int64
	if rawSince != "" {
		since, _ = strconv.ParseInt(rawSince, 10, 64)
	} else if err := s.db.QueryRowContext(r.Context(),
		`SELECT COALESCE(MAX(id), 0) FROM event`).Scan(&since); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load events.")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, "retry: 3000\n\n")
	flusher.Flush()

	var lastReplayed int64
	writeEvent := func(ev Event) {
		if !visibleTo(sess, ev) {
			return
		}
		payload := struct {
			ID        int64           `json:"id"`
			Type      string          `json:"type"`
			CreatedAt string          `json:"createdAt"`
			Data      json.RawMessage `json:"data"`
		}{
			ID:        ev.ID,
			Type:      ev.Type,
			CreatedAt: ev.CreatedAt,
			Data:      json.RawMessage(ev.Data),
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			return
		}
		fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", ev.ID, ev.Type, raw)
		lastReplayed = ev.ID
	}

	rows, err := s.db.QueryContext(r.Context(),
		`SELECT id, type, payload_json, created_at FROM event WHERE id > ? ORDER BY id LIMIT 500`,
		since,
	)
	if err != nil {
		slog.Error("replay events", "error", err)
	}
	if rows != nil {
		for rows.Next() {
			var (
				ev      Event
				payload string
			)
			if err := rows.Scan(&ev.ID, &ev.Type, &payload, &ev.CreatedAt); err != nil {
				slog.Error("scan replayed event", "error", err)
				break
			}
			ev.Data = json.RawMessage(payload)
			writeEvent(ev)
		}
		if err := rows.Err(); err != nil {
			slog.Error("replay events rows", "error", err)
		}
		rows.Close()
	}
	flusher.Flush()

	heartbeat := time.NewTicker(25 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case ev, ok := <-events:
			if !ok {
				return
			}
			// A replayed event can also arrive on the live channel; drop
			// only that duplicate, never a genuinely newer event.
			if lastReplayed != 0 && ev.ID <= lastReplayed {
				continue
			}
			writeEvent(ev)
			flusher.Flush()
		case <-heartbeat.C:
			var alive int
			if err := s.db.QueryRowContext(r.Context(),
				`SELECT 1 FROM session WHERE token_hash = ? AND (expires_at IS NULL OR expires_at > ?)`,
				sess.TokenHash, now()).Scan(&alive); err != nil {
				return
			}
			fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}

func visibleTo(sess session, ev Event) bool {
	if sess.Role == "teacher" {
		return true
	}
	switch ev.Type {
	case "classroom.updated",
		"quick-response.started", "quick-response.ended",
		"typing.started", "typing.updated", "typing.ended",
		"guide.assigned", "quiz.assigned":
		return true
	case "message.new", "student.updated":
		var payload struct {
			StudentID int64 `json:"studentId"`
		}
		_ = json.Unmarshal(ev.Data, &payload)
		return payload.StudentID == sess.StudentID
	}
	return false
}
