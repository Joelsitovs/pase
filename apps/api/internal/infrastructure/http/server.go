package httpinfra

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/Joelsitovs/pase/apps/api/internal/application"
	"github.com/Joelsitovs/pase/apps/api/internal/domain"
	"github.com/Joelsitovs/pase/apps/api/internal/observability"
	"github.com/Joelsitovs/pase/apps/api/internal/ratelimit"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const SessionCookie = "__session"

type Config struct {
	CookieSecure         bool
	WebOrigin            string
	DemoMode             bool
	WebhookSigningSecret string
	MagicLinkSecret      string
	RateLimitEnabled     bool
	ScanRateRPS          float64
	ScanRateBurst        float64
	MagicRateRPS         float64
	MagicRateBurst       float64
}

type Server struct {
	cfg          Config
	pool         *pgxpool.Pool
	auth         *application.AuthService
	catalog      *application.CatalogService
	validate     application.AccessValidator
	live         *application.LiveService
	demo         *application.DemoService
	webhooks     *application.WebhookService
	audit        *application.AuditService
	transfers    *application.TransferService
	security     *application.SecurityService
	passes       *application.PassService
	metrics      *observability.Registry
	scanLimiter  *ratelimit.Limiter
	magicLimiter *ratelimit.Limiter
}

func NewServer(cfg Config, pool *pgxpool.Pool, auth *application.AuthService, catalog *application.CatalogService, validate application.AccessValidator) *Server {
	s := &Server{cfg: cfg, pool: pool, auth: auth, catalog: catalog, validate: validate, metrics: observability.New()}
	s.configureRateLimiters()
	return s
}

func (s *Server) configureRateLimiters() {
	if !s.cfg.RateLimitEnabled && s.cfg.ScanRateRPS == 0 && s.cfg.MagicRateRPS == 0 {
		// Generous defaults so E2E, simulate-rush HTTP clients and k6 do not trip 429s.
		s.cfg.RateLimitEnabled = true
		s.cfg.ScanRateRPS = 200
		s.cfg.ScanRateBurst = 400
		s.cfg.MagicRateRPS = 80
		s.cfg.MagicRateBurst = 160
	}
	if !s.cfg.RateLimitEnabled {
		s.scanLimiter = nil
		s.magicLimiter = nil
		return
	}
	if s.cfg.ScanRateRPS <= 0 {
		s.cfg.ScanRateRPS = 200
	}
	if s.cfg.ScanRateBurst <= 0 {
		s.cfg.ScanRateBurst = 400
	}
	if s.cfg.MagicRateRPS <= 0 {
		s.cfg.MagicRateRPS = 80
	}
	if s.cfg.MagicRateBurst <= 0 {
		s.cfg.MagicRateBurst = 160
	}
	s.scanLimiter = ratelimit.New(s.cfg.ScanRateRPS, s.cfg.ScanRateBurst)
	s.magicLimiter = ratelimit.New(s.cfg.MagicRateRPS, s.cfg.MagicRateBurst)
}

func (s *Server) WithRateLimit(scan, magic *ratelimit.Limiter) *Server {
	s.scanLimiter = scan
	s.magicLimiter = magic
	s.cfg.RateLimitEnabled = scan != nil || magic != nil
	return s
}

func (s *Server) WithObservability(metrics *observability.Registry) *Server {
	if metrics != nil {
		s.metrics = metrics
	}
	return s
}

func (s *Server) WithLive(live *application.LiveService, demo *application.DemoService) *Server {
	s.live = live
	s.demo = demo
	return s
}

func (s *Server) WithIntegrations(webhooks *application.WebhookService, audit *application.AuditService) *Server {
	s.webhooks = webhooks
	s.audit = audit
	return s
}

func (s *Server) WithTransfers(transfers *application.TransferService) *Server {
	s.transfers = transfers
	return s
}

func (s *Server) WithSecurity(security *application.SecurityService) *Server {
	s.security = security
	return s
}

func (s *Server) WithPasses(passes *application.PassService) *Server {
	s.passes = passes
	return s
}

