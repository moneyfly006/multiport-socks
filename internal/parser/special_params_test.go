package parser

import (
	"encoding/base64"
	"reflect"
	"strings"
	"testing"

	"github.com/moneyfly006/multiport-socks/internal/types"
)

// specialLink 是一条“真实格式”的分享链接；name 是协议名，link 是原始链接。
type specialLink struct {
	name string
	link string
}

// testUUID 复用 parser_test.go 里的常量前先包一层，避免重复定义。
const specialUUID = "e5b3a0c2-1234-4a5b-8c9d-0123456789ab"

func b64(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }

// specialLinks 覆盖任务要求补齐的每个协议，均为真实客户端（v2rayN/Clash.Meta/Hysteria/Clash Verge）导出的格式。
func specialLinks() []specialLink {
	vmessJSON := `{"v":"2","ps":"VMess-Full","add":"vm.example.com","port":"443",` +
		`"id":"` + specialUUID + `","aid":"64","scy":"aes-128-gcm","net":"ws","type":"none",` +
		`"host":"vm.example.com","path":"/vm","tls":"tls","sni":"sni.example.com",` +
		`"alpn":"h2,http/1.1","fp":"chrome"}`
	ssUser := base64.StdEncoding.EncodeToString([]byte("aes-256-gcm:ss-pass"))
	ssrPayload := strings.Join([]string{
		"ssr.example.com", "8388", "auth_aes128_md5", "aes-256-cfb",
		"tls1.2_ticket_auth", b64("ssr-pass") + "/?",
	}, ":") + "obfsparam=" + b64("obfs.example.com") + "&protoparam=" + b64("32:abc")
	return []specialLink{
		{
			name: "vless-reality-vision",
			link: "vless://" + specialUUID + "@reality.example.com:443" +
				"?encryption=none&flow=xtls-rprx-vision&security=reality" +
				"&sni=www.microsoft.com&fp=chrome" +
				"&pbk=jNXHt1yRo0vDuchQlIP6Z0ZvjT3KtzVI-T4E7RoLJS0&sid=0123abcd" +
				"&type=tcp&headerType=none&packetEncoding=xudp#VLESS-Reality-Vision",
		},
		{
			name: "vless-ws-tls",
			link: "vless://" + specialUUID + "@ws.example.com:443" +
				"?encryption=none&security=tls&sni=cdn.example.com&alpn=h2,http/1.1&fp=chrome" +
				"&type=ws&path=%2Fray&host=cdn.example.com&allowInsecure=1#VLESS-WS",
		},
		{
			name: "vless-grpc",
			link: "vless://" + specialUUID + "@grpc.example.com:443" +
				"?encryption=none&security=tls&sni=grpc.example.com" +
				"&type=grpc&serviceName=my-grpc-svc&mode=gun#VLESS-gRPC",
		},
		{
			name: "vless-h2",
			link: "vless://" + specialUUID + "@h2.example.com:443" +
				"?encryption=none&security=tls&sni=h2.example.com&type=h2&path=%2Fh2&host=h2.example.com#VLESS-H2",
		},
		{
			name: "vless-http-obfs",
			link: "vless://" + specialUUID + "@http.example.com:80" +
				"?encryption=none&security=none&type=tcp&headerType=http&path=%2Fobfs&host=obfs.example.com#VLESS-HTTP",
		},
		{
			name: "vless-httpupgrade",
			link: "vless://" + specialUUID + "@hu.example.com:443" +
				"?encryption=none&security=tls&sni=hu.example.com&type=httpupgrade&path=%2Fup&host=hu.example.com#VLESS-HTTPUpgrade",
		},
		{
			name: "vmess-ws-tls",
			link: "vmess://" + base64.StdEncoding.EncodeToString([]byte(vmessJSON)) + "#VMess-Full",
		},
		{
			name: "trojan-ws-tls",
			link: "trojan://tj-pass@tj.example.com:443" +
				"?security=tls&sni=tj.example.com&type=ws&path=%2Ftj&host=tj.example.com" +
				"&alpn=h2&allowInsecure=1#Trojan-WS",
		},
		{
			name: "ss-obfs-plugin",
			link: "ss://" + ssUser + "@ss.example.com:8388" +
				"?plugin=obfs-local%3Bobfs%3Dhttp%3Bobfs-host%3Dbing.com#SS-Obfs",
		},
		{
			name: "ss-v2ray-plugin",
			link: "ss://" + ssUser + "@ss2.example.com:8388" +
				"?plugin=v2ray-plugin%3Btls%3Bhost%3Dv2.example.com%3Bpath%3D%2Fws#SS-V2Ray",
		},
		{
			name: "ssr-full",
			link: "ssr://" + b64(ssrPayload),
		},
		{
			name: "hysteria2-full",
			link: "hysteria2://hy2-pass@hy2.example.com:443" +
				"?sni=hy2.example.com&insecure=1&obfs=salamander&obfs-password=obfs-pw" +
				"&mport=443-8443&hop-interval=30&up=100&down=500&alpn=h3" +
				"&pinSHA256=q6urq6urq6urq6urq6urq6urq6urq6urq6urq6urq6s#HY2-Full",
		},
		{
			name: "hysteria-v1",
			link: "hysteria://hy.example.com:8443?auth=hy-auth&upmbps=50&downmbps=80" +
				"&sni=hy.example.com&insecure=1&obfs=xplus&protocol=udp&mport=8443-9443#HY-v1",
		},
		{
			name: "tuic-full",
			link: "tuic://44444444-4444-4444-8444-444444444444:tuic-pass@tuic.example.com:443" +
				"?sni=tuic.example.com&alpn=h3&congestion_control=bbr&udp_relay_mode=quic" +
				"&allow_insecure=1&reduce_rtt=1&udp_over_stream=1#TUIC-Full",
		},
		{
			name: "anytls-full",
			link: "anytls://anytls-pass@at.example.com:443" +
				"?sni=at.example.com&alpn=h2,http/1.1&insecure=1&fp=chrome#AnyTLS-Full",
		},
		{
			name: "ssh-full",
			link: "ssh://root:ssh-pass@ssh.example.com:22" +
				"?private-key=PRIVATEKEYDATA&private-key-passphrase=keypass" +
				"&host-key=ssh-ed25519#SSH-Full",
		},
		{
			name: "snell-full",
			link: "snell://psk-abc123@snell.example.com:8388" +
				"?version=4&obfs=http&obfs-host=bing.com&reuse=1#Snell-Full",
		},
		{
			name: "wireguard-full",
			link: "wireguard://ERERERERERERERERERERERERERERERERERERERERERE%3D@wg.example.com:51820" +
				"?publickey=IiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiI%3D" +
				"&presharedkey=MzMzMzMzMzMzMzMzMzMzMzMzMzMzMzMzMzMzMzMzMzM%3D" +
				"&address=10.66.66.2%2F32%2Cfd00%3A%3A2%2F128&mtu=1420" +
				"&dns=1.1.1.1%2C8.8.8.8&reserved=0%2C0%2C0&persistentkeepalive=25#WG-Full",
		},
		{
			name: "https-proxy",
			link: "https://huser:hpass@http.example.com:8443?sni=http.example.com&allowInsecure=1#HTTPS-Proxy",
		},
	}
}

