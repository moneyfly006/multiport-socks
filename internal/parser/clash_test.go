package parser

import (
	"testing"
)

// TestParseClashFixture 校验 Clash YAML：proxies 多协议 + 内联 proxy-providers。
func TestParseClashFixture(t *testing.T) {
	nodes, err := Parse(readTestdata(t, "clash.yaml"))
	if err != nil {
		t.Fatalf("Parse(clash.yaml): %v", err)
	}
	const want = 8 // 7 个 proxies + 1 个内联 provider
	if len(nodes) != want {
		names := make([]string, 0, len(nodes))
		for _, n := range nodes {
			names = append(names, n.Name)
		}
		t.Fatalf("节点数 = %d，期望 %d；解析到: %v", len(nodes), want, names)
	}
	ids := make(map[string]bool, len(nodes))
	for i := range nodes {
		if nodes[i].ID == "" {
			t.Fatalf("节点 %q ID 为空", nodes[i].Name)
		}
		if ids[nodes[i].ID] {
			t.Fatalf("节点 ID 重复: %s", nodes[i].ID)
		}
		ids[nodes[i].ID] = true
		if !nodes[i].Enabled || nodes[i].DisplayName != nodes[i].Name {
			t.Errorf("节点 %q 未正确 finalize: %+v", nodes[i].Name, nodes[i])
		}
	}

	// vless + ws + reality
	hk := findByName(t, nodes, "HK-VLESS-WS-REALITY")
	if hk.Protocol != "vless" || hk.Server != "1.2.3.4" || hk.Port != 443 {
		t.Errorf("HK-VLESS-WS-REALITY 基础字段错误: %+v", hk)
	}
	if hk.Credential != "11111111-1111-4111-8111-111111111111" {
		t.Errorf("HK credential = %q", hk.Credential)
	}
	if got := rawString(t, hk, "security"); got != "reality" {
		t.Errorf("HK security = %q，期望 reality", got)
	}
	if !rawBool(t, hk, "reality") || !rawBool(t, hk, "tls") {
		t.Errorf("HK reality/tls 标记错误: %v", hk.Raw)
	}
	if got := rawString(t, hk, "pbk"); got != "jNXHt1yRo0vDuchQlIP6Z0ZvjT3KtzVI-T4E7RoLJS0" {
		t.Errorf("HK pbk = %q", got)
	}
	if got := rawString(t, hk, "sid"); got != "0123abcd" {
		t.Errorf("HK sid = %q", got)
	}
	if got := rawString(t, hk, "network"); got != "ws" {
		t.Errorf("HK network = %q", got)
	}
	if got := rawString(t, hk, "wsPath"); got != "/ray?ed=2048" {
		t.Errorf("HK wsPath = %q", got)
	}
	if got := rawString(t, hk, "wsHost"); got != "cdn.example.com" {
		t.Errorf("HK wsHost = %q", got)
	}
	if got := rawString(t, hk, "sni"); got != "www.cloudflare.com" {
		t.Errorf("HK sni = %q", got)
	}
	if got := rawString(t, hk, "fingerprint"); got != "chrome" {
		t.Errorf("HK fingerprint = %q", got)
	}

	// 无 TLS 的 vless 应有明确的 security=none
	plain := findByName(t, nodes, "HK-VLESS-TCP-PLAIN")
	if got := rawString(t, plain, "security"); got != "none" {
		t.Errorf("plain vless security = %q，期望 none", got)
	}
	if got := rawString(t, plain, "network"); got != "tcp" {
		t.Errorf("plain vless network = %q，期望 tcp", got)
	}

	// vmess + ws + tls
	vm := findByName(t, nodes, "US-VMess-WS-TLS")
	if vm.Protocol != "vmess" || vm.Server != "5.6.7.8" || vm.Port != 8443 {
		t.Errorf("US-VMess 基础字段错误: %+v", vm)
	}
	if vm.Credential != "22222222-2222-4222-8222-222222222222" {
		t.Errorf("vmess credential = %q", vm.Credential)
	}
	if got := rawString(t, vm, "security"); got != "tls" {
		t.Errorf("vmess security = %q", got)
	}
	if got := rawString(t, vm, "cipher"); got != "auto" {
		t.Errorf("vmess cipher = %q", got)
	}
	if got := rawInt(t, vm, "alterId"); got != 0 {
		t.Errorf("vmess alterId = %d", got)
	}
	if got := rawString(t, vm, "network"); got != "ws" {
		t.Errorf("vmess network = %q", got)
	}
	if got := rawString(t, vm, "wsPath"); got != "/vm" {
		t.Errorf("vmess wsPath = %q", got)
	}
	if got := rawString(t, vm, "wsHost"); got != "us.example.com" {
		t.Errorf("vmess wsHost = %q", got)
	}
	if got := rawString(t, vm, "sni"); got != "us.example.com" {
		t.Errorf("vmess sni = %q", got)
	}

	// ss
	ss := findByName(t, nodes, "SG-SS")
	if ss.Protocol != "ss" || ss.Server != "9.9.9.9" || ss.Port != 8388 {
		t.Errorf("SG-SS 基础字段错误: %+v", ss)
	}
	if ss.Credential != "ss-pass-123" {
		t.Errorf("ss credential = %q", ss.Credential)
	}
	if got := rawString(t, ss, "method"); got != "aes-256-gcm" {
		t.Errorf("ss method = %q", got)
	}
	if got := rawString(t, ss, "password"); got != "ss-pass-123" {
		t.Errorf("ss password = %q", got)
	}

	// trojan + grpc
	tj := findByName(t, nodes, "JP-Trojan-gRPC")
	if tj.Protocol != "trojan" || tj.Server != "3.3.3.3" || tj.Port != 443 {
		t.Errorf("JP-Trojan 基础字段错误: %+v", tj)
	}
	if tj.Credential != "trojan-pass-456" {
		t.Errorf("trojan credential = %q", tj.Credential)
	}
	if got := rawString(t, tj, "password"); got != "trojan-pass-456" {
		t.Errorf("trojan password = %q", got)
	}
	if got := rawString(t, tj, "sni"); got != "jp.example.com" {
		t.Errorf("trojan sni = %q", got)
	}
	if !rawBool(t, tj, "allowInsecure") {
		t.Errorf("trojan allowInsecure = false")
	}
	if got := rawString(t, tj, "network"); got != "grpc" {
		t.Errorf("trojan network = %q", got)
	}
	if got := rawString(t, tj, "grpcService"); got != "trojan-grpc" {
		t.Errorf("trojan grpcService = %q", got)
	}

	// hysteria2
	hy := findByName(t, nodes, "DE-Hysteria2")
	if hy.Protocol != "hysteria2" || hy.Server != "4.4.4.4" || hy.Port != 8443 {
		t.Errorf("DE-Hysteria2 基础字段错误: %+v", hy)
	}
	if hy.Credential != "hy2-pass-789" {
		t.Errorf("hysteria2 credential = %q", hy.Credential)
	}
	if got := rawString(t, hy, "password"); got != "hy2-pass-789" {
		t.Errorf("hysteria2 password = %q", got)
	}
	if got := rawString(t, hy, "sni"); got != "de.example.com" {
		t.Errorf("hysteria2 sni = %q", got)
	}
	if got := rawString(t, hy, "obfs"); got != "salamander" {
		t.Errorf("hysteria2 obfs = %q", got)
	}
	if got := rawString(t, hy, "obfsPassword"); got != "obfs-pass" {
		t.Errorf("hysteria2 obfsPassword = %q", got)
	}
	if got := rawString(t, hy, "up"); got != "50 Mbps" {
		t.Errorf("hysteria2 up = %q", got)
	}
	if got := rawString(t, hy, "down"); got != "200 Mbps" {
		t.Errorf("hysteria2 down = %q", got)
	}

	// wireguard：字段必须完整，否则 configgen 会生成无效出站
	wg := findByName(t, nodes, "FR-WireGuard")
	if wg.Protocol != "wireguard" || wg.Server != "7.7.7.7" || wg.Port != 51820 {
		t.Errorf("FR-WireGuard 基础字段错误: %+v", wg)
	}
	if wg.Credential != "qJ7vV0kQ2mZ8nX4cR1tY6uI9oP3aS5dF7gH0jK2lM4=" {
		t.Errorf("wireguard credential = %q", wg.Credential)
	}
	if got := rawString(t, wg, "privatekey"); got != "qJ7vV0kQ2mZ8nX4cR1tY6uI9oP3aS5dF7gH0jK2lM4=" {
		t.Errorf("wireguard privatekey = %q", got)
	}
	if got := rawString(t, wg, "publickey"); got != "aB3cD5eF7gH9iJ0kL2mN4oP6qR8sT0uV2wX4yZ6aB8=" {
		t.Errorf("wireguard publickey = %q", got)
	}
	if got := rawString(t, wg, "presharedkey"); got != "psk0123456789abcdef0123456789abcdef=" {
		t.Errorf("wireguard presharedkey = %q", got)
	}
	if got := rawString(t, wg, "address"); got != "10.88.0.2" {
		t.Errorf("wireguard address = %q", got)
	}
	if got := rawString(t, wg, "mtu"); got != "1420" {
		t.Errorf("wireguard mtu = %q", got)
	}

	// 内联 proxy-provider 展开
	pv := findByName(t, nodes, "Provider-VLESS-TCP")
	if pv.Protocol != "vless" || pv.Server != "2.2.2.2" || pv.Port != 443 {
		t.Errorf("provider 节点基础字段错误: %+v", pv)
	}
	if pv.Credential != "55555555-5555-4555-8555-555555555555" {
		t.Errorf("provider credential = %q", pv.Credential)
	}
	if got := rawString(t, pv, "security"); got != "tls" {
		t.Errorf("provider security = %q", got)
	}
	if got := rawString(t, pv, "sni"); got != "p.example.com" {
		t.Errorf("provider sni = %q", got)
	}
}

// TestParseClashEmpty 校验只有结构没有 proxies 的 YAML 返回错误而不是 panic。
func TestParseClashEmpty(t *testing.T) {
	cases := []string{
		"proxies: []\n",
		"proxy-providers:\n  remote:\n    type: http\n    url: https://example.com/sub\n",
		"proxy-groups:\n  - name: a\n    type: select\n",
	}
	for _, c := range cases {
		if _, err := Parse([]byte(c)); err == nil {
			t.Errorf("Parse(%q) 期望错误", c)
		}
	}
}
