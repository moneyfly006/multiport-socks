package version

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// State 是自动更新流程的状态机取值（前端据此渲染）。
type State string

const (
	StateIdle        State = "idle"        // 尚未检查
	StateChecking    State = "checking"    // 正在检查 / 准备下载
	StateAvailable   State = "available"   // 发现新版本
	StateLatest      State = "latest"      // 已是最新
	StateDownloading State = "downloading" // 正在下载
	StateInstalling  State = "installing"  // 正在安装
	StateDone        State = "done"        // 安装完成，等待重启
	StateError       State = "error"       // 失败（message 为可读原因）
	StateCancelled   State = "cancelled"   // 用户取消
)

// CheckResult 是一次版本检查的结果（字段可直接序列化给前端）。
type CheckResult struct {
	Current     string  `json:"current"`     // 当前版本（无 v 前缀）
	Latest      string  `json:"latest"`      // 最新版本（无 v 前缀）
	HasUpdate   bool    `json:"hasUpdate"`   // 是否有更新
	URL         string  `json:"url"`         // Release 页面
	Notes       string  `json:"notes"`       // Release 说明（markdown 原文）
	PublishedAt string  `json:"publishedAt"` // 发布时间（RFC3339）
	Assets      []Asset `json:"assets"`      // 全部附件
	CheckedAt   int64   `json:"checkedAt"`   // 检查时间（unix 秒）
}

// Status 是更新流程的实时快照（前端轮询 UpdateStatus 获取）。
type Status struct {
	State      State        `json:"state"`
	Progress   float64      `json:"progress"` // 0–100；文件大小未知时为 0
	Message    string       `json:"message"`
	Downloaded int64        `json:"downloaded"`
	Total      int64        `json:"total"`
	Check      *CheckResult `json:"check,omitempty"`
	UpdatedAt  int64        `json:"updatedAt"`
}

// releaseResponse 只解析 GitHub Release 里用到的字段。
type releaseResponse struct {
	TagName     string `json:"tag_name"`
	HTMLURL     string `json:"html_url"`
	Body        string `json:"body"`
	PublishedAt string `json:"published_at"`
	Assets      []struct {
		Name        string `json:"name"`
		URL         string `json:"browser_download_url"`
		Size        int64  `json:"size"`
		ContentType string `json:"content_type"`
		Digest      string `json:"digest"`
	} `json:"assets"`
}

// CheckLatest 请求 GitHub Releases API，返回最新版本信息。
// 网络超时 15s；失败返回可读中文错误，不影响应用主流程。
func CheckLatest(ctx context.Context) (CheckResult, error) {
	return checkLatestFallback(ctx, releasesAPI, tagsAPI, releaseByTagAPI)
}

// checkLatestFallback 先请求 /releases/latest；若 GitHub 把 Release 列表隐藏（404），
// 回退到 /tags 找到最近的版本 tag，再逐个用 /releases/tags/{tag} 取资产。
// 这样即使 Releases 页面不显示（新仓库常见），应用内自动更新仍然可用。
func checkLatestFallback(ctx context.Context, latestEndpoint, tagsEndpoint string, byTag func(string) string) (CheckResult, error) {
	res, err := checkLatestAt(ctx, latestEndpoint)
	if err == nil {
		return res, nil
	}
	if !errors.Is(err, ErrReleaseNotFound) {
		return CheckResult{}, err
	}
	tags, terr := fetchTagNames(ctx, tagsEndpoint)
	if terr != nil {
		return CheckResult{}, fmt.Errorf("%v；回退获取版本标签也失败：%w", err, terr)
	}
	var lastErr error = err
	for _, tag := range tags {
		if !looksLikeVersionTag(tag) {
			continue
		}
		r, e := checkLatestAt(ctx, byTag(tag))
		if e == nil {
			return r, nil
		}
		lastErr = e
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("没有可用的版本标签")
	}
	return CheckResult{}, fmt.Errorf("%v；回退版本标签也未取到 Release：%w", err, lastErr)
}

// fetchTagNames 拉取仓库最近的标签名（用于 Release 列表不可用时的回退）。
func fetchTagNames(ctx context.Context, endpoint string) ([]string, error) {
	reqCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "MultiPortSOCKS/"+Current())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("标签接口返回 HTTP %d", resp.StatusCode)
	}
	var list []struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&list); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		out = append(out, item.Name)
	}
	return out, nil
}

