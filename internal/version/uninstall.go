package version

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// CleanLocalData 删除应用数据目录与自动更新遗留的临时文件，返回已删除的绝对路径。
// 即使部分删除失败也会尽量删完其余项，并把失败原因汇总成可读中文错误。
func CleanLocalData(dataDir string) ([]string, error) {
	dataDir = strings.TrimSpace(dataDir)
	if dataDir != "" {
		cleaned := filepath.Clean(dataDir)
		// 安全阀：拒绝根目录、当前目录和系统关键目录，避免配置异常时误删系统文件。
		if isForbiddenCleanTarget(cleaned) {
			return nil, fmt.Errorf("数据目录路径异常（%q），已取消清理", dataDir)
		}
		dataDir = cleaned
	}

	targets := make([]string, 0, 8)
	if dataDir != "" {
		targets = append(targets, dataDir)
	}
	targets = append(targets, updateTempDirs()...)

	var deleted []string
	var problems []string
	seen := make(map[string]bool, len(targets))
	for _, target := range targets {
		if target == "" || seen[target] {
			continue
		}
		seen[target] = true
		info, err := os.Stat(target)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			problems = append(problems, fmt.Sprintf("%s（%v）", target, err))
			continue
		}
		if !info.IsDir() {
			// 数据目录本身是目录；这里只处理目录，避免误删文件。
			continue
		}
		if err := os.RemoveAll(target); err != nil {
			problems = append(problems, fmt.Sprintf("%s（%v）", target, err))
			continue
		}
		deleted = append(deleted, target)
	}
	if len(problems) > 0 {
		return deleted, fmt.Errorf("部分本地数据未能删除：%s", strings.Join(problems, "；"))
	}
	return deleted, nil
}

// updateTempDirs 列出自动更新在系统临时目录里留下的工作目录。
func updateTempDirs() []string {
	patterns := []string{
		filepath.Join(os.TempDir(), "mps-update-*"),
	}
	var out []string
	for _, pattern := range patterns {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			continue
		}
		out = append(out, matches...)
	}
	return out
}

// isForbiddenCleanTarget 判断路径是否属于绝对不能删除的位置。
func isForbiddenCleanTarget(p string) bool {
	if p == "." || p == string(filepath.Separator) || p == "" {
		return true
	}
	forbidden := []string{
		"/", "/Users", "/Applications", "/System", "/Library", "/usr", "/etc", "/bin",
		"/sbin", "/private", "/var", "/opt", "/tmp",
		`C:\`, `C:\Windows`, `C:\Program Files`, `C:\Program Files (x86)`, `C:\Users`,
	}
	for _, f := range forbidden {
		if strings.EqualFold(p, f) {
			return true
		}
	}
	return false
}
