import { describe, expect, it } from 'vitest'

import {
  buildScrapeConfirmPayload,
  buildScrapePreviewPayload
} from './scrapePreview.helpers'

describe('scrapePreview helpers', () => {
  it('adds bypass cache to movie preview payloads by default', () => {
    expect(buildScrapePreviewPayload({
      video_id: 'video-1',
      title: '盗梦空间',
      type: 'movie',
      year: 2010
    })).toEqual({
      video_id: 'video-1',
      title: '盗梦空间',
      type: 'movie',
      year: 2010,
      bypass_cache: true
    })
  })

  it('ignores unknown season and episode fields in confirm payloads', () => {
    expect(buildScrapeConfirmPayload(
      { type: 'movie', season_number: 1, episode_number: 2 },
      { video_id: 'video-1', tmdb_id: 10, title: '盗梦空间', metadata: null }
    )).toEqual({
      video_id: 'video-1',
      tmdb_id: 10,
      external_id: '',
      title: '盗梦空间',
      overview: '',
      poster_url: '',
      backdrop_url: '',
      release_date: '',
      metadata: {}
    })
  })

  it('includes movie backdrop url in confirm payloads', () => {
    expect(buildScrapeConfirmPayload(
      { type: 'movie' },
      {
        video_id: 'video-1',
        tmdb_id: 10,
        title: '盗梦空间',
        poster_url: ' /poster.jpg ',
        backdrop_url: ' /backdrop.jpg ',
        metadata: {}
      }
    )).toMatchObject({
      poster_url: '/poster.jpg',
      backdrop_url: '/backdrop.jpg'
    })
  })
})

it('仅把实际编辑过的电影字段作为人工覆盖值', () => {
  const selected = { tmdb_id: 1, title: 'Hero', overview: 'A story', poster_path: '/poster.jpg' }
  const edit = { ...selected, title: '英雄', poster_url: '/poster.jpg' }
  expect(buildScrapeConfirmPayload({ type: 'movie' }, edit, selected)).toMatchObject({
    title: '英雄', overview: '', poster_url: ''
  })
})
