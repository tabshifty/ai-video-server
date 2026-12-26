import { describe, it, expect } from 'vitest'
import { collectionRow, selectedAdditions, collectionKey, collectionMode, rowHasAdditions } from './archiveCollections'

const base = { video_collection_ids: ['zip'], tags: ['整包'] }
const spring = { kind: 'video', name: '春游', id: 'v', active: true }
const summer = { kind: 'image', name: '夏日', id: 'i', active: true }
const catalog = new Map([
  ['video:整包', { kind: 'video', name: '整包', id: 'zip', active: true }],
  ['video:春游', spring], ['image:夏日', summer]
])
const target = { id: 'a', name: '第一组', suggested_name: '春游', videos: 1, images: 2, tags: ['整包', '公园'] }
const checked = () => ({ ...collectionRow(target, base, base, catalog), selected: true })

describe('智能整理分组配置', () => {
  it('勾选后才追加，视频复用，图片新建，不重复提交已有标签', () => {
    const row = collectionRow(target, base, base, catalog)
    expect(selectedAdditions([row], catalog, base).changes).toEqual([])
    row.selected = true
    const result = selectedAdditions([row], catalog, base)
    expect(result.changes).toEqual([{ group_id: 'a', video: { id: 'v' }, image: { name: '春游' }, tags: ['公园'] }])
    expect(result.created).toEqual(['图片 · 春游'])
    expect(result.reused).toBe(1)
  })
  it('已有同名优先于千问润色，新建配套图集沿用已有名称', () => {
    const row = collectionRow({ ...target, rule_name: '春游', suggested_name: '公园春游' }, base, base, catalog)
    expect(row.video).toMatchObject({ mode: 'existing', existing: { id: 'v' } })
    expect(row.image).toMatchObject({ mode: 'create', name: '春游' })
    expect(row.tags).toEqual(['公园'])
  })
  it('纯图组不建视频合集，已有专属目标不自动再建', () => {
    const image = collectionRow({ ...target, videos: 0 }, base, base)
    expect(image.video.mode).toBe('skip')
    expect(image.tags).toEqual([])
    const configured = collectionRow(target, { ...base, image_collection_ids: ['i'] }, base)
    expect(configured.image.mode).toBe('skip')
    expect(configured.kept.image).toEqual(['i'])
  })
  it('选择已有时仅提交选中编号，未选择或清空时不会把搜索字或建议名提交为新建', () => {
    const row = checked()
    row.image.mode = 'existing'
    const incomplete = selectedAdditions([row], catalog, base)
    expect(incomplete.error).toContain('请选择')
    expect(incomplete.reused).toBe(0)
    row.image.existing = summer
    const result = selectedAdditions([row], catalog, base)
    expect(result.changes[0].image).toEqual({ id: 'i' })
    expect(result.created).toEqual([])
    row.image.existing = null
    expect(selectedAdditions([row], catalog, base).changes).toEqual([])
  })
  it('逐项跳过可保留另一侧的复用，也可仅追加标签，全部跳过不写空配置', () => {
    const row = checked()
    row.image.mode = 'skip'
    expect(selectedAdditions([row], catalog, base).changes).toEqual([{ group_id: 'a', video: { id: 'v' }, tags: ['公园'] }])
    row.video.mode = 'skip'
    expect(selectedAdditions([row], catalog, base).changes).toEqual([{ group_id: 'a', tags: ['公园'] }])
    row.tags = []
    expect(rowHasAdditions(row)).toBe(false)
    expect(selectedAdditions([row], catalog, base)).toEqual({ changes: [], created: [], reused: 0, error: '' })
  })
  it('本次不新建对全部页面生效，保留复用和标签，关闭后原建议仍可用', () => {
    const row = checked()
    const other = { ...collectionRow({ ...target, id: 'b', suggested_name: '夜游', tags: [] }, base, base), selected: true }
    expect(collectionMode(row.image, true)).toBe('skip')
    expect(rowHasAdditions(other, true)).toBe(false)
    const result = selectedAdditions([row, other], catalog, base, true)
    expect(result.changes).toEqual([{ group_id: 'a', video: { id: 'v' }, tags: ['公园'] }])
    expect(result.created).toEqual([])
    expect(selectedAdditions([row, other], catalog, base).created).toHaveLength(3)
  })
  it('新建只提交输入名称，切换后忽略旧编号，不会把同名新建悄悄改成复用', () => {
    const row = checked()
    row.video.mode = 'create'
    row.video.name = '  '
    expect(selectedAdditions([row], catalog, base).error).toContain('请输入')
    row.video.name = '春游'
    expect(selectedAdditions([row], catalog, base).error).toContain('已有')
    row.video.name = ' 山谷  清晨 '
    expect(selectedAdditions([row], catalog, base).changes[0].video).toEqual({ name: '山谷 清晨' })
  })
  it('禁止把共用、已分配、停用或重名的合集当作不同分组的专属目标', () => {
    const row = checked()
    expect(collectionKey('video', '  Foo  BAR ')).toBe('video:foo bar')
    expect(selectedAdditions([row, { ...row, id: 'b' }], catalog, base).error).toBeTruthy()
    for (const variant of [{ active: false }, { assigned: true }, { id: 'new' }]) {
      expect(selectedAdditions([row], new Map([['video:春游', { ...spring, ...variant }]]), base).error).toBeTruthy()
    }
    row.video.existing = catalog.get('video:整包')
    expect(selectedAdditions([row], catalog, base).error).toContain('共用')
  })
})
