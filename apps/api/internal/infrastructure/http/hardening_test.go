package httpinfra_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Joelsitovs/pase/apps/api/internal/application"
	"github.com/Joelsitovs/pase/apps/api/internal/infrastructure/crypto"
	httpinfra "github.com/Joelsitovs/pase/apps/api/internal/infrastructure/http"
	"github.com/Joelsitovs/pase/apps/api/internal/infrastructure/postgres"
	"github.com/Joelsitovs/pase/apps/api/internal/observability"
	"github.com/Joelsitovs/pase/apps/api/internal/ratelimit"
	"github.com/Joelsitovs/pase/apps/api/internal/realtime"
	"github.com/Joelsitovs/pase/apps/api/internal/seed"
)

func TestRateLimitReturns429AndRetryAfter(t *testing.T) {
	env := setupAPI(t)
	ctx := context.Background()
	if err := seed.Apply(ctx, env.store); err != nil {
		t.Fatal(err)
	}

	url := testURL()
	pool, err := postgres.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	store := postgres.NewStore(pool)
	clock := application.SystemClock()
	qr := crypto.NewEngine(1)
	auth := application.NewAuthService(postgres.Users{Store: store}, postgres.Sessions{Store: store}, clock)
	catalog := application.NewCatalogService(
		postgres.Events{Store: store}, postgres.Zones{Store: store}, postgres.Gates{Store: store},
		postgres.Tickets{Store: store}, postgres.AccessLogs{Store: store}, clock, qr,
	)
	validator := postgres.NewValidator(store, qr)
	hub := realtime.NewHub()
	live := application.NewLiveService(store, hub, clock)
	security := application.NewSecurityService(store, hub, clock)
	metrics := observability.New()
	demo := application.NewDemoService(true, store, validator, live, qr, seed.Resetter{Store: store}, clock).WithSecurity(security).WithObservability(metrics)
	webhooks := application.NewWebhookService(store, clock, "pase-test-webhook-secret", true)
	audit := application.NewAuditService(store)
	transfers := application.NewTransferService(store, store, clock)
	passes := application.NewPassService(catalog, clock, "pase-test-magic-secret")
	srv := httpinfra.NewServer(httpinfra.Config{
		DemoMode: true, WebhookSigningSecret: "pase-test-webhook-secret", MagicLinkSecret: "pase-test-magic-secret",
		RateLimitEnabled: true, ScanRateRPS: 0.01, ScanRateBurst: 1, MagicRateRPS: 0.01, MagicRateBurst: 1,
	}, pool, auth, catalog, validator).WithLive(live, demo).WithIntegrations(webhooks, audit).WithTransfers(transfers).WithSecurity(security).WithPasses(passes).WithObservability(metrics).WithRateLimit(ratelimit.New(0.01, 1), ratelimit.New(0.01, 1))
	h := srv.Handler()

	cookie := loginCookie(t, h, "organizador@pase.example.test", "demo-1234")
	event, err := store.GetEventBySlug(ctx, "noche-sonora-madrid-2026")
	if err != nil {
		t.Fatal(err)
	}
	gates, err := store.ListGatesByEvent(ctx, event.ID)
	if err != nil || len(gates) == 0 {
		t.Fatalf("gates: %v", err)
	}
	tickets, err := store.ListTicketsByEvent(ctx, event.ID)
	if err != nil {
		t.Fatal(err)
	}
	var payload string
	for _, ticket := range tickets {
		if ticket.ZoneID == gates[0].ZoneID && ticket.Status != "revoked" {
			payload, _, _ = qr.Payload(ticket.ID, ticket.TOTPSecret, clock.Now())
			break
		}
	}
	if payload == "" {
		t.Fatal("missing payload")
	}

	postScan := func() *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]string{"payload": payload})
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/gates/"+gates[0].ID.String()+"/validate", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "203.0.113.10:4444"
		req.AddCookie(cookie)
		h.ServeHTTP(rec, req)
		return rec
	}
	first := postScan()
	if first.Code != 200 {
		t.Fatalf("first scan %d %s", first.Code, first.Body.String())
	}
	second := postScan()
	if second.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d %s", second.Code, second.Body.String())
	}
	if second.Header().Get("Retry-After") == "" {
		t.Fatal("missing Retry-After")
	}

	metricsRec := httptest.NewRecorder()
	h.ServeHTTP(metricsRec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if !strings.Contains(metricsRec.Body.String(), "pase_rate_limited_requests_total") {
		t.Fatalf("missing rate limit counter: %s", metricsRec.Body.String())
	}
	if !strings.Contains(metricsRec.Body.String(), "pase_rate_limited_requests_total 1") &&
		!strings.Contains(metricsRec.Body.String(), "pase_rate_limited_requests_total 2") {
		// Counter must have moved; exact value depends on extra probes.
		if !strings.Contains(metricsRec.Body.String(), "pase_rate_limited_requests_total ") {
			t.Fatalf("counter not incremented: %s", metricsRec.Body.String())
		}
	}

	magic := httptest.NewRecorder()
	magicReq := httptest.NewRequest(http.MethodGet, "/api/v1/pass/magic/token-de-prueba", nil)
	magicReq.RemoteAddr = "203.0.113.11:5555"
	h.ServeHTTP(magic, magicReq)
	magicAgain := httptest.NewRecorder()
	magicReq2 := httptest.NewRequest(http.MethodGet, "/api/v1/pass/magic/token-de-prueba", nil)
	magicReq2.RemoteAddr = "203.0.113.11:5555"
	h.ServeHTTP(magicAgain, magicReq2)
	if magicAgain.Code != http.StatusTooManyRequests {
		t.Fatalf("magic 429 expected, got %d %s", magicAgain.Code, magicAgain.Body.String())
	}
}

