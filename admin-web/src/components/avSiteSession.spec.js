import { describe, expect, it, vi } from 'vitest'
import { useAVSession, sessionHint } from './avSiteSession'

describe('AV 分站会话', () => {
  it('只在单独保存时发送 Cookie，检测只带番号', async () => {
    const api = {
      get: vi.fn().mockResolvedValue({ source: 'env' }),
      put: vi.fn().mockResolvedValue({ source: 'saved', has_env: true }),
      delete: vi.fn().mockResolvedValue({ source: 'env' }),
      post: vi.fn().mockResolvedValue({ message: '需要登录' }),
    }
    const state = useAVSession(api, 'javdb')
    await state.run('load')
    expect(state.status.value.source).toBe('env')
    state.cookie.value = 'sid=private'
    await state.run('save')
    expect(state.cookie.value).toBe('')
    expect(api.put).toHaveBeenCalledWith('/admin/av-scrape/session/javdb', { cookie: 'sid=private' })
    state.code.value = 'ABC-001'
    await state.run('check')
    expect(api.post).toHaveBeenCalledWith('/admin/av-scrape/session/javdb/check', { code: 'ABC-001' }, expect.anything())
    expect(sessionHint(state.message.value)).toContain('重新登录')
    await state.run('clear')
    expect(api.delete).toHaveBeenCalledWith('/admin/av-scrape/session/javdb')
    expect(state.status.value.source).toBe('env')
  })
  it('保存失败也清空敏感信息，不显示网络错误原文', async () => {
    const state = useAVSession({ put: vi.fn().mockRejectedValue(new Error('private')) }, 'javbus')
    state.cookie.value = 'sid=private'
    await state.run('save')
    expect(state.cookie.value).toBe('')
    expect(state.message.value).not.toContain('private')
    expect(sessionHint('需要年龄验证')).toContain('年龄')
    expect(sessionHint('需要人机验证')).toContain('人工')
  })
})
