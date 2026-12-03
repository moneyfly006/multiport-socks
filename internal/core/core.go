// Package core 是应用编排层：订阅 → 解析 → 国家 → 端口 → 配置 → 内核 → 实测。
package core

import (
	"context"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/moneyfly006/multiport-socks/internal/configgen"
	"github.com/moneyfly006/multiport-socks/internal/kernel"
	"github.com/moneyfly006/multiport-socks/internal/portplan"
	"github.com/moneyfly006/multiport-socks/internal/store"
	"github.com/moneyfly006/multiport-socks/internal/types"
)

const (
	maxPort            = portplan.MaxPortLimit
	maxLogs            = 800
	probeTimeout       = 10 * time.Second
	probeParallel      = 16
	perPortProbeBudget = 10 * time.Second
	probeMaxDuration   = 150 * time.Second
	schedulerTick      = time.Minute
)

// Core 应用核心。
type Core struct {
	homeDir string
	st      store.Store
	k       kernel.Kernel

	// mu 保护应用状态；网络/内核操作在锁内完成时注意不要回调到需要 mu 的地方。
	mu          sync.RWMutex
	nodes       []types.Node    // 订阅节点 + 手动导入节点的合并视图
	manual      []types.Node    // 手动导入的节点（单独持久化，订阅刷新不覆盖）
	hidden      map[string]bool // 用户从出口页删除的节点（持久化，刷新不再出现）
	ports       map[string]int
	settings    types.Settings
	subs        []types.Subscription
	probes      map[int]types.Probe
	running     bool
	probing     bool
	probeAt     int64
	probeGen    int64
	lastErr     string
	lastRefresh time.Time

	// logMu 独立于 mu，内核日志回调可在任意锁区间安全写入。
	logMu sync.Mutex
	logs  []string

	runCtx     context.Context
	runCancel  context.CancelFunc
	schedStop  context.CancelFunc
	schedGuard sync.Mutex
}

// newKernel 创建内核控制器；测试可替换为假内核，避免单测启动真实 mihomo。
var newKernel = kernel.NewEmbedded

// New 初始化核心：打开存储、加载设置/订阅/节点/端口、创建内嵌内核。
func New(homeDir string) (*Core, error) {
	if err := os.MkdirAll(homeDir, 0o700); err != nil {
		return nil, err
	}
	if err := os.Chmod(homeDir, 0o700); err != nil {
		return nil, fmt.Errorf("设置数据目录权限失败: %w", err)
	}
	st, err := store.Open(homeDir + "/data.db")
	if err != nil {
		return nil, fmt.Errorf("打开数据库失败: %w", err)
	}
	c := &Core{
		homeDir:  homeDir,
		st:       st,
		k:        newKernel(homeDir),
		probes:   map[int]types.Probe{},
		ports:    map[string]int{},
		settings: types.DefaultSettings(),
	}
	c.runCtx, c.runCancel = context.WithCancel(context.Background())
	if s, err := st.Settings(); err == nil {
		c.settings = s
	}
	if c.settings.BasePort < portplan.MinPort || c.settings.BasePort > maxPort {
		c.settings.BasePort = portplan.MinPort
	}
	if c.settings.RefreshHours < 0 {
		c.settings.RefreshHours = 6
	}
	if c.settings.ProbeMinutes <= 0 {
		c.settings.ProbeMinutes = 10
	}
	if c.settings.DNSMode != "redir-host" && c.settings.DNSMode != "fake-ip" {
		c.settings.DNSMode = "fake-ip"
	}
	if subs, err := st.Subscriptions(); err == nil {
		c.subs = subs
	}
	if nodes, err := st.ListNodes(); err == nil {
		c.nodes = nodes
	}
	// 手动导入的节点单独加载，与订阅节点合并成运行视图（nodeId→port 持久化不受影响）。
	if manual, err := st.ListManualNodes(); err == nil {
		c.manual = manual
		c.nodes = mergeNodes(c.nodes, c.manual)
	}
	if pm, err := st.GetPortMap(); err == nil && pm != nil {
		c.ports = pm
	}
	c.hidden = make(map[string]bool, 16)
	if ids, err := st.ListHiddenNodeIDs(); err == nil {
		for _, id := range ids {
			c.hidden[id] = true
		}
	}
	if len(c.hidden) > 0 {
		kept := c.nodes[:0]
		for _, n := range c.nodes {
			if !c.hidden[n.ID] {
				kept = append(kept, n)
			}
		}
		c.nodes = kept
	}
	// 内核日志接入应用日志（只转发 WARNING 及以上）。
	kernel.SetLogSink(func(line string) { c.logf("%s", line) })
	c.logf("内核 %s 就绪，已加载 %d 个节点（手动导入 %d 个）/ %d 个订阅 / %d 个端口映射",
		c.k.Version(), len(c.nodes), len(c.manual), len(c.subs), len(c.ports))
	return c, nil
}

