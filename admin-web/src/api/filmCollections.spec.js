import { describe, expect, it, vi } from 'vitest'
import request from './request'
import { filmCollections } from './filmCollections'

vi.mock('./request', () => ({ default: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() } }))

describe('影片合集管理接口', () => {
  it.each(['movie', 'av'])('%s 使用自己的目录、封面和成员接口', (kind) => {
    const api = filmCollections(kind)
    const base = '/admin/' + kind + '-collections'
    const form = { title: '精选', active: true, sort_order: 5 }
    api.list({ page: 2 })
    expect(request.get).toHaveBeenLastCalledWith(base, { params: { page: 2 } })
    api.save(null, form)
    expect(request.post).toHaveBeenLastCalledWith(base, form)
    api.save('a', form)
    expect(request.put).toHaveBeenLastCalledWith(base + '/a', form)
    api.candidates('a', { members: 1, q: '星' })
    expect(request.get).toHaveBeenLastCalledWith(base + '/a/videos', { params: { members: 1, q: '星' } })
    for (const action of ['add', 'remove']) {
      api.changeMembers('a', action, ['b'])
      expect(request.post).toHaveBeenLastCalledWith(base + '/a/videos', { action, video_ids: ['b'] })
    }
    api.remove('a')
    expect(request.delete).toHaveBeenLastCalledWith(base + '/a')
  })
})
