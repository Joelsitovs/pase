package crypto

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"strings"
)

const (
	SignaturePrefix   = "sha256="
	SignaturePrefixV1 = "v1="
)

func HashPayloadSHA256(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

func hmacHex(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

func SignWebhookBody(secret string, body []byte) string {
	return SignaturePrefix + hmacHex(secret, body)
}

// SignWebhookHeader emits a legacy sha256= signature plus comma-separated v1=
// signatures so receivers can verify either the active or previous secret.
func SignWebhookHeader(active, previous string, body []byte) string {
	if active == "" {
		return ""
	}
	parts := []string{
		SignaturePrefix + hmacHex(active, body),
		SignaturePrefixV1 + hmacHex(active, body),
	}
	if previous != "" && previous != active {
		parts = append(parts, SignaturePrefixV1+hmacHex(previous, body))
	}
	return strings.Join(parts, ",")
}

func VerifyWebhookSignature(secret, header string, body []byte) bool {
	return VerifyWebhookSecrets([]string{secret}, header, body)
}

func VerifyWebhookSecrets(secrets []string, header string, body []byte) bool {
	candidates := parseSignatureHeader(header)
	if len(candidates) == 0 {
		return false
	}
	for _, secret := range secrets {
		if secret == "" {
			continue
		}
		expected, err := hex.DecodeString(hmacHex(secret, body))
		if err != nil {
			continue
		}
		for _, gotHex := range candidates {
			got, err := hex.DecodeString(gotHex)
			if err != nil || len(got) != len(expected) {
				continue
			}
			if subtle.ConstantTimeCompare(got, expected) == 1 {
				return true
			}
		}
	}
	return false
}

func parseSignatureHeader(header string) []string {
	header = strings.TrimSpace(header)
	if header == "" {
		return nil
	}
	rawParts := strings.Split(header, ",")
	out := make([]string, 0, len(rawParts))
	for _, part := range rawParts {
		part = strings.TrimSpace(part)
		lower := strings.ToLower(part)
		switch {
		case strings.HasPrefix(lower, SignaturePrefix):
			out = append(out, strings.TrimSpace(part[len(SignaturePrefix):]))
		case strings.HasPrefix(lower, SignaturePrefixV1):
			out = append(out, strings.TrimSpace(part[len(SignaturePrefixV1):]))
		}
	}
	return out
}

func WebhookSecretFingerprint(secret string) string {
	if secret == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:8])
}
