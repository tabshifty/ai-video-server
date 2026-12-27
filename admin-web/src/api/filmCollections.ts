import request from './request'

export type FilmKind = 'movie' | 'av'
export type FilmCollection = {
  id: string
  title: string
  description: string
  sort_order: number
  active: boolean
  poster_url?: string
  member_count: number
  video_count: number
}
export type CollectionForm = Pick<FilmCollection, 'title' | 'description' | 'sort_order' | 'active'> & {
  cover_action: '' | 'auto' | 'upload' | 'video'
  cover_data?: string
  cover_video_id?: string
}
export type FilmCandidate = {
  id: string
  title: string
  code: string
  release_date?: string
  actors: string
  poster_url: string
  joined: boolean
  status: string
  duration: number
  quality: string
}
type Page<T> = { items: T[], total_count: number }

export function filmCollections(kind: FilmKind) {
  const base = kind === 'movie' ? '/admin/movie-collections' : '/admin/av-collections'
  return {
    list: (params: object) => request.get<unknown, Page<FilmCollection>>(base, { params }),
    save: (id: string | undefined, body: CollectionForm) => id
      ? request.put<unknown, { id: string }>(`${base}/${id}`, body)
      : request.post<unknown, { id: string }>(base, body),
    remove: (id: string) => request.delete(`${base}/${id}`),
    candidates: (id: string, params: object) =>
      request.get<unknown, Page<FilmCandidate>>(`${base}/${id}/videos`, { params }),
    changeMembers: (id: string, action: 'add' | 'remove', ids: string[]) =>
      request.post(`${base}/${id}/videos`, { action, video_ids: ids })
  }
}
