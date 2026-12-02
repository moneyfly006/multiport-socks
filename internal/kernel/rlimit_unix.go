//go:build darwin || linux

package kernel

import "golang.org/x/sys/unix"

func bumpNoFile() {
	var lim unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_NOFILE, &lim); err != nil {
		return
	}
	want := uint64(8192)
	if lim.Max > 0 && want > lim.Max {
		want = lim.Max
	}
	lim.Cur = want
	_ = unix.Setrlimit(unix.RLIMIT_NOFILE, &lim)
}
