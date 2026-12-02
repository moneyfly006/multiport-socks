// Package parser 把各种订阅内容解析为 types.Node 列表。
package parser

import (
	"bytes"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/moneyfly006/multiport-socks/internal/types"
)

// ErrUnsupported 表示内容格式无法识别。
var ErrUnsupported = errors.New("parser: unsupported subscription format")

// Parse 解析订阅原始内容，自动嗅探格式：
// base64 整包 / 明文分享链接 / Clash YAML / sing-box JSON / 混合内容。
func Parse(raw []byte) ([]types.Node, error) {
	s := strings.TrimSpace(string(bytes.TrimPrefix(raw, []byte("\ufeff"))))
	if s == "" {
		return nil, errors.New("parser: 内容为空")
	}
	// ① Clash YAML / sing-box JSON：结构化格式里可能混入了明文分享链接，
	// 先把“顶格链接行”拆出来，剩余部分再交给 YAML/JSON 解析，最后合并。
	if looksLikeClash(s) || looksLikeSingbox(s) || strings.Contains(s, "proxies:") {
		structLines, linkLines := splitStructuredAndLinks(s)
		var out []types.Node
		if structText := strings.TrimSpace(strings.Join(structLines, "\n")); structText != "" {
			if looksLikeClash(structText) || strings.Contains(structText, "proxies:") {
				if n, err := parseClash([]byte(structText)); err == nil {
					out = append(out, n...)
				}
			}
			if looksLikeSingbox(structText) {
				if n, err := parseSingbox([]byte(structText)); err == nil {
					out = append(out, n...)
				}
			}
		}
		if len(linkLines) > 0 {
			if n, err := parseLinks(strings.Join(linkLines, "\n")); err == nil {
				out = append(out, n...)
			}
		}
		if len(out) > 0 {
			return dedupe(out), nil
		}
		// 结构化分支没解析出节点时继续往下走，避免“含 proxies: 字样的纯链接内容”
		// 被误判成 YAML 而丢掉链接。
	}
	// ② base64 整包：解码后如果仍是订阅内容（含链接 / YAML / JSON）则递归解析。
	if dec, ok := tryBase64(s); ok {
		d := strings.TrimSpace(dec)
		if strings.Contains(d, "://") || looksLikeClash(d) || looksLikeSingbox(d) {
			return Parse([]byte(d))
		}
	}
	// ③ 明文分享链接。
	if nodes, err := parseLinks(s); err == nil && len(nodes) > 0 {
		return nodes, nil
	}
	return nil, ErrUnsupported
}

// supportedShareScheme 判断 scheme 是否是支持的分享链接协议。
func supportedShareScheme(scheme string) bool {
	switch scheme {
	case "vless", "vmess", "ss", "ssr", "trojan", "trojan-go",
		"hysteria", "hy", "hysteria2", "hy2",
		"tuic", "anytls", "socks", "socks5", "socks5h", "http", "https",
		"wireguard", "ssh", "snell":
		return true
	}
	return false
}

// SupportedScheme 报告 scheme（小写、不含 "://"）是否为支持的分享链接协议。
// 供批量导入等上层模块判断“这一行是不是节点链接”。
func SupportedScheme(scheme string) bool {
	return supportedShareScheme(strings.ToLower(strings.TrimSpace(scheme)))
}

// isShareLinkLine 判断整行是否是“顶格分享链接”。
// YAML/JSON 里的普通行（缩进、含 ": "、含未编码空白）一律不算，
// 避免把 proxy-providers 的 url 或 block scalar 误当成节点。
func isShareLinkLine(line string) bool {
	idx := strings.Index(line, "://")
	if idx <= 0 {
		return false
	}
	if !supportedShareScheme(strings.ToLower(line[:idx])) {
		return false
	}
	if strings.ContainsAny(line, " \t") {
		return false
	}
	return !strings.HasPrefix(line, "-")
}

// splitStructuredAndLinks 把混合内容按行拆成“结构化部分”和“顶格链接部分”。
func splitStructuredAndLinks(s string) (structLines, linkLines []string) {
	for _, rawLine := range strings.Split(s, "\n") {
		trimmed := strings.TrimSpace(rawLine)
		// 只接受顶格（无缩进）的链接行，YAML 缩进块里的裸 URL 不算。
		if trimmed != "" && rawLine == strings.TrimLeft(rawLine, " \t") && isShareLinkLine(trimmed) {
			linkLines = append(linkLines, trimmed)
			continue
		}
		structLines = append(structLines, rawLine)
	}
	return structLines, linkLines
}

