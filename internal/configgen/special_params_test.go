package configgen

import (
	"reflect"
	"strings"
	"testing"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	// mihomo 把 dns.ParseNameServer 之类的钩子放在 config 包的 init 里，
	// 真实运行时会经过 config，这里同样引入，保证 wireguard 的 dns 字段能被真正校验。
	_ "github.com/metacubex/mihomo/config"

	"github.com/moneyfly006/multiport-socks/internal/parser"
	"github.com/moneyfly006/multiport-socks/internal/types"
)

// specialLinks 与 internal/parser/special_params_test.go 里的链接一一对应，
// 保证「分享链接 → Raw → mihomo proxy map」整条链路都被覆盖。
func specialLinks() map[string]string {
	ssUser := "YWVzLTI1Ni1nY206c3MtcGFzcw" // base64("aes-256-gcm:ss-pass")
	ssrPayload := "ssr.example.com:8388:auth_aes128_md5:aes-256-cfb:tls1.2_ticket_auth:" +
		"c3NyLXBhc3M/?obfsparam=b2Jmcy5leGFtcGxlLmNvbQ&protoparam=MzI6YWJj"
	return map[string]string{
		"vless-reality-vision": "vless://e5b3a0c2-1234-4a5b-8c9d-0123456789ab@reality.example.com:443" +
			"?encryption=none&flow=xtls-rprx-vision&security=reality" +
			"&sni=www.microsoft.com&fp=chrome" +
			"&pbk=jNXHt1yRo0vDuchQlIP6Z0ZvjT3KtzVI-T4E7RoLJS0&sid=0123abcd" +
			"&type=tcp&headerType=none&packetEncoding=xudp#VLESS-Reality-Vision",
		"vless-ws-tls": "vless://e5b3a0c2-1234-4a5b-8c9d-0123456789ab@ws.example.com:443" +
			"?encryption=none&security=tls&sni=cdn.example.com&alpn=h2,http/1.1&fp=chrome" +
			"&type=ws&path=%2Fray&host=cdn.example.com&allowInsecure=1#VLESS-WS",
		"vless-grpc": "vless://e5b3a0c2-1234-4a5b-8c9d-0123456789ab@grpc.example.com:443" +
			"?encryption=none&security=tls&sni=grpc.example.com" +
			"&type=grpc&serviceName=my-grpc-svc&mode=gun#VLESS-gRPC",
		"vless-h2": "vless://e5b3a0c2-1234-4a5b-8c9d-0123456789ab@h2.example.com:443" +
			"?encryption=none&security=tls&sni=h2.example.com&type=h2&path=%2Fh2&host=h2.example.com#VLESS-H2",
		"vless-http": "vless://e5b3a0c2-1234-4a5b-8c9d-0123456789ab@http.example.com:80" +
			"?encryption=none&security=none&type=tcp&headerType=http&path=%2Fobfs&host=obfs.example.com#VLESS-HTTP",
		"vless-httpupgrade": "vless://e5b3a0c2-1234-4a5b-8c9d-0123456789ab@hu.example.com:443" +
			"?encryption=none&security=tls&sni=hu.example.com&type=httpupgrade&path=%2Fup&host=hu.example.com#VLESS-HTTPUpgrade",
		"trojan":    "trojan://tj-pass@tj.example.com:443?security=tls&sni=tj.example.com&type=ws&path=%2Ftj&host=tj.example.com&alpn=h2&allowInsecure=1#Trojan-WS",
		"ss-obfs":   "ss://" + ssUser + "@ss.example.com:8388?plugin=obfs-local%3Bobfs%3Dhttp%3Bobfs-host%3Dbing.com#SS-Obfs",
		"ss-v2ray":  "ss://" + ssUser + "@ss2.example.com:8388?plugin=v2ray-plugin%3Btls%3Bhost%3Dv2.example.com%3Bpath%3D%2Fws#SS-V2Ray",
		"ssr":       "ssr://" + base64URL(ssrPayload),
		"hysteria2": "hysteria2://hy2-pass@hy2.example.com:443?sni=hy2.example.com&insecure=1&obfs=salamander&obfs-password=obfs-pw&mport=443-8443&hop-interval=30&up=100&down=500&alpn=h3&pinSHA256=q6urq6urq6urq6urq6urq6urq6urq6urq6urq6urq6s#HY2-Full",
		"hysteria":  "hysteria://hy.example.com:8443?auth=hy-auth&upmbps=50&downmbps=80&sni=hy.example.com&insecure=1&obfs=xplus&protocol=udp#HY-v1",
		"tuic":      "tuic://44444444-4444-4444-8444-444444444444:tuic-pass@tuic.example.com:443?sni=tuic.example.com&alpn=h3&congestion_control=bbr&udp_relay_mode=quic&allow_insecure=1&reduce_rtt=1&udp_over_stream=1#TUIC-Full",
		"anytls":    "anytls://anytls-pass@at.example.com:443?sni=at.example.com&alpn=h2,http/1.1&insecure=1&fp=chrome#AnyTLS-Full",
		"ssh":       "ssh://root:ssh-pass@ssh.example.com:22?private-key=PRIVATEKEYDATA&private-key-passphrase=keypass&host-key=ssh-ed25519#SSH-Full",
		"snell":     "snell://psk-abc123@snell.example.com:8388?version=4&obfs=http&obfs-host=bing.com&reuse=1#Snell-Full",
		"socks":     "socks5://socksuser:sockspass@socks.example.com:1080#SOCKS5-Auth",
		"https":     "https://huser:hpass@http.example.com:8443?sni=http.example.com&allowInsecure=1#HTTPS-Proxy",
		"wireguard": "wireguard://ERERERERERERERERERERERERERERERERERERERERERE%3D@wg.example.com:51820" +
			"?publickey=IiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiI%3D" +
			"&presharedkey=MzMzMzMzMzMzMzMzMzMzMzMzMzMzMzMzMzMzMzMzMzM%3D" +
			"&address=10.66.66.2%2F32%2Cfd00%3A%3A2%2F128&mtu=1420" +
			"&dns=1.1.1.1%2C8.8.8.8&reserved=0%2C0%2C0&persistentkeepalive=25#WG-Full",
	}
}