// parseSpecial 解析单条链接并返回节点。
func parseSpecial(t *testing.T, link string) *types.Node {
	t.Helper()
	nodes, err := Parse([]byte(link + "\n"))
	if err != nil {
		t.Fatalf("Parse(%q): %v", link, err)
	}
	if len(nodes) != 1 {
		t.Fatalf("Parse(%q) 得到 %d 个节点，期望 1", link, len(nodes))
	}
	return &nodes[0]
}

func specialLinkOf(t *testing.T, name string) string {
	t.Helper()
	for _, l := range specialLinks() {
		if l.name == name {
			return l.link
		}
	}
	t.Fatalf("测试链接 %q 未定义", name)
	return ""
}

// TestParseVlessSpecialParams 校验 VLESS 的 flow/reality/fp/servername/alpn/encryption/packet-encoding
// 以及 ws/grpc/h2/http/httpupgrade 各传输参数都进了 Raw。
func TestParseVlessSpecialParams(t *testing.T) {
	t.Run("reality-vision", func(t *testing.T) {
		n := parseSpecial(t, specialLinkOf(t, "vless-reality-vision"))
		if n.Protocol != "vless" {
			t.Fatalf("protocol = %q", n.Protocol)
		}
		if n.Credential != specialUUID || rawString(t, n, "uuid") != specialUUID {
			t.Fatalf("uuid = %q / raw %q", n.Credential, rawOptionalString(n, "uuid"))
		}
		if got := rawString(t, n, "flow"); got != "xtls-rprx-vision" {
			t.Errorf("flow = %q", got)
		}
		if got := rawString(t, n, "security"); got != "reality" {
			t.Errorf("security = %q", got)
		}
		if !rawBool(t, n, "reality") {
			t.Errorf("reality 标记缺失")
		}
		if got := rawString(t, n, "pbk"); got != "jNXHt1yRo0vDuchQlIP6Z0ZvjT3KtzVI-T4E7RoLJS0" {
			t.Errorf("pbk = %q", got)
		}
		if got := rawString(t, n, "sid"); got != "0123abcd" {
			t.Errorf("sid = %q", got)
		}
		if got := rawString(t, n, "sni"); got != "www.microsoft.com" {
			t.Errorf("sni = %q", got)
		}
		if got := rawString(t, n, "fingerprint"); got != "chrome" {
			t.Errorf("fingerprint = %q", got)
		}
		if got := rawString(t, n, "encryption"); got != "none" {
			t.Errorf("encryption = %q", got)
		}
		if got := rawString(t, n, "packetEncoding"); got != "xudp" {
			t.Errorf("packetEncoding = %q", got)
		}
		if got := rawString(t, n, "network"); got != "tcp" {
			t.Errorf("network = %q", got)
		}
	})

	t.Run("ws-tls", func(t *testing.T) {
		n := parseSpecial(t, specialLinkOf(t, "vless-ws-tls"))
		if got := rawString(t, n, "network"); got != "ws" {
			t.Errorf("network = %q", got)
		}
		if got := rawString(t, n, "wsPath"); got != "/ray" {
			t.Errorf("wsPath = %q", got)
		}
		if got := rawString(t, n, "wsHost"); got != "cdn.example.com" {
			t.Errorf("wsHost = %q", got)
		}
		if got := rawStrings(t, n, "alpn"); !reflect.DeepEqual(got, []string{"h2", "http/1.1"}) {
			t.Errorf("alpn = %v", got)
		}
		if !rawBool(t, n, "allowInsecure") {
			t.Errorf("allowInsecure = false")
		}
		if got := rawString(t, n, "security"); got != "tls" {
			t.Errorf("security = %q", got)
		}
	})

	t.Run("grpc", func(t *testing.T) {
		n := parseSpecial(t, specialLinkOf(t, "vless-grpc"))
		if got := rawString(t, n, "network"); got != "grpc" {
			t.Errorf("network = %q", got)
		}
		if got := rawString(t, n, "grpcService"); got != "my-grpc-svc" {
			t.Errorf("grpcService = %q", got)
		}
		if got := rawString(t, n, "grpcMode"); got != "gun" {
			t.Errorf("grpcMode = %q", got)
		}
	})

	t.Run("h2", func(t *testing.T) {
		n := parseSpecial(t, specialLinkOf(t, "vless-h2"))
		if got := rawString(t, n, "network"); got != "h2" {
			t.Errorf("network = %q", got)
		}
		if got := rawString(t, n, "h2Path"); got != "/h2" {
			t.Errorf("h2Path = %q", got)
		}
		if got := rawString(t, n, "h2Host"); got != "h2.example.com" {
			t.Errorf("h2Host = %q", got)
		}
	})

	t.Run("tcp-http-obfs", func(t *testing.T) {
		n := parseSpecial(t, specialLinkOf(t, "vless-http-obfs"))
		// xray 的 tcp+headerType=http 在 mihomo 里是 network: http。
		if got := rawString(t, n, "network"); got != "http" {
			t.Errorf("network = %q", got)
		}
		if got := rawString(t, n, "headerType"); got != "http" {
			t.Errorf("headerType = %q", got)
		}
		if got := rawString(t, n, "h2Path"); got != "/obfs" {
			t.Errorf("h2Path = %q", got)
		}
		if got := rawString(t, n, "h2Host"); got != "obfs.example.com" {
			t.Errorf("h2Host = %q", got)
		}
	})

	t.Run("httpupgrade", func(t *testing.T) {
		n := parseSpecial(t, specialLinkOf(t, "vless-httpupgrade"))
		if got := rawString(t, n, "network"); got != "httpupgrade" {
			t.Errorf("network = %q", got)
		}
		if !rawBool(t, n, "httpUpgrade") {
			t.Errorf("httpUpgrade 标记缺失")
		}
		if got := rawString(t, n, "wsPath"); got != "/up" {
			t.Errorf("wsPath = %q", got)
		}
	})

	t.Run("missing-uuid-is-rejected", func(t *testing.T) {
		if _, err := Parse([]byte("vless://@1.2.3.4:443?encryption=none#no-uuid\n")); err == nil {
			t.Fatal("缺少 uuid 的 vless 链接应解析失败")
		}
	})
}

