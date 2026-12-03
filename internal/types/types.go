// Package types 定义跨模块共享的数据结构。
// 约定：所有包都只依赖本包，不互相依赖，避免循环引用。
package types

// Node 是订阅解析后的单个节点。
type Node struct {
	ID          string         `json:"id"`          // 稳定指纹 sha1(protocol|server|port|credential|params)
	Name        string         `json:"name"`        // 原始节点名
	DisplayName string         `json:"displayName"` // 清洗后的名字
	Protocol    string         `json:"protocol"`    // vless | vmess | ss | ssr | trojan | hysteria2 | tuic | anytls | socks | http | wireguard
	Server      string         `json:"server"`
	Port        int            `json:"port"`
	Credential  string         `json:"-"` // uuid / password（不落 JSON）
	Country     string         `json:"country"`
	CountryCode string         `json:"countryCode"`
	Flag        string         `json:"flag"`
	Raw         map[string]any `json:"-"` // 协议原始参数，供 configgen 生成出站配置
	Enabled     bool           `json:"enabled"`
	LatencyMs   int            `json:"latencyMs"`
	ExitIP      string         `json:"exitIp"`
	ExitCountry string         `json:"exitCountry"`
	SupportedBy string         `json:"supportedBy"` // 内核 id：mihomo | sing-box | xray
	SubID       string         `json:"subId"`       // 来源订阅 id；空字符串表示手动导入
	SeenAt      int64          `json:"seenAt"`
}

// PortView 是端口页的一行。
type PortView struct {
	Port        int    `json:"port"`
	NodeID      string `json:"nodeId"`
	Name        string `json:"name"`
	Country     string `json:"country"`
	CountryCode string `json:"countryCode"`
	Flag        string `json:"flag"`
	Protocol    string `json:"protocol"`
	Server      string `json:"server"`
	ExitIP      string `json:"exitIp"`
	ExitCountry string `json:"exitCountry"`
	LatencyMs   int    `json:"latencyMs"` // TCP 握手延迟（经该节点，ms）
	ProbeMs     int    `json:"probeMs"`   // 完整出口实测（HTTPS 请求）耗时，ms
	State       string `json:"state"`     // online | offline | error
	Err         string `json:"err,omitempty"`
}

// Settings 全局设置。
type Settings struct {
	BasePort       int    `json:"basePort"`     // 起始端口，默认 20000
	Mode           string `json:"mode"`         // node（默认，一节点一端口）
	RefreshHours   int    `json:"refreshHours"` // 订阅刷新间隔
	EnableProbe    bool   `json:"enableProbe"`  // 是否出口实测
	ProbeMinutes   int    `json:"probeMinutes"` // 实测间隔
	DNSMode        string `json:"dnsMode"`      // fake-ip | redir-host
	StartAtLogin   bool   `json:"startAtLogin"`
	MinimizeToTray bool   `json:"minimizeToTray"`
}

// DefaultSettings 返回默认设置。
func DefaultSettings() Settings {
	return Settings{
		BasePort:       20000,
		Mode:           "node",
		RefreshHours:   6,
		EnableProbe:    true,
		ProbeMinutes:   10,
		DNSMode:        "fake-ip",
		MinimizeToTray: true,
	}
}

// Subscription 订阅。
type Subscription struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	URL           string `json:"url"`
	UA            string `json:"ua"`
	LastFetch     int64  `json:"lastFetch"`
	LastStatus    string `json:"lastStatus"` // ok | error:xxx
	UserInfo      string `json:"userInfo"`   // subscription-userinfo 原文
	IntervalHours int    `json:"intervalHours"`
	NodeCount     int    `json:"nodeCount"`
}

// ImportResult 批量导入节点（单条或多行分享链接、base64、Clash YAML、sing-box JSON）的结果。
type ImportResult struct {
	Imported int      `json:"imported"` // 新增成功数
	Skipped  int      `json:"skipped"`  // 与已有节点重复而跳过
	Failed   int      `json:"failed"`   // 解析失败数
	Errors   []string `json:"errors"`   // 前若干条失败原因（含行号）
}

// Probe 一次出口实测结果。
type Probe struct {
	Port        int    `json:"port"`
	OK          bool   `json:"ok"`
	ExitIP      string `json:"exitIp"`
	ExitCountry string `json:"exitCountry"`
	LatencyMs   int    `json:"latencyMs"` // TCP 握手延迟（经该节点）
	ProbeMs     int    `json:"probeMs"`   // 完整出口实测耗时（HTTP/TLS 全链路）
	Err         string `json:"err,omitempty"`
	At          int64  `json:"at"`
}

// AppState 是前端拉取的完整状态。
type AppState struct {
	Running       bool           `json:"running"`
	KernelVersion string         `json:"kernelVersion"`
	NodeCount     int            `json:"nodeCount"`
	CountryCount  int            `json:"countryCount"`
	HiddenCount   int            `json:"hiddenCount"`
	PortCount     int            `json:"portCount"`
	Probing       bool           `json:"probing"` // 出口实测进行中
	ProbeAt       int64          `json:"probeAt"` // 上次实测完成时间（unix 秒，0=从未）
	Ports         []PortView     `json:"ports"`
	Subscriptions []Subscription `json:"subscriptions"`
	Settings      Settings       `json:"settings"`
	LastError     string         `json:"lastError"`
}
