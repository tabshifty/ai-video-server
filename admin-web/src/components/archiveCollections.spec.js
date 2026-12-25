import { describe, it, expect } from 'vitest'
import { collectionRow, selectedAdditions, collectionKey } from './archiveCollections'

const base = { video_collection_ids: ['zip'], tags: ['整包'] }
const catalog = new Map([['video:整包', { name: '整包', id: 'zip', active: true }], ['video:春游', { name: '春游', id: 'v', active: true }]])
const target = { id: 'a', name: '第一组', suggested_name: '春游', videos: 1, images: 2, tags: ['整包', '公园'] }
describe('智能整理分组配置', () => {
 it('勾选后才追加，视频复用，图片新建，不重复提交已有标签', () => {
  const row = collectionRow(target, base, base)
  expect(selectedAdditions([row], catalog, base).changes).toEqual([])
  row.selected = true
  const result = selectedAdditions([row], catalog, base)
  expect(result.changes).toEqual([{group_id:'a', video:{id:'v'}, image:{name:'春游'}, tags:['公园']}])
  expect(result.created).toEqual(['图片 · 春游'])
  expect(result.reused).toBe(1)
 })
 it('已有同名优先于千问润色，新建配套图集沿用已有名称', () => {
  const row = collectionRow({...target, rule_name: '春游', suggested_name:'公园春游'}, base, base, catalog)
  expect(row.video).toBe('春游')
  expect(row.image).toBe('春游')
  expect(row.tags).toEqual(['公园'])
 })
 it('纯图组不建视频合集，已有专属目标不自动再建', () => {
  const image = collectionRow({...target, videos:0}, base, base)
  expect(image.video).toBe('')
  expect(image.tags).toEqual([])
  const configured = collectionRow(target, {...base, image_collection_ids:['i']}, base)
  expect(configured.image).toBe('')
 })
 it('禁止把共用、停用或重名的合集当作不同分组的专属目标', () => {
  const row = {...collectionRow(target, base, base), selected:true}
  expect(collectionKey('video','  Foo  BAR ')).toBe('video:foo bar')
  expect(selectedAdditions([row,{...row,id:'b'}],catalog,base).error).toBeTruthy()
  expect(selectedAdditions([{...row,video:'整包'}],catalog,base).error).toBeTruthy()
  expect(selectedAdditions([row],new Map([['video:春游',{active:false}]]),base).error).toBeTruthy()
 })
})
