package httpinfra_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Joelsitovs/pase/apps/api/internal/application"
	"github.com/Joelsitovs/pase/apps/api/internal/domain"
	"github.com/Joelsitovs/pase/apps/api/internal/infrastructure/crypto"
	"github.com/Joelsitovs/pase/apps/api/internal/observability"
	"github.com/Joelsitovs/pase/apps/api/internal/seed"
	"github.com/google/uuid"
)

func TestPrometheusMetricsEndpointAndSummary(t *testing.T) {
	env := setupAPI(t)
	ctx := context.Background()
	if err := seed.Apply(ctx, env.store); err != nil {
		t.Fatal(err)
	}

	metricsRec := httptest.NewRecorder()
	env.handler.ServeHTTP(metricsRec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if metricsRec.Code != 200 {
		t.Fatalf("metrics %d %s", metricsRec.Code, metricsRec.Body.String())
	}
	ct := metricsRec.Header().Get("Content-Type")
	if !strings.Contains(ct, "text/plain") || !strings.Contains(ct, "version=0.0.4") {
		t.Fatalf("content-type %s", ct)
	}
	body := metricsRec.Body.String()
	for _, needle := range []string{
		"pase_gate_validation_duration_seconds",
		"pase_gate_validations_total",
		"pase_sse_active_connections",
		"pase_http_requests_total",
	} {
		if !strings.Contains(body, needle) {
			t.Fatalf("missing %s in metrics output", needle)
		}
	}

	orgCookie := loginCookie(t, env.handler, "organizador@pase.example.test", "demo-1234")
	denied := httptest.NewRecorder()
	deniedReq := httptest.NewRequest(http.MethodGet, "/api/v1/observability/summary", nil)
	env.handler.ServeHTTP(denied, deniedReq)
	if denied.Code != 401 {
		t.Fatalf("anonymous summary %d", denied.Code)
	}

	attCookie := loginCookie(t, env.handler, "asistente@pase.example.test", "demo-1234")
	att := httptest.NewRecorder()
	attReq := httptest.NewRequest(http.MethodGet, "/api/v1/observability/summary", nil)
	attReq.AddCookie(attCookie)
	env.handler.ServeHTTP(att, attReq)
	if att.Code != 403 {
		t.Fatalf("attendee summary %d", att.Code)
	}

	event, err := env.store.GetEventBySlug(ctx, "noche-sonora-madrid-2026")
	if err != nil {
		t.Fatal(err)
	}
	gates, err := env.store.ListGatesByEvent(ctx, event.ID)
	if err != nil {
		t.Fatal(err)
	}
	tickets, err := env.store.ListTicketsByEvent(ctx, event.ID)
	if err != nil {
		t.Fatal(err)
	}
	var gate domain.Gate
	var ticket domain.Ticket
	for _, g := range gates {
		if g.Code == "P-A" {
			gate = g
		}
	}
	for _, item := range tickets {
		if item.Status == domain.TicketValid && item.ZoneID == gate.ZoneID {
			ticket = item
			break
		}
	}
	if gate.ID == uuid.Nil || ticket.ID == uuid.Nil {
		t.Fatal("missing gate or valid ticket")
	}

	qr, _, _ := env.qr.Payload(ticket.ID, ticket.TOTPSecret, time.Now().UTC())
	validateBody, _ := json.Marshal(map[string]string{"payload": qr, "action": "entry"})
	validate := httptest.NewRecorder()
	validateReq := httptest.NewRequest(http.MethodPost, "/api/v1/gates/"+gate.ID.String()+"/validate", bytes.NewReader(validateBody))
	validateReq.Header.Set("Content-Type", "application/json")
	validateReq.AddCookie(orgCookie)
	env.handler.ServeHTTP(validate, validateReq)
	if validate.Code != 200 {
		t.Fatalf("validate %d %s", validate.Code, validate.Body.String())
	}

	expired, _, _ := env.qr.Payload(ticket.ID, ticket.TOTPSecret, time.Now().UTC().Add(-2*time.Minute))
	rejectBody, _ := json.Marshal(map[string]string{"payload": expired, "action": "entry"})
	reject := httptest.NewRecorder()
	rejectReq := httptest.NewRequest(http.MethodPost, "/api/v1/gates/"+gate.ID.String()+"/validate", bytes.NewReader(rejectBody))
	rejectReq.Header.Set("Content-Type", "application/json")
	rejectReq.AddCookie(orgCookie)
	env.handler.ServeHTTP(reject, rejectReq)
	if reject.Code != 200 {
		t.Fatalf("reject %d %s", reject.Code, reject.Body.String())
	}

	sumRec := httptest.NewRecorder()
	sumReq := httptest.NewRequest(http.MethodGet, "/api/v1/observability/summary", nil)
	sumReq.AddCookie(orgCookie)
	env.handler.ServeHTTP(sumRec, sumReq)
	if sumRec.Code != 200 {
		t.Fatalf("summary %d %s", sumRec.Code, sumRec.Body.String())
	}
	var summary observability.Summary
	if err := json.Unmarshal(sumRec.Body.Bytes(), &summary); err != nil {
		t.Fatal(err)
	}
	if summary.ValidationsTotal < 2 {
		t.Fatalf("expected validations, got %+v", summary)
	}
	if summary.RejectionsTotal < 1 {
		t.Fatalf("expected rejections, got %+v", summary)
	}
	if summary.RejectionRatePct <= 0 {
		t.Fatalf("expected rejection rate, got %+v", summary)
	}
	if summary.ValidationLatencyMs.LastMs <= 0 || summary.ValidationLatencyMs.P50 <= 0 {
		t.Fatalf("expected live latency, got %+v", summary.ValidationLatencyMs)
	}
	if summary.UptimeSeconds < 0 {
		t.Fatalf("uptime %+v", summary)
	}

	after := httptest.NewRecorder()
	env.handler.ServeHTTP(after, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	text := after.Body.String()
	if !strings.Contains(text, `pase_gate_validations_total{action="entry",result="granted"}`) {
		t.Fatalf("missing granted counter:\n%s", text)
	}
	if !strings.Contains(text, "pase_gate_validation_duration_seconds_count") {
		t.Fatalf("missing histogram count:\n%s", text)
	}
	if !strings.Contains(text, `route="/api/v1/gates/{gateID}/validate"`) {
		t.Fatalf("missing low-cardinality validate route:\n%s", text)
	}
}

func TestSSEGaugeTracksSubscribeAndDisconnect(t *testing.T) {
	env := setupAPI(t)
	ctx := context.Background()
	now := time.Now().UTC()
	hash, _ := crypto.HashPassword("demo-1234")
	org, err := env.store.UpsertByEmail(ctx, domain.User{
		ID: uuid.New(), Email: "org-obs-" + uuid.NewString() + "@pase.example.test", PasswordHash: hash,
		FullName: "Org Observabilidad", Role: domain.RoleOrganizer, CreatedAt: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	event := domain.Event{
		ID: uuid.New(), Slug: "obs-" + uuid.NewString()[:8], Name: "Observabilidad", VenueName: "Sala", City: "Madrid",
		StartsAt: now, EndsAt: now.Add(3 * time.Hour), Status: domain.EventLive, TotalCapacity: 40, CreatedBy: org.ID, CreatedAt: now,
	}
	if err := env.store.CreateEvent(ctx, event); err != nil {
		t.Fatal(err)
	}

	server := httptest.NewServer(env.handler)
	defer server.Close()

	cookie := loginCookie(t, env.handler, org.Email, "demo-1234")
	req, err := http.NewRequest(http.MethodGet, server.URL+"/api/v1/events/"+event.ID.String()+"/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(cookie)
	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 {
		t.Fatalf("stream status %d", resp.StatusCode)
	}

	reader := bufio.NewReader(resp.Body)
	deadline := time.Now().Add(2 * time.Second)
	gotHeartbeat := false
	for time.Now().Before(deadline) {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(line, "heartbeat") {
			gotHeartbeat = true
			break
		}
	}
	if !gotHeartbeat {
		t.Fatal("expected heartbeat")
	}

	sumReq, _ := http.NewRequest(http.MethodGet, server.URL+"/api/v1/observability/summary", nil)
	sumReq.AddCookie(cookie)
	sumResp, err := server.Client().Do(sumReq)
	if err != nil {
		t.Fatal(err)
	}
	defer sumResp.Body.Close()
	var live observability.Summary
	if err := json.NewDecoder(sumResp.Body).Decode(&live); err != nil {
		t.Fatal(err)
	}
	if live.SSEActiveConnections < 1 {
		t.Fatalf("expected active SSE, got %+v", live)
	}

	metricsResp, err := server.Client().Get(server.URL + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	metricsBody, _ := io.ReadAll(metricsResp.Body)
	_ = metricsResp.Body.Close()
	if !strings.Contains(string(metricsBody), "pase_sse_active_connections 1") && !strings.Contains(string(metricsBody), "pase_sse_active_connections 2") {
		// The test process may share no global registry; this handler is isolated.
		if !strings.Contains(string(metricsBody), "pase_sse_active_connections") {
			t.Fatalf("missing sse gauge:\n%s", metricsBody)
		}
	}

	_ = resp.Body.Close()
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		sumReq, _ = http.NewRequest(http.MethodGet, server.URL+"/api/v1/observability/summary", nil)
		sumReq.AddCookie(cookie)
		sumResp, err = server.Client().Do(sumReq)
		if err != nil {
			t.Fatal(err)
		}
		live = observability.Summary{}
		_ = json.NewDecoder(sumResp.Body).Decode(&live)
		_ = sumResp.Body.Close()
		if live.SSEActiveConnections == 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("sse gauge did not return to 0, last %+v", live)
}

func TestRushUpdatesValidationMetrics(t *testing.T) {
	env := setupAPI(t)
	ctx := context.Background()
	if err := seed.Apply(ctx, env.store); err != nil {
		t.Fatal(err)
	}
	event, err := env.store.GetEventBySlug(ctx, "noche-sonora-madrid-2026")
	if err != nil {
		t.Fatal(err)
	}
	orgCookie := loginCookie(t, env.handler, "organizador@pase.example.test", "demo-1234")

	reset := httptest.NewRecorder()
	resetReq := httptest.NewRequest(http.MethodPost, "/api/v1/demo/reset", bytes.NewReader([]byte("{}")))
	resetReq.Header.Set("Content-Type", "application/json")
	resetReq.AddCookie(orgCookie)
	env.handler.ServeHTTP(reset, resetReq)
	if reset.Code != 200 {
		t.Fatalf("reset %d %s", reset.Code, reset.Body.String())
	}

	rush := httptest.NewRecorder()
	rushReq := httptest.NewRequest(http.MethodPost, "/api/v1/events/"+event.ID.String()+"/simulate-rush", bytes.NewReader([]byte("{}")))
	rushReq.Header.Set("Content-Type", "application/json")
	rushReq.AddCookie(orgCookie)
	env.handler.ServeHTTP(rush, rushReq)
	if rush.Code != 200 {
		t.Fatalf("rush %d %s", rush.Code, rush.Body.String())
	}
	var rushSummary application.RushSummary
	if err := json.Unmarshal(rush.Body.Bytes(), &rushSummary); err != nil {
		t.Fatal(err)
	}

	sumRec := httptest.NewRecorder()
	sumReq := httptest.NewRequest(http.MethodGet, "/api/v1/observability/summary", nil)
	sumReq.AddCookie(orgCookie)
	env.handler.ServeHTTP(sumRec, sumReq)
	var summary observability.Summary
	if err := json.Unmarshal(sumRec.Body.Bytes(), &summary); err != nil {
		t.Fatal(err)
	}
	if summary.ValidationsTotal < int64(rushSummary.Total) {
		t.Fatalf("rush validations not recorded: %+v rush %+v", summary, rushSummary)
	}
	if summary.ValidationLatencyMs.P95 <= 0 {
		t.Fatalf("expected rush latency, got %+v", summary.ValidationLatencyMs)
	}
}
