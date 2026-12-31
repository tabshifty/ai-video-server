<script setup>
import { useListState } from '../router/listState'
import { blockedAction, taskLoadMessage } from './recovery'
import StudioInspector from '../components/base/StudioInspector.vue'
import DriveMagnetDialog from '../components/DriveMagnetDialog.vue'
import MagnetBatchDialog from '../components/MagnetBatchDialog.vue'
import CloudPicker from '../components/CloudPicker.vue'
import { computed, nextTick, onMounted, onUnmounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Document, MoreFilled, Plus } from '@element-plus/icons-vue'
import AdminTablePagination from '../components/AdminTablePagination.vue'
import BulkActionBar from '../components/base/BulkActionBar.vue'
import Layout from '../components/Layout.vue'
import EmptyState from '../components/base/EmptyState.vue'
import SectionCard from '../components/base/SectionCard.vue'
import StatusIndicator from '../components/base/StatusIndicator.vue'
import Toolbar from '../components/base/Toolbar.vue'
import CloudDownloadImportDialog from '../components/CloudDownloadImportDialog.vue'
import CloudArchiveImport from './CloudArchiveImport.vue'
import DramaImportDialog from '../components/DramaImportDialog.vue'
import {
  deleteCloudDownloadCloudFile,
  deleteCloudDownloadCloudFiles,
  deleteCloudDownloadLocalFile,
  getCloudBrowserState,
  getCloudDownloadLocalFile,
  getCloudLoginQR,
  listCloudDownloads,
  listCloudIngestBatches,
  forceRetryCloudDownload,
  previewCloudDownloadImport,
  redownloadCloudFile,
  retryCloudDownload,
  setCloudDownloadsArchived
} from '../api/admin'
import { formatAdminDateTime } from '../utils/dateTime'
import {
  canRedownloadCloudFile,
  hasActiveImportTasks,
  importDestination,
  redownloadNextStep,
  resolveDownloadProgress,
  resolveCloudImportAction
} from './cloudDownloadImport.helpers'
import {
  canDeleteCloudDownloadFile,
  cloudDownloadFileName,
  cloudFileDeletionActionLabel,
  cloudFileDeletionMeta,
  hasActiveCloudFileDeletions
} from './cloudDownloadFileDeletion.helpers'
import { canConfirmLocalFileDeletion, canDeleteCloudDownloadLocalFile, localFileDeletionSizeLabel } from './cloudDownloadLocalFileDeletion.helpers'
import {
  cloudDownloadRowKey,
  resolveCloudShiftRangeSelection
} from './cloudDownloadSelection.helpers'
import { canStartDramaImport, dramaImportLabel, dramaImportStatusMeta } from './cloudDramaImport.helpers'
import { extractApiErrorMessage } from './toolbox.helpers'
import {
  ingestBatchKey,
  ingestBatchLabel,
  ingestBatchSelectedLabel,
  normalizedIngestBatchID,
  resolveIngestStatusMeta
} from './ed2kIngest.helpers'

const cloudPicker = ref(null)
const magnetDialog = ref(null)
const magnetBatch = ref(null)
const POLL_INTERVAL_MS = 5000
const BROWSER_POLL_INTERVAL_MS = 10000
let nextBrowserCheck = 0
function browserTick() {
  if (typeof document !== 'undefined' && document.hidden) return
  if (qrDialogVisible.value || Date.now() >= nextBrowserCheck) loadBrowserState(!qrDialogVisible.value)
}
const ACTIVE_STATUSES = new Set(['pending', 'submitting', 'queued', 'ready', 'downloading'])
const router = useRouter()
const STATUS_META = {
  pending: { label: '排队中', type: 'info' },
  submitting: { label: '提交中', type: 'info' },
  queued: { label: '115下载中', type: 'warning' },
  ready: { label: '等待本地下载', type: 'warning' },
  downloading: { label: '本地下载中', type: 'warning' },
  completed: { label: '已完成', type: 'success' },
  failed: { label: '失败', type: 'danger' },
  blocked: { label: '需处理', type: 'danger' }
}
const BLOCKED_REASON_LABELS = {
  login_required: '需要登录 115',
  quota_exhausted: '配额不足',
  browser_down: '浏览器未运行',
  needs_attention: '需要人工确认'
}
const statusOptions = [
  { label: '全部状态', value: '' },
  ...Object.entries(STATUS_META).map(([value, meta]) => ({ label: meta.label, value }))
]

const list = ref([])
const inspectedID = ref()
const fullTable = ref(false)
const fileSearch = ref('')
const showTable = computed(() => fullTable.value || archiveSelection.value)
const inspectedFile = computed(() => {
  if (inspectedID.value === undefined) return showTable.value ? null : list.value[0]
  return list.value.find(item => item.id === inspectedID.value)
})
function switchQueue(table) {
  inspectedID.value = undefined
  fullTable.value = table
}
function fileLabel(row) {
  return row.declared_name || (row.protocol === 'magnet' ? '磁力链任务 #' + row.id : '文件任务 #' + row.id)
}
const total = ref(0)
const loading = ref(false)
const loaded = ref(false)
const loadError = ref('')
const query = reactive({ page: 1, page_size: 20, status: '', q: '', ingest_batch_id: '', archived: false })
const batchArchiveMode = ref(false)
const archiveSelection = computed(() => query.archived || batchArchiveMode.value)
const savingArchive = ref(false)
const route = useRoute()
const filtersOpen = ref(false)
const narrow = typeof window !== 'undefined' && window.matchMedia?.('(max-width: 48rem)')
const compactTable = ref(!!narrow?.matches)
function resizeTable() { compactTable.value = narrow.matches }
if (route.name !== 'CloudArchiveImport') {
  useListState(query, { status: statusOptions.map(item => item.value) }, {
    rows: list, inspected: inspectedID, table: fullTable
  })
  fileSearch.value = query.q
}
const ingestBatchOptions = ref([])
const ingestBatchLoading = ref(false)
const browserState = ref({})
const browserStateError = ref('')
const retryingId = ref(0)
const previewingImportId = ref(0)
const importDialogVisible = ref(false)
const archiveImport = ref(null)
const dramaImportVisible = ref(false)
const dramaImportTask = ref(null)
const forceRetryingId = ref(0)
const importTask = ref(null)
const importPreview = ref(null)
const deletingCloudFileId = ref(0)
const deleteCloudFileDialogVisible = ref(false)
const deleteCloudFileTask = ref(null)
const deleteCloudFileError = ref('')
const blockedCloudFileDeletionIds = ref([])
const cloudTableRef = ref(null)
const selectedCloudFileRows = ref([])
const selectionAnchorID = ref('')
const selectionSyncing = ref(false)
const shiftKeyPressed = ref(false)
const batchDeleteCloudFileDialogVisible = ref(false)
const batchDeleteCloudFileError = ref('')
const batchDeletingCloudFiles = ref(false)
const deleteLocalFileDialogVisible = ref(false)
const deleteLocalFileTask = ref(null)
const deleteLocalFilePreview = ref(null)
const deleteLocalFileLoading = ref(false)
const deletingLocalFileId = ref(0)
const deleteLocalFileError = ref('')
const qrDialogVisible = ref(false)
const qrImage = ref('')
const qrLoading = ref(false)
const qrError = ref('')
const qrRemainingSeconds = ref(0)
let timer = null
let qrTimer = null
let qrDeadline = 0
let qrSeq = 0
let loadSeq = 0
let browserTimer = null
let browserLoading = false
let disposed = false
let loginPrompted = false

const initialLoading = computed(() => loading.value && !loaded.value)
const backgroundRefreshing = computed(() => loading.value && loaded.value)
const hasActiveTasks = computed(() => list.value.some((task) => ACTIVE_STATUSES.has(task.status) ||
  (task.status === 'completed' && ['scanning', 'pending'].includes(task.magnet_state))))
const hasActiveImport = computed(() => hasActiveImportTasks(list.value))
const hasActiveFileDeletion = computed(() => hasActiveCloudFileDeletions(list.value))
const shouldPoll = computed(() => hasActiveTasks.value || hasActiveImport.value || hasActiveFileDeletion.value)
const hasStatusFilter = computed(
  () => query.q !== '' || query.status !== '' || normalizedIngestBatchID(query.ingest_batch_id) !== ''
)
const refreshIndicatorLabel = computed(() => {
  if (backgroundRefreshing.value) return '正在刷新'
  if (hasActiveFileDeletion.value) return '云盘清理中，每 5 秒自动刷新'
  if (hasActiveImport.value) return '导入中，每 5 秒自动刷新'
  if (hasActiveTasks.value) return '每 5 秒自动刷新'
  return '自动刷新已停止'
})

function extractErrorMessage(error, fallback) {
  const responseMessage = error?.response?.data?.msg
  if (typeof responseMessage === 'string' && responseMessage.trim()) {
    return responseMessage.trim()
  }
  if (typeof error?.message === 'string' && error.message.trim()) {
    return error.message.trim()
  }
  return fallback
}

function syncPolling() {
  if (shouldPoll.value) {
    if (!timer) {
      timer = setInterval(() => load({ skipIfLoading: true }), POLL_INTERVAL_MS)
    }
    return
  }
  if (timer) {
    clearInterval(timer)
    timer = null
  }
}