func (s *Server) Handler() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(s.cors)
	r.Use(s.metricsMiddleware)

	r.Get("/livez", s.livez)
	r.Get("/readyz", s.readyz)
	r.Get("/metrics", s.prometheusMetrics)
	r.Get("/openapi.yaml", s.openAPISpec)
	r.Get("/docs", s.scalarDocs)

	r.Route("/api/v1", func(r chi.Router) {
		r.Post("/auth/login", s.login)
		r.Post("/auth/logout", s.logout)
		r.Get("/auth/me", s.me)
		r.Post("/integrations/webhooks/tickets", s.ingestWebhook)
		r.Get("/transfers/{token}", s.previewTransfer)
		r.Post("/transfers/{token}/accept", s.acceptTransfer)
		r.Get("/pass/magic/{token}", s.limitMagic(s.magicPass))
		r.Get("/pass/magic/{token}/qr-token", s.limitMagic(s.magicQRToken))
		r.Get("/pass/magic/{token}/receipt.pdf", s.limitMagic(s.magicReceiptPDF))

		r.Group(func(r chi.Router) {
			r.Use(s.requireAuth)

			r.Get("/events", s.listEvents)
			r.Post("/events", s.createEvent)
			r.Get("/events/{eventID}", s.getEvent)
			r.Patch("/events/{eventID}", s.updateEvent)
			r.Delete("/events/{eventID}", s.deleteEvent)

			r.Get("/events/{eventID}/zones", s.listZones)
			r.Post("/events/{eventID}/zones", s.createZone)
			r.Patch("/zones/{zoneID}", s.updateZone)
			r.Delete("/zones/{zoneID}", s.deleteZone)

			r.Get("/events/{eventID}/gates", s.listGates)
			r.Post("/events/{eventID}/gates", s.createGate)
			r.Get("/gates", s.listVisibleGates)
			r.Get("/gates/{gateID}", s.getGate)
			r.Patch("/gates/{gateID}", s.updateGate)
			r.Delete("/gates/{gateID}", s.deleteGate)
			r.Post("/gates/{gateID}/validate", s.limitScan(s.validateGate))
			r.Post("/gates/{gateID}/sync-offline", s.limitScan(s.syncOffline))
			r.Post("/scans", s.limitScanBody(s.scanAlias))
			r.Post("/gates/{gateID}/pause", s.pauseGate)
			r.Post("/gates/{gateID}/resume", s.resumeGate)

			r.Get("/tickets/mine", s.listMyTickets)
			r.Get("/events/{eventID}/tickets", s.listTickets)
			r.Post("/events/{eventID}/tickets", s.issueTicket)
			r.Get("/tickets/{ticketID}", s.getTicket)
			r.Post("/tickets/{ticketID}/revoke", s.revokeTicket)
			r.Get("/tickets/{ticketID}/qr-token", s.qrToken)
			r.Post("/tickets/{ticketID}/magic-link", s.createMagicLink)
			r.Get("/tickets/{ticketID}/receipt.pdf", s.ticketReceiptPDF)
			r.Post("/tickets/{ticketID}/transfers", s.createTransfer)
			r.Get("/tickets/{ticketID}/transfers", s.listTicketTransfers)
			r.Post("/tickets/{ticketID}/transfers/{transferID}/cancel", s.cancelTransfer)

			r.Get("/events/{eventID}/alerts", s.listAlerts)
			r.Post("/events/{eventID}/alerts/{alertID}/resolve", s.resolveAlert)
			r.Get("/events/{eventID}/access-logs", s.listAccessLogs)
			r.Get("/events/{eventID}/transfers", s.listEventTransfers)
			r.Get("/events/{eventID}/audit", s.listAudit)
			r.Get("/events/{eventID}/audit/export.csv", s.exportAuditCSV)
			r.Get("/events/{eventID}/webhooks", s.listWebhooks)
			r.Post("/events/{eventID}/webhooks/simulate", s.simulateWebhook)
			r.Get("/integrations/webhooks/signing-secret", s.webhookSecretStatus)
			r.Post("/integrations/webhooks/signing-secret/rotate", s.rotateWebhookSecret)
			r.Get("/events/{eventID}/metrics", s.eventMetrics)
			r.Get("/observability/summary", s.observabilitySummary)
			r.Get("/events/{eventID}/stream", s.eventStream)
			r.Post("/events/{eventID}/simulate-rush", s.simulateRush)
			r.Get("/demo/status", s.demoStatus)
			r.Post("/demo/reset", s.demoReset)
			r.Get("/demo/tickets/{ticketID}/expired-token", s.demoExpiredToken)
			r.Get("/search", s.search)
		})
	})
	return r
}

