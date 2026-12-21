package observability

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestQuantilesRejectionRateAndPrometheusOutput(t *testing.T) {
	reg := New()
	reg.ObserveValidation("entry", "granted", 1*time.Millisecond)
	reg.ObserveValidation("entry", "granted", 2*time.Millisecond)
	reg.ObserveValidation("entry", "granted", 3*time.Millisecond)
	reg.ObserveValidation("exit", "rejected_already_used", 4*time.Millisecond)
	reg.ObserveValidation("entry", "rejected_expired_qr", 10*time.Millisecond)

	sum := reg.Summary()
	if sum.ValidationsTotal != 5 {
		t.Fatalf("validations %d", sum.ValidationsTotal)
	}
	if sum.RejectionsTotal != 2 {
		t.Fatalf("rejections %d", sum.RejectionsTotal)
	}
	if sum.RejectionRatePct != 40 {
		t.Fatalf("rejection rate %v", sum.RejectionRatePct)
	}
	if sum.ValidationLatencyMs.LastMs != 10 {
		t.Fatalf("lastMs %v", sum.ValidationLatencyMs.LastMs)
	}
	if sum.ValidationLatencyMs.P50 < 2.9 || sum.ValidationLatencyMs.P50 > 3.1 {
		t.Fatalf("p50 %v", sum.ValidationLatencyMs.P50)
	}
	if sum.ValidationLatencyMs.P95 < 8.5 {
		t.Fatalf("p95 %v", sum.ValidationLatencyMs.P95)
	}
	if sum.ValidationLatencyMs.P99 < 9.5 {
		t.Fatalf("p99 %v", sum.ValidationLatencyMs.P99)
	}
	if sum.UptimeSeconds < 0 {
		t.Fatalf("uptime %v", sum.UptimeSeconds)
	}

	rec := httptest.NewRecorder()
	reg.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != 200 {
		t.Fatalf("metrics status %d", rec.Code)
	}
	ct := rec.Header().Get("Content-Type")
	if !strings.Contains(ct, "text/plain") || !strings.Contains(ct, "version=0.0.4") {
		t.Fatalf("content-type %s", ct)
	}
	body, _ := io.ReadAll(rec.Body)
	text := string(body)
	for _, needle := range []string{
		"pase_gate_validation_duration_seconds_bucket",
		"pase_gate_validation_duration_seconds_count 5",
		`pase_gate_validations_total{action="entry",result="granted"} 3`,
		`pase_gate_validations_total{action="exit",result="rejected_already_used"} 1`,
		"pase_sse_active_connections",
		"pase_rate_limited_requests_total",
	} {
		if !strings.Contains(text, needle) {
			t.Fatalf("missing %q in\n%s", needle, text)
		}
	}
}

func TestSSEGaugeIncrementAndDecrement(t *testing.T) {
	reg := New()
	reg.IncSSE()
	reg.IncSSE()
	if got := reg.Summary().SSEActiveConnections; got != 2 {
		t.Fatalf("sse after inc %d", got)
	}
	reg.DecSSE()
	if got := reg.Summary().SSEActiveConnections; got != 1 {
		t.Fatalf("sse after dec %d", got)
	}
	reg.DecSSE()
	reg.DecSSE()
	if got := reg.Summary().SSEActiveConnections; got != 0 {
		t.Fatalf("sse floor %d", got)
	}

	rec := httptest.NewRecorder()
	reg.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if !strings.Contains(rec.Body.String(), "pase_sse_active_connections 0") {
		t.Fatalf("gauge output %s", rec.Body.String())
	}
}

func TestHTTPCounterUsesLowCardinalityLabels(t *testing.T) {
	reg := New()
	reg.ObserveHTTP("GET", "/livez", "200")
	reg.ObserveHTTP("POST", "/api/v1/gates/{gateID}/validate", "200")
	rec := httptest.NewRecorder()
	reg.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	body := rec.Body.String()
	if !strings.Contains(body, `pase_http_requests_total{method="GET",route="/livez",status="200"} 1`) {
		t.Fatalf("missing livez counter: %s", body)
	}
	if !strings.Contains(body, `route="/api/v1/gates/{gateID}/validate"`) {
		t.Fatalf("missing validate route: %s", body)
	}
}
