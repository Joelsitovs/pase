package postgres

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/Joelsitovs/pase/apps/api/internal/domain"
	"github.com/Joelsitovs/pase/apps/api/internal/infrastructure/crypto"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const maxOfflineBatch = 200

type Validator struct {
	store *Store
	qr    *crypto.Engine
}

func NewValidator(store *Store, qr *crypto.Engine) *Validator {
	return &Validator{store: store, qr: qr}
}

func (v *Validator) Validate(ctx context.Context, gateID uuid.UUID, operatorID uuid.UUID, payload string, now time.Time) (domain.ValidationOutcome, error) {
	return v.ValidateAction(ctx, gateID, operatorID, payload, "", now)
}

func (v *Validator) ValidateAction(ctx context.Context, gateID uuid.UUID, operatorID uuid.UUID, payload string, action domain.AccessAction, now time.Time) (domain.ValidationOutcome, error) {
	if action != "" && !action.Valid() {
		return domain.ValidationOutcome{}, domain.ErrInvalidInput
	}
	tx, err := v.store.pool.Begin(ctx)
	if err != nil {
		return domain.ValidationOutcome{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	outcome, err := v.validateInTx(ctx, tx, gateID, operatorID, payload, action, now)
	if err != nil {
		return domain.ValidationOutcome{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.ValidationOutcome{}, err
	}
	return outcome, nil
}

func (v *Validator) SyncOffline(ctx context.Context, gateID uuid.UUID, operatorID uuid.UUID, items []domain.OfflineScanInput) ([]domain.OfflineScanResult, error) {
	if len(items) == 0 {
		return []domain.OfflineScanResult{}, nil
	}
	if len(items) > maxOfflineBatch {
		return nil, domain.ErrInvalidInput
	}

	tx, err := v.store.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	gate, err := scanGate(tx.QueryRow(ctx, gateSelect+` WHERE id=$1`, gateID))
	if err != nil {
		return nil, err
	}
	if gate.Paused() {
		return nil, domain.ErrGatePaused
	}

	results := make([]domain.OfflineScanResult, 0, len(items))
	seen := map[string]domain.OfflineScanResult{}
	for _, item := range items {
		clientID := strings.TrimSpace(item.ClientScanID)
		if clientID == "" {
			return nil, domain.ErrInvalidInput
		}
		if prev, ok := seen[clientID]; ok {
			dup := prev
			dup.Status = domain.OfflineDuplicate
			results = append(results, dup)
			continue
		}

		existing, err := loadReceiptTx(ctx, tx, clientID)
		if err != nil {
			return nil, err
		}
		if existing != nil {
			existing.Status = domain.OfflineDuplicate
			seen[clientID] = *existing
			results = append(results, *existing)
			continue
		}

		action := item.Action
		if action == "" {
			action = domain.ActionEntry
		}
		if !action.Valid() {
			return nil, domain.ErrInvalidInput
		}
		scannedAt := item.ScannedAt.UTC()
		if scannedAt.IsZero() {
			scannedAt = time.Now().UTC()
		}
		if scannedAt.After(time.Now().UTC().Add(2 * time.Minute)) {
			return nil, domain.ErrInvalidInput
		}

		outcome, err := v.validateInTx(ctx, tx, gateID, operatorID, item.QRPayload, action, scannedAt)
		if err != nil {
			return nil, err
		}
		result := domain.OfflineScanResult{
			ClientScanID: clientID,
			Status:       domain.OfflineReconciled,
			Result:       outcome.Result,
			Action:       outcome.Action,
			Reason:       outcome.Reason,
			Ticket:       outcome.Ticket,
			Log:          &outcome.Log,
		}
		if err := insertReceiptTx(ctx, tx, gateID, operatorID, item, action, scannedAt, result); err != nil {
			return nil, err
		}
		seen[clientID] = result
		results = append(results, result)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return results, nil
}

func (v *Validator) validateInTx(
	ctx context.Context,
	tx pgx.Tx,
	gateID uuid.UUID,
	operatorID uuid.UUID,
	payload string,
	requested domain.AccessAction,
	now time.Time,
) (domain.ValidationOutcome, error) {
	gate, err := scanGate(tx.QueryRow(ctx, gateSelect+` WHERE id=$1`, gateID))
	if err != nil {
		return domain.ValidationOutcome{}, err
	}
	fallback := domain.ActionEntry
	if requested.Valid() {
		fallback = requested
	}
	if gate.Paused() {
		return v.finish(ctx, tx, gate, operatorID, nil, fallback, domain.ResultRejectedGatePaused, domain.GatePausedReason, now)
	}

	parsed, parseErr := crypto.ParsePayload(payload)
	if parseErr != nil {
		return v.finish(ctx, tx, gate, operatorID, nil, fallback, domain.ResultRejectedInvalidQR, "QR inválido. El código no tiene un formato válido.", now)
	}

	ticket, err := scanTicket(tx.QueryRow(ctx, ticketSelect+` WHERE id=$1 FOR UPDATE`, parsed.TicketID))
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return v.finish(ctx, tx, gate, operatorID, nil, fallback, domain.ResultRejectedInvalidQR, "QR inválido. No existe un billete asociado a este código.", now)
		}
		return domain.ValidationOutcome{}, err
	}

	switch v.qr.Verify(ticket.TOTPSecret, parsed, now) {
	case crypto.VerifyInvalid:
		return v.finish(ctx, tx, gate, operatorID, &ticket, fallback, domain.ResultRejectedInvalidQR, "QR inválido. La firma del código no es válida.", now)
	case crypto.VerifyExpired:
		return v.finish(ctx, tx, gate, operatorID, &ticket, fallback, domain.ResultRejectedExpiredQR, "QR caducado. Pide al asistente que actualice su pase.", now)
	}

	if ticket.EventID != gate.EventID || ticket.ZoneID != gate.ZoneID {
		return v.finish(ctx, tx, gate, operatorID, &ticket, fallback, domain.ResultRejectedWrongZone, "Zona incorrecta. Este billete no corresponde a la zona de esta puerta.", now)
	}
	if ticket.Status == domain.TicketRevoked {
		return v.finish(ctx, tx, gate, operatorID, &ticket, fallback, domain.ResultRejectedRevoked, "Entrada revocada. El billete ha sido anulado.", now)
	}

	zone, err := scanZone(tx.QueryRow(ctx, zoneSelect+` WHERE id=$1 FOR UPDATE`, gate.ZoneID))
	if err != nil {
		return domain.ValidationOutcome{}, err
	}

	action, denyResult, denyReason, err := v.resolveAction(ctx, tx, ticket, zone, requested)
	if err != nil {
		return domain.ValidationOutcome{}, err
	}
	if denyResult != "" {
		return v.finish(ctx, tx, gate, operatorID, &ticket, action, denyResult, denyReason, now)
	}

	wasInside := ticket.Status == domain.TicketCheckedIn
	if action == domain.ActionEntry {
		inside, err := countInsideTx(ctx, tx, zone.ID, ticket.ID)
		if err != nil {
			return domain.ValidationOutcome{}, err
		}
		if inside >= zone.Capacity {
			return v.finish(ctx, tx, gate, operatorID, &ticket, action, domain.ResultRejectedCapacityFull, "Aforo completo. La zona ha alcanzado su capacidad máxima.", now)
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
	} else if wasInside {
		reason = "Reentrada concedida."
	}
	return v.finish(ctx, tx, gate, operatorID, &ticket, action, domain.ResultGranted, reason, now)
}

func (v *Validator) resolveAction(
	ctx context.Context,
	tx pgx.Tx,
	ticket domain.Ticket,
	zone domain.Zone,
	requested domain.AccessAction,
) (domain.AccessAction, domain.AccessResult, string, error) {
	inside := false
	if ticket.Status == domain.TicketCheckedIn {
		last, err := lastGrantedTx(ctx, tx, ticket.ID)
		if err != nil {
			return "", "", "", err
		}
		inside = last == nil || last.Action == domain.ActionEntry
	}

	if requested == "" {
		if ticket.Status == domain.TicketCheckedIn {
			if !zone.AllowReentry {
				return domain.ActionEntry, domain.ResultRejectedAlreadyUsed, "Entrada ya usada. El billete ya fue utilizado en un acceso anterior.", nil
			}
			if inside {
				return domain.ActionExit, "", "", nil
			}
			return domain.ActionEntry, "", "", nil
		}
		return domain.ActionEntry, "", "", nil
	}

	if requested == domain.ActionExit {
		if !zone.AllowReentry {
			return domain.ActionExit, domain.ResultRejectedAlreadyUsed, "Entrada ya usada. Esta zona no admite salida con reentrada.", nil
		}
		if !inside {
			return domain.ActionExit, domain.ResultRejectedAlreadyUsed, "Entrada ya usada. El billete no está dentro de la zona.", nil
		}
		return domain.ActionExit, "", "", nil
	}

	if inside {
		return domain.ActionEntry, domain.ResultRejectedAlreadyUsed, "Entrada ya usada. El billete ya está dentro de la zona.", nil
	}
	if ticket.Status == domain.TicketCheckedIn && !zone.AllowReentry {
		return domain.ActionEntry, domain.ResultRejectedAlreadyUsed, "Entrada ya usada. El billete ya fue utilizado en un acceso anterior.", nil
	}
	return domain.ActionEntry, "", "", nil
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

func loadReceiptTx(ctx context.Context, tx pgx.Tx, clientScanID string) (*domain.OfflineScanResult, error) {
	var (
		result   domain.OfflineScanResult
		ticketID *uuid.UUID
		logID    *uuid.UUID
		action   domain.AccessAction
		access   domain.AccessResult
		reason   string
	)
	err := tx.QueryRow(ctx, `
		SELECT client_scan_id, result, action, reason, ticket_id, access_log_id
		FROM offline_scan_receipts WHERE client_scan_id=$1
	`, clientScanID).Scan(&result.ClientScanID, &access, &action, &reason, &ticketID, &logID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	result.Result = access
	result.Action = action
	result.Reason = reason
	if ticketID != nil {
		ticket, terr := scanTicket(tx.QueryRow(ctx, ticketSelect+` WHERE id=$1`, *ticketID))
		if terr == nil {
			result.Ticket = &ticket
		}
	}
	if logID != nil {
		var log domain.AccessLog
		lerr := tx.QueryRow(ctx, `
			SELECT id, event_id, ticket_id, gate_id, operator_id, action, result, reason, scanned_at
			FROM access_logs WHERE id=$1
		`, *logID).Scan(&log.ID, &log.EventID, &log.TicketID, &log.GateID, &log.OperatorID, &log.Action, &log.Result, &log.Reason, &log.ScannedAt)
		if lerr == nil {
			result.Log = &log
		}
	}
	return &result, nil
}

func insertReceiptTx(
	ctx context.Context,
	tx pgx.Tx,
	gateID, operatorID uuid.UUID,
	item domain.OfflineScanInput,
	action domain.AccessAction,
	scannedAt time.Time,
	result domain.OfflineScanResult,
) error {
	var ticketID *uuid.UUID
	if result.Ticket != nil {
		id := result.Ticket.ID
		ticketID = &id
	}
	var logID *uuid.UUID
	if result.Log != nil {
		id := result.Log.ID
		logID = &id
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO offline_scan_receipts (
			client_scan_id, gate_id, operator_id, qr_payload, requested_action, scanned_at,
			result, action, reason, ticket_id, access_log_id, reconciled_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11, now())
	`, strings.TrimSpace(item.ClientScanID), gateID, operatorID, item.QRPayload, action, scannedAt,
		result.Result, result.Action, result.Reason, ticketID, logID)
	return mapErr(err)
}
