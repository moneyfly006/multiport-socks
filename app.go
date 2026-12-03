package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"sync"
	"time"

	"github.com/moneyfly006/multiport-socks/internal/core"
	"github.com/moneyfly006/multiport-socks/internal/types"
	"github.com/moneyfly006/multiport-socks/internal/version"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// App 是暴露给前端（window.go.main.App）的 Wails 绑定对象。
// 约定：返回 error 的方法在前端表现为 Promise reject，error 文本直接展示给用户。
type App struct {
	// coreMu 保护 core 指针：清理本地数据后需要在原地重建核心，避免其他绑定调用踩到已关闭的数据库。
	coreMu  sync.RWMutex
	core    *core.Core
	ctx     context.Context
	tray    trayController
	updater *version.Manager
}

// NewApp 初始化应用：数据目录在用户配置目录下的 MultiPortSOCKS。
func NewApp() (*App, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	home := filepath.Join(dir, "MultiPortSOCKS")
	c, err := core.New(home)
	if err != nil {
		return nil, err
	}
	app := &App{
		core:    c,
		ctx:     context.Background(),
		tray:    newTrayController(),
		updater: version.NewManager(),
	}
	// 安装完成后由版本包回调：退出当前进程，由安装脚本（Windows）或延迟启动的新实例（macOS）接管。
	app.updater.SetRestartFunc(func() {
		go func() {
			time.Sleep(800 * time.Millisecond)
			requestQuit(app)
		}()
	})
	return app, nil
}

// currentCore 返回当前核心（调用方已持有读锁或确认无并发清理）。
func (a *App) currentCore() *core.Core {
	return a.core
}

// Startup 由 Wails 在窗口创建后调用。
func (a *App) Startup(ctx context.Context) {
	a.ctx = ctx
	// 启动时异步检查更新：网络失败只记日志，不阻塞窗口与主流程。
	a.autoCheckUpdate()
	a.tray.Start(a)
}

// autoCheckUpdate 后台检查一次 GitHub Releases；发现新版本时把结果写进 UpdateStatus，
// 前端启动后会轮询 UpdateStatus 并弹出更新提示。
func (a *App) autoCheckUpdate() {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		result, err := a.updater.Check(ctx)
		if err != nil {
			log.Printf("启动自动检查更新失败（不影响使用）：%v", err)
			return
		}
		if result.HasUpdate {
			log.Printf("发现新版本 v%s（当前 %s），可在界面中更新", result.Latest, version.Display())
		} else {
			log.Printf("当前已是最新版本 %s", version.Display())
		}
	}()
}

// ShowMainWindow 显示并聚焦主窗口（托盘「显示」、二次启动唤起作用）。
func (a *App) ShowMainWindow() {
	if a.ctx == nil {
		return
	}
	wailsruntime.WindowShow(a.ctx)
	wailsruntime.WindowUnminimise(a.ctx)
}

// QuitApp 立即退出应用（前端「退出应用」按钮 / 菜单调用）。
// 先置退出标记，再走 Wails Quit，避免任何拦截逻辑把退出请求吞掉。
func (a *App) QuitApp() {
	requestQuit(a)
}

// Shutdown 由 Wails 在退出前调用：停止内核并释放端口。
func (a *App) Shutdown(ctx context.Context) {
	a.tray.Stop()
	a.coreMu.RLock()
	c := a.core
	a.coreMu.RUnlock()
	if c != nil {
		c.Close()
	}
}

// GetState 返回完整应用状态（前端每 1s 轮询一次）。
func (a *App) GetState() types.AppState {
	a.coreMu.RLock()
	defer a.coreMu.RUnlock()
	return a.currentCore().State()
}

// GetAppVersion 返回应用版本号（如 0.2.0），供侧边栏与「关于」展示。
func (a *App) GetAppVersion() string {
	return version.Version
}

// Start 启动内嵌 mihomo 内核并开启全部端口。
func (a *App) Start() error {
	a.coreMu.RLock()
	defer a.coreMu.RUnlock()
	err := a.core.Start(a.ctx)
	if err == nil {
		a.tray.Update(true)
	}
	return err
}

// Stop 停止内核并释放全部端口。
func (a *App) Stop() error {
	a.coreMu.RLock()
	defer a.coreMu.RUnlock()
	err := a.core.Stop()
	if err == nil {
		a.tray.Update(false)
	}
	return err
}

// Refresh 拉取全部订阅、解析节点并热重载端口映射。
func (a *App) Refresh() error {
	a.coreMu.RLock()
	defer a.coreMu.RUnlock()
	return a.core.Refresh(a.ctx)
}

// ProbeAll 异步开始全部端口的出口实测，立即返回。
func (a *App) ProbeAll() error {
	a.coreMu.RLock()
	defer a.coreMu.RUnlock()
	return a.core.ProbeAll(a.ctx)
}

// AddSubscription 添加订阅（添加后需调用 Refresh 才会拉取）。
func (a *App) AddSubscription(name, url, ua string) error {
	a.coreMu.RLock()
	defer a.coreMu.RUnlock()
	return a.core.AddSubscription(name, url, ua)
}

