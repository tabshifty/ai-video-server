import { describe, expect, it } from 'vitest'

import {
  AV_POSTER_CROP_MODE_OPTIONS,
  AV_SITE_OPTIONS,
  enableJapaneseSource,
  usesAVProfile,
  cloudWesternSources,
  buildAVSelectionPayload,
  applyAVScrapeConfig,
  applyAVManualScrapeRouteQuery,
  buildAVManualScrapeConfirmPayload,
  buildAVManualScrapePreviewPayload,
  buildAVScrapeConfigPayload
} from './avManualScrape.helpers'

describe('avManualScrape helpers', () => {
  it('exposes all MDCx migrated AV sites', () => {
    expect(AV_SITE_OPTIONS).toEqual(expect.arrayContaining([
      'theporndb',
      'javdb',
      'jav321',
      'javstash', 'r18dev',
      'avwiki',
      'xcity',
      'mgstage',
      'fc2cmadb',
      'fc2ppvdb',
      'fc2club',
      'fc2',
      'fc2hub'
    ]))
  })

  it('builds preview payload with cache bypass and site hints', () => {
    expect(buildAVManualScrapePreviewPayload({
      video_id: 'video-1',
      title: 'SSIS-123',
      site_category: 'japanese',
      site_source: 'javlibrary',
      bypass_cache: true
    })).toEqual({
      video_id: 'video-1',
      title: 'SSIS-123',
      site_category: 'japanese',
      site_source: 'javlibrary',
      bypass_cache: true
    })
  })

  it('builds confirm payload with explicit site routing', () => {
    expect(buildAVManualScrapeConfirmPayload(
      { video_id: 'video-1', site_category: 'fc2', site_source: 'fc2club' },
      { external_id: 'abc123', title: 'FC2-123456', metadata: null }
    )).toEqual({
      video_id: 'video-1',
      external_id: 'abc123',
      title: 'FC2-123456',
      overview: '',
      poster_url: '',
      release_date: '',
      site_category: 'fc2',
      site_source: 'fc2club',
      metadata: {}
    })
  })

  it('hydrates manual scrape form inputs from route query', () => {
    const form = {}
    const edit = {}

    applyAVManualScrapeRouteQuery(form, edit, {
      video_id: 'video-1',
      external_id: 'MXGS-888'
    })

    expect(form).toEqual({
      video_id: 'video-1',
      title: 'MXGS-888'
    })
    expect(edit).toEqual({
      external_id: 'MXGS-888'
    })
  })

  it('builds config payload from comma separated site order', () => {
    expect(buildAVScrapeConfigPayload({
      enabled_sites: ['javdb', 'theporndb'],
      fc2_order: 'fc2, fc2club',
      western_order: 'theporndb, javdb',
      japanese_order: 'javdb, javlibrary',
      poster_crop_enabled: false,
      poster_crop_mode: 'portrait_center'
    })).toEqual({
      enabled_sites: ['javdb', 'theporndb'],
      category_site_order: {
        fc2: ['fc2', 'fc2club'],
        western: ['theporndb', 'javdb'],
        japanese: ['javdb', 'javlibrary']
      },
      poster_crop_enabled: false,
      poster_crop_mode: 'portrait_center'
    })
  })

  it('only accepts the three allowed poster crop modes in config payload', () => {
    expect(AV_POSTER_CROP_MODE_OPTIONS).toEqual([
      'portrait_center',
      'portrait_left',
      'portrait_right'
    ])

    expect(buildAVScrapeConfigPayload({
      poster_crop_mode: 'portrait_left'
    }).poster_crop_mode).toBe('portrait_left')

    expect(buildAVScrapeConfigPayload({
      poster_crop_mode: 'portrait_right'
    }).poster_crop_mode).toBe('portrait_right')

    expect(buildAVScrapeConfigPayload({
      poster_crop_mode: 'unexpected-mode'
    }).poster_crop_mode).toBe('portrait_center')
  })

  it('applies remote config into editable form state', () => {
    const form = {}
    applyAVScrapeConfig(form, {
      enabled_sites: ['javdb', 'fc2'],
      category_site_order: {
        fc2: ['fc2', 'fc2club'],
        western: ['theporndb'],
        japanese: ['javdb', 'javlibrary']
      },
      poster_crop_enabled: true,
      poster_crop_mode: 'portrait_center'
    })

    expect(form).toEqual({
      enabled_sites: ['javdb', 'fc2'],
      fc2_order: 'fc2, fc2club',
      western_order: 'theporndb',
      japanese_order: 'javdb, javlibrary',
      poster_crop_enabled: true,
      poster_crop_mode: 'portrait_center'
    })
  })

  it('falls back to portrait_center when remote crop mode is empty or invalid', () => {
    const form = {}
    applyAVScrapeConfig(form, {
      poster_crop_mode: 'unexpected-mode'
    })
    expect(form.poster_crop_mode).toBe('portrait_center')

    applyAVScrapeConfig(form, {
      poster_crop_mode: 'portrait_right'
    })
    expect(form.poster_crop_mode).toBe('portrait_right')

    applyAVScrapeConfig(form, {})
    expect(form.poster_crop_mode).toBe('portrait_center')
  })
})