func base64URL(s string) string {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	// 手写 base64url（无 padding），避免测试文件再引一个 encoder 变量。
	buf := make([]byte, 0, len(s)*4/3+4)
	for i := 0; i < len(s); i += 3 {
		var chunk [3]byte
		n := copy(chunk[:], s[i:])
		buf = append(buf, alphabet[chunk[0]>>2])
		buf = append(buf, alphabet[(chunk[0]&0x03)<<4|chunk[1]>>4])
		if n > 1 {
			buf = append(buf, alphabet[(chunk[1]&0x0f)<<2|chunk[2]>>6])
		}
		if n > 2 {
			buf = append(buf, alphabet[chunk[2]&0x3f])
		}
	}
	return string(buf)
}

// proxyFromLink 走完整链路：分享链接 → parser → configgen → YAML → proxy map。
func proxyFromLink(t *testing.T, link string) map[string]any {
	t.Helper()
	nodes, err := parser.Parse([]byte(link + "\n"))
	if err != nil {
		t.Fatalf("parser.Parse: %v", err)
	}
	if len(nodes) != 1 {
		t.Fatalf("解析出 %d 个节点，期望 1", len(nodes))
	}
	built := mustBuild(t, nodes, map[string]int{nodes[0].ID: 20001})
	if len(built.Proxies) != 1 {
		t.Fatalf("生成 %d 个 proxy，期望 1", len(built.Proxies))
	}
	return built.Proxies[0]
}

