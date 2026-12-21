package application

import (
	"context"
	"strings"
	"time"

	"github.com/Joelsitovs/pase/apps/api/internal/domain"
	"github.com/Joelsitovs/pase/apps/api/internal/infrastructure/crypto"
	"github.com/google/uuid"
)

const TransferTTL = 24 * time.Hour

type TransferStore interface {
	CreateTransfer(ctx context.Context, transfer domain.TicketTransfer) error
	GetTransferByID(ctx context.Context, id uuid.UUID) (domain.TicketTransfer, error)
	GetTransferByTokenHash(ctx context.Context, tokenHash string) (domain.TicketTransfer, error)
	GetPendingTransferByTicket(ctx context.Context, ticketID uuid.UUID) (domain.TicketTransfer, error)
	ListTransfersByTicket(ctx context.Context, ticketID uuid.UUID) ([]domain.TicketTransfer, error)
	ListTransfersByEvent(ctx context.Context, eventID uuid.UUID) ([]domain.EventTransferRow, error)
	ExpirePendingTransfers(ctx context.Context, now time.Time, ticketID *uuid.UUID) error
	CancelTransfer(ctx context.Context, id uuid.UUID) (domain.TicketTransfer, error)
	AcceptTransfer(ctx context.Context, tokenHash string, actorID *uuid.UUID, now time.Time) (domain.TransferPreview, error)
}

type TransferCatalog interface {
	GetTicketByID(ctx context.Context, id uuid.UUID) (domain.Ticket, error)
	GetEventByID(ctx context.Context, id uuid.UUID) (domain.Event, error)
	GetZoneByID(ctx context.Context, id uuid.UUID) (domain.Zone, error)
	GetUserByEmail(ctx context.Context, email string) (domain.User, error)
}

type TransferService struct {
	store   TransferStore
	catalog TransferCatalog
	clock   Clock
}

func NewTransferService(store TransferStore, catalog TransferCatalog, clock Clock) *TransferService {
	return &TransferService{store: store, catalog: catalog, clock: clock}
}

type TransferInput struct {
	ToHolderName string
	ToEmail      string
}

type CreatedTransfer struct {
	Transfer    domain.TicketTransfer
	Token       string
	TransferURL string
}

func (s *TransferService) Initiate(ctx context.Context, actor domain.User, ticketID uuid.UUID, in TransferInput) (CreatedTransfer, error) {
	ticket, err := s.catalog.GetTicketByID(ctx, ticketID)
	if err != nil {
		return CreatedTransfer{}, err
	}
	if err := authorizeTicketTransfer(actor, ticket); err != nil {
		return CreatedTransfer{}, err
	}
	if ticket.Status != domain.TicketValid {
		return CreatedTransfer{}, domain.ErrTicketNotTransferable
	}

	name := strings.TrimSpace(in.ToHolderName)
	email := strings.ToLower(strings.TrimSpace(in.ToEmail))
	if name == "" || email == "" || !strings.Contains(email, "@") {
		return CreatedTransfer{}, domain.ErrInvalidInput
	}
	if strings.EqualFold(email, ticket.HolderEmail) {
		return CreatedTransfer{}, domain.ErrInvalidInput
	}

	now := s.clock.Now()
	if err := s.store.ExpirePendingTransfers(ctx, now, &ticket.ID); err != nil {
		return CreatedTransfer{}, err
	}
	if _, err := s.store.GetPendingTransferByTicket(ctx, ticket.ID); err == nil {
		return CreatedTransfer{}, domain.ErrPendingTransfer
	} else if err != domain.ErrNotFound {
		return CreatedTransfer{}, err
	}

	plain, hash, err := crypto.NewTransferToken()
	if err != nil {
		return CreatedTransfer{}, err
	}

	var fromUserID *uuid.UUID
	if owner, lookupErr := s.catalog.GetUserByEmail(ctx, ticket.HolderEmail); lookupErr == nil {
		id := owner.ID
		fromUserID = &id
	}

	transfer := domain.TicketTransfer{
		ID:              uuid.New(),
		TicketID:        ticket.ID,
		FromUserID:      fromUserID,
		FromHolderName:  ticket.HolderName,
		FromHolderEmail: ticket.HolderEmail,
		ToHolderName:    name,
		ToEmail:         email,
		TokenHash:       hash,
		Status:          domain.TransferPending,
		ExpiresAt:       now.Add(TransferTTL),
		CreatedAt:       now,
	}
	if err := s.store.CreateTransfer(ctx, transfer); err != nil {
		return CreatedTransfer{}, err
	}
	return CreatedTransfer{
		Transfer:    transfer,
		Token:       plain,
		TransferURL: "/transfer/" + plain,
	}, nil
}

