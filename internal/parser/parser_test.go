package parser

import (
	"encoding/base64"
	"reflect"
	"strings"
	"testing"

	"github.com/moneyfly006/multiport-socks/internal/types"
)

const (
	// testUUID 是测试订阅里 110 个 vless 节点共用的 UUID。
	testUUID = "a1b2c3d4-0000-4000-8000-000000000001"
	// wantTestNodeCount 是测试订阅的节点数。
	wantTestNodeCount = 110
)

// TestParseSubLinksVless110 校验明文订阅：110 条 vless、端口 1234、同一 UUID、
// 名字 URL 解码正确、ID 非空且互不重复。
func TestParseSubLinksVless110(t *testing.T) {
	nodes, err := Parse(readTestdata(t, "sub_links.txt"))
	if err != nil {
		t.Fatalf("Parse(sub_links.txt) 返回错误: %v", err)
	}
	if len(nodes) != wantTestNodeCount {
		t.Fatalf("节点数 = %d，期望 %d", len(nodes), wantTestNodeCount)
	}

	ids := make(map[string]bool, len(nodes))
	servers := make(map[string]bool, len(nodes))
	codes := make(map[string]bool, len(nodes)) // 名字去重，确认 URL 解码没有把不同名字弄成一样
	for i := range nodes {
		n := &nodes[i]
		if n.Protocol != "vless" {
			t.Errorf("节点 #%d(%q) protocol = %q，期望 vless", i, n.Name, n.Protocol)
		}
		if n.Port != 1234 {
			t.Errorf("节点 %q port = %d，期望 1234", n.Name, n.Port)
		}
		if n.Credential != testUUID {
			t.Errorf("节点 %q credential = %q，期望 %q", n.Name, n.Credential, testUUID)
		}
		if n.Server == "" {
			t.Errorf("节点 %q server 为空", n.Name)
		}
		if n.Name == "" {
			t.Errorf("节点 #%d 名字为空", i)
		}
		if n.DisplayName != n.Name {
			t.Errorf("节点 %q DisplayName = %q，期望与 Name 一致", n.Name, n.DisplayName)
		}
		if !n.Enabled {
			t.Errorf("节点 %q 未设置 Enabled", n.Name)
		}
		if n.SupportedBy != "mihomo" {
			t.Errorf("节点 %q SupportedBy = %q，期望 mihomo", n.Name, n.SupportedBy)
		}
		if n.ID == "" {
			t.Fatalf("节点 %q ID 为空", n.Name)
		}
		if ids[n.ID] {
			t.Fatalf("节点 ID 重复: %s（节点 %q）", n.ID, n.Name)
		}
		ids[n.ID] = true
		if servers[n.Server] {
			t.Fatalf("server 重复: %s", n.Server)
		}
		servers[n.Server] = true
		if codes[n.Name] {
			t.Fatalf("节点名重复: %q", n.Name)
		}
		codes[n.Name] = true
		if got := rawString(t, n, "encryption"); got != "none" {
			t.Errorf("节点 %q encryption = %q，期望 none", n.Name, got)
		}
		if got := rawString(t, n, "network"); got != "tcp" {
			t.Errorf("节点 %q network = %q，期望 tcp", n.Name, got)
		}
		if got := rawString(t, n, "security"); got != "none" {
			t.Errorf("节点 %q security = %q，期望 none", n.Name, got)
		}
		if got := n.Raw["pbk"]; got != nil { // security=none 不应带 reality 参数
			t.Errorf("节点 %q 意外带有 pbk=%v", n.Name, got)
		}
		if !strings.HasPrefix(n.Name, "ExampleVPN-") {
			t.Errorf("节点名 %q 未保留原始前缀", n.Name)
		}
	}

	// 名字经过 URL 解码：应含中文“香港线路”，且香港节点数为 66（设计文档实测）。
	if findByName(t, nodes, "ExampleVPN-香港线路7") == nil {
		t.Fatal("URL 解码后的香港节点名未找到")
	}
	hk := 0
	for _, n := range nodes {
		if strings.Contains(n.Name, "香港") {
			hk++
		}
	}
	if hk != 66 {
		t.Errorf("香港节点数 = %d，期望 66（设计文档实测）", hk)
	}
}