describe('手动保存 AV 资料', () => {
  it('云端及已关联视频走共享资料，未关联本地视频和待确认视频保留原确认流程', () => {
    const ready = { type: 'av', status: 'ready' }
    expect(usesAVProfile({ ...ready, cloud_only: true })).toBe(true)
    expect(usesAVProfile({ ...ready, metadata: { source: 'cloud_drive' } })).toBe(true)
    expect(usesAVProfile(ready, { revision: 1 })).toBe(true)
    expect(usesAVProfile(ready, { revision: 0 })).toBe(false)
    expect(usesAVProfile({ ...ready, status: 'av_scrape_pending' }, { revision: 2 })).toBe(false)
  })

  it('只提交人工改动和核对过的版本，不把预览元数据写入视频', () => {
    const data = { profile: { id: 'empty', revision: 0 }, code: 'ABC-1', original_code: 'ABC-001',
      matches: [{ id: 'same', revision: 8 }] }
    const candidate = { selection_key: 'key', overview: '简介', metadata: { source: 'origin' } }
    const edit = { title: '修改', overview: '简介', poster_url: '不可信地址' }
    expect(buildAVSelectionPayload(data, 'same', candidate, edit)).toEqual({
      action: 'adopt', profile: 'empty', revision: 0, code: 'ABC-001', selection_key: 'key',
      target: 'same', target_revision: 8, separate: false, fields: { title: '修改' }
    })
    expect(buildAVSelectionPayload(data, 'new', null, edit).separate).toBe(true)
  })
})

it('添加 R18.dev 时保留现有站点与顺序，重复操作不追加', () => {
  const form = { enabled_sites: ['javdb'], japanese_order: 'javdb, jav321' }
  enableJapaneseSource(form, 'r18dev')
  enableJapaneseSource(form, 'r18dev')
  expect(form.enabled_sites).toEqual(['javdb', 'r18dev'])
  expect(form.japanese_order).toBe('javdb, jav321, r18dev')
  form.japanese_order = ''
  enableJapaneseSource(form, 'r18dev')
  expect(form.japanese_order).toBe('')
})

it('启用 JAVStash 时优先查询且保留原有站点顺序', () => {
  const form = { enabled_sites: ['javdb'], japanese_order: 'javdb, jav321' }
  enableJapaneseSource(form, 'javstash')
  enableJapaneseSource(form, 'javstash')
  expect(form.enabled_sites).toEqual(['javstash', 'javdb'])
  expect(form.japanese_order).toBe('javstash, javdb, jav321')
})

it('仅对已启用的 115 欧美影片显示 StashDB，不污染其它分类的选站列表', () => {
  const target = { stashdb_enabled: true, video: { cloud_only: true, metadata: { site_category: 'western' } } }
  const sites = ['theporndb', 'stashdb']
  expect(cloudWesternSources(target, '', sites)).toEqual(['stashdb', 'theporndb'])
  expect(cloudWesternSources(target, 'fc2', sites)).toEqual(['theporndb'])
  expect(cloudWesternSources(null, '', sites)).toEqual(['theporndb'])
  expect(cloudWesternSources({ ...target, stashdb_enabled: false }, '', sites)).toEqual(['theporndb'])
})
