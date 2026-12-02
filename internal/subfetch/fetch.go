// Package subfetch 拉取订阅。
package subfetch

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	defaultUA = "v2rayN/6.42"
	timeout   = 15 * time.Second
)

// Fetch 拉取订阅内容，返回 body 与 subscription-userinfo 响应头。
func Fetch(ctx context.Context, rawURL, ua string) (body []byte, userinfo string, err error) {
	if strings.TrimSpace(rawURL) == "" {
		return nil, "", errors.New("subfetch: 订阅地址为空")
	}
	if ua == "" {
		ua = defaultUA
	}
	tr := &http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12},
		ForceAttemptHTTP2:   true,
		MaxIdleConns:        8,
		IdleConnTimeout:     30 * time.Second,
		TLSHandshakeTimeout: 10 * time.Second,
	}
	client := &http.Client{Transport: tr, Timeout: timeout}
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, "", ctx.Err()
			case <-time.After(time.Duration(1<<attempt) * 300 * time.Millisecond):
			}
		}
		req, rerr := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if rerr != nil {
			return nil, "", rerr
		}
		req.Header.Set("User-Agent", ua)
		resp, rerr := client.Do(req)
		if rerr != nil {
			lastErr = rerr
			continue
		}
		data, rerr := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		_ = resp.Body.Close()
		if rerr != nil {
			lastErr = rerr
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			lastErr = fmt.Errorf("subfetch: HTTP %d", resp.StatusCode)
			continue
		}
		return data, resp.Header.Get("subscription-userinfo"), nil
	}
	if lastErr == nil {
		lastErr = errors.New("subfetch: 未知错误")
	}
	return nil, "", lastErr
}
