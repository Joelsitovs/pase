package application

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Joelsitovs/pase/apps/api/internal/domain"
	"github.com/Joelsitovs/pase/apps/api/internal/infrastructure/crypto"
	"github.com/Joelsitovs/pase/apps/api/internal/observability"
	"github.com/google/uuid"
)

const RushSize = 50

type RushSummary struct {
	Granted              int   `json:"granted"`
	RejectedAlreadyUsed  int   `json:"rejected_already_used"`
	RejectedExpiredQR    int   `json:"rejected_expired_qr"`
	RejectedWrongZone    int   `json:"rejected_wrong_zone"`
	RejectedRevoked      int   `json:"rejected_revoked"`
	RejectedInvalidQR    int   `json:"rejected_invalid_qr"`
	RejectedCapacityFull int   `json:"rejected_capacity_full"`
	DurationMs           int64 `json:"duration_ms"`
	Total                int   `json:"total"`
}

type DemoCatalog interface {
	GetEventByID(ctx context.Context, id uuid.UUID) (domain.Event, error)
	ListZonesByEvent(ctx context.Context, eventID uuid.UUID) ([]domain.Zone, error)
	ListGatesByEvent(ctx context.Context, eventID uuid.UUID) ([]domain.Gate, error)
	ListTicketsByEvent(ctx context.Context, eventID uuid.UUID) ([]domain.Ticket, error)
	GetTicketByID(ctx context.Context, id uuid.UUID) (domain.Ticket, error)
}

type DemoResetter interface {
	Reset(ctx context.Context) error
}

type DemoService struct {
	enabled  bool
	catalog  DemoCatalog
	validate AccessValidator
	live     *LiveService
	security *SecurityService
	qr       *crypto.Engine
	resetter DemoResetter
	clock    Clock
	metrics  *observability.Registry
}

func NewDemoService(enabled bool, catalog DemoCatalog, validate AccessValidator, live *LiveService, qr *crypto.Engine, resetter DemoResetter, clock Clock) *DemoService {
	return &DemoService{enabled: enabled, catalog: catalog, validate: validate, live: live, qr: qr, resetter: resetter, clock: clock}
}

func (s *DemoService) WithSecurity(security *SecurityService) *DemoService {
	s.security = security
	return s
}

func (s *DemoService) WithObservability(metrics *observability.Registry) *DemoService {
	s.metrics = metrics
	return s
}

func (s *DemoService) Enabled() bool { return s.enabled }

func (s *DemoService) requireDemo(actor domain.User) error {
	if !s.enabled {
		return domain.ErrForbidden
	}
	if actor.Role != domain.RoleOrganizer {
		return domain.ErrForbidden
	}
	return nil
}

func (s *DemoService) Reset(ctx context.Context, actor domain.User) error {
	if err := s.requireDemo(actor); err != nil {
		return err
	}
	if err := s.resetter.Reset(ctx); err != nil {
		return err
	}
	if s.live != nil {
		s.live.ClearAlerts()
	}
	return nil
}

func (s *DemoService) ExpiredPayload(ctx context.Context, actor domain.User, ticketID uuid.UUID) (string, error) {
	if err := s.requireDemo(actor); err != nil {
		return "", err
	}
	ticket, err := s.catalog.GetTicketByID(ctx, ticketID)
	if err != nil {
		return "", err
	}
	payload, _, _ := s.qr.Payload(ticket.ID, ticket.TOTPSecret, s.clock.Now().Add(-2*time.Minute))
	return payload, nil
}

type rushJob struct {
	gateID  uuid.UUID
	payload string
}

func (s *DemoService) SimulateRush(ctx context.Context, actor domain.User, eventID uuid.UUID) (RushSummary, error) {
	if err := s.requireDemo(actor); err != nil {
		return RushSummary{}, err
	}
	if _, err := s.catalog.GetEventByID(ctx, eventID); err != nil {
		return RushSummary{}, err
	}
	jobs, err := s.buildRushJobs(ctx, eventID)
	if err != nil {
		return RushSummary{}, err
	}
	if len(jobs) != RushSize {
		return RushSummary{}, domain.ErrInvalidInput
	}

	start := time.Now()
	var (
		granted, already, expired, wrong, revoked, invalid, full atomic.Int32
		wg                                                       sync.WaitGroup
	)
	wg.Add(len(jobs))
	for _, job := range jobs {
		job := job
		go func() {
			defer wg.Done()
			started := time.Now()
			outcome, verr := s.validate.ValidateAction(ctx, job.gateID, actor.ID, job.payload, domain.ActionEntry, s.clock.Now())
			elapsed := time.Since(started)
			if verr != nil {
				invalid.Add(1)
				return
			}
			if s.metrics != nil {
				s.metrics.ObserveValidation(string(outcome.Action), string(outcome.Result), elapsed)
			}
			if s.live != nil {
				s.live.AfterValidation(ctx, outcome)
			}
			if s.security != nil {
				s.security.AfterValidation(ctx, outcome)
			}
			switch outcome.Result {
			case domain.ResultGranted:
				granted.Add(1)
			case domain.ResultRejectedAlreadyUsed:
				already.Add(1)
			case domain.ResultRejectedExpiredQR:
				expired.Add(1)
			case domain.ResultRejectedWrongZone:
				wrong.Add(1)
			case domain.ResultRejectedRevoked:
				revoked.Add(1)
			case domain.ResultRejectedCapacityFull:
				full.Add(1)
			default:
				invalid.Add(1)
			}
		}()
	}
	wg.Wait()
	return RushSummary{
		Granted:              int(granted.Load()),
		RejectedAlreadyUsed:  int(already.Load()),
		RejectedExpiredQR:    int(expired.Load()),
		RejectedWrongZone:    int(wrong.Load()),
		RejectedRevoked:      int(revoked.Load()),
		RejectedInvalidQR:    int(invalid.Load()),
		RejectedCapacityFull: int(full.Load()),
		DurationMs:           time.Since(start).Milliseconds(),
		Total:                RushSize,
	}, nil
}

