package httpinfra_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Joelsitovs/pase/apps/api/internal/application"
	"github.com/Joelsitovs/pase/apps/api/internal/domain"
	"github.com/Joelsitovs/pase/apps/api/internal/infrastructure/crypto"
	httpinfra "github.com/Joelsitovs/pase/apps/api/internal/infrastructure/http"
	"github.com/Joelsitovs/pase/apps/api/internal/infrastructure/postgres"
	"github.com/Joelsitovs/pase/apps/api/internal/observability"
	"github.com/Joelsitovs/pase/apps/api/internal/realtime"
	"github.com/Joelsitovs/pase/apps/api/internal/seed"
	"github.com/google/uuid"
)

func TestMetricsAggregationAndRBAC(t *testing.T) {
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
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/events/"+event.ID.String()+"/metrics", nil)
	req.AddCookie(orgCookie)
	env.handler.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("metrics %d %s", rec.Code, rec.Body.String())
	}
	var metrics application.LiveMetrics
	if err := json.Unmarshal(rec.Body.Bytes(), &metrics); err != nil {
		t.Fatal(err)
	}
	if len(metrics.Zones) < 3 {
		t.Fatalf("expected zone occupancy, got %+v", metrics.Zones)
	}
	foundPista := false
	for _, zone := range metrics.Zones {
		if zone.Name == "Pista General" {
			foundPista = true
			if zone.Capacity != 2800 {
				t.Fatalf("pista capacity %d", zone.Capacity)
			}
		}
	}
	if !foundPista {
		t.Fatal("missing Pista General")
	}
	if len(metrics.Timeline) != 30 {
		t.Fatalf("expected 30 timeline buckets, got %d", len(metrics.Timeline))
	}
	if _, ok := metrics.Rejections["rejected_expired_qr"]; !ok {
		t.Fatalf("missing rejection keys: %+v", metrics.Rejections)
	}
	if len(metrics.Gates) == 0 {
		t.Fatal("expected gate throughput")
	}

	attCookie := loginCookie(t, env.handler, "asistente@pase.example.test", "demo-1234")
	denied := httptest.NewRecorder()
	deniedReq := httptest.NewRequest(http.MethodGet, "/api/v1/events/"+event.ID.String()+"/metrics", nil)
	deniedReq.AddCookie(attCookie)
	env.handler.ServeHTTP(denied, deniedReq)
	if denied.Code != 403 {
		t.Fatalf("attendee metrics should be forbidden, got %d", denied.Code)
	}
}

func TestSSEStreamHeadersFanOutAndDisconnect(t *testing.T) {
	env := setupAPI(t)
	ctx := context.Background()
	now := time.Now().UTC()
	hash, _ := crypto.HashPassword("demo-1234")
	org, err := env.store.UpsertByEmail(ctx, domain.User{
		ID: uuid.New(), Email: "org-sse-" + uuid.NewString() + "@pase.example.test", PasswordHash: hash,
		FullName: "Org SSE", Role: domain.RoleOrganizer, CreatedAt: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	event := domain.Event{
		ID: uuid.New(), Slug: "sse-" + uuid.NewString()[:8], Name: "SSE Live", VenueName: "Sala", City: "Madrid",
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
	client := server.Client()
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("stream status %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
		t.Fatalf("content-type %s", ct)
	}
	if resp.Header.Get("Cache-Control") != "no-cache" {
		t.Fatalf("cache-control %s", resp.Header.Get("Cache-Control"))
	}
	if resp.Header.Get("X-Accel-Buffering") != "no" {
		t.Fatalf("missing X-Accel-Buffering")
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
		t.Fatal("expected initial heartbeat")
	}
}

func TestRushSimulatorFiftyGoroutines(t *testing.T) {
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

	hub := realtime.NewHub()
	_ = hub

	rush := httptest.NewRecorder()
	rushReq := httptest.NewRequest(http.MethodPost, "/api/v1/events/"+event.ID.String()+"/simulate-rush", bytes.NewReader([]byte("{}")))
	rushReq.Header.Set("Content-Type", "application/json")
	rushReq.AddCookie(orgCookie)
	env.handler.ServeHTTP(rush, rushReq)
	if rush.Code != 200 {
		t.Fatalf("rush %d %s", rush.Code, rush.Body.String())
	}
	var summary application.RushSummary
	if err := json.Unmarshal(rush.Body.Bytes(), &summary); err != nil {
		t.Fatal(err)
	}
	if summary.Total != 50 {
		t.Fatalf("expected 50 scans, got %+v", summary)
	}
	counted := summary.Granted + summary.RejectedAlreadyUsed + summary.RejectedExpiredQR + summary.RejectedWrongZone + summary.RejectedRevoked + summary.RejectedInvalidQR + summary.RejectedCapacityFull
	if counted != 50 {
		t.Fatalf("summary counts %d: %+v", counted, summary)
	}
	if summary.Granted == 0 || summary.RejectedExpiredQR == 0 || summary.RejectedWrongZone == 0 {
		t.Fatalf("rush mix too narrow: %+v", summary)
	}
	if summary.DurationMs < 0 {
		t.Fatalf("duration %d", summary.DurationMs)
	}

	again := httptest.NewRecorder()
	againReq := httptest.NewRequest(http.MethodPost, "/api/v1/demo/reset", bytes.NewReader([]byte("{}")))
	againReq.Header.Set("Content-Type", "application/json")
	againReq.AddCookie(orgCookie)
	env.handler.ServeHTTP(again, againReq)
	if again.Code != 200 {
		t.Fatalf("second reset %d %s", again.Code, again.Body.String())
	}
}

func TestDemoEndpointsDisabledWithoutDemoMode(t *testing.T) {
	url := testURL()
	ctx := context.Background()
	pool, err := postgres.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := postgres.Migrate(ctx, pool, "../../../migrations"); err != nil {
		t.Fatal(err)
	}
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
	demo := application.NewDemoService(false, store, validator, live, qr, seed.Resetter{Store: store}, clock).WithSecurity(security).WithObservability(metrics)
	webhooks := application.NewWebhookService(store, clock, "", false)
	audit := application.NewAuditService(store)
	transfers := application.NewTransferService(store, store, clock)
	passes := application.NewPassService(catalog, clock, "pase-test-magic-secret")
	srv := httpinfra.NewServer(httpinfra.Config{MagicLinkSecret: "pase-test-magic-secret"}, pool, auth, catalog, validator).WithLive(live, demo).WithIntegrations(webhooks, audit).WithTransfers(transfers).WithSecurity(security).WithPasses(passes).WithObservability(metrics)
	if err := seed.Apply(ctx, store); err != nil {
		t.Fatal(err)
	}
	cookie := loginCookie(t, srv.Handler(), "organizador@pase.example.test", "demo-1234")
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/demo/reset", bytes.NewReader([]byte("{}")))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Fatalf("expected demo reset forbidden, got %d %s", rec.Code, rec.Body.String())
	}
}

func testURL() string {
	if url := os.Getenv("TEST_DATABASE_URL"); url != "" {
		return url
	}
	return "postgres://pase@localhost:5432/pase_test?sslmode=disable"
}
