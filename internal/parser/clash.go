package parser

import (
	"fmt"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/moneyfly006/multiport-socks/internal/types"
)

type clashProxy struct {
	Name              string         `yaml:"name"`
	Type              string         `yaml:"type"`
	Server            string         `yaml:"server"`
	Port              int            `yaml:"port"`
	UUID              string         `yaml:"uuid"`
	Username          string         `yaml:"username"`
	Password          string         `yaml:"password"`
	Cipher            string         `yaml:"cipher"`
	AlterId           int            `yaml:"alterId"`
	Network           string         `yaml:"network"`
	TLS               bool           `yaml:"tls"`
	SNI               string         `yaml:"sni"`
	Servername        string         `yaml:"servername"`
	SkipCertVerify    bool           `yaml:"skip-cert-verify"`
	Flow              string         `yaml:"flow"`
	Encryption        string         `yaml:"encryption"`
	PacketEncoding    string         `yaml:"packet-encoding"`
	ClientFingerprint string         `yaml:"client-fingerprint"`
	ALPN              []string       `yaml:"alpn"`
	UDP               bool           `yaml:"udp"`
	RealityOpts       *clashReality  `yaml:"reality-opts"`
	WsOpts            *clashWS       `yaml:"ws-opts"`
	GrpcOpts          *clashGRPC     `yaml:"grpc-opts"`
	H2Opts            *clashH2       `yaml:"h2-opts"`
	HTTPOpts          *clashHTTP     `yaml:"http-opts"`
	Plugin            string         `yaml:"plugin"`
	PluginOpts        map[string]any `yaml:"plugin-opts"`
	Obfs              string         `yaml:"obfs"`
	ObfsHost          string         `yaml:"obfs-host"`
	ObfsPassword      string         `yaml:"obfs-password"`
	Protocol          string         `yaml:"protocol"`
	ProtocolParam     string         `yaml:"protocol-param"`
	ObfsParam         string         `yaml:"obfs-param"`
	Auth              string         `yaml:"auth"`
	AuthString        string         `yaml:"auth-str"`
	CongestionCtrl    string         `yaml:"congestion-controller"`
	UDPMode           string         `yaml:"udp-relay-mode"`
	ReduceRTT         bool           `yaml:"reduce-rtt"`
	DisableSNI        bool           `yaml:"disable-sni"`
	UDPOverStream     bool           `yaml:"udp-over-stream"`
	Up                string         `yaml:"up"`
	Down              string         `yaml:"down"`
	Ports             string         `yaml:"ports"`
	HopInterval       int            `yaml:"hop-interval"`
	PSK               string         `yaml:"psk"`
	Version           int            `yaml:"version"`
	Reuse             bool           `yaml:"reuse"`
	PrivateKey        string         `yaml:"private-key"`
	PrivateKeyPass    string         `yaml:"private-key-passphrase"`
	PublicKey         string         `yaml:"public-key"`
	PreSharedKey      string         `yaml:"pre-shared-key"`
	IP                string         `yaml:"ip"`
	IPv6              string         `yaml:"ipv6"`
	MTU               int            `yaml:"mtu"`
	DNS               []string       `yaml:"dns"`
	Reserved          []int          `yaml:"reserved"`
	AllowedIPs        []string       `yaml:"allowed-ips"`
	PersistentKeep    int            `yaml:"persistent-keepalive"`
	Extra             map[string]any `yaml:",inline"`
}

type clashReality struct {
	PublicKey string `yaml:"public-key"`
	ShortID   string `yaml:"short-id"`
}

type clashWS struct {
	Path             string            `yaml:"path"`
	Headers          map[string]string `yaml:"headers"`
	MaxEarlyData     int               `yaml:"max-early-data"`
	V2rayHTTPUpgrade bool              `yaml:"v2ray-http-upgrade"`
}

type clashGRPC struct {
	ServiceName string `yaml:"grpc-service-name"`
}

type clashH2 struct {
	Path string   `yaml:"path"`
	Host []string `yaml:"host"`
}

type clashHTTP struct {
	Method  string              `yaml:"method"`
	Path    []string            `yaml:"path"`
	Headers map[string][]string `yaml:"headers"`
}

type clashDoc struct {
	Proxies        []clashProxy             `yaml:"proxies"`
	ProxyProviders map[string]clashProvider `yaml:"proxy-providers"`
}

type clashProvider struct {
	Proxies []clashProxy `yaml:"proxies"`
}

