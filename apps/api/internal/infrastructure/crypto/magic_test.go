package crypto

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestMagicLinkRoundTripAndTamper(t *testing.T) {
	secret := "pase-test-magic-secret"
	ticketID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	now := time.Date(2026, 6, 20, 18, 0, 0, 0, time.UTC)
	token, err := SignMagicLink(secret, ticketID, now.Add(MagicLinkTTL))
	if err != nil {
		t.Fatal(err)
	}
	claims, err := VerifyMagicLink(secret, token, now)
	if err != nil {
		t.Fatal(err)
	}
	if claims.TicketID != ticketID {
		t.Fatalf("ticket %s", claims.TicketID)
	}

	tampered := token[:len(token)-2] + "aa"
	if tampered == token {
		tampered = token[:len(token)-2] + "bb"
	}
	if _, err := VerifyMagicLink(secret, tampered, now); err == nil {
		t.Fatal("expected tamper rejection")
	}
	if _, err := VerifyMagicLink("other-secret", token, now); err == nil {
		t.Fatal("expected wrong secret rejection")
	}
	if _, err := VerifyMagicLink(secret, token, now.Add(MagicLinkTTL+time.Second)); err == nil || !strings.Contains(err.Error(), "expired") {
		t.Fatalf("expected expiry rejection, got %v", err)
	}
}
