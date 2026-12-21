package application

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strings"
	"sync"
	"time"

	"github.com/Joelsitovs/pase/apps/api/internal/domain"
	"github.com/Joelsitovs/pase/apps/api/internal/infrastructure/crypto"
	"github.com/google/uuid"
)

type WebhookStore interface {
	GetEventByID(ctx context.Context, id uuid.UUID) (domain.Event, error)
	GetZoneByEventAndCode(ctx context.Context, eventID uuid.UUID, code string) (domain.Zone, error)
	ListZonesByEvent(ctx context.Context, eventID uuid.UUID) ([]domain.Zone, error)
	UpsertTicketByExternalRef(ctx context.Context, ticket domain.Ticket) (domain.Ticket, error)
	GetWebhookByIdempotencyKey(ctx context.Context, key string) (domain.WebhookDelivery, error)
	InsertWebhookDelivery(ctx context.Context, d domain.WebhookDelivery) error
	ListWebhookDeliveries(ctx context.Context, eventID uuid.UUID, limit int) ([]domain.WebhookDelivery, error)
}

type WebhookBatch struct {
	EventID      uuid.UUID
	ProviderName string
	Tickets      []domain.WebhookTicketInput
}

type WebhookSyncResult struct {
	Delivery domain.WebhookDelivery
	Replayed bool
	Tickets  []domain.Ticket
}

type WebhookSecretStatus struct {
	ActiveFingerprint   string     `json:"activeFingerprint"`
	PreviousFingerprint string     `json:"previousFingerprint,omitempty"`
	PreviousValidUntil  *time.Time `json:"previousValidUntil,omitempty"`
	GraceSeconds        int        `json:"graceSeconds"`
	RotationActive      bool       `json:"rotationActive"`
}

type WebhookRotationResult struct {
	Secret              string     `json:"secret"`
	ActiveFingerprint   string     `json:"activeFingerprint"`
	PreviousFingerprint string     `json:"previousFingerprint,omitempty"`
	PreviousValidUntil  *time.Time `json:"previousValidUntil,omitempty"`
	GraceSeconds        int        `json:"graceSeconds"`
}

type WebhookService struct {
	store         WebhookStore
	clock         Clock
	secret        string
	previous      string
	previousUntil time.Time
	grace         time.Duration
	demo          bool
	mu            sync.RWMutex
}

func NewWebhookService(store WebhookStore, clock Clock, secret string, demo bool) *WebhookService {
	return &WebhookService{store: store, clock: clock, secret: secret, demo: demo, grace: time.Hour}
}

func (s *WebhookService) WithPreviousSecret(previous string, grace time.Duration) *WebhookService {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.previous = previous
	if grace > 0 {
		s.grace = grace
	}
	if previous != "" {
		s.previousUntil = s.clock.Now().Add(s.grace)
	}
	return s
}

func (s *WebhookService) SecretConfigured() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.secret != ""
}

func (s *WebhookService) Sign(body []byte) string {
	active, previous := s.validSecrets()
	if previous != "" {
		return crypto.SignWebhookHeader(active, previous, body)
	}
	return crypto.SignWebhookBody(active, body)
}

func (s *WebhookService) Verify(header string, body []byte) error {
	secrets := s.verificationSecrets()
	if len(secrets) == 0 {
		return domain.ErrWebhookDisabled
	}
	if !crypto.VerifyWebhookSecrets(secrets, header, body) {
		return domain.ErrInvalidSignature
	}
	return nil
}

func (s *WebhookService) Status(actor domain.User) (WebhookSecretStatus, error) {
	if actor.Role != domain.RoleOrganizer {
		return WebhookSecretStatus{}, domain.ErrForbidden
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	status := WebhookSecretStatus{
		ActiveFingerprint: crypto.WebhookSecretFingerprint(s.secret),
		GraceSeconds:      int(s.grace.Seconds()),
	}
	if s.previousActiveLocked() {
		status.PreviousFingerprint = crypto.WebhookSecretFingerprint(s.previous)
		until := s.previousUntil
		status.PreviousValidUntil = &until
		status.RotationActive = true
	}
	return status, nil
}

func (s *WebhookService) Rotate(actor domain.User) (WebhookRotationResult, error) {
	if actor.Role != domain.RoleOrganizer {
		return WebhookRotationResult{}, domain.ErrForbidden
	}
	next, err := randomSecret()
	if err != nil {
		return WebhookRotationResult{}, err
	}
	now := s.clock.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.secret == "" {
		return WebhookRotationResult{}, domain.ErrWebhookDisabled
	}
	s.previous = s.secret
	s.secret = next
	s.previousUntil = now.Add(s.grace)
	until := s.previousUntil
	return WebhookRotationResult{
		Secret:              next,
		ActiveFingerprint:   crypto.WebhookSecretFingerprint(s.secret),
		PreviousFingerprint: crypto.WebhookSecretFingerprint(s.previous),
		PreviousValidUntil:  &until,
		GraceSeconds:        int(s.grace.Seconds()),
	}, nil
}

func (s *WebhookService) ExpirePrevious() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.previous = ""
	s.previousUntil = time.Time{}
}

func (s *WebhookService) validSecrets() (string, string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	previous := ""
	if s.previousActiveLocked() {
		previous = s.previous
	}
	return s.secret, previous
}

func (s *WebhookService) verificationSecrets() []string {
	active, previous := s.validSecrets()
	out := make([]string, 0, 2)
	if active != "" {
		out = append(out, active)
	}
	if previous != "" {
		out = append(out, previous)
	}
	return out
}

func (s *WebhookService) previousActiveLocked() bool {
	if s.previous == "" {
		return false
	}
	if s.previousUntil.IsZero() {
		return true
	}
	return s.clock.Now().Before(s.previousUntil)
}