func wantStr(t *testing.T, p map[string]any, key, want string) {
	t.Helper()
	if got, _ := p[key].(string); got != want {
		t.Errorf("proxy[%q] = %v，期望 %q（proxy=%v）", key, p[key], want, p)
	}
}

func wantInt(t *testing.T, p map[string]any, key string, want int) {
	t.Helper()
	switch got := p[key].(type) {
	case int:
		if got != want {
			t.Errorf("proxy[%q] = %d，期望 %d", key, got, want)
		}
	case int64:
		if int(got) != want {
			t.Errorf("proxy[%q] = %d，期望 %d", key, got, want)
		}
	default:
		t.Errorf("proxy[%q] = %v(%T)，期望 int %d", key, p[key], p[key], want)
	}
}

func wantBool(t *testing.T, p map[string]any, key string) {
	t.Helper()
	if got, _ := p[key].(bool); !got {
		t.Errorf("proxy[%q] = %v，期望 true（proxy=%v）", key, p[key], p)
	}
}

func wantMap(t *testing.T, p map[string]any, key string) map[string]any {
	t.Helper()
	m, ok := p[key].(map[string]any)
	if !ok {
		t.Fatalf("proxy[%q] = %v(%T)，期望 map", key, p[key], p[key])
	}
	return m
}

func wantSlice(t *testing.T, p map[string]any, key string, want []string) {
	t.Helper()
	list, ok := p[key].([]any)
	if !ok {
		t.Fatalf("proxy[%q] = %v(%T)，期望数组", key, p[key], p[key])
	}
	got := make([]string, 0, len(list))
	for _, item := range list {
		s, _ := item.(string)
		got = append(got, s)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("proxy[%q] = %v，期望 %v", key, got, want)
	}
}

// TestBuildVlessSpecialParams 校验 VLESS 的 reality/流控/传输参数映射成 mihomo 正确 tag。
func TestBuildVlessSpecialParams(t *testing.T) {
	t.Run("reality-vision", func(t *testing.T) {
		p := proxyFromLink(t, specialLinks()["vless-reality-vision"])
		wantStr(t, p, "type", "vless")
		wantStr(t, p, "uuid", "e5b3a0c2-1234-4a5b-8c9d-0123456789ab")
		wantStr(t, p, "flow", "xtls-rprx-vision")
		wantStr(t, p, "encryption", "none")
		wantStr(t, p, "packet-encoding", "xudp")
		wantStr(t, p, "network", "tcp")
		wantBool(t, p, "tls")
		wantBool(t, p, "udp")
		// vless 的 SNI tag 是 servername，绝不能写成 sni。
		wantStr(t, p, "servername", "www.microsoft.com")
		wantStr(t, p, "client-fingerprint", "chrome")
		if _, exists := p["sni"]; exists {
			t.Errorf("vless 不应输出 sni（mihomo VlessOption 无此 tag）: %v", p)
		}
		ro := wantMap(t, p, "reality-opts")
		if ro["public-key"] != "jNXHt1yRo0vDuchQlIP6Z0ZvjT3KtzVI-T4E7RoLJS0" {
			t.Errorf("reality-opts.public-key = %v", ro["public-key"])
		}
		if ro["short-id"] != "0123abcd" {
			t.Errorf("reality-opts.short-id = %v", ro["short-id"])
		}
	})

	t.Run("ws-tls", func(t *testing.T) {
		p := proxyFromLink(t, specialLinks()["vless-ws-tls"])
		wantStr(t, p, "network", "ws")
		wantStr(t, p, "servername", "cdn.example.com")
		wantBool(t, p, "skip-cert-verify")
		wantSlice(t, p, "alpn", []string{"h2", "http/1.1"})
		ws := wantMap(t, p, "ws-opts")
		if ws["path"] != "/ray" {
			t.Errorf("ws-opts.path = %v", ws["path"])
		}
		headers, ok := ws["headers"].(map[string]any)
		if !ok || headers["Host"] != "cdn.example.com" {
			t.Errorf("ws-opts.headers = %v", ws["headers"])
		}
	})

	t.Run("grpc", func(t *testing.T) {
		p := proxyFromLink(t, specialLinks()["vless-grpc"])
		wantStr(t, p, "network", "grpc")
		grpcOpts := wantMap(t, p, "grpc-opts")
		if grpcOpts["grpc-service-name"] != "my-grpc-svc" {
			t.Errorf("grpc-opts = %v", grpcOpts)
		}
	})

	t.Run("h2", func(t *testing.T) {
		p := proxyFromLink(t, specialLinks()["vless-h2"])
		wantStr(t, p, "network", "h2")
		h2 := wantMap(t, p, "h2-opts")
		if h2["path"] != "/h2" {
			t.Errorf("h2-opts.path = %v", h2["path"])
		}
		wantSlice(t, h2, "host", []string{"h2.example.com"})
	})

	t.Run("http-obfs", func(t *testing.T) {
		p := proxyFromLink(t, specialLinks()["vless-http"])
		wantStr(t, p, "network", "http")
		httpOpts := wantMap(t, p, "http-opts")
		if httpOpts["method"] != "GET" {
			t.Errorf("http-opts.method = %v", httpOpts["method"])
		}
		wantSlice(t, httpOpts, "path", []string{"/obfs"})
		headers, ok := httpOpts["headers"].(map[string]any)
		if !ok {
			t.Fatalf("http-opts.headers = %v", httpOpts["headers"])
		}
		wantSlice(t, headers, "Host", []string{"obfs.example.com"})
	})

	t.Run("httpupgrade", func(t *testing.T) {
		p := proxyFromLink(t, specialLinks()["vless-httpupgrade"])
		// mihomo 没有 network: httpupgrade，必须是 ws + v2ray-http-upgrade。
		wantStr(t, p, "network", "ws")
		ws := wantMap(t, p, "ws-opts")
		if ws["path"] != "/up" {
			t.Errorf("ws-opts.path = %v", ws["path"])
		}
		if v, _ := ws["v2ray-http-upgrade"].(bool); !v {
			t.Errorf("ws-opts.v2ray-http-upgrade = %v，期望 true", ws["v2ray-http-upgrade"])
		}
	})
}

