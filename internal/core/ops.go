package core

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/moneyfly006/multiport-socks/internal/configgen"
	"github.com/moneyfly006/multiport-socks/internal/geo"
	"github.com/moneyfly006/multiport-socks/internal/parser"
	"github.com/moneyfly006/multiport-socks/internal/portplan"
	"github.com/moneyfly006/multiport-socks/internal/subfetch"
	"github.com/moneyfly006/multiport-socks/internal/types"
)

// Refresh 拉取全部订阅、解析、识别国家、分配端口；运行中则热重载配置。
// 单个订阅失败不中断其他订阅；全部失败时保留上次缓存。
func (c *Core) Refresh(ctx context.Context) error {
	c.mu.RLock()
	subs := make([]types.Subscription, len(c.subs))
	copy(subs, c.subs)
	settings := c.settings // 快照，避免循环里锁外读 c.settings 与 UpdateSettings 竞争
	prevNodes := append([]types.Node(nil), c.nodes...)
	hidden := make(map[string]bool, len(c.hidden))
	for id := range c.hidden {
		hidden[id] = true
	}
	c.mu.RUnlock()
	if len(subs) == 0 {
		return fmt.Errorf("还没有订阅：请先在「订阅」页粘贴机场订阅地址")
	}

	var all []types.Node
	seen := make(map[string]bool, 256)
	updated := make(map[string]types.Subscription, len(subs))
	okSubs := 0
	now := time.Now()

	for _, sub := range subs {
		body, userinfo, err := subfetch.Fetch(ctx, sub.URL, sub.UA)
		if err != nil {
			safeErr := sanitizeSubError(err.Error())
			c.logf("订阅 [%s] 拉取失败: %s", sub.Name, safeErr)
			sub.LastStatus = "error: " + safeErr
			retained := retainSubNodes(prevNodes, sub.ID, seen, hidden)
			if len(retained) > 0 {
				c.logf("订阅 [%s] 沿用上次缓存的 %d 个节点", sub.Name, len(retained))
				all = append(all, retained...)
				sub.NodeCount = len(retained)
			}
			updated[sub.ID] = sub
			continue
		}
		nodes, err := parser.Parse(body)
		if err != nil {
			safeErr := sanitizeSubError(err.Error())
			c.logf("订阅 [%s] 解析失败: %s", sub.Name, safeErr)
			sub.LastStatus = "error: " + safeErr
			retained := retainSubNodes(prevNodes, sub.ID, seen, hidden)
			if len(retained) > 0 {
				c.logf("订阅 [%s] 沿用上次缓存的 %d 个节点", sub.Name, len(retained))
				all = append(all, retained...)
				sub.NodeCount = len(retained)
			}
			updated[sub.ID] = sub
			continue
		}
		okSubs++
		sub.LastFetch = now.Unix()
		sub.LastStatus = "ok"
		sub.UserInfo = userinfo
		sub.NodeCount = len(nodes)
		sub.IntervalHours = settings.RefreshHours
		updated[sub.ID] = sub

		for i := range nodes {
			n := &nodes[i]
			if n.ID == "" {
				n.ID = nodeID(*n)
			}
			if seen[n.ID] {
				continue // 多订阅合并去重
			}
			seen[n.ID] = true
			if hidden[n.ID] {
				continue // 用户已在出口页删除该节点，刷新不再恢复
			}
			n.SubID = sub.ID // 记录来源订阅，删除订阅时据此清理节点与端口
			n.SeenAt = now.Unix()
			n.Enabled = true
			n.Country, n.CountryCode, n.Flag = geo.Detect(n.Name, n.Server)
			if n.Name == "" {
				n.Name = n.Server
			}
			if n.DisplayName == "" {
				n.DisplayName = strings.TrimSpace(n.Name)
			}
			all = append(all, *n)
		}
		c.logf("订阅 [%s] 解析到 %d 个节点", sub.Name, len(nodes))
	}
	if okSubs == 0 {
		c.logf("所有订阅均拉取/解析失败，沿用上次缓存")
	}

	// 过滤掉 mihomo 无法生成的坏节点（例如 Snell 无 version、SS 未知 cipher、WireGuard 缺 address），
	// 否则单个坏节点会让整份配置校验失败，所有端口都起不来。
	if valid, skipped := configgen.FilterValidNodes(all); len(skipped) > 0 {
		for _, msg := range skipped {
			c.logf("已跳过无效节点：%s", msg)
		}
		all = valid
	}
	if len(all) == 0 && len(updated) > 0 {
		c.lastErr = "订阅里没有可用的节点（全部被内核判为无效）"
	}

	// 保存订阅状态（失败也记录，便于 UI 显示）。
	c.mu.Lock()
	for i := range c.subs {
		if u, ok := updated[c.subs[i].ID]; ok {
			c.subs[i] = u
		}
	}
	_ = c.persistSubsLocked()
	if len(all) == 0 {
		c.lastErr = "所有订阅均未解析出节点（沿用上次缓存）"
		c.mu.Unlock()
		if len(subs) > 0 && okSubs > 0 {
			return fmt.Errorf("订阅内容里没有可识别的节点")
		}
		return fmt.Errorf("所有订阅均拉取失败，请检查网络或订阅地址")
	}

	merged := mergeNodes(all, c.manual)
	if len(c.hidden) > 0 {
		kept := merged[:0]
		for _, n := range merged {
			if !c.hidden[n.ID] {
				kept = append(kept, n)
			}
		}
		merged = kept
	}
	if valid, skipped := configgen.FilterValidNodes(merged); len(skipped) > 0 {
		for _, msg := range skipped {
			c.logf("已跳过无效节点：%s", msg)
		}
		merged = valid
	}
	c.nodes = merged
	c.lastRefresh = time.Now()
	c.lastErr = ""
	_ = c.st.SaveNodes(all) // 只持久化订阅节点；手动导入节点在 manual_nodes 表，不受影响
	if err := c.assignPortsLocked(); err != nil {
		c.lastErr = err.Error()
		c.mu.Unlock()
		return err
	}
	if c.running {
		if err := c.reloadLocked(); err != nil {
			c.lastErr = err.Error()
			c.mu.Unlock()
			return err
		}
	}
	nodeCount, portCount := len(c.nodes), len(c.ports)
	c.mu.Unlock()
	if portCount > 0 {
		c.logf("订阅刷新完成：%d 个节点 / %d 个端口", nodeCount, portCount)
	}
	return nil
}

