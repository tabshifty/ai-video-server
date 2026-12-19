// 只据文件名推荐分类，真正的发行匹配仍由后端核对。多号文件不自动选 FC2。
function isFC2File(name) {
  const base = String(name || '').split(/[/\\]/).pop().toUpperCase().replace(/[_. ]/g, '-')
  const ids = new Set()
  const rest = base.replace(/\bFC2-?(?:PPV-?)?(\d{5,9})\b/g, (_, id) => {
    ids.add(id)
    return ' '
  })
  if (ids.size !== 1 || !Number([...ids][0])) return false
  const other = rest.replace(/\b(?:CD|PART|DISC|DISK|DVD|HEVC|AVC|H264|H265|UHD|HD|FPS|MP|BLURAY|WEB|AAC|XVID)-?\d+\b/g, '')
  return !/\b(?:T\d{5,8}|[A-Z]{1,4}\d{1,4}-\d{2,4}[A-Z]?|\d{6}-\d{2,4}|\d*[A-Z]{2,12}-?\d{2,6}[A-Z]?)\b/.test(other)
}

export function categoryForFile(mode, filename) {
  if (mode !== 'auto') return mode || 'japanese'
  return isFC2File(filename) ? 'fc2' : 'japanese'
}

export function categoryForBatch(mode, links) {
  if (mode !== 'auto') return mode || 'japanese'
  return links.length && links.every(item => isFC2File(item.label)) ? 'fc2' : 'japanese'
}

export function categoryHint(names, singleCategory) {
  if (!names.length) return ''
  const count = names.filter(isFC2File).length
  if (!count) return '未识别到明确的 FC2 番号，默认选择日本。'
  if (count === names.length) return '已识别 FC2 番号，按 FC2 入库。'
  return singleCategory
    ? '本批只能使用同一地区。混合文件默认选择日本，建议将 FC2 视频分批入库。'
    : count + ' 个文件按 FC2 入库，其余按日本入库。'
}