// DeleteSubscription 删除订阅。
func (a *App) DeleteSubscription(id string) error {
	a.coreMu.RLock()
	defer a.coreMu.RUnlock()
	return a.core.DeleteSubscription(id)
}

// UpdateSubscription 编辑已有订阅（名称 / URL / UA）。
func (a *App) UpdateSubscription(sub types.Subscription) error {
	a.coreMu.RLock()
	defer a.coreMu.RUnlock()
	return a.core.UpdateSubscription(sub)
}

// AddNode 导入单条分享链接节点（手动节点；订阅刷新不会删除，nodeId→端口稳定，运行中热重载）。
func (a *App) AddNode(link string) error {
	a.coreMu.RLock()
	defer a.coreMu.RUnlock()
	return a.core.AddNode(link)
}

// AddNodes 批量导入节点：多行分享链接（一行一个）、base64、Clash YAML、sing-box JSON。
func (a *App) AddNodes(text string) (types.ImportResult, error) {
	a.coreMu.RLock()
	defer a.coreMu.RUnlock()
	return a.core.AddNodes(text)
}

// DeleteNode 删除手动导入的节点（订阅节点需通过删除订阅处理）。
func (a *App) DeleteNode(nodeID string) error {
	a.coreMu.RLock()
	defer a.coreMu.RUnlock()
	return a.core.DeleteNode(nodeID)
}

// DeleteNodes 批量删除节点（出口页多选删除）：订阅节点会隐藏，手动节点永久删除。
func (a *App) DeleteNodes(ids []string) error {
	a.coreMu.RLock()
	defer a.coreMu.RUnlock()
	return a.core.DeleteNodes(ids)
}

// ClearHiddenNodes 恢复所有被隐藏的节点（重新拉取订阅）。
func (a *App) ClearHiddenNodes() error {
	a.coreMu.RLock()
	defer a.coreMu.RUnlock()
	return a.core.ClearHiddenNodes()
}

// GetManualNodeIDs 返回手动导入节点的 ID 列表（GUI 用来标记/删除手动节点）。
func (a *App) GetManualNodeIDs() []string {
	a.coreMu.RLock()
	defer a.coreMu.RUnlock()
	return a.core.ManualNodeIDs()
}

// UpdateSettings 保存设置；起始端口变化会整段重排并热重载。
func (a *App) UpdateSettings(s types.Settings) error {
	a.coreMu.RLock()
	defer a.coreMu.RUnlock()
	return a.core.UpdateSettings(s)
}

// GetLogs 返回应用日志（最新的在最后）。
func (a *App) GetLogs() []string {
	a.coreMu.RLock()
	defer a.coreMu.RUnlock()
	return a.core.Logs()
}

// OpenDataDir 在系统文件管理器里打开数据目录。
func (a *App) OpenDataDir() error {
	a.coreMu.RLock()
	dir := a.core.DataDir()
	a.coreMu.RUnlock()
	var cmd *exec.Cmd
	switch goruntime.GOOS {
	case "darwin":
		cmd = exec.Command("open", dir)
	case "windows":
		cmd = exec.Command("explorer", dir)
	default:
		cmd = exec.Command("xdg-open", dir)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("打开目录失败: %w", err)
	}
	return nil
}

// GetDataDir 返回数据目录路径（前端展示用）。
func (a *App) GetDataDir() string {
	a.coreMu.RLock()
	defer a.coreMu.RUnlock()
	return a.core.DataDir()
}

// CheckUpdate 立即检查 GitHub Releases 是否有新版本（供点击版本号 /「检查更新」调用）。
func (a *App) CheckUpdate() (version.CheckResult, error) {
	return a.updater.Check(context.Background())
}

// StartUpdate 异步下载并安装最新版本；立即返回，进度通过 UpdateStatus 轮询，可 CancelUpdate 取消。
func (a *App) StartUpdate() error {
	return a.updater.Start(context.Background())
}

// UpdateStatus 返回自动更新流程的当前状态（state / progress / message / check）。
func (a *App) UpdateStatus() version.Status {
	return a.updater.Status()
}

// CancelUpdate 取消正在进行的更新下载/安装。
func (a *App) CancelUpdate() error {
	return a.updater.Cancel()
}

// UninstallData 删除本地数据目录（订阅、节点、端口映射、设置、内核缓存）与更新临时文件，
// 返回已删除的绝对路径。删除后立即重建空核心，应用无需重启即可继续使用。
func (a *App) UninstallData() ([]string, error) {
	a.coreMu.Lock()
	defer a.coreMu.Unlock()

	old := a.core
	if old == nil {
		return nil, fmt.Errorf("本地数据目录尚未初始化")
	}
	dataDir := old.DataDir()
	// 先停内核（释放端口）并关闭数据库，否则 macOS/Windows 上文件可能仍被占用。
	_ = old.Stop()
	old.Close()
	a.tray.Update(false)

	deleted, cleanErr := version.CleanLocalData(dataDir)
	fresh, err := core.New(dataDir)
	if err != nil {
		return deleted, fmt.Errorf("本地数据已删除，但重新初始化失败：%w", err)
	}
	a.core = fresh
	return deleted, cleanErr
}
