// 115 云下载列表勾选的纯函数集合：Shift 区间选择只在当前页可见顺序内生效。

export function cloudDownloadRowKey(row) {
  return String(row?.id ?? '').trim()
}

export function findCloudDownloadRowIndex(rows, rowID) {
  const key = String(rowID ?? '').trim()
  if (!key) return -1
  return (Array.isArray(rows) ? rows : []).findIndex((row) => cloudDownloadRowKey(row) === key)
}

// Shift 区间选择：把锚点行到当前行之间的可勾选行整体加入或移出选择。
// 锚点或当前行不在当前页（例如轮询刷新后行已消失）时返回 null，调用方退化为单行勾选。
export function resolveCloudShiftRangeSelection(options) {
  const { rows, anchorID, currentID, selectedIDs, selecting, isSelectable } = options || {}
  const list = Array.isArray(rows) ? rows : []
  const anchorIndex = findCloudDownloadRowIndex(list, anchorID)
  const currentIndex = findCloudDownloadRowIndex(list, currentID)
  if (anchorIndex < 0 || currentIndex < 0) {
    return null
  }
  const selected = new Set(
    (Array.isArray(selectedIDs) ? selectedIDs : [])
      .map((item) => String(item ?? '').trim())
      .filter((item) => item !== '')
  )
  const start = Math.min(anchorIndex, currentIndex)
  const end = Math.max(anchorIndex, currentIndex)
  for (let index = start; index <= end; index += 1) {
    const row = list[index]
    const key = cloudDownloadRowKey(row)
    if (!key) continue
    // 不可勾选的行（无法移入 115 回收站）不参与区间，避免把禁用复选框算进选择。
    if (typeof isSelectable === 'function' && !isSelectable(row, index)) continue
    if (selecting) {
      selected.add(key)
    } else {
      selected.delete(key)
    }
  }
  return Array.from(selected)
}
