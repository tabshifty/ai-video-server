import { readFileSync } from 'node:fs'
import { computed, nextTick, reactive, ref } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import { formatAdminDateTime } from '../utils/dateTime'
import * as helpers from './videoList.helpers'
import * as remoteHelpers from './videoUpload.remote'
import { parseListQuery } from '../router/listState'
import { useSavedViews } from '../components/base/useSavedViews'

const source = readFileSync(new URL('./VideoList.vue', import.meta.url), 'utf8')
const setup = source.match(/<script setup>([\s\S]*?)<\/script>/)[1]
  .replace(/^import\s[\s\S]*?from ['"][^'"]+['"]\n/gm, '')

function createPage(overrides = {}) {
  const getAdminVideos = vi.fn().mockResolvedValue({ items: [], total_count: 0 })
  const getAdminCollections = vi.fn().mockResolvedValue({ items: [{ id: 'c1', name: '历史合集', active: false }] })
  const getRotationSelection = vi.fn()
  const bindings = {
    ...helpers, ...remoteHelpers, formatAdminDateTime, computed, nextTick, reactive, ref, useSavedViews,
    onMounted: () => {}, onBeforeUnmount: () => {}, useRouter: () => ({}), useRoute: () => ({ query: {} }),
    useListState(query, choices, { initial }) {
      Object.assign(query, parseListQuery(query, { ...bindings.useRoute().query, ...initial }, choices))
    },
    getAdminVideos, getAdminCollections, getRotationSelection,
    EditPen: {}, Delete: {}, MoreFilled: {},
    ElMessage: { error: vi.fn(), warning: vi.fn(), success: vi.fn() }, ...overrides
  }
  const page = new Function(...Object.keys(bindings), `${setup}\nreturn {
    requestOptimization, sortMode, videoPageWidth, columnVisibility, isColumnVisible, mediaMeta,
    gridMode, setViewOption, selectGridRow, openPreview, closePreview, preview, inspectedID, inspectedMovie,
    query, quickSearch, filterDraft, filterDrawerVisible, list, total, selectedRows,
    hasActiveFilters, activeFilterChips, applyFilters, applyFilterDrawer, resetFilters,
    openFilterDrawer, syncFilterDraftFromQuery, removeFilter, setPage, saveView, selectVideoView,
    selectRotationFilterResults, rotationSnapshot, rotationSnapshotLoading, rotationRowSelectable,
    rotationBatchPanel, openBatchRotation, onRowSelectionSelect, onBatchRotationSubmitted,
    searchFilterCollections, filterCollectionOptions, loadingFilterCollections
  };`)(...Object.values(bindings))
  return { page, getAdminVideos, getAdminCollections, getRotationSelection }
}

const flush = async () => { for (let i = 0; i < 8; i++) await Promise.resolve() }

