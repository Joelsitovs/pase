package httpinfra_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Joelsitovs/pase/apps/api/internal/domain"
	"github.com/Joelsitovs/pase/apps/api/internal/seed"
	"github.com/google/uuid"
)

func TestRepeatedExpiredQRCreatesFraudAlert(t *testing.T) {
	env := setupAPI(t)
	ctx := context.Background()
	if err := seed.Apply(ctx, env.store); err != nil {
		t.Fatal(err)
	}
	ticket := ticketByRef(t, env, "NS-0002")
	gate := gateByCode(t, env, ticket.EventID, "P-A")
	orgCookie := loginCookie(t, env.handler, "organizador@pase.example.test", "demo-1234")
	opCookie := loginCookie(t, env.handler, "puerta@pase.example.test", "demo-1234")

	expired := expiredPayload(t, env, orgCookie, ticket.ID)
	first := validatePayload(t, env, opCookie, gate.ID, expired)
	if first["result"] != string(domain.ResultRejectedExpiredQR) {
		t.Fatalf("first expired %+v", first)
	}
	second := validatePayload(t, env, opCookie, gate.ID, expired)
	if second["result"] != string(domain.ResultRejectedExpiredQR) {
		t.Fatalf("second expired %+v", second)
	}

	alerts := listAlerts(t, env, orgCookie, ticket.EventID)
	found := findAlert(alerts, "repeated_expired_qr", ticket.ID.String())
	if found == nil {
		t.Fatalf("expected repeated_expired_qr alert, got %+v", alerts)
	}
	if found["status"] != "open" {
		t.Fatalf("alert status %+v", found)
	}
}

func TestRepeatedDuplicateAttemptCreatesFraudAlert(t *testing.T) {
	env := setupAPI(t)
	ctx := context.Background()
	if err := seed.Apply(ctx, env.store); err != nil {
		t.Fatal(err)
	}
	ticket := ticketByRef(t, env, "NS-0003")
	gate := gateByCode(t, env, ticket.EventID, "P-A")
	orgCookie := loginCookie(t, env.handler, "organizador@pase.example.test", "demo-1234")
	opCookie := loginCookie(t, env.handler, "puerta@pase.example.test", "demo-1234")

	live := getQR(t, env, orgCookie, ticket.ID)
	granted := validatePayload(t, env, opCookie, gate.ID, live)
	if granted["result"] != string(domain.ResultGranted) {
		t.Fatalf("expected grant %+v", granted)
	}
	first := validatePayload(t, env, opCookie, gate.ID, live)
	second := validatePayload(t, env, opCookie, gate.ID, live)
	if first["result"] != string(domain.ResultRejectedAlreadyUsed) || second["result"] != string(domain.ResultRejectedAlreadyUsed) {
		t.Fatalf("duplicate attempts %+v %+v", first, second)
	}

	alerts := listAlerts(t, env, orgCookie, ticket.EventID)
	found := findAlert(alerts, "repeated_duplicate_attempt", ticket.ID.String())
	if found == nil {
		t.Fatalf("expected repeated_duplicate_attempt alert, got %+v", alerts)
	}
}

