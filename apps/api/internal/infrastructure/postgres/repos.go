package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Joelsitovs/pase/apps/api/internal/application"
	"github.com/Joelsitovs/pase/apps/api/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) Pool() *pgxpool.Pool { return s.pool }

func mapErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return domain.ErrConflict
	}
	return err
}

func (s *Store) Create(ctx context.Context, user domain.User) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO users (id, email, password_hash, full_name, role, created_at)
		VALUES ($1,$2,$3,$4,$5,$6)
	`, user.ID, user.Email, user.PasswordHash, user.FullName, user.Role, user.CreatedAt)
	return mapErr(err)
}

func (s *Store) GetByEmail(ctx context.Context, email string) (domain.User, error) {
	return scanUser(s.pool.QueryRow(ctx, `
		SELECT id, email, password_hash, full_name, role, created_at FROM users WHERE email=$1
	`, email))
}

func (s *Store) GetUserByEmail(ctx context.Context, email string) (domain.User, error) {
	return s.GetByEmail(ctx, email)
}

func (s *Store) GetByID(ctx context.Context, id uuid.UUID) (domain.User, error) {
	return scanUser(s.pool.QueryRow(ctx, `
		SELECT id, email, password_hash, full_name, role, created_at FROM users WHERE id=$1
	`, id))
}

func (s *Store) UpsertByEmail(ctx context.Context, user domain.User) (domain.User, error) {
	row := s.pool.QueryRow(ctx, `
		INSERT INTO users (id, email, password_hash, full_name, role, created_at)
		VALUES ($1,$2,$3,$4,$5,$6)
		ON CONFLICT (email) DO UPDATE SET
			password_hash = EXCLUDED.password_hash,
			full_name = EXCLUDED.full_name,
			role = EXCLUDED.role
		RETURNING id, email, password_hash, full_name, role, created_at
	`, user.ID, user.Email, user.PasswordHash, user.FullName, user.Role, user.CreatedAt)
	return scanUser(row)
}

func scanUser(row pgx.Row) (domain.User, error) {
	var u domain.User
	err := row.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.FullName, &u.Role, &u.CreatedAt)
	return u, mapErr(err)
}

func (s *Store) CreateSession(ctx context.Context, session domain.Session) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO sessions (token_hash, user_id, expires_at, created_at)
		VALUES ($1,$2,$3,$4)
	`, session.TokenHash, session.UserID, session.ExpiresAt, session.CreatedAt)
	return mapErr(err)
}

func (s *Store) GetSessionByHash(ctx context.Context, tokenHash string) (domain.Session, error) {
	var sess domain.Session
	err := s.pool.QueryRow(ctx, `
		SELECT token_hash, user_id, expires_at, created_at FROM sessions WHERE token_hash=$1
	`, tokenHash).Scan(&sess.TokenHash, &sess.UserID, &sess.ExpiresAt, &sess.CreatedAt)
	return sess, mapErr(err)
}

func (s *Store) DeleteSessionByHash(ctx context.Context, tokenHash string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash=$1`, tokenHash)
	return err
}

func (s *Store) DeleteExpiredSessions(ctx context.Context, now time.Time) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE expires_at <= $1`, now)
	return err
}

