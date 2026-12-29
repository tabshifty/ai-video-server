import { describe, expect, it, vi } from 'vitest'
import { applyArchivePlan, getArchiveSettings, listArchiveModels, previewArchivePlan, saveArchiveSettings } from './archiveAssistant'

const api = vi.hoisted(() => ({ get: vi.fn(), put: vi.fn(), post: vi.fn() }))
vi.mock('./request', () => ({ default: api }))

describe('压缩包智能整理接口', () => {
  it.each(['chat', 'responses'])('允许使用未保存的密钥获取模型并保存 %s 配置', (protocol) => {
    const settings = { protocol, base_url: 'https://example.org/v1', api_key: 'test-key', enabled: false, revision: 1 }
    getArchiveSettings()
    expect(api.get).toHaveBeenCalledWith('/admin/archive-import/assistant')
    listArchiveModels(settings)
    expect(api.post).toHaveBeenLastCalledWith('/admin/archive-import/assistant/models', settings)
    const saved = { ...settings, model: 'selected', enabled: true }
    saveArchiveSettings(saved)
    expect(api.put).toHaveBeenLastCalledWith('/admin/archive-import/assistant', saved)
  })
  it('预览只发快照标识，应用只发预览编号，不提交文件或原始草稿', () => {
    const { signal } = new AbortController()
    previewArchivePlan('batch', { version: 2, revision: 3, attempt: 'A', draft: { files: ['不能外发'] } }, 4, signal)
    expect(api.post).toHaveBeenLastCalledWith('/admin/archive-import/batches/batch/workspace/assistant/preview', {
      version: 2, cursor: { revision: 3, attempt: 'A' }, settings_revision: 4
    }, { signal, timeout: 375000 })
    applyArchivePlan('batch', 'plan')
    expect(api.post).toHaveBeenLastCalledWith('/admin/archive-import/batches/batch/workspace/assistant/apply', { id: 'plan' })
  })
})
