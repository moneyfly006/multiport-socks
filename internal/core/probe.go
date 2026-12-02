package core

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/moneyfly006/multiport-socks/internal/types"
)

// ProbeAll 异步启动全部端口的出口实测，立即返回。
// 进度通过 State().Probing / State().Ports 轮询观察。
func (c *Core) ProbeAll(ctx context.Context) error {
	c.mu.Lock()
	if !c.running {
		c.mu.Unlock()
		return fmt.Errorf("请先启动内核再实测出口")
	}
	if c.probing {
		c.mu.Unlock()
		return nil
	}
	c.probing = true
	gen := c.probeGen
	ports := make(map[string]int, len(c.ports))
	for id, p := range c.ports {
		ports[id] = p
	}
	runCtx := c.runCtx
	c.mu.Unlock()

	c.logf("开始出口实测：%d 个端口", len(ports))
	go c.runProbe(runCtx, ports, gen)
	return nil
}

// runProbe 并发探测每个端口的真实出口 IP，结果写回状态。
func (c *Core) runProbe(ctx context.Context, ports map[string]int, gen int64) {
	started := time.Now()
	type job struct {
		nodeID string
		port   int
	}
	jobs := make([]job, 0, len(ports))
	for id, p := range ports {
		jobs = append(jobs, job{id, p})
	}
	var okCount int32
	sem := make(chan struct{}, probeParallel)
	var wg sync.WaitGroup
	for _, j := range jobs {
		wg.Add(1)
		go func(j job) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			pr := probePort(ctx, j.port)
			c.mu.Lock()
			if gen != c.probeGen {
				c.mu.Unlock()
				return
			}
			c.probes[j.port] = pr
			for i := range c.nodes {
				if c.nodes[i].ID == j.nodeID {
					c.nodes[i].ExitIP = pr.ExitIP
					c.nodes[i].ExitCountry = pr.ExitCountry
					c.nodes[i].LatencyMs = pr.LatencyMs
					break
				}
			}
			c.mu.Unlock()
			if pr.OK {
				atomic.AddInt32(&okCount, 1)
			}
		}(j)
	}
	// 有界等待：即使个别端口被异常服务卡住（SOCKS5 已加 deadline，这里是兜底），
	// 也不能让 probing 永远为 true，否则之后所有手动/定时实测都会被拒绝。
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(probeMaxDuration):
		c.logf("出口实测超时（%s），提前结束本轮", probeMaxDuration)
	}

	c.mu.Lock()
	total := len(ports)
	if gen == c.probeGen {
		c.probing = false
		c.probeAt = time.Now().Unix()
		c.probes = pruneProbes(c.probes, c.ports)
	}
	c.mu.Unlock()
	c.logf("出口实测完成：%d/%d 在线，耗时 %dms",
		int(atomic.LoadInt32(&okCount)), total, time.Since(started).Milliseconds())
}

// pruneProbes 丢掉已不在端口表里的旧探测结果，避免状态错位。
func pruneProbes(probes map[int]types.Probe, ports map[string]int) map[int]types.Probe {
	live := make(map[int]bool, len(ports))
	for _, p := range ports {
		live[p] = true
	}
	for p := range probes {
		if !live[p] {
			delete(probes, p)
		}
	}
	return probes
}

// probePort 通过本地 mixed 端口（socks5）请求出口信息，返回真实出口 IP/国家/延迟。
// 主源 ipinfo.io，失败回退 Cloudflare trace（双源降低单点误判）。
func probePort(ctx context.Context, port int) types.Probe {
	// 单端口总预算：防止坏节点/异常服务把一整轮实测拖到几分钟。
	ctx, cancel := context.WithTimeout(ctx, perPortProbeBudget)
	defer cancel()
	res := types.Probe{Port: port, At: time.Now().Unix()}
	// 先测纯 TCP 握手延迟（经该节点连一个固定目标），这才是可横向比较的“延迟”；
	// 出口 IP/国家仍需完整 HTTPS 实测，其耗时单独记录为 ProbeMs。
	// 只测 SOCKS5 CONNECT 会被代理的“先回 success 再连上游”优化骗到（恒为 1ms），
	// 必须做一次真实 TLS 往返才是可比较的延迟；TLS 失败再退回 TCP 握手值。
	res.LatencyMs = tlsLatency(ctx, port, probeTCPTarget)
	if res.LatencyMs <= 0 {
		res.LatencyMs = tcpLatency(ctx, port, probeTCPTarget)
	}
	if ip, country, fullMs, err := probeByIPInfo(ctx, port); err == nil {
		res.OK = true
		res.ExitIP = ip
		res.ExitCountry = country
		res.ProbeMs = fullMs
		if res.LatencyMs <= 0 {
			res.LatencyMs = fullMs
		}
		return res
	} else {
		res.Err = "ipinfo: " + err.Error()
	}
	if ip, country, fullMs, err := probeByCloudflare(ctx, port); err == nil {
		res.OK = true
		res.ExitIP = ip
		res.ExitCountry = country
		res.ProbeMs = fullMs
		if res.LatencyMs <= 0 {
			res.LatencyMs = fullMs
		}
		res.Err = ""
		return res
	} else {
		res.Err += "; cloudflare: " + err.Error()
	}
	return res
}