func (s *Store) CreateEvent(ctx context.Context, event domain.Event) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO events (id, slug, name, venue_name, city, starts_at, ends_at, status, total_capacity, created_by, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
	`, event.ID, event.Slug, event.Name, event.VenueName, event.City, event.StartsAt, event.EndsAt, event.Status, event.TotalCapacity, event.CreatedBy, event.CreatedAt)
	return mapErr(err)
}

func (s *Store) UpdateEvent(ctx context.Context, event domain.Event) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE events SET slug=$2, name=$3, venue_name=$4, city=$5, starts_at=$6, ends_at=$7, status=$8, total_capacity=$9
		WHERE id=$1
	`, event.ID, event.Slug, event.Name, event.VenueName, event.City, event.StartsAt, event.EndsAt, event.Status, event.TotalCapacity)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *Store) DeleteEvent(ctx context.Context, id uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM events WHERE id=$1`, id)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *Store) GetEventByID(ctx context.Context, id uuid.UUID) (domain.Event, error) {
	return scanEvent(s.pool.QueryRow(ctx, eventSelect+` WHERE id=$1`, id))
}

func (s *Store) GetEventBySlug(ctx context.Context, slug string) (domain.Event, error) {
	return scanEvent(s.pool.QueryRow(ctx, eventSelect+` WHERE slug=$1`, slug))
}

func (s *Store) ListEvents(ctx context.Context) ([]domain.Event, error) {
	rows, err := s.pool.Query(ctx, eventSelect+` ORDER BY starts_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Event
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) UpsertEventBySlug(ctx context.Context, event domain.Event) (domain.Event, error) {
	row := s.pool.QueryRow(ctx, `
		INSERT INTO events (id, slug, name, venue_name, city, starts_at, ends_at, status, total_capacity, created_by, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		ON CONFLICT (slug) DO UPDATE SET
			name=EXCLUDED.name,
			venue_name=EXCLUDED.venue_name,
			city=EXCLUDED.city,
			starts_at=EXCLUDED.starts_at,
			ends_at=EXCLUDED.ends_at,
			status=EXCLUDED.status,
			total_capacity=EXCLUDED.total_capacity
		RETURNING id, slug, name, venue_name, city, starts_at, ends_at, status, total_capacity, created_by, created_at
	`, event.ID, event.Slug, event.Name, event.VenueName, event.City, event.StartsAt, event.EndsAt, event.Status, event.TotalCapacity, event.CreatedBy, event.CreatedAt)
	return scanEvent(row)
}

const eventSelect = `SELECT id, slug, name, venue_name, city, starts_at, ends_at, status, total_capacity, created_by, created_at FROM events`

func scanEvent(row pgx.Row) (domain.Event, error) {
	var e domain.Event
	err := row.Scan(&e.ID, &e.Slug, &e.Name, &e.VenueName, &e.City, &e.StartsAt, &e.EndsAt, &e.Status, &e.TotalCapacity, &e.CreatedBy, &e.CreatedAt)
	return e, mapErr(err)
}

func (s *Store) CreateZone(ctx context.Context, zone domain.Zone) error {
	zone.SyncReentry()
	_, err := s.pool.Exec(ctx, `
		INSERT INTO zones (id, event_id, name, code, capacity, color_hex, allow_reentry, reentry_policy, max_reentries, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
	`, zone.ID, zone.EventID, zone.Name, zone.Code, zone.Capacity, zone.ColorHex, zone.AllowReentry, zone.ReentryPolicy, zone.MaxReentries, zone.CreatedAt)
	return mapErr(err)
}