func looksLikeVersionTag(tag string) bool {
	trimmed := strings.TrimPrefix(strings.TrimSpace(tag), "v")
	_, err := parseSemver(trimmed)
	return err == nil
}

// checkLatestAt 与 CheckLatest 相同，但允许注入接口地址（单测用 httptest）。
func checkLatestAt(ctx context.Context, endpoint string) (CheckResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	reqCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		return CheckResult{}, fmt.Errorf("构造检查更新请求失败：%w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "MultiPortSOCKS/"+Current())

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		if errors.Is(reqCtx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
			return CheckResult{}, fmt.Errorf("检查更新超时（%s），请检查网络或代理设置", requestTimeout)
		}
		return CheckResult{}, fmt.Errorf("连接 GitHub 失败：%w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		switch resp.StatusCode {
		case http.StatusNotFound:
			return CheckResult{}, fmt.Errorf("%w：%s/%s 的 Release 列表暂不可用（HTTP 404），将回退到版本标签", ErrReleaseNotFound, RepoOwner, RepoName)
		case http.StatusForbidden, http.StatusTooManyRequests:
			return CheckResult{}, fmt.Errorf("GitHub API 请求受限（HTTP %d），请稍后再试", resp.StatusCode)
		default:
			return CheckResult{}, fmt.Errorf("GitHub Releases 接口返回 HTTP %d", resp.StatusCode)
		}
	}

	var rel releaseResponse
	// 限制读取 1MB，避免异常响应撑爆内存。
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&rel); err != nil {
		return CheckResult{}, fmt.Errorf("解析 GitHub Release 响应失败：%w", err)
	}

	latest := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v"))
	if latest == "" {
		return CheckResult{}, fmt.Errorf("GitHub Release 缺少版本号（tag_name 为空）")
	}
	if _, err := parseSemver(latest); err != nil {
		return CheckResult{}, fmt.Errorf("远端版本号无法解析：%w", err)
	}

	result := CheckResult{
		Current:     Current(),
		Latest:      latest,
		HasUpdate:   IsNewer(Current(), latest),
		URL:         rel.HTMLURL,
		Notes:       rel.Body,
		PublishedAt: rel.PublishedAt,
		CheckedAt:   time.Now().Unix(),
		Assets:      make([]Asset, 0, len(rel.Assets)),
	}
	if result.URL == "" {
		result.URL = releasePage
	}
	for _, a := range rel.Assets {
		result.Assets = append(result.Assets, Asset{
			Name:        a.Name,
			URL:         a.URL,
			Size:        a.Size,
			ContentType: a.ContentType,
			Digest:      a.Digest,
		})
	}
	return result, nil
}

// Manager 管理一次自动更新流程：检查、下载进度、取消、安装后重启。
// 状态通过 Status 轮询获取，可由任意 goroutine 调用。
type Manager struct {
	client *http.Client

	// endpoint 是 Release API 地址；默认 releasesAPI，单测可指向 httptest。
	endpoint string
	// installFn 允许测试替换真正的文件替换步骤（避免在单测里动真实程序）。
	installFn func(ctx context.Context, dir, file string) error

	mu        sync.Mutex
	status    Status
	running   bool
	cancel    context.CancelFunc
	onRestart func()
}

// NewManager 创建更新管理器。
func NewManager() *Manager {
	return &Manager{
		client:   &http.Client{Timeout: downloadTimeout},
		endpoint: releasesAPI,
		status:   Status{State: StateIdle, Message: "尚未检查更新"},
	}
}

// SetRestartFunc 注册安装完成后的重启回调（GUI 里用于退出当前进程）。
func (m *Manager) SetRestartFunc(fn func()) {
	m.mu.Lock()
	m.onRestart = fn
	m.mu.Unlock()
}

// Status 返回当前更新流程快照。
func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := m.status
	if m.status.Check != nil {
		check := *m.status.Check
		out.Check = &check
	}
	return out
}