func (s *Server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && (s.cfg.WebOrigin == "" || origin == s.cfg.WebOrigin || strings.HasPrefix(origin, "http://localhost") || strings.HasPrefix(origin, "http://127.0.0.1")) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Pase-Signature, X-Idempotency-Key")
			w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PATCH,DELETE,OPTIONS")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) livez(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) readyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.pool.Ping(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

type ctxKey int

const userKey ctxKey = 1

func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, err := s.currentUser(r)
		if err != nil {
			writeError(w, domain.ErrUnauthorized)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userKey, user)))
	})
}

func (s *Server) currentUser(r *http.Request) (domain.User, error) {
	c, err := r.Cookie(SessionCookie)
	if err != nil {
		return domain.User{}, domain.ErrUnauthorized
	}
	return s.auth.UserFromToken(r.Context(), c.Value)
}

func userFrom(r *http.Request) domain.User {
	u, _ := r.Context().Value(userKey).(domain.User)
	return u
}

func (s *Server) setSessionCookie(w http.ResponseWriter, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookie,
		Value:    token,
		Path:     "/",
		Expires:  expires,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   s.cfg.CookieSecure,
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookie,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   s.cfg.CookieSecure,
	})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	user, token, expires, err := s.auth.Login(r.Context(), body.Email, body.Password)
	if err != nil {
		writeError(w, err)
		return
	}
	s.setSessionCookie(w, token, expires)
	writeJSON(w, http.StatusOK, toUserDTO(user))
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(SessionCookie); err == nil {
		_ = s.auth.Logout(r.Context(), c.Value)
	}
	s.clearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	user, err := s.currentUser(r)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toUserDTO(user))
}

func (s *Server) listEvents(w http.ResponseWriter, r *http.Request) {
	events, err := s.catalog.ListEvents(r.Context(), userFrom(r))
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]eventDTO, 0, len(events))
	for _, e := range events {
		out = append(out, toEventDTO(e))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) getEvent(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(chi.URLParam(r, "eventID"))
	if err != nil {
		writeError(w, err)
		return
	}
	event, err := s.catalog.GetEvent(r.Context(), userFrom(r), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toEventDTO(event))
}

type eventBody struct {
	Slug          string             `json:"slug"`
	Name          string             `json:"name"`
	VenueName     string             `json:"venueName"`
	City          string             `json:"city"`
	StartsAt      time.Time          `json:"startsAt"`
	EndsAt        time.Time          `json:"endsAt"`
	Status        domain.EventStatus `json:"status"`
	TotalCapacity int                `json:"totalCapacity"`
}

func (b eventBody) toInput() application.EventInput {
	return application.EventInput{
		Slug: b.Slug, Name: b.Name, VenueName: b.VenueName, City: b.City,
		StartsAt: b.StartsAt, EndsAt: b.EndsAt, Status: b.Status, TotalCapacity: b.TotalCapacity,
	}
}

func (s *Server) createEvent(w http.ResponseWriter, r *http.Request) {
	var body eventBody
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	event, err := s.catalog.CreateEvent(r.Context(), userFrom(r), body.toInput())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toEventDTO(event))
}

func (s *Server) updateEvent(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(chi.URLParam(r, "eventID"))
	if err != nil {
		writeError(w, err)
		return
	}
	var body eventBody
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	event, err := s.catalog.UpdateEvent(r.Context(), userFrom(r), id, body.toInput())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toEventDTO(event))
}

