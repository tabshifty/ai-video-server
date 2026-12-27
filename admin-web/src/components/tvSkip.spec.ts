import { effectScope } from 'vue'
import { afterEach, describe, expect, it, vi } from 'vitest'
import request from '../api/request'
import { getTvSkip, saveTvSkip, type TvSkipSeason, type TvSkipSegment } from '../api/tvSkip'
import { draftSegments, formatTime, parseSegments, useTvSkip } from './tvSkip'

vi.mock('../api/request', () => ({ default: { get: vi.fn(), post: vi.fn() } }))

const recap: TvSkipSegment = { kind: 'recap', start_ms: 0, end_ms: 65320, automatic: false }
const intro: TvSkipSegment = { kind: 'intro', start_ms: 65320, end_ms: 123456, automatic: true }

afterEach(() => {
  vi.useRealTimers()
  vi.resetAllMocks()
})

describe('电视剧跳过设置', () => {
  it('只请求选中的季，保留版本，明确区分本集不跳过与恢复识别结果', async () => {
    await getTvSkip('show', 2)
    expect(request.get).toHaveBeenCalledWith('/admin/tv/series/show/skip', { params: { season: 2 } })
    expect(request.post).not.toHaveBeenCalled()
    const episode = { season: 2, episode_id: 'episode', revision: 7 }
    await saveTvSkip('show', { ...episode, action: 'set', skip_segments: [] })
    await saveTvSkip('show', { ...episode, action: 'reset' })
    expect(request.post).toHaveBeenNthCalledWith(1, '/admin/tv/series/show/skip', { ...episode, action: 'set', skip_segments: [] })
    expect(request.post).toHaveBeenNthCalledWith(2, '/admin/tv/series/show/skip', { ...episode, action: 'reset' })
  })

  it('按播放顺序保存相接的片段，保留毫秒和各段操作，草稿与原始结果隔离', () => {
    const draft = draftSegments([intro, recap])
    expect(formatTime(65320)).toBe('01:05.32')
    expect(formatTime(3600001)).toBe('60:00.001')
    expect(parseSegments(draft, 125457)).toEqual([recap, intro])
    draft.find(row => row.kind === 'recap')!.end = ' 1:04.5 '
    expect(parseSegments(draft, 125457)[0].end_ms).toBe(64500)
    expect(recap.end_ms).toBe(65320)
  })

  it('无识别结果时三类时间均留空，默认只提示', () => {
    const draft = draftSegments()
    expect(draft.map(row => row.kind).sort()).toEqual(['credits', 'intro', 'recap'])
    expect(draft.every(row => !row.automatic)).toBe(true)
    expect(parseSegments(draft, 600000)).toEqual([])
  })

  it.each(['', '-1:00', '01:60', '00:02.0009', '1:02:03', '0', 'abc', '00:00', '02:00'])(
    '拒绝不完整、格式错误、倒序或越过片长的终点 %s', end => {
      const draft = draftSegments([recap])
      const row = draft.find(r => r.kind === 'recap')!
      row.start = '00:01'
      row.end = end
      expect(() => parseSegments(draft, 119999)).toThrow()
    }
  )

  it('片尾必须最后，时长未知时仅可清空', () => {
    const draft = draftSegments([intro, { ...recap, kind: 'credits', start_ms: 1 }])
    expect(() => parseSegments(draft, 600000)).toThrow(/片尾/)
    expect(() => parseSegments(draftSegments([intro]), 0)).toThrow(/片长/)
    expect(parseSegments(draftSegments(), 0)).toEqual([])
  })

  it('片尾不能从 0 开始，可从 1 毫秒起持续到片末', () => {
    const credits: TvSkipSegment = { ...recap, kind: 'credits' }
    expect(() => parseSegments(draftSegments([credits]), credits.end_ms)).toThrow(/片尾起点/)
    credits.start_ms = 1
    expect(parseSegments(draftSegments([credits]), credits.end_ms)).toEqual([credits])
  })

  it.each([intro, recap])('$kind 终点距片末必须大于 2 秒', segment => {
    const draft = draftSegments([segment])
    for (const remaining of [0, 1999, 2000]) {
      expect(() => parseSegments(draft, segment.end_ms + remaining)).toThrow(/2 秒/)
    }
    expect(parseSegments(draft, segment.end_ms + 2001)).toEqual([segment])
  })

  it('拒绝重叠，清除一行的两个时间后仅保留另一行', () => {
    const draft = draftSegments([intro, recap])
    const row = draft.find(r => r.kind === 'recap')!
    row.end = '01:05.321'
    expect(() => parseSegments(draft, 600000)).toThrow(/重叠/)
    row.start = row.end = ''
    expect(parseSegments(draft, 600000)).toEqual([intro])
  })
})

function season(status: 'running' | 'ready'): TvSkipSeason {
  return { season: 2, enabled: true, items: [{
    episode_id: 'episode', number: 1, status, revision: 2, manual: false,
    duration_ms: 600000, bytes: 0, elapsed_ms: 0
  }] }
}

