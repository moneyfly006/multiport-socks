# MultiPort-SOCKS 设计文档 v0.3（已定稿，待确认后开工）

> **一句话**：填订阅地址 → 自动解析全部节点 → 每个节点开一个**固定本地端口**（SOCKS5 + HTTP 混合）→ 指纹浏览器按端口填代理 → 每个环境独占一个出口 IP。
>
> 参考原型：不良林《将机场节点和自建节点任意协议转换为本地socks节点》（`youtu.be/01F8xUxqmkY`，网页 `bulianglin.com/archives/tosocks.html`，2023-09-08）。原型 = 纯前端网页 + 手动 Clash YAML + v2rayN 托管内核；本项目 = **独立桌面 App + 订阅直连 + 内核内嵌**。

---

## 0. 已锁定决策

| # | 决策 | 内容 |
| --- | --- | --- |
| D1 | 端口 ↔ 节点 | **一个节点一个端口**（110 节点 → 110 端口） |
| D2 | 局域网 | **不需要**，只监听 `127.0.0.1` |
| D3 | 出口实测 | **要**：每端口定期测真实出口 IP/国家，标记虚标 |
| D4 | 分发 | **不分发**，仅自用 → 不做公证/签名 |
| D5 | 构建 | macOS 本机；**Windows 用 GitHub Actions** |
| D6 | 体积 | **越小越好** → 单文件、无 sidecar 常驻、无外部依赖 |
| D7 | 托管 | **GitHub 新建公开仓库**（GPL-3.0，满足 mihomo GPL 合规） |
| D8 | 内核策略 | **默认内嵌 mihomo**；其他内核**按需自动下载/切换**（sing-box 等），不进基础包 |
| D9 | 起始端口 | 默认 **20000**（设置页可改），可用 20000–48000；冲突时整段后移保证连续 |
| D10 | 许可 | **内嵌 mihomo → 整项目 GPL-3.0**（公开仓库即满足源码义务）；随包附 GPL-3.0 文本与版权声明；不上架 Mac App Store；P6 可选「运行时下载」模式 |

---

## 1. 原型逆向（已核实）

抓到 `tosocks.html` 内联 JS：

```js
const yamlData = jsyaml.load(inputYAML);   // 输入 Clash YAML，只用 proxies
newYAML = { 'allow-lan': true, dns: {...fake-ip...}, listeners: [], proxies: yamlData.proxies };
newYAML.listeners = Array.from({length: n}, (_, i) => ({
  name: `mixed${i}`, type: 'mixed', port: startPort + i, proxy: yamlData.proxies[i].name
}));
```

第 i 个节点 → `startPort+i` 的 mixed 端口，`proxy` 钉死出口，默认起始端口 50000。

原型的五个硬伤（= 我们的价值）：① 不拉订阅；② 端口按数组下标，订阅变序就漂移；③ 关网页就没了；④ 无健康检查/出口验证；⑤ 内核靠 v2rayN 托管。
> 注：subconverter 仅在多机场合并时用到；本方案不依赖它。"转换"不是协议转换，是「本地 SOCKS 入站 → 指定出站绑定」。

---

## 2. 技术选型（已实测验证）

### 2.1 内核：mihomo 内嵌（v1.19.34）

官方 `listeners` schema（wiki.metacubex.one/config/inbound/listeners/，2026-07 更新）：

```yaml
listeners:
  - name: in-name
    type: mixed          # SOCKS5 + HTTP(S) 同端口
    port: 10000
    listen: 127.0.0.1
    rule: sub-rule-1
    proxy: proxy         # 出站代理或策略组；为空走 rules；名称非法启动报错
```

协议覆盖（v1.19.34）：SS/SSR、VMess、VLESS（REALITY v1.14.3、encryption v1.19.13、httpupgrade v1.17.0、xhttp v1.19.22）、Trojan、Hysteria、Hysteria2(v1.16)、TUIC、WireGuard、AnyTLS(v1.19.3)、SSH、SOCKS5、HTTP、Snell(v1.11)、Mieru(v1.19)、ShadowTLS(v1.19.6)、Sudoku(v1.19.17)、ShadowQUIC、TrustTunnel；**仅缺 naive 和旧 `xtls-rprx-direct`** → 覆盖 97%+ 机场。

