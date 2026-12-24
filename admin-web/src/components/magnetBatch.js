export const magnetModes = {
  only: '仅下载',
  smart: '智能入库',
  all: '全部入库'
}

function normalizeHash(value) {
  if (/^[0-9a-f]{40}$/i.test(value)) return value.toLowerCase()
  if (!/^[a-z2-7]{32}$/i.test(value)) return ''
  const alphabet = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'
  const bits = [...value.toUpperCase()].map(c => alphabet.indexOf(c).toString(2).padStart(5, '0')).join('')
  return bits.match(/.{4}/g).map(n => parseInt(n, 2).toString(16)).join('')
}

export function parseMagnets(text) {
  const matches = text.replace(/&amp;/gi, '&').replace(/magnet:\?/gi, '\nmagnet:?')
    .match(/magnet:\?[^\s<>"'，。；【】（）《》、：]+/gi) || []
  const seen = new Set()
  const links = []
  let duplicates = 0
  let invalid = 0
  for (const raw of matches) {
    const link = raw.replace(/[),.;\]}]+$/, '')
    const query = new URLSearchParams(link.slice(8))
    const hash = query.getAll('xt').filter(v => /^urn:btih:/i.test(v))
      .map(v => normalizeHash(v.slice(9))).find(Boolean)
    if (!hash || new TextEncoder().encode(link).length > 8192) invalid++
    else if (seen.has(hash)) duplicates++
    else {
      seen.add(hash)
      links.push(link)
    }
  }
  return { links, invalid, duplicates, overflow: links.length > 50 }
}

export function memberStatus(row) {
  if (['failed', 'blocked'].includes(row.status) || row.state === 'failed') return '失败'
  if (row.status !== 'completed') return '下载中'
  if (row.state !== 'ready') return '扫描中'
  if (!row.files.length) return '无视频'
  if (row.files.every(f => f.linked)) return '已关联'
  if (row.files.every(f => f.linked || f.suspect) && row.files.some(f => f.linked)) return '已关联'
  return '待关联'
}

export function suggestedFiles(rows) {
  return rows.filter(r => r.state === 'ready').flatMap(r => r.files.filter(f => !f.suspect && !f.linked))
}
