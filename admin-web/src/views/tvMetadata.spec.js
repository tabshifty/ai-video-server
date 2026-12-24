import { describe, expect, it } from 'vitest'
import { matchesSeries, episodeStatus, episodeRequest } from './tvMetadata.helpers'

describe('电视剧资料与分集维护', () => {
  it('缺集、待办和连载状态独立，不能把未来集或未知总数误计', () => {
    const show = { title: '示例', missing: 0, total: 20, ready: 18, pending: 2 }
    expect(matchesSeries(show, '例', '缺集')).toBe(false)
    expect(matchesSeries(show, '示例', '待处理')).toBe(true)
    expect(matchesSeries(show, '', '连载中')).toBe(true)
    expect(matchesSeries(show, '', '已完结')).toBe(false)
    expect(matchesSeries({ ...show, missing: 1 }, '', '缺集')).toBe(true)
    expect(matchesSeries({ ...show, repair: 1, pending: 0 }, '', '待处理')).toBe(true)
    expect(matchesSeries({ ...show, warnings: ['待补齐'], pending: 0 }, '', '待处理')).toBe(true)
    expect(matchesSeries(show, '另一部', '全部')).toBe(false)
  })
  it('有文件未确认失效时不能标为待修复', () => {
    expect(episodeStatus({ video_id: 'v', file: '1.mkv' })).toBe('已关联')
    expect(episodeStatus({ video_id: 'v', file: '1.mkv', invalid: true })).toBe('待修复')
    expect(episodeStatus({ video_id: 'v', missing: true })).toBe('缺集')
    expect(episodeStatus({ air_date: '2999-01-01' })).toBe('未播出')
  })
  it('换绑只传受信选择令牌和分集版本，纠正集号不提交换绑', () => {
    const row = { revision: 9, season: 1, number: 1, file: '1.mkv' }
    const newValue = { season: 2, number: 3, title: '新标题' }
    expect(episodeRequest('replace', row, newValue, { token: 't' })).toEqual({ action: 'replace', revision: 9, token: 't' })
    expect(episodeRequest('edit', row, newValue)).toEqual({ action: 'edit', revision: 9, ...newValue })
    expect(episodeRequest('unbind', row, newValue)).toEqual({ action: 'unbind', revision: 9 })
  })
})