// TestParseVmessSpecialParams 校验 VMess 的 alterId/cipher/tls/sni/alpn/fp 与 ws 传输。
func TestParseVmessSpecialParams(t *testing.T) {
	n := parseSpecial(t, specialLinkOf(t, "vmess-ws-tls"))
	if n.Protocol != "vmess" || n.Server != "vm.example.com" || n.Port != 443 {
		t.Fatalf("节点基础字段错误: %+v", n)
	}
	if n.Credential != specialUUID {
		t.Errorf("credential = %q", n.Credential)
	}
	if got := rawInt(t, n, "alterId"); got != 64 {
		t.Errorf("alterId = %d", got)
	}
	if got := rawString(t, n, "cipher"); got != "aes-128-gcm" {
		t.Errorf("cipher = %q", got)
	}
	if got := rawString(t, n, "security"); got != "tls" {
		t.Errorf("security = %q", got)
	}
	if !rawBool(t, n, "tls") {
		t.Errorf("tls 标记缺失")
	}
	if got := rawString(t, n, "sni"); got != "sni.example.com" {
		t.Errorf("sni = %q", got)
	}
	if got := rawString(t, n, "fingerprint"); got != "chrome" {
		t.Errorf("fingerprint = %q", got)
	}
	if got := rawStrings(t, n, "alpn"); !reflect.DeepEqual(got, []string{"h2", "http/1.1"}) {
		t.Errorf("alpn = %v", got)
	}
	if got := rawString(t, n, "network"); got != "ws" {
		t.Errorf("network = %q", got)
	}
	if got := rawString(t, n, "wsPath"); got != "/vm" {
		t.Errorf("wsPath = %q", got)
	}
	if got := rawString(t, n, "wsHost"); got != "vm.example.com" {
		t.Errorf("wsHost = %q", got)
	}
}

