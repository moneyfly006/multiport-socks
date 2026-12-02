// Package geo 识别节点所属国家/地区。
//
// 识别优先级（Detect）：
//  1. 节点名里的国旗 emoji（区域指示符组合，如 🇭🇰）；
//  2. 关键词词典：中文/英文/日文/韩文国家名、城市与机场、中转线路名、二字码 token；
//  3. 离线 Country.mmdb（仅在 SetMMDB 设置路径、且 server 是 IP 字面量时启用；
//     同步、无网络、不做 DNS 解析）；
//  4. 兜底 ("未知", "XX", "🏳️")。
//
// 契约（不要改签名）：
//
//	Detect(name, server string) (country, code, flag string)
//	SetMMDB(path string)
package geo

import (
	"net"
	"net/netip"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/oschwald/maxminddb-golang"
)

// 兜底返回值。
const (
	UnknownCountry = "未知"
	UnknownCode    = "XX"
	UnknownFlag    = "\U0001F3F3\uFE0F" // 🏳️
)

// rule 是一条词典命中规则：key 为关键词，country/code 为归属地。
type rule struct {
	key     string // 匹配用关键词（ASCII 已转小写；CJK 原样）
	flat    string // 仅短语用：去掉空格后的形式，用于匹配 "HongKong" 这类连写
	country string // 规范中文名
	code    string // 两位 ISO 3166-1 alpha-2 代码（大写）
}

var (
	// cjkRules 按关键词 rune 长度降序排列，保证 "印度尼西亚" 先于 "印度" 命中。
	cjkRules []rule
	// phraseRules 为含空格的英文短语（"Hong Kong"），按长度降序。
	phraseRules []rule
	// tokenRules 为单 token 关键词（国家全称/城市/机场/二字码），全部小写。
	tokenRules map[string]rule
	// countryName 为 code -> 规范中文名，用于 emoji / mmdb 结果反查。
	countryName map[string]string
)

func init() {
	tokenRules = make(map[string]rule, 1024)
	countryName = make(map[string]string, 128)

	for _, d := range allDefs() {
		code := strings.ToUpper(strings.TrimSpace(d.code))
		if code == "" {
			continue
		}
		if _, ok := countryName[code]; !ok {
			countryName[code] = d.country
		}
		for _, k := range d.keys {
			key := strings.TrimSpace(k)
			if key == "" {
				continue
			}
			if isCJKKey(key) {
				cjkRules = append(cjkRules, rule{key: key, country: d.country, code: code})
				continue
			}
			lk := strings.ToLower(key)
			if strings.Contains(lk, " ") {
				phraseRules = append(phraseRules, rule{
					key:     lk,
					flat:    strings.ReplaceAll(lk, " ", ""),
					country: d.country,
					code:    code,
				})
				continue
			}
			if _, ok := tokenRules[lk]; !ok { // 先定义者优先，避免后出现的歧义条目覆盖
				tokenRules[lk] = rule{key: lk, country: d.country, code: code}
			}
		}
	}

	// 稳定排序：等长关键词保持 countryDefs 声明顺序（HK/TW/MO 等地区先于 CN）。
	sort.SliceStable(cjkRules, func(i, j int) bool {
		return utf8.RuneCountInString(cjkRules[i].key) > utf8.RuneCountInString(cjkRules[j].key)
	})
	sort.SliceStable(phraseRules, func(i, j int) bool {
		return len(phraseRules[i].key) > len(phraseRules[j].key)
	})
}

// isCJKKey 判断关键词是否含非 ASCII 字符（中文/日文假名/韩文等），
// 这类关键词用子串匹配；纯 ASCII 关键词走 token/短语匹配。
func isCJKKey(s string) bool {
	for _, r := range s {
		if r > 0x7F {
			return true
		}
	}
	return false
}

// Detect 从节点名/服务器地址识别国家。
//
// name 为节点名（订阅里的 remark），server 为节点服务器地址（IP 或域名）。
// 词典无法识别时才用 mmdb 查 server；域名不做 DNS 解析，直接返回未知。
func Detect(name, server string) (country, code, flag string) {
	name = strings.TrimSpace(name)

	// 1) 国旗 emoji 优先级最高：节点名标了旗就以旗为准。
	if c := emojiFlagCode(name); c != "" {
		return countryForCode(c), c, flagForCode(c)
	}

	// 2) 关键词词典：先 CJK（中文/日文/韩文），再英文短语/城市/二字码。
	if r, ok := matchCJK(name); ok {
		return r.country, r.code, flagForCode(r.code)
	}
	if r, ok := matchASCII(name); ok {
		return r.country, r.code, flagForCode(r.code)
	}

	// 3) 离线 mmdb 兜底（仅 IP；域名不解析，保持同步无网络）。
	if code, nm := mmdb.lookup(server); code != "" {
		return countryFromMMDB(code, nm), code, flagForCode(code)
	}

	// 4) 兜底。
	return UnknownCountry, UnknownCode, UnknownFlag
}

// countryForCode 按二字码返回中文名，未知码返回码本身。
func countryForCode(code string) string {
	if c, ok := countryName[code]; ok && c != "" {
		return c
	}
	return code
}

// countryFromMMDB 优先用内置词典的中文名，其次用 mmdb 的本地化名，最后退化为码。
func countryFromMMDB(code, name string) string {
	if c, ok := countryName[code]; ok && c != "" {
		return c
	}
	if name != "" {
		return name
	}
	return code
}

// emojiFlagCode 提取节点名中第一个国旗 emoji 对应的二字码（区域指示符 A-Z 组合）。
// 例如 "🇭🇰 HK-01" -> "HK"；"🇺🇸" -> "US"。
func emojiFlagCode(name string) string {
	const (
		riBase  = 0x1F1E6 // REGIONAL INDICATOR SYMBOL LETTER A
		riLast  = 0x1F1FF // REGIONAL INDICATOR SYMBOL LETTER Z
		letterA = 'A'
	)
	var prev rune = -1
	for _, r := range name {
		if r < riBase || r > riLast {
			prev = -1
			continue
		}
		if prev >= 0 {
			return string([]rune{
				letterA + (prev - riBase),
				letterA + (r - riBase),
			})
		}
		prev = r
	}
	return ""
}

// flagForCode 用区域指示符从二字码推导国旗 emoji；非法/未知码返回 🏳️。
func flagForCode(code string) string {
	if len(code) != 2 {
		return UnknownFlag
	}
	out := make([]rune, 0, 2)
	for _, c := range strings.ToUpper(code) {
		if c < 'A' || c > 'Z' {
			return UnknownFlag
		}
		out = append(out, 0x1F1E6+(c-'A'))
	}
	return string(out)
}

// matchCJK 在节点名里做 CJK 关键词子串匹配。
func matchCJK(name string) (rule, bool) {
	if name == "" {
		return rule{}, false
	}
	for _, r := range cjkRules {
		if strings.Contains(name, r.key) {
			return r, true
		}
	}
	return rule{}, false
}

// matchASCII 先匹配英文短语（按 token 边界），再匹配单 token 关键词/二字码。
func matchASCII(name string) (rule, bool) {
	toks := asciiTokens(name)
	if len(toks) == 0 {
		return rule{}, false
	}
	padded := " " + strings.Join(toks, " ") + " "
	flat := strings.ReplaceAll(padded, " ", "")
	for _, r := range phraseRules {
		// 带边界匹配（" Hong Kong "）；flat 形式兼容 "HongKong" 连写。
		if strings.Contains(padded, " "+r.key+" ") || (r.flat != "" && strings.Contains(flat, r.flat)) {
			return r, true
		}
	}
	for _, t := range toks {
		if !matchableToken(t) {
			continue
		}
		if r, ok := tokenRules[t]; ok {
			return r, true
		}
	}
	return rule{}, false
}

