package observability

import (
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

const rollingWindow = 2048

// LatencyBuckets covers sub-millisecond gate checks through a one-second ceiling.
var LatencyBuckets = []float64{
	0.00025, 0.0005, 0.001, 0.0025, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1,
}

type LatencyMs struct {
	P50    float64 `json:"p50"`
	P95    float64 `json:"p95"`
	P99    float64 `json:"p99"`
	LastMs float64 `json:"lastMs"`
}

type Summary struct {
	ValidationLatencyMs  LatencyMs `json:"validationLatencyMs"`
	ValidationsTotal     int64     `json:"validationsTotal"`
	RejectionsTotal      int64     `json:"rejectionsTotal"`
	RejectionRatePct     float64   `json:"rejectionRatePct"`
	SSEActiveConnections int64     `json:"sseActiveConnections"`
	UptimeSeconds        float64   `json:"uptimeSeconds"`
}

type Registry struct {
	started time.Time
	prom    *prometheus.Registry

	duration    prometheus.Histogram
	validations *prometheus.CounterVec
	sse         prometheus.Gauge
	http        *prometheus.CounterVec
	rateLimited prometheus.Counter

	mu         sync.Mutex
	samples    []float64
	next       int
	filled     int
	lastMs     float64
	total      int64
	rejections int64
	sseActive  int64
}

func New() *Registry {
	prom := prometheus.NewRegistry()
	r := &Registry{
		started: time.Now(),
		prom:    prom,
		samples: make([]float64, rollingWindow),
		duration: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name:    "pase_gate_validation_duration_seconds",
			Help:    "Duración de la validación atómica en puerta, en segundos.",
			Buckets: LatencyBuckets,
		}),
		validations: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "pase_gate_validations_total",
			Help: "Validaciones de puerta por acción y resultado.",
		}, []string{"action", "result"}),
		sse: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "pase_sse_active_connections",
			Help: "Conexiones SSE activas de sala de control, escáner y pase.",
		}),
		http: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "pase_http_requests_total",
			Help: "Peticiones HTTP por método, ruta de baja cardinalidad y estado.",
		}, []string{"method", "route", "status"}),
		rateLimited: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "pase_rate_limited_requests_total",
			Help: "Peticiones rechazadas por el limitador de tasa de puerta, IP o enlace mágico.",
		}),
	}
	prom.MustRegister(r.duration, r.validations, r.sse, r.http, r.rateLimited)
	r.validations.WithLabelValues("entry", "granted").Add(0)
	r.http.WithLabelValues("GET", "/metrics", "200").Add(0)
	r.rateLimited.Add(0)
	return r
}

func (r *Registry) Handler() http.Handler {
	return promhttp.HandlerFor(r.prom, promhttp.HandlerOpts{EnableOpenMetrics: false})
}

func (r *Registry) ObserveValidation(action, result string, duration time.Duration) {
	if r == nil {
		return
	}
	if action == "" {
		action = "entry"
	}
	if result == "" {
		result = "unknown"
	}
	seconds := duration.Seconds()
	ms := duration.Seconds() * 1000
	r.duration.Observe(seconds)
	r.validations.WithLabelValues(action, result).Inc()

	r.mu.Lock()
	defer r.mu.Unlock()
	r.samples[r.next] = ms
	r.next = (r.next + 1) % rollingWindow
	if r.filled < rollingWindow {
		r.filled++
	}
	r.lastMs = ms
	r.total++
	if result != "granted" {
		r.rejections++
	}
}

func (r *Registry) IncSSE() {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.sseActive++
	r.sse.Inc()
	r.mu.Unlock()
}

func (r *Registry) DecSSE() {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.sseActive == 0 {
		r.sse.Set(0)
		return
	}
	r.sseActive--
	r.sse.Dec()
}

func (r *Registry) IncRateLimited() {
	if r == nil {
		return
	}
	r.rateLimited.Inc()
}

func (r *Registry) ObserveHTTP(method, route, status string) {
	if r == nil {
		return
	}
	if route == "" {
		route = "unmatched"
	}
	if status == "" {
		status = "0"
	}
	r.http.WithLabelValues(method, route, status).Inc()
}

func (r *Registry) Summary() Summary {
	if r == nil {
		return Summary{}
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	latency := LatencyMs{LastMs: roundMs(r.lastMs)}
	if r.filled > 0 {
		window := make([]float64, r.filled)
		if r.filled < rollingWindow {
			copy(window, r.samples[:r.filled])
		} else {
			copy(window, r.samples[r.next:])
			copy(window[rollingWindow-r.next:], r.samples[:r.next])
		}
		sort.Float64s(window)
		latency.P50 = roundMs(quantile(window, 0.50))
		latency.P95 = roundMs(quantile(window, 0.95))
		latency.P99 = roundMs(quantile(window, 0.99))
	}

	rate := 0.0
	if r.total > 0 {
		rate = float64(r.rejections) / float64(r.total) * 100
	}
	return Summary{
		ValidationLatencyMs:  latency,
		ValidationsTotal:     r.total,
		RejectionsTotal:      r.rejections,
		RejectionRatePct:     roundPct(rate),
		SSEActiveConnections: r.sseActive,
		UptimeSeconds:        roundMs(time.Since(r.started).Seconds()),
	}
}

func quantile(sorted []float64, q float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	if q <= 0 {
		return sorted[0]
	}
	if q >= 1 {
		return sorted[len(sorted)-1]
	}
	rank := q * float64(len(sorted)-1)
	low := int(rank)
	high := low + 1
	if high >= len(sorted) {
		return sorted[len(sorted)-1]
	}
	weight := rank - float64(low)
	return sorted[low]*(1-weight) + sorted[high]*weight
}

func roundMs(v float64) float64 {
	return float64(int(v*1000+0.5)) / 1000
}

func roundPct(v float64) float64 {
	return float64(int(v*100+0.5)) / 100
}
