// Package configgen 生成 mihomo 配置 YAML。
package configgen

import (
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/metacubex/mihomo/hub/executor"
	"gopkg.in/yaml.v3"

	"github.com/moneyfly006/multiport-socks/internal/types"
)

type mihomoConfig struct {
	// 显式关闭默认单端口入站，避免额外监听 7890/7891。
	Port        int              `yaml:"port"`
	SocksPort   int              `yaml:"socks-port"`
	MixedPort   int              `yaml:"mixed-port"`
	AllowLan    bool             `yaml:"allow-lan"`
	BindAddress string           `yaml:"bind-address"`
	Mode        string           `yaml:"mode"`
	LogLevel    string           `yaml:"log-level"`
	IPv6        bool             `yaml:"ipv6"`
	DNS         map[string]any   `yaml:"dns"`
	Proxies     []map[string]any `yaml:"proxies"`
	Listeners   []map[string]any `yaml:"listeners"`
	Rules       []string         `yaml:"rules"`
}

// reservedNames 是 mihomo 内置出站名，节点重名会让配置非法或误指向内置策略。
var reservedNames = map[string]bool{
	"DIRECT": true, "REJECT": true, "REJECT-DROP": true, "PASS": true,
	"COMPATIBLE": true, "GLOBAL": true,
}

// Build 生成 mihomo 配置。
func Build(s types.Settings, nodes []types.Node, ports map[string]int) ([]byte, error) {
	if len(nodes) == 0 {
		return nil, fmt.Errorf("没有节点")
	}
	dnsMode := s.DNSMode
	if dnsMode != "redir-host" && dnsMode != "fake-ip" {
		dnsMode = "fake-ip"
	}
	cfg := mihomoConfig{
		Port:        0,
		SocksPort:   0,
		MixedPort:   0,
		AllowLan:    false,
		BindAddress: "127.0.0.1",
		Mode:        "rule",
		LogLevel:    "warning",
		IPv6:        false,
		DNS: map[string]any{
			"enable": true, "enhanced-mode": dnsMode,
			"fake-ip-range":      "198.18.0.1/16",
			"default-nameserver": []string{"114.114.114.114", "8.8.8.8"},
			"nameserver":         []string{"https://doh.pub/dns-query", "https://dns.alidns.com/dns-query"},
		},
		Rules: []string{"MATCH,DIRECT"},
	}
	// 节点名去重 + 合法化：mihomo 的 listeners[].proxy 必须是存在的、唯一的出站名。
	names := make(map[string]string, len(nodes))
	usedNames := make(map[string]bool, len(nodes))
	for _, n := range nodes {
		base := sanitizeName(n.Name)
		if base == "" {
			base = sanitizeName(n.Server)
		}
		if base == "" {
			base = "node"
		}
		names[n.ID] = uniqueName(base, usedNames)
	}

	// 稳定输出：按端口排序
	ordered := append([]types.Node(nil), nodes...)
	sort.SliceStable(ordered, func(i, j int) bool {
		if ports[ordered[i].ID] != ports[ordered[j].ID] {
			return ports[ordered[i].ID] < ports[ordered[j].ID]
		}
		return ordered[i].Name < ordered[j].Name
	})
	for _, n := range ordered {
		port, ok := ports[n.ID]
		if !ok {
			continue
		}
		p := proxyOf(n, names[n.ID])
		if p == nil {
			continue
		}
		cfg.Proxies = append(cfg.Proxies, p)
		cfg.Listeners = append(cfg.Listeners, map[string]any{
			"name":   fmt.Sprintf("node-%d", port),
			"type":   "mixed",
			"listen": "127.0.0.1",
			"port":   port,
			"proxy":  names[n.ID],
			"udp":    true,
		})
	}
	if len(cfg.Proxies) == 0 {
		return nil, fmt.Errorf("没有可生成的节点（协议均不支持）")
	}
	return yaml.Marshal(cfg)
}

