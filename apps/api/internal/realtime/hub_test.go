package realtime_test

import (
	"sync"
	"testing"
	"time"

	"github.com/Joelsitovs/pase/apps/api/internal/realtime"
	"github.com/google/uuid"
)

func TestHubFanOutAndCleanup(t *testing.T) {
	hub := realtime.NewHub()
	eventA := uuid.New()
	eventB := uuid.New()

	ch1, cancel1 := hub.Subscribe(eventA)
	ch2, cancel2 := hub.Subscribe(eventA)
	chOther, cancelOther := hub.Subscribe(eventB)
	defer cancelOther()

	if hub.SubscriberCount(eventA) != 2 {
		t.Fatalf("expected 2 subscribers, got %d", hub.SubscriberCount(eventA))
	}

	hub.Publish(eventA, realtime.Message{Type: realtime.EventAccessValidated, Payload: map[string]string{"result": "granted"}})

	wait := func(ch <-chan realtime.Message) realtime.Message {
		t.Helper()
		select {
		case msg := <-ch:
			return msg
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for SSE message")
			return realtime.Message{}
		}
	}

	got1 := wait(ch1)
	got2 := wait(ch2)
	if got1.Type != realtime.EventAccessValidated || got2.Type != realtime.EventAccessValidated {
		t.Fatalf("fan-out mismatch: %+v %+v", got1, got2)
	}

	select {
	case msg := <-chOther:
		t.Fatalf("event B should not receive event A traffic: %+v", msg)
	case <-time.After(40 * time.Millisecond):
	}

	cancel1()
	if hub.SubscriberCount(eventA) != 1 {
		t.Fatalf("expected 1 subscriber after cancel, got %d", hub.SubscriberCount(eventA))
	}
	if _, ok := <-ch1; ok {
		t.Fatal("cancelled channel should be closed")
	}

	hub.Publish(eventA, realtime.Message{Type: realtime.EventHeartbeat})
	got := wait(ch2)
	if got.Type != realtime.EventHeartbeat {
		t.Fatalf("remaining subscriber missed heartbeat: %+v", got)
	}

	cancel2()
	if hub.SubscriberCount(eventA) != 0 {
		t.Fatalf("expected cleanup of event A, got %d", hub.SubscriberCount(eventA))
	}
}

func TestHubConcurrentPublishAndSubscribe(t *testing.T) {
	hub := realtime.NewHub()
	eventID := uuid.New()
	const n = 40
	var wg sync.WaitGroup
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			ch, cancel := hub.Subscribe(eventID)
			defer cancel()
			hub.Publish(eventID, realtime.Message{Type: realtime.EventCapacityUpdated})
			select {
			case <-ch:
			case <-time.After(time.Second):
				t.Errorf("subscriber missed concurrent event")
			}
		}()
	}
	wg.Wait()
	if hub.SubscriberCount(eventID) != 0 {
		t.Fatalf("subscribers leaked: %d", hub.SubscriberCount(eventID))
	}
}