// matchableToken 过滤不参与匹配的 token：纯数字串、长十六进制串（uuid/指纹）。
func matchableToken(t string) bool {
	if t == "" {
		return false
	}
	if isAllDigits(t) {
		return false
	}
	if len(t) >= 6 && isAllHex(t) {
		return false
	}
	return true
}

func isAllDigits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func isAllHex(s string) bool {
	for _, c := range s {
		switch {
		case c >= '0' && c <= '9':
		case c >= 'a' && c <= 'f':
		case c >= 'A' && c <= 'F':
		default:
			return false
		}
	}
	return true
}

// latinFold 把常见拉丁字母变音（大小写）折叠成 ASCII，便于 "São Paulo"/"Zürich" 匹配。
var latinFold = map[rune]string{
	'á': "a", 'à': "a", 'â': "a", 'ä': "a", 'ã': "a", 'å': "a", 'ā': "a", 'ă': "a", 'ą': "a",
	'Á': "a", 'À': "a", 'Â': "a", 'Ä': "a", 'Ã': "a", 'Å': "a", 'Ā': "a", 'Ă': "a", 'Ą': "a",
	'é': "e", 'è': "e", 'ê': "e", 'ë': "e", 'ē': "e", 'ė': "e", 'ę': "e",
	'É': "e", 'È': "e", 'Ê': "e", 'Ë': "e", 'Ē': "e", 'Ė': "e", 'Ę': "e",
	'í': "i", 'ì': "i", 'î': "i", 'ï': "i", 'ī': "i",
	'Í': "i", 'Ì': "i", 'Î': "i", 'Ï': "i", 'Ī': "i",
	'ó': "o", 'ò': "o", 'ô': "o", 'ö': "o", 'õ': "o", 'ø': "o", 'ō': "o",
	'Ó': "o", 'Ò': "o", 'Ô': "o", 'Ö': "o", 'Õ': "o", 'Ø': "o", 'Ō': "o",
	'ú': "u", 'ù': "u", 'û': "u", 'ü': "u", 'ū': "u",
	'Ú': "u", 'Ù': "u", 'Û': "u", 'Ü': "u", 'Ū': "u",
	'ç': "c", 'Ç': "c", 'ñ': "n", 'Ñ': "n", 'ý': "y", 'ÿ': "y", 'Ý': "y",
	'ß': "ss", 'ẞ': "ss", 'æ': "ae", 'Æ': "ae", 'œ': "oe", 'Œ': "oe",
}

// asciiTokens 把节点名切成 ASCII token 序列：
//   - 非字母数字（含 CJK、'-'、'_'、'/'、'｜'、'【】'、空格等）都是分隔符；
//   - 字母与数字交界处也切分（"HK01" -> "hk","01"，"US-LA-01" -> "us","la","01"）；
//   - 常见变音字母折叠为 ASCII。
func asciiTokens(name string) []string {
	var (
		toks      = make([]string, 0, 8)
		b         strings.Builder
		prevDigit bool
	)
	flush := func() {
		if b.Len() > 0 {
			toks = append(toks, b.String())
			b.Reset()
		}
	}
	for _, r := range name {
		switch {
		case r >= '0' && r <= '9':
			if !prevDigit {
				flush()
			}
			prevDigit = true
			b.WriteRune(r)
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
			if prevDigit {
				flush()
			}
			prevDigit = false
			b.WriteRune(r)
		default:
			if f, ok := latinFold[r]; ok {
				if prevDigit {
					flush()
				}
				prevDigit = false
				b.WriteString(f)
				continue
			}
			flush()
			prevDigit = false
		}
	}
	flush()
	// 统一小写（latinFold 已小写化，但直接写出的字母可能是大写）。
	for i, t := range toks {
		if strings.ToLower(t) != t {
			toks[i] = strings.ToLower(t)
		}
	}
	return toks
}

// ---------------------------------------------------------------------------
// 离线 mmdb 兜底
// ---------------------------------------------------------------------------

type mmdbCountry struct {
	ISOCode string            `maxminddb:"iso_code"`
	Names   map[string]string `maxminddb:"names"`
}

type mmdbRecord struct {
	Country            mmdbCountry `maxminddb:"country"`
	RegisteredCountry  mmdbCountry `maxminddb:"registered_country"`
	RepresentedCountry mmdbCountry `maxminddb:"represented_country"`
}

type ipResult struct {
	code string
	name string
}

// mmdbStore 懒加载 Country.mmdb：sync.Once 打开，sync.RWMutex 保护路径/句柄，
// 并带 IP -> 结果缓存。打不开时静默降级（清空 path/句柄），Detect 退回未知。
type mmdbStore struct {
	mu   sync.RWMutex
	path string
	once *sync.Once
	db   *maxminddb.Reader

	cacheMu sync.RWMutex
	cache   map[string]ipResult
}

var mmdb = &mmdbStore{
	once:  &sync.Once{},
	cache: make(map[string]ipResult),
}

// SetMMDB 设置离线 mmdb 路径（为空则不做 IP 兜底）。
// 替换路径会关闭旧句柄并清空缓存；真正的打开动作推迟到第一次查询。
func SetMMDB(path string) {
	path = strings.TrimSpace(path)

	// 关闭旧句柄必须在写锁内：lookup 在 RLock 内完成 db.Lookup，
	// 避免 Close(munmap) 与并发查询竞争。
	mmdb.mu.Lock()
	old := mmdb.db
	mmdb.db = nil
	mmdb.path = path
	mmdb.once = &sync.Once{}
	if old != nil {
		_ = old.Close()
	}
	mmdb.mu.Unlock()

	mmdb.cacheMu.Lock()
	mmdb.cache = make(map[string]ipResult)
	mmdb.cacheMu.Unlock()
}

// open 打开 path 对应的 mmdb；失败则静默降级并清空状态。
func (s *mmdbStore) open(path string) {
	r, err := maxminddb.Open(path)

	s.mu.Lock()
	defer s.mu.Unlock()

	// 打开期间 SetMMDB 改过路径：丢弃这次结果。
	if s.path != path || s.path == "" {
		if r != nil {
			_ = r.Close()
		}
		return
	}
	if err != nil {
		s.path = ""
		s.db = nil
		s.once = &sync.Once{}
		s.cacheMu.Lock()
		s.cache = make(map[string]ipResult)
		s.cacheMu.Unlock()
		return
	}
	s.db = r
}

// lookup 用 server 查 mmdb。只接受 IP 字面量（含 [::1] / ip:port 形式），
// 域名一律返回空（不做 DNS，保持同步、无网络）。
func (s *mmdbStore) lookup(server string) (code, name string) {
	addr, ok := parseIP(server)
	if !ok {
		return "", ""
	}
	key := addr.String()

	s.cacheMu.RLock()
	if r, hit := s.cache[key]; hit {
		s.cacheMu.RUnlock()
		return r.code, r.name
	}
	s.cacheMu.RUnlock()

	s.mu.RLock()
	if s.path == "" {
		s.mu.RUnlock()
		return "", ""
	}
	if s.db == nil {
		path, once := s.path, s.once
		s.mu.RUnlock()
		once.Do(func() { s.open(path) })
		s.mu.RLock()
		if s.path == "" || s.db == nil {
			s.mu.RUnlock()
			return "", ""
		}
	}
	// 整个 Lookup 期间持有读锁，SetMMDB 的 Close 拿到写锁才能返回，
	// 防止 mmap 被 munmap 后仍被读取。
	var rec mmdbRecord
	err := s.db.Lookup(net.IP(addr.AsSlice()), &rec)
	s.mu.RUnlock()
	if err != nil {
		return "", ""
	}

	code, name = pickMMDBCountry(rec)
	if code == "" {
		return "", ""
	}

	s.cacheMu.Lock()
	s.cache[key] = ipResult{code: code, name: name}
	s.cacheMu.Unlock()
	return code, name
}