func looksLikeClash(s string) bool {
	for _, line := range strings.Split(s, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "proxies:") || strings.HasPrefix(t, "proxy-providers:") || strings.HasPrefix(t, "proxy-groups:") {
			return true
		}
	}
	return false
}

func looksLikeSingbox(s string) bool {
	t := strings.TrimSpace(s)
	return strings.HasPrefix(t, "{") && (strings.Contains(s, `"outbounds"`) || strings.Contains(s, `"inbounds"`))
}

// tryBase64 尝试多种 base64 变体解码，返回解码文本。
func tryBase64(s string) (string, bool) {
	clean := strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == ' ' || r == '\t' {
			return -1
		}
		return r
	}, s)
	if len(clean) < 8 {
		return "", false
	}
	for _, enc := range []*base64.Encoding{
		base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding,
	} {
		if b, err := enc.DecodeString(clean); err == nil && len(b) > 0 {
			return string(b), true
		}
	}
	if pad := len(clean) % 4; pad != 0 {
		clean += strings.Repeat("=", 4-pad)
		for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.URLEncoding} {
			if b, err := enc.DecodeString(clean); err == nil && len(b) > 0 {
				return string(b), true
			}
		}
	}
	return "", false
}

func decodeB64(s string) (string, bool) { return tryBase64(s) }

func parseLinks(s string) ([]types.Node, error) {
	var out []types.Node
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") {
			continue
		}
		idx := strings.Index(line, "://")
		if idx < 0 {
			continue
		}
		scheme := strings.ToLower(line[:idx])
		var n *types.Node
		var err error
		switch scheme {
		case "vless":
			n, err = parseURLLink(line, "vless")
		case "vmess":
			n, err = parseVmess(line)
		case "ss":
			n, err = parseSS(line)
		case "ssr":
			n, err = parseSSR(line)
		case "trojan":
			n, err = parseURLLink(line, "trojan")
		case "hysteria", "hy":
			n, err = parseURLLink(line, "hysteria")
		case "hysteria2", "hy2":
			n, err = parseURLLink(line, "hysteria2")
		case "trojan-go":
			n, err = parseURLLink(line, "trojan")
		case "ssh":
			n, err = parseURLLink(line, "ssh")
		case "snell":
			n, err = parseURLLink(line, "snell")
		case "tuic":
			n, err = parseURLLink(line, "tuic")
		case "anytls":
			n, err = parseURLLink(line, "anytls")
		case "socks", "socks5", "socks5h":
			n, err = parseURLLink(line, "socks")
		case "http", "https":
			n, err = parseURLLink(line, "http")
		case "wireguard":
			n, err = parseURLLink(line, "wireguard")
		default:
			continue
		}
		if err != nil || n == nil || n.Server == "" || n.Port <= 0 {
			continue
		}
		finalize(n)
		out = append(out, *n)
	}
	if len(out) == 0 {
		return nil, ErrUnsupported
	}
	return dedupe(out), nil
}

