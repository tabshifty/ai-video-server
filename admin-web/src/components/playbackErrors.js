export const playbackEntries = {
  long: '长视频', short: '短视频', drama: '短剧', remote: '投放', cloud: '云端取流',
}

const reasons = {
  CLOUD_DISABLED: '云盘服务未启用',
  CLOUD_SOURCE: '无法读取云端视频来源',
  CLOUD_DIRECT: '直连清单获取失败',
  CLOUD_PLAYLIST: '代理清单获取失败',
  CLOUD_SEGMENT: '云端分片读取失败',
  CLOUD_QUALITIES: '可用画质查询失败',
  CLOUD_ORIGINAL: '原文件取流失败',
  CLOUD_TRANSFER: '原文件传输中断',
  STARTUP_TIMEOUT: '起播超时',
  ROUTE_BLOCKED: '设备不支持当前播放方式',
  SOURCE_MISSING: '没有可用播放源',
  DETAIL_FAILED: '播放前获取影片信息失败',
  ERROR_CODE_IO_BAD_HTTP_STATUS: 'HTTP 请求失败',
  ERROR_CODE_IO_NETWORK_CONNECTION_TIMEOUT: '网络连接超时',
  ERROR_CODE_IO_NETWORK_CONNECTION_FAILED: '网络连接失败',
  ERROR_CODE_TIMEOUT: '播放器超时',
  ERROR_CODE_DECODER_INIT_FAILED: '解码器初始化失败',
  ERROR_CODE_DECODING_FAILED: '解码过程中失败',
}

const support = {
  handled: '设备声明支持', exceeds: '超出设备能力', type: '不支持此媒体类型',
  subtype: '不支持此编码', drm: '不支持此加密方式',
}

export function playbackDiagnostics(d) {
  if (!d) return []
  const track = { video: '视频轨失败', audio: '音频轨失败' }[d.failed_track]
  const line = fields => fields.filter(Boolean).join(' · ')
  const reason = line([track, support[d.format_support],
    d.diagnostic_code != null && `诊断码 ${d.diagnostic_code}`])
  const video = line([d.video_mime, d.video_codec,
    d.width && d.height && `${d.width}×${d.height}`,
    d.frame_rate && `${d.frame_rate} 帧/秒`, d.video_decoder])
  const audio = line([d.audio_mime, d.audio_codec,
    d.channels && `${d.channels} 声道`, d.sample_rate && `${d.sample_rate} Hz`, d.audio_decoder])
  return [reason, video && `视频 · ${video}`, audio && `音频 · ${audio}`].filter(Boolean)
}

export function playbackReason(code) {
  if (reasons[code]) return reasons[code]
  if (code.startsWith('ERROR_CODE_DECOD')) return '解码失败'
  if (code.startsWith('ERROR_CODE_PARSING')) return '媒体解析失败'
  if (code.startsWith('ERROR_CODE_AUDIO')) return '音频播放失败'
  return '播放失败'
}

export function playbackPosition(ms) {
  const seconds = Math.floor(ms / 1000)
  return [Math.floor(seconds / 3600), Math.floor(seconds / 60) % 60, seconds % 60]
    .map(n => String(n).padStart(2, '0')).join(':')
}

export function playbackParams({ from, to, device, video, entry }) {
  if (from && to && new Date(from) >= new Date(to)) throw new RangeError('结束时间应晚于开始时间')
  const params = {}
  if (from) params.from = new Date(from).toISOString()
  if (to) params.to = new Date(to).toISOString()
  if (device?.trim()) params.device = device.trim()
  if (video?.trim()) params.video = video.trim()
  if (entry) params.entry = entry
  return params
}
