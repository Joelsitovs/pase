package httpinfra_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Joelsitovs/pase/apps/api/internal/domain"
	"github.com/Joelsitovs/pase/apps/api/internal/infrastructure/crypto"
	"github.com/Joelsitovs/pase/apps/api/internal/seed"
	"github.com/google/uuid"
)

func TestTransferRotatesSecretAndInvalidatesPreviousQR(t *testing.T) {
	env := setupAPI(t)
	ctx := context.Background()
	if err := seed.Apply(ctx, env.store); err != nil {
		t.Fatal(err)
	}

	ticket := ticketByRef(t, env, "NS-0001")
	gate := gateByCode(t, env, ticket.EventID, "P-A")
	attCookie := loginCookie(t, env.handler, "asistente@pase.example.test", "demo-1234")
	orgCookie := loginCookie(t, env.handler, "organizador@pase.example.test", "demo-1234")
	opCookie := loginCookie(t, env.handler, "puerta@pase.example.test", "demo-1234")

	live := getQR(t, env, attCookie, ticket.ID)
	previousSecret := append([]byte(nil), ticket.TOTPSecret...)

	created := createTransfer(t, env, attCookie, ticket.ID, "Elena Navarro", "elena.navarro@correo.example.test")
	if created["token"] == "" || created["transferUrl"] == "" {
		t.Fatalf("expected token and url once: %+v", created)
	}
	token := created["token"].(string)

	preview := httptest.NewRecorder()
	env.handler.ServeHTTP(preview, httptest.NewRequest(http.MethodGet, "/api/v1/transfers/"+token, nil))
	if preview.Code != 200 {
		t.Fatalf("preview %d %s", preview.Code, preview.Body.String())
	}
	var previewBody map[string]any
	if err := json.Unmarshal(preview.Body.Bytes(), &previewBody); err != nil {
		t.Fatal(err)
	}
	if previewBody["eventName"] != "Noche Sonora Madrid 2026" || previewBody["toEmail"] != "elena.navarro@correo.example.test" {
		t.Fatalf("preview %+v", previewBody)
	}
	if _, ok := previewBody["totpSecret"]; ok {
		t.Fatal("preview leaked totp secret")
	}

	accept := httptest.NewRecorder()
	env.handler.ServeHTTP(accept, httptest.NewRequest(http.MethodPost, "/api/v1/transfers/"+token+"/accept", bytes.NewReader([]byte(`{}`))))
	if accept.Code != 200 {
		t.Fatalf("accept %d %s", accept.Code, accept.Body.String())
	}
	var accepted map[string]any
	if err := json.Unmarshal(accept.Body.Bytes(), &accepted); err != nil {
		t.Fatal(err)
	}
	if accepted["status"] != "accepted" {
		t.Fatalf("status %+v", accepted)
	}
	prevFP, _ := accepted["previousSecretFingerprint"].(string)
	nextFP, _ := accepted["newSecretFingerprint"].(string)
	if prevFP == "" || nextFP == "" || prevFP == nextFP {
		t.Fatalf("fingerprints %+v", accepted)
	}
	if prevFP != crypto.SecretFingerprint(previousSecret) {
		t.Fatalf("previous fingerprint mismatch %s", prevFP)
	}

	updated, err := env.store.GetTicketByID(ctx, ticket.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.HolderEmail != "elena.navarro@correo.example.test" || updated.HolderName != "Elena Navarro" {
		t.Fatalf("holder not updated: %+v", updated)
	}
	if bytes.Equal(updated.TOTPSecret, previousSecret) {
		t.Fatal("secret was not rotated")
	}
	if crypto.SecretFingerprint(updated.TOTPSecret) != nextFP {
		t.Fatal("new fingerprint does not match rotated secret")
	}

	denied := validatePayload(t, env, opCookie, gate.ID, live)
	if denied["result"] != string(domain.ResultRejectedInvalidQR) {
		t.Fatalf("previous QR should be rejected, got %+v", denied)
	}

	fresh := getQR(t, env, orgCookie, ticket.ID)
	granted := validatePayload(t, env, opCookie, gate.ID, fresh)
	if granted["result"] != string(domain.ResultGranted) {
		t.Fatalf("new holder QR should be granted, got %+v", granted)
	}

	history := httptest.NewRecorder()
	histReq := httptest.NewRequest(http.MethodGet, "/api/v1/tickets/"+ticket.ID.String()+"/transfers", nil)
	histReq.AddCookie(orgCookie)
	env.handler.ServeHTTP(history, histReq)
	if history.Code != 200 {
		t.Fatalf("history %d %s", history.Code, history.Body.String())
	}

	eventList := httptest.NewRecorder()
	eventReq := httptest.NewRequest(http.MethodGet, "/api/v1/events/"+ticket.EventID.String()+"/transfers", nil)
	eventReq.AddCookie(orgCookie)
	env.handler.ServeHTTP(eventList, eventReq)
	if eventList.Code != 200 {
		t.Fatalf("event transfers %d %s", eventList.Code, eventList.Body.String())
	}
}

func TestTransferRejectsCheckedInAndRevokedTickets(t *testing.T) {
	env := setupAPI(t)
	ctx := context.Background()
	if err := seed.Apply(ctx, env.store); err != nil {
		t.Fatal(err)
	}
	orgCookie := loginCookie(t, env.handler, "organizador@pase.example.test", "demo-1234")

	checkedIn := ticketByRef(t, env, "NS-0004")
	revoked := ticketByRef(t, env, "NS-0005")
	for _, ticket := range []domain.Ticket{checkedIn, revoked} {
		rec := postTransfer(t, env, orgCookie, ticket.ID, "Elena Navarro", "elena.navarro@correo.example.test")
		if rec.Code != http.StatusConflict {
			t.Fatalf("ticket %s status %s: expected 409, got %d %s", ticket.ID, ticket.Status, rec.Code, rec.Body.String())
		}
	}
}

func TestConcurrentDoubleAcceptOnlyOneSucceeds(t *testing.T) {
	env := setupAPI(t)
	ctx := context.Background()
	if err := seed.Apply(ctx, env.store); err != nil {
		t.Fatal(err)
	}
	ticket := ticketByRef(t, env, "NS-0002")
	orgCookie := loginCookie(t, env.handler, "organizador@pase.example.test", "demo-1234")
	created := createTransfer(t, env, orgCookie, ticket.ID, "Elena Navarro", "elena.navarro@correo.example.test")
	token := created["token"].(string)

	const workers = 8
	var success, conflict atomic.Int32
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/api/v1/transfers/"+token+"/accept", bytes.NewReader([]byte(`{}`)))
			env.handler.ServeHTTP(rec, req)
			switch rec.Code {
			case http.StatusOK:
				success.Add(1)
			case http.StatusConflict:
				conflict.Add(1)
			default:
				t.Errorf("unexpected status %d %s", rec.Code, rec.Body.String())
			}
		}()
	}
	wg.Wait()
	if success.Load() != 1 {
		t.Fatalf("expected exactly 1 success, got %d success and %d conflict", success.Load(), conflict.Load())
	}
	if conflict.Load() != workers-1 {
		t.Fatalf("expected %d conflicts, got %d", workers-1, conflict.Load())
	}

	updated, err := env.store.GetTicketByID(ctx, ticket.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.HolderEmail != "elena.navarro@correo.example.test" {
		t.Fatalf("holder %+v", updated)
	}
}

