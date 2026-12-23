import { describe, expect, it } from 'vitest'
import { candidateDraft, reviewChoices, jobCounts, jobHistory, retryMode } from './avScrapeReview'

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