// TestParseSubBase64EqualsLinks 校验 base64 整包嗅探：与明文解析结果节点数与 ID 集合一致。
func TestParseSubBase64EqualsLinks(t *testing.T) {
	fromLinks, err := Parse(readTestdata(t, "sub_links.txt"))
	if err != nil {
		t.Fatalf("Parse(sub_links.txt): %v", err)
	}
	fromB64, err := Parse(readTestdata(t, "sub_base64.txt"))
	if err != nil {
		t.Fatalf("Parse(sub_base64.txt): %v", err)
	}
	if len(fromB64) != len(fromLinks) {
		t.Fatalf("base64 节点数 = %d，明文 = %d", len(fromB64), len(fromLinks))
	}
	if len(fromB64) != wantTestNodeCount {
		t.Fatalf("base64 节点数 = %d，期望 %d", len(fromB64), wantTestNodeCount)
	}
	a := make(map[string]bool, len(fromLinks))
	for _, n := range fromLinks {
		a[n.ID] = true
	}
	for _, n := range fromB64 {
		if !a[n.ID] {
			t.Fatalf("base64 结果里出现明文结果中没有的节点 ID %s（节点 %q）", n.ID, n.Name)
		}
	}
	if len(a) != len(fromB64) {
		t.Fatalf("ID 集合大小不一致")
	}
}

// TestParseIdempotent 校验同一内容解析两次结果完全一致（顺序也稳定）。
func TestParseIdempotent(t *testing.T) {
	raw := readTestdata(t, "sub_links.txt")
	first, err := Parse(raw)
	if err != nil {
		t.Fatalf("第一次 Parse: %v", err)
	}
	second, err := Parse(raw)
	if err != nil {
		t.Fatalf("第二次 Parse: %v", err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("同一内容解析两次结果不一致")
	}
}

// TestParseDedupe 校验同一节点重复出现（包括改名重复）会被去重。
func TestParseDedupe(t *testing.T) {
	raw := readTestdata(t, "sub_links.txt")
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != wantTestNodeCount {
		t.Fatalf("fixture 行数 = %d，期望 %d", len(lines), wantTestNodeCount)
	}
	first := lines[0]
	hash := strings.Index(first, "#")
	if hash < 0 {
		t.Fatalf("fixture 第一行没有 fragment: %q", first)
	}
	renamed := first[:hash] + "#Renamed-Duplicate"
	content := string(raw) + "\n" + first + "\n" + renamed + "\n"

	nodes, err := Parse([]byte(content))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(nodes) != wantTestNodeCount {
		t.Fatalf("去重后节点数 = %d，期望 %d", len(nodes), wantTestNodeCount)
	}
	if nodeNames(nodes)["Renamed-Duplicate"] {
		t.Errorf("改名重复节点未被去重")
	}
}

// TestParseEmptyAndGarbage 校验空内容/垃圾内容返回错误而不是 panic。
func TestParseEmptyAndGarbage(t *testing.T) {
	cases := []struct {
		name string
		in   []byte
	}{
		{"nil", nil},
		{"empty", []byte("")},
		{"whitespace", []byte(" \r\n\t \n")},
		{"bom-only", []byte("\ufeff")},
		{"plain-text", []byte("this is not a subscription at all")},
		{"bad-scheme", []byte("notalink://%%%")},
		{"invalid-yaml", []byte("proxies:\n  - name: [unclosed\n")},
		{"invalid-json", []byte(`{"outbounds": [`)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("Parse panic: %v", r)
				}
			}()
			nodes, err := Parse(c.in)
			if err == nil {
				t.Fatalf("期望返回错误，实际返回 %d 个节点", len(nodes))
			}
		})
	}
}

// TestParseNoPanicOnHostileInput 用畸形输入做健壮性检查（只要求不 panic）。
func TestParseNoPanicOnHostileInput(t *testing.T) {
	inputs := [][]byte{
		{0x00, 0x01, 0x02, 0xff},
		[]byte("vless://"),
		[]byte("vless://@"),
		[]byte("vless://uuid@host"),
		[]byte("vless://uuid@host:notaport"),
		[]byte("vmess://"),
		[]byte("vmess://Zm9v"), // base64("foo")，不是合法 JSON
		[]byte("ss://"),
		[]byte("ss://#"),
		[]byte("ssr://"),
		[]byte("trojan://:"),
		[]byte("wireguard://@:"),
		[]byte("vmess://" + strings.Repeat("A", 4096)),
		[]byte("proxies:\n  - {}"),
		[]byte("proxies: []"),
		[]byte(`{"outbounds": [{"type": "vless"}]}`),
		[]byte(strings.Repeat("://", 100)),
	}
	for i, in := range inputs {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("输入 #%d panic: %v", i, r)
				}
			}()
			_, _ = Parse(in) // 不关心错误，只关心不 panic
		}()
	}
}

