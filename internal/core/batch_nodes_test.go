package core

import (
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
)

// TestAddNodesMultiProtocolMultiFormat 覆盖“一行一个、多协议”和三种整段格式。
func TestAddNodesMultiProtocolMultiFormat(t *testing.T) {
	c, _, dir := newTestCore(t)

	links := strings.Join([]string{
		vlessLink("批量-香港", "hk1.example.com"),
		vmessLink("批量-美国", "us1.example.com"),
		ssLink("批量-日本", "jp1.example.com"),
		trojanLink("批量-新加坡", "sg1.example.com"),
		hysteria2Link("批量-台湾", "tw1.example.com"),
		tuicLink("批量-德国", "de1.example.com"),
	}, "\n")

	res, err := c.AddNodes(links)
	if err != nil {
		t.Fatalf("AddNodes(links): %v", err)
	}
	if res.Imported != 6 || res.Failed != 0 || res.Skipped != 0 {
		t.Fatalf("多协议批量导入结果 = %+v，期望 imported=6 failed=0 skipped=0", res)
	}
	if len(c.State().Ports) != 6 {
		t.Fatalf("端口数 = %d，期望 6", len(c.State().Ports))
	}

	// 重复导入同一批：全部计入 skipped，不再新增端口。
	res2, err := c.AddNodes(links)
	if err != nil {
		t.Fatalf("AddNodes(重复): %v", err)
	}
	if res2.Imported != 0 || res2.Skipped != 6 {
		t.Fatalf("重复导入结果 = %+v，期望 imported=0 skipped=6", res2)
	}

	// base64 整段：两个新节点。
	plain := strings.Join([]string{
		vlessLink("b64-节点A", "b64a.example.com"),
		trojanLink("b64-节点B", "b64b.example.com"),
	}, "\n")
	b64 := base64.StdEncoding.EncodeToString([]byte(plain))
	res3, err := c.AddNodes(b64)
	if err != nil {
		t.Fatalf("AddNodes(base64): %v", err)
	}
	if res3.Imported != 2 {
		t.Fatalf("base64 导入结果 = %+v，期望 imported=2", res3)
	}

	// Clash YAML：一个节点。
	yaml := `proxies:
  - name: YAML-香港节点
    type: ss
    server: yaml1.example.com
    port: 8389
    cipher: aes-256-gcm
    password: yaml-pass
`
	res4, err := c.AddNodes(yaml)
	if err != nil {
		t.Fatalf("AddNodes(clash): %v", err)
	}
	if res4.Imported != 1 {
		t.Fatalf("clash 导入结果 = %+v，期望 imported=1", res4)
	}

	// 重启后手动节点仍在，端口不漂移。
	before := statePorts(c)
	c.Close()
	c2, err := New(dir)
	if err != nil {
		t.Fatalf("restart New: %v", err)
	}
	defer c2.Close()
	after := statePorts(c2)
	if len(before) != len(after) {
		t.Fatalf("重启后端口数 %d → %d", len(before), len(after))
	}
	for id, port := range before {
		if after[id] != port {
			t.Fatalf("重启后 nodeId=%s 端口 %d → %d（发生漂移）", id, port, after[id])
		}
	}
	if len(after) != 9 {
		t.Fatalf("重启后端口数 = %d，期望 9", len(after))
	}
}

// TestAddNodesPartialFailureReportsLine 校验非法行计数与行号级错误、部分成功仍导入。
func TestAddNodesPartialFailureReportsLine(t *testing.T) {
	c, _, _ := newTestCore(t)

	text := strings.Join([]string{
		vlessLink("合法-1", "ok1.example.com"),
		"这不是一条节点链接",
		"vmess://not-a-valid-base64",
		ssLink("合法-2", "ok2.example.com"),
	}, "\n")

	res, err := c.AddNodes(text)
	if err != nil {
		t.Fatalf("AddNodes: %v", err)
	}
	if res.Imported != 2 {
		t.Fatalf("imported = %d，期望 2", res.Imported)
	}
	if res.Failed != 2 {
		t.Fatalf("failed = %d，期望 2（errors=%v）", res.Failed, res.Errors)
	}
	if len(res.Errors) == 0 {
		t.Fatal("期望返回失败原因")
	}
	joined := strings.Join(res.Errors, " | ")
	if !strings.Contains(joined, "第 2 行") || !strings.Contains(joined, "第 3 行") {
		t.Fatalf("错误缺少行号：%s", joined)
	}
}

// TestAddNodesAllInvalidReturnsError 校验全部非法时返回可展示错误而不是静默成功。
func TestAddNodesAllInvalidReturnsError(t *testing.T) {
	c, _, _ := newTestCore(t)
	if _, err := c.AddNodes("garbage-line-1\ngarbage-line-2"); err == nil {
		t.Fatal("全部非法时期望返回错误")
	}
	if _, err := c.AddNodes("   "); err == nil {
		t.Fatal("空内容时期望返回错误")
	}
	// 空白行与注释行不算失败。
	text := "\n# 注释\n" + vlessLink("注释后节点", "ok3.example.com") + "\n\n"
	res, err := c.AddNodes(text)
	if err != nil {
		t.Fatalf("AddNodes(带注释): %v", err)
	}
	if res.Imported != 1 || res.Failed != 0 {
		t.Fatalf("结果 = %+v，期望 imported=1 failed=0", res)
	}
}

// TestAddNodesKeepsManualAfterRefresh 校验批量导入的节点不会被订阅刷新删除。
func TestAddNodesKeepsManualAfterRefresh(t *testing.T) {
	c, _, _ := newTestCore(t)
	sub := newSubServer(t, strings.Join([]string{
		vlessLink("订阅-香港", "subhk.example.com"),
		vlessLink("订阅-日本", "subjp.example.com"),
	}, "\n"))
	if err := c.AddSubscription("测试订阅", sub.URL, ""); err != nil {
		t.Fatalf("AddSubscription: %v", err)
	}
	if err := c.Refresh(t.Context()); err != nil {
		t.Fatalf("Refresh: %v", err)
	}

	res, err := c.AddNodes(strings.Join([]string{
		vmessLink("手动-美国", "manual1.example.com"),
		ssLink("手动-韩国", "manual2.example.com"),
	}, "\n"))
	if err != nil {
		t.Fatalf("AddNodes: %v", err)
	}
	if res.Imported != 2 {
		t.Fatalf("imported = %d，期望 2", res.Imported)
	}
	manualPorts := map[string]int{}
	for _, p := range c.State().Ports {
		if strings.HasPrefix(p.Name, "手动-") {
			manualPorts[p.NodeID] = p.Port
		}
	}
	if len(manualPorts) != 2 {
		t.Fatalf("手动节点端口数 = %d，期望 2", len(manualPorts))
	}

	// 再次刷新订阅：手动节点与端口都必须保留。
	if err := c.Refresh(t.Context()); err != nil {
		t.Fatalf("Refresh(第二次): %v", err)
	}
	after := map[string]int{}
	for _, p := range c.State().Ports {
		if strings.HasPrefix(p.Name, "手动-") {
			after[p.NodeID] = p.Port
		}
	}
	if len(after) != 2 {
		t.Fatalf("刷新订阅后手动节点端口数 = %d，期望 2", len(after))
	}
	for id, port := range manualPorts {
		if after[id] != port {
			t.Fatalf("刷新后手动节点 %s 端口 %d → %d", id, port, after[id])
		}
	}
	if len(c.ManualNodeIDs()) != 2 {
		t.Fatalf("ManualNodeIDs = %v", c.ManualNodeIDs())
	}
	_ = fmt.Sprint()
}