async function load(options = {}) {
  const { skipIfLoading = false } = options
  if (skipIfLoading && (loading.value || (typeof document !== 'undefined' && document.hidden))) {
    return
  }
  const seq = ++loadSeq
  loading.value = true
  try {
    const params = {
      page: query.page,
      page_size: query.page_size,
      archived: query.archived
    }
    if (query.q) params.q = query.q
    if (query.status) {
      params.status = query.status
    }
    if (query.ingest_batch_id) {
      params.ingest_batch_id = query.ingest_batch_id
    }
    const data = await listCloudDownloads(params)
    if (seq !== loadSeq) {
      return
    }
    loadError.value = ''
    const count = Number(data?.total_count || 0)
    const lastPage = Math.max(1, Math.ceil(count / query.page_size))
    if (query.page > lastPage) {
      query.page = lastPage
      return load()
    }
    list.value = Array.isArray(data?.items) ? data.items : []
    // 表格会按 ID 保留旧勾选，云端入库或轮询后需按最新播放关联重新筛选。
    if (selectedCloudFileRows.value.length) {
      applyCloudFileSelectionByIDs(selectedCloudFileIDs())
      if (!selectedCloudFileRows.value.length) batchDeleteCloudFileDialogVisible.value = false
    }
    if (deleteCloudFileDialogVisible.value) {
      const latest = list.value.find((row) => row.id === deleteCloudFileTask.value?.id)
      if (canDeleteCloudFileRow(latest)) {
        deleteCloudFileTask.value = latest
      } else {
        deleteCloudFileDialogVisible.value = false
        if (!deleteCloudFileError.value) ElMessage.warning('文件状态已变化，不能移入 115 回收站')
      }
    }
    total.value = count
    syncPolling()
  } catch (error) {
    if (seq !== loadSeq) {
      return
    }
    loadError.value = taskLoadMessage(error)
  } finally {
    if (seq === loadSeq) {
      loaded.value = true
      loading.value = false
    }
  }
}

async function loadBrowserState(automatic = false) {
  if (browserLoading || disposed || (typeof document !== 'undefined' && document.hidden)) return
  nextBrowserCheck = Date.now() + 300000
  browserLoading = true
  try {
    const data = await getCloudBrowserState(automatic === true)
    if (disposed) return
    if (Number.isInteger(data?.poll_seconds)) nextBrowserCheck = Date.now() + data.poll_seconds * 1000
    if (data?.suspended) return
    browserState.value = data && typeof data === 'object' ? data : {}
    browserStateError.value = browserState.value.session_error || ''
    if (browserStateError.value) return
    if (browserState.value.logged_in === true) {
      loginPrompted = false
      if (qrDialogVisible.value) {
        qrDialogVisible.value = false
        resetQr()
      }
    } else if (browserState.value.up === true && browserState.value.logged_in === false && !loginPrompted) {
      openQrDialog()
    }
  } catch (error) {
    if (disposed) return
    browserStateError.value = extractErrorMessage(error, '获取 115 浏览器状态失败')
  } finally {
    browserLoading = false
  }
}

async function refreshAll() {
  await Promise.all([load(), loadBrowserState()])
}

function searchFiles() {
  query.q = fileSearch.value.trim()
  applyStatusFilter()
}

function applyStatusFilter() {
  setPage(1)
}

function clearStatusFilter() {
  fileSearch.value = query.q = ''
  query.status = ''
  query.ingest_batch_id = ''
  applyStatusFilter()
}

function switchArchiveView() {
  batchArchiveMode.value = false
  applyStatusFilter()
}

function toggleBatchArchive() {
  clearCloudFileSelection()
  batchArchiveMode.value = !batchArchiveMode.value
}

async function changeArchive(rows) {
  if (!rows.length || savingArchive.value) return
  const archived = !query.archived
  savingArchive.value = true
  try {
    const data = await setCloudDownloadsArchived(rows.map((row) => row.id), archived)
    clearCloudFileSelection()
    batchArchiveMode.value = false
    const count = data.updated_count
    if (count) {
      ElMessage.success(archived ? `已归档 ${count} 项，可在「已归档」中查看` : `已恢复 ${count} 项到任务列表`)
    } else {
      ElMessage.info('任务归档状态已变化，已刷新列表')
    }
    await load()
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, archived ? '归档失败' : '取消归档失败'))
  } finally {
    savingArchive.value = false
  }
}

function ingestMeta(row) {
  return resolveIngestStatusMeta(row)
}

// 选中值可能不在最近 50 条里（深链、或选项请求失败），补一条占位选项，
// 否则控件会把裸 UUID 当文本显示出来。
function ensureSelectedIngestBatchOption() {
  const selected = normalizedIngestBatchID(query.ingest_batch_id)
  if (!selected) {
    return
  }
  if (ingestBatchOptions.value.some((batch) => ingestBatchKey(batch) === selected)) {
    return
  }
  ingestBatchOptions.value = [
    ...ingestBatchOptions.value,
    { id: selected, counts: { members: 0 }, placeholder: true }
  ]
}

async function loadIngestBatchOptions() {
  if (ingestBatchLoading.value) {
    return
  }
  ingestBatchLoading.value = true
  try {
    const data = await listCloudIngestBatches({ limit: 50 })
    ingestBatchOptions.value = Array.isArray(data?.items) ? data.items : []
  } catch {
    // Filter options are advisory; the task list must still work without them.
    ingestBatchOptions.value = []
  } finally {
    ingestBatchLoading.value = false
    ensureSelectedIngestBatchOption()
  }
}

function applyIngestBatchFilter(value) {
  query.ingest_batch_id = normalizedIngestBatchID(value)
  ensureSelectedIngestBatchOption()
  applyStatusFilter()
}

function showDriveBatch(batchId) {
  fileSearch.value = query.q = ''
  query.archived = false
  query.status = ''
  batchArchiveMode.value = false
  applyIngestBatchFilter(batchId)
  loadIngestBatchOptions()
  if (route.name === 'CloudArchiveImport') router.replace({ path: '/cloud-downloads', query: { ingest_batch_id: batchId || undefined } })
}

function onIngestBatchDropdown(visible) {
  // 每次展开都刷新：工具箱那边可能刚建了新批。
  if (visible) {
    loadIngestBatchOptions()
  }
}

function setPage(page) {
  query.page = page
  inspectedID.value = undefined
  clearCloudFileSelection()
  list.value = []
  total.value = 0
  loaded.value = false
  loadError.value = ''
  load()
}

function setPageSize(size) {
  query.page_size = Number(size) || query.page_size
  setPage(1)
}

const STATUS_TONE = {
  pending: 'info',
  submitting: 'info',
  queued: 'warning',
  ready: 'warning',
  downloading: 'info',
  completed: 'success',
  failed: 'danger',
  blocked: 'danger'
}

function statusMeta(status) {
  return STATUS_META[status] || { label: status || '未知', type: 'info' }
}

// 状态统一用「圆点 + 文字」表达，与任务监控保持同一套状态语言
function statusTone(status) {
  return STATUS_TONE[status] || 'neutral'
}

function blockedReasonLabel(reason) {
  return BLOCKED_REASON_LABELS[reason] || reason || ''
}

function formatBytes(bytes) {
  const size = Number(bytes)
  if (!Number.isFinite(size) || size <= 0) return '--'
  const units = ['B', 'KB', 'MB', 'GB']
  let value = size
  let unitIndex = 0
  while (value >= 1024 && unitIndex < units.length - 1) {
    value /= 1024
    unitIndex += 1
  }
  return `${value.toFixed(value >= 100 || unitIndex === 0 ? 0 : 1)} ${units[unitIndex]}`
}

function formatDateTime(value) {
  return formatAdminDateTime(value, '--')
}

const recoveryLabels = { login: '扫码登录', quota: '查看额度', browser: '检查浏览器', guide: '处理指引', retry: '重试' }
function recoveryFor(row) {
  return blockedAction(row.blocked_reason, browserState.value)
}

async function recover(row) {
  const action = recoveryFor(row)
  if (action === 'login') return openQrDialog()
  if (action === 'quota') return router.push('/ltx?quota=1')
  if (action === 'browser') {
    await loadBrowserState()
    if (!browserState.value.up) ElMessage.warning('请启动服务端的 115 浏览器，再点「立即刷新」')
    else if (browserState.value.logged_in) ElMessage.success('浏览器已恢复，可重试该任务')
    return
  }
  if (action === 'guide') {
    try {
      await ElMessageBox.confirm('请先在 115 浏览器中完成验证，检查任务提示和账号保护状态。确认问题已处理后再重试。', '需要人工确认',
        { confirmButtonText: '已处理，重试', cancelButtonText: '返回检查', type: 'warning' })
    } catch { return }
  }
  return retryTask(row)
}

async function retryTask(row) {
  if (!row?.id || retryingId.value) return
  retryingId.value = row.id
  try {
    await retryCloudDownload(row.id)
    ElMessage.success('已提交重试')
    await load()
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '重试云下载任务失败'))
  } finally {
    retryingId.value = 0
  }
}

function openArchiveImport(row, initialPreview = null, reimportBatchId = '') {
  const destination = !reimportBatchId && row.import?.archive_batch_id && importDestination(row)
  if (destination) {
    router.push(destination)
    return
  }
  archiveImport.value = { taskId: String(row.id), initialPreview, reimportBatchId }
}

function closeArchiveImport() {
  archiveImport.value = null
  if (route.name === 'CloudArchiveImport') {
    const { reimport, ...query } = route.query
    router.replace({ name: 'CloudDownloadList', query })
  }
}