// proxyOf 把 types.Node 转成 mihomo proxy 配置；不支持返回 nil。
//
// 字段名严格对齐 mihomo v1.19.34 adapter/outbound/*.go 的 `proxy:"..."` tag：
//   - vless/vmess 的 SNI 是 servername（不是 sni），uTLS 指纹是 client-fingerprint；
//   - trojan/hysteria2/tuic/anytls 的 SNI 是 sni；
//   - mihomo 没有 network: httpupgrade，用 ws + ws-opts.v2ray-http-upgrade 表示；
//   - ss 的 plugin 必须拆成 plugin + plugin-opts（plugin-opts 用 obfs tag：mode/host/path/tls/mux…）。
func proxyOf(n types.Node, name string) map[string]any {
	r := n.Raw

	str := func(k string) string {
		if v, ok := r[k]; ok {
			if s, ok := v.(string); ok {
				return s
			}
		}
		return ""
	}
	boo := func(k string) bool {
		switch v := r[k].(type) {
		case bool:
			return v
		case string:
			return v == "1" || v == "true" || v == "yes"
		}
		return false
	}
	num := func(k string) int {
		switch v := r[k].(type) {
		case int:
			return v
		case int64:
			return int(v)
		case float64:
			return int(v)
		case string:
			i, _ := strconv.Atoi(v)
			return i
		}
		return 0
	}
	list := func(k string) []string {
		switch v := r[k].(type) {
		case []string:
			return v
		case []any:
			out := make([]string, 0, len(v))
			for _, item := range v {
				if s := anyString(item); s != "" {
					out = append(out, s)
				}
			}
			return out
		case string:
			return splitList(v)
		}
		return nil
	}

	base := map[string]any{"name": name, "server": n.Server, "port": n.Port}

	security := strings.ToLower(str("security"))
	tlsOn := security == "tls" || security == "reality" || boo("tls")
	sni := firstNonEmptyStr(str("sni"), str("servername"))
	fp := str("fingerprint")
	alpn := list("alpn")
	skipVerify := boo("allowInsecure")

	// tlsOpts 写入 mihomo 各出站的 TLS 公共字段。
	// sniKey：vless/vmess 是 servername，其余协议是 sni。
	tlsOpts := func(p map[string]any, sniKey string) {
		if sni != "" {
			p[sniKey] = sni
		}
		if len(alpn) > 0 {
			p["alpn"] = alpn
		}
		if fp != "" {
			p["client-fingerprint"] = fp
		}
		if skipVerify {
			p["skip-cert-verify"] = true
		}
	}
	realityOpts := func(p map[string]any) {
		if security != "reality" {
			return
		}
		ro := map[string]any{"public-key": str("pbk")}
		if sid := str("sid"); sid != "" {
			ro["short-id"] = sid
		}
		p["reality-opts"] = ro
		p["tls"] = true
	}
	// transport 按 mihomo 的 network 写法生成对应 opts。
	// http/h2 只有 vless/vmess 支持；trojan 只有 ws/grpc，其余传输退化为 tcp。
	transport := func(p map[string]any, supportHTTP2 bool) {
		network := strings.ToLower(str("network"))
		switch network {
		case "ws", "httpupgrade":
			opts := map[string]any{}
			if path := str("wsPath"); path != "" {
				opts["path"] = path
			}
			if host := str("wsHost"); host != "" {
				opts["headers"] = map[string]string{"Host": host}
			}
			if ed := num("wsEarlyData"); ed > 0 {
				opts["max-early-data"] = ed
				opts["early-data-header-name"] = "Sec-WebSocket-Protocol"
			}
			// mihomo 没有 network: httpupgrade，用 ws + v2ray-http-upgrade 表示。
			if network == "httpupgrade" || boo("httpUpgrade") {
				opts["v2ray-http-upgrade"] = true
			}
			p["network"] = "ws"
			p["ws-opts"] = opts
		case "grpc":
			p["network"] = "grpc"
			opts := map[string]any{}
			if svc := str("grpcService"); svc != "" {
				opts["grpc-service-name"] = svc
			}
			p["grpc-opts"] = opts
		case "h2":
			if !supportHTTP2 {
				p["network"] = "tcp"
				return
			}
			p["network"] = "h2"
			opts := map[string]any{}
			if path := str("h2Path"); path != "" {
				opts["path"] = path
			}
			if hosts := list("h2Host"); len(hosts) > 0 {
				opts["host"] = hosts
			}
			p["h2-opts"] = opts
		case "http":
			if !supportHTTP2 {
				p["network"] = "tcp"
				return
			}
			p["network"] = "http"
			path := firstNonEmptyStr(str("h2Path"), str("httpPath"), "/")
			opts := map[string]any{
				"method": "GET",
				"path":   []string{path},
			}
			if hosts := list("h2Host"); len(hosts) > 0 {
				opts["headers"] = map[string][]string{"Host": hosts}
			}
			p["http-opts"] = opts
		default:
			p["network"] = "tcp"
		}
	}

	switch n.Protocol {
	case "vless":
		p := clone(base)
		p["type"] = "vless"
		p["uuid"] = firstNonEmptyStr(n.Credential, str("uuid"))
		p["udp"] = true
		if tlsOn {
			p["tls"] = true
			tlsOpts(p, "servername")
		}
		realityOpts(p)
		if flow := str("flow"); flow != "" {
			p["flow"] = flow
		}
		if enc := str("encryption"); enc != "" {
			p["encryption"] = enc
		}
		// packet-encoding：xray 的 xudp/packetaddr 语义，mihomo 用同一字段。
		if pe := str("packetEncoding"); pe != "" {
			p["packet-encoding"] = pe
		}
		transport(p, true)
		return p
	case "vmess":
		p := clone(base)
		p["type"] = "vmess"
		p["uuid"] = firstNonEmptyStr(n.Credential, str("uuid"))
		// alterId/cipher 是 VmessOption 的非 omitempty 字段，必须显式给出。
		p["alterId"] = num("alterId")
		p["cipher"] = firstNonEmptyStr(str("cipher"), "auto")
		p["udp"] = true
		if tlsOn {
			p["tls"] = true
			tlsOpts(p, "servername")
		}
		realityOpts(p)
		if pe := str("packetEncoding"); pe != "" {
			p["packet-encoding"] = pe
		}
		transport(p, true)
		return p
	case "trojan":
		p := clone(base)
		p["type"] = "trojan"
		p["password"] = str("password")
		p["udp"] = true
		// mihomo 的 trojan 出站始终 TLS，TrojanOption 没有 tls 开关（不要写 tls 字段）。
		if sni != "" {
			p["sni"] = sni
		}
		if len(alpn) > 0 {
			p["alpn"] = alpn
		}
		if fp != "" {
			p["client-fingerprint"] = fp
		}
		if skipVerify {
			p["skip-cert-verify"] = true
		}
		realityOpts(p)
		transport(p, false)
		return p
	case "ss":
		p := clone(base)
		p["type"] = "ss"
		p["cipher"] = str("method")
		p["password"] = str("password")
		p["udp"] = true
		if plugin, opts := pluginOf(r); plugin != "" && len(opts) > 0 {
			p["plugin"] = plugin
			p["plugin-opts"] = opts
		}
		return p
	case "ssr":
		p := clone(base)
		p["type"] = "ssr"
		p["cipher"] = firstNonEmptyStr(str("method"), "none")
		p["password"] = str("password")
		p["protocol"] = firstNonEmptyStr(str("protocol"), "origin")
		p["obfs"] = firstNonEmptyStr(str("obfs"), "plain")
		if v := str("protocolParam"); v != "" {
			p["protocol-param"] = v
		}
		if v := str("obfsParam"); v != "" {
			p["obfs-param"] = v
		}
		p["udp"] = true
		return p
	case "hysteria2":
		p := clone(base)
		p["type"] = "hysteria2"
		p["password"] = str("password")
		if sni != "" {
			p["sni"] = sni
		}
		if len(alpn) > 0 {
			p["alpn"] = alpn
		}
		if skipVerify {
			p["skip-cert-verify"] = true
		}
		// hysteria2 链接里的 pinSHA256 是 base64(sha256)，而 mihomo 的 fingerprint
		// 是证书 pin（hex sha256）。转不出来时宁可不输出，避免内核报错。
		if pin := certPinHex(str("pinSHA256")); pin != "" {
			p["fingerprint"] = pin
		}
		// mihomo 要求 obfs 与 obfs-password 成对出现，否则内核启动失败。
		if obfs := str("obfs"); obfs != "" {
			if pw := str("obfsPassword"); pw != "" {
				p["obfs"] = obfs
				p["obfs-password"] = pw
			}
		}
		if up := str("up"); up != "" {
			p["up"] = up
		}
		if down := str("down"); down != "" {
			p["down"] = down
		}
		if ports := str("ports"); ports != "" {
			p["ports"] = ports
		}
		if hop := str("hopInterval"); hop != "" {
			p["hop-interval"] = hop
		}
		return p
	case "tuic":
		p := clone(base)
		p["type"] = "tuic"
		p["uuid"] = str("uuid")
		p["password"] = str("password")
		if sni != "" {
			p["sni"] = sni
		}
		if len(alpn) > 0 {
			p["alpn"] = alpn
		}
		if c := str("congestion"); c != "" {
			p["congestion-controller"] = c
		}
		if m := str("udpRelayMode"); m != "" {
			p["udp-relay-mode"] = m
		}
		if boo("reduceRtt") {
			p["reduce-rtt"] = true
		}
		if boo("disableSni") {
			p["disable-sni"] = true
		}
		if boo("udpOverStream") {
			p["udp-over-stream"] = true
		}
		if skipVerify {
			p["skip-cert-verify"] = true
		}
		return p
	case "anytls":
		p := clone(base)
		p["type"] = "anytls"
		p["password"] = str("password")
		p["udp"] = true
		if sni != "" {
			p["sni"] = sni
		}
		if len(alpn) > 0 {
			p["alpn"] = alpn
		}
		if fp != "" {
			p["client-fingerprint"] = fp
		}
		if skipVerify {
			p["skip-cert-verify"] = true
		}
		return p
	case "hysteria":
		p := clone(base)
		p["type"] = "hysteria"
		if auth := str("auth"); auth != "" {
			p["auth-str"] = auth
		}
		// HysteriaOption 的 up/down 是非 omitempty 字段，缺失会导致整份配置解析失败。
		p["up"] = firstNonEmptyStr(str("up"), str("upmbps"), "50 Mbps")
		p["down"] = firstNonEmptyStr(str("down"), str("downmbps"), "50 Mbps")
		if sni != "" {
			p["sni"] = sni
		}
		if proto := str("protocol"); proto != "" {
			p["protocol"] = proto
		}
		if obfs := str("obfs"); obfs != "" {
			p["obfs"] = obfs
		}
		if skipVerify {
			p["skip-cert-verify"] = true
		}
		if len(alpn) > 0 {
			p["alpn"] = alpn
		}
		if ports := str("ports"); ports != "" {
			p["ports"] = ports
		}
		if hop := num("hopInterval"); hop > 0 {
			p["hop-interval"] = hop
		}
		return p
	case "ssh":
		p := clone(base)
		p["type"] = "ssh"
		// SshOption 的 username 是非 omitempty 字段，必须始终输出。
		p["username"] = str("username")
		if pw := str("password"); pw != "" {
			p["password"] = pw
		}
		if pk := str("privateKey"); pk != "" {
			p["private-key"] = pk
		}
		if pp := str("privateKeyPassphrase"); pp != "" {
			p["private-key-passphrase"] = pp
		}
		if hostKeys := list("hostKey"); len(hostKeys) > 0 {
			p["host-key"] = hostKeys
		}
		return p
	case "snell":
		p := clone(base)
		p["type"] = "snell"
		p["psk"] = str("psk")
		if v := num("version"); v > 0 {
			p["version"] = v
		}
		if obfs := str("obfs"); obfs != "" {
			opts := map[string]any{"mode": obfs}
			if host := str("obfsHost"); host != "" {
				opts["host"] = host
			}
			p["obfs-opts"] = opts
		}
		if boo("reuse") {
			p["reuse"] = true
		}
		p["udp"] = true
		return p
	case "socks":
		p := clone(base)
		p["type"] = "socks5"
		if u := str("username"); u != "" {
			p["username"] = u
			p["password"] = str("password")
		}
		if boo("tls") {
			p["tls"] = true
			if skipVerify {
				p["skip-cert-verify"] = true
			}
		}
		p["udp"] = true
		return p
	case "http":
		p := clone(base)
		p["type"] = "http"
		if u := str("username"); u != "" {
			p["username"] = u
			p["password"] = str("password")
		}
		if boo("tls") {
			p["tls"] = true
			if sni != "" {
				p["sni"] = sni
			}
			if skipVerify {
				p["skip-cert-verify"] = true
			}
		}
		return p
	case "wireguard":
		p := clone(base)
		p["type"] = "wireguard"
		p["private-key"] = str("privatekey")
		if v := str("publickey"); v != "" {
			p["public-key"] = v
		}
		if v := str("presharedkey"); v != "" {
			p["pre-shared-key"] = v
		}
		// mihomo 把 IPv4/IPv6 本地地址分成 ip / ipv6 两个字段。
		if ip, ipv6 := splitWireGuardAddress(str("address")); ip != "" || ipv6 != "" {
			if ip != "" {
				p["ip"] = ip
			}
			if ipv6 != "" {
				p["ipv6"] = ipv6
			}
		}
		if v := num("mtu"); v > 0 {
			p["mtu"] = v
		}
		if v := num("persistentkeepalive"); v > 0 {
			p["persistent-keepalive"] = v
		}
		// reserved 必须正好 3 字节，否则 mihomo 直接报错。
		if reserved := intList(r["reserved"]); len(reserved) == 3 {
			p["reserved"] = reserved
		}
		if dns := list("dns"); len(dns) > 0 {
			p["dns"] = dns
			p["remote-dns-resolve"] = true
		}
		if allowed := list("allowedips"); len(allowed) > 0 {
			p["allowed-ips"] = allowed
		}
		p["udp"] = true
		return p
	}
	return nil
}

