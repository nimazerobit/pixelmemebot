package config

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/proxy"
)

// NewHTTPClient builds an *http.Client configured with an optional HTTP, HTTPS,
// or SOCKS5 proxy URL (e.g. "http://127.0.0.1:8080" or "socks5://user:pass@127.0.0.1:1080").
func NewHTTPClient(proxyRaw string, timeout time.Duration) (*http.Client, error) {
	proxyRaw = strings.TrimSpace(proxyRaw)
	if proxyRaw == "" {
		return &http.Client{Timeout: timeout}, nil
	}

	u, err := url.Parse(proxyRaw)
	if err != nil {
		return nil, fmt.Errorf("invalid TELEGRAM_PROXY URL: %w", err)
	}
	if u.Host == "" {
		return nil, fmt.Errorf("invalid TELEGRAM_PROXY URL %q: missing host", proxyRaw)
	}

	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "http", "https":
		tr := &http.Transport{
			Proxy:                 http.ProxyURL(u),
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          100,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ExpectContinueTimeout: 1 * time.Second,
		}
		return &http.Client{
			Timeout:   timeout,
			Transport: tr,
		}, nil

	case "socks5", "socks5h":
		dialer, err := proxy.FromURL(u, &net.Dialer{
			Timeout:   30 * time.Second,
			KeepAlive: 30 * time.Second,
		})
		if err != nil {
			return nil, fmt.Errorf("failed to create SOCKS5 dialer: %w", err)
		}
		tr := &http.Transport{
			MaxIdleConns:          100,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ExpectContinueTimeout: 1 * time.Second,
		}
		if ctxDialer, ok := dialer.(proxy.ContextDialer); ok {
			tr.DialContext = ctxDialer.DialContext
		} else {
			tr.DialContext = func(_ context.Context, network, addr string) (net.Conn, error) {
				return dialer.Dial(network, addr)
			}
		}
		return &http.Client{
			Timeout:   timeout,
			Transport: tr,
		}, nil

	default:
		return nil, fmt.Errorf("unsupported TELEGRAM_PROXY scheme %q (supported: http, https, socks5, socks5h)", u.Scheme)
	}
}
