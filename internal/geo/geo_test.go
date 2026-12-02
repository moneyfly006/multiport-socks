package geo

import (
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
)

// TestDetect 表驱动核心用例：真实节点名 + 城市/机场/中转名 + 二字码。
func TestDetect(t *testing.T) {
	// 未 SetMMDB：结果只由 emoji/词典决定，server 给 IP 也不影响。
	server := "192.0.2.105"
	tests := []struct {
		name string
		want string // 期望二字码
	}{
		// —— 真实节点名（testdata/sub_links.txt）——
		{"ExampleVPN-香港线路7", "HK"},
		{"ExampleVPN-香港线路57", "HK"},
		{"ExampleVPN-移动-香港58", "HK"},
		{"ExampleVPN-移动-香港66", "HK"},
		{"ExampleVPN-移动-香港69", "HK"},
		{"ExampleVPN-印度线路1", "IN"},
		{"ExampleVPN-澳大利亚线路1", "AU"},
		{"ExampleVPN-新加坡线路3", "SG"},
		{"ExampleVPN-移动-台湾3", "TW"},
		{"ExampleVPN-移动-台湾4", "TW"},
		{"ExampleVPN-移动-泰国2", "TH"},
		{"ExampleVPN-CN-移动-印尼2", "ID"},
		{"ExampleVPN-CN-印尼线路1", "ID"},
		{"ExampleVPN-移动-德国4", "DE"},
		{"ExampleVPN-移动-马来西亚2", "MY"},
		{"ExampleVPN-移动-越南2", "VN"},
		{"ExampleVPN-英国线路1", "GB"},
		{"ExampleVPN-法国线路1", "FR"},
		{"ExampleVPN-日本线路1", "JP"},
		{"ExampleVPN-日本线路5", "JP"},
		{"ExampleVPN-韩国线路1", "KR"},
		{"ExampleVPN-韩国线路2", "KR"},
		{"ExampleVPN-移动-美国11", "US"},
		{"ExampleVPN-美国线路10", "US"},
		{"ExampleVPN-俄罗斯线路1", "RU"},
		{"ExampleVPN-巴西线路1", "BR"},
		// —— emoji 国旗（最高优先级，见 TestEmojiPriority）——
		{"🇭🇰 HK-01", "HK"},
		{"🇺🇸 US-LA-01", "US"},
		{"🇸🇬 SG-02", "SG"},
		// —— 中文（简体/繁体）国家名 ——
		{"【专线】日本 01", "JP"},
		{"香港 01", "HK"},
		{"台湾 01", "TW"},
		{"美國 01", "US"},
		{"韓國 01", "KR"},
		{"德國 01", "DE"},
		{"英國 01", "GB"},
		{"俄羅斯 01", "RU"},
		{"加拿大 01", "CA"},
		{"澳大利亚 01", "AU"},
		{"巴西 01", "BR"},
		{"泰国 01", "TH"},
		{"印尼 01", "ID"},
		{"马来西亚 01", "MY"},
		{"越南 01", "VN"},
		{"菲律宾 01", "PH"},
		{"土耳其 01", "TR"},
		{"阿联酋 01", "AE"},
		{"沙特 01", "SA"},
		{"南非 01", "ZA"},
		{"墨西哥 01", "MX"},
		{"阿根廷 01", "AR"},
		{"波兰 01", "PL"},
		{"瑞士 01", "CH"},
		{"荷兰 01", "NL"},
		{"瑞典 01", "SE"},
		{"丹麦 01", "DK"},
		{"挪威 01", "NO"},
		{"芬兰 01", "FI"},
		{"乌克兰 01", "UA"},
		{"哈萨克斯坦 01", "KZ"},
		{"巴基斯坦 01", "PK"},
		{"孟加拉 01", "BD"},
		{"斯里兰卡 01", "LK"},
		{"尼泊尔 01", "NP"},
		{"缅甸 01", "MM"},
		{"柬埔寨 01", "KH"},
		{"老挝 01", "LA"},
		{"VTE-01", "LA"},
		{"蒙古 01", "MN"},
		{"新西兰 01", "NZ"},
		{"以色列 01", "IL"},
		{"埃及 01", "EG"},
		{"尼日利亚 01", "NG"},
		{"肯尼亚 01", "KE"},
		{"摩洛哥 01", "MA"},
		{"智利 01", "CL"},
		{"哥伦比亚 01", "CO"},
		{"秘鲁 01", "PE"},
		{"白俄罗斯 01", "BY"},
		// —— 中文城市/机场名 ——
		{"东京 01", "JP"},
		{"大阪 01", "JP"},
		{"首尔 01", "KR"},
		{"釜山 01", "KR"},
		{"台北 01", "TW"},
		{"高雄 01", "TW"},
		{"曼谷 01", "TH"},
		{"吉隆坡 01", "MY"},
		{"雅加达 01", "ID"},
		{"马尼拉 01", "PH"},
		{"河内 01", "VN"},
		{"胡志明 01", "VN"},
		{"迪拜 01", "AE"},
		{"孟买 01", "IN"},
		{"洛杉矶 01", "US"},
		{"圣何塞 01", "US"},
		{"硅谷 01", "US"},
		{"西雅图 01", "US"},
		{"纽约 01", "US"},
		{"芝加哥 01", "US"},
		{"达拉斯 01", "US"},
		{"迈阿密 01", "US"},
		{"多伦多 01", "CA"},
		{"温哥华 01", "CA"},
		{"伦敦 01", "GB"},
		{"曼彻斯特 01", "GB"},
		{"巴黎 01", "FR"},
		{"法兰克福 01", "DE"},
		{"柏林 01", "DE"},
		{"阿姆斯特丹 01", "NL"},
		{"莫斯科 01", "RU"},
		{"圣彼得堡 01", "RU"},
		{"圣保罗 01", "BR"},
		{"悉尼 01", "AU"},
		{"墨尔本 01", "AU"},
		{"奥克兰 01", "NZ"},
		{"伊斯坦布尔 01", "TR"},
		{"特拉维夫 01", "IL"},
		{"开罗 01", "EG"},
		// —— 中转/地区名映射（设计要求）——
		{"沪日专线", "JP"},
		{"沪日IPLC-01", "JP"},
		{"深港专线", "HK"},
		{"京港专线", "HK"},
		{"沪港专线", "HK"},
		{"广港专线", "HK"},
		{"穗港专线", "HK"},
		{"深台专线", "TW"},
		// —— 英文全称/城市 ——
		{"Hong Kong 01", "HK"},
		{"Japan Tokyo 01", "JP"},
		{"Singapore 01", "SG"},
		{"United States 01", "US"},
		{"Los Angeles 01", "US"},
		{"San Jose 01", "US"},
		{"Silicon Valley 01", "US"},
		{"Korea Seoul 01", "KR"},
		{"Germany Frankfurt 01", "DE"},
		{"United Kingdom 01", "GB"},
		{"London 01", "GB"},
		{"France Paris 01", "FR"},
		{"Russia Moscow 01", "RU"},
		{"Canada Toronto 01", "CA"},
		{"Australia Sydney 01", "AU"},
		{"India Mumbai 01", "IN"},
		{"Brazil Sao Paulo 01", "BR"},
		{"São Paulo 01", "BR"},
		{"Thailand Bangkok 01", "TH"},
		{"Netherlands Amsterdam 01", "NL"},
		{"Sweden Stockholm 01", "SE"},
		{"Switzerland Zurich 01", "CH"},
		{"Italy Milan 01", "IT"},
		{"Spain Madrid 01", "ES"},
		{"United Arab Emirates Dubai 01", "AE"},
		{"Saudi Arabia Riyadh 01", "SA"},
		{"South Africa 01", "ZA"},
		{"New Zealand Auckland 01", "NZ"},
		{"South Korea 01", "KR"},
		{"North Korea 01", "KP"},
		// —— 二字码 token（大小写不敏感，粘数字也能切）——
		{"HK-01", "HK"},
		{"LA-01", "US"}, // LA 在节点命名里通常指 Los Angeles；老挝见 TestDetect 的 "老挝 01"\/VTE
		{"hk01", "HK"},
		{"JP-Tokyo-01", "JP"},
		{"Us-La-01", "US"},
		{"SG-01", "SG"},
		{"TW-01", "TW"},
		{"KR-01", "KR"},
		{"DE-01", "DE"},
		{"UK-01", "GB"},
		{"FR-01", "FR"},
		{"RU-01", "RU"},
		{"CA-01", "CA"},
		{"AU-01", "AU"},
		{"IN-01", "IN"},
		{"BR-01", "BR"},
		{"TH-01", "TH"},
		{"ID-01", "ID"},
		{"MY-01", "MY"},
		{"VN-01", "VN"},
		{"PH-01", "PH"},
		{"TR-01", "TR"},
		{"NL-01", "NL"},
		{"SE-01", "SE"},
		{"CH-01", "CH"},
		{"IT-01", "IT"},
		{"ES-01", "ES"},
		{"AE-01", "AE"},
		{"SA-01", "SA"},
		{"ZA-01", "ZA"},
		{"MX-01", "MX"},
		{"AR-01", "AR"},
		{"PL-01", "PL"},
		{"AT-01", "AT"},
		{"BE-01", "BE"},
		{"DK-01", "DK"},
		{"NO-01", "NO"},
		{"FI-01", "FI"},
		{"IE-01", "IE"},
		{"PT-01", "PT"},
		{"GR-01", "GR"},
		{"HU-01", "HU"},
		{"RO-01", "RO"},
		{"UA-01", "UA"},
		{"KZ-01", "KZ"},
		{"PK-01", "PK"},
		{"BD-01", "BD"},
		{"LK-01", "LK"},
		{"NP-01", "NP"},
		{"MM-01", "MM"},
		{"KH-01", "KH"},
		{"MN-01", "MN"},
		{"NZ-01", "NZ"},
		{"IL-01", "IL"},
		{"EG-01", "EG"},
		{"NG-01", "NG"},
		{"KE-01", "KE"},
		{"MA-01", "MA"},
		{"CL-01", "CL"},
		{"CO-01", "CO"},
		{"PE-01", "PE"},
		// —— 真实风格的混合命名 ——
		{"香港-HK-01", "HK"},
		{"HK IEPL BGP 01", "HK"},
		{"US-LA-CN2", "US"},
		{"IPLC-HK-01", "HK"},
		{"Germany-Frankfurt-01", "DE"},
		{"United States-LA-01", "US"},
		{"Singapore-SIN-01", "SG"},
		{"日本 IPLC 01", "JP"},
		{"US_LA_01", "US"},
		{"US｜LA", "US"},
		{"🇭🇰 香港 IPLC 01", "HK"},
		// —— 机场三字码 ——
		{"HKG-01", "HK"},
		{"NRT-01", "JP"},
		{"ICN-01", "KR"},
		{"SIN-01", "SG"},
		{"BKK-01", "TH"},
		{"KUL-01", "MY"},
		{"CGK-01", "ID"},
		{"MNL-01", "PH"},
		{"DXB-01", "AE"},
		{"LAX-01", "US"},
		{"JFK-01", "US"},
		{"YYZ-01", "CA"},
		{"LHR-01", "GB"},
		{"CDG-01", "FR"},
		{"FRA-01", "DE"},
		{"AMS-01", "NL"},
		{"SVO-01", "RU"},
		{"GRU-01", "BR"},
		{"SYD-01", "AU"},
		{"AKL-01", "NZ"},
		{"TLV-01", "IL"},
		{"CAI-01", "EG"},
		{"DEL-01", "IN"},
		{"BOM-01", "IN"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			country, code, flag := Detect(tc.name, server)
			if code != tc.want {
				t.Fatalf("Detect(%q) code = %q (%s), want %q", tc.name, code, country, tc.want)
			}
			if country == "" || country == UnknownCountry || country == code {
				t.Fatalf("Detect(%q) country = %q 未映射为中文名", tc.name, country)
			}
			if flag == "" || flag == UnknownFlag {
				t.Fatalf("Detect(%q) flag = %q", tc.name, flag)
			}
			if wantFlag := flagForCode(tc.want); flag != wantFlag {
				t.Fatalf("Detect(%q) flag = %q, want %q", tc.name, flag, wantFlag)
			}
		})
	}
}

