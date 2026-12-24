import { describe, it, expect } from 'vitest'
import { playbackParams, playbackReason, playbackPosition } from './playbackErrors'

describe('播放错误日志', () => {
  it('保留设备和片名的字面值，按本地时间转换查询区间', () => {
    const from = '2026-11-01T10:10'
    expect(playbackParams({ from, to: '', entry: 'long', device: ' 索尼 ', video: ' 20% ' }))
      .toEqual({ from: new Date(from).toISOString(), entry: 'long', device: '索尼', video: '20%' })
    expect(() => playbackParams({ from, to: from })).toThrow('结束时间')
  })
  it('区分取流阶段、播放器超时和解码失败', () => {
    expect(playbackReason('CLOUD_DIRECT')).toContain('直连')
    expect(playbackReason('STARTUP_TIMEOUT')).toContain('超时')
    expect(playbackReason('ERROR_CODE_DECODING_FAILED')).toContain('解码')
    expect(playbackReason('ERROR_CODE_IO_BAD_HTTP_STATUS')).toContain('HTTP')
  })
  it('长片位置不折回分钟，开播失败显示零', () => {
    expect(playbackPosition(3672900)).toBe('01:01:12')
    expect(playbackPosition(0)).toBe('00:00:00')
  })
})