// assignPortsLocked 计算并落库「节点 → 端口」映射，调用方需持有 c.mu 写锁。
func (c *Core) assignPortsLocked() error {
	base := c.settings.BasePort
	if base < portplan.MinPort || base > maxPort {
		base = portplan.MinPort
	}
	ports, err := portplan.Assign(c.nodes, c.ports, base, maxPort)
	if err != nil {
		return fmt.Errorf("端口分配失败: %w", err)
	}
	// bind 预检只在「内核未运行」时做：运行中这些端口正是内嵌 mihomo 自己在监听，
	// 如果此时做 bind 探测会把全部端口误判为冲突并整段漂移（破坏端口稳定性）。
	if !c.running {
		resolved, busy := portplan.ResolveConflicts(ports, base, maxPort)
		if len(busy) > 0 {
			c.logf("端口 bind 预检：%d 个端口被占用（%v），已自动顺延", len(busy), headInts(busy, 8))
			ports = resolved
		}
	}
	c.ports = ports
	if err := c.st.SavePortMap(ports); err != nil {
		return fmt.Errorf("保存端口映射失败: %w", err)
	}
	return nil
}

// missingPortsLocked 核对内核实绑端口，返回未监听的端口（升序）。调用方需持有 c.mu。
func (c *Core) missingPortsLocked() []int {
	applied, err := c.k.Applied()
	if err != nil {
		c.logf("读取内核监听状态失败: %v", err)
		return nil
	}
	got := make(map[int]bool, len(applied))
	for _, p := range applied {
		got[p] = true
	}
	missing := make([]int, 0, 4)
	for _, p := range c.ports {
		if !got[p] {
			missing = append(missing, p)
		}
	}
	sort.Ints(missing)
	return missing
}

