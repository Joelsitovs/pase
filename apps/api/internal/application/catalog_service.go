package application

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/Joelsitovs/pase/apps/api/internal/domain"
	"github.com/Joelsitovs/pase/apps/api/internal/infrastructure/crypto"
	"github.com/google/uuid"
)

var slugRe = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
var hexColorRe = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

type CatalogService struct {
	events  EventRepository
	zones   ZoneRepository
	gates   GateRepository
	tickets TicketRepository
	logs    AccessLogRepository
	clock   Clock
	qr      *crypto.Engine
}

func NewCatalogService(
	events EventRepository,
	zones ZoneRepository,
	gates GateRepository,
	tickets TicketRepository,
	logs AccessLogRepository,
	clock Clock,
	qr *crypto.Engine,
) *CatalogService {
	return &CatalogService{events: events, zones: zones, gates: gates, tickets: tickets, logs: logs, clock: clock, qr: qr}
}

type EventInput struct {
	Slug          string
	Name          string
	VenueName     string
	City          string
	StartsAt      time.Time
	EndsAt        time.Time
	Status        domain.EventStatus
	TotalCapacity int
}

func (s *CatalogService) ListEvents(ctx context.Context, actor domain.User) ([]domain.Event, error) {
	events, err := s.events.List(ctx)
	if err != nil {
		return nil, err
	}
	if actor.Role != domain.RoleAttendee {
		return events, nil
	}
	tickets, err := s.tickets.ListByHolderEmail(ctx, actor.Email)
	if err != nil {
		return nil, err
	}
	allowed := map[uuid.UUID]struct{}{}
	for _, t := range tickets {
		allowed[t.EventID] = struct{}{}
	}
	filtered := make([]domain.Event, 0)
	for _, e := range events {
		if _, ok := allowed[e.ID]; ok {
			filtered = append(filtered, e)
		}
	}
	return filtered, nil
}

func (s *CatalogService) GetEvent(ctx context.Context, actor domain.User, id uuid.UUID) (domain.Event, error) {
	event, err := s.events.GetByID(ctx, id)
	if err != nil {
		return domain.Event{}, err
	}
	if err := s.ensureEventVisible(ctx, actor, event.ID); err != nil {
		return domain.Event{}, err
	}
	return event, nil
}

func (s *CatalogService) CreateEvent(ctx context.Context, actor domain.User, in EventInput) (domain.Event, error) {
	if actor.Role != domain.RoleOrganizer {
		return domain.Event{}, domain.ErrForbidden
	}
	event, err := s.normalizeEvent(in, actor.ID)
	if err != nil {
		return domain.Event{}, err
	}
	event.ID = uuid.New()
	event.CreatedAt = s.clock.Now()
	if err := s.events.Create(ctx, event); err != nil {
		return domain.Event{}, err
	}
	return event, nil
}

func (s *CatalogService) UpdateEvent(ctx context.Context, actor domain.User, id uuid.UUID, in EventInput) (domain.Event, error) {
	if actor.Role != domain.RoleOrganizer {
		return domain.Event{}, domain.ErrForbidden
	}
	existing, err := s.events.GetByID(ctx, id)
	if err != nil {
		return domain.Event{}, err
	}
	event, err := s.normalizeEvent(in, existing.CreatedBy)
	if err != nil {
		return domain.Event{}, err
	}
	event.ID = existing.ID
	event.CreatedAt = existing.CreatedAt
	if err := s.events.Update(ctx, event); err != nil {
		return domain.Event{}, err
	}
	return event, nil
}

func (s *CatalogService) DeleteEvent(ctx context.Context, actor domain.User, id uuid.UUID) error {
	if actor.Role != domain.RoleOrganizer {
		return domain.ErrForbidden
	}
	return s.events.Delete(ctx, id)
}

func (s *CatalogService) ListZones(ctx context.Context, actor domain.User, eventID uuid.UUID) ([]domain.Zone, error) {
	if err := s.ensureEventVisible(ctx, actor, eventID); err != nil {
		return nil, err
	}
	return s.zones.ListByEvent(ctx, eventID)
}

type ZoneInput struct {
	Name          string
	Code          string
	Capacity      int
	ColorHex      string
	AllowReentry  bool
	ReentryPolicy domain.ReentryPolicy
	MaxReentries  int
}

