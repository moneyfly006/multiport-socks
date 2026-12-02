import { api, type ImportResult } from './api'
import { defaultSettings, emptyState, type AppState } from './types'

export type PageName = 'ports' | 'subs' | 'settings' | 'logs'
export type ToastKind = 'ok' | 'err'
export type CopyFormat = 'socks5' | 'socks5h' | 'hostport' | 'csv' | 'json'
export type ImportScope = 'onboarding' | 'subs'

export interface Toast {
  text: string
  kind: ToastKind
}

// 跨页面共享的轻量 UI 状态（不放进后端的 AppState，避免轮询覆盖）。
export const ui = {
  page: 'ports' as PageName,
  busy: '',
  toast: null as Toast | null,
  search: '',
  country: '',
  copyFormat: 'socks5' as CopyFormat,
  showLineNumbers: true,
  onboardingMode: 'subscription' as 'subscription' | 'node',
  onboardingAdvanced: false,
  onboardingDraft: { url: '', name: '', ua: '', link: '' },
  onboardingImport: null as ImportResult | null,
  subsImport: null as ImportResult | null,
  subscriptionImportMode: 'subscription' as 'subscription' | 'node',
  editingSubId: '',
  subsEditDraft: { name: '', url: '', ua: '' },
}

export let app: AppState = emptyState()
export let appVersion = ''
export let logs: string[] = []
export let manualNodeIDs = new Set<string>()
let manualIDsLoaded = false
let manualIDsLoading = false

type Listener = () => void
const listeners = new Set<Listener>()

export async function refreshManualNodeIDs(force = false): Promise<void> {
  if (manualIDsLoading || (manualIDsLoaded && !force)) return
  manualIDsLoading = true
  try {
    const ids = await api.GetManualNodeIDs()
    manualNodeIDs = new Set(Array.isArray(ids) ? ids.filter((id): id is string => typeof id === 'string') : [])
    manualIDsLoaded = true
    emit()
  } catch {
    // 手动节点标记是增强信息；绑定失败不能阻断端口列表和其他按钮。
  } finally {
    manualIDsLoading = false
  }
}

export function subscribe(fn: Listener): () => void {
  listeners.add(fn)
  return () => listeners.delete(fn)
}

export function emit() {
  for (const fn of listeners) fn()
}

// 应用版本号由 Go 端 GetAppVersion 提供；失败时返回空串，界面回退到占位显示。
export async function loadAppVersion(): Promise<void> {
  try {
    const value = await api.GetAppVersion()
    appVersion = typeof value === 'string' ? value.trim() : ''
    emit()
  } catch {
    appVersion = ''
  }
}

export function errText(err: unknown): string {
  if (typeof err === 'string' && err) return err
  if (err instanceof Error && err.message) return err.message
  return String(err ?? '未知错误')
}

let toastTimer = 0

export function toast(text: string, kind: ToastKind = 'ok') {
  ui.toast = { text, kind }
  emit()
  if (toastTimer) window.clearTimeout(toastTimer) // 新 toast 覆盖旧定时器，避免旧 timer 提前关掉新提示
  toastTimer = window.setTimeout(() => {
    toastTimer = 0
    ui.toast = null
    emit()
  }, 2600)
}

export function importSummary(result: ImportResult): string {
  return `成功 ${result.imported} · 跳过 ${result.skipped} · 失败 ${result.failed}`
}

export function clearImportReport(scope: ImportScope) {
  if (scope === 'onboarding') ui.onboardingImport = null
  else ui.subsImport = null
  emit()
}

// 批量导入：走统一的 busy/失败提示，成功后把计数与错误明细留在 ui 里供表单下方渲染。
// 返回 null 表示整体失败（链接为空或后端抛错），此时 act 已经 toast 过原因。
export async function importNodeLinks(scope: ImportScope, text: string): Promise<ImportResult | null> {
  const value = text.trim()
  if (!value) {
    toast('请粘贴至少一个节点链接，或整段订阅内容', 'err')
    return null
  }
  clearImportReport(scope)
  const box: { value: ImportResult | null } = { value: null }
  const ok = await act('addNodes', async () => {
    box.value = await api.AddNodes(value)
  })
  const report = box.value
  if (!ok || !report) return null
  if (scope === 'onboarding') ui.onboardingImport = report
  else ui.subsImport = report
  // 导入成功后清空草稿；部分成功也保留入口，让用户能继续修正失败的行。
  ui.onboardingDraft.link = ''
  if (report.imported > 0) void refreshManualNodeIDs(true)
  toast(importSummary(report), report.failed > 0 && report.imported === 0 ? 'err' : 'ok')
  return report
}

// 后端可能返回 AppState、JSON 字符串或残缺对象：统一收敛成完整 AppState。
function normalizeState(raw: unknown): AppState {
  let value: Partial<AppState> = {}
  if (typeof raw === 'string') {
    try {
      value = JSON.parse(raw) as Partial<AppState>
    } catch {
      value = {}
    }
  } else if (raw && typeof raw === 'object') {
    value = raw as Partial<AppState>
  }
  return {
    ...emptyState(),
    ...value,
    ports: Array.isArray(value.ports) ? value.ports : [],
    subscriptions: Array.isArray(value.subscriptions) ? value.subscriptions : [],
    settings: { ...defaultSettings, ...(value.settings || {}) },
  }
}

let fetching = false

let lastStateJSON = ''
let lastLogsJSON = ''

