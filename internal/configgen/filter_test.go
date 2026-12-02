package configgen

import (
	"testing"

	"github.com/moneyfly006/multiport-socks/internal/types"
)

// 回归：单个坏节点（Snell 无 version + 默认 udp、SS 未知 cipher、WireGuard 缺 address）
// 不能拖垮整份配置；FilterValidNodes 应剔除坏节点、保留好节点。
func TestFilterValidNodesDropsBadNodes(t *testing.T) {
	good := types.Node{
		ID: "good", Name: "good-vless", Protocol: "vless", Server: "198.51.100.10", Port: 443,
		Credential: "a1b2c3d4-0000-4000-8000-0000000000aa",
		Raw:        map[string]any{"security": "none", "network": "tcp"},
	}
	badSnell := types.Node{ID: "snell", Name: "bad-snell", Protocol: "snell", Server: "198.51.100.11", Port: 443, Raw: map[string]any{}}
	badSS := types.Node{ID: "ss", Name: "bad-ss", Protocol: "ss", Server: "198.51.100.12", Port: 8388, Raw: map[string]any{"method": "rc4", "password": "p"}}

	valid, skipped := FilterValidNodes([]types.Node{good, badSnell, badSS})
	if len(valid) != 1 || valid[0].ID != "good" {
		t.Fatalf("valid = %+v，期望只保留 good", valid)
	}
	if len(skipped) != 2 {
		t.Fatalf("skipped = %v，期望 2 个坏节点", skipped)
	}
}

func TestFilterValidNodesKeepsAllWhenHealthy(t *testing.T) {
	nodes := []types.Node{
		{ID: "a", Name: "a", Protocol: "vless", Server: "198.51.100.1", Port: 443, Credential: "a1b2c3d4-0000-4000-8000-000000000001", Raw: map[string]any{"security": "none", "network": "tcp"}},
		{ID: "b", Name: "b", Protocol: "trojan", Server: "198.51.100.2", Port: 443, Raw: map[string]any{"password": "x"}},
	}
	valid, skipped := FilterValidNodes(nodes)
	if len(skipped) != 0 || len(valid) != 2 {
		t.Fatalf("healthy 节点不应被剔除：valid=%d skipped=%v", len(valid), skipped)
	}
}
