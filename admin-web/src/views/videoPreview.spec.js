import { describe, expect, it, vi } from 'vitest'
import { findPreview, previewPreferences, previewSeek, reusableLink } from './videoPreview'

const item = (id, status = 'ready') => ({ id, status })
const cursor = { page: 2, size: 2, total: 7, rows: [item(3), item(4, 'processing')], index: 0 }

describe('预览队列不修改列表位置', () => {
  it('向后越过不可播放的整页，允许预览待删除视频', async () => {
    const read = vi.fn(async page => ({ total_count: 7, items: page === 3
      ? [item(5, 'uploaded'), item(6, 'failed')] : [item(7, 'pending_delete')] }))
    const next = await findPreview(cursor, 1, read)
    expect(next).toMatchObject({ page: 4, index: 0, rows: [item(7, 'pending_delete')] })
    expect(read.mock.calls.map(([page]) => page)).toEqual([3, 4])
    expect(cursor.page).toBe(2)
  })

  it('向前从上一页末尾查找，到达边界不循环', async () => {
    const read = vi.fn(async () => ({ total_count: 7, items: [item(1), item(2)] }))
    const prev = await findPreview(cursor, -1, read)
    expect(prev.index).toBe(1)
    expect(await findPreview({ ...prev, index: 0 }, -1, read)).toBeNull()
    expect(read).toHaveBeenCalledTimes(1)
  })

  it('列表缩短时结束查找，读取失败向上报告', async () => {
    expect(await findPreview(cursor, 1, async () => ({ total_count: 2, items: [] }))).toBeNull()
    await expect(findPreview(cursor, 1, async () => { throw new Error('网络异常') })).rejects.toThrow('网络异常')
  })

  it('同页切换不请求列表，忽略缺少标识的记录', async () => {
    const rows = [item(1), item(''), item(2)]
    const next = await findPreview({ ...cursor, rows }, 1, vi.fn())
    expect(next.index).toBe(2)
  })
})

describe('预览播放状态', () => {
  it('仅接受有效偏好，损坏的本地数据回落到默认值', () => {
    expect(previewPreferences('{')).toMatchObject({ muted: false, volume: 1, rate: 1, auto: false })
    expect(previewPreferences('{"volume":-1,"rate":0,"muted":"0"}')).toEqual(previewPreferences(''))
    expect(previewPreferences('{"volume":0.4,"rate":1.5,"auto":true,"muted":true}')).toEqual({ volume: 0.4, rate: 1.5, auto: true, muted: true })
  })
  it('跳转不超过时长，未获取元数据时不跳转', () => {
    expect(previewSeek(100, 30, 111)).toBe(111)
    expect(previewSeek(10, -30, 111)).toBe(0)
    expect(previewSeek(0, 5, NaN)).toBeNull()
  })
  it('不复用临近过期、缺失或无效的签名', () => {
    const link = { signed_url: '/signed', expires_at: 120 }
    expect(reusableLink(link, 100)).toBe(true)
    expect(reusableLink(link, 118)).toBe(false)
    expect(reusableLink({ expires_at: 999 }, 100)).toBe(false)
  })
})
