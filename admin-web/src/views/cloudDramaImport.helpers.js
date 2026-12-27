const ACTIVE_IMPORT_STATUSES = ['queued', 'hashing', 'copying', 'creating']
const DONE_IMPORT_STATUSES = ['imported', 'skipped_existing']

// 已经进入媒体库（或正在进入）的任务不再提供短剧导入，避免同一份素材重复入库。
export function canStartDramaImport(row) {
  if (!row || row.protocol === 'drive' || row.status !== 'completed' || row.local_file_deleted_at) return false
  if (row.drama_import) return false
  const status = String(row.import?.status || '').toLowerCase()
  return !ACTIVE_IMPORT_STATUSES.includes(status) && !DONE_IMPORT_STATUSES.includes(status)
}

export function dramaImportStatusMeta(row) {
  const batch = row?.drama_import
  if (!batch) return null
  const status = String(batch.status || '')
  if (['queued', 'extracting', 'importing'].includes(status)) return { label: '短剧导入中', tone: 'warning' }
  if (status === 'completed') return { label: '短剧已导入', tone: 'success' }
  if (status === 'partial') return { label: '短剧部分导入', tone: 'warning' }
  return { label: '短剧导入失败', tone: 'danger' }
}

export function dramaImportLabel(row) {
  const batch = row?.drama_import
  if (!batch) return ''
  if (ACTIVE_IMPORT_STATUSES.includes(batch.status)) return '短剧导入中'
  if (batch.status === 'completed') return '查看短剧导入'
  if (batch.status === 'extracting' || batch.status === 'importing') return '短剧导入中'
  return '短剧导入未完成'
}
