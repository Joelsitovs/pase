package realtime

import (
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	EventAccessValidated   = "access_validated"
	EventCapacityUpdated   = "capacity_updated"
	EventSecurityAlert     = "security_alert"
	EventHeartbeat         = "heartbeat"
	EventAlertCreated      = "alert_created"
	EventAlertUpdated      = "alert_updated"
	EventAlertResolved     = "alert_resolved"
	EventGateStatusChanged = "gate_status_changed"
	EventTicketRevoked     = "ticket_revoked"
	EventGateBottleneck    = "gate_bottleneck"
)

type Message struct {
	Type      string    `json:"type"`
	EventID   uuid.UUID `json:"event_id"`
	Timestamp time.Time `json:"timestamp"`
	Payload   any       `json:"payload"`
}

type subscriber struct {
	ch chan Message
}

type Hub struct {
	mu     sync.RWMutex
	subs   map[uuid.UUID]map[*subscriber]struct{}
	closed bool
}

func NewHub() *Hub {
	return &Hub{subs: map[uuid.UUID]map[*subscriber]struct{}{}}
}

func (h *Hub) Subscribe(eventID uuid.UUID) (<-chan Message, func()) {
	sub := &subscriber{ch: make(chan Message, 32)}
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		close(sub.ch)
		return sub.ch, func() {}
	}
	if h.subs[eventID] == nil {
		h.subs[eventID] = map[*subscriber]struct{}{}
	}
	h.subs[eventID][sub] = struct{}{}
	h.mu.Unlock()

	var once sync.Once
	cancel := func() {
		once.Do(func() {
			h.mu.Lock()
			defer h.mu.Unlock()
			group := h.subs[eventID]
			if group == nil {
				return
			}
			if _, ok := group[sub]; !ok {
				return
			}
			delete(group, sub)
			if len(group) == 0 {
				delete(h.subs, eventID)
			}
			close(sub.ch)
		})
	}
	return sub.ch, cancel
}

func (h *Hub) Publish(eventID uuid.UUID, msg Message) {
	if msg.Timestamp.IsZero() {
		msg.Timestamp = time.Now().UTC()
	}
	if msg.EventID == uuid.Nil {
		msg.EventID = eventID
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.closed {
		return
	}
	for sub := range h.subs[eventID] {
		select {
		case sub.ch <- msg:
		default:
			// Slow consumers skip this event rather than blocking the hub.
		}
	}
}

func (h *Hub) SubscriberCount(eventID uuid.UUID) int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.subs[eventID])
}

func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	h.closed = true
	for eventID, group := range h.subs {
		for sub := range group {
			close(sub.ch)
		}
		delete(h.subs, eventID)
	}
}
