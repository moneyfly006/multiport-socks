import { api, showMockBadge } from './api'
import './style.css'
import { escapeHtml } from './escape'
import {
  act,
  app,
  appVersion,
  formatTime,
  loadAppVersion,
  logs,
  manualNodeIDs,
  refreshLogs,
  refreshState,
  startPolling,
  subscribe,
  toast,
  ui,
  watchProbe,
  type PageName,
} from './state'
import { formatVersion } from './types'
import { cancelPortsSearchDebounce, renderPorts, updatePortsDynamic } from './ui/ports'
import { renderSubs } from './ui/subscriptions'
import { renderSettings, settingsDirty } from './ui/settings'
import { renderLogs } from './ui/logs'
import { openUpdateDialog, watchStartupUpdate } from './ui/update'

const root = document.querySelector<HTMLDivElement>('#app')!
const labels: Record<PageName, string> = {
  ports: '出口端口',
  subs: '订阅管理',
  settings: '应用设置',
  logs: '运行日志',
}
const icons: Record<PageName, string> = { ports: '↗', subs: '⌁', settings: '⌘', logs: '≡' }

function navBtn(page: PageName): string {
  return `<button data-page="${page}" class="${ui.page === page ? 'active' : ''}"><i>${icons[page]}</i><span>${labels[page]}</span>${page === 'ports' && app.portCount ? `<em>${app.portCount}</em>` : ''}</button>`
}

function shellHTML(): string {
  return `
    <aside class="sidebar">
      <div class="brand"><div class="brand-mark">S</div><div><strong>SOCKS</strong><span>矩阵</span></div>${showMockBadge ? '<b class="mock-badge">MOCK</b>' : ''}</div>
      <nav>${(['ports', 'subs', 'settings', 'logs'] as PageName[]).map(navBtn).join('')}</nav>
      <div class="side-foot">
        <button type="button" id="appVersion" class="app-version" title="点击检查更新">应用 ${escapeHtml(appVersion ? formatVersion(appVersion) : '—')}</button>
        <strong class="kernel-version" title="${escapeHtml(app.kernelVersion || 'mihomo')}">${escapeHtml(app.kernelVersion || 'mihomo')}</strong>
        <small>GPL-3.0 · 只监听 127.0.0.1</small>
      </div>
    </aside>
    <div class="workspace">
      <header class="topbar">
        <div class="runtime-status"><i class="runtime-dot"></i><div><strong>未运行</strong><span></span></div></div>
        <div class="probe-time"></div>
        <div class="top-actions"><button id="refresh">刷新订阅</button><button id="toggle" class="primary">启动</button></div>
      </header>
      <main id="page"></main>
    </div>
    <div id="toast" class="toast hidden"></div>`
}

function bindShell() {
  root.querySelectorAll<HTMLButtonElement>('[data-page]').forEach((btn) => {
    btn.addEventListener('click', () => {
      const page = btn.dataset.page as PageName
      if (ui.page === page) return
      ui.page = page
      if (page === 'logs') void refreshLogs().catch(() => undefined)
      paint()
    })
  })
  root.querySelector('#refresh')?.addEventListener('click', () => {
    void act('refresh', () => api.Refresh(), '订阅已刷新，端口映射保持不变')
  })
  root.querySelector('#appVersion')?.addEventListener('click', () => {
    openUpdateDialog()
  })
  root.querySelector('#toggle')?.addEventListener('click', () => {
    if (app.running) void act('stop', () => api.Stop(), '内核已停止，端口已释放')
    else void act('start', () => api.Start(), '内核已启动')
  })
}

