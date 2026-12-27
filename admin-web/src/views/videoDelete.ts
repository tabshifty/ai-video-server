import { confirmAction, selectionPreview } from '../utils/confirmAction'
import { h, ref } from 'vue'
import { ElCheckbox } from 'element-plus'

type VideoRow = { id: string, title: string, cloud_linked?: boolean, cloud_only?: boolean }

// 每次打开都重新收集已关联的视频，取消弹窗会中断调用方的删除流程。
export async function confirmVideoDelete(rows: VideoRow[]): Promise<string[]> {
  const linked = rows.filter(row => row.cloud_linked || row.cloud_only).map(row => row.id)
  const recycle = ref(false)
  const single = rows.length === 1
  const question = single
    ? `删除视频「${rows[0].title || rows[0].id}」？`
    : `删除选中的 ${rows.length} 条视频？本次选择包括${selectionPreview(rows)}。`
  const impact = '视频记录及对应的本地原片、转码文件、封面和字幕将被删除，无法在后台恢复。'
  const label = single
    ? '同时将关联的 115 云盘文件移入回收站'
    : `同时将关联的 ${linked.length} 个 115 云盘文件移入回收站`
  const message = () => h('div', { style: { overflowWrap: 'anywhere' } }, [
    h('p', question + impact),
    h(ElCheckbox, {
      modelValue: recycle.value,
      'onUpdate:modelValue': (value) => { recycle.value = value === true },
      style: { height: 'auto', margin: 'var(--space-3) 0', whiteSpace: 'normal' }
    }, { default: () => h('span', { style: { lineHeight: 1.5 } }, label) }),
    h('p', { style: { color: recycle.value ? 'var(--danger)' : 'var(--text-secondary)', fontSize: 'var(--text-small)' } },
      recycle.value ? '云盘文件移入 115 回收站，恢复期限以云盘为准。' : '默认保留 115 云盘文件。')
  ])
  await confirmAction(linked.length ? message : question + impact, single ? '删除视频' : '批量删除视频')
  return recycle.value ? linked : []
}

type DeleteResult = { video_id: string, deleted: boolean, cloud_recycled?: boolean, message?: string }
type BatchDeleteResult = { success_count: number, failure_count: number, results: DeleteResult[] }

export function batchDeleteFeedback(data: BatchDeleteResult, requested: number) {
  const items = data.results || []
  const recycled = items.filter(item => item.cloud_recycled === true).length
  const failures = items.filter(item => !item.deleted)
  let message = `已删除 ${data.success_count} 条视频`
  if (recycled) message += `，${recycled} 个 115 云盘文件已移入回收站`
  if (data.failure_count) {
    const summary = failures.slice(0, 3).map(item => item.message || item.video_id).join('；')
    message += `，删除失败 ${data.failure_count} 条${summary ? `：${summary}` : ''}`
  } else if (recycled < requested) {
    message += '，未确认全部 115 文件的回收结果，请核对'
  }
  return { type: data.failure_count || recycled < requested ? 'warning' : 'success', message }
}
