import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'

const read = (file) => readFileSync(new URL(file, import.meta.url), 'utf8')

describe('短剧管理端契约', () => {
  it('注册短剧路由与导航入口', () => {
    const router = read('../router/index.js')
    expect(router).toContain("import DramaManage from '../views/DramaManage.vue'")
    expect(router).toContain("{ path: '/dramas', component: DramaManage },")
    expect(router).toContain("{ path: '/dramas/:id', component: DramaDetail },")

    const nav = read('../components/base/commandPalette.helpers.js')
    expect(nav).toContain("path: '/dramas'")
    expect(nav).toContain("label: '短剧管理'")
  })

  it('短剧网格最小列宽不超过容器，详情页允许上传操作换行', () => {
    expect(read('./DramaManage.vue')).toContain('minmax(min(100%, 320px), 1fr)')
    expect(read('./DramaDetail.vue')).toMatch(/\.episode-actions\s*\{[^}]*flex-wrap:\s*wrap/)
  })

  it('详情页以 drama 类型、drama_id 与 episode_no 走分片上传', () => {
    const source = read('./DramaDetail.vue')
    expect(source).toContain("type: 'drama'")
    expect(source).toContain('drama_id: dramaId.value')
    expect(source).toContain('episode_no: row.episodeNo')
    expect(source).toContain('checkUpload(')
    expect(source).toContain('hasBlockingDramaRows(uploadRows.value)')
    expect(source).toContain('替换')
  })

  it('管理接口覆盖列表、详情、封面与集级操作', () => {
    const api = read('../api/admin.js')
    for (const path of [
      "request.get('/admin/dramas', { params })",
      '`/admin/dramas/${id}`',
      '`/admin/dramas/${id}/cover`',
      '`/admin/dramas/${dramaId}/episodes/${videoId}`',
      '`/admin/dramas/${dramaId}/episodes/compact`'
    ]) {
      expect(api).toContain(path)
    }
  })

  it('只使用 SectionCard 真实提供的插槽', () => {
    const card = read('../../src/components/base/SectionCard.vue')
    const supported = new Set([...card.matchAll(/\$slots\.(\w+)/g)].map((match) => match[1]))
    const detail = read('./DramaDetail.vue')
    expect(supported.has('title')).toBe(true)
    expect(supported.has('actions')).toBe(true)
    expect(detail).not.toContain('<template #header>')
    expect(detail).toContain('<template #title>短剧集')
    expect(detail).toContain('<template #actions>')
  })

  it('批量上传具备重复提交锁、非视频过滤与取消控制', () => {
    const detail = read('./DramaDetail.vue')
    expect(detail).toContain('starting.value = true')
    expect(detail).toContain('uploadAbortController.value?.abort()')
    expect(detail).toContain('isVideoFilename(file.name)')
    expect(detail).toContain('row.result !== \'success\'')
  })

  it('列表页搜索框与状态筛选保持同一行', () => {
    const source = read('./DramaManage.vue')
    expect(source).toMatch(/\.toolbar-search\s*\{[^}]*width:\s*20rem/)
    expect(source).toMatch(/\.toolbar-select\s*\{[^}]*width:\s*9\.5rem/)
  })

  it('115 任务列表提供短剧导入入口并复用批次进度', () => {
    const list = read('./CloudDownloadList.vue')
    expect(list).toContain("import DramaImportDialog from '../components/DramaImportDialog.vue'")
    expect(list).toContain('导入为短剧')
    expect(list).toContain('openDramaImport')

    const dialog = read('../components/DramaImportDialog.vue')
    expect(dialog).toContain('createDramaImport')
    expect(dialog).toContain('getDramaImportByTask')
    expect(dialog).toContain('getDramaImportBatch')
    expect(dialog).toContain('replace_existing')
    expect(dialog).toContain('previewDramaImport')
    expect(dialog).toContain("source_kind === 'file'")
    expect(dialog).toContain('episode_no: singleFile ? episodeNo : 0')
  })

  it('列表页展示集数与连载状态，不出现上架/下架', () => {
    const source = read('./DramaManage.vue')
    expect(source).toContain('episodeSummary')
    expect(source).toContain('连载中')
    expect(source).toContain('已完结')
    expect(source).not.toContain('上架')
    expect(source).not.toContain('下架')
  })
})
