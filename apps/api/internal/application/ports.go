package application

import (
	"context"
	"time"

	"github.com/Joelsitovs/pase/apps/api/internal/domain"
	"github.com/google/uuid"
)

type UserRepository interface {
	Create(ctx context.Context, user domain.User) error
	GetByEmail(ctx context.Context, email string) (domain.User, error)
	GetByID(ctx context.Context, id uuid.UUID) (domain.User, error)
	UpsertByEmail(ctx context.Context, user domain.User) (domain.User, error)
}

type SessionRepository interface {
	Create(ctx context.Context, session domain.Session) error
	GetByHash(ctx context.Context, tokenHash string) (domain.Session, error)
	DeleteByHash(ctx context.Context, tokenHash string) error
	DeleteExpired(ctx context.Context, now time.Time) error
}

type EventRepository interface {
	Create(ctx context.Context, event domain.Event) error
	Update(ctx context.Context, event domain.Event) error
	Delete(ctx context.Context, id uuid.UUID) error
	GetByID(ctx context.Context, id uuid.UUID) (domain.Event, error)
	GetBySlug(ctx context.Context, slug string) (domain.Event, error)
	List(ctx context.Context) ([]domain.Event, error)
	UpsertBySlug(ctx context.Context, event domain.Event) (domain.Event, error)
}

type ZoneRepository interface {
	Create(ctx context.Context, zone domain.Zone) error
	Update(ctx context.Context, zone domain.Zone) error
	Delete(ctx context.Context, id uuid.UUID) error
	GetByID(ctx context.Context, id uuid.UUID) (domain.Zone, error)
	ListByEvent(ctx context.Context, eventID uuid.UUID) ([]domain.Zone, error)
	UpsertByCode(ctx context.Context, zone domain.Zone) (domain.Zone, error)
}

type GateRepository interface {
	Create(ctx context.Context, gate domain.Gate) error
	Update(ctx context.Context, gate domain.Gate) error
	Delete(ctx context.Context, id uuid.UUID) error
	GetByID(ctx context.Context, id uuid.UUID) (domain.Gate, error)
	ListByEvent(ctx context.Context, eventID uuid.UUID) ([]domain.Gate, error)
	UpsertByCode(ctx context.Context, gate domain.Gate) (domain.Gate, error)
}

type TicketRepository interface {
	Create(ctx context.Context, ticket domain.Ticket) error
	Update(ctx context.Context, ticket domain.Ticket) error
	GetByID(ctx context.Context, id uuid.UUID) (domain.Ticket, error)
	ListByEvent(ctx context.Context, eventID uuid.UUID) ([]domain.Ticket, error)
	ListByHolderEmail(ctx context.Context, email string) ([]domain.Ticket, error)
	ListAll(ctx context.Context) ([]domain.Ticket, error)
	UpsertByExternalRef(ctx context.Context, ticket domain.Ticket) (domain.Ticket, error)
}

type AccessLogRepository interface {
	Create(ctx context.Context, log domain.AccessLog) error
	ListByEvent(ctx context.Context, eventID uuid.UUID, limit int) ([]domain.AccessLog, error)
	LastGrantedByTicket(ctx context.Context, ticketID uuid.UUID) (*domain.AccessLog, error)
	CountInside(ctx context.Context, zoneID uuid.UUID) (int, error)
}

type AccessValidator interface {
	Validate(ctx context.Context, gateID uuid.UUID, operatorID uuid.UUID, payload string, now time.Time) (domain.ValidationOutcome, error)
	ValidateAction(ctx context.Context, gateID uuid.UUID, operatorID uuid.UUID, payload string, action domain.AccessAction, now time.Time) (domain.ValidationOutcome, error)
	SyncOffline(ctx context.Context, gateID uuid.UUID, operatorID uuid.UUID, items []domain.OfflineScanInput) ([]domain.OfflineScanResult, error)
}

type Clock interface {
	Now() time.Time
}

type realClock struct{}

func (realClock) Now() time.Time { return time.Now().UTC() }

func SystemClock() Clock { return realClock{} }
