import { describe, expect, it, vi } from 'vitest'
import { readFileSync } from 'node:fs'
import {
  avCollectionChanges,
  joinedAVCollectionIDs,
  buildAVManualScrapeRoute,
  buildMovieManualScrapeRoute,
  buildStuckScrapeRoute,
  canPreviewVideoStatus,
  canManuallyEditVideoStatus,
  createVideoBuiltInViews,
  formatVideoDuration,
  getManualVideoStatusOptions,
  getManualVideoStatusValue,
  getVideoStatusMeta,
  getVideoThumbnailPlaceholder,
  isStaleDetailRequest,
  nextDetailRequestToken,
  normalizeVideoViewSnapshot,
  getVideoThumbnailURL,
  shouldShowVideoThumbnail,
  shouldShowStuckScrapeAction,
  subtitleUploadAccept,
  teardownPreviewPlayer
} from './videoList.helpers'

describe('videoList helpers', () => {
  it('回显 AV 合集，只提交变更并允许全部移出', () => {
    const options = [{ id: 'a', joined: true, active: false }, { id: 'b', joined: false }, { id: 'c', joined: true }]
    expect(joinedAVCollectionIDs(options)).toEqual(['a', 'c'])
    expect(avCollectionChanges(options, ['c', 'a'])).toBeUndefined()
    expect(avCollectionChanges(options, ['c', 'b'])).toEqual({ add: ['b'], remove: ['a'] })
    expect(avCollectionChanges(options, [])).toEqual({ add: [], remove: ['a', 'c'] })
    expect(avCollectionChanges(undefined, [])).toBeUndefined()
  })

  it('只创建 API 已支持的内置视频视图且不共享列引用', () => {
    const columns = ['title', 'thumbnail', 'status', 'operations']
    const views = createVideoBuiltInViews(columns)

    expect(views.map((item) => [item.id, item.label, item.snapshot.status])).toEqual([
      ['builtin-all', '全部视频', ''],
      ['builtin-processing', '处理中', 'processing'],
      ['builtin-failed', '失败', 'failed']
    ])
    expect(views.every((item) => item.builtIn === true)).toBe(true)
    expect(views[0].snapshot.columns).not.toBe(columns)
    expect(views[0].snapshot.columns).not.toBe(views[1].snapshot.columns)

    views[0].snapshot.columns.pop()
    expect(columns).toEqual(['title', 'thumbnail', 'status', 'operations'])
    expect(views[1].snapshot.columns).toEqual(columns)
  })

  it('规范视频视图快照并排除分页、选择和 Drawer 状态', () => {
    const allowed = ['title', 'thumbnail', 'status', 'operations']
    const defaults = ['title', 'thumbnail', 'status', 'operations']
    const sourceColumns = ['status', 'unknown', 'status', 'title']

    const snapshot = normalizeVideoViewSnapshot({
      q: 'A',
      type: 'movie',
      status: 'ready',
      page: 9,
      selectedRows: ['video-1'],
      detailVisible: true,
      columns: sourceColumns
    }, allowed, defaults)

    expect(snapshot).toEqual({
      q: 'A',
      type: 'movie',
      status: 'ready',
      collection_id: '',
      sort_by: '',
      sort_order: '',
      columns: ['status', 'title', 'operations']
    })
    expect(snapshot.columns).not.toBe(sourceColumns)
    expect(snapshot).not.toHaveProperty('page')
    expect(snapshot).not.toHaveProperty('selectedRows')
    expect(snapshot).not.toHaveProperty('detailVisible')
  })

  it('缺省快照复制默认列并始终保留操作列', () => {
    const allowed = ['title', 'thumbnail', 'status', 'operations']
    const defaults = ['title', 'thumbnail', 'status', 'operations']
    const snapshot = normalizeVideoViewSnapshot({}, allowed, defaults)

    expect(snapshot).toEqual({ q: '', type: '', status: '', collection_id: '', sort_by: '', sort_order: '', columns: defaults })
    expect(snapshot.columns).not.toBe(defaults)
    expect(normalizeVideoViewSnapshot({ columns: ['title'] }, allowed, defaults).columns).toEqual([
      'title',
      'operations'
    ])
  })

  it('保存视图保留时长排序并兼容旧快照', () => {
    const allowed = ['title', 'duration', 'operations']
    const defaults = ['title', 'duration', 'operations']

    expect(normalizeVideoViewSnapshot({ sort_by: 'duration', sort_order: 'desc' }, allowed, defaults)).toMatchObject({
      sort_by: 'duration',
      sort_order: 'desc'
    })
    expect(normalizeVideoViewSnapshot({}, allowed, defaults)).toMatchObject({
      sort_by: '',
      sort_order: ''
    })
  })

  it('保存视图保留合集筛选且旧快照默认不限制合集', () => {
    const id = '11111111-1111-4111-8111-111111111111'
    expect(normalizeVideoViewSnapshot({ collection_id: id }, [], []).collection_id).toBe(id)
    expect(normalizeVideoViewSnapshot({}, [], []).collection_id).toBe('')
  })

  it('格式化视频时长并将未知值显示为横线', () => {
    expect(formatVideoDuration(0)).toBe('--')
    expect(formatVideoDuration(null)).toBe('--')
    expect(formatVideoDuration(65)).toBe('00:01:05')
    expect(formatVideoDuration(360000)).toBe('100:00:00')
  })

  it('includes non-ready workflow status labels and tag types', () => {
    expect(getVideoStatusMeta('av_scrape_pending')).toEqual({
      label: '欧美 AV 待确认',
      tagType: 'warning'
    })
    expect(getVideoStatusMeta('pending_delete')).toEqual({
      label: '待删除',
      tagType: 'danger'
    })
  })

  it('returns only editable manual status options', () => {
    expect(getManualVideoStatusOptions()).toEqual([
      { value: 'uploaded', label: '已上传' },
      { value: 'scraping', label: '刮削中' },
      { value: 'av_scrape_pending', label: '欧美 AV 待确认' },
      { value: 'ready', label: '可播放' },
      { value: 'failed', label: '失败' }
    ])
  })

  it('blocks manual edits for processing and pending delete', () => {
    expect(canManuallyEditVideoStatus('processing')).toBe(false)
    expect(canManuallyEditVideoStatus('pending_delete')).toBe(false)
    expect(canManuallyEditVideoStatus('ready')).toBe(true)
  })

  it('omits locked statuses from the manual update payload value', () => {
    expect(getManualVideoStatusValue('processing')).toBe('')
    expect(getManualVideoStatusValue('pending_delete')).toBe('')
    expect(getManualVideoStatusValue('ready')).toBe('ready')
  })

  it('allows admin preview for ready and pending delete videos only', () => {
    expect(canPreviewVideoStatus('ready')).toBe(true)
    expect(canPreviewVideoStatus('pending_delete')).toBe(true)
    expect(canPreviewVideoStatus('processing')).toBe(false)
  })

  it('tears down the preview player and releases the media source', () => {
    const pause = vi.fn()
    const removeAttribute = vi.fn()
    const load = vi.fn()
    const player = {
      pause,
      removeAttribute,
      load,
      src: 'https://example.com/video.mp4'
    }

    teardownPreviewPlayer(player)

    expect(pause).toHaveBeenCalledTimes(1)
    expect(removeAttribute).toHaveBeenCalledWith('src')
    expect(player.src).toBe('')
    expect(load).toHaveBeenCalledTimes(1)
  })

  it('ignores null players and partial player objects', () => {
    expect(() => teardownPreviewPlayer(null)).not.toThrow()
    expect(() => teardownPreviewPlayer({ src: 'blob:1' })).not.toThrow()
  })

  it('keeps detail request token stable for the active detail request', () => {
    const requestToken = nextDetailRequestToken(4)

    expect(requestToken).toBe(5)
    expect(isStaleDetailRequest(5, requestToken)).toBe(false)
    expect(isStaleDetailRequest(6, requestToken)).toBe(true)
  })

  it('does not invalidate the active detail request while opening the drawer', () => {
    const source = readFileSync(new URL('./VideoList.vue', import.meta.url), 'utf8')
    const showDetailBlock = source
      .split('async function showDetail(row)')[1]
      .split('async function refreshPlayURL')[0]
    const refreshPlayURLBlock = source
      .split('async function refreshPlayURL')[1]
      .split('function resetSubtitleState')[0]

    expect(showDetailBlock).toContain('nextDetailRequestToken(')
    expect(showDetailBlock).toContain('handleDetailClose({ invalidateToken: false })')
    expect(showDetailBlock).toContain('resetDetailState({ invalidateToken: false })')
    expect(showDetailBlock).toContain('isStaleDetailRequest(detailRequestToken.value, requestToken)')
    expect(refreshPlayURLBlock).toContain('handleDetailClose({ invalidateToken: false })')
  })

  it('builds the AV manual scrape route from video detail metadata', () => {
    expect(buildAVManualScrapeRoute({
      id: 'video-1',
      title: '已刮削标题',
      metadata: {
        external_id: 'MXGS-888',
        av_code: 'MXGS-888'
      }
    })).toEqual({
      path: '/av-scrape',
      query: {
        video_id: 'video-1',
        external_id: 'MXGS-888',
        title: 'MXGS-888'
      }
    })
  })

  it('builds the movie manual scrape route from video detail metadata', () => {
    expect(buildMovieManualScrapeRoute({
      id: 'video-1',
      title: '盗梦空间',
      type: 'movie',
      metadata: {
        release_date: '2010-07-16'
      }
    })).toEqual({
      path: '/scrape',
      query: {
        video_id: 'video-1',
        type: 'movie',
        title: '盗梦空间',
        year: 2010
      }
    })
  })

  it('derives movie manual scrape year from nested tmdb release date', () => {
    expect(buildMovieManualScrapeRoute({
      id: 'video-2',
      title: '星际穿越',
      type: 'movie',
      metadata: {
        tmdb: {
          release_date: '2014-11-07'
        }
      }
    }).query).toEqual({
      video_id: 'video-2',
      type: 'movie',
      title: '星际穿越',
      year: 2014
    })
  })

  it('omits invalid movie manual scrape years', () => {
    expect(buildMovieManualScrapeRoute({
      id: 'video-3',
      title: '无年份电影',
      type: 'movie',
      metadata: {
        release_date: 'unknown',
        tmdb: {
          release_date: ''
        }
      }
    })).toEqual({
      path: '/scrape',
      query: {
        video_id: 'video-3',
        type: 'movie',
        title: '无年份电影'
      }
    })
  })

  it('shows the stuck-scrape action only for scraping movie/av', () => {
    expect(shouldShowStuckScrapeAction('scraping', 'av')).toBe(true)
    expect(shouldShowStuckScrapeAction('scraping', 'movie')).toBe(true)

    expect(shouldShowStuckScrapeAction('uploaded', 'av')).toBe(false)
    expect(shouldShowStuckScrapeAction('ready', 'av')).toBe(false)
    expect(shouldShowStuckScrapeAction('av_scrape_pending', 'av')).toBe(false)
    expect(shouldShowStuckScrapeAction('scraping', 'short')).toBe(false)
    expect(shouldShowStuckScrapeAction('scraping', '')).toBe(false)
    expect(shouldShowStuckScrapeAction('', 'av')).toBe(false)
  })

  it('builds a stuck-scrape route per video type', () => {
    expect(buildStuckScrapeRoute({
      id: 'av-1',
      type: 'av',
      title: 'SSIS-123',
      metadata: { external_id: 'SSIS-123' }
    })).toEqual(buildAVManualScrapeRoute({
      id: 'av-1',
      type: 'av',
      title: 'SSIS-123',
      metadata: { external_id: 'SSIS-123' }
    }))

    expect(buildStuckScrapeRoute({
      id: 'movie-1',
      type: 'movie',
      title: '盗梦空间'
    })).toEqual(buildMovieManualScrapeRoute({
      id: 'movie-1',
      type: 'movie',
      title: '盗梦空间'
    }))
  })

  it('returns null for unknown stuck-scrape video types', () => {
    expect(buildStuckScrapeRoute({ id: 'x', type: 'short', title: 't' })).toBeNull()
    expect(buildStuckScrapeRoute({ id: 'x', type: '', title: 't' })).toBeNull()
  })

  it('builds a thumbnail url only when the video has an id', () => {
    expect(getVideoThumbnailURL({ id: 'video-1' })).toBe('/api/v1/videos/video-1/thumbnail')
    expect(getVideoThumbnailURL({ id: '' })).toBe('')
  })

  it('shows thumbnails only for ready videos', () => {
    expect(shouldShowVideoThumbnail({ id: 'video-1', status: 'ready' })).toBe(true)
    expect(shouldShowVideoThumbnail({ id: 'video-1', status: 'processing' })).toBe(false)
  })

  it('旋转后采用任务版本，手动截帧后优先刷新封面', () => {
    const version = '12345678-abcd-1234-5678-123456789abc'
    const row = { id: 'v1', thumbnail: 'rotation-' + version + '.jpg' }
    expect(getVideoThumbnailURL(row)).toBe('/api/v1/videos/v1/thumbnail?v=' + version)
    expect(getVideoThumbnailURL({ ...row, coverRevision: 123 })).toBe('/api/v1/videos/v1/thumbnail?v=123')
  })

  it('returns a placeholder label for the thumbnail cell', () => {
    expect(getVideoThumbnailPlaceholder({ id: 'video-1', status: 'ready' })).toBe('暂无封面')
    expect(getVideoThumbnailPlaceholder({ id: 'video-1', status: 'processing' })).toBe('未就绪')
  })

  it('allows ASS, SSA and SUP subtitle uploads alongside SRT and VTT', () => {
    expect(subtitleUploadAccept.split(',')).toEqual(['.srt', '.vtt', '.ass', '.ssa', '.sup'])
  })

  it('keeps current page shift selection logic scoped to visible rows', () => {
    const source = readFileSync(new URL('./VideoList.vue', import.meta.url), 'utf8')
    expect(source).toContain('function onRowSelectionSelect(selection, row)')
    expect(source).toContain('if (shiftKeyPressed.value && selectionAnchorIndex.value >= 0 && currentIndex >= 0)')
    expect(source).toContain('applySelectionByIDs(Array.from(selectedSet), selectionAnchorIndex.value)')
    expect(source).toContain('clearSelection()')
  })

  it('keeps batch actions mutually exclusive and drawer preload guarded', () => {
    const source = readFileSync(new URL('./VideoList.vue', import.meta.url), 'utf8')
    expect(source).toContain('const batchActionBusy = computed(() => deletingBatch.value || updatingBatch.value)')
    expect(source).toContain("if (selectedRows.value.length === 0 || batchActionBusy.value)")
    expect(source).toContain('const preloadResults = await Promise.allSettled([')
    expect(source).toContain("ElMessage.warning(`${failedTargets.join('、')}选项加载失败，可稍后重试`)")
  })
})

it('预入库记录在播放源关联前不可预览或手动发布', () => {
  expect(getVideoStatusMeta('cloud_pending').label).toBe('待关联 115')
  expect(canPreviewVideoStatus('cloud_pending')).toBe(false)
  expect(canManuallyEditVideoStatus('cloud_pending')).toBe(false)
  expect(getManualVideoStatusValue('cloud_pending')).toBe('')
})