// Check 立即检查一次更新，并把结果写入状态。
func (m *Manager) Check(ctx context.Context) (CheckResult, error) {
	m.updateStatus(func(s *Status) {
		s.State = StateChecking
		s.Progress = 0
		s.Downloaded = 0
		s.Total = 0
		s.Message = "正在检查更新…"
	})
	result, err := m.checkLatest(ctx)
	if err != nil {
		m.updateStatus(func(s *Status) {
			s.State = StateError
			s.Message = "检查更新失败：" + err.Error()
		})
		return CheckResult{}, err
	}
	m.updateStatus(func(s *Status) {
		s.Check = &result
		if result.HasUpdate {
			s.State = StateAvailable
			s.Message = fmt.Sprintf("发现新版本 v%s（当前 %s）", result.Latest, Display())
		} else {
			s.State = StateLatest
			s.Message = "当前已是最新版本 " + Display()
		}
	})
	return result, nil
}

// Start 异步开始下载并安装最新版本，立即返回；进度通过 Status 轮询，Cancel 可取消。
func (m *Manager) Start(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	m.mu.Lock()
	if m.running {
		m.mu.Unlock()
		return fmt.Errorf("更新已在进行中，请等待完成或先取消")
	}
	runCtx, cancel := context.WithCancel(ctx)
	m.running = true
	m.cancel = cancel
	m.mu.Unlock()

	// 先同步把状态切到非终态，避免前端首个轮询读到上一次的 available 而停止轮询。
	m.updateStatus(func(s *Status) {
		s.State = StateChecking
		s.Progress = 0
		s.Downloaded = 0
		s.Total = 0
		s.Message = "正在准备更新…"
	})

	go func() {
		defer func() {
			m.mu.Lock()
			m.running = false
			m.cancel = nil
			m.mu.Unlock()
		}()
		_ = m.DownloadAndInstall(runCtx)
	}()
	return nil
}

// DownloadAndInstall 同步完成：检查更新 → 下载安装包 → 替换并重启。
// 出错时把可读原因写入 Status.Message，并返回错误。
func (m *Manager) DownloadAndInstall(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	m.updateStatus(func(s *Status) {
		s.State = StateChecking
		s.Progress = 0
		s.Downloaded = 0
		s.Total = 0
		s.Message = "正在检查更新…"
	})

	result, err := m.checkLatest(ctx)
	if err != nil {
		if isCancelled(ctx) {
			m.markCancelled()
			return ctx.Err()
		}
		m.markError("更新失败：" + err.Error())
		return err
	}
	m.updateStatus(func(s *Status) { s.Check = &result })
	if !result.HasUpdate {
		m.updateStatus(func(s *Status) {
			s.State = StateLatest
			s.Message = "当前已是最新版本 " + Display()
		})
		return nil
	}

	asset, err := pickAsset(goruntime.GOOS, goruntime.GOARCH, result.Assets)
	if err != nil {
		m.markError(err.Error())
		return err
	}

	dir, err := os.MkdirTemp("", "mps-update-")
	if err != nil {
		err = fmt.Errorf("创建临时目录失败：%w", err)
		m.markError(err.Error())
		return err
	}

	file, err := m.download(ctx, dir, asset)
	if err != nil {
		if isCancelled(ctx) {
			m.markCancelled()
			return ctx.Err()
		}
		err = fmt.Errorf("下载更新失败：%w", err)
		m.markError(err.Error())
		return err
	}
	if isCancelled(ctx) {
		m.markCancelled()
		return ctx.Err()
	}

	m.updateStatus(func(s *Status) {
		s.State = StateInstalling
		s.Progress = 100
		s.Message = "下载完成，正在安装更新…"
	})
	m.mu.Lock()
	installFn := m.installFn
	m.mu.Unlock()
	if installFn == nil {
		installFn = m.install
	}
	if err := installFn(ctx, dir, file); err != nil {
		if isCancelled(ctx) {
			m.markCancelled()
			return ctx.Err()
		}
		m.markError(err.Error())
		return err
	}
	// 正常情况下 install 内部已把状态置为 done（并注册重启）；注入实现时这里兜底。
	m.updateStatus(func(s *Status) {
		if s.State != StateDone {
			s.State = StateDone
			s.Progress = 100
			s.Message = "更新已完成，重启后生效"
		}
	})
	return nil
}