// DataDir 返回应用数据目录。
func (c *Core) DataDir() string { return c.homeDir }

// logf 追加一条日志（不调用 c.mu，可在任意锁区间安全调用）。
func (c *Core) logf(format string, args ...any) {
	c.logMu.Lock()
	defer c.logMu.Unlock()
	line := time.Now().Format("15:04:05") + "  " + fmt.Sprintf(format, args...)
	c.logs = append(c.logs, line)
	if len(c.logs) > maxLogs {
		c.logs = c.logs[len(c.logs)-maxLogs:]
	}
}

// Logs 返回日志副本（最新的在最后）。
func (c *Core) Logs() []string {
	c.logMu.Lock()
	defer c.logMu.Unlock()
	out := make([]string, len(c.logs))
	copy(out, c.logs)
	return out
}

// Start 启动内核：无节点时先拉订阅，然后生成配置、启动内核、核对监听端口。
func (c *Core) Start(ctx context.Context) error {
	c.mu.RLock()
	needRefresh := len(c.nodes) == 0 && len(c.subs) > 0
	missingCred := 0
	for _, n := range c.nodes {
		if n.Credential == "" && (n.Protocol == "vless" || n.Protocol == "vmess") {
			missingCred++
		}
	}
	alreadyRunning := c.running
	c.mu.RUnlock()
	if alreadyRunning {
		return nil
	}
	if missingCred > 0 && len(c.subs) > 0 {
		c.logf("发现 %d 个节点缺少凭据（旧库），强制刷新订阅", missingCred)
		needRefresh = true
	}
	if needRefresh {
		if err := c.Refresh(ctx); err != nil {
			return err
		}
	}

	c.mu.Lock()
	if len(c.nodes) == 0 {
		c.mu.Unlock()
		return fmt.Errorf("还没有节点：请先在「订阅」页添加订阅并刷新")
	}
	if c.running {
		c.mu.Unlock()
		return nil
	}
	// 兼容旧数据库里可能残留的坏节点：启动前再校验一次，避免单个坏节点让整份配置失败。
	if valid, skipped := configgen.FilterValidNodes(c.nodes); len(skipped) > 0 {
		for _, msg := range skipped {
			c.logf("已跳过无效节点：%s", msg)
		}
		c.nodes = valid
		_ = c.st.SaveNodes(valid)
	}
	if len(c.nodes) == 0 {
		c.mu.Unlock()
		return fmt.Errorf("没有可用节点：订阅里的节点都被内核判为无效")
	}
	if err := c.assignPortsLocked(); err != nil {
		c.lastErr = err.Error()
		c.mu.Unlock()
		return err
	}
	cfg, err := configgen.Build(c.settings, c.nodes, c.ports)
	if err != nil {
		c.lastErr = "生成配置失败: " + err.Error()
		c.mu.Unlock()
		return err
	}
	started := time.Now()
	if err := c.k.Start(cfg); err != nil {
		c.lastErr = "内核启动失败: " + err.Error()
		c.logf("内核启动失败: %v", err)
		c.mu.Unlock()
		return err
	}
	// mihomo 绑定失败不会让进程退出，只打 error 日志 —— 必须核对实绑端口。
	missing := c.missingPortsLocked()
	if len(missing) > 0 {
		// 只重排实绑失败的端口，其余端口保持不动。
		if changed := c.reassignMissingLocked(missing); changed {
			if cfg2, err2 := configgen.Build(c.settings, c.nodes, c.ports); err2 == nil {
				if err3 := c.k.Reload(cfg2); err3 == nil {
					missing = c.missingPortsLocked()
				}
			}
		}
	}
	c.running = true
	// 重建运行期 context（Stop 时会取消，用于中止探活/定时器）。
	if c.runCancel != nil {
		c.runCancel()
	}
	c.runCtx, c.runCancel = context.WithCancel(context.Background())
	basePort := c.settings.BasePort
	portCount := len(c.ports)
	if len(missing) > 0 {
		c.lastErr = fmt.Sprintf("%d 个端口未能监听（可能被占用），请更换起始端口或检查占用：%v",
			len(missing), headInts(missing, 8))
		c.logf("警告：%d 个端口未监听：%v", len(missing), headInts(missing, 8))
	} else {
		c.lastErr = ""
	}
	c.logf("内核已启动：%d 个 mixed 端口（%d–%d），耗时 %dms",
		portCount, basePort, basePort+portCount-1, time.Since(started).Milliseconds())
	enableProbe := c.settings.EnableProbe
	c.mu.Unlock()

	c.startScheduler()
	if enableProbe {
		_ = c.ProbeAll(ctx)
	}
	return nil
}

