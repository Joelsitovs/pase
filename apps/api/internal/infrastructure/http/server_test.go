package httpinfra_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Joelsitovs/pase/apps/api/internal/application"
	"github.com/Joelsitovs/pase/apps/api/internal/domain"
	"github.com/Joelsitovs/pase/apps/api/internal/infrastructure/crypto"
	httpinfra "github.com/Joelsitovs/pase/apps/api/internal/infrastructure/http"
	"github.com/Joelsitovs/pase/apps/api/internal/infrastructure/postgres"
	"github.com/google/uuid"
)

func TestHealthAndLoginCookie(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		if env := os.Getenv("DATABASE_URL"); strings.Contains(env, "pase_test") {
			url = env
		} else {
			url = "postgres://pase@localhost:5432/pase_test?sslmode=disable"
		}
	}
	ctx := context.Background()
	pool, err := postgres.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := postgres.Migrate(ctx, pool, "../../../migrations"); err != nil {
		t.Fatal(err)
	}
	store := postgres.NewStore(pool)
	hash, _ := crypto.HashPassword("demo-1234")
	email := "login-" + uuid.NewString() + "@pase.example.test"
	_, err = store.UpsertByEmail(ctx, domain.User{
		ID: uuid.New(), Email: email, PasswordHash: hash, FullName: "Login Test", Role: domain.RoleOrganizer, CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}

	clock := application.SystemClock()
	qr := crypto.NewEngine(1)
	auth := application.NewAuthService(postgres.Users{Store: store}, postgres.Sessions{Store: store}, clock)
	catalog := application.NewCatalogService(
		postgres.Events{Store: store}, postgres.Zones{Store: store}, postgres.Gates{Store: store},
		postgres.Tickets{Store: store}, postgres.AccessLogs{Store: store}, clock, qr,
	)
	srv := httpinfra.NewServer(httpinfra.Config{}, pool, auth, catalog, postgres.NewValidator(store, qr))
	h := srv.Handler()

	live := httptest.NewRecorder()
	h.ServeHTTP(live, httptest.NewRequest(http.MethodGet, "/livez", nil))
	if live.Code != 200 {
		t.Fatalf("livez %d", live.Code)
	}
	ready := httptest.NewRecorder()
	h.ServeHTTP(ready, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if ready.Code != 200 {
		t.Fatalf("readyz %d", ready.Code)
	}

	body, _ := json.Marshal(map[string]string{"email": email, "password": "demo-1234"})
	login := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(login, req)
	if login.Code != 200 {
		t.Fatalf("login %d %s", login.Code, login.Body.String())
	}
	cookie := login.Result().Cookies()
	found := false
	for _, c := range cookie {
		if c.Name == "__session" && c.HttpOnly && c.Value != "" {
			found = true
		}
	}
	if !found {
		t.Fatal("expected __session cookie")
	}
}