async function startImport(row) {
  if (!row?.id || previewingImportId.value) return
  previewingImportId.value = row.id
  try {
    if (row.import?.kind === 'archive') {
      openArchiveImport(row)
      return
    }
    const preview = await previewCloudDownloadImport(row.id)
    if (disposed || archiveImport.value) return
    if (!preview || (preview.kind !== 'video' && preview.kind !== 'archive')) {
      ElMessage.error('该文件类型不支持入媒体库')
      return
    }
    const existingKind = row.import?.kind
    if (existingKind && existingKind !== preview.kind) {
      ElMessage.error('文件类型与已有导入记录不一致，无法重试')
      return
    }
    if (preview.kind === 'archive') {
      openArchiveImport(row, preview)
      return
    }
    importTask.value = row
    importPreview.value = preview
    importDialogVisible.value = true
  } catch (error) {
    ElMessage.error(extractApiErrorMessage(error, '无法入媒体库'))
  } finally {
    previewingImportId.value = 0
  }
}

function openDramaImport(row) {
  dramaImportTask.value = row
  dramaImportVisible.value = true
}


function openImportResult(row) {
  const destination = importDestination(row)
  if (destination) {
    router.push(destination)
  }
}

async function handleImportSubmitted(importInfo) {
  if (importTask.value && importInfo && typeof importInfo === 'object') {
    importTask.value.import = importInfo
  }
  syncPolling()
  await load()
}

function resetImportDialog() {
  importTask.value = null
  importPreview.value = null
}

function canDeleteCloudFileRow(row) {
  if (!row?.id || blockedCloudFileDeletionIds.value.includes(String(row.id))) return false
  return canDeleteCloudDownloadFile(row)
}

function canSelectCloudFileRow(row) {
  return archiveSelection.value ? Boolean(row?.id) : canDeleteCloudFileRow(row)
}

const deleteCloudFileWarning = computed(() => {
  const row = deleteCloudFileTask.value
  const imported = ['imported', 'skipped_existing'].includes(String(row?.import?.status || ''))
  const localDeleted = Boolean(String(row?.local_file_deleted_at || '').trim())
  if (localDeleted && !imported) {
    return '本地文件已删除且没有成功导入记录，移入回收站后本地与 115 均无可用副本（可在 115 回收站恢复）。'
  }
  return '仅影响 115 云盘源文件，不会删除本地文件或导入记录；可在 115 回收站恢复。移入后不能从 115 重新下载。'
})

const cloudFileBulkActions = computed(() => archiveSelection.value ? [
  {
    label: query.archived ? '批量取消归档' : '确认归档',
    type: 'primary',
    loading: savingArchive.value,
    disabled: savingArchive.value,
    onClick: () => changeArchive(selectedCloudFileRows.value)
  }
] : [
  {
    label: '批量移入 115 回收站',
    type: 'danger',
    loading: batchDeletingCloudFiles.value,
    disabled: batchDeletingCloudFiles.value || selectedCloudFileRows.value.length === 0,
    onClick: openBatchDeleteCloudFileDialog
  }
])

function onCloudFileSelectionChange(rows) {
  // 区间重放期间表格会先清空再逐行勾选，这些中间态不能覆盖计算结果。
  if (selectionSyncing.value) {
    return
  }
  selectedCloudFileRows.value = Array.isArray(rows) ? rows.filter(canSelectCloudFileRow) : []
  if (selectedCloudFileRows.value.length === 0) {
    selectionAnchorID.value = ''
  }
}

function clearCloudFileSelection() {
  selectedCloudFileRows.value = []
  selectionAnchorID.value = ''
  cloudTableRef.value?.clearSelection?.()
}

function updateShiftKeyState(event) {
  shiftKeyPressed.value = !!event?.shiftKey
}

function updateShiftKeyFromBlur() {
  shiftKeyPressed.value = false
}

function selectedCloudFileIDs() {
  return selectedCloudFileRows.value.map(cloudDownloadRowKey).filter((id) => id !== '')
}

// 按 id 重放勾选：区间选择后表格要回到与计算结果一致的状态。
function applyCloudFileSelectionByIDs(ids) {
  const selectedSet = new Set(ids)
  const computedRows = list.value.filter(
    (row) => selectedSet.has(cloudDownloadRowKey(row)) && canSelectCloudFileRow(row)
  )
  selectionSyncing.value = true
  selectedCloudFileRows.value = computedRows
  nextTick(() => {
    cloudTableRef.value?.clearSelection?.()
    for (const row of computedRows) {
      cloudTableRef.value?.toggleRowSelection?.(row, true)
    }
    // 以表格实际勾选为准，避免计算结果与界面复选框不一致。
    const applied = cloudTableRef.value?.getSelectionRows?.()
    selectedCloudFileRows.value = Array.isArray(applied) ? applied : computedRows
    if (selectedCloudFileRows.value.length === 0) {
      selectionAnchorID.value = ''
    }
    selectionSyncing.value = false
  })
}

// Shift 区间选择只覆盖当前页可见顺序；锚点不在当前页时退化为单行勾选。
function onCloudFileRowSelect(selection, row) {
  const rowID = cloudDownloadRowKey(row)
  if (!rowID) {
    return
  }
  const isSelected = Array.isArray(selection) && selection.some((item) => cloudDownloadRowKey(item) === rowID)
  if (shiftKeyPressed.value) {
    const rangeIDs = resolveCloudShiftRangeSelection({
      rows: list.value,
      anchorID: selectionAnchorID.value,
      currentID: rowID,
      selectedIDs: selectedCloudFileIDs(),
      selecting: isSelected,
      isSelectable: canSelectCloudFileRow
    })
    if (rangeIDs) {
      applyCloudFileSelectionByIDs(rangeIDs)
      return
    }
  }
  selectionAnchorID.value = rowID
}

function onCloudFileSelectAll(selection) {
  selectionAnchorID.value = Array.isArray(selection) && selection.length > 0
    ? cloudDownloadRowKey(list.value[0])
    : ''
}

function openBatchDeleteCloudFileDialog() {
  if (archiveSelection.value) return
  const rows = selectedCloudFileRows.value.filter(canDeleteCloudFileRow)
  if (rows.length === 0 || batchDeletingCloudFiles.value) return
  selectedCloudFileRows.value = rows
  batchDeleteCloudFileError.value = ''
  batchDeleteCloudFileDialogVisible.value = true
}

async function confirmBatchDeleteCloudFiles() {
  if (archiveSelection.value) return
  const rows = selectedCloudFileRows.value.filter(canDeleteCloudFileRow)
  if (rows.length === 0 || batchDeletingCloudFiles.value) return
  batchDeletingCloudFiles.value = true
  batchDeleteCloudFileError.value = ''
  try {
    const data = await deleteCloudDownloadCloudFiles(rows.map((row) => row.id))
    const items = Array.isArray(data?.items) ? data.items : []
    for (const item of items) {
      if (item?.task) applyDeletedTask(item.task)
    }
    const summary = data?.summary && typeof data.summary === 'object' ? data.summary : {}
    const total = Number(summary.total ?? items.length)
    const deleted = Number(summary.deleted ?? items.filter((item) => item?.status === 'deleted').length)
    const failed = Number(summary.failed ?? items.filter((item) => item?.status === 'failed').length)
    batchDeleteCloudFileDialogVisible.value = false
    clearCloudFileSelection()
    if (failed > 0) {
      const firstFailure = items.find((item) => item?.status === 'failed' && String(item?.message || '').trim())
      ElMessage.warning(firstFailure?.message || String(deleted) + '/' + String(total) + ' ' + '移入 115 回收站失败')
    } else {
      ElMessage.success('已移入 115 回收站')
    }
    await load()
  } catch (error) {
    const message = extractErrorMessage(error, '移入 115 回收站失败')
    batchDeleteCloudFileError.value = message
    ElMessage.error(message)
    await loadBrowserState()
    await load()
  } finally {
    batchDeletingCloudFiles.value = false
  }
}

function resetBatchDeleteCloudFileDialog() {
  batchDeleteCloudFileError.value = ''
}

function openDeleteCloudFileDialog(row) {
  if (deletingCloudFileId.value || !canDeleteCloudFileRow(row)) return
  deleteCloudFileTask.value = row
  deleteCloudFileError.value = ''
  deleteCloudFileDialogVisible.value = true
}

function canDeleteLocalFileRow(row) {
  return canDeleteCloudDownloadLocalFile(row)
}

function canForceRetry(row) {
  return row.protocol !== 'drive' && (row.status === 'failed' || row.status === 'blocked')
}

async function redownloadTask(row) {
  if (!row?.id || retryingId.value || !canRedownloadCloudFile(row)) return
  const nextStep = redownloadNextStep(row)
  try {
    await ElMessageBox.confirm(
      row.protocol === 'drive'
        ? `仅在本地文件缺失时从 115 网盘原件重新下载。${nextStep}`
        : `仅在本地文件缺失时重新下载。优先复用 115 云端任务，重新提交链接可能消耗配额。${nextStep}`,
      '重新下载到本地',
      { type: 'warning', confirmButtonText: '重新下载', cancelButtonText: '取消' }
    )
  } catch {
    return
  }
  retryingId.value = row.id
  try {
    await redownloadCloudFile(row.id)
    ElMessage.success('已提交重新下载')
    await load()
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '重新下载失败'))
  } finally {
    retryingId.value = 0
  }
}

async function forceRetryTask(row) {
  if (!row?.id || forceRetryingId.value) return
  try {
    await ElMessageBox.confirm(
      '将删除 115 侧的云下载任务并重新提交原始链接，云端会重新下载该文件。确定继续？',
      '删除 115 任务并重新提交',
      { type: 'warning', confirmButtonText: '删除并重新提交', cancelButtonText: '取消' }
    )
  } catch {
    return
  }
  forceRetryingId.value = row.id
  try {
    await forceRetryCloudDownload(row.id)
    ElMessage.success('已删除 115 任务并重新提交')
    await load()
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '重新提交失败'))
  } finally {
    forceRetryingId.value = 0
  }
}