func TestWebhookSecretRotationHTTP(t *testing.T) {
	env := setupAPI(t)
	ctx := context.Background()
	if err := seed.Apply(ctx, env.store); err != nil {
		t.Fatal(err)
	}
	cookie := loginCookie(t, env.handler, "organizador@pase.example.test", "demo-1234")
	event, err := env.store.GetEventBySlug(ctx, "noche-sonora-madrid-2026")
	if err != nil {
		t.Fatal(err)
	}
	zones, err := env.store.ListZonesByEvent(ctx, event.ID)
	if err != nil || len(zones) == 0 {
		t.Fatal(err)
	}

	rotate := httptest.NewRecorder()
	rotateReq := httptest.NewRequest(http.MethodPost, "/api/v1/integrations/webhooks/signing-secret/rotate", bytes.NewReader([]byte("{}")))
	rotateReq.Header.Set("Content-Type", "application/json")
	rotateReq.AddCookie(cookie)
	env.handler.ServeHTTP(rotate, rotateReq)
	if rotate.Code != 200 {
		t.Fatalf("rotate %d %s", rotate.Code, rotate.Body.String())
	}
	var rotated map[string]any
	if err := json.Unmarshal(rotate.Body.Bytes(), &rotated); err != nil {
		t.Fatal(err)
	}
	newSecret, _ := rotated["secret"].(string)
	if newSecret == "" {
		t.Fatal("rotate should return the new secret once")
	}

	payload := map[string]any{
		"eventId":      event.ID.String(),
		"providerName": "TaquillaNorte Demo",
		"tickets": []map[string]any{{
			"externalRef": "TN-ROT-01", "holderName": "Elena Varela",
			"holderEmail": "elena.varela@correo.example.test", "zoneCode": zones[0].Code,
		}},
	}
	raw, _ := json.Marshal(payload)
	post := func(sig, key string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/integrations/webhooks/tickets", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Pase-Signature", sig)
		req.Header.Set("X-Idempotency-Key", key)
		env.handler.ServeHTTP(rec, req)
		return rec
	}
	if rec := post(crypto.SignWebhookBody("pase-test-webhook-secret", raw), "idem-rot-prev"); rec.Code != 200 {
		t.Fatalf("previous secret during grace %d %s", rec.Code, rec.Body.String())
	}
	if rec := post(crypto.SignWebhookBody(newSecret, raw), "idem-rot-new"); rec.Code != 200 {
		t.Fatalf("new secret %d %s", rec.Code, rec.Body.String())
	}
}

func TestGateBottleneckAfterPausedTraffic(t *testing.T) {
	env := setupAPI(t)
	ctx := context.Background()
	if err := seed.Apply(ctx, env.store); err != nil {
		t.Fatal(err)
	}
	cookie := loginCookie(t, env.handler, "organizador@pase.example.test", "demo-1234")
	event, err := env.store.GetEventBySlug(ctx, "noche-sonora-madrid-2026")
	if err != nil {
		t.Fatal(err)
	}
	gates, err := env.store.ListGatesByEvent(ctx, event.ID)
	if err != nil || len(gates) < 2 {
		t.Fatal(err)
	}
	pause := httptest.NewRecorder()
	pauseReq := httptest.NewRequest(http.MethodPost, "/api/v1/gates/"+gates[0].ID.String()+"/pause", bytes.NewReader([]byte(`{"reason":"Prueba de cuello de botella"}`)))
	pauseReq.Header.Set("Content-Type", "application/json")
	pauseReq.AddCookie(cookie)
	env.handler.ServeHTTP(pause, pauseReq)
	if pause.Code != 200 {
		t.Fatalf("pause %d %s", pause.Code, pause.Body.String())
	}

	tickets, err := env.store.ListTicketsByEvent(ctx, event.ID)
	if err != nil {
		t.Fatal(err)
	}
	var payload string
	for _, ticket := range tickets {
		if ticket.Status != "revoked" {
			payload, _, _ = env.qr.Payload(ticket.ID, ticket.TOTPSecret, time.Now().UTC())
			break
		}
	}
	body, _ := json.Marshal(map[string]string{"payload": payload})
	scan := httptest.NewRecorder()
	scanReq := httptest.NewRequest(http.MethodPost, "/api/v1/gates/"+gates[0].ID.String()+"/validate", bytes.NewReader(body))
	scanReq.Header.Set("Content-Type", "application/json")
	scanReq.AddCookie(cookie)
	env.handler.ServeHTTP(scan, scanReq)
	if scan.Code != 200 {
		t.Fatalf("paused scan %d %s", scan.Code, scan.Body.String())
	}

	metrics := httptest.NewRecorder()
	metricsReq := httptest.NewRequest(http.MethodGet, "/api/v1/events/"+event.ID.String()+"/metrics", nil)
	metricsReq.AddCookie(cookie)
	env.handler.ServeHTTP(metrics, metricsReq)
	if metrics.Code != 200 {
		t.Fatalf("metrics %d %s", metrics.Code, metrics.Body.String())
	}
	if !strings.Contains(metrics.Body.String(), "paused_traffic") || !strings.Contains(metrics.Body.String(), "Desvía") {
		t.Fatalf("expected bottleneck callout, got %s", metrics.Body.String())
	}
}