describe('快速预览与网格选择', () => {
  it('工作台影片链接限定已就绪电影，切换详情不改变批量选择', () => {
    const { page } = createPage({ useRoute: () => ({ query: { type: 'movie', focus: 'b' } }) })
    expect(page.query).toMatchObject({ type: 'movie', status: 'ready', page: 1 })
    expect(page.gridMode.value).toBe(true)
    page.list.value = [{ id: 'a' }, { id: 'b' }]
    expect(page.inspectedMovie.value.id).toBe('b')
    page.selectGridRow(page.list.value[0])
    page.inspectedID.value = null
    expect(page.inspectedMovie.value).toBeNull()
    expect(page.selectedRows.value).toEqual([page.list.value[0]])
    page.list.value = [{ id: 'c' }]
    page.inspectedID.value = 'c'
    expect(page.inspectedMovie.value.id).toBe('c')
    page.list.value = [{ id: 'd' }]
    expect(page.inspectedMovie.value).toBeNull()
    expect(page.preview.value).toBeNull()
  })

  it('普通片库入口不附加工作台的状态筛选', () => {
    const { page } = createPage({ useRoute: () => ({ query: { type: 'movie' } }) })
    expect(page.query.status).toBe('')
  })

  it('只打开可播放项，独立保存筛选、排序和分页，关闭时保留勾选', () => {
    const { page, getAdminVideos } = createPage()
    Object.assign(page.query, { page: 2, q: '测试', sort_by: 'duration', sort_order: 'desc' })
    page.total.value = 22
    page.list.value = [{ id: 'a', status: 'processing' }, { id: 'b', status: 'ready' }]
    page.selectGridRow(page.list.value[0])
    page.openPreview(page.list.value[0])
    expect(page.preview.value).toBeNull()
    page.openPreview(page.list.value[1])
    expect(page.preview.value.filters).toEqual(page.query)
    expect(page.preview.value.start).toMatchObject({ page: 2, size: 20, index: 1, total: 22 })
    page.preview.value.filters.page++
    page.closePreview()
    expect(page.query.page).toBe(2)
    expect(page.selectedRows.value).toEqual([page.list.value[0]])
    expect(getAdminVideos).not.toHaveBeenCalled()
  })

  it('切换显示方式沿用当前选择，网格可取消单项', async () => {
    const { page } = createPage()
    page.list.value = [{ id: 'a' }, { id: 'b' }]
    page.selectedRows.value = [page.list.value[1]]
    page.setViewOption('grid', true)
    page.selectGridRow(page.list.value[0])
    page.selectGridRow(page.list.value[1])
    page.setViewOption('grid', false)
    await nextTick()
    expect(page.gridMode.value).toBe(false)
    expect(page.selectedRows.value).toEqual([page.list.value[0]])
  })
})

