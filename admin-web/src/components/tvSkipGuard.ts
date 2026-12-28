import type { SkipGuard, SkipProtection } from '../api/tvSkip'

export const defaultProtection: SkipProtection = {
  daily_gb: 3, daily_episodes: 10, mbps: 5, interval_minutes: 5, pause_playing: true, prefer_local: true
}

export const limits = [
  { key: 'daily_gb', label: '每日分片流量', unit: 'GB', max: 100 },
  { key: 'daily_episodes', label: '每日分析集数', unit: '集', max: 500 },
  { key: 'mbps', label: '分片读取带宽', unit: 'Mbps', max: 100 },
  { key: 'interval_minutes', label: '分集最短间隔', unit: '分钟', max: 1440 }
] as const

export function validProtection(config: SkipProtection) {
  return limits.every(({ key, max }) => Number.isInteger(config[key]) && config[key] >= 1 && config[key] <= max)
}

export function guardStatus(guard: Pick<SkipGuard, 'reason' | 'wait_seconds'>) {
  if (guard.wait_seconds > 0) return guard.reason + '，还需约 ' + Math.ceil(guard.wait_seconds / 60) + ' 分钟'
  return guard.reason || '可以取样'
}
