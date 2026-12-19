package tgcommon

import (
	"testing"
	"time"

	"github.com/cenkalti/backoff/v4"
	"github.com/gotd/td/telegram"
)

func TestConnState(t *testing.T) {
	var registry ConnRegistry
	state := registry.Register("conn-test")
	defer registry.Delete("conn-test")

	if name, ok := state.Status(); name != "connecting" || !ok {
		t.Fatalf("initial = %q,%v", name, ok)
	}

	state.Update(telegram.ConnectionStateReady)
	if name, ok := state.Status(); name != "ready" || !ok {
		t.Fatalf("ready = %q,%v", name, ok)
	}

	state.Update(telegram.ConnectionStateDisconnected)
	if name, ok := state.Status(); name != "reconnecting" || !ok {
		t.Fatalf("reconnecting = %q,%v", name, ok)
	}

	state.BackdateDisconnect(time.Now().Add(-10 * time.Minute))
	if name, ok := registry.Status("conn-test"); name != "unavailable" || ok {
		t.Fatalf("unavailable = %q,%v", name, ok)
	}

	registry.Reset("conn-test")
	if name, ok := state.Status(); name != "connecting" || !ok {
		t.Fatalf("after reset = %q,%v", name, ok)
	}

	registry.MarkReady("conn-test")
	if name, ok := state.Status(); name != "ready" || !ok {
		t.Fatalf("after mark ready = %q,%v", name, ok)
	}

	if name, ok := registry.Status("missing"); name != "unknown" || !ok {
		t.Fatalf("missing = %q,%v", name, ok)
	}
}

func TestReconnectionBackoff(t *testing.T) {
	b, ok := ReconnectionBackoff().(*backoff.ExponentialBackOff)
	if !ok {
		t.Fatal("ReconnectionBackoff must return *backoff.ExponentialBackOff")
	}
	if b.MaxElapsedTime != ReconnectMaxElapsed {
		t.Fatalf("MaxElapsedTime = %v, want %v", b.MaxElapsedTime, ReconnectMaxElapsed)
	}
	if b.MaxElapsedTime != time.Minute {
		t.Fatalf("reconnect window changed: %v", b.MaxElapsedTime)
	}
}
