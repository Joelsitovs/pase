package application

import (
	"context"
	"strings"
	"time"

	"github.com/Joelsitovs/pase/apps/api/internal/domain"
	"github.com/Joelsitovs/pase/apps/api/internal/infrastructure/crypto"
	"github.com/Joelsitovs/pase/apps/api/internal/infrastructure/pdf"
	"github.com/google/uuid"
)

type PassCatalog interface {
	GetTicket(ctx context.Context, actor domain.User, id uuid.UUID) (domain.Ticket, error)
	TicketPassByID(ctx context.Context, ticketID uuid.UUID) (domain.TicketPass, error)
	PublicQRToken(ctx context.Context, ticketID uuid.UUID) (domain.QRToken, error)
}

type PassService struct {
	catalog PassCatalog
	clock   Clock
	secret  string
}

func NewPassService(catalog PassCatalog, clock Clock, secret string) *PassService {
	return &PassService{catalog: catalog, clock: clock, secret: secret}
}

type MagicLink struct {
	Token     string
	URL       string
	ExpiresAt time.Time
}

func (s *PassService) CreateMagicLink(ctx context.Context, actor domain.User, ticketID uuid.UUID) (MagicLink, error) {
	ticket, err := s.catalog.GetTicket(ctx, actor, ticketID)
	if err != nil {
		return MagicLink{}, err
	}
	if actor.Role != domain.RoleOrganizer && actor.Role != domain.RoleAttendee {
		return MagicLink{}, domain.ErrForbidden
	}
	expires := s.clock.Now().Add(crypto.MagicLinkTTL)
	token, err := crypto.SignMagicLink(s.secret, ticket.ID, expires)
	if err != nil {
		return MagicLink{}, err
	}
	return MagicLink{Token: token, URL: "/pass/magic/" + token, ExpiresAt: expires}, nil
}

func (s *PassService) Resolve(token string) (crypto.MagicClaims, error) {
	claims, err := crypto.VerifyMagicLink(s.secret, strings.TrimSpace(token), s.clock.Now())
	if err != nil {
		if strings.Contains(err.Error(), "expired") {
			return crypto.MagicClaims{}, domain.ErrMagicLinkExpired
		}
		return crypto.MagicClaims{}, domain.ErrMagicLinkInvalid
	}
	return claims, nil
}

func (s *PassService) MagicPass(ctx context.Context, token string) (domain.TicketPass, crypto.MagicClaims, error) {
	claims, err := s.Resolve(token)
	if err != nil {
		return domain.TicketPass{}, crypto.MagicClaims{}, err
	}
	pass, err := s.catalog.TicketPassByID(ctx, claims.TicketID)
	if err != nil {
		return domain.TicketPass{}, crypto.MagicClaims{}, err
	}
	return pass, claims, nil
}

func (s *PassService) MagicQRToken(ctx context.Context, token string) (domain.QRToken, error) {
	claims, err := s.Resolve(token)
	if err != nil {
		return domain.QRToken{}, err
	}
	return s.catalog.PublicQRToken(ctx, claims.TicketID)
}

func (s *PassService) ReceiptPDF(ctx context.Context, actor domain.User, ticketID uuid.UUID) ([]byte, error) {
	if _, err := s.catalog.GetTicket(ctx, actor, ticketID); err != nil {
		return nil, err
	}
	pass, err := s.catalog.TicketPassByID(ctx, ticketID)
	if err != nil {
		return nil, err
	}
	return pdf.RenderReceipt(pdf.FromPass(pass)), nil
}

func (s *PassService) MagicReceiptPDF(ctx context.Context, token string) ([]byte, error) {
	pass, _, err := s.MagicPass(ctx, token)
	if err != nil {
		return nil, err
	}
	return pdf.RenderReceipt(pdf.FromPass(pass)), nil
}