// TestRealNodeNamesCoverage 确认表驱动覆盖了 testdata/sub_links.txt 里的代表性名字，
// 且全部 110 条真实节点名都能被识别（不留未知）。
func TestRealNodeNamesCoverage(t *testing.T) {
	names := loadSubLinkNames(t)
	if len(names) < 100 {
		t.Fatalf("testdata 节点名数量异常: %d", len(names))
	}

	table := []string{
		"ExampleVPN-香港线路1", "ExampleVPN-香港线路7", "ExampleVPN-香港线路8",
		"ExampleVPN-香港线路57", "ExampleVPN-移动-香港58", "ExampleVPN-移动-香港66",
		"ExampleVPN-移动-香港69", "ExampleVPN-印度线路1",
		"ExampleVPN-澳大利亚线路1", "ExampleVPN-新加坡线路1", "ExampleVPN-新加坡线路3",
		"ExampleVPN-台湾线路1", "ExampleVPN-移动-台湾3", "ExampleVPN-移动-台湾4",
		"ExampleVPN-泰国线路1", "ExampleVPN-移动-泰国2", "ExampleVPN-CN-移动-印尼2",
		"ExampleVPN-CN-印尼线路1", "ExampleVPN-移动-德国4", "ExampleVPN-移动-马来西亚2",
		"ExampleVPN-马来西亚线路1", "ExampleVPN-移动-越南2", "ExampleVPN-越南线路1",
		"ExampleVPN-英国线路1", "ExampleVPN-法国线路1", "ExampleVPN-日本线路1",
		"ExampleVPN-日本线路5", "ExampleVPN-韩国线路1", "ExampleVPN-韩国线路2",
		"ExampleVPN-移动-美国11", "ExampleVPN-移动-美国12", "ExampleVPN-美国线路1",
		"ExampleVPN-美国线路10", "ExampleVPN-俄罗斯线路1", "ExampleVPN-巴西线路1",
	}
	if len(table) < 30 {
		t.Fatalf("表驱动用例不足 30 条: %d", len(table))
	}
	set := make(map[string]struct{}, len(names))
	for _, n := range names {
		set[n] = struct{}{}
	}
	for _, want := range table {
		if _, ok := set[want]; !ok {
			t.Fatalf("用例 %q 不在 testdata/sub_links.txt 中", want)
		}
	}
}

