import { describe, it, expect } from 'vitest'
import { playbackParams, playbackReason, playbackPosition, playbackDiagnostics } from './playbackErrors'

describe('播放错误日志', () => {
  it('保留设备和片名的字面值，按本地时间转换查询区间', () => {
    const from = '2026-11-01T10:10'
    expect(playbackParams({ from, to: '', entry: 'long', device: ' 索尼 ', video: ' 20% ' }))
      .toEqual({ from: new Date(from).toISOString(), entry: 'long', device: '索尼', video: '20%' })
    expect(() => playbackParams({ from, to: from })).toThrow('结束时间')
  })
  it('区分取流阶段、播放器超时和解码失败', () => {
    expect(playbackReason('ERROR_CODE_DECODER_INIT_FAILED')).toBe('解码器初始化失败')
    expect(playbackReason('CLOUD_DIRECT')).toContain('直连')
    expect(playbackReason('STARTUP_TIMEOUT')).toContain('超时')
    expect(playbackReason('ERROR_CODE_DECODING_FAILED')).toContain('解码')
    expect(playbackReason('ERROR_CODE_IO_BAD_HTTP_STATUS')).toContain('HTTP')
  })
  it('分别列出失败轨、设备能力、音视频解码器及输入格式，省略缺失字段', () => {
    expect(playbackDiagnostics()).toEqual([])
    expect(playbackDiagnostics({})).toEqual([])
    expect(playbackDiagnostics({ video_mime: 'video/avc', video_codec: 'avc1.640033', width: 2160, height: 3840,
      frame_rate: 59.94, video_decoder: 'c2.vendor.avc.decoder', audio_mime: 'audio/mp4a-latm',
      audio_codec: 'mp4a.40.2', channels: 2, sample_rate: 48000, audio_decoder: 'OMX.vendor.aac',
      failed_track: 'video', format_support: 'exceeds', diagnostic_code: -1100 })).toEqual([
      '视频轨失败 · 超出设备能力 · 诊断码 -1100',
      '视频 · video/avc · avc1.640033 · 2160×3840 · 59.94 帧/秒 · c2.vendor.avc.decoder',
      '音频 · audio/mp4a-latm · mp4a.40.2 · 2 声道 · 48000 Hz · OMX.vendor.aac',
    ])
    expect(playbackDiagnostics({ failed_track: 'audio', audio_mime: 'audio/mpeg' }))
      .toEqual(['音频轨失败', '音频 · audio/mpeg'])
  })
  it('长片位置不折回分钟，开播失败显示零', () => {
    expect(playbackPosition(3672900)).toBe('01:01:12')
    expect(playbackPosition(0)).toBe('00:00:00')
  })
})
