package crypto

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	QRPrefix     = "PASE1"
	StepSeconds  = 15
	DefaultSkew  = 1
	codeHexBytes = 8
)

type VerifyStatus int

const (
	VerifyOK VerifyStatus = iota
	VerifyInvalid
	VerifyExpired
)

type Engine struct {
	step time.Duration
	skew int
	now  func() time.Time
}

func NewEngine(skew int) *Engine {
	if skew < 0 {
		skew = DefaultSkew
	}
	return &Engine{
		step: StepSeconds * time.Second,
		skew: skew,
		now:  time.Now,
	}
}

func (e *Engine) WithClock(now func() time.Time) *Engine {
	clone := *e
	clone.now = now
	return &clone
}

func (e *Engine) StepSeconds() int {
	return int(e.step / time.Second)
}

func (e *Engine) CurrentStep(at time.Time) int64 {
	return at.Unix() / int64(e.step/time.Second)
}

func (e *Engine) ValidUntil(at time.Time) time.Time {
	step := e.CurrentStep(at)
	return time.Unix((step+1)*int64(e.step/time.Second), 0).UTC()
}

func (e *Engine) Code(secret []byte, step int64) string {
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], uint64(step))
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write(buf[:])
	sum := mac.Sum(nil)
	return hex.EncodeToString(sum[:codeHexBytes])
}

func (e *Engine) Payload(ticketID uuid.UUID, secret []byte, at time.Time) (payload string, step int64, validUntil time.Time) {
	step = e.CurrentStep(at)
	code := e.Code(secret, step)
	payload = fmt.Sprintf("%s.%s.%d.%s", QRPrefix, ticketID.String(), step, code)
	return payload, step, e.ValidUntil(at)
}

type ParsedPayload struct {
	TicketID uuid.UUID
	Step     int64
	Code     string
}

func ParsePayload(raw string) (ParsedPayload, error) {
	parts := strings.Split(strings.TrimSpace(raw), ".")
	if len(parts) != 4 || parts[0] != QRPrefix {
		return ParsedPayload{}, fmt.Errorf("malformed payload")
	}
	id, err := uuid.Parse(parts[1])
	if err != nil {
		return ParsedPayload{}, fmt.Errorf("malformed ticket id")
	}
	step, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil {
		return ParsedPayload{}, fmt.Errorf("malformed step")
	}
	code := strings.ToLower(parts[3])
	if len(code) != codeHexBytes*2 {
		return ParsedPayload{}, fmt.Errorf("malformed code")
	}
	if _, err := hex.DecodeString(code); err != nil {
		return ParsedPayload{}, fmt.Errorf("malformed code")
	}
	return ParsedPayload{TicketID: id, Step: step, Code: code}, nil
}

func (e *Engine) Verify(secret []byte, parsed ParsedPayload, at time.Time) VerifyStatus {
	current := e.CurrentStep(at)
	expected := e.Code(secret, parsed.Step)
	match := subtle.ConstantTimeCompare([]byte(expected), []byte(parsed.Code)) == 1
	if !match {
		return VerifyInvalid
	}
	delta := current - parsed.Step
	if delta < 0 {
		delta = -delta
	}
	if delta <= int64(e.skew) {
		return VerifyOK
	}
	if parsed.Step < current-int64(e.skew) {
		return VerifyExpired
	}
	return VerifyInvalid
}
