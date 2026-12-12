package api

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"time"
)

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

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	token := bearerToken(r)
	if token == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized", "Missing bearer token.")
		return
	}
	hash := hashToken(token)
	var sess session
	err := s.db.QueryRowContext(r.Context(),
		`SELECT token_hash, role, COALESCE(teacher_id,0), COALESCE(student_id,0),
		        COALESCE(class_id,0), COALESCE(seat_no,0), machine_label
		   FROM session WHERE token_hash = ?`, hash,
	).Scan(&sess.TokenHash, &sess.Role, &sess.TeacherID, &sess.StudentID,
		&sess.ClassID, &sess.SeatNo, &sess.Machine)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized", "Session expired or not found.")
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming_unsupported", "Streaming is not supported.")
		return
	}

	since, _ := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
	subID, events := s.hub.Subscribe()
	defer s.hub.Unsubscribe(subID)

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, "retry: 3000\n\n")
	flusher.Flush()

	var lastReplayed int64
	writeEvent := func(ev Event) {
		payload := map[string]any{
			"id":        ev.ID,
			"type":      ev.Type,
			"createdAt": ev.CreatedAt,
			"data":      json.RawMessage(ev.Data),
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
			fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}
