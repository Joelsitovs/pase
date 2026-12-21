package httpinfra_test

import (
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

func TestHealthAndLoginCookie(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		if env := os.Getenv("DATABASE_URL"); strings.Contains(env, "pase_test") {
			url = env
		} else {
			url = "postgres://pase@localhost:5432/pase_test?sslmode=disable"
		}
	}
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
	hash, _ := crypto.HashPassword("demo-1234")
	email := "login-" + uuid.NewString() + "@pase.example.test"
	_, err = store.UpsertByEmail(ctx, domain.User{
		ID: uuid.New(), Email: email, PasswordHash: hash, FullName: "Login Test", Role: domain.RoleOrganizer, CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}

	clock := application.SystemClock()
	qr := crypto.NewEngine(1)
	auth := application.NewAuthService(postgres.Users{Store: store}, postgres.Sessions{Store: store}, clock)
	catalog := application.NewCatalogService(
		postgres.Events{Store: store}, postgres.Zones{Store: store}, postgres.Gates{Store: store},
		postgres.Tickets{Store: store}, postgres.AccessLogs{Store: store}, clock, qr,
	)
	hub := realtime.NewHub()
	liveSvc := application.NewLiveService(store, hub, clock)
	security := application.NewSecurityService(store, hub, clock)
	validator := postgres.NewValidator(store, qr)
	demo := application.NewDemoService(true, store, validator, liveSvc, qr, seed.Resetter{Store: store}, clock).WithSecurity(security)
	webhooks := application.NewWebhookService(store, clock, "pase-test-webhook-secret", true)
	audit := application.NewAuditService(store)
	transfers := application.NewTransferService(store, store, clock)
	passes := application.NewPassService(catalog, clock, "pase-test-magic-secret")
	metrics := observability.New()
	demo.WithObservability(metrics)
	srv := httpinfra.NewServer(httpinfra.Config{DemoMode: true, WebhookSigningSecret: "pase-test-webhook-secret", MagicLinkSecret: "pase-test-magic-secret"}, pool, auth, catalog, validator).WithLive(liveSvc, demo).WithIntegrations(webhooks, audit).WithTransfers(transfers).WithSecurity(security).WithPasses(passes).WithObservability(metrics)
	h := srv.Handler()

	livez := httptest.NewRecorder()
	h.ServeHTTP(livez, httptest.NewRequest(http.MethodGet, "/livez", nil))
	if livez.Code != 200 {
		t.Fatalf("livez %d", livez.Code)
	}
	ready := httptest.NewRecorder()
	h.ServeHTTP(ready, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if ready.Code != 200 {
		t.Fatalf("readyz %d", ready.Code)
	}

	body, _ := json.Marshal(map[string]string{"email": email, "password": "demo-1234"})
	login := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(login, req)
	if login.Code != 200 {
		t.Fatalf("login %d %s", login.Code, login.Body.String())
	}
	cookie := login.Result().Cookies()
	found := false
	for _, c := range cookie {
		if c.Name == "__session" && c.HttpOnly && c.Value != "" {
			found = true
		}
	}
	if !found {
		t.Fatal("expected __session cookie")
	}
}

type apiEnv struct {
	handler http.Handler
	store   *postgres.Store
	qr      *crypto.Engine
}

func setupAPI(t *testing.T) apiEnv {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		if env := os.Getenv("DATABASE_URL"); strings.Contains(env, "pase_test") {
			url = env
		} else {
			url = "postgres://pase@localhost:5432/pase_test?sslmode=disable"
		}
	}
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
	demo := application.NewDemoService(true, store, validator, live, qr, seed.Resetter{Store: store}, clock).WithSecurity(security).WithObservability(metrics)
	webhooks := application.NewWebhookService(store, clock, "pase-test-webhook-secret", true)
	audit := application.NewAuditService(store)
	transfers := application.NewTransferService(store, store, clock)
	passes := application.NewPassService(catalog, clock, "pase-test-magic-secret")
	srv := httpinfra.NewServer(httpinfra.Config{DemoMode: true, WebhookSigningSecret: "pase-test-webhook-secret", MagicLinkSecret: "pase-test-magic-secret"}, pool, auth, catalog, validator).WithLive(live, demo).WithIntegrations(webhooks, audit).WithTransfers(transfers).WithSecurity(security).WithPasses(passes).WithObservability(metrics)
	return apiEnv{handler: srv.Handler(), store: store, qr: qr}
}

func loginCookie(t *testing.T, h http.Handler, email, password string) *http.Cookie {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"email": email, "password": password})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("login %s: %d %s", email, rec.Code, rec.Body.String())
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == "__session" {
			return c
		}
	}
	t.Fatal("missing session cookie")
	return nil
}

