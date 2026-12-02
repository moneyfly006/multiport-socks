import { api } from '../api'
import { act, app, emit, importNodeLinks, toast, ui } from '../state'
import { escapeHtml } from '../escape'
import { importReportHTML } from './import-report'

export function renderOnboarding(root: HTMLElement) {
  const nodeMode = ui.onboardingMode === 'node'
  root.innerHTML = `<section class="onboarding-card">
    <div class="onboarding-mark">01</div>
    <span class="eyebrow">第一步</span>
    <h1>${nodeMode ? '批量导入节点链接' : '导入代理节点'}</h1>
    <p>${nodeMode ? '粘贴多行节点分享链接（一行一个），也可以直接粘贴整段订阅内容；软件会持久保存并为每个节点分配独立固定端口。' : '可通过订阅批量导入，也可以直接粘贴节点分享链接；端口只监听 127.0.0.1。'}</p>
    <div class="import-tabs" role="tablist">
      <button type="button" data-import-mode="subscription" class="${nodeMode ? '' : 'active'}">订阅地址</button>
      <button type="button" data-import-mode="node" class="${nodeMode ? 'active' : ''}">节点链接/批量导入</button>
    </div>
    ${nodeMode ? nodeForm() : subscriptionForm()}
  </section>`

  root.querySelectorAll<HTMLButtonElement>('[data-import-mode]').forEach((button) => {
    button.addEventListener('click', () => {
      ui.onboardingMode = button.dataset.importMode === 'node' ? 'node' : 'subscription'
      ui.onboardingImport = null
      renderOnboarding(root)
    })
  })
  const details = root.querySelector<HTMLDetailsElement>('#advancedOptions')
  details?.addEventListener('toggle', () => {
    ui.onboardingAdvanced = details.open
  })
  root.querySelectorAll<HTMLInputElement | HTMLTextAreaElement>('input[name], textarea[name]').forEach((input) => {
    input.addEventListener('input', () => {
      const key = input.name as keyof typeof ui.onboardingDraft
      if (key in ui.onboardingDraft) ui.onboardingDraft[key] = input.value
    })
  })
  root.querySelector('#onboardSub')?.addEventListener('submit', submitSubscription)
  root.querySelector('#onboardNode')?.addEventListener('submit', submitNode)
}

function subscriptionForm(): string {
  return `<form id="onboardSub" class="stack">
    <label>订阅 URL<input name="url" type="url" value="${escapeHtml(ui.onboardingDraft.url)}" placeholder="https://example.com/api/v1/client/subscribe?token=…" required /></label>
    <label>名称（可选）<input name="name" value="${escapeHtml(ui.onboardingDraft.name)}" placeholder="订阅1" /></label>
    <details id="advancedOptions" ${ui.onboardingAdvanced ? 'open' : ''}><summary>高级设置</summary><label>自定义 User-Agent<input name="ua" value="${escapeHtml(ui.onboardingDraft.ua)}" placeholder="留空使用默认 UA" /></label></details>
    <button class="primary large" type="submit" ${ui.busy ? 'disabled' : ''}>${ui.busy === 'add' ? '<span class="spinner"></span> 正在添加…' : ui.busy === 'refresh' ? '<span class="spinner"></span> 正在解析…' : '添加并解析'}</button>
  </form>`
}

function nodeForm(): string {
  const report = ui.onboardingImport
  return `<form id="onboardNode" class="stack">
    <label>节点链接 / 订阅内容<textarea name="link" class="batch-links" rows="7" spellcheck="false" placeholder="一行一个链接，例如：\nvless://…\nvmess://…\nss://… / ssr://…\ntrojan://… / trojan-go://…\nhysteria://… / hysteria2://… / hy2://…\ntuic://… / anytls://…\nssh://… / snell://…\n\n也可以直接粘贴整段 base64 订阅、Clash YAML 或 sing-box JSON">${escapeHtml(ui.onboardingDraft.link)}</textarea></label>
    <small class="form-help">支持 VLESS / VMess / Shadowsocks / SSR / Trojan / Trojan-Go / Hysteria / Hysteria2 / TUIC / AnyTLS / SSH / Snell / SOCKS / HTTP / WireGuard，一行一个链接；重复链接会自动跳过，非法行会在下方提示。</small>
    <button class="primary large" type="submit" ${ui.busy ? 'disabled' : ''}>${ui.busy === 'addNodes' ? '<span class="spinner"></span> 正在导入…' : '导入节点并分配端口'}</button>
    ${report ? importReportHTML(report) : ''}
  </form>`
}

function submitSubscription(e: Event) {
  e.preventDefault()
  const fd = new FormData(e.target as HTMLFormElement)
  const url = String(fd.get('url') || '').trim()
  const name = String(fd.get('name') || '').trim() || '订阅1'
  const ua = String(fd.get('ua') || '').trim()
  if (!url) return toast('请填写订阅 URL', 'err')
  void act('add', async () => {
    await api.AddSubscription(name, url, ua)
    await api.Refresh()
  }).then((ok) => {
    if (ok) toast(`已解析 ${app.nodeCount} 个节点 / ${app.countryCount} 个国家`, 'ok')
  })
}

function submitNode(e: Event) {
  e.preventDefault()
  const text = String(new FormData(e.target as HTMLFormElement).get('link') || '').trim()
  if (!text) return toast('请粘贴至少一个节点链接，或整段订阅内容', 'err')
  void importNodeLinks('onboarding', text)
}

export function renderAwaitingParse(root: HTMLElement) {
  const fetched = app.subscriptions.some((s) => s.lastFetch > 0)
  const failed = app.subscriptions.filter((s) => s.lastStatus.startsWith('error'))
  root.innerHTML = `<section class="onboarding-card compact">
    <div class="onboarding-mark">02</div>
    <span class="eyebrow">${fetched ? '未解析到节点' : '订阅已添加'}</span>
    <h1>${fetched ? '订阅里没有可用节点' : '准备解析订阅'}</h1>
    <p>${fetched ? '已拉取订阅但没有解析出节点。请检查订阅链接是否可用、UA 是否被机场限制，然后重试。' : `当前有 ${app.subscriptions.length} 个订阅。刷新后会合并去重并生成稳定端口映射。`}</p>
    ${failed.length ? `<div class="error-banner">${failed.length} 个订阅拉取失败：${escapeHtml(failed[0].lastStatus)}</div>` : ''}
    <div class="onboard-actions"><button id="parseNow" class="primary large" ${ui.busy ? 'disabled' : ''}>${ui.busy === 'refresh' ? '<span class="spinner"></span> 正在解析…' : '刷新并解析'}</button><button id="goSubs">管理订阅或导入节点</button></div>
  </section>`
  root.querySelector('#parseNow')?.addEventListener('click', () => void act('refresh', () => api.Refresh(), '订阅已刷新'))
  root.querySelector('#goSubs')?.addEventListener('click', () => {
    ui.page = 'subs'
    emit()
  })
}
