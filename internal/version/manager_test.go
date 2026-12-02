package version

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	goruntime "runtime"
	"strings"
	"testing"
)

// updateServer 起一个假的 GitHub Releases：/releases/latest 返回指定 tag 与附件，/asset 返回安装包内容。
func updateServer(t *testing.T, tag string, payload []byte) (*httptest.Server, string) {
	t.Helper()
	var srv *httptest.Server
	assetName := fmt.Sprintf("multiport-socks-%s-%s.zip", goruntime.GOOS, goruntime.GOARCH)
	mux := http.NewServeMux()
	mux.HandleFunc("/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": tag,
			"html_url": "https://github.com/moneyfly006/multiport-socks/releases",
			"body":     "测试更新说明",
			"assets": []map[string]any{{
				"name":                 assetName,
				"browser_download_url": srv.URL + "/asset",
				"size":                 len(payload),
				"content_type":         "application/zip",
			}},
		})
	})
	mux.HandleFunc("/asset", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", fmt.Sprint(len(payload)))
		_, _ = w.Write(payload)
	})
	srv = httptest.NewServer(mux)
	return srv, assetName
}

func TestManagerDownloadAndInstallSucceeds(t *testing.T) {
	payload := bytes.Repeat([]byte("p"), 4096)
	srv, assetName := updateServer(t, "v9.9.9", payload)
	defer srv.Close()

	m := NewManager()
	m.endpoint = srv.URL + "/releases/latest"
	var installed string
	m.installFn = func(ctx context.Context, dir, file string) error {
		if filepathBase(file) != assetName {
			return fmt.Errorf("安装文件名错误：%s", file)
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		if !bytes.Equal(data, payload) {
			return fmt.Errorf("安装包内容与下载内容不一致")
		}
		installed = file
		return nil
	}

	if err := m.DownloadAndInstall(context.Background()); err != nil {
		t.Fatalf("DownloadAndInstall: %v", err)
	}
	if installed == "" {
		t.Fatal("安装步骤未被调用")
	}
	status := m.Status()
	if status.State != StateDone {
		t.Fatalf("状态应为 done，实际 %+v", status)
	}
	if status.Check == nil || status.Check.Latest != "9.9.9" || !status.Check.HasUpdate {
		t.Fatalf("检查结果未写入状态：%+v", status.Check)
	}
}

func TestManagerDownloadAndInstallNoUpdate(t *testing.T) {
	srv, _ := updateServer(t, "v0.0.1", []byte("old"))
	defer srv.Close()

	m := NewManager()
	m.endpoint = srv.URL + "/releases/latest"
	m.installFn = func(context.Context, string, string) error {
		t.Fatal("已是最新版本时不应进入安装步骤")
		return nil
	}
	if err := m.DownloadAndInstall(context.Background()); err != nil {
		t.Fatalf("DownloadAndInstall: %v", err)
	}
	if status := m.Status(); status.State != StateLatest {
		t.Fatalf("状态应为 latest，实际 %+v", status)
	}
}

func TestManagerDownloadAndInstallInstallFailure(t *testing.T) {
	payload := bytes.Repeat([]byte("p"), 4096)
	srv, _ := updateServer(t, "v9.9.9", payload)
	defer srv.Close()

	m := NewManager()
	m.endpoint = srv.URL + "/releases/latest"
	m.installFn = func(_ context.Context, _ string, file string) error {
		return fmt.Errorf("自动替换失败：权限不足。新版本已下载到：%s，请手动替换", file)
	}
	err := m.DownloadAndInstall(context.Background())
	if err == nil {
		t.Fatal("安装失败应返回错误")
	}
	status := m.Status()
	if status.State != StateError {
		t.Fatalf("状态应为 error，实际 %+v", status)
	}
	if !strings.Contains(status.Message, "已下载到") || !strings.Contains(status.Message, "手动替换") {
		t.Fatalf("错误信息应包含安装包路径与手动替换提示，实际：%s", status.Message)
	}
}

func TestManagerDownloadAndInstallUnsupportedAsset(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tag_name":"v9.9.9","assets":[{"name":"readme.txt","browser_download_url":"https://example.com/readme.txt","size":10}]}`))
	}))
	defer srv.Close()

	m := NewManager()
	m.endpoint = srv.URL
	err := m.DownloadAndInstall(context.Background())
	if err == nil {
		t.Fatal("没有匹配当前平台的附件时应报错")
	}
	if !strings.Contains(err.Error(), "手动下载") {
		t.Fatalf("错误信息应引导手动下载，实际：%v", err)
	}
	if status := m.Status(); status.State != StateError {
		t.Fatalf("状态应为 error，实际 %+v", status)
	}
}

func TestManagerStartPreventsConcurrentRuns(t *testing.T) {
	m := NewManager()
	m.running = true
	if err := m.Start(context.Background()); err == nil || !strings.Contains(err.Error(), "进行中") {
		t.Fatalf("并发启动应被拒绝，实际 %v", err)
	}
	m.running = false
}

// filepathBase 是 filepath.Base 的小包装，避免测试文件额外 import。
func filepathBase(p string) string {
	if i := strings.LastIndexAny(p, `/\`); i >= 0 {
		return p[i+1:]
	}
	return p
}