// checkLatest 使用 Manager 的接口地址检查更新（默认为 GitHub Releases API）。
func (m *Manager) checkLatest(ctx context.Context) (CheckResult, error) {
	m.mu.Lock()
	endpoint := m.endpoint
	m.mu.Unlock()
	if endpoint == "" {
		endpoint = releasesAPI
	}
	return checkLatestAt(ctx, endpoint)
}

// Cancel 取消正在进行的下载/安装。
func (m *Manager) Cancel() error {
	m.mu.Lock()
	running := m.running
	cancel := m.cancel
	m.mu.Unlock()
	if !running || cancel == nil {
		return fmt.Errorf("当前没有正在进行的更新")
	}
	cancel()
	return nil
}

// download 下载附件到临时目录，边下载边上报进度。
func (m *Manager) download(ctx context.Context, dir string, asset Asset) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, asset.URL, nil)
	if err != nil {
		return "", fmt.Errorf("构造下载请求失败：%w", err)
	}
	req.Header.Set("User-Agent", "MultiPortSOCKS/"+Current())
	resp, err := m.client.Do(req)
	if err != nil {
		if isCancelled(ctx) {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("连接下载地址失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("下载返回 HTTP %d", resp.StatusCode)
	}

	total := resp.ContentLength
	if total <= 0 {
		total = asset.Size
	}
	name := sanitizeFileName(asset.Name)
	if name == "" {
		name = "update.bin"
	}
	path := filepath.Join(dir, name)
	out, err := os.Create(path)
	if err != nil {
		return "", fmt.Errorf("创建临时文件失败：%w", err)
	}
	cleanup := func(err error) (string, error) {
		_ = out.Close()
		_ = os.Remove(path)
		return "", err
	}

	buf := make([]byte, 64*1024)
	var written int64
	lastReport := time.Time{}
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, writeErr := out.Write(buf[:n]); writeErr != nil {
				return cleanup(fmt.Errorf("写入临时文件失败：%w", writeErr))
			}
			written += int64(n)
			if time.Since(lastReport) >= 100*time.Millisecond {
				lastReport = time.Now()
				m.reportProgress(written, total, name)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			if isCancelled(ctx) {
				return cleanup(ctx.Err())
			}
			return cleanup(fmt.Errorf("下载中断：%w", readErr))
		}
	}
	m.reportProgress(written, total, name)

	if err := out.Sync(); err != nil {
		return cleanup(fmt.Errorf("写入临时文件失败：%w", err))
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(path)
		return "", fmt.Errorf("写入临时文件失败：%w", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("读取下载文件失败：%w", err)
	}
	// 校验非空与大小：失败时绝不静默继续安装。
	if info.Size() == 0 {
		_ = os.Remove(path)
		return "", fmt.Errorf("下载内容为空，请稍后重试")
	}
	if asset.Size > 0 && info.Size() != asset.Size {
		_ = os.Remove(path)
		return "", fmt.Errorf("下载不完整：期望 %s，实际 %s", humanBytes(asset.Size), humanBytes(info.Size()))
	}
	if total > 0 && info.Size() != total {
		_ = os.Remove(path)
		return "", fmt.Errorf("下载不完整：期望 %s，实际 %s", humanBytes(total), humanBytes(info.Size()))
	}
	if info.Size() < 1024 {
		_ = os.Remove(path)
		return "", fmt.Errorf("下载文件过小（%s），可能不是有效安装包", humanBytes(info.Size()))
	}
	// GitHub 的 asset 带 digest 时必须校验 SHA256，避免 CDN/代理返回错误内容或发布端被替换。
	if asset.Digest != "" {
		if err := verifyDigest(path, asset.Digest); err != nil {
			_ = os.Remove(path)
			return "", err
		}
	}
	return path, nil
}

// reportProgress 更新下载进度状态。
func (m *Manager) reportProgress(written, total int64, name string) {
	progress := 0.0
	message := fmt.Sprintf("正在下载 %s（%s）", name, humanBytes(written))
	if total > 0 {
		progress = math.Min(100, float64(written)/float64(total)*100)
		progress = math.Round(progress*10) / 10
		message = fmt.Sprintf("正在下载 %s（%s / %s）", name, humanBytes(written), humanBytes(total))
	}
	m.updateStatus(func(s *Status) {
		s.State = StateDownloading
		s.Progress = progress
		s.Downloaded = written
		s.Total = total
		s.Message = message
	})
}

// install 按平台把下载的文件安装到当前程序位置，并在成功后触发重启。
func (m *Manager) install(ctx context.Context, dir, file string) error {
	switch goruntime.GOOS {
	case "windows":
		return m.installWindows(dir, file)
	case "darwin":
		return m.installDarwin(ctx, dir, file)
	default:
		return fmt.Errorf("当前平台（%s）暂不支持自动安装，新版本已下载到：%s，请手动替换", goruntime.GOOS, file)
	}
}

// installWindows 下载 .exe（或含 .exe 的 zip），写一个自替换脚本，退出后由脚本替换并重启。
func (m *Manager) installWindows(dir, file string) error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("无法定位当前程序路径：%w", err)
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}

	newExe := file
	if strings.EqualFold(filepath.Ext(file), ".zip") {
		newExe, err = extractExeFromZip(file, dir)
		if err != nil {
			return fmt.Errorf("解压更新包失败：%w。安装包已下载到：%s，请手动替换", err, file)
		}
	}
	if !strings.EqualFold(filepath.Ext(newExe), ".exe") {
		return fmt.Errorf("更新包格式不正确（%s），已下载到：%s，请手动下载 exe 替换", filepath.Base(newExe), file)
	}

	script := filepath.Join(dir, "apply-update.bat")
	content := windowsUpdateScript()
	if err := os.WriteFile(script, []byte(content), 0o700); err != nil {
		return fmt.Errorf("写入更新脚本失败：%w。安装包已下载到：%s", err, newExe)
	}
	// 用 call 执行脚本，避免 Windows 下临时目录含空格时 cmd /C 引号解析问题。
	cmd := exec.Command("cmd", "/C", "call", script)
	cmd.Dir = dir
	// 用环境变量传路径，避免 Windows 下空格/引号转义问题。
	cmd.Env = append(os.Environ(),
		"MPS_UPDATE_TARGET="+exe,
		"MPS_UPDATE_NEW="+newExe,
		"MPS_UPDATE_PID="+fmt.Sprint(os.Getpid()),
	)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动更新脚本失败：%w。安装包已下载到：%s，请手动替换", err, newExe)
	}
	_ = cmd.Process.Release()

	m.updateStatus(func(s *Status) {
		s.State = StateDone
		s.Progress = 100
		s.Message = "更新已就绪：应用将退出，安装脚本会在替换程序后自动重启"
	})
	m.callRestart()
	return nil
}

