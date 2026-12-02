// mps-cli 是端到端验证工具：不开 GUI，直接跑「订阅 → 解析 → 端口 → 内核 → 出口实测」全链路。
// 用法：go run ./cmd/mps-cli -sub <订阅URL> [-base 20000] [-timeout 180] [-probe]
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/moneyfly006/multiport-socks/internal/core"
	"github.com/moneyfly006/multiport-socks/internal/portplan"
	"github.com/moneyfly006/multiport-socks/internal/types"
)

func main() {
	sub := flag.String("sub", "", "订阅地址（必填）")
	base := flag.Int("base", 20000, "起始端口")
	timeout := flag.Int("timeout", 180, "总超时秒数")
	doProbe := flag.Bool("probe", true, "是否做出口实测")
	restart := flag.Bool("restart", false, "启动后做一次 停止→再启动，验证端口释放与端口不漂移")
	home := flag.String("home", "", "工作目录（默认临时目录）")
	flag.Parse()
	if *sub == "" {
		fmt.Fprintln(os.Stderr, "缺少 -sub 订阅地址")
		os.Exit(2)
	}
	dir := *home
	if dir == "" {
		d, err := os.MkdirTemp("", "mps-cli-")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		defer os.RemoveAll(d)
		dir = d
	} else {
		_ = os.MkdirAll(filepath.Clean(dir), 0o755)
	}

	c, err := core.New(filepath.Join(dir, "appdata"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "init:", err)
		os.Exit(1)
	}
	defer c.Close()

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*timeout)*time.Second)
	defer cancel()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sig
		cancel()
	}()

	if err := c.AddSubscription("test", *sub, ""); err != nil && !strings.Contains(err.Error(), "已存在") {
		fmt.Fprintln(os.Stderr, "add sub:", err)
		os.Exit(1)
	}
	if err := c.UpdateSettings(types.Settings{BasePort: *base, Mode: "node", RefreshHours: 6, EnableProbe: *doProbe, ProbeMinutes: 10, DNSMode: "fake-ip"}); err != nil {
		fmt.Fprintln(os.Stderr, "settings:", err)
		os.Exit(1)
	}

	started := time.Now()
	if err := c.Start(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "start:", err)
		dump(c)
		os.Exit(1)
	}
	startMs := time.Since(started).Milliseconds()
	fmt.Printf("启动成功，耗时 %d ms\n", startMs)

	if *doProbe {
		// Start 内部已异步触发一次实测；若没有则手动触发，然后等实测结束。
		_ = c.ProbeAll(ctx)
		waitProbe(ctx, c)
	}
	st := c.State()
	okCount := 0
	for _, p := range st.Ports {
		if p.State == "online" {
			okCount++
		}
	}
	fmt.Printf("端口 %d 个，在线 %d 个，国家 %d 个\n", st.PortCount, okCount, st.CountryCount)
	for i, p := range st.Ports {
		if i >= 5 {
			break
		}
		fmt.Printf("  %d %s %s %s %s %dms\n", p.Port, p.Flag, p.Country, p.Name, p.ExitIP, p.LatencyMs)
	}
	if st.LastError != "" {
		fmt.Fprintln(os.Stderr, "lastError:", st.LastError)
	}
	fmt.Printf("RESULT ports=%d online=%d countries=%d startMs=%d\n", st.PortCount, okCount, st.CountryCount, startMs)

	// 结果写文件便于脚本断言
	if out := os.Getenv("MPS_RESULT_FILE"); out != "" {
		b, _ := json.MarshalIndent(maskState(st), "", "  ")
		_ = os.WriteFile(out, b, 0o644)
	}

	if *restart {
		before := c.State()
		beforeMap := make(map[string]int, len(before.Ports))
		for _, p := range before.Ports {
			beforeMap[p.NodeID] = p.Port
		}
		t0 := time.Now()
		if err := c.Stop(); err != nil {
			fmt.Fprintln(os.Stderr, "restart stop:", err)
			os.Exit(1)
		}
		released := 0
		for _, p := range before.Ports {
			if portplan.PortAvailable(p.Port) {
				released++
			}
		}
		if err := c.Start(ctx); err != nil {
			fmt.Fprintln(os.Stderr, "restart start:", err)
			os.Exit(1)
		}
		after := c.State()
		same := 0
		for _, p := range after.Ports {
			if got, ok := beforeMap[p.NodeID]; ok && got == p.Port {
				same++
			}
		}
		fmt.Printf("RESTART released=%d/%d samePorts=%d/%d cycleMs=%d\n",
			released, len(before.Ports), same, len(after.Ports), time.Since(t0).Milliseconds())
		if released != len(before.Ports) || same != len(after.Ports) {
			fmt.Fprintln(os.Stderr, "restart: 端口未完全释放或映射漂移")
			_ = c.Stop()
			os.Exit(1)
		}
	}

	_ = c.Stop()
	if okCount == 0 && *doProbe {
		os.Exit(1)
	}
}

// waitProbe 等待异步出口实测结束（ProbeAll 立即返回，结果通过 State 轮询）。
func waitProbe(ctx context.Context, c *core.Core) {
	t := time.NewTicker(250 * time.Millisecond)
	defer t.Stop()
	for c.State().Probing {
		select {
		case <-ctx.Done():
			fmt.Fprintln(os.Stderr, "probe: 等待出口实测超时")
			return
		case <-t.C:
		}
	}
}

func dump(c *core.Core) {
	st := c.State()
	b, _ := json.MarshalIndent(maskState(st), "", "  ")
	fmt.Fprintln(os.Stderr, string(b))
}

// maskState 把订阅 URL 与 lastStatus 中的凭据脱敏，避免 CLI 日志/结果文件泄露 token。
func maskState(st types.AppState) types.AppState {
	subs := make([]types.Subscription, len(st.Subscriptions))
	for i, sub := range st.Subscriptions {
		sub.URL = maskURL(sub.URL)
		sub.LastStatus = maskURLText(sub.LastStatus)
		subs[i] = sub
	}
	st.Subscriptions = subs
	return st
}

func maskURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "***"
	}
	return u.Scheme + "://" + u.Host + "/***"
}

var tokenLikeRe = regexp.MustCompile(`(?i)([?&](?:token|key|auth|passwd|password|secret)=)[^&\s"']*`)

func maskURLText(s string) string {
	s = regexp.MustCompile(`://[^/@\s]+@`).ReplaceAllString(s, "://***@")
	return tokenLikeRe.ReplaceAllString(s, "${1}***")
}
