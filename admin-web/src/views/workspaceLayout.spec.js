import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'

const read = name => readFileSync(new URL(name + '.vue', import.meta.url), 'utf8')
const layouts = {
  VideoUpload: ['IngestHistory', 'local-workspace'],
  ScrapePreview: ['match-workspace', 'match-editor'],
  AVManualScrape: ['lookup-workspace', 'lookup-source'],
  CloudDownloadList: ['download-queue', '完整表格', 'cloudTableRef'],
  LtxCatalogue: ['catalogue-search', 'catalogue-line'],
  Dashboard: ['overview-analysis'],
  VideoList: ['library-toolbar'],
  TaskMonitor: ['job-summary'],
  ActorManage: ['MediaShelf'], FilmCollections: ['MediaShelf'],
  CollectionManage: ['MediaShelf'], ImageCollectionManage: ['MediaShelf'],
  DramaManage: ['series-covers'], DramaDetail: ['episode-workspace'],
  TvSeriesManage: ['series-console'], PendingDeleteShorts: ['review-console'],
  ImageManage: ['gallery-bar'], UserManage: ['account-list'],
  IPTVManage: ['playlist-studio'], TvAppManage: ['release-strip'],
  Toolbox: ['tool-catalogue'], ToolboxEd2k: ['link-workspace'],
  ToolboxArchiveImport: ['batch-centre'], ArchiveImportWorkspace: ['archive-desk'],
  ToolboxImageWorkbench: ['image-studio'], ToolboxOrphanFiles: ['scan-centre'],
  ToolboxPasswordVault: ['vault-index'], ToolboxChinaMap: ['map-controls'],
  SystemSettings: ['preferences-layout'], ForumPostList: ['post-reader'],
  CloudGuard: ['guard-workspace'], Login: ['login-layout'], CloudArchiveImport: ['import-source']
}

describe('管理端主要工作区和原有功能入口', () => {
  it.each(Object.entries(layouts))('%s 采用独立内容布局', (file, markers) => {
    const source = read(file)
    const template = source.slice(source.indexOf('<template>'), source.lastIndexOf('</template>'))
    for (const marker of markers) expect(template.includes(marker), marker).toBe(true)
  })
})

describe('工作区切换与数据边界', () => {
  it('入库记录只读，切换不销毁本地上传表单', () => {
    const upload = read('VideoUpload')
    expect(upload).toMatch(/<IngestHistory v-if="!localOpen" \/>\s*<div v-show="localOpen"/)
    expect(upload).toMatch(/function selectLocalFiles\(\) \{\s*localOpen.value = true/)
    const history = read('../components/IngestHistory')
    expect(history).toContain('getAdminVideos({ page: target, page_size: 20, q }, controller.signal)')
    expect(history).toContain('onBeforeUnmount(() => request?.abort())')
    expect(history).toContain('播放来源')
  })

  it('云下载的归档模式与选中行保留完整表格，自动预览不打开手机抽屉', () => {
    const queue = read('CloudDownloadList')
    expect(queue).toContain('fullTable.value || archiveSelection.value')
    expect(queue).toContain(':disabled="!!selectedCloudFileRows.length"')
    expect(queue).toMatch(/v-show="showTable"[^>]*>\s*<el-table\s+ref="cloudTableRef"/)
    expect(queue).toContain(':automatic="inspectedID === undefined"')
    expect(queue).toContain('@click="changeArchive([inspectedFile])"')
  })

  it('卡片保留表格、展开管理和真实成员数，过期响应不能串到另一合集', () => {
    const shelf = read('../components/base/MediaShelf')
    expect(shelf).toContain('v-if="table || !rows.length" name="table"')
    expect(shelf).toContain('v-if="selected === row.id"')
    expect(shelf).toContain('getAdminImages({ ...params, active: 1 })')
    expect(shelf).toContain("getAdminVideos({ ...params, type: 'short' })")
    expect(shelf).toContain('onCleanup(() => { stale = true })')
    for (const name of ['ActorManage', 'FilmCollections', 'ImageCollectionManage', 'CollectionManage']) {
      const page = read(name)
      expect(page).toMatch(/#actions="\{ row \}">[\s\S]+?@click=/)
      expect(page).toMatch(/<template #table>\s*<div class="table-wrap">\s*<el-table/)
    }
  })

  it('密码操作仅在选中条目内出现，打开条目不会直接取密码', () => {
    const vault = read('ToolboxPasswordVault')
    expect(vault).toContain('@click="entryId = entryId === row.id ? null : row.id"')
    const details = vault.match(/<section v-if="entryId === row.id"[\s\S]*?<\/section>/)?.[0] || ''
    for (const action of ['showPassword(row)', 'handleCopyCommand(command, row)', 'openEditDialog(row)', 'deleteEntry(row)']) {
      expect(details).toContain(action)
    }
  })

  it('压缩包先显示目标、密码，再展开附加资料且保留提交确认', () => {
    const dialog = read('../components/CloudDownloadImportDialog')
    expect(dialog).toMatch(/label="默认视频合集"[\s\S]+label="默认图片合集"[\s\S]+label="有密码"[\s\S]+<details[\s\S]+label="默认标签"/)
    expect(dialog).toContain('validateArchiveImportForm(archiveForm)')
  })
})