// reloadLocked 重新生成配置并热重载，对未监听端口做一次顺延重试。调用方需持有 c.mu。
func (c *Core) reloadLocked() error {
	cfg, err := configgen.Build(c.settings, c.nodes, c.ports)
	if err != nil {
		return fmt.Errorf("生成配置失败: %w", err)
	}
	if err := c.k.Reload(cfg); err != nil {
		return fmt.Errorf("热重载失败: %w", err)
	}
	missing := c.missingPortsLocked()
	if len(missing) > 0 {
		c.logf("热重载后 %d 个端口未监听（%v），尝试只重排这些端口", len(missing), headInts(missing, 8))
		if changed := c.reassignMissingLocked(missing); changed {
			if cfg2, err2 := configgen.Build(c.settings, c.nodes, c.ports); err2 == nil {
				if err3 := c.k.Reload(cfg2); err3 != nil {
					return fmt.Errorf("重试热重载失败: %w", err3)
				}
			}
			missing = c.missingPortsLocked()
		}
		if len(missing) > 0 {
			return fmt.Errorf("%d 个端口未能监听（可能被占用）：%v", len(missing), headInts(missing, 8))
		}
	}
	c.logf("配置已热重载：%d 个节点 / %d 个端口", len(c.nodes), len(c.ports))
	return nil
}

// reassignMissingLocked 只把「实绑失败」的端口换到新的空闲端口，其余映射保持不动。
// 运行中不能整段 ResolveConflicts：那会把内核自己监听的端口误判为冲突。
// 返回是否发生了变更。调用方需持有 c.mu。
func (c *Core) reassignMissingLocked(missing []int) bool {
	if len(missing) == 0 {
		return false
	}
	missingSet := make(map[int]bool, len(missing))
	for _, p := range missing {
		missingSet[p] = true
	}
	used := make(map[int]bool, len(c.ports))
	for _, p := range c.ports {
		used[p] = true
	}
	changed := false
	nextFree := func(from int) int {
		for cand := from; cand <= maxPort; cand++ {
			if cand < portplan.MinPort || used[cand] || missingSet[cand] {
				continue
			}
			if !portplan.PortAvailable(cand) {
				continue
			}
			return cand
		}
		return 0
	}
	for id, p := range c.ports {
		if !missingSet[p] {
			continue
		}
		delete(used, p)
		// 关键：从 p+1 开始找，避免 FindNextFree 从 base 扫回来正好又选中 p 自己（空转）。
		np := nextFree(p + 1)
		if np == 0 {
			np = nextFree(c.settings.BasePort)
		}
		if np == 0 || np == p {
			used[p] = true // 放不下就保留原端口，交给上层报错
			continue
		}
		c.logf("端口 %d 未监听，节点 %s 改到 %d", p, id[:min(8, len(id))], np)
		c.ports[id] = np
		delete(missingSet, p)
		used[np] = true
		changed = true
	}
	if changed {
		_ = c.st.SavePortMap(c.ports)
	}
	return changed
}

func (c *Core) persistSubsLocked() error {
	for _, s := range c.subs {
		if err := c.st.SaveSubscription(s); err != nil {
			return err
		}
	}
	return nil
}

// AddSubscription 添加一个订阅（不自动拉取，由调用方接着调 Refresh）。
func (c *Core) AddSubscription(name, url, ua string) error {
	url = strings.TrimSpace(url)
	if url == "" {
		return fmt.Errorf("订阅地址不能为空")
	}
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return fmt.Errorf("订阅地址必须以 http:// 或 https:// 开头")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	id := subID(url)
	for _, s := range c.subs {
		if s.ID == id {
			return fmt.Errorf("该订阅已存在：[%s]", s.Name)
		}
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = fmt.Sprintf("订阅%d", len(c.subs)+1)
	}
	sub := types.Subscription{
		ID: id, Name: name, URL: url, UA: strings.TrimSpace(ua),
		IntervalHours: c.settings.RefreshHours,
	}
	c.subs = append(c.subs, sub)
	if err := c.st.SaveSubscription(sub); err != nil {
		c.subs = c.subs[:len(c.subs)-1]
		return fmt.Errorf("保存订阅失败: %w", err)
	}
	c.logf("已添加订阅 [%s]", name)
	return nil
}

