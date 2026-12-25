export function matchesSeries(show, search, filter) {
  if (!show.title.toLowerCase().includes(search.trim().toLowerCase())) return false
  switch (filter) {
    case '连载中': return !show.completed
    case '已完结': return !!show.completed
    case '缺字幕': return show.ready > show.subtitle_covered
    case '缺集': return show.missing > 0
    case '待处理': return show.pending > 0 || show.repair > 0 || !!show.warnings?.length
    default: return true
  }
}

export function episodeStatus(row) {
  if (row.invalid) return '待修复'
  if (row.file || row.playable) return '已关联'
  if (row.missing) return '缺集'
  return row.air_date ? '未播出' : '待定'
}

export function episodeRequest(action, row, draft, file) {
  const body = { action, revision: row.revision }
  if (action === 'replace') body.token = file?.token
  if (action === 'edit') Object.assign(body, draft)
  return body
}
