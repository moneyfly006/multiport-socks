package version

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseSemverAndCompare(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.2.0", "0.2.0", 0},
		{"0.2.0", "0.2.1", -1},
		{"0.10.0", "0.9.9", 1},
		{"v1.0.0", "1.0.0", 0},
		{"1.0.0-beta.1", "1.0.0", -1},
		{"1.0.0-rc.2", "1.0.0-rc.10", -1},
		{"1.0.0-alpha", "1.0.0-beta", -1},
	}
	for _, tc := range cases {
		a, err := parseSemver(tc.a)
		if err != nil {
			t.Fatalf("parseSemver(%q): %v", tc.a, err)
		}
		b, err := parseSemver(tc.b)
		if err != nil {
			t.Fatalf("parseSemver(%q): %v", tc.b, err)
		}
		if got := compareSemver(a, b); got != tc.want {
			t.Fatalf("compareSemver(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestParseSemverRejectsInvalid(t *testing.T) {
	for _, raw := range []string{"", "v", "abc", "1.2.3.4", "1.x.0", "-1.0.0"} {
		if _, err := parseSemver(raw); err == nil {
			t.Fatalf("parseSemver(%q) 期望报错，实际成功", raw)
		}
	}
}

func TestIsNewer(t *testing.T) {
	if !IsNewer("0.2.0", "0.2.1") {
		t.Fatal("0.2.1 应比 0.2.0 新")
	}
	if IsNewer("0.2.1", "0.2.0") {
		t.Fatal("0.2.0 不应比 0.2.1 新")
	}
	if IsNewer("dev", "0.2.1") {
		t.Fatal("无法解析的当前版本不应误报有更新")
	}
	if Display() != "v"+Current() {
		t.Fatalf("Display() = %q, Current() = %q", Display(), Current())
	}
}

func TestCheckLatestAt(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("User-Agent"); !strings.Contains(got, "MultiPortSOCKS/") {
			t.Errorf("缺少 User-Agent：%q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name":     "v9.9.9",
			"html_url":     "https://github.com/moneyfly006/multiport-socks/releases/tag/v9.9.9",
			"body":         "修复若干问题",
			"published_at": "2026-12-01T00:00:00Z",
			"assets": []map[string]any{
				{"name": "multiport-socks-macos-arm64.zip", "browser_download_url": "https://example.com/mac.zip", "size": 1024, "content_type": "application/zip"},
			},
		})
	}))
	defer srv.Close()

	res, err := checkLatestAt(context.Background(), srv.URL)
	if err != nil {
		t.Fatalf("checkLatestAt: %v", err)
	}
	if res.Latest != "9.9.9" || res.Current != Current() {
		t.Fatalf("版本解析错误：%+v", res)
	}
	if !res.HasUpdate {
		t.Fatal("9.9.9 应提示有更新")
	}
	if res.URL == "" || res.Notes != "修复若干问题" || len(res.Assets) != 1 {
		t.Fatalf("字段解析不完整：%+v", res)
	}
	if res.Assets[0].URL != "https://example.com/mac.zip" || res.Assets[0].Size != 1024 {
		t.Fatalf("附件解析错误：%+v", res.Assets[0])
	}
}

func TestCheckLatestAtErrors(t *testing.T) {
	t.Run("404", func(t *testing.T) {
		srv := httptest.NewServer(http.NotFoundHandler())
		defer srv.Close()
		if _, err := checkLatestAt(context.Background(), srv.URL); err == nil || !strings.Contains(err.Error(), "404") {
			t.Fatalf("期望 404 可读错误，实际 %v", err)
		}
	})
	t.Run("坏 JSON", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("{not json"))
		}))
		defer srv.Close()
		if _, err := checkLatestAt(context.Background(), srv.URL); err == nil {
			t.Fatal("期望解析错误")
		}
	})
	t.Run("缺少 tag", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"assets":[]}`))
		}))
		defer srv.Close()
		if _, err := checkLatestAt(context.Background(), srv.URL); err == nil || !strings.Contains(err.Error(), "版本号") {
			t.Fatalf("期望 tag 缺失错误，实际 %v", err)
		}
	})
}