// pickMMDBCountry 从记录里挑国家：country -> registered_country -> represented_country。
func pickMMDBCountry(rec mmdbRecord) (code, name string) {
	for _, c := range []mmdbCountry{rec.Country, rec.RegisteredCountry, rec.RepresentedCountry} {
		iso := strings.ToUpper(strings.TrimSpace(c.ISOCode))
		if iso == "" {
			continue
		}
		return iso, localizedName(c.Names)
	}
	return "", ""
}

// localizedName 优先中文名，其次英文名。
func localizedName(names map[string]string) string {
	if len(names) == 0 {
		return ""
	}
	for _, k := range []string{"zh-CN", "zh-Hans", "zh", "zh-TW", "zh-Hant", "en"} {
		if v := strings.TrimSpace(names[k]); v != "" {
			return v
		}
	}
	return ""
}

// parseIP 把 server 解析为 IP 字面量；兼容 "[::1]"、"1.2.3.4:443"、"::1"。
func parseIP(server string) (netip.Addr, bool) {
	s := strings.TrimSpace(server)
	if s == "" {
		return netip.Addr{}, false
	}
	if addr, err := netip.ParseAddr(s); err == nil {
		return addr, true
	}
	// 带端口 / 方括号形式。
	if host, _, err := net.SplitHostPort(s); err == nil {
		if addr, err := netip.ParseAddr(host); err == nil {
			return addr, true
		}
	}
	trimmed := strings.Trim(s, "[]")
	if addr, err := netip.ParseAddr(trimmed); err == nil {
		return addr, true
	}
	if ip := net.ParseIP(trimmed); ip != nil {
		if addr, ok := netip.AddrFromSlice(ip); ok {
			return addr, true
		}
	}
	return netip.Addr{}, false
}

// ---------------------------------------------------------------------------
// 国家/地区关键词词典（≥200 条；按需增补，勿删）
// ---------------------------------------------------------------------------

type countryDef struct {
	code    string   // ISO 3166-1 alpha-2（大写）
	country string   // 规范中文名（UI 展示）
	keys    []string // 关键词：中文/英文/日文/韩文国家名、城市、机场、二字码、中转线路名
}

