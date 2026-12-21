package domain

import (
	"time"

	"github.com/google/uuid"
)

type Role string

const (
	RoleOrganizer    Role = "organizador"
	RoleGateOperator Role = "operario_puerta"
	RoleAttendee     Role = "asistente"
)

func (r Role) Valid() bool {
	switch r {
	case RoleOrganizer, RoleGateOperator, RoleAttendee:
		return true
	default:
		return false
	}
}

type EventStatus string

const (
	EventDraft    EventStatus = "draft"
	EventLive     EventStatus = "live"
	EventFinished EventStatus = "finished"
)

func (s EventStatus) Valid() bool {
	switch s {
	case EventDraft, EventLive, EventFinished:
		return true
	default:
		return false
	}
}

type GateStatus string

const (
	GateActive GateStatus = "active"
	GatePaused GateStatus = "paused"
)

func (s GateStatus) Valid() bool {
	return s == GateActive || s == GatePaused
}

type TicketStatus string

const (
	TicketValid      TicketStatus = "valid"
	TicketCheckedIn  TicketStatus = "checked_in"
	TicketCheckedOut TicketStatus = "checked_out"
	TicketRevoked    TicketStatus = "revoked"
)

func (s TicketStatus) Valid() bool {
	switch s {
	case TicketValid, TicketCheckedIn, TicketCheckedOut, TicketRevoked:
		return true
	default:
		return false
	}
}

type ReentryPolicy string

const (
	ReentryNone      ReentryPolicy = "none"
	ReentryLimited   ReentryPolicy = "limited"
	ReentryUnlimited ReentryPolicy = "unlimited"
)

func (p ReentryPolicy) Valid() bool {
	switch p {
	case ReentryNone, ReentryLimited, ReentryUnlimited:
		return true
	default:
		return false
	}
}

func (p ReentryPolicy) AllowsReentry() bool {
	return p == ReentryLimited || p == ReentryUnlimited
}

type AccessAction string

const (
	ActionEntry AccessAction = "entry"
	ActionExit  AccessAction = "exit"
)

type AccessResult string

const (
	ResultGranted              AccessResult = "granted"
	ResultRejectedExpiredQR    AccessResult = "rejected_expired_qr"
	ResultRejectedAlreadyUsed  AccessResult = "rejected_already_used"
	ResultRejectedWrongZone    AccessResult = "rejected_wrong_zone"
	ResultRejectedRevoked      AccessResult = "rejected_revoked"
	ResultRejectedInvalidQR    AccessResult = "rejected_invalid_qr"
	ResultRejectedCapacityFull       AccessResult = "rejected_capacity_full"
	ResultRejectedGatePaused         AccessResult = "rejected_gate_paused"
	ResultRejectedReentryNotAllowed  AccessResult = "rejected_reentry_not_allowed"
	ResultRejectedReentryLimit       AccessResult = "rejected_reentry_limit"
)

const (
	ReentryNotAllowedReason = "Esta zona no permite reentrada tras salir."
	ReentryLimitReason      = "Límite de reentradas alcanzado para esta zona."
	NotInsideReason         = "El billete no está dentro de la zona."
)

const GatePausedReason = "Puerta pausada por seguridad desde Sala de Control."

type User struct {
	ID           uuid.UUID
	Email        string
	PasswordHash string
	FullName     string
	Role         Role
	CreatedAt    time.Time
}

type Session struct {
	TokenHash string
	UserID    uuid.UUID
	ExpiresAt time.Time
	CreatedAt time.Time
}

type Event struct {
	ID            uuid.UUID
	Slug          string
	Name          string
	VenueName     string
	City          string
	StartsAt      time.Time
	EndsAt        time.Time
	Status        EventStatus
	TotalCapacity int
	CreatedBy     uuid.UUID
	CreatedAt     time.Time
}

type Zone struct {
	ID            uuid.UUID
	EventID       uuid.UUID
	Name          string
	Code          string
	Capacity      int
	ColorHex      string
	AllowReentry  bool
	ReentryPolicy ReentryPolicy
	MaxReentries  int
	CreatedAt     time.Time
}

func (z Zone) Policy() ReentryPolicy {
	if z.ReentryPolicy.Valid() {
		return z.ReentryPolicy
	}
	if z.AllowReentry {
		return ReentryUnlimited
	}
	return ReentryNone
}

func (z *Zone) SyncReentry() {
	if !z.ReentryPolicy.Valid() {
		if z.AllowReentry {
			z.ReentryPolicy = ReentryUnlimited
		} else {
			z.ReentryPolicy = ReentryNone
		}
	}
	if z.ReentryPolicy != ReentryLimited {
		if z.ReentryPolicy == ReentryNone {
			z.MaxReentries = 0
		}
	}
	if z.MaxReentries < 0 {
		z.MaxReentries = 0
	}
	z.AllowReentry = z.ReentryPolicy.AllowsReentry()
}

type Gate struct {
	ID           uuid.UUID
	EventID      uuid.UUID
	ZoneID       uuid.UUID
	Name         string
	Code         string
	Status       GateStatus
	IsPaused     bool
	PausedReason *string
	PausedAt     *time.Time
	CreatedAt    time.Time
}

func (g Gate) Paused() bool {
	return g.IsPaused || g.Status == GatePaused
}

type Ticket struct {
	ID            uuid.UUID
	EventID       uuid.UUID
	ZoneID        uuid.UUID
	HolderName    string
	HolderEmail   string
	SeatLabel     *string
	TOTPSecret    []byte
	Status        TicketStatus
	CheckedInAt   *time.Time
	ExitedAt      *time.Time
	ReentriesUsed int
	LastGateID    *uuid.UUID
	ExternalRef   *string
	CreatedAt     time.Time
}

