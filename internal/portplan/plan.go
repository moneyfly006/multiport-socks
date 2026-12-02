// Package portplan 负责 node_id ↔ port 的稳定映射与端口段探测。
//
// 契约（不要改签名）：
//
//	Assign(nodes []types.Node, existing map[string]int, base, maxPort int) (map[string]int, error)
//	FindFreeRange(base, n, maxPort int) (int, error)
//
// 要求：
//   - existing 中命中的 node_id 端口保持不变；
//   - 新节点从 base 起找第一个空闲端口，跳过 existing 已占用端口；
//   - 端口必须落在 [20000, 48000]，避开 49152–65535；
//   - 冲突时整段后移，保证连续段；返回完整映射。
//
// 除契约函数外还提供：
//
//	CheckPorts(ports []int) []int            // 逐个 bind 预检，返回被占用端口（升序）
//	ResolveConflicts(assigned, base, maxPort) // 把 bind 冲突的节点改到下一个可用端口
//	PortAvailable(p int) bool                 // TCP+UDP 是否都可绑定
package portplan

import (
	"fmt"
	"net"
	"sort"

	"github.com/moneyfly006/multiport-socks/internal/types"
)

const (
	// MinPort 是允许分配的最小端口。
	MinPort = 20000
	// MaxPortLimit 是允许分配的最大端口。49152–65535 是 macOS/Windows 临时端口段，禁用。
	MaxPortLimit = 48000
)

// Assign 计算节点到端口的映射。
//
// 规则（对应设计文档 §6.1）：
//  1. existing 命中且端口合法的节点：端口不变（订阅换序/改名/换协议都不漂移）；
//  2. 新节点从 base 向上取第一个空闲端口；
//  3. existing 里已占用的端口（含暂时消失、仍在预留期内的节点）不会被重新分配；
//  4. 新节点按 ID 排序后依次分配，保证同样输入得到同样输出（幂等）。
func Assign(nodes []types.Node, existing map[string]int, base, maxPort int) (map[string]int, error) {
	base, maxPort = normalizeRange(base, maxPort)
	if len(nodes) == 0 {
		return map[string]int{}, nil
	}

	// used 先接收 existing 的全部合法端口（stale 节点也继续预留）。
	used := make(map[int]bool, len(existing))
	for _, p := range existing {
		if validPort(p, maxPort) {
			used[p] = true
		}
	}

	// 第一轮：保留 existing 中命中的映射，并处理脏数据里的同端口冲突。
	out := make(map[string]int, len(nodes))
	portOwner := make(map[int]string, len(nodes))
	for _, n := range nodes {
		p, ok := existing[n.ID]
		if !ok || !validPort(p, maxPort) {
			continue
		}
		if owner, dup := portOwner[p]; dup && owner != n.ID {
			continue // 两个 node_id 同端口（历史脏数据）：后来的重新分配
		}
		out[n.ID] = p
		portOwner[p] = n.ID
	}

	// 第二轮：未分配节点按 ID 排序后取第一个空闲端口。
	pending := make([]types.Node, 0, len(nodes)-len(out))
	for _, n := range nodes {
		if _, ok := out[n.ID]; !ok {
			pending = append(pending, n)
		}
	}
	sort.SliceStable(pending, func(i, j int) bool { return pending[i].ID < pending[j].ID })

	for _, n := range pending {
		p, ok := nextFree(used, base, maxPort)
		if !ok {
			// base..maxPort 满了，回头用 MinPort..base-1 的空隙。
			p, ok = nextFree(used, MinPort, base-1)
		}
		if !ok {
			return nil, fmt.Errorf("端口区间 [%d, %d] 已用尽，无法为 %d 个节点分配端口", MinPort, maxPort, len(pending))
		}
		out[n.ID] = p
		used[p] = true
	}
	return out, nil
}

// FindFreeRange 从 base 起找到连续 n 个空闲端口，返回起始端口。
// 「空闲」= 本机能成功 bind 127.0.0.1 的 TCP 端口（mihomo mixed 入站还会绑 UDP，一并检查）。
// 用于首次分配整段连续，以及端口段冲突时整体后移。
func FindFreeRange(base, n, maxPort int) (int, error) {
	if n <= 0 {
		return 0, fmt.Errorf("端口数量必须大于 0")
	}
	base, maxPort = normalizeRange(base, maxPort)
	if n > maxPort-MinPort+1 {
		return 0, fmt.Errorf("需要 %d 个连续端口，超出可用区间 [%d, %d]", n, MinPort, maxPort)
	}
	cache := make(map[int]bool, n*2)
	isAvail := func(p int) bool {
		if v, ok := cache[p]; ok {
			return v
		}
		v := PortAvailable(p)
		cache[p] = v
		return v
	}
	// 先找 base..maxPort，再回卷 MinPort..base-1。
	for _, from := range []int{base, MinPort} {
		to := maxPort
		if from == MinPort {
			to = base - 1
		}
		for start := from; start+n-1 <= to; start++ {
			if !isAvail(start) {
				continue
			}
			ok := true
			for i := 1; i < n; i++ {
				if !isAvail(start + i) {
					ok = false
					break
				}
			}
			if ok {
				return start, nil
			}
		}
	}
	return 0, fmt.Errorf("找不到 %d 个连续空闲端口（区间 [%d, %d]）", n, MinPort, maxPort)
}

