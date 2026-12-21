package application

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"strings"
	"time"

	"github.com/Joelsitovs/pase/apps/api/internal/domain"
	"github.com/google/uuid"
)

type AuditStore interface {
	GetEventByID(ctx context.Context, id uuid.UUID) (domain.Event, error)
	ListAuditRows(ctx context.Context, eventID uuid.UUID, filter domain.AuditFilter, limit int) ([]domain.AuditRow, error)
}

type AuditService struct {
	store AuditStore
}

func NewAuditService(store AuditStore) *AuditService {
	return &AuditService{store: store}
}

func (s *AuditService) List(ctx context.Context, actor domain.User, eventID uuid.UUID, filter domain.AuditFilter) ([]domain.AuditRow, error) {
	if actor.Role != domain.RoleOrganizer {
		return nil, domain.ErrForbidden
	}
	if _, err := s.store.GetEventByID(ctx, eventID); err != nil {
		return nil, err
	}
	return s.store.ListAuditRows(ctx, eventID, filter, 400)
}

func (s *AuditService) ExportCSV(ctx context.Context, actor domain.User, eventID uuid.UUID, filter domain.AuditFilter) ([]byte, error) {
	if actor.Role != domain.RoleOrganizer {
		return nil, domain.ErrForbidden
	}
	if _, err := s.store.GetEventByID(ctx, eventID); err != nil {
		return nil, err
	}
	rows, err := s.store.ListAuditRows(ctx, eventID, filter, 10000)
	if err != nil {
		return nil, err
	}
	loc, err := time.LoadLocation("Europe/Madrid")
	if err != nil {
		loc = time.FixedZone("CET", 3600)
	}

	var buf bytes.Buffer
	buf.Write([]byte{0xEF, 0xBB, 0xBF})
	w := csv.NewWriter(&buf)
	if err := w.Write([]string{"titular", "correo", "zona", "puerta", "operario", "accion", "resultado", "motivo", "marca_temporal"}); err != nil {
		return nil, err
	}
	for _, row := range rows {
		record := []string{
			csvSafe(row.HolderName),
			csvSafe(row.HolderEmail),
			csvSafe(row.ZoneName),
			csvSafe(row.GateName),
			csvSafe(row.OperatorName),
			csvSafe(string(row.Action)),
			csvSafe(string(row.Result)),
			csvSafe(row.Reason),
			row.ScannedAt.In(loc).Format(time.RFC3339),
		}
		if err := w.Write(record); err != nil {
			return nil, err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func ParseAuditFilter(result, gateID string) (domain.AuditFilter, error) {
	var filter domain.AuditFilter
	result = strings.TrimSpace(result)
	if result != "" {
		filter.Result = domain.AccessResult(result)
		switch filter.Result {
		case domain.ResultGranted, domain.ResultRejectedExpiredQR, domain.ResultRejectedAlreadyUsed,
			domain.ResultRejectedWrongZone, domain.ResultRejectedRevoked, domain.ResultRejectedInvalidQR,
			domain.ResultRejectedCapacityFull:
		default:
			return domain.AuditFilter{}, domain.ErrInvalidInput
		}
	}
	gateID = strings.TrimSpace(gateID)
	if gateID != "" {
		id, err := uuid.Parse(gateID)
		if err != nil {
			return domain.AuditFilter{}, domain.ErrInvalidInput
		}
		filter.GateID = &id
	}
	return filter, nil
}

func csvSafe(value string) string {
	if value == "" {
		return value
	}
	switch value[0] {
	case '=', '+', '-', '@':
		return "'" + value
	default:
		return value
	}
}

func AuditFilename(event domain.Event) string {
	slug := event.Slug
	if slug == "" {
		slug = "evento"
	}
	return fmt.Sprintf("pase-auditoria-%s.csv", slug)
}