### 2.2 GUI：Wails v2（Go）+ 内嵌 mihomo —— **spike 已通过**

| 指标 | 实测 |
| --- | --- |
| 库方式启动 | 内部 apply 8–12ms；spawn→LISTEN 14–22ms；RSS 27.7MB |
| 端口→出口 | 20001(url-test 组 HK)/20002(JP)/20003(US) 全部正确；SOCKS5 与 HTTP 同端口都能出 |
| 热重载 | listener 增删 **2–4ms**；换节点服务器 ~390ms 且出口 IP 立即切换 |
| 优雅停止 | `Shutdown` 1.5ms，端口立即释放 |
| 单文件体积 | Windows x64 **36.6MiB**（lean：`no_tailscale,no_zerotier,no_easytier`，CGO_ENABLED=0）；darwin arm64 **33.7MiB**；默认全特性 44.6MiB；+gvisor 53MiB（gvisor 仅 +2.8MiB，我们不用 TUN，裁掉） |
| 加 Wails UI 后预估 | 单 exe **42–48MB**（前端资源内嵌） |

> 备选方案 B（Tauri + sidecar）放弃：双工具链、多一个常驻子进程、体积无优势。

### 2.3 体积策略

- Go 构建：`-ldflags="-s -w" -trimpath`，tags `no_tailscale,no_zerotier,no_easytier`，`CGO_ENABLED=0`。
- 前端：Vite + 原生 TS/CSS（不上 React 全家桶，省几 MB）。
- 不打包 geoip/geosite 大库；Country.mmdb ~5MB 可选内置（也可首次启动下载）。
- 其他内核**不进包**（D8）：sing-box/xray 检测到需要时再下载。
- （可选）UPX 压缩可到 ~15MB，但 Windows Defender 误报风险高，默认不开。

---

## 3. 架构（单主进程 + 可选子内核）

```
┌──────────────────────────────────────────────────────────────┐
│ UI：WebView（Vite + TS）                                       │
│  端口页 · 订阅页 · 设置页 · 日志页 · 托盘                       │
└──────────────┬───────────────────────────────────────────────┘
               │ Wails binding（Go ⇄ JS）
┌──────────────▼───────────────────────────────────────────────┐
│ 主进程（Go）                                                  │
│  SubFetcher → Parser → NodeStore → GeoMapper → PortPlanner     │
│       ↓                                                       │
│  KernelRouter（按协议选内核：内置 mihomo / 下载的 sing-box…）  │
│       ├── mihomo（内嵌，hub.ApplyConfig，覆盖 97%+）           │
│       └── sing-box（可选 sidecar，仅不支持的协议节点用）        │
│       ↓                                                       │
│  ExitProbe（端口出口实测）· Tray · SQLite · 日志               │
└──────────────────────────────────────────────────────────────┘
```

**为什么默认 mihomo 内嵌**：单进程、无 sidecar、启动 14–22ms、退出即释放、包体只比空壳大 ~34MB。
**为什么保留可下载其他内核**：mihomo 缺 naive/旧 xtls 等极少数协议；某些协议 sing-box 实现更稳；用户想换内核时不必等新版本。

### 3.1 多内核管理（KernelRegistry）

```go
type Kernel struct {
  ID        string   // "mihomo" | "sing-box" | "xray"
  Builtin   bool     // mihomo=true，其余=false
  Download  *DownloadSpec // URL(按平台) + sha256 + 版本
  Protocols map[string]bool // 该内核能处理的协议
}
```

- **路由**：解析出节点后按 `protocol` 查表选内核；同一端口表全局分配，内核各绑自己的端口，互不冲突。
- **按需下载**：出现不支持的节点 → 端口页该行显示「需要 sing-box（约 30MB）→ 下载」；下载到 AppData，校验 sha256，sidecar 启动。
- **自动切换**：设置里可「优先内核」= mihomo / sing-box；切换后重新生成两份配置并热重载。
- **失败兜底**：下载失败可手动导入内核文件（GitHub 在国内可能慢/被墙，提供镜像 URL 设置）。
- **GPL-3.0**：内嵌 mihomo → 整个 App 以 GPL-3.0 开源（正好满足 D7 公开仓库）。

---

## 4. 订阅层