// pluginOf 返回 SS 出站的 plugin 名与 plugin-opts。
// 只输出 mihomo 明确支持且参数完整的组合，避免一个坏节点让整份配置无法启动。
func pluginOf(raw map[string]any) (string, map[string]any) {
	name, _ := raw["pluginName"].(string)
	opts, _ := raw["pluginOpts"].(map[string]any)
	if name == "" || len(opts) == 0 {
		return "", nil
	}
	switch name {
	case "obfs":
		mode := strings.ToLower(anyString(opts["mode"]))
		if mode != "http" && mode != "tls" {
			return "", nil
		}
	case "v2ray-plugin", "gost-plugin":
		if mode := strings.ToLower(anyString(opts["mode"])); mode != "websocket" {
			return "", nil
		}
	default:
		return "", nil
	}
	return name, opts
}

// certPinHex 把 hysteria2 链接里的 pinSHA256 转成 mihomo 证书 pin 需要的 hex 形式。
// hysteria2 URI 用 base64(sha256)；mihomo 的 `fingerprint` 字段要求 64 位 hex。
// 已经是 hex 的原样返回，无法识别时返回空串（调用方跳过该字段）。
func certPinHex(pin string) string {
	pin = strings.TrimSpace(pin)
	if pin == "" {
		return ""
	}
	if len(pin) == 64 {
		if _, err := hex.DecodeString(pin); err == nil {
			return strings.ToLower(pin)
		}
	}
	clean := strings.TrimRight(pin, "=")
	// 兼容标准 base64 里可能出现的 "+/" 和 URL-safe 的 "-_"。
	clean = strings.NewReplacer("+", "-", "/", "_").Replace(clean)
	if b, err := base64.RawURLEncoding.DecodeString(clean); err == nil && len(b) == 32 {
		return hex.EncodeToString(b)
	}
	return ""
}

