package crypto

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

const MagicLinkTTL = 24 * time.Hour

type MagicClaims struct {
	TicketID  uuid.UUID
	ExpiresAt time.Time
}

func SignMagicLink(secret string, ticketID uuid.UUID, expiresAt time.Time) (string, error) {
	if strings.TrimSpace(secret) == "" {
		return "", fmt.Errorf("missing magic link secret")
	}
	exp := expiresAt.UTC().Unix()
	payload := ticketID.String() + "." + strconv.FormatInt(exp, 10)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(payload))
	sig := hex.EncodeToString(mac.Sum(nil))
	raw := payload + "." + sig
	return base64.RawURLEncoding.EncodeToString([]byte(raw)), nil
}

func VerifyMagicLink(secret, token string, now time.Time) (MagicClaims, error) {
	if strings.TrimSpace(secret) == "" || strings.TrimSpace(token) == "" {
		return MagicClaims{}, fmt.Errorf("invalid magic token")
	}
	decoded, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return MagicClaims{}, fmt.Errorf("invalid magic token")
	}
	parts := strings.Split(string(decoded), ".")
	if len(parts) != 3 {
		return MagicClaims{}, fmt.Errorf("invalid magic token")
	}
	ticketID, err := uuid.Parse(parts[0])
	if err != nil {
		return MagicClaims{}, fmt.Errorf("invalid magic token")
	}
	expUnix, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return MagicClaims{}, fmt.Errorf("invalid magic token")
	}
	got, err := hex.DecodeString(parts[2])
	if err != nil {
		return MagicClaims{}, fmt.Errorf("invalid magic token")
	}
	payload := parts[0] + "." + parts[1]
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(payload))
	expected := mac.Sum(nil)
	if len(got) != len(expected) || subtle.ConstantTimeCompare(got, expected) != 1 {
		return MagicClaims{}, fmt.Errorf("invalid magic token")
	}
	expiresAt := time.Unix(expUnix, 0).UTC()
	if !now.UTC().Before(expiresAt) {
		return MagicClaims{}, fmt.Errorf("expired magic token")
	}
	return MagicClaims{TicketID: ticketID, ExpiresAt: expiresAt}, nil
}
