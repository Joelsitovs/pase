package crypto

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"strings"
)

const SignaturePrefix = "sha256="

func HashPayloadSHA256(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

func SignWebhookBody(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	return SignaturePrefix + hex.EncodeToString(mac.Sum(nil))
}

func VerifyWebhookSignature(secret, header string, body []byte) bool {
	if secret == "" || header == "" {
		return false
	}
	header = strings.TrimSpace(header)
	if !strings.HasPrefix(strings.ToLower(header), SignaturePrefix) {
		return false
	}
	gotHex := strings.TrimSpace(header[len(SignaturePrefix):])
	got, err := hex.DecodeString(gotHex)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	expected := mac.Sum(nil)
	if len(got) != len(expected) {
		return false
	}
	return subtle.ConstantTimeCompare(got, expected) == 1
}
