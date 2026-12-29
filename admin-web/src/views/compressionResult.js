import { formatFileSize } from './videoList.helpers'

const modes = {
  reuse: '免转码', remux: '仅重新封装', audio: '仅转音频',
  hardware: '硬件压缩', compatibility: '兼容性转换'
}

function fileSize(bytes) {
  if (!Number.isFinite(bytes) || bytes <= 0) return '未知'
  const value = formatFileSize(bytes)
  return bytes < 1024 ? value : `${value}（${bytes.toLocaleString('zh-CN')} 字节）`
}

export function compressionRows(result) {
  if (!result?.mode) return []
  const { input_bytes: input, output_bytes: output, samples } = result
  const mode = result.playback_fallback ? '兼容播放版' : modes[result.mode] || '未知'
  const change = input - output
  let savings = '未知'
  if (Number.isFinite(input) && input > 0 && Number.isFinite(output) && output > 0) {
    savings = change === 0 ? '未变化'
      : `${change > 0 ? '节省' : '增加'} ${fileSize(Math.abs(change))}（${(Math.abs(change) * 100 / input).toFixed(1)}%）`
  }
  const scores = Array.isArray(samples?.final) ? samples.final.filter(Number.isFinite) : []
  const trials = Array.isArray(samples?.trials) ? samples.trials : []
  const duration = ms => Number.isFinite(ms) ? `${(ms / 1000).toFixed(2)} 秒` : '未知'
  return [
    ['实际处理', [mode, typeof result.codec === 'string' && result.codec.toUpperCase()].filter(Boolean).join(' · ')],
    ['输入 → 输出', `${fileSize(input)} → ${fileSize(output)}`],
    ['空间变化', savings],
    ['处理耗时', duration(result.elapsed_ms)],
    ['编码耗时', result.encode_ms > 0 ? duration(result.encode_ms) : '未测'],
    ['采样及评分', samples ? duration(samples.elapsed_ms) : '未测'],
    ['试压档位', trials.filter(t => Number.isFinite(t?.kbps)).map(t => `${t.kbps} kbps`).join(' → ') || (samples?.direct_kbps ? '无需试压' : '未测')],
    ...(Number.isFinite(samples?.direct_kbps) ? [['直接编码', `${samples.direct_kbps} kbps · 保留成片复验`]] : []),
    ['成片复验', scores.length
      ? `最低 ${Math.min(...scores).toFixed(1)} · 平均 ${(scores.reduce((sum, x) => sum + x, 0) / scores.length).toFixed(1)}`
      : '未测'],
    ['选择原因', result.reason || '未知']
  ]
}

export function storageMessage(estimate) {
  const { input_bytes: input, min_saving: min, max_saving: max, codec, rates_kbps: rates } = estimate
  const range = min === max ? formatFileSize(max) : `${formatFileSize(min)}～${formatFileSize(max)}`
  const extra = estimate.max_retry_kbps > rates.at(-1) ? `，复杂画面补试最高 ${estimate.max_retry_kbps} kbps` : ''
  const conversion = estimate.converts_sdr ? '将转为 8bit SDR，无法恢复原始位深或 HDR 效果。' : ''
  return `${conversion}主文件 ${formatFileSize(input)}，按 ${codec.toUpperCase()} ${rates.join(' / ')} kbps 试压${extra}，达标时预计可节省 ${range}。后台处理期间仍可播放。压缩会损失画质。仅在每段 VMAF 复验均不低于 90 且实际节省至少 10% 时替换并清理旧文件，否则保留原文件。`
}