// probeTCPTarget 用于测握手延迟的固定目标：全球 anycast，稳定且不依赖 DNS 解析。
const probeTCPTarget = "1.1.1.1:443"

// tlsLatency 通过本地 mixed 端口对 target 做一次完整 TLS 握手，取两次中较小值。
// 这是“真实可比较”的延迟：TLS 握手必须等上游节点返回数据，能反映节点链路 RTT。
func tlsLatency(ctx context.Context, port int, target string) int {
	cctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	best := 0
	for i := 0; i < 2; i++ {
		start := time.Now()
		conn, err := socks5Dial(cctx, fmt.Sprintf("127.0.0.1:%d", port), target)
		if err != nil {
			continue
		}
		tlsConn, err := tlsHandshake(cctx, conn, "one.one.one.one", true)
		if err != nil {
			_ = conn.Close()
			continue
		}
		ms := int(time.Since(start).Milliseconds())
		_ = tlsConn.Close()
		if ms <= 0 {
			ms = 1
		}
		if best == 0 || ms < best {
			best = ms
		}
	}
	return best
}

// tcpLatency 只测“经本地端口建立到目标的 TCP 连接”耗时（含 SOCKS5 握手）。
// 注意：部分代理会先回 SOCKS5 success 再连上游，这个值可能只有 1ms，仅作兜底。
func tcpLatency(ctx context.Context, port int, target string) int {
	cctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	best := 0
	for i := 0; i < 2; i++ { // 取两次最小值，削弱首次冷启动抖动
		start := time.Now()
		conn, err := socks5Dial(cctx, fmt.Sprintf("127.0.0.1:%d", port), target)
		if err != nil {
			if best > 0 {
				return best
			}
			continue
		}
		ms := int(time.Since(start).Milliseconds())
		_ = conn.Close()
		if ms <= 0 {
			ms = 1
		}
		if best == 0 || ms < best {
			best = ms
		}
	}
	return best
}

func probeByIPInfo(ctx context.Context, port int) (ip, country string, latencyMs int, err error) {
	start := time.Now()
	body, err := httpViaProxy(ctx, port, "ipinfo.io", "/json")
	if err != nil {
		return "", "", 0, err
	}
	var payload struct {
		IP      string `json:"ip"`
		Country string `json:"country"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", "", 0, fmt.Errorf("解析响应失败: %w", err)
	}
	if payload.IP == "" {
		return "", "", 0, fmt.Errorf("响应缺少 ip 字段")
	}
	return payload.IP, strings.ToUpper(payload.Country), int(time.Since(start).Milliseconds()), nil
}

func probeByCloudflare(ctx context.Context, port int) (ip, country string, latencyMs int, err error) {
	start := time.Now()
	body, err := httpViaProxy(ctx, port, "www.cloudflare.com", "/cdn-cgi/trace")
	if err != nil {
		return "", "", 0, err
	}
	var gotIP, gotLoc string
	for _, line := range strings.Split(string(body), "\n") {
		switch {
		case strings.HasPrefix(line, "ip="):
			gotIP = strings.TrimSpace(strings.TrimPrefix(line, "ip="))
		case strings.HasPrefix(line, "loc="):
			gotLoc = strings.TrimSpace(strings.TrimPrefix(line, "loc="))
		}
	}
	if gotIP == "" {
		return "", "", 0, fmt.Errorf("trace 响应缺少 ip")
	}
	return gotIP, strings.ToUpper(gotLoc), int(time.Since(start).Milliseconds()), nil
}

// httpViaProxy 通过本地 socks5 端口对 host 发起一次 HTTP/1.1 GET，返回响应体。
func httpViaProxy(ctx context.Context, port int, host, path string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	conn, err := socks5Dial(ctx, fmt.Sprintf("127.0.0.1:%d", port), host+":443")
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(probeTimeout))

	tlsConn, err := tlsClient(ctx, conn, host)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tlsConn.Close() }()

	req := "GET " + path + " HTTP/1.1\r\n" +
		"Host: " + host + "\r\n" +
		"User-Agent: multiport-socks/0.1\r\n" +
		"Accept: */*\r\n" +
		"Connection: close\r\n\r\n"
	if _, err := tlsConn.Write([]byte(req)); err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(io.LimitReader(tlsConn, 1<<20))
	if err != nil {
		return nil, err
	}
	idx := strings.Index(string(raw), "\r\n\r\n")
	if idx < 0 {
		return nil, fmt.Errorf("响应格式异常")
	}
	return raw[idx+4:], nil
}
