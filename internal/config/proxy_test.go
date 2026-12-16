package config

import (
	"net/http"
	"testing"
	"time"
)

func TestNewHTTPClient(t *testing.T) {
	// Direct (no proxy)
	cli, err := NewHTTPClient("", 30*time.Second)
	if err != nil || cli == nil {
		t.Fatalf("expected valid client for empty proxy, got err=%v", err)
	}

	// HTTP / HTTPS proxy
	for _, raw := range []string{"http://127.0.0.1:8080", "https://user:pass@127.0.0.1:8443"} {
		cli, err := NewHTTPClient(raw, 30*time.Second)
		if err != nil {
			t.Fatalf("NewHTTPClient(%q) failed: %v", raw, err)
		}
		tr, ok := cli.Transport.(*http.Transport)
		if !ok || tr.Proxy == nil {
			t.Fatalf("expected http.Transport with Proxy for %q", raw)
		}
	}

	// SOCKS5 / SOCKS5h proxy
	for _, raw := range []string{"socks5://127.0.0.1:1080", "socks5://user:pass@127.0.0.1:1080", "socks5h://127.0.0.1:1080"} {
		cli, err := NewHTTPClient(raw, 30*time.Second)
		if err != nil {
			t.Fatalf("NewHTTPClient(%q) failed: %v", raw, err)
		}
		tr, ok := cli.Transport.(*http.Transport)
		if !ok || tr.DialContext == nil {
			t.Fatalf("expected http.Transport with DialContext for %q", raw)
		}
	}

	// Invalid inputs
	for _, bad := range []string{"ftp://127.0.0.1:21", "socks5://", "not a url"} {
		if _, err := NewHTTPClient(bad, 30*time.Second); err == nil {
			t.Fatalf("expected error for invalid proxy %q", bad)
		}
	}
}

func TestLoadLimitsFromEnv_Proxy(t *testing.T) {
	t.Setenv("TELEGRAM_PROXY", "socks5://127.0.0.1:1080")
	limits := LoadLimitsFromEnv()
	if limits.TelegramProxy != "socks5://127.0.0.1:1080" {
		t.Fatalf("unexpected TelegramProxy: %q", limits.TelegramProxy)
	}
}
