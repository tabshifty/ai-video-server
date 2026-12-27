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

export function playbackGroupLabel(row) {
  const source = row.entry === 'cloud' ? '115' : 'TV'
  return [source, playbackReason(row.code), row.http_status && `HTTP ${row.http_status}`].filter(Boolean).join(' · ')
}

export function playbackGroups(rows) {
  const counts = new Map()
  for (const row of rows) {
    const label = playbackGroupLabel(row)
    counts.set(label, (counts.get(label) || 0) + 1)
  }
  return Array.from(counts, ([label, count]) => ({ label, count })).sort((a, b) => b.count - a.count)
}

export function playbackAdvice({ entry, code, http_status: status }) {
  if (entry === 'cloud') {
    if (code === 'CLOUD_SOURCE') return '在视频管理核对 115 关联和原文件是否仍可访问。'
    if (code === 'CLOUD_DISABLED') return '检查云盘服务是否启用及 115 浏览器登录状态。'
    if (code === 'CLOUD_SEGMENT') return '核对同片同一时段的分片错误，切换画质复测，并检查 115 网络和登录状态。'
    if (code === 'CLOUD_ORIGINAL' || code === 'CLOUD_TRANSFER') return '对比原画和分片播放，核对原文件及网络传输情况。'
    return '检查 115 登录与上游网络，重新获取画质列表，对比原画播放。'
  }
  if (/DECOD|AUDIO|ROUTE_BLOCKED/.test(code)) return '核对失败轨道和设备支持情况，切换音轨或画质后复测。'
  if (status === 502 || status >= 500) return '对照同片同一时段的服务器取流记录，检查上游响应后再试播。'
  if (status === 401 || status === 403) return '核对播放权限和登录状态，重新打开影片获取播放地址。'
  if (code === 'SOURCE_MISSING' || status === 404) return '核对视频状态、本地文件及云盘关联。'
  return '核对同片记录、播放位置和设备网络，在另一设备上复测。'
}
