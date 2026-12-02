import { api } from '../api'
import { act, app, copyText, emit, importSummary, manualNodeIDs, refreshManualNodeIDs, toast, ui, watchProbe, type CopyFormat } from '../state'
import type { PortView } from '../types'
import { escapeHtml } from '../escape'
import { confirmAction } from './confirm'
import { renderAwaitingParse, renderOnboarding } from './onboarding'

// 搜索防抖 timer 必须提到模块级：切页时要能取消，否则延时回调会把当前页覆盖成端口表。
let portsSearchTimer = 0

export function cancelPortsSearchDebounce(): void {
  if (portsSearchTimer) {
    window.clearTimeout(portsSearchTimer)
    portsSearchTimer = 0
  }
}

function filtered(): PortView[] {
  const q = ui.search.trim().toLowerCase()
  return app.ports.filter((p) => {
    if (ui.country && p.countryCode !== ui.country) return false
    if (!q) return true
    return `${p.port} ${p.name} ${p.country} ${p.countryCode} ${p.protocol} ${p.exitIp} ${p.server}`
      .toLowerCase()
      .includes(q)
  })
}

function lineOf(p: PortView, fmt: CopyFormat): string {
  switch (fmt) {
    case 'socks5h':
      return `socks5h://127.0.0.1:${p.port}`
    case 'hostport':
      return `127.0.0.1:${p.port}`
    case 'csv':
      return `${p.port},${csvCell(p.country)},${p.countryCode},${p.exitIp || ''}`
    case 'json':
      return JSON.stringify({
        port: p.port,
        country: p.country,
        countryCode: p.countryCode,
        exitIp: p.exitIp,
        name: p.name,
        protocol: p.protocol,
      })
    default:
      return `socks5://127.0.0.1:${p.port}`
  }
}

