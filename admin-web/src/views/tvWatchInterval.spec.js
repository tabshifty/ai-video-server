import { describe, expect, it } from 'vitest'
import { formatWatchInterval, watchMinutes, watchInput, watchState } from './tvWatchInterval'

describe('115 电视剧追更设置', () => {
  it('支持 30 分钟到 7 天之间任意整数分钟，切换单位不丢失精度', () => {
    expect(watchMinutes(30, 1)).toBe(30)
    expect(watchMinutes(168, 60)).toBe(10080)
    expect(watchMinutes(7, 1440)).toBe(10080)
    for (const minutes of [30, 31, 45, 60, 90, 120, 1440, 1500, 10079, 10080]) {
      const { amount, unit } = watchInput(minutes)
      expect(watchMinutes(amount, unit)).toBe(minutes)
    }
    for (const amount of [null, undefined, NaN, 0, 29, 30.5, 10081]) {
      expect(watchMinutes(amount, 1)).toBeNull()
    }
    expect(watchMinutes(8, 1440)).toBeNull()
    expect(watchMinutes(1, 60)).toBe(60)
  })

  it('目录和剧详情使用同一间隔，旧数据按 30 分钟显示', () => {
    expect(formatWatchInterval()).toBe('30 分钟')
    expect(formatWatchInterval(45)).toBe('45 分钟')
    expect(formatWatchInterval(90)).toBe('90 分钟')
    expect(formatWatchInterval(360)).toBe('6 小时')
    expect(formatWatchInterval(10080)).toBe('7 天')
  })

  it('全剧完结优先于追更标记，支持总目录继承与独立暂停', () => {
    const group = { directory: true, confirmed: true, series_id: 'a' }
    expect(watchState({ ...group, series_completed: true, watching: true })).toBe('ended')
    expect(watchState({ ...group, inherited_watch: true })).toBe('inherited')
    expect(watchState({ ...group, watching: true })).toBe('active')
    expect(watchState(group)).toBe('off')
    expect(watchState({ root: true, directory: true, watching: true })).toBe('active')
    expect(watchState({ ...group, confirmed: false })).toBe('unconfirmed')
  })
})