// DeleteSubscription 删除订阅。已生成的节点/端口保留到下次刷新。
func (c *Core) DeleteSubscription(id string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	idx := -1
	for i := range c.subs {
		if c.subs[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("订阅不存在")
	}
	name := c.subs[idx].Name
	c.subs = append(c.subs[:idx], c.subs[idx+1:]...)
	if err := c.st.DeleteSubscription(id); err != nil {
		return fmt.Errorf("删除订阅失败: %w", err)
	}

	// 同步删除该订阅来源的节点与端口：否则出口列表里会留下永远删不掉的孤儿节点。
	removed := make(map[string]bool, 32)
	manualIDs := make(map[string]bool, len(c.manual))
	for _, n := range c.manual {
		manualIDs[n.ID] = true
	}
	kept := make([]types.Node, 0, len(c.nodes))
	for _, n := range c.nodes {
		// 老版本数据库里的订阅节点没有 SubID；只要不是手动节点，也一并清掉，避免升级后残留孤儿。
		if n.SubID == id || (n.SubID == "" && !manualIDs[n.ID]) {
			removed[n.ID] = true
			continue
		}
		kept = append(kept, n)
	}
	c.nodes = kept
	for nodeID := range removed {
		delete(c.ports, nodeID)
	}
	// 只持久化订阅节点；手动节点有自己的表。
	subNodes := make([]types.Node, 0, len(c.nodes))
	for _, n := range c.nodes {
		if n.SubID != "" {
			subNodes = append(subNodes, n)
		}
	}
	_ = c.st.SaveNodes(subNodes)
	_ = c.st.SavePortMap(c.ports) // SavePortMap 会顺手清理已删除节点的端口行
	if c.running {
		if len(c.nodes) == 0 {
			_ = c.k.Stop()
			c.running = false
			c.logf("删除订阅后已无节点，内核已停止")
		} else if err := c.reloadLocked(); err != nil {
			c.lastErr = err.Error()
			c.logf("删除订阅后热重载失败：%v", err)
		}
	}
	c.logf("已删除订阅 [%s]，同时移除 %d 个节点与对应端口", name, len(removed))
	return nil
}

// UpdateSubscription 编辑已有订阅（名称 / URL / UA / 刷新间隔），只更新元数据，不触发拉取。
func (c *Core) UpdateSubscription(sub types.Subscription) error {
	sub.Name = strings.TrimSpace(sub.Name)
	sub.URL = strings.TrimSpace(sub.URL)
	sub.UA = strings.TrimSpace(sub.UA)
	if sub.Name == "" {
		return fmt.Errorf("订阅名称不能为空")
	}
	if sub.URL == "" {
		return fmt.Errorf("订阅地址不能为空")
	}
	u, err := url.Parse(sub.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("订阅地址格式不正确（需要 http/https）")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for i := range c.subs {
		if c.subs[i].ID != sub.ID {
			continue
		}
		c.subs[i].Name = sub.Name
		c.subs[i].URL = sub.URL
		c.subs[i].UA = sub.UA
		if sub.IntervalHours > 0 {
			c.subs[i].IntervalHours = sub.IntervalHours
		}
		if err := c.st.SaveSubscription(c.subs[i]); err != nil {
			return err
		}
		c.logf("已更新订阅 [%s]", sub.Name)
		return nil
	}
	return fmt.Errorf("订阅不存在")
}

// ---------------------------------------------------------------------------
// 手动节点导入（单条分享链接）
// ---------------------------------------------------------------------------

// mergeNodes 合并订阅节点与手动节点（按 ID 去重，订阅节点优先）。
// 手动节点单独持久化，订阅刷新后仍会合并回运行视图。
func mergeNodes(subNodes, manualNodes []types.Node) []types.Node {
	out := make([]types.Node, 0, len(subNodes)+len(manualNodes))
	seen := make(map[string]bool, len(subNodes)+len(manualNodes))
	for _, n := range subNodes {
		if seen[n.ID] {
			continue
		}
		seen[n.ID] = true
		out = append(out, n)
	}
	for _, n := range manualNodes {
		if seen[n.ID] {
			// 与订阅节点重复的手动节点不进入运行视图，避免同一节点占两个端口。
			continue
		}
		seen[n.ID] = true
		out = append(out, n)
	}
	return out
}

// supportedManualProtocol 判断协议能否由内置内核（configgen）生成出站。
func supportedManualProtocol(proto string) bool {
	switch proto {
	case "vless", "vmess", "ss", "ssr", "trojan",
		"hysteria", "hysteria2", "tuic", "anytls",
		"socks", "http", "wireguard", "ssh", "snell":
		return true
	}
	return false
}

// shareSchemeOf 返回链接 scheme（小写）；不是 "scheme://" 形式时返回空串。
func shareSchemeOf(line string) string {
	i := strings.Index(line, "://")
	if i <= 0 || i > 20 {
		return ""
	}
	scheme := strings.ToLower(line[:i])
	for _, r := range scheme {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '+' && r != '-' && r != '.' {
			return ""
		}
	}
	return scheme
}

// looksLikeLinkList 判断文本是否为「一行一个分享链接」形式。
// 是则逐行解析并给出行号级错误；否则按整段结构化格式（base64/Clash/sing-box）解析。
func looksLikeLinkList(text string) bool {
	links, other := 0, 0
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") {
			continue
		}
		if scheme := shareSchemeOf(line); scheme != "" && parser.SupportedScheme(scheme) {
			links++
			continue
		}
		other++
	}
	return links > 0 && links >= other
}