**格式（自动嗅探）**：① base64 整包（你的测试订阅即此）；② 明文分享链接（vless/vmess/ss/ssr/trojan/hysteria2/tuic/anytls/socks/http/wireguard）；③ Clash YAML（含 `proxy-providers` 展开）；④ sing-box JSON；⑤ 混合。

**拉取**：UA 默认 `v2rayN/6.42`（可配）；15s 超时 + 2 次指数退避；解析 `subscription-userinfo`（流量/到期）；失败保留快照；默认 6h 刷新（可 1/6/12/24h/手动）；多订阅合并 + `[订阅名]` 前缀 + `协议+服务器+端口+凭据` 指纹去重。

**测试订阅实测**：110 节点全 vless、`tcp + security=none`、端口 1234；17 国（香港 66 / 美国 12 / 日本 5 / 新加坡 4 / 台湾 4 / 德国 3 / 泰国·印尼·马来·越南·韩国各 2 / 印度·澳洲·英国·法国·俄罗斯·巴西各 1）。⚠️ 共用同一 UUID 且无加密，仅适合测试。

---

## 5. 国家识别

1. 节点名关键字（中/英/日/韩 + 国旗 emoji + 二字码；`沪日/深港` 等中转名单独映射），200+ 词典；
2. 离线 `Country.mmdb` GeoIP 兜底（域名先 DoH 解析）；
3. **出口实测修正**（D3）：`ipinfo.io` + `cloudflare.com/cdn-cgi/trace` 双源，标记国家≠实测国家时黄色告警。

---

## 6. 端口规划（核心）

### 6.1 稳定映射

```
SQLite: node_ports(node_id PK, port, country_code, name, assigned_at, last_seen, enabled)
1. 节点首次出现 → 从 basePort 向上取第一个空闲口，写入并锁定
2. 订阅刷新：node_id 命中 → 端口不变（改名也不变）；新节点 → max(port)+1
3. 节点消失 → 保留映射 30 天（预留），回归则用原端口；超期回收
4. 手动改端口 → 冲突检查 → 交换/顺延
```
效果：`20001` 永远是"香港线路7"，订阅换序/改名/换协议都不漂移。

### 6.2 端口区间（PoC + 内核报告实测教训）

- **禁用 49152–65535**（macOS/Windows 临时端口段；PoC 实测 adb 占 50105 → mihomo `FATAL bind`）。
- **默认 `basePort=20000`**，可用 **20000–48000**（设置页可改；20000 起在 macOS/Windows/Linux 都不在临时端口段）。
- mihomo `listeners[].port` 是**单值**（`ports` 范围会让整段共用一个 proxy，**不能**一端口一节点）→ App 生成 N 条 listener，`port = base + i`；冲突时**整段后移**，保持端口连续便于记忆。
- 启动前逐端口 `bind` 预检（记录占用 PID）；Windows 额外读 `netsh int ipv4 show excludedportrange tcp`。
- ⚠️ **mihomo 绑定失败不退出进程**：只打 `level=error "Listener node-3 listen err: bind: address already in use"`，其余端口照常 LISTEN → **apply 后必须 probe 实绑端口 + 订阅错误日志**，不能以"进程活着"判定就绪。
- `mixed-port: 0`、`allow-lan: false`、`bind-address: 127.0.0.1`；启动内核前调高 `RLIMIT_NOFILE`。

### 6.3 生成的 mihomo 配置

```yaml
mixed-port: 0
allow-lan: false
bind-address: 127.0.0.1
mode: rule
ipv6: false
log-level: warning
dns: {enable: true, enhanced-mode: fake-ip, fake-ip-range: 198.18.0.1/16,
      nameserver: ["https://doh.pub/dns-query"]}
proxies:
  - {name: "HK-192.0.2.105", type: vless, server: 192.0.2.105, port: 1234,
     uuid: xxx, tls: false, network: tcp, udp: true, skip-cert-verify: true}
proxy-groups:                      # 可选：组模式支持故障自动切换
  - {name: "GRP-HK", type: url-test, url: "http://www.gstatic.com/generate_204",
     interval: 300, tolerance: 50, proxies: ["HK-...", "HK-..."]}
listeners:
  - {name: "node-20001", type: mixed, listen: 127.0.0.1, port: 20001,
     proxy: "HK-192.0.2.105", udp: true}
  - {name: "node-20002", type: mixed, listen: 127.0.0.1, port: 20002,
     proxy: "GRP-HK", udp: true}
rules:
  - {type: match, proxy: DIRECT}
```

