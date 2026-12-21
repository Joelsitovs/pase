package crypto

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestRotatingQRWindowAndSkew(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	ticketID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	base := time.Unix(1_700_000_000, 0).UTC()
	engine := NewEngine(1).WithClock(func() time.Time { return base })

	payload, step, validUntil := engine.Payload(ticketID, secret, base)
	if engine.StepSeconds() != 15 {
		t.Fatalf("expected 15s step, got %d", engine.StepSeconds())
	}
	if validUntil.Sub(base) > 15*time.Second || !validUntil.After(base) {
		t.Fatalf("validUntil should land on the next 15s boundary, got %s from %s", validUntil, base)
	}

	parsed, err := ParsePayload(payload)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if parsed.TicketID != ticketID || parsed.Step != step {
		t.Fatalf("parsed payload mismatch: %+v", parsed)
	}
	if got := engine.Verify(secret, parsed, base); got != VerifyOK {
		t.Fatalf("current step should verify, got %v", got)
	}

	prev := ParsedPayload{TicketID: ticketID, Step: step - 1, Code: engine.Code(secret, step-1)}
	if got := engine.Verify(secret, prev, base); got != VerifyOK {
		t.Fatalf("skew -1 should verify, got %v", got)
	}

	expired := ParsedPayload{TicketID: ticketID, Step: step - 2, Code: engine.Code(secret, step-2)}
	if got := engine.Verify(secret, expired, base); got != VerifyExpired {
		t.Fatalf("older captured code should expire, got %v", got)
	}

	tampered := parsed
	tampered.Code = "ffffffffffffffff"
	if got := engine.Verify(secret, tampered, base); got != VerifyInvalid {
		t.Fatalf("tampered code should be invalid, got %v", got)
	}
}

func TestSecretFingerprintIsStableAndShort(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	first := SecretFingerprint(secret)
	second := SecretFingerprint(secret)
	if first != second {
		t.Fatalf("fingerprint changed: %s vs %s", first, second)
	}
	if len(first) != 12 {
		t.Fatalf("expected 12 hex chars, got %q", first)
	}
	other, err := NewTicketSecret()
	if err != nil {
		t.Fatal(err)
	}
	if SecretFingerprint(other) == first {
		t.Fatal("different secrets should not share a fingerprint")
	}
}

func TestParsePayloadRejectsMalformed(t *testing.T) {
	cases := []string{
		"",
		"PASE1.not-a-uuid.1.aabbccdd",
		"OTHER.11111111-1111-1111-1111-111111111111.1.0123456789abcdef",
		"PASE1.11111111-1111-1111-1111-111111111111.1.zz",
	}
	for _, c := range cases {
		if _, err := ParsePayload(c); err == nil {
			t.Fatalf("expected error for %q", c)
		}
	}
}
