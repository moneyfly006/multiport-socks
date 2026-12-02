import { escapeHtml } from '../escape'

// 轻量二次确认弹窗。
// Wails 的 macOS WKWebView 未实现 window.confirm 的 UIDelegate，原生 confirm 可能静默返回 false，
// 因此统一用挂在 body 上的 DOM 弹窗（不会被打主区每秒重绘影响）。
export interface ConfirmOptions {
  title: string
  message: string
  confirmText?: string
  cancelText?: string
  danger?: boolean
}

let overlay: HTMLDivElement | null = null

export function confirmAction(options: ConfirmOptions): Promise<boolean> {
  return new Promise<boolean>((resolve) => {
    closeConfirm()
    const el = document.createElement('div')
    el.className = 'confirm-overlay'
    el.innerHTML = `
      <section class="confirm-modal" role="dialog" aria-modal="true" aria-label="${escapeHtml(options.title)}">
        <h2>${escapeHtml(options.title)}</h2>
        <p>${escapeHtml(options.message).replace(/\n/g, '<br />')}</p>
        <footer>
          <button type="button" id="confirmCancel">${escapeHtml(options.cancelText || '取消')}</button>
          <button type="button" id="confirmOk" class="${options.danger ? 'danger-solid' : 'primary'}">${escapeHtml(options.confirmText || '确定')}</button>
        </footer>
      </section>`
    const finish = (ok: boolean) => {
      closeConfirm()
      resolve(ok)
    }
    el.addEventListener('click', (event) => {
      if (event.target === el) finish(false)
    })
    el.querySelector<HTMLButtonElement>('#confirmCancel')?.addEventListener('click', () => finish(false))
    el.querySelector<HTMLButtonElement>('#confirmOk')?.addEventListener('click', () => finish(true))
    overlay = el
    document.body.appendChild(el)
  })
}

function closeConfirm(): void {
  if (!overlay) return
  overlay.remove()
  overlay = null
}