// TestNoFalsePositive 验证二字码按 token 边界匹配，不会命中更长单词的内部。
func TestNoFalsePositive(t *testing.T) {
	tests := []struct {
		name string
		want string
	}{
		{"Russia-01", "RU"},         // 不能命中 US
		{"Indonesia-01", "ID"},      // 不能命中 IN
		{"Denmark-01", "DK"},        // 不能命中 DE
		{"Estonia-01", "EE"},        // 不能命中 US/DE
		{"Sweden-01", "SE"},         // 不能命中 DE
		{"Iceland-01", "IS"},        // 不能命中 IN
		{"Norway-01", "NO"},         // 不能命中 US
		{"India-01", "IN"},          // 正确命中 IN
		{"Austria-01", "AT"},        // 不能命中 AU
		{"Australia-01", "AU"},      // 不能命中 AT
		{"New Delhi-01", "IN"},      // 不能命中 US
		{"Mumbai-01", "IN"},         // 城市名
		{"Hyderabad-01", "IN"},      // 城市名
		{"San Diego-01", "US"},      // 不能命中 IN
		{"Singapore-01", "SG"},      // 不能命中 IN
		{"Santiago-01", "CL"},       // 智利首都
		{"South China-01", "CN"},    // 命中 China 而非 South Africa
		{"North Korea-01", "KP"},    // 命中 North Korea 而非 Korea
		{"South Korea-01", "KR"},    // 命中 South Korea
		{"United Kingdom-01", "GB"}, // 短语
		{"United States-01", "US"},  // 短语
		{"United Arab Emirates-01", "AE"},
		{"Costa Rica-01", "CR"},
		{"Belgium-01", "BE"}, // 不能命中 DE
		{"Georgia-01", "GE"}, // 不能命中 US 州名歧义（词典按国家）
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, code, _ := Detect(tc.name, "")
			if code != tc.want {
				t.Fatalf("Detect(%q) = %q, want %q", tc.name, code, tc.want)
			}
		})
	}
}