// parseURLLink 解析标准 URL 形分享链接。
func parseURLLink(line, proto string) (*types.Node, error) {
	u, err := url.Parse(strings.TrimSpace(line))
	if err != nil {
		return nil, err
	}
	port, _ := strconv.Atoi(u.Port())
	if port <= 0 {
		return nil, fmt.Errorf("invalid port")
	}
	n := &types.Node{Protocol: proto, Server: u.Hostname(), Port: port, Name: nameFromFragment(u), Raw: map[string]any{}}
	q := u.Query()
	if u.User != nil {
		n.Credential = u.User.Username()
	}
	r := n.Raw
	switch proto {
	case "vless":
		// VLESS 的 UUID 是必需的，缺失时直接判为坏链接，避免生成空 uuid 的出站。
		uuid := u.User.Username()
		if uuid == "" {
			return nil, fmt.Errorf("vless: 缺少 uuid")
		}
		n.Credential = uuid
		r["uuid"] = uuid
		// xray 分享链接固定带 encryption=none；缺省时也补 none（mihomo 对空值同样按 none 处理）。
		enc := firstQ(q, "encryption")
		if enc == "" {
			enc = "none"
		}
		r["encryption"] = enc
		if pe := firstQ(q, "packetEncoding", "packet-encoding", "pkt-encoding"); pe != "" {
			r["packetEncoding"] = pe
		}
		fillTransport(r, q)
	case "trojan":
		// trojan 的密码在 userinfo 的 username 位（无 ":" 时）；带 ":" 时按 password 取。
		pw := u.User.Username()
		if p, ok := u.User.Password(); ok && p != "" {
			pw = p
		}
		r["password"] = pw
		n.Credential = pw
		fillTransport(r, q)
		// trojan 出站天然走 TLS，mihomo 的 TrojanOption 没有 tls 开关；
		// 这里统一把 security 标成 tls，保持 Raw 语义一致。
		if sec, _ := r["security"].(string); sec == "" || sec == "none" {
			r["security"] = "tls"
		}
	case "hysteria2":
		r["password"] = u.User.Username()
		if pw, ok := u.User.Password(); ok {
			r["password"] = pw
			n.Credential = pw
		}
		if sni := firstQ(q, "sni", "peer"); sni != "" {
			r["sni"] = sni
		}
		r["allowInsecure"] = boolQ(q, "insecure", "allowInsecure", "allow_insecure")
		r["obfs"] = q.Get("obfs")
		r["obfsPassword"] = firstQ(q, "obfs-password", "obfsPassword")
		r["up"] = q.Get("up")
		r["down"] = q.Get("down")
		// hysteria2 的端口跳跃：mihomo 用 ports（字符串范围）+ hop-interval（字符串）。
		if ports := firstQ(q, "mport", "ports"); ports != "" {
			r["ports"] = ports
		}
		if hop := firstQ(q, "hop-interval", "hopinterval"); hop != "" {
			r["hopInterval"] = hop
		}
		if pin := firstQ(q, "pinSHA256", "pinsha256"); pin != "" {
			r["pinSHA256"] = pin
		}
		if a := q.Get("alpn"); a != "" {
			r["alpn"] = splitCSV(a)
		}
	case "tuic":
		r["uuid"] = u.User.Username()
		if pw, ok := u.User.Password(); ok {
			r["password"] = pw
			n.Credential = pw
		}
		if sni := firstQ(q, "sni", "peer"); sni != "" {
			r["sni"] = sni
		}
		r["congestion"] = firstQ(q, "congestion_control", "congestion-controller")
		r["udpRelayMode"] = firstQ(q, "udp_relay_mode", "udp-relay-mode")
		r["allowInsecure"] = boolQ(q, "allow_insecure", "insecure", "allowInsecure")
		r["reduceRtt"] = boolQ(q, "reduce_rtt", "reduce-rtt")
		r["disableSni"] = boolQ(q, "disable_sni", "disable-sni")
		r["udpOverStream"] = boolQ(q, "udp_over_stream", "udp-over-stream")
		if a := firstQ(q, "alpn"); a != "" {
			r["alpn"] = splitCSV(a)
		}
	case "anytls":
		r["password"] = u.User.Username()
		if pw, ok := u.User.Password(); ok {
			r["password"] = pw
			n.Credential = pw
		}
		if sni := firstQ(q, "sni", "peer"); sni != "" {
			r["sni"] = sni
		}
		r["allowInsecure"] = boolQ(q, "insecure", "allowInsecure", "allow_insecure")
		r["fingerprint"] = firstQ(q, "fp", "fingerprint")
		if a := q.Get("alpn"); a != "" {
			r["alpn"] = splitCSV(a)
		}
	case "hysteria":
		// Hysteria v1：认证串可在 userinfo 或 auth/auth-str 查询参数里。
		auth := u.User.Username()
		if pw, ok := u.User.Password(); ok && pw != "" {
			auth = pw
		}
		if a := firstQ(q, "auth", "auth-str", "authStr"); a != "" {
			auth = a
		}
		if auth == "" {
			if a := q.Get("auth"); a != "" {
				auth = a
			}
		}
		r["auth"] = auth
		n.Credential = auth
		if sni := firstQ(q, "sni", "peer"); sni != "" {
			r["sni"] = sni
		}
		if up := firstQ(q, "upmbps", "up", "up-speed"); up != "" {
			r["up"] = speedStr(up)
			r["upmbps"] = speedStr(up)
		}
		if down := firstQ(q, "downmbps", "down", "down-speed"); down != "" {
			r["down"] = speedStr(down)
			r["downmbps"] = speedStr(down)
		}
		if byt := firstQ(q, "protocol"); byt != "" {
			r["protocol"] = byt
		}
		if o := q.Get("obfs"); o != "" {
			r["obfs"] = o
		}
		r["allowInsecure"] = boolQ(q, "insecure", "allowInsecure", "allow_insecure")
		if a := q.Get("alpn"); a != "" {
			r["alpn"] = splitCSV(a)
		}
		// hysteria v1 的端口跳跃：mihomo 用 ports（字符串范围）+ hop-interval（秒，整数）。
		if ports := firstQ(q, "mport", "ports"); ports != "" {
			r["ports"] = ports
		}
		if hop := firstQ(q, "hop-interval", "hopinterval"); hop != "" {
			r["hopInterval"] = hop
		}
	case "ssh":
		username, password := "", ""
		if u.User != nil {
			username = u.User.Username()
			if pw, ok := u.User.Password(); ok {
				password = pw
			}
		}
		r["username"] = username
		if password != "" {
			r["password"] = password
		}
		if pk := firstQ(q, "privatekey", "private-key", "private_key"); pk != "" {
			r["privateKey"] = pk
		}
		if pp := firstQ(q, "private-key-passphrase", "privatekeypassphrase", "passphrase"); pp != "" {
			r["privateKeyPassphrase"] = pp
		}
		if hk := firstQ(q, "host-key", "hostkey"); hk != "" {
			r["hostKey"] = splitCSV(hk)
		}
		n.Credential = username
		if n.Credential == "" {
			n.Credential = password
		}
	case "snell":
		// snell://psk@host:port?version=4&obfs=http&obfs-host=bing.com
		psk := u.User.Username()
		if pw, ok := u.User.Password(); ok && pw != "" {
			psk = pw
		}
		if p := firstQ(q, "psk", "password"); p != "" {
			psk = p
		}
		r["psk"] = psk
		n.Credential = psk
		r["version"] = firstQ(q, "version", "v")
		r["obfs"] = q.Get("obfs")
		if host := firstQ(q, "obfs-host", "obfshost"); host != "" {
			r["obfsHost"] = host
		}
		r["reuse"] = boolQ(q, "reuse")
		r["allowInsecure"] = boolQ(q, "insecure", "allowInsecure")
	case "socks", "http":
		username, password := "", ""
		if u.User != nil {
			username = u.User.Username()
			if pw, ok := u.User.Password(); ok {
				password = pw
			}
		}
		r["username"] = username
		if password != "" {
			r["password"] = password
		}
		// 有用户名时用用户名做凭据指纹，否则退回密码。
		n.Credential = username
		if n.Credential == "" {
			n.Credential = password
		}
		// https:// 链接等价于 http + TLS。
		r["tls"] = strings.EqualFold(u.Scheme, "https") ||
			strings.EqualFold(q.Get("security"), "tls") || boolVal(q.Get("tls"))
		if sni := firstQ(q, "sni", "peer"); sni != "" {
			r["sni"] = sni
		}
		r["allowInsecure"] = boolQ(q, "allowInsecure", "insecure")
	case "wireguard":
		// wireguard 分享链接的私钥通常在 userinfo 里，也兼容 query 参数写法。
		priv := firstQ(q, "privatekey", "private-key", "private_key")
		if priv == "" && u.User != nil {
			priv = u.User.Username()
		}
		if priv != "" {
			r["privatekey"] = priv
			n.Credential = priv
		}
		for dst, keys := range map[string][]string{
			"publickey":           {"publickey", "public-key", "public_key", "peerpublickey"},
			"presharedkey":        {"presharedkey", "preshared-key", "pre-shared-key"},
			"address":             {"address", "ip"},
			"mtu":                 {"mtu"},
			"dns":                 {"dns"},
			"reserved":            {"reserved"},
			"allowedips":          {"allowedips", "allowed-ips", "allowed_ips"},
			"persistentkeepalive": {"persistentkeepalive", "persistent-keepalive"},
		} {
			if v := firstQ(q, keys...); v != "" {
				r[dst] = v
			}
		}
	}
	return n, nil
}

