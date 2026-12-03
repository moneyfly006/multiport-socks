package version

import (
	"fmt"
	"strings"
)

// Asset 是 GitHub Release 里的一个下载附件。
type Asset struct {
	Name        string `json:"name"`
	URL         string `json:"url"`
	Size        int64  `json:"size"`
	ContentType string `json:"contentType"`
	Digest      string `json:"digest"` // GitHub 提供的 "sha256:..."（旧接口可能为空）
}

// pickAsset 按当前平台挑选最合适的安装包。
// 规则：排除其他平台 / 错误架构 / 校验文件，优先可自动安装的格式（.exe、.app.zip、.zip）。
func pickAsset(goos, goarch string, assets []Asset) (Asset, error) {
	if len(assets) == 0 {
		return Asset{}, fmt.Errorf("最新 Release 没有下载附件，请到发布页手动下载：%s", releasePage)
	}
	var best Asset
	bestScore := 0
	names := make([]string, 0, len(assets))
	for _, asset := range assets {
		names = append(names, asset.Name)
		if score := assetScore(goos, goarch, asset.Name); score > bestScore {
			best, bestScore = asset, score
		}
	}
	if bestScore == 0 {
		return Asset{}, fmt.Errorf("最新版本没有适用于当前平台（%s/%s）的安装包，请到发布页手动下载：%s（Release 附件：%s）",
			goos, goarch, releasePage, strings.Join(names, "、"))
	}
	return best, nil
}

// assetScore 给单个附件打分；0 表示不可用。分数只需要保证候选之间的相对顺序。
func assetScore(goos, goarch, name string) int {
	n := strings.ToLower(strings.TrimSpace(name))
	if n == "" || hasWord(n, "sha256", "sha512", "checksum", "checksums") {
		return 0
	}
	// GitHub 自动生成的 Source code 压缩包不是安装包。
	if hasWord(n, "source", "sourcecode") || strings.Contains(n, "source code") {
		return 0
	}
	// 安装器（NSIS/setup）不能用作自更新替换体：它需要交互安装，
	// 直接替换正在运行的程序会失败或装到错误位置。便携包才用于自更新。
	if hasWord(n, "installer", "setup", "nsis") {
		return 0
	}

	score := 0
	// 1) 操作系统匹配。
	own, others := platformWords(goos)
	hasOwn := hasWord(n, own...)
	if hasWord(n, others...) {
		return 0
	}
	ext := strings.ToLower(filepathExt(n))
	inferredOS, extScore := extPlatform(goos, n, ext)
	switch {
	case hasOwn:
		score += 100
	case inferredOS:
		score += 80
	default:
		// 既没写平台、扩展名也不能推断平台：不选，避免把错误平台装上去。
		return 0
	}

	// 2) 架构匹配（universal 视为全兼容；写错架构直接排除）。
	archwords := archWords(goarch)
	otherArch := otherArchWords(goarch)
	if hasWord(n, "universal") {
		score += 15
	} else if hasWord(n, archwords...) {
		score += 30
	} else if hasWord(n, otherArch...) {
		return 0
	} else {
		score += 5
	}

	// 3) 安装包格式：可直接安装的格式优先。
	score += extScore
	if score <= 0 {
		return 0
	}
	return score
}

// platformWords 返回当前系统名相关的词和其他系统的词（词边界匹配，避免 darwin 里的 win）。
func platformWords(goos string) (own, others []string) {
	switch goos {
	case "windows":
		return []string{"windows", "win64", "win32", "windows64", "win"}, []string{"darwin", "macos", "osx", "linux", "ubuntu"}
	case "darwin":
		return []string{"darwin", "macos", "osx", "mac"}, []string{"windows", "win64", "win32", "linux", "ubuntu"}
	case "linux":
		return []string{"linux", "ubuntu", "appimage"}, []string{"windows", "win64", "win32", "darwin", "macos", "osx"}
	default:
		return []string{strings.ToLower(goos)}, []string{"windows", "darwin", "macos", "linux"}
	}
}

// extPlatform 根据扩展名推断平台并给出格式分（越小众越不适合自动安装）。
func extPlatform(goos, name, ext string) (bool, int) {
	switch goos {
	case "windows":
		switch ext {
		case ".exe":
			return true, 50
		case ".zip":
			return true, 30
		case ".msi":
			return true, 10
		}
	case "darwin":
		switch {
		case strings.HasSuffix(name, ".app.zip"):
			return true, 50
		case ext == ".zip":
			return true, 40
		case ext == ".dmg":
			return true, 25
		case ext == ".pkg":
			return true, 10
		}
	case "linux":
		switch {
		case strings.HasSuffix(name, ".tar.gz"), strings.HasSuffix(name, ".tgz"):
			return true, 40
		case ext == ".zip":
			return true, 30
		case strings.HasSuffix(name, ".appimage"):
			return true, 20
		}
	}
	return false, 0
}

// archWords 当前架构的可能写法。
func archWords(goarch string) []string {
	switch goarch {
	case "amd64":
		return []string{"amd64", "x86_64", "x86-64", "x64", "win64", "64bit", "64-bit"}
	case "arm64":
		return []string{"arm64", "aarch64", "armv8"}
	case "386":
		return []string{"386", "i386", "i686", "x86", "win32", "32bit", "32-bit"}
	default:
		return []string{strings.ToLower(goarch)}
	}
}

// otherArchWords 明显属于其他架构的写法（用于排除）。
func otherArchWords(goarch string) []string {
	switch goarch {
	case "amd64":
		return []string{"arm64", "aarch64", "armv7", "armhf", "386"}
	case "arm64":
		return []string{"amd64", "x86_64", "x86-64", "x64", "386", "i386"}
	case "386":
		return []string{"amd64", "x86_64", "x86-64", "x64", "arm64", "aarch64"}
	default:
		return nil
	}
}

// hasWord 在 name 中查找 words 里的词，要求词边界为非字母数字（避免 win 命中 darwin）。
func hasWord(name string, words ...string) bool {
	if len(words) == 0 {
		return false
	}
	for _, word := range words {
		if word == "" {
			continue
		}
		offset := 0
		for {
			i := strings.Index(name[offset:], word)
			if i < 0 {
				break
			}
			start := offset + i
			end := start + len(word)
			beforeOK := start == 0 || !isAlphaNum(name[start-1])
			afterOK := end == len(name) || !isAlphaNum(name[end])
			if beforeOK && afterOK {
				return true
			}
			offset = start + 1
		}
	}
	return false
}

func isAlphaNum(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9'
}

// filepathExt 取末尾扩展名（小写）；对 .app.zip 这类双扩展名返回 .zip。
func filepathExt(name string) string {
	if i := strings.LastIndex(name, "."); i >= 0 {
		return name[i:]
	}
	return ""
}
