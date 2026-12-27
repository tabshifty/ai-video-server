import { buildEd2kIngestPayload, cleanEd2kIngestTitle } from '../views/ed2kIngest.helpers'

const folder = { label: '', selectable: false }
const other = { label: '其他文件', selectable: false, type: 'info' }
const unlinked = { label: '未关联', selectable: true, type: 'info' }
const linked = { label: '已关联', selectable: false, type: 'success' }
const duplicate = { label: '内容重复', selectable: false, type: 'warning' }
const unknown = { label: '状态未知', selectable: false, type: 'info' }

export function driveStatus(file) {
  if (file.folder) return folder
  if (file.link === null) return file.other ? other : unlinked
  if (file.link?.match === 'file_id') return linked
  if (file.link?.match === 'sha1') return duplicate
  return unknown
}

export function filterDriveRows(rows, unlinkedOnly) {
  return unlinkedOnly ? rows.filter(row => row.folder || row.link === null) : rows
}

// 搜索、翻页和返回目录时，仅用本页视频更新已选文件，保留其他页的选择。
export function reconcileDriveSelection(selected, rows) {
  const files = new Map(rows.filter(row => !row.folder).map(row => [row.id, row]))
  return selected.flatMap(file => {
    const current = files.get(file.id)
    if (!current) return [file]
    return driveStatus(current).selectable ? [current] : []
  })
}

// 文件编号跨搜索和目录保持稳定，回到同一文件时改用新的短期令牌。
export function selectDrivePage(selected, rows, checked) {
  const files = new Map(selected.map(file => [file.id, file]))
  for (const row of rows) {
    if (!row.token || !driveStatus(row).selectable) continue
    if (!checked) files.delete(row.id)
    else if (files.has(row.id) || files.size < 50) files.set(row.id, row)
  }
  return [...files.values()]
}

export function driveIngestItems(files) {
  return files.map(({ token, name }) => ({ token, label: name, title: cleanEd2kIngestTitle(name) }))
}

export function buildDriveIngestPayload(items, form) {
  const { links, ...preset } = buildEd2kIngestPayload({
    form: { ...form, videoType: 'short', cloudOnly: false }, links: items
  })
  return { ...preset, files: links.map(({ title }, index) => ({ token: items[index].token, title })) }
}

// 未知状态、同内容副本和文件夹均不能从选择器回收。
export function canRecycle(row) {
  return Boolean(row.token && !row.folder && row.link === null)
}

// 只接受当前可见列表里的有效令牌，翻页后不能沿用上页勾选。
export function driveRecycleTargets(rows, tokens) {
  const files = new Map()
  for (const row of rows) {
    if (canRecycle(row) && (!tokens || tokens.has(row.token))) files.set(row.id, row)
  }
  return [...files.values()]
}

// 逐个调用原有回收接口。只认明确成功的回执，超时等不确定结果不自动重发。
export async function recycleDriveFiles(files, move) {
  const moved = []
  const failures = []
  for (const [index, file] of files.entries()) {
    try {
      const result = await move(file.token, index)
      if (result?.deleted !== true) throw new Error('请核对 115 回收站')
      moved.push(file.id)
    } catch (e) {
      failures.push(file.name + ' · ' + (e?.message || '请核对 115 回收站'))
    }
  }
  return { moved, failures }
}
