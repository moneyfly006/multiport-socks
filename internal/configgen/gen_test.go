package configgen

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/moneyfly006/multiport-socks/internal/types"
)

func vlessNode(id, name string) types.Node {
	return types.Node{
		ID: id, Name: name, Protocol: "vless", Server: "1.2.3.4", Port: 443,
		Credential: "11111111-2222-3333-4444-555555555555",
		Raw: map[string]any{
			"uuid":     "11111111-2222-3333-4444-555555555555",
			"security": "reality", "network": "ws", "sni": "example.com",
			"pbk": "pubkey-x", "sid": "abcd", "fingerprint": "chrome",
			"wsPath": "/ray", "wsHost": "cdn.example.com",
			"allowInsecure": false,
		},
	}
}

type parsed struct {
	Port        int              `yaml:"port"`
	SocksPort   int              `yaml:"socks-port"`
	MixedPort   int              `yaml:"mixed-port"`
	AllowLan    bool             `yaml:"allow-lan"`
	BindAddress string           `yaml:"bind-address"`
	Mode        string           `yaml:"mode"`
	Proxies     []map[string]any `yaml:"proxies"`
	Listeners   []map[string]any `yaml:"listeners"`
	Rules       []string         `yaml:"rules"`
}

func mustBuild(t *testing.T, nodes []types.Node, ports map[string]int) parsed {
	t.Helper()
	out, err := Build(types.DefaultSettings(), nodes, ports)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	var p parsed
	if err := yaml.Unmarshal(out, &p); err != nil {
		t.Fatalf("生成的 YAML 不合法: %v\n%s", err, out)
	}
	return p
}

func TestBuildBasic(t *testing.T) {
	n1 := vlessNode("n1", "香港线路7")
	n2 := types.Node{
		ID: "n2", Name: "日本线路1", Protocol: "ss", Server: "5.6.7.8", Port: 8388,
		Credential: "pass", Raw: map[string]any{"method": "aes-256-gcm", "password": "pass"},
	}
	p := mustBuild(t, []types.Node{n1, n2}, map[string]int{"n1": 20001, "n2": 20002})

	if p.Port != 0 || p.SocksPort != 0 || p.MixedPort != 0 {
		t.Fatalf("默认单端口入站必须关闭，得到 port=%d socks=%d mixed=%d", p.Port, p.SocksPort, p.MixedPort)
	}
	if p.AllowLan {
		t.Fatal("allow-lan 必须为 false")
	}
	if p.BindAddress != "127.0.0.1" {
		t.Fatalf("bind-address 应为 127.0.0.1，得到 %q", p.BindAddress)
	}
	if p.Mode != "rule" {
		t.Fatalf("mode 应为 rule，得到 %q", p.Mode)
	}
	if len(p.Proxies) != 2 || len(p.Listeners) != 2 {
		t.Fatalf("proxies/listeners 数量不对：%d/%d", len(p.Proxies), len(p.Listeners))
	}
	if len(p.Rules) != 1 || p.Rules[0] != "MATCH,DIRECT" {
		t.Fatalf("兜底规则不对: %v", p.Rules)
	}
	// listeners 端口必须与传入映射一致，type=mixed 且只监听 127.0.0.1。
	ports := map[int]bool{}
	proxyNames := map[string]bool{}
	for _, pr := range p.Proxies {
		proxyNames[pr["name"].(string)] = true
	}
	for _, l := range p.Listeners {
		port := l["port"].(int)
		ports[port] = true
		if l["type"] != "mixed" {
			t.Fatalf("listener type 应为 mixed: %v", l)
		}
		if l["listen"] != "127.0.0.1" {
			t.Fatalf("listener listen 应为 127.0.0.1: %v", l)
		}
		name, _ := l["proxy"].(string)
		if !proxyNames[name] {
			t.Fatalf("listener 绑定的 proxy %q 不在 proxies 里", name)
		}
		if udp, _ := l["udp"].(bool); !udp {
			t.Fatalf("listener 应开启 udp: %v", l)
		}
	}
	if !ports[20001] || !ports[20002] {
		t.Fatalf("listeners 端口不对: %v", ports)
	}
	// reality + ws 字段映射
	got := p.Proxies[0]
	if got["type"] != "vless" {
		t.Fatalf("proxy type: %v", got)
	}
	if got["network"] != "ws" {
		t.Fatalf("network 应为 ws: %v", got)
	}
	ro, ok := got["reality-opts"].(map[string]any)
	if !ok || ro["public-key"] != "pubkey-x" {
		t.Fatalf("reality-opts 映射错误: %v", got["reality-opts"])
	}
	// mihomo v1.19.34 的 VlessOption 只有 servername tag（没有 sni），
	// 写 sni 会被结构体解码器静默忽略，导致 reality TLS 的 SNI 丢失。
	if got["servername"] != "example.com" || got["client-fingerprint"] != "chrome" {
		t.Fatalf("TLS 字段映射错误: %v", got)
	}
	if _, exists := got["sni"]; exists {
		t.Fatalf("vless 不应输出 sni（mihomo 无此 tag）: %v", got)
	}
	ws, ok := got["ws-opts"].(map[string]any)
	if !ok || ws["path"] != "/ray" {
		t.Fatalf("ws-opts 映射错误: %v", got["ws-opts"])
	}
}

