// Package version 提供应用版本信息与 GitHub Releases 检查、下载、安装能力。
//
// 设计约定：
//   - 本包不依赖 internal 下的其他业务包，也不依赖 Wails，便于单测与复用；
//   - 网络请求统一 15s 超时，错误全部是可读中文，调用方可直接展示给用户；
//   - GUI 的更新流程由 Manager 承载（状态轮询 + 取消），命令行也可直接调用 CheckLatest。
package version

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Version 应用版本号。
//
// 发布时可用 ldflags 覆盖，例如：
//
//	go build -ldflags "-X github.com/moneyfly006/multiport-socks/internal/version.Version=0.2.1"
var Version = "0.3.3"

// 自动更新只访问本仓库的 Releases。
const (
	RepoOwner = "moneyfly006"
	RepoName  = "multiport-socks"
)

const (
	// githubAPIBase GitHub API 根地址（测试用 checkLatestAt 注入 httptest 地址）。
	githubAPIBase = "https://api.github.com"
	// releasesAPI 最新 Release 接口。
	releasesAPI = githubAPIBase + "/repos/" + RepoOwner + "/" + RepoName + "/releases/latest"
	// tagsAPI 标签列表接口：/releases/latest 被 GitHub 隐藏时（新仓库常见）用于回退发现版本。
	tagsAPI = githubAPIBase + "/repos/" + RepoOwner + "/" + RepoName + "/tags?per_page=10"
	// releasePage GitHub 发布页（没有 html_url 或需要手动下载时的兜底地址）。
	releasePage = "https://github.com/" + RepoOwner + "/" + RepoName + "/releases/latest"
	// requestTimeout 检查更新的网络超时；超时只报错，不影响应用主流程。
	requestTimeout = 15 * time.Second
	// downloadTimeout 安装包下载的上限（大文件用，实际可随时取消），避免慢网络下 15s 就中断。
	downloadTimeout = 10 * time.Minute
)

// Current 返回去掉 v 前缀的当前版本号。
func Current() string {
	return strings.TrimPrefix(strings.TrimSpace(Version), "v")
}

// Display 返回展示用版本号（统一带 v 前缀）。
func Display() string {
	return "v" + Current()
}

// semver 是够用即可的三段式语义版本（忽略 build metadata，支持 -prerelease）。
type semver struct {
	major, minor, patch int
	pre                 string
}

// parseSemver 解析 v1.2.3 / 1.2 / 1.2.3-beta.1 这类版本号。
func parseSemver(raw string) (semver, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "v")
	s = strings.TrimPrefix(s, "V")
	if s == "" {
		return semver{}, fmt.Errorf("版本号为空")
	}
	// build metadata（+xxx）不参与比较。
	if i := strings.Index(s, "+"); i >= 0 {
		s = s[:i]
	}
	pre := ""
	if i := strings.Index(s, "-"); i >= 0 {
		pre = s[i+1:]
		s = s[:i]
	}
	parts := strings.Split(s, ".")
	if len(parts) < 1 || len(parts) > 3 {
		return semver{}, fmt.Errorf("无法解析版本号 %q", raw)
	}
	nums := [3]int{}
	for i, part := range parts {
		if part == "" {
			return semver{}, fmt.Errorf("无法解析版本号 %q", raw)
		}
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return semver{}, fmt.Errorf("无法解析版本号 %q", raw)
		}
		nums[i] = n
	}
	return semver{major: nums[0], minor: nums[1], patch: nums[2], pre: pre}, nil
}

// compareSemver 返回 -1 / 0 / 1。预发布版本低于同号正式版。
func compareSemver(a, b semver) int {
	switch {
	case a.major != b.major:
		return compareInt(a.major, b.major)
	case a.minor != b.minor:
		return compareInt(a.minor, b.minor)
	case a.patch != b.patch:
		return compareInt(a.patch, b.patch)
	}
	switch {
	case a.pre == "" && b.pre == "":
		return 0
	case a.pre == "":
		return 1
	case b.pre == "":
		return -1
	default:
		return comparePre(a.pre, b.pre)
	}
}

func compareInt(a, b int) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

// comparePre 比较预发布标签（数字段按数值，否则按字典序；数字段低于字母段）。
func comparePre(a, b string) int {
	as := strings.Split(a, ".")
	bs := strings.Split(b, ".")
	for i := 0; i < len(as) && i < len(bs); i++ {
		if as[i] == bs[i] {
			continue
		}
		an, aerr := strconv.Atoi(as[i])
		bn, berr := strconv.Atoi(bs[i])
		switch {
		case aerr == nil && berr == nil:
			return compareInt(an, bn)
		case aerr == nil:
			return -1
		case berr == nil:
			return 1
		default:
			if as[i] < bs[i] {
				return -1
			}
			return 1
		}
	}
	return compareInt(len(as), len(bs))
}

// IsNewer 判断 latest 是否比 current 新。任一版本号无法解析时返回 false（宁可漏提示，不误报）。
func IsNewer(current, latest string) bool {
	c, err := parseSemver(current)
	if err != nil {
		return false
	}
	l, err := parseSemver(latest)
	if err != nil {
		return false
	}
	return compareSemver(c, l) < 0
}

// humanBytes 把字节数格式化成便于阅读的字符串。
func humanBytes(n int64) string {
	if n < 0 {
		n = 0
	}
	const unit = int64(1024)
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := unit, 0
	for v := n / unit; v >= unit && exp < 4; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTP"[exp])
}

// ErrReleaseNotFound 表示 GitHub Release 列表不可用（404）：不代表网络错误，可走 tag 回退。
var ErrReleaseNotFound = errors.New("release not found")

// releaseByTagAPI 返回指定 tag 的 Release 接口地址。
func releaseByTagAPI(tag string) string {
	return githubAPIBase + "/repos/" + RepoOwner + "/" + RepoName + "/releases/tags/" + url.PathEscape(tag)
}
