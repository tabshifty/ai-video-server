import { describe, expect, it, vi } from 'vitest'
import { applyArchivePlan, getArchiveSettings, listArchiveModels, previewArchiveCollections, previewArchivePlan, saveArchiveSettings } from './archiveAssistant'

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
  it('补齐已有分组的合集只传版本与任务游标，绝不触发模型预览', () => {
    const { signal } = new AbortController()
    previewArchiveCollections('batch', { version: 3, revision: 5, attempt: 'A', draft: { files: ['保留'] } }, signal)
    expect(api.post).toHaveBeenLastCalledWith('/admin/archive-import/batches/batch/workspace/assistant/collections', {
      version: 3, cursor: { attempt: 'A', revision: 5 }
    }, { signal })
  })
  it('预览只发快照标识，确认时向本机提交预览编号和标题选择，不提交文件或原始草稿', () => {
    const { signal } = new AbortController()
    previewArchivePlan('batch', { version: 2, revision: 3, attempt: 'A', draft: { files: ['不能外发'] } }, 4, signal)
    expect(api.post).toHaveBeenLastCalledWith('/admin/archive-import/batches/batch/workspace/assistant/preview', {
      version: 2, cursor: { revision: 3, attempt: 'A' }, settings_revision: 4, cleaned_names: true
    }, { signal, timeout: 375000 })
    const titles = [{ uniform: '亲子旅行 · 海边', choices: { f1: 'prefix' } }, null]
    applyArchivePlan('batch', 'plan', titles)
    expect(api.post).toHaveBeenLastCalledWith('/admin/archive-import/batches/batch/workspace/assistant/apply', { id: 'plan', titles })
  })
})
