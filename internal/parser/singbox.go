package parser

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/moneyfly006/multiport-socks/internal/types"
)

type sbDoc struct {
	Outbounds []map[string]any `json:"outbounds"`
}

func parseSingbox(raw []byte) ([]types.Node, error) {
	var doc sbDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("sing-box json: %w", err)
	}
	var out []types.Node
	for _, ob := range doc.Outbounds {
		n := sbToNode(ob)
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

func sbToNode(ob map[string]any) *types.Node {
	typ := strVal(ob["type"])
	var proto string
	switch typ {
	case "vless", "vmess", "trojan", "shadowsocks", "hysteria2", "tuic", "anytls", "socks", "http", "wireguard", "shadowtls":
		proto = typ
		if proto == "shadowsocks" {
			proto = "ss"
		}
		if proto == "shadowtls" {
			proto = "shadowtls"
		}
	default:
		return nil
	}
	name := strVal(ob["tag"])
	if name == "" {
		name = strVal(ob["server"])
	}
	n := &types.Node{
		Protocol: proto,
		Server:   strVal(ob["server"]),
		Port:     intVal(ob["server_port"]),
		Name:     name,
		Raw:      map[string]any{},
	}
	r := n.Raw
	if u := strVal(ob["uuid"]); u != "" {
		n.Credential = u
		r["uuid"] = u
	}
	if p := strVal(ob["password"]); p != "" {
		if n.Credential == "" {
			n.Credential = p
		}
		r["password"] = p
	}
	if u := strVal(ob["username"]); u != "" {
		r["username"] = u
		// socks/http 的认证身份是用户名，凭据指纹优先用它。
		n.Credential = u
	}
	if m := strVal(ob["method"]); m != "" {
		r["method"] = m
	}
	if m := strVal(ob["security"]); m != "" && proto == "vmess" {
		r["cipher"] = m
	}
	if al := ob["alter_id"]; al != nil {
		r["alterId"] = intVal(al)
	}
	if flow := strVal(ob["flow"]); flow != "" {
		r["flow"] = flow
	}
	if enc := strVal(ob["encryption"]); enc != "" {
		r["encryption"] = enc
	}
	if pe := firstNonEmptyStr(strVal(ob["packet_encoding"]), strVal(ob["packet-encoding"])); pe != "" {
		r["packetEncoding"] = pe
	}
	if proto == "ss" {
		// sing-box 的 shadowsocks 插件：plugin=obfs-local / v2ray-plugin，plugin_opts 是
		// 分号分隔的字符串（跟 SIP002 一样），复用 parseSSPlugin 归一成 mihomo 结构。
		if plugin := strVal(ob["plugin"]); plugin != "" {
			if opts := firstNonEmptyStr(strVal(ob["plugin_opts"]), strVal(ob["plugin-opts"])); opts != "" {
				plugin = plugin + ";" + opts
			}
			r["plugin"] = plugin
			if name, opts := parseSSPlugin(plugin); name != "" {
				r["pluginName"] = name
				r["pluginOpts"] = opts
			}
		}
	}
	network := "tcp"
	if t, ok := ob["transport"].(map[string]any); ok {
		network = strVal(t["type"])
		switch network {
		case "ws":
			r["wsPath"] = strVal(t["path"])
			if h, ok := t["headers"].(map[string]any); ok {
				r["wsHost"] = strVal(h["Host"])
			}
		case "grpc":
			r["grpcService"] = strVal(t["service_name"])
		case "http":
			r["h2Path"] = strVal(t["path"])
		case "httpupgrade":
			r["wsPath"] = strVal(t["path"])
			r["wsHost"] = strVal(t["host"])
		}
	}
	r["network"] = network
	if tls, ok := ob["tls"].(map[string]any); ok {
		if b, _ := tls["enabled"].(bool); b {
			r["security"] = "tls"
			r["tls"] = true
			r["sni"] = strVal(tls["server_name"])
			if alpn, ok := tls["alpn"].([]any); ok && len(alpn) > 0 {
				var list []string
				for _, a := range alpn {
					list = append(list, strVal(a))
				}
				r["alpn"] = list
			}
			if ins, _ := tls["insecure"].(bool); ins {
				r["allowInsecure"] = true
			}
			if utls, ok := tls["utls"].(map[string]any); ok {
				if fp := strVal(utls["fingerprint"]); fp != "" {
					r["fingerprint"] = fp
				}
			}
			if re, ok := tls["reality"].(map[string]any); ok {
				r["security"] = "reality"
				r["reality"] = true
				r["pbk"] = strVal(re["public_key"])
				r["sid"] = strVal(re["short_id"])
			}
		}
	}
	if proto == "hysteria2" {
		if obfs, ok := ob["obfs"].(map[string]any); ok {
			r["obfs"] = strVal(obfs["type"])
			r["obfsPassword"] = strVal(obfs["password"])
		}
		r["up"] = strVal(ob["up_mbps"])
		r["down"] = strVal(ob["down_mbps"])
		// sing-box 的 server_ports 是 ["443:8443"] 这类范围数组，mihomo 用逗号分隔的 ports。
		if ports := stringList(ob["server_ports"]); len(ports) > 0 {
			for i, item := range ports {
				ports[i] = strings.ReplaceAll(item, ":", "-")
			}
			r["ports"] = strings.Join(ports, ",")
		}
		if hop := intVal(ob["hop_interval"]); hop > 0 {
			r["hopInterval"] = strconv.Itoa(hop)
		}
	}
	if proto == "tuic" {
		r["congestion"] = strVal(ob["congestion_control"])
		r["udpRelayMode"] = strVal(ob["udp_relay_mode"])
		if b, _ := ob["reduce_rtt"].(bool); b {
			r["reduceRtt"] = true
		}
		if b, _ := ob["disable_sni"].(bool); b {
			r["disableSni"] = true
		}
		if b, _ := ob["udp_over_stream"].(bool); b {
			r["udpOverStream"] = true
		}
		if alpn := stringList(ob["alpn"]); len(alpn) > 0 {
			r["alpn"] = alpn
		}
	}
	if proto == "wireguard" {
		if pk := strVal(ob["private_key"]); pk != "" {
			r["privatekey"] = pk
			n.Credential = pk
		}
		r["publickey"] = strVal(ob["peer_public_key"])
		r["presharedkey"] = strVal(ob["pre_shared_key"])
		// sing-box 的 local_address 是数组，configgen 需要逗号拼接的字符串。
		switch la := ob["local_address"].(type) {
		case string:
			r["address"] = la
		case []any:
			list := make([]string, 0, len(la))
			for _, v := range la {
				if s := strVal(v); s != "" {
					list = append(list, s)
				}
			}
			r["address"] = strings.Join(list, ",")
		}
	}
	return n
}

// stringList 把 JSON 数组（[]any）转成 []string。
func stringList(v any) []string {
	var out []string
	switch x := v.(type) {
	case []any:
		for _, item := range x {
			if s := strVal(item); s != "" {
				out = append(out, s)
			}
		}
	case []string:
		out = append(out, x...)
	case string:
		if x != "" {
			out = append(out, x)
		}
	}
	return out
}
