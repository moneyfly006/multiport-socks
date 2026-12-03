import { api } from '../api'
import { escapeHtml } from '../escape'
import { act, app, appVersion, toast, ui } from '../state'
import { formatVersion } from '../types'
import { confirmAction } from './confirm'
import { openUpdateDialog } from './update'

// 设置页有未保存改动时，主入口会跳过整页重绘，避免 1s 轮询把用户输入冲掉。
export let settingsDirty = false

export function renderSettings(root: HTMLElement) {
  settingsDirty = false
  const s = app.settings
  root.innerHTML = `
    <section class="page-heading"><div><span class="eyebrow">Runtime preferences</span><h1>设置</h1><p>网络入口只绑定 127.0.0.1。更改起始端口后建议重启内核，确认全部端口按新段位监听。</p></div></section>
    <form id="settings" class="settings-form">
      <section class="card setting-section">
        <header><div><h2>端口与订阅</h2><p>控制固定端口段和订阅更新频率。</p></div></header>
        <div class="setting-row"><div><strong>起始端口</strong><small>范围 20000–48000，避开 49152–65535 系统临时端口段。保存后重启内核生效。</small></div><input name="basePort" type="number" min="20000" max="48000" value="${s.basePort}" required /></div>
        <div class="setting-row"><div><strong>订阅刷新间隔</strong><small>刷新会保留既有节点的端口，不会漂移。</small></div><select name="refreshHours">
          <option value="0" ${s.refreshHours === 0 ? 'selected' : ''}>手动</option>
          ${[1, 6, 12, 24].map((h) => `<option value="${h}" ${s.refreshHours === h ? 'selected' : ''}>每 ${h} 小时</option>`).join('')}
        </select></div>
      </section>
      <section class="card setting-section">
        <header><div><h2>出口实测与 DNS</h2><p>通过每个本地 mixed 端口验证真实出口 IP 与国家。</p></div></header>
        <div class="setting-row"><div><strong>自动出口实测</strong><small>关闭后仍可在出口页手动执行。</small></div><label class="switch"><input type="checkbox" name="enableProbe" ${s.enableProbe ? 'checked' : ''} /><span></span></label></div>
        <div class="setting-row"><div><strong>实测间隔</strong><small>建议 10–30 分钟，避免对节点产生过多请求。</small></div><div class="input-suffix"><input name="probeMinutes" type="number" min="1" max="180" value="${s.probeMinutes}" /><span>分钟</span></div></div>
        <div class="setting-row"><div><strong>DNS 模式</strong><small>fake-ip 性能优先；redir-host 兼容性优先。</small></div><select name="dnsMode"><option value="fake-ip" ${s.dnsMode === 'fake-ip' ? 'selected' : ''}>fake-ip</option><option value="redir-host" ${s.dnsMode === 'redir-host' ? 'selected' : ''}>redir-host</option></select></div>
      </section>
      <section class="card setting-section">
        <header><div><h2>系统集成</h2><p>控制窗口关闭行为；托盘菜单可重新显示主窗口或停止代理。</p></div></header>
        <div class="setting-row disabled"><div><strong>开机自启 <span class="version-tag">v0.2</span></strong><small>登录系统后自动启动应用。</small></div><label class="switch"><input type="checkbox" disabled /><span></span></label></div>
        <div class="setting-row"><div><strong>关闭窗口时保留后台代理</strong><small>开启：点关闭按钮只隐藏窗口，端口继续运行，可从菜单栏托盘恢复；关闭：直接退出应用。<b>本项修改在下次启动生效</b>。无论开关如何，Cmd+Q、程序坞「退出」、托盘「退出」都会立即退出。</small></div><label class="switch"><input type="checkbox" name="minimizeToTray" ${s.minimizeToTray ? 'checked' : ''} /><span></span></label></div>
      </section>
      <section class="card setting-section" id="about">
        <header><div><h2>关于</h2><p>版本信息、自动更新与本地数据管理。</p></div></header>
        <div class="setting-row"><div><strong>应用版本</strong><small>当前安装的 SOCKS矩阵 版本；可以立即检查更新。</small></div><div class="about-actions"><span class="mono">${escapeHtml(appVersion ? formatVersion(appVersion) : 'v0.3.4')}</span><button type="button" id="aboutCheck">检查更新</button></div></div>
        <div class="setting-row"><div><strong>内核版本</strong><small>内嵌 mihomo 内核，随应用一起发布，无需单独安装。</small></div><div class="about-actions"><span class="mono about-kernel">${escapeHtml(app.kernelVersion || 'mihomo')}</span></div></div>
        <div class="setting-row"><div><strong>数据目录</strong><small>订阅、节点、端口映射、设置与内核缓存都保存在这里。</small></div><button type="button" id="aboutDir">打开数据目录</button></div>
        <div class="setting-row"><div><strong>清除本地数据 / 缓存</strong><small>删除订阅、节点、端口映射、设置、内核缓存与更新临时文件。操作不可撤销，需要二次确认。</small></div><button type="button" id="aboutClean" class="danger">清除本地数据</button></div>
        <div class="setting-row"><div><strong>退出应用</strong><small>立即停止内核、释放全部端口并退出进程。也可以使用 Cmd+Q 或程序坞右键「退出」。</small></div><button type="button" id="aboutQuit" class="danger">退出应用</button></div>
        <div class="setting-row about-uninstall"><div><strong>卸载应用</strong><small>macOS：把 SOCKS矩阵.app 拖到废纸篓，再点上方「清除本地数据」删除订阅、节点、端口映射与缓存。<br />Windows：删除 multiport-socks.exe（免安装程序），再点「清除本地数据」。</small></div></div>
      </section>
      <div class="settings-actions"><button class="primary large" type="submit" ${ui.busy ? 'disabled' : ''}>${ui.busy === 'save' ? '<span class="spinner"></span> 保存中' : '保存设置'}</button><button type="button" id="openDir">打开数据目录</button><span>更改起始端口后建议重启内核（停止 → 启动）确认新端口。</span></div>
    </form>`

  root.querySelector('#settings')?.addEventListener('input', () => {
    settingsDirty = true
  })
  root.querySelector('#settings')?.addEventListener('change', () => {
    settingsDirty = true
  })
  root.querySelector('#settings')?.addEventListener('submit', (e) => {
    e.preventDefault()
    const fd = new FormData(e.target as HTMLFormElement)
    const basePort = Number(fd.get('basePort') || s.basePort)
    if (!Number.isInteger(basePort) || basePort < 20000 || basePort > 48000) {
      toast('起始端口必须在 20000–48000 之间', 'err')
      return
    }
    const next = {
      ...s,
      basePort,
      refreshHours: Number(fd.get('refreshHours') ?? s.refreshHours),
      enableProbe: fd.get('enableProbe') === 'on',
      probeMinutes: Number(fd.get('probeMinutes') || s.probeMinutes),
      dnsMode: String(fd.get('dnsMode') || s.dnsMode),
      minimizeToTray: fd.get('minimizeToTray') === 'on',
    }
    settingsDirty = true
    const saveBtn = root.querySelector<HTMLButtonElement>('#settings button[type="submit"]')
    if (saveBtn) {
      saveBtn.disabled = true
      saveBtn.innerHTML = '<span class="spinner"></span> 保存中'
    }
    void act('save', () => api.UpdateSettings(next)).then((ok) => {
      if (!ok) {
        if (saveBtn) {
          saveBtn.disabled = false
          saveBtn.textContent = '保存设置'
        }
        return
      }
      settingsDirty = false
      // 值没变时 pageSignature 不变，paint 不会重建表单；这里必须手动把按钮恢复。
      if (saveBtn) {
        saveBtn.disabled = false
        saveBtn.textContent = '保存设置'
      }
      toast('设置已保存，起始端口变更将在重启内核后生效', 'ok')
    })
  })
  root.querySelector('#openDir')?.addEventListener('click', () => {
    void act('dir', () => api.OpenDataDir(), '已打开数据目录')
  })
  root.querySelector('#aboutCheck')?.addEventListener('click', () => {
    openUpdateDialog()
  })
  root.querySelector('#aboutDir')?.addEventListener('click', () => {
    void act('dir', () => api.OpenDataDir(), '已打开数据目录')
  })
  root.querySelector('#aboutClean')?.addEventListener('click', () => {
    void confirmCleanData()
  })
  root.querySelector('#aboutQuit')?.addEventListener('click', () => {
    void api.QuitApp()
  })
}

// 清除本地数据：DOM 二次确认弹窗（Wails macOS 的 window.confirm 可能不可用）。
async function confirmCleanData(): Promise<void> {
  const confirmed = await confirmAction({
    title: '清除本地数据？',
    message:
      '将删除：订阅、节点、端口映射、设置、内核缓存与更新临时文件。\n此操作不可撤销，清除后需要重新添加订阅才能继续使用。',
    confirmText: '清除本地数据',
    danger: true,
  })
  if (!confirmed) return
  // 允许主区在操作完成后立即重绘（避免设置页未保存状态阻止刷新）。
  settingsDirty = false
  void act('clean', async () => {
    const paths = await api.UninstallData()
    const count = Array.isArray(paths) ? paths.length : 0
    toast(count > 0 ? `已删除 ${count} 项本地数据（订阅 / 节点 / 端口映射 / 缓存）` : '本地数据已清除', 'ok')
  })
}