func (s *CatalogService) CreateZone(ctx context.Context, actor domain.User, eventID uuid.UUID, in ZoneInput) (domain.Zone, error) {
	if actor.Role != domain.RoleOrganizer {
		return domain.Zone{}, domain.ErrForbidden
	}
	if _, err := s.events.GetByID(ctx, eventID); err != nil {
		return domain.Zone{}, err
	}
	zone, err := normalizeZone(in)
	if err != nil {
		return domain.Zone{}, err
	}
	zone.ID = uuid.New()
	zone.EventID = eventID
	zone.CreatedAt = s.clock.Now()
	if err := s.zones.Create(ctx, zone); err != nil {
		return domain.Zone{}, err
	}
	return zone, nil
}

func (s *CatalogService) UpdateZone(ctx context.Context, actor domain.User, id uuid.UUID, in ZoneInput) (domain.Zone, error) {
	if actor.Role != domain.RoleOrganizer {
		return domain.Zone{}, domain.ErrForbidden
	}
	existing, err := s.zones.GetByID(ctx, id)
	if err != nil {
		return domain.Zone{}, err
	}
	zone, err := normalizeZone(in)
	if err != nil {
		return domain.Zone{}, err
	}
	zone.ID = existing.ID
	zone.EventID = existing.EventID
	zone.CreatedAt = existing.CreatedAt
	if err := s.zones.Update(ctx, zone); err != nil {
		return domain.Zone{}, err
	}
	return zone, nil
}

func (s *CatalogService) DeleteZone(ctx context.Context, actor domain.User, id uuid.UUID) error {
	if actor.Role != domain.RoleOrganizer {
		return domain.ErrForbidden
	}
	return s.zones.Delete(ctx, id)
}

func (s *CatalogService) ListGates(ctx context.Context, actor domain.User, eventID uuid.UUID) ([]domain.Gate, error) {
	if actor.Role == domain.RoleAttendee {
		return nil, domain.ErrForbidden
	}
	if _, err := s.events.GetByID(ctx, eventID); err != nil {
		return nil, err
	}
	return s.gates.ListByEvent(ctx, eventID)
}

type GateInput struct {
	ZoneID uuid.UUID
	Name   string
	Code   string
	Status domain.GateStatus
}

func (s *CatalogService) CreateGate(ctx context.Context, actor domain.User, eventID uuid.UUID, in GateInput) (domain.Gate, error) {
	if actor.Role != domain.RoleOrganizer {
		return domain.Gate{}, domain.ErrForbidden
	}
	if _, err := s.events.GetByID(ctx, eventID); err != nil {
		return domain.Gate{}, err
	}
	gate, err := s.normalizeGate(ctx, eventID, in)
	if err != nil {
		return domain.Gate{}, err
	}
	gate.ID = uuid.New()
	gate.EventID = eventID
	gate.CreatedAt = s.clock.Now()
	if err := s.gates.Create(ctx, gate); err != nil {
		return domain.Gate{}, err
	}
	return gate, nil
}

func (s *CatalogService) UpdateGate(ctx context.Context, actor domain.User, id uuid.UUID, in GateInput) (domain.Gate, error) {
	if actor.Role != domain.RoleOrganizer {
		return domain.Gate{}, domain.ErrForbidden
	}
	existing, err := s.gates.GetByID(ctx, id)
	if err != nil {
		return domain.Gate{}, err
	}
	gate, err := s.normalizeGate(ctx, existing.EventID, in)
	if err != nil {
		return domain.Gate{}, err
	}
	gate.ID = existing.ID
	gate.EventID = existing.EventID
	gate.CreatedAt = existing.CreatedAt
	if err := s.gates.Update(ctx, gate); err != nil {
		return domain.Gate{}, err
	}
	return gate, nil
}

func (s *CatalogService) DeleteGate(ctx context.Context, actor domain.User, id uuid.UUID) error {
	if actor.Role != domain.RoleOrganizer {
		return domain.ErrForbidden
	}
	return s.gates.Delete(ctx, id)
}

func (s *CatalogService) ListTickets(ctx context.Context, actor domain.User, eventID uuid.UUID) ([]domain.Ticket, error) {
	if err := s.ensureEventVisible(ctx, actor, eventID); err != nil {
		return nil, err
	}
	tickets, err := s.tickets.ListByEvent(ctx, eventID)
	if err != nil {
		return nil, err
	}
	if actor.Role != domain.RoleAttendee {
		return tickets, nil
	}
	filtered := make([]domain.Ticket, 0)
	for _, t := range tickets {
		if strings.EqualFold(t.HolderEmail, actor.Email) {
			filtered = append(filtered, t)
		}
	}
	return filtered, nil
}

