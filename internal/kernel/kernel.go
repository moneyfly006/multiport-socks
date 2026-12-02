// Package kernel 封装代理内核（内嵌 mihomo）。
package kernel

import (
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"runtime/debug"
	"sync"
	"time"

	"github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/hub"
	"github.com/metacubex/mihomo/hub/executor"
	mlog "github.com/metacubex/mihomo/log"
	"github.com/sirupsen/logrus"
	"gopkg.in/yaml.v3"
)

// Kernel 是内核控制器接口。
type Kernel interface {
	Start(config []byte) error
	Reload(config []byte) error
	Stop() error
	Applied() ([]int, error)
	Version() string
}

// SetLogSink 注册内核日志回调（只转发 WARNING 及以上）。
func SetLogSink(fn func(line string)) {
	logSinkMu.Lock()
	logSink = fn
	logSinkMu.Unlock()
}

var (
	logSink   func(string)
	logSinkMu sync.Mutex

	subscribeOnce sync.Once
)

// NewEmbedded 创建内嵌 mihomo 内核控制器。
func NewEmbedded(homeDir string) Kernel {
	return &embedded{home: homeDir}
}

type embedded struct {
	mu      sync.Mutex
	home    string
	started bool
	ports   []int
}

func (e *embedded) Version() string {
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, d := range bi.Deps {
			if d.Path == "github.com/metacubex/mihomo" {
				return "mihomo " + d.Version
			}
		}
	}
	return "mihomo v1.19.34"
}

func (e *embedded) Start(config []byte) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.started {
		return e.applyLocked(config)
	}
	bumpNoFile()
	if err := os.MkdirAll(e.home, 0o755); err != nil {
		return fmt.Errorf("创建内核目录: %w", err)
	}
	constant.SetHomeDir(e.home)
	logrus.SetOutput(io.Discard)
	subscribeLogs()
	if err := e.applyLocked(config); err != nil {
		return err
	}
	e.started = true
	return nil
}

func (e *embedded) Reload(config []byte) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.started {
		return fmt.Errorf("内核尚未启动")
	}
	return e.applyLocked(config)
}

// applyLocked 解析并应用配置。ApplyConfig 没有 error 返回，靠 Applied 探测兜底。
func (e *embedded) applyLocked(config []byte) error {
	ports, err := listenerPorts(config)
	if err != nil {
		return fmt.Errorf("解析 listener: %w", err)
	}
	cfg, err := executor.ParseWithBytes(config)
	if err != nil {
		return fmt.Errorf("配置校验失败: %w", err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[kernel] apply panic: %v", r)
			}
		}()
		hub.ApplyConfig(cfg)
	}()
	select {
	case <-done:
	case <-time.After(8 * time.Second):
		return fmt.Errorf("应用配置超时")
	}
	e.ports = ports
	return nil
}

func (e *embedded) Stop() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.started {
		return nil
	}
	ports := append([]int(nil), e.ports...)
	// 关键：mihomo 的 executor.Shutdown() 只清理 TUN，不会关闭 listeners。
	// 直接 Shutdown 会让 110 个端口继续被占用（重启时空闲预检会把它们误判为冲突）。
	// 正确做法：先 ApplyConfig 一份「没有任何 listener」的空配置，触发 PatchInboundListeners(empty, dropOld=true) 关闭全部入站。
	if cfg, err := executor.ParseWithBytes([]byte(emptyConfig)); err == nil {
		done := make(chan struct{})
		go func() {
			defer close(done)
			defer func() {
				if r := recover(); r != nil {
					log.Printf("[kernel] stop apply panic: %v", r)
				}
			}()
			hub.ApplyConfig(cfg)
		}()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			log.Printf("[kernel] 关闭 listener 超时")
		}
	}
	executor.Shutdown()
	e.started = false
	e.ports = nil
	waitPortsReleased(ports, 2*time.Second)
	return nil
}

// emptyConfig 用于「停内核前先清空入站」的最小配置。
const emptyConfig = "mixed-port: 0\nport: 0\nsocks-port: 0\nlog-level: silent\n"

// waitPortsReleased 轮询等待端口真正释放（listener 关闭是同步的，这里兜底观测并打日志）。
func waitPortsReleased(ports []int, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for {
		pending := 0
		for _, p := range ports {
			conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", p), 60*time.Millisecond)
			if err == nil {
				_ = conn.Close()
				pending++
			}
		}
		if pending == 0 {
			return
		}
		if time.Now().After(deadline) {
			log.Printf("[kernel] 停止后仍有 %d 个端口在监听", pending)
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// Applied 返回实际在监听的端口（逐个 TCP 探测）。
// 启动/热重载后 listener 可能还在绑定中，对未探测到的端口做几次短重试，
// 避免把"尚未就绪"误判为"端口缺失"（大订阅时尤其明显）。
func (e *embedded) Applied() ([]int, error) {
	e.mu.Lock()
	ports := append([]int(nil), e.ports...)
	e.mu.Unlock()
	live := make(map[int]bool, len(ports))
	probe := func() {
		for _, p := range ports {
			if live[p] {
				continue
			}
			conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", p), 250*time.Millisecond)
			if err != nil {
				continue
			}
			_ = conn.Close()
			live[p] = true
		}
	}
	probe()
	for attempt := 0; attempt < 3 && len(live) < len(ports); attempt++ {
		time.Sleep(120 * time.Millisecond)
		probe()
	}
	out := make([]int, 0, len(live))
	for _, p := range ports {
		if live[p] {
			out = append(out, p)
		}
	}
	return out, nil
}

func subscribeLogs() {
	subscribeOnce.Do(func() {
		sub := mlog.Subscribe()
		go func() {
			for ev := range sub {
				if ev.LogLevel < mlog.WARNING {
					continue
				}
				line := fmt.Sprintf("[内核] %s %s", ev.LogLevel.String(), ev.Payload)
				logSinkMu.Lock()
				fn := logSink
				logSinkMu.Unlock()
				if fn != nil {
					fn(line)
				}
			}
		}()
	})
}

type listenerSpec struct {
	Name   string `yaml:"name"`
	Type   string `yaml:"type"`
	Port   int    `yaml:"port"`
	Listen string `yaml:"listen"`
	Proxy  string `yaml:"proxy"`
}

type miniConfig struct {
	Listeners []listenerSpec `yaml:"listeners"`
}

func listenerPorts(config []byte) ([]int, error) {
	var mc miniConfig
	if err := yaml.Unmarshal(config, &mc); err != nil {
		return nil, err
	}
	ports := make([]int, 0, len(mc.Listeners))
	for _, l := range mc.Listeners {
		if l.Port > 0 {
			ports = append(ports, l.Port)
		}
	}
	if len(ports) == 0 {
		return nil, fmt.Errorf("配置里没有 listener")
	}
	return ports, nil
}