// TestBuildVmessSpecialParams 校验 VMess 的 alterId/cipher/servername/alpn/ws。
func TestBuildVmessSpecialParams(t *testing.T) {
	vmessJSON := `{"v":"2","ps":"VMess-Full","add":"vm.example.com","port":"443",` +
		`"id":"e5b3a0c2-1234-4a5b-8c9d-0123456789ab","aid":"64","scy":"aes-128-gcm",` +
		`"net":"ws","type":"none","host":"vm.example.com","path":"/vm","tls":"tls",` +
		`"sni":"sni.example.com","alpn":"h2,http/1.1","fp":"chrome"}`
	link := "vmess://" + stdBase64(vmessJSON) + "#VMess-Full"
	p := proxyFromLink(t, link)

	wantStr(t, p, "type", "vmess")
	wantStr(t, p, "uuid", "e5b3a0c2-1234-4a5b-8c9d-0123456789ab")
	wantInt(t, p, "alterId", 64)
	wantStr(t, p, "cipher", "aes-128-gcm")
	wantBool(t, p, "tls")
	wantBool(t, p, "udp")
	wantStr(t, p, "servername", "sni.example.com")
	wantStr(t, p, "client-fingerprint", "chrome")
	wantSlice(t, p, "alpn", []string{"h2", "http/1.1"})
	wantStr(t, p, "network", "ws")
	ws := wantMap(t, p, "ws-opts")
	if ws["path"] != "/vm" {
		t.Errorf("ws-opts.path = %v", ws["path"])
	}
}

