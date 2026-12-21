package postgres_test

import (
	"context"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Joelsitovs/pase/apps/api/internal/domain"
	"github.com/Joelsitovs/pase/apps/api/internal/infrastructure/crypto"
	"github.com/Joelsitovs/pase/apps/api/internal/infrastructure/postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func testDatabaseURL() string {
	if url := os.Getenv("TEST_DATABASE_URL"); url != "" {
		return url
	}
	if url := os.Getenv("DATABASE_URL"); strings.Contains(url, "pase_test") {
		return url
	}
	return "postgres://pase@localhost:5432/pase_test?sslmode=disable"
}

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := testDatabaseURL()
	ctx := context.Background()
	pool, err := postgres.Connect(ctx, url)
	if err != nil {
		t.Fatalf("postgres: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := postgres.Migrate(ctx, pool, postgres.FindMigrationsDir()); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return pool
}

type fixture struct {
	store     *postgres.Store
	validator *postgres.Validator
	qr        *crypto.Engine
	operator  domain.User
	event     domain.Event
	zone      domain.Zone
	otherZone domain.Zone
	gate      domain.Gate
	otherGate domain.Gate
}

func setupFixture(t *testing.T, allowReentry bool, capacity int) fixture {
	t.Helper()
	pool := testPool(t)
	store := postgres.NewStore(pool)
	qr := crypto.NewEngine(1)
	ctx := context.Background()
	now := time.Now().UTC()

	hash, err := crypto.HashPassword("demo-1234")
	if err != nil {
		t.Fatal(err)
	}
	organizer, err := store.UpsertByEmail(ctx, domain.User{
		ID: uuid.New(), Email: "org-" + uuid.NewString() + "@pase.example.test", PasswordHash: hash,
		FullName: "Org Test", Role: domain.RoleOrganizer, CreatedAt: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	operator, err := store.UpsertByEmail(ctx, domain.User{
		ID: uuid.New(), Email: "op-" + uuid.NewString() + "@pase.example.test", PasswordHash: hash,
		FullName: "Op Test", Role: domain.RoleGateOperator, CreatedAt: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	event := domain.Event{
		ID: uuid.New(), Slug: "evt-" + uuid.NewString()[:8], Name: "Evento Test", VenueName: "Sala", City: "Madrid",
		StartsAt: now, EndsAt: now.Add(4 * time.Hour), Status: domain.EventLive, TotalCapacity: 100, CreatedBy: organizer.ID, CreatedAt: now,
	}
	if err := store.CreateEvent(ctx, event); err != nil {
		t.Fatal(err)
	}
	policy := domain.ReentryNone
	if allowReentry {
		policy = domain.ReentryUnlimited
	}
	zone := domain.Zone{ID: uuid.New(), EventID: event.ID, Name: "Pista", Code: "P1", Capacity: capacity, ColorHex: "#22D3EE", AllowReentry: allowReentry, ReentryPolicy: policy, CreatedAt: now}
	if err := store.CreateZone(ctx, zone); err != nil {
		t.Fatal(err)
	}
	other := domain.Zone{ID: uuid.New(), EventID: event.ID, Name: "Grada", Code: "G1", Capacity: capacity, ColorHex: "#A78BFA", AllowReentry: false, ReentryPolicy: domain.ReentryNone, CreatedAt: now}
	if err := store.CreateZone(ctx, other); err != nil {
		t.Fatal(err)
	}
	gate := domain.Gate{ID: uuid.New(), EventID: event.ID, ZoneID: zone.ID, Name: "Puerta 1", Code: "GTA", Status: domain.GateActive, CreatedAt: now}
	if err := store.CreateGate(ctx, gate); err != nil {
		t.Fatal(err)
	}
	otherGate := domain.Gate{ID: uuid.New(), EventID: event.ID, ZoneID: other.ID, Name: "Puerta 2", Code: "GTB", Status: domain.GateActive, CreatedAt: now}
	if err := store.CreateGate(ctx, otherGate); err != nil {
		t.Fatal(err)
	}
	return fixture{store: store, validator: postgres.NewValidator(store, qr), qr: qr, operator: operator, event: event, zone: zone, otherZone: other, gate: gate, otherGate: otherGate}
}

func issue(t *testing.T, fx fixture, status domain.TicketStatus) domain.Ticket {
	t.Helper()
	secret, err := crypto.NewTicketSecret()
	if err != nil {
		t.Fatal(err)
	}
	ticket := domain.Ticket{
		ID: uuid.New(), EventID: fx.event.ID, ZoneID: fx.zone.ID, HolderName: "Asistente", HolderEmail: "a@pase.example.test",
		TOTPSecret: secret, Status: status, CreatedAt: time.Now().UTC(),
	}
	if err := fx.store.CreateTicket(context.Background(), ticket); err != nil {
		t.Fatal(err)
	}
	return ticket
}

func TestConcurrentScanExactlyOneGranted(t *testing.T) {
	fx := setupFixture(t, false, 50)
	ticket := issue(t, fx, domain.TicketValid)
	payload, _, _ := fx.qr.Payload(ticket.ID, ticket.TOTPSecret, time.Now().UTC())

	const n = 20
	var granted, already atomic.Int32
	var wg sync.WaitGroup
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			out, err := fx.validator.ValidateAction(context.Background(), fx.gate.ID, fx.operator.ID, payload, domain.ActionEntry, time.Now().UTC())
			if err != nil {
				t.Errorf("validate: %v", err)
				return
			}
			switch out.Result {
			case domain.ResultGranted:
				granted.Add(1)
			case domain.ResultRejectedAlreadyUsed:
				already.Add(1)
			default:
				t.Errorf("unexpected result %s", out.Result)
			}
		}()
	}
	wg.Wait()
	if granted.Load() != 1 || already.Load() != 19 {
		t.Fatalf("expected 1 granted and 19 already_used, got granted=%d already=%d", granted.Load(), already.Load())
	}
}

func TestExpiredQRRejected(t *testing.T) {
	fx := setupFixture(t, false, 50)
	ticket := issue(t, fx, domain.TicketValid)
	past := time.Now().UTC().Add(-2 * time.Minute)
	payload, _, _ := fx.qr.Payload(ticket.ID, ticket.TOTPSecret, past)
	out, err := fx.validator.Validate(context.Background(), fx.gate.ID, fx.operator.ID, payload, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if out.Result != domain.ResultRejectedExpiredQR {
		t.Fatalf("got %s", out.Result)
	}
}

func TestWrongZoneRejected(t *testing.T) {
	fx := setupFixture(t, false, 50)
	ticket := issue(t, fx, domain.TicketValid)
	payload, _, _ := fx.qr.Payload(ticket.ID, ticket.TOTPSecret, time.Now().UTC())
	out, err := fx.validator.Validate(context.Background(), fx.otherGate.ID, fx.operator.ID, payload, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if out.Result != domain.ResultRejectedWrongZone {
		t.Fatalf("got %s", out.Result)
	}
}

func TestRevokedTicketRejected(t *testing.T) {
	fx := setupFixture(t, false, 50)
	ticket := issue(t, fx, domain.TicketRevoked)
	payload, _, _ := fx.qr.Payload(ticket.ID, ticket.TOTPSecret, time.Now().UTC())
	out, err := fx.validator.Validate(context.Background(), fx.gate.ID, fx.operator.ID, payload, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if out.Result != domain.ResultRejectedRevoked {
		t.Fatalf("got %s", out.Result)
	}
}

func TestReentryAllowsExitThenEntry(t *testing.T) {
	fx := setupFixture(t, true, 50)
	ticket := issue(t, fx, domain.TicketValid)
	now := time.Now().UTC()
	payload, _, _ := fx.qr.Payload(ticket.ID, ticket.TOTPSecret, now)

	first, err := fx.validator.Validate(context.Background(), fx.gate.ID, fx.operator.ID, payload, now)
	if err != nil {
		t.Fatal(err)
	}
	if first.Result != domain.ResultGranted || first.Action != domain.ActionEntry {
		t.Fatalf("first scan: %+v", first)
	}

	payload, _, _ = fx.qr.Payload(ticket.ID, ticket.TOTPSecret, time.Now().UTC())
	exit, err := fx.validator.Validate(context.Background(), fx.gate.ID, fx.operator.ID, payload, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if exit.Result != domain.ResultGranted || exit.Action != domain.ActionExit {
		t.Fatalf("exit scan: %+v", exit)
	}

	payload, _, _ = fx.qr.Payload(ticket.ID, ticket.TOTPSecret, time.Now().UTC())
	reentry, err := fx.validator.Validate(context.Background(), fx.gate.ID, fx.operator.ID, payload, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if reentry.Result != domain.ResultGranted || reentry.Action != domain.ActionEntry {
		t.Fatalf("reentry scan: %+v", reentry)
	}
}

func TestExplicitExitThenReentry(t *testing.T) {
	fx := setupFixture(t, true, 50)
	ticket := issue(t, fx, domain.TicketValid)
	now := time.Now().UTC()
	payload, _, _ := fx.qr.Payload(ticket.ID, ticket.TOTPSecret, now)

	entry, err := fx.validator.ValidateAction(context.Background(), fx.gate.ID, fx.operator.ID, payload, domain.ActionEntry, now)
	if err != nil {
		t.Fatal(err)
	}
	if entry.Result != domain.ResultGranted || entry.Action != domain.ActionEntry {
		t.Fatalf("entry: %+v", entry)
	}

	payload, _, _ = fx.qr.Payload(ticket.ID, ticket.TOTPSecret, time.Now().UTC())
	again, err := fx.validator.ValidateAction(context.Background(), fx.gate.ID, fx.operator.ID, payload, domain.ActionEntry, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if again.Result != domain.ResultRejectedAlreadyUsed {
		t.Fatalf("second entry should be rejected, got %+v", again)
	}

	payload, _, _ = fx.qr.Payload(ticket.ID, ticket.TOTPSecret, time.Now().UTC())
	exit, err := fx.validator.ValidateAction(context.Background(), fx.gate.ID, fx.operator.ID, payload, domain.ActionExit, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if exit.Result != domain.ResultGranted || exit.Action != domain.ActionExit {
		t.Fatalf("exit: %+v", exit)
	}

	payload, _, _ = fx.qr.Payload(ticket.ID, ticket.TOTPSecret, time.Now().UTC())
	reentry, err := fx.validator.ValidateAction(context.Background(), fx.gate.ID, fx.operator.ID, payload, domain.ActionEntry, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if reentry.Result != domain.ResultGranted || reentry.Action != domain.ActionEntry {
		t.Fatalf("reentry: %+v", reentry)
	}
}

func TestSyncOfflineReconcilesAndPreventsDuplicates(t *testing.T) {
	fx := setupFixture(t, true, 50)
	ticket := issue(t, fx, domain.TicketValid)
	now := time.Now().UTC()
	payload, _, _ := fx.qr.Payload(ticket.ID, ticket.TOTPSecret, now)

	scan1 := "scan-1-" + uuid.NewString()
	scan2 := "scan-2-" + uuid.NewString()
	first, err := fx.validator.SyncOffline(context.Background(), fx.gate.ID, fx.operator.ID, []domain.OfflineScanInput{
		{ClientScanID: scan1, QRPayload: payload, Action: domain.ActionEntry, ScannedAt: now},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 1 || first[0].Status != domain.OfflineReconciled || first[0].Result != domain.ResultGranted {
		t.Fatalf("first sync: %+v", first)
	}

	dup, err := fx.validator.SyncOffline(context.Background(), fx.gate.ID, fx.operator.ID, []domain.OfflineScanInput{
		{ClientScanID: scan1, QRPayload: payload, Action: domain.ActionEntry, ScannedAt: now},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(dup) != 1 || dup[0].Status != domain.OfflineDuplicate || dup[0].Result != domain.ResultGranted {
		t.Fatalf("duplicate sync: %+v", dup)
	}

	payload, _, _ = fx.qr.Payload(ticket.ID, ticket.TOTPSecret, time.Now().UTC())
	second, err := fx.validator.SyncOffline(context.Background(), fx.gate.ID, fx.operator.ID, []domain.OfflineScanInput{
		{ClientScanID: scan2, QRPayload: payload, Action: domain.ActionEntry, ScannedAt: time.Now().UTC()},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(second) != 1 || second[0].Result != domain.ResultRejectedAlreadyUsed {
		t.Fatalf("second distinct scan should not double-grant: %+v", second)
	}

	var granted int
	if err := fx.store.Pool().QueryRow(context.Background(), `
		SELECT COUNT(*) FROM access_logs WHERE ticket_id=$1 AND result='granted' AND action='entry'
	`, ticket.ID).Scan(&granted); err != nil {
		t.Fatal(err)
	}
	if granted != 1 {
		t.Fatalf("expected exactly one granted entry, got %d", granted)
	}
}

func TestInvalidSignatureRejected(t *testing.T) {
	fx := setupFixture(t, false, 50)
	ticket := issue(t, fx, domain.TicketValid)
	payload, _, _ := fx.qr.Payload(ticket.ID, ticket.TOTPSecret, time.Now().UTC())
	tampered := payload[:len(payload)-1] + "0"
	if tampered == payload {
		tampered = payload[:len(payload)-1] + "1"
	}
	out, err := fx.validator.Validate(context.Background(), fx.gate.ID, fx.operator.ID, tampered, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if out.Result != domain.ResultRejectedInvalidQR {
		t.Fatalf("got %s", out.Result)
	}
}

func setupFixturePolicy(t *testing.T, policy domain.ReentryPolicy, maxReentries, capacity int) fixture {
	t.Helper()
	fx := setupFixture(t, policy.AllowsReentry(), capacity)
	fx.zone.ReentryPolicy = policy
	fx.zone.MaxReentries = maxReentries
	fx.zone.AllowReentry = policy.AllowsReentry()
	if err := fx.store.UpdateZone(context.Background(), fx.zone); err != nil {
		t.Fatal(err)
	}
	return fx
}

func TestExitDecrementsLiveOccupancy(t *testing.T) {
	fx := setupFixturePolicy(t, domain.ReentryUnlimited, 0, 50)
	ticket := issue(t, fx, domain.TicketValid)
	now := time.Now().UTC()
	payload, _, _ := fx.qr.Payload(ticket.ID, ticket.TOTPSecret, now)

	entry, err := fx.validator.ValidateAction(context.Background(), fx.gate.ID, fx.operator.ID, payload, domain.ActionEntry, now)
	if err != nil {
		t.Fatal(err)
	}
	if entry.Result != domain.ResultGranted {
		t.Fatalf("entry %+v", entry)
	}
	inside, err := fx.store.CountInside(context.Background(), fx.zone.ID)
	if err != nil {
		t.Fatal(err)
	}
	if inside != 1 {
		t.Fatalf("expected occupancy 1 after entry, got %d", inside)
	}

	payload, _, _ = fx.qr.Payload(ticket.ID, ticket.TOTPSecret, time.Now().UTC())
	exit, err := fx.validator.ValidateAction(context.Background(), fx.gate.ID, fx.operator.ID, payload, domain.ActionExit, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if exit.Result != domain.ResultGranted || exit.Action != domain.ActionExit {
		t.Fatalf("exit %+v", exit)
	}
	if exit.Ticket == nil || exit.Ticket.Status != domain.TicketCheckedOut {
		t.Fatalf("expected checked_out, got %+v", exit.Ticket)
	}
	inside, err = fx.store.CountInside(context.Background(), fx.zone.ID)
	if err != nil {
		t.Fatal(err)
	}
	if inside != 0 {
		t.Fatalf("expected occupancy 0 after exit, got %d", inside)
	}

	payload, _, _ = fx.qr.Payload(ticket.ID, ticket.TOTPSecret, time.Now().UTC())
	again, err := fx.validator.ValidateAction(context.Background(), fx.gate.ID, fx.operator.ID, payload, domain.ActionExit, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if again.Result != domain.ResultRejectedAlreadyUsed {
		t.Fatalf("exit while outside should be rejected, got %+v", again)
	}
}

func TestReentryPolicyNoneRejectsReturn(t *testing.T) {
	fx := setupFixturePolicy(t, domain.ReentryNone, 0, 50)
	ticket := issue(t, fx, domain.TicketValid)
	now := time.Now().UTC()
	payload, _, _ := fx.qr.Payload(ticket.ID, ticket.TOTPSecret, now)
	if _, err := fx.validator.ValidateAction(context.Background(), fx.gate.ID, fx.operator.ID, payload, domain.ActionEntry, now); err != nil {
		t.Fatal(err)
	}
	payload, _, _ = fx.qr.Payload(ticket.ID, ticket.TOTPSecret, time.Now().UTC())
	exit, err := fx.validator.ValidateAction(context.Background(), fx.gate.ID, fx.operator.ID, payload, domain.ActionExit, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if exit.Result != domain.ResultGranted {
		t.Fatalf("exit %+v", exit)
	}
	payload, _, _ = fx.qr.Payload(ticket.ID, ticket.TOTPSecret, time.Now().UTC())
	reentry, err := fx.validator.ValidateAction(context.Background(), fx.gate.ID, fx.operator.ID, payload, domain.ActionEntry, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if reentry.Result != domain.ResultRejectedReentryNotAllowed || reentry.Reason != domain.ReentryNotAllowedReason {
		t.Fatalf("none policy %+v", reentry)
	}
}

func TestReentryPolicyLimitedAllowsOnce(t *testing.T) {
	fx := setupFixturePolicy(t, domain.ReentryLimited, 1, 50)
	ticket := issue(t, fx, domain.TicketValid)
	now := time.Now().UTC()
	payload, _, _ := fx.qr.Payload(ticket.ID, ticket.TOTPSecret, now)
	if _, err := fx.validator.ValidateAction(context.Background(), fx.gate.ID, fx.operator.ID, payload, domain.ActionEntry, now); err != nil {
		t.Fatal(err)
	}
	payload, _, _ = fx.qr.Payload(ticket.ID, ticket.TOTPSecret, time.Now().UTC())
	if _, err := fx.validator.ValidateAction(context.Background(), fx.gate.ID, fx.operator.ID, payload, domain.ActionExit, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	payload, _, _ = fx.qr.Payload(ticket.ID, ticket.TOTPSecret, time.Now().UTC())
	first, err := fx.validator.ValidateAction(context.Background(), fx.gate.ID, fx.operator.ID, payload, domain.ActionEntry, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if first.Result != domain.ResultGranted || first.Ticket == nil || first.Ticket.ReentriesUsed != 1 {
		t.Fatalf("first reentry %+v", first)
	}
	payload, _, _ = fx.qr.Payload(ticket.ID, ticket.TOTPSecret, time.Now().UTC())
	if _, err := fx.validator.ValidateAction(context.Background(), fx.gate.ID, fx.operator.ID, payload, domain.ActionExit, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	payload, _, _ = fx.qr.Payload(ticket.ID, ticket.TOTPSecret, time.Now().UTC())
	second, err := fx.validator.ValidateAction(context.Background(), fx.gate.ID, fx.operator.ID, payload, domain.ActionEntry, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if second.Result != domain.ResultRejectedReentryLimit || second.Reason != domain.ReentryLimitReason {
		t.Fatalf("limited policy %+v", second)
	}
}

func TestReentryPolicyUnlimitedAllowsRepeatedReturns(t *testing.T) {
	fx := setupFixturePolicy(t, domain.ReentryUnlimited, 0, 50)
	ticket := issue(t, fx, domain.TicketValid)
	for i := 0; i < 3; i++ {
		payload, _, _ := fx.qr.Payload(ticket.ID, ticket.TOTPSecret, time.Now().UTC())
		entry, err := fx.validator.ValidateAction(context.Background(), fx.gate.ID, fx.operator.ID, payload, domain.ActionEntry, time.Now().UTC())
		if err != nil {
			t.Fatal(err)
		}
		if entry.Result != domain.ResultGranted {
			t.Fatalf("entry %d %+v", i, entry)
		}
		payload, _, _ = fx.qr.Payload(ticket.ID, ticket.TOTPSecret, time.Now().UTC())
		dup, err := fx.validator.ValidateAction(context.Background(), fx.gate.ID, fx.operator.ID, payload, domain.ActionEntry, time.Now().UTC())
		if err != nil {
			t.Fatal(err)
		}
		if dup.Result != domain.ResultRejectedAlreadyUsed {
			t.Fatalf("duplicate entry %d %+v", i, dup)
		}
		payload, _, _ = fx.qr.Payload(ticket.ID, ticket.TOTPSecret, time.Now().UTC())
		exit, err := fx.validator.ValidateAction(context.Background(), fx.gate.ID, fx.operator.ID, payload, domain.ActionExit, time.Now().UTC())
		if err != nil {
			t.Fatal(err)
		}
		if exit.Result != domain.ResultGranted {
			t.Fatalf("exit %d %+v", i, exit)
		}
	}
}
