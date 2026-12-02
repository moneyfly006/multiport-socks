package core

import (
	"net"
	"strings"
	"testing"
)

// 回归：端口 bind 失败后的重排必须真的换到新端口（原实现会"改到自己"）。
func TestReassignMissingMovesToNextPort(t *testing.T) {
	c, _, _ := newTestCore(t)

	// 占住 41001，模拟外部进程占用。
	ln, err := net.Listen("tcp", "127.0.0.1:41001")
	if err != nil {
		t.Skipf("41001 已被占用，跳过: %v", err)
	}
	defer ln.Close()

	c.mu.Lock()
	c.ports = map[string]int{"node-a": 41000, "node-b": 41001}
	changed := c.reassignMissingLocked([]int{41000})
	ports := map[string]int{"node-a": c.ports["node-a"], "node-b": c.ports["node-b"]}
	c.mu.Unlock()

	if !changed {
		t.Fatal("reassignMissingLocked 应返回 changed=true")
	}
	if ports["node-a"] == 41000 {
		t.Fatalf("端口没有真正换掉：node-a 仍是 %d", ports["node-a"])
	}
	if ports["node-a"] == ports["node-b"] {
		t.Fatalf("端口冲突：node-a 与 node-b 都是 %d", ports["node-a"])
	}
}

// 回归：订阅错误文本必须脱敏 token/userinfo（原实现用与原始 URL 全等匹配，Go 会脱敏密码导致失配）。
func TestSanitizeSubError(t *testing.T) {
	in := `Get "http://user:***@127.0.0.1:1/sub?token=SECRET123&key=abc": dial tcp 127.0.0.1:1: connect: connection refused`
	out := sanitizeSubError(in)
	for _, leak := range []string{"SECRET123", "key=abc", "user:"} {
		if strings.Contains(out, leak) {
			t.Fatalf("脱敏失败，仍包含 %q：%s", leak, out)
		}
	}
	if !strings.Contains(out, "token=***") {
		t.Fatalf("token 应被替换为 ***：%s", out)
	}
}
