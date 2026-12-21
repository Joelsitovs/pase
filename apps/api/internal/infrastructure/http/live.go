package httpinfra

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/Joelsitovs/pase/apps/api/internal/domain"
	"github.com/Joelsitovs/pase/apps/api/internal/realtime"
	"github.com/go-chi/chi/v5"
)

func (s *Server) requireOps(w http.ResponseWriter, r *http.Request) (domain.User, bool) {
	actor := userFrom(r)
	if actor.Role != domain.RoleOrganizer && actor.Role != domain.RoleGateOperator {
		writeError(w, domain.ErrForbidden)
		return domain.User{}, false
	}
	return actor, true
}

func (s *Server) eventMetrics(w http.ResponseWriter, r *http.Request) {
	if s.live == nil {
		writeError(w, domain.ErrNotFound)
		return
	}
	if _, ok := s.requireOps(w, r); !ok {
		return
	}
	id, err := parseUUIDParam(chi.URLParam(r, "eventID"))
	if err != nil {
		writeError(w, err)
		return
	}
	metrics, err := s.live.Metrics(r.Context(), userFrom(r), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, metrics)
}

func (s *Server) eventStream(w http.ResponseWriter, r *http.Request) {
	if s.live == nil || s.live.Hub() == nil {
		writeError(w, domain.ErrNotFound)
		return
	}
	id, err := parseUUIDParam(chi.URLParam(r, "eventID"))
	if err != nil {
		writeError(w, err)
		return
	}
	if _, err := s.catalog.GetEvent(r.Context(), userFrom(r), id); err != nil {
		writeError(w, err)
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, fmt.Errorf("streaming unsupported"))
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	ch, cancel := s.live.Hub().Subscribe(id)
	s.metrics.IncSSE()
	defer func() {
		cancel()
		s.metrics.DecSSE()
	}()

	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()

	writeEvent := func(msg realtime.Message) bool {
		payload, err := json.Marshal(msg)
		if err != nil {
			return true
		}
		if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", msg.Type, payload); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}

	_ = writeEvent(realtime.Message{
		Type: realtime.EventHeartbeat, EventID: id, Timestamp: time.Now().UTC(),
		Payload: map[string]any{"ok": true},
	})

	for {
		select {
		case <-r.Context().Done():
			return
		case msg, open := <-ch:
			if !open {
				return
			}
			if !writeEvent(msg) {
				return
			}
		case t := <-heartbeat.C:
			if !writeEvent(realtime.Message{
				Type: realtime.EventHeartbeat, EventID: id, Timestamp: t.UTC(),
				Payload: map[string]any{"ok": true},
			}) {
				return
			}
		}
	}
}

func (s *Server) simulateRush(w http.ResponseWriter, r *http.Request) {
	if s.demo == nil {
		writeError(w, domain.ErrForbidden)
		return
	}
	id, err := parseUUIDParam(chi.URLParam(r, "eventID"))
	if err != nil {
		writeError(w, err)
		return
	}
	summary, err := s.demo.SimulateRush(r.Context(), userFrom(r), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, summary)
}

func (s *Server) demoStatus(w http.ResponseWriter, r *http.Request) {
	enabled := s.demo != nil && s.demo.Enabled()
	writeJSON(w, http.StatusOK, map[string]any{"enabled": enabled, "demo_mode": enabled})
}

func (s *Server) demoReset(w http.ResponseWriter, r *http.Request) {
	if s.demo == nil {
		writeError(w, domain.ErrForbidden)
		return
	}
	if err := s.demo.Reset(r.Context(), userFrom(r)); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "reset": true})
}

func (s *Server) demoExpiredToken(w http.ResponseWriter, r *http.Request) {
	if s.demo == nil {
		writeError(w, domain.ErrForbidden)
		return
	}
	id, err := parseUUIDParam(chi.URLParam(r, "ticketID"))
	if err != nil {
		writeError(w, err)
		return
	}
	payload, err := s.demo.ExpiredPayload(r.Context(), userFrom(r), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"payload": payload, "expired": true})
}
