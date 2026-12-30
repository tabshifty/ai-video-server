import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'
import VideoList from './VideoList.vue'

const source = readFileSync(new URL('./VideoList.vue', import.meta.url), 'utf8')

function extractBlock(tag) {
  const opening = source.match(new RegExp(`<${tag}[^>]*>`))

  expect(opening).not.toBeNull()
  const start = (opening?.index || 0) + (opening?.[0].length || 0)
  const closing = `</${tag}>`
  const end = tag === 'template' ? source.lastIndexOf(closing) : source.indexOf(closing, start)

  expect(end).toBeGreaterThan(start)
  return source.slice(start, end)
}

function extractBalancedBraceBlock(sourceText, openingPattern) {
  const opening = sourceText.match(openingPattern)
  if (!opening || opening.index === undefined) return null

  const openBraceIndex = opening.index + opening[0].lastIndexOf('{')
  let depth = 0

  for (let index = openBraceIndex; index < sourceText.length; index += 1) {
    if (sourceText[index] === '{') depth += 1
    if (sourceText[index] !== '}') continue

    depth -= 1
    if (depth === 0) {
      return {
        body: sourceText.slice(openBraceIndex + 1, index),
        closeBraceIndex: index,
        openingIndex: opening.index
      }
    }
  }

  return null
}

function extractElement(sourceText, openingPattern, closingTag) {
  const opening = sourceText.match(openingPattern)
  if (!opening || opening.index === undefined) return ''

  const start = opening.index
  const end = sourceText.indexOf(closingTag, start)
  if (end < 0) return ''
  return sourceText.slice(start, end + closingTag.length)
}

function findRule(styleSource, selector) {
  const escapedSelector = selector.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
  const match = styleSource.match(new RegExp(`${escapedSelector}\\s*\\{([^}]*)\\}`))

  expect(match).not.toBeNull()
  return match?.[1] || ''
}

function maskCommentsAndStrings(sourceText) {
  let masked = ''
  let state = 'code'

  for (let index = 0; index < sourceText.length; index += 1) {
    const char = sourceText[index]
    const next = sourceText[index + 1]
    if (state === 'code') {
      if (char === '/' && next === '/') {
        masked += '  '
        state = 'line-comment'
        index += 1
      } else if (char === '/' && next === '*') {
        masked += '  '
        state = 'block-comment'
        index += 1
      } else if (char === "'" || char === '"' || char === '`') {
        masked += ' '
        state = char
      } else {
        masked += char
      }
      continue
    }

    if (state === 'line-comment') {
      masked += char === '\n' ? '\n' : ' '
      if (char === '\n') state = 'code'
      continue
    }
    if (state === 'block-comment') {
      if (char === '*' && next === '/') {
        masked += '  '
        state = 'code'
        index += 1
      } else {
        masked += char === '\n' ? '\n' : ' '
      }
      continue
    }
    if (char === '\\') {
      masked += next === '\n' ? ' \n' : '  '
      index += 1
    } else if (char === state) {
      masked += ' '
      state = 'code'
    } else {
      masked += char === '\n' ? '\n' : ' '
    }
  }

  return masked
}

function topLevelExecutableLines(sourceText) {
  const statements = []
  let depth = 0
  let offset = 0

  for (const line of sourceText.split('\n')) {
    const text = line.trim()
    if (depth === 0 && text && text !== '}') {
      statements.push({ text, index: offset + line.indexOf(text) })
    }
    for (const char of line) {
      if (char === '{') depth += 1
      if (char === '}') depth -= 1
    }
    offset += line.length + 1
  }

  return statements
}

