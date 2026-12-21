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

type GateBottleneck struct {
	GateID              uuid.UUID  `json:"gate_id"`
	GateName            string     `json:"gate_name"`
	GateCode            string     `json:"gate_code"`
	Reason              string     `json:"reason"`
	Scans               int        `json:"scans"`
	Rejections          int        `json:"rejections"`
	PausedAttempts      int        `json:"paused_attempts"`
	AlternativeGateID   *uuid.UUID `json:"alternative_gate_id,omitempty"`
	AlternativeGateName string     `json:"alternative_gate_name,omitempty"`
	AlternativeGateCode string     `json:"alternative_gate_code,omitempty"`
	Recommendation      string     `json:"recommendation"`
}

type LiveMetrics struct {
	EventID     uuid.UUID          `json:"event_id"`
	GeneratedAt time.Time          `json:"generated_at"`
	Zones       []ZoneOccupancy    `json:"zones"`
	Timeline    []TimelineBucket   `json:"timeline"`
	Rejections  map[string]int     `json:"rejections"`
	Gates       []GateThroughput   `json:"gates"`
	Bottlenecks []GateBottleneck   `json:"bottlenecks"`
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
	CountGateScansSince(ctx context.Context, gateID uuid.UUID, since time.Time) (int, error)
	CountGateRejectionsSince(ctx context.Context, gateID uuid.UUID, since time.Time) (int, error)
	CountGatePausedAttemptsSince(ctx context.Context, gateID uuid.UUID, since time.Time) (int, error)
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
	bottlenecks := s.DetectBottlenecks(ctx, eventID)
	return LiveMetrics{
		EventID: eventID, GeneratedAt: now, Zones: occupancy, Timeline: timeline,
		Rejections: rejections, Gates: gates, Bottlenecks: bottlenecks, Alerts: alerts, RecentScans: logs,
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

	for _, bottleneck := range s.DetectBottlenecks(ctx, eventID) {
		if bottleneck.GateID != outcome.Log.GateID {
			continue
		}
		s.hub.Publish(eventID, realtime.Message{Type: realtime.EventGateBottleneck, Payload: bottleneck})
	}
}

const (
	bottleneckWindow         = 25 * time.Second
	bottleneckScanBurst      = 10
	bottleneckRejectionSpike = 4
)

type gateLoad struct {
	gate           domain.Gate
	scans          int
	rejections     int
	pausedAttempts int
}

func (s *LiveService) DetectBottlenecks(ctx context.Context, eventID uuid.UUID) []GateBottleneck {
	gates, err := s.store.ListGatesByEvent(ctx, eventID)
	if err != nil {
		return []GateBottleneck{}
	}
	since := s.clock.Now().Add(-bottleneckWindow)
	loads := make([]gateLoad, 0, len(gates))
	for _, gate := range gates {
		scans, _ := s.store.CountGateScansSince(ctx, gate.ID, since)
		rejections, _ := s.store.CountGateRejectionsSince(ctx, gate.ID, since)
		pausedAttempts, _ := s.store.CountGatePausedAttemptsSince(ctx, gate.ID, since)
		loads = append(loads, gateLoad{gate: gate, scans: scans, rejections: rejections, pausedAttempts: pausedAttempts})
	}

	out := make([]GateBottleneck, 0)
	for _, item := range loads {
		reason := ""
		switch {
		case item.gate.Paused() && (item.scans > 0 || item.pausedAttempts > 0):
			reason = "paused_traffic"
		case item.rejections >= bottleneckRejectionSpike:
			reason = "rejection_spike"
		case item.scans >= bottleneckScanBurst:
			reason = "scan_burst"
		}
		if reason == "" {
			continue
		}
		alt := pickAlternativeGate(item.gate.ID, loads)
		rec := GateBottleneck{
			GateID: item.gate.ID, GateName: item.gate.Name, GateCode: item.gate.Code,
			Reason: reason, Scans: item.scans, Rejections: item.rejections, PausedAttempts: item.pausedAttempts,
		}
		if alt != nil {
			id := alt.gate.ID
			rec.AlternativeGateID = &id
			rec.AlternativeGateName = alt.gate.Name
			rec.AlternativeGateCode = alt.gate.Code
			rec.Recommendation = fmt.Sprintf("Desvía a los asistentes hacia %s (%s), que está abierta y con menor carga.", alt.gate.Name, alt.gate.Code)
		} else {
			rec.Recommendation = "No hay otra puerta abierta con menor carga. Reanuda o refuerza el control en esta puerta."
		}
		switch reason {
		case "paused_traffic":
			rec.Recommendation = "La puerta está pausada y sigue llegando tráfico. " + rec.Recommendation
		case "rejection_spike":
			rec.Recommendation = "Hay un pico de rechazos en esta puerta. " + rec.Recommendation
		default:
			rec.Recommendation = "La puerta está saturada por una ráfaga de lecturas. " + rec.Recommendation
		}
		out = append(out, rec)
	}
	return out
}

func pickAlternativeGate(current uuid.UUID, loads []gateLoad) *gateLoad {
	var best *gateLoad
	for i := range loads {
		item := loads[i]
		if item.gate.ID == current || item.gate.Paused() {
			continue
		}
		if best == nil || item.scans < best.scans || (item.scans == best.scans && item.rejections < best.rejections) {
			copyItem := item
			best = &copyItem
		}
	}
	return best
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