func TestTicketsMineAndQRTokenRoles(t *testing.T) {
	env := setupAPI(t)
	ctx := context.Background()
	now := time.Now().UTC()
	hash, _ := crypto.HashPassword("demo-1234")

	org, err := env.store.UpsertByEmail(ctx, domain.User{
		ID: uuid.New(), Email: "org-" + uuid.NewString() + "@pase.example.test", PasswordHash: hash,
		FullName: "Org Mine", Role: domain.RoleOrganizer, CreatedAt: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	attendeeEmail := "asistente-" + uuid.NewString() + "@pase.example.test"
	_, err = env.store.UpsertByEmail(ctx, domain.User{
		ID: uuid.New(), Email: attendeeEmail, PasswordHash: hash,
		FullName: "Sofía Ruiz", Role: domain.RoleAttendee, CreatedAt: now,
	})
	if err != nil {
		t.Fatal(err)
	}

	event := domain.Event{
		ID: uuid.New(), Slug: "mine-" + uuid.NewString()[:8], Name: "Noche de prueba", VenueName: "Sala", City: "Madrid",
		StartsAt: now, EndsAt: now.Add(3 * time.Hour), Status: domain.EventLive, TotalCapacity: 80, CreatedBy: org.ID, CreatedAt: now,
	}
	if err := env.store.CreateEvent(ctx, event); err != nil {
		t.Fatal(err)
	}
	zone := domain.Zone{ID: uuid.New(), EventID: event.ID, Name: "Pista", Code: "P1", Capacity: 40, ColorHex: "#22D3EE", AllowReentry: true, ReentryPolicy: domain.ReentryUnlimited, CreatedAt: now}
	if err := env.store.CreateZone(ctx, zone); err != nil {
		t.Fatal(err)
	}
	secret, _ := crypto.NewTicketSecret()
	seat := "Pista · de pie"
	ticket := domain.Ticket{
		ID: uuid.New(), EventID: event.ID, ZoneID: zone.ID, HolderName: "Sofía Ruiz", HolderEmail: attendeeEmail,
		SeatLabel: &seat, TOTPSecret: secret, Status: domain.TicketValid, CreatedAt: now,
	}
	if err := env.store.CreateTicket(ctx, ticket); err != nil {
		t.Fatal(err)
	}

	attCookie := loginCookie(t, env.handler, attendeeEmail, "demo-1234")
	mine := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/tickets/mine", nil)
	req.AddCookie(attCookie)
	env.handler.ServeHTTP(mine, req)
	if mine.Code != 200 {
		t.Fatalf("tickets/mine %d %s", mine.Code, mine.Body.String())
	}
	var passes []map[string]any
	if err := json.Unmarshal(mine.Body.Bytes(), &passes); err != nil {
		t.Fatal(err)
	}
	if len(passes) != 1 {
		t.Fatalf("expected 1 ticket, got %d", len(passes))
	}
	if passes[0]["status"] != "valid" {
		t.Fatalf("status %v", passes[0]["status"])
	}
	if passes[0]["seatLabel"] != seat {
		t.Fatalf("seat %v", passes[0]["seatLabel"])
	}
	eventObj, _ := passes[0]["event"].(map[string]any)
	zoneObj, _ := passes[0]["zone"].(map[string]any)
	if eventObj["name"] != "Noche de prueba" || zoneObj["name"] != "Pista" {
		t.Fatalf("missing event/zone: %+v", passes[0])
	}

	qrRec := httptest.NewRecorder()
	qrReq := httptest.NewRequest(http.MethodGet, "/api/v1/tickets/"+ticket.ID.String()+"/qr-token", nil)
	qrReq.AddCookie(attCookie)
	env.handler.ServeHTTP(qrRec, qrReq)
	if qrRec.Code != 200 {
		t.Fatalf("attendee qr %d %s", qrRec.Code, qrRec.Body.String())
	}
	var token map[string]any
	if err := json.Unmarshal(qrRec.Body.Bytes(), &token); err != nil {
		t.Fatal(err)
	}
	if token["payload"] == "" || token["step"] == nil || token["valid_until"] == nil || token["server_time"] == nil {
		t.Fatalf("qr token incomplete: %+v", token)
	}
	if token["step_seconds"] != float64(15) {
		t.Fatalf("step_seconds %v", token["step_seconds"])
	}

	orgCookie := loginCookie(t, env.handler, org.Email, "demo-1234")
	orgQR := httptest.NewRecorder()
	orgReq := httptest.NewRequest(http.MethodGet, "/api/v1/tickets/"+ticket.ID.String()+"/qr-token", nil)
	orgReq.AddCookie(orgCookie)
	env.handler.ServeHTTP(orgQR, orgReq)
	if orgQR.Code != 200 {
		t.Fatalf("organizer qr %d %s", orgQR.Code, orgQR.Body.String())
	}
}

func TestValidateExitReentryAndOfflineSyncHTTP(t *testing.T) {
	env := setupAPI(t)
	ctx := context.Background()
	now := time.Now().UTC()
	hash, _ := crypto.HashPassword("demo-1234")
	org, err := env.store.UpsertByEmail(ctx, domain.User{
		ID: uuid.New(), Email: "org-gate-" + uuid.NewString() + "@pase.example.test", PasswordHash: hash,
		FullName: "Org Gate", Role: domain.RoleOrganizer, CreatedAt: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	opEmail := "puerta-" + uuid.NewString() + "@pase.example.test"
	_, err = env.store.UpsertByEmail(ctx, domain.User{
		ID: uuid.New(), Email: opEmail, PasswordHash: hash,
		FullName: "Carlos Vega", Role: domain.RoleGateOperator, CreatedAt: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	event := domain.Event{
		ID: uuid.New(), Slug: "gate-" + uuid.NewString()[:8], Name: "Festival", VenueName: "Recinto", City: "Málaga",
		StartsAt: now, EndsAt: now.Add(4 * time.Hour), Status: domain.EventLive, TotalCapacity: 50, CreatedBy: org.ID, CreatedAt: now,
	}
	if err := env.store.CreateEvent(ctx, event); err != nil {
		t.Fatal(err)
	}
	zone := domain.Zone{ID: uuid.New(), EventID: event.ID, Name: "Arena", Code: "AR", Capacity: 20, ColorHex: "#34D399", AllowReentry: true, ReentryPolicy: domain.ReentryUnlimited, CreatedAt: now}
	if err := env.store.CreateZone(ctx, zone); err != nil {
		t.Fatal(err)
	}
	gate := domain.Gate{ID: uuid.New(), EventID: event.ID, ZoneID: zone.ID, Name: "Muelle", Code: "M1", Status: domain.GateActive, CreatedAt: now}
	if err := env.store.CreateGate(ctx, gate); err != nil {
		t.Fatal(err)
	}
	secret, _ := crypto.NewTicketSecret()
	ticket := domain.Ticket{
		ID: uuid.New(), EventID: event.ID, ZoneID: zone.ID, HolderName: "Nora Campos", HolderEmail: "nora@pase.example.test",
		TOTPSecret: secret, Status: domain.TicketValid, CreatedAt: now,
	}
	if err := env.store.CreateTicket(ctx, ticket); err != nil {
		t.Fatal(err)
	}

	cookie := loginCookie(t, env.handler, opEmail, "demo-1234")
	post := func(path string, payload any) *httptest.ResponseRecorder {
		body, _ := json.Marshal(payload)
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(cookie)
		env.handler.ServeHTTP(rec, req)
		return rec
	}

	qr, _, _ := env.qr.Payload(ticket.ID, ticket.TOTPSecret, time.Now().UTC())
	entry := post("/api/v1/gates/"+gate.ID.String()+"/validate", map[string]string{"payload": qr, "action": "entry"})
	if entry.Code != 200 {
		t.Fatalf("entry %d %s", entry.Code, entry.Body.String())
	}
	var entryBody map[string]any
	_ = json.Unmarshal(entry.Body.Bytes(), &entryBody)
	if entryBody["result"] != "granted" || entryBody["action"] != "entry" {
		t.Fatalf("entry body %+v", entryBody)
	}

	qr, _, _ = env.qr.Payload(ticket.ID, ticket.TOTPSecret, time.Now().UTC())
	exit := post("/api/v1/gates/"+gate.ID.String()+"/validate", map[string]string{"payload": qr, "action": "exit"})
	var exitBody map[string]any
	_ = json.Unmarshal(exit.Body.Bytes(), &exitBody)
	if exit.Code != 200 || exitBody["result"] != "granted" || exitBody["action"] != "exit" {
		t.Fatalf("exit %d %+v", exit.Code, exitBody)
	}

	qr, _, _ = env.qr.Payload(ticket.ID, ticket.TOTPSecret, time.Now().UTC())
	reentry := post("/api/v1/gates/"+gate.ID.String()+"/validate", map[string]string{"payload": qr, "action": "entry"})
	var reBody map[string]any
	_ = json.Unmarshal(reentry.Body.Bytes(), &reBody)
	if reentry.Code != 200 || reBody["result"] != "granted" || reBody["action"] != "entry" {
		t.Fatalf("reentry %d %+v", reentry.Code, reBody)
	}

	qr, _, _ = env.qr.Payload(ticket.ID, ticket.TOTPSecret, time.Now().UTC())
	syncBody := []map[string]any{
		{"client_scan_id": "offline-" + uuid.NewString(), "qr_payload": qr, "action": "exit", "scanned_at": time.Now().UTC().Format(time.RFC3339Nano)},
	}
	syncRec := post("/api/v1/gates/"+gate.ID.String()+"/sync-offline", syncBody)
	if syncRec.Code != 200 {
		t.Fatalf("sync %d %s", syncRec.Code, syncRec.Body.String())
	}
	var syncOut struct {
		Results []map[string]any `json:"results"`
	}
	_ = json.Unmarshal(syncRec.Body.Bytes(), &syncOut)
	if len(syncOut.Results) != 1 || syncOut.Results[0]["status"] != "reconciled" || syncOut.Results[0]["result"] != "granted" {
		t.Fatalf("sync results %+v", syncOut.Results)
	}

	dup := post("/api/v1/gates/"+gate.ID.String()+"/sync-offline", syncBody)
	_ = json.Unmarshal(dup.Body.Bytes(), &syncOut)
	if dup.Code != 200 || len(syncOut.Results) != 1 || syncOut.Results[0]["status"] != "duplicate" {
		t.Fatalf("duplicate sync %d %+v", dup.Code, syncOut.Results)
	}
}