describe('识别进度', () => {
  it('手工修改成功后，读取到新版本前不允许再次提交或进入旧版编辑', async () => {
    const item = season('ready').items[0]
    let finishRead!: (result: TvSkipSeason) => void
    vi.mocked(request.get).mockResolvedValueOnce(season('ready'))
      .mockImplementationOnce(() => new Promise<TvSkipSeason>(resolve => { finishRead = resolve }))
    vi.mocked(request.post).mockResolvedValue({ saved: true })
    const scope = effectScope()
    const panel = scope.run(() => useTvSkip('show', 2))!
    await panel.refresh()
    panel.edit(item)
    const pending = panel.apply({ action: 'reset', episode_id: item.episode_id, revision: 2 })
    await vi.waitFor(() => expect(request.get).toHaveBeenCalledTimes(2))
    expect(panel.saving.value).toBe(true)
    panel.edit(item)
    expect(panel.editing.value).toBeUndefined()
    expect(await panel.apply({ action: 'pause' })).toBe(false)
    finishRead({ ...season('ready'), items: [{ ...item, revision: 3 }] })
    expect(await pending).toBe(true)
    expect(panel.data.value?.items[0].revision).toBe(3)
    expect(panel.saving.value).toBe(false)
    scope.stop()
  })

  it('服务端版本冲突时保留编辑内容，取消后读取最新状态', async () => {
    vi.mocked(request.get).mockResolvedValue(season('ready'))
    vi.mocked(request.post).mockRejectedValue({ response: { data: { msg: '片源已变更' } } })
    const scope = effectScope()
    const panel = scope.run(() => useTvSkip('show', 2))!
    const item = season('ready').items[0]
    panel.edit(item)
    expect(await panel.apply({ action: 'set', episode_id: item.episode_id, revision: 2, skip_segments: [] })).toBe(false)
    expect(panel.editing.value).toBe(item)
    expect(panel.saveError.value).toBe('片源已变更')
    expect(request.get).not.toHaveBeenCalled()
    panel.edit()
    expect(panel.saveError.value).toBe('')
    expect(request.get).toHaveBeenCalledTimes(1)
    scope.stop()
  })

  it('丢弃异季结果并允许重试', async () => {
    vi.mocked(request.get).mockResolvedValueOnce({ ...season('ready'), season: 3 }).mockResolvedValue(season('ready'))
    const scope = effectScope()
    const panel = scope.run(() => useTvSkip('show', 2))!
    await panel.refresh()
    expect(panel.loadError.value).toMatch(/季号/)
    expect(panel.data.value).toBeUndefined()
    await panel.refresh()
    expect(panel.loadError.value).toBe('')
    expect(panel.data.value?.season).toBe(2)
    scope.stop()
  })

  it('暂停后排队分集不继续轮询，重新开启后自动刷新进度', async () => {
    vi.useFakeTimers()
    const queued: TvSkipSeason = { ...season('running'), items: [{ ...season('running').items[0], status: 'queued' }] }
    vi.mocked(request.get).mockResolvedValueOnce({ ...queued, enabled: false })
      .mockResolvedValueOnce(queued).mockResolvedValue(season('ready'))
    vi.mocked(request.post).mockResolvedValue({ saved: true })
    const scope = effectScope()
    const panel = scope.run(() => useTvSkip('show', 2))!
    await panel.refresh()
    await vi.advanceTimersByTimeAsync(10000)
    expect(request.get).toHaveBeenCalledTimes(1)
    expect(await panel.apply({ action: 'enable' })).toBe(true)
    await vi.advanceTimersByTimeAsync(10000)
    expect(request.get).toHaveBeenCalledTimes(3)
    expect(panel.data.value?.items[0].status).toBe('ready')
    scope.stop()
  })

  it('在任务完成后停止轮询', async () => {
    vi.useFakeTimers()
    vi.mocked(request.get).mockResolvedValueOnce(season('running')).mockResolvedValueOnce(season('ready'))
    const scope = effectScope()
    const panel = scope.run(() => useTvSkip('show', 2))!
    await panel.refresh()
    expect(panel.data.value?.items[0].status).toBe('running')
    await vi.advanceTimersByTimeAsync(30000)
    expect(request.get).toHaveBeenCalledTimes(2)
    expect(panel.data.value?.items[0].status).toBe('ready')
    scope.stop()
  })

  it('切剧或关闭后丢弃未完成的旧请求，不再轮询', async () => {
    vi.useFakeTimers()
    vi.mocked(request.get).mockResolvedValue(season('running'))
    const scope = effectScope()
    const panel = scope.run(() => useTvSkip('show', 2))!
    const pending = panel.refresh()
    scope.stop()
    await pending
    await vi.advanceTimersByTimeAsync(30000)
    expect(panel.data.value).toBeUndefined()
    expect(request.get).toHaveBeenCalledTimes(1)
  })

  it('编辑时忽略轮询中的响应，保存后只按原剧原季写一次并刷新', async () => {
    vi.useFakeTimers()
    vi.mocked(request.get).mockResolvedValueOnce(season('running')).mockResolvedValue(season('ready'))
    vi.mocked(request.post).mockResolvedValue({ saved: true })
    const scope = effectScope()
    const panel = scope.run(() => useTvSkip('show', 2))!
    await panel.refresh()
    const pending = panel.refresh()
    panel.edit(panel.data.value!.items[0])
    await pending
    await vi.advanceTimersByTimeAsync(30000)
    expect(panel.data.value?.items[0].status).toBe('running')
    expect(request.get).toHaveBeenCalledTimes(2)
    const change = { action: 'set' as const, episode_id: 'episode', revision: 2, skip_segments: [recap] }
    await Promise.all([panel.apply(change), panel.apply(change)])
    expect(request.post).toHaveBeenCalledTimes(1)
    expect(request.post).toHaveBeenCalledWith('/admin/tv/series/show/skip', { ...change, season: 2 })
    expect(panel.data.value?.items[0].status).toBe('ready')
    expect(panel.editing.value).toBeUndefined()
    scope.stop()
  })
})
