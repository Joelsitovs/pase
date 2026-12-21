package postgres

import (
	"context"
	"time"

	"github.com/Joelsitovs/pase/apps/api/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const alertSelect = `
	SELECT id, event_id, ticket_id, gate_id, alert_type, severity, title, description,
	       occurrences, status, action_taken, created_at, updated_at, resolved_at, resolved_by_user_id
	FROM security_alerts
`

func (s *Store) CreateAlert(ctx context.Context, alert domain.SecurityAlertRecord) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO security_alerts (
			id, event_id, ticket_id, gate_id, alert_type, severity, title, description,
			occurrences, status, action_taken, created_at, updated_at, resolved_at, resolved_by_user_id
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
	`, alert.ID, alert.EventID, alert.TicketID, alert.GateID, alert.AlertType, alert.Severity, alert.Title, alert.Description,
		alert.Occurrences, alert.Status, alert.ActionTaken, alert.CreatedAt, alert.UpdatedAt, alert.ResolvedAt, alert.ResolvedByUserID)
	return mapErr(err)
}

func (s *Store) GetAlertByID(ctx context.Context, id uuid.UUID) (domain.SecurityAlertRecord, error) {
	return scanAlert(s.pool.QueryRow(ctx, alertSelect+` WHERE id=$1`, id))
}

func (s *Store) ListAlertsByEvent(ctx context.Context, eventID uuid.UUID, recentSince time.Time) ([]domain.SecurityAlertRecord, error) {
	rows, err := s.pool.Query(ctx, alertSelect+`
		WHERE event_id=$1 AND (status='open' OR updated_at >= $2)
		ORDER BY CASE WHEN status='open' THEN 0 ELSE 1 END, updated_at DESC
		LIMIT 80
	`, eventID, recentSince)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.SecurityAlertRecord, 0)
	for rows.Next() {
		alert, err := scanAlert(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, alert)
	}
	return out, rows.Err()
}

func (s *Store) FindOpenTicketAlert(ctx context.Context, eventID, ticketID uuid.UUID, alertType domain.AlertType) (*domain.SecurityAlertRecord, error) {
	alert, err := scanAlert(s.pool.QueryRow(ctx, alertSelect+`
		WHERE event_id=$1 AND ticket_id=$2 AND alert_type=$3 AND status='open'
		LIMIT 1
	`, eventID, ticketID, alertType))
	if err != nil {
		if err == domain.ErrNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &alert, nil
}

func (s *Store) FindOpenGateAlert(ctx context.Context, eventID, gateID uuid.UUID, alertType domain.AlertType) (*domain.SecurityAlertRecord, error) {
	alert, err := scanAlert(s.pool.QueryRow(ctx, alertSelect+`
		WHERE event_id=$1 AND gate_id=$2 AND alert_type=$3 AND status='open'
		LIMIT 1
	`, eventID, gateID, alertType))
	if err != nil {
		if err == domain.ErrNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &alert, nil
}

func (s *Store) IncrementAlert(ctx context.Context, id uuid.UUID, occurrences int, severity domain.AlertSeverity, description string, at time.Time) (domain.SecurityAlertRecord, error) {
	row := s.pool.QueryRow(ctx, `
		UPDATE security_alerts
		SET occurrences=$2, severity=$3, description=$4, updated_at=$5
		WHERE id=$1
		RETURNING id, event_id, ticket_id, gate_id, alert_type, severity, title, description,
		          occurrences, status, action_taken, created_at, updated_at, resolved_at, resolved_by_user_id
	`, id, occurrences, severity, description, at)
	return scanAlert(row)
}

func (s *Store) ResolveAlert(ctx context.Context, id, actorID uuid.UUID, actionTaken *string, at time.Time) (domain.SecurityAlertRecord, error) {
	row := s.pool.QueryRow(ctx, `
		UPDATE security_alerts
		SET status='resolved', action_taken=$2, resolved_at=$3, resolved_by_user_id=$4, updated_at=$3
		WHERE id=$1 AND status='open'
		RETURNING id, event_id, ticket_id, gate_id, alert_type, severity, title, description,
		          occurrences, status, action_taken, created_at, updated_at, resolved_at, resolved_by_user_id
	`, id, actionTaken, at, actorID)
	return scanAlert(row)
}

func (s *Store) ResolveOpenAlertsByTicket(ctx context.Context, ticketID, actorID uuid.UUID, actionTaken string, at time.Time) ([]domain.SecurityAlertRecord, error) {
	rows, err := s.pool.Query(ctx, `
		UPDATE security_alerts
		SET status='resolved', action_taken=$2, resolved_at=$3, resolved_by_user_id=$4, updated_at=$3
		WHERE ticket_id=$1 AND status='open'
		RETURNING id, event_id, ticket_id, gate_id, alert_type, severity, title, description,
		          occurrences, status, action_taken, created_at, updated_at, resolved_at, resolved_by_user_id
	`, ticketID, actionTaken, at, actorID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.SecurityAlertRecord, 0)
	for rows.Next() {
		alert, err := scanAlert(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, alert)
	}
	return out, rows.Err()
}

func (s *Store) CountTicketResultSince(ctx context.Context, ticketID uuid.UUID, result domain.AccessResult, since time.Time) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM access_logs
		WHERE ticket_id=$1 AND result=$2 AND scanned_at >= $3
	`, ticketID, result, since).Scan(&n)
	return n, err
}

func (s *Store) CountGateRejectionsSince(ctx context.Context, gateID uuid.UUID, since time.Time) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM access_logs
		WHERE gate_id=$1 AND result <> 'granted' AND result <> 'rejected_gate_paused' AND scanned_at >= $2
	`, gateID, since).Scan(&n)
	return n, err
}

func (s *Store) CountGateScansSince(ctx context.Context, gateID uuid.UUID, since time.Time) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM access_logs
		WHERE gate_id=$1 AND scanned_at >= $2
	`, gateID, since).Scan(&n)
	return n, err
}

func (s *Store) CountGatePausedAttemptsSince(ctx context.Context, gateID uuid.UUID, since time.Time) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM access_logs
		WHERE gate_id=$1 AND result='rejected_gate_paused' AND scanned_at >= $2
	`, gateID, since).Scan(&n)
	return n, err
}

func (s *Store) DeleteAllAlerts(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM security_alerts`)
	return err
}

func scanAlert(row pgx.Row) (domain.SecurityAlertRecord, error) {
	var a domain.SecurityAlertRecord
	err := row.Scan(
		&a.ID, &a.EventID, &a.TicketID, &a.GateID, &a.AlertType, &a.Severity, &a.Title, &a.Description,
		&a.Occurrences, &a.Status, &a.ActionTaken, &a.CreatedAt, &a.UpdatedAt, &a.ResolvedAt, &a.ResolvedByUserID,
	)
	return a, mapErr(err)
}