// windowsUpdateScript 返回自替换批处理脚本内容：
// 等待当前进程退出 → 重命名旧 exe → 复制新 exe → 启动 → 删除旧 exe 与脚本。
func windowsUpdateScript() string {
	return `@echo off
setlocal
set "TARGET=%MPS_UPDATE_TARGET%"
set "NEWFILE=%MPS_UPDATE_NEW%"
set "PID=%MPS_UPDATE_PID%"
if "%TARGET%"=="" exit /b 1
if "%NEWFILE%"=="" exit /b 1

:wait
tasklist /FI "PID eq %PID%" 2>nul | findstr /I "%PID%" >nul
if not errorlevel 1 (
  ping -n 2 127.0.0.1 >nul
  goto wait
)

if exist "%TARGET%.old" del /F /Q "%TARGET%.old" >nul
move /Y "%TARGET%" "%TARGET%.old" >nul
if errorlevel 1 goto restore
copy /Y "%NEWFILE%" "%TARGET%" >nul
if errorlevel 1 goto restore
del /F /Q "%NEWFILE%" >nul
start "" "%TARGET%"
ping -n 4 127.0.0.1 >nul
del /F /Q "%TARGET%.old" >nul
del /F /Q "%~f0" >nul
exit /b 0

:restore
if exist "%TARGET%.old" move /Y "%TARGET%.old" "%TARGET%" >nul
if exist "%TARGET%" start "" "%TARGET%"
del /F /Q "%~f0" >nul
exit /b 1
`
}

