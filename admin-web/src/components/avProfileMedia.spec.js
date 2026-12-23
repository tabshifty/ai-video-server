import { expect, it } from 'vitest'
import { avMediaOptions, avSortedImages } from './avProfileMedia'

it('过滤重复主图并保留原始索引，预告片单列', () => {
  const { images, trailers } = avMediaOptions([
    { site: 'javdb', fields: { poster_url: '图一', thumb_url: '图一', extrafanart: '图一、图二、图二、图三', trailer_url: '片一' } },
    { site: 'jav321', fields: { poster_url: '图四', thumb_url: '图三', trailer_url: '片一' } },
  ])
  expect(images.map(({ site, field, index }) => [site, field, index])).toEqual([
    ['javdb', 'poster_url', 0], ['jav321', 'poster_url', 0], ['jav321', 'thumb_url', 0], ['javdb', 'extrafanart', 1],
  ])
  expect(trailers).toHaveLength(1)
  expect(trailers[0].field).toBe('trailer_url')
})

it('按实际像素从高到低排列图片并排除视频，不影响原缓存顺序', () => {
  const list = [{ kind: 'still', width: 200, height: 300 }, { kind: 'trailer' }, { kind: 'cover', width: 800, height: 620 }]
  expect(avSortedImages(list).map((a) => a.kind)).toEqual(['cover', 'still'])
  expect(list[0].kind).toBe('still')
})

it('候选图片携带任务和候选下标，重复图优先保留成功来源', () => {
  const { images } = avMediaOptions([
    { site: '甲', fields: { poster_url: '主图' } },
    { job_id: 8, site: '乙', choice: 0, fields: { poster_url: '主图', release_date: '2025-01-01', extrafanart: '主图、剧照' } },
  ])
  expect(images).toHaveLength(2)
  expect(images[0].job_id).toBeUndefined()
  expect(images[1]).toMatchObject({ job_id: 8, choice: 0, index: 1, title: '候选 1 · 2025-01-01 · 剧照 2' })
})
