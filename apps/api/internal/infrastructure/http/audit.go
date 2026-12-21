package httpinfra

import (
	"net/http"
	"time"

	"github.com/Joelsitovs/pase/apps/api/internal/application"
	"github.com/Joelsitovs/pase/apps/api/internal/domain"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func (s *Server) listAudit(w http.ResponseWriter, r *http.Request) {
	if s.audit == nil {
		writeError(w, domain.ErrNotFound)
		return
	}
	eventID, filter, ok := s.auditRequest(w, r)
	if !ok {
		return
	}
	rows, err := s.audit.List(r.Context(), userFrom(r), eventID, filter)
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]auditRowDTO, 0, len(rows))
	for _, row := range rows {
		out = append(out, toAuditRowDTO(row))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) exportAuditCSV(w http.ResponseWriter, r *http.Request) {
	if s.audit == nil {
		writeError(w, domain.ErrNotFound)
		return
	}
	eventID, filter, ok := s.auditRequest(w, r)
	if !ok {
		return
	}
	event, err := s.catalog.GetEvent(r.Context(), userFrom(r), eventID)
	if err != nil {
		writeError(w, err)
		return
	}
	body, err := s.audit.ExportCSV(r.Context(), userFrom(r), eventID, filter)
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+application.AuditFilename(event)+`"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func (s *Server) auditRequest(w http.ResponseWriter, r *http.Request) (uuid.UUID, domain.AuditFilter, bool) {
	eventID, err := parseUUIDParam(chi.URLParam(r, "eventID"))
	if err != nil {
		writeError(w, err)
		return uuid.Nil, domain.AuditFilter{}, false
	}
	filter, err := application.ParseAuditFilter(r.URL.Query().Get("result"), r.URL.Query().Get("gate_id"))
	if err != nil {
		writeError(w, err)
		return uuid.Nil, domain.AuditFilter{}, false
	}
	return eventID, filter, true
}

type auditRowDTO struct {
	ID           uuid.UUID           `json:"id"`
	EventID      uuid.UUID           `json:"eventId"`
	TicketID     *uuid.UUID          `json:"ticketId"`
	HolderName   string              `json:"holderName"`
	HolderEmail  string              `json:"holderEmail"`
	ZoneName     string              `json:"zoneName"`
	ZoneCode     string              `json:"zoneCode"`
	GateID       uuid.UUID           `json:"gateId"`
	GateName     string              `json:"gateName"`
	GateCode     string              `json:"gateCode"`
	OperatorID   *uuid.UUID          `json:"operatorId"`
	OperatorName string              `json:"operatorName"`
	Action       domain.AccessAction `json:"action"`
	Result       domain.AccessResult `json:"result"`
	Reason       string              `json:"reason"`
	ScannedAt    time.Time           `json:"scannedAt"`
}

func toAuditRowDTO(row domain.AuditRow) auditRowDTO {
	return auditRowDTO{
		ID: row.ID, EventID: row.EventID, TicketID: row.TicketID, HolderName: row.HolderName, HolderEmail: row.HolderEmail,
		ZoneName: row.ZoneName, ZoneCode: row.ZoneCode, GateID: row.GateID, GateName: row.GateName, GateCode: row.GateCode,
		OperatorID: row.OperatorID, OperatorName: row.OperatorName, Action: row.Action, Result: row.Result, Reason: row.Reason,
		ScannedAt: row.ScannedAt,
	}
}
