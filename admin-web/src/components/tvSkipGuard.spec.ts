import { describe, it, expect, vi } from 'vitest'
import request from '../api/request'
import { getSkipGuard, saveSkipGuard, resumeSkipGuard } from '../api/tvSkip'
import { defaultProtection, guardStatus, validProtection } from './tvSkipGuard'

vi.mock('../api/request', () => ({ default: { get: vi.fn(), post: vi.fn() } }))

describe('片头片尾分析保护', () => {
  it('全剧库共用预算，解除保护必须指定事件，普通保存不解除', async () => {
    await getSkipGuard()
    await saveSkipGuard(defaultProtection)
    await resumeSkipGuard('this-event')
    expect(request.get).toHaveBeenCalledWith('/admin/tv/skip-guard')
    expect(request.post).toHaveBeenNthCalledWith(1, '/admin/tv/skip-guard', {
      daily_gb: 3, daily_episodes: 10, mbps: 5, interval_minutes: 5, pause_playing: true, prefer_local: true
    })
    expect(request.post).toHaveBeenNthCalledWith(2, '/admin/tv/skip-guard/resume', { risk_id: 'this-event' })
  })
  it('限制正整数，空白和越界不能保存', () => {
    expect(validProtection(defaultProtection)).toBe(true)
    for (const [key, value] of [['daily_gb', 101], ['daily_episodes', 501], ['mbps', 0], ['interval_minutes', 1441], ['daily_gb', 0.9], ['mbps', undefined]]) {
      expect(validProtection({ ...defaultProtection, [key as string]: value })).toBe(false)
    }
  })
  it('显示等待原因和剩余时间', () => {
    expect(guardStatus({ reason: '', wait_seconds: 0 })).toBe('可以取样')
    expect(guardStatus({ reason: '等待分集间隔', wait_seconds: 61 })).toContain('2 分钟')
    expect(guardStatus({ reason: '今日剩余流量不足', wait_seconds: 0 })).toBe('今日剩余流量不足')
  })
})
