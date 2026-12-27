import { describe, expect, it } from 'vitest'
import { canStartDramaImport, dramaImportLabel, dramaImportStatusMeta } from './cloudDramaImport.helpers'

describe('115 短剧导入入口', () => {
  it('已完成且未导入的任务才提供入口', () => {
    expect(canStartDramaImport({ status: 'completed' })).toBe(true)
    expect(canStartDramaImport({ status: 'completed', protocol: 'drive' })).toBe(false)
    expect(canStartDramaImport({ status: 'downloading' })).toBe(false)
    expect(canStartDramaImport({ status: 'completed', local_file_deleted_at: '2026-11-25' })).toBe(false)
  })

  it('已导入或导入中不再提供入口', () => {
    for (const status of ['imported', 'skipped_existing', 'queued', 'hashing', 'copying', 'creating']) {
      expect(canStartDramaImport({ status: 'completed', import: { status } }), status).toBe(false)
    }
    expect(canStartDramaImport({ status: 'completed', import: { status: 'failed' } })).toBe(true)
  })

  it('已存在短剧批次时不再提供入口并显示状态', () => {
    expect(canStartDramaImport({ status: 'completed', drama_import: { status: 'completed' } })).toBe(false)
    expect(dramaImportLabel({ drama_import: { status: 'completed' } })).toBe('查看短剧导入')
    expect(dramaImportLabel({ drama_import: { status: 'importing' } })).toBe('短剧导入中')
    expect(dramaImportLabel({ drama_import: { status: 'failed' } })).toBe('短剧导入未完成')
  })
})

describe('115 短剧导入状态', () => {
  it('按批次状态给出列内标签', () => {
    expect(dramaImportStatusMeta({ drama_import: { status: 'completed' } })).toEqual({ label: '短剧已导入', tone: 'success' })
    expect(dramaImportStatusMeta({ drama_import: { status: 'importing' } })).toEqual({ label: '短剧导入中', tone: 'warning' })
    expect(dramaImportStatusMeta({ drama_import: { status: 'partial' } })).toEqual({ label: '短剧部分导入', tone: 'warning' })
    expect(dramaImportStatusMeta({ drama_import: { status: 'failed' } })).toEqual({ label: '短剧导入失败', tone: 'danger' })
    expect(dramaImportStatusMeta({})).toBeNull()
  })
})