func (s *Server) deleteEvent(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(chi.URLParam(r, "eventID"))
	if err != nil {
		writeError(w, err)
		return
	}
	if err := s.catalog.DeleteEvent(r.Context(), userFrom(r), id); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listZones(w http.ResponseWriter, r *http.Request) {
	eventID, err := parseUUIDParam(chi.URLParam(r, "eventID"))
	if err != nil {
		writeError(w, err)
		return
	}
	zones, err := s.catalog.ListZones(r.Context(), userFrom(r), eventID)
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]zoneDTO, 0, len(zones))
	for _, z := range zones {
		out = append(out, toZoneDTO(z))
	}
	writeJSON(w, http.StatusOK, out)
}

type zoneBody struct {
	ID            uuid.UUID            `json:"id"`
	EventID       uuid.UUID            `json:"eventId"`
	Name          string               `json:"name"`
	Code          string               `json:"code"`
	Capacity      int                  `json:"capacity"`
	ColorHex      string               `json:"colorHex"`
	AllowReentry  bool                 `json:"allowReentry"`
	ReentryPolicy domain.ReentryPolicy `json:"reentryPolicy"`
	MaxReentries  int                  `json:"maxReentries"`
	CreatedAt     time.Time            `json:"createdAt"`
}

func (b zoneBody) toInput() application.ZoneInput {
	return application.ZoneInput{
		Name: b.Name, Code: b.Code, Capacity: b.Capacity, ColorHex: b.ColorHex,
		AllowReentry: b.AllowReentry, ReentryPolicy: b.ReentryPolicy, MaxReentries: b.MaxReentries,
	}
}

func (s *Server) createZone(w http.ResponseWriter, r *http.Request) {
	eventID, err := parseUUIDParam(chi.URLParam(r, "eventID"))
	if err != nil {
		writeError(w, err)
		return
	}
	var body zoneBody
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	zone, err := s.catalog.CreateZone(r.Context(), userFrom(r), eventID, body.toInput())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toZoneDTO(zone))
}

func (s *Server) updateZone(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(chi.URLParam(r, "zoneID"))
	if err != nil {
		writeError(w, err)
		return
	}
	var body zoneBody
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	zone, err := s.catalog.UpdateZone(r.Context(), userFrom(r), id, body.toInput())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toZoneDTO(zone))
}

func (s *Server) deleteZone(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(chi.URLParam(r, "zoneID"))
	if err != nil {
		writeError(w, err)
		return
	}
	if err := s.catalog.DeleteZone(r.Context(), userFrom(r), id); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listGates(w http.ResponseWriter, r *http.Request) {
	eventID, err := parseUUIDParam(chi.URLParam(r, "eventID"))
	if err != nil {
		writeError(w, err)
		return
	}
	gates, err := s.catalog.ListGates(r.Context(), userFrom(r), eventID)
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]gateDTO, 0, len(gates))
	for _, g := range gates {
		out = append(out, toGateDTO(g))
	}
	writeJSON(w, http.StatusOK, out)
}

type gateBody struct {
	ZoneID uuid.UUID         `json:"zoneId"`
	Name   string            `json:"name"`
	Code   string            `json:"code"`
	Status domain.GateStatus `json:"status"`
}

func (s *Server) createGate(w http.ResponseWriter, r *http.Request) {
	eventID, err := parseUUIDParam(chi.URLParam(r, "eventID"))
	if err != nil {
		writeError(w, err)
		return
	}
	var body gateBody
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	gate, err := s.catalog.CreateGate(r.Context(), userFrom(r), eventID, application.GateInput(body))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toGateDTO(gate))
}

func (s *Server) updateGate(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(chi.URLParam(r, "gateID"))
	if err != nil {
		writeError(w, err)
		return
	}
	var body gateBody
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	gate, err := s.catalog.UpdateGate(r.Context(), userFrom(r), id, application.GateInput(body))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toGateDTO(gate))
}

