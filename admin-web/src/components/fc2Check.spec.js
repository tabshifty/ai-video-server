import { describe, expect, it, vi } from 'vitest'
import { useFC2Check } from './fc2Check'

describe('FC2 实测', () => {
  it('只发送单个商品号，去除分隔变体，保留各站独立结果', async () => {
    const results = [
      { site: 'fc2cmadb', status: '成功', fields: ['标题', '演员'], elapsed_ms: 83 },
      { site: 'javdb', status: '需要登录', fields: null, elapsed_ms: 360 }
    ]
    const api = { post: vi.fn().mockResolvedValue({ results }) }
    const state = useFC2Check(api)
    state.input.value = ' fc2_ppv_123456 '
    await Promise.all([state.check(), state.check()])
    expect(api.post).toHaveBeenCalledTimes(1)
    expect(api.post).toHaveBeenCalledWith('/admin/av-scrape/fc2/check', { code: 'FC2-PPV-123456' }, { timeout: 120000 })
    expect(state.results.value).toEqual(results)
    state.input.value = '123457'
    expect(state.results.value).toEqual([])
    expect(state.code.value).toBe('FC2-PPV-123457')
  })
  it('不接受文件路径、多个番号或其他站点的编号，检测错误不暴露原始请求', async () => {
    const api = { post: vi.fn().mockRejectedValue(new Error('private')) }
    const state = useFC2Check(api)
    for (const value of ['/private/FC2-123456.mp4', 'FC2-123456 FC2-123457', 'ABC-123456', '000000', '']) {
      state.input.value = value
      await state.check()
      expect(state.code.value).toBe('')
    }
    expect(api.post).not.toHaveBeenCalled()
    state.input.value = 'FC2-123456'
    await state.check()
    expect(state.message.value).toContain('失败')
    expect(state.message.value).not.toContain('private')
    expect(state.pending.value).toBe(false)
  })
})