func (s *Store) UpdateZone(ctx context.Context, zone domain.Zone) error {
	zone.SyncReentry()
	tag, err := s.pool.Exec(ctx, `
		UPDATE zones SET name=$2, code=$3, capacity=$4, color_hex=$5, allow_reentry=$6, reentry_policy=$7, max_reentries=$8 WHERE id=$1
	`, zone.ID, zone.Name, zone.Code, zone.Capacity, zone.ColorHex, zone.AllowReentry, zone.ReentryPolicy, zone.MaxReentries)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *Store) DeleteZone(ctx context.Context, id uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM zones WHERE id=$1`, id)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *Store) GetZoneByID(ctx context.Context, id uuid.UUID) (domain.Zone, error) {
	return scanZone(s.pool.QueryRow(ctx, zoneSelect+` WHERE id=$1`, id))
}

func (s *Store) ListZonesByEvent(ctx context.Context, eventID uuid.UUID) ([]domain.Zone, error) {
	rows, err := s.pool.Query(ctx, zoneSelect+` WHERE event_id=$1 ORDER BY name`, eventID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Zone
	for rows.Next() {
		z, err := scanZone(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, z)
	}
	return out, rows.Err()
}

func (s *Store) UpsertZoneByCode(ctx context.Context, zone domain.Zone) (domain.Zone, error) {
	zone.SyncReentry()
	row := s.pool.QueryRow(ctx, `
		INSERT INTO zones (id, event_id, name, code, capacity, color_hex, allow_reentry, reentry_policy, max_reentries, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		ON CONFLICT (event_id, code) DO UPDATE SET
			name=EXCLUDED.name,
			capacity=EXCLUDED.capacity,
			color_hex=EXCLUDED.color_hex,
			allow_reentry=EXCLUDED.allow_reentry,
			reentry_policy=EXCLUDED.reentry_policy,
			max_reentries=EXCLUDED.max_reentries
		RETURNING id, event_id, name, code, capacity, color_hex, allow_reentry, reentry_policy, max_reentries, created_at
	`, zone.ID, zone.EventID, zone.Name, zone.Code, zone.Capacity, zone.ColorHex, zone.AllowReentry, zone.ReentryPolicy, zone.MaxReentries, zone.CreatedAt)
	return scanZone(row)
}

const zoneSelect = `SELECT id, event_id, name, code, capacity, color_hex, allow_reentry, reentry_policy, max_reentries, created_at FROM zones`

func scanZone(row pgx.Row) (domain.Zone, error) {
	var z domain.Zone
	err := row.Scan(&z.ID, &z.EventID, &z.Name, &z.Code, &z.Capacity, &z.ColorHex, &z.AllowReentry, &z.ReentryPolicy, &z.MaxReentries, &z.CreatedAt)
	if err != nil {
		return z, mapErr(err)
	}
	z.SyncReentry()
	return z, nil
}

func (s *Store) CreateGate(ctx context.Context, gate domain.Gate) error {
	syncGatePause(&gate)
	_, err := s.pool.Exec(ctx, `
		INSERT INTO gates (id, event_id, zone_id, name, code, status, is_paused, paused_reason, paused_at, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
	`, gate.ID, gate.EventID, gate.ZoneID, gate.Name, gate.Code, gate.Status, gate.IsPaused, gate.PausedReason, gate.PausedAt, gate.CreatedAt)
	return mapErr(err)
}

func (s *Store) UpdateGate(ctx context.Context, gate domain.Gate) error {
	syncGatePause(&gate)
	tag, err := s.pool.Exec(ctx, `
		UPDATE gates SET zone_id=$2, name=$3, code=$4, status=$5, is_paused=$6, paused_reason=$7, paused_at=$8 WHERE id=$1
	`, gate.ID, gate.ZoneID, gate.Name, gate.Code, gate.Status, gate.IsPaused, gate.PausedReason, gate.PausedAt)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *Store) DeleteGate(ctx context.Context, id uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM gates WHERE id=$1`, id)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *Store) GetGateByID(ctx context.Context, id uuid.UUID) (domain.Gate, error) {
	return scanGate(s.pool.QueryRow(ctx, gateSelect+` WHERE id=$1`, id))
}

func (s *Store) ListGatesByEvent(ctx context.Context, eventID uuid.UUID) ([]domain.Gate, error) {
	rows, err := s.pool.Query(ctx, gateSelect+` WHERE event_id=$1 ORDER BY name`, eventID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Gate
	for rows.Next() {
		g, err := scanGate(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (s *Store) UpsertGateByCode(ctx context.Context, gate domain.Gate) (domain.Gate, error) {
	syncGatePause(&gate)
	row := s.pool.QueryRow(ctx, `
		INSERT INTO gates (id, event_id, zone_id, name, code, status, is_paused, paused_reason, paused_at, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		ON CONFLICT (event_id, code) DO UPDATE SET
			zone_id=EXCLUDED.zone_id,
			name=EXCLUDED.name,
			status=EXCLUDED.status,
			is_paused=EXCLUDED.is_paused,
			paused_reason=EXCLUDED.paused_reason,
			paused_at=EXCLUDED.paused_at
		RETURNING id, event_id, zone_id, name, code, status, is_paused, paused_reason, paused_at, created_at
	`, gate.ID, gate.EventID, gate.ZoneID, gate.Name, gate.Code, gate.Status, gate.IsPaused, gate.PausedReason, gate.PausedAt, gate.CreatedAt)
	return scanGate(row)
}

const gateSelect = `SELECT id, event_id, zone_id, name, code, status, is_paused, paused_reason, paused_at, created_at FROM gates`

func scanGate(row pgx.Row) (domain.Gate, error) {
	var g domain.Gate
	err := row.Scan(&g.ID, &g.EventID, &g.ZoneID, &g.Name, &g.Code, &g.Status, &g.IsPaused, &g.PausedReason, &g.PausedAt, &g.CreatedAt)
	return g, mapErr(err)
}

func syncGatePause(gate *domain.Gate) {
	if gate.Status == domain.GatePaused {
		gate.IsPaused = true
		return
	}
	if gate.IsPaused {
		gate.Status = domain.GatePaused
		return
	}
	gate.Status = domain.GateActive
	gate.IsPaused = false
	gate.PausedReason = nil
	gate.PausedAt = nil
}

func (s *Store) PauseGate(ctx context.Context, id uuid.UUID, reason string, at time.Time) (domain.Gate, error) {
	row := s.pool.QueryRow(ctx, `
		UPDATE gates
		SET status='paused', is_paused=TRUE, paused_reason=$2, paused_at=$3
		WHERE id=$1
		RETURNING id, event_id, zone_id, name, code, status, is_paused, paused_reason, paused_at, created_at
	`, id, reason, at)
	return scanGate(row)
}

func (s *Store) ResumeGate(ctx context.Context, id uuid.UUID) (domain.Gate, error) {
	row := s.pool.QueryRow(ctx, `
		UPDATE gates
		SET status='active', is_paused=FALSE, paused_reason=NULL, paused_at=NULL
		WHERE id=$1
		RETURNING id, event_id, zone_id, name, code, status, is_paused, paused_reason, paused_at, created_at
	`, id)
	return scanGate(row)
}

func (s *Store) UnpauseAllGates(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE gates
		SET status='active', is_paused=FALSE, paused_reason=NULL, paused_at=NULL
		WHERE is_paused = TRUE OR status = 'paused'
	`)
	return err
}

func (s *Store) CreateTicket(ctx context.Context, ticket domain.Ticket) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO tickets (id, event_id, zone_id, holder_name, holder_email, seat_label, totp_secret, status, checked_in_at, exited_at, reentries_used, last_gate_id, external_ref, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
	`, ticket.ID, ticket.EventID, ticket.ZoneID, ticket.HolderName, ticket.HolderEmail, ticket.SeatLabel, ticket.TOTPSecret, ticket.Status, ticket.CheckedInAt, ticket.ExitedAt, ticket.ReentriesUsed, ticket.LastGateID, ticket.ExternalRef, ticket.CreatedAt)
	return mapErr(err)
}

func (s *Store) UpdateTicket(ctx context.Context, ticket domain.Ticket) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE tickets SET zone_id=$2, holder_name=$3, holder_email=$4, seat_label=$5, status=$6, checked_in_at=$7, exited_at=$8, reentries_used=$9, last_gate_id=$10, external_ref=$11
		WHERE id=$1
	`, ticket.ID, ticket.ZoneID, ticket.HolderName, ticket.HolderEmail, ticket.SeatLabel, ticket.Status, ticket.CheckedInAt, ticket.ExitedAt, ticket.ReentriesUsed, ticket.LastGateID, ticket.ExternalRef)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *Store) GetTicketByID(ctx context.Context, id uuid.UUID) (domain.Ticket, error) {
	return scanTicket(s.pool.QueryRow(ctx, ticketSelect+` WHERE id=$1`, id))
}

func (s *Store) ListTicketsByEvent(ctx context.Context, eventID uuid.UUID) ([]domain.Ticket, error) {
	rows, err := s.pool.Query(ctx, ticketSelect+` WHERE event_id=$1 ORDER BY created_at`, eventID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectTickets(rows)
}

func (s *Store) ListTicketsByHolderEmail(ctx context.Context, email string) ([]domain.Ticket, error) {
	rows, err := s.pool.Query(ctx, ticketSelect+` WHERE lower(holder_email)=lower($1) ORDER BY created_at`, email)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectTickets(rows)
}

func (s *Store) ListAllTickets(ctx context.Context) ([]domain.Ticket, error) {
	rows, err := s.pool.Query(ctx, ticketSelect+` ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectTickets(rows)
}

func (s *Store) UpsertTicketByExternalRef(ctx context.Context, ticket domain.Ticket) (domain.Ticket, error) {
	if ticket.ExternalRef == nil {
		return domain.Ticket{}, fmt.Errorf("external ref required")
	}
	row := s.pool.QueryRow(ctx, `
		INSERT INTO tickets (id, event_id, zone_id, holder_name, holder_email, seat_label, totp_secret, status, checked_in_at, exited_at, reentries_used, last_gate_id, external_ref, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
		ON CONFLICT (event_id, external_ref) DO UPDATE SET
			zone_id=EXCLUDED.zone_id,
			holder_name=EXCLUDED.holder_name,
			holder_email=EXCLUDED.holder_email,
			seat_label=EXCLUDED.seat_label,
			status=EXCLUDED.status,
			checked_in_at=EXCLUDED.checked_in_at,
			exited_at=EXCLUDED.exited_at,
			reentries_used=EXCLUDED.reentries_used,
			last_gate_id=EXCLUDED.last_gate_id
		RETURNING id, event_id, zone_id, holder_name, holder_email, seat_label, totp_secret, status, checked_in_at, exited_at, reentries_used, last_gate_id, external_ref, created_at
	`, ticket.ID, ticket.EventID, ticket.ZoneID, ticket.HolderName, ticket.HolderEmail, ticket.SeatLabel, ticket.TOTPSecret, ticket.Status, ticket.CheckedInAt, ticket.ExitedAt, ticket.ReentriesUsed, ticket.LastGateID, ticket.ExternalRef, ticket.CreatedAt)
	return scanTicket(row)
}

const ticketSelect = `SELECT id, event_id, zone_id, holder_name, holder_email, seat_label, totp_secret, status, checked_in_at, exited_at, reentries_used, last_gate_id, external_ref, created_at FROM tickets`

func collectTickets(rows pgx.Rows) ([]domain.Ticket, error) {
	var out []domain.Ticket
	for rows.Next() {
		t, err := scanTicket(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func scanTicket(row pgx.Row) (domain.Ticket, error) {
	var t domain.Ticket
	err := row.Scan(&t.ID, &t.EventID, &t.ZoneID, &t.HolderName, &t.HolderEmail, &t.SeatLabel, &t.TOTPSecret, &t.Status, &t.CheckedInAt, &t.ExitedAt, &t.ReentriesUsed, &t.LastGateID, &t.ExternalRef, &t.CreatedAt)
	return t, mapErr(err)
}

func (s *Store) CreateAccessLog(ctx context.Context, log domain.AccessLog) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO access_logs (id, event_id, ticket_id, gate_id, operator_id, action, result, reason, scanned_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
	`, log.ID, log.EventID, log.TicketID, log.GateID, log.OperatorID, log.Action, log.Result, log.Reason, log.ScannedAt)
	return mapErr(err)
}

func (s *Store) ListAccessLogsByEvent(ctx context.Context, eventID uuid.UUID, limit int) ([]domain.AccessLog, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, event_id, ticket_id, gate_id, operator_id, action, result, reason, scanned_at
		FROM access_logs WHERE event_id=$1 ORDER BY scanned_at DESC LIMIT $2
	`, eventID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.AccessLog
	for rows.Next() {
		var l domain.AccessLog
		if err := rows.Scan(&l.ID, &l.EventID, &l.TicketID, &l.GateID, &l.OperatorID, &l.Action, &l.Result, &l.Reason, &l.ScannedAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Store) LastGrantedByTicket(ctx context.Context, ticketID uuid.UUID) (*domain.AccessLog, error) {
	var l domain.AccessLog
	err := s.pool.QueryRow(ctx, `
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

func (s *Store) CountInside(ctx context.Context, zoneID uuid.UUID) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM tickets t
		WHERE t.zone_id = $1
		  AND t.status = 'checked_in'
	`, zoneID).Scan(&n)
	return n, err
}

func (s *Store) AccessTimeline(ctx context.Context, eventID uuid.UUID, since time.Time) ([]application.TimelineBucket, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT date_trunc('minute', scanned_at) AS bucket,
		       COUNT(*) FILTER (WHERE result = 'granted') AS granted,
		       COUNT(*) FILTER (WHERE result <> 'granted') AS rejected
		FROM access_logs
		WHERE event_id=$1 AND scanned_at >= $2
		GROUP BY 1
		ORDER BY 1
	`, eventID, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]application.TimelineBucket, 0)
	for rows.Next() {
		var b application.TimelineBucket
		if err := rows.Scan(&b.Bucket, &b.Granted, &b.Rejected); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Store) RejectionBreakdown(ctx context.Context, eventID uuid.UUID) (map[string]int, error) {
	out := map[string]int{
		string(domain.ResultRejectedExpiredQR):    0,
		string(domain.ResultRejectedAlreadyUsed):  0,
		string(domain.ResultRejectedWrongZone):    0,
		string(domain.ResultRejectedRevoked):      0,
		string(domain.ResultRejectedInvalidQR):    0,
		string(domain.ResultRejectedCapacityFull):      0,
		string(domain.ResultRejectedGatePaused):        0,
		string(domain.ResultRejectedReentryNotAllowed): 0,
		string(domain.ResultRejectedReentryLimit):      0,
	}
	rows, err := s.pool.Query(ctx, `
		SELECT result, COUNT(*)
		FROM access_logs
		WHERE event_id=$1 AND result <> 'granted'
		GROUP BY result
	`, eventID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var result string
		var n int
		if err := rows.Scan(&result, &n); err != nil {
			return nil, err
		}
		out[result] = n
	}
	return out, rows.Err()
}

func (s *Store) GateThroughput(ctx context.Context, eventID uuid.UUID) ([]application.GateThroughput, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT g.id, g.name, g.code,
		       COUNT(*) FILTER (WHERE l.result = 'granted') AS granted,
		       COUNT(*) FILTER (WHERE l.result <> 'granted') AS rejected,
		       COUNT(l.id) AS total
		FROM gates g
		LEFT JOIN access_logs l ON l.gate_id = g.id
		WHERE g.event_id=$1
		GROUP BY g.id, g.name, g.code
		ORDER BY g.name
	`, eventID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]application.GateThroughput, 0)
	for rows.Next() {
		var g application.GateThroughput
		if err := rows.Scan(&g.GateID, &g.Name, &g.Code, &g.Granted, &g.Rejected, &g.Total); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (s *Store) CountExpiredAttempts(ctx context.Context, ticketID uuid.UUID, since time.Time) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM access_logs
		WHERE ticket_id=$1 AND result='rejected_expired_qr' AND scanned_at >= $2
	`, ticketID, since).Scan(&n)
	return n, err
}
