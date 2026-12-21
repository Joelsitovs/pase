package httpinfra

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/Joelsitovs/pase/apps/api/internal/domain"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err != nil {
		if r.RemoteAddr == "" {
			return "unknown"
		}
		return r.RemoteAddr
	}
	return host
}

func (s *Server) rejectLimited(w http.ResponseWriter, retrySeconds int) {
	if retrySeconds < 1 {
		retrySeconds = 1
	}
	w.Header().Set("Retry-After", strconv.Itoa(retrySeconds))
	if s.metrics != nil {
		s.metrics.IncRateLimited()
	}
	writeJSON(w, http.StatusTooManyRequests, errorBody{Error: "Demasiadas peticiones. Espera un momento."})
}

func (s *Server) limitScan(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.scanLimiter != nil {
			gateID := chi.URLParam(r, "gateID")
			ok, retry := s.scanLimiter.Allow(gateID + "|" + clientIP(r))
			if !ok {
				s.rejectLimited(w, int(retry.Seconds()))
				return
			}
		}
		next(w, r)
	}
}

func (s *Server) limitMagic(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.magicLimiter != nil {
			ok, retry := s.magicLimiter.Allow(clientIP(r))
			if !ok {
				s.rejectLimited(w, int(retry.Seconds()))
				return
			}
		}
		next(w, r)
	}
}

func (s *Server) limitScanBody(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			writeError(w, domain.ErrInvalidInput)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(raw))
		var peek struct {
			GateID string `json:"gateId"`
		}
		_ = json.Unmarshal(raw, &peek)
		if s.scanLimiter != nil {
			ok, retry := s.scanLimiter.Allow(peek.GateID + "|" + clientIP(r))
			if !ok {
				s.rejectLimited(w, int(retry.Seconds()))
				return
			}
		}
		next(w, r)
	}
}

func (s *Server) scanAlias(w http.ResponseWriter, r *http.Request) {
	var body struct {
		GateID  string              `json:"gateId"`
		Payload string              `json:"payload"`
		Action  domain.AccessAction `json:"action"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	if _, err := uuid.Parse(body.GateID); err != nil {
		writeError(w, domain.ErrInvalidInput)
		return
	}
	chiCtx := chi.RouteContext(r.Context())
	if chiCtx != nil {
		chiCtx.URLParams.Add("gateID", body.GateID)
	}
	payload, _ := json.Marshal(map[string]any{"payload": body.Payload, "action": body.Action})
	r.Body = io.NopCloser(bytes.NewReader(payload))
	s.validateGate(w, r)
}

func (s *Server) webhookSecretStatus(w http.ResponseWriter, r *http.Request) {
	if s.webhooks == nil {
		writeError(w, domain.ErrWebhookDisabled)
		return
	}
	status, err := s.webhooks.Status(userFrom(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) rotateWebhookSecret(w http.ResponseWriter, r *http.Request) {
	if s.webhooks == nil {
		writeError(w, domain.ErrWebhookDisabled)
		return
	}
	result, err := s.webhooks.Rotate(userFrom(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}
