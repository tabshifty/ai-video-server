import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'

const read = (path) => readFileSync(new URL(path, import.meta.url), 'utf8')

describe('PC 管理端电视剧能力已下线', () => {
  it('不再注册电视剧管理路由、导航与 API', () => {
    expect(read('../router/index.js')).not.toContain('/tv-series')
    expect(read('../components/base/commandPalette.helpers.js')).not.toContain('电视剧管理')
    expect(read('../api/admin.js')).not.toContain('AdminTvSeries')
    expect(read('../api/admin.js')).not.toContain('/admin/tv/series')
  })

  it('不再提供剧集类型与季集字段', () => {
    for (const file of ['VideoUpload.vue', 'VideoList.vue', 'ScrapePreview.vue']) {
      const source = read(`./${file}`)
      expect(source, file).not.toContain('value="episode"')
      expect(source, file).not.toContain('剧集分集')
    }
  })
})