// TestParseFaultTolerance 校验 base64 变体/BOM/CRLF/注释/未知协议等容错。
func TestParseFaultTolerance(t *testing.T) {
	links := strings.TrimSpace(string(readTestdata(t, "sub_links.txt")))
	baseline, err := Parse([]byte(links))
	if err != nil {
		t.Fatalf("基线 Parse: %v", err)
	}
	want := len(baseline)

	t.Run("base64-urlsafe-no-padding", func(t *testing.T) {
		enc := base64.RawURLEncoding.EncodeToString([]byte(links))
		nodes, err := Parse([]byte(enc))
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		if len(nodes) != want {
			t.Fatalf("节点数 = %d，期望 %d", len(nodes), want)
		}
	})

	t.Run("base64-no-padding", func(t *testing.T) {
		enc := strings.TrimRight(base64.StdEncoding.EncodeToString([]byte(links)), "=")
		nodes, err := Parse([]byte(enc))
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		if len(nodes) != want {
			t.Fatalf("节点数 = %d，期望 %d", len(nodes), want)
		}
	})

	t.Run("bom-and-crlf", func(t *testing.T) {
		crlf := "\ufeff" + strings.Join(strings.Split(links, "\n"), "\r\n")
		nodes, err := Parse([]byte(crlf))
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		if len(nodes) != want {
			t.Fatalf("节点数 = %d，期望 %d", len(nodes), want)
		}
	})

	t.Run("comments-and-blank-lines", func(t *testing.T) {
		content := "# 这是注释\r\n\r\n// 另一种注释\n\n" + links + "\n\n"
		nodes, err := Parse([]byte(content))
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		if len(nodes) != want {
			t.Fatalf("节点数 = %d，期望 %d", len(nodes), want)
		}
	})

	t.Run("unknown-protocol-skipped", func(t *testing.T) {
		content := "naive+https://user@example.com:443#未知协议\n" +
			"wireguard2://x@example.com:1234#未知协议2\n" +
			"vless://" + testUUID + "@9.9.9.9:443?encryption=none&type=tcp&security=none#Known\n"
		nodes, err := Parse([]byte(content))
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		if len(nodes) != 1 {
			t.Fatalf("节点数 = %d，期望 1（未知协议应被跳过）", len(nodes))
		}
		if nodes[0].Name != "Known" {
			t.Fatalf("解析出的节点名 = %q，期望 Known", nodes[0].Name)
		}
	})

	t.Run("uppercase-scheme", func(t *testing.T) {
		// vmess 的载荷是 base64，scheme 大小写不应影响识别。
		body := "eyJ2IjoiMiIsInBzIjoiVXBwZXItVk1lc3MiLCJhZGQiOiJ1cHBlci5leGFtcGxlLmNvbSIsInBvcnQiOiI0NDMiLCJpZCI6IjY2NjY2NjY2LTY2NjYtNDY2Ni04NjY2LTY2NjY2NjY2NjY2NiIsIm5ldCI6IndzIiwidGxzIjoidGxzIiwicGF0aCI6Ii91cCIsImhvc3QiOiJ1cHBlci5leGFtcGxlLmNvbSJ9"
		nodes, err := Parse([]byte("VMESS://" + body + "#Upper-VMess\n"))
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		if len(nodes) != 1 {
			t.Fatalf("节点数 = %d，期望 1", len(nodes))
		}
		if nodes[0].Protocol != "vmess" || nodes[0].Name != "Upper-VMess" {
			t.Fatalf("解析结果异常: %+v", nodes[0])
		}
	})
}

