package httpinfra_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Joelsitovs/pase/apps/api/internal/infrastructure/crypto"
	"github.com/Joelsitovs/pase/apps/api/internal/seed"
)

const testWebhookSecret = "pase-test-webhook-secret"

func TestWebhookHMACIdempotencyAndReject(t *testing.T) {
	env := setupAPI(t)
	ctx := context.Background()
	if err := seed.Apply(ctx, env.store); err != nil {
		t.Fatal(err)
	}
	event, err := env.store.GetEventBySlug(ctx, "noche-sonora-madrid-2026")
	if err != nil {
		t.Fatal(err)
	}
	zones, err := env.store.ListZonesByEvent(ctx, event.ID)
	if err != nil || len(zones) == 0 {
		t.Fatalf("zones: %v", err)
	}

	payload := map[string]any{
		"eventId":      event.ID.String(),
		"providerName": "TaquillaNorte Demo",
		"tickets": []map[string]any{
			{
				"externalRef": "TN-TEST-01",
				"holderName":  "Elena Varela",
				"holderEmail": "elena.varela@correo.example.test",
				"zoneCode":    zones[0].Code,
				"seatLabel":   "Pista · de pie",
			},
		},
	}
	raw, _ := json.Marshal(payload)

	post := func(sig, key string, body []byte) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/integrations/webhooks/tickets", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if sig != "" {
			req.Header.Set("X-Pase-Signature", sig)
		}
		if key != "" {
			req.Header.Set("X-Idempotency-Key", key)
		}
		env.handler.ServeHTTP(rec, req)
		return rec
	}

	bad := post("sha256=00", "idem-bad", raw)
	if bad.Code != 401 {
		t.Fatalf("invalid signature %d %s", bad.Code, bad.Body.String())
	}

	sig := crypto.SignWebhookBody(testWebhookSecret, raw)
	first := post(sig, "idem-sync-01", raw)
	if first.Code != 200 {
		t.Fatalf("sync %d %s", first.Code, first.Body.String())
	}
	var firstBody map[string]any
	if err := json.Unmarshal(first.Body.Bytes(), &firstBody); err != nil {
		t.Fatal(err)
	}
	if firstBody["replayed"] != false {
		t.Fatalf("first delivery should not replay: %+v", firstBody)
	}
	delivery, _ := firstBody["delivery"].(map[string]any)
	if delivery["ticketsSynced"] != float64(1) || delivery["status"] != "synced" {
		t.Fatalf("delivery %+v", delivery)
	}

	tickets, err := env.store.ListTicketsByEvent(ctx, event.ID)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, ticket := range tickets {
		if ticket.ExternalRef != nil && *ticket.ExternalRef == "TN-TEST-01" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("expected 1 synced ticket, got %d", count)
	}

	replay := post(sig, "idem-sync-01", raw)
	if replay.Code != 200 {
		t.Fatalf("replay %d %s", replay.Code, replay.Body.String())
	}
	var replayBody map[string]any
	_ = json.Unmarshal(replay.Body.Bytes(), &replayBody)
	if replayBody["replayed"] != true {
		t.Fatalf("expected replay: %+v", replayBody)
	}
	tickets, _ = env.store.ListTicketsByEvent(ctx, event.ID)
	count = 0
	for _, ticket := range tickets {
		if ticket.ExternalRef != nil && *ticket.ExternalRef == "TN-TEST-01" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("replay duplicated tickets: %d", count)
	}

	orgCookie := loginCookie(t, env.handler, "organizador@pase.example.test", "demo-1234")
	list := httptest.NewRecorder()
	listReq := httptest.NewRequest(http.MethodGet, "/api/v1/events/"+event.ID.String()+"/webhooks", nil)
	listReq.AddCookie(orgCookie)
	env.handler.ServeHTTP(list, listReq)
	if list.Code != 200 {
		t.Fatalf("list webhooks %d %s", list.Code, list.Body.String())
	}

	sim := httptest.NewRecorder()
	simReq := httptest.NewRequest(http.MethodPost, "/api/v1/events/"+event.ID.String()+"/webhooks/simulate", bytes.NewReader([]byte(`{"idempotencyKey":"demo-sim-1"}`)))
	simReq.Header.Set("Content-Type", "application/json")
	simReq.AddCookie(orgCookie)
	env.handler.ServeHTTP(sim, simReq)
	if sim.Code != 200 {
		t.Fatalf("simulate %d %s", sim.Code, sim.Body.String())
	}

	attCookie := loginCookie(t, env.handler, "asistente@pase.example.test", "demo-1234")
	denied := httptest.NewRecorder()
	deniedReq := httptest.NewRequest(http.MethodGet, "/api/v1/events/"+event.ID.String()+"/webhooks", nil)
	deniedReq.AddCookie(attCookie)
	env.handler.ServeHTTP(denied, deniedReq)
	if denied.Code != 403 {
		t.Fatalf("attendee webhooks %d", denied.Code)
	}
}