type TicketInput struct {
	ZoneID      uuid.UUID
	HolderName  string
	HolderEmail string
	SeatLabel   *string
	ExternalRef *string
}

func (s *CatalogService) IssueTicket(ctx context.Context, actor domain.User, eventID uuid.UUID, in TicketInput) (domain.Ticket, error) {
	if actor.Role != domain.RoleOrganizer {
		return domain.Ticket{}, domain.ErrForbidden
	}
	if _, err := s.events.GetByID(ctx, eventID); err != nil {
		return domain.Ticket{}, err
	}
	zone, err := s.zones.GetByID(ctx, in.ZoneID)
	if err != nil {
		return domain.Ticket{}, err
	}
	if zone.EventID != eventID {
		return domain.Ticket{}, domain.ErrInvalidInput
	}
	name := strings.TrimSpace(in.HolderName)
	email := strings.ToLower(strings.TrimSpace(in.HolderEmail))
	if name == "" || email == "" || !strings.Contains(email, "@") {
		return domain.Ticket{}, domain.ErrInvalidInput
	}
	secret, err := crypto.NewTicketSecret()
	if err != nil {
		return domain.Ticket{}, err
	}
	ticket := domain.Ticket{
		ID:          uuid.New(),
		EventID:     eventID,
		ZoneID:      in.ZoneID,
		HolderName:  name,
		HolderEmail: email,
		SeatLabel:   trimPtr(in.SeatLabel),
		TOTPSecret:  secret,
		Status:      domain.TicketValid,
		ExternalRef: trimPtr(in.ExternalRef),
		CreatedAt:   s.clock.Now(),
	}
	if err := s.tickets.Create(ctx, ticket); err != nil {
		return domain.Ticket{}, err
	}
	return ticket, nil
}

func (s *CatalogService) GetTicket(ctx context.Context, actor domain.User, id uuid.UUID) (domain.Ticket, error) {
	ticket, err := s.tickets.GetByID(ctx, id)
	if err != nil {
		return domain.Ticket{}, err
	}
	if err := s.ensureTicketVisible(actor, ticket); err != nil {
		return domain.Ticket{}, err
	}
	return ticket, nil
}

func (s *CatalogService) RevokeTicket(ctx context.Context, actor domain.User, id uuid.UUID) (domain.Ticket, error) {
	if actor.Role != domain.RoleOrganizer {
		return domain.Ticket{}, domain.ErrForbidden
	}
	ticket, err := s.tickets.GetByID(ctx, id)
	if err != nil {
		return domain.Ticket{}, err
	}
	ticket.Status = domain.TicketRevoked
	if err := s.tickets.Update(ctx, ticket); err != nil {
		return domain.Ticket{}, err
	}
	return ticket, nil
}

func (s *CatalogService) QRToken(ctx context.Context, actor domain.User, ticketID uuid.UUID) (domain.QRToken, error) {
	ticket, err := s.tickets.GetByID(ctx, ticketID)
	if err != nil {
		return domain.QRToken{}, err
	}
	if actor.Role == domain.RoleGateOperator {
		return domain.QRToken{}, domain.ErrForbidden
	}
	if err := s.ensureTicketVisible(actor, ticket); err != nil {
		return domain.QRToken{}, err
	}
	if ticket.Status == domain.TicketRevoked {
		return domain.QRToken{}, domain.ErrForbidden
	}
	return s.issueQRToken(ticket), nil
}

func (s *CatalogService) issueQRToken(ticket domain.Ticket) domain.QRToken {
	now := s.clock.Now()
	payload, step, validUntil := s.qr.Payload(ticket.ID, ticket.TOTPSecret, now)
	return domain.QRToken{
		Payload:     payload,
		Step:        step,
		ValidUntil:  validUntil,
		StepSeconds: s.qr.StepSeconds(),
		ServerTime:  now,
	}
}

func (s *CatalogService) TicketPassByID(ctx context.Context, ticketID uuid.UUID) (domain.TicketPass, error) {
	ticket, err := s.tickets.GetByID(ctx, ticketID)
	if err != nil {
		return domain.TicketPass{}, err
	}
	event, err := s.events.GetByID(ctx, ticket.EventID)
	if err != nil {
		return domain.TicketPass{}, err
	}
	zone, err := s.zones.GetByID(ctx, ticket.ZoneID)
	if err != nil {
		return domain.TicketPass{}, err
	}
	return domain.TicketPass{Ticket: ticket, Event: event, Zone: zone}, nil
}

