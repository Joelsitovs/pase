package httpinfra

import (
	"net/http"
	"time"

	"github.com/Joelsitovs/pase/apps/api/internal/application"
	"github.com/Joelsitovs/pase/apps/api/internal/domain"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func (s *Server) createTransfer(w http.ResponseWriter, r *http.Request) {
	if s.transfers == nil {
		writeError(w, domain.ErrNotFound)
		return
	}
	ticketID, err := parseUUIDParam(chi.URLParam(r, "ticketID"))
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		ToHolderName string `json:"toHolderName"`
		ToEmail      string `json:"toEmail"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	created, err := s.transfers.Initiate(r.Context(), userFrom(r), ticketID, application.TransferInput{
		ToHolderName: body.ToHolderName,
		ToEmail:      body.ToEmail,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toCreatedTransferDTO(created))
}

func (s *Server) previewTransfer(w http.ResponseWriter, r *http.Request) {
	if s.transfers == nil {
		writeError(w, domain.ErrNotFound)
		return
	}
	preview, err := s.transfers.Preview(r.Context(), chi.URLParam(r, "token"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toTransferPreviewDTO(preview))
}

func (s *Server) acceptTransfer(w http.ResponseWriter, r *http.Request) {
	if s.transfers == nil {
		writeError(w, domain.ErrNotFound)
		return
	}
	var actor *domain.User
	if user, err := s.currentUser(r); err == nil {
		actor = &user
	}
	preview, err := s.transfers.Accept(r.Context(), chi.URLParam(r, "token"), actor)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toTransferPreviewDTO(preview))
}

func (s *Server) cancelTransfer(w http.ResponseWriter, r *http.Request) {
	if s.transfers == nil {
		writeError(w, domain.ErrNotFound)
		return
	}
	ticketID, err := parseUUIDParam(chi.URLParam(r, "ticketID"))
	if err != nil {
		writeError(w, err)
		return
	}
	transferID, err := parseUUIDParam(chi.URLParam(r, "transferID"))
	if err != nil {
		writeError(w, err)
		return
	}
	transfer, err := s.transfers.Cancel(r.Context(), userFrom(r), ticketID, transferID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toTransferDTO(transfer, false))
}

func (s *Server) listTicketTransfers(w http.ResponseWriter, r *http.Request) {
	if s.transfers == nil {
		writeError(w, domain.ErrNotFound)
		return
	}
	ticketID, err := parseUUIDParam(chi.URLParam(r, "ticketID"))
	if err != nil {
		writeError(w, err)
		return
	}
	items, err := s.transfers.ListByTicket(r.Context(), userFrom(r), ticketID)
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]transferDTO, 0, len(items))
	for _, item := range items {
		out = append(out, toTransferDTO(item, false))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) listEventTransfers(w http.ResponseWriter, r *http.Request) {
	if s.transfers == nil {
		writeError(w, domain.ErrNotFound)
		return
	}
	eventID, err := parseUUIDParam(chi.URLParam(r, "eventID"))
	if err != nil {
		writeError(w, err)
		return
	}
	rows, err := s.transfers.ListByEvent(r.Context(), userFrom(r), eventID)
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]eventTransferDTO, 0, len(rows))
	for _, row := range rows {
		out = append(out, toEventTransferDTO(row))
	}
	writeJSON(w, http.StatusOK, out)
}

type transferDTO struct {
	ID                        uuid.UUID             `json:"id"`
	TicketID                  uuid.UUID             `json:"ticketId"`
	FromUserID                *uuid.UUID            `json:"fromUserId"`
	FromHolderName            string                `json:"fromHolderName"`
	FromHolderEmail           string                `json:"fromHolderEmail"`
	ToHolderName              string                `json:"toHolderName"`
	ToEmail                   string                `json:"toEmail"`
	Status                    domain.TransferStatus `json:"status"`
	ExpiresAt                 time.Time             `json:"expiresAt"`
	CreatedAt                 time.Time             `json:"createdAt"`
	AcceptedAt                *time.Time            `json:"acceptedAt"`
	AcceptedByUserID          *uuid.UUID            `json:"acceptedByUserId"`
	PreviousSecretFingerprint *string               `json:"previousSecretFingerprint"`
	NewSecretFingerprint      *string               `json:"newSecretFingerprint"`
	Token                     string                `json:"token,omitempty"`
	TransferURL               string                `json:"transferUrl,omitempty"`
}

type createdTransferDTO struct {
	transferDTO
}

type transferPreviewDTO struct {
	transferDTO
	EventName    string              `json:"eventName"`
	VenueName    string              `json:"venueName"`
	City         string              `json:"city"`
	ZoneName     string              `json:"zoneName"`
	ZoneCode     string              `json:"zoneCode"`
	SeatLabel    *string             `json:"seatLabel"`
	TicketStatus domain.TicketStatus `json:"ticketStatus"`
	HolderName   string              `json:"holderName"`
	HolderEmail  string              `json:"holderEmail"`
}

type eventTransferDTO struct {
	transferDTO
	TicketStatus domain.TicketStatus `json:"ticketStatus"`
	SeatLabel    *string             `json:"seatLabel"`
	ZoneName     string              `json:"zoneName"`
	ZoneCode     string              `json:"zoneCode"`
	ExternalRef  *string             `json:"externalRef"`
}

func toTransferDTO(t domain.TicketTransfer, includeToken bool) transferDTO {
	_ = includeToken
	return transferDTO{
		ID: t.ID, TicketID: t.TicketID, FromUserID: t.FromUserID,
		FromHolderName: t.FromHolderName, FromHolderEmail: t.FromHolderEmail,
		ToHolderName: t.ToHolderName, ToEmail: t.ToEmail, Status: t.Status,
		ExpiresAt: t.ExpiresAt, CreatedAt: t.CreatedAt, AcceptedAt: t.AcceptedAt,
		AcceptedByUserID:          t.AcceptedByUserID,
		PreviousSecretFingerprint: t.PreviousSecretFingerprint,
		NewSecretFingerprint:      t.NewSecretFingerprint,
	}
}

func toCreatedTransferDTO(created application.CreatedTransfer) transferDTO {
	dto := toTransferDTO(created.Transfer, true)
	dto.Token = created.Token
	dto.TransferURL = created.TransferURL
	return dto
}

func toTransferPreviewDTO(preview domain.TransferPreview) transferPreviewDTO {
	return transferPreviewDTO{
		transferDTO:  toTransferDTO(preview.Transfer, false),
		EventName:    preview.Event.Name,
		VenueName:    preview.Event.VenueName,
		City:         preview.Event.City,
		ZoneName:     preview.Zone.Name,
		ZoneCode:     preview.Zone.Code,
		SeatLabel:    preview.Ticket.SeatLabel,
		TicketStatus: preview.Ticket.Status,
		HolderName:   preview.Ticket.HolderName,
		HolderEmail:  preview.Ticket.HolderEmail,
	}
}

func toEventTransferDTO(row domain.EventTransferRow) eventTransferDTO {
	return eventTransferDTO{
		transferDTO:  toTransferDTO(row.Transfer, false),
		TicketStatus: row.TicketStatus,
		SeatLabel:    row.SeatLabel,
		ZoneName:     row.ZoneName,
		ZoneCode:     row.ZoneCode,
		ExternalRef:  row.ExternalRef,
	}
}
