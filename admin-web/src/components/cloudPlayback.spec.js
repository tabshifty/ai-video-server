import { describe, expect, it } from 'vitest'
import { playbackURL } from './cloudPlayback'

describe('115 播放地址', () => {
  const origin = 'https://admin.test/upload'
  it('从项目 API 解析相对清单和分片', () => {
    const url = playbackURL('/videos/abc/cloud/index.m3u8', origin)
    expect(url.pathname).toMatch(/\/videos\/abc\/cloud\/index\.m3u8$/)
    expect(new URL('2.ts', url).pathname).toMatch(/\/videos\/abc\/cloud\/2\.ts$/)
  })
  it('拒绝向第三方发送项目凭证', () => {
    expect(() => playbackURL('https://example.org/a.m3u8', origin)).toThrow('播放地址来源无效')
    expect(() => playbackURL('//example.org/a.m3u8', origin)).toThrow('播放地址来源无效')
  })
})