// TestBuildTrojanSpecialParams 校验 Trojan 的 password/sni/alpn/ws。
func TestBuildTrojanSpecialParams(t *testing.T) {
	p := proxyFromLink(t, specialLinks()["trojan"])
	wantStr(t, p, "type", "trojan")
	wantStr(t, p, "password", "tj-pass")
	wantBool(t, p, "udp")
	wantStr(t, p, "sni", "tj.example.com")
	wantSlice(t, p, "alpn", []string{"h2"})
	wantBool(t, p, "skip-cert-verify")
	wantStr(t, p, "network", "ws")
	ws := wantMap(t, p, "ws-opts")
	if ws["path"] != "/tj" {
		t.Errorf("ws-opts.path = %v", ws["path"])
	}
	// TrojanOption 没有 tls 字段，不要输出（写了也会被静默忽略）。
	if _, exists := p["tls"]; exists {
		t.Errorf("trojan 不应输出 tls 字段: %v", p)
	}
}

// TestBuildSSPluginParams 校验 SS 的 plugin/plugin-opts 结构。
func TestBuildSSPluginParams(t *testing.T) {
	t.Run("obfs", func(t *testing.T) {
		p := proxyFromLink(t, specialLinks()["ss-obfs"])
		wantStr(t, p, "type", "ss")
		wantStr(t, p, "cipher", "aes-256-gcm")
		wantStr(t, p, "password", "ss-pass")
		wantBool(t, p, "udp")
		wantStr(t, p, "plugin", "obfs")
		opts := wantMap(t, p, "plugin-opts")
		if opts["mode"] != "http" || opts["host"] != "bing.com" {
			t.Errorf("plugin-opts = %v", opts)
		}
	})

	t.Run("v2ray-plugin", func(t *testing.T) {
		p := proxyFromLink(t, specialLinks()["ss-v2ray"])
		wantStr(t, p, "plugin", "v2ray-plugin")
		opts := wantMap(t, p, "plugin-opts")
		if opts["mode"] != "websocket" {
			t.Errorf("plugin-opts.mode = %v", opts["mode"])
		}
		if v, _ := opts["tls"].(bool); !v {
			t.Errorf("plugin-opts.tls = %v", opts["tls"])
		}
		if opts["host"] != "v2.example.com" || opts["path"] != "/ws" {
			t.Errorf("plugin-opts = %v", opts)
		}
	})
}

// TestBuildSSRSpecialParams 校验 SSR 的 protocol/obfs/param。
func TestBuildSSRSpecialParams(t *testing.T) {
	p := proxyFromLink(t, specialLinks()["ssr"])
	wantStr(t, p, "type", "ssr")
	wantStr(t, p, "cipher", "aes-256-cfb")
	wantStr(t, p, "password", "ssr-pass")
	wantStr(t, p, "protocol", "auth_aes128_md5")
	wantStr(t, p, "protocol-param", "32:abc")
	wantStr(t, p, "obfs", "tls1.2_ticket_auth")
	wantStr(t, p, "obfs-param", "obfs.example.com")
	wantBool(t, p, "udp")
}

// TestBuildHysteria2SpecialParams 校验 obfs/up/down/ports/hop-interval/pin 映射。
func TestBuildHysteria2SpecialParams(t *testing.T) {
	p := proxyFromLink(t, specialLinks()["hysteria2"])
	wantStr(t, p, "type", "hysteria2")
	wantStr(t, p, "password", "hy2-pass")
	wantStr(t, p, "sni", "hy2.example.com")
	wantStr(t, p, "obfs", "salamander")
	wantStr(t, p, "obfs-password", "obfs-pw")
	wantStr(t, p, "up", "100")
	wantStr(t, p, "down", "500")
	wantStr(t, p, "ports", "443-8443")
	wantStr(t, p, "hop-interval", "30")
	wantSlice(t, p, "alpn", []string{"h3"})
	wantBool(t, p, "skip-cert-verify")
	// hysteria2 链接的 pinSHA256 是 base64(sha256)，mihomo fingerprint 要 hex。
	wantStr(t, p, "fingerprint", strings.Repeat("ab", 32))
}