// TestParseMixedClashAndLinks 校验 YAML + 明文链接混合内容都能解析；
// 同时确保 YAML 里的 provider url（含端口）不会被误当成 http 节点。
func TestParseMixedClashAndLinks(t *testing.T) {
	link := "trojan://trojan-pass@trojan.example.com:443?sni=trojan.example.com#Mixed-Trojan"
	remoteProvider := strings.Join([]string{
		"proxy-providers:",
		"  remote:",
		"    type: http",
		"    url: https://provider.example.com:8443/sub",
		"",
		link,
		"",
	}, "\n")
	nodes, err := Parse([]byte(remoteProvider))
	if err != nil {
		t.Fatalf("Parse(纯 provider url + 链接): %v", err)
	}
	if len(nodes) != 1 {
		t.Fatalf("节点数 = %d，期望 1（provider url 不应被当成 http 节点）: %+v", len(nodes), nodes)
	}
	if nodes[0].Name != "Mixed-Trojan" {
		t.Fatalf("节点名 = %q，期望 Mixed-Trojan", nodes[0].Name)
	}

	// fixture：clash.yaml（8 个节点）+ 1 条链接 = 9
	clashRaw := readTestdata(t, "clash.yaml")
	mixed := string(clashRaw) + "\n" + link + "\n"
	nodes, err = Parse([]byte(mixed))
	if err != nil {
		t.Fatalf("Parse(clash + link): %v", err)
	}
	if len(nodes) != 9 {
		t.Fatalf("节点数 = %d，期望 9（8 个 Clash 节点 + 1 条链接）", len(nodes))
	}
	if !nodeNames(nodes)["Mixed-Trojan"] {
		t.Fatalf("混合内容中的 trojan 链接未被解析")
	}
	if !nodeNames(nodes)["HK-VLESS-WS-REALITY"] {
		t.Fatalf("混合内容中的 Clash 节点未被解析")
	}
}

// TestParseProxiesWordButPlainLinks 校验内容里恰好含 "proxies:" 字样时不会被误判成 YAML 而丢掉链接。
func TestParseProxiesWordButPlainLinks(t *testing.T) {
	content := "vless://" + testUUID + "@9.9.9.8:443?encryption=none&type=tcp&security=none#my proxies: node\n"
	nodes, err := Parse([]byte(content))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(nodes) != 1 {
		t.Fatalf("节点数 = %d，期望 1", len(nodes))
	}
	if nodes[0].Name != "my proxies: node" {
		t.Fatalf("节点名 = %q", nodes[0].Name)
	}
}

// TestParseMixedBlockScalarURL 校验 YAML 缩进块里的裸 URL 不会被误当成 http 节点。
func TestParseMixedBlockScalarURL(t *testing.T) {
	content := strings.Join([]string{
		"proxies:",
		"  - name: sg-ss",
		"    type: ss",
		"    server: 1.1.1.1",
		"    port: 8388",
		"    cipher: aes-128-gcm",
		"    password: pw",
		"provider-sub: |",
		"  https://provider.example.com:8443/sub",
		"",
	}, "\n")
	nodes, err := Parse([]byte(content))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(nodes) != 1 {
		names := make([]string, 0, len(nodes))
		for _, n := range nodes {
			names = append(names, n.Name+"("+n.Protocol+")")
		}
		t.Fatalf("节点数 = %d，期望 1（block scalar 里的 URL 不是节点）: %v", len(nodes), names)
	}
	if nodes[0].Protocol != "ss" || nodes[0].Name != "sg-ss" {
		t.Fatalf("解析结果异常: %+v", nodes[0])
	}
}

