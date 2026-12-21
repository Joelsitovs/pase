package application

import (
	"sync"
	"testing"
	"time"

	"github.com/Joelsitovs/pase/apps/api/internal/domain"
	"github.com/Joelsitovs/pase/apps/api/internal/infrastructure/crypto"
)

type mutableClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *mutableClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *mutableClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

func TestWebhookRotationGraceAndExpiration(t *testing.T) {
	clock := &mutableClock{now: time.Date(2026, 6, 20, 19, 0, 0, 0, time.UTC)}
	svc := NewWebhookService(nil, clock, "secreto-activo", true).WithPreviousSecret("", time.Minute)
	org := domain.User{Role: domain.RoleOrganizer}
	body := []byte(`{"providerName":"TaquillaNorte Demo"}`)

	legacy := crypto.SignWebhookBody("secreto-activo", body)
	if err := svc.Verify(legacy, body); err != nil {
		t.Fatalf("active secret should verify: %v", err)
	}

	rotated, err := svc.Rotate(org)
	if err != nil {
		t.Fatal(err)
	}
	if rotated.Secret == "" || rotated.Secret == "secreto-activo" {
		t.Fatal("rotate should mint a new secret")
	}

	if err := svc.Verify(legacy, body); err != nil {
		t.Fatalf("previous secret must remain valid during grace: %v", err)
	}
	fresh := svc.Sign(body)
	if err := svc.Verify(fresh, body); err != nil {
		t.Fatalf("dual header should verify: %v", err)
	}
	if err := svc.Verify(crypto.SignWebhookBody(rotated.Secret, body), body); err != nil {
		t.Fatalf("new secret should verify: %v", err)
	}

	status, err := svc.Status(org)
	if err != nil {
		t.Fatal(err)
	}
	if !status.RotationActive || status.PreviousFingerprint == "" {
		t.Fatalf("expected active rotation window: %+v", status)
	}

	clock.Advance(2 * time.Minute)
	if err := svc.Verify(legacy, body); err == nil {
		t.Fatal("previous secret must expire after the grace window")
	}
	if err := svc.Verify(crypto.SignWebhookBody(rotated.Secret, body), body); err != nil {
		t.Fatalf("active secret must keep working after grace: %v", err)
	}

	if _, err := svc.Rotate(domain.User{Role: domain.RoleAttendee}); err != domain.ErrForbidden {
		t.Fatalf("attendee rotate: %v", err)
	}
}

func TestWebhookRotationRace(t *testing.T) {
	clock := &mutableClock{now: time.Now().UTC()}
	svc := NewWebhookService(nil, clock, "secreto-activo", true)
	org := domain.User{Role: domain.RoleOrganizer}
	body := []byte(`{"ok":true}`)
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = svc.Verify(svc.Sign(body), body)
			_, _ = svc.Status(org)
		}()
	}
	wg.Wait()
	if _, err := svc.Rotate(org); err != nil {
		t.Fatal(err)
	}
}
