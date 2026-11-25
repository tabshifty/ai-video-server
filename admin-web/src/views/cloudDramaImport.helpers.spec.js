import { describe, expect, it } from 'vitest'
import { canStartDramaImport, dramaImportLabel } from './cloudDramaImport.helpers'

describe('115 短剧导入入口', () => {
  it('已完成且未导入的任务才提供入口', () => {
    expect(canStartDramaImport({ status: 'completed' })).toBe(true)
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