// TestEmojiPriority emoji 国旗必须压过文字/词典。
func TestEmojiPriority(t *testing.T) {
	tests := []struct {
		name string
		want string
	}{
		{"🇯🇵 香港线路7", "JP"},
		{"🇺🇸 德国 01", "US"},
		{"🇭🇰 Singapore 01", "HK"},
		{"【🇹🇭 泰国】曼谷", "TH"},
		{"🇬🇧 UK-01", "GB"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			country, code, flag := Detect(tc.name, "")
			if code != tc.want {
				t.Fatalf("emoji 优先级失败: Detect(%q) = %q/%q, want %q", tc.name, country, code, tc.want)
			}
			if country != countryName[tc.want] {
				t.Fatalf("Detect(%q) country = %q, want %q", tc.name, country, countryName[tc.want])
			}
			if flag != flagForCode(tc.want) {
				t.Fatalf("Detect(%q) flag = %q, want %q", tc.name, flag, flagForCode(tc.want))
			}
		})
	}
}

// TestUnknownFallback 词典/emoji 都识别不了且无 mmdb 时返回兜底三元组。
func TestUnknownFallback(t *testing.T) {
	SetMMDB("")
	t.Cleanup(func() { SetMMDB("") })

	cases := []struct{ name, server string }{
		{"", ""},
		{"专线01", ""},
		{"线路-7", ""},
		{"Node-a1b2c3d4", ""},    // 长十六进制串不参与匹配
		{"12345678", ""},         // 纯数字串不参与匹配
		{"ExampleVPN-节点-01", ""}, // 无国家关键词
		{"", "example.com"},      // 域名不做 DNS，未知
		{"", "1.2.3.4"},          // 未 SetMMDB，不做 IP 兜底
		{"", "2001:db8::1"},      // IPv6 但无 mmdb
	}
	for _, tc := range cases {
		t.Run(tc.name+"/"+tc.server, func(t *testing.T) {
			country, code, flag := Detect(tc.name, tc.server)
			if country != UnknownCountry || code != UnknownCode || flag != UnknownFlag {
				t.Fatalf("Detect(%q,%q) = (%q,%q,%q), want 未知/XX/🏳️",
					tc.name, tc.server, country, code, flag)
			}
		})
	}
}

