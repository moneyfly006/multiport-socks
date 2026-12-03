package version

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"strings"
)

// verifyDigest 校验文件 SHA256。digest 形如 "sha256:<hex>"（GitHub asset digest）。
// digest 为空时直接通过（兼容旧接口/无 digest 的镜像）。
func verifyDigest(path, digest string) error {
	digest = strings.TrimSpace(digest)
	if digest == "" {
		return nil
	}
	algo, want, ok := strings.Cut(strings.ToLower(digest), ":")
	if !ok || algo != "sha256" {
		return fmt.Errorf("不支持的摘要算法：%s", digest)
	}
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("打开下载文件做校验失败：%w", err)
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return fmt.Errorf("计算下载文件摘要失败：%w", err)
	}
	got := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(got, want) {
		return fmt.Errorf("更新包校验失败（SHA256 不匹配）：期望 %s，实际 %s", want, got)
	}
	return nil
}
