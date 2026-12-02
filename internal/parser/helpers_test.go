package parser

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/moneyfly006/multiport-socks/internal/types"
)

// readTestdata 读取仓库 testdata 目录下的 fixture。
func readTestdata(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", name))
	if err != nil {
		t.Fatalf("读取 testdata/%s 失败: %v", name, err)
	}
	return b
}

// findByName 按节点名查找节点；找不到则让测试失败。
func findByName(t *testing.T, nodes []types.Node, name string) *types.Node {
	t.Helper()
	for i := range nodes {
		if nodes[i].Name == name {
			return &nodes[i]
		}
	}
	t.Fatalf("未找到节点名为 %q 的节点（共 %d 个节点）", name, len(nodes))
	return nil
}

// rawString 断言 Raw[key] 是字符串并返回。
func rawString(t *testing.T, n *types.Node, key string) string {
	t.Helper()
	v, ok := n.Raw[key]
	if !ok {
		t.Fatalf("节点 %q 的 Raw 缺少字段 %q（Raw=%v）", n.Name, key, n.Raw)
	}
	s, ok := v.(string)
	if !ok {
		t.Fatalf("节点 %q 的 Raw[%q] 不是字符串而是 %T(%v)", n.Name, key, v, v)
	}
	return s
}

// rawBool 断言 Raw[key] 是 bool 并返回。
func rawBool(t *testing.T, n *types.Node, key string) bool {
	t.Helper()
	v, ok := n.Raw[key]
	if !ok {
		t.Fatalf("节点 %q 的 Raw 缺少字段 %q（Raw=%v）", n.Name, key, n.Raw)
	}
	b, ok := v.(bool)
	if !ok {
		t.Fatalf("节点 %q 的 Raw[%q] 不是 bool 而是 %T(%v)", n.Name, key, v, v)
	}
	return b
}

// rawInt 断言 Raw[key] 是 int 并返回。
func rawInt(t *testing.T, n *types.Node, key string) int {
	t.Helper()
	v, ok := n.Raw[key]
	if !ok {
		t.Fatalf("节点 %q 的 Raw 缺少字段 %q（Raw=%v）", n.Name, key, n.Raw)
	}
	i, ok := v.(int)
	if !ok {
		t.Fatalf("节点 %q 的 Raw[%q] 不是 int 而是 %T(%v)", n.Name, key, v, v)
	}
	return i
}

// rawStrings 断言 Raw[key] 是 []string 并返回。
func rawStrings(t *testing.T, n *types.Node, key string) []string {
	t.Helper()
	v, ok := n.Raw[key]
	if !ok {
		t.Fatalf("节点 %q 的 Raw 缺少字段 %q（Raw=%v）", n.Name, key, n.Raw)
	}
	list, ok := v.([]string)
	if !ok {
		t.Fatalf("节点 %q 的 Raw[%q] 不是 []string 而是 %T(%v)", n.Name, key, v, v)
	}
	return list
}

// rawOptionalString 返回字符串字段，缺失时返回空串（用于可选字段断言）。
func rawOptionalString(n *types.Node, key string) string {
	if v, ok := n.Raw[key].(string); ok {
		return v
	}
	return ""
}

// nodeNames 返回节点名集合。
func nodeNames(nodes []types.Node) map[string]bool {
	out := make(map[string]bool, len(nodes))
	for _, n := range nodes {
		out[n.Name] = true
	}
	return out
}
