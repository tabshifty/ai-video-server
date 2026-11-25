export function baseName(filename) {
  return String(filename || '').split(/[\\/]/).pop() || ''
}

export function stripExtension(filename) {
  const name = baseName(filename)
  const index = name.lastIndexOf('.')
  return index > 0 ? name.slice(0, index) : name
}

const EPISODE_PATTERNS = [
  /s\d+e(\d+)/i,
  /第\s*(\d+)\s*[集话話]/,
  /(?:^|[^\d])(\d{1,4})\s*$/
]

export function parseEpisodeNo(filename) {
  const name = stripExtension(filename)
  for (const pattern of EPISODE_PATTERNS) {
    const match = name.match(pattern)
    if (match) {
      const value = Number(match[1])
      if (Number.isInteger(value) && value > 0) return value
    }
  }
  return 0
}

export function defaultEpisodeTitle(episodeNo) {
  return episodeNo > 0 ? `第${episodeNo}集` : ''
}

export function resolveRowStates(rows, existingEpisodeNos = []) {
  const existing = new Set((existingEpisodeNos || []).map((value) => Number(value)).filter((value) => value > 0))
  const seen = new Set()
  return rows.map((row) => {
    const episodeNo = Number(row.episodeNo) || 0
    let state = 'new'
    if (!Number.isInteger(episodeNo) || episodeNo <= 0) {
      state = 'invalid'
    } else if (seen.has(episodeNo)) {
      state = 'duplicate'
    } else if (existing.has(episodeNo)) {
      state = 'replace'
    }
    if (episodeNo > 0) seen.add(episodeNo)
    return { ...row, episodeNo, state }
  })
}

export function buildDramaUploadRows(files, existingEpisodeNos = []) {
  const rows = (files || []).map((file) => {
    const episodeNo = parseEpisodeNo(file.name)
    return {
      file,
      filename: file.name,
      episodeNo,
      title: defaultEpisodeTitle(episodeNo)
    }
  })
  return resolveRowStates(rows, existingEpisodeNos)
}

export const dramaRowStateLabels = {
  new: '新增',
  replace: '替换',
  duplicate: '集号重复',
  invalid: '待填集号'
}

export function hasBlockingDramaRows(rows) {
  return (rows || []).some((row) => row.state === 'invalid' || row.state === 'duplicate')
}

export function countReplaceRows(rows) {
  return (rows || []).filter((row) => row.state === 'replace').length
}

export function buildDramaUploadOrder(rows) {
  return [...(rows || [])].sort((a, b) => a.episodeNo - b.episodeNo)
}
