package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/Joelsitovs/pase/apps/api/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (s *Store) GetWebhookByIdempotencyKey(ctx context.Context, key string) (domain.WebhookDelivery, error) {
	return scanWebhook(s.pool.QueryRow(ctx, webhookSelect+` WHERE idempotency_key=$1`, key))
}

func (s *Store) InsertWebhookDelivery(ctx context.Context, d domain.WebhookDelivery) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO webhook_deliveries (id, event_id, idempotency_key, provider_name, payload_sha256, tickets_synced, status, received_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
	`, d.ID, d.EventID, d.IdempotencyKey, d.ProviderName, d.PayloadSHA256, d.TicketsSynced, d.Status, d.ReceivedAt)
	return mapErr(err)
}

func (s *Store) ListWebhookDeliveries(ctx context.Context, eventID uuid.UUID, limit int) ([]domain.WebhookDelivery, error) {
	if limit <= 0 {
		limit = 40
	}
	rows, err := s.pool.Query(ctx, webhookSelect+` WHERE event_id=$1 ORDER BY received_at DESC LIMIT $2`, eventID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.WebhookDelivery
	for rows.Next() {
		d, err := scanWebhook(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) GetZoneByEventAndCode(ctx context.Context, eventID uuid.UUID, code string) (domain.Zone, error) {
	return scanZone(s.pool.QueryRow(ctx, zoneSelect+` WHERE event_id=$1 AND code=$2`, eventID, strings.ToUpper(strings.TrimSpace(code))))
}

func (s *Store) ListAuditRows(ctx context.Context, eventID uuid.UUID, filter domain.AuditFilter, limit int) ([]domain.AuditRow, error) {
	if limit <= 0 {
		limit = 500
	}
	query := `
		SELECT
			l.id, l.event_id, l.ticket_id,
			COALESCE(t.holder_name, ''), COALESCE(t.holder_email, ''),
			COALESCE(z.name, ''), COALESCE(z.code, ''),
			l.gate_id, COALESCE(g.name, ''), COALESCE(g.code, ''),
			l.operator_id, COALESCE(u.full_name, ''),
			l.action, l.result, l.reason, l.scanned_at
		FROM access_logs l
		LEFT JOIN tickets t ON t.id = l.ticket_id
		LEFT JOIN gates g ON g.id = l.gate_id
		LEFT JOIN zones z ON z.id = COALESCE(t.zone_id, g.zone_id)
		LEFT JOIN users u ON u.id = l.operator_id
		WHERE l.event_id = $1
	`
	args := []any{eventID}
	if filter.Result != "" {
		args = append(args, filter.Result)
		query += fmt.Sprintf(` AND l.result = $%d`, len(args))
	}
	if filter.GateID != nil {
		args = append(args, *filter.GateID)
		query += fmt.Sprintf(` AND l.gate_id = $%d`, len(args))
	}
	args = append(args, limit)
	query += fmt.Sprintf(` ORDER BY l.scanned_at DESC LIMIT $%d`, len(args))

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.AuditRow
	for rows.Next() {
		var row domain.AuditRow
		if err := rows.Scan(
			&row.ID, &row.EventID, &row.TicketID,
			&row.HolderName, &row.HolderEmail,
			&row.ZoneName, &row.ZoneCode,
			&row.GateID, &row.GateName, &row.GateCode,
			&row.OperatorID, &row.OperatorName,
			&row.Action, &row.Result, &row.Reason, &row.ScannedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

const webhookSelect = `SELECT id, event_id, idempotency_key, provider_name, payload_sha256, tickets_synced, status, received_at FROM webhook_deliveries`

func scanWebhook(row pgx.Row) (domain.WebhookDelivery, error) {
	var d domain.WebhookDelivery
	err := row.Scan(&d.ID, &d.EventID, &d.IdempotencyKey, &d.ProviderName, &d.PayloadSHA256, &d.TicketsSynced, &d.Status, &d.ReceivedAt)
	return d, mapErr(err)
}