function handleCloudFileDeletionCommand(command, row) {
  if (command === 'archive') {
    changeArchive([row])
    return
  }
  if (command === 'reimport-archive') {
    openArchiveImport(row, null, row.import.archive_batch_id)
    return
  }
  if (command === 'redownload') {
    redownloadTask(row)
    return
  }
  if (command === 'force-retry') {
    forceRetryTask(row)
    return
  }
  if (command === 'drama-import' || command === 'drama-import-progress') {
    openDramaImport(row)
    return
  }
  if (command === 'delete-cloud-file') {
    openDeleteCloudFileDialog(row)
    return
  }
  if (command === 'delete-local-file') {
    openDeleteLocalFileDialog(row)
  }
}

function applyDeletedTask(updated) {
  if (!updated || typeof updated !== 'object') return
  const index = list.value.findIndex((task) => task.id === updated.id)
  if (index >= 0) {
    list.value[index] = { ...list.value[index], ...updated }
  }
}

async function confirmDeleteCloudFile() {
  const task = deleteCloudFileTask.value
  if (!canDeleteCloudFileRow(task) || deletingCloudFileId.value) return
  deletingCloudFileId.value = task.id
  deleteCloudFileError.value = ''
  try {
    const data = await deleteCloudDownloadCloudFile(task.id)
    applyDeletedTask(data?.task)
    if (deleteCloudFileTask.value?.id === task.id) {
      deleteCloudFileDialogVisible.value = false
    }
    ElMessage.success('已移入 115 回收站')
    await load()
  } catch (error) {
    let message = extractErrorMessage(error, '移入 115 回收站失败')
    if (error?.code === 'ECONNABORTED' || error?.code === 'ETIMEDOUT' || /timeout/i.test(message)) {
      message = '请求超时，可能仍在处理；正在重新确认结果，请勿重复操作'
    }
    if (deleteCloudFileTask.value?.id === task.id) {
      deleteCloudFileError.value = message
    }
    ElMessage.error(message)
    const errorCode = Number(error?.code ?? error?.response?.data?.code)
    if (errorCode === 410 || message.includes('本地文件不存在')) {
      blockedCloudFileDeletionIds.value = [...new Set([...blockedCloudFileDeletionIds.value, String(task.id)])]
    }
    if (message.includes('登录')) {
      await loadBrowserState()
    } else if (message.includes('浏览器')) {
      await loadBrowserState()
    }
    await load()
  } finally {
    deletingCloudFileId.value = 0
  }
}

function resetDeleteCloudFileDialog() {
  deleteCloudFileTask.value = null
  deleteCloudFileError.value = ''
}

async function openDeleteLocalFileDialog(row) {
  if (!canDeleteLocalFileRow(row) || deletingLocalFileId.value) return
  deleteLocalFileTask.value = row
  deleteLocalFilePreview.value = null
  deleteLocalFileError.value = ''
  deleteLocalFileDialogVisible.value = true
  deleteLocalFileLoading.value = true
  try {
    const data = await getCloudDownloadLocalFile(row.id)
    if (deleteLocalFileTask.value?.id === row.id) {
      deleteLocalFilePreview.value = data && typeof data === 'object' ? data : null
    }
  } catch (error) {
    deleteLocalFileError.value = extractErrorMessage(error, '读取本地文件信息失败')
  } finally {
    deleteLocalFileLoading.value = false
  }
}

async function confirmDeleteLocalFile() {
  const task = deleteLocalFileTask.value
  if (!task?.id || deletingLocalFileId.value) return
  deletingLocalFileId.value = task.id
  deleteLocalFileError.value = ''
  try {
    const data = await deleteCloudDownloadLocalFile(task.id)
    applyDeletedTask(data?.task)
    if (deleteLocalFileTask.value?.id === task.id) {
      deleteLocalFileDialogVisible.value = false
    }
    ElMessage.success('本地文件已删除')
    await load()
  } catch (error) {
    const message = extractErrorMessage(error, '删除本地文件失败')
    if (deleteLocalFileTask.value?.id === task.id) {
      deleteLocalFileError.value = message
    }
    ElMessage.error(message)
    await load()
  } finally {
    deletingLocalFileId.value = 0
  }
}

function resetDeleteLocalFileDialog() {
  deleteLocalFileTask.value = null
  deleteLocalFilePreview.value = null
  deleteLocalFileLoading.value = false
  deleteLocalFileError.value = ''
}

function stopQrTimer() {
  if (qrTimer) {
    clearInterval(qrTimer)
    qrTimer = null
  }
}

function syncQrCountdown() {
  const remaining = Math.max(0, Math.ceil((qrDeadline - Date.now()) / 1000))
  qrRemainingSeconds.value = remaining
  if (remaining <= 0) {
    stopQrTimer()
  }
}

function startQrCountdown(seconds) {
  stopQrTimer()
  const total = Math.max(0, Math.floor(Number(seconds) || 0))
  qrRemainingSeconds.value = total
  if (total <= 0) return
  qrDeadline = Date.now() + total * 1000
  qrTimer = setInterval(syncQrCountdown, 1000)
}

function formatCountdown(seconds) {
  const total = Math.max(0, Math.floor(Number(seconds) || 0))
  const minutes = Math.floor(total / 60)
  const rest = total % 60
  return `${String(minutes).padStart(2, '0')}:${String(rest).padStart(2, '0')}`
}

function resetQr() {
  qrSeq += 1
  stopQrTimer()
  qrImage.value = ''
  qrError.value = ''
  qrRemainingSeconds.value = 0
  qrLoading.value = false
}

async function loadQr() {
  // 二维码只保存在当前弹窗内存中，不写入 storage，也不会跨次复用。
  const seq = ++qrSeq
  qrLoading.value = true
  qrError.value = ''
  qrImage.value = ''
  qrRemainingSeconds.value = 0
  stopQrTimer()
  try {
    const data = await getCloudLoginQR()
    if (seq !== qrSeq || !qrDialogVisible.value) {
      return
    }
    const image = typeof data?.image === 'string' ? data.image.trim() : ''
    if (!image) {
      throw new Error('未获取到登录二维码')
    }
    qrImage.value = image
    startQrCountdown(data?.expires_in_seconds)
  } catch (error) {
    if (seq !== qrSeq) {
      return
    }
    qrError.value = extractErrorMessage(error, '获取登录二维码失败')
  } finally {
    if (seq === qrSeq) {
      qrLoading.value = false
    }
  }
}

function openQrDialog() {
  if (disposed || qrDialogVisible.value) return
  loginPrompted = true
  qrDialogVisible.value = true
  resetQr()
  loadQr()
}

onMounted(() => {
  narrow?.addEventListener('change', resizeTable)
  if (route.name === 'CloudArchiveImport') {
    openArchiveImport({ id: route.params.id }, null, String(route.query.reimport || ''))
  }
  // 先补占位选项再发请求：否则首帧选项为空，el-select 会把原始值当标签显示。
  ingestBatchLoading.value = true
  ensureSelectedIngestBatchOption()
  load()
  loadBrowserState()
  loadIngestBatchOptions()
  browserTimer = setInterval(browserTick, BROWSER_POLL_INTERVAL_MS)
  if (typeof document !== 'undefined') document.addEventListener('visibilitychange', browserTick)
  window.addEventListener('keydown', updateShiftKeyState)
  window.addEventListener('keyup', updateShiftKeyState)
  window.addEventListener('blur', updateShiftKeyFromBlur)
})

onUnmounted(() => {
  narrow?.removeEventListener('change', resizeTable)
  disposed = true
  loadSeq += 1
  clearInterval(browserTimer)
  if (typeof document !== 'undefined') document.removeEventListener('visibilitychange', browserTick)
  window.removeEventListener('keydown', updateShiftKeyState)
  window.removeEventListener('keyup', updateShiftKeyState)
  window.removeEventListener('blur', updateShiftKeyFromBlur)
  if (timer) {
    clearInterval(timer)
    timer = null
  }
  resetQr()
})
</script>

