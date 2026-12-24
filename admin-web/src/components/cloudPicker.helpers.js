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

// 未知状态、同内容副本和文件夹均不能从选择器回收。
export function canRecycle(row) {
  return Boolean(row.token && !row.folder && row.link === null)
}