// TestParseTrojanSpecialParams 校验 Trojan 的 password/sni/alpn/ws 传输。
func TestParseTrojanSpecialParams(t *testing.T) {
	n := parseSpecial(t, specialLinkOf(t, "trojan-ws-tls"))
	if n.Protocol != "trojan" {
		t.Fatalf("protocol = %q", n.Protocol)
	}
	if n.Credential != "tj-pass" || rawString(t, n, "password") != "tj-pass" {
		t.Fatalf("password = %q", rawOptionalString(n, "password"))
	}
	if got := rawString(t, n, "security"); got != "tls" {
		t.Errorf("security = %q", got)
	}
	if got := rawString(t, n, "sni"); got != "tj.example.com" {
		t.Errorf("sni = %q", got)
	}
	if got := rawStrings(t, n, "alpn"); !reflect.DeepEqual(got, []string{"h2"}) {
		t.Errorf("alpn = %v", got)
	}
	if !rawBool(t, n, "allowInsecure") {
		t.Errorf("allowInsecure = false")
	}
	if got := rawString(t, n, "network"); got != "ws" {
		t.Errorf("network = %q", got)
	}
	if got := rawString(t, n, "wsPath"); got != "/tj" {
		t.Errorf("wsPath = %q", got)
	}
	if got := rawString(t, n, "wsHost"); got != "tj.example.com" {
		t.Errorf("wsHost = %q", got)
	}
}