// TestSetMMDBDegrade mmdb 路径无效时必须静默降级，不 panic、不阻塞。
func TestSetMMDBDegrade(t *testing.T) {
	SetMMDB("/nonexistent/Country.mmdb")
	t.Cleanup(func() { SetMMDB("") })

	if code, _ := mmdb.lookup("1.2.3.4"); code != "" {
		t.Fatalf("无效 mmdb 不应返回结果, got %q", code)
	}
	if country, code, flag := Detect("", "1.2.3.4"); country != UnknownCountry || code != UnknownCode || flag != UnknownFlag {
		t.Fatalf("无效 mmdb 应降级为未知, got (%q,%q,%q)", country, code, flag)
	}
	// 词典优先于 mmdb。
	if _, code, _ := Detect("香港线路1", "1.2.3.4"); code != "HK" {
		t.Fatalf("词典应优先, got %q", code)
	}
	// 重复查询不应反复重试打开。
	for i := 0; i < 3; i++ {
		if _, code, _ := Detect("", "8.8.8.8"); code != UnknownCode {
			t.Fatalf("第 %d 次查询应未知, got %q", i, code)
		}
	}
}

// TestDictionarySize 确认词典规模满足设计要求（≥200 条）。
func TestDictionarySize(t *testing.T) {
	seen := make(map[string]struct{}, 512)
	for _, r := range cjkRules {
		seen["cjk:"+r.key] = struct{}{}
	}
	for _, r := range phraseRules {
		seen["phrase:"+r.key] = struct{}{}
	}
	for k := range tokenRules {
		seen["token:"+k] = struct{}{}
	}
	if len(seen) < 200 {
		t.Fatalf("词典条目 %d < 200", len(seen))
	}
	t.Logf("词典规模: CJK %d + 短语 %d + token %d = %d 条；覆盖 %d 个国家/地区",
		len(cjkRules), len(phraseRules), len(tokenRules), len(seen), len(countryName))
}

// TestFlagAndCountry 校验所有内置 countryDefs 都能生成合法国旗与中文名。
func TestFlagAndCountry(t *testing.T) {
	for _, d := range allDefs() {
		code := strings.ToUpper(d.code)
		if len(code) != 2 {
			t.Fatalf("非法二字码 %q", d.code)
		}
		flag := flagForCode(code)
		if flag == UnknownFlag || len([]rune(flag)) != 2 {
			t.Fatalf("%s 国旗生成失败: %q", code, flag)
		}
		if d.country == "" || d.country == UnknownCountry {
			t.Fatalf("%s 缺少中文名", code)
		}
		if _, ok := countryName[code]; !ok {
			t.Fatalf("%s 未登记到 countryName", code)
		}
	}
}

// TestTokenization 校验 token 切分（二字码按边界、字母数字边界切分）。
func TestTokenization(t *testing.T) {
	tests := []struct {
		input string
		want  []string
	}{
		{"US-LA-01", []string{"us", "la", "01"}},
		{"HK01", []string{"hk", "01"}},
		{"ExampleVPN-香港线路7", []string{"examplevpn", "7"}},
		{"【专线】日本 01", []string{"01"}},
		{"São Paulo", []string{"sao", "paulo"}},
		{"Zürich-01", []string{"zurich", "01"}},
	}
	for _, tc := range tests {
		got := asciiTokens(tc.input)
		if strings.Join(got, ",") != strings.Join(tc.want, ",") {
			t.Fatalf("asciiTokens(%q) = %v, want %v", tc.input, got, tc.want)
		}
	}
}

