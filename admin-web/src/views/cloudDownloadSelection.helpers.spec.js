import { describe, expect, it } from 'vitest'
import {
  cloudDownloadRowKey,
  findCloudDownloadRowIndex,
  resolveCloudShiftRangeSelection
} from './cloudDownloadSelection.helpers'

const rows = [
  { id: 1 },
  { id: 2 },
  { id: 3 },
  { id: 4 },
  { id: 5 }
]

describe('115 云下载列表 Shift 区间选择 helpers', () => {
  it('按行 id 定位当前页顺序', () => {
    expect(cloudDownloadRowKey({ id: 7 })).toBe('7')
    expect(cloudDownloadRowKey({})).toBe('')
    expect(findCloudDownloadRowIndex(rows, 3)).toBe(2)
    expect(findCloudDownloadRowIndex(rows, '3')).toBe(2)
    expect(findCloudDownloadRowIndex(rows, 99)).toBe(-1)
    expect(findCloudDownloadRowIndex(rows, '')).toBe(-1)
  })

  it('向下 Shift 勾选时把锚点到当前行整体加入选择', () => {
    expect(resolveCloudShiftRangeSelection({
      rows,
      anchorID: 2,
      currentID: 4,
      selectedIDs: ['2'],
      selecting: true,
      isSelectable: () => true
    })).toEqual(['2', '3', '4'])
  })

  it('向上 Shift 勾选同样覆盖整段区间', () => {
    expect(resolveCloudShiftRangeSelection({
      rows,
      anchorID: 5,
      currentID: 3,
      selectedIDs: ['5'],
      selecting: true,
      isSelectable: () => true
    })).toEqual(['5', '3', '4'])
  })

  it('Shift 取消勾选时把整段区间移出选择，其余已选保持不变', () => {
    expect(resolveCloudShiftRangeSelection({
      rows,
      anchorID: 1,
      currentID: 3,
      selectedIDs: ['1', '2', '3', '5'],
      selecting: false,
      isSelectable: () => true
    })).toEqual(['5'])
  })

  it('区间内的不可勾选行被跳过', () => {
    expect(resolveCloudShiftRangeSelection({
      rows,
      anchorID: 1,
      currentID: 4,
      selectedIDs: ['1'],
      selecting: true,
      isSelectable: (row) => row.id !== 3
    })).toEqual(['1', '2', '4'])
  })

  it('锚点或当前行不在当前页时返回 null，退化为单行勾选', () => {
    expect(resolveCloudShiftRangeSelection({
      rows,
      anchorID: 99,
      currentID: 3,
      selectedIDs: ['3'],
      selecting: true,
      isSelectable: () => true
    })).toBeNull()
    expect(resolveCloudShiftRangeSelection({
      rows,
      anchorID: 1,
      currentID: '',
      selectedIDs: [],
      selecting: true,
      isSelectable: () => true
    })).toBeNull()
    expect(resolveCloudShiftRangeSelection({})).toBeNull()
  })
})
