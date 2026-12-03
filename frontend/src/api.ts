import {
  emptyState,
  emptyUpdateStatus,
  type AppState,
  type PortView,
  type Settings,
  type Subscription,
  type UpdateCheckResult,
  type UpdateStatus,
} from './types'

// 批量导入的返回契约（与 Go 端 AddNodes 保持一致）。
export interface ImportResult {
  imported: number
  skipped: number
  failed: number
  errors: string[]
}

export interface GoApp {
  GetState(): Promise<AppState>
  Start(): Promise<void>
  Stop(): Promise<void>
  Refresh(): Promise<void>
  ProbeAll(): Promise<void>
  AddSubscription(name: string, url: string, ua: string): Promise<void>
  AddNode(link: string): Promise<void>
  AddNodes(text: string): Promise<ImportResult>
  DeleteNode(nodeId: string): Promise<void>
  DeleteNodes(nodeIds: string[]): Promise<void>
  ClearHiddenNodes(): Promise<void>
  GetManualNodeIDs(): Promise<string[]>
  DeleteSubscription(id: string): Promise<void>
  UpdateSubscription(sub: Subscription): Promise<void>
  UpdateSettings(s: Settings): Promise<void>
  GetLogs(): Promise<string[]>
  OpenDataDir(): Promise<void>
  GetAppVersion(): Promise<string>
  CheckUpdate(): Promise<UpdateCheckResult>
  StartUpdate(): Promise<void>
  UpdateStatus(): Promise<UpdateStatus>
  CancelUpdate(): Promise<void>
  UninstallData(): Promise<string[]>
  QuitApp(): Promise<void>
}

declare global {
  interface Window {
    go?: { main?: { App?: GoApp } }
  }
}

const countries: Array<[string, string, string]> = [
  ['香港', 'HK', '🇭🇰'], ['日本', 'JP', '🇯🇵'], ['美国', 'US', '🇺🇸'], ['新加坡', 'SG', '🇸🇬'],
  ['台湾', 'TW', '🇹🇼'], ['韩国', 'KR', '🇰🇷'], ['德国', 'DE', '🇩🇪'], ['英国', 'GB', '🇬🇧'],
  ['法国', 'FR', '🇫🇷'], ['俄罗斯', 'RU', '🇷🇺'], ['泰国', 'TH', '🇹🇭'], ['印尼', 'ID', '🇮🇩'],
  ['马来西亚', 'MY', '🇲🇾'], ['越南', 'VN', '🇻🇳'], ['印度', 'IN', '🇮🇳'], ['澳大利亚', 'AU', '🇦🇺'],
  ['巴西', 'BR', '🇧🇷'],
]

// 前端 mock 也接受与 Go 后端一致的一批协议前缀。
const nodeSchemes = /^(vless|vmess|ss|ssr|trojan|trojan-go|hysteria|hy|hysteria2|hy2|tuic|anytls|socks|socks5|socks5h|http|https|wireguard|ssh|snell):\/\//i
const groupOutboundTypes = new Set(['direct', 'block', 'dns', 'selector', 'urltest', 'load-balance'])

function linkProtocol(link: string): string {
  const separator = link.indexOf('://')
  const scheme = separator > 0 ? link.slice(0, separator).toLowerCase() : 'node'
  if (scheme === 'hy2') return 'hysteria2'
  if (scheme === 'hy') return 'hysteria'
  if (scheme === 'trojan-go') return 'trojan'
  if (scheme === 'socks5' || scheme === 'socks5h') return 'socks'
  return scheme
}

function linkName(link: string, fallbackIndex: number): string {
  const hash = link.indexOf('#')
  if (hash >= 0) {
    const raw = link.slice(hash + 1).trim()
    if (raw) {
      try {
        return decodeURIComponent(raw) || raw
      } catch {
        return raw
      }
    }
  }
  return `${linkProtocol(link)} 节点 ${fallbackIndex}`
}