// TestBuildHysteriaV1SpecialParams 校验 hysteria v1 的 auth-str/up/down/protocol/obfs。
func TestBuildHysteriaV1SpecialParams(t *testing.T) {
	p := proxyFromLink(t, specialLinks()["hysteria"])
	wantStr(t, p, "type", "hysteria")
	wantStr(t, p, "auth-str", "hy-auth")
	wantStr(t, p, "up", "50 Mbps")
	wantStr(t, p, "down", "80 Mbps")
	wantStr(t, p, "sni", "hy.example.com")
	wantStr(t, p, "protocol", "udp")
	wantStr(t, p, "obfs", "xplus")
	wantBool(t, p, "skip-cert-verify")
}

// TestBuildTuicSpecialParams 校验 TUIC 的 congestion/udp-relay-mode/reduce-rtt/alpn。
func TestBuildTuicSpecialParams(t *testing.T) {
	p := proxyFromLink(t, specialLinks()["tuic"])
	wantStr(t, p, "type", "tuic")
	wantStr(t, p, "uuid", "44444444-4444-4444-8444-444444444444")
	wantStr(t, p, "password", "tuic-pass")
	wantStr(t, p, "sni", "tuic.example.com")
	wantStr(t, p, "congestion-controller", "bbr")
	wantStr(t, p, "udp-relay-mode", "quic")
	wantBool(t, p, "reduce-rtt")
	wantBool(t, p, "udp-over-stream")
	wantSlice(t, p, "alpn", []string{"h3"})
	wantBool(t, p, "skip-cert-verify")
}

// TestBuildAnyTLSSpecialParams 校验 AnyTLS 的 password/sni/alpn/client-fingerprint。
func TestBuildAnyTLSSpecialParams(t *testing.T) {
	p := proxyFromLink(t, specialLinks()["anytls"])
	wantStr(t, p, "type", "anytls")
	wantStr(t, p, "password", "anytls-pass")
	wantStr(t, p, "sni", "at.example.com")
	wantStr(t, p, "client-fingerprint", "chrome")
	wantSlice(t, p, "alpn", []string{"h2", "http/1.1"})
	wantBool(t, p, "udp")
	wantBool(t, p, "skip-cert-verify")
}

// TestBuildSSHSpecialParams 校验 SSH 的用户名/密码/私钥/口令/主机密钥算法。
func TestBuildSSHSpecialParams(t *testing.T) {
	p := proxyFromLink(t, specialLinks()["ssh"])
	wantStr(t, p, "type", "ssh")
	wantStr(t, p, "username", "root")
	wantStr(t, p, "password", "ssh-pass")
	wantStr(t, p, "private-key", "PRIVATEKEYDATA")
	wantStr(t, p, "private-key-passphrase", "keypass")
	wantSlice(t, p, "host-key", []string{"ssh-ed25519"})
}

// TestBuildSnellSpecialParams 校验 Snell 的 psk/version/obfs-opts。
func TestBuildSnellSpecialParams(t *testing.T) {
	p := proxyFromLink(t, specialLinks()["snell"])
	wantStr(t, p, "type", "snell")
	wantStr(t, p, "psk", "psk-abc123")
	wantInt(t, p, "version", 4)
	wantBool(t, p, "udp")
	obfs := wantMap(t, p, "obfs-opts")
	if obfs["mode"] != "http" || obfs["host"] != "bing.com" {
		t.Errorf("obfs-opts = %v", obfs)
	}
}

