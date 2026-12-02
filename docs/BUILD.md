# 构建与验证

## 环境
- Go 1.24+（构建时自动下载 1.26 工具链）
- Node 20+
- Wails v2 CLI：`go install github.com/wailsapp/wails/v2/cmd/wails@latest`

## 构建 tag
为压缩体积，构建时统一使用：
```
no_tailscale,no_zerotier,no_easytier
```
并加 `-ldflags "-s -w"`。不带 gvisor（本项目不用 TUN）。

## macOS
```bash
./scripts/build-mac.sh      # 产物 build/bin/MultiPort SOCKS.app
```

## Windows
GitHub Actions `.github/workflows/build.yml`（push tag 或手动 dispatch），
产物为 `multiport-socks-windows-amd64.zip` 免安装包。

## 验证

### 单元测试
```bash
export HTTPS_PROXY=http://127.0.0.1:2080 HTTP_PROXY=http://127.0.0.1:2080
go test ./... -count=1
```

### 端到端（不开 GUI）
```bash
./scripts/e2e.sh
# 或自定义订阅
SUB="https://example.com/sub?token=xxx" BASE=20000 ./scripts/e2e.sh
```
期望输出末行：`E2E OK ports=N online>=80% countries=M`

### 手工验证
```bash
# 启动 App 后（或 mps-cli 运行中），用任意 socks5 客户端验证出口
curl -x socks5h://127.0.0.1:20001 https://ipinfo.io/json
curl -x socks5h://127.0.0.1:20002 https://ipinfo.io/json
```

## 端口约定
- 默认起始 20000，范围 20000–48000
- 避开 49152–65535（macOS/Windows 临时端口段）
- 端口 ↔ 节点持久化锁定，订阅刷新不漂移