function ownsSnapshotApplyOrder(sourceText) {
  const block = extractBalancedBraceBlock(
    maskCommentsAndStrings(sourceText),
    /applySnapshot:\s*\(snapshot\)\s*=>\s*\{/
  )
  if (!block) return false

  const patterns = [
    /^const next = normalizeVideoViewSnapshot\([^\n]+\);?$/,
    /^query\.q = next\.q;?$/,
    /^query\.type = next\.type;?$/,
    /^query\.status = next\.status;?$/,
    /^query\.page = 1;?$/,
    /^columnVisibility\.value = \[\.\.\.next\.columns\];?$/,
    /^persistColumns\(\);?$/,
    /^resetQueryIdentity\(\);?$/
  ]
  const statements = topLevelExecutableLines(block.body)
  const indexes = patterns.map((pattern) => statements.findIndex(({ text }) => pattern.test(text)))
  if (!indexes.every((index) => index >= 0)) return false
  if (!indexes.every((index, position) => position === 0 || indexes[position - 1] < index)) return false

  const lastRequiredStatement = statements[indexes[indexes.length - 1]]
  return !/\breturn\b/.test(block.body.slice(0, lastRequiredStatement.index))
}

function resetsBeforeLoad(sourceText, openingPattern) {
  const block = extractBalancedBraceBlock(sourceText, openingPattern)
  if (!block) return false

  const resetIndex = block.body.indexOf('resetQueryIdentity()')
  const loadIndex = block.body.indexOf('load()')
  return resetIndex >= 0 && loadIndex > resetIndex
}

function latestRequestOwnsState(sourceText) {
  const block = extractBalancedBraceBlock(sourceText, /async function load\(\)\s*\{/)
  if (!block) return false
  const body = block.body
  const requestIndex = body.indexOf('const data = await getAdminVideos(query)')
  const catchMatch = body.match(/catch\s*\(error\)\s*\{/)
  if (!body.includes('const seq = ++loadSeq') || requestIndex < 0 || !catchMatch || catchMatch.index === undefined) return false

  const successSource = body.slice(requestIndex, catchMatch.index)
  const successGuard = extractBalancedBraceBlock(successSource, /if\s*\(seq !== loadSeq\)\s*\{/)
  if (!successGuard || successGuard.body.trim() !== 'return null') return false
  const successTail = successSource.slice(successGuard.closeBraceIndex + 1)
  if (!['list.value = data.items || []', 'total.value = data.total_count || 0', "listError.value = ''", 'clearSelection()', 'return true']
    .every((token) => successTail.includes(token))) return false

  const catchBlock = extractBalancedBraceBlock(body, /catch\s*\(error\)\s*\{/)
  const catchGuard = catchBlock
    ? extractBalancedBraceBlock(catchBlock.body, /if\s*\(seq !== loadSeq\)\s*\{/)
    : null
  if (!catchBlock || !catchGuard || catchGuard.body.trim() !== 'return null') return false
  const catchTail = catchBlock.body.slice(catchGuard.closeBraceIndex + 1)
  if (!catchTail.includes("listError.value = error?.message || '加载视频列表失败'") || !catchTail.includes('return false')) return false
  if (/list\.value\s*=|total\.value\s*=|clearSelection\(\)/.test(catchTail)) return false

  const finallyBlock = extractBalancedBraceBlock(body, /finally\s*\{/)
  const ownerGuard = finallyBlock
    ? extractBalancedBraceBlock(finallyBlock.body, /if\s*\(seq === loadSeq\)\s*\{/)
    : null
  if (!finallyBlock || !ownerGuard || !ownerGuard.body.includes('listLoading.value = false')) return false
  const outsideOwner = finallyBlock.body.slice(0, ownerGuard.openingIndex)
    + finallyBlock.body.slice(ownerGuard.closeBraceIndex + 1)
  return outsideOwner.trim() === '' && (body.match(/listLoading\.value\s*=\s*false/g) || []).length === 1
}

function handlesRowActionFailClosed(sourceText) {
  const block = extractBalancedBraceBlock(sourceText, /function handleVideoRowAction\(command, row\)\s*\{/)
  if (!block) return false

  const retranscodeBlock = extractBalancedBraceBlock(block.body, /if\s*\(command === 'retranscode'\)\s*\{/)
  const deleteBlock = extractBalancedBraceBlock(block.body, /if\s*\(command === 'delete'\)\s*\{/)
  if (!retranscodeBlock || !deleteBlock) return false
  if (!retranscodeBlock.body.includes('doRetranscode(row)') || !retranscodeBlock.body.includes('return true')) return false
  if (!deleteBlock.body.includes('doDelete(row)') || !deleteBlock.body.includes('return true')) return false

  const tail = block.body.slice(deleteBlock.closeBraceIndex + 1)
  return tail.includes('return false')
    && (block.body.match(/doRetranscode\(row\)/g) || []).length === 1
    && (block.body.match(/doDelete\(row\)/g) || []).length === 1
}

function consumesRowActionRejections(sourceText) {
  const block = extractBalancedBraceBlock(sourceText, /function handleVideoRowAction\(command, row\)\s*\{/)
  if (!block) return false

  const retranscodeBlock = extractBalancedBraceBlock(block.body, /if\s*\(command === 'retranscode'\)\s*\{/)
  const deleteBlock = extractBalancedBraceBlock(block.body, /if\s*\(command === 'delete'\)\s*\{/)
  return Boolean(
    retranscodeBlock
    && deleteBlock
    && /doRetranscode\(row\)\.catch\(/.test(retranscodeBlock.body)
    && /doDelete\(row\)\.catch\(/.test(deleteBlock.body)
  )
}

function catchClearsRows(sourceText) {
  const catchBlock = extractBalancedBraceBlock(sourceText, /catch\s*\(error\)\s*\{/)
  return catchBlock ? /list\.value\s*=\s*\[\]/.test(catchBlock.body) : false
}

const script = extractBlock('script')
const template = extractBlock('template')
const style = extractBlock('style')
const savedViewsOptions = extractBalancedBraceBlock(script, /useSavedViews\(\s*\{/)
const currentSnapshotBlock = savedViewsOptions
  ? extractBalancedBraceBlock(savedViewsOptions.body, /getCurrentSnapshot:\s*\(\)\s*=>\s*\(\s*\{/)
  : null
const loadBlock = extractBalancedBraceBlock(script, /async function load\(\)\s*\{/)
const deleteBlock = extractBalancedBraceBlock(script, /async function doDelete\(row\)\s*\{/)
const filterDrawer = extractElement(template, /<el-drawer\b(?=[^>]*v-model="filterDrawerVisible")[^>]*>/, '</el-drawer>')
const paginationTag = template.match(/<AdminTablePagination\b[\s\S]*?\/>/)?.[0] || ''
const headerActions = template.match(
  /<template #header-actions>[\s\S]*?(?=\s*<div class="page-shell video-list-page")/
)?.[0] || ''
const operationsColumn = extractElement(
  template,
  /<el-table-column\b(?=[^>]*isColumnVisible\('operations'\))[^>]*>/,
  '</el-table-column>'
)
const quickSearchInput = template.match(/<el-input\b(?=[^>]*v-model="quickSearch")[^>]*>/)?.[0] || ''
const coverSource = readFileSync(new URL('../components/VideoPreviewCover.vue', import.meta.url), 'utf8')
const videoCoverImage = coverSource.match(/<el-image\b(?=[^>]*class="video-cover-image")[^>]*>/)?.[0] || ''
const detailTagSelect = template.match(/<el-form-item label="标签">[\s\S]*?<\/el-form-item>/)?.[0] || ''

describe('视频资源集合页', () => {
  it('详情标签编辑加载远程候选并保留当前已选标签', () => {
    const showDetailBlock = extractBalancedBraceBlock(script, /async function showDetail\(row, tab = 'basic'\)\s*\{/)
    const loadTagSuggestionsBlock = extractBalancedBraceBlock(script, /const loadTagSuggestions = createRemoteSuggestionLoader\(\{/)

    expect(script).toContain('getAdminPopularVideoTags')
    expect(script).toContain('getAdminVideoTags')
    expect(script).toContain("from './videoUpload.remote'")
    expect(script).toContain("async function searchTags(keyword = '')")
    expect(showDetailBlock?.body).toContain("loadTagSuggestions('')")
    expect(loadTagSuggestionsBlock?.body).toContain('fetcher: searchTags')
    expect(loadTagSuggestionsBlock?.body).toContain('filterRemoteOptionsByValues(tagOptions.value, detail.value?.tags)')
    expect(detailTagSelect).toContain('v-model="detail.tags"')
    expect(detailTagSelect).toContain('remote')
    expect(detailTagSelect).toContain('reserve-keyword')
    expect(detailTagSelect).toContain(':remote-method="loadTagSuggestions"')
    expect(detailTagSelect).toContain(':loading="loadingTags"')
    expect(detailTagSelect).toContain('<el-option v-for="tag in tagOptions" :key="tag" :label="tag" :value="tag" />')
  })

  it('通过真实 SFC 编译并只接入共享保存视图职责', () => {
    expect(VideoList).toBeTruthy()
    expect(script).toContain("import SavedViewTabs from '../components/base/SavedViewTabs.vue'")
    expect(script).toContain("import { useSavedViews } from '../components/base/useSavedViews'")
    expect(script).toContain("const SAVED_VIEWS_KEY = 'admin-videolist-saved-views-v1'")
    expect(savedViewsOptions).not.toBeNull()
    expect(savedViewsOptions?.body).toContain('storageKey: SAVED_VIEWS_KEY')
    expect(savedViewsOptions?.body).toContain('builtInViews')
    expect(savedViewsOptions?.body).toContain('normalizeSnapshot:')
    expect(savedViewsOptions?.body).toContain('refresh: refreshSavedView')
    expect(script).not.toMatch(/function\s+(?:persistUserViews|readUserViews)\b/)
    expect(script).not.toContain('selectedViewID')
    expect(script).not.toContain("from '../components/base/savedView.helpers'")
    expect(script).not.toContain("ElMessageBox.prompt('请输入视图名称'")
    expect(script).toContain("ElMessageBox.prompt('请输入弃刮原因'")
  })

  it('时长排序随筛选分页走服务端，时长列默认可见且支持列设置隐藏', () => {
    expect(script).toContain("sort_by: query.sort_by")
    expect(script).toContain("sort_order: query.sort_order")
    expect(script).toContain("query.sort_by = next.sort_by")
    expect(script).toContain("query.sort_order = next.sort_order")
    expect(template).toContain('aria-label="视频列表排序"')
    expect(template).toContain('value="duration_asc"')
    expect(template).toContain('value="duration_desc"')
    expect(template).toContain("isColumnVisible('duration')")
    expect(template).toContain('prop="duration_seconds" label="时长"')
    expect(script).toContain("'duration', 'size'")
  })

  it('快照包含查询、排序和列，并按约定顺序应用后交给共享 refresh', () => {
    const validFixture = `applySnapshot: (snapshot) => {
  const next = normalizeVideoViewSnapshot(snapshot)
  query.q = next.q
  query.type = next.type
  query.status = next.status
  query.page = 1
  columnVisibility.value = [...next.columns]
  persistColumns()
  resetQueryIdentity()
}`
    const invalidFixture = validFixture.replace('persistColumns()\n  resetQueryIdentity()', 'resetQueryIdentity()\n  persistColumns()')
    const stringFixture = `applySnapshot: (snapshot) => {
  const ignored = \`
  const next = normalizeVideoViewSnapshot(snapshot)
  query.q = next.q
  query.type = next.type
  query.status = next.status
  query.page = 1
  columnVisibility.value = [...next.columns]
  persistColumns()
  resetQueryIdentity()
  \`
}`
    const commentFixture = validFixture.replace(/\n  (?=\S)/g, '\n  // ')
    const earlyReturnFixture = validFixture.replace(
      '  const next = normalizeVideoViewSnapshot(snapshot)',
      '  return\n  const next = normalizeVideoViewSnapshot(snapshot)'
    )
    const unreachableFixture = validFixture
      .replace('  const next = normalizeVideoViewSnapshot(snapshot)', '  if (false) {\n    const next = normalizeVideoViewSnapshot(snapshot)')
      .replace('  resetQueryIdentity()\n}', '    resetQueryIdentity()\n  }\n}')

    expect(ownsSnapshotApplyOrder(validFixture)).toBe(true)
    expect(ownsSnapshotApplyOrder(invalidFixture)).toBe(false)
    for (const [name, fixture] of Object.entries({
      stringFixture,
      commentFixture,
      earlyReturnFixture,
      unreachableFixture
    })) {
      expect(ownsSnapshotApplyOrder(fixture), name).toBe(false)
    }
    expect(ownsSnapshotApplyOrder(savedViewsOptions?.body || '')).toBe(true)
    expect(currentSnapshotBlock).not.toBeNull()
    expect(currentSnapshotBlock?.body.match(/^\s*(q|type|status|collection_id|sort_by|sort_order|columns):/gm)?.map((line) => line.trim().split(':')[0])).toEqual([
      'q',
      'type',
      'status',
      'collection_id',
      'sort_by',
      'sort_order',
      'columns'
    ])
    expect(currentSnapshotBlock?.body).not.toMatch(/\bpage\b|selectedRows|detailVisible|filterDrawerVisible/)
  })

  it('所有新查询身份先清旧数据并通过唯一受控入口加载', () => {
    const validFixture = `function setPage(page) {
  query.page = page
  resetQueryIdentity()
  load()
}`
    const unsafeFixture = validFixture.replace('resetQueryIdentity()\n  load()', 'load()\n  resetQueryIdentity()')
    const resetBlock = extractBalancedBraceBlock(script, /function resetQueryIdentity\(\)\s*\{/)

    expect(resetsBeforeLoad(validFixture, /function setPage\(page\)\s*\{/)).toBe(true)
    expect(resetsBeforeLoad(unsafeFixture, /function setPage\(page\)\s*\{/)).toBe(false)
    expect(resetBlock).not.toBeNull()
    expect(resetBlock?.body).toContain('list.value = []')
    expect(resetBlock?.body).toContain('total.value = 0')
    expect(resetBlock?.body).toContain("listError.value = ''")
    expect(resetBlock?.body).toContain('clearSelection()')
    expect(ownsSnapshotApplyOrder(savedViewsOptions?.body || '')).toBe(true)
    expect(resetsBeforeLoad(script, /function applyFilters\(\)\s*\{/)).toBe(true)
    expect(resetsBeforeLoad(script, /function applyFilterDrawer\(\)\s*\{/)).toBe(true)
    expect(resetsBeforeLoad(script, /function removeFilter\(key\)\s*\{/)).toBe(true)
    expect(resetsBeforeLoad(script, /function resetFilters\(\)\s*\{/)).toBe(true)
    expect(resetsBeforeLoad(script, /function setPage\(page\)\s*\{/)).toBe(true)
    expect(script).toContain("const quickSearch = ref(query.q)")
    expect(script).toContain('const filterDraft = reactive({ q: query.q, type: query.type, status: query.status, collection_id: query.collection_id })')
    expect(template).toContain('v-model="quickSearch"')
    expect(template).toContain('@click="openFilterDrawer"')
    expect(filterDrawer).toContain('v-model="filterDraft.q"')
    expect(filterDrawer).toContain('v-model="filterDraft.type"')
    expect(filterDrawer).toContain('v-model="filterDraft.status"')
    expect(filterDrawer).toContain('v-model="filterDraft.collection_id"')
    expect(filterDrawer).toContain(':remote-method="searchFilterCollections"')
    expect(filterDrawer).toContain('@closed="syncFilterDraftFromQuery"')
    expect(filterDrawer).toContain('@click="applyFilterDrawer"')
    expect(filterDrawer).not.toMatch(/v-model="query\.(?:q|type|status)"/)
    expect(paginationTag).toContain(':current-page="query.page"')
    expect(paginationTag).toContain(':page-size="query.page_size"')
    expect(paginationTag).toContain('@current-change="setPage"')
    expect(paginationTag).not.toContain('v-model:current-page')
    expect(paginationTag).not.toContain('v-model:page-size')
  })

  it('只有最新请求可以写入列表、错误、选择和加载完成状态', () => {
    const protectedLoad = `let loadSeq = 0
async function load() {
  const seq = ++loadSeq
  listLoading.value = true
  try {
    const data = await getAdminVideos(query)
    if (seq !== loadSeq) {
      return null
    }
    list.value = data.items || []
    total.value = data.total_count || 0
    listError.value = ''
    clearSelection()
    return true
  } catch (error) {
    if (seq !== loadSeq) {
      return null
    }
    listError.value = error?.message || '加载视频列表失败'
    return false
  } finally {
    if (seq === loadSeq) {
      listLoading.value = false
    }
  }
}`
    const unsafeLoad = protectedLoad
      .replace(/\s*if \(seq !== loadSeq\) \{\s*return null\s*\}/g, '')
      .replace('if (seq === loadSeq) {\n      listLoading.value = false\n    }', 'listLoading.value = false')

    expect(latestRequestOwnsState(protectedLoad)).toBe(true)
    expect(latestRequestOwnsState(unsafeLoad)).toBe(false)
    expect(latestRequestOwnsState(script)).toBe(true)
    const requestIndex = loadBlock?.body.indexOf('const data = await getAdminVideos(query)') || -1
    expect(requestIndex).toBeGreaterThan(-1)
    expect(loadBlock?.body.slice(0, requestIndex)).not.toContain("listError.value = ''")
    expect(catchClearsRows(loadBlock?.body || '')).toBe(false)
  })

  it('保存视图刷新失败会拒绝且页面事件安全消费 rejection', () => {
    const refreshBlock = extractBalancedBraceBlock(script, /async function refreshSavedView\(\)\s*\{/)
    const selectBlock = extractBalancedBraceBlock(script, /async function selectVideoView\(id\)\s*\{/)
    const removeBlock = extractBalancedBraceBlock(script, /async function removeVideoView\(id\)\s*\{/)

    expect(refreshBlock).not.toBeNull()
    expect(refreshBlock?.body).toContain('const loaded = await load()')
    expect(refreshBlock?.body).toContain('if (loaded === false)')
    expect(refreshBlock?.body).toContain("throw new Error(listError.value || '加载视频列表失败')")
    expect(selectBlock).not.toBeNull()
    expect(selectBlock?.body).toContain('await selectView(id)')
    expect(selectBlock?.body).toMatch(/catch \(error\) \{[\s\S]*?listError\.value/)
    expect(removeBlock).not.toBeNull()
    expect(removeBlock?.body).toContain('await removeView(id)')
    expect(removeBlock?.body).toMatch(/catch \(error\) \{[\s\S]*?listError\.value/)
    expect(template).toContain('@select="selectVideoView"')
    expect(template).toContain('@remove="removeVideoView"')
  })

  it('使用壳层操作区、保存视图和紧凑筛选工具条', () => {
    expect(script).not.toContain('PageHeader')
    expect(template).not.toContain('<PageHeader')
    expect(template).toContain('<template #header-actions>')
    expect(headerActions).toContain('@click="magnetDialog.open()">磁力链下载')
    expect(headerActions).toContain('@click="cloudPicker.open()">从 115 网盘选择')
    const uploadLink = extractElement(
      headerActions,
      /<RouterLink\b(?=[^>]*\bcustom\b)(?=[^>]*\bto="\/upload")[^>]*>/,
      '</RouterLink>'
    )
    expect(uploadLink).not.toBe('')
    expect(uploadLink).toContain('v-slot="{ href, navigate }"')
    expect(uploadLink).toMatch(/<el-button\b(?=[^>]*\btag="a")(?=[^>]*\btype="primary")(?=[^>]*:href="href")(?=[^>]*@click="navigate")[^>]*>上传视频<\/el-button>/)
    expect(headerActions).not.toContain("router.push('/upload')")
    expect(template).toContain('<SavedViewTabs')
    expect(template).toContain(':items="availableViews"')
    expect(template).toContain(':active-id="activeViewId"')
    expect(template).toContain(':editable-source-id="editableSourceId"')
    expect(template).toContain('@select="selectVideoView"')
    expect(template).toContain('@save="saveView"')
    expect(template).toContain('@update="updateView"')
    expect(template).toContain('@rename="renameView"')
    expect(template).toContain('@remove="removeVideoView"')
    expect(template).toContain('<Toolbar dense>')
    expect(template).toContain('class="page-shell video-list-page" data-density="compact"')
  })

  it('列表工具栏右侧提供重置和查询按钮', () => {
    const toolbar = extractElement(template, /<Toolbar dense>/, '</Toolbar>')
    const actions = extractElement(toolbar, /<template #actions>/, '</template>')
    expect(actions).toContain('@click="resetFilters">重置</el-button>')
    expect(actions).toContain('@click="applyFilters">查询</el-button>')
    expect(actions).toContain(':loading="listLoading"')
  })

  it('在视频列表左下侧提供复用当前查询条件的刷新按钮', () => {
    expect(script).toMatch(/import \{[^}]*\bRefresh\b[^}]*\} from '@element-plus\/icons-vue'/)
    expect(template).toContain('<div class="toolbar-row video-list-pagination-row">')
    expect(template).toMatch(/<el-button\b(?=[^>]*:icon="Refresh")(?=[^>]*:loading="listLoading")(?=[^>]*@click="load")(?=[^>]*aria-label="刷新视频列表")(?=[^>]*title="刷新视频列表")[^>]*>\s*刷新\s*<\/el-button>/)
    expect(template).toContain('<AdminTablePagination')
    expect(template.indexOf('aria-label="刷新视频列表"')).toBeLessThan(template.indexOf('<AdminTablePagination'))
    expect(findRule(style, '.video-list-pagination-row :deep(.admin-table-pagination)')).toContain('flex: 1 1 auto')
  })

  it('更多操作在卡片内占用独立列，刷新与分页在窄屏可分行', () => {
    expect(findRule(style, '.grid-copy')).toContain('grid-template-columns: minmax(0, 1fr) auto')
    expect(findRule(style, '.grid-copy .grid-more')).not.toContain('position: absolute')
    expect(findRule(style, '#app .video-list-pagination-row')).toContain('flex-wrap: wrap')
  })

  it('为动态视频封面提供由标题或 ID 派生的替代文本', () => {
    expect(videoCoverImage).toContain(':alt="`${row.title || row.id} 封面`"')
  })

  it('为顶部快速搜索提供独立中文程序化名称', () => {
    expect(quickSearchInput).toContain('aria-label="视频标题或标签搜索"')
  })

  it('在视频详情中展示转码后主播放文件大小', () => {
    expect(template).toContain('<el-form-item label="转码后大小">')
    expect(template).toContain('{{ formatFileSize(detail.transcoded_file_size) }}')
  })

  it('保留已有行并以行内错误、首次骨架和诚实空态反馈请求结果', () => {
    const violatingLoad = `async function load() {
  try {
    list.value = await getAdminVideos(query)
  } catch (error) {
    listError.value = error.message
    list.value = []
  }
}`

    expect(catchClearsRows(violatingLoad)).toBe(true)
    expect(loadBlock).not.toBeNull()
    expect(catchClearsRows(loadBlock?.body || '')).toBe(false)
    expect(loadBlock?.body).toContain("listError.value = ''")
    expect(loadBlock?.body).toContain("listError.value = error?.message || '加载视频列表失败'")
    expect(loadBlock?.body.indexOf('clearSelection()')).toBeGreaterThan(loadBlock?.body.indexOf('list.value = data.items || []'))
    expect(template).toContain('<el-alert v-if="listError"')
    expect(template).toContain('<el-skeleton v-if="listLoading && list.length === 0"')
    expect(template).toContain('<SectionCard v-else-if="!listError || list.length > 0" dense>')
    expect(template).toContain("hasActiveFilters ? '当前筛选无结果' : '暂无视频'")
    expect(template).toContain("hasActiveFilters ? '清除筛选后查看全部视频' : '上传视频后会显示在这里'")
    expect(template).toContain('@click="resetFilters">清除筛选</el-button>')
    expect(template).toContain('layout="total, prev, pager, next"')
  })

  it('详情常驻且低频行操作进入可访问菜单并保留删除确认', () => {
    expect(operationsColumn).toContain(`:width="isColumnVisible('title') ? 108 : 136"`)
    expect(operationsColumn).toContain(`v-if="!isColumnVisible('title')" link :icon="VideoPlay"`)
    expect(operationsColumn).toContain('fixed="right"')
    expect(operationsColumn).toMatch(/<el-button\b[^>]*link[^>]*@click="showDetail\(row\)"[^>]*>编辑<\/el-button>/)
    expect(operationsColumn).toContain('<el-dropdown')
    expect(operationsColumn).toContain('aria-label="更多视频操作"')
    expect.soft(operationsColumn).toContain('title="更多视频操作"')
    expect(operationsColumn).toContain('command="retranscode"')
    expect(operationsColumn).toContain('command="delete"')
    expect.soft(operationsColumn).toMatch(/<el-dropdown\s+trigger="click"\s+popper-class="video-row-actions-popper"\s+@command="\(command\) => handleVideoRowAction\(command, row\)"\s*>\s*<el-button\b(?=[^>]*:icon="MoreFilled")(?=[^>]*\bcircle\b)(?=[^>]*aria-label="更多视频操作")(?=[^>]*title="更多视频操作")[^>]*\/>/)
    expect.soft(operationsColumn).not.toMatch(/<el-tooltip\b[^>]*>\s*<el-dropdown\b/)
    expect(operationsColumn).not.toMatch(/<el-dropdown\b[^>]*>\s*<el-tooltip\b/)
    expect(operationsColumn).not.toContain('@click="doRetranscode(row)"')
    expect(operationsColumn).not.toContain('@click="doDelete(row)"')
    expect(deleteBlock).not.toBeNull()
    expect(deleteBlock?.body).toContain('await confirmVideoDelete([row])')
    expect(deleteBlock?.body.indexOf('await deleteAdminVideo(row.id, recycle)')).toBeGreaterThan(deleteBlock?.body.indexOf('await confirmVideoDelete'))
    expect(template).toContain(':remove="doDelete"')
    const batch = extractBalancedBraceBlock(script, /async function doBatchDelete\(\)\s*\{/)
    expect(batch?.body).toContain('await confirmVideoDelete(selectedRows.value)')
    expect(batch?.body).toContain('recycle_cloud_video_ids: recycleIDs')
    expect(batch?.body.indexOf('await batchDeleteAdminVideos')).toBeGreaterThan(batch?.body.indexOf('await confirmVideoDelete'))
  })

  it('未知行操作命令 fail-closed 且已知命令安全消费异步拒绝', () => {
    const protectedHandler = `function handleVideoRowAction(command, row) {
  if (command === 'retranscode') {
    doRetranscode(row).catch(() => {})
    return true
  }
  if (command === 'delete') {
    doDelete(row).catch(() => {})
    return true
  }
  return false
}`
    const unsafeHandler = `function handleVideoRowAction(command, row) {
  return command === 'retranscode' ? doRetranscode(row) : doDelete(row)
}`

    expect(handlesRowActionFailClosed(protectedHandler)).toBe(true)
    expect(handlesRowActionFailClosed(unsafeHandler)).toBe(false)
    expect(consumesRowActionRejections(protectedHandler)).toBe(true)
    expect(consumesRowActionRejections(unsafeHandler)).toBe(false)
    expect(handlesRowActionFailClosed(script)).toBe(true)
    expect(consumesRowActionRejections(script)).toBe(true)
    expect(operationsColumn).toContain('@command="(command) => handleVideoRowAction(command, row)"')
    expect(operationsColumn).not.toMatch(/command === 'retranscode' \? doRetranscode\(row\) : doDelete\(row\)/)
  })

  it('使用固定媒体几何、状态组件和防溢出表格', () => {
    expect(template).toContain('class="table-wrap has-media-rows"')
    expect(template).toContain('<StatusIndicator')
    expect(template).toContain('width="44"')
    expect(template).toContain('show-overflow-tooltip')
    expect(findRule(coverSource, '.video-cover-cell')).toContain('width: 72px')
    expect(findRule(coverSource, '.video-cover-cell')).toContain('height: 40px')
    expect(coverSource).toContain('aspect-ratio: 16 / 9')
    expect(coverSource).toContain('fit="cover"')
    expect(template.match(/<VideoPreviewCover\b/g)).toHaveLength(2)
    expect(template).toContain('@preview="openPreview(row)"')
    expect(template).toContain('<VideoQuickPreview v-if="preview"')
    expect(style).toContain('color-mix(')
    expect(style).not.toMatch(/#[0-9a-f]{3,8}\b/i)
    expect(style).not.toMatch(/rgba?\(\s*\d/i)
    expect(style).not.toContain('linear-gradient')
    expect(style).not.toContain('box-shadow')
    expect(style).not.toContain('letter-spacing')
  })

  it('窄屏壳层操作和 Teleport 菜单保持至少 44px 点击目标', () => {
    const mediaStart = style.indexOf('@media (max-width: 63.9375rem)')

    expect(template).toMatch(/<el-popover\b(?=[^>]*trigger="click")(?=[^>]*:width="240")(?=[^>]*:persistent="false")(?=[^>]*popper-class="video-column-settings-popper")[^>]*>/)
    expect(operationsColumn).toContain('popper-class="video-row-actions-popper"')
    expect(mediaStart).toBeGreaterThan(-1)
    const mobileStyle = style.slice(mediaStart)
    expect(findRule(mobileStyle, '.video-header-actions :deep(.el-button)')).toContain('min-height: 44px')
    expect(findRule(mobileStyle, '.video-row-actions :deep(.el-button)')).toContain('min-width: 44px')
    expect(findRule(mobileStyle, '.video-row-actions :deep(.el-button)')).toContain('min-height: 44px')
    expect(findRule(mobileStyle, ':global(.video-column-settings-popper .el-checkbox)')).toContain('min-height: 44px')
    expect(findRule(mobileStyle, ':global(.video-row-actions-popper .el-dropdown-menu__item)')).toContain('min-height: 44px')

    const narrowStart = style.indexOf('@media (max-width: 47.9375rem)')
    expect(narrowStart).toBeGreaterThan(mediaStart)
    const narrowStyle = style.slice(narrowStart)
    expect(template).toMatch(/<el-button\b(?=[^>]*:icon="Setting")(?=[^>]*aria-label="列设置")(?=[^>]*title="列设置")[^>]*>\s*<span class="video-column-settings-label">列设置<\/span>/)
    expect(findRule(narrowStyle, '.video-column-settings-label')).toContain('display: none')
  })

  it('保留选择、批量操作、响应式列、Drawer、字幕和编辑 payload', () => {
    expect(script).toContain('viewportWidth.value < 1280')
    expect(script).toContain('function onRowSelectionSelect(selection, row)')
    expect(script).toContain('applySelectionByIDs(Array.from(selectedSet), selectionAnchorIndex.value)')
    expect(script).toContain('function clearSelection()')
    expect(script).toContain('const batchActionBusy = computed(() => deletingBatch.value || updatingBatch.value)')
    expect(template.match(/<el-drawer\b[^>]*size="min\(100vw, 560px\)"/g)).toHaveLength(3)
    expect(script).toContain("formData.append('file', file)")
    expect(script).toContain('actor_ids: actorIDs')
    expect(template).toContain(':before-close="handleDetailBeforeClose"')
    expect(template).toMatch(/<el-drawer\b(?=[^>]*v-model="detailVisible")(?=[^>]*data-density="form")[^>]*>/)
    expect(template).toContain('<div class="drawer-table-wrap">\n            <el-table :data="subtitleItems"')
    expect(findRule(style.slice(style.indexOf('@media (max-width: 63.9375rem)')), '.scrape-pending-candidate')).toContain('flex-wrap: wrap')
    expect(findRule(style.slice(style.indexOf('@media (max-width: 63.9375rem)')), '.scrape-pending-candidate > span')).toContain('overflow-wrap: anywhere')
    expect(findRule(style, '.drawer-table-wrap')).toContain('overflow-x: auto')
    expect(template).toContain('<BulkActionBar :count="selectedRows.length" :actions="bulkActions" />')
    expect(template).toContain('<AdminTablePagination')
    expect(template).toContain('@current-change="setPage"')
    expect(script).toContain("{ key: 'size', label: '大小' }")
    expect(template).toMatch(/<el-table-column\b(?=[^>]*isColumnVisible\('size'\))(?=[^>]*label="大小")[^>]*>/)
    expect(template).toContain('{{ formatFileSize(row.file_size) }}')
  })

  it('同步 AV 关联名单，仅手工修改演员时提交替换字段', () => {
    expect(template).toContain('@actors-updated="syncAVActors"')
    const sync = extractBalancedBraceBlock(script, /function syncAVActors\(videoID, actors\)\s*\{/).body
    expect(sync).toContain('reconcileActorTokens(')
    expect(sync).toContain('baseline.actor_tokens')
    expect(sync).not.toContain('captureDetailSnapshot()')
    const save = extractBalancedBraceBlock(script, /async function saveDetail\(\)\s*\{/).body
    const guard = extractBalancedBraceBlock(save, /if \(video.type !== 'av' \|\| actorsChanged\(.*\)\) \{/).body
    expect(guard).toContain('actor_ids: actorIDs')
    expect(guard).toContain('actor_names: actorNames')
    expect(save.replace(guard, '')).not.toMatch(/actor_ids|actor_names/)
  })

  it('详情按职责分区，切换标签不卸载表单以保留未保存输入', () => {
    const tabs = template.match(/<el-tabs v-model="detailTab" class="detail-tabs"[^>]*>[\s\S]*?<\/el-tabs>/)?.[0] || ''

    expect(tabs).not.toBe('')
    for (const label of ['基本信息', '文件与播放', '字幕']) {
      expect(tabs).toContain(`label="${label}"`)
    }
    expect(tabs).not.toMatch(/<el-tab-pane[^>]*\blazy\b/)
    expect(script).toContain("const detailTab = ref('basic')")
    expect(script).toContain("async function showDetail(row, tab = 'basic')")
    expect(script).toContain('detailTab.value = tab')
    expect(script).toContain("detailTab.value = 'basic'")
    expect(template.match(/<SubtitleBadges\b[^>]*showDetail\(row, 'subtitles'\)/g)).toHaveLength(2)
    expect(template).toContain('class="detail-hero"')
    expect(template).toContain('<StatusIndicator :label="statusLabel(detail.status)" :tone="videoStatusTone(detail.status)" />')
  })

  it('三个 Drawer 复用中文关闭标题且继续由原有关闭守卫控制', () => {
    expect(script).toContain("import AdminDrawerHeader from '../components/base/AdminDrawerHeader.vue'")
    expect(template.match(/<AdminDrawerHeader\b/g)).toHaveLength(3)
    expect(template.match(/<template #header="\{ close, titleId, titleClass \}">/g)).toHaveLength(3)
    expect(template.match(/:show-close="false"/g)).toHaveLength(3)
    for (const title of ['批量编辑', '视频详情', '更多筛选']) {
      expect(template).toMatch(new RegExp(`<AdminDrawerHeader\\b(?=[^>]*title="${title}")(?=[^>]*:close="close")[^>]*\\/>`))
    }
    expect(template).toContain(':before-close="handleBatchEditBeforeClose"')
    expect(template).toContain(':before-close="handleDetailBeforeClose"')
    expect(template).toContain('@closed="syncFilterDraftFromQuery"')
  })
})
