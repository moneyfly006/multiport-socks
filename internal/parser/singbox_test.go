package parser

import (
	"reflect"
	"testing"
)

// TestParseSingboxFixture 校验 sing-box JSON：outbounds 多协议，direct/block/selector/urltest 被忽略。
func TestParseSingboxFixture(t *testing.T) {
	nodes, err := Parse(readTestdata(t, "singbox.json"))
	if err != nil {
		t.Fatalf("Parse(singbox.json): %v", err)
	}
	const want = 10 // vless/vmess/trojan/ss/hysteria2/tuic/anytls/socks/http/wireguard
	if len(nodes) != want {
		names := make([]string, 0, len(nodes))
		for _, n := range nodes {
			names = append(names, n.Name+"("+n.Protocol+")")
		}
		t.Fatalf("节点数 = %d，期望 %d；解析到: %v", len(nodes), want, names)
	}
	allowed := map[string]bool{
		"vless": true, "vmess": true, "trojan": true, "ss": true, "hysteria2": true,
		"tuic": true, "anytls": true, "socks": true, "http": true, "wireguard": true,
	}
	for i := range nodes {
		if !allowed[nodes[i].Protocol] {
			t.Errorf("出现了不应解析的 outbound 类型: %q (%s)", nodes[i].Protocol, nodes[i].Name)
		}
		if nodes[i].ID == "" || !nodes[i].Enabled {
			t.Errorf("节点 %q 未正确 finalize", nodes[i].Name)
		}
	}

	// vless + ws + reality
	vl := findByName(t, nodes, "HK-VLESS-WS-REALITY")
	if vl.Protocol != "vless" || vl.Server != "hk.example.com" || vl.Port != 443 {
		t.Errorf("vless 基础字段错误: %+v", vl)
	}
	if vl.Credential != "11111111-1111-4111-8111-111111111111" {
		t.Errorf("vless credential = %q", vl.Credential)
	}
	if got := rawString(t, vl, "flow"); got != "xtls-rprx-vision" {
		t.Errorf("vless flow = %q", got)
	}
	if got := rawString(t, vl, "security"); got != "reality" {
		t.Errorf("vless security = %q，期望 reality", got)
	}
	if !rawBool(t, vl, "reality") {
		t.Errorf("vless reality 标记缺失")
	}
	if got := rawString(t, vl, "pbk"); got != "jNXHt1yRo0vDuchQlIP6Z0ZvjT3KtzVI-T4E7RoLJS0" {
		t.Errorf("vless pbk = %q", got)
	}
	if got := rawString(t, vl, "sid"); got != "0123abcd" {
		t.Errorf("vless sid = %q", got)
	}
	if got := rawString(t, vl, "sni"); got != "www.example.com" {
		t.Errorf("vless sni = %q", got)
	}
	if got := rawStrings(t, vl, "alpn"); !reflect.DeepEqual(got, []string{"h2", "http/1.1"}) {
		t.Errorf("vless alpn = %v", got)
	}
	if got := rawString(t, vl, "fingerprint"); got != "chrome" {
		t.Errorf("vless fingerprint = %q（utls.fingerprint 未映射）", got)
	}
	if got := rawString(t, vl, "network"); got != "ws" {
		t.Errorf("vless network = %q", got)
	}
	if got := rawString(t, vl, "wsPath"); got != "/ws" {
		t.Errorf("vless wsPath = %q", got)
	}
	if got := rawString(t, vl, "wsHost"); got != "cdn.example.com" {
		t.Errorf("vless wsHost = %q", got)
	}

	// vmess
	vm := findByName(t, nodes, "US-VMess-TLS")
	if vm.Protocol != "vmess" || vm.Server != "us.example.com" || vm.Port != 8443 {
		t.Errorf("vmess 基础字段错误: %+v", vm)
	}
	if vm.Credential != "22222222-2222-4222-8222-222222222222" {
		t.Errorf("vmess credential = %q", vm.Credential)
	}
	if got := rawString(t, vm, "cipher"); got != "auto" {
		t.Errorf("vmess cipher = %q", got)
	}
	if got := rawInt(t, vm, "alterId"); got != 0 {
		t.Errorf("vmess alterId = %d", got)
	}
	if got := rawString(t, vm, "security"); got != "tls" {
		t.Errorf("vmess security = %q", got)
	}
	if got := rawString(t, vm, "sni"); got != "us.example.com" {
		t.Errorf("vmess sni = %q", got)
	}

	// trojan
	tj := findByName(t, nodes, "JP-Trojan")
	if tj.Protocol != "trojan" || tj.Server != "jp.example.com" || tj.Port != 443 {
		t.Errorf("trojan 基础字段错误: %+v", tj)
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

	// shadowsocks
	ss := findByName(t, nodes, "SG-SS")
	if ss.Protocol != "ss" || ss.Server != "sg.example.com" || ss.Port != 8388 {
		t.Errorf("ss 基础字段错误: %+v", ss)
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

	// hysteria2
	hy := findByName(t, nodes, "DE-Hysteria2")
	if hy.Protocol != "hysteria2" || hy.Server != "de.example.com" || hy.Port != 8443 {
		t.Errorf("hysteria2 基础字段错误: %+v", hy)
	}
	if hy.Credential != "hy2-pass-789" {
		t.Errorf("hysteria2 credential = %q", hy.Credential)
	}
	if got := rawString(t, hy, "obfs"); got != "salamander" {
		t.Errorf("hysteria2 obfs = %q", got)
	}
	if got := rawString(t, hy, "obfsPassword"); got != "obfs-pass" {
		t.Errorf("hysteria2 obfsPassword = %q", got)
	}
	if got := rawString(t, hy, "up"); got != "50" {
		t.Errorf("hysteria2 up = %q", got)
	}
	if got := rawString(t, hy, "down"); got != "200" {
		t.Errorf("hysteria2 down = %q", got)
	}

	// tuic
	tu := findByName(t, nodes, "KR-TUIC")
	if tu.Protocol != "tuic" || tu.Server != "kr.example.com" || tu.Port != 443 {
		t.Errorf("tuic 基础字段错误: %+v", tu)
	}
	if tu.Credential != "44444444-4444-4444-8444-444444444444" {
		t.Errorf("tuic credential = %q", tu.Credential)
	}
	if got := rawString(t, tu, "uuid"); got != "44444444-4444-4444-8444-444444444444" {
		t.Errorf("tuic uuid = %q", got)
	}
	if got := rawString(t, tu, "password"); got != "tuic-pass-789" {
		t.Errorf("tuic password = %q", got)
	}
	if got := rawString(t, tu, "congestion"); got != "bbr" {
		t.Errorf("tuic congestion = %q", got)
	}
	if got := rawString(t, tu, "udpRelayMode"); got != "native" {
		t.Errorf("tuic udpRelayMode = %q", got)
	}
	if got := rawStrings(t, tu, "alpn"); !reflect.DeepEqual(got, []string{"h3"}) {
		t.Errorf("tuic alpn = %v（顶层 alpn 未映射）", got)
	}

	// anytls
	at := findByName(t, nodes, "TH-AnyTLS")
	if at.Protocol != "anytls" || at.Server != "th.example.com" || at.Port != 443 {
		t.Errorf("anytls 基础字段错误: %+v", at)
	}
	if at.Credential != "anytls-pass-123" {
		t.Errorf("anytls credential = %q", at.Credential)
	}
	if got := rawString(t, at, "password"); got != "anytls-pass-123" {
		t.Errorf("anytls password = %q", got)
	}
	if got := rawString(t, at, "sni"); got != "th.example.com" {
		t.Errorf("anytls sni = %q", got)
	}

	// socks：configgen 依赖 Raw["username"]/["password"]，缺失会生成无认证出站
	socks := findByName(t, nodes, "SG-SOCKS")
	if socks.Protocol != "socks" || socks.Server != "sg-socks.example.com" || socks.Port != 1080 {
		t.Errorf("socks 基础字段错误: %+v", socks)
	}
	if got := rawString(t, socks, "username"); got != "socksuser" {
		t.Errorf("socks username = %q", got)
	}
	if got := rawString(t, socks, "password"); got != "sockspass" {
		t.Errorf("socks password = %q", got)
	}
	if socks.Credential != "socksuser" {
		t.Errorf("socks credential = %q，期望 socksuser", socks.Credential)
	}

	// http
	httpNode := findByName(t, nodes, "SG-HTTP")
	if httpNode.Protocol != "http" || httpNode.Server != "sg-http.example.com" || httpNode.Port != 8080 {
		t.Errorf("http 基础字段错误: %+v", httpNode)
	}
	if got := rawString(t, httpNode, "username"); got != "httpuser" {
		t.Errorf("http username = %q", got)
	}
	if got := rawString(t, httpNode, "password"); got != "httppass" {
		t.Errorf("http password = %q", got)
	}
	if httpNode.Credential != "httpuser" {
		t.Errorf("http credential = %q，期望 httpuser", httpNode.Credential)
	}

	// wireguard
	wg := findByName(t, nodes, "FR-WireGuard")
	if wg.Protocol != "wireguard" || wg.Server != "wg.example.com" || wg.Port != 51820 {
		t.Errorf("wireguard 基础字段错误: %+v", wg)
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
	if got := rawString(t, wg, "address"); got != "10.88.0.2/32,fd00::2/128" {
		t.Errorf("wireguard address = %q（local_address 数组未正确拼接）", got)
	}
	if wg.Credential != "qJ7vV0kQ2mZ8nX4cR1tY6uI9oP3aS5dF7gH0jK2lM4=" {
		t.Errorf("wireguard credential = %q", wg.Credential)
	}
}
