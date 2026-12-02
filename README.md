# MultiPort SOCKS

一句话：把机场订阅里的每个节点映射成一个**固定的本地 SOCKS5/HTTP 端口**，一个端口对应一个出口 IP，供指纹浏览器多开时按窗口固定出口。单进程桌面应用（Windows / macOS），内嵌 mihomo v1.19.34 内核，无需 v2rayN / Clash 客户端托管。

## 解决什么问题

- 指纹浏览器的一个环境需要一个独立出口 IP，但常规代理客户端只有一个本地端口（如 10808），切换节点会把所有环境一起切走。
- 本软件为每个节点单独开一个本地端口，端口与节点持久化锁定：订阅刷新、节点改名、顺序变化都不会漂移。
- 不接管系统代理：只有显式把代理指向 `127.0.0.1:<端口>` 的浏览器窗口走对应节点，其他程序照常直连。

```
订阅 / 批量导入（N 个节点）
        │ 解析 + 去重 + 写入本地映射
        ▼
  node_id → 固定端口（默认从 20000 起，范围 20000–48000）
        ├─ 127.0.0.1:20000 → 香港线路 7
        ├─ 127.0.0.1:20001 → 日本线路 1
        └─ 127.0.0.1:20002 → 新加坡线路 3
        ▼
指纹浏览器：窗口 A 填 127.0.0.1:20000，窗口 B 填 127.0.0.1:20001 …
```

## 核心能力

- **订阅导入**：粘贴订阅 URL 即可；自动识别 base64 / 明文分享链接 / Clash YAML / sing-box JSON，多订阅合并去重，可配 UA，解析流量与到期信息。
- **批量 / 单个节点导入**：一行一个分享链接，也支持整段 base64、Clash YAML、sing-box JSON；重复链接自动跳过，非法行提示行号与原因。
- **每节点固定端口**：从 `127.0.0.1:20000` 起按节点分配（可用区间 20000–48000），mixed 入站同端口同时支持 SOCKS5 与 HTTP(S)。
- **端口不漂移**：映射持久化在本地 SQLite，订阅刷新只做增量增删；端口被占用时自动顺延，重启后恢复原端口。
- **出口实测**：按间隔自动探测每个端口的真实出口 IP 与国家，也支持手动实测；节点标注国家与实测不符时告警。
- **订阅自动更新**：默认每 6 小时自动拉取（可设为 1/6/12/24 小时或手动），失败保留上次快照，在用端口不中断。
- **托盘常驻**：关闭窗口默认隐藏到菜单栏（代理继续运行）；菜单栏托盘可恢复窗口、停止代理或退出。
- **怎么彻底退出**（v0.2.1 起）：`Cmd+Q`、程序坞图标右键「退出」、菜单栏托盘「退出」、设置页「退出应用」都可以；关闭窗口只是隐藏，不代表退出。
- **单实例**：重复打开 App 只会唤起已运行的窗口，不会出现多个进程抢端口。

## 支持的协议

分享链接（`scheme://`）：VLESS、VMess、Shadowsocks（ss）、SSR、Trojan（含 `trojan-go`）、Hysteria、Hysteria2（`hy2`）、TUIC、AnyTLS、Snell、WireGuard、SSH、SOCKS5、HTTP/HTTPS。

结构化导入：Clash YAML 的 `proxies`、sing-box JSON 的 `outbounds`、以及整段 base64 订阅；可以和分享链接混在同一段粘贴内容里。

> 解析成功但当前内核无法生成的协议会被跳过并计入失败明细，不会显示为可用节点。

## 快速开始

### macOS

> 首次打开：应用未做 Apple 公证，从网络下载后双击会被 Gatekeeper 拦截。请右键（Control+点击）应用 →「打开」；或执行一次
> `xattr -dr com.apple.quarantine "/Applications/MultiPort SOCKS.app"`，之后可正常双击。

1. 构建或获取 `multiport-socks.app`：`./scripts/build-mac.sh`（默认 darwin/arm64，产物在 `build/bin/`；Intel Mac 用 `wails build -platform darwin/amd64`），双击运行。
2. 首屏粘贴订阅地址，点「添加并解析」；或切到「节点链接/批量导入」直接粘贴多行分享链接。
3. 保持起始端口默认 `20000`，点「生成端口并启动」。
4. 在指纹浏览器（AdsPower / BitBrowser / MoreLogin / Hubstudio 等）新建代理：
   - 类型：`SOCKS5`
   - 主机：`127.0.0.1`
   - 端口：`20000`（下一个环境用 `20001`、`20002`…）
   - 用户名 / 密码：留空

