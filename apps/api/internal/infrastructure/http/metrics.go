package httpinfra

import (
	"net/http"
	"strconv"
	"time"

	"github.com/Joelsitovs/pase/apps/api/internal/domain"
	"github.com/Joelsitovs/pase/apps/api/internal/observability"
	"github.com/go-chi/chi/v5"
)

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (w *statusRecorder) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusRecorder) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusRecorder) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *statusRecorder) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (s *Server) metricsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &statusRecorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)
		route := chi.RouteContext(r.Context()).RoutePattern()
		status := rec.status
		if status == 0 {
			status = http.StatusOK
		}
		s.metrics.ObserveHTTP(r.Method, route, strconv.Itoa(status))
	})
}

func (s *Server) prometheusMetrics(w http.ResponseWriter, r *http.Request) {
	s.metrics.Handler().ServeHTTP(w, r)
}

func (s *Server) observabilitySummary(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireOps(w, r); !ok {
		return
	}
	writeJSON(w, http.StatusOK, s.metrics.Summary())
}

func (s *Server) observeValidation(action domain.AccessAction, result domain.AccessResult, elapsed time.Duration) {
	if s.metrics == nil {
		return
	}
	if action == "" {
		action = domain.ActionEntry
	}
	s.metrics.ObserveValidation(string(action), string(result), elapsed)
}

func (s *Server) Observability() *observability.Registry {
	return s.metrics
}
