package ratelimit

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestAllowBurstThenThrottle(t *testing.T) {
	now := time.Date(2026, 6, 20, 19, 0, 0, 0, time.UTC)
	lim := New(1, 2).WithClock(func() time.Time { return now })

	if ok, _ := lim.Allow("gate-a"); !ok {
		t.Fatal("first token should pass")
	}
	if ok, _ := lim.Allow("gate-a"); !ok {
		t.Fatal("second token should pass")
	}
	ok, retry := lim.Allow("gate-a")
	if ok {
		t.Fatal("third request should be throttled")
	}
	if retry < time.Second {
		t.Fatalf("retryAfter %s", retry)
	}
	if ok, _ := lim.Allow("gate-b"); !ok {
		t.Fatal("independent key should pass")
	}

	now = now.Add(1100 * time.Millisecond)
	if ok, _ := lim.Allow("gate-a"); !ok {
		t.Fatal("token should refill after one second")
	}
}

func TestAllowIsRaceSafe(t *testing.T) {
	lim := New(1000, 50)
	var allowed atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 40; j++ {
				if ok, _ := lim.Allow("shared"); ok {
					allowed.Add(1)
				}
			}
		}()
	}
	wg.Wait()
	if allowed.Load() == 0 {
		t.Fatal("expected some allowed requests")
	}
	if allowed.Load() > 50+32 {
		t.Fatalf("allowed too many without refill accounting: %d", allowed.Load())
	}
}