// CheckPorts 对端口做 bind 预检，返回已被占用的端口（升序）。
// 检查完立即关闭监听，存在极小竞态窗口；启动后仍需用内核实绑端口核对兜底。
func CheckPorts(ports []int) []int {
	busy := make([]int, 0, 4)
	for _, p := range ports {
		if !PortAvailable(p) {
			busy = append(busy, p)
		}
	}
	sort.Ints(busy)
	return busy
}

// PortAvailable 判断 127.0.0.1:p 的 TCP 与 UDP 是否都可绑定。
func PortAvailable(p int) bool {
	if p <= 0 || p > 65535 {
		return false
	}
	addr := net.JoinHostPort("127.0.0.1", fmt.Sprint(p))
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return false
	}
	_ = ln.Close()
	// mihomo mixed listener 配了 udp: true，UDP 端口被占同样会 bind 失败。
	pc, err := net.ListenPacket("udp", addr)
	if err != nil {
		return false
	}
	_ = pc.Close()
	return true
}

// ResolveConflicts 把 assigned 中 bind 失败的端口改到新的空闲端口，原端口尽量不动。
// 返回最终映射与被发现冲突的端口列表。
func ResolveConflicts(assigned map[string]int, base, maxPort int) (map[string]int, []int) {
	if len(assigned) == 0 {
		return assigned, nil
	}
	base, maxPort = normalizeRange(base, maxPort)
	ports := make([]int, 0, len(assigned))
	for _, p := range assigned {
		ports = append(ports, p)
	}
	busy := CheckPorts(ports)
	if len(busy) == 0 {
		return assigned, nil
	}
	busySet := make(map[int]bool, len(busy))
	for _, p := range busy {
		busySet[p] = true
	}
	used := make(map[int]bool, len(assigned))
	out := make(map[string]int, len(assigned))
	conflictIDs := make([]string, 0, len(busy))
	for id, p := range assigned {
		out[id] = p
		used[p] = true
		if busySet[p] {
			conflictIDs = append(conflictIDs, id)
		}
	}
	sort.Strings(conflictIDs)
	for _, id := range conflictIDs {
		old := out[id]
		delete(used, old)
		p, ok := searchAvailable(used, busySet, base, maxPort)
		if !ok {
			out[id] = old // 放不下就保留，交给上层报错
			continue
		}
		out[id] = p
		used[p] = true
	}
	return out, busy
}

// FindNextFree 在 used 之外找第一个空闲端口（不排除 OS 占用，仅用于重排单个端口时排除已分配端口）。
// 返回的端口仍需调用方自行 bind 校验（或交给内核实绑后核对）。
func FindNextFree(used map[int]bool, base, maxPort int) (int, bool) {
	base, maxPort = normalizeRange(base, maxPort)
	if p, ok := nextFree(used, base, maxPort); ok {
		return p, true
	}
	return nextFree(used, MinPort, base-1)
}

// searchAvailable 在 used 之外找第一个真实可绑定的端口；顺带把探测过的占用端口写进 used。
func searchAvailable(used, busySet map[int]bool, base, maxPort int) (int, bool) {
	scan := func(from, to int) (int, bool) {
		for p := from; p <= to; p++ {
			if used[p] {
				continue
			}
			if busySet[p] || !PortAvailable(p) {
				used[p] = true // 不再重复探测
				continue
			}
			return p, true
		}
		return 0, false
	}
	if p, ok := scan(base, maxPort); ok {
		return p, true
	}
	return scan(MinPort, base-1)
}

// nextFree 返回 [from, to] 内第一个未被占用的端口。
func nextFree(used map[int]bool, from, to int) (int, bool) {
	if from < MinPort {
		from = MinPort
	}
	if to > MaxPortLimit {
		to = MaxPortLimit
	}
	for p := from; p <= to; p++ {
		if !used[p] {
			return p, true
		}
	}
	return 0, false
}

func validPort(p, maxPort int) bool {
	return p >= MinPort && p <= maxPort && p <= MaxPortLimit
}

// normalizeRange 把调用方传入的 base/maxPort 收敛到安全区间。
func normalizeRange(base, maxPort int) (int, int) {
	if maxPort <= 0 || maxPort > MaxPortLimit || maxPort < MinPort {
		maxPort = MaxPortLimit
	}
	if base < MinPort || base > maxPort {
		base = MinPort
	}
	return base, maxPort
}