// Stop 停止内核与定时任务。
func (c *Core) Stop() error {
	c.stopScheduler()
	c.mu.Lock()
	wasRunning := c.running
	c.running = false
	c.probing = false
	c.probeGen++
	if c.runCancel != nil {
		c.runCancel()
	}
	c.mu.Unlock()
	if !wasRunning {
		return nil
	}
	err := c.k.Stop()
	if err != nil {
		c.logf("停止内核出错: %v", err)
	} else {
		c.logf("内核已停止，端口已释放")
	}
	return err
}

// Close 释放资源。
func (c *Core) Close() {
	_ = c.Stop()
	c.mu.Lock()
	if c.st != nil {
		_ = c.st.Close()
		c.st = nil
	}
	c.mu.Unlock()
}

// startScheduler 启动每分钟一次的定时器：到点刷新订阅 / 出口实测。
func (c *Core) startScheduler() {
	c.schedGuard.Lock()
	defer c.schedGuard.Unlock()
	if c.schedStop != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.schedStop = cancel
	go func() {
		t := time.NewTicker(schedulerTick)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				c.tick()
			}
		}
	}()
}

func (c *Core) stopScheduler() {
	c.schedGuard.Lock()
	defer c.schedGuard.Unlock()
	if c.schedStop != nil {
		c.schedStop()
		c.schedStop = nil
	}
}

// tick 由定时器驱动，判断是否到刷新/实测时间。
func (c *Core) tick() {
	c.mu.RLock()
	running := c.running
	probing := c.probing
	settings := c.settings
	lastRefresh := c.lastRefresh
	probeAt := c.probeAt
	c.mu.RUnlock()
	if !running {
		return
	}
	now := time.Now()
	if settings.RefreshHours > 0 && now.Sub(lastRefresh) >= time.Duration(settings.RefreshHours)*time.Hour {
		c.logf("定时刷新订阅（间隔 %dh）", settings.RefreshHours)
		if err := c.Refresh(context.Background()); err != nil {
			c.logf("定时刷新失败: %v", err)
		}
	}
	if settings.EnableProbe && settings.ProbeMinutes > 0 && !probing {
		last := time.Unix(probeAt, 0)
		if probeAt == 0 || now.Sub(last) >= time.Duration(settings.ProbeMinutes)*time.Minute {
			c.logf("定时出口实测（间隔 %dmin）", settings.ProbeMinutes)
			if err := c.ProbeAll(context.Background()); err != nil {
				c.logf("定时实测失败: %v", err)
			}
		}
	}
}

// headInts 取切片前 n 个元素，便于日志里截断超长列表。
func headInts(in []int, n int) []int {
	if len(in) <= n {
		return in
	}
	return in[:n]
}