// TestParseSSPluginParams 校验 Shadowsocks 的 plugin 被拆成 mihomo 的 plugin + plugin-opts。
func TestParseSSPluginParams(t *testing.T) {
	t.Run("obfs", func(t *testing.T) {
		n := parseSpecial(t, specialLinkOf(t, "ss-obfs-plugin"))
		if got := rawString(t, n, "method"); got != "aes-256-gcm" {
			t.Errorf("method = %q", got)
		}
		if got := rawString(t, n, "password"); got != "ss-pass" {
			t.Errorf("password = %q", got)
		}
		if got := rawString(t, n, "pluginName"); got != "obfs" {
			t.Errorf("pluginName = %q", got)
		}
		opts, ok := n.Raw["pluginOpts"].(map[string]any)
		if !ok {
			t.Fatalf("pluginOpts 缺失: %v", n.Raw)
		}
		if opts["mode"] != "http" || opts["host"] != "bing.com" {
			t.Errorf("pluginOpts = %v", opts)
		}
	})

	t.Run("v2ray-plugin", func(t *testing.T) {
		n := parseSpecial(t, specialLinkOf(t, "ss-v2ray-plugin"))
		if got := rawString(t, n, "pluginName"); got != "v2ray-plugin" {
			t.Errorf("pluginName = %q", got)
		}
		opts, ok := n.Raw["pluginOpts"].(map[string]any)
		if !ok {
			t.Fatalf("pluginOpts 缺失: %v", n.Raw)
		}
		if opts["mode"] != "websocket" || opts["tls"] != true ||
			opts["host"] != "v2.example.com" || opts["path"] != "/ws" {
			t.Errorf("pluginOpts = %v", opts)
		}
	})
}

// TestParseSSRSpecialParams 校验 SSR 的 protocol/obfs 及 param。
func TestParseSSRSpecialParams(t *testing.T) {
	n := parseSpecial(t, specialLinkOf(t, "ssr-full"))
	if n.Protocol != "ssr" || n.Server != "ssr.example.com" || n.Port != 8388 {
		t.Fatalf("节点基础字段错误: %+v", n)
	}
	if got := rawString(t, n, "method"); got != "aes-256-cfb" {
		t.Errorf("method = %q", got)
	}
	if got := rawString(t, n, "password"); got != "ssr-pass" {
		t.Errorf("password = %q", got)
	}
	if got := rawString(t, n, "protocol"); got != "auth_aes128_md5" {
		t.Errorf("protocol = %q", got)
	}
	if got := rawString(t, n, "protocolParam"); got != "32:abc" {
		t.Errorf("protocolParam = %q", got)
	}
	if got := rawString(t, n, "obfs"); got != "tls1.2_ticket_auth" {
		t.Errorf("obfs = %q", got)
	}
	if got := rawString(t, n, "obfsParam"); got != "obfs.example.com" {
		t.Errorf("obfsParam = %q", got)
	}
}

// TestParseHysteria2SpecialParams 校验 obfs/up/down/ports/hop-interval/alpn/pinSHA256。
func TestParseHysteria2SpecialParams(t *testing.T) {
	n := parseSpecial(t, specialLinkOf(t, "hysteria2-full"))
	if n.Protocol != "hysteria2" || n.Credential != "hy2-pass" {
		t.Fatalf("节点基础字段错误: %+v", n)
	}
	if got := rawString(t, n, "obfs"); got != "salamander" {
		t.Errorf("obfs = %q", got)
	}
	if got := rawString(t, n, "obfsPassword"); got != "obfs-pw" {
		t.Errorf("obfsPassword = %q", got)
	}
	if got := rawString(t, n, "up"); got != "100" {
		t.Errorf("up = %q", got)
	}
	if got := rawString(t, n, "down"); got != "500" {
		t.Errorf("down = %q", got)
	}
	if got := rawString(t, n, "ports"); got != "443-8443" {
		t.Errorf("ports = %q", got)
	}
	if got := rawString(t, n, "hopInterval"); got != "30" {
		t.Errorf("hopInterval = %q", got)
	}
	if got := rawStrings(t, n, "alpn"); !reflect.DeepEqual(got, []string{"h3"}) {
		t.Errorf("alpn = %v", got)
	}
	if got := rawString(t, n, "pinSHA256"); got != "q6urq6urq6urq6urq6urq6urq6urq6urq6urq6urq6s" {
		t.Errorf("pinSHA256 = %q", got)
	}
	if !rawBool(t, n, "allowInsecure") {
		t.Errorf("allowInsecure = false")
	}
}

