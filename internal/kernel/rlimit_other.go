//go:build !darwin && !linux

package kernel

// Windows 无 RLIMIT_NOFILE 概念，句柄上限由系统管理。
func bumpNoFile() {}
