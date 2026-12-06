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
	transport := &http.Transport{
		DialContext: (&net.Dialer{
			Timeout:   15 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          32,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}

	if proxyCfg.Enabled && strings.TrimSpace(proxyCfg.URL) != "" {
		parsed, err := url.Parse(strings.TrimSpace(proxyCfg.URL))
		if err != nil {
			return nil, fmt.Errorf("代理地址格式无效：%w", err)
		}
		transport.Proxy = http.ProxyURL(parsed)
	} else {
		transport.Proxy = http.ProxyFromEnvironment
	}

	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
	}, nil
}