func TestAuditCSVExportBOMAndFilters(t *testing.T) {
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

	list := httptest.NewRecorder()
	listReq := httptest.NewRequest(http.MethodGet, "/api/v1/events/"+event.ID.String()+"/audit", nil)
	listReq.AddCookie(orgCookie)
	env.handler.ServeHTTP(list, listReq)
	if list.Code != 200 {
		t.Fatalf("audit list %d %s", list.Code, list.Body.String())
	}
	var rows []map[string]any
	if err := json.Unmarshal(list.Body.Bytes(), &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) == 0 {
		t.Fatal("expected seeded audit rows")
	}
	if rows[0]["holderName"] == "" || rows[0]["gateName"] == "" {
		t.Fatalf("joined audit row incomplete: %+v", rows[0])
	}

	csvRec := httptest.NewRecorder()
	csvReq := httptest.NewRequest(http.MethodGet, "/api/v1/events/"+event.ID.String()+"/audit/export.csv", nil)
	csvReq.AddCookie(orgCookie)
	env.handler.ServeHTTP(csvRec, csvReq)
	if csvRec.Code != 200 {
		t.Fatalf("csv %d %s", csvRec.Code, csvRec.Body.String())
	}
	body := csvRec.Body.Bytes()
	if len(body) < 3 || body[0] != 0xEF || body[1] != 0xBB || body[2] != 0xBF {
		t.Fatal("expected UTF-8 BOM")
	}
	text := string(body)
	if !strings.Contains(text, "titular,correo,zona,puerta,operario,accion,resultado,motivo,marca_temporal") {
		t.Fatalf("missing csv header: %s", text)
	}
	if !strings.Contains(text, "Carlos Vega") {
		t.Fatalf("expected operator name in csv: %s", text)
	}
	if !strings.Contains(csvRec.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("content-type %s", csvRec.Header().Get("Content-Type"))
	}

	filtered := httptest.NewRecorder()
	filteredReq := httptest.NewRequest(http.MethodGet, "/api/v1/events/"+event.ID.String()+"/audit/export.csv?result=rejected_expired_qr", nil)
	filteredReq.AddCookie(orgCookie)
	env.handler.ServeHTTP(filtered, filteredReq)
	if filtered.Code != 200 {
		t.Fatalf("filtered csv %d", filtered.Code)
	}
	filteredText := string(filtered.Body.Bytes())
	if strings.Contains(filteredText, ",granted,") {
		t.Fatalf("filter leaked granted rows: %s", filteredText)
	}
	if !strings.Contains(filteredText, "rejected_expired_qr") {
		t.Fatalf("expected expired rows: %s", filteredText)
	}

	attCookie := loginCookie(t, env.handler, "asistente@pase.example.test", "demo-1234")
	denied := httptest.NewRecorder()
	deniedReq := httptest.NewRequest(http.MethodGet, "/api/v1/events/"+event.ID.String()+"/audit/export.csv", nil)
	deniedReq.AddCookie(attCookie)
	env.handler.ServeHTTP(denied, deniedReq)
	if denied.Code != 403 {
		t.Fatalf("attendee csv %d", denied.Code)
	}
}

func TestOpenAPIAndDocs(t *testing.T) {
	env := setupAPI(t)
	spec := httptest.NewRecorder()
	env.handler.ServeHTTP(spec, httptest.NewRequest(http.MethodGet, "/openapi.yaml", nil))
	if spec.Code != 200 {
		t.Fatalf("openapi %d %s", spec.Code, spec.Body.String())
	}
	if !strings.Contains(spec.Body.String(), "openapi: 3.1.0") {
		t.Fatalf("unexpected spec: %s", spec.Body.String()[:min(120, spec.Body.Len())])
	}
	docs := httptest.NewRecorder()
	env.handler.ServeHTTP(docs, httptest.NewRequest(http.MethodGet, "/docs", nil))
	if docs.Code != 200 || !strings.Contains(docs.Body.String(), "Scalar.createApiReference") {
		t.Fatalf("docs %d %s", docs.Code, docs.Body.String())
	}
}
