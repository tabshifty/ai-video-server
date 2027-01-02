export function selectedAVs(rows) {
  return rows.filter(row => row?.type === 'av' && row.id)
}

export function managedSubtitle(rows) {
  return rows.find(row => row.source_type === 'uploaded' && row.status === 'ready' &&
    row.language_code === 'zh-CN' && row.format === 'srt' &&
    /^[0-9a-f-]{36}$/.test(row.metadata?.ai_job || '') &&
    /^[0-9a-f]{64}$/.test(row.metadata?.sha256 || ''))
}

export const activeJob = job => ['queued', 'running', 'cancelling'].includes(job?.state)

const stages = {
  extract: '提取音频', upload: '传送音频', queued: '等待 M6', waiting: '等待连接',
  haas: '日语识别', vad: '检测人声', cohere: '补充识别', merge: '合并日文稿',
  translate: '翻译中文', cleanup: '整理结果', receive: '回传并关联'
}
export function jobLabel(job) {
  if (job.state === 'running') return stages[job.stage] || '正在准备'
  return ({ queued: '排队中', cancelling: '正在取消', cancelled: '已取消', failed: '失败', completed: '已完成' })[job.state] || '状态未知'
}

export function submissionSummary(items) {
  const reasons = new Map()
  for (const item of items) {
    if (item.skipped) reasons.set(item.skipped, (reasons.get(item.skipped) || 0) + 1)
  }
  const count = items.filter(item => item.job_id).length
  return ['已提交 ' + count + ' 部', ...Array.from(reasons, ([why, n]) => n + ' 部跳过（' + why + '）')].join('，')
}
