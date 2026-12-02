import { api, isMock } from './api'
import './style.css'
import { escapeHtml } from './escape'
import {
  act,
  app,
  appVersion,
  formatTime,
  loadAppVersion,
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
import { renderPorts } from './ui/ports'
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
      <div class="brand"><div class="brand-mark">MP</div><div><strong>MultiPort</strong><span>SOCKS</span></div>${isMock ? '<b class="mock-badge">MOCK</b>' : ''}</div>
      <nav>${(['ports', 'subs', 'settings', 'logs'] as PageName[]).map(navBtn).join('')}</nav>
      <div class="side-foot">
        <button type="button" id="appVersion" class="app-version" title="点击检查更新">应用 ${escapeHtml(appVersion ? formatVersion(appVersion) : 'v0.2.0')}</button>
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
}

let lastPage: PageName | null = null
let lastScroll = 0

function paint() {
  const active = document.activeElement
  const tag = active?.tagName || ''
  const editing = tag === 'INPUT' || tag === 'SELECT' || tag === 'TEXTAREA'
  const samePage = lastPage === ui.page
  // 正在输入时不重建主区，避免 1s 轮询打断搜索 / 表单；设置页有未保存改动时同样保留。
  if (samePage && editing) {
    paintTopbar()
    return
  }
  if (samePage && ui.page === 'settings' && settingsDirty) {
    paintTopbar()
    return
  }

  const current = root.querySelector<HTMLElement>('#page')
  if (current) lastScroll = current.scrollTop
  const changedPage = !samePage

  root.innerHTML = shellHTML()
  const page = root.querySelector<HTMLElement>('#page')!
  if (ui.page === 'ports') renderPorts(page)
  if (ui.page === 'subs') renderSubs(page)
  if (ui.page === 'settings') renderSettings(page)
  if (ui.page === 'logs') renderLogs(page)
  bindShell()
  paintTopbar()
  if (!changedPage) page.scrollTop = lastScroll
  lastPage = ui.page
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
