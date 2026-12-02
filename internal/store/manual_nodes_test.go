package store

import (
	"path/filepath"
	"testing"

	"github.com/moneyfly006/multiport-socks/internal/types"
)

func openTestStore(t *testing.T) Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func testNode(id, protocol, server string) types.Node {
	return types.Node{
		ID:         id,
		Name:       "手动-" + id,
		Protocol:   protocol,
		Server:     server,
		Port:       443,
		Credential: "cred-" + id,
		Raw:        map[string]any{"network": "tcp", "security": "tls"},
		Enabled:    true,
		SeenAt:     100,
	}
}

// TestManualNodesPersistence 校验手动节点表：保存/回读（含 Raw+Credential）/整表替换。
func TestManualNodesPersistence(t *testing.T) {
	st := openTestStore(t)
	n1 := testNode("m1", "vless", "198.51.100.1")
	n2 := testNode("m2", "trojan", "198.51.100.2")
	if err := st.SaveManualNodes([]types.Node{n1, n2}); err != nil {
		t.Fatalf("SaveManualNodes: %v", err)
	}
	got, err := st.ListManualNodes()
	if err != nil {
		t.Fatalf("ListManualNodes: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("manual nodes = %d，期望 2", len(got))
	}
	byID := map[string]types.Node{}
	for _, n := range got {
		byID[n.ID] = n
	}
	if byID["m1"].Credential != "cred-m1" {
		t.Errorf("m1 credential = %q", byID["m1"].Credential)
	}
	if byID["m1"].Raw["network"] != "tcp" {
		t.Errorf("m1 raw = %v", byID["m1"].Raw)
	}
	// 整表替换：只保留 m2
	if err := st.SaveManualNodes([]types.Node{n2}); err != nil {
		t.Fatalf("SaveManualNodes(替换): %v", err)
	}
	got, err = st.ListManualNodes()
	if err != nil {
		t.Fatalf("ListManualNodes: %v", err)
	}
	if len(got) != 1 || got[0].ID != "m2" {
		t.Fatalf("替换后 manual nodes = %v", got)
	}
}

// TestSaveNodesKeepsManualNodes 校验订阅节点整表替换不会影响手动节点表。
func TestSaveNodesKeepsManualNodes(t *testing.T) {
	st := openTestStore(t)
	manual := testNode("m1", "vless", "198.51.100.1")
	sub := testNode("s1", "vless", "198.51.100.2")
	if err := st.SaveManualNodes([]types.Node{manual}); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveNodes([]types.Node{sub}); err != nil {
		t.Fatal(err)
	}
	// 订阅刷新到 0 个节点（例如订阅里节点全删了）也不应删手动节点
	if err := st.SaveNodes(nil); err != nil {
		t.Fatal(err)
	}
	manualNodes, err := st.ListManualNodes()
	if err != nil {
		t.Fatal(err)
	}
	if len(manualNodes) != 1 || manualNodes[0].ID != "m1" {
		t.Fatalf("订阅刷新后 manual nodes = %v，期望保留 m1", manualNodes)
	}
	subNodes, err := st.ListNodes()
	if err != nil {
		t.Fatal(err)
	}
	if len(subNodes) != 0 {
		t.Fatalf("订阅节点应为空，实际 %d", len(subNodes))
	}
}

// TestDeletePort 校验端口映射删除（手动节点删除后立即释放端口）。
func TestDeletePort(t *testing.T) {
	st := openTestStore(t)
	if err := st.SavePortMap(map[string]int{"a": 20000, "b": 20001}); err != nil {
		t.Fatal(err)
	}
	if err := st.DeletePort("a"); err != nil {
		t.Fatalf("DeletePort: %v", err)
	}
	pm, err := st.GetPortMap()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := pm["a"]; ok {
		t.Errorf("端口 a 未被删除: %v", pm)
	}
	if pm["b"] != 20001 {
		t.Errorf("b 端口 = %d", pm["b"])
	}
}