### Windows

1. 从 GitHub Actions 的 `build` 工作流产出的 `multiport-socks-windows-amd64.zip` 解压，运行 `multiport-socks.exe`（免安装）；或自行 `wails build`。
2. 步骤与 macOS 相同，托盘图标在任务栏右下角。

启动后可用 curl 验证某个端口的出口：

```bash
curl -x socks5h://127.0.0.1:20000 https://ipinfo.io/json
```

## 安全说明

- 只监听 `127.0.0.1`：内核配置 `allow-lan: false`、`bind-address: 127.0.0.1`，不开启 TUN。
- 不接管系统代理、不修改路由表、不改系统 DNS；普通浏览器和其他程序完全不受影响。
- 只有手动把代理填成 `127.0.0.1:<端口>` 的程序才会走对应节点，同一端口 SOCKS5 与 HTTP 同时可用。
- **停止软件后**（停止内核或退出应用），这些本地端口随之关闭，已配置该端口的浏览器会断网；重新启动软件或把代理改回直连即可恢复。
- 节点凭据、订阅 URL 与端口映射只保存在本机数据目录，不上传。

## 版本与自动更新

- 侧边栏底部显示 **应用版本**（如 `v0.2.0`）和内核版本；点击应用版本立即检查更新。
- 每次启动会自动检查一次（后台进行，失败只记日志，不影响使用）。
- 发现新版本会在应用内提示，可直接下载并安装：
  - **Windows**：下载新 exe，退出后自动替换并重启。
  - **macOS**：仅当 Release 提供含 `.app` 的 `.zip` 时自动解压替换；若当前运行在 `/Applications` 且无写权限、或附件是 `.dmg`，会提示“已下载到某路径，请手动替换”，不会静默失败。
- 检查更新读取 `https://api.github.com/repos/moneyfly006/multiport-socks/releases/latest`，因此发布新版本时需要在 GitHub 上传 Release 资产（建议命名 `multiport-socks-macos-arm64.zip`、`multiport-socks-windows-amd64.exe`）。仓库未发布 Release 时，手动检查会提示 404 可读错误，属预期。

## 卸载与清理

macOS：

1. 托盘菜单退出应用，删除 `multiport-socks.app`。
2. 删除数据目录 `~/Library/Application Support/MultiPortSOCKS`；或直接点「设置 → 关于 → 清除本地数据」（二次确认）一键清空。

Windows：

1. 托盘右键退出应用，删除 `multiport-socks.exe` 及其所在解压目录。
2. 删除数据目录 `%AppData%\MultiPortSOCKS`；或点「设置 → 关于 → 清除本地数据」一键清空。

清理后订阅、手动节点、端口映射与设置全部重置；指纹浏览器里已填写的代理需自行改回直连或删除。

## 构建

前置：Go 1.26+（低版本 Go 会按 `go.mod` 自动下载工具链）、Node 20+、Wails v2 CLI。

```bash
go install github.com/wailsapp/wails/v2/cmd/wails@latest
git clone https://github.com/moneyfly006/multiport-socks.git
cd multiport-socks

./scripts/build-mac.sh   # macOS → build/bin/multiport-socks.app
wails build              # 通用构建，产物在 build/bin/

go test ./...            # 单元测试
./scripts/e2e.sh         # 不开 GUI 的端到端验证（SUB=你的订阅地址）
```

Windows 构建见 `.github/workflows/build.yml`（push tag 或手动 `workflow_dispatch`，输出免安装 zip，无安装器）。

## 许可证

GPL-3.0，见 [LICENSE](LICENSE)。程序内嵌 mihomo 内核（GPL-3.0）并以 Go 库方式链接，整体按 GPL-3.0 分发：分发二进制时需同时提供本仓库源码获取地址与许可证全文。不得闭源分发，不得上架 Mac App Store。

本项目仅用于个人网络调试与多环境隔离测试；请遵守所在地法律法规及服务提供商条款。
