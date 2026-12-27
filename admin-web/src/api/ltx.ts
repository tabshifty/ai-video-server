import request from './request'

const base = '/admin/ltx'
const timeout = { timeout: 90000 }

export type SyncSettings = {
  enabled: boolean
  time: string
  proxy_enabled: boolean
  proxy_url: string
  has_proxy_auth?: boolean
  proxy_user?: string
  proxy_password?: string
  clear_proxy_auth?: boolean
}
export type Target = { account: string; id: string; path: string; missing?: boolean; matched?: boolean; message?: string }
export type Automation = {
  auto_new: boolean; auto_history: boolean; auto_translate: boolean
  concurrency: number; interval_seconds: number; wait_minutes: number; reserve_gb: number
  daily_limit: number; monthly_total: number; quota_percent: number; reserve_percent: number
}
export type Overview = {
  settings: Automation; stats: Record<string, number>; checking: boolean; problem?: string
  quota_note?: string; waiting_for_sync: boolean
}
export type SyncRun = {
  id: number; status: 'queued'|'running'|'success'|'unchanged'|'failed'; trigger: 'manual'|'daily'
  version: string; baseline: boolean; total: number; added: number; updated: number; removed: number
  restored: number; started_at: string; finished_at?: string; error?: string
}
export type ResourceLink = { id: number; protocol: string; file_name: string; size_bytes?: number; position: number; error?: string }
export type Field = 'title'|'overview'
type Workflow = {
  state: string; revision: number; effective_code?: string; normalized?: string; reason?: string; background_wait?: boolean
  video_id?: string; task_id?: number; task_status?: string; can_change_source?: boolean; progress?: number; origin?: 'new'|'history'|'manual'
  matches?: { id: string; title: string; code?: string; original_code?: string; release_date?: string; studio?: string; reason: string }[]
  candidates?: { id: string; path: string; size: number; duration: number; code?: string; suspect?: boolean; reason?: string }[]
  attempts?: { link_id: number; state: string; reason?: string }[]
  scrape_state?: string; scrape_note?: string; translation_state?: string; translation_note?: string
  fields?: Partial<Record<Field, { source: string; translated: string; state: string }>>
}
export type Resource = {
  id: number; code: string; title: string; title_zh: string; actors: string; date: string; maker: string
  cover: string; url: string; score?: number; votes?: number; shot: string; added_at: string; director: string
  historical: boolean; active: boolean; first_seen_at: string; version: string; links: ResourceLink[]; workflow?: Workflow
}
export type Action =
  | { action: 'correct'; code: string }
  | { action: 'match'; video_id: string }
  | { action: 'ingest'; link_id?: number }
  | { action: 'bind'; candidate_id: string }
  | { action: 'translate'; field?: Field }
  | { action: 'restore'|'ignore'|'rescan'|'retry'|'scrape' }

type Page<T> = { items: T[]; total_count: number; page: number; page_size: number }
export type ResourceList = Page<Resource> & { stats: { total: number; today: number; known_bytes: number; unknown_count: number; version: string } }

type PlaybackDetail = {
  id: string; title: string; description: string; cloud_only?: boolean; duration: number
  av?: { title: string; overview: string; code: string }
}

export const ltx = {
  async video(id: string) {
    const data = await request.get<unknown, PlaybackDetail>('/videos/' + encodeURIComponent(id))
    return {
      id: data.id, type: 'av', status: 'ready', duration_seconds: data.duration, cloud_only: data.cloud_only,
      title: data.av?.title || data.title, description: data.av?.overview || data.description, code: data.av?.code
    }
  },
  syncSettings: () => request.get<unknown, SyncSettings>(base + '/sync-settings'),
  saveSync: (body: SyncSettings) => request.put<unknown, SyncSettings>(base + '/sync-settings', body),
  testSync: (body: SyncSettings) => request.post<unknown, { version: string; elapsed_ms: number }>(base + '/sync-test', body, timeout),
  sync: () => request.post<unknown, SyncRun>(base + '/sync', {}, timeout),
  runs: (page: number, page_size: number) => request.get<unknown, Page<SyncRun>>(base + '/sync-runs', { params: { page, page_size } }),
  target: () => request.get<unknown, Target>(base + '/target'),
  checkTarget: () => request.post<unknown, Target>(base + '/target/check', {}, timeout),
  saveTarget: (target: Target) => request.post<unknown, Target>(base + '/target/save',
    { account: target.account, id: target.id, create: !!target.missing }, timeout),
  overview: () => request.get<unknown, Overview>(base + '/overview'),
  saveAutomation: (settings: Automation) => request.post(base + '/settings', settings),
  recheck: () => request.post(base + '/recheck', {}, timeout),
  resources: (params: Record<string, string | number>) => request.get<unknown, ResourceList>(base + '/resources', { params }),
  resource: (id: number) => request.get<unknown, Resource>(base + '/resources/' + id),
  action: (row: Resource, action: Action) => request.post(base + '/resources/' + row.id + '/action',
    { ...action, revision: row.workflow?.revision ?? 0 }, timeout),
  async preview(row: Resource, candidate_id: string) {
    const { token } = await request.post<unknown, { token: string }>(base + '/resources/' + row.id + '/preview',
      { revision: row.workflow?.revision ?? 0, candidate_id }, timeout)
    if (!token) throw new Error('预览已失效，请刷新后重试')
    return '/admin/cloud-drive/preview/' + encodeURIComponent(token) + '/index.m3u8'
  }
}
