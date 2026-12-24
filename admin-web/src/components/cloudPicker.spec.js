import { describe, expect, it } from 'vitest'
import { canRecycle, driveStatus, filterDriveRows, reconcileDriveSelection } from './cloudPicker.helpers'

const folder = { id: '1', folder: true }
const fresh = { id: '2', token: 'new', link: null }
const linked = { id: '3', link: { match: 'file_id', video_id: 'video1' } }
const duplicate = { id: '4', link: { match: 'sha1', video_id: 'video1' } }
const rows = [folder, fresh, linked, duplicate]

describe('115 网盘选择', () => {
  it('区分文件关联和内容重复，目录与两类已入库文件不可选', () => {
    expect(rows.map(row => driveStatus(row).label)).toEqual(['', '未关联', '已关联', '内容重复'])
    expect(rows.map(row => driveStatus(row).selectable)).toEqual([false, true, false, false])
  })
  it('筛选时保留目录，不把关联状态未知的文件标为未关联', () => {
    expect(filterDriveRows(rows, false)).toEqual(rows)
    expect(filterDriveRows([...rows, { id: '5' }], true)).toEqual([folder, fresh])
  })
  it('刷新后移除已经入库的选择、更新令牌，保留其他页及目录同号的选择', () => {
    const other = { id: '5', token: 'keep' }
    const sameID = { id: folder.id, token: 'file' }
    const selected = [other, { id: '2', token: 'old' }, { id: '3' }, { id: '4' }, sameID]
    expect(reconcileDriveSelection(selected, rows)).toEqual([other, fresh, sameID])
    expect(selected).toHaveLength(5)
  })
})

it('只允许移入已确认未关联且有有效令牌的文件', () => {
  expect([...rows, { token: 'unknown' }, { link: null }].map(canRecycle)).toEqual([false, true, false, false, false, false])
})

it('非视频附件可单独回收，不可加入选片结果', () => {
  const attachment = { ...fresh, other: true, name: '字幕.srt' }
  expect(driveStatus(attachment).selectable).toBe(false)
  expect(canRecycle(attachment)).toBe(true)
  expect(filterDriveRows([attachment, linked], true)).toEqual([attachment])
})
