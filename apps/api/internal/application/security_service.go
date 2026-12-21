package application

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Joelsitovs/pase/apps/api/internal/domain"
	"github.com/Joelsitovs/pase/apps/api/internal/realtime"
	"github.com/google/uuid"
)

const (
	ticketAttemptWindow = 3 * time.Minute
	gateBurstWindow     = 2 * time.Minute
	ticketAttemptLimit  = 2
	gateBurstLimit      = 3
	recentAlertWindow   = 6 * time.Hour
)

type SecurityStore interface {
	GetGateByID(ctx context.Context, id uuid.UUID) (domain.Gate, error)
	GetTicketByID(ctx context.Context, id uuid.UUID) (domain.Ticket, error)
	GetEventByID(ctx context.Context, id uuid.UUID) (domain.Event, error)
	PauseGate(ctx context.Context, id uuid.UUID, reason string, at time.Time) (domain.Gate, error)
	ResumeGate(ctx context.Context, id uuid.UUID) (domain.Gate, error)
	CreateAlert(ctx context.Context, alert domain.SecurityAlertRecord) error
	GetAlertByID(ctx context.Context, id uuid.UUID) (domain.SecurityAlertRecord, error)
	ListAlertsByEvent(ctx context.Context, eventID uuid.UUID, recentSince time.Time) ([]domain.SecurityAlertRecord, error)
	FindOpenTicketAlert(ctx context.Context, eventID, ticketID uuid.UUID, alertType domain.AlertType) (*domain.SecurityAlertRecord, error)
	FindOpenGateAlert(ctx context.Context, eventID, gateID uuid.UUID, alertType domain.AlertType) (*domain.SecurityAlertRecord, error)
	IncrementAlert(ctx context.Context, id uuid.UUID, occurrences int, severity domain.AlertSeverity, description string, at time.Time) (domain.SecurityAlertRecord, error)
	ResolveAlert(ctx context.Context, id, actorID uuid.UUID, actionTaken *string, at time.Time) (domain.SecurityAlertRecord, error)
	ResolveOpenAlertsByTicket(ctx context.Context, ticketID, actorID uuid.UUID, actionTaken string, at time.Time) ([]domain.SecurityAlertRecord, error)
	CountTicketResultSince(ctx context.Context, ticketID uuid.UUID, result domain.AccessResult, since time.Time) (int, error)
	CountGateRejectionsSince(ctx context.Context, gateID uuid.UUID, since time.Time) (int, error)
}

type SecurityService struct {
	store SecurityStore
	hub   *realtime.Hub
	clock Clock
}

func NewSecurityService(store SecurityStore, hub *realtime.Hub, clock Clock) *SecurityService {
	return &SecurityService{store: store, hub: hub, clock: clock}
}

func (s *SecurityService) ListAlerts(ctx context.Context, actor domain.User, eventID uuid.UUID) ([]domain.SecurityAlertRecord, error) {
	if actor.Role != domain.RoleOrganizer && actor.Role != domain.RoleGateOperator {
		return nil, domain.ErrForbidden
	}
	if _, err := s.store.GetEventByID(ctx, eventID); err != nil {
		return nil, err
	}
	return s.store.ListAlertsByEvent(ctx, eventID, s.clock.Now().Add(-recentAlertWindow))
}

func (s *SecurityService) ResolveAlert(ctx context.Context, actor domain.User, eventID, alertID uuid.UUID, actionTaken string) (domain.SecurityAlertRecord, error) {
	if actor.Role != domain.RoleOrganizer {
		return domain.SecurityAlertRecord{}, domain.ErrForbidden
	}
	alert, err := s.store.GetAlertByID(ctx, alertID)
	if err != nil {
		return domain.SecurityAlertRecord{}, err
	}
	if alert.EventID != eventID {
		return domain.SecurityAlertRecord{}, domain.ErrNotFound
	}
	if alert.Status == domain.AlertResolved {
		return alert, nil
	}
	var action *string
	if trimmed := strings.TrimSpace(actionTaken); trimmed != "" {
		action = &trimmed
	}
	resolved, err := s.store.ResolveAlert(ctx, alertID, actor.ID, action, s.clock.Now())
	if err != nil {
		return domain.SecurityAlertRecord{}, err
	}
	s.publish(resolved.EventID, realtime.EventAlertResolved, alertPayload(resolved))
	return resolved, nil
}

func (s *SecurityService) PauseGate(ctx context.Context, actor domain.User, gateID uuid.UUID, reason string) (domain.Gate, error) {
	if actor.Role != domain.RoleOrganizer {
		return domain.Gate{}, domain.ErrForbidden
	}
	if _, err := s.store.GetGateByID(ctx, gateID); err != nil {
		return domain.Gate{}, err
	}
	trimmed := strings.TrimSpace(reason)
	if trimmed == "" {
		trimmed = domain.GatePausedReason
	}
	gate, err := s.store.PauseGate(ctx, gateID, trimmed, s.clock.Now())
	if err != nil {
		return domain.Gate{}, err
	}
	s.publish(gate.EventID, realtime.EventGateStatusChanged, gatePayload(gate))
	return gate, nil
}

