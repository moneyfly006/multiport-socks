# SOCKS矩阵（MultiPort SOCKS）

**给指纹浏览器用的「一个环境 = 一个固定出口 IP」工具。**

粘贴订阅后，每个节点会在本机变成一个**固定端口**（`127.0.0.1:20000`、`20001`…）；
指纹浏览器（比特浏览器 / AdsPower / MoreLogin / Hubstudio / 紫鸟 …）里，一个环境填一个端口，
从此这个环境**永远走同一个国家、同一个出口 IP**，刷新订阅、重启软件、换节点顺序都不变。

Windows / macOS 桌面应用 · 内嵌 mihomo 内核 · 不需要 v2rayN / Clash 客户端

[![Release](https://img.shields.io/github/v/release/moneyfly006/multiport-socks)](https://github.com/moneyfly006/multiport-socks/releases)
![Platform](https://img.shields.io/badge/platform-macOS%20%7C%20Windows-blue)
![Go](https://img.shields.io/badge/Go-1.26-00ADD8)
![License](https://img.shields.io/badge/license-GPL--3.0-green)

## 下载

[![macOS ARM64 · DMG](https://img.shields.io/badge/macOS_ARM64-DMG-000000?logo=apple&logoColor=white)](https://github.com/moneyfly006/multiport-socks/releases/download/v0.3.5/multiport-socks-macos-arm64.dmg)
[![macOS ARM64 · ZIP](https://img.shields.io/badge/macOS_ARM64-ZIP-555555?logo=apple&logoColor=white)](https://github.com/moneyfly006/multiport-socks/releases/download/v0.3.5/multiport-socks-macos-arm64.zip)
[![Windows x64 · 绿色版 EXE](https://img.shields.io/badge/Windows_x64-Portable_EXE-0078D4?logo=windows&logoColor=white)](https://github.com/moneyfly006/multiport-socks/releases/download/v0.3.5/multiport-socks-windows-amd64.exe)
[![Windows x64 · 安装包](https://img.shields.io/badge/Windows_x64-Setup_EXE-0078D4?logo=windows&logoColor=white)](https://github.com/moneyfly006/multiport-socks/releases/download/v0.3.5/multiport-socks-windows-amd64-setup.exe)
[![Windows x64 · ZIP](https://img.shields.io/badge/Windows_x64-ZIP-555555?logo=windows&logoColor=white)](https://github.com/moneyfly006/multiport-socks/releases/download/v0.3.5/multiport-socks-windows-amd64.zip)

> **macOS**：下载 DMG 或 ZIP，把 `SOCKS矩阵.app` 拖进「应用程序」即可（未做公证，首次需右键 →「打开」）。
> **Windows**：绿色版 EXE 双击即用、无需安装；或下载安装包（开始菜单 + 卸载项）。
> 文件区别、amd64/x86 说明见下方「下载哪个文件」。当前版本：`v0.3.5`。

![端口页](docs/screenshot-ports.png)

## 软件界面

| 出口端口 | 订阅管理 |
| --- | --- |
| ![出口端口](docs/screenshot-ports.png) | ![订阅管理](docs/screenshot-subscriptions.png) |
| 订阅里有多少节点，就有多少个固定本地端口，可搜索、按国家筛选、一键复制 | 订阅与手动节点统一管理，可刷新、编辑、查看流量与到期 |

| 应用设置 | 运行日志 |
| --- | --- |
| ![应用设置](docs/screenshot-settings.png) | ![运行日志](docs/screenshot-logs.png) |
| 起始端口、刷新间隔、出口实测、DNS、托盘与关于/清理 | 内核与订阅事件日志，便于排查某个端口为何不可用 |

> 截图使用合成演示数据（ExampleVPN 节点、`example.com` 示例订阅），不含任何真实节点或订阅信息。

---

## 解决的问题

> **把机场或自建协议节点转成多个本地 SOCKS / HTTP 端口，让只支持 SOCKS/HTTP 的软件（指纹浏览器、爬虫、跨境设备等）按端口使用不同出口 IP。**

拆开说就是三件事：

1. **协议收口**：机场订阅里通常是 VLESS / VMess / SS / Trojan / Hysteria2 / TUIC 等协议，
   而大量工具只认 SOCKS5 / HTTP 代理。本软件在内核里完成转换，对外只暴露标准 SOCKS5 / HTTP 入口。
2. **端口即出口**：一个节点 = 一个固定本地端口（`127.0.0.1:20000`、`20001`…），
   软件按端口取用，就等于按端口使用不同国家/不同 IP 的出口。
3. **固定不漂移**：节点与端口的绑定关系持久化，刷新订阅、重启软件都不变，
   于是每个使用方（浏览器环境、爬虫任务、设备）长期稳定在同一个出口上。

### 谁在用

| 使用方 | 用法 | 得到什么 |
| --- | --- | --- |
| **指纹浏览器**（比特 / AdsPower / MoreLogin / 紫鸟…） | 一个环境填一个端口 | 环境之间出口完全隔离，互不串号 |
| **爬虫 / 采集程序** | 每个 worker 分配一个端口 | 并发请求分散到多个出口 IP，按国家采集 |
| **跨境设备 / 店铺后台** | 设备固定绑定一个端口 | 出口 IP 长期稳定，不触发频繁二次验证 |
| **任何只支持 SOCKS/HTTP 的工具** | 填 `127.0.0.1:<端口>` | 立刻获得指定国家的出口，无需改工具本身 |

---

## 先说清楚它是什么、不是什么

| | 说明 |
| --- | --- |
| **是** | 本地代理端口矩阵：把订阅里的 N 个节点，变成 N 个**固定本地端口**，每个端口锁定一个节点 |
| **是** | 指纹浏览器的「出口 IP 供应商」：每个浏览器环境绑定一个端口，环境之间互不干扰 |
| **不是** | 不是 VPN，不改系统网络，不开 TUN，不改 DNS |
| **不是** | 不是指纹修改器：它只管网络出口，浏览器指纹由指纹浏览器自己负责 |
| **不是** | 不是在线订阅转换：解析、合并、去重全部在本机完成，节点不经过第三方 |

---

## 为什么指纹浏览器一定要配它

指纹浏览器解决的是「**浏览器指纹**」，但**出口 IP** 是它自己搞不定的另一半。
常规代理客户端只有一个本地端口（例如 `10808`），于是你会遇到：

- **切一个节点，20 个环境一起切**：环境 A 是美国店，环境 B 是日本店，一换节点全部串味；
- **端口会漂移**：订阅一刷新、节点顺序一变，昨天美国的环境今天变成日本，记录全废；
- **标称 ≠ 实际**：机场写「美国」，实际出口在日本，环境被平台关联还不自知；
- **节点失效就断网**：只能手动换节点、改代理、重新记端口；
- **多个机场 + 自建节点无法合并**，只能丢给在线转换站，节点信息直接泄露。

MultiPort SOCKS 就是把这四件事一次性解决：**固定端口、固定节点、实测出口、断线不换 IP**。

```
机场订阅 / 自建节点（VLESS / VMess / SS / Trojan / Hysteria2 / TUIC / AnyTLS / SSH / Snell …）
        │ 本地解析 + 去重 + 国家识别
        ▼
  内嵌 mihomo 内核（单进程）
        ├── 127.0.0.1:20000 → 香港线路 7   （同一端口同时支持 SOCKS5 与 HTTP）
        ├── 127.0.0.1:20001 → 日本线路 1
        └── 127.0.0.1:20002 → 美国线路 3
        ▼
指纹浏览器环境 A / B / C 各填一个端口 → 各自独立、固定、可验证的出口 IP
```

---

## 外贸团队怎么用它

跨境业务最常见的需求是「**同一个后台，用多个国家/多套环境去看、去运营**」。典型用法：

| 场景 | 做法 | 收益 |
| --- | --- | --- |
| 多市场店铺（美国 / 日本 / 欧洲 / 东南亚） | 每个店铺环境绑一个对应国家端口 | 店铺之间网络环境天然隔离，不互相牵连 |
| 平台多账号运营 | 一个账号 = 一个环境 = 一个端口 | 账号的出口 IP 长期稳定，不会因为切换而异常 |
| 广告投放 / 落地页验证 | 用目标国家端口打开落地页与广告后台 | 看到的是**真实的当地展示结果**，不是本地网络的结果 |
| 客服 / 运营时区一致 | 端口国家固定 + 指纹浏览器「时区/语言跟随 IP」 | 登录与操作行为更像当地用户 |
| 选品与竞品调研 | 按国家端口逐个开 Amazon / 独立站 / 社媒 | 拿到各站点的真实地区价格与推荐 |
| 支付 / 物流 / 供应商后台 | 长期固定某个国家端口 | 后台不会因为出口 IP 频繁变化触发二次验证 |

**核心价值：把「换国家」从一件要改配置、要记端口、要担心串号的事，变成「填一个端口号」的事。**

---

## 为什么对养号特别有用

养号最怕两件事：**环境串号** 和 **出口 IP 不稳定**。这个软件针对的正是这两点：

1. **端口 ↔ 节点指纹永久绑定**
   映射存在本地 SQLite：订阅刷新、软件重启、节点换顺序，端口都不变。环境的 IP 不会「今天美国、明天日本」。

2. **一个环境一个端口，物理隔离**
   端口 A 只走节点 A，端口 B 只走节点 B，不存在「共用一条出口」导致的关联。

3. **出口真实国家可验证**
   每个端口实测真实出口 IP 与国家；节点标称与实际不符时直接标黄提示「虚标」，避免拿日本 IP 当美国店用。

4. **节点失效不换 IP**
   某个节点挂了，端口映射仍然保留；换可用节点（或刷新订阅）后，浏览器里的代理配置**不需要改**。

5. **断网范围可控**
   只有主动把代理填成 `127.0.0.1:<端口>` 的浏览器环境受影响；其它程序、其它环境完全无感。

6. **时区 / 语言自动跟随**
   指纹浏览器开启「基于 IP 生成时区/语言」即可与本软件的固定端口配合，环境一致性更好。

> 说明：本工具只负责**网络出口隔离与稳定**，不修改浏览器指纹，也不承诺任何平台的账号判定结果。
> 请确保账号运营行为符合对应平台的条款与所在地法律。

---

## 下载哪个文件？（Windows 绿色版 / 安装版 / macOS）

| 文件 | 是什么 | 需要安装吗 |
| --- | --- | --- |
| `multiport-socks-windows-amd64.exe` | Windows **绿色版单文件** | **不需要**：双击即用，不写注册表、不需要管理员权限 |
| `multiport-socks-windows-amd64.zip` | 绿色版压缩包 | 不需要，解压后双击 exe |
| `multiport-socks-windows-amd64-setup.exe` | NSIS 安装包（开始菜单 + 卸载项） | 需要安装 |
| `multiport-socks-macos-arm64.dmg` / `.zip` | macOS 应用包 | 拖进「应用程序」即可（等价安装） |

**为什么 Windows 只有一个 exe 就能跑？** 内嵌的 mihomo 内核是 Go 代码，直接编进同一个可执行文件，没有外部依赖、没有后台服务、不需要装运行时。订阅、端口映射、设置存在用户数据目录（`%AppData%\MultiPortSOCKS` / `~/Library/Application Support/MultiPortSOCKS`），**删掉 exe 就是卸载**。安装包只是可选的分发形式，方便生成开始菜单快捷方式。

**amd64 还是 x86？** `amd64` 就是 **x86-64（64 位 x86）**，Windows 10/11 几乎全是 64 位系统，所以默认发 amd64；传统 `x86` 指 32 位老系统，需要的话可以另外出 386 构建。

**Release 附件直接下载**（如果 Releases 页面偶发不显示附件，可用下面的直链，以 v0.3.5 为例）：

- macOS ARM64：[zip](https://github.com/moneyfly006/multiport-socks/releases/download/v0.3.5/multiport-socks-macos-arm64.zip) · [dmg](https://github.com/moneyfly006/multiport-socks/releases/download/v0.3.5/multiport-socks-macos-arm64.dmg)
- Windows 64 位：[exe](https://github.com/moneyfly006/multiport-socks/releases/download/v0.3.5/multiport-socks-windows-amd64.exe) · [zip](https://github.com/moneyfly006/multiport-socks/releases/download/v0.3.5/multiport-socks-windows-amd64.zip) · [setup](https://github.com/moneyfly006/multiport-socks/releases/download/v0.3.5/multiport-socks-windows-amd64-setup.exe)

## 30 秒上手

1. **添加订阅**：粘贴机场订阅地址；也可以直接粘贴多行节点分享链接，或导入 Clash YAML / sing-box JSON。
2. **点「生成端口并启动」**：自动解析、去重、分配端口（默认 `20000` 起，可在设置里改起始端口）。
3. **指纹浏览器里填代理**：类型 `SOCKS5`（同端口也支持 HTTP），主机 `127.0.0.1`，端口填对应节点端口，账号密码留空。

```
订阅里的第 1 个节点 → 127.0.0.1:20000  （香港）
订阅里的第 2 个节点 → 127.0.0.1:20001  （日本）
订阅里的第 3 个节点 → 127.0.0.1:20002  （新加坡）
```

| 浏览器环境 | 代理类型 | 主机 | 端口 | 期望出口 |
| --- | --- | --- | --- | --- |
| 环境 A（美国店） | SOCKS5 | 127.0.0.1 | 20003 | 美国 |
| 环境 B（日本店） | SOCKS5 | 127.0.0.1 | 20001 | 日本 |
| 环境 C（香港店） | SOCKS5 | 127.0.0.1 | 20000 | 香港 |

随时验证某个端口的真实出口：

```bash
curl -x socks5h://127.0.0.1:20000 https://ipinfo.io/json
```

支持一键复制：`socks5://127.0.0.1:20000` / `127.0.0.1:20000` / CSV / JSON（CSV 含端口、国家、实测出口 IP，方便批量录入指纹浏览器）。

---

## 出口页快捷操作（批量管理节点）

| 操作 | 效果 |
| --- | --- |
| 点击行 / 勾选复选框 | 选择单个节点 |
| `Ctrl/Cmd + A` | 全选当前筛选结果 |
| `Delete` / `Backspace` | 删除选中的节点（订阅节点会被隐藏，刷新不再出现；手动节点永久删除） |
| `Esc` | 取消选择 |
| `Ctrl/Cmd + V` | **粘贴单个分享链接或整段 base64 订阅**，自动解析、去重并分配端口 |
| 行尾「删除」 | 删除单个节点 |

删除订阅时，该订阅的节点与对应本地端口会**一起删除**（手动节点和其它订阅不受影响）；误删的订阅节点可在「订阅管理 → 恢复已隐藏节点」找回。

## 核心能力

- **订阅导入**：粘贴 URL 即可；自动识别 base64 / 明文分享链接 / Clash YAML / sing-box JSON；多订阅合并去重；自定义 UA；显示流量与到期时间。
- **批量 / 单个节点导入**：一行一个分享链接，或整段订阅内容；重复自动跳过，非法行给出原因。
- **一个节点一个固定端口**：默认 `127.0.0.1:20000` 起（范围 20000–48000），同端口 SOCKS5 + HTTP(S)。
- **端口永不漂移**：节点指纹 ↔ 端口映射持久化；订阅刷新只增量增删；端口被占用自动顺延并记住。
- **出口实测**：TCP 握手延迟 + 出口 IP/国家双源校验，虚标标黄提示。
- **订阅自动更新**：默认每 6 小时（可 1/6/12/24 小时或手动），失败保留上次快照，正在用的端口不中断。
- **热重载**：订阅或节点变化增量应用，不重启进程、不中断其它端口。
- **托盘常驻 + 单实例**：关闭窗口只是隐藏，代理继续跑；重复打开只唤起已有窗口。
- **自动更新**：启动后台检查 GitHub Release，界面内一键更新。
- **一键清理**：设置 → 关于 →「清除本地数据」，删订阅、节点、端口映射、缓存。

---

## 支持的协议

分享链接：VLESS（含 REALITY / XTLS-Vision / WS / gRPC / H2 / HTTPUpgrade）、VMess、Shadowsocks（含 obfs / v2ray-plugin）、SSR、Trojan、Trojan-Go、Hysteria、Hysteria2（hy2）、TUIC、AnyTLS、Snell、WireGuard、SSH、SOCKS5、HTTP/HTTPS。

结构化导入：Clash YAML 的 `proxies`、sing-box JSON 的 `outbounds`、base64 整包订阅，可与分享链接混在同一段内容里。

> 解析成功但内核无法生成的节点会被跳过并计入失败明细，不会假装可用。

---

## 端口规则（为什么不从 50000 开始）

- 默认起始端口 **20000**，可用范围 **20000–48000**（设置页可改）。
- 刻意避开 **49152–65535**：这是 macOS / Windows 的系统临时端口段，随机占用会导致 `bind: address already in use`。
- 启动前逐端口 `bind` 预检，被占用自动顺延到下一个空闲端口，并写入持久化映射。
- 同一个端口同时支持 SOCKS5 与 HTTP，不浪费端口号。

---

## 常见问题

**关闭窗口后程序还在跑？怎么彻底退出？**
关闭窗口 = 隐藏到菜单栏/托盘（端口继续监听，浏览器不断网）。退出方式：`Cmd+Q`、程序坞右键「退出」、托盘「退出」、设置页「退出应用」。

**macOS 提示「无法打开，因为无法验证开发者」？**
未做 Apple 公证，属预期。右键（Control+点击）→「打开」；或执行一次：
```bash
xattr -dr com.apple.quarantine "/Applications/MultiPort SOCKS.app"
```

**Windows SmartScreen 拦截？**
未签名程序，点「更多信息 → 仍要运行」。

**提示端口被占用 / 某端口没监听？**
应用会自动顺延；仍异常可把起始端口改到 30000 左右，或停掉占用端口的程序后重启内核。

**节点显示「失败/离线」？**
先手动点「出口实测」；再看日志页内核错误。节点失效时换节点或刷新订阅即可，端口映射不变。

**停止内核或退出应用后，浏览器断网？**
正常：本地端口关闭了。重新启动应用，或把浏览器代理改回直连。

**数据存在哪？怎么卸载干净？**
macOS：`~/Library/Application Support/MultiPortSOCKS`；Windows：`%AppData%\MultiPortSOCKS`。
设置 → 关于 →「清除本地数据」可一键清空；再删除程序本体即完成卸载。

---

## 安全与隐私

- **只监听 `127.0.0.1`**：`allow-lan: false`、`bind-address: 127.0.0.1`，不开 TUN，不改系统代理/路由/DNS。
- 只有主动把代理设为 `127.0.0.1:<端口>` 的程序才走节点，Safari/Chrome 等未配置的程序完全不受影响。
- 订阅 URL（可能含 token）、节点凭据、端口映射只存本机数据目录，不上传、无遥测。
- 不依赖任何在线订阅转换服务。
- 内核固定版本随应用发布，不热更内核。

---

## 技术栈

| 层 | 选型 |
| --- | --- |
| GUI | Wails v2（Go + 系统 WebView），前端 Vite + TypeScript + 手写 CSS |
| 内核 | mihomo v1.19.34 以 Go 库方式内嵌 |
| 存储 | SQLite（`modernc.org/sqlite`，纯 Go，免 CGO） |
| 打包 | macOS：.app / .dmg / .zip；Windows：便携 exe / zip / NSIS 安装包 |
| 体积 | 单文件约 40–50MB（含全部协议内核），无外部运行时依赖 |

---

## 开发与构建

前置：Go 1.26+、Node 20+、Wails v2 CLI。

```bash
go install github.com/wailsapp/wails/v2/cmd/wails@latest

git clone https://github.com/moneyfly006/multiport-socks.git
cd multiport-socks

./scripts/build-mac.sh    # macOS → build/bin/MultiPort SOCKS.app
go test ./...             # 单元测试（解析器、端口规划、内核起停、协议参数）
```

CI：push tag 后，Windows 与 macOS **并行构建**（便携 exe / NSIS 安装包 / zip / dmg），
两个平台都成功后统一发布到同一个 GitHub Release。

---

## 版本与更新

侧边栏底部显示应用版本与内核版本，点击立即检查更新；启动时后台自动检查一次。
Windows 下载新 exe 后自动替换重启；macOS 从 Release 的 `.zip` 解压替换（无权限时提示手动替换，不会静默失败）。

---

## 合规说明

本工具用于**多环境网络出口隔离**（如跨境店铺运营、多地区测试、广告地域验证）。
它不修改浏览器指纹、不提供平台风控绕过能力，也不对账号处理结果作任何承诺。
使用者需自行确保账号操作符合目标平台条款与所在地法律法规。

## 许可证

GPL-3.0（见 [LICENSE](LICENSE)）。内嵌 mihomo（GPL-3.0）并以 Go 库方式链接，整体按 GPL-3.0 分发；分发二进制时需同时提供本仓库源码地址与许可证全文。不得闭源分发，不得上架 Mac App Store。