func randomSecret() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func (s *WebhookService) Ingest(ctx context.Context, idempotencyKey, signature string, raw []byte, batch WebhookBatch) (WebhookSyncResult, error) {
	if err := s.Verify(signature, raw); err != nil {
		return WebhookSyncResult{}, err
	}
	key := strings.TrimSpace(idempotencyKey)
	if key == "" || len(key) > 200 {
		return WebhookSyncResult{}, domain.ErrInvalidInput
	}
	if existing, err := s.store.GetWebhookByIdempotencyKey(ctx, key); err == nil {
		return WebhookSyncResult{Delivery: existing, Replayed: true}, nil
	} else if err != domain.ErrNotFound {
		return WebhookSyncResult{}, err
	}

	provider := strings.TrimSpace(batch.ProviderName)
	if provider == "" {
		provider = "Ticketera externa"
	}
	if batch.EventID == uuid.Nil || len(batch.Tickets) == 0 || len(batch.Tickets) > 200 {
		return WebhookSyncResult{}, domain.ErrInvalidInput
	}
	if _, err := s.store.GetEventByID(ctx, batch.EventID); err != nil {
		return WebhookSyncResult{}, err
	}

	synced := make([]domain.Ticket, 0, len(batch.Tickets))
	now := s.clock.Now()
	for _, item := range batch.Tickets {
		ticket, err := s.issueFromWebhook(ctx, batch.EventID, item, now)
		if err != nil {
			return WebhookSyncResult{}, err
		}
		synced = append(synced, ticket)
	}

	delivery := domain.WebhookDelivery{
		ID:             uuid.New(),
		EventID:        batch.EventID,
		IdempotencyKey: key,
		ProviderName:   provider,
		PayloadSHA256:  crypto.HashPayloadSHA256(raw),
		TicketsSynced:  len(synced),
		Status:         "synced",
		ReceivedAt:     now,
	}
	if err := s.store.InsertWebhookDelivery(ctx, delivery); err != nil {
		if err == domain.ErrConflict {
			existing, getErr := s.store.GetWebhookByIdempotencyKey(ctx, key)
			if getErr != nil {
				return WebhookSyncResult{}, getErr
			}
			return WebhookSyncResult{Delivery: existing, Replayed: true}, nil
		}
		return WebhookSyncResult{}, err
	}
	return WebhookSyncResult{Delivery: delivery, Tickets: synced}, nil
}

func (s *WebhookService) List(ctx context.Context, actor domain.User, eventID uuid.UUID) ([]domain.WebhookDelivery, error) {
	if actor.Role != domain.RoleOrganizer {
		return nil, domain.ErrForbidden
	}
	if _, err := s.store.GetEventByID(ctx, eventID); err != nil {
		return nil, err
	}
	return s.store.ListWebhookDeliveries(ctx, eventID, 40)
}

func (s *WebhookService) SampleBatch(ctx context.Context, actor domain.User, eventID uuid.UUID) (WebhookBatch, error) {
	if !s.demo {
		return WebhookBatch{}, domain.ErrForbidden
	}
	if actor.Role != domain.RoleOrganizer {
		return WebhookBatch{}, domain.ErrForbidden
	}
	if _, err := s.store.GetEventByID(ctx, eventID); err != nil {
		return WebhookBatch{}, err
	}
	zones, err := s.store.ListZonesByEvent(ctx, eventID)
	if err != nil {
		return WebhookBatch{}, err
	}
	if len(zones) == 0 {
		return WebhookBatch{}, domain.ErrInvalidInput
	}
	zone := zones[0]
	stamp := s.clock.Now().UTC().Format("150405")
	seatA := "Pista · de pie"
	seatB := "Pista · de pie"
	return WebhookBatch{
		EventID:      eventID,
		ProviderName: "TaquillaNorte Demo",
		Tickets: []domain.WebhookTicketInput{
			{ExternalRef: "TN-" + stamp + "-01", HolderName: "Elena Varela", HolderEmail: "elena.varela@correo.example.test", ZoneCode: zone.Code, SeatLabel: &seatA},
			{ExternalRef: "TN-" + stamp + "-02", HolderName: "Hugo Salcedo", HolderEmail: "hugo.salcedo@correo.example.test", ZoneCode: zone.Code, SeatLabel: &seatB},
		},
	}, nil
}

func (s *WebhookService) issueFromWebhook(ctx context.Context, eventID uuid.UUID, in domain.WebhookTicketInput, now time.Time) (domain.Ticket, error) {
	name := strings.TrimSpace(in.HolderName)
	email := strings.ToLower(strings.TrimSpace(in.HolderEmail))
	ref := strings.TrimSpace(in.ExternalRef)
	if name == "" || email == "" || !strings.Contains(email, "@") || ref == "" || strings.TrimSpace(in.ZoneCode) == "" {
		return domain.Ticket{}, domain.ErrInvalidInput
	}
	zone, err := s.store.GetZoneByEventAndCode(ctx, eventID, in.ZoneCode)
	if err != nil {
		return domain.Ticket{}, err
	}
	secret, err := crypto.NewTicketSecret()
	if err != nil {
		return domain.Ticket{}, err
	}
	ticket := domain.Ticket{
		ID:          uuid.New(),
		EventID:     eventID,
		ZoneID:      zone.ID,
		HolderName:  name,
		HolderEmail: email,
		SeatLabel:   trimPtr(in.SeatLabel),
		TOTPSecret:  secret,
		Status:      domain.TicketValid,
		ExternalRef: &ref,
		CreatedAt:   now,
	}
	return s.store.UpsertTicketByExternalRef(ctx, ticket)
}