func parseClash(raw []byte) ([]types.Node, error) {
	var doc clashDoc
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("clash yaml: %w", err)
	}
	all := append([]clashProxy{}, doc.Proxies...)
	for _, p := range doc.ProxyProviders {
		all = append(all, p.Proxies...)
	}
	var out []types.Node
	for _, p := range all {
		n := clashToNode(p)
		if n == nil || n.Server == "" || n.Port <= 0 {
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

func clashToNode(p clashProxy) *types.Node {
	proto := strings.ToLower(p.Type)
	switch proto {
	case "ss":
	case "ssr":
	case "vmess":
	case "vless":
	case "trojan":
	case "hysteria":
	case "hysteria2":
	case "tuic":
	case "anytls":
	case "socks5":
		proto = "socks"
	case "http":
	case "wireguard":
	case "snell":
	case "ssh":
	case "naive":
	default:
		return nil
	}
	n := &types.Node{
		Protocol: proto, Server: p.Server, Port: p.Port, Name: p.Name,
		Credential: p.Password, Raw: map[string]any{},
	}
	if p.UUID != "" {
		n.Credential = p.UUID
	}
	r := n.Raw
	switch proto {
	case "vless", "vmess":
		r["uuid"] = p.UUID
		r["alterId"] = p.AlterId
		r["flow"] = p.Flow
		r["cipher"] = p.Cipher
		if p.Encryption != "" {
			r["encryption"] = p.Encryption
		}
		if p.PacketEncoding != "" {
			r["packetEncoding"] = p.PacketEncoding
		}
		r["security"] = "none" // 未显式开 TLS 时显式标记，避免 configgen 猜测
	case "ss":
		r["method"] = p.Cipher
		r["password"] = p.Password
		if p.Plugin != "" {
			// 保留原始 plugin 名，同时拆出 mihomo 需要的 plugin + plugin-opts。
			r["plugin"] = p.Plugin
			if name, opts := clashPlugin(p.Plugin, p.PluginOpts); name != "" {
				r["pluginName"] = name
				r["pluginOpts"] = opts
			}
		}
	case "ssr":
		r["method"] = p.Cipher
		r["password"] = p.Password
		r["protocol"] = p.Protocol
		r["obfs"] = p.Obfs
		if p.ProtocolParam != "" {
			r["protocolParam"] = p.ProtocolParam
		}
		if p.ObfsParam != "" {
			r["obfsParam"] = p.ObfsParam
		}
	case "trojan", "anytls":
		r["password"] = p.Password
	case "hysteria2":
		r["password"] = p.Password
		r["obfs"] = p.Obfs
		r["obfsPassword"] = p.ObfsPassword
		r["up"] = p.Up
		r["down"] = p.Down
		if p.Ports != "" {
			r["ports"] = p.Ports
		}
		if p.HopInterval > 0 {
			r["hopInterval"] = strconv.Itoa(p.HopInterval)
		}
	case "hysteria":
		r["auth"] = firstNonEmptyStr(p.AuthString, p.Auth, p.Password)
		r["up"] = p.Up
		r["down"] = p.Down
		r["obfs"] = p.Obfs
		r["protocol"] = p.Protocol
		if p.Ports != "" {
			r["ports"] = p.Ports
		}
		if p.HopInterval > 0 {
			r["hopInterval"] = strconv.Itoa(p.HopInterval)
		}
		n.Credential = r["auth"].(string)
	case "tuic":
		r["uuid"] = p.UUID
		r["password"] = p.Password
		r["congestion"] = p.CongestionCtrl
		r["udpRelayMode"] = p.UDPMode
		r["reduceRtt"] = p.ReduceRTT
		r["disableSni"] = p.DisableSNI
		r["udpOverStream"] = p.UDPOverStream
	case "socks", "http":
		r["username"] = firstNonEmptyStr(p.Username, p.UUID)
		r["password"] = p.Password
		r["tls"] = p.TLS
		if r["username"] == "" {
			n.Credential = p.Password
		}
	case "ssh":
		r["username"] = firstNonEmptyStr(p.Username, p.UUID)
		r["password"] = p.Password
		if p.PrivateKey != "" {
			r["privateKey"] = p.PrivateKey
		}
		if p.PrivateKeyPass != "" {
			r["privateKeyPassphrase"] = p.PrivateKeyPass
		}
		n.Credential = firstNonEmptyStr(p.Password, p.Username)
	case "snell":
		r["psk"] = firstNonEmptyStr(p.PSK, p.Password)
		if p.Version > 0 {
			r["version"] = strconv.Itoa(p.Version)
		}
		r["obfs"] = p.Obfs
		r["obfsHost"] = p.ObfsHost
		r["reuse"] = p.Reuse
		n.Credential = firstNonEmptyStr(p.PSK, p.Password)
	case "wireguard":
		r["privatekey"] = p.PrivateKey
		r["publickey"] = p.PublicKey
		if p.PreSharedKey != "" {
			r["presharedkey"] = p.PreSharedKey
		}
		// configgen 期望 address 是逗号拼接的本地地址（含 IPv4/IPv6）。
		var addrs []string
		if p.IP != "" {
			addrs = append(addrs, p.IP)
		}
		if p.IPv6 != "" {
			addrs = append(addrs, p.IPv6)
		}
		if len(addrs) > 0 {
			r["address"] = strings.Join(addrs, ",")
		}
		if p.MTU > 0 {
			r["mtu"] = strconv.Itoa(p.MTU)
		}
		if len(p.DNS) > 0 {
			r["dns"] = strings.Join(p.DNS, ",")
		}
		if len(p.Reserved) > 0 {
			parts := make([]string, len(p.Reserved))
			for i, v := range p.Reserved {
				parts[i] = strconv.Itoa(v)
			}
			r["reserved"] = strings.Join(parts, ",")
		}
		if len(p.AllowedIPs) > 0 {
			r["allowedips"] = strings.Join(p.AllowedIPs, ",")
		}
		if p.PersistentKeep > 0 {
			r["persistentkeepalive"] = strconv.Itoa(p.PersistentKeep)
		}
		if p.PrivateKey != "" {
			n.Credential = p.PrivateKey
		}
	}
	if p.TLS || p.RealityOpts != nil {
		r["security"] = "tls"
		if p.RealityOpts != nil {
			r["security"] = "reality"
			r["reality"] = true
			r["pbk"] = p.RealityOpts.PublicKey
			r["sid"] = p.RealityOpts.ShortID
		}
		r["tls"] = true
	}
	// Clash 的 trojan 出站天然是 TLS（没有 tls 开关），补上安全标记。
	if proto == "trojan" {
		if sec, _ := r["security"].(string); sec == "" || sec == "none" {
			r["security"] = "tls"
		}
		r["tls"] = true
	}
	if p.SNI != "" {
		r["sni"] = p.SNI
	} else if p.Servername != "" {
		r["sni"] = p.Servername
	}
	if len(p.ALPN) > 0 {
		r["alpn"] = p.ALPN
	}
	r["allowInsecure"] = p.SkipCertVerify
	if p.ClientFingerprint != "" {
		r["fingerprint"] = p.ClientFingerprint
	}
	network := p.Network
	if network == "" {
		network = "tcp"
	}
	r["network"] = network
	if p.WsOpts != nil {
		r["wsPath"] = p.WsOpts.Path
		if h, ok := p.WsOpts.Headers["Host"]; ok {
			r["wsHost"] = h
		} else if h, ok := p.WsOpts.Headers["host"]; ok {
			r["wsHost"] = h
		}
		if p.WsOpts.MaxEarlyData > 0 {
			r["wsEarlyData"] = strconv.Itoa(p.WsOpts.MaxEarlyData)
		}
		if p.WsOpts.V2rayHTTPUpgrade {
			r["httpUpgrade"] = true
		}
	}
	if p.HTTPOpts != nil {
		if len(p.HTTPOpts.Path) > 0 {
			r["h2Path"] = p.HTTPOpts.Path[0]
		}
		if hosts, ok := p.HTTPOpts.Headers["Host"]; ok && len(hosts) > 0 {
			r["h2Host"] = strings.Join(hosts, ",")
		}
	}
	if p.GrpcOpts != nil {
		r["grpcService"] = p.GrpcOpts.ServiceName
	}
	if p.H2Opts != nil {
		r["h2Path"] = p.H2Opts.Path
		if len(p.H2Opts.Host) > 0 {
			r["h2Host"] = p.H2Opts.Host[0]
		}
	}
	return n
}

// clashPlugin 把 Clash 的 plugin + plugin-opts 归一成 mihomo 原生的 plugin 名/参数。
func clashPlugin(plugin string, opts map[string]any) (string, map[string]any) {
	name := strings.ToLower(strings.TrimSpace(plugin))
	switch name {
	case "obfs", "obfs-local", "simple-obfs", "simple_obfs":
		name = "obfs"
	case "v2ray-plugin", "gost-plugin":
	default:
		return "", nil
	}
	out := make(map[string]any, len(opts)+1)
	for k, v := range opts {
		out[k] = v
	}
	if name == "obfs" {
		if _, ok := out["mode"]; !ok {
			return "", nil
		}
	} else if _, ok := out["mode"]; !ok {
		// mihomo 的 v2ray-plugin/gost-plugin 只实现 websocket 模式。
		out["mode"] = "websocket"
	}
	return name, out
}
