package httpinfra

import (
	"net/http"

	"github.com/Joelsitovs/pase/apps/api/internal/domain"
	"github.com/go-chi/chi/v5"
)

func (s *Server) pauseGate(w http.ResponseWriter, r *http.Request) {
	if s.security == nil {
		writeError(w, domain.ErrNotFound)
		return
	}
	id, err := parseUUIDParam(chi.URLParam(r, "gateID"))
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if err := decodeOptionalJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	gate, err := s.security.PauseGate(r.Context(), userFrom(r), id, body.Reason)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toGateDTO(gate))
}

func (s *Server) resumeGate(w http.ResponseWriter, r *http.Request) {
	if s.security == nil {
		writeError(w, domain.ErrNotFound)
		return
	}
	id, err := parseUUIDParam(chi.URLParam(r, "gateID"))
	if err != nil {
		writeError(w, err)
		return
	}
	gate, err := s.security.ResumeGate(r.Context(), userFrom(r), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toGateDTO(gate))
}

func (s *Server) listAlerts(w http.ResponseWriter, r *http.Request) {
	if s.security == nil {
		writeError(w, domain.ErrNotFound)
		return
	}
	eventID, err := parseUUIDParam(chi.URLParam(r, "eventID"))
	if err != nil {
		writeError(w, err)
		return
	}
	alerts, err := s.security.ListAlerts(r.Context(), userFrom(r), eventID)
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]securityAlertDTO, 0, len(alerts))
	for _, alert := range alerts {
		out = append(out, toSecurityAlertDTO(alert))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) resolveAlert(w http.ResponseWriter, r *http.Request) {
	if s.security == nil {
		writeError(w, domain.ErrNotFound)
		return
	}
	eventID, err := parseUUIDParam(chi.URLParam(r, "eventID"))
	if err != nil {
		writeError(w, err)
		return
	}
	alertID, err := parseUUIDParam(chi.URLParam(r, "alertID"))
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		ActionTaken string `json:"actionTaken"`
	}
	if err := decodeOptionalJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	alert, err := s.security.ResolveAlert(r.Context(), userFrom(r), eventID, alertID, body.ActionTaken)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toSecurityAlertDTO(alert))
}
