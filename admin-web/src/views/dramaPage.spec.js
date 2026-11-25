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

  it('列表页展示集数与连载状态，不出现上架/下架', () => {
    const source = read('./DramaManage.vue')
    expect(source).toContain('episodeSummary')
    expect(source).toContain('连载中')
    expect(source).toContain('已完结')
    expect(source).not.toContain('上架')
    expect(source).not.toContain('下架')
  })
})