### 6.4 故障处理

| 场景 | 行为 |
| --- | --- |
| 端口被占 | 预检 → 整段后移 + 标红；`ApplyConfig` 静默失败 → **apply 后主动 probe 端口 + 抓 error 日志 + 失败重试**（spike 实测的坑） |
| mihomo 只打日志不退出 | 启动后逐端口核对实绑状态，失败节点置灰；UI 显示实际端口 |
| 节点失效 | 出口实测失败 → 标红；组模式自动切同国节点 |
| 内核 panic | 全局 recover + 重新 apply 上一份配置；UI 提示 |
| 订阅刷新失败 | 保留快照 + 黄条提示，服务不中断 |
| 大量端口 fd | 启动前 `setrlimit(NOFILE)` 提高上限（spike/内核报告提示） |

---

## 7. GUI

```
┌────────────────────────────────────────────────────────────────────┐
│ ● 运行中  110 个出口  ↑1.2MB/s ↓18.4MB/s        [停止]  [刷新订阅] │
├────────────────────────────────────────────────────────────────────┤
│ 搜索[      ] 国家[全部▾] 复制格式[socks5://127.0.0.1:port ▾] [复制] │
├────────────────────────────────────────────────────────────────────┤
│ 20001  🇭🇰 香港线路7   vless  出口 203.0.113.25   392ms  ● [复制] │
│ 20002  🇯🇵 日本线路1   vless  出口 161.248.113.38 432ms  ● [复制] │
│ 20003  🇸🇬 新加坡线路3 vless  出口 154.18.180.76  695ms  ● [复制] │
└────────────────────────────────────────────────────────────────────┘
```

- 列：端口（可改）| 国旗+国家 | 节点名 | 协议 | **实测出口 IP** | 延迟 | 状态 | 复制
- 批量复制：`socks5://127.0.0.1:20001` / `127.0.0.1:20001` / `端口,国家,出口IP` CSV / JSON
- 订阅页、设置页（起始端口/刷新间隔/实测间隔/DNS/自启/托盘/优先内核）、日志页、托盘
- 首启：粘贴订阅 → 自动解析 → "110 节点 / 17 国家" → 【生成端口并启动】

---

## 8. 数据与安全

- SQLite（`modernc.org/sqlite`，纯 Go 免 CGO）；表：`subscriptions` / `nodes` / `node_ports` / `settings` / `probe_history`。
- 只绑 127.0.0.1；内嵌内核对前端无控制端口暴露；订阅 URL 脱敏；无遥测；出口探测可关。

---

## 9. 构建与交付

| 项 | 做法 |
| --- | --- |
| 仓库 | **GitHub 公开** `moneyfly006/multiport-socks`，GPL-3.0 |
| macOS | 本机 `wails build`（arm64）→ .app + zip，自用 |
| Windows | GitHub Actions `windows-latest` → 免安装 zip artifact（`CGO_ENABLED=0` 交叉编译已验证） |
| 首次启动 | 端口段自检、内核启动失败明确提示 |

### 9.1 许可证合规（已核对 LICENSE 原文）

| 内核 | License |
| --- | --- |
| mihomo v1.19.34 | **GPL-3.0**（GitHub API 标的 MIT 是错误元数据） |
| sing-box v1.14.7 | GPL-3.0 |
| Xray v26.11.9 | MPL-2.0 |

- **本项目路线：内嵌 mihomo → 整个 App 按 GPL-3.0 发布**（Go import 属链接，构成组合作品）。已通过 D7 公开仓库满足源码提供义务。
- 必须随安装包提供：`LICENSE`（GPL-3.0 全文）、mihomo 版权声明、本项目源码获取地址；「关于」页展示。
- **禁止**：闭源分发、把 mihomo 当 MIT、上架 Mac App Store（GPL 与 Apple 条款冲突）。
- 将来若想闭源/进一步缩包：切换「运行时从官方 Releases 下载 mihomo 二进制 + SHA256 校验 + 独立进程 + REST 通信」路线（GPL §5 独立程序聚合），安装包不含 GPL 代码。该模式列为 P6 可选构建，不影响当前方案。
- 其余内核（sing-box GPL-3.0 / Xray MPL-2.0）一律按"官方未修改二进制 + 独立进程"引入，不做内嵌。

