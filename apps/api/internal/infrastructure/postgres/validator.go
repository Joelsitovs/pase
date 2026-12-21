package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/Joelsitovs/pase/apps/api/internal/domain"
	"github.com/Joelsitovs/pase/apps/api/internal/infrastructure/crypto"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type Validator struct {
	store *Store
	qr    *crypto.Engine
}

func NewValidator(store *Store, qr *crypto.Engine) *Validator {
	return &Validator{store: store, qr: qr}
}

func (v *Validator) Validate(ctx context.Context, gateID uuid.UUID, operatorID uuid.UUID, payload string, now time.Time) (domain.ValidationOutcome, error) {
	tx, err := v.store.pool.Begin(ctx)
	if err != nil {
		return domain.ValidationOutcome{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	gate, err := scanGate(tx.QueryRow(ctx, gateSelect+` WHERE id=$1`, gateID))
	if err != nil {
		return domain.ValidationOutcome{}, err
	}
	if gate.Status != domain.GateActive {
		return domain.ValidationOutcome{}, domain.ErrGatePaused
	}

	outcome := domain.ValidationOutcome{Action: domain.ActionEntry}
	parsed, parseErr := crypto.ParsePayload(payload)
	if parseErr != nil {
		return v.finish(ctx, tx, gate, operatorID, nil, domain.ActionEntry, domain.ResultRejectedInvalidQR, "El código QR no tiene un formato válido.", now)
	}

	ticket, err := scanTicket(tx.QueryRow(ctx, ticketSelect+` WHERE id=$1 FOR UPDATE`, parsed.TicketID))
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return v.finish(ctx, tx, gate, operatorID, nil, domain.ActionEntry, domain.ResultRejectedInvalidQR, "No existe un billete asociado a este código.", now)
		}
		return domain.ValidationOutcome{}, err
	}
	outcome.Ticket = &ticket

	switch v.qr.Verify(ticket.TOTPSecret, parsed, now) {
	case crypto.VerifyInvalid:
		return v.finish(ctx, tx, gate, operatorID, &ticket, domain.ActionEntry, domain.ResultRejectedInvalidQR, "La firma del código QR no es válida.", now)
	case crypto.VerifyExpired:
		return v.finish(ctx, tx, gate, operatorID, &ticket, domain.ActionEntry, domain.ResultRejectedExpiredQR, "El código QR ha caducado. Pide al asistente que actualice su pase.", now)
	}

	if ticket.EventID != gate.EventID || ticket.ZoneID != gate.ZoneID {
		return v.finish(ctx, tx, gate, operatorID, &ticket, domain.ActionEntry, domain.ResultRejectedWrongZone, "Este billete no corresponde a la zona de esta puerta.", now)
	}
	if ticket.Status == domain.TicketRevoked {
		return v.finish(ctx, tx, gate, operatorID, &ticket, domain.ActionEntry, domain.ResultRejectedRevoked, "El billete ha sido revocado.", now)
	}

	zone, err := scanZone(tx.QueryRow(ctx, zoneSelect+` WHERE id=$1 FOR UPDATE`, gate.ZoneID))
	if err != nil {
		return domain.ValidationOutcome{}, err
	}

	action := domain.ActionEntry
	if ticket.Status == domain.TicketCheckedIn {
		if !zone.AllowReentry {
			return v.finish(ctx, tx, gate, operatorID, &ticket, domain.ActionEntry, domain.ResultRejectedAlreadyUsed, "El billete ya fue utilizado en un acceso anterior.", now)
		}
		last, err := lastGrantedTx(ctx, tx, ticket.ID)
		if err != nil {
			return domain.ValidationOutcome{}, err
		}
		if last != nil && last.Action == domain.ActionEntry {
			action = domain.ActionExit
		} else {
			action = domain.ActionEntry
		}
	}

	if action == domain.ActionEntry {
		inside, err := countInsideTx(ctx, tx, zone.ID, ticket.ID)
		if err != nil {
			return domain.ValidationOutcome{}, err
		}
		if inside >= zone.Capacity {
			return v.finish(ctx, tx, gate, operatorID, &ticket, action, domain.ResultRejectedCapacityFull, "La zona ha alcanzado su aforo máximo.", now)
		}
		nowCopy := now
		ticket.Status = domain.TicketCheckedIn
		ticket.CheckedInAt = &nowCopy
		ticket.LastGateID = &gate.ID
		if _, err := tx.Exec(ctx, `
			UPDATE tickets SET status='checked_in', checked_in_at=$2, last_gate_id=$3 WHERE id=$1
		`, ticket.ID, now, gate.ID); err != nil {
			return domain.ValidationOutcome{}, err
		}
	} else {
		ticket.LastGateID = &gate.ID
		if _, err := tx.Exec(ctx, `UPDATE tickets SET last_gate_id=$2 WHERE id=$1`, ticket.ID, gate.ID); err != nil {
			return domain.ValidationOutcome{}, err
		}
	}

	reason := "Acceso concedido."
	if action == domain.ActionExit {
		reason = "Salida registrada. El billete admite reentrada."
	}
	return v.finish(ctx, tx, gate, operatorID, &ticket, action, domain.ResultGranted, reason, now)
}

func (v *Validator) finish(
	ctx context.Context,
	tx pgx.Tx,
	gate domain.Gate,
	operatorID uuid.UUID,
	ticket *domain.Ticket,
	action domain.AccessAction,
	result domain.AccessResult,
	reason string,
	now time.Time,
) (domain.ValidationOutcome, error) {
	var ticketID *uuid.UUID
	if ticket != nil {
		id := ticket.ID
		ticketID = &id
	}
	op := operatorID
	log := domain.AccessLog{
		ID:         uuid.New(),
		EventID:    gate.EventID,
		TicketID:   ticketID,
		GateID:     gate.ID,
		OperatorID: &op,
		Action:     action,
		Result:     result,
		Reason:     reason,
		ScannedAt:  now,
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO access_logs (id, event_id, ticket_id, gate_id, operator_id, action, result, reason, scanned_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
	`, log.ID, log.EventID, log.TicketID, log.GateID, log.OperatorID, log.Action, log.Result, log.Reason, log.ScannedAt); err != nil {
		return domain.ValidationOutcome{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.ValidationOutcome{}, err
	}
	return domain.ValidationOutcome{Result: result, Action: action, Reason: reason, Ticket: ticket, Log: log}, nil
}

func countInsideTx(ctx context.Context, tx pgx.Tx, zoneID, excludeTicket uuid.UUID) (int, error) {
	var n int
	err := tx.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM tickets t
		WHERE t.zone_id = $1
		  AND t.id <> $2
		  AND t.status = 'checked_in'
		  AND COALESCE((
			SELECT action FROM access_logs
			WHERE ticket_id = t.id AND result = 'granted'
			ORDER BY scanned_at DESC
			LIMIT 1
		  ), 'entry') = 'entry'
	`, zoneID, excludeTicket).Scan(&n)
	return n, err
}

func lastGrantedTx(ctx context.Context, tx pgx.Tx, ticketID uuid.UUID) (*domain.AccessLog, error) {
	var l domain.AccessLog
	err := tx.QueryRow(ctx, `
		SELECT id, event_id, ticket_id, gate_id, operator_id, action, result, reason, scanned_at
		FROM access_logs
		WHERE ticket_id=$1 AND result='granted'
		ORDER BY scanned_at DESC
		LIMIT 1
	`, ticketID).Scan(&l.ID, &l.EventID, &l.TicketID, &l.GateID, &l.OperatorID, &l.Action, &l.Result, &l.Reason, &l.ScannedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &l, nil
}
