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
