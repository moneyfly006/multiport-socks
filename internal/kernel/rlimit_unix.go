//go:build darwin || linux

package kernel

import "golang.org/x/sys/unix"

func bumpNoFile() {
	var lim unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_NOFILE, &lim); err != nil {
		return
	}
	// 每个 mixed listener 至少占 1 个 fd，加上连接/日志等；5000 端口需要 5000+。
	// macOS 的 kern.maxfilesperproc 通常是 61440，取上限与 61440 的较小值。
	want := uint64(61440)
	if lim.Max > 0 && want > lim.Max {
		want = lim.Max
	}
	lim.Cur = want
	_ = unix.Setrlimit(unix.RLIMIT_NOFILE, &lim)
}
