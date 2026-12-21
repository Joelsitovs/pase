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

const transferSelect = `
	SELECT id, ticket_id, from_user_id, from_holder_name, from_holder_email, to_holder_name, to_email,
	       token_hash, status, expires_at, created_at, accepted_at, accepted_by_user_id,
	       previous_secret_fingerprint, new_secret_fingerprint
	FROM ticket_transfers`

func (s *Store) CreateTransfer(ctx context.Context, transfer domain.TicketTransfer) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO ticket_transfers (
			id, ticket_id, from_user_id, from_holder_name, from_holder_email, to_holder_name, to_email,
			token_hash, status, expires_at, created_at, accepted_at, accepted_by_user_id,
			previous_secret_fingerprint, new_secret_fingerprint
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
	`, transfer.ID, transfer.TicketID, transfer.FromUserID, transfer.FromHolderName, transfer.FromHolderEmail,
		transfer.ToHolderName, transfer.ToEmail, transfer.TokenHash, transfer.Status, transfer.ExpiresAt,
		transfer.CreatedAt, transfer.AcceptedAt, transfer.AcceptedByUserID, transfer.PreviousSecretFingerprint,
		transfer.NewSecretFingerprint)
	if mapped := mapErr(err); mapped == domain.ErrConflict {
		return domain.ErrPendingTransfer
	} else {
		return mapped
	}
}

func (s *Store) GetTransferByID(ctx context.Context, id uuid.UUID) (domain.TicketTransfer, error) {
	return scanTransfer(s.pool.QueryRow(ctx, transferSelect+` WHERE id=$1`, id))
}

func (s *Store) GetTransferByTokenHash(ctx context.Context, tokenHash string) (domain.TicketTransfer, error) {
	return scanTransfer(s.pool.QueryRow(ctx, transferSelect+` WHERE token_hash=$1`, tokenHash))
}

func (s *Store) GetPendingTransferByTicket(ctx context.Context, ticketID uuid.UUID) (domain.TicketTransfer, error) {
	return scanTransfer(s.pool.QueryRow(ctx, transferSelect+` WHERE ticket_id=$1 AND status='pending'`, ticketID))
}

func (s *Store) ListTransfersByTicket(ctx context.Context, ticketID uuid.UUID) ([]domain.TicketTransfer, error) {
	rows, err := s.pool.Query(ctx, transferSelect+` WHERE ticket_id=$1 ORDER BY created_at DESC`, ticketID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectTransfers(rows)
}

func (s *Store) ListTransfersByEvent(ctx context.Context, eventID uuid.UUID) ([]domain.EventTransferRow, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT tr.id, tr.ticket_id, tr.from_user_id, tr.from_holder_name, tr.from_holder_email, tr.to_holder_name, tr.to_email,
		       tr.token_hash, tr.status, tr.expires_at, tr.created_at, tr.accepted_at, tr.accepted_by_user_id,
		       tr.previous_secret_fingerprint, tr.new_secret_fingerprint,
		       t.status, t.seat_label, z.name, z.code, t.external_ref
		FROM ticket_transfers tr
		JOIN tickets t ON t.id = tr.ticket_id
		JOIN zones z ON z.id = t.zone_id
		WHERE t.event_id=$1
		ORDER BY tr.created_at DESC
	`, eventID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.EventTransferRow
	for rows.Next() {
		var row domain.EventTransferRow
		if err := scanTransferInto(rows, &row.Transfer, &row.TicketStatus, &row.SeatLabel, &row.ZoneName, &row.ZoneCode, &row.ExternalRef); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (s *Store) ExpirePendingTransfers(ctx context.Context, now time.Time, ticketID *uuid.UUID) error {
	if ticketID != nil {
		_, err := s.pool.Exec(ctx, `
			UPDATE ticket_transfers SET status='expired'
			WHERE status='pending' AND expires_at <= $1 AND ticket_id=$2
		`, now, *ticketID)
		return err
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE ticket_transfers SET status='expired'
		WHERE status='pending' AND expires_at <= $1
	`, now)
	return err
}

func (s *Store) CancelTransfer(ctx context.Context, id uuid.UUID) (domain.TicketTransfer, error) {
	row := s.pool.QueryRow(ctx, `
		UPDATE ticket_transfers SET status='cancelled'
		WHERE id=$1 AND status='pending'
		RETURNING id, ticket_id, from_user_id, from_holder_name, from_holder_email, to_holder_name, to_email,
		          token_hash, status, expires_at, created_at, accepted_at, accepted_by_user_id,
		          previous_secret_fingerprint, new_secret_fingerprint
	`, id)
	transfer, err := scanTransfer(row)
	if errors.Is(err, domain.ErrNotFound) {
		return domain.TicketTransfer{}, domain.ErrTransferNotPending
	}
	return transfer, err
}

func (s *Store) AcceptTransfer(ctx context.Context, tokenHash string, actorID *uuid.UUID, now time.Time) (domain.TransferPreview, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.TransferPreview{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	transfer, err := scanTransfer(tx.QueryRow(ctx, transferSelect+` WHERE token_hash=$1 FOR UPDATE`, tokenHash))
	if err != nil {
		return domain.TransferPreview{}, err
	}

	ticket, err := scanTicket(tx.QueryRow(ctx, ticketSelect+` WHERE id=$1 FOR UPDATE`, transfer.TicketID))
	if err != nil {
		return domain.TransferPreview{}, err
	}

	if transfer.Status == domain.TransferPending && !transfer.ExpiresAt.After(now) {
		if _, err := tx.Exec(ctx, `UPDATE ticket_transfers SET status='expired' WHERE id=$1 AND status='pending'`, transfer.ID); err != nil {
			return domain.TransferPreview{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return domain.TransferPreview{}, err
		}
		return domain.TransferPreview{}, domain.ErrTransferExpired
	}
	if transfer.Status != domain.TransferPending {
		return domain.TransferPreview{}, domain.ErrTransferNotPending
	}
	if ticket.Status != domain.TicketValid {
		return domain.TransferPreview{}, domain.ErrTicketNotTransferable
	}

	previousFingerprint := crypto.SecretFingerprint(ticket.TOTPSecret)
	secret, err := crypto.NewTicketSecret()
	if err != nil {
		return domain.TransferPreview{}, err
	}
	nextFingerprint := crypto.SecretFingerprint(secret)

	if _, err := tx.Exec(ctx, `
		UPDATE tickets
		SET holder_name=$2, holder_email=$3, totp_secret=$4
		WHERE id=$1
	`, ticket.ID, transfer.ToHolderName, transfer.ToEmail, secret); err != nil {
		return domain.TransferPreview{}, err
	}

	acceptedAt := now
	if _, err := tx.Exec(ctx, `
		UPDATE ticket_transfers
		SET status='accepted', accepted_at=$2, accepted_by_user_id=$3,
		    previous_secret_fingerprint=$4, new_secret_fingerprint=$5
		WHERE id=$1
	`, transfer.ID, acceptedAt, actorID, previousFingerprint, nextFingerprint); err != nil {
		return domain.TransferPreview{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.TransferPreview{}, err
	}

	ticket.HolderName = transfer.ToHolderName
	ticket.HolderEmail = transfer.ToEmail
	ticket.TOTPSecret = secret
	transfer.Status = domain.TransferAccepted
	transfer.AcceptedAt = &acceptedAt
	transfer.AcceptedByUserID = actorID
	transfer.PreviousSecretFingerprint = &previousFingerprint
	transfer.NewSecretFingerprint = &nextFingerprint

	event, err := s.GetEventByID(ctx, ticket.EventID)
	if err != nil {
		return domain.TransferPreview{}, err
	}
	zone, err := s.GetZoneByID(ctx, ticket.ZoneID)
	if err != nil {
		return domain.TransferPreview{}, err
	}
	return domain.TransferPreview{Transfer: transfer, Ticket: ticket, Event: event, Zone: zone}, nil
}

func scanTransfer(row pgx.Row) (domain.TicketTransfer, error) {
	var t domain.TicketTransfer
	err := row.Scan(
		&t.ID, &t.TicketID, &t.FromUserID, &t.FromHolderName, &t.FromHolderEmail, &t.ToHolderName, &t.ToEmail,
		&t.TokenHash, &t.Status, &t.ExpiresAt, &t.CreatedAt, &t.AcceptedAt, &t.AcceptedByUserID,
		&t.PreviousSecretFingerprint, &t.NewSecretFingerprint,
	)
	return t, mapErr(err)
}

func scanTransferInto(rows pgx.Rows, t *domain.TicketTransfer, extra ...any) error {
	dest := []any{
		&t.ID, &t.TicketID, &t.FromUserID, &t.FromHolderName, &t.FromHolderEmail, &t.ToHolderName, &t.ToEmail,
		&t.TokenHash, &t.Status, &t.ExpiresAt, &t.CreatedAt, &t.AcceptedAt, &t.AcceptedByUserID,
		&t.PreviousSecretFingerprint, &t.NewSecretFingerprint,
	}
	dest = append(dest, extra...)
	return rows.Scan(dest...)
}

func collectTransfers(rows pgx.Rows) ([]domain.TicketTransfer, error) {
	var out []domain.TicketTransfer
	for rows.Next() {
		t, err := scanTransfer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
