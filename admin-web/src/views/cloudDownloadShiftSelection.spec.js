import { readFileSync } from 'node:fs'
import { computed, nextTick, reactive, ref, watch } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import { canDeleteCloudDownloadFile } from './cloudDownloadFileDeletion.helpers'
import { cloudDownloadRowKey, resolveCloudShiftRangeSelection } from './cloudDownloadSelection.helpers'

// 直接执行列表页真实的 setup 逻辑，验证 Shift 区间勾选的端到端行为。
const setup = readFileSync(new URL('./CloudDownloadList.vue', import.meta.url), 'utf8')
  .match(/<script setup>([\s\S]*?)<\/script>/)[1]
  .replace(/^import\s[\s\S]*?from ['"][^'"]+['"]\n/gm, '')

function completedRow(id) {
  return { id, status: 'completed', local_path: `/tmp/${id}.mkv`, declared_name: `${id}.mkv` }
}

function createPage(rows) {
  // 模拟 el-table 的勾选存储：clearSelection / toggleRowSelection / getSelectionRows。
  const tableSelection = []
  const tableRef = {
    clearSelection: () => { tableSelection.length = 0 },
    toggleRowSelection: (row, selected) => {
      const index = tableSelection.findIndex((item) => item.id === row.id)
      if (selected && index < 0) tableSelection.push(row)
      if (!selected && index >= 0) tableSelection.splice(index, 1)
    },
    getSelectionRows: () => tableSelection.slice()
  }
  const bindings = {
    computed, nextTick, reactive, ref, watch,
    useListState: () => {}, useRouter: () => ({}),
    useRoute: () => ({ query: {} }),
    canDeleteCloudDownloadFile,
    cloudDownloadRowKey,
    resolveCloudShiftRangeSelection,
    window: { addEventListener: vi.fn(), removeEventListener: vi.fn() },
    onMounted: () => {}, onUnmounted: () => {},
    hasActiveImportTasks: () => false,
    hasActiveCloudFileDeletions: () => false,
    listCloudDownloads: vi.fn().mockResolvedValue({ items: rows, total_count: rows.length }),
    getCloudBrowserState: vi.fn().mockResolvedValue({ up: true, logged_in: true }),
    listCloudIngestBatches: vi.fn().mockResolvedValue({ items: [] })
  }
  const page = new Function(
    ...Object.keys(bindings),
    `${setup}\nreturn { list, fileSearch, query, searchFiles, switchQueue, clearStatusFilter, cloudTableRef, selectedCloudFileRows, selectionAnchorID, updateShiftKeyState, onCloudFileRowSelect, onCloudFileSelectionChange, onCloudFileSelectAll, clearCloudFileSelection };`
  )(...Object.values(bindings))
  page.list.value = rows
  page.cloudTableRef.value = tableRef
  return { page, tableSelection, request: bindings.listCloudDownloads }
}

const flush = async () => { for (let i = 0; i < 8; i++) await Promise.resolve() }

// 模拟点击复选框：el-table 先发 select，再发 selection-change。
function clickRow(page, tableSelection, row, { shift = false } = {}) {
  page.updateShiftKeyState({ shiftKey: shift })
  const index = tableSelection.findIndex((item) => item.id === row.id)
  const selecting = index < 0
  if (selecting) tableSelection.push(row)
  else tableSelection.splice(index, 1)
  page.onCloudFileRowSelect(tableSelection.slice(), row)
  page.onCloudFileSelectionChange(tableSelection.slice())
  page.updateShiftKeyState({ shiftKey: false })
}

const selectedIDs = (page) => page.selectedCloudFileRows.value.map((row) => row.id).sort((a, b) => a - b)

