import { it, expect } from 'vitest'
import { validGuard, defaults } from './cloudGuard'
it('保护参数有边界，默认先让出播放带宽', () => {
  expect(validGuard(defaults)).toBe(true)
  expect(defaults.pause_playing).toBe(true)
  for (const [key, value] of Object.entries({ daily_gb: 0, mbps: -1, concurrency: 9, session_seconds: 86400, poll_seconds: 5, ltx_daily: 1.1, enabled: undefined })) {
    expect(validGuard({ ...defaults, [key]: value })).toBe(false)
  }
})