func (s *DemoService) buildRushJobs(ctx context.Context, eventID uuid.UUID) ([]rushJob, error) {
	zones, err := s.catalog.ListZonesByEvent(ctx, eventID)
	if err != nil {
		return nil, err
	}
	gates, err := s.catalog.ListGatesByEvent(ctx, eventID)
	if err != nil {
		return nil, err
	}
	tickets, err := s.catalog.ListTicketsByEvent(ctx, eventID)
	if err != nil {
		return nil, err
	}

	activeGateByZone := map[uuid.UUID]domain.Gate{}
	var otherGate *domain.Gate
	for i := range gates {
		g := gates[i]
		if g.Status != domain.GateActive {
			continue
		}
		if _, ok := activeGateByZone[g.ZoneID]; !ok {
			activeGateByZone[g.ZoneID] = g
		}
		if otherGate == nil {
			cp := g
			otherGate = &cp
		}
	}
	if len(activeGateByZone) == 0 {
		return nil, domain.ErrInvalidInput
	}

	validByZone := map[uuid.UUID][]domain.Ticket{}
	var revoked []domain.Ticket
	for _, ticket := range tickets {
		if ticket.Status == domain.TicketRevoked {
			revoked = append(revoked, ticket)
			continue
		}
		if ticket.Status == domain.TicketValid {
			validByZone[ticket.ZoneID] = append(validByZone[ticket.ZoneID], ticket)
		}
	}

	now := s.clock.Now()
	jobs := make([]rushJob, 0, RushSize)

	appendValid := func(n int) {
		for _, zone := range zones {
			gate, ok := activeGateByZone[zone.ID]
			if !ok {
				continue
			}
			pool := validByZone[zone.ID]
			for len(pool) > 0 && n > 0 && len(jobs) < RushSize {
				ticket := pool[0]
				pool = pool[1:]
				validByZone[zone.ID] = pool
				payload, _, _ := s.qr.Payload(ticket.ID, ticket.TOTPSecret, now)
				jobs = append(jobs, rushJob{gateID: gate.ID, payload: payload})
				n--
			}
		}
	}

	appendExpired := func(n int) {
		past := now.Add(-2 * time.Minute)
		for _, zone := range zones {
			gate, ok := activeGateByZone[zone.ID]
			if !ok {
				continue
			}
			for _, ticket := range tickets {
				if n == 0 {
					return
				}
				if ticket.ZoneID != zone.ID || ticket.Status == domain.TicketRevoked {
					continue
				}
				payload, _, _ := s.qr.Payload(ticket.ID, ticket.TOTPSecret, past)
				jobs = append(jobs, rushJob{gateID: gate.ID, payload: payload})
				n--
			}
		}
	}

	appendRepeatedExpiredClones := func(n int) {
		past := now.Add(-2 * time.Minute)
		for _, ticket := range tickets {
			if ticket.Status == domain.TicketRevoked {
				continue
			}
			gate, ok := activeGateByZone[ticket.ZoneID]
			if !ok {
				continue
			}
			payload, _, _ := s.qr.Payload(ticket.ID, ticket.TOTPSecret, past)
			for i := 0; i < n; i++ {
				jobs = append(jobs, rushJob{gateID: gate.ID, payload: payload})
			}
			return
		}
	}

	appendWrong := func(n int) {
		for _, ticket := range tickets {
			if n == 0 {
				return
			}
			if ticket.Status == domain.TicketRevoked {
				continue
			}
			for _, gate := range activeGateByZone {
				if gate.ZoneID == ticket.ZoneID {
					continue
				}
				payload, _, _ := s.qr.Payload(ticket.ID, ticket.TOTPSecret, now)
				jobs = append(jobs, rushJob{gateID: gate.ID, payload: payload})
				n--
				break
			}
		}
	}

	appendRace := func(pairs int) {
		for _, zone := range zones {
			gate, ok := activeGateByZone[zone.ID]
			if !ok {
				continue
			}
			pool := validByZone[zone.ID]
			for len(pool) > 0 && pairs > 0 {
				ticket := pool[0]
				pool = pool[1:]
				validByZone[zone.ID] = pool
				payload, _, _ := s.qr.Payload(ticket.ID, ticket.TOTPSecret, now)
				jobs = append(jobs, rushJob{gateID: gate.ID, payload: payload}, rushJob{gateID: gate.ID, payload: payload})
				pairs--
			}
		}
	}

	appendValid(21)
	appendExpired(6)
	appendRepeatedExpiredClones(3)
	appendWrong(8)
	appendRace(6) // 12 jobs
	for len(jobs) < RushSize {
		if otherGate == nil {
			break
		}
		jobs = append(jobs, rushJob{gateID: otherGate.ID, payload: "PASE1.invalid"})
	}
	if len(jobs) > RushSize {
		jobs = jobs[:RushSize]
	}
	return jobs, nil
}