// TestParseLinksMixed 校验混合协议明文链接 fixture（含 2 条畸形行）的字段映射。
func TestParseLinksMixed(t *testing.T) {
	nodes, err := Parse(readTestdata(t, "links_mixed.txt"))
	if err != nil {
		t.Fatalf("Parse(links_mixed.txt): %v", err)
	}
	const want = 11 // 11 条合法链接，2 条畸形行被跳过
	if len(nodes) != want {
		names := make([]string, 0, len(nodes))
		for _, n := range nodes {
			names = append(names, n.Name)
		}
		t.Fatalf("节点数 = %d，期望 %d；解析到: %v", len(nodes), want, names)
	}
	if nodeNames(nodes)["Broken-VMess"] || nodeNames(nodes)["Broken-Trojan"] {
		t.Fatalf("畸形行被解析成了节点")
	}

	type wantNode struct {
		name       string
		protocol   string
		server     string
		port       int
		credential string
	}
	wants := []wantNode{
		{"VMess-WS-TLS", "vmess", "vm.example.com", 443, "33333333-3333-4333-8333-333333333333"},
		{"SS-FormA", "ss", "ssa.example.com", 8388, "ss-pass-A"},
		{"SS-FormB", "ss", "ssb.example.com", 8389, "ss-pass-B"},
		{"SSR-Test", "ssr", "ssr.example.com", 8388, "ssr-pass"},
		{"Trojan-GRPC", "trojan", "trojan.example.com", 443, "trojan-pass"},
		{"HY2-Salamander", "hysteria2", "hy.example.com", 8443, "hy2-pass"},
		{"TUIC-BBR", "tuic", "tuic.example.com", 443, "tuic-pass"},
		{"AnyTLS-Chrome", "anytls", "at.example.com", 443, "anytls-pass"},
		{"SOCKS5-Auth", "socks", "socks.example.com", 1080, "socksuser"},
		{"HTTP-Proxy", "http", "http.example.com", 8080, "httpuser"},
		{"WG-Test", "wireguard", "wg.example.com", 51820, "qJ7vV0kQ2mZ8nX4cR1tY6uI9oP3aS5dF7gH0jK2lM4="},
	}
	for _, w := range wants {
		n := findByName(t, nodes, w.name)
		if n.Protocol != w.protocol {
			t.Errorf("%s protocol = %q，期望 %q", w.name, n.Protocol, w.protocol)
		}
		if n.Server != w.server {
			t.Errorf("%s server = %q，期望 %q", w.name, n.Server, w.server)
		}
		if n.Port != w.port {
			t.Errorf("%s port = %d，期望 %d", w.name, n.Port, w.port)
		}
		if n.Credential != w.credential {
			t.Errorf("%s credential = %q，期望 %q", w.name, n.Credential, w.credential)
		}
	}

	// vmess
	vm := findByName(t, nodes, "VMess-WS-TLS")
	if got := rawString(t, vm, "uuid"); got != "33333333-3333-4333-8333-333333333333" {
		t.Errorf("vmess uuid = %q", got)
	}
	if got := rawString(t, vm, "network"); got != "ws" {
		t.Errorf("vmess network = %q", got)
	}
	if got := rawString(t, vm, "security"); got != "tls" {
		t.Errorf("vmess security = %q", got)
	}
	if got := rawString(t, vm, "wsPath"); got != "/vmws" {
		t.Errorf("vmess wsPath = %q", got)
	}
	if got := rawString(t, vm, "wsHost"); got != "vm.example.com" {
		t.Errorf("vmess wsHost = %q", got)
	}
	if got := rawString(t, vm, "sni"); got != "vm.example.com" {
		t.Errorf("vmess sni = %q", got)
	}
	if got := rawString(t, vm, "fingerprint"); got != "chrome" {
		t.Errorf("vmess fingerprint = %q", got)
	}
	if got := rawStrings(t, vm, "alpn"); !reflect.DeepEqual(got, []string{"h2", "http/1.1"}) {
		t.Errorf("vmess alpn = %v", got)
	}

	// ss 两种写法
	ssa := findByName(t, nodes, "SS-FormA")
	if got := rawString(t, ssa, "method"); got != "chacha20-ietf-poly1305" {
		t.Errorf("ss formA method = %q", got)
	}
	if got := rawString(t, ssa, "password"); got != "ss-pass-A" {
		t.Errorf("ss formA password = %q", got)
	}
	if got := rawOptionalString(ssa, "plugin"); got != "obfs-local;obfs=http;obfs-host=bing.com" {
		t.Errorf("ss formA plugin = %q", got)
	}
	ssb := findByName(t, nodes, "SS-FormB")
	if got := rawString(t, ssb, "method"); got != "aes-128-gcm" {
		t.Errorf("ss formB method = %q", got)
	}
	if got := rawString(t, ssb, "password"); got != "ss-pass-B" {
		t.Errorf("ss formB password = %q", got)
	}

	// ssr
	ssr := findByName(t, nodes, "SSR-Test")
	if got := rawString(t, ssr, "method"); got != "aes-256-cfb" {
		t.Errorf("ssr method = %q", got)
	}
	if got := rawString(t, ssr, "protocol"); got != "auth_aes128_md5" {
		t.Errorf("ssr protocol = %q", got)
	}
	if got := rawString(t, ssr, "obfs"); got != "tls1.2_ticket_auth" {
		t.Errorf("ssr obfs = %q", got)
	}
	if got := rawString(t, ssr, "obfsParam"); got != "obfs.example.com" {
		t.Errorf("ssr obfsParam = %q", got)
	}
	if got := rawString(t, ssr, "protocolParam"); got != "32:abc" {
		t.Errorf("ssr protocolParam = %q", got)
	}

	// trojan / hysteria2 / tuic / anytls / socks / http / wireguard 的 Raw 字段
	trojan := findByName(t, nodes, "Trojan-GRPC")
	if got := rawString(t, trojan, "password"); got != "trojan-pass" {
		t.Errorf("trojan password = %q", got)
	}
	if got := rawString(t, trojan, "sni"); got != "trojan.example.com" {
		t.Errorf("trojan sni = %q", got)
	}
	if got := rawString(t, trojan, "network"); got != "grpc" {
		t.Errorf("trojan network = %q", got)
	}
	if got := rawString(t, trojan, "grpcService"); got != "trojan-grpc" {
		t.Errorf("trojan grpcService = %q", got)
	}
	if !rawBool(t, trojan, "allowInsecure") {
		t.Errorf("trojan allowInsecure = false")
	}

	hy2 := findByName(t, nodes, "HY2-Salamander")
	if got := rawString(t, hy2, "password"); got != "hy2-pass" {
		t.Errorf("hysteria2 password = %q", got)
	}
	if got := rawString(t, hy2, "sni"); got != "hy.example.com" {
		t.Errorf("hysteria2 sni = %q", got)
	}
	if got := rawString(t, hy2, "obfs"); got != "salamander" {
		t.Errorf("hysteria2 obfs = %q", got)
	}
	if got := rawString(t, hy2, "obfsPassword"); got != "obfspass" {
		t.Errorf("hysteria2 obfsPassword = %q", got)
	}
	if got := rawString(t, hy2, "up"); got != "50" {
		t.Errorf("hysteria2 up = %q", got)
	}
	if got := rawString(t, hy2, "down"); got != "200" {
		t.Errorf("hysteria2 down = %q", got)
	}
	if !rawBool(t, hy2, "allowInsecure") {
		t.Errorf("hysteria2 allowInsecure = false")
	}

	tuic := findByName(t, nodes, "TUIC-BBR")
	if got := rawString(t, tuic, "uuid"); got != "44444444-4444-4444-8444-444444444444" {
		t.Errorf("tuic uuid = %q", got)
	}
	if got := rawString(t, tuic, "password"); got != "tuic-pass" {
		t.Errorf("tuic password = %q", got)
	}
	if got := rawString(t, tuic, "congestion"); got != "bbr" {
		t.Errorf("tuic congestion = %q", got)
	}
	if got := rawString(t, tuic, "udpRelayMode"); got != "native" {
		t.Errorf("tuic udpRelayMode = %q", got)
	}
	if got := rawStrings(t, tuic, "alpn"); !reflect.DeepEqual(got, []string{"h3"}) {
		t.Errorf("tuic alpn = %v", got)
	}

	at := findByName(t, nodes, "AnyTLS-Chrome")
	if got := rawString(t, at, "password"); got != "anytls-pass" {
		t.Errorf("anytls password = %q", got)
	}
	if got := rawString(t, at, "sni"); got != "at.example.com" {
		t.Errorf("anytls sni = %q", got)
	}
	if got := rawString(t, at, "fingerprint"); got != "chrome" {
		t.Errorf("anytls fingerprint = %q", got)
	}

	socks := findByName(t, nodes, "SOCKS5-Auth")
	if got := rawString(t, socks, "username"); got != "socksuser" {
		t.Errorf("socks username = %q", got)
	}
	if got := rawString(t, socks, "password"); got != "sockspass" {
		t.Errorf("socks password = %q", got)
	}

	httpNode := findByName(t, nodes, "HTTP-Proxy")
	if got := rawString(t, httpNode, "username"); got != "httpuser" {
		t.Errorf("http username = %q", got)
	}
	if got := rawString(t, httpNode, "password"); got != "httppass" {
		t.Errorf("http password = %q", got)
	}

	wg := findByName(t, nodes, "WG-Test")
	if got := rawString(t, wg, "privatekey"); got != "qJ7vV0kQ2mZ8nX4cR1tY6uI9oP3aS5dF7gH0jK2lM4=" {
		t.Errorf("wireguard privatekey = %q", got)
	}
	if got := rawString(t, wg, "publickey"); got != "aB3cD5eF7gH9iJ0kL2mN4oP6qR8sT0uV2wX4yZ6aB8=" {
		t.Errorf("wireguard publickey = %q", got)
	}
	if got := rawString(t, wg, "address"); got != "10.66.66.2/32" {
		t.Errorf("wireguard address = %q", got)
	}
	if got := rawString(t, wg, "mtu"); got != "1420" {
		t.Errorf("wireguard mtu = %q", got)
	}
}