<template>
  <Layout>
    <MagnetBatchDialog ref="magnetBatch" @changed="load()" />
    <CloudPicker ref="cloudPicker" @completed="load()" @short-submitted="showDriveBatch" />
    <DriveMagnetDialog ref="magnetDialog" @batch="magnetBatch.open($event)" />
    <template #inspector>
      <StudioInspector v-if="inspectedFile" :automatic="inspectedID === undefined" title="文件详情" @close="inspectedID = null">
        <div class="cloud-file-summary">
          <h2><el-icon><Document /></el-icon>{{ fileLabel(inspectedFile) }}</h2>
          <StatusIndicator :label="statusMeta(inspectedFile.status).label" :tone="statusTone(inspectedFile.status)" />
          <el-progress v-if="resolveDownloadProgress(inspectedFile) !== null"
            :percentage="resolveDownloadProgress(inspectedFile)" :status="inspectedFile.status === 'completed' ? 'success' : ''" />
          <el-alert v-if="inspectedFile.error_message || inspectedFile.blocked_reason" type="warning" :closable="false"
            :title="blockedReasonLabel(inspectedFile.blocked_reason) || '下载异常'" :description="inspectedFile.error_message" />
          <dl>
            <dt>任务 ID</dt><dd>{{ inspectedFile.id }}</dd>
            <dt>文件大小</dt><dd>{{ formatBytes(inspectedFile.declared_size) }}</dd>
            <dt>入库状态</dt><dd>{{ ingestMeta(inspectedFile)?.label || dramaImportStatusMeta(inspectedFile)?.label || '—' }}</dd>
            <dt>提交目录</dt><dd>{{ inspectedFile.target?.path || (inspectedFile.cloud_only ? '115 默认目录' : '—') }}</dd>
            <dt>本地路径</dt><dd>{{ inspectedFile.local_path || '—' }}</dd>
            <dt>重试次数</dt><dd>{{ inspectedFile.retry_count ?? 0 }}</dd>
            <dt>创建时间</dt><dd>{{ formatDateTime(inspectedFile.created_at) }}</dd>
          </dl>
          <el-alert v-if="inspectedFile.cloud_playback_linked" type="info" :closable="false"
            title="视频仍需此文件播放，不能移入 115 回收站。" />
        </div>
        <template #actions>
          <el-button v-if="inspectedFile.magnet_state" @click="magnetBatch.open(inspectedFile.ingest_batch_id)">批次与选片</el-button>
          <el-button v-if="resolveCloudImportAction(inspectedFile) === 'import'" type="primary"
            :loading="previewingImportId === inspectedFile.id" @click="startImport(inspectedFile)">入媒体库</el-button>
          <el-button v-else-if="resolveCloudImportAction(inspectedFile) === 'retry-download'" type="primary"
            :loading="retryingId === inspectedFile.id" @click="recover(inspectedFile)">{{ recoveryLabels[recoveryFor(inspectedFile)] }}</el-button>
          <el-button v-else @click="inspectedID = null">返回列表</el-button>
          <el-button v-if="recoveryFor(inspectedFile) === 'quota' && inspectedFile.status === 'blocked'"
            :loading="retryingId === inspectedFile.id" @click="retryTask(inspectedFile)">额度恢复后重试</el-button>
          <el-button v-if="!showTable" :disabled="savingArchive" @click="changeArchive([inspectedFile])">归档</el-button>
          <el-button v-if="!showTable" @click="switchQueue(true)">完整表格</el-button>
        </template>
      </StudioInspector>
    </template>
    <template #header-actions>
      <el-button @click="router.push('/cloud-guard')">账号保护</el-button>
      <el-button class="cloud-refresh" :loading="loading" @click="refreshAll">立即刷新</el-button>
      <el-button :icon="Plus" type="primary" @click="magnetDialog.open()">新建下载</el-button>
    </template>

    <div class="page-shell cloud-download-page" data-density="compact">
      <el-alert
        v-if="browserState.up === false"
        type="warning"
        :closable="false"
        show-icon
        title="115 浏览器未运行"
      >
        <template #default>请启动 115 浏览器后点击「立即刷新」。</template>
      </el-alert>
      <el-alert
        v-else-if="browserState.logged_in === false && !browserStateError"
        type="warning"
        :closable="false"
        show-icon
        title="115 账号未登录"
      >
        <template #default>
          <div class="cloud-login-row">
            <span>登录后才能提交云下载任务。</span>
            <el-button size="small" type="primary" @click="openQrDialog">获取登录二维码</el-button>
          </div>
        </template>
      </el-alert>
      <el-alert v-if="browserStateError" type="error" :closable="false" :title="browserStateError">
        <template #default>
          <el-button link type="primary" @click="loadBrowserState">重试</el-button>
        </template>
      </el-alert>

      <el-alert v-if="loadError" type="error" :closable="false" :title="loadError">
        <template #default>
          <el-button link type="primary" @click="load">重试</el-button>
        </template>
      </el-alert>

      <el-skeleton v-if="initialLoading" :rows="10" animated />

      <SectionCard v-else-if="!loadError || list.length > 0" dense>
        <div class="file-controls">
          <form class="file-search" role="search" @submit.prevent="searchFiles">
            <el-input v-model="fileSearch" clearable maxlength="200" placeholder="跨页搜文件名" aria-label="搜索文件名" @clear="searchFiles" />
            <el-button native-type="submit">搜索</el-button>
          </form>
          <el-button v-if="!archiveSelection" class="toggle-filters" :aria-expanded="filtersOpen" @click="filtersOpen = !filtersOpen">
            {{ filtersOpen ? '收起' : '筛选' + (query.status || query.ingest_batch_id ? ' · 已用' : '') }}
          </el-button>
          <div class="file-tools" :class="{ expanded: filtersOpen || archiveSelection }">
            <el-button type="primary" @click="cloudPicker.openShort()">从 115 导入短视频</el-button>
            <el-button
              v-if="!query.archived && (list.length || batchArchiveMode)"
              :type="batchArchiveMode ? 'primary' : 'default'"
              :disabled="savingArchive"
              @click="toggleBatchArchive"
            >
              {{ batchArchiveMode ? '退出批量归档' : '批量归档' }}
            </el-button>
            <StatusIndicator
              :label="refreshIndicatorLabel"
              :tone="backgroundRefreshing ? 'info' : 'neutral'"
            />
          </div>
        </div>
        <Toolbar dense class="queue-filters" :class="{ expanded: filtersOpen || archiveSelection }">
          <template #filters>
            <el-radio-group
              v-model="query.archived"
              class="cloud-archive-filter"
              aria-label="归档筛选"
              :disabled="savingArchive"
              @change="switchArchiveView"
            >
              <el-radio-button :value="false">任务列表</el-radio-button>
              <el-radio-button :value="true">已归档</el-radio-button>
            </el-radio-group>
            <el-select
              v-model="query.status"
              class="cloud-status-filter"
              aria-label="云下载状态筛选"
              placeholder="全部状态"
              @change="applyStatusFilter"
            >
              <el-option
                v-for="option in statusOptions"
                :key="option.value"
                :label="option.label"
                :value="option.value"
              />
            </el-select>
            <el-select
              v-model="query.ingest_batch_id"
              class="cloud-ingest-filter"
              aria-label="入库批筛选"
              placeholder="入库批筛选"
              clearable
              filterable
              :loading="ingestBatchLoading"
              :value-on-clear="''"
              @change="applyIngestBatchFilter"
              @visible-change="onIngestBatchDropdown"
            >
              <template #label>
                <span class="cloud-ingest-filter__label">{{ ingestBatchSelectedLabel(query.ingest_batch_id) }}</span>
              </template>
              <el-option label="全部入库批" value="" />
              <el-option
                v-for="batch in ingestBatchOptions"
                :key="ingestBatchKey(batch)"
                :label="ingestBatchLabel(batch)"
                :value="ingestBatchKey(batch)"
              />
            </el-select>
          </template>
          <template #actions>
            <div v-if="!archiveSelection && list.length" class="work-bar queue-head">
              <div class="work-mode" aria-label="下载视图">
                <button :aria-pressed="!fullTable" :disabled="!!selectedCloudFileRows.length" @click="switchQueue(false)">文件队列</button>
                <button :aria-pressed="fullTable" @click="switchQueue(true)">完整表格</button>
              </div>
              <small v-if="selectedCloudFileRows.length">取消勾选后可返回文件队列</small>
            </div>
          </template>
        </Toolbar>
        <el-alert
          v-if="archiveSelection && list.length"
          type="info"
          :closable="false"
          :title="query.archived ? '勾选任务可批量取消归档，恢复到任务列表。' : '勾选要归档的任务。归档只隐藏任务，下载、去重过滤和云盘播放不受影响。'"
        />

        <EmptyState
          v-if="list.length === 0"
          :title="hasStatusFilter ? '当前筛选无结果' : query.archived ? '暂无已归档任务' : '暂无云下载任务'"
          :description="hasStatusFilter ? '清除筛选后查看全部任务' : query.archived ? '归档后的任务会显示在这里' : '可以从 115 网盘选择短视频，或从论坛和工具箱提交下载链接'"
        >
          <template v-if="hasStatusFilter" #action>
            <el-button @click="clearStatusFilter">清除筛选</el-button>
          </template>
        </EmptyState>

        <template v-else>
          <div v-if="!showTable" v-loading="loading" class="download-queue work-list">
            <div class="work-row is-label" aria-hidden="true"><span>文件 / 大小</span><span>下载状态</span><span>进度</span></div>
            <button v-for="row in list" :key="row.id" class="work-row" type="button"
              :aria-pressed="inspectedFile?.id === row.id" @click="inspectedID = row.id">
              <span>
                <strong :title="fileLabel(row)">{{ fileLabel(row) }}</strong>
                <small>{{ formatBytes(row.declared_size) }} · {{ formatDateTime(row.created_at) }}</small>
              </span>
              <span>
                <StatusIndicator :label="statusMeta(row.status).label" :tone="statusTone(row.status)" />
                <small>{{ ingestMeta(row)?.label || dramaImportStatusMeta(row)?.label }}</small>
              </span>
              <el-progress v-if="resolveDownloadProgress(row) !== null" :percentage="resolveDownloadProgress(row)"
                :status="row.status === 'completed' ? 'success' : ''" />
              <span v-else class="work-caption">—</span>
            </button>

          </div>
          <div v-show="showTable" class="table-wrap">
            <el-table
              ref="cloudTableRef"
              v-loading="loading"
              :data="list"
              row-key="id"
              border
              @selection-change="onCloudFileSelectionChange"
              @select="onCloudFileRowSelect"
              @select-all="onCloudFileSelectAll"
            >
              <el-table-column type="selection" width="44" reserve-selection :selectable="canSelectCloudFileRow" />
              <el-table-column type="expand" width="44">
                <template #default="{ row }">
                  <dl class="cloud-detail">
                    <template v-if="compactTable">
                      <div class="cloud-detail__item"><dt>文件名</dt><dd>{{ fileLabel(row) }}</dd></div>
                      <div class="cloud-detail__item"><dt>入库状态</dt><dd>{{ ingestMeta(row)?.label || dramaImportStatusMeta(row)?.label || '—' }}{{ row.ingest_forced ? ' · 强制' : '' }}</dd></div>
                      <div class="cloud-detail__item"><dt>来源</dt><dd>{{ row.protocol === 'drive' ? '115 网盘' : row.source === 'toolbox' ? '工具箱' : row.source === 'manual' ? '手动' : row.post_title || '原帖已删除' }}</dd></div>
                      <div class="cloud-detail__item"><dt>创建时间</dt><dd>{{ formatDateTime(row.created_at) }}</dd></div>
                      <div v-if="cloudFileDeletionMeta(row)" class="cloud-detail__item"><dt>云盘清理</dt><dd>{{ cloudFileDeletionMeta(row).label }} {{ cloudFileDeletionMeta(row).detail }}</dd></div>
                    </template>
                    <div class="cloud-detail__item">
                      <dt>错误信息</dt>
                      <dd>{{ row.error_message || '--' }}</dd>
                    </div>
                    <div class="cloud-detail__item">
                      <dt>阻塞原因</dt>
                      <dd>{{ blockedReasonLabel(row.blocked_reason) || '--' }}</dd>
                    </div>
                    <div class="cloud-detail__item">
                      <dt>本地路径</dt>
                      <dd class="cloud-detail__path">{{ row.local_path || '--' }}</dd>
                    </div>
                    <div class="cloud-detail__item">
                      <dt>本地文件</dt>
                      <dd>{{ row.local_file_deleted_at ? `已删除 ${formatDateTime(row.local_file_deleted_at)}` : '--' }}</dd>
                    </div>
                    <div v-if="row.protocol !== 'drive'" class="cloud-detail__item">
                      <dt>pick_code</dt>
                      <dd>{{ row.pick_code || '--' }}</dd>
                    </div>
                    <div class="cloud-detail__item">
                      <dt>重试次数</dt>
                      <dd>{{ row.retry_count ?? 0 }}</dd>
                    </div>
                  </dl>
                </template>
              </el-table-column>
              <template v-if="!compactTable">
              <el-table-column label="文件名" min-width="190" show-overflow-tooltip>
                <template #default="{ row }">
                  <button type="button" class="file-label" :title="fileLabel(row)"
                    :aria-pressed="inspectedID === row.id" @click.stop="inspectedID = row.id">
                    <el-icon><Document /></el-icon><span>{{ fileLabel(row) }}</span>
                  </button>
                  <small v-if="row.cloud_only" :title="row.target?.path">提交目录：{{ row.target?.path || '115 默认目录' }}</small>
                </template>
              </el-table-column>
              <el-table-column label="大小" width="100">
                <template #default="{ row }">{{ formatBytes(row.declared_size) }}</template>
              </el-table-column>
              <el-table-column label="入库状态" min-width="120">
                <template #default="{ row }">
                  <StatusIndicator
                    v-if="ingestMeta(row)"
                    :label="ingestMeta(row).label"
                    :tone="ingestMeta(row).tone"
                  />
                  <StatusIndicator
                    v-else-if="dramaImportStatusMeta(row)"
                    :label="dramaImportStatusMeta(row).label"
                    :tone="dramaImportStatusMeta(row).tone"
                  />
                  <el-tag v-if="row.ingest_forced" size="small" type="warning" effect="plain">
                    强制
                  </el-tag>
                  <span v-else-if="!ingestMeta(row) && !dramaImportStatusMeta(row)">--</span>
                </template>
              </el-table-column>
              <el-table-column label="来源" min-width="130" show-overflow-tooltip>
                <template #default="{ row }">
                  <el-tag v-if="row.protocol === 'drive'" size="small" effect="plain">115 网盘</el-tag>
                  <el-tag v-else-if="row.source === 'toolbox'" size="small" effect="plain">工具箱</el-tag>
                  <el-tag v-else-if="row.source === 'manual'" size="small" effect="plain" type="info">手动</el-tag>
                  <span v-else>{{ row.post_title || '原帖已删除' }}</span>
                </template>
              </el-table-column>
              <el-table-column label="状态" min-width="140">
                <template #default="{ row }">
                  <div class="cloud-status-cell">
                    <StatusIndicator :label="statusMeta(row.status).label" :tone="statusTone(row.status)" />
                    <el-tag v-if="row.blocked_reason" size="small" effect="plain" type="danger">
                      {{ blockedReasonLabel(row.blocked_reason) }}
                    </el-tag>
                    <el-tag v-if="row.status === 'completed' && row.local_file_deleted_at" size="small" effect="plain" type="info">
                      本地已删除
                    </el-tag>
                    <el-tooltip
                      v-if="cloudFileDeletionMeta(row)?.detail"
                      :content="cloudFileDeletionMeta(row).detail"
                      placement="top"
                    >
                      <el-tag size="small" effect="plain" :type="cloudFileDeletionMeta(row).type">
                        {{ cloudFileDeletionMeta(row).label }}
                      </el-tag>
                    </el-tooltip>
                    <el-tag
                      v-else-if="cloudFileDeletionMeta(row)"
                      size="small"
                      effect="plain"
                      :type="cloudFileDeletionMeta(row).type"
                    >
                      {{ cloudFileDeletionMeta(row).label }}
                    </el-tag>
                  </div>
                </template>
              </el-table-column>
              <el-table-column label="进度" min-width="150">
                <template #default="{ row }">
                  <el-progress
                    v-if="resolveDownloadProgress(row) !== null"
                    :stroke-width="6"
                    :percentage="resolveDownloadProgress(row)"
                    :status="row.status === 'completed' ? 'success' : ''"
                  />
                  <span v-else-if="row.status === 'downloading'">正在写入本地文件</span>
                  <span v-else>—</span>
                </template>
              </el-table-column>
              <el-table-column label="创建时间" width="160">
                <template #default="{ row }">{{ formatDateTime(row.created_at) }}</template>
              </el-table-column>
              </template>
              <el-table-column :label="compactTable ? '文件与操作' : '操作'" :width="compactTable ? undefined : 210" :fixed="compactTable ? false : 'right'">
                <template #default="{ row }">
                  <div v-if="compactTable" class="compact-file">
                  <button type="button" class="file-label" :title="fileLabel(row)"
                    :aria-pressed="inspectedID === row.id" @click.stop="inspectedID = row.id">
                    <el-icon><Document /></el-icon><span>{{ fileLabel(row) }}</span>
                  </button>
                  <small v-if="row.cloud_only" :title="row.target?.path">提交目录：{{ row.target?.path || '115 默认目录' }}</small>
                    <span>{{ formatBytes(row.declared_size) }} · {{ statusMeta(row.status).label }} {{ resolveDownloadProgress(row) != null ? resolveDownloadProgress(row) + '%' : '' }}</span>
                  </div>
                  <div class="cloud-actions">
                    <el-button v-if="row.magnet_state" size="small" type="primary" plain @click="magnetBatch.open(row.ingest_batch_id)">批次与选片</el-button>
                    <el-tooltip v-if="row.cloud_playback_linked" content="视频仍需此文件播放，不能移入 115 回收站" placement="top">
                      <el-tag type="success" size="small">已关联云盘播放</el-tag>
                    </el-tooltip>
                    <el-button v-else-if="!row.magnet_state && row.cloud_only && row.protocol === 'magnet' && row.status === 'completed'"
                      size="small" link type="primary" @click="cloudPicker.openMagnet(row)">选择视频关联</el-button>
                    <el-tag v-else-if="row.cloud_only" type="success" size="small">115 云端</el-tag>
                    <el-button v-else-if="row.status === 'completed' && row.pick_code" size="small" link type="primary" @click="cloudPicker.open(row)">云端入库</el-button>
                    <template v-if="resolveCloudImportAction(row) === 'import'">
                      <el-button
                        size="small"
                        type="primary"
                        plain
                        :loading="previewingImportId === row.id"
                        @click="startImport(row)"
                      >
                        入媒体库
                      </el-button>
                    </template>
                    <template v-else-if="resolveCloudImportAction(row) === 'local-deleted'">
                      <span class="cloud-empty-action">本地已删除</span>
                      <el-button
                        v-if="importDestination(row)"
                        link
                        type="primary"
                        @click="router.push(importDestination(row))"
                      >
                        查看批次
                      </el-button>
                    </template>
                    <template v-else-if="resolveCloudImportAction(row) === 'drama-imported'">
                      <el-button link type="success" @click="openDramaImport(row)">短剧已导入</el-button>
                    </template>
                    <template v-else-if="resolveCloudImportAction(row) === 'drama-importing'">
                      <el-button link type="warning" @click="openDramaImport(row)">短剧导入中</el-button>
                    </template>
                    <template v-else-if="resolveCloudImportAction(row) === 'drama-import-failed'">
                      <el-button link type="danger" @click="openDramaImport(row)">短剧导入未完成</el-button>
                    </template>
                    <template v-else-if="resolveCloudImportAction(row) === 'missing'">
                      <span class="cloud-empty-action">文件不存在</span>
                    </template>
                    <template v-else-if="resolveCloudImportAction(row) === 'importing'">
                      <el-button v-if="row.import?.kind === 'archive'" size="small" @click="openArchiveImport(row)">继续导入</el-button>
                      <el-button v-else size="small" disabled>导入中</el-button>
                    </template>
                    <template v-else-if="resolveCloudImportAction(row) === 'reimport-archive'">
                      <el-button size="small" type="primary" plain @click="openArchiveImport(row)">
                        重新导入压缩包
                      </el-button>
                    </template>
                    <template v-else-if="resolveCloudImportAction(row) === 'imported'">
                      <el-button link type="success" @click="openImportResult(row)">已导入</el-button>
                    </template>
                    <template v-else-if="resolveCloudImportAction(row) === 'existing'">
                      <el-button link @click="openImportResult(row)">已存在</el-button>
                    </template>
                    <template v-else-if="resolveCloudImportAction(row) === 'retry-import'">
                      <el-tooltip
                        :content="row.import?.status === 'failed'
                          ? (row.import?.error_message || '导入失败，点击重试')
                          : '导入任务可能已中断，点击重新提交'"
                        placement="top"
                      >
                        <el-button
                          size="small"
                          type="danger"
                          plain
                          :loading="previewingImportId === row.id"
                          @click="startImport(row)"
                        >
                          {{ row.import?.status === 'failed' ? '重试导入' : '重新导入' }}
                        </el-button>
                      </el-tooltip>
                    </template>
                    <template v-else-if="resolveCloudImportAction(row) === 'retry-download'">
                      <el-button v-if="row.pre_video_id" size="small" link type="primary" :disabled="retryingId === row.id" @click="cloudPicker.openBinding(row)">手动关联</el-button>
                      <el-button
                        size="small"
                        :loading="retryingId === row.id"
                        @click="recover(row)"
                      >
                        {{ recoveryLabels[recoveryFor(row)] }}
                      </el-button>
                      <el-button v-if="recoveryFor(row) === 'quota'" size="small" :disabled="!!retryingId"
                        @click="retryTask(row)">重试</el-button>
                    </template>
                    <span v-else class="cloud-empty-action">--</span>
                    <el-dropdown
                      trigger="click"
                      placement="bottom-end"
                      popper-class="cloud-file-actions-popper"
                      @command="handleCloudFileDeletionCommand($event, row)"
                    >
                      <el-button
                        class="cloud-more-button"
                        :icon="MoreFilled"
                        circle
                        size="small"
                        aria-label="更多云下载操作"
                        title="更多云下载操作"
                      />
                      <template #dropdown>
                        <el-dropdown-menu>
                          <el-dropdown-item command="archive" :disabled="savingArchive">
                            {{ query.archived ? '取消归档' : '归档' }}
                          </el-dropdown-item>
                          <el-dropdown-item v-if="canStartDramaImport(row)" command="drama-import">
                            导入为短剧
                          </el-dropdown-item>
                          <el-dropdown-item v-else-if="row.drama_import" command="drama-import-progress" :disabled="['queued', 'extracting', 'importing'].includes(row.drama_import.status)">
                            {{ dramaImportLabel(row) }}
                          </el-dropdown-item>
                          <el-dropdown-item
                            v-if="canRedownloadCloudFile(row) && row.import?.kind === 'archive' && row.import.status === 'imported' && row.import.archive_batch_id"
                            command="reimport-archive"
                          >
                            重新导入压缩包
                          </el-dropdown-item>
                          <el-dropdown-item v-if="canRedownloadCloudFile(row)" command="redownload" :disabled="Boolean(retryingId)">
                            重新下载到本地
                          </el-dropdown-item>
                          <el-dropdown-item v-if="canForceRetry(row)" command="force-retry" :disabled="forceRetryingId === row.id">
                            删除 115 任务并重新提交
                          </el-dropdown-item>
                          <el-dropdown-item v-if="canDeleteLocalFileRow(row)" command="delete-local-file">
                            删除本地文件
                          </el-dropdown-item>
                          <el-dropdown-item v-if="canDeleteCloudFileRow(row)" command="delete-cloud-file">
                            {{ cloudFileDeletionActionLabel(row) }}
                          </el-dropdown-item>
                          <el-dropdown-item v-else-if="row.file_deletion?.status === 'deleting'" disabled>移入中</el-dropdown-item>
                        </el-dropdown-menu>
                      </template>
                    </el-dropdown>
                  </div>
                </template>
              </el-table-column>
            </el-table>
          </div>

          <div class="action-row">
            <AdminTablePagination
              :current-page="query.page"
              :page-size="query.page_size"
              layout="total, prev, pager, next"
              :total="total"
              :disabled="loading"
              @current-change="setPage"
              @size-change="setPageSize"
            />
          </div>
        </template>
      </SectionCard>

      <BulkActionBar :count="selectedCloudFileRows.length" :actions="cloudFileBulkActions" />
    </div>

    <el-dialog
      v-model="qrDialogVisible"
      title="115 登录二维码"
      width="min(26rem, calc(100vw - 2rem))"
      @closed="resetQr"
    >
      <div class="cloud-qr">
        <el-alert v-if="qrError" type="error" :closable="false" :title="qrError" />
        <div v-if="qrImage" class="cloud-qr__image">
          <img :src="qrImage" alt="115 登录二维码" />
        </div>
        <el-skeleton v-else-if="qrLoading" :rows="4" animated />
        <p v-if="qrImage" class="cloud-qr__countdown">
          <template v-if="qrRemainingSeconds > 0">
            二维码剩余有效时间：<span class="tabular-num">{{ formatCountdown(qrRemainingSeconds) }}</span>
          </template>
          <span v-else class="cloud-qr__expired">二维码已过期，请刷新</span>
        </p>
        <p class="cloud-qr__hint">使用 115 App 扫码登录。二维码仅显示在当前弹窗中，不会保存。</p>
      </div>
      <template #footer>
        <el-button @click="qrDialogVisible = false">关闭</el-button>
        <el-button type="primary" :loading="qrLoading" @click="loadQr">刷新二维码</el-button>
      </template>
    </el-dialog>

    <DramaImportDialog v-model:visible="dramaImportVisible" :task="dramaImportTask" @imported="load({ silent: true })" />
    <CloudArchiveImport
      v-if="archiveImport"
      v-bind="archiveImport"
      @submitted="load({ silent: true })"
      @closed="closeArchiveImport"
    />
    <CloudDownloadImportDialog
      v-model="importDialogVisible"
      :task="importTask"
      :preview="importPreview"
      @submitted="handleImportSubmitted"
      @closed="resetImportDialog"
    />

    <el-dialog
      v-model="deleteCloudFileDialogVisible"
      title="移入 115 回收站"
      width="min(32rem, calc(100vw - 2rem))"
      destroy-on-close
      :close-on-click-modal="!deletingCloudFileId"
      :close-on-press-escape="!deletingCloudFileId"
      :show-close="!deletingCloudFileId"
      @closed="resetDeleteCloudFileDialog"
    >
      <div class="cloud-file-delete">
        <p class="cloud-file-delete__lead">
          确认将以下 115 云盘源文件移入回收站？
        </p>
        <dl class="cloud-file-delete__file">
          <div>
            <dt>文件名</dt>
            <dd>{{ cloudDownloadFileName(deleteCloudFileTask) }}</dd>
          </div>
          <div>
            <dt>大小</dt>
            <dd>{{ formatBytes(deleteCloudFileTask?.declared_size) }}</dd>
          </div>
        </dl>
        <el-alert
          type="warning"
          :closable="false"
          show-icon
          :title="deleteCloudFileWarning"
        />
        <el-alert
          v-if="deleteCloudFileError"
          type="error"
          :closable="false"
          :title="deleteCloudFileError"
        />
      </div>
      <template #footer>
        <el-button :disabled="Boolean(deletingCloudFileId)" @click="deleteCloudFileDialogVisible = false">
          取消
        </el-button>
        <el-button
          type="danger"
          :loading="deletingCloudFileId === deleteCloudFileTask?.id"
          :disabled="Boolean(deletingCloudFileId)"
          @click="confirmDeleteCloudFile"
        >
          移入回收站
        </el-button>
      </template>
    </el-dialog>

    <el-dialog
      v-model="batchDeleteCloudFileDialogVisible"
      title="移入 115 回收站"
      width="min(32rem, calc(100vw - 2rem))"
      destroy-on-close
      :close-on-click-modal="!batchDeletingCloudFiles"
      :close-on-press-escape="!batchDeletingCloudFiles"
      :show-close="!batchDeletingCloudFiles"
      @closed="resetBatchDeleteCloudFileDialog"
    >
      <div class="cloud-file-delete">
        <p class="cloud-file-delete__lead">
          确认将以下 115 云盘源文件移入回收站？
        </p>
        <ul class="cloud-file-delete__batch-list">
          <li v-for="task in selectedCloudFileRows" :key="task.id">
            {{ cloudDownloadFileName(task) }}
          </li>
        </ul>
        <el-alert
          type="warning"
          :closable="false"
          show-icon
          :title="deleteCloudFileWarning"
        />
        <el-alert
          v-if="batchDeleteCloudFileError"
          type="error"
          :closable="false"
          :title="batchDeleteCloudFileError"
        />
      </div>
      <template #footer>
        <el-button :disabled="batchDeletingCloudFiles" @click="batchDeleteCloudFileDialogVisible = false">
          取消
        </el-button>
        <el-button
          type="danger"
          :loading="batchDeletingCloudFiles"
          :disabled="batchDeletingCloudFiles || selectedCloudFileRows.length === 0"
          @click="confirmBatchDeleteCloudFiles"
        >
          移入回收站
        </el-button>
      </template>
    </el-dialog>

    <el-dialog
      v-model="deleteLocalFileDialogVisible"
      title="删除本地文件"
      width="min(32rem, calc(100vw - 2rem))"
      destroy-on-close
      :close-on-click-modal="!deletingLocalFileId"
      :close-on-press-escape="!deletingLocalFileId"
      :show-close="!deletingLocalFileId"
      @closed="resetDeleteLocalFileDialog"
    >
      <div class="cloud-file-delete">
        <p class="cloud-file-delete__lead">
          确认删除以下已下载到本地的文件？
        </p>
        <dl class="cloud-file-delete__file">
          <div>
            <dt>文件名</dt>
            <dd>{{ cloudDownloadFileName(deleteLocalFileTask) }}</dd>
          </div>
          <div>
            <dt>本地路径</dt>
            <dd class="cloud-file-delete__path">{{ deleteLocalFilePreview?.path || deleteLocalFileTask?.local_path || '--' }}</dd>
          </div>
          <div>
            <dt>占用大小</dt>
            <dd>{{ deleteLocalFileLoading ? '读取中…' : localFileDeletionSizeLabel(deleteLocalFilePreview) }}</dd>
          </div>
        </dl>
        <el-alert
          type="warning"
          :closable="false"
          show-icon
          title="仅删除本地暂存文件，不删除任务记录，也不影响 115 云盘原件。删除后不可恢复，且该任务无法再导入媒体库。"
        />
        <el-alert
          v-if="deleteLocalFilePreview?.managed === false"
          type="error"
          :closable="false"
          show-icon
          title="本地路径不在下载目录内，无法删除该文件"
        />
        <el-alert
          v-if="deleteLocalFileError"
          type="error"
          :closable="false"
          :title="deleteLocalFileError"
        />
      </div>
      <template #footer>
        <el-button :disabled="Boolean(deletingLocalFileId)" @click="deleteLocalFileDialogVisible = false">
          取消
        </el-button>
        <el-button
          type="danger"
          :loading="deletingLocalFileId === deleteLocalFileTask?.id"
          :disabled="deleteLocalFileLoading || Boolean(deletingLocalFileId) || !canConfirmLocalFileDeletion(deleteLocalFilePreview)"
          @click="confirmDeleteLocalFile"
        >
          删除本地文件
        </el-button>
      </template>
    </el-dialog>
  </Layout>
