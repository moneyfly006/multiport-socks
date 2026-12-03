package core

import (
	"context"
	"testing"
)

// 出口页删除订阅节点：应隐藏并持久化，刷新后不再出现；手动节点应永久删除。
func TestDeleteNodesHideAndRestore(t *testing.T) {
	c, _, dir := newTestCore(t)
	ctx := context.Background()

	srv := newSubServer(t, vlessLink("sub-a", "198.51.100.50")+"\n"+vlessLink("sub-b", "198.51.100.51"))
	if err := c.AddSubscription("测试订阅", srv.URL, ""); err != nil {
		t.Fatal(err)
	}
	if err := c.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	if err := c.AddNode(trojanLink("手动", "198.51.100.52")); err != nil {
		t.Fatal(err)
	}
	if err := c.Start(ctx); err != nil {
		t.Fatal(err)
	}
	st := c.State()
	if st.NodeCount != 3 || len(st.Ports) != 3 {
		t.Fatalf("初始 nodes=%d ports=%d，期望 3/3", st.NodeCount, len(st.Ports))
	}

	// 找到订阅节点 ID（非手动）
	manualID := c.ManualNodeIDs()[0]
	var subNodeID string
	for _, p := range st.Ports {
		if p.NodeID != manualID {
			subNodeID = p.NodeID
			break
		}
	}
	if subNodeID == "" {
		t.Fatal("找不到订阅节点")
	}

	if err := c.DeleteNodes([]string{subNodeID}); err != nil {
		t.Fatalf("DeleteNodes: %v", err)
	}
	st = c.State()
	if st.NodeCount != 2 || len(st.Ports) != 2 {
		t.Fatalf("删除后 nodes=%d ports=%d，期望 2/2", st.NodeCount, len(st.Ports))
	}
	if st.HiddenCount != 1 {
		t.Fatalf("hiddenCount=%d，期望 1", st.HiddenCount)
	}

	// 刷新订阅：被隐藏的节点不应回来
	if err := c.Refresh(ctx); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if got := c.State().NodeCount; got != 2 {
		t.Fatalf("刷新后被隐藏节点又出现了：nodes=%d，期望 2", got)
	}

	// 重新打开数据库：隐藏记录必须持久化
	c2, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	if got := c2.State().NodeCount; got != 2 {
		t.Fatalf("重开后 nodes=%d，期望 2", got)
	}

	// 恢复隐藏节点
	if err := c.ClearHiddenNodes(); err != nil {
		t.Fatalf("ClearHiddenNodes: %v", err)
	}
	if got := c.State().NodeCount; got != 3 {
		t.Fatalf("恢复后 nodes=%d，期望 3", got)
	}

	// 手动节点：删除后永久消失，且不会进入隐藏列表
	if err := c.DeleteNode(manualID); err != nil {
		t.Fatalf("删除手动节点: %v", err)
	}
	st = c.State()
	if st.NodeCount != 2 || st.HiddenCount != 0 {
		t.Fatalf("删手动节点后 nodes=%d hidden=%d，期望 2/0", st.NodeCount, st.HiddenCount)
	}
}