---

## 10. 风险

| 风险 | 对策 |
| --- | --- |
| `ApplyConfig` 不返回 error、静默失败 | apply 后 probe 端口 + 订阅日志 + 重试换口 |
| GPL-3.0 传染 | 整个 App GPL-3.0 + 公开仓库 + 随包 GPL 文本/版权声明；App Store 禁用 |
| fd 上限 | 启动前 setrlimit |
| 机场虚标 | 出口实测 + 告警 |
| 端口冲突 | 20000–48000 安全段 + 预检 + 整段后移 + 启动后核对 |
| mihomo 缺协议 | 按需下载 sing-box（D8） |
| Windows Defender 误报（小概率） | 不签名、不加壳；必要时加排除说明 |

---

## 11. 里程碑

| 阶段 | 内容 | 验收 | 预估 |
| --- | --- | --- | --- |
| M0 | Wails 工程 + 内嵌 mihomo + 单端口闭环 | `curl -x socks5h://127.0.0.1:20001 ipinfo` 出节点 IP | 0.5–1 天 |
| M1 | 订阅 + 解析 + 节点库 | 测试订阅 110 节点全入库、国家正确 | 1–2 天 |
| M2 | 端口映射 + 配置生成 + 热重载 | 110 端口全 LISTEN，出口 110/110 匹配 | 1–2 天 |
| M3 | GUI 主流程 + 出口实测 | 日常可用 | 2–3 天 |
| M4 | 稳定性（刷新/冲突/托盘/日志） | 挂机 24h，端口不漂 | 1–2 天 |
| M5 | GitHub Actions Windows 构建 + README | 产物可下载可跑 | 0.5–1 天 |
| M6 | 可选内核按需下载（sing-box） | 缺协议节点提示下载并可用 | 1–2 天 |

---

## 12. 任务列表

**P0 地基**
- T01 创建公开仓库 + GPL-3.0 + README + 本设计文档（进行中）
- T02 Wails v2 工程骨架 + Vite/TS 前端 + 构建脚本
- T03 内嵌 mihomo（`hub.ApplyConfig`）+ KernelCtl 接口 + 版本锁定 v1.19.34
- T04 单端口闭环（20001 → 节点 → curl 出对应 IP）

**P1 订阅与解析**
- T05 SubFetcher（UA/重试/userinfo/快照/多订阅）
- T06 Parser 嗅探框架（base64/明文/YAML/JSON）
- T07 vless/vmess/trojan（ws/grpc/h2/reality/xtls 参数）
- T08 ss/ssr/hysteria2/tuic/anytls/socks/http/wireguard
- T09 Clash YAML（proxies + providers）
- T10 sing-box JSON
- T11 去重 + 合并 + 前缀
- T12 解析单测（110 节点 + 6 格式 fixture）

**P2 节点与端口**
- T13 国家词典（200+）+ 国旗/二字码
- T14 Country.mmdb + GeoIP 兜底
- T15 **PortPlanner**（node↔port 持久化、30 天预留、手动改口、冲突顺延）
- T16 ConfigGen（proxies + listeners + url-test 组 + dns）
- T17 apply 后 probe/日志校验 + 失败回滚 + 换口重试
- T18 端口 20000–48000 段 + bind 预检 + Windows 保留段排除 + setrlimit

**P3 GUI**
- T19 端口页（表格/筛选/搜索/复制/状态）
- T20 订阅页
- T21 设置页
- T22 复制格式矩阵
- T23 出口实测 + 虚标告警（双源）
- T24 日志页 + 诊断包
- T25 托盘 + 单实例 + 流量统计

**P4 稳定性**
- T26 定时刷新 + 快照回退 + stale 预留
- T27 热重载（listener 集不变只换 proxies）
- T28 内核异常状态机 + panic recover
- T29 日志轮转 + 配置原子写

**P5 交付**
- T30 GitHub Actions windows-latest 构建 → artifact
- T31 macOS 构建脚本
- T32 README（指纹浏览器示例、端口表导出）
- T33 端到端验收（110 端口逐一 curl 校验国家）

**P6 可选内核**
- T34 KernelRegistry + 协议→内核路由
- T35 sing-box 按需下载/校验/导入 + sidecar 管理
- T36 优先内核切换 + 镜像源设置
