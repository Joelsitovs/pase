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

	"github.com/Joelsitovs/pase/apps/api/internal/domain"
	"github.com/Joelsitovs/pase/apps/api/internal/infrastructure/crypto"
	"github.com/Joelsitovs/pase/apps/api/internal/seed"
	"github.com/google/uuid"
)

func TestMagicLinkPDFAndRevokedPass(t *testing.T) {
	env := setupAPI(t)
	ctx := context.Background()
	if err := seed.Apply(ctx, env.store); err != nil {
		t.Fatal(err)
	}
	ticket := ticketByRef(t, env, "NS-0001")
	orgCookie := loginCookie(t, env.handler, "organizador@pase.example.test", "demo-1234")
	attCookie := loginCookie(t, env.handler, "asistente@pase.example.test", "demo-1234")

	create := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/tickets/"+ticket.ID.String()+"/magic-link", bytes.NewReader([]byte("{}")))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(attCookie)
	env.handler.ServeHTTP(create, req)
	if create.Code != http.StatusCreated {
		t.Fatalf("magic-link %d %s", create.Code, create.Body.String())
	}
	var created map[string]any
	if err := json.Unmarshal(create.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	token, _ := created["token"].(string)
	url, _ := created["url"].(string)
	if token == "" || !strings.HasPrefix(url, "/pass/magic/") {
		t.Fatalf("magic payload %+v", created)
	}

	passRec := httptest.NewRecorder()
	env.handler.ServeHTTP(passRec, httptest.NewRequest(http.MethodGet, "/api/v1/pass/magic/"+token, nil))
	if passRec.Code != 200 {
		t.Fatalf("public pass %d %s", passRec.Code, passRec.Body.String())
	}
	var passBody map[string]any
	if err := json.Unmarshal(passRec.Body.Bytes(), &passBody); err != nil {
		t.Fatal(err)
	}
	ticketObj, _ := passBody["ticket"].(map[string]any)
	if ticketObj["holderName"] != "Sofía Ruiz" {
		t.Fatalf("pass %+v", passBody)
	}

	qrRec := httptest.NewRecorder()
	env.handler.ServeHTTP(qrRec, httptest.NewRequest(http.MethodGet, "/api/v1/pass/magic/"+token+"/qr-token", nil))
	if qrRec.Code != 200 {
		t.Fatalf("public qr %d %s", qrRec.Code, qrRec.Body.String())
	}

	pdfRec := httptest.NewRecorder()
	env.handler.ServeHTTP(pdfRec, httptest.NewRequest(http.MethodGet, "/api/v1/pass/magic/"+token+"/receipt.pdf", nil))
	if pdfRec.Code != 200 {
		t.Fatalf("magic pdf %d %s", pdfRec.Code, pdfRec.Body.String())
	}
	if ct := pdfRec.Header().Get("Content-Type"); ct != "application/pdf" {
		t.Fatalf("content-type %s", ct)
	}
	if !bytes.HasPrefix(pdfRec.Body.Bytes(), []byte("%PDF-")) {
		t.Fatal("magic receipt is not a PDF")
	}

	authPDF := httptest.NewRecorder()
	authReq := httptest.NewRequest(http.MethodGet, "/api/v1/tickets/"+ticket.ID.String()+"/receipt.pdf", nil)
	authReq.AddCookie(orgCookie)
	env.handler.ServeHTTP(authPDF, authReq)
	if authPDF.Code != 200 || authPDF.Header().Get("Content-Type") != "application/pdf" || !bytes.HasPrefix(authPDF.Body.Bytes(), []byte("%PDF-")) {
		t.Fatalf("auth pdf %d %s", authPDF.Code, authPDF.Header().Get("Content-Type"))
	}

	tampered := token[:len(token)-2] + "zz"
	bad := httptest.NewRecorder()
	env.handler.ServeHTTP(bad, httptest.NewRequest(http.MethodGet, "/api/v1/pass/magic/"+tampered, nil))
	if bad.Code != http.StatusUnauthorized {
		t.Fatalf("tamper status %d %s", bad.Code, bad.Body.String())
	}

	expired, err := crypto.SignMagicLink("pase-test-magic-secret", ticket.ID, time.Now().UTC().Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	expRec := httptest.NewRecorder()
	env.handler.ServeHTTP(expRec, httptest.NewRequest(http.MethodGet, "/api/v1/pass/magic/"+expired, nil))
	if expRec.Code != http.StatusUnauthorized {
		t.Fatalf("expired status %d %s", expRec.Code, expRec.Body.String())
	}

	revoke := httptest.NewRecorder()
	revReq := httptest.NewRequest(http.MethodPost, "/api/v1/tickets/"+ticket.ID.String()+"/revoke", bytes.NewReader([]byte("{}")))
	revReq.Header.Set("Content-Type", "application/json")
	revReq.AddCookie(orgCookie)
	env.handler.ServeHTTP(revoke, revReq)
	if revoke.Code != 200 {
		t.Fatalf("revoke %d %s", revoke.Code, revoke.Body.String())
	}

	revokedPass := httptest.NewRecorder()
	env.handler.ServeHTTP(revokedPass, httptest.NewRequest(http.MethodGet, "/api/v1/pass/magic/"+token, nil))
	if revokedPass.Code != 200 {
		t.Fatalf("revoked pass %d %s", revokedPass.Code, revokedPass.Body.String())
	}
	var revokedBody map[string]any
	_ = json.Unmarshal(revokedPass.Body.Bytes(), &revokedBody)
	if revokedBody["revoked"] != true {
		t.Fatalf("expected revoked flag %+v", revokedBody)
	}
	revokedQR := httptest.NewRecorder()
	env.handler.ServeHTTP(revokedQR, httptest.NewRequest(http.MethodGet, "/api/v1/pass/magic/"+token+"/qr-token", nil))
	if revokedQR.Code != http.StatusForbidden {
		t.Fatalf("revoked qr %d %s", revokedQR.Code, revokedQR.Body.String())
	}
}

func TestExitHTTPDecrementsOccupancy(t *testing.T) {
	env := setupAPI(t)
	ctx := context.Background()
	now := time.Now().UTC()
	hash, _ := crypto.HashPassword("demo-1234")
	org, err := env.store.UpsertByEmail(ctx, domain.User{
		ID: uuid.New(), Email: "org-exit-" + uuid.NewString() + "@pase.example.test", PasswordHash: hash,
		FullName: "Org Exit", Role: domain.RoleOrganizer, CreatedAt: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	opEmail := "puerta-exit-" + uuid.NewString() + "@pase.example.test"
	_, err = env.store.UpsertByEmail(ctx, domain.User{
		ID: uuid.New(), Email: opEmail, PasswordHash: hash,
		FullName: "Carlos Vega", Role: domain.RoleGateOperator, CreatedAt: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	event := domain.Event{
		ID: uuid.New(), Slug: "exit-" + uuid.NewString()[:8], Name: "Salida Test", VenueName: "Sala", City: "Madrid",
		StartsAt: now, EndsAt: now.Add(3 * time.Hour), Status: domain.EventLive, TotalCapacity: 20, CreatedBy: org.ID, CreatedAt: now,
	}
	if err := env.store.CreateEvent(ctx, event); err != nil {
		t.Fatal(err)
	}
	zone := domain.Zone{
		ID: uuid.New(), EventID: event.ID, Name: "Pista", Code: "PX", Capacity: 10, ColorHex: "#09090B",
		ReentryPolicy: domain.ReentryLimited, MaxReentries: 1, CreatedAt: now,
	}
	if err := env.store.CreateZone(ctx, zone); err != nil {
		t.Fatal(err)
	}
	gate := domain.Gate{ID: uuid.New(), EventID: event.ID, ZoneID: zone.ID, Name: "Torno", Code: "T1", Status: domain.GateActive, CreatedAt: now}
	if err := env.store.CreateGate(ctx, gate); err != nil {
		t.Fatal(err)
	}
	secret, _ := crypto.NewTicketSecret()
	ticket := domain.Ticket{
		ID: uuid.New(), EventID: event.ID, ZoneID: zone.ID, HolderName: "Nora Campos", HolderEmail: "nora.campos@correo.example.test",
		TOTPSecret: secret, Status: domain.TicketValid, CreatedAt: now,
	}
	if err := env.store.CreateTicket(ctx, ticket); err != nil {
		t.Fatal(err)
	}

	cookie := loginCookie(t, env.handler, opEmail, "demo-1234")
	post := func(action, payload string) map[string]any {
		body, _ := json.Marshal(map[string]string{"payload": payload, "action": action})
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/gates/"+gate.ID.String()+"/validate", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(cookie)
		env.handler.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatalf("validate %d %s", rec.Code, rec.Body.String())
		}
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out
	}

	qr, _, _ := env.qr.Payload(ticket.ID, ticket.TOTPSecret, time.Now().UTC())
	if post("entry", qr)["result"] != "granted" {
		t.Fatal("entry")
	}
	inside, _ := env.store.CountInside(ctx, zone.ID)
	if inside != 1 {
		t.Fatalf("inside %d", inside)
	}
	qr, _, _ = env.qr.Payload(ticket.ID, ticket.TOTPSecret, time.Now().UTC())
	exit := post("exit", qr)
	if exit["result"] != "granted" || exit["action"] != "exit" {
		t.Fatalf("exit %+v", exit)
	}
	inside, _ = env.store.CountInside(ctx, zone.ID)
	if inside != 0 {
		t.Fatalf("after exit inside %d", inside)
	}
}