// installDarwin 解压 .zip 并用 rsync 覆盖当前 .app，然后延迟启动新实例。
// 无法自动替换时返回可读错误，并明确给出已下载/已解压路径，绝不静默失败。
func (m *Manager) installDarwin(ctx context.Context, dir, file string) error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("无法定位当前程序路径：%w", err)
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	currentApp := appBundlePath(exe)

	ext := strings.ToLower(filepath.Ext(file))
	switch {
	case ext == ".dmg":
		return fmt.Errorf("安装包已下载到：%s。macOS 的 .dmg 需要手动打开并拖入「应用程序」，请手动完成更新", file)
	case ext != ".zip":
		return fmt.Errorf("更新包格式不支持自动安装（%s），已下载到：%s，请手动替换", filepath.Base(file), file)
	}
	if currentApp == "" {
		return fmt.Errorf("当前不是以 .app 方式运行（%s），新版本已下载到：%s，请手动替换", exe, file)
	}

	extractDir := filepath.Join(dir, "extract")
	if err := os.MkdirAll(extractDir, 0o700); err != nil {
		return fmt.Errorf("创建解压目录失败：%w。安装包已下载到：%s", err, file)
	}
	unzipCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if err := unzip(unzipCtx, file, extractDir); err != nil {
		return fmt.Errorf("解压更新包失败：%w。安装包已下载到：%s，请手动替换", err, file)
	}
	newApp, err := findAppBundle(extractDir)
	if err != nil {
		return fmt.Errorf("解压后未找到 .app：%w。安装包已下载到：%s，请手动替换", err, file)
	}
	if err := replaceApp(newApp, currentApp); err != nil {
		return fmt.Errorf("自动替换 .app 失败：%w。新版本已解压到：%s（安装包 %s），请手动替换当前应用", err, newApp, file)
	}

	// 等旧进程真正退出后再启动新实例：固定 sleep 2 会撞上单实例锁，导致新进程直接退出、应用消失。
	startDetached("/bin/sh", "-c", fmt.Sprintf(
		`for i in $(seq 1 120); do if ! kill -0 %d 2>/dev/null; then break; fi; sleep 0.5; done; sleep 0.5; /usr/bin/open -n %q`,
		os.Getpid(), currentApp))

	m.updateStatus(func(s *Status) {
		s.State = StateDone
		s.Progress = 100
		s.Message = "更新完成，应用将自动重启"
	})
	m.callRestart()
	return nil
}

// callRestart 异步触发重启回调（GUI 里会退出进程，由脚本/新实例接管）。
func (m *Manager) callRestart() {
	m.mu.Lock()
	fn := m.onRestart
	m.mu.Unlock()
	if fn != nil {
		go fn()
	}
}

func (m *Manager) markError(message string) {
	m.updateStatus(func(s *Status) {
		s.State = StateError
		s.Progress = 0
		s.Message = message
	})
}

func (m *Manager) markCancelled() {
	m.updateStatus(func(s *Status) {
		s.State = StateCancelled
		s.Message = "更新已取消"
	})
}

// updateStatus 在锁内修改状态，并刷新 UpdatedAt。
func (m *Manager) updateStatus(apply func(*Status)) {
	m.mu.Lock()
	apply(&m.status)
	m.status.UpdatedAt = time.Now().Unix()
	m.mu.Unlock()
}

// isCancelled 判断是否为用户取消（而不是超时或其他错误）。
func isCancelled(ctx context.Context) bool {
	return errors.Is(ctx.Err(), context.Canceled)
}

// sanitizeFileName 只保留文件名本身，避免下载地址里的名字带路径。
func sanitizeFileName(name string) string {
	name = filepath.Base(strings.TrimSpace(name))
	if name == "." || name == ".." || name == string(filepath.Separator) || name == "" {
		return ""
	}
	return name
}

