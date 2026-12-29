import request from './request'

export type ArchivePrices = { input: number; output: number; cache_read: number; cache_write: number }
export type ArchiveSettings = {
  revision: number
  enabled: boolean
  protocol: 'chat' | 'responses'
  base_url: string
  model: string
  has_key: boolean
  prices: ArchivePrices | null
}
export type ArchiveSettingsInput = Omit<ArchiveSettings, 'has_key'> & { api_key: string; clear_key?: boolean }
export type ArchiveSnapshot = { version: number; revision: number; attempt: string }
export type ArchiveTitleSelection = { uniform: string; choices: Record<string, 'uniform' | 'filename' | 'prefix' | 'suggested'> } | null
export type ArchiveConfirmation = { snapshot: ArchiveSnapshot } & (
  { planID: string; titles: ArchiveTitleSelection[]; collectionsOnly?: boolean } |
  { changes: { id: string; fields: { title_mode: string; title?: string } }[] }
)
export type ArchivePlan = {
  id: string
  version: number
  cursor: Pick<ArchiveSnapshot, 'attempt' | 'revision'>
  model: string
  protocol: ArchiveSettings['protocol']
  collections_only?: boolean
  groups: {
    name: string; from: string[]; count: number; videos: number; images: number
    targets: { kind: 'video' | 'image'; name: string; reuse: boolean; shared: boolean; assigned?: boolean }[]
    review: boolean; reason?: string; title: string
    sources: { id: string; files: string[] }[]
    suggestions: Record<string, string>
  }[]
  original: number
  skipped: number
  retained_videos: string[] | null
  retained_images: string[] | null
  elapsed_ms: number
  cached: boolean
  usage?: { input: number; output: number; reasoning: number; cache_read: number; cache_write: number; cost?: number }
}

const settings = '/admin/archive-import/assistant'
const workspace = (id: string) => `/admin/archive-import/batches/${id}/workspace/assistant`

export const getArchiveSettings = () => request.get<never, ArchiveSettings>(settings)
export const saveArchiveSettings = (input: ArchiveSettingsInput) => request.put<never, ArchiveSettings>(settings, input)
export const listArchiveModels = (input: ArchiveSettingsInput) => request.post<never, string[]>(settings + '/models', input)
export const previewArchivePlan = (id: string, snapshot: ArchiveSnapshot, revision: number, signal: AbortSignal) =>
  request.post<never, ArchivePlan>(workspace(id) + '/preview', {
    version: snapshot.version, cursor: { attempt: snapshot.attempt, revision: snapshot.revision }, settings_revision: revision, cleaned_names: true
  }, { signal, timeout: 375000 })
export const previewArchiveCollections = (id: string, snapshot: ArchiveSnapshot, signal: AbortSignal) =>
  request.post<never, ArchivePlan>(workspace(id) + '/collections', {
    version: snapshot.version, cursor: { attempt: snapshot.attempt, revision: snapshot.revision }
  }, { signal })
export const applyArchivePlan = (id: string, previewID: string, titles: ArchiveTitleSelection[]) =>
  request.post<never, any>(workspace(id) + '/apply', { id: previewID, titles })