// 只更新顶部栏 / 导航 / toast，保留主区 DOM（输入框焦点、滚动位置）。
function paintTopbar() {
  const status = root.querySelector<HTMLElement>('.runtime-status strong')
  const sub = root.querySelector<HTMLElement>('.runtime-status span')
  const dot = root.querySelector<HTMLElement>('.runtime-dot')
  const probe = root.querySelector<HTMLElement>('.probe-time')
  const refresh = root.querySelector<HTMLButtonElement>('#refresh')
  const toggle = root.querySelector<HTMLButtonElement>('#toggle')
  const toastEl = root.querySelector<HTMLElement>('#toast')

  if (status) status.textContent = app.running ? '运行中' : '未运行'
  if (sub) sub.textContent = `${app.portCount} 个出口 · ${app.countryCount} 个国家`
  if (dot) dot.className = `runtime-dot ${app.running ? 'on' : ''}`
  if (probe) {
    probe.innerHTML = app.probing
      ? '<span class="spinner"></span> 正在实测出口'
      : app.probeAt
        ? `上次实测 ${escapeHtml(formatTime(app.probeAt))}`
        : '尚未实测'
  }
  if (refresh) {
    refresh.disabled = !!ui.busy
    if (ui.busy === 'refresh') refresh.innerHTML = '<span class="spinner"></span> 刷新中'
    else refresh.textContent = '刷新订阅'
  }
  if (toggle) {
    toggle.disabled = !!ui.busy
    const label =
      ui.busy === 'start' ? '启动中…' : ui.busy === 'stop' ? '停止中…' : app.running ? '停止' : '启动'
    toggle.textContent = label
    toggle.className = `primary${app.running ? ' stop-btn' : ''}`
  }
  root.querySelectorAll<HTMLButtonElement>('[data-page]').forEach((btn) => {
    const page = btn.dataset.page as PageName
    btn.classList.toggle('active', ui.page === page)
    const badge = btn.querySelector('em')
    const count = page === 'ports' ? app.portCount : 0
    if (badge) badge.textContent = String(count)
    else if (count && page === 'ports') btn.insertAdjacentHTML('beforeend', `<em>${count}</em>`)
  })
  if (toastEl) {
    toastEl.className = `toast ${ui.toast ? ui.toast.kind : 'hidden'}`
    toastEl.textContent = ui.toast ? ui.toast.text : ''
  }
  // 外壳只构建一次，侧边栏版本/内核信息必须在这里持续刷新（否则会一直停在首次渲染的 dev/旧版本）。
  const verBtn = root.querySelector<HTMLElement>('#appVersion')
  if (verBtn) verBtn.textContent = `应用 ${appVersion ? formatVersion(appVersion) : '—'}`
  const kernelEl = root.querySelector<HTMLElement>('.kernel-version')
  if (kernelEl) {
    kernelEl.textContent = app.kernelVersion || 'mihomo'
    kernelEl.title = app.kernelVersion || 'mihomo'
  }
}

let lastPage: PageName | null = null
let lastPageSig = ''
let shellBuilt = false

// 只影响顶栏/页内结构的字段；这些没变时端口页不重建，只做行内增量更新。
function pageSignature(): string {
  switch (ui.page) {
    case 'ports':
      return [app.running, app.probing, ui.busy, app.portCount, app.countryCount, app.lastError, ui.search, ui.country, ui.copyFormat, app.subscriptions.length, manualNodeIDs.size, ui.onboardingImport?.failed ?? -1].join('|')
    case 'subs':
      return [ui.busy, ui.subscriptionImportMode, app.subscriptions.length, JSON.stringify(app.subscriptions), JSON.stringify(ui.subsImport), app.nodeCount, app.hiddenCount, ui.editingSubId, JSON.stringify(ui.subsEditDraft)].join('|')
    case 'settings':
      return [ui.busy, JSON.stringify(app.settings), appVersion, app.kernelVersion].join('|')
    default:
      return [logs.length, logs[logs.length - 1] || '', ui.showLineNumbers ? 1 : 0, ui.busy].join('|')
  }
}

function renderActivePage(page: HTMLElement): void {
  if (ui.page === 'ports') renderPorts(page)
  else if (ui.page === 'subs') renderSubs(page)
  else if (ui.page === 'settings') renderSettings(page)
  else renderLogs(page)
}

function paint() {
  // 外壳（侧栏/顶栏）只构建一次；之后轮询只更新内容，避免整页重建导致滚动卡顿。
  if (!shellBuilt) {
    root.innerHTML = shellHTML()
    bindShell()
    shellBuilt = true
    lastPage = null
  }
  const page = root.querySelector<HTMLElement>('#page')
  if (!page) return

  const active = document.activeElement
  const tag = active?.tagName || ''
  const editing = tag === 'INPUT' || tag === 'SELECT' || tag === 'TEXTAREA'
  const samePage = lastPage === ui.page
  const sig = pageSignature()

  // 正在输入：只更新顶栏（端口页顺带增量更新行），绝不重建表单。
  if (samePage && editing) {
    if (ui.page === 'ports') updatePortsDynamic(page)
    paintTopbar()
    return
  }
  // 设置页有未保存改动：保留用户输入。
  if (samePage && ui.page === 'settings' && settingsDirty) {
    paintTopbar()
    return
  }
  // 页面结构没变化：端口页只做行内更新（不重建 DOM），其它页只刷顶栏。
  if (samePage && sig === lastPageSig) {
    if (ui.page === 'ports') updatePortsDynamic(page)
    paintTopbar()
    return
  }

  const scroll = page.scrollTop
  const changedPage = !samePage
  if (changedPage) cancelPortsSearchDebounce() // 离开端口页时丢弃未触发的延时渲染
  page.innerHTML = ''
  renderActivePage(page)
  if (!changedPage) page.scrollTop = scroll
  lastPage = ui.page
  lastPageSig = sig
  paintTopbar()
}

subscribe(paint)

void loadAppVersion()
void refreshState()
  .catch((err) => toast(String(err), 'err'))
  .finally(() => {
    paint()
    startPolling()
    watchProbe()
    void watchStartupUpdate()
  })