func (s *CatalogService) PublicQRToken(ctx context.Context, ticketID uuid.UUID) (domain.QRToken, error) {
	ticket, err := s.tickets.GetByID(ctx, ticketID)
	if err != nil {
		return domain.QRToken{}, err
	}
	if ticket.Status == domain.TicketRevoked {
		return domain.QRToken{}, domain.ErrForbidden
	}
	return s.issueQRToken(ticket), nil
}

func (s *CatalogService) ListMyTickets(ctx context.Context, actor domain.User) ([]domain.TicketPass, error) {
	var tickets []domain.Ticket
	var err error
	switch actor.Role {
	case domain.RoleAttendee:
		tickets, err = s.tickets.ListByHolderEmail(ctx, actor.Email)
	case domain.RoleOrganizer:
		tickets, err = s.tickets.ListAll(ctx)
	default:
		return nil, domain.ErrForbidden
	}
	if err != nil {
		return nil, err
	}
	out := make([]domain.TicketPass, 0, len(tickets))
	events := map[uuid.UUID]domain.Event{}
	zones := map[uuid.UUID]domain.Zone{}
	for _, ticket := range tickets {
		event, ok := events[ticket.EventID]
		if !ok {
			event, err = s.events.GetByID(ctx, ticket.EventID)
			if err != nil {
				return nil, err
			}
			events[ticket.EventID] = event
		}
		zone, ok := zones[ticket.ZoneID]
		if !ok {
			zone, err = s.zones.GetByID(ctx, ticket.ZoneID)
			if err != nil {
				return nil, err
			}
			zones[ticket.ZoneID] = zone
		}
		out = append(out, domain.TicketPass{Ticket: ticket, Event: event, Zone: zone})
	}
	return out, nil
}

func (s *CatalogService) GetGateSnapshot(ctx context.Context, actor domain.User, gateID uuid.UUID) (domain.GateSnapshot, error) {
	if actor.Role == domain.RoleAttendee {
		return domain.GateSnapshot{}, domain.ErrForbidden
	}
	gate, err := s.gates.GetByID(ctx, gateID)
	if err != nil {
		return domain.GateSnapshot{}, err
	}
	zone, err := s.zones.GetByID(ctx, gate.ZoneID)
	if err != nil {
		return domain.GateSnapshot{}, err
	}
	occupancy, err := s.logs.CountInside(ctx, zone.ID)
	if err != nil {
		return domain.GateSnapshot{}, err
	}
	return domain.GateSnapshot{Gate: gate, Zone: zone, Occupancy: occupancy}, nil
}

func (s *CatalogService) ListVisibleGates(ctx context.Context, actor domain.User) ([]domain.GateSnapshot, error) {
	if actor.Role == domain.RoleAttendee {
		return nil, domain.ErrForbidden
	}
	events, err := s.ListEvents(ctx, actor)
	if err != nil {
		return nil, err
	}
	out := make([]domain.GateSnapshot, 0)
	for _, event := range events {
		gates, gerr := s.gates.ListByEvent(ctx, event.ID)
		if gerr != nil {
			return nil, gerr
		}
		for _, gate := range gates {
			snap, serr := s.GetGateSnapshot(ctx, actor, gate.ID)
			if serr != nil {
				return nil, serr
			}
			out = append(out, snap)
		}
	}
	return out, nil
}

func (s *CatalogService) ListAccessLogs(ctx context.Context, actor domain.User, eventID uuid.UUID) ([]domain.AccessLog, error) {
	if actor.Role == domain.RoleAttendee {
		return nil, domain.ErrForbidden
	}
	if _, err := s.events.GetByID(ctx, eventID); err != nil {
		return nil, err
	}
	return s.logs.ListByEvent(ctx, eventID, 100)
}

func (s *CatalogService) SearchCatalog(ctx context.Context, actor domain.User) (events []domain.Event, zones []domain.Zone, gates []domain.Gate, err error) {
	events, err = s.ListEvents(ctx, actor)
	if err != nil {
		return nil, nil, nil, err
	}
	for _, event := range events {
		zs, zerr := s.zones.ListByEvent(ctx, event.ID)
		if zerr != nil {
			return nil, nil, nil, zerr
		}
		zones = append(zones, zs...)
		if actor.Role != domain.RoleAttendee {
			gs, gerr := s.gates.ListByEvent(ctx, event.ID)
			if gerr != nil {
				return nil, nil, nil, gerr
			}
			gates = append(gates, gs...)
		}
	}
	return events, zones, gates, nil
}

