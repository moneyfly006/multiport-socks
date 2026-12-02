package version

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// 回归：GitHub 隐藏 Release 列表（/releases/latest 404）时，应回退到 tags + /releases/tags/{tag}。
func TestCheckLatestFallbackViaTags(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/latest", func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	})
	mux.HandleFunc("/tags", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]string{{"name": "v0.9.9"}})
	})
	mux.HandleFunc("/releases/tags/v0.9.9", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v0.9.9",
			"html_url": "https://example.com/releases/tag/v0.9.9",
			"assets": []map[string]any{{
				"name": "multiport-socks-macos-arm64.zip", "url": "https://example.com/asset",
				"size": 1024, "content_type": "application/zip",
			}},
		})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	res, err := checkLatestFallback(context.Background(), srv.URL+"/latest", srv.URL+"/tags", func(tag string) string {
		return srv.URL + "/releases/tags/" + tag
	})
	if err != nil {
		t.Fatalf("回退失败: %v", err)
	}
	if res.Latest != "0.9.9" {
		t.Fatalf("Latest = %q，期望 0.9.9", res.Latest)
	}
}