// splitWireGuardAddress 把 "10.66.66.2/32,fd00::2/128" 拆成 IPv4 与 IPv6。
func splitWireGuardAddress(addr string) (ip, ipv6 string) {
	for _, part := range strings.FieldsFunc(addr, func(r rune) bool { return r == ',' || r == ' ' }) {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if strings.Contains(part, ":") {
			if ipv6 == "" {
				ipv6 = part
			}
			continue
		}
		if ip == "" {
			ip = part
		}
	}
	return ip, ipv6
}

// splitList 把逗号分隔字符串拆成列表。
func splitList(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// anyString 把 Raw 里可能出现的字符串类型统一成 string（JSON 落库后数字会变 float64）。
func anyString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case bool:
		if x {
			return "true"
		}
		return "false"
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case nil:
		return ""
	default:
		return fmt.Sprint(x)
	}
}

// intList 把 reserved 之类的值统一成 []int。
func intList(v any) []int {
	var out []int
	switch x := v.(type) {
	case []int:
		return x
	case []any:
		for _, item := range x {
			if n, err := strconv.Atoi(anyString(item)); err == nil {
				out = append(out, n)
			}
		}
	case []string:
		for _, item := range x {
			if n, err := strconv.Atoi(item); err == nil {
				out = append(out, n)
			}
		}
	case string:
		for _, part := range strings.Split(x, ",") {
			if n, err := strconv.Atoi(strings.TrimSpace(part)); err == nil {
				out = append(out, n)
			}
		}
	}
	return out
}