func (s *Server) deleteGate(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(chi.URLParam(r, "gateID"))
	if err != nil {
		writeError(w, err)
		return
	}
	if err := s.catalog.DeleteGate(r.Context(), userFrom(r), id); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) validateGate(w http.ResponseWriter, r *http.Request) {
	actor := userFrom(r)
	if actor.Role != domain.RoleOrganizer && actor.Role != domain.RoleGateOperator {
		writeError(w, domain.ErrForbidden)
		return
	}
	id, err := parseUUIDParam(chi.URLParam(r, "gateID"))
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		Payload string              `json:"payload"`
		Action  domain.AccessAction `json:"action"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	started := time.Now()
	outcome, err := s.validate.ValidateAction(r.Context(), id, actor.ID, body.Payload, body.Action, time.Now().UTC())
	elapsed := time.Since(started)
	if err != nil {
		writeError(w, err)
		return
	}
	s.observeValidation(outcome.Action, outcome.Result, elapsed)
	if s.live != nil {
		s.live.AfterValidation(r.Context(), outcome)
	}
	if s.security != nil {
		s.security.AfterValidation(r.Context(), outcome)
	}
	resp := map[string]any{
		"result": outcome.Result,
		"action": outcome.Action,
		"reason": outcome.Reason,
		"log":    toAccessLogDTO(outcome.Log),
	}
	if outcome.Ticket != nil {
		resp["ticket"] = toTicketDTO(*outcome.Ticket)
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) syncOffline(w http.ResponseWriter, r *http.Request) {
	actor := userFrom(r)
	if actor.Role != domain.RoleOrganizer && actor.Role != domain.RoleGateOperator {
		writeError(w, domain.ErrForbidden)
		return
	}
	id, err := parseUUIDParam(chi.URLParam(r, "gateID"))
	if err != nil {
		writeError(w, err)
		return
	}
	var raw []struct {
		ClientScanID string              `json:"client_scan_id"`
		QRPayload    string              `json:"qr_payload"`
		Action       domain.AccessAction `json:"action"`
		ScannedAt    time.Time           `json:"scanned_at"`
	}
	if err := decodeJSON(r, &raw); err != nil {
		writeError(w, err)
		return
	}
	items := make([]domain.OfflineScanInput, 0, len(raw))
	for _, item := range raw {
		items = append(items, domain.OfflineScanInput{
			ClientScanID: item.ClientScanID,
			QRPayload:    item.QRPayload,
			Action:       item.Action,
			ScannedAt:    item.ScannedAt,
		})
	}
	started := time.Now()
	results, err := s.validate.SyncOffline(r.Context(), id, actor.ID, items)
	elapsed := time.Since(started)
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]map[string]any, 0, len(results))
	for _, item := range results {
		row := map[string]any{
			"client_scan_id": item.ClientScanID,
			"status":         item.Status,
			"result":         item.Result,
			"action":         item.Action,
			"reason":         item.Reason,
		}
		if item.Ticket != nil {
			row["ticket"] = toTicketDTO(*item.Ticket)
		}
		if item.Log != nil {
			row["log"] = toAccessLogDTO(*item.Log)
			if item.Status == domain.OfflineReconciled {
				outcome := domain.ValidationOutcome{
					Result: item.Result, Action: item.Action, Reason: item.Reason, Ticket: item.Ticket, Log: *item.Log,
				}
				s.observeValidation(item.Action, item.Result, elapsed)
				if s.live != nil {
					s.live.AfterValidation(r.Context(), outcome)
				}
				if s.security != nil {
					s.security.AfterValidation(r.Context(), outcome)
				}
			}
		}
		out = append(out, row)
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": out})
}

func (s *Server) listVisibleGates(w http.ResponseWriter, r *http.Request) {
	snaps, err := s.catalog.ListVisibleGates(r.Context(), userFrom(r))
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]gateSnapshotDTO, 0, len(snaps))
	for _, snap := range snaps {
		out = append(out, toGateSnapshotDTO(snap))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) getGate(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(chi.URLParam(r, "gateID"))
	if err != nil {
		writeError(w, err)
		return
	}
	snap, err := s.catalog.GetGateSnapshot(r.Context(), userFrom(r), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toGateSnapshotDTO(snap))
}

func (s *Server) listMyTickets(w http.ResponseWriter, r *http.Request) {
	passes, err := s.catalog.ListMyTickets(r.Context(), userFrom(r))
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]ticketPassDTO, 0, len(passes))
	for _, pass := range passes {
		out = append(out, toTicketPassDTO(pass))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) listTickets(w http.ResponseWriter, r *http.Request) {
	eventID, err := parseUUIDParam(chi.URLParam(r, "eventID"))
	if err != nil {
		writeError(w, err)
		return
	}
	tickets, err := s.catalog.ListTickets(r.Context(), userFrom(r), eventID)
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]ticketDTO, 0, len(tickets))
	for _, t := range tickets {
		out = append(out, toTicketDTO(t))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) issueTicket(w http.ResponseWriter, r *http.Request) {
	eventID, err := parseUUIDParam(chi.URLParam(r, "eventID"))
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		ZoneID      uuid.UUID `json:"zoneId"`
		HolderName  string    `json:"holderName"`
		HolderEmail string    `json:"holderEmail"`
		SeatLabel   *string   `json:"seatLabel"`
		ExternalRef *string   `json:"externalRef"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	ticket, err := s.catalog.IssueTicket(r.Context(), userFrom(r), eventID, application.TicketInput{
		ZoneID: body.ZoneID, HolderName: body.HolderName, HolderEmail: body.HolderEmail, SeatLabel: body.SeatLabel, ExternalRef: body.ExternalRef,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toTicketDTO(ticket))
}

func (s *Server) getTicket(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(chi.URLParam(r, "ticketID"))
	if err != nil {
		writeError(w, err)
		return
	}
	ticket, err := s.catalog.GetTicket(r.Context(), userFrom(r), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toTicketDTO(ticket))
}

func (s *Server) revokeTicket(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(chi.URLParam(r, "ticketID"))
	if err != nil {
		writeError(w, err)
		return
	}
	ticket, err := s.catalog.RevokeTicket(r.Context(), userFrom(r), id)
	if err != nil {
		writeError(w, err)
		return
	}
	if s.security != nil {
		s.security.AfterRevoke(r.Context(), userFrom(r), ticket)
	}
	writeJSON(w, http.StatusOK, toTicketDTO(ticket))
}

func (s *Server) qrToken(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(chi.URLParam(r, "ticketID"))
	if err != nil {
		writeError(w, err)
		return
	}
	token, err := s.catalog.QRToken(r.Context(), userFrom(r), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"payload":      token.Payload,
		"step":         token.Step,
		"validUntil":   token.ValidUntil,
		"valid_until":  token.ValidUntil,
		"stepSeconds":  token.StepSeconds,
		"step_seconds": token.StepSeconds,
		"serverTime":   token.ServerTime,
		"server_time":  token.ServerTime,
	})
}

func (s *Server) listAccessLogs(w http.ResponseWriter, r *http.Request) {
	eventID, err := parseUUIDParam(chi.URLParam(r, "eventID"))
	if err != nil {
		writeError(w, err)
		return
	}
	logs, err := s.catalog.ListAccessLogs(r.Context(), userFrom(r), eventID)
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]accessLogDTO, 0, len(logs))
	for _, l := range logs {
		out = append(out, toAccessLogDTO(l))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	events, zones, gates, err := s.catalog.SearchCatalog(r.Context(), userFrom(r))
	if err != nil {
		writeError(w, err)
		return
	}
	ev := make([]eventDTO, 0, len(events))
	for _, e := range events {
		ev = append(ev, toEventDTO(e))
	}
	zn := make([]zoneDTO, 0, len(zones))
	for _, z := range zones {
		zn = append(zn, toZoneDTO(z))
	}
	gt := make([]gateDTO, 0, len(gates))
	for _, g := range gates {
		gt = append(gt, toGateDTO(g))
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": ev, "zones": zn, "gates": gt})
}