func (s *TransferService) Preview(ctx context.Context, token string) (domain.TransferPreview, error) {
	transfer, err := s.loadByToken(ctx, token)
	if err != nil {
		return domain.TransferPreview{}, err
	}
	return s.previewOf(ctx, transfer)
}

func (s *TransferService) Accept(ctx context.Context, token string, actor *domain.User) (domain.TransferPreview, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return domain.TransferPreview{}, domain.ErrNotFound
	}
	var actorID *uuid.UUID
	if actor != nil {
		id := actor.ID
		actorID = &id
	}
	return s.store.AcceptTransfer(ctx, crypto.HashToken(token), actorID, s.clock.Now())
}

func (s *TransferService) Cancel(ctx context.Context, actor domain.User, ticketID, transferID uuid.UUID) (domain.TicketTransfer, error) {
	ticket, err := s.catalog.GetTicketByID(ctx, ticketID)
	if err != nil {
		return domain.TicketTransfer{}, err
	}
	if err := authorizeTicketTransfer(actor, ticket); err != nil {
		return domain.TicketTransfer{}, err
	}
	transfer, err := s.store.GetTransferByID(ctx, transferID)
	if err != nil {
		return domain.TicketTransfer{}, err
	}
	if transfer.TicketID != ticket.ID {
		return domain.TicketTransfer{}, domain.ErrNotFound
	}
	now := s.clock.Now()
	if transfer.Status == domain.TransferPending && !transfer.ExpiresAt.After(now) {
		_ = s.store.ExpirePendingTransfers(ctx, now, &ticket.ID)
		return domain.TicketTransfer{}, domain.ErrTransferExpired
	}
	if transfer.Status != domain.TransferPending {
		return domain.TicketTransfer{}, domain.ErrTransferNotPending
	}
	return s.store.CancelTransfer(ctx, transfer.ID)
}

func (s *TransferService) ListByTicket(ctx context.Context, actor domain.User, ticketID uuid.UUID) ([]domain.TicketTransfer, error) {
	ticket, err := s.catalog.GetTicketByID(ctx, ticketID)
	if err != nil {
		return nil, err
	}
	if err := authorizeTicketHistory(actor, ticket); err != nil {
		return nil, err
	}
	if err := s.store.ExpirePendingTransfers(ctx, s.clock.Now(), &ticket.ID); err != nil {
		return nil, err
	}
	return s.store.ListTransfersByTicket(ctx, ticket.ID)
}

func (s *TransferService) ListByEvent(ctx context.Context, actor domain.User, eventID uuid.UUID) ([]domain.EventTransferRow, error) {
	if actor.Role != domain.RoleOrganizer {
		return nil, domain.ErrForbidden
	}
	if _, err := s.catalog.GetEventByID(ctx, eventID); err != nil {
		return nil, err
	}
	if err := s.store.ExpirePendingTransfers(ctx, s.clock.Now(), nil); err != nil {
		return nil, err
	}
	return s.store.ListTransfersByEvent(ctx, eventID)
}

func (s *TransferService) loadByToken(ctx context.Context, token string) (domain.TicketTransfer, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return domain.TicketTransfer{}, domain.ErrNotFound
	}
	transfer, err := s.store.GetTransferByTokenHash(ctx, crypto.HashToken(token))
	if err != nil {
		return domain.TicketTransfer{}, err
	}
	now := s.clock.Now()
	if transfer.Status == domain.TransferPending && !transfer.ExpiresAt.After(now) {
		_ = s.store.ExpirePendingTransfers(ctx, now, &transfer.TicketID)
		transfer.Status = domain.TransferExpired
	}
	return transfer, nil
}

func (s *TransferService) previewOf(ctx context.Context, transfer domain.TicketTransfer) (domain.TransferPreview, error) {
	ticket, err := s.catalog.GetTicketByID(ctx, transfer.TicketID)
	if err != nil {
		return domain.TransferPreview{}, err
	}
	event, err := s.catalog.GetEventByID(ctx, ticket.EventID)
	if err != nil {
		return domain.TransferPreview{}, err
	}
	zone, err := s.catalog.GetZoneByID(ctx, ticket.ZoneID)
	if err != nil {
		return domain.TransferPreview{}, err
	}
	return domain.TransferPreview{Transfer: transfer, Ticket: ticket, Event: event, Zone: zone}, nil
}

func authorizeTicketTransfer(actor domain.User, ticket domain.Ticket) error {
	if actor.Role == domain.RoleOrganizer {
		return nil
	}
	if strings.EqualFold(ticket.HolderEmail, actor.Email) {
		return nil
	}
	return domain.ErrForbidden
}

func authorizeTicketHistory(actor domain.User, ticket domain.Ticket) error {
	if actor.Role == domain.RoleOrganizer || actor.Role == domain.RoleGateOperator {
		return nil
	}
	if strings.EqualFold(ticket.HolderEmail, actor.Email) {
		return nil
	}
	return domain.ErrForbidden
}
