import { api, isMock } from '../api'
import { escapeHtml } from '../escape'
import { appVersion, errText, toast } from '../state'
import { formatVersion, type UpdateCheckResult, type UpdateState, type UpdateStatus } from '../types'

// 更新弹窗视图状态（来源：CheckUpdate 返回值 + 后端 UpdateStatus 轮询）。
interface PanelView {
  state: UpdateState
  progress: number
  message: string
  check: UpdateCheckResult | null
  downloaded: number
  total: number
}

const ACTIVE_STATES: UpdateState[] = ['checking', 'downloading', 'installing']

let view: PanelView = { state: 'idle', progress: 0, message: '', check: null, downloaded: 0, total: 0 }
let panel: HTMLDivElement | null = null
let checking = false
let pollTimer = 0
let startupRunning = false

// —— 对外入口 ——

// 侧边栏 / 设置页点击版本或「检查更新」：有正在进行的下载时只打开进度，否则立即检查。
export function openUpdateDialog(): void {
  if (view.state === 'downloading' || view.state === 'installing') {
    openPanel()
    return
  }
  void checkForUpdates()
}

// 启动时调用：后端 Startup 已异步检查更新，这里轮询它的结果；发现新版本时自动弹出提示。
// 后端检查失败/没有结果时只静默重试一次，不打扰用户。
export async function watchStartupUpdate(): Promise<void> {
  if (startupRunning) return
  startupRunning = true
  try {
    if (isMock) {
      await checkForUpdates({ silent: true })
      return
    }
    for (let i = 0; i < 12; i += 1) {
      try {
        const status = await api.UpdateStatus()
        syncStatus(status, true)
        if (status.state === 'available' && status.check) {
          openPanel()
          return
        }
        if (status.state === 'latest' || status.state === 'error') return
      } catch {
        return
      }
      await sleep(700)
    }
    await checkForUpdates({ silent: true })
  } finally {
    startupRunning = false
  }
}

// —— 更新动作 ——

async function checkForUpdates(options: { silent?: boolean } = {}): Promise<void> {
  if (checking) {
    if (!options.silent) openPanel()
    return
  }
  checking = true
  if (!options.silent) {
    view = { ...view, state: 'checking', progress: 0, message: '正在检查更新…', downloaded: 0, total: 0 }
    openPanel()
  }
  try {
    const result = await api.CheckUpdate()
    view = {
      state: result.hasUpdate ? 'available' : 'latest',
      progress: 0,
      message: result.hasUpdate
        ? `发现新版本 ${formatVersion(result.latest)}（当前 ${formatVersion(result.current)}）`
        : `当前已是最新版本 ${formatVersion(result.current)}`,
      check: result,
      downloaded: 0,
      total: 0,
    }
    if (result.hasUpdate) openPanel()
    else if (!options.silent) renderPanel()
  } catch (err) {
    const message = errText(err)
    console.warn('[update] 检查更新失败：', message)
    if (options.silent) return
    view = { ...view, state: 'error', progress: 0, message }
    renderPanel()
  } finally {
    checking = false
  }
}

async function startUpdate(): Promise<void> {
  try {
    await api.StartUpdate()
  } catch (err) {
    toast(errText(err), 'err')
    return
  }
  view = { ...view, state: 'downloading', progress: 0, message: '正在准备下载更新…', downloaded: 0, total: 0 }
  openPanel()
  startPolling()
}

async function cancelUpdate(): Promise<void> {
  try {
    await api.CancelUpdate()
    toast('已取消更新', 'ok')
  } catch (err) {
    toast(errText(err), 'err')
  }
  await pollStatus()
}

// —— 状态轮询 ——

function startPolling(): void {
  if (pollTimer) return
  pollTimer = window.setInterval(() => {
    void pollStatus()
  }, 400)
}

function stopPolling(): void {
  if (pollTimer) window.clearInterval(pollTimer)
  pollTimer = 0
}

async function pollStatus(): Promise<void> {
  try {
    syncStatus(await api.UpdateStatus())
  } catch (err) {
    stopPolling()
    view = { ...view, state: 'error', progress: 0, message: errText(err) }
    renderPanel()
    return
  }
  renderPanel()
  if (!ACTIVE_STATES.includes(view.state)) stopPolling()
}

function syncStatus(status: UpdateStatus, silent = false): void {
  const previous = view.state
  view = {
    state: status.state,
    progress: typeof status.progress === 'number' && Number.isFinite(status.progress) ? status.progress : 0,
    message: status.message || '',
    check: status.check ?? view.check,
    downloaded: typeof status.downloaded === 'number' ? status.downloaded : 0,
    total: typeof status.total === 'number' ? status.total : 0,
  }
  if (previous === view.state || silent) return
  if (view.state === 'done') toast('更新完成，应用将自动重启', 'ok')
  else if (view.state === 'error') toast(view.message || '自动更新失败', 'err')
}

// —— 弹窗 DOM（挂在 body 上，不受主区每秒重绘影响） ——

function openPanel(): void {
  if (!panel) {
    panel = document.createElement('div')
    panel.className = 'update-overlay'
    panel.addEventListener('click', (event) => {
      if (event.target === panel) closePanel()
    })
    document.body.appendChild(panel)
  }
  renderPanel()
}

function closePanel(): void {
  if (!panel) return
  panel.remove()
  panel = null
}

function renderPanel(): void {
  if (!panel) return
  panel.innerHTML = `
    <section class="update-modal" role="dialog" aria-modal="true" aria-label="应用更新">
      <header>
        <div><span class="eyebrow">Application update</span><h2>${escapeHtml(panelTitle())}</h2></div>
        <button type="button" class="update-close" id="updateClose" title="关闭">×</button>
      </header>
      <div class="update-body">${bodyHtml()}</div>
      <footer class="update-actions">${actionsHtml()}</footer>
    </section>`
  bindPanel()
}

