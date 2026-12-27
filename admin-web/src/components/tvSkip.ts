import { onScopeDispose, ref, shallowRef } from 'vue'
import { getTvSkip, saveTvSkip, type TvSkipChange, type TvSkipEpisode, type TvSkipSeason, type TvSkipSegment } from '../api/tvSkip'

export const segmentLabels = { intro: '片头', recap: '上集回放', credits: '片尾' }
const kinds = ['intro', 'recap', 'credits'] as const

export function formatTime(ms: number) {
  const pad = (n: number) => String(n).padStart(2, '0')
  const fraction = String(ms % 1000).padStart(3, '0').replace(/0+$/, '')
  return pad(Math.floor(ms / 60000)) + ':' + pad(Math.floor(ms / 1000) % 60) + (fraction ? '.' + fraction : '')
}

function parseTime(value: string, label: string) {
  const parts = /^(\d{1,5})[:：]([0-5]\d)(?:\.(\d{1,3}))?$/.exec(value.trim())
  if (!parts) throw new Error(label + '请填写完整的分秒，例如 01:30 或 01:30.5')
  return Number(parts[1]) * 60000 + Number(parts[2]) * 1000 + Number((parts[3] || '').padEnd(3, '0'))
}

export function draftSegments(segments?: TvSkipSegment[]) {
  return kinds.map(kind => {
    const source = segments?.find(segment => segment.kind === kind)
    return {
      kind,
      start: source ? formatTime(source.start_ms) : '',
      end: source ? formatTime(source.end_ms) : '',
      automatic: source?.automatic ?? false
    }
  })
}

export function parseSegments(draft: ReturnType<typeof draftSegments>, duration: number) {
  const segments: TvSkipSegment[] = []
  for (const { kind, start, end, automatic } of draft) {
    if (!start.trim() && !end.trim()) continue
    const label = segmentLabels[kind]
    if (!duration) throw new Error('片长未知，暂时无法保存时间段')
    const start_ms = parseTime(start, label + '起点')
    const end_ms = parseTime(end, label + '终点')
    if (start_ms >= end_ms) throw new Error(label + '终点必须晚于起点')
    if (end_ms > duration) throw new Error(label + '终点不能超过片长')
    if (kind === 'credits' && start_ms === 0) throw new Error('片尾起点不能是 0 秒')
    if (kind !== 'credits' && duration - end_ms <= 2000) throw new Error(label + '终点距片末必须大于 2 秒')
    segments.push({ kind, start_ms, end_ms, automatic })
  }
  segments.sort((a, b) => a.start_ms - b.start_ms)
  for (let i = 1; i < segments.length; i++) {
    const prev = segments[i - 1]
    if (prev.end_ms > segments[i].start_ms) throw new Error('跳过时间段不能重叠')
    if (prev.kind === 'credits') throw new Error('片尾必须是最后一个时间段')
  }
  return segments
}

function errorMessage(error: unknown) {
  const reason = error as { response?: { data?: { msg?: string } }, message?: string }
  return reason?.response?.data?.msg || reason?.message || '请求失败，请重试'
}

// 每个对话框固定绑定一部剧的一季。编辑、提交和卸载都会使尚未返回的读取失效。
export function useTvSkip(seriesId: string, season: number) {
  const data = shallowRef<TvSkipSeason>()
  const editing = shallowRef<TvSkipEpisode>()
  const loading = ref(false)
  const saving = ref(false)
  const loadError = ref('')
  const saveError = ref('')
  let generation = 0
  let closed = false
  let timer: ReturnType<typeof setTimeout> | undefined
  function stopReading() {
    clearTimeout(timer)
    generation++
    loading.value = false
  }
  onScopeDispose(() => {
    closed = true
    stopReading()
  })

  async function read() {
    stopReading()
    const current = generation
    loading.value = true
    loadError.value = ''
    try {
      const result = await getTvSkip(seriesId, season)
      if (current !== generation) return
      if (result.season !== season) throw new Error('季号已更改，请重新打开')
      data.value = { ...result, items: result.items || [] }
      if (data.value.items.some(item => item.status === 'running' || (result.enabled && item.status === 'queued'))) {
        timer = setTimeout(refresh, 5000)
      }
    } catch (error) {
      if (current === generation) loadError.value = errorMessage(error)
    } finally {
      if (current === generation) loading.value = false
    }
  }

  async function refresh() {
    if (closed || saving.value || editing.value) return
    saveError.value = ''
    await read()
  }

  function edit(item?: TvSkipEpisode) {
    if (closed || saving.value) return
    stopReading()
    saveError.value = ''
    editing.value = item
    if (!item) void refresh()
  }

  async function apply(change: TvSkipChange) {
    if (closed || saving.value) return false
    stopReading()
    saving.value = true
    saveError.value = ''
    try {
      const result = await saveTvSkip(seriesId, { ...change, season })
      if (closed) return false
      if (!result.saved) throw new Error('未能保存，请刷新后重试')
      editing.value = undefined
      // 手工校正会递增分集版本。拿到最新版本后再开放编辑和提交。
      await read()
      return !closed
    } catch (error) {
      if (!closed) saveError.value = errorMessage(error)
      return false
    } finally {
      saving.value = false
    }
  }

  return { data, editing, loading, saving, loadError, saveError, refresh, edit, apply }
}