export async function refreshState() {
  if (fetching) return
  fetching = true
  try {
    const next = normalizeState(await api.GetState())
    const json = JSON.stringify(next)
    app = next
    if (next.probing) startProbeWatch()
    else stopProbeWatch()
    // 数据没变就不触发重绘：轮询每秒一次，避免无意义的重建。
    if (json !== lastStateJSON) {
      lastStateJSON = json
      emit()
    }
  } finally {
    fetching = false
  }
}

export async function refreshLogs() {
  const next = (await api.GetLogs()) || []
  const json = JSON.stringify(next)
  logs = next
  if (json !== lastLogsJSON) {
    lastLogsJSON = json
    emit()
  }
}

// 包一层操作：loading、busy 互斥、失败 toast、成功后自动拉最新 state。
// 返回是否成功，页面可据此决定是否显示带数据的提示。
export async function act(
  name: string,
  fn: () => Promise<void>,
  okMsg?: string,
): Promise<boolean> {
  if (ui.busy) return false
  ui.busy = name
  emit()
  let ok = false
  try {
    await fn()
    ok = true
    if (okMsg) toast(okMsg, 'ok')
  } catch (err) {
    toast(errText(err), 'err')
  } finally {
    ui.busy = ''
    try {
      await refreshState()
    } catch {
      /* 保留上一次状态快照 */
    }
    emit()
  }
  return ok
}

let pollTimer = 0
let onVisibility: (() => void) | null = null

export function startPolling() {
  stopPolling()
  const tick = () => {
    // 页面不可见时暂停轮询；visibilitychange 恢复。
    if (document.hidden) return
    void refreshState().catch(() => undefined)
    if (ui.page === 'logs') void refreshLogs().catch(() => undefined)
  }
  pollTimer = window.setInterval(tick, 1000)
  onVisibility = () => {
    if (!document.hidden) tick()
  }
  document.addEventListener('visibilitychange', onVisibility)
}

export function stopPolling() {
  if (pollTimer) window.clearInterval(pollTimer)
  pollTimer = 0
  if (onVisibility) {
    document.removeEventListener('visibilitychange', onVisibility)
    onVisibility = null
  }
}

let probeTimer = 0

function startProbeWatch() {
  if (probeTimer) return
  probeTimer = window.setInterval(() => {
    if (!app.probing) {
      stopProbeWatch()
      return
    }
    void refreshState().catch(() => undefined)
  }, 800)
}

function stopProbeWatch() {
  if (probeTimer) window.clearInterval(probeTimer)
  probeTimer = 0
}

// ProbeAll 是异步的：调用后立即开始 800ms 轮询，直到 probing === false。
export function watchProbe() {
  if (app.probing) startProbeWatch()
}

export function formatTime(unix: number): string {
  if (!unix) return '从未'
  const d = new Date(unix * 1000)
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
}

export function formatDate(unix: number): string {
  if (!unix) return '-'
  const d = new Date(unix * 1000)
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
}

// 订阅 URL 脱敏：只保留域名和路径骨架，隐藏 token / uuid 等敏感值。
export function maskURL(url: string): string {
  try {
    const u = new URL(url)
    const params = new URLSearchParams()
    for (const [key, value] of u.searchParams) {
      if (value.length > 6) {
        params.set(key, `${value.slice(0, 4)}…${value.slice(-2)}`)
      } else {
        params.set(key, value)
      }
    }
    const path = u.pathname.length > 28 ? `${u.pathname.slice(0, 20)}…` : u.pathname
    const search = params.toString().replace(/%E2%80%A6/g, '…')
    return `${u.protocol}//${u.host}${path}${search ? `?${search}` : ''}`
  } catch {
    if (url.length <= 40) return url
    return `${url.slice(0, 20)}…${url.slice(-8)}`
  }
}

export function parseUserInfo(raw: string): { used: string; total: string; expire: string; percent: number } {
  const kv: Record<string, string> = {}
  for (const part of raw.split(/[;\s]+/)) {
    const i = part.indexOf('=')
    if (i > 0) kv[part.slice(0, i).trim()] = part.slice(i + 1).trim()
  }
  const num = (k: string) => Number(kv[k] || 0)
  const gb = (n: number) => (n <= 0 ? '-' : `${(n / 1073741824).toFixed(2)} GB`)
  const upload = num('upload')
  const download = num('download')
  const total = num('total')
  const used = upload + download
  return {
    used: gb(used),
    total: gb(total),
    expire: formatDate(num('expire')),
    percent: total > 0 ? Math.max(0, Math.min(100, (used / total) * 100)) : 0,
  }
}

// navigator.clipboard 在部分 WebView / 非安全上下文不可用，回退到 textarea + execCommand。
export function copyText(text: string): Promise<void> {
  if (navigator.clipboard?.writeText) {
    return navigator.clipboard.writeText(text).catch(() => fallbackCopy(text))
  }
  return fallbackCopy(text)
}

function fallbackCopy(text: string): Promise<void> {
  return new Promise((resolve, reject) => {
    const ta = document.createElement('textarea')
    ta.value = text
    ta.setAttribute('readonly', '')
    ta.style.position = 'fixed'
    ta.style.top = '0'
    ta.style.left = '-9999px'
    document.body.appendChild(ta)
    ta.select()
    let ok = false
    try {
      ok = document.execCommand('copy')
    } catch {
      ok = false
    } finally {
      ta.remove()
    }
    if (ok) resolve()
    else reject(new Error('复制失败：剪贴板不可用'))
  })
}