describe('视频列表合集筛选行为', () => {
  it('仪表盘链接只预填支持的视频类型，重置后回到全部视频', () => {
    const from = type => createPage({ useRoute: () => ({ query: { type } }) }).page
    const page = from('movie')
    expect(page.query.type).toBe('movie')
    expect(page.filterDraft.type).toBe('movie')
    page.resetFilters()
    expect(page.query.type).toBe('')
    expect(page.query.page).toBe(1)
    expect(from('episode').query.type).toBe('')
  })
  it('刷新地址中的筛选、分页和排序与列表及筛选抽屉保持一致', () => {
    const query = { type: 'short', q: '夜航', status: 'ready', page: '3', page_size: '50', sort_by: 'duration', sort_order: 'asc' }
    const { page } = createPage({ useRoute: () => ({ query }) })
    expect(page.query).toMatchObject({ ...query, page: 3, page_size: 50 })
    expect(page.quickSearch.value).toBe('夜航')
    expect(page.filterDraft).toMatchObject({ q: '夜航', status: 'ready', type: 'short' })
    expect(page.sortMode.value).toBe('duration_asc')
  })
  it('抽屉取消不改变查询，应用合集后组合查询并回到第一页', async () => {
    const { page, getAdminVideos } = createPage()
    page.query.page = 3
    page.openFilterDrawer()
    Object.assign(page.filterDraft, { q: '示例', type: 'short', status: 'failed', collection_id: 'c1' })
    expect(page.query.collection_id).toBe('')
    expect(getAdminVideos).not.toHaveBeenCalled()
    page.applyFilterDrawer()
    await flush()
    expect(page.query).toMatchObject({ page: 1, q: '示例', type: 'short', status: 'failed', collection_id: 'c1' })
    expect(getAdminVideos).toHaveBeenCalledTimes(1)
    expect(page.filterDrawerVisible.value).toBe(false)
    expect(page.hasActiveFilters.value).toBe(true)
    expect(page.activeFilterChips.value).toContainEqual({ key: 'collection_id', label: '视频合集', value: '历史合集' })
    page.setPage(2)
    expect(getAdminVideos.mock.calls.at(-1)[0]).toMatchObject({ page: 2, collection_id: 'c1' })
  })

  it('关闭抽屉丢弃草稿且不触发视频查询', async () => {
    const { page, getAdminVideos } = createPage()
    page.query.collection_id = 'c1'
    page.openFilterDrawer()
    page.filterDraft.collection_id = 'c2'
    page.syncFilterDraftFromQuery()
    expect(page.filterDraft.collection_id).toBe('c1')
    expect(page.query.collection_id).toBe('c1')
    expect(getAdminVideos).not.toHaveBeenCalled()
    await flush()
  })

  it('右侧查询应用关键词且保留合集；重置清空所有条件、排序和选择', async () => {
    const { page, getAdminVideos } = createPage()
    Object.assign(page.query, { collection_id: 'c1', type: 'short', status: 'failed', page: 4, sort_by: 'duration', sort_order: 'desc' })
    page.quickSearch.value = '新关键词'
    page.applyFilters()
    expect(page.query).toMatchObject({ q: '新关键词', collection_id: 'c1', page: 1 })
    page.selectedRows.value = [{ id: 'v1' }]
    page.list.value = [{ id: 'v1' }]
    page.total.value = 100
    page.resetFilters()
    expect(page.query).toMatchObject({ page: 1, q: '', type: '', status: '', collection_id: '', sort_by: '', sort_order: '' })
    expect(page.filterDraft).toMatchObject({ q: '', type: '', status: '', collection_id: '' })
    expect(page.quickSearch.value).toBe('')
    expect(page.selectedRows.value).toEqual([])
    expect(page.list.value).toEqual([])
    expect(page.total.value).toBe(0)
    await flush()
    expect(getAdminVideos).toHaveBeenCalledTimes(2)
    expect(page.hasActiveFilters.value).toBe(false)
  })

  it('移除合集标签保留其他筛选；保存视图往返恢复合集且内置视图清空合集', async () => {
    const { page } = createPage()
    Object.assign(page.query, { collection_id: 'c1', q: '关键词' })
    const id = page.saveView('合集视图')
    page.removeFilter('collection_id')
    expect(page.query).toMatchObject({ collection_id: '', q: '关键词', page: 1 })
    await page.selectVideoView(id)
    expect(page.query.collection_id).toBe('c1')
    expect(page.filterDraft.collection_id).toBe('c1')
    await page.selectVideoView('builtin-all')
    expect(page.query.collection_id).toBe('')
  })

  it('远程选项包含停用合集且新搜索保留选中项', async () => {
    const { page, getAdminCollections } = createPage()
    await page.searchFilterCollections('历史')
    expect(getAdminCollections).toHaveBeenLastCalledWith({ q: '历史', page: 1, page_size: 50 })
    expect(page.filterCollectionOptions.value).toEqual([{ value: 'c1', label: '历史合集' }])
    page.filterDraft.collection_id = 'c1'
    getAdminCollections.mockResolvedValueOnce({ items: [{ id: 'c2', name: '另一合集' }] })
    await page.searchFilterCollections('另一')
    expect(page.filterCollectionOptions.value.map(item => item.value)).toEqual(['c1', 'c2'])
    expect(page.loadingFilterCollections.value).toBe(false)
  })
  it('合集搜索只接受最新返回，失败结束加载且不清空原有选项', async () => {
    const { page, getAdminCollections } = createPage()
    let resolveFirst
    getAdminCollections.mockImplementationOnce(() => new Promise(resolve => { resolveFirst = resolve }))
    const first = page.searchFilterCollections('旧')
    await page.searchFilterCollections('新')
    resolveFirst({ items: [{ id: 'stale', name: '过期候选' }] })
    await first
    expect(page.filterCollectionOptions.value.map(item => item.value)).toEqual(['c1'])
    getAdminCollections.mockRejectedValueOnce(new Error('请求失败'))
    await page.searchFilterCollections('失败')
    expect(page.loadingFilterCollections.value).toBe(false)
    expect(page.filterCollectionOptions.value.map(item => item.value)).toEqual(['c1'])
  })

  it('批量旋转跨页保留固定的筛选快照，可排除原成员且不勾选新视频', async () => {
    const { page, getAdminVideos, getRotationSelection } = createPage()
    const one = { id: 'v1' }
    const two = { id: 'v2' }
    const added = { id: 'new' }
    Object.assign(page.query, { collection_id: 'c1', q: '筛选词' })
    page.list.value = [one]
    getRotationSelection.mockResolvedValueOnce({ video_ids: ['v1', 'v2'] })
    await page.selectRotationFilterResults()
    expect(getRotationSelection).toHaveBeenLastCalledWith(expect.objectContaining({ collection_id: 'c1', q: '筛选词' }))

    getAdminVideos.mockResolvedValueOnce({ items: [two, added], total_count: 3 })
    page.setPage(2)
    await flush()
    expect(page.selectedRows.value).toEqual([two])
    expect(page.rotationRowSelectable(added)).toBe(false)
    page.onRowSelectionSelect([], two)
    const openSelection = vi.fn()
    page.rotationBatchPanel.value = { openSelection }
    page.openBatchRotation()
    expect(openSelection).toHaveBeenCalledWith(['v1'])
    page.onBatchRotationSubmitted('retry')
    expect(Array.from(page.rotationSnapshot.value.selected)).toEqual(['v1'])
    page.onBatchRotationSubmitted('selection')
    expect(page.rotationSnapshot.value).toBeNull()
  })

  it('更换筛选时丢弃进行中的全选请求', async () => {
    const { page, getRotationSelection } = createPage()
    let resolveSnapshot
    getRotationSelection.mockImplementationOnce(() => new Promise(resolve => { resolveSnapshot = resolve }))
    page.query.collection_id = 'c1'
    const request = page.selectRotationFilterResults()
    page.removeFilter('collection_id')
    resolveSnapshot({ video_ids: ['old'] })
    await request
    expect(page.rotationSnapshot.value).toBeNull()
    expect(page.rotationSnapshotLoading.value).toBe(false)
  })

})

