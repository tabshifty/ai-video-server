import { readFileSync } from 'node:fs'
import { computed, nextTick, reactive, ref } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import * as helpers from './videoList.helpers'
import * as remoteHelpers from './videoUpload.remote'
import { useSavedViews } from '../components/base/useSavedViews'

const source = readFileSync(new URL('./VideoList.vue', import.meta.url), 'utf8')
const setup = source.match(/<script setup>([\s\S]*?)<\/script>/)[1]
  .replace(/^import\s[\s\S]*?from ['"][^'"]+['"]\n/gm, '')

function createPage() {
  const getAdminVideos = vi.fn().mockResolvedValue({ items: [], total_count: 0 })
  const getAdminCollections = vi.fn().mockResolvedValue({ items: [{ id: 'c1', name: '历史合集', active: false }] })
  const bindings = {
    ...helpers, ...remoteHelpers, computed, nextTick, reactive, ref, useSavedViews,
    onMounted: () => {}, onBeforeUnmount: () => {}, useRouter: () => ({}),
    getAdminVideos, getAdminCollections,
    EditPen: {}, Delete: {}, MoreFilled: {},
    ElMessage: { error: vi.fn() }
  }
  const page = new Function(...Object.keys(bindings), `${setup}\nreturn {
    query, quickSearch, filterDraft, filterDrawerVisible, list, total, selectedRows,
    hasActiveFilters, activeFilterChips, applyFilters, applyFilterDrawer, resetFilters,
    openFilterDrawer, syncFilterDraftFromQuery, removeFilter, setPage, saveView, selectVideoView,
    searchFilterCollections, filterCollectionOptions, loadingFilterCollections
  };`)(...Object.values(bindings))
  return { page, getAdminVideos, getAdminCollections }
}

const flush = async () => { for (let i = 0; i < 8; i++) await Promise.resolve() }

describe('视频列表合集筛选行为', () => {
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

})
