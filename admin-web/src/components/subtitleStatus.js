export function subtitleOrigin(row) {
  if (row.source_type === 'embedded') return '内嵌提取'
  if (!row.metadata?.sidecar_key) return '本地上传'
  return row.metadata.embedded_index != null ? '内嵌提取' : '115 外挂'
}

function hasSubtitles(s) {
  return Boolean(s?.cloud || s?.local || s?.embedded || s?.probed)
}

export function missingSubtitles(row) {
  return row.playable && !!row.subtitles && !row.subtitles.scanning && !hasSubtitles(row.subtitles)
}

export function subtitleCoverage(rows) {
  const playable = rows.filter(e => e.playable)
  return { covered: playable.filter(e => hasSubtitles(e.subtitles)).length, total: playable.length }
}

export function subtitleBadges(s) {
  if (!s) return [{ text: '字幕', tone: 'info' }]
  const badges = []
  const external = (s.cloud || 0) + (s.local || 0)
  const embedded = Math.max(s.embedded || 0, s.probed || 0)
  if (external) badges.push({ text: '外挂 ' + external, tone: 'success' })
  if (embedded) badges.push({ text: '内嵌 ' + embedded, tone: 'primary' })
  if (s.sup) badges.push({ text: 'SUP', tone: 'success' })
  if (s.scanning) badges.push({ text: '扫描中', tone: 'warning' })
  else if (s.failed) badges.push({ text: '扫描失败', tone: 'danger' })
  if (!badges.length) badges.push({ text: '未关联', tone: 'info' })
  return badges
}

export function subtitleDescription(s, cloud) {
  if (!s) return '管理字幕'
  const parts = [`115 外挂 ${s.cloud} 条`, `本地上传 ${s.local} 条`, `内嵌提取 ${s.embedded} 条`]
  if (cloud) parts.push(s.probed == null ? '原画内嵌未探测' : `原画已探测到 ${s.probed} 条内嵌字幕`)
  if (s.failed) parts.push('扫描失败，可在字幕管理中重试')
  return parts.join(' · ')
}