</template>

<style scoped>
.file-label {
  display: flex;
  align-items: center;
  gap: 9px;
  text-align: left;
  width: 100%;
  border: none;
  padding: 7px 0;
  font: inherit;
  font-weight: 600;
  color: var(--text-primary);
  background: transparent;
  cursor: pointer;
}
.file-label span { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.file-label .el-icon { color: var(--text-muted); font-size: 17px; }
.file-label:hover, .file-label[aria-pressed="true"] { color: var(--primary-text); }
.cloud-download-page :deep(tr:has(.file-label[aria-pressed=true]) td.el-table__cell) { background: var(--selection-bg); }
.cloud-file-summary { display: grid; gap: 18px; grid-template-columns: minmax(0,1fr); overflow-wrap: anywhere; }
.cloud-file-summary h2 { font-size: 18px; line-height: 1.5; margin: 0; }
.cloud-file-summary h2 .el-icon { vertical-align: middle; margin-right: 8px; color: var(--primary-text); }
.cloud-file-summary dl { display: grid; grid-template-columns: 76px minmax(0,1fr); gap: 14px; font-size: 13px; margin: 0; padding: 18px 0; border-block: 1px solid var(--line-soft); }
.cloud-file-summary dt { color: var(--text-muted); }
.cloud-file-summary dd { margin: 0; }

.cloud-download-page {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
}

.file-controls, .file-search, .file-tools { display: flex; gap: 8px; align-items: center; min-width: 0; }
.file-controls { flex-wrap: wrap; justify-content: space-between; }
.file-search { max-width: 28rem; flex: 1 1 18rem; }
.file-tools { flex-wrap: wrap; }
.file-tools .el-button { margin: 0; }
.queue-filters.admin-toolbar { margin-bottom: 12px; }
.file-controls .toggle-filters { display: none; }
@media (max-width: 48rem) {
  .file-controls .toggle-filters { display: inline-flex; margin: 0; }
  .file-search { max-width: none; flex: 1; }
  .file-tools { flex-basis: 100%; }
  .file-tools:not(.expanded), .queue-filters:not(.expanded) :deep(.admin-toolbar__filters) { display: none; }
}
.cloud-archive-filter {
  flex-shrink: 0;
  flex-wrap: nowrap;
}

.queue-filters.admin-toolbar { flex-wrap: wrap; row-gap: 6px; margin-top: 8px; }
.queue-filters :deep(.admin-toolbar__filters) { flex-wrap: wrap; overflow: visible; }
.queue-filters .cloud-status-filter.el-select {
  width: min(10rem, 100%); min-width: 8.5rem; flex-shrink: 0;
}

/* el-select 默认只有 128px，入库批标签（类型/条数/时间）会被截断。 */
.cloud-ingest-filter {
  width: min(18rem, 100%);
}

.cloud-ingest-filter__label {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.cloud-login-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.cloud-status-cell {
  display: flex;
  min-width: 0;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.cloud-actions {
  display: flex;
  flex-wrap: nowrap;
  align-items: center;
  gap: var(--space-2);
}

.cloud-actions > * {
  flex: 0 0 auto;
}

.cloud-actions :deep(.el-dropdown) {
  flex: 0 0 auto;
}

.cloud-more-button {
  flex: 0 0 auto;
  width: 24px;
  min-width: 24px;
  padding: 0;
}

.cloud-actions :deep(.el-button) {
  margin-left: 0;
}

.cloud-empty-action {
  color: var(--text-muted);
}

.cloud-detail {
  display: grid;
  gap: var(--space-2);
  margin: 0;
  padding: var(--space-2) var(--space-4);
}

.cloud-detail__item {
  display: grid;
  grid-template-columns: 6rem minmax(0, 1fr);
  gap: var(--space-3);
  align-items: start;
}

.cloud-detail dt {
  color: var(--text-muted);
  font-size: var(--text-small);
  line-height: var(--leading-small);
}

.cloud-detail dd {
  margin: 0;
  font-size: var(--text-small);
  line-height: var(--leading-small);
  overflow-wrap: anywhere;
}

.cloud-detail__path {
  font-family: var(--font-mono, monospace);
}

.cloud-qr {
  display: grid;
  gap: var(--space-3);
}

.cloud-qr__image {
  display: grid;
  width: min(18rem, 100%);
  place-items: center;
  justify-self: center;
  padding: var(--space-3);
  border: 1px solid var(--line-soft);
  border-radius: var(--radius-lg);
  background: var(--bg-surface-muted);
}

.cloud-qr__image img {
  display: block;
  width: 100%;
  height: auto;
}

.cloud-qr__countdown {
  margin: 0;
  color: var(--text-secondary);
  font-size: var(--text-small);
  line-height: var(--leading-small);
  justify-self: center;
}

.cloud-qr__expired {
  color: var(--danger-600);
}

.cloud-qr__hint {
  margin: 0;
  color: var(--text-muted);
  font-size: var(--text-caption);
  line-height: var(--leading-caption);
  text-align: center;
  justify-self: center;
}

.cloud-file-delete {
  display: grid;
  gap: var(--space-3);
}

.cloud-file-delete__lead {
  margin: 0;
  color: var(--text-secondary);
  line-height: var(--leading-small);
}

.cloud-file-delete__file {
  display: grid;
  gap: var(--space-2);
  margin: 0;
  padding: var(--space-3);
  border: 1px solid var(--line-soft);
  border-radius: var(--radius-lg);
  background: var(--bg-surface-muted);
}

.cloud-file-delete__file > div {
  display: grid;
  grid-template-columns: 4rem minmax(0, 1fr);
  gap: var(--space-3);
}

.cloud-file-delete__file dt {
  color: var(--text-muted);
  font-size: var(--text-small);
  line-height: var(--leading-small);
}

.cloud-file-delete__path {
  overflow-wrap: anywhere;
}

.cloud-file-delete__batch-list {
  max-height: 12rem;
  overflow: auto;
  margin: 0;
  padding: var(--space-2) var(--space-3);
  border: 1px solid var(--line-soft);
  border-radius: var(--radius-sm);
  background: var(--bg-surface-muted);
  color: var(--text-secondary);
  font-size: var(--text-small);
  line-height: 1.6;
  list-style: disc inside;
}

.cloud-file-delete__file dd {
  margin: 0;
  font-size: var(--text-small);
  line-height: var(--leading-small);
  overflow-wrap: anywhere;
}

@media (max-width: 63.9375rem) {
  .cloud-actions {
    flex-wrap: wrap;
  }

  .cloud-refresh {
    min-height: 44px;
  }

  .cloud-actions :deep(.el-button) {
    min-width: 44px;
    min-height: 44px;
  }

  .cloud-status-filter,
  .cloud-ingest-filter {
    width: 100%;
    max-width: 20rem;
  }

  :global(.cloud-file-actions-popper .el-dropdown-menu__item) {
    min-height: 44px;
  }
}

.queue-head { margin:0; }
.compact-file { display: grid; min-width: 0; grid-template-columns:minmax(0,1fr); margin-bottom:8px; gap:6px; }
.compact-file .file-label span { white-space:normal; overflow-wrap:anywhere; text-align:left; }
.download-queue .work-row { grid-template-columns:minmax(0,1fr) 20% 24%; }
.download-queue .work-row strong { white-space:normal; overflow-wrap:anywhere; display:-webkit-box; -webkit-line-clamp:2; -webkit-box-orient:vertical; }
.download-queue .el-progress { width:100%; }
@media(max-width:48rem) {
  .cloud-actions { flex-wrap:wrap; }
  .cloud-actions .el-button { margin-left:0; }
  .queue-filters.admin-toolbar .el-select { width:100%; }
  .queue-filters.admin-toolbar :deep(.admin-toolbar__actions) { justify-content:flex-start; }
  .queue-filters :deep(.admin-toolbar__actions) { flex-wrap:wrap; }
  .queue-filters :deep(.admin-toolbar__filters) { gap:8px; }
  .download-queue .work-row { grid-template-columns:minmax(0,1fr) auto; }
  .download-queue .is-label, .download-queue .work-caption { display:none; }
  .download-queue .el-progress { grid-column:1/-1; }
}
</style>