func TestGateRejectionBurstCreatesAlert(t *testing.T) {
	env := setupAPI(t)
	ctx := context.Background()
	if err := seed.Apply(ctx, env.store); err != nil {
		t.Fatal(err)
	}
	orgCookie := loginCookie(t, env.handler, "organizador@pase.example.test", "demo-1234")
	opCookie := loginCookie(t, env.handler, "puerta@pase.example.test", "demo-1234")
	refs := []string{"NS-0011", "NS-0012", "NS-0016"}
	var eventID uuid.UUID
	var gateID uuid.UUID
	for _, ref := range refs {
		ticket := ticketByRef(t, env, ref)
		eventID = ticket.EventID
		gate := gateByCode(t, env, ticket.EventID, "P-B")
		gateID = gate.ID
		expired := expiredPayload(t, env, orgCookie, ticket.ID)
		result := validatePayload(t, env, opCookie, gate.ID, expired)
		if result["result"] != string(domain.ResultRejectedExpiredQR) {
			t.Fatalf("burst scan %s %+v", ref, result)
		}
	}
	alerts := listAlerts(t, env, orgCookie, eventID)
	found := false
	for _, alert := range alerts {
		if alert["alertType"] == "gate_rejection_burst" && alert["gateId"] == gateID.String() {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected gate_rejection_burst, got %+v", alerts)
	}
}

func TestPauseGateBlocksValidationUntilResume(t *testing.T) {
	env := setupAPI(t)
	ctx := context.Background()
	if err := seed.Apply(ctx, env.store); err != nil {
		t.Fatal(err)
	}
	ticket := ticketByRef(t, env, "NS-0018")
	gate := gateByCode(t, env, ticket.EventID, "P-A")
	orgCookie := loginCookie(t, env.handler, "organizador@pase.example.test", "demo-1234")
	opCookie := loginCookie(t, env.handler, "puerta@pase.example.test", "demo-1234")

	deniedPause := httptest.NewRecorder()
	pauseReq := httptest.NewRequest(http.MethodPost, "/api/v1/gates/"+gate.ID.String()+"/pause", bytes.NewReader([]byte(`{}`)))
	pauseReq.Header.Set("Content-Type", "application/json")
	pauseReq.AddCookie(opCookie)
	env.handler.ServeHTTP(deniedPause, pauseReq)
	if deniedPause.Code != 403 {
		t.Fatalf("operator pause should be forbidden, got %d", deniedPause.Code)
	}

	paused := postJSON(t, env, orgCookie, "/api/v1/gates/"+gate.ID.String()+"/pause", map[string]string{"reason": "Revisión de seguridad"})
	if paused["isPaused"] != true || paused["status"] != "paused" {
		t.Fatalf("pause response %+v", paused)
	}

	live := getQR(t, env, orgCookie, ticket.ID)
	blocked := validatePayload(t, env, opCookie, gate.ID, live)
	if blocked["result"] != string(domain.ResultRejectedGatePaused) {
		t.Fatalf("paused gate should reject, got %+v", blocked)
	}
	if blocked["reason"] != domain.GatePausedReason {
		t.Fatalf("paused reason %v", blocked["reason"])
	}

	resumed := postJSON(t, env, orgCookie, "/api/v1/gates/"+gate.ID.String()+"/resume", map[string]any{})
	if resumed["isPaused"] != false || resumed["status"] != "active" {
		t.Fatalf("resume response %+v", resumed)
	}
	granted := validatePayload(t, env, opCookie, gate.ID, live)
	if granted["result"] != string(domain.ResultGranted) {
		t.Fatalf("resumed gate should grant, got %+v", granted)
	}
}

func TestRevokeBroadcastsTicketRevokedAndResolvesAlerts(t *testing.T) {
	env := setupAPI(t)
	ctx := context.Background()
	if err := seed.Apply(ctx, env.store); err != nil {
		t.Fatal(err)
	}
	ticket := ticketByRef(t, env, "NS-0019")
	gate := gateByCode(t, env, ticket.EventID, "P-A")
	orgCookie := loginCookie(t, env.handler, "organizador@pase.example.test", "demo-1234")
	opCookie := loginCookie(t, env.handler, "puerta@pase.example.test", "demo-1234")

	expired := expiredPayload(t, env, orgCookie, ticket.ID)
	_ = validatePayload(t, env, opCookie, gate.ID, expired)
	_ = validatePayload(t, env, opCookie, gate.ID, expired)
	alerts := listAlerts(t, env, orgCookie, ticket.EventID)
	if findAlert(alerts, "repeated_expired_qr", ticket.ID.String()) == nil {
		t.Fatalf("expected open alert before revoke: %+v", alerts)
	}

	server := httptest.NewServer(env.handler)
	defer server.Close()
	req, err := http.NewRequest(http.MethodGet, server.URL+"/api/v1/events/"+ticket.EventID.String()+"/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(orgCookie)
	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("stream %d", resp.StatusCode)
	}

	revoke := httptest.NewRecorder()
	revokeReq := httptest.NewRequest(http.MethodPost, "/api/v1/tickets/"+ticket.ID.String()+"/revoke", bytes.NewReader([]byte(`{}`)))
	revokeReq.Header.Set("Content-Type", "application/json")
	revokeReq.AddCookie(orgCookie)
	env.handler.ServeHTTP(revoke, revokeReq)
	if revoke.Code != 200 {
		t.Fatalf("revoke %d %s", revoke.Code, revoke.Body.String())
	}

	reader := bufio.NewReader(resp.Body)
	deadline := time.Now().Add(3 * time.Second)
	gotRevoked := false
	gotResolved := false
	for time.Now().Before(deadline) && (!gotRevoked || !gotResolved) {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(line, "ticket_revoked") {
			gotRevoked = true
		}
		if strings.Contains(line, "alert_resolved") {
			gotResolved = true
		}
	}
	if !gotRevoked {
		t.Fatal("expected ticket_revoked SSE event")
	}
	if !gotResolved {
		t.Fatal("expected alert_resolved SSE event")
	}

	after := listAlerts(t, env, orgCookie, ticket.EventID)
	open := findAlert(after, "repeated_expired_qr", ticket.ID.String())
	if open != nil && open["status"] == "open" {
		t.Fatalf("alert should be resolved after revoke: %+v", open)
	}

	live := getQRAllowError(t, env, orgCookie, ticket.ID)
	if live != "" {
		denied := validatePayload(t, env, opCookie, gate.ID, live)
		if denied["result"] != string(domain.ResultRejectedRevoked) && denied["result"] != string(domain.ResultRejectedInvalidQR) {
			t.Fatalf("revoked ticket scan %+v", denied)
		}
	}
}

func TestDemoResetClearsAlertsAndUnpausesGates(t *testing.T) {
	env := setupAPI(t)
	ctx := context.Background()
	if err := seed.Apply(ctx, env.store); err != nil {
		t.Fatal(err)
	}
	ticket := ticketByRef(t, env, "NS-0021")
	gate := gateByCode(t, env, ticket.EventID, "P-A")
	orgCookie := loginCookie(t, env.handler, "organizador@pase.example.test", "demo-1234")
	opCookie := loginCookie(t, env.handler, "puerta@pase.example.test", "demo-1234")

	expired := expiredPayload(t, env, orgCookie, ticket.ID)
	_ = validatePayload(t, env, opCookie, gate.ID, expired)
	_ = validatePayload(t, env, opCookie, gate.ID, expired)
	_ = postJSON(t, env, orgCookie, "/api/v1/gates/"+gate.ID.String()+"/pause", map[string]string{})

	reset := httptest.NewRecorder()
	resetReq := httptest.NewRequest(http.MethodPost, "/api/v1/demo/reset", bytes.NewReader([]byte("{}")))
	resetReq.Header.Set("Content-Type", "application/json")
	resetReq.AddCookie(orgCookie)
	env.handler.ServeHTTP(reset, resetReq)
	if reset.Code != 200 {
		t.Fatalf("reset %d %s", reset.Code, reset.Body.String())
	}

	alerts := listAlerts(t, env, orgCookie, ticket.EventID)
	if len(alerts) != 0 {
		t.Fatalf("reset should clear alerts, got %+v", alerts)
	}
	freshGate, err := env.store.GetGateByID(ctx, gate.ID)
	if err != nil {
		t.Fatal(err)
	}
	if freshGate.Paused() {
		t.Fatalf("reset should unpause gates: %+v", freshGate)
	}
}

func TestResolveAlertMarksResolved(t *testing.T) {
	env := setupAPI(t)
	ctx := context.Background()
	if err := seed.Apply(ctx, env.store); err != nil {
		t.Fatal(err)
	}
	ticket := ticketByRef(t, env, "NS-0023")
	gate := gateByCode(t, env, ticket.EventID, "P-A")
	orgCookie := loginCookie(t, env.handler, "organizador@pase.example.test", "demo-1234")
	opCookie := loginCookie(t, env.handler, "puerta@pase.example.test", "demo-1234")
	expired := expiredPayload(t, env, orgCookie, ticket.ID)
	_ = validatePayload(t, env, opCookie, gate.ID, expired)
	_ = validatePayload(t, env, opCookie, gate.ID, expired)
	alerts := listAlerts(t, env, orgCookie, ticket.EventID)
	found := findAlert(alerts, "repeated_expired_qr", ticket.ID.String())
	if found == nil {
		t.Fatal("missing alert")
	}
	resolved := postJSON(t, env, orgCookie, "/api/v1/events/"+ticket.EventID.String()+"/alerts/"+found["id"].(string)+"/resolve", map[string]string{
		"actionTaken": "Revisado en Sala de Control",
	})
	if resolved["status"] != "resolved" {
		t.Fatalf("resolve %+v", resolved)
	}
}

func expiredPayload(t *testing.T, env apiEnv, cookie *http.Cookie, ticketID uuid.UUID) string {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/demo/tickets/"+ticketID.String()+"/expired-token", nil)
	req.AddCookie(cookie)
	env.handler.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("expired token %d %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	payload, _ := body["payload"].(string)
	if payload == "" {
		t.Fatal("empty expired payload")
	}
	return payload
}

func listAlerts(t *testing.T, env apiEnv, cookie *http.Cookie, eventID uuid.UUID) []map[string]any {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/events/"+eventID.String()+"/alerts", nil)
	req.AddCookie(cookie)
	env.handler.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("alerts %d %s", rec.Code, rec.Body.String())
	}
	var alerts []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &alerts); err != nil {
		t.Fatal(err)
	}
	return alerts
}

func findAlert(alerts []map[string]any, alertType, ticketID string) map[string]any {
	for _, alert := range alerts {
		if alert["alertType"] == alertType && alert["ticketId"] == ticketID {
			return alert
		}
	}
	return nil
}

func postJSON(t *testing.T, env apiEnv, cookie *http.Cookie, path string, body any) map[string]any {
	t.Helper()
	raw, _ := json.Marshal(body)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	env.handler.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("%s %d %s", path, rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func getQRAllowError(t *testing.T, env apiEnv, cookie *http.Cookie, ticketID uuid.UUID) string {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/tickets/"+ticketID.String()+"/qr-token", nil)
	req.AddCookie(cookie)
	env.handler.ServeHTTP(rec, req)
	if rec.Code != 200 {
		return ""
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	payload, _ := body["payload"].(string)
	return payload
}