describe('115 云下载列表 Shift 区间勾选行为', () => {
  it('文件名检索清空旧勾选并保留归档、批次与队列视图间的条件', async () => {
    const rows = [1, 2].map(completedRow)
    const { page, tableSelection, request } = createPage(rows)
    clickRow(page, tableSelection, rows[0])
    Object.assign(page.query, { page: 3, archived: true, status: 'completed', ingest_batch_id: 'batch' })
    page.fileSearch.value = '  电影%_1  '
    page.searchFiles()
    await flush()
    expect(request).toHaveBeenCalledWith({
      page: 1, page_size: 20, q: '电影%_1', archived: true, status: 'completed', ingest_batch_id: 'batch'
    })
    expect(selectedIDs(page)).toEqual([])
    page.switchQueue(true)
    expect(page.query.q).toBe('电影%_1')
    page.clearStatusFilter()
    await flush()
    expect(request).toHaveBeenLastCalledWith({ page: 1, page_size: 20, archived: true })
    expect(page.fileSearch.value).toBe('')
  })

  it('先点一行再 Shift 点另一行，中间可勾选行整体被选中', async () => {
    const rows = [1, 2, 3, 4, 5].map(completedRow)
    const { page, tableSelection } = createPage(rows)

    clickRow(page, tableSelection, rows[1])
    expect(selectedIDs(page)).toEqual([2])

    clickRow(page, tableSelection, rows[3], { shift: true })
    await flush()
    expect(selectedIDs(page)).toEqual([2, 3, 4])
  })

  it('Shift 向上点击同样覆盖整段区间', async () => {
    const rows = [1, 2, 3, 4, 5].map(completedRow)
    const { page, tableSelection } = createPage(rows)

    clickRow(page, tableSelection, rows[4])
    clickRow(page, tableSelection, rows[2], { shift: true })
    await flush()
    expect(selectedIDs(page)).toEqual([3, 4, 5])
  })

  it('Shift 取消勾选时整段区间被移出，其余已选保持不变', async () => {
    const rows = [1, 2, 3, 4, 5].map(completedRow)
    const { page, tableSelection } = createPage(rows)

    clickRow(page, tableSelection, rows[0])
    clickRow(page, tableSelection, rows[2], { shift: true })
    await flush()
    expect(selectedIDs(page)).toEqual([1, 2, 3])

    // 锚点仍是第 1 行：Shift 取消第 2 行只移除锚点到第 2 行这一段。
    clickRow(page, tableSelection, rows[1], { shift: true })
    await flush()
    expect(selectedIDs(page)).toEqual([3])

    // 重新点第 1 行把锚点放回去，再 Shift 取消第 3 行，整段 1~3 都被移出。
    clickRow(page, tableSelection, rows[0])
    await flush()
    expect(selectedIDs(page)).toEqual([1, 3])

    clickRow(page, tableSelection, rows[2], { shift: true })
    await flush()
    expect(selectedIDs(page)).toEqual([])
  })

  it('区间内的不可勾选行被跳过', async () => {
    const rows = [1, 2, 3, 4, 5].map(completedRow)
    rows[2] = { id: 3, status: 'downloading', local_path: '/tmp/3.mkv' }
    const { page, tableSelection } = createPage(rows)

    clickRow(page, tableSelection, rows[0])
    clickRow(page, tableSelection, rows[3], { shift: true })
    await flush()
    expect(selectedIDs(page)).toEqual([1, 2, 4])
  })

  it('没有锚点时 Shift 点击退化为单行勾选，并成为新的锚点', async () => {
    const rows = [1, 2, 3].map(completedRow)
    const { page, tableSelection } = createPage(rows)

    clickRow(page, tableSelection, rows[2], { shift: true })
    await flush()
    expect(selectedIDs(page)).toEqual([3])
    expect(page.selectionAnchorID.value).toBe('3')

    clickRow(page, tableSelection, rows[0], { shift: true })
    await flush()
    expect(selectedIDs(page)).toEqual([1, 2, 3])
  })

  it('表头全选把锚点设为当前页首行，清空选择后锚点复位', async () => {
    const rows = [1, 2, 3].map(completedRow)
    const { page, tableSelection } = createPage(rows)

    for (const row of rows) tableSelection.push(row)
    page.onCloudFileSelectionChange(tableSelection.slice())
    page.onCloudFileSelectAll(tableSelection.slice())
    expect(page.selectionAnchorID.value).toBe('1')

    page.clearCloudFileSelection()
    expect(page.selectionAnchorID.value).toBe('')
    expect(selectedIDs(page)).toEqual([])
  })
})