// fillTransport 解析 VLESS/Trojan 分享链接里与 TLS/传输层相关的查询参数。
// 生成的 Raw 键由 configgen 翻译成 mihomo 的 proxy tag（网络类型用 mihomo 的叫法：
// tcp/ws/grpc/h2/http/httpupgrade，其中 xray 的 tcp+headerType=http 等价于 mihomo 的 http）。
func fillTransport(r map[string]any, q url.Values) {
	sec := strings.ToLower(q.Get("security"))
	if sec == "" {
		if tls := strings.ToLower(q.Get("tls")); tls == "tls" || boolVal(tls) {
			sec = "tls"
		}
	}
	switch sec {
	case "tls", "reality":
	default:
		// 未知/缺省 security 值一律按 none 处理，避免 configgen 生成内核不接受的字段。
		sec = "none"
	}
	r["security"] = sec

	network := strings.ToLower(firstQ(q, "type", "network"))
	if network == "" {
		network = "tcp"
	}
	headerType := strings.ToLower(firstQ(q, "headerType", "header-type"))
	if headerType == "" {
		headerType = "none"
	}
	if headerType != "none" {
		r["headerType"] = headerType
	}
	// xray 的 tcp + http 头部伪装在 mihomo 里就是 network: http。
	if network == "tcp" && headerType == "http" {
		network = "http"
	}
	r["network"] = network

	if sni := firstQ(q, "sni", "servername", "peer"); sni != "" {
		r["sni"] = sni
	}
	if a := q.Get("alpn"); a != "" {
		r["alpn"] = splitCSV(a)
	}
	if fp := firstQ(q, "fp", "fingerprint"); fp != "" {
		r["fingerprint"] = fp
	}
	if flow := q.Get("flow"); flow != "" {
		r["flow"] = flow
	}
	if sec == "reality" {
		r["reality"] = true
		r["pbk"] = firstQ(q, "pbk", "publicKey", "public-key")
		r["sid"] = firstQ(q, "sid", "shortId", "short-id")
		if spx := q.Get("spx"); spx != "" {
			r["spx"] = spx
		}
	}
	r["allowInsecure"] = boolQ(q, "allowInsecure", "insecure", "allow_insecure", "skip-cert-verify")
	switch network {
	case "ws", "httpupgrade":
		if path := firstQ(q, "path", "wspath"); path != "" {
			r["wsPath"] = path
		}
		if h := firstQ(q, "host", "wsHost"); h != "" {
			r["wsHost"] = h
		}
		if ed := firstQ(q, "ed", "early-data"); ed != "" {
			r["wsEarlyData"] = ed
		}
		if network == "httpupgrade" {
			r["httpUpgrade"] = true
		}
	case "grpc":
		if svc := firstQ(q, "serviceName", "grpc-service-name", "service"); svc != "" {
			r["grpcService"] = svc
		}
		if mode := q.Get("mode"); mode != "" {
			r["grpcMode"] = mode
		}
	case "h2", "http":
		if path := firstQ(q, "path", "h2path"); path != "" {
			r["h2Path"] = path
		}
		if h := firstQ(q, "host", "h2host"); h != "" {
			r["h2Host"] = h
		}
	}
}

