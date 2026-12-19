package kikoeru

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"kikoeru_download_tool/internal/config"
)

// NewHTTPClient builds an *http.Client honoring ProxyConfig when enabled.
func NewHTTPClient(timeout time.Duration, proxyCfg config.ProxyConfig) (*http.Client, error) {
	transport, err := newBaseTransport(0, proxyCfg)
	if err != nil {
		return nil, err
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
	}, nil
}

// NewStreamingHTTPClient builds an *http.Client suited for large file downloads:
// headerTimeout limits connection + response-header wait, while body streaming
// has no total duration cap so large audio files are not cut off mid-transfer.
func NewStreamingHTTPClient(headerTimeout time.Duration, proxyCfg config.ProxyConfig) (*http.Client, error) {
	transport, err := newBaseTransport(headerTimeout, proxyCfg)
	if err != nil {
		return nil, err
	}
	return &http.Client{
		Timeout:   0,
		Transport: transport,
	}, nil
}

func newBaseTransport(responseHeaderTimeout time.Duration, proxyCfg config.ProxyConfig) (*http.Transport, error) {
	transport := &http.Transport{
		DialContext: (&net.Dialer{
			Timeout:   20 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          32,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   20 * time.Second,
		ResponseHeaderTimeout: responseHeaderTimeout,
		ExpectContinueTimeout: 1 * time.Second,
	}

	if proxyCfg.Enabled && strings.TrimSpace(proxyCfg.URL) != "" {
		parsed, err := url.Parse(strings.TrimSpace(proxyCfg.URL))
		if err != nil {
			return nil, fmt.Errorf("invalid proxy URL format: %w", err)
		}
		transport.Proxy = http.ProxyURL(parsed)
	} else {
		transport.Proxy = http.ProxyFromEnvironment
	}
	return transport, nil
}
