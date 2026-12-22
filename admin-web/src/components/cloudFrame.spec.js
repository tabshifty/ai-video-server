import { afterEach, describe, expect, it, vi } from 'vitest'
import request from '../api/request'
import { captureCloudFrame } from './cloudFrame'

vi.mock('../api/request', () => ({ default: { post: vi.fn() } }))
afterEach(() => { vi.unstubAllGlobals(); vi.clearAllMocks() })

describe('115 预览截帧', () => {
  const video = { readyState: 2, videoWidth: 1920, videoHeight: 1080 }
  it('使用视频原始尺寸，将当前画面作为兜底图片上传', async () => {
    const drawImage = vi.fn()
    const canvas = {
      getContext: () => ({ drawImage }),
      toBlob: (done, type) => done(new Blob(['frame'], { type }))
    }
    vi.stubGlobal('document', { createElement: () => canvas })
    request.post.mockResolvedValue({ thumbnail_path: 'frame.jpg' })
    await captureCloudFrame('abc', video)
    expect(drawImage).toHaveBeenCalledWith(video, 0, 0)
    expect(canvas).toMatchObject({ width: 1920, height: 1080 })
    const [url, form] = request.post.mock.calls[0]
    expect(url).toBe('/admin/cloud-drive/videos/abc/cover?source=frame')
    expect(form.get('file').type).toBe('image/jpeg')
  })
  it.each([{ seeking: true }, { readyState: 1 }, { videoWidth: 0 }])('未就绪时不上传旧画面 %o', async state => {
    await expect(captureCloudFrame('abc', { ...video, ...state })).rejects.toThrow(/画面/)
    expect(request.post).not.toHaveBeenCalled()
  })
})
