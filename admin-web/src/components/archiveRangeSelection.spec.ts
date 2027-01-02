import { expect, it } from 'vitest'
import { createArchiveRangeSelection } from './archiveRangeSelection'

function setup() {
  const selected = new Set<string>()
  const rows = Array.from({ length: 100 }, (_, i) => ({ id: String(i), disabled: i === 3 }))
  const range = createArchiveRangeSelection(
    () => rows.filter(row => !row.disabled),
    row => row.id,
    (row, checked) => { if (checked) selected.add(row.id); else selected.delete(row.id) }
  )
  function click(index: number, shiftKey = false) {
    range.capture({ shiftKey })
    range.toggle(rows[index], !selected.has(rows[index].id))
  }
  return { selected, rows, click, range }
}

it('滚动跨屏连选，跳过禁用项并保留区间外原有选择', () => {
  const { selected, click } = setup()
  click(0)
  click(2)
  click(99, true)
  expect(selected.size).toBe(98)
  expect(selected.has('0')).toBe(true)
  expect(selected.has('1')).toBe(false)
  expect(selected.has('3')).toBe(false)
  expect(selected.has('50')).toBe(true)
})

it('向上或向下按终点状态整段切换，连续 Shift 不移动起点', () => {
  const { selected, click } = setup()
  click(5)
  click(1, true)
  click(8, true)
  click(6, true)
  expect([...selected].sort()).toEqual(['1', '2', '4', '7', '8'])
  click(2)
  click(4, true)
  expect([...selected].sort()).toEqual(['1', '7', '8'])
})

it('无起点或原起点已禁用时只切换当前行，并设置新起点', () => {
  const { selected, click, rows } = setup()
  click(1, true)
  rows[1].disabled = true
  selected.delete('1')
  click(6, true)
  expect([...selected]).toEqual(['6'])
  click(8, true)
  expect([...selected]).toEqual(['6', '7', '8'])
})

it('切换目录、筛选、页码或全选后清除起点，已选项保持不变', () => {
  const { selected, click, range } = setup()
  click(0)
  range.reset()
  click(7, true)
  expect([...selected]).toEqual(['0', '7'])
})

it('按稳定标识和最新显示顺序选取，不沿用刷新前的下标', () => {
  const { selected, click, rows } = setup()
  click(4)
  rows.splice(0, 2)
  click(5, true)
  expect([...selected]).toEqual(['4', '5', '6', '7'])
})
