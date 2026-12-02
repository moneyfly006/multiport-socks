package kernel

import (
	"fmt"
	"net"
	"testing"
	"time"
)

func baseConfig(ports ...int) []byte {
	s := "mixed-port: 0\nallow-lan: false\nbind-address: 127.0.0.1\nmode: rule\nlog-level: warning\nipv6: false\n"
	s += "proxies:\n  - {name: t0, type: socks5, server: 127.0.0.1, port: 9}\n"
	s += "listeners:\n"
	for _, p := range ports {
		s += fmt.Sprintf("  - {name: node-%d, type: mixed, listen: 127.0.0.1, port: %d, proxy: t0, udp: true}\n", p, p)
	}
	s += "rules: [\"MATCH,DIRECT\"]\n"
	return []byte(s)
}

func portFree(t *testing.T, port int) bool {
	t.Helper()
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return false
	}
	_ = ln.Close()
	return true
}

func waitPorts(t *testing.T, k Kernel, want int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		got, err := k.Applied()
		if err == nil && len(got) == want {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	got, _ := k.Applied()
	t.Fatalf("期望 %d 个端口在监听，实际 %v", want, got)
}

func TestStartStopStartAndReload(t *testing.T) {
	k := NewEmbedded(t.TempDir())
	defer func() { _ = k.Stop() }()

	if err := k.Start(baseConfig(22001, 22002)); err != nil {
		t.Fatalf("首次启动失败: %v", err)
	}
	waitPorts(t, k, 2)

	// Reload：去掉 22002，只留 22001；旧端口应被释放
	if err := k.Reload(baseConfig(22001)); err != nil {
		t.Fatalf("热重载失败: %v", err)
	}
	waitPorts(t, k, 1)
	if !portFree(t, 22002) {
		t.Fatalf("热重载后 22002 仍被占用")
	}

	// Stop：端口必须全部释放
	if err := k.Stop(); err != nil {
		t.Fatalf("停止失败: %v", err)
	}
	if !portFree(t, 22001) {
		t.Fatalf("停止后 22001 仍被占用")
	}

	// 再次 Start：验证 Stop 之后能重新启动（用户点“停止→启动”的真实路径）
	if err := k.Start(baseConfig(22001, 22002)); err != nil {
		t.Fatalf("停止后再次启动失败: %v", err)
	}
	waitPorts(t, k, 2)
}