// maxImportNodes 一次批量导入的节点上限，避免误粘贴超大文件把端口段撑满。
const maxImportNodes = 2000

// addImportError 记录失败原因（最多保留 8 条，计数不受影响）。
func addImportError(res *types.ImportResult, msg string) {
	if len(res.Errors) < 8 {
		res.Errors = append(res.Errors, msg)
	}
}

// AddNodes 批量导入节点，支持：
//   - 多行分享链接（一行一个）：vless/vmess/ss/ssr/trojan/hysteria2/tuic/anytls/socks/http/wireguard
//   - 整段 base64 订阅
//   - Clash YAML
//   - sing-box JSON
//
// 行为与 AddNode 一致：手动节点单独持久化（订阅刷新不删除）、nodeId→端口稳定、
// 内核运行中只热重载一次；重复节点计入 skipped，非法行计入 failed 并返回原因。
func (c *Core) AddNodes(text string) (types.ImportResult, error) {
	res := types.ImportResult{Errors: []string{}}
	text = strings.TrimSpace(strings.TrimPrefix(text, "\ufeff"))
	if text == "" {
		return res, fmt.Errorf("导入内容不能为空")
	}

	var parsed []types.Node
	if looksLikeLinkList(text) {
		for i, raw := range strings.Split(text, "\n") {
			line := strings.TrimSpace(raw)
			if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") {
				continue
			}
			if scheme := shareSchemeOf(line); scheme == "" || !parser.SupportedScheme(scheme) {
				res.Failed++
				addImportError(&res, fmt.Sprintf("第 %d 行：不是受支持的节点链接", i+1))
				continue
			}
			ns, err := parser.Parse([]byte(line))
			if err != nil || len(ns) == 0 {
				res.Failed++
				msg := fmt.Sprintf("第 %d 行：解析失败", i+1)
				if err != nil {
					msg = fmt.Sprintf("第 %d 行：%v", i+1, err)
				}
				addImportError(&res, msg)
				continue
			}
			parsed = append(parsed, ns...)
		}
	} else {
		ns, err := parser.Parse([]byte(text))
		if err != nil || len(ns) == 0 {
			return res, fmt.Errorf("无法识别的导入内容：支持一行一个分享链接，或整段 base64 / Clash YAML / sing-box JSON")
		}
		parsed = ns
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	seen := make(map[string]bool, len(c.nodes)+len(parsed))
	for _, n := range c.nodes {
		seen[n.ID] = true
	}
	now := time.Now().Unix()
	added := make([]types.Node, 0, len(parsed))
	for i := range parsed {
		n := parsed[i]
		if !supportedManualProtocol(n.Protocol) {
			res.Failed++
			addImportError(&res, fmt.Sprintf("暂不支持该协议：%s", n.Protocol))
			continue
		}
		if n.Server == "" || n.Port <= 0 {
			res.Failed++
			addImportError(&res, fmt.Sprintf("节点缺少服务器地址或端口：%s", n.Name))
			continue
		}
		n.SeenAt = now
		n.Enabled = true
		n.Country, n.CountryCode, n.Flag = geo.Detect(n.Name, n.Server)
		if n.Name == "" {
			n.Name = n.Server
		}
		if n.DisplayName == "" {
			n.DisplayName = strings.TrimSpace(n.Name)
		}
		if n.ID == "" {
			n.ID = nodeID(n)
		}
		if seen[n.ID] {
			res.Skipped++
			continue
		}
		seen[n.ID] = true
		added = append(added, n)
		if len(added) >= maxImportNodes {
			break
		}
	}
	if len(added) == 0 {
		if res.Skipped > 0 {
			return res, nil // 全部是已存在节点，不算失败
		}
		msg := "没有可导入的节点"
		if len(res.Errors) > 0 {
			msg += "：" + res.Errors[0]
		}
		return res, fmt.Errorf("%s", msg)
	}

	// 手动重新导入的节点如果之前被隐藏，先解除隐藏（用户主动加回来的应该出现）。
	unhideIDs := make([]string, 0, len(added))
	for _, n := range added {
		if c.hidden[n.ID] {
			unhideIDs = append(unhideIDs, n.ID)
			delete(c.hidden, n.ID)
		}
	}
	if len(unhideIDs) > 0 {
		_ = c.st.RemoveHiddenNodeIDs(unhideIDs)
	}

	prevManual, prevNodes := len(c.manual), len(c.nodes)
	rollback := func() {
		c.manual = c.manual[:prevManual]
		c.nodes = c.nodes[:prevNodes]
		for _, n := range added {
			delete(c.ports, n.ID)
			delete(c.probes, c.ports[n.ID])
		}
	}

	// 1) 一次性落库手动节点表（与订阅节点表分离）。
	c.manual = append(c.manual, added...)
	if err := c.st.SaveManualNodes(c.manual); err != nil {
		rollback()
		return res, fmt.Errorf("保存手动节点失败: %w", err)
	}
	// 2) 合并进运行视图并批量分配端口（沿用既有映射，不重排）。
	c.nodes = append(c.nodes, added...)
	if err := c.assignPortsLocked(); err != nil {
		rollback()
		_ = c.st.SaveManualNodes(c.manual)
		c.lastErr = err.Error()
		return res, err
	}
	res.Imported = len(added)
	// 3) 内核运行中：只热重载一次；失败回滚，保持内存/库/内核一致。
	if c.running {
		if err := c.reloadLocked(); err != nil {
			c.lastErr = err.Error()
			rollback()
			_ = c.st.SaveManualNodes(c.manual)
			_ = c.st.SavePortMap(c.ports)
			_ = c.reloadLocked() // 尽量恢复导入前配置
			return res, fmt.Errorf("热重载失败: %w", err)
		}
	}
	c.logf("批量导入完成：新增 %d 个（跳过 %d、失败 %d），累计手动节点 %d 个",
		res.Imported, res.Skipped, res.Failed, len(c.manual))
	return res, nil
}

