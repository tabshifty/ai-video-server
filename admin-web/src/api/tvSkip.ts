import request from './request'

export type TvSkipSegment = {
  kind: 'intro' | 'recap' | 'credits'
  start_ms: number
  end_ms: number
  automatic: boolean
}

export type TvSkipEpisode = {
  episode_id: string
  number: number
  revision: number
  duration_ms: number
  status: 'idle' | 'queued' | 'running' | 'ready' | 'failed'
  bytes: number
  elapsed_ms: number
  error?: string
  manual: boolean
  skip_segments?: TvSkipSegment[]
}

export type TvSkipSeason = { season: number, enabled: boolean, items: TvSkipEpisode[] }
type EpisodeRef = Pick<TvSkipEpisode, 'episode_id' | 'revision'>
export type TvSkipChange =
  | { action: 'enable' | 'pause' | 'retry' }
  | (EpisodeRef & { action: 'set', skip_segments: TvSkipSegment[] })
  | (EpisodeRef & { action: 'reset' })

export function getTvSkip(seriesId: string, season: number) {
  return request.get<unknown, TvSkipSeason>(`/admin/tv/series/${seriesId}/skip`, { params: { season } })
}

export function saveTvSkip(seriesId: string, change: TvSkipChange & { season: number }) {
  return request.post<unknown, { saved: boolean }>(`/admin/tv/series/${seriesId}/skip`, change)
}

export type SkipProtection = {
  daily_gb: number
  daily_episodes: number
  mbps: number
  interval_minutes: number
  pause_playing: boolean
  prefer_local: boolean
}
export type SkipGuard = {
  config: SkipProtection
  attempts: number
  used_bytes: number
  reserved_bytes: number
  playing: boolean
  running: boolean
  risk: string
  risk_id: string
  reason: string
  wait_seconds: number
}

const guardPath = '/admin/tv/skip-guard'
export const getSkipGuard = () => request.get<unknown, SkipGuard>(guardPath)
export const saveSkipGuard = (config: SkipProtection) => request.post<unknown, SkipGuard>(guardPath, config)
export const resumeSkipGuard = (riskId: string) =>
  request.post<unknown, SkipGuard>(guardPath + '/resume', { risk_id: riskId })