var countryDefs = []countryDef{
	{
		code: "HK", country: "香港",
		keys: []string{
			"香港", "深港", "京港", "沪港", "滬港", "广港", "廣港", "穗港",
			"尖沙咀", "尖沙嘴", "港岛", "港島", "九龙", "九龍", "新界", "沙田",
			"将军澳", "將軍澳", "荃湾", "荃灣", "观塘", "觀塘", "中环", "中環",
			"铜锣湾", "銅鑼灣", "屯门", "屯門", "元朗", "大埔",
			"赤鱲角", "港服", "香港岛",
			"HKG", "HK", "Hong Kong", "HongKong", "Kowloon",
		},
	},
	{
		code: "TW", country: "台湾",
		keys: []string{
			"台湾", "台灣", "臺灣", "台北", "台中", "台南", "高雄", "新竹",
			"桃园", "桃園", "花莲", "花蓮", "基隆", "嘉义", "嘉義", "彰化",
			"屏东", "屏東", "宜兰", "宜蘭", "深台", "中华电信", "中華電信",
			"TPE", "TSA", "KHH", "TW", "Taiwan", "Taipei", "Kaohsiung",
			"Taichung", "Tainan", "Hsinchu",
		},
	},
	{
		code: "MO", country: "澳门",
		keys: []string{
			"澳门", "澳門", "氹仔", "MO", "Macau", "Macao",
		},
	},
	{
		code: "SG", country: "新加坡",
		keys: []string{
			"新加坡", "新加坡市", "狮城", "獅城", "坡县", "坡縣", "星洲",
			"星国", "星國", "樟宜",
			"SIN", "SG", "Singapore", "Changi",
		},
	},
	{
		code: "JP", country: "日本",
		keys: []string{
			"日本", "东京", "東京", "大阪", "名古屋", "福冈", "福岡", "札幌",
			"横滨", "橫濱", "京都", "神户", "神戶", "那霸", "冲绳", "沖繩",
			"埼玉", "千叶", "千葉", "沪日", "滬日", "东京都",
			"NRT", "HND", "KIX", "ITM", "CTS", "FUK", "OKA",
			"JP", "Japan", "Tokyo", "Osaka", "Nagoya", "Fukuoka", "Sapporo",
			"Yokohama", "Kyoto", "Kobe", "Okinawa", "Naha",
		},
	},
	{
		code: "KR", country: "韩国",
		keys: []string{
			"韩国", "韓國", "南韩", "南韓", "首尔", "首爾", "釜山", "仁川",
			"大邱", "光州", "大田", "济州", "濟州",
			"ICN", "GMP", "PUS", "KR", "Korea", "Seoul", "Busan", "Incheon",
			"Jeju", "South Korea",
		},
	},
	{
		code: "KP", country: "朝鲜",
		keys: []string{
			"朝鲜", "朝鮮", "北韩", "北韓", "平壤",
			"KP", "North Korea", "Pyongyang",
		},
	},
	{
		code: "US", country: "美国",
		keys: []string{
			"美国", "美國", "洛杉矶", "洛杉磯", "圣何塞", "聖何塞", "圣荷西",
			"聖荷西", "硅谷", "矽谷", "西雅图", "西雅圖", "纽约", "紐約",
			"芝加哥", "达拉斯", "達拉斯", "迈阿密", "邁阿密", "华盛顿", "華盛頓",
			"波士顿", "波士頓", "凤凰城", "鳳凰城", "圣迭戈", "拉斯维加斯",
			"拉斯維加斯", "丹佛", "休斯顿", "休斯敦", "波特兰", "波特蘭",
			"阿什本", "美西", "美东", "美東", "美中", "圣克拉拉", "聖克拉拉",
			"圣塔克拉拉",
			"US", "USA", "United States", "America", "LA", "LAX", "SFO", "SJC",
			"JFK", "EWR", "ORD", "DFW", "SEA", "MIA", "BOS", "IAD", "ATL",
			"DEN", "LAS", "PDX", "SAN", "PHX", "IAH",
			"Los Angeles", "San Jose", "San Diego", "Silicon Valley", "Seattle",
			"New York", "Chicago", "Dallas", "Miami", "Washington", "Boston",
			"Phoenix", "Las Vegas", "Denver", "Houston", "Portland", "Ashburn",
			"Santa Clara",
		},
	},
	{
		code: "CA", country: "加拿大",
		keys: []string{
			"加拿大", "多伦多", "多倫多", "温哥华", "溫哥華", "蒙特利尔",
			"蒙特利爾", "渥太华", "渥太華", "卡尔加里",
			"CA", "Canada", "Toronto", "Vancouver", "Montreal", "Calgary",
			"YYZ", "YVR", "YUL",
		},
	},
	{
		code: "GB", country: "英国",
		keys: []string{
			"英国", "英國", "英格兰", "英格蘭", "苏格兰", "蘇格蘭", "威尔士",
			"威爾斯", "伦敦", "倫敦", "曼彻斯特", "曼徹斯特", "伯明翰",
			"爱丁堡", "愛丁堡", "格拉斯哥", "利物浦",
			"UK", "GB", "United Kingdom", "England", "Britain", "London",
			"Manchester", "Birmingham", "Edinburgh", "Glasgow", "Liverpool",
			"LHR", "LGW", "MAN",
		},
	},
	{
		code: "FR", country: "法国",
		keys: []string{
			"法国", "法國", "法兰西", "巴黎", "马赛", "馬賽", "里昂", "尼斯",
			"FR", "France", "Paris", "Marseille", "Lyon", "Nice", "CDG", "ORY",
		},
	},
	{
		code: "DE", country: "德国",
		keys: []string{
			"德国", "德國", "法兰克福", "法蘭克福", "柏林", "慕尼黑", "汉堡",
			"漢堡", "杜塞尔多夫", "杜塞爾多夫", "科隆", "斯图加特", "斯圖加特",
			"DE", "Germany", "Frankfurt", "Berlin", "Munich", "Hamburg",
			"Dusseldorf", "Cologne", "Stuttgart", "FRA", "MUC", "BER", "DUS",
		},
	},
	{
		code: "RU", country: "俄罗斯",
		keys: []string{
			"俄罗斯", "俄羅斯", "俄国", "俄國", "莫斯科", "圣彼得堡",
			"聖彼得堡", "新西伯利亚", "新西伯利亞", "叶卡捷琳堡",
			"葉卡捷琳堡", "海参崴", "海參崴", "符拉迪沃斯托克",
			"RU", "Russia", "Moscow", "Saint Petersburg", "Petersburg",
			"Novosibirsk", "Vladivostok", "SVO", "DME", "LED",
		},
	},
	{
		code: "AU", country: "澳大利亚",
		keys: []string{
			"澳大利亚", "澳大利亞", "澳洲", "悉尼", "雪梨", "墨尔本", "墨爾本",
			"布里斯班", "珀斯", "堪培拉", "阿德莱德", "阿德萊德", "黄金海岸",
			"黃金海岸",
			"AU", "Australia", "Sydney", "Melbourne", "Brisbane", "Perth",
			"Canberra", "Adelaide", "SYD", "MEL", "BNE", "PER",
		},
	},
	{
		code: "IN", country: "印度",
		keys: []string{
			"印度", "孟买", "孟買", "新德里", "德里", "班加罗尔", "班加羅爾",
			"金奈", "海得拉巴", "加尔各答", "加爾各答",
			"IN", "India", "Mumbai", "Delhi", "New Delhi", "Bangalore",
			"Chennai", "Hyderabad", "Kolkata", "BOM", "DEL", "BLR", "MAA",
		},
	},
	{
		code: "ID", country: "印尼",
		keys: []string{
			"印度尼西亚", "印度尼西亞", "印尼", "雅加达", "雅加達", "泗水",
			"巴厘岛", "巴厘島", "巴厘", "万隆", "萬隆", "棉兰", "棉蘭",
			"ID", "Indonesia", "Jakarta", "Bali", "Surabaya", "Bandung",
			"CGK", "DPS",
		},
	},
	{
		code: "MY", country: "马来西亚",
		keys: []string{
			"马来西亚", "馬來西亞", "马来", "馬來", "吉隆坡", "槟城", "檳城",
			"新山", "怡保", "沙巴", "古晋",
			"MY", "Malaysia", "Kuala Lumpur", "Penang", "Johor", "KUL", "Sabah",
		},
	},
	{
		code: "VN", country: "越南",
		keys: []string{
			"越南", "河内", "河內", "胡志明", "西贡", "西貢", "岘港", "峴港",
			"芽庄", "芽莊",
			"VN", "Vietnam", "Hanoi", "Ho Chi Minh", "Saigon", "Da Nang",
			"Nha Trang", "HAN", "SGN",
		},
	},
	{
		code: "PH", country: "菲律宾",
		keys: []string{
			"菲律宾", "菲律賓", "马尼拉", "馬尼拉", "宿务", "宿霧", "克拉克",
			"达沃", "達沃",
			"PH", "Philippines", "Manila", "Cebu", "Clark", "Davao", "MNL", "CEB",
		},
	},
	{
		code: "TH", country: "泰国",
		keys: []string{
			"泰国", "泰國", "曼谷", "清迈", "清邁", "普吉", "芭提雅", "芭堤雅",
			"甲米",
			"TH", "Thailand", "Bangkok", "Chiang Mai", "Phuket", "Pattaya",
			"BKK", "HKT", "CNX",
		},
	},
	{
		code: "TR", country: "土耳其",
		keys: []string{
			"土耳其", "伊斯坦布尔", "伊斯坦堡", "伊斯坦布爾", "安卡拉",
			"安塔利亚", "安塔利亞",
			"TR", "Turkey", "Istanbul", "Ankara", "Antalya", "IST", "SAW", "AYT",
		},
	},
	{
		code: "NL", country: "荷兰",
		keys: []string{
			"荷兰", "荷蘭", "阿姆斯特丹", "鹿特丹", "海牙",
			"NL", "Netherlands", "Holland", "Amsterdam", "Rotterdam",
			"The Hague", "AMS", "RTM",
		},
	},
	{
		code: "SE", country: "瑞典",
		keys: []string{
			"瑞典", "斯德哥尔摩", "斯德哥爾摩", "哥德堡",
			"SE", "Sweden", "Stockholm", "Gothenburg", "ARN",
		},
	},
	{
		code: "CH", country: "瑞士",
		keys: []string{
			"瑞士", "苏黎世", "蘇黎世", "日内瓦", "日內瓦", "伯尔尼", "伯爾尼",
			"巴塞尔", "巴塞爾",
			"CH", "Switzerland", "Zurich", "Geneva", "Bern", "Basel", "ZRH", "GVA",
		},
	},
	{
		code: "IT", country: "意大利",
		keys: []string{
			"意大利", "義大利", "罗马", "羅馬", "米兰", "米蘭", "威尼斯",
			"都灵", "都靈", "佛罗伦萨", "佛羅倫薩",
			"IT", "Italy", "Rome", "Milan", "Venice", "Turin", "Florence",
			"FCO", "MXP", "VCE",
		},
	},
	{
		code: "ES", country: "西班牙",
		keys: []string{
			"西班牙", "马德里", "馬德里", "巴塞罗那", "巴塞隆納", "巴塞隆拿",
			"瓦伦西亚", "瓦倫西亞",
			"ES", "Spain", "Madrid", "Barcelona", "Valencia", "MAD", "BCN",
		},
	},
	{
		code: "AE", country: "阿联酋",
		keys: []string{
			"阿联酋", "阿聯酋", "阿拉伯联合酋长国", "阿拉伯聯合酋長國", "迪拜",
			"杜拜", "阿布扎比", "阿布達比", "沙迦",
			"AE", "UAE", "United Arab Emirates", "Dubai", "Abu Dhabi",
			"Sharjah", "DXB", "AUH",
		},
	},
	{
		code: "SA", country: "沙特",
		keys: []string{
			"沙特", "沙特阿拉伯", "沙乌地", "沙烏地", "利雅得", "利雅德",
			"吉达", "吉達", "达曼", "達曼",
			"SA", "Saudi", "Saudi Arabia", "Riyadh", "Jeddah", "Dammam",
			"RUH", "JED",
		},
	},
	{
		code: "ZA", country: "南非",
		keys: []string{
			"南非", "约翰内斯堡", "約翰內斯堡", "开普敦", "開普敦",
			"比勒陀利亚", "比勒陀利亞", "德班",
			"ZA", "South Africa", "Johannesburg", "Cape Town", "Pretoria",
			"Durban", "JNB", "CPT",
		},
	},
	{
		code: "MX", country: "墨西哥",
		keys: []string{
			"墨西哥", "墨西哥城", "瓜达拉哈拉", "瓜達拉哈拉", "蒙特雷",
			"MX", "Mexico", "Mexico City", "Guadalajara", "Monterrey", "MEX",
		},
	},
	{
		code: "AR", country: "阿根廷",
		keys: []string{
			"阿根廷", "布宜诺斯艾利斯", "布宜諾斯艾利斯",
			"AR", "Argentina", "Buenos Aires", "EZE",
		},
	},
	{
		code: "PL", country: "波兰",
		keys: []string{
			"波兰", "波蘭", "华沙", "華沙", "克拉科夫",
			"PL", "Poland", "Warsaw", "Krakow", "WAW",
		},
	},
	{
		code: "AT", country: "奥地利",
		keys: []string{
			"奥地利", "奧地利", "维也纳", "維也納", "萨尔茨堡", "薩爾茨堡",
			"AT", "Austria", "Vienna", "Salzburg", "VIE",
		},
	},
	{
		code: "BE", country: "比利时",
		keys: []string{
			"比利时", "比利時", "布鲁塞尔", "布魯塞爾", "安特卫普", "安特衛普",
			"BE", "Belgium", "Brussels", "Antwerp", "BRU",
		},
	},
	{
		code: "DK", country: "丹麦",
		keys: []string{
			"丹麦", "丹麥", "哥本哈根",
			"DK", "Denmark", "Copenhagen", "CPH",
		},
	},
	{
		code: "NO", country: "挪威",
		keys: []string{
			"挪威", "奥斯陆", "奧斯陸", "卑尔根", "卑爾根",
			"NO", "Norway", "Oslo", "Bergen", "OSL",
		},
	},
	{
		code: "FI", country: "芬兰",
		keys: []string{
			"芬兰", "芬蘭", "赫尔辛基", "赫爾辛基",
			"FI", "Finland", "Helsinki", "HEL",
		},
	},
	{
		code: "IE", country: "爱尔兰",
		keys: []string{
			"爱尔兰", "愛爾蘭", "都柏林",
			"IE", "Ireland", "Dublin", "DUB",
		},
	},
	{
		code: "PT", country: "葡萄牙",
		keys: []string{
			"葡萄牙", "里斯本", "波尔图", "波爾圖",
			"PT", "Portugal", "Lisbon", "Porto", "LIS", "OPO",
		},
	},
	{
		code: "GR", country: "希腊",
		keys: []string{
			"希腊", "希臘", "雅典", "塞萨洛尼基", "塞薩洛尼基",
			"GR", "Greece", "Athens", "Thessaloniki", "ATH",
		},
	},
	{
		code: "HU", country: "匈牙利",
		keys: []string{
			"匈牙利", "布达佩斯", "布達佩斯",
			"HU", "Hungary", "Budapest", "BUD",
		},
	},
	{
		code: "RO", country: "罗马尼亚",
		keys: []string{
			"罗马尼亚", "羅馬尼亞", "布加勒斯特",
			"RO", "Romania", "Bucharest", "OTP",
		},
	},
	{
		code: "UA", country: "乌克兰",
		keys: []string{
			"乌克兰", "烏克蘭", "基辅", "基輔", "哈尔科夫", "哈爾科夫",
			"敖德萨", "敖德薩",
			"UA", "Ukraine", "Kyiv", "Kiev", "Kharkiv", "Odessa", "KBP",
		},
	},
	{
		code: "KZ", country: "哈萨克斯坦",
		keys: []string{
			"哈萨克斯坦", "哈薩克斯坦", "哈萨克", "哈薩克", "阿拉木图",
			"阿拉木圖", "阿斯塔纳", "阿斯塔納", "努尔苏丹", "努爾蘇丹",
			"KZ", "Kazakhstan", "Almaty", "Astana", "Nur Sultan", "ALA", "TSE",
		},
	},
	{
		code: "PK", country: "巴基斯坦",
		keys: []string{
			"巴基斯坦", "卡拉奇", "伊斯兰堡", "伊斯蘭堡", "拉合尔", "拉合爾",
			"PK", "Pakistan", "Karachi", "Islamabad", "Lahore", "KHI", "ISB",
		},
	},
	{
		code: "BD", country: "孟加拉",
		keys: []string{
			"孟加拉", "孟加拉国", "孟加拉國", "达卡", "達卡", "吉大港",
			"BD", "Bangladesh", "Dhaka", "Chittagong", "DAC",
		},
	},
	{
		code: "LK", country: "斯里兰卡",
		keys: []string{
			"斯里兰卡", "斯里蘭卡", "科伦坡", "科倫坡",
			"LK", "Sri Lanka", "Colombo", "CMB",
		},
	},
	{
		code: "NP", country: "尼泊尔",
		keys: []string{
			"尼泊尔", "尼泊爾", "加德满都", "加德滿都",
			"NP", "Nepal", "Kathmandu", "KTM",
		},
	},
	{
		code: "MM", country: "缅甸",
		keys: []string{
			"缅甸", "緬甸", "仰光", "内比都", "內比都", "曼德勒",
			"MM", "Myanmar", "Burma", "Yangon", "Naypyidaw", "Mandalay", "RGN",
		},
	},
	{
		code: "KH", country: "柬埔寨",
		keys: []string{
			"柬埔寨", "金边", "金邊", "西哈努克", "暹粒",
			"KH", "Cambodia", "Phnom Penh", "Sihanoukville", "Siem Reap",
			"PNH", "REP",
		},
	},
	{
		code: "LA", country: "老挝",
		keys: []string{
			"老挝", "老撾", "万象", "萬象", "琅勃拉邦",
			"LA", "Laos", "Vientiane", "Luang Prabang", "VTE",
		},
	},
	{
		code: "MN", country: "蒙古",
		keys: []string{
			"蒙古", "乌兰巴托", "烏蘭巴托",
			"MN", "Mongolia", "Ulaanbaatar", "ULN",
		},
	},
	{
		code: "NZ", country: "新西兰",
		keys: []string{
			"新西兰", "新西蘭", "紐西蘭", "奥克兰", "奧克蘭", "惠灵顿",
			"惠靈頓", "基督城",
			"NZ", "New Zealand", "Auckland", "Wellington", "Christchurch",
			"AKL", "WLG", "CHC",
		},
	},
	{
		code: "IL", country: "以色列",
		keys: []string{
			"以色列", "特拉维夫", "特拉維夫", "耶路撒冷", "海法",
			"IL", "Israel", "Tel Aviv", "Jerusalem", "Haifa", "TLV",
		},
	},
	{
		code: "EG", country: "埃及",
		keys: []string{
			"埃及", "开罗", "開羅", "亚历山大", "亞歷山大", "吉萨", "吉薩",
			"EG", "Egypt", "Cairo", "Alexandria", "Giza", "CAI",
		},
	},
	{
		code: "NG", country: "尼日利亚",
		keys: []string{
			"尼日利亚", "尼日利亞", "拉各斯", "阿布贾", "阿布賈",
			"NG", "Nigeria", "Lagos", "Abuja", "LOS",
		},
	},
	{
		code: "KE", country: "肯尼亚",
		keys: []string{
			"肯尼亚", "肯尼亞", "内罗毕", "內羅畢", "蒙巴萨", "蒙巴薩",
			"KE", "Kenya", "Nairobi", "Mombasa", "NBO",
		},
	},
	{
		code: "MA", country: "摩洛哥",
		keys: []string{
			"摩洛哥", "卡萨布兰卡", "卡薩布蘭卡", "拉巴特", "马拉喀什",
			"馬拉喀什",
			"MA", "Morocco", "Casablanca", "Rabat", "Marrakesh", "CMN",
		},
	},
	{
		code: "CL", country: "智利",
		keys: []string{
			"智利", "瓦尔帕莱索", "瓦爾帕萊索",
			"CL", "Chile", "Santiago", "Valparaiso", "SCL",
		},
	},
	{
		code: "CO", country: "哥伦比亚",
		keys: []string{
			"哥伦比亚", "哥倫比亞", "波哥大", "麦德林", "麥德林",
			"CO", "Colombia", "Bogota", "Medellin", "BOG",
		},
	},
	{
		code: "PE", country: "秘鲁",
		keys: []string{
			"秘鲁", "秘魯", "利马", "利馬", "库斯科", "庫斯科",
			"PE", "Peru", "Lima", "Cusco", "LIM",
		},
	},
	{
		code: "CZ", country: "捷克",
		keys: []string{
			"捷克", "布拉格",
			"CZ", "Czech", "Czechia", "Prague", "PRG",
		},
	},
	{
		code: "SK", country: "斯洛伐克",
		keys: []string{
			"斯洛伐克", "布拉迪斯拉发", "布拉迪斯拉發",
			"SK", "Slovakia", "Bratislava", "BTS",
		},
	},
	{
		code: "SI", country: "斯洛文尼亚",
		keys: []string{
			"斯洛文尼亚", "斯洛文尼亞", "卢布尔雅那", "盧布爾雅那",
			"SI", "Slovenia", "Ljubljana", "LJU",
		},
	},
	{
		code: "HR", country: "克罗地亚",
		keys: []string{
			"克罗地亚", "克羅地亞", "萨格勒布", "薩格勒布",
			"HR", "Croatia", "Zagreb", "ZAG",
		},
	},
	{
		code: "RS", country: "塞尔维亚",
		keys: []string{
			"塞尔维亚", "塞爾維亞", "贝尔格莱德", "貝爾格萊德",
			"RS", "Serbia", "Belgrade", "BEG",
		},
	},
	{
		code: "BG", country: "保加利亚",
		keys: []string{
			"保加利亚", "保加利亞", "索非亚", "索菲亚", "索菲亞",
			"BG", "Bulgaria", "Sofia", "SOF",
		},
	},
	{
		code: "LT", country: "立陶宛",
		keys: []string{
			"立陶宛", "维尔纽斯", "維爾紐斯",
			"LT", "Lithuania", "Vilnius", "VNO",
		},
	},
	{
		code: "LV", country: "拉脱维亚",
		keys: []string{
			"拉脱维亚", "拉脫維亞", "里加",
			"LV", "Latvia", "Riga", "RIX",
		},
	},
	{
		code: "EE", country: "爱沙尼亚",
		keys: []string{
			"爱沙尼亚", "愛沙尼亞", "塔林",
			"EE", "Estonia", "Tallinn", "TLL",
		},
	},
	{
		code: "BY", country: "白俄罗斯",
		keys: []string{
			"白俄罗斯", "白俄羅斯", "明斯克",
			"BY", "Belarus", "Minsk", "MSQ",
		},
	},
	{
		code: "GE", country: "格鲁吉亚",
		keys: []string{
			"格鲁吉亚", "格魯吉亞", "乔治亚", "喬治亞", "第比利斯",
			"GE", "Georgia", "Tbilisi", "TBS",
		},
	},
	{
		code: "AM", country: "亚美尼亚",
		keys: []string{
			"亚美尼亚", "亞美尼亞", "埃里温", "埃里溫",
			"AM", "Armenia", "Yerevan", "EVN",
		},
	},
	{
		code: "AZ", country: "阿塞拜疆",
		keys: []string{
			"阿塞拜疆", "巴库", "巴庫",
			"AZ", "Azerbaijan", "Baku", "GYD",
		},
	},
	{
		code: "UZ", country: "乌兹别克斯坦",
		keys: []string{
			"乌兹别克斯坦", "烏茲別克斯坦", "乌兹别克", "烏茲別克", "塔什干",
			"UZ", "Uzbekistan", "Tashkent", "TAS",
		},
	},
	{
		code: "IR", country: "伊朗",
		keys: []string{
			"伊朗", "德黑兰", "德黑蘭",
			"IR", "Iran", "Tehran", "IKA",
		},
	},
	{
		code: "IQ", country: "伊拉克",
		keys: []string{
			"伊拉克", "巴格达", "巴格達",
			"IQ", "Iraq", "Baghdad", "BGW",
		},
	},
	{
		code: "QA", country: "卡塔尔",
		keys: []string{
			"卡塔尔", "卡塔爾", "多哈",
			"QA", "Qatar", "Doha", "DOH",
		},
	},
	{
		code: "KW", country: "科威特",
		keys: []string{
			"科威特", "科威特城",
			"KW", "Kuwait", "Kuwait City", "KWI",
		},
	},
	{
		code: "OM", country: "阿曼",
		keys: []string{
			"阿曼", "马斯喀特", "馬斯喀特",
			"OM", "Oman", "Muscat", "MCT",
		},
	},
	{
		code: "BH", country: "巴林",
		keys: []string{
			"巴林", "麦纳麦", "麥納麥",
			"BH", "Bahrain", "Manama", "BAH",
		},
	},
	{
		code: "JO", country: "约旦",
		keys: []string{
			"约旦", "約旦", "安曼",
			"JO", "Jordan", "Amman", "AMM",
		},
	},
	{
		code: "LB", country: "黎巴嫩",
		keys: []string{
			"黎巴嫩", "贝鲁特", "貝魯特",
			"LB", "Lebanon", "Beirut", "BEY",
		},
	},
	{
		code: "CY", country: "塞浦路斯",
		keys: []string{
			"塞浦路斯", "尼科西亚", "尼科西亞",
			"CY", "Cyprus", "Nicosia", "LCA",
		},
	},
	{
		code: "MT", country: "马耳他",
		keys: []string{
			"马耳他", "馬耳他", "瓦莱塔", "瓦萊塔",
			"MT", "Malta", "Valletta", "MLA",
		},
	},
	{
		code: "IS", country: "冰岛",
		keys: []string{
			"冰岛", "冰島", "雷克雅未克",
			"IS", "Iceland", "Reykjavik", "KEF",
		},
	},
	{
		code: "LU", country: "卢森堡",
		keys: []string{
			"卢森堡", "盧森堡",
			"LU", "Luxembourg", "LUX",
		},
	},
	{
		code: "EC", country: "厄瓜多尔",
		keys: []string{
			"厄瓜多尔", "厄瓜多爾", "基多",
			"EC", "Ecuador", "Quito", "UIO",
		},
	},
	{
		code: "VE", country: "委内瑞拉",
		keys: []string{
			"委内瑞拉", "委內瑞拉", "加拉加斯",
			"VE", "Venezuela", "Caracas", "CCS",
		},
	},
	{
		code: "UY", country: "乌拉圭",
		keys: []string{
			"乌拉圭", "烏拉圭", "蒙得维的亚", "蒙得維的亞",
			"UY", "Uruguay", "Montevideo", "MVD",
		},
	},
	{
		code: "PY", country: "巴拉圭",
		keys: []string{
			"巴拉圭", "亚松森", "亞松森",
			"PY", "Paraguay", "Asuncion", "ASU",
		},
	},
	{
		code: "BO", country: "玻利维亚",
		keys: []string{
			"玻利维亚", "玻利維亞", "拉巴斯",
			"BO", "Bolivia", "La Paz", "LPB",
		},
	},
	{
		code: "CR", country: "哥斯达黎加",
		keys: []string{
			"哥斯达黎加", "哥斯達黎加",
			"CR", "Costa Rica", "SJO",
		},
	},
	{
		code: "PA", country: "巴拿马",
		keys: []string{
			"巴拿马", "巴拿馬",
			"PA", "Panama", "Panama City", "PTY",
		},
	},
	{
		code: "DO", country: "多米尼加",
		keys: []string{
			"多米尼加", "圣多明各", "聖多明各",
			"DO", "Dominican Republic", "Santo Domingo", "SDQ",
		},
	},
	{
		code: "GT", country: "危地马拉",
		keys: []string{
			"危地马拉", "危地馬拉",
			"GT", "Guatemala", "Guatemala City", "GUA",
		},
	},
	{
		code: "CU", country: "古巴",
		keys: []string{
			"古巴", "哈瓦那",
			"CU", "Cuba", "Havana", "HAV",
		},
	},
	{
		code: "JM", country: "牙买加",
		keys: []string{
			"牙买加", "牙買加",
			"JM", "Jamaica", "Kingston", "KIN",
		},
	},
	{
		code: "TT", country: "特立尼达",
		keys: []string{
			"特立尼达", "特立尼達",
			"TT", "Trinidad", "Port of Spain", "POS",
		},
	},
	{
		code: "PR", country: "波多黎各",
		keys: []string{
			"波多黎各",
			"PR", "Puerto Rico", "San Juan", "SJU",
		},
	},
	{
		code: "MV", country: "马尔代夫",
		keys: []string{
			"马尔代夫", "馬爾代夫", "马累", "馬累",
			"MV", "Maldives", "Male", "MLE",
		},
	},
	{
		code: "BN", country: "文莱",
		keys: []string{
			"文莱", "汶萊", "斯里巴加湾",
			"BN", "Brunei", "Bandar Seri Begawan", "BWN",
		},
	},
	{
		code: "BR", country: "巴西",
		keys: []string{
			"巴西", "圣保罗", "聖保羅", "里约", "里約", "里约热内卢", "里約熱內盧",
			"巴西利亚", "巴西利亞", "圣保罗州",
			"BR", "Brazil", "Brasil", "Sao Paulo", "São Paulo", "Rio de Janeiro",
			"Rio", "Brasilia", "GRU", "GIG", "CGH", "VCP",
		},
	},
	// CN 放在最后：与 "香港/台湾/澳门" 等地区名等长时，稳定排序保证地区名先命中
	// （如 "中国香港" -> HK 而不是 CN）。
	{
		code: "CN", country: "中国",
		keys: []string{
			"中国", "中國", "回国", "回國",
			"北京", "上海", "深圳", "广州", "廣州", "杭州", "南京", "成都",
			"重庆", "重慶", "武汉", "武漢", "西安", "天津", "青岛", "青島",
			"苏州", "蘇州", "厦门", "廈門", "福州", "郑州", "鄭州",
			"长沙", "長沙", "合肥", "济南", "濟南", "昆明", "大连", "大連",
			"沈阳", "瀋陽", "哈尔滨", "哈爾濱", "石家庄", "石家莊",
			"太原", "南昌", "南宁", "南寧", "海口", "三亚", "三亞",
			"乌鲁木齐", "烏魯木齊", "拉萨", "拉薩", "呼和浩特",
			"兰州", "蘭州", "银川", "銀川", "西宁", "西寧",
			"常州", "无锡", "無錫", "宁波", "寧波", "温州", "溫州",
			"佛山", "东莞", "東莞", "珠海", "中山", "惠州", "汕头", "汕頭",
			"泉州", "莆田", "徐州", "烟台", "煙台", "潍坊", "淄博",
			"洛阳", "洛陽",
			"CN", "China", "Beijing", "Shanghai", "Shenzhen", "Guangzhou",
			"Hangzhou", "Nanjing", "Chengdu", "Chongqing", "Wuhan", "Xian", "Xi",
			"Tianjin", "Qingdao", "Suzhou", "Xiamen", "Fuzhou", "Zhengzhou",
			"Changsha", "Hefei", "Jinan", "Kunming", "Dalian", "Shenyang",
			"Harbin", "Shijiazhuang", "Taiyuan", "Nanchang", "Nanning",
			"Haikou", "Sanya", "Urumqi", "Lhasa", "Hohhot", "Lanzhou",
			"Yinchuan", "Xining", "Changzhou", "Wuxi", "Ningbo", "Wenzhou",
			"Foshan", "Dongguan", "Zhuhai", "Zhongshan", "Huizhou", "Shantou",
			"Quanzhou", "Putian", "Xuzhou", "Yantai", "Weifang", "Zibo",
			"Luoyang", "PEK", "PVG", "SZX", "CTU", "HGH", "NKG", "WUH",
			"XIY", "TSN", "CKG",
		},
	},
}