func (s *SecurityService) ResumeGate(ctx context.Context, actor domain.User, gateID uuid.UUID) (domain.Gate, error) {
	if actor.Role != domain.RoleOrganizer {
		return domain.Gate{}, domain.ErrForbidden
	}
	if _, err := s.store.GetGateByID(ctx, gateID); err != nil {
		return domain.Gate{}, err
	}
	gate, err := s.store.ResumeGate(ctx, gateID)
	if err != nil {
		return domain.Gate{}, err
	}
	s.publish(gate.EventID, realtime.EventGateStatusChanged, gatePayload(gate))
	return gate, nil
}

func (s *SecurityService) AfterRevoke(ctx context.Context, actor domain.User, ticket domain.Ticket) {
	now := s.clock.Now()
	resolved, err := s.store.ResolveOpenAlertsByTicket(ctx, ticket.ID, actor.ID, "Billete revocado desde Sala de Control.", now)
	if err == nil {
		for _, alert := range resolved {
			s.publish(alert.EventID, realtime.EventAlertResolved, alertPayload(alert))
		}
	}
	s.publish(ticket.EventID, realtime.EventTicketRevoked, map[string]any{
		"ticketId":    ticket.ID,
		"ticket_id":   ticket.ID,
		"eventId":     ticket.EventID,
		"event_id":    ticket.EventID,
		"holderName":  ticket.HolderName,
		"holder_name": ticket.HolderName,
		"status":      ticket.Status,
	})
}

func (s *SecurityService) AfterValidation(ctx context.Context, outcome domain.ValidationOutcome) {
	if outcome.Result != domain.ResultRejectedExpiredQR && outcome.Result != domain.ResultRejectedAlreadyUsed {
		return
	}
	now := s.clock.Now()
	if outcome.Log.TicketID != nil {
		count, err := s.store.CountTicketResultSince(ctx, *outcome.Log.TicketID, outcome.Result, now.Add(-ticketAttemptWindow))
		if err == nil && count >= ticketAttemptLimit {
			alertType := domain.AlertRepeatedExpiredQR
			title := "QR caducado repetido"
			description := fmt.Sprintf("El mismo billete ha presentado un QR caducado %d veces en 3 minutos.", count)
			if outcome.Result == domain.ResultRejectedAlreadyUsed {
				alertType = domain.AlertRepeatedDuplicateAttempt
				title = "Intento duplicado repetido"
				description = fmt.Sprintf("El mismo billete ha intentado entrar %d veces después de haber sido usado, en 3 minutos.", count)
			}
			s.upsertTicketAlert(ctx, outcome, alertType, title, description, count, now)
		}
	}
	gateCount, err := s.store.CountGateRejectionsSince(ctx, outcome.Log.GateID, now.Add(-gateBurstWindow))
	if err == nil && gateCount >= gateBurstLimit {
		s.upsertGateBurst(ctx, outcome, gateCount, now)
	}
}

