import { refreshLogs, logs, ui } from '../state'
import { escapeHtml } from '../escape'

export function renderLogs(root: HTMLElement) {
  const showLines = ui.showLineNumbers
  // 用户正在向上翻历史日志时不要强行拽回底部。
  const prevBox = root.querySelector<HTMLElement>('.logbox')
  const atBottom = !prevBox || prevBox.scrollHeight - prevBox.scrollTop - prevBox.clientHeight < 24
  root.innerHTML = `
    <section class="page-heading"><div><span class="eyebrow">Application events</span><h1>运行日志</h1><p>只保留当前会话的关键事件和 mihomo 警告，不记录浏览内容。最新内容在底部。</p></div><button id="reload">刷新日志</button></section>
    <div class="log-meta">
      <label class="check"><input id="showLines" type="checkbox" ${showLines ? 'checked' : ''} /> 显示行号</label>
      <span>${logs.length} 行</span>
    </div>
    <div class="logbox" role="log" aria-live="polite">${
      logs.length
        ? logs
            .map(
              (line, index) =>
                `<div class="log-line${showLines ? '' : ' no-lines'}">${showLines ? `<span>${String(index + 1).padStart(3, '0')}</span>` : ''}<code>${escapeHtml(line)}</code></div>`,
            )
            .join('')
        : '<div class="empty">暂无日志</div>'
    }</div>`
  root.querySelector('#reload')?.addEventListener('click', () => {
    void refreshLogs().catch(() => undefined)
  })
  root.querySelector<HTMLInputElement>('#showLines')?.addEventListener('change', (e) => {
    ui.showLineNumbers = (e.target as HTMLInputElement).checked
    renderLogs(root)
  })
  const box = root.querySelector<HTMLElement>('.logbox')
  if (box && atBottom) box.scrollTop = box.scrollHeight
}
