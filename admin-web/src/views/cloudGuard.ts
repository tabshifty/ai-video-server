export const defaults = {
  enabled: true, pause_playing: true, daily_gb: 20, mbps: 10, concurrency: 1, confirm_gb: 5,
  session_seconds: 300, poll_seconds: 300, ltx_daily: 20, ltx_concurrency: 1, allow_history: false,
  breaker: true, failures: 5, cooldown_minutes: 30, notify: true, telegram: false
}
export type Settings = typeof defaults
export type GuardState = {
  config: Settings, paused: boolean, playing: boolean, reason: string,
  used_bytes: number, reserved_bytes: number, active: string[], risk: string,
  risk_id: string, risk_at?: string, wait_seconds: number, failures: number,
  has_bot: boolean, chat_id: string, delivery: string
}
export const bounds = {
  daily_gb: [1, 10000], mbps: [1, 1000], concurrency: [1, 8], confirm_gb: [1, 10000],
  session_seconds: [0, 900], poll_seconds: [30, 3600], ltx_daily: [1, 10000], ltx_concurrency: [1, 8],
  failures: [1, 100], cooldown_minutes: [1, 1440]
}
export function validGuard(c: Settings) {
  return Object.keys(defaults).every(key => {
    const val = c[key as keyof Settings]
    if (typeof defaults[key as keyof Settings] === 'boolean') return typeof val === 'boolean'
    const [min, max] = bounds[key as keyof typeof bounds]
    return typeof val === 'number' && Number.isInteger(val) && val >= min && val <= max
  })
}
export function bytes(n: number) {
  if (!n) return '0 GB'
  if (n < 1e9) return (n / 1e6).toFixed(1) + ' MB'
  return (n / 1e9).toFixed(2) + ' GB'
}
