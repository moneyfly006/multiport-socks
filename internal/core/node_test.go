package core

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/moneyfly006/multiport-socks/internal/kernel"
	"github.com/moneyfly006/multiport-socks/internal/types"
)

// ---------------------------------------------------------------------------
// 测试基础设施：假内核（不启动真实 mihomo）+ 临时 home + 本地订阅服务器
// ---------------------------------------------------------------------------

const testUUID = "a1b2c3d4-0000-4000-8000-000000000001"

type fakeKernel struct {
	mu      sync.Mutex
	started bool
	ports   []int
	starts  int
	reloads int
	stops   int
}

func (f *fakeKernel) Start(cfg []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	ports, err := testConfigPorts(cfg)
	if err != nil {
		return err
	}
	f.started = true
	f.starts++
	f.ports = ports
	return nil
}

func (f *fakeKernel) Reload(cfg []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.started {
		return fmt.Errorf("fake kernel: not started")
	}
	ports, err := testConfigPorts(cfg)
	if err != nil {
		return err
	}
	f.reloads++
	f.ports = ports
	return nil
}

func (f *fakeKernel) Stop() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.started = false
	f.stops++
	f.ports = nil
	return nil
}

func (f *fakeKernel) Applied() ([]int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]int(nil), f.ports...), nil
}

func (f *fakeKernel) Version() string { return "fake-mihomo(test)" }

func (f *fakeKernel) snapshot() (ports []int, starts, reloads, stops int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]int(nil), f.ports...), f.starts, f.reloads, f.stops
}

// testConfigPorts 从 configgen 生成的配置里解析 listener 端口。
func testConfigPorts(cfg []byte) ([]int, error) {
	var mc struct {
		Listeners []struct {
			Port int `yaml:"port"`
		} `yaml:"listeners"`
	}
	if err := yaml.Unmarshal(cfg, &mc); err != nil {
		return nil, fmt.Errorf("fake kernel: parse config: %w", err)
	}
	ports := make([]int, 0, len(mc.Listeners))
	for _, l := range mc.Listeners {
		if l.Port > 0 {
			ports = append(ports, l.Port)
		}
	}
	if len(ports) == 0 {
		return nil, fmt.Errorf("fake kernel: 配置里没有 listener")
	}
	return ports, nil
}

// newTestCore 创建使用假内核的 Core（临时目录；关闭探活与定时刷新）。
func newTestCore(t *testing.T) (*Core, *fakeKernel, string) {
	t.Helper()
	fk := &fakeKernel{}
	oldFactory := newKernel
	newKernel = func(string) kernel.Kernel { return fk }
	t.Cleanup(func() { newKernel = oldFactory })

	dir := t.TempDir()
	c, err := New(dir)
	if err != nil {
		t.Fatalf("core.New: %v", err)
	}
	t.Cleanup(func() { c.Close() })

	s := types.DefaultSettings()
	s.BasePort = 41000 // 测试用端口段，避开默认 20000 与其他测试
	s.EnableProbe = false
	s.RefreshHours = 6
	if err := c.UpdateSettings(s); err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}
	return c, fk, dir
}