// allDefs 返回英文/中文主词典 + 日文/韩文补充词典。
func allDefs() []countryDef {
	defs := make([]countryDef, 0, len(countryDefs)+len(languageDefs))
	defs = append(defs, countryDefs...)
	defs = append(defs, languageDefs...)
	return defs
}

// languageDefs 是日文（假名/日文汉字缩写）与韩文（谚文）关键词补充词典。
// 与 countryDefs 分开放，避免主词典被多语言条目淹没；
// 同一国家/地区的规范中文名以 countryDefs 为准。
var languageDefs = []countryDef{
	{
		code: "JP", country: "日本",
		keys: []string{
			// 假名
			"にほん", "にっぽん", "とうきょう", "おおさか", "なごや", "ふくおか",
			"さっぽろ", "よこはま", "きょうと", "こうべ", "おきなわ", "なは",
			// 韩文谚文
			"일본", "도쿄", "오사카", "나고야", "후쿠오카", "삿포로", "오키나와",
			// 日文汉字缩写/别称
			"日本国", "東京", "大阪府",
		},
	},
	{
		code: "KR", country: "韩国",
		keys: []string{
			"한국", "대한민국", "남한", "대한", "서울", "부산", "인천", "제주",
			"대구", "광주", "수원", "울산",
			// 日文片假名
			"ソウル", "プサン", "インチョン", "テグ", "チェジュ",
		},
	},
	{
		code: "KP", country: "朝鲜",
		keys: []string{"조선", "북한", "평양"},
	},
	{
		code: "HK", country: "香港",
		keys: []string{"ホンコン", "홍콩", "香港島"},
	},
	{
		code: "TW", country: "台湾",
		keys: []string{"タイワン", "대만", "타이완", "타이베이", "가오슝", "台南市"},
	},
	{
		code: "MO", country: "澳门",
		keys: []string{"マカオ", "마카오"},
	},
	{
		code: "SG", country: "新加坡",
		keys: []string{"シンガポール", "싱가포르", "싱가폴"},
	},
	{
		code: "CN", country: "中国",
		keys: []string{"중국", "베이징", "상하이", "선전", "광저우", "항저우", "청두"},
	},
	{
		code: "US", country: "美国",
		keys: []string{
			"アメリカ", "アメリカ合衆国", "米国", "아메리카", "미국", "로스앤젤레스",
			"샌프란시스코", "시애틀", "뉴욕", "시카고", "댈러스", "마이애미",
		},
	},
	{
		code: "CA", country: "加拿大",
		keys: []string{"カナダ", "캐나다", "토론토", "밴쿠버", "몬트리올"},
	},
	{
		code: "GB", country: "英国",
		keys: []string{"イギリス", "영국", "런던", "맨체스터", "英國"},
	},
	{
		code: "FR", country: "法国",
		keys: []string{"フランス", "仏国", "프랑스", "파리"},
	},
	{
		code: "DE", country: "德国",
		keys: []string{"ドイツ", "独国", "독일", "프랑크푸르트", "베를린", "뮌헨"},
	},
	{
		code: "RU", country: "俄罗斯",
		keys: []string{"ロシア", "러시아", "모스크바", "상트페테르부르크"},
	},
	{
		code: "AU", country: "澳大利亚",
		keys: []string{"オーストラリア", "豪州", "호주", "시드니", "멜버른"},
	},
	{
		code: "IN", country: "印度",
		keys: []string{"インド", "인도", "뭄바이", "뉴델리"},
	},
	{
		code: "ID", country: "印尼",
		keys: []string{"インドネシア", "인도네시아", "자카르타", "발리"},
	},
	{
		code: "MY", country: "马来西亚",
		keys: []string{"マレーシア", "말레이시아", "쿠알라룸푸르"},
	},
	{
		code: "VN", country: "越南",
		keys: []string{"ベトナム", "베트남", "하노이", "호찌민"},
	},
	{
		code: "PH", country: "菲律宾",
		keys: []string{"フィリピン", "필리핀", "마닐라"},
	},
	{
		code: "TH", country: "泰国",
		keys: []string{"タイ", "タイ王国", "태국", "방콕", "푸켓"},
	},
	{
		code: "TR", country: "土耳其",
		keys: []string{"トルコ", "터키", "이스탄불"},
	},
	{
		code: "NL", country: "荷兰",
		keys: []string{"オランダ", "네덜란드", "암스테르담"},
	},
	{
		code: "SE", country: "瑞典",
		keys: []string{"スウェーデン", "스웨덴", "스톡홀름"},
	},
	{
		code: "CH", country: "瑞士",
		keys: []string{"スイス", "스위스", "취리히"},
	},
	{
		code: "IT", country: "意大利",
		keys: []string{"イタリア", "이탈리아", "로마", "밀라노"},
	},
	{
		code: "ES", country: "西班牙",
		keys: []string{"スペイン", "스페인", "마드리드", "바르셀로나"},
	},
	{
		code: "AE", country: "阿联酋",
		keys: []string{"アラブ首長国連邦", "아랍에미리트", "두바이"},
	},
	{
		code: "SA", country: "沙特",
		keys: []string{"サウジアラビア", "사우디", "리야드"},
	},
	{
		code: "ZA", country: "南非",
		keys: []string{"南アフリカ", "남아프리카", "요하네스버그", "케이프타운"},
	},
	{
		code: "MX", country: "墨西哥",
		keys: []string{"メキシコ", "멕시코", "멕시코시티"},
	},
	{
		code: "AR", country: "阿根廷",
		keys: []string{"アルゼンチン", "아르헨티나", "부에노스아이레스"},
	},
	{
		code: "PL", country: "波兰",
		keys: []string{"ポーランド", "폴란드", "바르샤바"},
	},
	{
		code: "AT", country: "奥地利",
		keys: []string{"オーストリア", "오스트리아"},
	},
	{
		code: "BE", country: "比利时",
		keys: []string{"ベルギー", "벨기에", "브뤼셀"},
	},
	{
		code: "DK", country: "丹麦",
		keys: []string{"デンマーク", "덴마크", "코펜하겐"},
	},
	{
		code: "NO", country: "挪威",
		keys: []string{"ノルウェー", "노르웨이", "오슬로"},
	},
	{
		code: "FI", country: "芬兰",
		keys: []string{"フィンランド", "핀란드", "헬싱키"},
	},
	{
		code: "IE", country: "爱尔兰",
		keys: []string{"アイルランド", "아일랜드", "더블린"},
	},
	{
		code: "PT", country: "葡萄牙",
		keys: []string{"ポルトガル", "포르투갈", "리스본"},
	},
	{
		code: "GR", country: "希腊",
		keys: []string{"ギリシャ", "그리스", "아테네"},
	},
	{
		code: "HU", country: "匈牙利",
		keys: []string{"ハンガリー", "헝가리", "부다페스트"},
	},
	{
		code: "RO", country: "罗马尼亚",
		keys: []string{"ルーマニア", "루마니아", "부쿠레슈티"},
	},
	{
		code: "UA", country: "乌克兰",
		keys: []string{"ウクライナ", "우크라이나", "키예프"},
	},
	{
		code: "KZ", country: "哈萨克斯坦",
		keys: []string{"カザフスタン", "카자흐스탄", "알마티"},
	},
	{
		code: "PK", country: "巴基斯坦",
		keys: []string{"パキスタン", "파키스탄", "카라치"},
	},
	{
		code: "BD", country: "孟加拉",
		keys: []string{"バングラデシュ", "방글라데시", "다카"},
	},
	{
		code: "LK", country: "斯里兰卡",
		keys: []string{"スリランカ", "스리랑카", "콜롬보"},
	},
	{
		code: "NP", country: "尼泊尔",
		keys: []string{"ネパール", "네팔", "카트만두"},
	},
	{
		code: "MM", country: "缅甸",
		keys: []string{"ミャンマー", "미얀마", "양곤"},
	},
	{
		code: "KH", country: "柬埔寨",
		keys: []string{"カンボジア", "캄보디아", "프놈펜"},
	},
	{
		code: "LA", country: "老挝",
		keys: []string{"ラオス", "라오스", "비엔티안"},
	},
	{
		code: "MN", country: "蒙古",
		keys: []string{"モンゴル", "몽골", "울란바토르"},
	},
	{
		code: "NZ", country: "新西兰",
		keys: []string{"ニュージーランド", "뉴질랜드", "오클랜드"},
	},
	{
		code: "IL", country: "以色列",
		keys: []string{"イスラエル", "이스라엘", "텔아비브"},
	},
	{
		code: "EG", country: "埃及",
		keys: []string{"エジプト", "이집트", "카이로"},
	},
	{
		code: "NG", country: "尼日利亚",
		keys: []string{"ナイジェリア", "나이지리아", "라고스"},
	},
	{
		code: "KE", country: "肯尼亚",
		keys: []string{"ケニア", "케냐", "나이로비"},
	},
	{
		code: "MA", country: "摩洛哥",
		keys: []string{"モロッコ", "모로코", "카사블랑카"},
	},
	{
		code: "CL", country: "智利",
		keys: []string{"チリ", "칠레", "산티아고"},
	},
	{
		code: "CO", country: "哥伦比亚",
		keys: []string{"コロンビア", "콜롬비아", "보고타"},
	},
	{
		code: "PE", country: "秘鲁",
		keys: []string{"ペルー", "페루", "리마"},
	},
	{
		code: "BR", country: "巴西",
		keys: []string{"ブラジル", "브라질", "상파울루"},
	},
}