function bindPanel(): void {
  if (!panel) return
  panel.querySelector<HTMLButtonElement>('#updateClose')?.addEventListener('click', closePanel)
  panel.querySelector<HTMLButtonElement>('#updateLater')?.addEventListener('click', closePanel)
  panel.querySelector<HTMLButtonElement>('#updateStart')?.addEventListener('click', () => {
    void startUpdate()
  })
  panel.querySelector<HTMLButtonElement>('#updateCancel')?.addEventListener('click', () => {
    void cancelUpdate()
  })
  panel.querySelector<HTMLButtonElement>('#updateRecheck')?.addEventListener('click', () => {
    void checkForUpdates()
  })
}

function panelTitle(): string {
  switch (view.state) {
    case 'checking':
      return '检查更新'
    case 'available':
      return '发现新版本'
    case 'downloading':
    case 'installing':
      return '正在更新'
    case 'done':
      return '更新完成'
    case 'error':
      return '更新失败'
    case 'cancelled':
      return '更新已取消'
    case 'latest':
      return '已是最新版本'
    default:
      return '应用更新'
  }
}

function bodyHtml(): string {
  switch (view.state) {
    case 'checking':
      return '<p class="update-line"><span class="spinner"></span> 正在检查 GitHub Releases…</p>'
    case 'available':
      return availableHtml()
    case 'downloading':
      return downloadingHtml()
    case 'installing':
      return `<p class="update-line"><span class="spinner"></span> ${escapeHtml(view.message || '正在安装更新…')}</p>`
    case 'done':
      return `<p class="update-line ok">✓ ${escapeHtml(view.message || '更新完成')}</p><p class="update-hint">应用会自动重启；若没有自动重启，请手动打开 MultiPort SOCKS。</p>`
    case 'cancelled':
      return `<p class="update-line">${escapeHtml(view.message || '更新已取消')}</p><p class="update-hint">可以随时重新检查并继续更新。</p>`
    case 'error':
      return `<p class="update-error">${escapeHtml(view.message || '更新失败')}</p><p class="update-hint">${escapeHtml(errorHint())}</p>`
    case 'latest':
      return `<p class="update-line ok">✓ ${escapeHtml(view.message || `当前已是最新版本 ${currentVersionLabel()}`)}</p>`
    default:
      return `<p class="update-hint">检查 GitHub Releases 上是否有新版本。当前版本 ${escapeHtml(currentVersionLabel())}。</p>`
  }
}

function availableHtml(): string {
  const result = view.check
  const latest = result ? formatVersion(result.latest) : ''
  const current = formatVersion(result?.current || appVersion)
  const notes = (result?.notes || '').trim()
  const trimmed = notes.length > 2000 ? `${notes.slice(0, 2000)}…` : notes
  return `
    <div class="update-versions"><span class="update-current">当前 ${escapeHtml(current)}</span><span class="update-arrow">→</span><strong>${escapeHtml(latest)}</strong></div>
    ${trimmed ? `<pre class="update-notes">${escapeHtml(trimmed)}</pre>` : '<p class="update-hint">该版本没有提供更新说明。</p>'}
    <p class="update-hint">更新包将从 GitHub Releases 下载并自动替换当前程序。</p>`
}

function downloadingHtml(): string {
  const percent = clamp(view.progress, 0, 100)
  const downloaded = sizeText(view.downloaded)
  const meta = view.total > 0 ? `${downloaded} / ${sizeText(view.total)}` : downloaded
  return `
    <p class="update-line">${escapeHtml(view.message || '正在下载更新…')}</p>
    <div class="progress-track"><div class="progress-fill" style="width:${percent.toFixed(1)}%"></div></div>
    <div class="update-meta"><span>${escapeHtml(meta)}</span><span>${percent.toFixed(0)}%</span></div>`
}

function actionsHtml(): string {
  switch (view.state) {
    case 'available':
      return '<button type="button" id="updateLater">稍后</button><button type="button" id="updateStart" class="primary">立即更新</button>'
    case 'downloading':
      return '<button type="button" id="updateCancel">取消更新</button>'
    case 'installing':
      return '<button type="button" disabled>正在安装…</button>'
    case 'error':
    case 'cancelled':
      return '<button type="button" id="updateClose">关闭</button><button type="button" id="updateRecheck" class="primary">重新检查</button>'
    case 'latest':
      return '<button type="button" id="updateClose" class="primary">知道了</button>'
    case 'done':
      return '<button type="button" id="updateClose" class="primary">关闭</button>'
    case 'checking':
      return '<button type="button" id="updateClose">关闭</button>'
    default:
      return '<button type="button" id="updateClose">关闭</button><button type="button" id="updateRecheck" class="primary">检查更新</button>'
  }
}

// —— 工具函数 ——

function currentVersionLabel(): string {
  return formatVersion(view.check?.current || appVersion)
}

function errorHint(): string {
  if (view.message.includes('已下载到') || view.message.includes('手动')) {
    return '安装包已保留在系统临时目录，可按上面的路径手动替换；也可以稍后重试自动更新。'
  }
  return '请检查网络或代理设置后重试。更新失败不会影响当前版本的使用。'
}

function clamp(value: number, min: number, max: number): number {
  if (!Number.isFinite(value)) return min
  return Math.min(max, Math.max(min, value))
}

function sizeText(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB']
  let value = bytes
  let unit = 0
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024
    unit += 1
  }
  return unit === 0 ? `${Math.round(value)} B` : `${value.toFixed(1)} ${units[unit]}`
}

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => window.setTimeout(resolve, ms))
}
