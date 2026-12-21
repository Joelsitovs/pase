package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/Joelsitovs/pase/apps/api/internal/application"
	"github.com/Joelsitovs/pase/apps/api/internal/infrastructure/crypto"
	httpinfra "github.com/Joelsitovs/pase/apps/api/internal/infrastructure/http"
	"github.com/Joelsitovs/pase/apps/api/internal/infrastructure/postgres"
	"github.com/Joelsitovs/pase/apps/api/internal/observability"
	"github.com/Joelsitovs/pase/apps/api/internal/realtime"
	"github.com/Joelsitovs/pase/apps/api/internal/seed"
)

func main() {
	databaseURL := env("DATABASE_URL", "postgres://pase@localhost:5432/pase?sslmode=disable")
	addr := env("HTTP_ADDR", ":8080")
	cookieSecure := env("COOKIE_SECURE", "false") == "true"
	webOrigin := env("WEB_ORIGIN", "http://localhost:4200")
	demoMode := env("DEMO_MODE", "false") == "true"
	webhookSecret := env("WEBHOOK_SIGNING_SECRET", "")
	if webhookSecret == "" && demoMode {
		webhookSecret = ephemeralDemoSecret()
		log.Print("WEBHOOK_SIGNING_SECRET vacío: se ha generado un secreto efímero solo para DEMO_MODE")
	}
	webhookPrevious := env("WEBHOOK_SIGNING_SECRET_PREVIOUS", "")
	graceSeconds := envInt("WEBHOOK_SECRET_GRACE_SECONDS", 3600)
	rateLimitEnabled := env("RATE_LIMIT_ENABLED", "true") != "false"
	scanRPS := envFloat("RATE_LIMIT_SCAN_RPS", 200)
	scanBurst := envFloat("RATE_LIMIT_SCAN_BURST", 400)
	magicRPS := envFloat("RATE_LIMIT_MAGIC_RPS", 80)
	magicBurst := envFloat("RATE_LIMIT_MAGIC_BURST", 160)
	magicSecret := env("MAGIC_LINK_SECRET", "")
	if magicSecret == "" && demoMode {
		magicSecret = ephemeralDemoSecret()
		log.Print("MAGIC_LINK_SECRET vacío: se ha generado un secreto efímero solo para DEMO_MODE")
	}
	if magicSecret == "" {
		magicSecret = webhookSecret
	}
	skew := 1

	ctx := context.Background()
	pool, err := postgres.Connect(ctx, databaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()

	if err := postgres.Migrate(ctx, pool, postgres.FindMigrationsDir()); err != nil {
		log.Fatal(err)
	}

	store := postgres.NewStore(pool)
	clock := application.SystemClock()
	qr := crypto.NewEngine(skew)
	auth := application.NewAuthService(postgres.Users{Store: store}, postgres.Sessions{Store: store}, clock)
	catalog := application.NewCatalogService(
		postgres.Events{Store: store},
		postgres.Zones{Store: store},
		postgres.Gates{Store: store},
		postgres.Tickets{Store: store},
		postgres.AccessLogs{Store: store},
		clock,
		qr,
	)
	validator := postgres.NewValidator(store, qr)
	hub := realtime.NewHub()
	live := application.NewLiveService(store, hub, clock)
	security := application.NewSecurityService(store, hub, clock)
	metrics := observability.New()
	demo := application.NewDemoService(demoMode, store, validator, live, qr, seed.Resetter{Store: store}, clock).WithSecurity(security).WithObservability(metrics)
	webhooks := application.NewWebhookService(store, clock, webhookSecret, demoMode).WithPreviousSecret(webhookPrevious, time.Duration(graceSeconds)*time.Second)
	audit := application.NewAuditService(store)
	transfers := application.NewTransferService(store, store, clock)
	passes := application.NewPassService(catalog, clock, magicSecret)
	srv := httpinfra.NewServer(httpinfra.Config{
		CookieSecure: cookieSecure, WebOrigin: webOrigin, DemoMode: demoMode,
		WebhookSigningSecret: webhookSecret, MagicLinkSecret: magicSecret,
		RateLimitEnabled: rateLimitEnabled, ScanRateRPS: scanRPS, ScanRateBurst: scanBurst,
		MagicRateRPS: magicRPS, MagicRateBurst: magicBurst,
	}, pool, auth, catalog, validator).WithLive(live, demo).WithIntegrations(webhooks, audit).WithTransfers(transfers).WithSecurity(security).WithPasses(passes).WithObservability(metrics)

	httpServer := &http.Server{Addr: addr, Handler: srv.Handler(), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		log.Printf("pase api listening on %s", addr)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(shutdownCtx)
	hub.Close()
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return n
}

func envFloat(key string, fallback float64) float64 {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback
	}
	n, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return fallback
	}
	return n
}

func ephemeralDemoSecret() string {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		log.Fatal(err)
	}
	return hex.EncodeToString(buf)
}
