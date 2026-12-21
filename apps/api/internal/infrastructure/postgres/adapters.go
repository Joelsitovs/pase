package postgres

import (
	"context"
	"time"

	"github.com/Joelsitovs/pase/apps/api/internal/domain"
	"github.com/google/uuid"
)

type Users struct{ *Store }

func (u Users) Create(ctx context.Context, user domain.User) error { return u.Store.Create(ctx, user) }
func (u Users) GetByEmail(ctx context.Context, email string) (domain.User, error) {
	return u.Store.GetByEmail(ctx, email)
}
func (u Users) GetByID(ctx context.Context, id uuid.UUID) (domain.User, error) {
	return u.Store.GetByID(ctx, id)
}
func (u Users) UpsertByEmail(ctx context.Context, user domain.User) (domain.User, error) {
	return u.Store.UpsertByEmail(ctx, user)
}

type Sessions struct{ *Store }

func (s Sessions) Create(ctx context.Context, session domain.Session) error {
	return s.Store.CreateSession(ctx, session)
}
func (s Sessions) GetByHash(ctx context.Context, tokenHash string) (domain.Session, error) {
	return s.Store.GetSessionByHash(ctx, tokenHash)
}
func (s Sessions) DeleteByHash(ctx context.Context, tokenHash string) error {
	return s.Store.DeleteSessionByHash(ctx, tokenHash)
}
func (s Sessions) DeleteExpired(ctx context.Context, now time.Time) error {
	return s.Store.DeleteExpiredSessions(ctx, now)
}

type Events struct{ *Store }

func (e Events) Create(ctx context.Context, event domain.Event) error {
	return e.Store.CreateEvent(ctx, event)
}
func (e Events) Update(ctx context.Context, event domain.Event) error {
	return e.Store.UpdateEvent(ctx, event)
}
func (e Events) Delete(ctx context.Context, id uuid.UUID) error { return e.Store.DeleteEvent(ctx, id) }
func (e Events) GetByID(ctx context.Context, id uuid.UUID) (domain.Event, error) {
	return e.Store.GetEventByID(ctx, id)
}
func (e Events) GetBySlug(ctx context.Context, slug string) (domain.Event, error) {
	return e.Store.GetEventBySlug(ctx, slug)
}
func (e Events) List(ctx context.Context) ([]domain.Event, error) { return e.Store.ListEvents(ctx) }
func (e Events) UpsertBySlug(ctx context.Context, event domain.Event) (domain.Event, error) {
	return e.Store.UpsertEventBySlug(ctx, event)
}

type Zones struct{ *Store }

func (z Zones) Create(ctx context.Context, zone domain.Zone) error {
	return z.Store.CreateZone(ctx, zone)
}
func (z Zones) Update(ctx context.Context, zone domain.Zone) error {
	return z.Store.UpdateZone(ctx, zone)
}
func (z Zones) Delete(ctx context.Context, id uuid.UUID) error { return z.Store.DeleteZone(ctx, id) }
func (z Zones) GetByID(ctx context.Context, id uuid.UUID) (domain.Zone, error) {
	return z.Store.GetZoneByID(ctx, id)
}
func (z Zones) ListByEvent(ctx context.Context, eventID uuid.UUID) ([]domain.Zone, error) {
	return z.Store.ListZonesByEvent(ctx, eventID)
}
func (z Zones) UpsertByCode(ctx context.Context, zone domain.Zone) (domain.Zone, error) {
	return z.Store.UpsertZoneByCode(ctx, zone)
}

type Gates struct{ *Store }

func (g Gates) Create(ctx context.Context, gate domain.Gate) error {
	return g.Store.CreateGate(ctx, gate)
}
func (g Gates) Update(ctx context.Context, gate domain.Gate) error {
	return g.Store.UpdateGate(ctx, gate)
}
func (g Gates) Delete(ctx context.Context, id uuid.UUID) error { return g.Store.DeleteGate(ctx, id) }
func (g Gates) GetByID(ctx context.Context, id uuid.UUID) (domain.Gate, error) {
	return g.Store.GetGateByID(ctx, id)
}
func (g Gates) ListByEvent(ctx context.Context, eventID uuid.UUID) ([]domain.Gate, error) {
	return g.Store.ListGatesByEvent(ctx, eventID)
}
func (g Gates) UpsertByCode(ctx context.Context, gate domain.Gate) (domain.Gate, error) {
	return g.Store.UpsertGateByCode(ctx, gate)
}

type Tickets struct{ *Store }

func (t Tickets) Create(ctx context.Context, ticket domain.Ticket) error {
	return t.Store.CreateTicket(ctx, ticket)
}
func (t Tickets) Update(ctx context.Context, ticket domain.Ticket) error {
	return t.Store.UpdateTicket(ctx, ticket)
}
func (t Tickets) GetByID(ctx context.Context, id uuid.UUID) (domain.Ticket, error) {
	return t.Store.GetTicketByID(ctx, id)
}
func (t Tickets) ListByEvent(ctx context.Context, eventID uuid.UUID) ([]domain.Ticket, error) {
	return t.Store.ListTicketsByEvent(ctx, eventID)
}
func (t Tickets) ListByHolderEmail(ctx context.Context, email string) ([]domain.Ticket, error) {
	return t.Store.ListTicketsByHolderEmail(ctx, email)
}
func (t Tickets) ListAll(ctx context.Context) ([]domain.Ticket, error) {
	return t.Store.ListAllTickets(ctx)
}
func (t Tickets) UpsertByExternalRef(ctx context.Context, ticket domain.Ticket) (domain.Ticket, error) {
	return t.Store.UpsertTicketByExternalRef(ctx, ticket)
}

type AccessLogs struct{ *Store }

func (a AccessLogs) Create(ctx context.Context, log domain.AccessLog) error {
	return a.Store.CreateAccessLog(ctx, log)
}
func (a AccessLogs) ListByEvent(ctx context.Context, eventID uuid.UUID, limit int) ([]domain.AccessLog, error) {
	return a.Store.ListAccessLogsByEvent(ctx, eventID, limit)
}
func (a AccessLogs) LastGrantedByTicket(ctx context.Context, ticketID uuid.UUID) (*domain.AccessLog, error) {
	return a.Store.LastGrantedByTicket(ctx, ticketID)
}
func (a AccessLogs) CountInside(ctx context.Context, zoneID uuid.UUID) (int, error) {
	return a.Store.CountInside(ctx, zoneID)
}
