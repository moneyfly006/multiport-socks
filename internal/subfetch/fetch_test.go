package subfetch

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// noProxy 保证测试请求不会走上环境里的 HTTP 代理。
func noProxy(t *testing.T) {
	t.Helper()
	t.Setenv("HTTP_PROXY", "")
	t.Setenv("HTTPS_PROXY", "")
	t.Setenv("ALL_PROXY", "")
	t.Setenv("NO_PROXY", "127.0.0.1,localhost")
}

// TestFetchDefaultUAAndBody 校验默认 UA、响应体与 subscription-userinfo 原文。
func TestFetchDefaultUAAndBody(t *testing.T) {
	noProxy(t)
	const (
		wantUA  = "v2rayN/6.42"
		wantUI  = "upload=1234; download=5678; total=107374182400; expire=1767225600"
		payload = "dmxlc3M6Ly8yY2UyZGY4Ny1kZmFhLTQyNWMtOWY3NS1hMTVkNGNiNzg2MjRAMTAzLjEwOS4yMC4xMDU6MTIzNA=="
	)
	var gotUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		w.Header().Set("subscription-userinfo", wantUI)
		_, _ = io.WriteString(w, payload)
	}))
	defer srv.Close()

	body, userinfo, err := Fetch(context.Background(), srv.URL, "")
	if err != nil {
		t.Fatalf("Fetch 返回错误: %v", err)
	}
	if gotUA != wantUA {
		t.Errorf("默认 UA = %q，期望 %q", gotUA, wantUA)
	}
	if string(body) != payload {
		t.Errorf("响应体 = %q，期望 %q", string(body), payload)
	}
	if userinfo != wantUI {
		t.Errorf("subscription-userinfo = %q，期望原文 %q", userinfo, wantUI)
	}
}

// TestFetchCustomUA 校验自定义 UA 生效。
func TestFetchCustomUA(t *testing.T) {
	noProxy(t)
	var gotUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		_, _ = io.WriteString(w, "vless://x@1.2.3.4:443#n")
	}))
	defer srv.Close()

	const customUA = "ClashMeta/1.19.34"
	if _, _, err := Fetch(context.Background(), srv.URL, customUA); err != nil {
		t.Fatalf("Fetch 返回错误: %v", err)
	}
	if gotUA != customUA {
		t.Errorf("自定义 UA = %q，期望 %q", gotUA, customUA)
	}
}

// TestFetchNoUserinfoHeader 校验服务端不返回 subscription-userinfo 时得到空串。
func TestFetchNoUserinfoHeader(t *testing.T) {
	noProxy(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}))
	defer srv.Close()

	_, userinfo, err := Fetch(context.Background(), srv.URL, "")
	if err != nil {
		t.Fatalf("Fetch 返回错误: %v", err)
	}
	if userinfo != "" {
		t.Errorf("subscription-userinfo = %q，期望空串", userinfo)
	}
}

// TestFetchRetriesOn500ThenError 校验 HTTP 500 会重试 3 次后返回错误。
func TestFetchRetriesOn500ThenError(t *testing.T) {
	noProxy(t)
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(w, "boom")
	}))
	defer srv.Close()

	start := time.Now()
	body, userinfo, err := Fetch(context.Background(), srv.URL, "")
	elapsed := time.Since(start)
	if err == nil {
		t.Fatalf("HTTP 500 期望返回错误，实际成功（body=%q）", string(body))
	}
	if !strings.Contains(err.Error(), "500") {
		t.Errorf("错误信息 %q 未包含状态码 500", err.Error())
	}
	if got := atomic.LoadInt32(&hits); got != 3 {
		t.Errorf("请求次数 = %d，期望 3（共 3 次尝试）", got)
	}
	if body != nil {
		t.Errorf("失败时 body = %q，期望 nil", string(body))
	}
	if userinfo != "" {
		t.Errorf("失败时 userinfo = %q，期望空串", userinfo)
	}
	// 2 次退避：600ms + 1200ms，至少应等待 1.5s。
	if elapsed < 1500*time.Millisecond {
		t.Errorf("重试总耗时 = %v，期望 >= 1.5s（指数退避未生效？）", elapsed)
	}
}

// TestFetchRetryThenSuccess 校验前两次 500、第三次成功时返回响应体。
func TestFetchRetryThenSuccess(t *testing.T) {
	noProxy(t)
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if n := atomic.AddInt32(&hits, 1); n < 3 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.Header().Set("subscription-userinfo", "total=1")
		_, _ = io.WriteString(w, "recovered")
	}))
	defer srv.Close()

	body, userinfo, err := Fetch(context.Background(), srv.URL, "")
	if err != nil {
		t.Fatalf("Fetch 返回错误: %v", err)
	}
	if string(body) != "recovered" {
		t.Errorf("响应体 = %q，期望 recovered", string(body))
	}
	if userinfo != "total=1" {
		t.Errorf("userinfo = %q，期望 total=1", userinfo)
	}
	if got := atomic.LoadInt32(&hits); got != 3 {
		t.Errorf("请求次数 = %d，期望 3", got)
	}
}

// TestFetchEmptyURL 校验空地址直接返回错误、不发请求。
func TestFetchEmptyURL(t *testing.T) {
	for _, rawURL := range []string{"", "   ", "\t\n"} {
		if _, _, err := Fetch(context.Background(), rawURL, ""); err == nil {
			t.Errorf("Fetch(%q) 期望错误", rawURL)
		}
	}
}

// TestFetchCanceledContext 校验 context 取消后不挂起重试。
func TestFetchCanceledContext(t *testing.T) {
	noProxy(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	done := make(chan error, 1)
	go func() {
		_, _, err := Fetch(ctx, "http://127.0.0.1:1/sub", "")
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("ctx 已取消，期望返回错误")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("ctx 已取消但 Fetch 未及时返回")
	}
}