func (s *SecurityService) upsertTicketAlert(ctx context.Context, outcome domain.ValidationOutcome, alertType domain.AlertType, title, description string, count int, now time.Time) {
	ticketID := *outcome.Log.TicketID
	existing, err := s.store.FindOpenTicketAlert(ctx, outcome.Log.EventID, ticketID, alertType)
	if err != nil {
		return
	}
	severity := domain.AlertSeverityHigh
	if existing != nil {
		updated, uerr := s.store.IncrementAlert(ctx, existing.ID, count, severity, description, now)
		if uerr == nil {
			s.publish(updated.EventID, realtime.EventAlertUpdated, alertPayload(updated))
			s.publish(updated.EventID, realtime.EventSecurityAlert, liveAlertPayload(updated))
		}
		return
	}
	gateID := outcome.Log.GateID
	alert := domain.SecurityAlertRecord{
		ID: uuid.New(), EventID: outcome.Log.EventID, TicketID: &ticketID, GateID: &gateID,
		AlertType: alertType, Severity: severity, Title: title, Description: description,
		Occurrences: count, Status: domain.AlertOpen, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.store.CreateAlert(ctx, alert); err != nil {
		if existing, ferr := s.store.FindOpenTicketAlert(ctx, outcome.Log.EventID, ticketID, alertType); ferr == nil && existing != nil {
			updated, uerr := s.store.IncrementAlert(ctx, existing.ID, count, severity, description, now)
			if uerr == nil {
				s.publish(updated.EventID, realtime.EventAlertUpdated, alertPayload(updated))
			}
		}
		return
	}
	s.publish(alert.EventID, realtime.EventAlertCreated, alertPayload(alert))
	s.publish(alert.EventID, realtime.EventSecurityAlert, liveAlertPayload(alert))
}

func (s *SecurityService) upsertGateBurst(ctx context.Context, outcome domain.ValidationOutcome, count int, now time.Time) {
	gateID := outcome.Log.GateID
	existing, err := s.store.FindOpenGateAlert(ctx, outcome.Log.EventID, gateID, domain.AlertGateRejectionBurst)
	if err != nil {
		return
	}
	severity := domain.AlertSeverityMedium
	if count >= 5 {
		severity = domain.AlertSeverityHigh
	}
	description := fmt.Sprintf("La puerta ha acumulado %d rechazos en 2 minutos.", count)
	if existing != nil {
		updated, uerr := s.store.IncrementAlert(ctx, existing.ID, count, severity, description, now)
		if uerr == nil {
			s.publish(updated.EventID, realtime.EventAlertUpdated, alertPayload(updated))
			s.publish(updated.EventID, realtime.EventSecurityAlert, liveAlertPayload(updated))
		}
		return
	}
	alert := domain.SecurityAlertRecord{
		ID: uuid.New(), EventID: outcome.Log.EventID, TicketID: outcome.Log.TicketID, GateID: &gateID,
		AlertType: domain.AlertGateRejectionBurst, Severity: severity,
		Title: "Ráfaga de rechazos en puerta", Description: description,
		Occurrences: count, Status: domain.AlertOpen, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.store.CreateAlert(ctx, alert); err != nil {
		if existing, ferr := s.store.FindOpenGateAlert(ctx, outcome.Log.EventID, gateID, domain.AlertGateRejectionBurst); ferr == nil && existing != nil {
			updated, uerr := s.store.IncrementAlert(ctx, existing.ID, count, severity, description, now)
			if uerr == nil {
				s.publish(updated.EventID, realtime.EventAlertUpdated, alertPayload(updated))
			}
		}
		return
	}
	s.publish(alert.EventID, realtime.EventAlertCreated, alertPayload(alert))
	s.publish(alert.EventID, realtime.EventSecurityAlert, liveAlertPayload(alert))
}

func (s *SecurityService) publish(eventID uuid.UUID, eventType string, payload any) {
	if s.hub == nil {
		return
	}
	s.hub.Publish(eventID, realtime.Message{Type: eventType, Payload: payload})
}

func alertPayload(alert domain.SecurityAlertRecord) map[string]any {
	return map[string]any{
		"id":               alert.ID,
		"eventId":          alert.EventID,
		"event_id":         alert.EventID,
		"ticketId":         alert.TicketID,
		"ticket_id":        alert.TicketID,
		"gateId":           alert.GateID,
		"gate_id":          alert.GateID,
		"alertType":        alert.AlertType,
		"alert_type":       alert.AlertType,
		"kind":             alert.AlertType,
		"severity":         alert.Severity,
		"title":            alert.Title,
		"description":      alert.Description,
		"message":          alert.Description,
		"occurrences":      alert.Occurrences,
		"status":           alert.Status,
		"actionTaken":      alert.ActionTaken,
		"action_taken":     alert.ActionTaken,
		"createdAt":        alert.CreatedAt,
		"created_at":       alert.CreatedAt,
		"updatedAt":        alert.UpdatedAt,
		"updated_at":       alert.UpdatedAt,
		"resolvedAt":       alert.ResolvedAt,
		"resolved_at":      alert.ResolvedAt,
		"resolvedByUserId": alert.ResolvedByUserID,
	}
}

func liveAlertPayload(alert domain.SecurityAlertRecord) map[string]any {
	return map[string]any{
		"id":         alert.ID.String(),
		"kind":       string(alert.AlertType),
		"severity":   string(alert.Severity),
		"message":    alert.Title + ": " + alert.Description,
		"ticket_id":  alert.TicketID,
		"created_at": alert.CreatedAt,
	}
}

func gatePayload(gate domain.Gate) map[string]any {
	return map[string]any{
		"id":            gate.ID,
		"gateId":        gate.ID,
		"gate_id":       gate.ID,
		"eventId":       gate.EventID,
		"event_id":      gate.EventID,
		"name":          gate.Name,
		"code":          gate.Code,
		"status":        gate.Status,
		"isPaused":      gate.IsPaused,
		"is_paused":     gate.IsPaused,
		"pausedReason":  gate.PausedReason,
		"paused_reason": gate.PausedReason,
		"pausedAt":      gate.PausedAt,
		"paused_at":     gate.PausedAt,
	}
}