func TestDemoResetClearsTransfers(t *testing.T) {
	env := setupAPI(t)
	ctx := context.Background()
	if err := seed.Apply(ctx, env.store); err != nil {
		t.Fatal(err)
	}
	ticket := ticketByRef(t, env, "NS-0003")
	orgCookie := loginCookie(t, env.handler, "organizador@pase.example.test", "demo-1234")
	created := createTransfer(t, env, orgCookie, ticket.ID, "Elena Navarro", "elena.navarro@correo.example.test")
	token := created["token"].(string)
	accept := httptest.NewRecorder()
	env.handler.ServeHTTP(accept, httptest.NewRequest(http.MethodPost, "/api/v1/transfers/"+token+"/accept", bytes.NewReader([]byte(`{}`))))
	if accept.Code != 200 {
		t.Fatalf("accept %d %s", accept.Code, accept.Body.String())
	}

	reset := httptest.NewRecorder()
	resetReq := httptest.NewRequest(http.MethodPost, "/api/v1/demo/reset", bytes.NewReader([]byte(`{}`)))
	resetReq.Header.Set("Content-Type", "application/json")
	resetReq.AddCookie(orgCookie)
	env.handler.ServeHTTP(reset, resetReq)
	if reset.Code != 200 {
		t.Fatalf("reset %d %s", reset.Code, reset.Body.String())
	}

	restored := ticketByRef(t, env, "NS-0003")
	if restored.HolderEmail != "ines.romero@correo.example.test" {
		t.Fatalf("holder not restored: %+v", restored)
	}
	history := httptest.NewRecorder()
	histReq := httptest.NewRequest(http.MethodGet, "/api/v1/tickets/"+restored.ID.String()+"/transfers", nil)
	histReq.AddCookie(orgCookie)
	env.handler.ServeHTTP(history, histReq)
	if history.Code != 200 {
		t.Fatalf("history %d %s", history.Code, history.Body.String())
	}
	var rows []map[string]any
	if err := json.Unmarshal(history.Body.Bytes(), &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 0 {
		t.Fatalf("expected transfers to be cleared, got %+v", rows)
	}
}

func ticketByRef(t *testing.T, env apiEnv, ref string) domain.Ticket {
	t.Helper()
	event, err := env.store.GetEventBySlug(context.Background(), "noche-sonora-madrid-2026")
	if err != nil {
		t.Fatal(err)
	}
	tickets, err := env.store.ListTicketsByEvent(context.Background(), event.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, ticket := range tickets {
		if ticket.ExternalRef != nil && *ticket.ExternalRef == ref {
			return ticket
		}
	}
	t.Fatalf("ticket %s not found", ref)
	return domain.Ticket{}
}

func gateByCode(t *testing.T, env apiEnv, eventID uuid.UUID, code string) domain.Gate {
	t.Helper()
	gates, err := env.store.ListGatesByEvent(context.Background(), eventID)
	if err != nil {
		t.Fatal(err)
	}
	for _, gate := range gates {
		if gate.Code == code {
			return gate
		}
	}
	t.Fatalf("gate %s not found", code)
	return domain.Gate{}
}

func getQR(t *testing.T, env apiEnv, cookie *http.Cookie, ticketID uuid.UUID) string {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/tickets/"+ticketID.String()+"/qr-token", nil)
	req.AddCookie(cookie)
	env.handler.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("qr %d %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	payload, _ := body["payload"].(string)
	if payload == "" {
		t.Fatal("empty payload")
	}
	return payload
}

func createTransfer(t *testing.T, env apiEnv, cookie *http.Cookie, ticketID uuid.UUID, name, email string) map[string]any {
	t.Helper()
	rec := postTransfer(t, env, cookie, ticketID, name, email)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create transfer %d %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

func postTransfer(t *testing.T, env apiEnv, cookie *http.Cookie, ticketID uuid.UUID, name, email string) *httptest.ResponseRecorder {
	t.Helper()
	raw, _ := json.Marshal(map[string]string{"toHolderName": name, "toEmail": email})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/tickets/"+ticketID.String()+"/transfers", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	env.handler.ServeHTTP(rec, req)
	return rec
}

func validatePayload(t *testing.T, env apiEnv, cookie *http.Cookie, gateID uuid.UUID, payload string) map[string]any {
	t.Helper()
	raw, _ := json.Marshal(map[string]string{"payload": payload, "action": "entry"})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/gates/"+gateID.String()+"/validate", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	env.handler.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("validate %d %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}