// AddNode 导入单条分享链接（vless/vmess/ss/trojan/hysteria2/tuic/anytls/socks/http/wireguard）。
// 兼容旧绑定：内部复用 AddNodes。
func (c *Core) AddNode(link string) error {
	res, err := c.AddNodes(link)
	if err != nil {
		return err
	}
	if res.Imported > 0 {
		return nil
	}
	if res.Skipped > 0 {
		return fmt.Errorf("该节点已存在，无需重复导入")
	}
	if len(res.Errors) > 0 {
		return fmt.Errorf("%s", res.Errors[0])
	}
	return fmt.Errorf("没有导入任何节点")
}

// DeleteNode 删除手动导入的节点并立即释放其端口；订阅节点需通过删除订阅处理。
// DeleteNode 删除单个节点（手动节点永久删除；订阅节点隐藏，刷新后不再出现）。
func (c *Core) DeleteNode(nodeID string) error {
	return c.DeleteNodes([]string{nodeID})
}

// DeleteNodes 批量删除节点：释放端口、持久化、必要时热重载内核。
func (c *Core) DeleteNodes(ids []string) error {
	unique := make([]string, 0, len(ids))
	seenIDs := make(map[string]bool, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seenIDs[id] {
			continue
		}
		seenIDs[id] = true
		unique = append(unique, id)
	}
	if len(unique) == 0 {
		return fmt.Errorf("没有要删除的节点")
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	manualSet := make(map[string]bool, len(c.manual))
	for _, n := range c.manual {
		manualSet[n.ID] = true
	}
	removed := make(map[string]bool, len(unique))
	hiddenIDs := make([]string, 0, len(unique))
	names := make([]string, 0, len(unique))
	for _, id := range unique {
		found := false
		if manualSet[id] {
			for i := range c.manual {
				if c.manual[i].ID == id {
					names = append(names, c.manual[i].DisplayName)
					c.manual = append(c.manual[:i], c.manual[i+1:]...)
					found = true
					break
				}
			}
		}
		for i := range c.nodes {
			if c.nodes[i].ID == id {
				if !found {
					names = append(names, c.nodes[i].DisplayName)
				}
				found = true
				break
			}
		}
		if !found {
			continue
		}
		removed[id] = true
		if !manualSet[id] {
			// 订阅节点：隐藏并持久化，避免刷新后又冒出来。
			c.hidden[id] = true
			hiddenIDs = append(hiddenIDs, id)
		}
	}
	if len(removed) == 0 {
		return fmt.Errorf("节点不存在")
	}

	kept := c.nodes[:0]
	for _, n := range c.nodes {
		if !removed[n.ID] {
			kept = append(kept, n)
		}
	}
	c.nodes = kept
	for id := range removed {
		if port, ok := c.ports[id]; ok {
			delete(c.probes, port)
			delete(c.ports, id)
		}
	}

	// 落库：手动节点表、订阅节点表、隐藏列表、端口映射。
	if err := c.st.SaveManualNodes(c.manual); err != nil {
		return fmt.Errorf("保存手动节点失败: %w", err)
	}
	subNodes := make([]types.Node, 0, len(c.nodes))
	for _, n := range c.nodes {
		if !manualSet[n.ID] {
			subNodes = append(subNodes, n)
		}
	}
	_ = c.st.SaveNodes(subNodes)
	if len(hiddenIDs) > 0 {
		if err := c.st.AddHiddenNodeIDs(hiddenIDs); err != nil {
			c.logf("持久化隐藏节点失败: %v", err)
		}
	}
	_ = c.st.SavePortMap(c.ports)

	if c.running {
		if len(c.nodes) == 0 {
			_ = c.k.Stop()
			c.running = false
			c.logf("节点已全部删除，内核已停止")
		} else if err := c.reloadLocked(); err != nil {
			c.lastErr = err.Error()
			return fmt.Errorf("删除节点后热重载失败: %w", err)
		}
	}
	c.logf("已删除 %d 个节点：%s（订阅节点已隐藏，手动节点已永久删除）", len(removed), strings.Join(names, "、"))
	return nil
}

// ClearHiddenNodes 清除「已隐藏节点」列表，并刷新订阅把节点重新拉回来。
func (c *Core) ClearHiddenNodes() error {
	c.mu.Lock()
	c.hidden = make(map[string]bool, 16)
	err := c.st.ClearHiddenNodeIDs()
	c.mu.Unlock()
	if err != nil {
		return fmt.Errorf("清除隐藏列表失败: %w", err)
	}
	if err := c.Refresh(context.Background()); err != nil {
		return fmt.Errorf("已清除隐藏列表，但刷新订阅失败: %w", err)
	}
	c.logf("已恢复全部被隐藏的节点")
	return nil
}

// ManualNodeIDs 返回手动导入节点的 ID 列表（GUI 用于标记/删除手动节点）。
func (c *Core) ManualNodeIDs() []string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]string, 0, len(c.manual))
	for _, n := range c.manual {
		out = append(out, n.ID)
	}
	return out
}

