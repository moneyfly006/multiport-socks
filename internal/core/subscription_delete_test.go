package core

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// 删除订阅必须同时删除它来源的节点和端口，但保留手动节点。
func TestDeleteSubscriptionRemovesItsNodes(t *testing.T) {
	c, _, dir := newTestCore(t)
	ctx := context.Background()

	srv := newSubServer(t, vlessLink("sub-a", "198.51.100.20")+"\n"+vlessLink("sub-b", "198.51.100.21"))
	if err := c.AddSubscription("测试订阅", srv.URL, ""); err != nil {
		t.Fatalf("AddSubscription: %v", err)
	}
	if err := c.Refresh(ctx); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if err := c.AddNode(trojanLink("手动节点", "198.51.100.30")); err != nil {
		t.Fatalf("AddNode: %v", err)
	}
	if err := c.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if st := c.State(); st.NodeCount != 3 || st.PortCount != 3 {
		t.Fatalf("删除前 nodes=%d ports=%d，期望 3/3", st.NodeCount, st.PortCount)
	}

	subID := c.State().Subscriptions[0].ID
	if err := c.DeleteSubscription(subID); err != nil {
		t.Fatalf("DeleteSubscription: %v", err)
	}
	st := c.State()
	if st.NodeCount != 1 || len(st.Ports) != 1 {
		t.Fatalf("删除订阅后 nodes=%d ports=%d，期望只剩手动节点 1/1", st.NodeCount, len(st.Ports))
	}
	if len(c.ManualNodeIDs()) != 1 {
		t.Fatalf("手动节点丢失：%v", c.ManualNodeIDs())
	}

	// 重新打开数据库：订阅节点与端口行必须已经持久化删除。
	c2, err := New(dir)
	if err != nil {
		t.Fatalf("重开 Core: %v", err)
	}
	defer c2.Close()
	st2 := c2.State()
	if st2.NodeCount != 1 || len(st2.Ports) != 1 {
		t.Fatalf("持久化后 nodes=%d ports=%d，期望 1/1", st2.NodeCount, len(st2.Ports))
	}
}

// 订阅临时失败时应保留该订阅上次成功拉取的节点，端口不漂移。
func TestPartialSubFailureRetainsNodes(t *testing.T) {
	c, _, _ := newTestCore(t)
	ctx := context.Background()

	var failA atomic.Bool
	srvA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if failA.Load() {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte(vlessLink("a-node", "198.51.100.40")))
	}))
	defer srvA.Close()
	srvB := newSubServer(t, vlessLink("b-node", "198.51.100.41"))

	if err := c.AddSubscription("A", srvA.URL, ""); err != nil {
		t.Fatal(err)
	}
	if err := c.AddSubscription("B", srvB.URL, ""); err != nil {
		t.Fatal(err)
	}
	if err := c.Refresh(ctx); err != nil {
		t.Fatalf("首次 Refresh: %v", err)
	}
	before := statePorts(c)
	if len(before) != 2 {
		t.Fatalf("首次刷新 ports=%d，期望 2", len(before))
	}

	failA.Store(true)
	if err := c.Refresh(ctx); err != nil {
		t.Fatalf("部分订阅失败不应整体报错: %v", err)
	}
	after := statePorts(c)
	if len(after) != 2 {
		t.Fatalf("部分订阅失败后 ports=%d，期望保留 2 个（A 走缓存）", len(after))
	}
	for id, p := range before {
		if after[id] != p {
			t.Fatalf("订阅失败导致端口漂移：%d → %d", p, after[id])
		}
	}
	foundErr := false
	for _, s := range c.State().Subscriptions {
		if s.Name == "A" && len(s.LastStatus) > 0 && s.LastStatus != "ok" {
			foundErr = true
		}
	}
	if !foundErr {
		t.Fatal("失败的订阅应标记 error 状态")
	}
}