func parseVmess(line string) (*types.Node, error) {
	body := stripScheme(line)
	if i := strings.Index(body, "#"); i >= 0 {
		body = body[:i]
	}
	dec, ok := decodeB64(body)
	if !ok {
		return nil, fmt.Errorf("vmess: bad base64")
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(dec), &m); err != nil {
		return nil, fmt.Errorf("vmess: bad json")
	}
	port := intVal(m["port"])
	if port <= 0 {
		return nil, fmt.Errorf("vmess: bad port")
	}
	n := &types.Node{Protocol: "vmess", Server: strVal(m["add"]), Port: port, Credential: strVal(m["id"]), Raw: map[string]any{}}
	if n.Server == "" {
		n.Server = strVal(m["server"])
	}
	n.Name = strVal(m["ps"])
	if n.Name == "" {
		n.Name = n.Server
	}
	r := n.Raw
	r["uuid"] = n.Credential
	// vmess 的 alterId/cipher 是 mihomo VmessOption 的非 omitempty 字段，必须显式带上。
	r["alterId"] = intVal(m["aid"])
	if c := firstNonEmptyStr(strVal(m["scy"]), strVal(m["cipher"])); c != "" {
		r["cipher"] = c
	}
	// net 是传输层；type 是 tcp 头部伪装类型（none/http）。
	network := strings.ToLower(strVal(m["net"]))
	if network == "" {
		network = "tcp"
	}
	headerType := strings.ToLower(strVal(m["type"]))
	if headerType == "http" && network == "tcp" {
		network = "http"
	}
	r["network"] = network
	r["security"] = "none"
	if tls := strings.ToLower(strVal(m["tls"])); tls != "" && tls != "none" {
		r["security"] = "tls"
		r["tls"] = true
	}
	if sni := strVal(m["sni"]); sni != "" {
		r["sni"] = sni
	}
	if fp := firstNonEmptyStr(strVal(m["fp"]), strVal(m["fingerprint"])); fp != "" {
		r["fingerprint"] = fp
	}
	if alpn := stringOrCSV(m["alpn"]); len(alpn) > 0 {
		r["alpn"] = alpn
	}
	if pe := firstNonEmptyStr(strVal(m["packetEncoding"]), strVal(m["packet-encoding"])); pe != "" {
		r["packetEncoding"] = pe
	}
	if jsonBool(m, "allowInsecure", "insecure", "skip-cert-verify") {
		r["allowInsecure"] = true
	}
	switch network {
	case "ws", "httpupgrade":
		r["wsPath"] = strVal(m["path"])
		if h := strVal(m["host"]); h != "" {
			r["wsHost"] = h
		}
		if network == "httpupgrade" {
			r["httpUpgrade"] = true
		}
	case "grpc":
		svc := firstNonEmptyStr(strVal(m["path"]), strVal(m["serviceName"]))
		if svc != "" {
			r["grpcService"] = svc
		}
	case "h2", "http":
		r["h2Path"] = strVal(m["path"])
		if h := strVal(m["host"]); h != "" {
			r["h2Host"] = h
		}
	}
	return n, nil
}