// UpdateSettings 保存设置；起始端口变化时整段重排并热重载。
func (c *Core) UpdateSettings(s types.Settings) error {
	if s.BasePort < portplan.MinPort || s.BasePort > maxPort {
		s.BasePort = portplan.MinPort
	}
	if s.RefreshHours != 0 && s.RefreshHours != 1 && s.RefreshHours != 6 && s.RefreshHours != 12 && s.RefreshHours != 24 {
		s.RefreshHours = 6
	}
	if s.ProbeMinutes <= 0 {
		s.ProbeMinutes = 10
	}
	if s.DNSMode != "redir-host" && s.DNSMode != "fake-ip" {
		s.DNSMode = "fake-ip"
	}
	if s.Mode == "" {
		s.Mode = "node"
	}
	c.mu.Lock()
	oldBase, oldDNS := c.settings.BasePort, c.settings.DNSMode
	c.settings = s
	if err := c.st.SaveSettings(s); err != nil {
		c.mu.Unlock()
		return fmt.Errorf("保存设置失败: %w", err)
	}
	var reloadErr error
	if oldBase != s.BasePort {
		c.logf("起始端口变更：%d → %d，重新分配全部端口", oldBase, s.BasePort)
		c.ports = map[string]int{} // 整段重排
		if len(c.nodes) > 0 {
			if err := c.assignPortsLocked(); err != nil {
				reloadErr = err
			}
		}
	} else if oldDNS != s.DNSMode && c.running {
		reloadErr = c.reloadLocked()
	}
	if reloadErr == nil && c.running && oldBase != s.BasePort {
		reloadErr = c.reloadLocked()
	}
	c.mu.Unlock()
	if reloadErr != nil {
		return reloadErr
	}
	c.logf("设置已保存（起始端口 %d，刷新 %dh，实测 %dmin）", s.BasePort, s.RefreshHours, s.ProbeMinutes)
	return nil
}