func TestBuildUniqueAndSanitizeNames(t *testing.T) {
	nodes := []types.Node{
		vlessNode("a", "DIRECT"),
		vlessNode("b", "同名,节点"),
		vlessNode("c", "同名,节点"),
		vlessNode("d", "  带\n换行  "),
	}
	p := mustBuild(t, nodes, map[string]int{"a": 20001, "b": 20002, "c": 20003, "d": 20004})
	seen := map[string]bool{}
	for _, pr := range p.Proxies {
		name := pr["name"].(string)
		if strings.TrimSpace(name) != name {
			t.Fatalf("名称首尾有空白: %q", name)
		}
		if strings.ContainsAny(name, "\n\r\t") {
			t.Fatalf("名称含控制字符: %q", name)
		}
		if seen[name] {
			t.Fatalf("出站名重复: %q", name)
		}
		seen[name] = true
	}
	// 内置名不能直接用
	for name := range seen {
		if name == "DIRECT" || name == "REJECT" {
			t.Fatalf("内置名冲突: %q", name)
		}
	}
}

func TestBuildSkipsUnsupportedProtocol(t *testing.T) {
	naive := types.Node{ID: "x", Name: "naive", Protocol: "naive", Server: "1.1.1.1", Port: 443}
	if _, err := Build(types.DefaultSettings(), []types.Node{naive}, map[string]int{"x": 20001}); err == nil {
		t.Fatal("全是不可支持协议时应返回错误")
	}
	ok := vlessNode("ok", "ok")
	p := mustBuild(t, []types.Node{naive, ok}, map[string]int{"x": 20001, "ok": 20002})
	if len(p.Proxies) != 1 || len(p.Listeners) != 1 {
		t.Fatalf("不支持的协议应被跳过：proxies=%d listeners=%d", len(p.Proxies), len(p.Listeners))
	}
}

func TestBuildNoNodes(t *testing.T) {
	if _, err := Build(types.DefaultSettings(), nil, nil); err == nil {
		t.Fatal("没有节点时应返回错误")
	}
}

func TestBuildPortsWithoutMappingSkipped(t *testing.T) {
	p := mustBuild(t, []types.Node{vlessNode("a", "a"), vlessNode("b", "b")}, map[string]int{"a": 20001})
	if len(p.Listeners) != 1 {
		t.Fatalf("没有端口映射的节点不应生成 listener，得到 %d", len(p.Listeners))
	}
}

func TestBuildDNSMode(t *testing.T) {
	s := types.DefaultSettings()
	s.DNSMode = "redir-host"
	out, err := Build(s, []types.Node{vlessNode("a", "a")}, map[string]int{"a": 20001})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "redir-host") {
		t.Fatalf("DNS 模式未生效:\n%s", out)
	}
}

// TestBuildNewProtocols 校验 hysteria(v1)/ssh/snell 都能生成对应出站。
func TestBuildNewProtocols(t *testing.T) {
	nodes := []types.Node{
		{ID: "h1", Name: "HY1", Protocol: "hysteria", Server: "hy.example.com", Port: 8443,
			Credential: "hy-auth", Raw: map[string]any{
				"auth": "hy-auth", "up": "50 Mbps", "down": "80 Mbps",
				"sni": "hy.example.com", "allowInsecure": true, "obfs": "xplus",
			}},
		{ID: "s1", Name: "SSH1", Protocol: "ssh", Server: "ssh.example.com", Port: 22,
			Credential: "root", Raw: map[string]any{"username": "root", "password": "pw"}},
		{ID: "n1", Name: "SNELL1", Protocol: "snell", Server: "snell.example.com", Port: 8388,
			Credential: "psk-abc", Raw: map[string]any{"psk": "psk-abc", "version": "4"}},
	}
	ports := map[string]int{"h1": 21000, "s1": 21001, "n1": 21002}
	got := mustBuild(t, nodes, ports)

	byType := map[string]map[string]any{}
	for _, p := range got.Proxies {
		if tp, ok := p["type"].(string); ok {
			byType[tp] = p
		}
	}
	if byType["hysteria"] == nil {
		t.Fatalf("缺少 hysteria 出站，proxies=%v", got.Proxies)
	}
	if byType["hysteria"]["auth-str"] != "hy-auth" {
		t.Errorf("hysteria auth-str = %v", byType["hysteria"]["auth-str"])
	}
	if byType["hysteria"]["up"] != "50 Mbps" || byType["hysteria"]["down"] != "80 Mbps" {
		t.Errorf("hysteria up/down = %v/%v", byType["hysteria"]["up"], byType["hysteria"]["down"])
	}
	if byType["hysteria"]["skip-cert-verify"] != true {
		t.Errorf("hysteria skip-cert-verify 未生效")
	}
	if byType["ssh"] == nil {
		t.Fatalf("缺少 ssh 出站，proxies=%v", got.Proxies)
	}
	if byType["ssh"]["username"] != "root" || byType["ssh"]["password"] != "pw" {
		t.Errorf("ssh 凭据 = %v/%v", byType["ssh"]["username"], byType["ssh"]["password"])
	}
	if byType["snell"] == nil {
		t.Fatalf("缺少 snell 出站，proxies=%v", got.Proxies)
	}
	if byType["snell"]["psk"] != "psk-abc" {
		t.Errorf("snell psk = %v", byType["snell"]["psk"])
	}
}