// TestSubLinksDistribution 用真实 110 条订阅节点名做全量回归，
// 期望分布与设计文档 §4 一致：
// 香港 66 / 美国 12 / 日本 5 / 新加坡 4 / 台湾 4 / 德国 3 /
// 泰国·印尼·马来·越南·韩国 各 2 / 印度·澳洲·英国·法国·俄罗斯·巴西 各 1。
func TestSubLinksDistribution(t *testing.T) {
	names := loadSubLinkNames(t)
	if len(names) != 110 {
		t.Fatalf("节点数 = %d, want 110", len(names))
	}

	want := map[string]int{
		"HK": 66, "US": 12, "JP": 5, "SG": 4, "TW": 4, "DE": 3,
		"TH": 2, "ID": 2, "MY": 2, "VN": 2, "KR": 2,
		"IN": 1, "AU": 1, "GB": 1, "FR": 1, "RU": 1, "BR": 1,
	}

	got := make(map[string]int, len(want))
	for _, name := range names {
		_, code, _ := Detect(name, "")
		got[code]++
	}

	for code, n := range want {
		if got[code] != n {
			t.Errorf("%s 数量 = %d, want %d", code, got[code], n)
		}
	}
	for code, n := range got {
		if _, ok := want[code]; !ok {
			t.Errorf("出现未预期的国家码 %q（%d 个）", code, n)
		}
	}
	if len(got) != len(want) {
		t.Errorf("国家数 = %d (%v), want %d", len(got), got, len(want))
	}
	t.Logf("110 条节点国家分布: %v", got)
}

// loadSubLinkNames 读取 testdata/sub_links.txt 并解码 remark（URL fragment）。
// 文件不存在时跳过（例如只拷贝 internal/geo 目录的构建环境）。
func loadSubLinkNames(t *testing.T) []string {
	t.Helper()
	const path = "../../testdata/sub_links.txt"
	data, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("读取 %s 失败（跳过）: %v", path, err)
	}
	names := make([]string, 0, 128)
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		idx := strings.LastIndex(line, "#")
		if idx < 0 || idx == len(line)-1 {
			continue
		}
		name, err := url.QueryUnescape(line[idx+1:])
		if err != nil {
			name = line[idx+1:]
		}
		if name = strings.TrimSpace(name); name != "" {
			names = append(names, name)
		}
	}
	return names
}

// TestNativeScripts 日文（假名/日文汉字缩写）与韩文（谚文）关键词。
func TestNativeScripts(t *testing.T) {
	tests := []struct {
		name string
		want string
	}{
		// 日文假名
		{"にほん 01", "JP"},
		{"とうきょう", "JP"},
		{"おおさか-01", "JP"},
		{"ソウル", "KR"},
		{"アメリカ 01", "US"},
		{"イギリス", "GB"},
		{"ドイツ", "DE"},
		{"フランス", "FR"},
		{"ロシア", "RU"},
		{"シンガポール", "SG"},
		{"インドネシア", "ID"},
		{"インド-01", "IN"},
		{"タイ-01", "TH"},
		{"タイワン", "TW"},
		{"ベトナム", "VN"},
		{"オーストラリア", "AU"},
		{"ニュージーランド", "NZ"},
		{"カナダ", "CA"},
		{"オランダ", "NL"},
		{"スイス", "CH"},
		{"トルコ", "TR"},
		{"ブラジル", "BR"},
		// 日文汉字缩写/别称
		{"米国 01", "US"},
		{"独国 01", "DE"},
		{"仏国 01", "FR"},
		{"豪州 01", "AU"},
		{"日本国 01", "JP"},
		// 韩文谚文
		{"한국 01", "KR"},
		{"일본 01", "JP"},
		{"미국 01", "US"},
		{"홍콩 01", "HK"},
		{"대만 01", "TW"},
		{"중국 01", "CN"},
		{"싱가포르 01", "SG"},
		{"인도 01", "IN"},
		{"인도네시아 01", "ID"},
		{"태국 01", "TH"},
		{"독일 01", "DE"},
		{"영국 01", "GB"},
		{"프랑스 01", "FR"},
		{"러시아 01", "RU"},
		{"호주 01", "AU"},
		// 韩文城市
		{"서울", "KR"},
		{"부산", "KR"},
		{"도쿄", "JP"},
		{"오사카", "JP"},
		{"타이베이", "TW"},
		{"자카르타", "ID"},
		{"방콕", "TH"},
		{"쿠알라룸푸르", "MY"},
		{"마닐라", "PH"},
		{"하노이", "VN"},
		{"두바이", "AE"},
		{"뭄바이", "IN"},
		{"시드니", "AU"},
		{"오클랜드", "NZ"},
		{"이스탄불", "TR"},
		{"텔아비브", "IL"},
		{"카이로", "EG"},
		{"모스크바", "RU"},
		{"프랑크푸르트", "DE"},
		{"런던", "GB"},
		{"파리", "FR"},
		{"암스테르담", "NL"},
		{"스톡홀름", "SE"},
		{"취리히", "CH"},
		{"밀라노", "IT"},
		{"마드리드", "ES"},
		{"리야드", "SA"},
		{"요하네스버그", "ZA"},
		{"멕시코시티", "MX"},
		{"부에노스아이레스", "AR"},
		{"바르샤바", "PL"},
		{"코펜하겐", "DK"},
		{"오슬로", "NO"},
		{"헬싱키", "FI"},
		{"더블린", "IE"},
		{"리스본", "PT"},
		{"아테네", "GR"},
		{"부다페스트", "HU"},
		{"부쿠레슈티", "RO"},
		{"키예프", "UA"},
		{"알마티", "KZ"},
		{"카라치", "PK"},
		{"다카", "BD"},
		{"콜롬보", "LK"},
		{"카트만두", "NP"},
		{"양곤", "MM"},
		{"프놈펜", "KH"},
		{"비엔티안", "LA"},
		{"울란바토르", "MN"},
		{"이스라엘", "IL"},
		{"나이로비", "KE"},
		{"카사블랑카", "MA"},
		{"산티아고", "CL"},
		{"보고타", "CO"},
		{"리마", "PE"},
		{"상파울루", "BR"},
		{"브뤼셀", "BE"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, code, _ := Detect(tc.name, "")
			if code != tc.want {
				t.Fatalf("Detect(%q) = %q, want %q", tc.name, code, tc.want)
			}
		})
	}
}

