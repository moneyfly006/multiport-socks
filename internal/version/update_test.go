package version

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestDownloadReportsProgress(t *testing.T) {
	payload := bytes.Repeat([]byte("mps"), 2048)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	m := NewManager()
	dir := t.TempDir()
	path, err := m.download(context.Background(), dir, Asset{
		Name: "multiport-socks-macos-arm64.zip",
		URL:  srv.URL,
		Size: int64(len(payload)),
	})
	if err != nil {
		t.Fatalf("download: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取下载文件: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatal("下载内容与预期不一致")
	}
	status := m.Status()
	if status.State != StateDownloading {
		t.Fatalf("下载后状态应为 downloading，实际 %q", status.State)
	}
	if status.Downloaded != int64(len(payload)) || status.Total != int64(len(payload)) {
		t.Fatalf("进度统计错误：%+v", status)
	}
	if status.Progress != 100 {
		t.Fatalf("进度应为 100，实际 %v", status.Progress)
	}
}

func TestDownloadRejectsIncompleteOrEmpty(t *testing.T) {
	payload := bytes.Repeat([]byte("x"), 2048)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	m := NewManager()
	t.Run("大小不符", func(t *testing.T) {
		_, err := m.download(context.Background(), t.TempDir(), Asset{
			Name: "pkg.zip", URL: srv.URL, Size: int64(len(payload) + 100),
		})
		if err == nil || !strings.Contains(err.Error(), "下载不完整") {
			t.Fatalf("期望下载不完整错误，实际 %v", err)
		}
	})

	empty := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer empty.Close()
	t.Run("空文件", func(t *testing.T) {
		_, err := m.download(context.Background(), t.TempDir(), Asset{Name: "empty.exe", URL: empty.URL})
		if err == nil || !strings.Contains(err.Error(), "为空") {
			t.Fatalf("期望空文件错误，实际 %v", err)
		}
	})

	small := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("tiny"))
	}))
	defer small.Close()
	t.Run("文件过小", func(t *testing.T) {
		_, err := m.download(context.Background(), t.TempDir(), Asset{Name: "tiny.exe", URL: small.URL})
		if err == nil || !strings.Contains(err.Error(), "过小") {
			t.Fatalf("期望文件过小错误，实际 %v", err)
		}
	})
}

func TestDownloadCancelled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1048576")
		w.WriteHeader(http.StatusOK)
		if f, ok := w.(http.Flusher); ok {
			for i := 0; i < 100; i++ {
				_, _ = w.Write(bytes.Repeat([]byte("x"), 1024))
				f.Flush()
			}
		}
	}))
	defer srv.Close()

	m := NewManager()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := m.download(ctx, t.TempDir(), Asset{Name: "pkg.zip", URL: srv.URL})
	if err == nil {
		t.Fatal("取消后 download 应返回错误")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "cancel") {
		t.Fatalf("期望取消错误，实际 %v", err)
	}
}

func TestExtractExeFromZip(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "update.zip")
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	if _, err := zw.Create("docs/readme.txt"); err != nil {
		t.Fatal(err)
	}
	w, err := zw.Create("MultiportSocks.exe")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("fake-exe-content"))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(zipPath, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := extractExeFromZip(zipPath, dir)
	if err != nil {
		t.Fatalf("extractExeFromZip: %v", err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "fake-exe-content" {
		t.Fatalf("解压内容错误：%q", data)
	}
}

func TestFindAppBundleAndAppBundlePath(t *testing.T) {
	root := t.TempDir()
	appDir := filepath.Join(root, "MultiPort SOCKS.app", "Contents", "MacOS")
	if err := os.MkdirAll(appDir, 0o700); err != nil {
		t.Fatal(err)
	}
	found, err := findAppBundle(root)
	if err != nil {
		t.Fatalf("findAppBundle: %v", err)
	}
	if found != filepath.Join(root, "MultiPort SOCKS.app") {
		t.Fatalf("findAppBundle = %q", found)
	}
	if got := appBundlePath(filepath.Join(appDir, "multiport-socks")); got != filepath.Join(root, "MultiPort SOCKS.app") {
		t.Fatalf("appBundlePath = %q", got)
	}
	if got := appBundlePath("/tmp/plain-binary"); got != "" {
		t.Fatalf("非 .app 运行应返回空串，实际 %q", got)
	}
}

func TestSanitizeFileName(t *testing.T) {
	cases := map[string]string{
		"pkg.zip":            "pkg.zip",
		"a/b/evil.exe":       "evil.exe",
		"":                   "",
		"..":                 "",
		"../../etc/passwd":   "passwd",
		"multi port.app.zip": "multi port.app.zip",
	}
	for in, want := range cases {
		if got := sanitizeFileName(in); got != want {
			t.Fatalf("sanitizeFileName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCleanLocalData(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "MultiPortSOCKS")
	if err := os.MkdirAll(filepath.Join(dataDir, "mihomo"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "data.db"), []byte("db"), 0o600); err != nil {
		t.Fatal(err)
	}
	// 自动更新的临时目录也应在清理范围内。
	updateDir, err := os.MkdirTemp("", "mps-update-test-")
	if err != nil {
		t.Fatal(err)
	}
	deleted, err := CleanLocalData(dataDir)
	if err != nil {
		t.Fatalf("CleanLocalData: %v", err)
	}
	if _, err := os.Stat(dataDir); !os.IsNotExist(err) {
		t.Fatalf("数据目录未删除：%v", err)
	}
	if _, err := os.Stat(updateDir); !os.IsNotExist(err) {
		t.Fatalf("更新临时目录未删除：%v", err)
	}
	joined := strings.Join(deleted, "\n")
	if !strings.Contains(joined, dataDir) || !strings.Contains(joined, updateDir) {
		t.Fatalf("返回的已删除路径不完整：%v", deleted)
	}

	if _, err := CleanLocalData(string(filepath.Separator)); err == nil {
		t.Fatal("根目录路径应被拒绝")
	}
}

func TestManagerInitialStatusAndCancel(t *testing.T) {
	m := NewManager()
	if st := m.Status(); st.State != StateIdle || st.Message == "" {
		t.Fatalf("初始状态错误：%+v", st)
	}
	if err := m.Cancel(); err == nil {
		t.Fatal("没有更新任务时 Cancel 应报错")
	}
}

func TestManagerSetRestartFunc(t *testing.T) {
	m := NewManager()
	called := make(chan struct{}, 1)
	m.SetRestartFunc(func() { called <- struct{}{} })
	m.callRestart()
	select {
	case <-called:
	case <-time.After(time.Second):
		t.Fatal("重启回调未触发")
	}
}
