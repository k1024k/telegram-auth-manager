package tgcommon

import "testing"

func TestBuildNetwork(t *testing.T) {
	direct, err := BuildNetwork("")
	if err != nil || direct == nil {
		t.Fatalf("direct: %v", err)
	}
	if direct.Proxy() != "" {
		t.Fatalf("direct proxy = %q, want empty", direct.Proxy())
	}
	if direct.HasDialer() {
		t.Fatal("direct network must not have dialer")
	}
	if direct.Resolver() == nil {
		t.Fatal("resolver must not be nil")
	}

	proxied, err := BuildNetwork("socks5://127.0.0.1:7890")
	if err != nil || proxied == nil {
		t.Fatalf("proxied: %v", err)
	}
	if proxied.Proxy() != "socks5://127.0.0.1:7890" {
		t.Fatalf("proxy = %q", proxied.Proxy())
	}
	if !proxied.HasDialer() {
		t.Fatal("proxied network must have dialer")
	}

	if _, err := BuildNetwork("://bad"); err == nil {
		t.Fatal("invalid proxy must fail")
	}
	if _, err := BuildNetwork("socks5://"); err == nil {
		t.Fatal("proxy without host must fail")
	}
}

func TestNetworkApplyFromAndRegistry(t *testing.T) {
	network, _ := BuildNetwork("")
	direct, _ := BuildNetwork("")
	target, _ := BuildNetwork("socks5://127.0.0.1:7890")

	var registry NetworkRegistry
	if got := registry.Proxy("missing"); got != "" {
		t.Fatalf("unknown proxy = %q", got)
	}
	if _, ok := registry.Load("missing"); ok {
		t.Fatal("unknown session must not load")
	}

	registry.Store("switch-test", network)
	defer registry.Delete("switch-test")
	if got := registry.Proxy("switch-test"); got != "" {
		t.Fatalf("initial proxy = %q", got)
	}

	network.ApplyFrom(target)
	if got := registry.Proxy("switch-test"); got != "socks5://127.0.0.1:7890" {
		t.Fatalf("after switch = %q", got)
	}
	if !network.HasDialer() {
		t.Fatal("after switch dialer must not be nil")
	}

	network.ApplyFrom(direct)
	if got := registry.Proxy("switch-test"); got != "" {
		t.Fatalf("after reset = %q", got)
	}
	if network.HasDialer() {
		t.Fatal("after reset dialer must be nil")
	}

	loaded, ok := registry.Load("switch-test")
	if !ok || loaded != network {
		t.Fatal("registry must return stored network")
	}

	registry.Delete("switch-test")
	if _, ok := registry.Load("switch-test"); ok {
		t.Fatal("deleted session must not load")
	}
}