// State 组装前端所需状态。
func (c *Core) State() types.AppState {
	c.mu.RLock()
	defer c.mu.RUnlock()
	st := types.AppState{
		Running:       c.running,
		KernelVersion: c.k.Version(),
		NodeCount:     len(c.nodes),
		PortCount:     len(c.ports),
		Probing:       c.probing,
		ProbeAt:       c.probeAt,
		Settings:      c.settings,
		LastError:     c.lastErr,
	}
	st.Subscriptions = append([]types.Subscription(nil), c.subs...)

	countrySet := make(map[string]bool, 32)
	views := make([]types.PortView, 0, len(c.ports))
	for _, n := range c.nodes {
		p, ok := c.ports[n.ID]
		if !ok {
			continue
		}
		v := types.PortView{
			Port: p, NodeID: n.ID, Name: n.Name, Country: n.Country,
			CountryCode: n.CountryCode, Flag: n.Flag, Protocol: n.Protocol,
			Server: n.Server, ExitIP: n.ExitIP, ExitCountry: n.ExitCountry,
			LatencyMs: n.LatencyMs, State: "offline",
		}
		if pr, ok := c.probes[p]; ok {
			v.ExitIP = pr.ExitIP
			v.ExitCountry = pr.ExitCountry
			v.LatencyMs = pr.LatencyMs
			v.ProbeMs = pr.ProbeMs
			if pr.OK {
				v.State = "online"
			} else {
				v.State = "error"
				v.Err = pr.Err
			}
		}
		views = append(views, v)
		if n.CountryCode != "" && n.CountryCode != "XX" {
			countrySet[n.CountryCode] = true
		}
	}
	sort.Slice(views, func(i, j int) bool { return views[i].Port < views[j].Port })
	st.Ports = views
	st.CountryCount = len(countrySet)
	st.HiddenCount = len(c.hidden)
	return st
}

// nodeID 生成节点稳定指纹（复用 parser 的实现，避免两处算法漂移）。
func nodeID(n types.Node) string {
	return parser.Fingerprint(&n)
}

// subID 订阅 ID（URL 的短哈希）。
func subID(url string) string {
	sum := sha1.Sum([]byte(url))
	return hex.EncodeToString(sum[:8])
}

// subSecretRe 匹配 URL userinfo 与常见 token 查询参数；用于把订阅地址里的凭据从日志/DB 中抹掉。
var (
	subUserInfoRe = regexp.MustCompile(`://[^/@\s]+@`)
	subTokenRe    = regexp.MustCompile(`(?i)([?&](?:token|key|auth|passwd|password|secret|access_key|code)=)[^&\s"']*`)
)

// sanitizeSubError 对订阅相关错误文本做脱敏（Go 的 url 错误会把密码写成 user:***，不能依赖与原始 URL 全等匹配）。
func sanitizeSubError(msg string) string {
	msg = subUserInfoRe.ReplaceAllString(msg, "://***@")
	msg = subTokenRe.ReplaceAllString(msg, "${1}***")
	return msg
}

// retainSubNodes 把某个订阅上一次成功拉取到的节点重新放进本轮结果（订阅临时失败时保留缓存）。
func retainSubNodes(prev []types.Node, subID string, seen map[string]bool, hidden map[string]bool) []types.Node {
	out := make([]types.Node, 0, 32)
	for _, n := range prev {
		if n.SubID != subID || seen[n.ID] || hidden[n.ID] {
			continue
		}
		seen[n.ID] = true
		out = append(out, n)
	}
	return out
}