func parseSS(line string) (*types.Node, error) {
	s := strings.TrimSpace(line)
	frag := ""
	if i := strings.Index(s, "#"); i >= 0 {
		frag, _ = url.PathUnescape(s[i+1:])
		s = s[:i]
	}
	rawQuery := ""
	if i := strings.Index(s, "?"); i >= 0 {
		rawQuery = s[i+1:]
		s = s[:i]
	}
	body := stripScheme(s)
	var method, password, host, port string
	if i := strings.LastIndex(body, "@"); i > 0 {
		ui := body[:i]
		hp := body[i+1:]
		if dec, ok := decodeB64(ui); ok && strings.Contains(dec, ":") {
			method, password = splitOnce(dec, ":")
		} else {
			ui, _ = url.PathUnescape(ui)
			method, password = splitOnce(ui, ":")
		}
		host, port = splitHostPort(hp)
	} else {
		dec, ok := decodeB64(body)
		if !ok {
			return nil, fmt.Errorf("ss: bad link")
		}
		i := strings.LastIndex(dec, "@")
		if i < 0 {
			return nil, fmt.Errorf("ss: bad payload")
		}
		method, password = splitOnce(dec[:i], ":")
		host, port = splitHostPort(dec[i+1:])
	}
	p, _ := strconv.Atoi(port)
	if p <= 0 || host == "" {
		return nil, fmt.Errorf("ss: bad host")
	}
	n := &types.Node{Protocol: "ss", Server: host, Port: p, Credential: password, Name: frag, Raw: map[string]any{}}
	n.Raw["method"] = method
	n.Raw["password"] = password
	if rawQuery != "" {
		if vals, err := url.ParseQuery(rawQuery); err == nil {
			if plugin := vals.Get("plugin"); plugin != "" {
				// 保留 SIP002 原始 plugin 字符串（调试/兼容用）。
				n.Raw["plugin"] = plugin
				// mihomo 的 ss 出站要求 plugin 与 plugin-opts 分离，且 plugin 名是
				// obfs / v2ray-plugin / gost-plugin / shadow-tls / … 这些固定值。
				if name, opts := parseSSPlugin(plugin); name != "" {
					n.Raw["pluginName"] = name
					n.Raw["pluginOpts"] = opts
				}
			}
		}
	}
	return n, nil
}