func (t Ticket) Inside() bool {
	return t.Status == TicketCheckedIn
}

func (t Ticket) HasExited() bool {
	return t.Status == TicketCheckedOut || t.ExitedAt != nil
}

type AccessLog struct {
	ID         uuid.UUID    `json:"id"`
	EventID    uuid.UUID    `json:"eventId"`
	TicketID   *uuid.UUID   `json:"ticketId"`
	GateID     uuid.UUID    `json:"gateId"`
	OperatorID *uuid.UUID   `json:"operatorId"`
	Action     AccessAction `json:"action"`
	Result     AccessResult `json:"result"`
	Reason     string       `json:"reason"`
	ScannedAt  time.Time    `json:"scannedAt"`
}

type QRToken struct {
	Payload     string
	Step        int64
	ValidUntil  time.Time
	StepSeconds int
	ServerTime  time.Time
}

type ValidationOutcome struct {
	Result AccessResult
	Action AccessAction
	Reason string
	Ticket *Ticket
	Log    AccessLog
}

type TicketPass struct {
	Ticket Ticket
	Event  Event
	Zone   Zone
}

type GateSnapshot struct {
	Gate      Gate
	Zone      Zone
	Occupancy int
}

type OfflineScanInput struct {
	ClientScanID string
	QRPayload    string
	Action       AccessAction
	ScannedAt    time.Time
}

type OfflineScanResult struct {
	ClientScanID string
	Status       string
	Result       AccessResult
	Action       AccessAction
	Reason       string
	Ticket       *Ticket
	Log          *AccessLog
}

const (
	OfflineReconciled = "reconciled"
	OfflineDuplicate  = "duplicate"
)

func (a AccessAction) Valid() bool {
	return a == ActionEntry || a == ActionExit
}

type WebhookDelivery struct {
	ID             uuid.UUID
	EventID        uuid.UUID
	IdempotencyKey string
	ProviderName   string
	PayloadSHA256  string
	TicketsSynced  int
	Status         string
	ReceivedAt     time.Time
}

type AuditRow struct {
	ID           uuid.UUID
	EventID      uuid.UUID
	TicketID     *uuid.UUID
	HolderName   string
	HolderEmail  string
	ZoneName     string
	ZoneCode     string
	GateID       uuid.UUID
	GateName     string
	GateCode     string
	OperatorID   *uuid.UUID
	OperatorName string
	Action       AccessAction
	Result       AccessResult
	Reason       string
	ScannedAt    time.Time
}

type AuditFilter struct {
	Result AccessResult
	GateID *uuid.UUID
}

type WebhookTicketInput struct {
	ExternalRef string
	HolderName  string
	HolderEmail string
	ZoneCode    string
	SeatLabel   *string
}

type TransferStatus string

const (
	TransferPending   TransferStatus = "pending"
	TransferAccepted  TransferStatus = "accepted"
	TransferCancelled TransferStatus = "cancelled"
	TransferExpired   TransferStatus = "expired"
)

func (s TransferStatus) Valid() bool {
	switch s {
	case TransferPending, TransferAccepted, TransferCancelled, TransferExpired:
		return true
	default:
		return false
	}
}

type TicketTransfer struct {
	ID                        uuid.UUID
	TicketID                  uuid.UUID
	FromUserID                *uuid.UUID
	FromHolderName            string
	FromHolderEmail           string
	ToHolderName              string
	ToEmail                   string
	TokenHash                 string
	Status                    TransferStatus
	ExpiresAt                 time.Time
	CreatedAt                 time.Time
	AcceptedAt                *time.Time
	AcceptedByUserID          *uuid.UUID
	PreviousSecretFingerprint *string
	NewSecretFingerprint      *string
}

type TransferPreview struct {
	Transfer TicketTransfer
	Ticket   Ticket
	Event    Event
	Zone     Zone
}

type EventTransferRow struct {
	Transfer     TicketTransfer
	TicketStatus TicketStatus
	SeatLabel    *string
	ZoneName     string
	ZoneCode     string
	ExternalRef  *string
}

type AlertType string

const (
	AlertRepeatedExpiredQR        AlertType = "repeated_expired_qr"
	AlertRepeatedDuplicateAttempt AlertType = "repeated_duplicate_attempt"
	AlertGateRejectionBurst       AlertType = "gate_rejection_burst"
)

func (t AlertType) Valid() bool {
	switch t {
	case AlertRepeatedExpiredQR, AlertRepeatedDuplicateAttempt, AlertGateRejectionBurst:
		return true
	default:
		return false
	}
}

type AlertSeverity string

const (
	AlertSeverityMedium AlertSeverity = "medium"
	AlertSeverityHigh   AlertSeverity = "high"
)

type AlertStatus string

const (
	AlertOpen     AlertStatus = "open"
	AlertResolved AlertStatus = "resolved"
)

type SecurityAlertRecord struct {
	ID               uuid.UUID
	EventID          uuid.UUID
	TicketID         *uuid.UUID
	GateID           *uuid.UUID
	AlertType        AlertType
	Severity         AlertSeverity
	Title            string
	Description      string
	Occurrences      int
	Status           AlertStatus
	ActionTaken      *string
	CreatedAt        time.Time
	UpdatedAt        time.Time
	ResolvedAt       *time.Time
	ResolvedByUserID *uuid.UUID
}
