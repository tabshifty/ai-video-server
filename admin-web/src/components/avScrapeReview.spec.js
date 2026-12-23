import { describe, expect, it } from 'vitest'
import { dateOptions, candidateImages, candidateDraft, reviewChoices, jobCounts, jobHistory, retryMode } from './avScrapeReview'

describe('AV 候选及任务诊断', () => {
  it('管理员只预览可写文本，锁定值和自定义资源不变', () => {
    const current = { fields: { title: '手填', studio: '锁定' }, sources: { title: '手动' }, locks: { studio: true } }
    const [choice] = reviewChoices({ choices: JSON.stringify([{ title: '站点标题', studio: '甲', tags: '标签', poster_url: '私有资源' }]) })
    expect(candidateDraft(current, choice, ['title','studio','tags','poster_url']).fields)
      .toEqual({ title: '手填', studio: '锁定', tags: '标签' })
    expect(current.fields.tags).toBeUndefined()
    expect(reviewChoices({ choices: '损坏' })).toEqual([])
  })
  it('结果统计覆盖每一个任务，预览重试不会自动发布', () => {
    const list = ['部分成功','没有匹配','失败','等待','待人工确认','执行中','成功','部分成功','跳过'].map(state => ({state}))
    expect(jobCounts(list)['部分成功']).toBe(2)
    expect(Object.values(jobCounts(list)).reduce((a,b)=>a+b,0)).toBe(list.length)
    expect(retryMode('preview')).toBe('preview_retry')
    expect(retryMode('preview_retry')).toBe('preview_retry')
    expect(retryMode('refresh')).toBe('retry')
    expect(retryMode('fc2_missing')).toBe('fc2_missing')
  })
})

describe('AV 任务记录筛选', () => {
  const jobs = [
    { batch: 'aa12', state: '等待', title: '影片 A' },
    { batch: 'bb34', state: '跳过', title: '影片 B' },
    { batch: 'aa12', state: '部分成功', title: '影片 C' },
    { batch: 'aa12', state: '成功', title: '影片 D' },
    { batch: 'cc56', state: '待人工确认', title: '影片 E' },
    { batch: 'dd78', state: '执行中', title: '影片 F' },
  ]
  it('按接口顺序合并批次，统计每个状态组并隐藏没有匹配的批次', () => {
    const { counts, batches } = jobHistory(jobs, 'attention', '')
    expect(counts).toEqual({ all: 6, active: 2, attention: 2, done: 2 })
    expect(batches.map(batch => batch.id)).toEqual(['aa12', 'cc56'])
    expect(batches[0]).toEqual({ id: 'aa12', total: 3, ended: 2, rows: [jobs[2]] })
  })
  it('片名和批次搜索不区分大小写，进度始终属于整批', () => {
    expect(jobHistory(jobs, 'all', ' 影片 a ').batches[0]).toEqual({
      id: 'aa12', total: 3, ended: 2, rows: [jobs[0]],
    })
    const result = jobHistory(jobs, 'done', 'AA12')
    expect(result.counts.all).toBe(3)
    expect(result.batches[0].rows).toEqual([jobs[3]])
    expect(jobHistory(jobs, 'active', 'bb').batches).toEqual([])
  })
})

describe('发行日期选择', () => {
  it('已确认的日期任务移入已完成，部分成功仍保留在需关注', () => {
    const rows = [{ state: '已确认', batch: 'a' }, { state: '部分成功', batch: 'b' }]
    expect(jobHistory(rows, 'done', '').counts).toEqual({ all: 2, active: 0, attention: 1, done: 1 })
  })
  it('保留当前日期，合并相同日期的站点，缺日期的来源仍可补图', () => {
    expect(dateOptions({ date: '2025-01-02', choices: [
      { site: '甲', release_date: '2025-01-02' }, { site: '乙', release_date: '2025-01-03' },
      { site: '乙', release_date: '2025-01-03' }, { site: '丙' },
    ] })).toEqual([
      { date: '2025-01-02', sources: ['当前日期', '甲'] },
      { date: '2025-01-03', sources: ['乙'] },
    ])
  })
  it('同一站点保留最新一次的候选，成功来源仍可使用', () => {
    const fields = { choices: JSON.stringify([{ release_date: '2025-01-03', poster_url: '图一' }, { thumb_url: '图二' }]) }
    const list = candidateImages([
      { job_id: 3, site: '甲', result: '发行信息冲突', fields },
      { job_id: 2, site: '甲', result: '发行信息冲突', fields },
      { job_id: 1, site: '乙', result: '成功', fields: { poster_url: '图三' } },
    ])
    expect(list.map(x => [x.job_id, x.choice, x.fields.poster_url || x.fields.thumb_url])).toEqual([[3, 0, '图一'], [3, 1, '图二']])
  })
})