describe('视频列表按内容宽度分配列', () => {
  it('侧栏展开时将次要信息移入标题区，恢复宽度后回到独立列', () => {
    const { page } = createPage()
    page.list.value = [{ id: 'v1', upload_user: '测试用户', file_size: 1048576 }]
    const original = [...page.columnVisibility.value]
    page.videoPageWidth.value = 752
    expect(page.isColumnVisible('size')).toBe(false)
    expect(page.isColumnVisible('upload_user')).toBe(false)
    expect(page.mediaMeta.value.get('v1')).toContain('测试用户')
    page.videoPageWidth.value = 1008
    expect(page.isColumnVisible('size')).toBe(true)
    expect(page.isColumnVisible('created_at')).toBe(false)
    page.videoPageWidth.value = 1168
    expect(page.isColumnVisible('created_at')).toBe(true)
    expect(page.mediaMeta.value.get('v1')).toBe('')
    expect(page.columnVisibility.value).toEqual(original)
  })

  it('用户关闭标题列后不再自动收起上传用户与时间', () => {
    const { page } = createPage()
    page.videoPageWidth.value = 752
    page.columnVisibility.value = ['upload_user', 'created_at', 'operations']
    expect(page.isColumnVisible('upload_user')).toBe(true)
    expect(page.isColumnVisible('created_at')).toBe(true)
  })
})

describe('长视频单条优化', () => {
  it('只提交确认过的版本，取消时不排队', async () => {
    const previewStorage = vi.fn().mockResolvedValue({ revision: 'v1' })
    const optimizeStorage = vi.fn().mockResolvedValue({})
    const confirm = vi.fn().mockRejectedValueOnce('cancel').mockResolvedValueOnce('confirm')
    const { page } = createPage({ previewStorage, optimizeStorage, storageMessage: () => '预估', ElMessageBox: { confirm } })
    page.sortMode.value = 'storage'
    expect(page.query).toMatchObject({ sort_by: 'storage', sort_order: 'desc' })
    await page.requestOptimization({ id: 'abc' })
    expect(optimizeStorage).not.toHaveBeenCalled()
    await page.requestOptimization({ id: 'abc' })
    expect(previewStorage).toHaveBeenCalledTimes(2)
    expect(optimizeStorage).toHaveBeenCalledExactlyOnceWith('abc', 'v1')
  })
})
