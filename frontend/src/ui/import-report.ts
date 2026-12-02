import type { ImportResult } from '../api'
import { importSummary } from '../state'
import { escapeHtml } from '../escape'

// 表单下方的批量导入错误明细：只在有失败时出现，最多列 5 条原因。
export function importReportHTML(result: ImportResult): string {
  if (result.failed === 0) return ''
  const shown = result.errors.slice(0, 5)
  const more = result.failed - shown.length
  const list = shown.length
    ? `<ul class="import-errors">${shown.map((err) => `<li>${escapeHtml(err)}</li>`).join('')}</ul>`
    : '<small class="form-help">后端没有返回具体失败原因。</small>'
  return `<div class="error-banner import-report">
    <strong>导入完成：${importSummary(result)}</strong>
    ${list}
    ${more > 0 ? `<small class="form-help">共 ${result.failed} 条失败，仅显示前 ${shown.length} 条。</small>` : ''}
  </div>`
}