// 整段 base64 订阅：去空白后尝试解码，成功且不是二进制噪声才采用。
function decodeBase64Text(text: string): string | null {
  const compact = text.replace(/\s+/g, '')
  if (compact.length < 8 || !/^[A-Za-z0-9+/=_-]+$/.test(compact)) return null
  const normalized = compact.replace(/-/g, '+').replace(/_/g, '/')
  const padded = normalized + '='.repeat((4 - (normalized.length % 4)) % 4)
  try {
    const decoded = atob(padded)
    return /[\u0000-\u0008\u000b\u000c\u000e-\u001f]/.test(decoded) ? null : decoded
  } catch {
    return null
  }
}

// Clash YAML 没有内置解析器：只在 proxies: 段里按 `- name:` / `- {name: …}` 粗略提取。
function clashEntries(yaml: string): Array<{ name: string; protocol: string }> {
  const entries: Array<{ name: string; protocol: string }> = []
  let inProxies = false
  for (const line of yaml.split(/\r?\n/)) {
    if (/^\s*proxies\s*:/.test(line)) {
      inProxies = true
      continue
    }
    if (!inProxies) continue
    if (/^[A-Za-z][\w-]*\s*:/.test(line)) break
    if (!/^\s*-\s+/.test(line)) continue
    const name = line.match(/name\s*:\s*["']?([^"'#,}]+)/)
    if (!name) continue
    const type = line.match(/type\s*:\s*["']?([A-Za-z0-9]+)/)
    entries.push({ name: name[1].trim(), protocol: (type ? type[1] : 'clash').toLowerCase() })
  }
  return entries
}

// sing-box JSON（outbounds）与 Clash JSON（proxies）共用一套提取逻辑。
function jsonEntries(value: unknown): Array<{ name: string; protocol: string }> {
  const entries: Array<{ name: string; protocol: string }> = []
  const root = Array.isArray(value) ? { outbounds: value } : (value as Record<string, unknown> | null)
  if (!root || typeof root !== 'object') return entries
  const collect = (list: unknown, nameKeys: string[]) => {
    if (!Array.isArray(list)) return
    for (const raw of list) {
      if (!raw || typeof raw !== 'object') continue
      const item = raw as Record<string, unknown>
      const protocol = String(item.type || '').toLowerCase()
      if (!protocol || groupOutboundTypes.has(protocol)) continue
      let name = ''
      for (const key of nameKeys) {
        const candidate = item[key]
        if (typeof candidate === 'string' && candidate) {
          name = candidate
          break
        }
      }
      entries.push({ name: name || `${protocol} 节点`, protocol })
    }
  }
  collect(root.outbounds, ['tag', 'name'])
  if (!Array.isArray(root.outbounds)) collect(root.proxies, ['name', 'tag'])
  return entries
}

function mockPorts(count = 110): PortView[] {
  return Array.from({ length: count }, (_, i) => {
    const [country, countryCode, flag] = countries[i % countries.length]
    const failed = i % 19 === 0
    const offline = !failed && i % 13 === 0
    const online = !failed && !offline
    return {
      port: 20000 + i,
      nodeId: `node-${String(i + 1).padStart(3, '0')}`,
      name: i % 16 === 0
        ? `ExampleVPN-${country}超长线路名称-企业专线-${(i % 12) + 1}`
        : `ExampleVPN-${country}线路${(i % 12) + 1}`,
      country,
      countryCode,
      flag,
      protocol: i % 11 === 0 ? 'trojan' : 'vless',
      server: `192.0.2.${(i % 250) + 1}`,
      exitIp: online ? `23.${40 + (i % 200)}.${i % 250}.${(i * 7) % 250}` : '',
      exitCountry: online ? (i % 17 === 0 ? 'JP' : countryCode) : '',
      latencyMs: online ? 80 + (i % 40) * 12 : 0,
      state: failed ? 'error' : offline ? 'offline' : 'online',
      err: failed ? 'ipinfo: timeout; cloudflare: EOF' : undefined,
    }
  })
}

function mockSubscriptions(now: number): Subscription[] {
  return [
    {
      id: 'sub-main', name: '主力机场', url: 'https://nodes.example.com/api/v1/client/subscribe?token=0123456789abcdef0123456789abcdef',
      ua: '', lastFetch: now - 120, lastStatus: 'ok',
      userInfo: 'upload=123456789; download=987654321; total=107374182400; expire=1893456000', intervalHours: 6, nodeCount: 84,
    },
    {
      id: 'sub-backup', name: '备用线路', url: 'https://backup.example.net/subscription/ee29cf41f5d84d2aa9679bbde23fe821',
      ua: 'v2rayN/6.42', lastFetch: now - 3600, lastStatus: 'ok',
      userInfo: 'upload=34567890; download=4567890123; total=53687091200; expire=1861920000', intervalHours: 12, nodeCount: 22,
    },
    {
      id: 'sub-lab', name: '测试节点', url: 'https://lab.example.org/link/2e6441454bd84784a17cccb06a5ab178',
      ua: '', lastFetch: now - 7200, lastStatus: 'error: HTTP 503', userInfo: '', intervalHours: 24, nodeCount: 4,
    },
  ]
}

function makeMock(): GoApp {
  const now = Math.floor(Date.now() / 1000)
  const params = new URLSearchParams(location.search)
  const empty = params.get('empty') === '1'
  // 测试用：?noupdate=1 关闭 mock 的“发现新版本”弹窗，避免遮挡页面交互。
  const noUpdate = params.get('noupdate') === '1'
  const rows = Math.max(0, Math.min(2000, Number(new URLSearchParams(location.search).get('rows') || '110') || 110))
  const initialPorts = empty ? [] : mockPorts(rows)
  const manualNodeIDs = new Set<string>()
  const logs: string[] = [
    '20:20:01  应用启动，数据目录已就绪',
    '20:20:02  已加载 3 个订阅，合并去重后 110 个节点',
    '20:20:02  端口映射已恢复：110 个固定端口',
    '20:20:03  mock 模式：未连接 Go 后端',
  ]
  const state: AppState = {
    ...emptyState(),
    running: !empty,
    kernelVersion: 'mihomo v1.19.34 · mock',
    ports: initialPorts,
    nodeCount: initialPorts.length,
    countryCount: initialPorts.length ? 17 : 0,
    portCount: initialPorts.length,
    probeAt: initialPorts.length ? now - 60 : 0,
    subscriptions: empty ? [] : mockSubscriptions(now),
  }

  const log = (line: string) => {
    const stamp = new Date().toTimeString().slice(0, 8)
    logs.push(`${stamp}  ${line}`)
    if (logs.length > 300) logs.shift()
  }
  const delay = (ms: number) => new Promise<void>((resolve) => window.setTimeout(resolve, ms))

  // mock 自动更新：检查固定返回 0.2.1，下载用定时器模拟进度。
  const mockAppVersion = '0.3.5'
  const mockUpdate = emptyUpdateStatus()
  const mockRelease: UpdateCheckResult = {
    current: mockAppVersion,
    latest: '0.2.1',
    hasUpdate: !noUpdate,
    url: 'https://github.com/moneyfly006/multiport-socks/releases/latest',
    notes: 'mock 模式：演示自动更新流程（不会真的下载/替换程序）。',
    publishedAt: new Date().toISOString(),
    assets: [
      { name: 'multiport-socks-macos-arm64.zip', url: 'https://example.com/mock.zip', size: 18 * 1024 * 1024, contentType: 'application/zip' },
    ],
    checkedAt: Math.floor(Date.now() / 1000),
  }
  let mockUpdateTimer = 0
  const stopMockUpdateTimer = () => {
    if (mockUpdateTimer) window.clearInterval(mockUpdateTimer)
    mockUpdateTimer = 0
  }

  const seenLinks = new Set<string>()
  let nodeSeq = 0

  const recount = () => {
    state.nodeCount = state.ports.length
    state.portCount = state.ports.length
    state.countryCount = new Set(state.ports.map((p) => p.countryCode)).size
  }

  const nextPort = () => {
    const used = state.ports.map((port) => port.port)
    return used.length ? Math.max(...used) + 1 : state.settings.basePort || 20000
  }

  const addManualNode = (name: string, protocol: string) => {
    const index = nodeSeq++
    const [country, countryCode, flag] = countries[index % countries.length]
    const node: PortView = {
      port: nextPort(),
      nodeId: `manual-${Date.now()}-${index}`,
      name: name || `${protocol} 节点 ${index + 1}`,
      country,
      countryCode,
      flag,
      protocol,
      server: '',
      exitIp: '',
      exitCountry: '',
      latencyMs: 0,
      state: 'offline',
    }
    manualNodeIDs.add(node.nodeId)
    state.ports.push(node)
    return node
  }

  // 与 Go 端 AddNodes 对齐的 mock：分享链接按行解析，订阅整段/base64/Clash/sing-box 兜底。
  const importText = (text: string): ImportResult => {
    const result: ImportResult = { imported: 0, skipped: 0, failed: 0, errors: [] }
    const fail = (line: number, reason: string) => {
      result.failed++
      if (result.errors.length < 20) result.errors.push(line > 0 ? `第 ${line} 行: ${reason}` : reason)
    }
    const importEntry = (key: string, name: string, protocol: string) => {
      if (seenLinks.has(key)) {
        result.skipped++
        return
      }
      seenLinks.add(key)
      addManualNode(name, protocol)
      result.imported++
    }
    const importShareLinks = (body: string) => {
      body.split(/\r?\n/).forEach((line, index) => {
        const value = line.trim()
        if (!value || value.startsWith('#')) return
        if (nodeSchemes.test(value)) {
          importEntry(value, linkName(value, result.imported + result.skipped + 1), linkProtocol(value))
          return
        }
        fail(index + 1, '无法识别的格式，需要 vless:// vmess:// ss:// ssr:// trojan:// trojan-go:// hysteria:// hysteria2:// tuic:// anytls:// ssh:// snell:// 等分享链接')
      })
    }

    const raw = String(text ?? '').trim()
    if (!raw) throw new Error('请粘贴至少一个节点链接或订阅内容')

    if (raw.startsWith('{') || raw.startsWith('[')) {
      let parsed: unknown
      try {
        parsed = JSON.parse(raw)
      } catch (err) {
        fail(0, `JSON 解析失败：${err instanceof Error ? err.message : String(err)}`)
        recount()
        log(`批量导入：成功 ${result.imported} / 跳过 ${result.skipped} / 失败 ${result.failed}`)
        return result
      }
      const entries = jsonEntries(parsed)
      if (!entries.length) fail(0, 'JSON 里没有解析到可用节点（支持 sing-box outbounds 与 Clash proxies）')
      for (const entry of entries) importEntry(`config:${entry.protocol}:${entry.name}`, entry.name, entry.protocol)
    } else if (/^\s*proxies\s*:/m.test(raw)) {
      const entries = clashEntries(raw)
      if (!entries.length) fail(0, 'Clash 配置的 proxies 段里没有解析到节点')
      for (const entry of entries) importEntry(`config:${entry.protocol}:${entry.name}`, entry.name, entry.protocol)
    } else if (!raw.includes('://')) {
      const decoded = decodeBase64Text(raw)
      importShareLinks(decoded && decoded.includes('://') ? decoded : raw)
    } else {
      importShareLinks(raw)
    }

    recount()
    log(`批量导入：成功 ${result.imported} / 跳过 ${result.skipped} / 失败 ${result.failed}`)
    return result
  }

  return {
    async GetState() {
      return JSON.parse(JSON.stringify(state)) as AppState
    },
    async Start() {
      await delay(300)
      if (!state.ports.length) throw new Error('还没有节点：请先添加订阅并刷新')
      state.running = true
      log(`内核已启动，监听 ${state.ports.length} 个 mixed 端口`)
    },
    async Stop() {
      await delay(180)
      state.running = false
      log('内核已停止，端口已全部释放')
    },
    async Refresh() {
      await delay(450)
      if (!state.subscriptions.length) throw new Error('还没有订阅：请先添加订阅地址')
      const refreshed = Math.floor(Date.now() / 1000)
      const manualPorts = state.ports.filter((port) => manualNodeIDs.has(port.nodeId))
      state.ports = [...mockPorts(), ...manualPorts]
      state.nodeCount = state.ports.length
      state.portCount = state.ports.length
      state.countryCount = countries.length
      state.subscriptions = state.subscriptions.map((sub, index) => ({
        ...sub,
        lastFetch: refreshed,
        lastStatus: 'ok',
        nodeCount: index === 0 ? 84 : index === 1 ? 22 : 4,
      }))
      log('订阅刷新完成：110 个节点 / 17 个国家，端口映射未漂移')
    },
    async ProbeAll() {
      if (!state.running) throw new Error('请先启动内核再做出口实测')
      state.probing = true
      log('开始出口实测（8 路并发）')
      window.setTimeout(() => {
        state.probing = false
        state.probeAt = Math.floor(Date.now() / 1000)
        log('出口实测完成：99 在线 / 5 离线 / 6 失败')
      }, 1800)
    },
    async AddSubscription(name, url, ua) {
      await delay(180)
      if (!/^https?:\/\//i.test(url)) throw new Error('订阅 URL 必须以 http:// 或 https:// 开头')
      const sub: Subscription = {
        id: `sub-${Date.now()}`,
        name: name || `订阅${state.subscriptions.length + 1}`,
        url,
        ua,
        lastFetch: 0,
        lastStatus: '',
        userInfo: '',
        intervalHours: state.settings.refreshHours,
        nodeCount: 0,
      }
      state.subscriptions.push(sub)
      log(`已添加订阅 [${sub.name}]`)
    },
    async AddNode(link) {
      await delay(180)
      const value = String(link ?? '').trim()
      if (!nodeSchemes.test(value)) {
        throw new Error('不支持的节点链接：支持 vless/vmess/ss/ssr/trojan/trojan-go/hysteria/hysteria2/tuic/anytls/ssh/snell/socks/http/wireguard')
      }
      importText(value)
    },
    async AddNodes(text) {
      await delay(240)
      return importText(text)
    },
    async GetManualNodeIDs() {
      await delay(30)
      return [...manualNodeIDs]
    },
    async DeleteNodes(nodeIds: string[]) {
      await delay(150)
      const set = new Set(nodeIds)
      state.ports = state.ports.filter((p) => !set.has(p.nodeId))
      state.nodeCount = state.ports.length
      state.portCount = state.ports.length
      recount()
      log(`已删除 ${nodeIds.length} 个节点（mock）`)
    },
    async ClearHiddenNodes() {
      await delay(200)
      state.hiddenCount = 0
      log('已恢复隐藏节点（mock）')
    },
    async DeleteNode(nodeId) {
      await delay(120)
      if (!manualNodeIDs.delete(nodeId)) throw new Error('手动节点不存在或已删除')
      state.ports = state.ports.filter((port) => port.nodeId !== nodeId)
      state.nodeCount = state.ports.length
      state.portCount = state.ports.length
      state.countryCount = new Set(state.ports.map((p) => p.countryCode)).size
      log(`已删除手动节点 ${nodeId}`)
    },
    async DeleteSubscription(id) {
      await delay(120)
      state.subscriptions = state.subscriptions.filter((s) => s.id !== id)
      log(`已删除订阅 ${id}`)
    },
    async UpdateSettings(s) {
      await delay(150)
      state.settings = { ...s }
      log(`设置已保存：起始端口 ${s.basePort}`)
    },
    async GetLogs() {
      return [...logs]
    },
    async OpenDataDir() {
      log('打开数据目录（mock）')
    },
    async GetAppVersion() {
      return mockAppVersion
    },
    async CheckUpdate() {
      await delay(500)
      const result: UpdateCheckResult = {
        ...mockRelease,
        current: mockAppVersion,
        checkedAt: Math.floor(Date.now() / 1000),
      }
      if (!result.hasUpdate) {
        mockUpdate.state = 'latest'
        mockUpdate.check = result
        mockUpdate.message = `当前已是最新版本 v${mockAppVersion}`
        return result
      }
      mockUpdate.state = 'available'
      mockUpdate.check = result
      mockUpdate.message = `发现新版本 v${result.latest}（当前 v${mockAppVersion}）`
      mockUpdate.updatedAt = Math.floor(Date.now() / 1000)
      log(`检查更新（mock）：发现 v${result.latest}`)
      return result
    },
    async StartUpdate() {
      if (mockUpdate.state !== 'available' && mockUpdate.state !== 'cancelled' && mockUpdate.state !== 'error') {
        throw new Error('没有可用的更新，请先检查更新')
      }
      stopMockUpdateTimer()
      const asset = mockRelease.assets[0]
      mockUpdate.state = 'downloading'
      mockUpdate.progress = 0
      mockUpdate.downloaded = 0
      mockUpdate.total = asset.size
      mockUpdate.message = `正在下载 ${asset.name}（mock）`
      mockUpdate.updatedAt = Math.floor(Date.now() / 1000)
      mockUpdateTimer = window.setInterval(() => {
        mockUpdate.downloaded = Math.min(mockUpdate.total, mockUpdate.downloaded + mockUpdate.total / 12)
        mockUpdate.progress = Math.round((mockUpdate.downloaded / mockUpdate.total) * 1000) / 10
        mockUpdate.message = `正在下载 ${asset.name}（mock ${mockUpdate.progress.toFixed(0)}%）`
        if (mockUpdate.downloaded >= mockUpdate.total) {
          stopMockUpdateTimer()
          mockUpdate.state = 'installing'
          mockUpdate.progress = 100
          mockUpdate.message = '下载完成，正在安装更新（mock）…'
          window.setTimeout(() => {
            mockUpdate.state = 'done'
            mockUpdate.message = '更新完成，应用将自动重启（mock）'
            log('自动更新完成（mock），重启后生效')
          }, 900)
        }
      }, 250)
      log('开始下载更新（mock）')
    },
    async UpdateStatus() {
      return JSON.parse(JSON.stringify(mockUpdate)) as UpdateStatus
    },
    async CancelUpdate() {
      if (mockUpdate.state !== 'downloading' && mockUpdate.state !== 'installing') {
        throw new Error('当前没有正在进行的更新')
      }
      stopMockUpdateTimer()
      mockUpdate.state = 'cancelled'
      mockUpdate.message = '更新已取消（mock）'
      mockUpdate.updatedAt = Math.floor(Date.now() / 1000)
      log('已取消更新（mock）')
    },
    async QuitApp() {
      log('退出应用（mock）：真实环境会立即退出进程')
    },
    async UpdateSubscription(sub: Subscription) {
      await delay(200)
      const index = state.subscriptions.findIndex((item) => item.id === sub.id)
      if (index < 0) throw new Error('订阅不存在')
      state.subscriptions[index] = { ...state.subscriptions[index], ...sub }
      log(`已更新订阅「${sub.name}」（mock）`)
    },
    async UninstallData() {
      await delay(300)
      stopMockUpdateTimer()
      state.ports = []
      state.subscriptions = []
      state.nodeCount = 0
      state.portCount = 0
      state.countryCount = 0
      state.probing = false
      state.probeAt = 0
      state.settings = { ...state.settings, basePort: 20000 }
      manualNodeIDs.clear()
      seenLinks.clear()
      log('本地数据已清除（mock）：订阅、节点、端口映射已重置')
      return ['/mock/MultiPortSOCKS', '/mock/mps-update-mock']
    },
  }
}

export const isMock = !window.go?.main?.App
// 截图/演示用：?badge=0 隐藏 MOCK 角标（不影响 mock 行为）。
export const showMockBadge = isMock && new URLSearchParams(location.search).get('badge') !== '0'
export const api: GoApp = window.go?.main?.App ?? makeMock()