// TestMMDBHelpers 覆盖 mmdb 记录解析/本地化/地址解析等纯逻辑。
func TestMMDBHelpers(t *testing.T) {
	rec := mmdbRecord{
		Country: mmdbCountry{
			ISOCode: "hk",
			Names:   map[string]string{"zh-CN": "中国香港特别行政区", "en": "Hong Kong"},
		},
	}
	code, name := pickMMDBCountry(rec)
	if code != "HK" || name != "中国香港特别行政区" {
		t.Fatalf("pickMMDBCountry = (%q,%q)", code, name)
	}
	// country 为空时回退 registered_country。
	rec2 := mmdbRecord{
		Country:           mmdbCountry{},
		RegisteredCountry: mmdbCountry{ISOCode: "JP", Names: map[string]string{"en": "Japan"}},
	}
	if code, name := pickMMDBCountry(rec2); code != "JP" || name != "Japan" {
		t.Fatalf("registered_country 回退失败: (%q,%q)", code, name)
	}
	// 全空记录。
	if code, _ := pickMMDBCountry(mmdbRecord{}); code != "" {
		t.Fatalf("空记录应返回空码, got %q", code)
	}
	// localizedName 优先级。
	if got := localizedName(map[string]string{"en": "Japan", "zh": "日本"}); got != "日本" {
		t.Fatalf("localizedName 中文优先失败: %q", got)
	}
	if got := localizedName(map[string]string{"en": "Japan"}); got != "Japan" {
		t.Fatalf("localizedName 英文回退失败: %q", got)
	}
	if got := localizedName(nil); got != "" {
		t.Fatalf("localizedName(nil) = %q", got)
	}
	// mmdb 结果 -> 中文名（词典优先）。
	if got := countryFromMMDB("JP", "Japan"); got != "日本" {
		t.Fatalf("countryFromMMDB(JP) = %q", got)
	}
	if got := countryFromMMDB("ZZ", "Zedland"); got != "Zedland" {
		t.Fatalf("countryFromMMDB(ZZ) = %q", got)
	}

	// parseIP 多种形式。
	ips := []string{"1.2.3.4", " 1.2.3.4 ", "[2001:db8::1]", "2001:db8::1", "1.2.3.4:443", "[2001:db8::1]:443"}
	for _, s := range ips {
		if _, ok := parseIP(s); !ok {
			t.Fatalf("parseIP(%q) 失败", s)
		}
	}
	for _, s := range []string{"", "example.com", "node-01", "1.2.3", "1.2.3.4.5"} {
		if _, ok := parseIP(s); ok {
			t.Fatalf("parseIP(%q) 不应成功", s)
		}
	}
}

