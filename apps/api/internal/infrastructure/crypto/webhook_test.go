package crypto

import "testing"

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
