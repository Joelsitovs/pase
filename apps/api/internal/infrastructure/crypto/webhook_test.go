package crypto

import (
	"strings"
	"testing"
)

func TestWebhookSignatureRoundTripAndReject(t *testing.T) {
	secret := "pase-test-webhook-secret"
	body := []byte(`{"providerName":"TaquillaNorte Demo"}`)
	header := SignWebhookBody(secret, body)
	if !VerifyWebhookSignature(secret, header, body) {
		t.Fatal("expected valid signature")
	}
	if VerifyWebhookSignature(secret, header, []byte(`{"tampered":true}`)) {
		t.Fatal("tampered body must fail")
	}
	if VerifyWebhookSignature(secret, "sha256=00", body) {
		t.Fatal("short signature must fail")
	}
	if VerifyWebhookSignature("", header, body) {
		t.Fatal("empty secret must fail")
	}
	if VerifyWebhookSignature(secret, "md5=abcd", body) {
		t.Fatal("wrong prefix must fail")
	}
	if HashPayloadSHA256(body) == HashPayloadSHA256([]byte("other")) {
		t.Fatal("payload hashes should differ")
	}
}

func TestWebhookDualSignatureRotationWindow(t *testing.T) {
	active := "pase-active-secret"
	previous := "pase-previous-secret"
	body := []byte(`{"eventId":"demo"}`)

	header := SignWebhookHeader(active, previous, body)
	if !strings.Contains(header, "sha256=") || !strings.Contains(header, "v1=") {
		t.Fatalf("expected dual header, got %s", header)
	}
	if !VerifyWebhookSecrets([]string{active, previous}, header, body) {
		t.Fatal("active+previous header must verify")
	}
	if !VerifyWebhookSecrets([]string{previous}, SignWebhookBody(previous, body), body) {
		t.Fatal("legacy previous signature must verify during grace")
	}
	if VerifyWebhookSecrets([]string{active}, SignWebhookBody(previous, body), body) {
		t.Fatal("previous-only signature must fail after grace")
	}
	if !VerifyWebhookSecrets([]string{active}, "v1="+strings.TrimPrefix(SignWebhookBody(active, body), SignaturePrefix), body) {
		t.Fatal("v1 active signature must verify")
	}
}

func TestWebhookSecretFingerprintStable(t *testing.T) {
	if WebhookSecretFingerprint("abc") == "" || WebhookSecretFingerprint("abc") != WebhookSecretFingerprint("abc") {
		t.Fatal("fingerprint should be stable")
	}
	if WebhookSecretFingerprint("abc") == WebhookSecretFingerprint("abd") {
		t.Fatal("fingerprint should differ")
	}
}
