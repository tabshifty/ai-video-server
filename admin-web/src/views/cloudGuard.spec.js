import { it, expect } from 'vitest'
import { readFileSync } from 'node:fs'
import { validGuard, defaults } from './cloudGuard'
it('保护参数有边界，默认先让出播放带宽', () => {
  expect(validGuard(defaults)).toBe(true)
  expect(defaults.pause_playing).toBe(true)
  for (const [key, value] of Object.entries({ daily_gb: 0, mbps: -1, concurrency: 9, session_seconds: 86400, poll_seconds: 5, ltx_daily: 1.1, enabled: undefined })) {
    expect(validGuard({ ...defaults, [key]: value })).toBe(false)
  }
})

it('说明 115 浏览器自行管理本地下载，后台限制只适用于服务端传输', () => {
  const page = readFileSync(new URL('./CloudGuard.vue', import.meta.url), 'utf8')
  expect(page).toContain('115 浏览器')
  expect(page).toContain('不占后台流量和并发名额')
  expect(page).not.toContain('本地下载、字幕、指纹')
})