func clone(m map[string]any) map[string]any {
	out := make(map[string]any, len(m)+4)
	for k, v := range m {
		out[k] = v
	}
	return out
}

// sanitizeName 清洗节点名：去首尾空白、换行/制表符压成空格。
// mihomo 的 proxy 名称会出现在 YAML 与 API 里，控制字符会让配置非法。
func sanitizeName(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	replacer := strings.NewReplacer("\n", " ", "\r", " ", "\t", " ")
	s = replacer.Replace(s)
	s = strings.Join(strings.Fields(s), " ")
	// 名称里带逗号会被部分规则解析器误解，统一换成全角逗号。
	s = strings.ReplaceAll(s, ",", "，")
	if reservedNames[strings.ToUpper(s)] {
		s = "节点-" + s
	}
	return s
}

// uniqueName 保证出站名全局唯一（同名节点追加 #2、#3…）。
func uniqueName(base string, used map[string]bool) string {
	if !used[base] {
		used[base] = true
		return base
	}
	for i := 2; ; i++ {
		candidate := fmt.Sprintf("%s #%d", base, i)
		if !used[candidate] {
			used[candidate] = true
			return candidate
		}
	}
}

// firstNonEmptyStr 返回第一个非空字符串。
func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// FilterValidNodes 用 mihomo 解析器逐个校验节点配置，剔除内核无法生成的节点。
// 快路径：整份 proxies 一次解析通过则不做逐节点检查（正常订阅只有一次解析开销）。
func FilterValidNodes(nodes []types.Node) (valid []types.Node, skipped []string) {
	if len(nodes) == 0 {
		return nodes, nil
	}
	if _, err := executor.ParseWithBytes(proxiesOnlyConfig(nodes)); err == nil {
		return nodes, nil
	}
	valid = make([]types.Node, 0, len(nodes))
	for _, n := range nodes {
		proxies := proxyOf(n, "probe-"+n.ID)
		if proxies == nil {
			skipped = append(skipped, fmt.Sprintf("%s（%s）：不支持的协议，已跳过", n.Name, n.Protocol))
			continue
		}
		if _, err := executor.ParseWithBytes(proxiesOnlyConfig([]types.Node{n})); err != nil {
			skipped = append(skipped, fmt.Sprintf("%s（%s）：%v", n.Name, n.Protocol, err))
			continue
		}
		valid = append(valid, n)
	}
	return valid, skipped
}

// proxiesOnlyConfig 生成只含 proxies 的最小配置，用于校验节点能否被 mihomo 接受。
func proxiesOnlyConfig(nodes []types.Node) []byte {
	cfg := struct {
		Proxies []map[string]any `yaml:"proxies"`
		Rules   []string         `yaml:"rules"`
	}{Rules: []string{"MATCH,DIRECT"}}
	for i, n := range nodes {
		name := fmt.Sprintf("probe-%d", i)
		p := proxyOf(n, name)
		if p == nil {
			// 用一个明显非法的 proxy 占位，让整份校验失败，从而走逐节点检查路径。
			cfg.Proxies = append(cfg.Proxies, map[string]any{"name": name, "type": "invalid-probe"})
			continue
		}
		cfg.Proxies = append(cfg.Proxies, p)
	}
	out, _ := yaml.Marshal(cfg)
	return out
}