// TestParseTuicSpecialParams 校验 congestion/udp-relay-mode/reduce-rtt/udp-over-stream/alpn。
func TestParseTuicSpecialParams(t *testing.T) {
	n := parseSpecial(t, specialLinkOf(t, "tuic-full"))
	if n.Protocol != "tuic" {
		t.Fatalf("protocol = %q", n.Protocol)
	}
	if got := rawString(t, n, "uuid"); got != "44444444-4444-4444-8444-444444444444" {
		t.Errorf("uuid = %q", got)
	}
	if got := rawString(t, n, "password"); got != "tuic-pass" {
		t.Errorf("password = %q", got)
	}
	if got := rawString(t, n, "congestion"); got != "bbr" {
		t.Errorf("congestion = %q", got)
	}
	if got := rawString(t, n, "udpRelayMode"); got != "quic" {
		t.Errorf("udpRelayMode = %q", got)
	}
	if !rawBool(t, n, "reduceRtt") {
		t.Errorf("reduceRtt = false")
	}
	if !rawBool(t, n, "udpOverStream") {
		t.Errorf("udpOverStream = false")
	}
	if got := rawStrings(t, n, "alpn"); !reflect.DeepEqual(got, []string{"h3"}) {
		t.Errorf("alpn = %v", got)
	}
	if !rawBool(t, n, "allowInsecure") {
		t.Errorf("allowInsecure = false")
	}
}

// TestParseAnyTLSSpecialParams 校验 password/sni/alpn/fp。
func TestParseAnyTLSSpecialParams(t *testing.T) {
	n := parseSpecial(t, specialLinkOf(t, "anytls-full"))
	if n.Protocol != "anytls" || n.Credential != "anytls-pass" {
		t.Fatalf("节点基础字段错误: %+v", n)
	}
	if got := rawString(t, n, "sni"); got != "at.example.com" {
		t.Errorf("sni = %q", got)
	}
	if got := rawString(t, n, "fingerprint"); got != "chrome" {
		t.Errorf("fingerprint = %q", got)
	}
	if got := rawStrings(t, n, "alpn"); !reflect.DeepEqual(got, []string{"h2", "http/1.1"}) {
		t.Errorf("alpn = %v", got)
	}
	if !rawBool(t, n, "allowInsecure") {
		t.Errorf("allowInsecure = false")
	}
}

// TestParseSSHSpecialParams 校验 username/password/private-key/passphrase/host-key。
func TestParseSSHSpecialParams(t *testing.T) {
	n := parseSpecial(t, specialLinkOf(t, "ssh-full"))
	if n.Protocol != "ssh" {
		t.Fatalf("protocol = %q", n.Protocol)
	}
	if got := rawString(t, n, "username"); got != "root" {
		t.Errorf("username = %q", got)
	}
	if got := rawString(t, n, "password"); got != "ssh-pass" {
		t.Errorf("password = %q", got)
	}
	if got := rawString(t, n, "privateKey"); got != "PRIVATEKEYDATA" {
		t.Errorf("privateKey = %q", got)
	}
	if got := rawString(t, n, "privateKeyPassphrase"); got != "keypass" {
		t.Errorf("privateKeyPassphrase = %q", got)
	}
	if got := rawStrings(t, n, "hostKey"); !reflect.DeepEqual(got, []string{"ssh-ed25519"}) {
		t.Errorf("hostKey = %v", got)
	}
}