// parseSSPlugin 把 SIP002 plugin 参数（形如 "obfs-local;obfs=http;obfs-host=bing.com"）
// 归一成 mihomo 接受的 plugin 名 + plugin-opts：
//   - obfs-local / simple-obfs / obfs → plugin "obfs"，opts {mode: http|tls, host}
//   - v2ray-plugin / gost-plugin     → plugin 同名，opts {mode: websocket, tls, host, path, mux}
//
// 不认识/参数不全的 plugin 返回空名，由 configgen 跳过 plugin（宁可不走插件也不要让内核启动失败）。
func parseSSPlugin(plugin string) (string, map[string]any) {
	parts := strings.Split(plugin, ";")
	head := strings.ToLower(strings.TrimSpace(parts[0]))
	kv := map[string]string{}
	flags := map[string]bool{}
	for _, p := range parts[1:] {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if i := strings.Index(p, "="); i >= 0 {
			kv[strings.ToLower(strings.TrimSpace(p[:i]))] = strings.TrimSpace(p[i+1:])
		} else {
			flags[strings.ToLower(p)] = true
		}
	}
	switch head {
	case "obfs", "obfs-local", "simple-obfs", "simple_obfs":
		mode := strings.ToLower(firstNonEmptyStr(kv["obfs"], kv["mode"]))
		if mode != "http" && mode != "tls" {
			return "", nil
		}
		opts := map[string]any{"mode": mode}
		if host := firstNonEmptyStr(kv["obfs-host"], kv["obfs_host"], kv["host"]); host != "" {
			opts["host"] = host
		}
		return "obfs", opts
	case "v2ray-plugin", "gost-plugin":
		name := "v2ray-plugin"
		if head == "gost-plugin" {
			name = "gost-plugin"
		}
		opts := map[string]any{"mode": "websocket"}
		if flags["tls"] || boolVal(kv["tls"]) {
			opts["tls"] = true
		}
		if host := firstNonEmptyStr(kv["host"], kv["obfs-host"]); host != "" {
			opts["host"] = host
		}
		if path := kv["path"]; path != "" {
			opts["path"] = path
		}
		if mux, ok := kv["mux"]; ok {
			opts["mux"] = boolVal(mux) || mux == "" || mux == "1"
		}
		if headers := kv["headers"]; headers != "" {
			h := map[string]string{}
			for _, item := range strings.Split(headers, "|") {
				k, v := splitOnce(item, ":")
				k = strings.TrimSpace(k)
				if k != "" {
					h[k] = strings.TrimSpace(v)
				}
			}
			if len(h) > 0 {
				opts["headers"] = h
			}
		}
		return name, opts
	}
	return "", nil
}

func parseSSR(line string) (*types.Node, error) {
	body := stripScheme(line)
	dec, ok := decodeB64(body)
	if !ok {
		return nil, fmt.Errorf("ssr: bad base64")
	}
	main, query := dec, ""
	if i := strings.Index(dec, "/?"); i >= 0 {
		main, query = dec[:i], dec[i+2:]
	}
	parts := strings.Split(main, ":")
	if len(parts) < 6 {
		return nil, fmt.Errorf("ssr: bad payload")
	}
	host := strings.Join(parts[:len(parts)-5], ":")
	port, _ := strconv.Atoi(parts[len(parts)-5])
	if port <= 0 {
		return nil, fmt.Errorf("ssr: bad port")
	}
	protocol := parts[len(parts)-4]
	method := parts[len(parts)-3]
	obfs := parts[len(parts)-2]
	pass := parts[len(parts)-1]
	if d, ok := decodeB64(pass); ok {
		pass = d
	}
	n := &types.Node{Protocol: "ssr", Server: host, Port: port, Credential: pass, Name: host, Raw: map[string]any{}}
	r := n.Raw
	r["method"] = method
	r["password"] = pass
	r["protocol"] = protocol
	r["obfs"] = obfs
	if query != "" {
		vals, _ := url.ParseQuery(query)
		for src, dst := range map[string]string{"obfsparam": "obfsParam", "protoparam": "protocolParam", "remarks": "name", "group": "group"} {
			v := vals.Get(src)
			if v == "" {
				continue
			}
			if d, ok := decodeB64(v); ok {
				v = d
			}
			if dst == "name" {
				n.Name = v
			} else {
				r[dst] = v
			}
		}
	}
	return n, nil
}

