import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'

const read = (path) => readFileSync(new URL(path, import.meta.url), 'utf8')

describe('电视剧管理与普通视频入口隔离', () => {
  it('提供独立路由、导航和管理接口', () => {
    expect(read('../router/index.js')).toContain('/tv-series')
    expect(read('../components/base/commandPalette.helpers.js')).toContain('电视剧管理')
    expect(read('../api/admin.js')).toContain('AdminTvSeries')
    expect(read('../api/admin.js')).toContain('/admin/tv/series')
  })

  it('普通上传、列表及通用刮削不提供分集入口', () => {
    for (const file of ['VideoUpload.vue', 'VideoList.vue', 'ScrapePreview.vue']) {
      const source = read(`./${file}`)
      expect(source, file).not.toContain('value="episode"')
      expect(source, file).not.toContain('剧集分集')
    }
  })
})
