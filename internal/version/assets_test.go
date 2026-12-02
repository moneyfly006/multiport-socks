package version

import (
	"strings"
	"testing"
)

func TestHasWordBoundaries(t *testing.T) {
	if hasWord("multiport-socks-darwin-amd64.zip", "win") {
		t.Fatal("darwin 里的 win 不应命中词边界")
	}
	if hasWord("multiport-socks-macos-arm64.zip", "mac") {
		t.Fatal("macos 里的 mac 不应命中词边界")
	}
	if !hasWord("multiport-socks-macos-arm64.zip", "macos") {
		t.Fatal("macos 应命中")
	}
	if hasWord("multiport-socks-windows-amd64.exe", "win") {
		t.Fatal("windows 里的 win 不应命中词边界，应命中 windows")
	}
	if !hasWord("multiport-socks-windows-amd64.exe", "windows") {
		t.Fatal("windows 应命中")
	}
	if !hasWord("build/bin/win64-app.exe", "win64") {
		t.Fatal("win64 应命中")
	}
}

func TestPickAsset(t *testing.T) {
	cases := []struct {
		name   string
		goos   string
		goarch string
		assets []Asset
		want   string
		wantOK bool
	}{
		{
			name:   "windows 优先 exe",
			goos:   "windows",
			goarch: "amd64",
			assets: []Asset{
				{Name: "multiport-socks-windows-amd64.zip"},
				{Name: "multiport-socks-windows-amd64.exe"},
				{Name: "multiport-socks-macos-arm64.zip"},
				{Name: "checksums.txt"},
			},
			want:   "multiport-socks-windows-amd64.exe",
			wantOK: true,
		},
		{
			name:   "macOS 优先 .app.zip 再 zip 再 dmg",
			goos:   "darwin",
			goarch: "arm64",
			assets: []Asset{
				{Name: "multiport-socks-macos-arm64.dmg"},
				{Name: "multiport-socks-macos-arm64.zip"},
				{Name: "multiport-socks-macos-amd64.zip"},
			},
			want:   "multiport-socks-macos-arm64.zip",
			wantOK: true,
		},
		{
			name:   "macOS 排除错误架构",
			goos:   "darwin",
			goarch: "arm64",
			assets: []Asset{
				{Name: "multiport-socks-macos-amd64.zip"},
				{Name: "multiport-socks-macos-arm64.zip"},
			},
			want:   "multiport-socks-macos-arm64.zip",
			wantOK: true,
		},
		{
			name:   "没有匹配平台",
			goos:   "windows",
			goarch: "arm64",
			assets: []Asset{
				{Name: "multiport-socks-windows-amd64.exe"},
				{Name: "multiport-socks-macos-arm64.zip"},
			},
			wantOK: false,
		},
		{
			name:   "排除源码包",
			goos:   "darwin",
			goarch: "arm64",
			assets: []Asset{
				{Name: "Source code (zip)"},
				{Name: "multiport-socks-macos-arm64.zip"},
			},
			want:   "multiport-socks-macos-arm64.zip",
			wantOK: true,
		},
		{
			name:   "无平台标记的 exe 可推断",
			goos:   "windows",
			goarch: "amd64",
			assets: []Asset{{Name: "multiport-socks.exe"}},
			want:   "multiport-socks.exe",
			wantOK: true,
		},
		{
			name:   "空附件列表",
			goos:   "darwin",
			goarch: "arm64",
			assets: nil,
			wantOK: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := pickAsset(tc.goos, tc.goarch, tc.assets)
			if tc.wantOK {
				if err != nil {
					t.Fatalf("pickAsset 期望成功，实际报错：%v", err)
				}
				if got.Name != tc.want {
					t.Fatalf("pickAsset 选到 %q，期望 %q", got.Name, tc.want)
				}
				return
			}
			if err == nil {
				t.Fatalf("pickAsset 期望报错，实际选到 %q", got.Name)
			}
			if !strings.Contains(err.Error(), "手动") && len(tc.assets) > 0 {
				t.Fatalf("错误信息应引导手动下载，实际：%v", err)
			}
		})
	}
}

// TestPickAssetSkipsInstaller 自动更新必须选便携包：安装器（NSIS）无法原地替换。
func TestPickAssetSkipsInstaller(t *testing.T) {
	assets := []Asset{
		{Name: "multiport-socks-windows-amd64-setup.exe"},
		{Name: "multiport-socks-windows-amd64-installer.exe"},
		{Name: "multiport-socks-windows-amd64.zip"},
	}
	got, err := pickAsset("windows", "amd64", assets)
	if err != nil {
		t.Fatalf("pickAsset: %v", err)
	}
	if got.Name != "multiport-socks-windows-amd64.zip" {
		t.Fatalf("选中 %q，期望便携 zip（安装器不可用于自更新）", got.Name)
	}
}

// TestPickAssetMacPrefersZip 自动更新只认含 .app 的 zip，dmg 需用户手动安装。
func TestPickAssetMacPrefersZip(t *testing.T) {
	assets := []Asset{
		{Name: "multiport-socks-macos-arm64.dmg"},
		{Name: "multiport-socks-macos-arm64.zip"},
	}
	got, err := pickAsset("darwin", "arm64", assets)
	if err != nil {
		t.Fatalf("pickAsset: %v", err)
	}
	if got.Name != "multiport-socks-macos-arm64.zip" {
		t.Fatalf("选中 %q，期望 zip", got.Name)
	}
}