func finalize(n *types.Node) {
	if n.Name == "" {
		n.Name = n.Server
	}
	n.DisplayName = strings.TrimSpace(n.Name)
	n.Enabled = true
	if n.Raw == nil {
		n.Raw = map[string]any{}
	}
	n.SupportedBy = "mihomo"
	if n.Protocol == "naive" {
		n.SupportedBy = "sing-box"
	}
	n.ID = fingerprint(n)
}

// Fingerprint 生成节点稳定指纹（协议+服务器+端口+凭据+参数），供外部包复用。
func Fingerprint(n *types.Node) string { return fingerprint(n) }

func fingerprint(n *types.Node) string {
	raw, _ := json.Marshal(n.Raw)
	sum := sha1.Sum([]byte(n.Protocol + "|" + n.Server + "|" + strconv.Itoa(n.Port) + "|" + n.Credential + "|" + string(raw)))
	return hex.EncodeToString(sum[:])
}

func dedupe(in []types.Node) []types.Node {
	seen := make(map[string]bool, len(in))
	out := make([]types.Node, 0, len(in))
	for _, n := range in {
		if n.ID == "" {
			n.ID = fingerprint(&n)
		}
		if seen[n.ID] {
			continue
		}
		seen[n.ID] = true
		out = append(out, n)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func nameFromFragment(u *url.URL) string {
	if u.Fragment == "" {
		return ""
	}
	if s, err := url.PathUnescape(u.Fragment); err == nil {
		return s
	}
	return u.Fragment
}

// stripScheme 去掉 "scheme://" 前缀（大小写不敏感，兼容 SS/SSR/VMess 链接大写 scheme）。
func stripScheme(line string) string {
	line = strings.TrimSpace(line)
	if i := strings.Index(line, "://"); i >= 0 {
		return line[i+3:]
	}
	return line
}

func firstQ(q url.Values, keys ...string) string {
	for _, k := range keys {
		if v := q.Get(k); v != "" {
			return v
		}
	}
	return ""
}

func boolQ(q url.Values, keys ...string) bool {
	for _, k := range keys {
		switch strings.ToLower(q.Get(k)) {
		case "1", "true", "yes":
			return true
		}
	}
	return false
}

func boolVal(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func splitCSV(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func splitOnce(s, sep string) (string, string) {
	if i := strings.Index(s, sep); i >= 0 {
		return s[:i], s[i+len(sep):]
	}
	return s, ""
}

func splitHostPort(s string) (string, string) {
	if i := strings.LastIndex(s, ":"); i > 0 {
		return s[:i], s[i+1:]
	}
	return s, ""
}

func strVal(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		return x.String()
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case int:
		return strconv.Itoa(x)
	case nil:
		return ""
	default:
		return fmt.Sprint(x)
	}
}

func intVal(v any) int {
	switch x := v.(type) {
	case float64:
		return int(x)
	case json.Number:
		n, _ := x.Int64()
		return int(n)
	case int:
		return x
	case string:
		n, _ := strconv.Atoi(x)
		return n
	}
	return 0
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

// stringOrCSV 把 JSON 里的字符串（可能是 "h2,http/1.1"）或数组统一成 []string。
func stringOrCSV(v any) []string {
	if s, ok := v.(string); ok {
		return splitCSV(s)
	}
	return stringList(v)
}

// jsonBool 从 vmess JSON 里读布尔值，兼容 bool / "1" / "true" / 数字几种写法。
func jsonBool(m map[string]any, keys ...string) bool {
	for _, k := range keys {
		switch x := m[k].(type) {
		case bool:
			if x {
				return true
			}
		case string:
			if boolVal(x) {
				return true
			}
		case float64:
			if x != 0 {
				return true
			}
		case int:
			if x != 0 {
				return true
			}
		}
	}
	return false
}

// speedStr 让 "50"/"50mbps" 统一成 mihomo 接受的 "50 Mbps" 形式。
func speedStr(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	if _, err := strconv.Atoi(v); err == nil {
		return v + " Mbps"
	}
	return v
}