// TestSetMMDBBadFile 指向一个存在但不是 mmdb 的文件：必须静默降级，不 panic。
func TestSetMMDBBadFile(t *testing.T) {
	f := t.TempDir() + "/not-mmdb.bin"
	if err := os.WriteFile(f, []byte("this is not a maxmind db"), 0o600); err != nil {
		t.Fatalf("写临时文件失败: %v", err)
	}
	SetMMDB(f)
	t.Cleanup(func() { SetMMDB("") })

	if code, _ := mmdb.lookup("1.2.3.4"); code != "" {
		t.Fatalf("非 mmdb 文件不应返回结果, got %q", code)
	}
	if _, code, _ := Detect("", "1.1.1.1"); code != UnknownCode {
		t.Fatalf("非 mmdb 文件应降级为未知, got %q", code)
	}
	// 降级后 path 已清空，重复查询安全。
	if _, code, _ := Detect("", "1.1.1.1"); code != UnknownCode {
		t.Fatalf("重复查询应未知, got %q", code)
	}
}

// TestEveryDictionaryKeyResolves 每个词典关键词单独作为节点名时，
// 都应解析回它所属的国家/地区（防止误挂到别的国家、或死条目）。
func TestEveryDictionaryKeyResolves(t *testing.T) {
	// 已知且已文档化的歧义：
	//   "LA" 既是老挝 ISO 二字码，也是 Los Angeles 的常见缩写；
	//   节点命名里 LA 几乎都指洛杉矶，因此 token "la" 归 US（老挝用 老挝/Laos/VTE）。
	allowed := map[string]string{
		"token:la|LA": "US",
	}
	for _, d := range allDefs() {
		code := strings.ToUpper(d.code)
		for _, k := range d.keys {
			key := strings.TrimSpace(k)
			if key == "" {
				continue
			}
			kind := "token"
			if isCJKKey(key) {
				kind = "cjk"
			} else if strings.Contains(key, " ") {
				kind = "phrase"
			}
			_, got, _ := Detect(key, "")
			if got == code {
				continue
			}
			if want, ok := allowed[kind+":"+strings.ToLower(key)+"|"+code]; ok && got == want {
				continue
			}
			t.Errorf("词典条目 %q（%s，期望 %s）实际解析为 %s", key, code, kind, got)
		}
	}
}

// TestCountryDefsUniqueCode 同一 code 只应有一个主词典条目（语言补充词典可重复）。
func TestCountryDefsUniqueCode(t *testing.T) {
	seen := make(map[string]struct{}, len(countryDefs))
	for _, d := range countryDefs {
		code := strings.ToUpper(d.code)
		if _, ok := seen[code]; ok {
			t.Fatalf("countryDefs 中 %s 重复定义", code)
		}
		seen[code] = struct{}{}
	}
}

// TestKeywordConflicts 关键词（token/短语/CJK）不应在多个国家间重复，
// 已文档化的歧义除外；防止后续补词典时引入静默误判。
func TestKeywordConflicts(t *testing.T) {
	allowed := map[string]string{
		"token:la": "US/LA", // Los Angeles vs 老挝 ISO
	}
	type owner struct{ code string }
	seen := map[string][]owner{}
	for _, d := range allDefs() {
		for _, k := range d.keys {
			key := strings.TrimSpace(k)
			if key == "" {
				continue
			}
			kind := "token"
			if isCJKKey(key) {
				kind = "cjk"
			} else if strings.Contains(key, " ") {
				kind = "phrase"
			}
			id := kind + ":" + strings.ToLower(key)
			seen[id] = append(seen[id], owner{code: strings.ToUpper(d.code)})
		}
	}
	for id, owners := range seen {
		first := owners[0].code
		for _, o := range owners[1:] {
			if o.code == first {
				continue
			}
			if _, ok := allowed[id]; ok {
				break
			}
			t.Errorf("关键词冲突 %q: %s vs %s", id, first, o.code)
			break
		}
	}
}

// TestConcurrentDetect 并发调用 Detect 与 SetMMDB，验证锁没有死锁/竞态
// （配合 -race 运行）。
func TestConcurrentDetectAndSetMMDB(t *testing.T) {
	SetMMDB("")
	t.Cleanup(func() { SetMMDB("") })

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				if _, code, _ := Detect("🇯🇵 东京 01", "1.2.3.4"); code != "JP" {
					t.Errorf("并发 Detect 结果异常: %q", code)
					return
				}
				if _, code, _ := Detect("node-xyz", "8.8.8.8"); code != UnknownCode {
					t.Errorf("并发 Detect 未知结果异常: %q", code)
					return
				}
			}
		}()
	}
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				SetMMDB("/nonexistent/geo.mmdb")
				SetMMDB("")
			}
		}()
	}
	wg.Wait()
}
