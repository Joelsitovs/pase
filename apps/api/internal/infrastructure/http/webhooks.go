package httpinfra

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/Joelsitovs/pase/apps/api/internal/application"
	"github.com/Joelsitovs/pase/apps/api/internal/domain"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type webhookTicketBody struct {
	ExternalRef string  `json:"externalRef"`
	HolderName  string  `json:"holderName"`
	HolderEmail string  `json:"holderEmail"`
	ZoneCode    string  `json:"zoneCode"`
	SeatLabel   *string `json:"seatLabel"`
}

type webhookBatchBody struct {
	EventID      uuid.UUID           `json:"eventId"`
	ProviderName string              `json:"providerName"`
	Tickets      []webhookTicketBody `json:"tickets"`
}

func (s *Server) ingestWebhook(w http.ResponseWriter, r *http.Request) {
	if s.webhooks == nil {
		writeError(w, domain.ErrWebhookDisabled)
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeError(w, domain.ErrInvalidInput)
		return
	}
	var body webhookBatchBody
	if err := json.Unmarshal(raw, &body); err != nil {
		writeError(w, domain.ErrInvalidInput)
		return
	}
	result, err := s.webhooks.Ingest(
		r.Context(),
		r.Header.Get("X-Idempotency-Key"),
		r.Header.Get("X-Pase-Signature"),
		raw,
		toWebhookBatch(body),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toWebhookResultDTO(result))
}

func (s *Server) listWebhooks(w http.ResponseWriter, r *http.Request) {
	if s.webhooks == nil {
		writeError(w, domain.ErrNotFound)
		return
	}
	id, err := parseUUIDParam(chi.URLParam(r, "eventID"))
	if err != nil {
		writeError(w, err)
		return
	}
	items, err := s.webhooks.List(r.Context(), userFrom(r), id)
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]webhookDeliveryDTO, 0, len(items))
	for _, item := range items {
		out = append(out, toWebhookDeliveryDTO(item))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) simulateWebhook(w http.ResponseWriter, r *http.Request) {
	if s.webhooks == nil {
		writeError(w, domain.ErrForbidden)
		return
	}
	id, err := parseUUIDParam(chi.URLParam(r, "eventID"))
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		IdempotencyKey string `json:"idempotencyKey"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	batch, err := s.webhooks.SampleBatch(r.Context(), userFrom(r), id)
	if err != nil {
		writeError(w, err)
		return
	}
	payload, err := json.Marshal(webhookBatchBody{
		EventID:      batch.EventID,
		ProviderName: batch.ProviderName,
		Tickets:      fromWebhookTickets(batch.Tickets),
	})
	if err != nil {
		writeError(w, err)
		return
	}
	key := strings.TrimSpace(body.IdempotencyKey)
	if key == "" {
		key = "demo-" + uuid.NewString()
	}
	result, err := s.webhooks.Ingest(r.Context(), key, s.webhooks.Sign(payload), payload, batch)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toWebhookResultDTO(result))
}

func toWebhookBatch(body webhookBatchBody) application.WebhookBatch {
	tickets := make([]domain.WebhookTicketInput, 0, len(body.Tickets))
	for _, item := range body.Tickets {
		tickets = append(tickets, domain.WebhookTicketInput{
			ExternalRef: item.ExternalRef, HolderName: item.HolderName, HolderEmail: item.HolderEmail,
			ZoneCode: item.ZoneCode, SeatLabel: item.SeatLabel,
		})
	}
	return application.WebhookBatch{EventID: body.EventID, ProviderName: body.ProviderName, Tickets: tickets}
}

func fromWebhookTickets(items []domain.WebhookTicketInput) []webhookTicketBody {
	out := make([]webhookTicketBody, 0, len(items))
	for _, item := range items {
		out = append(out, webhookTicketBody{
			ExternalRef: item.ExternalRef, HolderName: item.HolderName, HolderEmail: item.HolderEmail,
			ZoneCode: item.ZoneCode, SeatLabel: item.SeatLabel,
		})
	}
	return out
}

type webhookDeliveryDTO struct {
	ID             uuid.UUID `json:"id"`
	EventID        uuid.UUID `json:"eventId"`
	IdempotencyKey string    `json:"idempotencyKey"`
	ProviderName   string    `json:"providerName"`
	PayloadSHA256  string    `json:"payloadSha256"`
	TicketsSynced  int       `json:"ticketsSynced"`
	Status         string    `json:"status"`
	ReceivedAt     string    `json:"receivedAt"`
}

func toWebhookDeliveryDTO(d domain.WebhookDelivery) webhookDeliveryDTO {
	return webhookDeliveryDTO{
		ID: d.ID, EventID: d.EventID, IdempotencyKey: d.IdempotencyKey, ProviderName: d.ProviderName,
		PayloadSHA256: d.PayloadSHA256, TicketsSynced: d.TicketsSynced, Status: d.Status,
		ReceivedAt: d.ReceivedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
	}
}

func toWebhookResultDTO(result application.WebhookSyncResult) map[string]any {
	tickets := make([]ticketDTO, 0, len(result.Tickets))
	for _, ticket := range result.Tickets {
		tickets = append(tickets, toTicketDTO(ticket))
	}
	return map[string]any{
		"delivery": toWebhookDeliveryDTO(result.Delivery),
		"replayed": result.Replayed,
		"tickets":  tickets,
	}
}
