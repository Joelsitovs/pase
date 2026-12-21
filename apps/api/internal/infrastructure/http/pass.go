package httpinfra

import (
	"net/http"

	"github.com/Joelsitovs/pase/apps/api/internal/domain"
	"github.com/go-chi/chi/v5"
)

func (s *Server) createMagicLink(w http.ResponseWriter, r *http.Request) {
	if s.passes == nil {
		writeError(w, domain.ErrNotFound)
		return
	}
	id, err := parseUUIDParam(chi.URLParam(r, "ticketID"))
	if err != nil {
		writeError(w, err)
		return
	}
	link, err := s.passes.CreateMagicLink(r.Context(), userFrom(r), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"token":     link.Token,
		"url":       link.URL,
		"expiresAt": link.ExpiresAt,
	})
}

func (s *Server) magicPass(w http.ResponseWriter, r *http.Request) {
	if s.passes == nil {
		writeError(w, domain.ErrNotFound)
		return
	}
	pass, claims, err := s.passes.MagicPass(r.Context(), chi.URLParam(r, "token"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ticket":    toTicketPassDTO(pass),
		"expiresAt": claims.ExpiresAt,
		"revoked":   pass.Ticket.Status == domain.TicketRevoked,
	})
}

func (s *Server) magicQRToken(w http.ResponseWriter, r *http.Request) {
	if s.passes == nil {
		writeError(w, domain.ErrNotFound)
		return
	}
	token, err := s.passes.MagicQRToken(r.Context(), chi.URLParam(r, "token"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"payload":      token.Payload,
		"step":         token.Step,
		"validUntil":   token.ValidUntil,
		"valid_until":  token.ValidUntil,
		"stepSeconds":  token.StepSeconds,
		"step_seconds": token.StepSeconds,
		"serverTime":   token.ServerTime,
		"server_time":  token.ServerTime,
	})
}

func (s *Server) ticketReceiptPDF(w http.ResponseWriter, r *http.Request) {
	if s.passes == nil {
		writeError(w, domain.ErrNotFound)
		return
	}
	id, err := parseUUIDParam(chi.URLParam(r, "ticketID"))
	if err != nil {
		writeError(w, err)
		return
	}
	body, err := s.passes.ReceiptPDF(r.Context(), userFrom(r), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writePDF(w, body, "comprobante-pase.pdf")
}

func (s *Server) magicReceiptPDF(w http.ResponseWriter, r *http.Request) {
	if s.passes == nil {
		writeError(w, domain.ErrNotFound)
		return
	}
	body, err := s.passes.MagicReceiptPDF(r.Context(), chi.URLParam(r, "token"))
	if err != nil {
		writeError(w, err)
		return
	}
	writePDF(w, body, "comprobante-pase.pdf")
}

func writePDF(w http.ResponseWriter, body []byte, filename string) {
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}
