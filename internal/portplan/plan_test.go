package portplan

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"net"
	"sort"
	"testing"

	"github.com/moneyfly006/multiport-socks/internal/types"
)

func node(id string) types.Node { return types.Node{ID: id, Name: id} }

func TestAssignKeepsExisting(t *testing.T) {
	nodes := []types.Node{node("a"), node("b"), node("c")}
	existing := map[string]int{"a": 20005}
	got, err := Assign(nodes, existing, 20000, 48000)
	if err != nil {
		t.Fatalf("Assign: %v", err)
	}
	if got["a"] != 20005 {
		t.Fatalf("existing 端口应保持不变，得到 %d", got["a"])
	}
	if got["b"] != 20000 || got["c"] != 20001 {
		t.Fatalf("新节点应从 base 连续分配，得到 b=%d c=%d", got["b"], got["c"])
	}
}

func TestAssignStableOnRefresh(t *testing.T) {
	nodes := []types.Node{node("a"), node("b"), node("c")}
	first, err := Assign(nodes, nil, 20000, 48000)
	if err != nil {
		t.Fatal(err)
	}
	// 模拟订阅刷新：顺序变化、名字变化、节点集合相同 → 端口不变。
	reordered := []types.Node{node("c"), node("a"), node("b")}
	reordered[0].Name = "改名了"
	second, err := Assign(reordered, first, 20000, 48000)
	if err != nil {
		t.Fatal(err)
	}
	for id, p := range first {
		if second[id] != p {
			t.Fatalf("节点 %s 端口漂移：%d → %d", id, p, second[id])
		}
	}
}

func TestAssignReservesStalePorts(t *testing.T) {
	existing := map[string]int{"stale": 20000, "a": 20001}
	got, err := Assign([]types.Node{node("a"), node("new")}, existing, 20000, 48000)
	if err != nil {
		t.Fatal(err)
	}
	if got["new"] != 20002 {
		t.Fatalf("应跳过 stale 预留端口，得到 %d", got["new"])
	}
	if got["a"] != 20001 {
		t.Fatalf("a 端口漂移，得到 %d", got["a"])
	}
}

func TestAssignDeterministic(t *testing.T) {
	nodes := make([]types.Node, 0, 50)
	for i := 0; i < 50; i++ {
		nodes = append(nodes, node(fmt.Sprintf("node-%02d", i)))
	}
	a, err := Assign(nodes, nil, 20000, 48000)
	if err != nil {
		t.Fatal(err)
	}
	shuffled := make([]types.Node, len(nodes))
	copy(shuffled, nodes)
	sort.Slice(shuffled, func(i, j int) bool { return shuffled[i].ID > shuffled[j].ID })
	b, err := Assign(shuffled, nil, 20000, 48000)
	if err != nil {
		t.Fatal(err)
	}
	for id := range a {
		if a[id] != b[id] {
			t.Fatalf("分配结果不确定：%s %d vs %d", id, a[id], b[id])
		}
	}
}

func TestAssignDuplicateExistingPort(t *testing.T) {
	// 历史脏数据：两个节点同端口，后来的应该重新分配。
	existing := map[string]int{"a": 20000, "b": 20000}
	got, err := Assign([]types.Node{node("a"), node("b")}, existing, 20000, 48000)
	if err != nil {
		t.Fatal(err)
	}
	if got["a"] == got["b"] {
		t.Fatalf("端口冲突未解决：a=%d b=%d", got["a"], got["b"])
	}
}

func TestAssignClampsBase(t *testing.T) {
	got, err := Assign([]types.Node{node("a")}, nil, 80, 65535)
	if err != nil {
		t.Fatal(err)
	}
	if got["a"] != MinPort {
		t.Fatalf("非法 base 应回落到 %d，得到 %d", MinPort, got["a"])
	}
}

func TestAssignRangeExhausted(t *testing.T) {
	var nodes []types.Node
	for i := 0; i < 6; i++ {
		nodes = append(nodes, node(fmt.Sprintf("n%d", i)))
	}
	if _, err := Assign(nodes, nil, 20000, 20002); err == nil {
		t.Fatal("端口区间不足时应返回错误")
	}
}

func TestAssignEmpty(t *testing.T) {
	got, err := Assign(nil, map[string]int{"a": 20000}, 20000, 48000)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("空节点应返回空映射，得到 %v", got)
	}
}

func TestPortAvailable(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	if PortAvailable(port) {
		t.Fatalf("已被监听的端口 %d 不应判定为可用", port)
	}
}

func TestFindFreeRange(t *testing.T) {
	// 在安全段里找一段，验证返回的起点确实可用。
	start, err := FindFreeRange(45000, 10, 46000)
	if err != nil {
		t.Fatalf("FindFreeRange: %v", err)
	}
	if start < 45000 || start+9 > 46000 {
		t.Fatalf("返回起点越界: %d", start)
	}
	if !PortAvailable(start) || !PortAvailable(start + 9) {
		t.Fatalf("返回区间不可绑: %d..%d", start, start+9)
	}
}

func TestResolveConflicts(t *testing.T) {
	// 占住一段端口里的某个端口，模拟被其他程序占用。
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	busyPort := ln.Addr().(*net.TCPAddr).Port
	if busyPort < MinPort || busyPort > MaxPortLimit {
		t.Skipf("随机端口 %d 不在安全段，跳过", busyPort)
	}
	base := busyPort - 2
	if base < MinPort {
		t.Skip("随机端口太靠前，跳过")
	}
	nodes := []types.Node{node("a"), node("b"), node("c")}
	assigned, err := Assign(nodes, nil, base, MaxPortLimit)
	if err != nil {
		t.Fatal(err)
	}
	resolved, busy := ResolveConflicts(assigned, base, MaxPortLimit)
	if len(busy) == 0 {
		t.Fatal("应检测到被占用端口")
	}
	seen := map[int]bool{}
	for id, p := range resolved {
		if seen[p] {
			t.Fatalf("顺延后端口重复: %s -> %d", id, p)
		}
		seen[p] = true
		if p == busyPort {
			t.Fatalf("冲突端口 %d 未被替换", p)
		}
	}
}

func TestPortAvailableRange(t *testing.T) {
	// 保证 Assign 分配出的端口都在 [20000, 48000]。
	var nodes []types.Node
	for i := 0; i < 500; i++ {
		sum := sha1.Sum([]byte(fmt.Sprint(i)))
		nodes = append(nodes, node(hex.EncodeToString(sum[:])))
	}
	got, err := Assign(nodes, nil, 23000, 48000)
	if err != nil {
		t.Fatal(err)
	}
	for id, p := range got {
		if p < MinPort || p > MaxPortLimit {
			t.Fatalf("节点 %s 端口越界: %d", id, p)
		}
	}
}