function csvCell(value: string): string {
  return /[",\n]/.test(value) ? `"${value.replace(/"/g, '""')}"` : value
}

function bulkText(rows: PortView[], fmt: CopyFormat): string {
  if (fmt === 'json') return JSON.stringify(rows.map((p) => JSON.parse(lineOf(p, 'json'))), null, 2)
  const lines = rows.map((p) => lineOf(p, fmt))
  if (fmt === 'csv') lines.unshift('端口,国家,国家码,实测出口IP')
  return lines.join('\n')
}

function countryOptions(): Array<{ label: string; code: string }> {
  const map = new Map<string, string>()
  for (const p of app.ports) {
    if (p.countryCode && p.countryCode !== 'XX' && !map.has(p.countryCode)) {
      map.set(p.countryCode, `${p.flag || ''} ${p.country || p.countryCode}`.trim())
    }
  }
  return [...map.entries()]
    .map(([code, label]) => ({ label, code }))
    .sort((a, b) => a.label.localeCompare(b.label, 'zh-CN'))
}

// 节点标注国家与实际出口国家是否一致；兼容后端返回国家名或 ISO 二字码。
function mismatch(p: PortView): boolean {
  // 节点本身没有标注国家（未知 / XX 哨兵值）时不参与"虚标"判定。
  if (!p.countryCode || p.countryCode === 'XX' || p.country === '未知') return false
  const actual = (p.exitCountry || '').trim().toLowerCase()
  if (!actual || !p.exitIp) return false
  const expected = [p.country, p.countryCode, p.flag]
    .map((v) => (v || '').trim().toLowerCase())
    .filter(Boolean)
  return !expected.includes(actual)
}

// 首次启动（空态）时 onboarding 表单会在导入成功后切到端口列表；
// 把这次批量导入的失败明细带到出口页顶部，避免错误原因随着表单一起消失。
function importBanner(): string {
  const report = ui.onboardingImport
  if (!report || report.failed === 0) return ''
  const shown = report.errors.slice(0, 5)
  return `<div class="error-banner import-banner">
    <div class="import-banner-head"><strong>上次批量导入：${importSummary(report)}</strong><button type="button" id="dismissImport">知道了</button></div>
    ${shown.length ? `<ul class="import-errors">${shown.map((err) => `<li>${escapeHtml(err)}</li>`).join('')}</ul>` : ''}
  </div>`
}

export function renderPorts(root: HTMLElement) {
  void refreshManualNodeIDs()
  if (!app.subscriptions.length && !app.ports.length) {
    renderOnboarding(root)
    return
  }
  if (!app.ports.length) {
    renderAwaitingParse(root)
    return
  }

  const options = countryOptions()
  // 之前选中的国家如果已经不存在于数据里，自动回到「全部国家」，避免列表恒空且无法清除。
  if (ui.country && !options.some((o) => o.code === ui.country)) ui.country = ''
  const rows = filtered()
  root.innerHTML = `
    ${!app.running ? `<section class="ready-card">
      <div><span class="eyebrow">解析完成</span><h2>${app.nodeCount} 个节点 / ${app.countryCount} 个国家</h2><p>端口映射已生成并持久化，启动后所有 mixed 端口同时支持 SOCKS5 与 HTTP。</p></div>
      <button id="startNow" class="primary large" ${ui.busy ? 'disabled' : ''}>${ui.busy === 'start' ? '<span class="spinner"></span> 启动中' : '生成端口并启动'}</button>
    </section>` : ''}
    ${app.lastError ? `<div class="error-banner">${escapeHtml(app.lastError)}</div>` : ''}
    ${importBanner()}
    <div class="toolbar ports-toolbar">
      <input id="search" aria-label="搜索出口" placeholder="搜索端口 / 国家 / 节点名 / IP" value="${escapeHtml(ui.search)}" />
      <select id="country" aria-label="国家筛选">
        <option value="">全部国家 (${app.countryCount})</option>
        ${options
          .map(
            (o) =>
              `<option value="${escapeHtml(o.code)}" ${ui.country === o.code ? 'selected' : ''}>${escapeHtml(o.label)}</option>`,
          )
          .join('')}
      </select>
      <select id="fmt" aria-label="复制格式">
        <option value="socks5" ${ui.copyFormat === 'socks5' ? 'selected' : ''}>socks5://127.0.0.1:PORT</option>
        <option value="socks5h" ${ui.copyFormat === 'socks5h' ? 'selected' : ''}>socks5h://127.0.0.1:PORT</option>
        <option value="hostport" ${ui.copyFormat === 'hostport' ? 'selected' : ''}>127.0.0.1:PORT</option>
        <option value="csv" ${ui.copyFormat === 'csv' ? 'selected' : ''}>CSV</option>
        <option value="json" ${ui.copyFormat === 'json' ? 'selected' : ''}>JSON</option>
      </select>
      <button id="copyAll" ${rows.length ? '' : 'disabled'}>复制全部 <span class="count">${rows.length}</span></button>
      <button id="probe" ${app.running && !app.probing && !ui.busy ? '' : 'disabled'}>${app.probing ? '<span class="spinner"></span> 实测中' : '出口实测'}</button>
    </div>
    <div class="table-wrap ports-table">
      <table>
        <thead><tr><th>端口</th><th>国家</th><th>节点</th><th>协议</th><th>实测出口 IP</th><th>延迟</th><th>状态</th><th></th></tr></thead>
        <tbody>${rows.length ? rows.map(rowHTML).join('') : '<tr><td colspan="8" class="empty">没有匹配的端口</td></tr>'}</tbody>
      </table>
    </div>`

  bindTable(root, rows)
}

function bindTable(root: HTMLElement, rows: PortView[]) {
  root.querySelector('#dismissImport')?.addEventListener('click', () => {
    ui.onboardingImport = null
    emit()
  })
  root.querySelector('#startNow')?.addEventListener('click', () => {
    void act('start', () => api.Start(), '端口已启动')
  })
  // 搜索防抖：输入时只记状态，停顿 150ms 后再重建表格，避免每敲一个字都重绘 100+ 行。
  const search = root.querySelector<HTMLInputElement>('#search')
  search?.addEventListener('input', () => {
    ui.search = search.value
    cancelPortsSearchDebounce()
    portsSearchTimer = window.setTimeout(() => {
      portsSearchTimer = 0
      if (ui.page !== 'ports') return // 已经切页：丢弃这次延时渲染，避免覆盖其它页面
      renderPorts(root)
      const next = root.querySelector<HTMLInputElement>('#search')
      if (next) {
        next.focus()
        next.setSelectionRange(ui.search.length, ui.search.length)
      }
    }, 150)
  })
  root.querySelector<HTMLSelectElement>('#country')?.addEventListener('change', (e) => {
    ui.country = (e.target as HTMLSelectElement).value
    renderPorts(root)
  })
  root.querySelector<HTMLSelectElement>('#fmt')?.addEventListener('change', (e) => {
    ui.copyFormat = (e.target as HTMLSelectElement).value as CopyFormat
    renderPorts(root)
  })
  root.querySelector('#copyAll')?.addEventListener('click', async () => {
    // 不要用渲染时闭包里的 rows：探测过程中出口 IP 已变化，批量复制会拿到旧数据。
    const current = filtered()
    if (!current.length) return
    try {
      await copyText(bulkText(current, ui.copyFormat))
      toast(`已复制 ${current.length} 条出口（${formatLabel(ui.copyFormat)}，当前筛选）`, 'ok')
    } catch (err) {
      toast(String(err), 'err')
    }
  })
  root.querySelector('#probe')?.addEventListener('click', () => {
    void act('probe', async () => {
      await api.ProbeAll()
      watchProbe()
    }, '出口实测已开始')
  })
  root.querySelectorAll<HTMLButtonElement>('[data-delete-node]').forEach((btn) => {
    btn.addEventListener('click', () => {
      const nodeId = btn.dataset.deleteNode || ''
      const node = app.ports.find((port) => port.nodeId === nodeId)
      if (!nodeId || !node) return
      void confirmAction({
        title: '删除手动节点',
        message: `删除${node.name}？\n对应本地端口 ${node.port} 将被释放，且无法自动恢复。`,
        confirmText: '删除',
        danger: true,
      }).then((ok) => {
        if (!ok) return
        void act('deleteNode', () => api.DeleteNode(nodeId), '手动节点已删除').then((done) => {
          if (done) void refreshManualNodeIDs(true)
        })
      })
    })
  })
  root.querySelectorAll<HTMLButtonElement>('[data-copy]').forEach((btn) => {
    btn.addEventListener('click', async () => {
      const port = Number(btn.dataset.copy)
      const p = app.ports.find((x) => x.port === port)
      if (!p) return
      try {
        await copyText(lineOf(p, ui.copyFormat))
        toast(`端口 ${port} 已复制`, 'ok')
      } catch (err) {
        toast(String(err), 'err')
      }
    })
  })
}

function formatLabel(fmt: CopyFormat): string {
  switch (fmt) {
    case 'socks5h':
      return 'socks5h'
    case 'hostport':
      return 'host:port'
    case 'csv':
      return 'CSV'
    case 'json':
      return 'JSON'
    default:
      return 'socks5'
  }
}

function hintText(p: PortView): string {
  const bad = mismatch(p)
  const exitInfo = p.exitIp
    ? `实测出口 ${p.exitIp} · ${p.exitCountry || '未知国家'}`
    : p.state === 'online'
      ? '尚未实测出口'
      : '节点不可用'
  return p.err || (bad ? `虚标：节点标注 ${p.countryCode || p.country}，${exitInfo}` : exitInfo)
}

// dynKey 描述一行里会随轮询变化的所有字段；key 相同即跳过该行 DOM 更新。
function dynKey(p: PortView): string {
  return [p.name, p.protocol, p.country, p.flag, p.state, p.exitIp, p.exitCountry, p.latencyMs, p.probeMs || 0, p.err || '', p.countryCode, manualNodeIDs.has(p.nodeId) ? 1 : 0].join('|')
}

function stateLabelOf(p: PortView): string {
  return p.state === 'online' ? '在线' : p.state === 'error' ? '失败' : '离线'
}

function rowHTML(p: PortView): string {
  const bad = mismatch(p)
  const manual = manualNodeIDs.has(p.nodeId)
  const hint = hintText(p)
  return `<tr class="${bad ? 'mismatch' : ''}" data-port="${p.port}" data-k="${escapeHtml(dynKey(p))}" title="${escapeHtml(hint)}">
    <td class="mono port"><strong>${p.port}</strong></td>
    <td data-f="country"><span class="flag">${escapeHtml(p.flag || '')}</span> ${escapeHtml(p.country || '未知')}${bad ? '<span class="warning-tag">虚标</span>' : ''}</td>
    <td class="clip" data-f="name" title="${escapeHtml(p.name)}">${escapeHtml(p.name)}${manual ? '<span class="manual-tag">手动</span>' : ''}</td>
    <td data-f="protocol"><span class="protocol">${escapeHtml(p.protocol)}</span></td>
    <td class="mono" data-f="exit">${escapeHtml(p.exitIp || '—')}${p.exitIp && p.exitCountry ? `<span class="exit-cc">${escapeHtml(p.exitCountry)}</span>` : ''}</td>
    <td class="latency ${p.latencyMs > 300 ? 'slow' : ''}" data-f="latency" title="出口链路延迟（TLS 往返）${p.latencyMs || '-'}ms${p.probeMs ? ` · 出口实测全链路 ${p.probeMs}ms` : ''}">${p.latencyMs ? `${p.latencyMs}ms` : '—'}</td>
    <td data-f="status"><span class="status" title="${escapeHtml(hint)}"><i class="state-dot ${p.state}" title="${escapeHtml(hint)}"></i>${stateLabelOf(p)}</span></td>
    <td><div class="row-actions"><button class="copy-row" data-copy="${p.port}" data-f="copy" title="${escapeHtml(lineOf(p, ui.copyFormat))}">复制</button>${manual ? `<button class="delete-row" data-delete-node="${escapeHtml(p.nodeId)}">删除</button>` : ''}</div></td>
  </tr>`
}

// updatePortsDynamic 只改变化了的单元格（出口 IP/延迟/状态/虚标），
// 不重建表格：这是 100+ 节点滚动不卡的关键。
export function updatePortsDynamic(root: HTMLElement): void {
  const tbody = root.querySelector('tbody')
  if (!tbody) return
  const rows = filtered()
  const trs = Array.from(tbody.querySelectorAll<HTMLTableRowElement>('tr[data-port]'))
  if (trs.length !== rows.length) {
    renderPorts(root)
    return
  }
  for (let i = 0; i < rows.length; i++) {
    if (Number(trs[i].dataset.port) !== rows[i].port) {
      renderPorts(root)
      return
    }
  }
  const manualDeleteChanged = rows.some((p, i) => manualNodeIDs.has(p.nodeId) !== !!trs[i].querySelector('[data-delete-node]'))
  if (manualDeleteChanged) {
    renderPorts(root)
    return
  }
  for (let i = 0; i < rows.length; i++) updateRow(trs[i], rows[i])
  const count = root.querySelector('#copyAll .count')
  if (count) count.textContent = String(rows.length)
}

function updateRow(tr: HTMLTableRowElement, p: PortView): void {
  const key = dynKey(p)
  if (tr.dataset.k === key) return
  tr.dataset.k = key
  const bad = mismatch(p)
  tr.classList.toggle('mismatch', bad)
  const hint = hintText(p)
  tr.title = hint
  const country = tr.querySelector<HTMLElement>('[data-f="country"]')
  if (country) {
    country.innerHTML = `<span class="flag">${escapeHtml(p.flag || '')}</span> ${escapeHtml(p.country || '未知')}${bad ? '<span class="warning-tag">虚标</span>' : ''}`
  }
  const exit = tr.querySelector<HTMLElement>('[data-f="exit"]')
  if (exit) {
    exit.innerHTML = `${escapeHtml(p.exitIp || '—')}${p.exitIp && p.exitCountry ? `<span class="exit-cc">${escapeHtml(p.exitCountry)}</span>` : ''}`
  }
  const latency = tr.querySelector<HTMLElement>('[data-f="latency"]')
  if (latency) {
    latency.classList.toggle('slow', p.latencyMs > 300)
    latency.title = `出口链路延迟（TLS 往返）${p.latencyMs || '-'}ms${p.probeMs ? ` · 出口实测全链路 ${p.probeMs}ms` : ''}`
    latency.textContent = p.latencyMs ? `${p.latencyMs}ms` : '—'
  }
  const status = tr.querySelector<HTMLElement>('[data-f="status"]')
  if (status) {
    status.innerHTML = `<span class="status" title="${escapeHtml(hint)}"><i class="state-dot ${p.state}" title="${escapeHtml(hint)}"></i>${stateLabelOf(p)}</span>`
  }
  const nameCell = tr.querySelector<HTMLElement>('[data-f="name"]')
  if (nameCell) {
    nameCell.innerHTML = `${escapeHtml(p.name)}${manualNodeIDs.has(p.nodeId) ? '<span class="manual-tag">手动</span>' : ''}`
    nameCell.title = p.name
  }
  const protocolCell = tr.querySelector<HTMLElement>('[data-f="protocol"]')
  if (protocolCell) protocolCell.innerHTML = `<span class="protocol">${escapeHtml(p.protocol)}</span>`
  const copy = tr.querySelector<HTMLButtonElement>('[data-f="copy"]')
  if (copy) copy.title = lineOf(p, ui.copyFormat)
}

