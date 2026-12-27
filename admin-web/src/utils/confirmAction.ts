import { ElMessageBox } from 'element-plus'
import type { VNode } from 'vue'

let nextDialog = 0

// Element Plus 关闭 autofocus 后只聚焦对话框。焦点陷阱就绪后再聚焦本次弹窗的取消键。
export function actionOptions(action = '确认删除', danger = true) {
  const cancelButtonClass = `admin-cancel-${++nextDialog}`
  if (typeof window !== 'undefined') {
    window.requestAnimationFrame(() => {
      document.querySelector<HTMLButtonElement>(`.${cancelButtonClass}`)?.focus({ preventScroll: true })
    })
  }
  return {
    type: 'warning' as const,
    autofocus: false,
    cancelButtonClass,
    confirmButtonType: danger ? 'danger' as const : 'primary' as const,
    confirmButtonText: action,
    cancelButtonText: '取消',
    closeOnClickModal: false
  }
}

// 取消和关闭沿用 ElMessageBox 的拒绝语义，调用方只有在明确确认后才可提交。
export function confirmAction(message: string | (() => VNode), title: string, action?: string, danger = true) {
  return ElMessageBox.confirm(message, title, actionOptions(action, danger))
}

export function selectionPreview(rows: { id: string, title?: string }[]) {
  const names = rows.slice(0, 5).map(item => `「${item.title?.trim() || item.id}」`)
  return names.join('、') + (rows.length > names.length ? ` 等 ${rows.length} 项` : '')
}