// TestParseLinkCredentialsForAuthProtocols 单独校验 socks/http 的 credential 语义：
// 有用户名时取用户名（auth 身份），否则退回密码。
func TestParseLinkCredentialsForAuthProtocols(t *testing.T) {
	content := strings.Join([]string{
		"socks://onlyuser:onlypass@1.1.1.1:1080#socks-auth",
		"socks://1.1.1.2:1080#socks-noauth",
		"http://huser:hpass@1.1.1.3:8080#http-auth",
		"wireguard://@1.1.1.4:51820?publickey=pub&address=10.0.0.2%2F32#wg-userinfo-empty",
	}, "\n")
	nodes, err := Parse([]byte(content))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(nodes) != 4 {
		t.Fatalf("节点数 = %d，期望 4", len(nodes))
	}
	if n := findByName(t, nodes, "socks-auth"); n.Credential != "onlyuser" {
		t.Errorf("socks 带用户名 credential = %q，期望 onlyuser", n.Credential)
	}
	if n := findByName(t, nodes, "http-auth"); n.Credential != "huser" {
		t.Errorf("http 带用户名 credential = %q，期望 huser", n.Credential)
	}
}

var _ = types.Node{} // 保证 types 导入被使用（本文件通过助手函数间接使用）

// TestParseNewProtocolSchemes 覆盖 hysteria(v1)/hy/ssh/snell/trojan-go 解析。
func TestParseNewProtocolSchemes(t *testing.T) {
	content := strings.Join([]string{
		"hysteria://hy.example.com:8443?auth=hy-auth&upmbps=50&downmbps=80&sni=hy.example.com&insecure=1&obfs=xplus#HY-v1",
		"hy://pass2@hy2.example.com:9443?sni=hy2.example.com#HY-alias",
		"ssh://root:pw123@ssh.example.com:22#SSH-node",
		"snell://psk-abc@snell.example.com:8388?version=4#Snell-node",
		"trojan-go://tgpass@tg.example.com:443?sni=tg.example.com&type=ws&path=/ws#TrojanGo",
	}, "\n")

	nodes, err := Parse([]byte(content))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(nodes) != 5 {
		t.Fatalf("解析出 %d 个节点，期望 5", len(nodes))
	}
	byServer := map[string]types.Node{}
	for _, n := range nodes {
		byServer[n.Server] = n
	}
	hy := byServer["hy.example.com"]
	if hy.Protocol != "hysteria" || hy.Port != 8443 {
		t.Errorf("hysteria 节点 = %+v", hy)
	}
	if hy.Raw["auth"] != "hy-auth" {
		t.Errorf("hysteria auth = %v", hy.Raw["auth"])
	}
	if hy.Raw["up"] != "50 Mbps" || hy.Raw["down"] != "80 Mbps" {
		t.Errorf("hysteria up/down = %v/%v", hy.Raw["up"], hy.Raw["down"])
	}
	if byServer["hy2.example.com"].Protocol != "hysteria" {
		t.Errorf("hy 别名未映射到 hysteria")
	}
	ssh := byServer["ssh.example.com"]
	if ssh.Protocol != "ssh" || ssh.Raw["username"] != "root" || ssh.Raw["password"] != "pw123" {
		t.Errorf("ssh 节点 = %+v", ssh)
	}
	sn := byServer["snell.example.com"]
	if sn.Protocol != "snell" || sn.Raw["psk"] != "psk-abc" || sn.Raw["version"] != "4" {
		t.Errorf("snell 节点 = %+v", sn)
	}
	tg := byServer["tg.example.com"]
	if tg.Protocol != "trojan" {
		t.Errorf("trojan-go 未映射为 trojan: %s", tg.Protocol)
	}
}