func (s *CatalogService) ensureEventVisible(ctx context.Context, actor domain.User, eventID uuid.UUID) error {
	if _, err := s.events.GetByID(ctx, eventID); err != nil {
		return err
	}
	if actor.Role != domain.RoleAttendee {
		return nil
	}
	tickets, err := s.tickets.ListByHolderEmail(ctx, actor.Email)
	if err != nil {
		return err
	}
	for _, t := range tickets {
		if t.EventID == eventID {
			return nil
		}
	}
	return domain.ErrForbidden
}

func (s *CatalogService) ensureTicketVisible(actor domain.User, ticket domain.Ticket) error {
	if actor.Role == domain.RoleOrganizer || actor.Role == domain.RoleGateOperator {
		return nil
	}
	if strings.EqualFold(ticket.HolderEmail, actor.Email) {
		return nil
	}
	return domain.ErrForbidden
}

func (s *CatalogService) normalizeEvent(in EventInput, createdBy uuid.UUID) (domain.Event, error) {
	slug := strings.ToLower(strings.TrimSpace(in.Slug))
	name := strings.TrimSpace(in.Name)
	venue := strings.TrimSpace(in.VenueName)
	city := strings.TrimSpace(in.City)
	status := in.Status
	if status == "" {
		status = domain.EventDraft
	}
	if !slugRe.MatchString(slug) || name == "" || venue == "" || city == "" || !status.Valid() || in.TotalCapacity <= 0 {
		return domain.Event{}, domain.ErrInvalidInput
	}
	if in.StartsAt.IsZero() || in.EndsAt.IsZero() || !in.EndsAt.After(in.StartsAt) {
		return domain.Event{}, domain.ErrInvalidInput
	}
	return domain.Event{
		Slug:          slug,
		Name:          name,
		VenueName:     venue,
		City:          city,
		StartsAt:      in.StartsAt.UTC(),
		EndsAt:        in.EndsAt.UTC(),
		Status:        status,
		TotalCapacity: in.TotalCapacity,
		CreatedBy:     createdBy,
	}, nil
}

func normalizeZone(in ZoneInput) (domain.Zone, error) {
	name := strings.TrimSpace(in.Name)
	code := strings.ToUpper(strings.TrimSpace(in.Code))
	color := strings.TrimSpace(in.ColorHex)
	if name == "" || code == "" || in.Capacity <= 0 || !hexColorRe.MatchString(color) {
		return domain.Zone{}, domain.ErrInvalidInput
	}
	policy := in.ReentryPolicy
	if policy == "" {
		if in.AllowReentry {
			policy = domain.ReentryUnlimited
		} else {
			policy = domain.ReentryNone
		}
	}
	if !policy.Valid() {
		return domain.Zone{}, domain.ErrInvalidInput
	}
	maxReentries := in.MaxReentries
	if policy == domain.ReentryLimited {
		if maxReentries < 1 {
			return domain.Zone{}, domain.ErrInvalidInput
		}
	} else {
		maxReentries = 0
	}
	zone := domain.Zone{
		Name:          name,
		Code:          code,
		Capacity:      in.Capacity,
		ColorHex:      color,
		ReentryPolicy: policy,
		MaxReentries:  maxReentries,
	}
	zone.SyncReentry()
	return zone, nil
}

func (s *CatalogService) normalizeGate(ctx context.Context, eventID uuid.UUID, in GateInput) (domain.Gate, error) {
	name := strings.TrimSpace(in.Name)
	code := strings.ToUpper(strings.TrimSpace(in.Code))
	status := in.Status
	if status == "" {
		status = domain.GateActive
	}
	if name == "" || code == "" || !status.Valid() {
		return domain.Gate{}, domain.ErrInvalidInput
	}
	zone, err := s.zones.GetByID(ctx, in.ZoneID)
	if err != nil {
		return domain.Gate{}, err
	}
	if zone.EventID != eventID {
		return domain.Gate{}, domain.ErrInvalidInput
	}
	gate := domain.Gate{ZoneID: in.ZoneID, Name: name, Code: code, Status: status}
	if status == domain.GatePaused {
		gate.IsPaused = true
	}
	return gate, nil
}

func trimPtr(v *string) *string {
	if v == nil {
		return nil
	}
	s := strings.TrimSpace(*v)
	if s == "" {
		return nil
	}
	return &s
}