// extractExeFromZip 从 zip 更新包里取出第一个 exe（Windows 备用安装包格式）。
func extractExeFromZip(zipPath, dir string) (string, error) {
	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		return "", err
	}
	defer reader.Close()
	for _, item := range reader.File {
		if item.FileInfo().IsDir() || !strings.EqualFold(filepath.Ext(item.Name), ".exe") {
			continue
		}
		src, err := item.Open()
		if err != nil {
			return "", err
		}
		outPath := filepath.Join(dir, "update-"+filepath.Base(item.Name))
		out, err := os.Create(outPath)
		if err != nil {
			_ = src.Close()
			return "", err
		}
		_, copyErr := io.Copy(out, src)
		closeErr := out.Close()
		_ = src.Close()
		if copyErr != nil {
			_ = os.Remove(outPath)
			return "", copyErr
		}
		if closeErr != nil {
			_ = os.Remove(outPath)
			return "", closeErr
		}
		if info, err := os.Stat(outPath); err != nil || info.Size() == 0 {
			_ = os.Remove(outPath)
			return "", fmt.Errorf("压缩包里的 exe 为空")
		}
		return outPath, nil
	}
	return "", fmt.Errorf("压缩包里没有 .exe")
}

// unzip 解压 zip：优先 ditto（macOS 自带，保留 .app 元数据），失败回退 unzip。
func unzip(ctx context.Context, zipPath, dest string) error {
	var firstErr error
	if _, err := exec.LookPath("ditto"); err == nil {
		cmd := exec.CommandContext(ctx, "ditto", "-x", "-k", zipPath, dest)
		if out, err := cmd.CombinedOutput(); err == nil {
			return nil
		} else {
			firstErr = fmt.Errorf("%v（%s）", err, strings.TrimSpace(string(out)))
		}
	}
	if _, err := exec.LookPath("unzip"); err == nil {
		cmd := exec.CommandContext(ctx, "unzip", "-q", "-o", zipPath, "-d", dest)
		if out, err := cmd.CombinedOutput(); err == nil {
			return nil
		} else if firstErr == nil {
			firstErr = fmt.Errorf("%v（%s）", err, strings.TrimSpace(string(out)))
		}
	}
	if firstErr == nil {
		firstErr = fmt.Errorf("系统缺少 ditto/unzip 命令")
	}
	return firstErr
}

// findAppBundle 在解压目录里定位 .app。
func findAppBundle(root string) (string, error) {
	var found string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		if d.Name() == "__MACOSX" {
			return filepath.SkipDir
		}
		if strings.HasSuffix(d.Name(), ".app") {
			found = path
			return filepath.SkipDir
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if found == "" {
		return "", fmt.Errorf("压缩包内没有 .app 目录")
	}
	return found, nil
}

// replaceApp 用解压出的新 .app 原子替换当前 .app：
// 先 copy 到同级临时目录 → 备份旧 bundle → rename 替换 → 失败回滚。
// 不能直接 rsync --delete 覆盖运行中的 .app（中途失败会把旧应用删坏且无法恢复）。
func replaceApp(src, dst string) error {
	if _, err := exec.LookPath("ditto"); err != nil {
		return fmt.Errorf("系统缺少 ditto 命令")
	}
	stamp := strconv.FormatInt(time.Now().UnixNano(), 10)
	staging := dst + ".new-" + stamp
	backup := dst + ".old-" + stamp
	if out, err := exec.Command("ditto", src, staging).CombinedOutput(); err != nil {
		_ = os.RemoveAll(staging)
		return fmt.Errorf("复制新版本失败：%v（%s）", err, strings.TrimSpace(string(out)))
	}
	if err := os.Rename(dst, backup); err != nil {
		_ = os.RemoveAll(staging)
		return fmt.Errorf("备份旧版本失败：%w", err)
	}
	if err := os.Rename(staging, dst); err != nil {
		_ = os.Rename(backup, dst) // 回滚
		_ = os.RemoveAll(staging)
		return fmt.Errorf("替换应用失败（已回滚）：%w", err)
	}
	_ = os.RemoveAll(backup)
	return nil
}

// appBundlePath 从可执行文件路径向上找到 .app 根目录；非 .app 运行返回空串。
func appBundlePath(exe string) string {
	dir := filepath.Dir(exe)
	for {
		if strings.HasSuffix(dir, ".app") {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// startDetached 启动一个与当前进程解绑的子进程（用于延迟打开新版本）。
func startDetached(name string, args ...string) {
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		return
	}
	_ = cmd.Process.Release()
}
