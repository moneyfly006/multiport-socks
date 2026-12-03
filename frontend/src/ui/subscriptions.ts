import { api } from '../api'
import { act, app, emit, formatTime, importNodeLinks, maskURL, parseUserInfo, toast, ui } from '../state'
import { escapeHtml } from '../escape'
import { confirmAction } from './confirm'
import type { Subscription } from '../types'
import { importReportHTML } from './import-report'

export function renderSubs(root: HTMLElement) {
  const nodeMode = ui.subscriptionImportMode === 'node'
  root.innerHTML = `
    <section class="page-heading"><div><span class="eyebrow">Node sources</span><h1>节点来源</h1><p>订阅和手动节点均只在本地解析、持久化和分配端口，不上传原始链接。</p></div></section>
    <div class="import-tabs page-tabs" role="tablist"><button type="button" data-source-mode="subscription" class="${nodeMode ? '' : 'active'}">批量订阅</button><button type="button" data-source-mode="node" class="${nodeMode ? 'active' : ''}">节点链接/批量导入</button></div>
    ${nodeMode ? nodeImportForm() : subscriptionImportForm()}
    <div class="section-bar"><strong>${app.subscriptions.length} 个订阅</strong><span>手动节点不随订阅刷新删除；已有节点的端口映射保持稳定</span>${app.hiddenCount ? `<button type="button" id="restoreHidden" ${ui.busy ? 'disabled' : ''}>恢复 ${app.hiddenCount} 个已隐藏节点</button>` : ''}</div>
    <div class="cards subscription-grid">${app.subscriptions.length ? app.subscriptions.map(card).join('') : '<div class="empty card">还没有订阅。你也可以切换到“节点链接/批量导入”直接导入分享链接。</div>'}</div>`

  root.querySelectorAll<HTMLButtonElement>('[data-source-mode]').forEach((button) => {
    button.addEventListener('click', () => {
      ui.subscriptionImportMode = button.dataset.sourceMode === 'node' ? 'node' : 'subscription'
      ui.subsImport = null
      renderSubs(root)
    })
  })
  root.querySelector('#addSub')?.addEventListener('submit', submitSubscription)
  root.querySelector('#addNode')?.addEventListener('submit', submitNode)
  root.querySelectorAll<HTMLTextAreaElement>('textarea[name]').forEach((input) => {
    input.addEventListener('input', () => {
      const key = input.name as keyof typeof ui.onboardingDraft
      if (key in ui.onboardingDraft) ui.onboardingDraft[key] = input.value
    })
  })
  root.querySelectorAll<HTMLButtonElement>('[data-refresh]').forEach((btn) => {
    btn.addEventListener('click', () => {
      const name = btn.dataset.refreshName || ''
      void act('refresh', () => api.Refresh(), name ? `已刷新「${name}」` : '订阅已刷新')
    })
  })
  root.querySelectorAll<HTMLButtonElement>('[data-edit]').forEach((btn) => {
    btn.addEventListener('click', () => {
      const id = btn.dataset.edit || ''
      const sub = app.subscriptions.find((item) => item.id === id)
      if (!sub) return
      ui.editingSubId = id
      ui.subsEditDraft = { name: sub.name, url: sub.url, ua: sub.ua || '' }
      emit()
    })
  })
  const editForm = root.querySelector<HTMLFormElement>('#editSub')
  if (editForm) {
    const sub = app.subscriptions.find((item) => item.id === (editForm.dataset.editId || ''))
    editForm.addEventListener('input', (event) => {
      const input = event.target as HTMLInputElement
      if (input.name === 'name') ui.subsEditDraft.name = input.value
      if (input.name === 'url') ui.subsEditDraft.url = input.value
      if (input.name === 'ua') ui.subsEditDraft.ua = input.value
    })
    editForm.querySelector('[data-cancel-edit]')?.addEventListener('click', () => {
      ui.editingSubId = ''
      emit()
    })
    editForm.addEventListener('submit', (event) => {
      event.preventDefault()
      if (!sub) return
      const name = ui.subsEditDraft.name.trim()
      const url = ui.subsEditDraft.url.trim()
      const ua = ui.subsEditDraft.ua.trim()
      if (!name) return toast('订阅名称不能为空', 'err')
      if (!/^https?:\/\//i.test(url)) return toast('订阅地址需要以 http:// 或 https:// 开头', 'err')
      const urlChanged = url !== sub.url
      void act('editSub', async () => {
        await api.UpdateSubscription({ ...sub, name, url, ua })
        if (urlChanged) await api.Refresh()
      }, urlChanged ? '订阅已更新，正在用新地址刷新' : '订阅已更新').then((ok) => {
        if (ok) {
          ui.editingSubId = ''
          emit()
        }
      })
    })
  }
  root.querySelector('#restoreHidden')?.addEventListener('click', () => {
    void act('restore', () => api.ClearHiddenNodes(), '已恢复隐藏节点')
  })
  root.querySelectorAll<HTMLButtonElement>('[data-del]').forEach((btn) => {
    btn.addEventListener('click', () => {
      const id = btn.dataset.del || ''
      const sub = app.subscriptions.find((s) => s.id === id)
      void confirmAction({
        title: '删除订阅',
        message: `删除订阅「${sub?.name || id}」？\n该订阅的 ${sub?.nodeCount ?? 0} 个节点及其本地端口会一起删除（手动节点与其它订阅不受影响）。`,
        confirmText: '删除',
        danger: true,
      }).then((ok) => {
        if (ok) void act('del', () => api.DeleteSubscription(id), '订阅已删除')
      })
    })
  })
}

function subscriptionImportForm(): string {
  return `<form id="addSub" class="card add-sub-form"><div class="form-grid">
    <label>名称<input name="name" placeholder="订阅${app.subscriptions.length + 1}" /></label>
    <label class="wide">订阅 URL<input name="url" type="url" placeholder="https://example.com/sub?token=…" required /></label>
    <label>User-Agent<input name="ua" placeholder="可空" /></label>
    <button class="primary align-end" type="submit" ${ui.busy ? 'disabled' : ''}>${ui.busy === 'add' ? '<span class="spinner"></span> 添加中' : '添加订阅'}</button>
  </div></form>`
}

function nodeImportForm(): string {
  const report = ui.subsImport
  return `<form id="addNode" class="card add-node-form">
    <label>节点链接 / 订阅内容<textarea name="link" class="batch-links" rows="6" spellcheck="false" placeholder="一行一个链接：vless:// vmess:// ss:// ssr:// trojan:// trojan-go:// hysteria:// hysteria2:// tuic:// anytls:// ssh:// snell://\n也可以直接粘贴整段 base64 订阅、Clash YAML 或 sing-box JSON">${escapeHtml(ui.onboardingDraft.link)}</textarea></label>
    <div class="node-import-foot"><span>一行一个链接，支持 VLESS / VMess / Shadowsocks / SSR / Trojan / Trojan-Go / Hysteria / Hysteria2 / TUIC / AnyTLS / SSH / Snell / SOCKS / HTTP / WireGuard 与整段订阅内容；重复链接自动跳过。</span><button class="primary" type="submit" ${ui.busy ? 'disabled' : ''}>${ui.busy === 'addNodes' ? '<span class="spinner"></span> 导入中' : '导入节点并分配端口'}</button></div>
    ${report ? importReportHTML(report) : ''}
  </form>`
}

function submitSubscription(e: Event) {
  e.preventDefault()
  const fd = new FormData(e.target as HTMLFormElement)
  const name = String(fd.get('name') || '').trim() || `订阅${app.subscriptions.length + 1}`
  const url = String(fd.get('url') || '').trim()
  const ua = String(fd.get('ua') || '').trim()
  if (!url) return toast('请填写订阅 URL', 'err')
  void act('add', async () => {
    await api.AddSubscription(name, url, ua)
    await api.Refresh()
  }).then((ok) => {
    if (ok) toast(`订阅已添加：${app.nodeCount} 个节点 / ${app.countryCount} 个国家`, 'ok')
  })
}

function submitNode(e: Event) {
  e.preventDefault()
  const text = String(new FormData(e.target as HTMLFormElement).get('link') || '').trim()
  if (!text) return toast('请粘贴至少一个节点链接，或整段订阅内容', 'err')
  void importNodeLinks('subs', text)
}

function editCard(s: Subscription): string {
  const d = ui.subsEditDraft
  return `<form id="editSub" class="card add-sub-form sub-edit-form" data-edit-id="${escapeHtml(s.id)}">
    <div class="form-grid">
      <label>名称<input name="name" value="${escapeHtml(d.name)}" required /></label>
      <label class="wide">订阅 URL<input name="url" type="url" value="${escapeHtml(d.url)}" required /></label>
      <label>User-Agent<input name="ua" value="${escapeHtml(d.ua)}" placeholder="可空" /></label>
      <button class="primary align-end" type="submit" ${ui.busy ? 'disabled' : ''}>${ui.busy === 'editSub' ? '<span class="spinner"></span> 保存中' : '保存修改'}</button>
    </div>
    <div class="node-import-foot"><span>保存后点「刷新」用新地址更新节点；UA 留空使用默认。修改不会删除已分配的端口。</span><button type="button" class="ghost" data-cancel-edit>取消</button></div>
  </form>`
}

function card(s: Subscription): string {
  if (ui.editingSubId === s.id) return editCard(s)
  const info = parseUserInfo(s.userInfo)
  const ok = s.lastStatus === 'ok'
  const pending = s.lastStatus === ''
  const statusClass = ok ? 'ok' : pending ? '' : 'err'
  const statusText = ok ? '正常' : pending ? '未拉取' : s.lastStatus.replace(/^error:\s*/, '失败 · ')
  return `<article class="card sub-card"><header><div><strong title="${escapeHtml(s.name)}">${escapeHtml(s.name)}</strong><span class="node-count">${s.nodeCount} 节点</span></div><span class="pill ${statusClass}" title="${escapeHtml(s.lastStatus || '未拉取')}">${escapeHtml(statusText)}</span></header>
    <div class="sub-url mono" title="${escapeHtml(maskURL(s.url))}">${escapeHtml(maskURL(s.url))}</div><div class="traffic"><div style="width:${info.percent.toFixed(1)}%"></div></div>
    <dl><div><dt>已用 / 总量</dt><dd>${info.used} / ${info.total}</dd></div><div><dt>上次拉取</dt><dd>${formatTime(s.lastFetch)}</dd></div><div><dt>到期时间</dt><dd>${info.expire}</dd></div><div><dt>间隔 / UA</dt><dd class="clip" title="${escapeHtml(s.ua || '默认 UA')}">${s.intervalHours ? `每 ${s.intervalHours} 小时` : '手动'} · ${escapeHtml(s.ua || '默认 UA')}</dd></div></dl>
    <footer><button data-edit="${escapeHtml(s.id)}" ${ui.busy ? 'disabled' : ''}>编辑</button><button data-refresh="${escapeHtml(s.id)}" data-refresh-name="${escapeHtml(s.name)}" ${ui.busy ? 'disabled' : ''}>刷新</button><button class="danger ghost" data-del="${escapeHtml(s.id)}" ${ui.busy ? 'disabled' : ''}>删除</button></footer></article>`
}
