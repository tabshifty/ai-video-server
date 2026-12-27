import { describe, expect, it } from 'vitest'
import { selectDrivePage, driveIngestItems, buildDriveIngestPayload, canRecycle, driveRecycleTargets, recycleDriveFiles, driveStatus, filterDriveRows, reconcileDriveSelection } from './cloudPicker.helpers'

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

describe('115 批量回收', () => {
  const attachment = { id: '5', name: '字幕.srt', token: 'sub', link: null, other: true }
  const page = [
    fresh, attachment, { ...folder, token: 'dir', link: null }, { ...linked, token: 'linked' },
    { ...duplicate, token: 'copy' }, { token: 'unknown' }, { link: null }, fresh
  ]

  it('全选本页只包含可回收的文件，排除已关联、重复、未知、目录和缺少令牌的项', () => {
    expect(driveRecycleTargets(page)).toEqual([fresh, attachment])
    expect(driveRecycleTargets(page, new Set(['sub', 'copy', 'linked']))).toEqual([attachment])
    expect(driveRecycleTargets(page, new Set())).toEqual([])
  })

  it('不沿用其他页、旧令牌或已关联的勾选', () => {
    const selected = new Set(['old', 'sub', 'elsewhere'])
    expect(driveRecycleTargets([fresh, { ...attachment, link: linked.link }], selected)).toEqual([])
  })

  it('依次处理，单条拒绝或结果未知时不重发，保留失败原因并继续后续文件', async () => {
    const video = { ...fresh, name: '视频.mp4' }
    const unknown = { ...video, id: '6', token: 'pending', name: '待确认.mp4' }
    const events = []
    const result = await recycleDriveFiles([video, unknown, attachment], async token => {
      events.push(token)
      await Promise.resolve()
      events.push('完成 ' + token)
      if (token === 'new') throw new Error('文件已关联')
      return { deleted: token === 'sub' }
    })
    expect(events).toEqual(['new', '完成 new', 'pending', '完成 pending', 'sub', '完成 sub'])
    expect(result.moved).toEqual([attachment.id])
    expect(result.failures).toEqual(['视频.mp4 · 文件已关联', '待确认.mp4 · 请核对 115 回收站'])
  })
})

describe('115 短视频本地批量入库', () => {
  it('跨搜索和分页全选只增减本页可选视频，排除文件夹、附件、已关联及无令牌的文件', () => {
    const earlier = { id: '8', token: 'earlier', link: null }
    const page = [...rows, fresh, { id: '6', token: 'sidecar', other: true, link: null }, { id: '7', link: null }]
    expect(selectDrivePage([earlier], page, true)).toEqual([earlier, fresh])
    expect(selectDrivePage([earlier, fresh], page, false)).toEqual([earlier])
    const full = Array.from({ length: 50 }, (_, i) => ({ id: 'old' + i }))
    expect(selectDrivePage(full, page, true)).toEqual(full)
  })

  it('文件名按 ED2K 规则清洗，短视频预设仅发送令牌与标题，不允许携带其他入库方式', () => {
    const files = [{ ...fresh, name: 'www.98t.la@海边_日落.mp4' }, { id: '9', token: 'other', name: '清晨.mkv' }]
    const items = driveIngestItems(files)
    const form = { videoType: 'movie', cloudOnly: true, preIngest: true, tags: [' 海边 '], collectionIDs: ['group'], actorNames: ['演员'], imageCollectionID: 'album', target: {id: '1'} }
    expect(items[0].label).toBe(files[0].name)
    const result = buildDriveIngestPayload(items, form)
    expect(result).toEqual({
      title_mode: 'filename', uniform_title: '', video_type: 'short', site_category: '', description: '', tags: ['海边'],
      actor_ids: [], actor_names: ['演员'], collection_ids: ['group'], image_collection_id: 'album',
      files: [{ token: 'new', title: '海边 日落' }, { token: 'other', title: '清晨' }]
    })
    const uniform = buildDriveIngestPayload(items, { ...form, titleMode: 'uniform', uniformTitle: ' 旅行 ' })
    expect(uniform.uniform_title).toBe('旅行')
    expect(uniform.files[0]).toEqual({ token: 'new', title: '' })
  })
})
