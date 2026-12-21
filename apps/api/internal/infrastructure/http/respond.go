package httpinfra

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/Joelsitovs/pase/apps/api/internal/domain"
	"github.com/google/uuid"
)

type errorBody struct {
	Error string `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrUnauthorized), errors.Is(err, domain.ErrInvalidCredentials):
		writeJSON(w, http.StatusUnauthorized, errorBody{Error: "No autorizado"})
	case errors.Is(err, domain.ErrForbidden):
		writeJSON(w, http.StatusForbidden, errorBody{Error: "No tienes permiso para esta acción"})
	case errors.Is(err, domain.ErrNotFound):
		writeJSON(w, http.StatusNotFound, errorBody{Error: "No encontrado"})
	case errors.Is(err, domain.ErrConflict):
		writeJSON(w, http.StatusConflict, errorBody{Error: "El recurso ya existe"})
	case errors.Is(err, domain.ErrInvalidInput):
		writeJSON(w, http.StatusBadRequest, errorBody{Error: "Datos no válidos"})
	case errors.Is(err, domain.ErrGatePaused):
		writeJSON(w, http.StatusConflict, errorBody{Error: "La puerta está en pausa"})
	case errors.Is(err, domain.ErrInvalidSignature):
		writeJSON(w, http.StatusUnauthorized, errorBody{Error: "Firma HMAC no válida"})
	case errors.Is(err, domain.ErrWebhookDisabled):
		writeJSON(w, http.StatusServiceUnavailable, errorBody{Error: "La integración de webhooks no está configurada"})
	case errors.Is(err, domain.ErrTicketNotTransferable):
		writeJSON(w, http.StatusConflict, errorBody{Error: "Este billete no se puede ceder"})
	case errors.Is(err, domain.ErrPendingTransfer):
		writeJSON(w, http.StatusConflict, errorBody{Error: "Ya hay una cesión pendiente para este billete"})
	case errors.Is(err, domain.ErrTransferNotPending):
		writeJSON(w, http.StatusConflict, errorBody{Error: "La cesión ya no está pendiente"})
	case errors.Is(err, domain.ErrTransferExpired):
		writeJSON(w, http.StatusConflict, errorBody{Error: "La cesión ha caducado"})
	case errors.Is(err, domain.ErrMagicLinkInvalid):
		writeJSON(w, http.StatusUnauthorized, errorBody{Error: "El enlace mágico no es válido"})
	case errors.Is(err, domain.ErrMagicLinkExpired):
		writeJSON(w, http.StatusUnauthorized, errorBody{Error: "El enlace mágico ha caducado"})
	default:
		writeJSON(w, http.StatusInternalServerError, errorBody{Error: "Error interno"})
	}
}

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return domain.ErrInvalidInput
	}
	return nil
}

func decodeOptionalJSON(r *http.Request, dst any) error {
	if r.Body == nil {
		return nil
	}
	buf, err := io.ReadAll(r.Body)
	if err != nil {
		return domain.ErrInvalidInput
	}
	if len(bytes.TrimSpace(buf)) == 0 {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(buf))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return domain.ErrInvalidInput
	}
	return nil
}

func parseUUIDParam(raw string) (uuid.UUID, error) {
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, domain.ErrInvalidInput
	}
	return id, nil
}

type userDTO struct {
	ID        uuid.UUID   `json:"id"`
	Email     string      `json:"email"`
	FullName  string      `json:"fullName"`
	Role      domain.Role `json:"role"`
	CreatedAt time.Time   `json:"createdAt"`
}

func toUserDTO(u domain.User) userDTO {
	return userDTO{ID: u.ID, Email: u.Email, FullName: u.FullName, Role: u.Role, CreatedAt: u.CreatedAt}
}

type eventDTO struct {
	ID            uuid.UUID          `json:"id"`
	Slug          string             `json:"slug"`
	Name          string             `json:"name"`
	VenueName     string             `json:"venueName"`
	City          string             `json:"city"`
	StartsAt      time.Time          `json:"startsAt"`
	EndsAt        time.Time          `json:"endsAt"`
	Status        domain.EventStatus `json:"status"`
	TotalCapacity int                `json:"totalCapacity"`
	CreatedBy     uuid.UUID          `json:"createdBy"`
	CreatedAt     time.Time          `json:"createdAt"`
}

func toEventDTO(e domain.Event) eventDTO {
	return eventDTO{
		ID: e.ID, Slug: e.Slug, Name: e.Name, VenueName: e.VenueName, City: e.City,
		StartsAt: e.StartsAt, EndsAt: e.EndsAt, Status: e.Status, TotalCapacity: e.TotalCapacity,
		CreatedBy: e.CreatedBy, CreatedAt: e.CreatedAt,
	}
}

type zoneDTO struct {
	ID            uuid.UUID            `json:"id"`
	EventID       uuid.UUID            `json:"eventId"`
	Name          string               `json:"name"`
	Code          string               `json:"code"`
	Capacity      int                  `json:"capacity"`
	ColorHex      string               `json:"colorHex"`
	AllowReentry  bool                 `json:"allowReentry"`
	ReentryPolicy domain.ReentryPolicy `json:"reentryPolicy"`
	MaxReentries  int                  `json:"maxReentries"`
	CreatedAt     time.Time            `json:"createdAt"`
}

func toZoneDTO(z domain.Zone) zoneDTO {
	z.SyncReentry()
	return zoneDTO{
		ID: z.ID, EventID: z.EventID, Name: z.Name, Code: z.Code, Capacity: z.Capacity, ColorHex: z.ColorHex,
		AllowReentry: z.AllowReentry, ReentryPolicy: z.Policy(), MaxReentries: z.MaxReentries, CreatedAt: z.CreatedAt,
	}
}

type gateDTO struct {
	ID           uuid.UUID         `json:"id"`
	EventID      uuid.UUID         `json:"eventId"`
	ZoneID       uuid.UUID         `json:"zoneId"`
	Name         string            `json:"name"`
	Code         string            `json:"code"`
	Status       domain.GateStatus `json:"status"`
	IsPaused     bool              `json:"isPaused"`
	PausedReason *string           `json:"pausedReason"`
	PausedAt     *time.Time        `json:"pausedAt"`
	CreatedAt    time.Time         `json:"createdAt"`
}

func toGateDTO(g domain.Gate) gateDTO {
	return gateDTO{
		ID: g.ID, EventID: g.EventID, ZoneID: g.ZoneID, Name: g.Name, Code: g.Code, Status: g.Status,
		IsPaused: g.Paused(), PausedReason: g.PausedReason, PausedAt: g.PausedAt, CreatedAt: g.CreatedAt,
	}
}

type securityAlertDTO struct {
	ID               uuid.UUID            `json:"id"`
	EventID          uuid.UUID            `json:"eventId"`
	TicketID         *uuid.UUID           `json:"ticketId"`
	GateID           *uuid.UUID           `json:"gateId"`
	AlertType        domain.AlertType     `json:"alertType"`
	Severity         domain.AlertSeverity `json:"severity"`
	Title            string               `json:"title"`
	Description      string               `json:"description"`
	Occurrences      int                  `json:"occurrences"`
	Status           domain.AlertStatus   `json:"status"`
	ActionTaken      *string              `json:"actionTaken"`
	CreatedAt        time.Time            `json:"createdAt"`
	UpdatedAt        time.Time            `json:"updatedAt"`
	ResolvedAt       *time.Time           `json:"resolvedAt"`
	ResolvedByUserID *uuid.UUID           `json:"resolvedByUserId"`
}

func toSecurityAlertDTO(a domain.SecurityAlertRecord) securityAlertDTO {
	return securityAlertDTO{
		ID: a.ID, EventID: a.EventID, TicketID: a.TicketID, GateID: a.GateID, AlertType: a.AlertType,
		Severity: a.Severity, Title: a.Title, Description: a.Description, Occurrences: a.Occurrences,
		Status: a.Status, ActionTaken: a.ActionTaken, CreatedAt: a.CreatedAt, UpdatedAt: a.UpdatedAt,
		ResolvedAt: a.ResolvedAt, ResolvedByUserID: a.ResolvedByUserID,
	}
}

type ticketDTO struct {
	ID            uuid.UUID           `json:"id"`
	EventID       uuid.UUID           `json:"eventId"`
	ZoneID        uuid.UUID           `json:"zoneId"`
	HolderName    string              `json:"holderName"`
	HolderEmail   string              `json:"holderEmail"`
	SeatLabel     *string             `json:"seatLabel"`
	Status        domain.TicketStatus `json:"status"`
	CheckedInAt   *time.Time          `json:"checkedInAt"`
	ExitedAt      *time.Time          `json:"exitedAt"`
	ReentriesUsed int                 `json:"reentriesUsed"`
	LastGateID    *uuid.UUID          `json:"lastGateId"`
	ExternalRef   *string             `json:"externalRef"`
	CreatedAt     time.Time           `json:"createdAt"`
}

func toTicketDTO(t domain.Ticket) ticketDTO {
	return ticketDTO{
		ID: t.ID, EventID: t.EventID, ZoneID: t.ZoneID, HolderName: t.HolderName, HolderEmail: t.HolderEmail,
		SeatLabel: t.SeatLabel, Status: t.Status, CheckedInAt: t.CheckedInAt, ExitedAt: t.ExitedAt,
		ReentriesUsed: t.ReentriesUsed, LastGateID: t.LastGateID, ExternalRef: t.ExternalRef, CreatedAt: t.CreatedAt,
	}
}

type accessLogDTO struct {
	ID         uuid.UUID           `json:"id"`
	EventID    uuid.UUID           `json:"eventId"`
	TicketID   *uuid.UUID          `json:"ticketId"`
	GateID     uuid.UUID           `json:"gateId"`
	OperatorID *uuid.UUID          `json:"operatorId"`
	Action     domain.AccessAction `json:"action"`
	Result     domain.AccessResult `json:"result"`
	Reason     string              `json:"reason"`
	ScannedAt  time.Time           `json:"scannedAt"`
}

func toAccessLogDTO(l domain.AccessLog) accessLogDTO {
	return accessLogDTO{
		ID: l.ID, EventID: l.EventID, TicketID: l.TicketID, GateID: l.GateID, OperatorID: l.OperatorID,
		Action: l.Action, Result: l.Result, Reason: l.Reason, ScannedAt: l.ScannedAt,
	}
}

type ticketPassDTO struct {
	ticketDTO
	Event eventDTO `json:"event"`
	Zone  zoneDTO  `json:"zone"`
}

func toTicketPassDTO(p domain.TicketPass) ticketPassDTO {
	return ticketPassDTO{ticketDTO: toTicketDTO(p.Ticket), Event: toEventDTO(p.Event), Zone: toZoneDTO(p.Zone)}
}

type gateSnapshotDTO struct {
	gateDTO
	Zone      zoneDTO `json:"zone"`
	Occupancy int     `json:"occupancy"`
}

func toGateSnapshotDTO(s domain.GateSnapshot) gateSnapshotDTO {
	return gateSnapshotDTO{gateDTO: toGateDTO(s.Gate), Zone: toZoneDTO(s.Zone), Occupancy: s.Occupancy}
}
