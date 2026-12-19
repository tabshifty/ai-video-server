import { describe, expect, it } from 'vitest'
import { candidateDraft, reviewChoices, jobCounts, retryMode } from './avScrapeReview'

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
