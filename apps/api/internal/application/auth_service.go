package application

import (
	"context"
	"strings"
	"time"

	"github.com/Joelsitovs/pase/apps/api/internal/domain"
	"github.com/Joelsitovs/pase/apps/api/internal/infrastructure/crypto"
)

const SessionTTL = 12 * time.Hour

type AuthService struct {
	users    UserRepository
	sessions SessionRepository
	clock    Clock
}

func NewAuthService(users UserRepository, sessions SessionRepository, clock Clock) *AuthService {
	return &AuthService{users: users, sessions: sessions, clock: clock}
}

func (s *AuthService) Login(ctx context.Context, email, password string) (domain.User, string, time.Time, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	user, err := s.users.GetByEmail(ctx, email)
	if err != nil {
		return domain.User{}, "", time.Time{}, domain.ErrInvalidCredentials
	}
	if !crypto.CheckPassword(user.PasswordHash, password) {
		return domain.User{}, "", time.Time{}, domain.ErrInvalidCredentials
	}
	plain, hash, err := crypto.NewSessionToken()
	if err != nil {
		return domain.User{}, "", time.Time{}, err
	}
	expires := s.clock.Now().Add(SessionTTL)
	if err := s.sessions.Create(ctx, domain.Session{
		TokenHash: hash,
		UserID:    user.ID,
		ExpiresAt: expires,
		CreatedAt: s.clock.Now(),
	}); err != nil {
		return domain.User{}, "", time.Time{}, err
	}
	return user, plain, expires, nil
}

func (s *AuthService) Logout(ctx context.Context, plainToken string) error {
	if plainToken == "" {
		return nil
	}
	return s.sessions.DeleteByHash(ctx, crypto.HashToken(plainToken))
}

func (s *AuthService) UserFromToken(ctx context.Context, plainToken string) (domain.User, error) {
	if plainToken == "" {
		return domain.User{}, domain.ErrUnauthorized
	}
	session, err := s.sessions.GetByHash(ctx, crypto.HashToken(plainToken))
	if err != nil {
		return domain.User{}, domain.ErrUnauthorized
	}
	if !session.ExpiresAt.After(s.clock.Now()) {
		_ = s.sessions.DeleteByHash(ctx, session.TokenHash)
		return domain.User{}, domain.ErrUnauthorized
	}
	user, err := s.users.GetByID(ctx, session.UserID)
	if err != nil {
		return domain.User{}, domain.ErrUnauthorized
	}
	return user, nil
}
