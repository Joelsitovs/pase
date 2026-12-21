package application

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/Joelsitovs/pase/apps/api/internal/domain"
	"github.com/Joelsitovs/pase/apps/api/internal/realtime"
	"github.com/google/uuid"
)

type ZoneOccupancy struct {
	ZoneID        uuid.UUID `json:"zone_id"`
	Name          string    `json:"name"`
	Code          string    `json:"code"`
	ColorHex      string    `json:"color_hex"`
	CurrentInside int       `json:"current_inside"`
	Capacity      int       `json:"capacity"`
	Percent       float64   `json:"percent"`
}

type TimelineBucket struct {
	Bucket   time.Time `json:"bucket"`
	Granted  int       `json:"granted"`
	Rejected int       `json:"rejected"`
}

type GateThroughput struct {
	GateID   uuid.UUID `json:"gate_id"`
	Name     string    `json:"name"`
	Code     string    `json:"code"`
	Granted  int       `json:"granted"`
	Rejected int       `json:"rejected"`
	Total    int       `json:"total"`
}

type SecurityAlert struct {
	ID        string     `json:"id"`
	Kind      string     `json:"kind"`
	Severity  string     `json:"severity"`
	Message   string     `json:"message"`
	ZoneID    *uuid.UUID `json:"zone_id,omitempty"`
	TicketID  *uuid.UUID `json:"ticket_id,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

type LiveMetrics struct {
	EventID     uuid.UUID          `json:"event_id"`
	GeneratedAt time.Time          `json:"generated_at"`
	Zones       []ZoneOccupancy    `json:"zones"`
	Timeline    []TimelineBucket   `json:"timeline"`
	Rejections  map[string]int     `json:"rejections"`
	Gates       []GateThroughput   `json:"gates"`
	Alerts      []SecurityAlert    `json:"alerts"`
	RecentScans []domain.AccessLog `json:"recent_scans"`
}

type MetricsStore interface {
	ListZonesByEvent(ctx context.Context, eventID uuid.UUID) ([]domain.Zone, error)
	ListGatesByEvent(ctx context.Context, eventID uuid.UUID) ([]domain.Gate, error)
	CountInside(ctx context.Context, zoneID uuid.UUID) (int, error)
	ListAccessLogsByEvent(ctx context.Context, eventID uuid.UUID, limit int) ([]domain.AccessLog, error)
	AccessTimeline(ctx context.Context, eventID uuid.UUID, since time.Time) ([]TimelineBucket, error)
	RejectionBreakdown(ctx context.Context, eventID uuid.UUID) (map[string]int, error)
	GateThroughput(ctx context.Context, eventID uuid.UUID) ([]GateThroughput, error)
	CountExpiredAttempts(ctx context.Context, ticketID uuid.UUID, since time.Time) (int, error)
	GetEventByID(ctx context.Context, id uuid.UUID) (domain.Event, error)
	GetGateByID(ctx context.Context, id uuid.UUID) (domain.Gate, error)
	GetZoneByID(ctx context.Context, id uuid.UUID) (domain.Zone, error)
}

type LiveService struct {
	store MetricsStore
	hub   *realtime.Hub
	clock Clock

	mu     sync.Mutex
	alerts map[uuid.UUID][]SecurityAlert
}

func NewLiveService(store MetricsStore, hub *realtime.Hub, clock Clock) *LiveService {
	return &LiveService{store: store, hub: hub, clock: clock, alerts: map[uuid.UUID][]SecurityAlert{}}
}

func (s *LiveService) Hub() *realtime.Hub { return s.hub }

func (s *LiveService) Metrics(ctx context.Context, actor domain.User, eventID uuid.UUID) (LiveMetrics, error) {
	if actor.Role != domain.RoleOrganizer && actor.Role != domain.RoleGateOperator {
		return LiveMetrics{}, domain.ErrForbidden
	}
	if _, err := s.store.GetEventByID(ctx, eventID); err != nil {
		return LiveMetrics{}, err
	}
	zones, err := s.store.ListZonesByEvent(ctx, eventID)
	if err != nil {
		return LiveMetrics{}, err
	}
	occupancy := make([]ZoneOccupancy, 0, len(zones))
	for _, zone := range zones {
		inside, cerr := s.store.CountInside(ctx, zone.ID)
		if cerr != nil {
			return LiveMetrics{}, cerr
		}
		percent := 0.0
		if zone.Capacity > 0 {
			percent = float64(inside) / float64(zone.Capacity) * 100
		}
		occupancy = append(occupancy, ZoneOccupancy{
			ZoneID: zone.ID, Name: zone.Name, Code: zone.Code, ColorHex: zone.ColorHex,
			CurrentInside: inside, Capacity: zone.Capacity, Percent: percent,
		})
	}
	now := s.clock.Now()
	rawTimeline, err := s.store.AccessTimeline(ctx, eventID, now.Add(-30*time.Minute))
	if err != nil {
		return LiveMetrics{}, err
	}
	timeline := fillTimeline(rawTimeline, now, 30)
	rejections, err := s.store.RejectionBreakdown(ctx, eventID)
	if err != nil {
		return LiveMetrics{}, err
	}
	gates, err := s.store.GateThroughput(ctx, eventID)
	if err != nil {
		return LiveMetrics{}, err
	}
	logs, err := s.store.ListAccessLogsByEvent(ctx, eventID, 40)
	if err != nil {
		return LiveMetrics{}, err
	}
	alerts := s.collectAlerts(ctx, eventID, occupancy)
	return LiveMetrics{
		EventID: eventID, GeneratedAt: now, Zones: occupancy, Timeline: timeline,
		Rejections: rejections, Gates: gates, Alerts: alerts, RecentScans: logs,
	}, nil
}

func (s *LiveService) AfterValidation(ctx context.Context, outcome domain.ValidationOutcome) {
	eventID := outcome.Log.EventID
	s.hub.Publish(eventID, realtime.Message{
		Type: realtime.EventAccessValidated,
		Payload: map[string]any{
			"result":     outcome.Result,
			"action":     outcome.Action,
			"reason":     outcome.Reason,
			"gate_id":    outcome.Log.GateID,
			"ticket_id":  outcome.Log.TicketID,
			"scanned_at": outcome.Log.ScannedAt,
			"holder":     holderName(outcome.Ticket),
			"log_id":     outcome.Log.ID,
		},
	})

	gate, err := s.store.GetGateByID(ctx, outcome.Log.GateID)
	if err != nil {
		return
	}
	zone, err := s.store.GetZoneByID(ctx, gate.ZoneID)
	if err != nil {
		return
	}
	inside, err := s.store.CountInside(ctx, zone.ID)
	if err != nil {
		return
	}
	percent := 0.0
	if zone.Capacity > 0 {
		percent = float64(inside) / float64(zone.Capacity) * 100
	}
	s.hub.Publish(eventID, realtime.Message{
		Type: realtime.EventCapacityUpdated,
		Payload: map[string]any{
			"zone_id":        zone.ID,
			"name":           zone.Name,
			"current_inside": inside,
			"capacity":       zone.Capacity,
			"percent":        percent,
		},
	})

	if outcome.Result == domain.ResultRejectedExpiredQR && outcome.Log.TicketID != nil {
		count, cerr := s.store.CountExpiredAttempts(ctx, *outcome.Log.TicketID, s.clock.Now().Add(-15*time.Minute))
		if cerr == nil && count >= 2 {
			s.pushAlert(eventID, SecurityAlert{
				ID: uuid.NewString(), Kind: "cloning_attempt", Severity: "high",
				Message:  "Posible clonado: el mismo billete ha presentado un QR caducado de forma repetida.",
				TicketID: outcome.Log.TicketID, CreatedAt: s.clock.Now(),
			})
		}
	}
	if percent >= 90 {
		zoneID := zone.ID
		s.pushAlert(eventID, SecurityAlert{
			ID: uuid.NewString(), Kind: "capacity_high", Severity: "warning",
			Message: fmt.Sprintf("Aforo alto en %s: %.0f%% de ocupación.", zone.Name, percent),
			ZoneID:  &zoneID, CreatedAt: s.clock.Now(),
		})
	}
}

func (s *LiveService) ResetAlerts(eventID uuid.UUID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.alerts, eventID)
}

func (s *LiveService) pushAlert(eventID uuid.UUID, alert SecurityAlert) {
	s.mu.Lock()
	list := append([]SecurityAlert{alert}, s.alerts[eventID]...)
	if len(list) > 20 {
		list = list[:20]
	}
	s.alerts[eventID] = list
	s.mu.Unlock()
	s.hub.Publish(eventID, realtime.Message{Type: realtime.EventSecurityAlert, Payload: alert})
}

func (s *LiveService) collectAlerts(ctx context.Context, eventID uuid.UUID, zones []ZoneOccupancy) []SecurityAlert {
	s.mu.Lock()
	cached := append([]SecurityAlert{}, s.alerts[eventID]...)
	s.mu.Unlock()
	if len(cached) > 0 {
		return cached
	}
	out := make([]SecurityAlert, 0)
	for _, zone := range zones {
		if zone.Percent >= 90 {
			id := zone.ZoneID
			out = append(out, SecurityAlert{
				ID: "capacity-" + zone.ZoneID.String(), Kind: "capacity_high", Severity: "warning",
				Message: fmt.Sprintf("Aforo alto en %s: %.0f%% de ocupación.", zone.Name, zone.Percent),
				ZoneID:  &id, CreatedAt: s.clock.Now(),
			})
		}
	}
	logs, err := s.store.ListAccessLogsByEvent(ctx, eventID, 80)
	if err != nil {
		return out
	}
	expired := map[uuid.UUID]int{}
	for _, log := range logs {
		if log.Result == domain.ResultRejectedExpiredQR && log.TicketID != nil {
			expired[*log.TicketID]++
		}
	}
	for ticketID, n := range expired {
		if n >= 2 {
			id := ticketID
			out = append(out, SecurityAlert{
				ID: "clone-" + ticketID.String(), Kind: "cloning_attempt", Severity: "high",
				Message:  "Posible clonado: se han detectado lecturas repetidas de un QR caducado.",
				TicketID: &id, CreatedAt: s.clock.Now(),
			})
		}
	}
	return out
}

func holderName(ticket *domain.Ticket) string {
	if ticket == nil {
		return ""
	}
	return ticket.HolderName
}

func fillTimeline(raw []TimelineBucket, now time.Time, minutes int) []TimelineBucket {
	byMinute := map[int64]TimelineBucket{}
	for _, item := range raw {
		key := item.Bucket.UTC().Truncate(time.Minute).Unix()
		byMinute[key] = item
	}
	end := now.UTC().Truncate(time.Minute)
	out := make([]TimelineBucket, 0, minutes)
	for i := minutes - 1; i >= 0; i-- {
		bucket := end.Add(-time.Duration(i) * time.Minute)
		if found, ok := byMinute[bucket.Unix()]; ok {
			found.Bucket = bucket
			out = append(out, found)
			continue
		}
		out = append(out, TimelineBucket{Bucket: bucket})
	}
	return out
}

func (s *LiveService) ClearAlerts() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.alerts = map[uuid.UUID][]SecurityAlert{}
}