// TestBuildWireGuardSpecialParams 校验 WireGuard 的 ip/ipv6/密钥/mtu/dns/reserved/keepalive。
func TestBuildWireGuardSpecialParams(t *testing.T) {
	p := proxyFromLink(t, specialLinks()["wireguard"])
	wantStr(t, p, "type", "wireguard")
	wantStr(t, p, "private-key", "ERERERERERERERERERERERERERERERERERERERERERE=")
	wantStr(t, p, "public-key", "IiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiI=")
	wantStr(t, p, "pre-shared-key", "MzMzMzMzMzMzMzMzMzMzMzMzMzMzMzMzMzMzMzMzMzM=")
	wantStr(t, p, "ip", "10.66.66.2/32")
	wantStr(t, p, "ipv6", "fd00::2/128")
	wantInt(t, p, "mtu", 1420)
	wantInt(t, p, "persistent-keepalive", 25)
	wantBool(t, p, "remote-dns-resolve")
	wantBool(t, p, "udp")
	wantSlice(t, p, "dns", []string{"1.1.1.1", "8.8.8.8"})
	reserved, ok := p["reserved"].([]any)
	if !ok || len(reserved) != 3 {
		t.Fatalf("reserved = %v，期望 3 字节", p["reserved"])
	}
}

// TestBuildMihomoAcceptsAllProxies 用 mihomo 自己的 adapter.ParseProxy 解码生成的 proxy，
// 保证字段名/类型确实是内核认识的（未知字段会被静默忽略，这里主要兜住“缺必填字段/类型错误”）。
func TestBuildMihomoAcceptsAllProxies(t *testing.T) {
	vmessJSON := `{"v":"2","ps":"VMess-Full","add":"vm.example.com","port":"443",` +
		`"id":"e5b3a0c2-1234-4a5b-8c9d-0123456789ab","aid":"64","scy":"aes-128-gcm",` +
		`"net":"ws","type":"none","host":"vm.example.com","path":"/vm","tls":"tls",` +
		`"sni":"sni.example.com","alpn":"h2,http/1.1","fp":"chrome"}`
	links := specialLinks()
	links["vmess"] = "vmess://" + stdBase64(vmessJSON) + "#VMess-Full"
	// mihomo 的 ssh private-key 语义是「文件路径或内联 PEM」，不是任意私钥串；
	// 这里用密码认证版本验证字段名，private-key/passphrase 的透传在 TestBuildSSHSpecialParams 断言。
	links["ssh"] = "ssh://root:ssh-pass@ssh.example.com:22#SSH-Full"

	cases := []string{
		"vless-reality-vision", "vless-ws-tls", "vless-grpc", "vless-h2",
		"vless-http", "vless-httpupgrade", "vmess", "trojan", "ss-obfs",
		"ss-v2ray", "ssr", "hysteria2", "hysteria", "tuic", "anytls",
		"ssh", "snell", "wireguard", "socks", "https",
	}
	for _, name := range cases {
		t.Run(name, func(t *testing.T) {
			p := proxyFromLink(t, links[name])
			if _, err := adapter.ParseProxy(p); err != nil {
				t.Fatalf("mihomo 拒绝该出站配置: %v\nproxy=%v", err, p)
			}
		})
	}
}

// stdBase64 是标准 base64（带 padding），与真实 vmess 链接一致。
func stdBase64(s string) string {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	buf := make([]byte, 0, len(s)*4/3+4)
	for i := 0; i < len(s); i += 3 {
		var chunk [3]byte
		n := copy(chunk[:], s[i:])
		buf = append(buf, alphabet[chunk[0]>>2])
		buf = append(buf, alphabet[(chunk[0]&0x03)<<4|chunk[1]>>4])
		if n > 1 {
			buf = append(buf, alphabet[(chunk[1]&0x0f)<<2|chunk[2]>>6])
		} else {
			buf = append(buf, '=')
		}
		if n > 2 {
			buf = append(buf, alphabet[chunk[2]&0x3f])
		} else {
			buf = append(buf, '=')
		}
	}
	return string(buf)
}

var _ = types.DefaultSettings