// TestParseSnellSpecialParams 校验 psk/version/obfs/obfs-host/reuse。
func TestParseSnellSpecialParams(t *testing.T) {
	n := parseSpecial(t, specialLinkOf(t, "snell-full"))
	if n.Protocol != "snell" || n.Credential != "psk-abc123" {
		t.Fatalf("节点基础字段错误: %+v", n)
	}
	if got := rawString(t, n, "psk"); got != "psk-abc123" {
		t.Errorf("psk = %q", got)
	}
	if got := rawString(t, n, "version"); got != "4" {
		t.Errorf("version = %q", got)
	}
	if got := rawString(t, n, "obfs"); got != "http" {
		t.Errorf("obfs = %q", got)
	}
	if got := rawString(t, n, "obfsHost"); got != "bing.com" {
		t.Errorf("obfsHost = %q", got)
	}
	if !rawBool(t, n, "reuse") {
		t.Errorf("reuse = false")
	}
}

// TestParseWireGuardSpecialParams 校验私钥/公钥/PSK/IPv4+IPv6/MTU/DNS/reserved/keepalive。
func TestParseWireGuardSpecialParams(t *testing.T) {
	n := parseSpecial(t, specialLinkOf(t, "wireguard-full"))
	if n.Protocol != "wireguard" || n.Server != "wg.example.com" || n.Port != 51820 {
		t.Fatalf("节点基础字段错误: %+v", n)
	}
	if got := rawString(t, n, "privatekey"); got != "ERERERERERERERERERERERERERERERERERERERERERE=" {
		t.Errorf("privatekey = %q", got)
	}
	if got := rawString(t, n, "publickey"); got != "IiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiI=" {
		t.Errorf("publickey = %q", got)
	}
	if got := rawString(t, n, "presharedkey"); got != "MzMzMzMzMzMzMzMzMzMzMzMzMzMzMzMzMzMzMzMzMzM=" {
		t.Errorf("presharedkey = %q", got)
	}
	if got := rawString(t, n, "address"); got != "10.66.66.2/32,fd00::2/128" {
		t.Errorf("address = %q", got)
	}
	if got := rawString(t, n, "mtu"); got != "1420" {
		t.Errorf("mtu = %q", got)
	}
	if got := rawString(t, n, "dns"); got != "1.1.1.1,8.8.8.8" {
		t.Errorf("dns = %q", got)
	}
	if got := rawString(t, n, "reserved"); got != "0,0,0" {
		t.Errorf("reserved = %q", got)
	}
	if got := rawString(t, n, "persistentkeepalive"); got != "25" {
		t.Errorf("persistentkeepalive = %q", got)
	}
}

// TestParseHTTPSProxyTLS 校验 https:// 分享链接被当成 http + TLS。
func TestParseHTTPSProxyTLS(t *testing.T) {
	n := parseSpecial(t, specialLinkOf(t, "https-proxy"))
	if n.Protocol != "http" {
		t.Fatalf("protocol = %q", n.Protocol)
	}
	if !rawBool(t, n, "tls") {
		t.Errorf("https 链接应标记 tls=true")
	}
	if got := rawString(t, n, "sni"); got != "http.example.com" {
		t.Errorf("sni = %q", got)
	}
}

// TestParseHysteriaV1SpecialParams 校验 hysteria v1 的 auth/up/down/obfs/protocol/ports。
func TestParseHysteriaV1SpecialParams(t *testing.T) {
	n := parseSpecial(t, specialLinkOf(t, "hysteria-v1"))
	if n.Protocol != "hysteria" {
		t.Fatalf("protocol = %q", n.Protocol)
	}
	if got := rawString(t, n, "auth"); got != "hy-auth" {
		t.Errorf("auth = %q", got)
	}
	if got := rawString(t, n, "up"); got != "50 Mbps" {
		t.Errorf("up = %q", got)
	}
	if got := rawString(t, n, "down"); got != "80 Mbps" {
		t.Errorf("down = %q", got)
	}
	if got := rawString(t, n, "sni"); got != "hy.example.com" {
		t.Errorf("sni = %q", got)
	}
	if got := rawString(t, n, "obfs"); got != "xplus" {
		t.Errorf("obfs = %q", got)
	}
	if got := rawString(t, n, "protocol"); got != "udp" {
		t.Errorf("protocol = %q", got)
	}
	if got := rawString(t, n, "ports"); got != "8443-9443" {
		t.Errorf("ports = %q", got)
	}
	if !rawBool(t, n, "allowInsecure") {
		t.Errorf("allowInsecure = false")
	}
}
