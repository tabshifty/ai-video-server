// 每个列表独立保存起点。只读当前顺序，避免轮询刷新或虚拟滚动后沿用旧下标。
export function createArchiveRangeSelection<T>(
  selectable: () => readonly T[],
  key: (row: T) => string,
  apply: (row: T, checked: boolean) => void
) {
  let anchor: string | undefined
  let shift = false

  // Element Plus 的 change 只有勾选状态和原生 change 事件，在点击捕获阶段读取修饰键。
  function capture(event: Pick<MouseEvent, 'shiftKey'>) {
    shift = event.shiftKey
  }

  function reset() {
    anchor = undefined
    shift = false
  }

  function toggle(row: T, checked: boolean) {
    const rows = selectable()
    const start = shift && anchor !== undefined ? rows.findIndex(item => key(item) === anchor) : -1
    shift = false
    const id = key(row)
    const end = rows.findIndex(item => key(item) === id)
    if (end < 0) return
    if (start < 0) {
      anchor = id
      apply(row, checked)
      return
    }
    for (let i = Math.min(start, end); i <= Math.max(start, end); i++) apply(rows[i], checked)
  }

  return { capture, toggle, reset }
}