// TestBuildSocksHTTPParams 校验 socks5/http 的用户名密码与 TLS 字段。
func TestBuildSocksHTTPParams(t *testing.T) {
	socks := proxyFromLink(t, specialLinks()["socks"])
	wantStr(t, socks, "type", "socks5")
	wantStr(t, socks, "username", "socksuser")
	wantStr(t, socks, "password", "sockspass")
	wantBool(t, socks, "udp")

	httpProxy := proxyFromLink(t, specialLinks()["https"])
	wantStr(t, httpProxy, "type", "http")
	wantStr(t, httpProxy, "username", "huser")
	wantStr(t, httpProxy, "password", "hpass")
	wantBool(t, httpProxy, "tls")
	wantStr(t, httpProxy, "sni", "http.example.com")
	wantBool(t, httpProxy, "skip-cert-verify")
}

// mihomoOption 返回 mihomo 各协议出站 Option 的结构体类型（用于校验字段名）。
func mihomoOption(proxyType string) any {
	switch proxyType {
	case "vless":
		return &outbound.VlessOption{}
	case "vmess":
		return &outbound.VmessOption{}
	case "trojan":
		return &outbound.TrojanOption{}
	case "ss":
		return &outbound.ShadowSocksOption{}
	case "ssr":
		return &outbound.ShadowSocksROption{}
	case "hysteria2":
		return &outbound.Hysteria2Option{}
	case "hysteria":
		return &outbound.HysteriaOption{}
	case "tuic":
		return &outbound.TuicOption{}
	case "anytls":
		return &outbound.AnyTLSOption{}
	case "ssh":
		return &outbound.SshOption{}
	case "snell":
		return &outbound.SnellOption{}
	case "socks5":
		return &outbound.Socks5Option{}
	case "http":
		return &outbound.HttpOption{}
	case "wireguard":
		return &outbound.WireGuardOption{}
	}
	return nil
}

// proxyTagsOf 递归收集结构体（含匿名嵌入）的 proxy tag。
func proxyTagsOf(t reflect.Type) map[string]bool {
	tags := map[string]bool{}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.Anonymous && f.Type.Kind() == reflect.Struct {
			for tag := range proxyTagsOf(f.Type) {
				tags[tag] = true
			}
			continue
		}
		tag := strings.Split(f.Tag.Get("proxy"), ",")[0]
		if tag != "" && tag != "-" {
			tags[tag] = true
		}
	}
	return tags
}

// TestProxyKeysExistInMihomo 逐个 key 对照 mihomo 的 `proxy:"..."` tag。
// 结构体解码器会静默忽略未知 key（例如把 vless 的 servername 写成 sni 不会报错，
// 但 SNI 会丢失），所以必须显式校验字段名。
func TestProxyKeysExistInMihomo(t *testing.T) {
	vmessJSON := `{"v":"2","ps":"VMess-Full","add":"vm.example.com","port":"443",` +
		`"id":"e5b3a0c2-1234-4a5b-8c9d-0123456789ab","aid":"64","scy":"aes-128-gcm",` +
		`"net":"ws","type":"none","host":"vm.example.com","path":"/vm","tls":"tls",` +
		`"sni":"sni.example.com","alpn":"h2,http/1.1","fp":"chrome"}`
	links := specialLinks()
	links["vmess"] = "vmess://" + stdBase64(vmessJSON) + "#VMess-Full"

	for name, link := range links {
		t.Run(name, func(t *testing.T) {
			p := proxyFromLink(t, link)
			proxyType, _ := p["type"].(string)
			opt := mihomoOption(proxyType)
			if opt == nil {
				t.Fatalf("未知 mihomo 出站类型 %q", proxyType)
			}
			valid := proxyTagsOf(reflect.TypeOf(opt).Elem())
			// type 是 adapter.ParseProxy 自己消费的键，其余 Option 结构体里没有这个 tag。
			valid["type"] = true
			for key := range p {
				if !valid[key] {
					t.Errorf("proxy[%q] 不是 mihomo %s 出站的合法字段（mihomo 会静默忽略）", key, proxyType)
				}
			}
		})
	}
}