func newSubServer(t *testing.T, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func statePorts(c *Core) map[string]int {
	out := map[string]int{}
	for _, p := range c.State().Ports {
		out[p.NodeID] = p.Port
	}
	return out
}

func findNodeByServer(t *testing.T, c *Core, server string) types.Node {
	t.Helper()
	c.mu.RLock()
	defer c.mu.RUnlock()
	for _, n := range c.nodes {
		if n.Server == server {
			return n
		}
	}
	t.Fatalf("未找到 server=%s 的节点", server)
	return types.Node{}
}

// ---------------------------------------------------------------------------
// 分享链接构造函数
// ---------------------------------------------------------------------------

func escName(s string) string { return url.PathEscape(s) }

func vlessLink(name, server string) string {
	return fmt.Sprintf("vless://%s@%s:443?encryption=none&type=tcp&security=none#%s",
		testUUID, server, escName(name))
}

func vmessLink(name, server string) string {
	m := map[string]string{
		"v": "2", "ps": name, "add": server, "port": "443",
		"id": "33333333-3333-4333-8333-333333333333", "aid": "0", "scy": "auto",
		"net": "ws", "type": "none", "host": server, "path": "/ws", "tls": "tls", "sni": server,
	}
	body, _ := json.Marshal(m)
	return "vmess://" + base64.StdEncoding.EncodeToString(body)
}

func ssLink(name, server string) string {
	userinfo := base64.RawURLEncoding.EncodeToString([]byte("aes-256-gcm:ss-pass-" + server))
	return fmt.Sprintf("ss://%s@%s:8388#%s", userinfo, server, escName(name))
}

func trojanLink(name, server string) string {
	return fmt.Sprintf("trojan://trojan-pass-%s@%s:443?sni=%s#%s", server, server, server, escName(name))
}

func hysteria2Link(name, server string) string {
	return fmt.Sprintf("hysteria2://hy2-pass-%s@%s:8443?sni=%s#%s", server, server, server, escName(name))
}

func tuicLink(name, server string) string {
	return fmt.Sprintf("tuic://%s:tuic-pass-%s@%s:443?sni=%s#%s", testUUID, server, server, server, escName(name))
}

// ---------------------------------------------------------------------------
// 用例
// ---------------------------------------------------------------------------

// TestAddNodePersistsAndStablePort 校验单节点导入的持久化与 nodeId→port 稳定。
func TestAddNodePersistsAndStablePort(t *testing.T) {
	c, _, dir := newTestCore(t)
	if err := c.AddNode(vlessLink("手动-香港1", "198.51.100.10")); err != nil {
		t.Fatalf("AddNode: %v", err)
	}
	st := c.State()
	if st.NodeCount != 1 || st.PortCount != 1 {
		t.Fatalf("nodes=%d ports=%d，期望 1/1", st.NodeCount, st.PortCount)
	}
	nodeID, port := st.Ports[0].NodeID, st.Ports[0].Port
	if st.Ports[0].Protocol != "vless" {
		t.Errorf("protocol = %q", st.Ports[0].Protocol)
	}
	if c.ManualNodeIDs()[0] != nodeID {
		t.Errorf("ManualNodeIDs = %v，期望包含 %s", c.ManualNodeIDs(), nodeID)
	}

	// 模拟应用重启：同一 home 重新打开，节点/端口必须保持
	c.Close()
	c2, err := New(dir)
	if err != nil {
		t.Fatalf("重新打开 Core: %v", err)
	}
	t.Cleanup(func() { c2.Close() })
	st2 := c2.State()
	if st2.NodeCount != 1 || st2.PortCount != 1 {
		t.Fatalf("重启后 nodes=%d ports=%d", st2.NodeCount, st2.PortCount)
	}
	if st2.Ports[0].NodeID != nodeID || st2.Ports[0].Port != port {
		t.Fatalf("重启后 nodeId/port 漂移：%s/%d → %s/%d",
			nodeID, port, st2.Ports[0].NodeID, st2.Ports[0].Port)
	}
}

// TestManualNodeSurvivesRefresh 校验订阅刷新不会删除手动节点，且端口/订阅节点都不受影响。
func TestManualNodeSurvivesRefresh(t *testing.T) {
	c, _, dir := newTestCore(t)
	ctx := context.Background()

	srv := newSubServer(t, vlessLink("sub-a", "198.51.100.20")+"\n"+vlessLink("sub-b", "198.51.100.21"))
	if err := c.AddSubscription("测试订阅", srv.URL, ""); err != nil {
		t.Fatalf("AddSubscription: %v", err)
	}
	if err := c.Refresh(ctx); err != nil {
		t.Fatalf("首次 Refresh: %v", err)
	}
	st := c.State()
	if st.NodeCount != 2 || st.PortCount != 2 {
		t.Fatalf("订阅刷新后 nodes=%d ports=%d，期望 2/2", st.NodeCount, st.PortCount)
	}
	subPorts := statePorts(c)

	if err := c.AddNode(trojanLink("手动-trojan", "198.51.100.30")); err != nil {
		t.Fatalf("AddNode: %v", err)
	}
	manualIDs := c.ManualNodeIDs()
	if len(manualIDs) != 1 {
		t.Fatalf("ManualNodeIDs = %v", manualIDs)
	}
	manualID := manualIDs[0]
	manualPort := statePorts(c)[manualID]
	if manualPort == 0 {
		t.Fatal("手动节点没有端口")
	}
	if len(statePorts(c)) != 3 {
		t.Fatalf("导入后 ports=%d，期望 3", len(statePorts(c)))
	}

	// 再次刷新订阅：手动节点必须还在，端口不变；订阅节点端口也不变
	if err := c.Refresh(ctx); err != nil {
		t.Fatalf("再次 Refresh: %v", err)
	}
	st = c.State()
	if st.NodeCount != 3 {
		t.Fatalf("刷新后 nodes=%d，期望 3（手动节点被删？）", st.NodeCount)
	}
	portsAfter := statePorts(c)
	if portsAfter[manualID] != manualPort {
		t.Fatalf("手动节点端口漂移：%d → %d", manualPort, portsAfter[manualID])
	}
	for id, p := range subPorts {
		if portsAfter[id] != p {
			t.Fatalf("订阅节点 %s 端口漂移：%d → %d", id, p, portsAfter[id])
		}
	}

	// 持久化隔离：订阅表 2 个、手动表 1 个
	if n, err := c.st.ListNodes(); err != nil || len(n) != 2 {
		t.Fatalf("订阅节点表 = %d (%v)，期望 2", len(n), err)
	}
	if n, err := c.st.ListManualNodes(); err != nil || len(n) != 1 {
		t.Fatalf("手动节点表 = %d (%v)，期望 1", len(n), err)
	}

	// 重复导入（同一链接）应报错
	if err := c.AddNode(trojanLink("手动-trojan", "198.51.100.30")); err == nil {
		t.Error("重复导入手动节点应报错")
	}
	// 导入订阅里已有的节点也应报错（同 server/port/uuid 指纹相同）
	if err := c.AddNode(vlessLink("dup-sub-a", "198.51.100.20")); err == nil {
		t.Error("导入订阅中已存在的节点应报错")
	}

	// 出口页现在允许删除订阅节点：效果是隐藏（刷新不再出现），其它节点不受影响。
	var subID string
	for id := range subPorts {
		subID = id
		break
	}
	if err := c.DeleteNode(subID); err != nil {
		t.Fatalf("删除订阅节点（隐藏）应成功: %v", err)
	}
	st = c.State()
	if st.NodeCount != 2 || st.PortCount != 2 || st.HiddenCount != 1 {
		t.Fatalf("隐藏一个订阅节点后 nodes=%d ports=%d hidden=%d，期望 2/2/1", st.NodeCount, st.PortCount, st.HiddenCount)
	}
	if _, ok := statePorts(c)[subID]; ok {
		t.Error("被隐藏节点的端口映射未删除")
	}

	// 删除手动节点：节点与其端口立即释放，订阅节点保留
	if err := c.DeleteNode(manualID); err != nil {
		t.Fatalf("DeleteNode: %v", err)
	}
	st = c.State()
	if st.NodeCount != 1 || st.PortCount != 1 {
		t.Fatalf("删除手动节点后 nodes=%d ports=%d，期望 1/1", st.NodeCount, st.PortCount)
	}
	if _, ok := statePorts(c)[manualID]; ok {
		t.Error("手动节点的端口映射未删除")
	}
	if len(c.ManualNodeIDs()) != 0 {
		t.Errorf("ManualNodeIDs 应为空，实际 %v", c.ManualNodeIDs())
	}
	if n, _ := c.st.ListManualNodes(); len(n) != 0 {
		t.Errorf("手动节点表应为空，实际 %d", len(n))
	}

	// 重启后只剩订阅节点
	c.Close()
	c2, err := New(dir)
	if err != nil {
		t.Fatalf("重新打开 Core: %v", err)
	}
	t.Cleanup(func() { c2.Close() })
	// 一个订阅节点已隐藏、手动节点已删除，重启后只剩 1 个订阅节点。
	if got := c2.State().NodeCount; got != 1 {
		t.Fatalf("重启后 nodes=%d，期望 1", got)
	}
}

// TestAddNodeSupportsProtocols 校验至少 vless/vmess/ss/trojan + hysteria2/tuic 均可导入。
func TestAddNodeSupportsProtocols(t *testing.T) {
	c, _, _ := newTestCore(t)
	cases := []struct {
		link       string
		protocol   string
		server     string
		credential string
	}{
		{vlessLink("手动-vless", "198.51.100.40"), "vless", "198.51.100.40", testUUID},
		{vmessLink("手动-vmess", "198.51.100.41"), "vmess", "198.51.100.41", "33333333-3333-4333-8333-333333333333"},
		{ssLink("手动-ss", "198.51.100.42"), "ss", "198.51.100.42", "ss-pass-198.51.100.42"},
		{trojanLink("手动-trojan", "198.51.100.43"), "trojan", "198.51.100.43", "trojan-pass-198.51.100.43"},
		{hysteria2Link("手动-hy2", "198.51.100.44"), "hysteria2", "198.51.100.44", "hy2-pass-198.51.100.44"},
		{tuicLink("手动-tuic", "198.51.100.45"), "tuic", "198.51.100.45", "tuic-pass-198.51.100.45"},
	}
	for _, tc := range cases {
		if err := c.AddNode(tc.link); err != nil {
			t.Fatalf("AddNode(%s): %v", tc.protocol, err)
		}
	}
	st := c.State()
	if st.NodeCount != len(cases) || st.PortCount != len(cases) {
		t.Fatalf("nodes=%d ports=%d，期望 %d", st.NodeCount, st.PortCount, len(cases))
	}
	seenPort := map[int]bool{}
	for _, tc := range cases {
		n := findNodeByServer(t, c, tc.server)
		if n.Protocol != tc.protocol {
			t.Errorf("%s protocol = %q", tc.server, n.Protocol)
		}
		if n.Credential != tc.credential {
			t.Errorf("%s credential = %q，期望 %q", tc.server, n.Credential, tc.credential)
		}
		port, ok := statePorts(c)[n.ID]
		if !ok || port == 0 {
			t.Errorf("%s 没有端口", tc.server)
		}
		if seenPort[port] {
			t.Errorf("端口重复: %d", port)
		}
		seenPort[port] = true
	}
}

// TestAddNodeValidation 校验空/垃圾/多链接/重复导入的错误处理。
func TestAddNodeValidation(t *testing.T) {
	c, _, _ := newTestCore(t)
	for _, link := range []string{"", "   ", "这不是链接", "vless://", "trojan://nohost", "notalink://x"} {
		if err := c.AddNode(link); err == nil {
			t.Errorf("AddNode(%q) 期望错误", link)
		}
	}
	// 批量能力上线后，AddNode 兼容多行导入（内部走 AddNodes）。
	multi := vlessLink("a", "198.51.100.60") + "\n" + vlessLink("b", "198.51.100.61")
	if err := c.AddNode(multi); err != nil {
		t.Fatalf("AddNode(多行) 应成功: %v", err)
	}
	if got := c.State().NodeCount; got != 2 {
		t.Errorf("多行导入后 nodes=%d，期望 2", got)
	}
	one := vlessLink("合法节点", "198.51.100.62")
	if err := c.AddNode(one); err != nil {
		t.Fatalf("AddNode: %v", err)
	}
	if err := c.AddNode(one); err == nil {
		t.Error("重复导入同一节点应报错")
	}
	if got := c.State().NodeCount; got != 3 {
		t.Errorf("nodes=%d，期望 3", got)
	}
}

// TestAddNodeHotReload 校验内核运行中导入/删除节点会热重载，且已有节点端口不漂移。
func TestAddNodeHotReload(t *testing.T) {
	c, fk, _ := newTestCore(t)
	ctx := context.Background()

	if err := c.AddNode(vlessLink("hot-a", "198.51.100.70")); err != nil {
		t.Fatalf("AddNode a: %v", err)
	}
	if err := c.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	ports, starts, _, _ := fk.snapshot()
	if starts != 1 || len(ports) != 1 {
		t.Fatalf("启动后 starts=%d ports=%v", starts, ports)
	}
	portA := ports[0]

	// 运行中导入第二个节点：应触发热重载且 a 的端口不变
	if err := c.AddNode(trojanLink("hot-b", "198.51.100.71")); err != nil {
		t.Fatalf("运行中 AddNode: %v", err)
	}
	ports, _, reloads, _ := fk.snapshot()
	if reloads == 0 {
		t.Fatal("运行中导入没有触发热重载")
	}
	if len(ports) != 2 {
		t.Fatalf("热重载后 listener=%v，期望 2 个", ports)
	}
	hasA := false
	for _, p := range ports {
		if p == portA {
			hasA = true
		}
	}
	if !hasA {
		t.Fatalf("已有节点端口漂移：%d 不在 %v 中", portA, ports)
	}
	st := c.State()
	if st.NodeCount != 2 || st.PortCount != 2 {
		t.Fatalf("运行中导入后 nodes=%d ports=%d", st.NodeCount, st.PortCount)
	}

	// 找到 b 的端口并运行中删除它
	portsB := statePorts(c)
	var bID string
	var bPort int
	for id, p := range portsB {
		if p != portA {
			bID, bPort = id, p
		}
	}
	if bID == "" {
		t.Fatal("找不到新导入节点的端口")
	}
	beforeDelete := reloads
	if err := c.DeleteNode(bID); err != nil {
		t.Fatalf("运行中 DeleteNode: %v", err)
	}
	ports, _, reloads, _ = fk.snapshot()
	if reloads <= beforeDelete {
		t.Error("运行中删除没有触发热重载")
	}
	if len(ports) != 1 || ports[0] != portA {
		t.Fatalf("删除后 listener=%v，期望只剩 %d", ports, portA)
	}
	if got := c.State().PortCount; got != 1 {
		t.Fatalf("删除后 ports=%d，期望 1", got)
	}
	_ = bPort

	// 停止后内核应收到 Stop
	if err := c.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	ports, _, _, stops := fk.snapshot()
	if stops != 1 || len(ports) != 0 {
		t.Fatalf("Stop 后 stops=%d ports=%v", stops, ports)
	}
}

// TestRefreshFailureKeepsManualNode 校验订阅全失败时手动节点与端口不受影响。
func TestRefreshFailureKeepsManualNode(t *testing.T) {
	c, _, _ := newTestCore(t)
	if err := c.AddNode(vlessLink("keep-me", "198.51.100.80")); err != nil {
		t.Fatalf("AddNode: %v", err)
	}
	before := statePorts(c)
	srv := newSubServer(t, "这不是订阅内容")
	if err := c.AddSubscription("坏订阅", srv.URL, ""); err != nil {
		t.Fatalf("AddSubscription: %v", err)
	}
	if err := c.Refresh(context.Background()); err == nil {
		t.Fatal("订阅内容不可解析时 Refresh 应返回错误")
	}
	after := statePorts(c)
	if len(after) != 1 {
		t.Fatalf("刷新失败后 ports=%d，期望 1（手动节点保留）", len(after))
	}
	for id, p := range before {
		if after[id] != p {
			t.Fatalf("刷新失败后端口漂移：%d → %d", p, after[id])
		}
	}
	if len(c.ManualNodeIDs()) != 1 {
		t.Errorf("手动节点丢失：%v", c.ManualNodeIDs())
	}
}

// TestMergeNodesDedup 校验订阅节点优先、手动节点重复时被去重。
func TestMergeNodesDedup(t *testing.T) {
	sub := []types.Node{{ID: "1", Name: "sub1"}, {ID: "2", Name: "sub2"}}
	manual := []types.Node{{ID: "2", Name: "manual-dup"}, {ID: "3", Name: "manual3"}}
	got := mergeNodes(sub, manual)
	if len(got) != 3 {
		t.Fatalf("mergeNodes = %d 个，期望 3", len(got))
	}
	want := []string{"1", "2", "3"}
	for i, id := range want {
		if got[i].ID != id {
			t.Fatalf("第 %d 个 ID = %q，期望 %q", i, got[i].ID, id)
		}
	}
	if got[1].Name != "sub2" {
		t.Errorf("重复 ID 应保留订阅节点，实际 %q", got[1].Name)
	}
}

// TestSupportedManualProtocol 校验允许导入的协议白名单。
func TestSupportedManualProtocol(t *testing.T) {
	for _, p := range []string{"vless", "vmess", "ss", "ssr", "trojan", "hysteria2", "tuic", "anytls", "socks", "http", "wireguard"} {
		if !supportedManualProtocol(p) {
			t.Errorf("协议 %q 应被支持", p)
		}
	}
	for _, p := range []string{"", "shadowtls", "naive", "unknown"} {
		if supportedManualProtocol(p) {
			t.Errorf("协议 %q 不应被支持", p)
		}
	}
}
