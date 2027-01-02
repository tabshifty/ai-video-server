<script setup>
import { useListState } from '../router/listState'
import { confirmAction } from '../utils/confirmAction'
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus, Delete, EditPen, Grid, List, MagicStick, MoreFilled, Refresh, Setting, Search, VideoPlay } from '@element-plus/icons-vue'
import { useRoute, useRouter } from 'vue-router'
import { storageMessage } from './compressionResult'
import { batchDeleteFeedback, confirmVideoDelete } from './videoDelete'
import CompressionResult from '../components/CompressionResult.vue'
import StudioInspector from '../components/base/StudioInspector.vue'
import VideoInspectorContent from '../components/VideoInspectorContent.vue'
import VideoPreviewCover from '../components/VideoPreviewCover.vue'
import { subtitleOrigin } from '../components/subtitleStatus'
import SubtitleBadges from '../components/SubtitleBadges.vue'
import CloudSubtitles from '../components/CloudSubtitles.vue'
import CloudPicker from '../components/CloudPicker.vue'
import MagnetBatchDialog from '../components/MagnetBatchDialog.vue'
import DriveMagnetDialog from '../components/DriveMagnetDialog.vue'
import CloudPlayer from '../components/CloudPlayer.vue'
import CloudActions from '../components/CloudActions.vue'
import VideoQuickPreview from '../components/VideoQuickPreview.vue'
import AdminTablePagination from '../components/AdminTablePagination.vue'
import AVSubtitleJobs from '../components/AVSubtitleJobs.vue'
import { selectedAVs } from '../components/avSubtitleJobs'
import AVJobs from '../components/AVJobs.vue'
import AVProfile from '../components/AVProfile.vue'
import { actorsChanged, reconcileActorTokens } from '../components/avActors'
import Layout from '../components/Layout.vue'
import VideoRotationBatchPanel from '../components/VideoRotationBatchPanel.vue'
import VideoRotationPanel from '../components/VideoRotationPanel.vue'
import AdminDrawerHeader from '../components/base/AdminDrawerHeader.vue'
import BulkActionBar from '../components/base/BulkActionBar.vue'
import EmptyState from '../components/base/EmptyState.vue'
import SavedViewTabs from '../components/base/SavedViewTabs.vue'
import SectionCard from '../components/base/SectionCard.vue'
import StatusIndicator from '../components/base/StatusIndicator.vue'
import Toolbar from '../components/base/Toolbar.vue'
import { useSavedViews } from '../components/base/useSavedViews'
import {
  batchDeleteAdminVideos,
  captureAdminVideoThumbnail,
  deleteAdminVideoSubtitle,
  deleteAdminVideo,
  batchUpdateAdminVideos,
  getAdminActors,
  getAdminCollections,
  getAdminImageCollections,
  getAdminPopularVideoTags,
  getAdminVideoDetail,
  getAdminVideoPlayURL,
  getAdminVideoSubtitles,
  getAdminVideoTags,
  getAdminVideos,
  getRotationSelection,
  rescanAdminVideoSubtitles,
  previewStorage,
  optimizeStorage,
  retranscodeVideo,
  scrapeSkip,
  updateAdminVideo,
  updateAdminVideoSubtitle,
  uploadAdminVideoSubtitle
} from '../api/admin'
import {
  avCollectionChanges,
  joinedAVCollectionIDs,
  buildAVManualScrapeRoute,
  buildMovieManualScrapeRoute,
  canPreviewVideoStatus,
  canManuallyEditVideoStatus,
  createVideoBuiltInViews,
  avMatchSourceLabel,
  extractAVScrapePendingState,
  getManualVideoStatusOptions,
  getManualVideoStatusValue,
  getVideoStatusMeta,
  getVideoThumbnailURL,
  formatVideoDuration,
  formatFileSize,
  typeLabel,
  isStaleDetailRequest,
  nextDetailRequestToken,
  normalizeVideoViewSnapshot,
  teardownPreviewPlayer,
  shouldShowStuckScrapeAction,
  buildStuckScrapeRoute,
  subtitleUploadAccept
} from './videoList.helpers'
import {
  createRemoteSuggestionLoader,
  filterRemoteOptionsByValues,
  mergeRemoteStringOptions
} from './videoUpload.remote'
import { formatAdminDateTime } from '../utils/dateTime'

const list = ref([])
const total = ref(0)
const listLoading = ref(false)
const listError = ref('')
const tableRef = ref(null)
const detail = ref(null)
const detailVisible = ref(false)
const detailTab = ref('basic')
const detailSnapshot = ref('')
const actorUpdating = ref(false)
const savingDetail = ref(false)
const filterDrawerVisible = ref(false)
const viewportWidth = ref(readViewportWidth())
const previewPlayerRef = ref(null)
const playURL = ref('')
const playExpiresAt = ref(0)
const loadingPlayURL = ref(false)
const capturingThumbnail = ref(false)
const actorOptions = ref([])
const loadingActors = ref(false)
const collectionOptions = ref([])
const loadingCollections = ref(false)
const filterCollectionOptions = ref([])
const loadingFilterCollections = ref(false)
let filterCollectionsSeq = 0
const imageCollectionOptions = ref([])
const loadingImageCollections = ref(false)
const tagOptions = ref([])
const loadingTags = ref(false)
const subtitleItems = ref([])
const subtitleScanNote = ref('')
const subtitleLoading = ref(false)
const subtitleUploadRef = ref(null)
const subtitleUploadFileList = ref([])
const subtitleUploading = ref(false)
const deletingBatch = ref(false)
const updatingBatch = ref(false)
const selectedRows = ref([])
const rotationBatchPanel = ref(null)
const rotationSnapshot = ref(null)
const rotationSnapshotLoading = ref(false)
let rotationSelectionRequest = 0
let rotationSelectionFilter = ''
const selectionAnchorIndex = ref(-1)
const selectionSyncing = ref(false)
const shiftKeyPressed = ref(false)
let loadSeq = 0
const batchEditVisible = ref(false)
const batchEditSnapshot = ref('')
const batchEditDirty = computed(() => batchEditSnapshot.value !== serializeBatchEditState())
const detailRequestToken = ref(0)
const subtitleForm = reactive({
  language_code: '',
  label: '',
  is_default: false
})
const batchEditForm = reactive({
  title_enabled: false,
  title: '',
  image_collection_enabled: false,
  image_collection_id: '',
  collection_enabled: false,
  collection_ids: [],
  tags_enabled: false,
  tags_mode: 'replace',
  tags: []
})
const uuidPattern = /^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i
const cloudPicker = ref(null)
const magnetDialog = ref(null)
const magnetBatch = ref(null)
const router = useRouter()

const query = reactive({ page: 1, page_size: 20, q: '', type: '', status: '', collection_id: '', sort_by: '', sort_order: '' })
const { type: initialType, focus: focusID } = useRoute().query
const fromOverview = initialType === 'movie' && typeof focusID === 'string' && !!focusID
const inspectedID = ref(fromOverview ? focusID : undefined)
const focusedMovie = computed(() => list.value.find(item => item.id === inspectedID.value))
// 目标已离开当前列表时关闭详情，避免误编辑另一部影片。
const inspectedMovie = computed(() => inspectedID.value === undefined ? list.value[0] : focusedMovie.value ?? null)
useListState(query, {
  type: ['short', 'movie', 'av'],
  status: ['cloud_pending', 'uploaded', 'scraping', 'av_scrape_pending', 'processing', 'ready', 'pending_delete', 'failed'],
  sort_by: ['storage', 'duration'], sort_order: ['asc', 'desc']
}, { rows: list, inspected: inspectedID, initial: fromOverview ? { status: 'ready' } : {} })
const quickSearch = ref(query.q)
const gridMode = ref(true)
const hoverPreview = ref(false)
const preview = ref(null)
const selectedIDs = computed(() => selectedVideoIDSet())
const selectableRows = computed(() => list.value.filter(rotationRowSelectable))

function setViewOption(key, enabled) {
  if (key === 'grid') {
    gridMode.value = enabled
    if (!enabled) applySelectionByIDs(selectedVideoIDs(), selectionAnchorIndex.value)
  } else {
    hoverPreview.value = enabled
  }
  try {
    localStorage.setItem('admin-video-' + key, enabled ? '1' : '0')
  } catch { /* 禁用存储时仍可切换 */ }
}

const toolbarOpen = ref(false)
let inspectorOrigin
function inspectVideo(row, event) {
  inspectedID.value = row.id
  inspectorOrigin = event.currentTarget
  if (event.detail === 0) {
    nextTick(() => document.querySelector('.studio-inspector')?.focus({ preventScroll: true }))
  }
}
function closeInspector() {
  inspectedID.value = null
  nextTick(() => inspectorOrigin?.focus({ preventScroll: true }))
}
function moveInGrid(event) {
  if (!event.target.matches('.cover-open, .video-media-title') || event.altKey || event.ctrlKey || event.metaKey) return
  const grid = event.currentTarget
  const cards = [...grid.querySelectorAll('.grid-video')]
  const index = cards.indexOf(event.target.closest('.grid-video'))
  if (index < 0) return
  if (event.key === ' ') {
    event.preventDefault()
    if (!event.repeat && rotationRowSelectable(list.value[index])) selectGridRow(list.value[index])
    return
  }
  if (!event.key.startsWith('Arrow')) return
  const columns = getComputedStyle(grid).gridTemplateColumns.split(' ').length
  const delta = { ArrowRight: 1, ArrowLeft: -1, ArrowDown: columns, ArrowUp: -columns }[event.key]
  event.preventDefault()
  cards[index + delta]?.querySelector('.cover-open')?.focus()
}

function selectGridRow(row) {
  const selection = selectedIDs.value.has(row.id)
    ? selectedRows.value.filter(item => item.id !== row.id)
    : [...selectedRows.value, row]
  onSelectionChange(selection)
  onRowSelectionSelect(selection, row)
}

const cloudPreview = ref(null)
function syncCloudCover(row) {
  syncPreviewCover(row)
  if (detail.value?.id !== row.id) return
  const baseline = JSON.parse(detailSnapshot.value || '{}')
  if (baseline.id !== row.id) return
  if ((detail.value.thumbnail_path || '') === (baseline.thumbnail_path || '')) {
    detail.value.thumbnail_path = row.thumbnail_path
  }
  detail.value.coverRevision = row.coverRevision
  baseline.thumbnail_path = row.thumbnail_path
  detailSnapshot.value = JSON.stringify(baseline)
}

function openPreview(row) {
  if (row.cloud_only && detailVisible.value) {
    cloudPreview.value = { id: row.id, path: '/videos/' + row.id + '/cloud/index.m3u8' }
    return
  }
  if (listLoading.value || !canPreviewVideoStatus(row.status)) return
  const index = findRowIndexByID(row.id)
  if (index < 0) return
  preview.value = {
    filters: { ...query },
    start: { page: query.page, size: query.page_size, total: total.value, rows: [...list.value], index }
  }
}

function closePreview(editRow) {
  preview.value = null
  if (editRow) showDetail(editRow)
}

function syncPreviewCover(row) {
  const item = list.value.find(item => item.id === row.id)
  if (item) {
    item.thumbnail_path = row.thumbnail_path
    item.coverRevision = row.coverRevision
  }
}

const filterDraft = reactive({ q: query.q, type: query.type, status: query.status, collection_id: query.collection_id })
const SAVED_VIEWS_KEY = 'admin-videolist-saved-views-v1'
const COLUMN_VISIBILITY_KEY = 'admin-videolist-columns'
const COLUMN_VISIBILITY_VERSION_KEY = 'admin-videolist-columns-version'
const ALL_COLUMNS = [
  { key: 'title', label: '视频' },
  { key: 'type', label: '类型' },
  { key: 'status', label: '状态' },
  { key: 'duration', label: '时长' },
  { key: 'size', label: '大小' },
  { key: 'upload_user', label: '上传用户', secondary: true },
  { key: 'created_at', label: '上传时间', secondary: true },
  { key: 'operations', label: '操作', required: true }
]
const DEFAULT_VISIBLE_COLUMNS = ['title', 'type', 'status', 'duration', 'size', 'upload_user', 'created_at', 'operations']
const columnVisibility = ref(readStoredColumns())
const allowedColumnKeys = ALL_COLUMNS.map((item) => item.key)
const builtInViews = createVideoBuiltInViews(DEFAULT_VISIBLE_COLUMNS)
const {
  availableViews,
  activeViewId,
  editableSourceId,
  selectView,
  saveView,
  updateView,
  renameView,
  removeView
} = useSavedViews({
  storageKey: SAVED_VIEWS_KEY,
  builtInViews,
  normalizeSnapshot: (snapshot) => normalizeVideoViewSnapshot(
    snapshot,
    allowedColumnKeys,
    DEFAULT_VISIBLE_COLUMNS
  ),
  getCurrentSnapshot: () => ({
    q: query.q,
    type: query.type,
    status: query.status,
    collection_id: query.collection_id,
    sort_by: query.sort_by,
    sort_order: query.sort_order,
    columns: columnVisibility.value
  }),
  applySnapshot: (snapshot) => {
    const next = normalizeVideoViewSnapshot(snapshot, allowedColumnKeys, DEFAULT_VISIBLE_COLUMNS)
    query.q = next.q
    query.type = next.type
    query.status = next.status
    query.collection_id = next.collection_id
    query.sort_by = next.sort_by
    query.sort_order = next.sort_order
    query.page = 1
    columnVisibility.value = [...next.columns]
    persistColumns()
    quickSearch.value = query.q
    syncFilterDraftFromQuery()
    resetQueryIdentity()
  },
  refresh: refreshSavedView
})
const retagTypeOptions = [
  { value: 'movie', label: '电影' },
  { value: 'av', label: 'AV' }
]
const manualStatusOptions = getManualVideoStatusOptions()
const videoPageRef = ref(null)
const videoPageWidth = ref(0)
let pageObserver
// 全列最小宽度 1088px，另为卡片内边距和边框保留 44px。
const isNarrowViewport = computed(() => videoPageWidth.value
  ? videoPageWidth.value < 1132
  : viewportWidth.value < 1280)
const batchActionBusy = computed(() => deletingBatch.value || updatingBatch.value)
const canBatchEditCollections = computed(() => selectedRows.value.length > 0 && selectedRows.value.every((row) => normalizeVideoType(row.type) === 'short'))
const hasActiveFilters = computed(() => String(query.q || '').trim() !== '' || query.type !== '' || query.status !== '' || query.collection_id !== '')
const sortMode = computed({
  get: () => query.sort_by === 'storage' ? 'storage' : query.sort_by === 'duration' ? `duration_${query.sort_order}` : 'default',
  set: (value) => {
    if (value === 'storage') {
      query.sort_by = 'storage'
      query.sort_order = 'desc'
    } else if (value === 'duration_asc' || value === 'duration_desc') {
      query.sort_by = 'duration'
      query.sort_order = value.slice('duration_'.length)
    } else {
      query.sort_by = ''
      query.sort_order = ''
    }
  }
})
const activeFilterChips = computed(() => {
  const chips = []
  if (query.type) chips.push({ key: 'type', label: '类型', value: typeLabel(query.type) })
  if (query.status) chips.push({ key: 'status', label: '状态', value: statusLabel(query.status) })
  if (query.collection_id) {
    const label = filterCollectionOptions.value.find((item) => item.value === query.collection_id)?.label || query.collection_id
    chips.push({ key: 'collection_id', label: '视频合集', value: label })
  }
  return chips
})
const avQueue = ref(null)
const bulkActions = computed(() => [
  ...(selectedAVs(selectedRows.value).length ? [{
    label: '批量生成中文字幕', type: 'primary', disabled: batchActionBusy.value,
    onClick: () => avQueue.value?.submit(selectedRows.value)
  }] : []),
  { label: '批量旋转', type: 'primary', disabled: batchActionBusy.value, onClick: openBatchRotation },
  { label: '批量编辑', icon: EditPen, type: 'primary', loading: updatingBatch.value, disabled: batchActionBusy.value, onClick: openBatchEditDrawer },
  { label: '批量删除', icon: Delete, type: 'danger', loading: deletingBatch.value, disabled: batchActionBusy.value, onClick: doBatchDelete },
  { label: '取消选择', icon: MoreFilled, type: 'primary', disabled: batchActionBusy.value, onClick: clearSelection }
])
const detailDirty = computed(() => detailSnapshot.value !== serializeDetailState())

function readViewportWidth() {
  if (typeof window === 'undefined') return 1440
  return window.innerWidth
}

function updateViewportWidth() {
  viewportWidth.value = readViewportWidth()
}

function readStoredColumns() {
  if (typeof window === 'undefined') return [...DEFAULT_VISIBLE_COLUMNS]
  const required = ALL_COLUMNS.filter((item) => item.required).map((item) => item.key)
  try {
    const raw = window.localStorage.getItem(COLUMN_VISIBILITY_KEY)
    const parsed = raw ? JSON.parse(raw) : null
    if (!Array.isArray(parsed)) return [...DEFAULT_VISIBLE_COLUMNS]
    const known = parsed.filter((key) => ALL_COLUMNS.some((column) => column.key === key))
    const version = window.localStorage.getItem(COLUMN_VISIBILITY_VERSION_KEY)
    if (version !== '3') {
      if (!known.includes('duration')) known.push('duration')
      window.localStorage.setItem(COLUMN_VISIBILITY_KEY, JSON.stringify(known))
      window.localStorage.setItem(COLUMN_VISIBILITY_VERSION_KEY, '3')
    }
    return Array.from(new Set([...known, ...required]))
  } catch (_) {
    return [...DEFAULT_VISIBLE_COLUMNS]
  }
}

function persistColumns() {
  if (typeof window === 'undefined') return
  try {
    window.localStorage.setItem(COLUMN_VISIBILITY_KEY, JSON.stringify(columnVisibility.value))
    window.localStorage.setItem(COLUMN_VISIBILITY_VERSION_KEY, '3')
  } catch (_) {
    // localStorage 不可用时仅保留本会话列设置。
  }
}

function onColumnVisibilityChange(next) {
  const required = ALL_COLUMNS.filter((item) => item.required).map((item) => item.key)
  columnVisibility.value = Array.from(new Set([...(next || []), ...required]))
  persistColumns()
}

function isColumnVisible(key) {
  if (!columnVisibility.value.includes(key)) return false
  if (!isNarrowViewport.value || !columnVisibility.value.includes('title')) return true
  if (videoPageWidth.value && videoPageWidth.value < 844 && key === 'size') return false
  const column = ALL_COLUMNS.find((item) => item.key === key)
  return !column?.secondary
}

// mediaMetaSegments：媒体单元第二行只补充「当前未单独展示」的次要字段，
// 既保证列设置/窄屏收起列后信息不丢，也避免与独立列重复。
function mediaMetaSegments(row) {
  const segments = []
  if (!isColumnVisible('type')) segments.push(typeLabel(row.type))
  if (!isColumnVisible('duration')) segments.push(formatVideoDuration(row.duration_seconds))
  if (!isColumnVisible('size')) segments.push(formatFileSize(row.file_size))
  if (!isColumnVisible('upload_user') && columnVisibility.value.includes('upload_user')) segments.push(row.upload_user)
  if (!isColumnVisible('created_at')) segments.push(formatDateTime(row.created_at))
  return segments.filter(Boolean)
}

const mediaMeta = computed(() => new Map(list.value.map(row => [row.id, mediaMetaSegments(row).join(' · ')])))

function removeFilter(key) {
  query[key] = ''
  query.page = 1
  quickSearch.value = query.q
  syncFilterDraftFromQuery()
  resetQueryIdentity()
  load()
}

function applySort() {
  query.page = 1
  resetQueryIdentity()
  load()
}

function serializeDetailState() {
  if (!detail.value) return ''
  return JSON.stringify({
    id: detail.value.id || '',
    title: detail.value.title || '',
    description: detail.value.description || '',
    thumbnail_path: detail.value.thumbnail_path || '',
    tags: [...(detail.value.tags || [])].sort(),
    actor_tokens: [...(detail.value.actor_tokens || [])].sort(),
    collection_ids: [...(detail.value.collection_ids || [])].sort(),
    av_collection_ids: [...(detail.value.av_collection_ids || [])].sort(),
    image_collection_id: detail.value.image_collection_id || '',
    status: detail.value.status || '',
    target_type: detail.value.target_type || '',
  })
}

function captureDetailSnapshot() {
  detailSnapshot.value = serializeDetailState()
}

function resetBatchEditForm() {
  batchEditForm.title_enabled = false
  batchEditForm.title = ''
  batchEditForm.image_collection_enabled = false
  batchEditForm.image_collection_id = ''
  batchEditForm.collection_enabled = false
  batchEditForm.collection_ids = []
  batchEditForm.tags_enabled = false
  batchEditForm.tags_mode = 'replace'
  batchEditForm.tags = []
}

function serializeBatchEditState() {
  return JSON.stringify({
    title_enabled: batchEditForm.title_enabled,
    title: batchEditForm.title || '',
    image_collection_enabled: batchEditForm.image_collection_enabled,
    image_collection_id: batchEditForm.image_collection_id || '',
    collection_enabled: batchEditForm.collection_enabled,
    collection_ids: [...(batchEditForm.collection_ids || [])].sort(),
    tags_enabled: batchEditForm.tags_enabled,
    tags_mode: batchEditForm.tags_mode || 'replace',
    tags: [...(batchEditForm.tags || [])].sort()
  })
}

function captureBatchEditSnapshot() {
  batchEditSnapshot.value = serializeBatchEditState()
}

async function confirmBatchEditClose() {
  if (!batchEditDirty.value) return true
  try {
    await ElMessageBox.confirm('未保存的批量修改将会丢失，确认关闭吗？', '确认关闭', {
      type: 'warning',
      confirmButtonText: '确认丢弃',
      cancelButtonText: '继续编辑'
    })
    return true
  } catch (_) {
    return false
  }
}

function handleBatchEditClosed() {
  resetBatchEditForm()
  captureBatchEditSnapshot()
}

async function confirmDetailClose() {
  if (!detailDirty.value) return true
  try {
    await ElMessageBox.confirm('未保存的修改将会丢失，确认关闭吗？', '确认关闭', {
      type: 'warning',
      confirmButtonText: '确认丢弃',
      cancelButtonText: '继续编辑'
    })
    return true
  } catch (_) {
    return false
  }
}

function statusLabel(status) {
  return getVideoStatusMeta(status).label
}

function formatDateTime(value) {
  return formatAdminDateTime(value, '--')
}

function selectedVideoIDSet() {
  return new Set(selectedVideoIDs())
}

function findRowIndexByID(videoID) {
  return list.value.findIndex((item) => String(item?.id || '') === String(videoID || ''))
}

function applySelectionByIDs(videoIDs, anchorIndex = -1) {
  const selectedSet = new Set((videoIDs || []).map((item) => String(item || '').trim()).filter((item) => item !== ''))
  selectionSyncing.value = true
  selectedRows.value = list.value.filter((item) => selectedSet.has(String(item?.id || '')))
  selectionAnchorIndex.value = anchorIndex
  nextTick(() => {
    tableRef.value?.clearSelection?.()
    for (const row of list.value) {
      const rowID = String(row?.id || '')
      if (rowID && selectedSet.has(rowID)) {
        tableRef.value?.toggleRowSelection?.(row, true)
      }
    }
    selectionSyncing.value = false
  })
}

function normalizeVideoType(type) {
  return String(type || '')
    .trim()
    .toLowerCase()
}

function normalizeVideoStatus(status) {
  return String(status || '')
    .trim()
    .toLowerCase()
}

function supportsSubtitleManage(type = detail.value?.type) {
  const normalized = normalizeVideoType(type)
  return normalized === 'movie' || normalized === 'av'
}

function isRetaggingShortVideo(video = detail.value) {
  if (!video || video.type !== 'short') {
    return false
  }
  const targetType = normalizeVideoType(video.target_type)
  return targetType === 'movie' || targetType === 'av'
}

function splitActorSelection(values) {
  const actorIDs = []
  const actorNames = []
  const seenID = new Set()
  const seenName = new Set()
  for (const item of values || []) {
    const value = String(item || '').trim()
    if (!value) continue
    if (uuidPattern.test(value)) {
      const key = value.toLowerCase()
      if (seenID.has(key)) continue
      seenID.add(key)
      actorIDs.push(value)
      continue
    }
    const key = value.toLowerCase()
    if (seenName.has(key)) continue
    seenName.add(key)
    actorNames.push(value.replace(/\s+/g, ' '))
  }
  return { actorIDs, actorNames }
}

function syncAVActors(videoID, actors) {
  const video = detail.value
  if (!detailVisible.value || video?.id !== videoID || !Array.isArray(actors)) return
  video.actor_tokens = reconcileActorTokens(video.actors || [], video.actor_tokens, actors)
  video.actors = actors
  mergeActorOptions(actors)
  // 仅更新已落库的演员基线，标题等未保存编辑仍需触发关闭提醒。
  const baseline = JSON.parse(detailSnapshot.value || '{}')
  if (baseline.id === videoID) {
    baseline.actor_tokens = actors.map(actor => actor.id).sort()
    detailSnapshot.value = JSON.stringify(baseline)
  }
}

function mergeActorOptions(actors = []) {
  const optionMap = new Map(actorOptions.value.map((item) => [item.value, item]))
  for (const actor of actors) {
    if (!actor?.id) continue
    optionMap.set(actor.id, { value: actor.id, label: actor.name || actor.id })
  }
  actorOptions.value = Array.from(optionMap.values())
}

function mergeCollectionOptions(collections = []) {
  const optionMap = new Map(collectionOptions.value.map((item) => [item.value, item]))
  for (const collection of collections) {
    if (!collection?.id) continue
    optionMap.set(collection.id, { value: collection.id, label: collection.name || collection.id })
  }
  collectionOptions.value = Array.from(optionMap.values())
}

function mergeImageCollectionOptions(collections = []) {
  const optionMap = new Map(imageCollectionOptions.value.map((item) => [item.value, item]))
  for (const collection of collections) {
    if (!collection?.id) continue
    optionMap.set(collection.id, { value: collection.id, label: collection.name || collection.id })
  }
  imageCollectionOptions.value = Array.from(optionMap.values())
}

function normalizeCollectionSelection(values) {
  const out = []
  const seen = new Set()
  for (const item of values || []) {
    const value = String(item || '').trim()
    if (!value || !uuidPattern.test(value)) continue
    const key = value.toLowerCase()
    if (seen.has(key)) continue
    seen.add(key)
    out.push(value)
  }
  return out
}

function videoStatusTone(status) {
  return getVideoStatusMeta(status).tagType || 'neutral'
}

function extractErrorMessage(error, fallback) {
  const responseMsg = error?.response?.data?.msg
  if (typeof responseMsg === 'string' && responseMsg.trim() !== '') {
    return responseMsg.trim()
  }
  const message = error?.message
  if (typeof message === 'string' && message.trim() !== '') {
    return message.trim()
  }
  return fallback
}

function updateShiftKeyState(event) {
  shiftKeyPressed.value = !!event?.shiftKey
}

function updateShiftKeyFromBlur() {
  shiftKeyPressed.value = false
}

function detailStatusOptions(status = detail.value?.status) {
  if (canManuallyEditVideoStatus(status)) {
    return manualStatusOptions
  }
  const value = normalizeVideoStatus(status)
  return [{ value, label: statusLabel(value), disabled: true }, ...manualStatusOptions]
}

function statusEditHint(status) {
  if (normalizeVideoStatus(status) === 'cloud_pending') {
    return '等待 115 下载完成并关联播放源。如下载失败，请在 115 云下载任务中重试或手动关联。'
  }
  if (normalizeVideoStatus(status) === 'pending_delete') {
    return '待删除状态只能在“待删除短视频”页面保留或最终删除'
  }
  return '处理中状态不支持手动修改'
}

function avScrapePendingState(video = detail.value) {
  return extractAVScrapePendingState(video?.metadata)
}

function openAVManualScrape() {
  if (!detail.value?.id) {
    return
  }
  detailVisible.value = false
  router.push(buildAVManualScrapeRoute(detail.value))
}

async function skipAVScrape() {
  if (!detail.value?.id) {
    return
  }
  try {
    const { value } = await ElMessageBox.prompt('请输入弃刮原因', '弃刮欧美 AV', {
      confirmButtonText: '弃刮并开始转码',
      cancelButtonText: '取消',
      inputValue: 'ThePornDB 无可靠候选',
      inputValidator: (text) => String(text || '').trim() !== '' || '请填写原因'
    })
    await scrapeSkip({
      video_id: detail.value.id,
      reason: String(value || '').trim()
    })
    ElMessage.success('已弃刮，转码任务已入队')
    detailVisible.value = false
    await load()
  } catch (error) {
    if (error === 'cancel' || error === 'close') {
      return
    }
    ElMessage.error(extractErrorMessage(error, '弃刮失败'))
  }
}

function openMovieManualScrape() {
  if (!detail.value?.id) {
    return
  }
  detailVisible.value = false
  router.push(buildMovieManualScrapeRoute(detail.value))
}

function openStuckScrape() {
  if (!detail.value?.id) {
    return
  }
  const route = buildStuckScrapeRoute(detail.value)
  if (!route) {
    return
  }
  detailVisible.value = false
  router.push(route)
}

function resetQueryIdentity() {
  inspectedID.value = undefined
  if (rotationSelectionFilter && rotationSelectionFilter !== rotationFilterKey()) {
    clearRotationSnapshot()
  }
  list.value = []
  total.value = 0
  listError.value = ''
  clearSelection()
}

function syncFilterDraftFromQuery() {
  filterDraft.q = query.q
  filterDraft.type = query.type
  filterDraft.status = query.status
  filterDraft.collection_id = query.collection_id
}

function openFilterDrawer() {
  syncFilterDraftFromQuery()
  filterDrawerVisible.value = true
  searchFilterCollections('')
}

async function refreshSavedView() {
  const loaded = await load()
  if (loaded === false) {
    throw new Error(listError.value || '加载视频列表失败')
  }
  return loaded
}

async function selectVideoView(id) {
  try {
    await selectView(id)
  } catch (error) {
    listError.value = error?.message || '加载视频列表失败'
  }
}

async function removeVideoView(id) {
  try {
    await removeView(id)
  } catch (error) {
    listError.value = error?.message || '加载视频列表失败'
  }
}

async function load() {
  const seq = ++loadSeq
  listLoading.value = true
  try {
    const data = await getAdminVideos(query)
    if (seq !== loadSeq) {
      return null
    }
    const lastPage = Math.max(1, Math.ceil((data.total_count || 0) / query.page_size))
    if (!data.items?.length && query.page > lastPage) {
      query.page = lastPage
      return load()
    }
    list.value = data.items || []
    total.value = data.total_count || 0
    listError.value = ''
    if (rotationSnapshot.value) syncRotationPageSelection()
    else clearSelection()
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
}

function applyFilters() {
  query.q = quickSearch.value
  query.page = 1
  syncFilterDraftFromQuery()
  resetQueryIdentity()
  load()
}

function applyFilterDrawer() {
  query.q = filterDraft.q
  query.type = filterDraft.type
  query.status = filterDraft.status
  query.collection_id = filterDraft.collection_id || ''
  query.page = 1
  quickSearch.value = query.q
  filterDrawerVisible.value = false
  resetQueryIdentity()
  load()
}

function resetFilters() {
  query.q = ''
  query.type = ''
  query.status = ''
  query.collection_id = ''
  query.sort_by = ''
  query.sort_order = ''
  query.page = 1
  quickSearch.value = query.q
  syncFilterDraftFromQuery()
  resetQueryIdentity()
  load()
}

function setPage(page) {
  query.page = page
  resetQueryIdentity()
  load()
}

function setPageSize(size) {
  query.page_size = Number(size) || query.page_size
  query.page = 1
  resetQueryIdentity()
  load()
}

async function searchActors(keyword = '') {
  loadingActors.value = true
  try {
    const data = await getAdminActors({
      q: keyword,
      active: 1,
      page: 1,
      page_size: 20
    })
    const options = (data.items || []).map((item) => ({
      value: item.id,
      label: item.name
    }))
    const optionMap = new Map(actorOptions.value.map((item) => [item.value, item]))
    for (const item of options) {
      optionMap.set(item.value, item)
    }
    actorOptions.value = Array.from(optionMap.values())
  } finally {
    loadingActors.value = false
  }
}

async function searchFilterCollections(keyword = '') {
  const seq = ++filterCollectionsSeq
  loadingFilterCollections.value = true
  try {
    const data = await getAdminCollections({ q: keyword, page: 1, page_size: 50 })
    if (seq !== filterCollectionsSeq) return
    const selected = new Set([query.collection_id, filterDraft.collection_id])
    const options = new Map(filterCollectionOptions.value.filter((item) => selected.has(item.value)).map((item) => [item.value, item]))
    for (const item of data.items || []) {
      options.set(item.id, { value: item.id, label: item.name })
    }
    filterCollectionOptions.value = Array.from(options.values())
  } catch (error) {
    if (seq === filterCollectionsSeq) ElMessage.error(error?.message || '加载视频合集失败')
  } finally {
    if (seq === filterCollectionsSeq) loadingFilterCollections.value = false
  }
}

async function searchCollections(keyword = '') {
  loadingCollections.value = true
  try {
    const data = await getAdminCollections({
      q: keyword,
      active: 1,
      page: 1,
      page_size: 50
    })
    const options = (data.items || []).map((item) => ({
      value: item.id,
      label: item.name
    }))
    const optionMap = new Map(collectionOptions.value.map((item) => [item.value, item]))
    for (const item of options) {
      optionMap.set(item.value, item)
    }
    collectionOptions.value = Array.from(optionMap.values())
  } finally {
    loadingCollections.value = false
  }
}

async function searchImageCollections(keyword = '') {
  loadingImageCollections.value = true
  try {
    const data = await getAdminImageCollections({
      q: keyword,
      active: 1,
      page: 1,
      page_size: 50
    })
    const options = (data.items || []).map((item) => ({
      value: item.id,
      label: item.name
    }))
    const optionMap = new Map(imageCollectionOptions.value.map((item) => [item.value, item]))
    for (const item of options) {
      optionMap.set(item.value, item)
    }
    imageCollectionOptions.value = Array.from(optionMap.values())
  } finally {
    loadingImageCollections.value = false
  }
}

async function searchTags(keyword = '') {
  if (!keyword) {
    const data = await getAdminPopularVideoTags({ limit: 5 })
    return (data.items || [])
      .map((item) => String(item.tag || '').trim().toLowerCase())
      .filter((tag) => tag !== '')
  }

  const data = await getAdminVideoTags({ q: keyword, limit: 12 })
  return (data.items || [])
    .map((item) => String(item.tag || '').trim().toLowerCase())
    .filter((tag) => tag !== '')
}

const loadTagSuggestions = createRemoteSuggestionLoader({
  fetcher: searchTags,
  getOptions: () => filterRemoteOptionsByValues(tagOptions.value, detail.value?.tags),
  setOptions: (next) => {
    tagOptions.value = next
  },
  setLoading: (next) => {
    loadingTags.value = next
  },
  mergeOptions: mergeRemoteStringOptions
})

async function showDetail(row, tab = 'basic') {
  const requestToken = nextDetailRequestToken(detailRequestToken.value)
  detailRequestToken.value = requestToken
  handleDetailClose({ invalidateToken: false })
  resetDetailState({ invalidateToken: false })
  let data
  try {
    data = await getAdminVideoDetail(row.id)
  } catch (error) {
    if (detailRequestToken.value === requestToken) ElMessage.error(error?.message || '加载视频详情失败')
    return
  }
  if (isStaleDetailRequest(detailRequestToken.value, requestToken)) {
    return
  }
  detail.value = data
  detail.value.coverRevision = row.coverRevision
  detailTab.value = tab
  detail.value.actor_tokens = (detail.value.actors || []).map((actor) => actor.id)
  detail.value.collection_ids = (detail.value.collections || []).map((collection) => collection.id)
  detail.value.av_collection_ids = joinedAVCollectionIDs(data.av_collection_options)
  detail.value.image_collection_id = detail.value.image_collection?.id || ''
  detail.value.target_type = ''
  detail.value.auto_scrape = true
  mergeActorOptions(detail.value.actors || [])
  mergeCollectionOptions(detail.value.collections || [])
  if (detail.value.image_collection) {
    mergeImageCollectionOptions([detail.value.image_collection])
  }
  tagOptions.value = [...(detail.value.tags || [])]
  captureDetailSnapshot()
  detailVisible.value = true
  loadTagSuggestions('')
  const results = await Promise.allSettled([
    searchActors(''),
    searchCollections(''),
    searchImageCollections(''),
    supportsSubtitleManage(detail.value?.type) ? loadSubtitles(detail.value.id, requestToken) : Promise.resolve()
  ])
  if (isStaleDetailRequest(detailRequestToken.value, requestToken) || detail.value?.id !== row.id) {
    return
  }
  if (results.some(result => result.status === 'rejected')) ElMessage.warning('部分编辑选项加载失败')
}

function onDetailTabChange(tab) {
  if (tab !== 'playback') {
    previewPlayerRef.value?.pause()
  } else if (!detail.value?.cloud_only && !loadingPlayURL.value && canPreviewVideoStatus(detail.value?.status)
    && (!playURL.value || playExpiresAt.value * 1000 <= Date.now())) {
    refreshPlayURL()
  }
}

async function rotationCompleted() {
  const videoID = detail.value?.id
  if (!videoID) return
  const token = detailRequestToken.value
  const latest = await getAdminVideoDetail(videoID)
  if (!detailVisible.value || token !== detailRequestToken.value || detail.value?.id !== videoID) return
  // Keep unsaved form edits and the current playback session intact.
  for (const field of ['transcoded_file_size', 'transcoded_path', 'original_path', 'width', 'height', 'updated_at']) {
    detail.value[field] = latest[field]
  }
  const baseline = JSON.parse(detailSnapshot.value || '{}')
  if (baseline.id === videoID) {
    if ((detail.value.thumbnail_path || '') === (baseline.thumbnail_path || '')) detail.value.thumbnail_path = latest.thumbnail_path
    baseline.thumbnail_path = latest.thumbnail_path || ''
    detailSnapshot.value = JSON.stringify(baseline)
  }
  detail.value.metadata ||= {}
  for (const key of ['playback_path', 'codec', 'playback_codec', 'playback_compat', 'playback_file_revision', 'direction_rotation']) {
    if (latest.metadata?.[key] !== undefined) detail.value.metadata[key] = latest.metadata[key]
  }
  load().catch(() => {})
}

async function refreshPlayURL(expectedToken = detailRequestToken.value) {
  if (!detail.value?.id) {
    return
  }
  const videoID = detail.value.id
  handleDetailClose({ invalidateToken: false })
  if (!canPreviewVideoStatus(detail.value.status)) {
    return
  }
  loadingPlayURL.value = true
  try {
    const data = await getAdminVideoPlayURL(videoID)
    if (!detailVisible.value || isStaleDetailRequest(detailRequestToken.value, expectedToken) || detail.value?.id !== videoID) {
      return
    }
    playURL.value = data.signed_url || ''
    playExpiresAt.value = Number(data.expires_at || 0)
  } catch (error) {
    if (detailRequestToken.value === expectedToken) ElMessage.error(error?.message || '获取播放地址失败')
  } finally {
    if (detailRequestToken.value === expectedToken) loadingPlayURL.value = false
  }
}

function resetSubtitleState() {
  subtitleScanNote.value = ''
  subtitleItems.value = []
  subtitleForm.language_code = ''
  subtitleForm.label = ''
  subtitleForm.is_default = false
  subtitleUploadFileList.value = []
}

function resetDetailState({ invalidateToken = true } = {}) {
  if (invalidateToken) {
    detailRequestToken.value = nextDetailRequestToken(detailRequestToken.value)
  }
  detail.value = null
  actorUpdating.value = false
  loadingPlayURL.value = false
  capturingThumbnail.value = false
  detailTab.value = 'basic'
  playURL.value = ''
  playExpiresAt.value = 0
  resetSubtitleState()
}

function handleDetailClose({ invalidateToken = true } = {}) {
  if (invalidateToken) {
    detailRequestToken.value = nextDetailRequestToken(detailRequestToken.value)
  }
  teardownPreviewPlayer(previewPlayerRef.value)
  playURL.value = ''
  playExpiresAt.value = 0
}

function handleDetailClosed() {
  resetDetailState()
  captureDetailSnapshot()
}

async function requestDetailClose() {
  if (await confirmDetailClose()) {
    captureDetailSnapshot()
    detailVisible.value = false
  }
}

function handleDetailBeforeClose(done) {
  confirmDetailClose().then((confirmed) => {
    if (confirmed) {
      captureDetailSnapshot()
      done()
    }
  })
}

async function captureCurrentFrameThumbnail() {
  if (!detail.value?.id) {
    return
  }
  if (detail.value.status !== 'ready') {
    ElMessage.warning('当前视频未就绪，无法截帧')
    return
  }
  if (!playURL.value) {
    ElMessage.warning('请先刷新播放链接并加载视频')
    return
  }
  const player = previewPlayerRef.value
  if (!player) {
    ElMessage.warning('播放器未就绪，请稍后重试')
    return
  }
  const currentTime = Number(player.currentTime || 0)
  if (!Number.isFinite(currentTime) || currentTime < 0) {
    ElMessage.warning('无法读取当前播放时间')
    return
  }

  const target = detail.value
  const token = detailRequestToken.value
  capturingThumbnail.value = true
  try {
    const data = await captureAdminVideoThumbnail(target.id, { time_seconds: currentTime })
    target.thumbnail_path = data.thumbnail_path || target.thumbnail_path
    target.coverRevision = Date.now()
    syncPreviewCover(target)
    if (token !== detailRequestToken.value) return
    const baseline = JSON.parse(detailSnapshot.value || '{}')
    if (baseline.id === target.id) {
      baseline.thumbnail_path = target.thumbnail_path
      detailSnapshot.value = JSON.stringify(baseline)
    }
    const usedSeconds = Number(data?.captured_at_seconds)
    const displaySeconds = Number.isFinite(usedSeconds) ? usedSeconds : currentTime
    ElMessage.success(`已截取 ${displaySeconds.toFixed(2)} 秒画面并更新封面`)
  } catch (error) {
    ElMessage.error(error?.message || '截帧更新封面失败')
  } finally {
    if (token === detailRequestToken.value) capturingThumbnail.value = false
  }
}

async function doDelete(row) {
  const recycleIDs = await confirmVideoDelete([row])
  const recycle = recycleIDs.includes(row.id)
  const data = await deleteAdminVideo(row.id, recycle)
  if (recycle && !data?.cloud_recycled) {
    ElMessage.warning('视频已删除，未确认 115 文件是否已移入回收站，请核对')
  } else {
    ElMessage.success(recycle ? '视频已删除，关联的 115 云盘文件已移入回收站' : '删除成功')
  }
  const keep = preview.value ? selectedVideoIDs().filter(id => id !== row.id) : []
  await reloadAfterDeletion(1)
  if (keep.length && !rotationSnapshot.value) applySelectionByIDs(keep)
}

function onSelectionChange(rows) {
  if (selectionSyncing.value) {
    selectedRows.value = Array.isArray(rows) ? rows : []
    return
  }
  selectedRows.value = Array.isArray(rows) ? rows : []
  if (selectedRows.value.length === 0) {
    selectionAnchorIndex.value = -1
  }
}

function clearSelection() {
  selectedRows.value = []
  selectionAnchorIndex.value = -1
  tableRef.value?.clearSelection?.()
}

function rotationFilterKey() {
  return JSON.stringify([String(query.q || '').trim(), query.type, query.status, query.collection_id])
}

async function selectRotationFilterResults() {
  const seq = ++rotationSelectionRequest
  rotationSelectionFilter = rotationFilterKey()
  rotationSnapshotLoading.value = true
  try {
    const data = await getRotationSelection({ ...query })
    if (seq !== rotationSelectionRequest) return
    const members = new Set(data.video_ids || [])
    if (members.size === 0) {
      ElMessage.info('当前筛选没有可选择的视频')
      return
    }
    rotationSnapshot.value = { members, selected: new Set(members) }
    syncRotationPageSelection()
  } catch (error) {
    if (seq === rotationSelectionRequest) ElMessage.error(error?.message || '获取筛选结果失败')
  } finally {
    if (seq === rotationSelectionRequest) rotationSnapshotLoading.value = false
  }
}

function clearRotationSnapshot() {
  rotationSelectionRequest++
  rotationSelectionFilter = ''
  rotationSnapshotLoading.value = false
  rotationSnapshot.value = null
  clearSelection()
}

function rotationRowSelectable(row) {
  return !rotationSnapshot.value || rotationSnapshot.value.members.has(row.id)
}

function syncRotationPageSelection() {
  const { selected } = rotationSnapshot.value
  applySelectionByIDs(list.value.filter((row) => selected.has(row.id)).map((row) => row.id))
}

function recordRotationPageSelection(rows) {
  const snapshot = rotationSnapshot.value
  if (!snapshot) return
  const pageSelected = new Set(rows.map((row) => row.id))
  for (const row of list.value) {
    if (!snapshot.members.has(row.id)) continue
    if (pageSelected.has(row.id)) snapshot.selected.add(row.id)
    else snapshot.selected.delete(row.id)
  }
}

function openBatchRotation() {
  const ids = rotationSnapshot.value ? Array.from(rotationSnapshot.value.selected) : selectedVideoIDs()
  rotationBatchPanel.value?.openSelection(ids)
}

function onBatchRotationSubmitted(origin) {
  if (origin === 'selection') clearRotationSnapshot()
}

function selectedVideoIDs() {
  return selectedRows.value
    .map((item) => String(item?.id || '').trim())
    .filter((item) => item !== '')
}

async function reloadAfterDeletion(deletedCount = 0) {
  const currentCount = list.value.length
  if (query.page > 1 && deletedCount > 0 && deletedCount >= currentCount) {
    query.page -= 1
  }
  await load()
}

async function doBatchDelete() {
  const videoIDs = selectedVideoIDs()
  if (videoIDs.length === 0 || deletingBatch.value || updatingBatch.value) {
    return
  }
  try {
    const recycleIDs = await confirmVideoDelete(selectedRows.value)
    deletingBatch.value = true
    const data = await batchDeleteAdminVideos({
      video_ids: videoIDs,
      ...(recycleIDs.length ? { recycle_cloud_video_ids: recycleIDs } : {})
    })
    ElMessage(batchDeleteFeedback(data, recycleIDs.length))
    await reloadAfterDeletion(Number(data?.success_count || 0))
  } catch (error) {
    if (error === 'cancel' || error === 'close') return
    ElMessage.error(error?.message || '批量删除失败')
  } finally {
    deletingBatch.value = false
  }
}

function onRowSelectionSelect(selection, row) {
  const rowID = String(row?.id || '').trim()
  if (!rowID) {
    return
  }
  const currentIndex = findRowIndexByID(rowID)
  const isSelected = Array.isArray(selection) && selection.some((item) => String(item?.id || '') === rowID)
  // 仅在当前页可见顺序内做 Shift 区间选择。
  if (shiftKeyPressed.value && selectionAnchorIndex.value >= 0 && currentIndex >= 0) {
    const start = Math.min(selectionAnchorIndex.value, currentIndex)
    const end = Math.max(selectionAnchorIndex.value, currentIndex)
    const selectedSet = selectedVideoIDSet()
    for (let index = start; index <= end; index += 1) {
      const targetID = String(list.value[index]?.id || '').trim()
      if (!targetID || !rotationRowSelectable(list.value[index])) continue
      if (isSelected) {
        selectedSet.add(targetID)
      } else {
        selectedSet.delete(targetID)
      }
    }
    recordRotationPageSelection(list.value.filter((item) => selectedSet.has(item.id)))
    applySelectionByIDs(Array.from(selectedSet), selectionAnchorIndex.value)
    return
  }
  recordRotationPageSelection(selection)
  selectionAnchorIndex.value = currentIndex
}

function onSelectionSelectAll(selection) {
  recordRotationPageSelection(selection)
  if (Array.isArray(selection) && selection.length > 0) {
    selectionAnchorIndex.value = 0
    selectedRows.value = selection
    return
  }
  selectionAnchorIndex.value = -1
  selectedRows.value = []
}

async function openBatchEditDrawer() {
  if (selectedRows.value.length === 0 || batchActionBusy.value) {
    return
  }
  resetBatchEditForm()
  if (!canBatchEditCollections.value) {
    batchEditForm.collection_enabled = false
    batchEditForm.collection_ids = []
  }
  captureBatchEditSnapshot()
  batchEditVisible.value = true
  const preloadResults = await Promise.allSettled([
    searchCollections(''),
    searchImageCollections('')
  ])
  const failedTargets = []
  if (preloadResults[0]?.status === 'rejected') {
    failedTargets.push('合集')
  }
  if (preloadResults[1]?.status === 'rejected') {
    failedTargets.push('图片图集')
  }
  if (failedTargets.length > 0) {
    ElMessage.warning(`${failedTargets.join('、')}选项加载失败，可稍后重试`)
  }
}

async function requestBatchEditClose() {
  if (await confirmBatchEditClose()) {
    batchEditVisible.value = false
  }
}

function handleBatchEditBeforeClose(done) {
  confirmBatchEditClose().then((confirmed) => {
    if (confirmed) {
      done()
    }
  })
}

async function saveBatchEdit() {
  const videoIDs = selectedVideoIDs()
  if (videoIDs.length === 0 || updatingBatch.value || deletingBatch.value) {
    return
  }
  const payload = { video_ids: videoIDs }
  let changedFieldCount = 0

  if (batchEditForm.title_enabled) {
    payload.update_title = true
    payload.title = batchEditForm.title
    changedFieldCount += 1
  }
  if (batchEditForm.image_collection_enabled) {
    payload.update_image_collection_id = true
    payload.image_collection_id = String(batchEditForm.image_collection_id || '').trim()
    changedFieldCount += 1
  }
  if (batchEditForm.collection_enabled) {
    if (!canBatchEditCollections.value) {
      ElMessage.warning('只有短视频支持批量修改所属合集')
      return
    }
    payload.update_collection_ids = true
    payload.collection_ids = normalizeCollectionSelection(batchEditForm.collection_ids)
    changedFieldCount += 1
  }
  if (batchEditForm.tags_enabled) {
    payload.update_tags = true
    payload.tags_mode = batchEditForm.tags_mode || 'replace'
    payload.tags = batchEditForm.tags || []
    changedFieldCount += 1
  }

  if (changedFieldCount === 0) {
    ElMessage.warning('请至少勾选一个要批量修改的字段')
    return
  }

  updatingBatch.value = true
  try {
    const data = await batchUpdateAdminVideos(payload)
    const successCount = Number(data?.success_count || 0)
    const failureCount = Number(data?.failure_count || 0)
    if (failureCount > 0) {
      const failures = Array.isArray(data?.results) ? data.results.filter((item) => !item?.updated) : []
      const summary = failures.slice(0, 3).map((item) => item?.message || item?.video_id || '未知错误').join('；')
      ElMessage.warning(`批量修改完成，成功 ${successCount} 条，失败 ${failureCount} 条${summary ? `：${summary}` : ''}`)
    } else {
      ElMessage.success(`已批量更新 ${successCount} 条视频`)
    }
    captureBatchEditSnapshot()
    batchEditVisible.value = false
    await load()
  } catch (error) {
    ElMessage.error(error?.message || '批量修改失败')
  } finally {
    updatingBatch.value = false
  }
}

async function doRetranscode(row) {
  await confirmAction(`将重新读取「${row.title || row.id}」的本地文件。转码期间可能暂时无法播放。`, '重新转码', '确认转码', false)
  await retranscodeVideo(row.id)
  ElMessage.success('已加入转码队列')
  await load()
}

const estimatingVideo = ref('')
async function requestOptimization(row) {
  if (estimatingVideo.value) return
  const { id, title } = row
  estimatingVideo.value = id
  try {
    const estimate = await previewStorage(id)
    await ElMessageBox.confirm(storageMessage(estimate), `优化「${title || '长视频'}」`, {
      confirmButtonText: '试压并按条件替换', cancelButtonText: '取消', type: 'warning'
    })
    await optimizeStorage(id, estimate.revision)
    ElMessage.success('已加入后台队列，可在任务监控查看结果')
  } catch (error) {
    if (error !== 'cancel' && error !== 'close') ElMessage.warning(error?.message || '空间优化失败')
  } finally {
    estimatingVideo.value = ''
  }
}

function handleVideoRowAction(command, row) {
  if (command === 'storage') {
    requestOptimization(row)
    return true
  }
  if (command === 'retranscode') {
    doRetranscode(row).catch((error) => {
      if (error === 'cancel' || error === 'close') return
      ElMessage.error(error?.message || '重新转码失败')
    })
    return true
  }
  if (command === 'delete') {
    doDelete(row).catch((error) => {
      if (error === 'cancel' || error === 'close') return
      ElMessage.error(error?.message || '删除失败')
    })
    return true
  }
  return false
}

async function saveDetail() {
  if (!detail.value?.id || actorUpdating.value || savingDetail.value) return
  const video = detail.value
  const payload = {
    title: detail.value.title,
    description: detail.value.description,
    thumbnail: detail.value.thumbnail_path,
    tags: detail.value.tags || [],
    metadata: detail.value.metadata || {},
    image_collection_id: String(detail.value.image_collection_id || '').trim()
  }
  if (video.type !== 'av' || actorsChanged(video.actor_tokens, video.actors || [])) {
    const { actorIDs, actorNames } = splitActorSelection(video.actor_tokens)
    Object.assign(payload, { actor_ids: actorIDs, actor_names: actorNames })
  }
  let enqueueAutoScrape = false
  if (video.type === 'av') {
    const changes = avCollectionChanges(video.av_collection_options, video.av_collection_ids)
    if (changes) payload.av_collection_changes = changes
  }
  if (detail.value.type === 'short') {
    payload.collection_ids = normalizeCollectionSelection(detail.value.collection_ids)
    const targetType = normalizeVideoType(detail.value.target_type)
    if (targetType === 'movie' || targetType === 'av') {
      payload.type = targetType
      payload.auto_scrape = detail.value.auto_scrape !== false
      payload.collection_ids = []
      enqueueAutoScrape = payload.auto_scrape === true
    }
  }
  const manualStatusValue = getManualVideoStatusValue(detail.value.status)
  if (manualStatusValue) {
    payload.status = manualStatusValue
  }
  savingDetail.value = true
  try {
    await updateAdminVideo(video.id, payload)
  } catch (error) {
    if (detail.value === video) ElMessage.error(error?.message || '保存视频信息失败')
    return
  } finally {
    savingDetail.value = false
  }
  if (detail.value !== video) return
  ElMessage.success(enqueueAutoScrape ? '保存成功，已加入自动刮削队列' : '保存成功')
  captureDetailSnapshot()
  detailVisible.value = false
  await load()
}

async function refreshAVSubtitleRows() {
  if (detailVisible.value && detail.value?.type === 'av') await loadSubtitles(detail.value.id)
  else await load()
}

async function loadSubtitles(videoID = detail.value?.id, expectedToken = detailRequestToken.value) {
  if (!videoID || !supportsSubtitleManage(detail.value?.type)) {
    subtitleItems.value = []
    return
  }
  subtitleLoading.value = true
  try {
    const data = await getAdminVideoSubtitles(videoID)
    if (!detailVisible.value || isStaleDetailRequest(detailRequestToken.value, expectedToken) || detail.value?.id !== videoID) {
      return
    }
    subtitleItems.value = data.items || []
    subtitleScanNote.value = data.scan_note || ''
    const row = list.value.find(item => item.id === videoID)
    if (row && data.subtitles) row.subtitles = data.subtitles
  } finally {
    if (!isStaleDetailRequest(detailRequestToken.value, expectedToken)) {
      subtitleLoading.value = false
    }
  }
}

async function uploadSubtitle() {
  if (!detail.value?.id || subtitleUploading.value) {
    return
  }
  if (subtitleUploadFileList.value.length === 0) {
    ElMessage.warning('请先选择字幕文件')
    return
  }
  const file = subtitleUploadFileList.value[0]?.raw
  if (!file) {
    ElMessage.warning('字幕文件读取失败')
    return
  }
  const formData = new FormData()
  formData.append('file', file)
  if (subtitleForm.language_code?.trim()) {
    formData.append('language_code', subtitleForm.language_code.trim())
  }
  if (subtitleForm.label?.trim()) {
    formData.append('label', subtitleForm.label.trim())
  }
  formData.append('is_default', subtitleForm.is_default ? 'true' : 'false')
  subtitleUploading.value = true
  try {
    await uploadAdminVideoSubtitle(detail.value.id, formData)
    ElMessage.success('字幕上传成功')
    subtitleUploadRef.value?.clearFiles()
    subtitleUploadFileList.value = []
    subtitleForm.language_code = ''
    subtitleForm.label = ''
    subtitleForm.is_default = false
    await loadSubtitles(detail.value.id)
  } catch (error) {
    ElMessage.error(error?.message || '字幕上传失败')
  } finally {
    subtitleUploading.value = false
  }
}

async function rescanSubtitles() {
  if (!detail.value?.id) {
    return
  }
  subtitleLoading.value = true
  try {
    await rescanAdminVideoSubtitles(detail.value.id)
    ElMessage.success('内嵌字幕重扫完成')
    await loadSubtitles(detail.value.id)
  } catch (error) {
    ElMessage.error(error?.message || '内嵌字幕重扫失败')
  } finally {
    subtitleLoading.value = false
  }
}

function subtitleDefaultLabel(item) {
  if (item?.is_default) {
    return '默认'
  }
  return item?.source_type === 'embedded' ? '媒体候选' : '-'
}

async function toggleSubtitleDefault(row) {
  if (!detail.value?.id || row?.source_type !== 'uploaded') {
    return
  }
  try {
    await updateAdminVideoSubtitle(detail.value.id, row.id, {
      language_code: row.language_code || '',
      label: row.label || '',
      sort_order: Number(row.sort_order || 0),
      is_default: !row.is_default
    })
    ElMessage.success(!row.is_default ? '已设为默认字幕' : '已取消默认字幕')
    await loadSubtitles(detail.value.id)
  } catch (error) {
    ElMessage.error(error?.message || '默认字幕更新失败')
  }
}

async function removeSubtitle(row) {
  if (!detail.value?.id || row?.source_type !== 'uploaded') {
    return
  }
  const videoID = detail.value.id
  try {
    await confirmAction(`删除当前视频的上传字幕「${row.label || row.language_code || row.id}」？字幕文件无法恢复，视频会保留。`, '删除字幕')
    await deleteAdminVideoSubtitle(videoID, row.id)
    ElMessage.success('字幕已删除')
    if (detail.value?.id === videoID) await loadSubtitles(videoID)
  } catch (error) {
    if (error !== 'cancel' && error !== 'close') ElMessage.error(error?.message || '删除字幕失败')
  }
}

onMounted(() => {
  try {
    gridMode.value = fromOverview || localStorage.getItem('admin-video-grid') !== '0'
    hoverPreview.value = localStorage.getItem('admin-video-hover') === '1'
  } catch { /* 禁用存储时使用默认网格 */ }
  if (typeof ResizeObserver === 'function') {
    pageObserver = new ResizeObserver(([entry]) => {
      videoPageWidth.value = entry.contentRect.width
    })
    pageObserver.observe(videoPageRef.value)
  }
  window.addEventListener('resize', updateViewportWidth)
  window.addEventListener('keydown', updateShiftKeyState)
  window.addEventListener('keyup', updateShiftKeyState)
  window.addEventListener('blur', updateShiftKeyFromBlur)
  load()
})
onBeforeUnmount(() => {
  pageObserver?.disconnect()
  rotationSelectionRequest++
  window.removeEventListener('resize', updateViewportWidth)
  window.removeEventListener('keydown', updateShiftKeyState)
  window.removeEventListener('keyup', updateShiftKeyState)
  window.removeEventListener('blur', updateShiftKeyFromBlur)
  handleDetailClose()
  resetDetailState()
  batchEditVisible.value = false
})
</script>

<template>
  <Layout>
    <template #inspector>
      <StudioInspector v-if="inspectedMovie && (gridMode || focusedMovie)" title="影片详情" :automatic="!focusedMovie" @close="closeInspector">
        <VideoInspectorContent :row="inspectedMovie" @preview="openPreview(inspectedMovie)"
          @subtitles="showDetail(inspectedMovie, 'subtitles')" />
        <template #actions>
          <el-button :icon="EditPen" @click="showDetail(inspectedMovie)">编辑资料</el-button>
          <el-button v-if="inspectedMovie.status === 'ready' && supportsSubtitleManage(inspectedMovie.type)"
            @click="showDetail(inspectedMovie, 'subtitles')">管理字幕</el-button>
        </template>
      </StudioInspector>
    </template>
    <template #header-actions>
      <div class="video-header-actions">
        <el-popover trigger="click" placement="bottom-end" :width="240">
          <template #reference><el-button plain>管理</el-button></template>
          <div class="video-add-options">
            <AVJobs :ids="selectedRows.map(row=>row.id)" />
        <el-button plain @click="rotationBatchPanel?.openRecent()">最近旋转批次</el-button>
        <el-popover v-if="!gridMode" trigger="click" :width="240" :persistent="false" popper-class="video-column-settings-popper">
          <template #reference>
            <el-button :icon="Setting" aria-label="列设置" title="列设置">
              <span class="video-column-settings-label">列设置</span>
            </el-button>
          </template>
          <el-checkbox-group :model-value="columnVisibility" class="column-settings" @update:model-value="onColumnVisibilityChange">
            <el-checkbox
              v-for="column in ALL_COLUMNS"
              :key="column.key"
              :value="column.key"
              :disabled="column.required"
            >
              {{ column.label }}
            </el-checkbox>
          </el-checkbox-group>
        </el-popover>
          </div>
        </el-popover>
        <el-popover trigger="click" placement="bottom-end" :width="200">
          <template #reference><el-button type="primary" :icon="Plus">添加影片</el-button></template>
          <div class="video-add-options">
            <RouterLink v-slot="{ href, navigate }" to="/upload" custom>
              <el-button tag="a" type="primary" :href="href" @click="navigate">上传视频</el-button>
            </RouterLink>
            <el-button plain @click="cloudPicker.open()">从 115 网盘选择</el-button>
            <el-button plain @click="magnetDialog.open()">磁力链下载</el-button>
          </div>
        </el-popover>
      </div>
    </template>

    <CloudPicker ref="cloudPicker" @completed="load()"
      @short-submitted="batchId => router.push({ path: '/cloud-downloads', query: { ingest_batch_id: batchId || undefined } })" />
    <DriveMagnetDialog ref="magnetDialog" @batch="magnetBatch.open($event)" />
    <MagnetBatchDialog ref="magnetBatch" @changed="load()" />
    <div class="page-shell video-list-page" data-density="compact" ref="videoPageRef">
      <div class="library-toolbar" :class="{ expanded: toolbarOpen, selecting: selectedRows.length || rotationSnapshot }">
        <SavedViewTabs class="library-views"
          :items="availableViews"
          :active-id="activeViewId"
          :editable-source-id="editableSourceId"
          @select="selectVideoView"
          @save="saveView"
          @update="updateView"
          @rename="renameView"
          @remove="removeVideoView"
        />
        <Toolbar dense>
          <template #filters>
            <el-input
              v-model="quickSearch"
              class="quick-search" maxlength="200" aria-keyshortcuts="/" enterkeyhint="search"
              aria-label="视频标题或标签搜索"
              placeholder="标题/标签搜索"
              clearable
              :prefix-icon="Search"
              @keyup.enter="applyFilters"
              @clear="applyFilters"
            />
            <el-button class="mobile-options" :aria-expanded="toolbarOpen" @click="toolbarOpen = !toolbarOpen">
              {{ toolbarOpen ? '收起' : '筛选' + (hasActiveFilters || sortMode !== 'default' ? ' · 已用' : '') }}
            </el-button>
            <el-button class="advanced" plain @click="openFilterDrawer">更多筛选</el-button>
            <el-select class="advanced" v-model="sortMode" aria-label="视频列表排序" style="width: 176px" @change="applySort">
              <el-option label="默认排序" value="default" />
              <el-option label="长视频大文件优先" value="storage" />
              <el-option label="时长从短到长" value="duration_asc" />
              <el-option label="时长从长到短" value="duration_desc" />
            </el-select>
          </template>
          <template #actions>
            <AVSubtitleJobs v-if="query.type === 'av' || selectedAVs(list).length || selectedAVs(selectedRows).length"
              ref="avQueue" @completed="refreshAVSubtitleRows" />
            <el-button :icon="Refresh" title="清除筛选和排序，返回全部视频第一页" @click="resetFilters">重置</el-button>
            <el-button type="primary" :icon="Search" :loading="listLoading" @click="applyFilters">查询</el-button>
            <el-segmented :model-value="gridMode ? 'grid' : 'list'" aria-label="视频显示方式"
              :options="[{ label: '列表', value: 'list' }, { label: '网格', value: 'grid' }]"
              @change="setViewOption('grid', $event === 'grid')">
              <template #default="{ item }">
                <span class="mode-label"><el-icon><component :is="item.value === 'grid' ? Grid : List" /></el-icon>{{ item.label }}</span>
              </template>
            </el-segmented>
          </template>
        </Toolbar>

        <p v-if="sortMode === 'storage'" class="storage-hint">
          优先显示时长至少 30 分钟、主文件至少 1 GiB 且平均码率至少 4 Mbps 的视频。点“更多视频操作”中的“预估节省空间”可单条试压。
        </p>
        <div class="rotation-selection-actions">
          <el-checkbox v-if="gridMode && selectableRows.length" aria-label="全选本页视频"
            :model-value="selectedRows.length === selectableRows.length"
            :indeterminate="selectedRows.length > 0 && selectedRows.length < selectableRows.length"
            @change="checked => onSelectionSelectAll(checked ? [...selectableRows] : [])">本页</el-checkbox>
          <el-tag
            v-for="chip in activeFilterChips"
            :key="chip.key"
            :title="`${chip.label}：${chip.value}`"
            closable
            @close="removeFilter(chip.key)"
          >
            {{ chip.label }}：{{ chip.value }}
          </el-tag>
          <template v-if="rotationSnapshot">
            <span role="status">批量旋转已选 {{ rotationSnapshot.selected.size }} 项</span>
            <el-button type="primary" :disabled="!rotationSnapshot.selected.size || listLoading" @click="openBatchRotation">批量旋转</el-button>
            <el-button @click="clearRotationSnapshot">取消选择</el-button>
          </template>
          <el-button v-else-if="list.length" plain :disabled="listLoading || batchActionBusy" :loading="rotationSnapshotLoading" @click="selectRotationFilterResults">全选筛选结果</el-button>
          <div class="preview-options">
            <el-tooltip v-if="gridMode" content="方向键移动，回车查看详情，空格勾选，Esc 关闭详情，/ 搜索">
              <span tabindex="0" class="key-help">键盘操作 ⓘ</span>
            </el-tooltip>
            <el-switch :model-value="hoverPreview" active-text="悬停预览" aria-label="悬停预览"
              @change="setViewOption('hover', $event)" />
          </div>
        </div>
      </div>

      <el-alert v-if="listError" type="error" :closable="false" :title="listError">
        <template #default><el-button link type="primary" @click="load">重试</el-button></template>
      </el-alert>

      <el-skeleton v-if="listLoading && list.length === 0" :rows="10" animated />

      <SectionCard v-else-if="!listError || list.length > 0" dense>
        <EmptyState
          v-if="list.length === 0"
          :title="hasActiveFilters ? '当前筛选无结果' : '暂无视频'"
          :description="hasActiveFilters ? '清除筛选后查看全部视频' : '上传视频后会显示在这里'"
        >
          <template v-if="hasActiveFilters" #action>
            <el-button @click="resetFilters">清除筛选</el-button>
          </template>
        </EmptyState>
        <section v-else-if="gridMode" class="video-grid" aria-label="视频网格" @keydown="moveInGrid">
          <article v-for="row in list" :key="row.id" class="grid-video" :class="{ 'is-selected': selectedIDs.has(row.id), 'is-focused': inspectedMovie?.id === row.id }">
            <VideoPreviewCover grid :row="row" @inspect="inspectVideo(row, $event)" :hover="hoverPreview && !preview && !row.cloud_only" @preview="openPreview(row)" />
            <el-checkbox class="grid-check" :model-value="selectedIDs.has(row.id)" :disabled="!rotationRowSelectable(row)"
              :aria-label="'选择视频：' + row.title" @change="selectGridRow(row)" />
            <div class="grid-copy">
              <button class="video-media-title" :title="row.title"
                @click="inspectVideo(row, $event)">{{ row.title || '未命名视频' }}</button>
              <div class="grid-meta">
                <StatusIndicator :label="statusLabel(row.status)" :tone="videoStatusTone(row.status)" />
                <span>{{ row.cloud_only ? '115 云端' : typeLabel(row.type) }}</span>
              </div>
              <el-popover trigger="click" placement="bottom-end" :width="224" :persistent="false">
                <template #reference>
                  <el-button class="grid-more" :icon="MoreFilled" text aria-label="更多视频操作" title="更多视频操作" />
                </template>
                <div class="grid-options">
                  <el-button text @click="inspectedID = row.id">影片详情</el-button>
                  <el-button text @click="showDetail(row)">编辑资料</el-button>
                  <SubtitleBadges v-if="row.status === 'ready' && supportsSubtitleManage(row.type)" :summary="row.subtitles" :cloud="row.cloud_only" @click.stop="showDetail(row, 'subtitles')" />
                  <CloudActions v-if="row.cloud_only" :row="row" @changed="load" />
                  <el-button v-if="!row.cloud_only && row.status === 'ready' && row.duration_seconds >= 1800" text
                    :disabled="!!estimatingVideo" @click="handleVideoRowAction('storage', row)">预估节省空间</el-button>
                  <el-button v-if="!row.cloud_only && row.status !== 'cloud_pending'" text
                    @click="handleVideoRowAction('retranscode', row)">重新转码</el-button>
                  <el-button text type="danger" :icon="Delete" @click="handleVideoRowAction('delete', row)">删除</el-button>
                </div>
              </el-popover>
            </div>
          </article>
        </section>
        <div v-else class="table-wrap has-media-rows">
          <el-table
            ref="tableRef"
            :data="list"
            row-key="id"
            border
            @selection-change="onSelectionChange"
            @select="onRowSelectionSelect"
            @select-all="onSelectionSelectAll"
          >
            <el-table-column type="selection" width="44" :selectable="rotationRowSelectable" />
            <el-table-column v-if="isColumnVisible('title')" prop="title" label="视频" min-width="260">
              <template #default="{ row }">
                <div class="video-media-cell">
                  <VideoPreviewCover :row="row" @inspect="inspectVideo(row, $event)" :hover="hoverPreview && !preview && !row.cloud_only" @preview="openPreview(row)" />
                  <div class="video-media-copy">
                  <CloudActions v-if="row.cloud_only" :row="row" @changed="load" />
                    <button class="video-media-title"
                      :title="row.title || '未命名视频'" @click="inspectVideo(row, $event)">{{ row.title || '未命名视频' }}</button>
                    <span v-if="mediaMeta.get(row.id)" class="video-media-meta" :title="mediaMeta.get(row.id)">
                      {{ mediaMeta.get(row.id) }}
                    </span>
                    <SubtitleBadges v-if="row.status === 'ready' && supportsSubtitleManage(row.type)" :summary="row.subtitles" :cloud="row.cloud_only" @click.stop="showDetail(row, 'subtitles')" />
                  </div>
                </div>
              </template>
            </el-table-column>
            <el-table-column v-if="isColumnVisible('type')" prop="type" label="类型" width="88">
              <template #default="{ row }">
                {{ typeLabel(row.type) }}
              </template>
            </el-table-column>
            <el-table-column v-if="isColumnVisible('status')" prop="status" label="状态" width="104">
              <template #default="{ row }">
                <StatusIndicator :label="statusLabel(row.status)" :tone="videoStatusTone(row.status)" />
              </template>
            </el-table-column>
            <el-table-column v-if="isColumnVisible('duration')" prop="duration_seconds" label="时长" width="96" show-overflow-tooltip>
              <template #default="{ row }">{{ formatVideoDuration(row.duration_seconds) }}</template>
            </el-table-column>
            <el-table-column v-if="isColumnVisible('size')" label="大小" width="100" show-overflow-tooltip>
              <template #default="{ row }">{{ formatFileSize(row.file_size) }}</template>
            </el-table-column>
            <el-table-column v-if="isColumnVisible('upload_user')" prop="upload_user" label="上传用户" width="112" show-overflow-tooltip />
            <el-table-column v-if="isColumnVisible('created_at')" label="上传时间" width="176">
              <template #default="{ row }">{{ formatDateTime(row.created_at) }}</template>
            </el-table-column>
            <el-table-column v-if="isColumnVisible('operations')" label="操作" :width="isColumnVisible('title') ? 108 : 136" fixed="right">
              <template #default="{ row }">
                <div class="video-row-actions">
                  <el-button v-if="!isColumnVisible('title')" link :icon="VideoPlay" aria-label="播放预览"
                    :disabled="!canPreviewVideoStatus(row.status)" @click="openPreview(row)" />
                  <el-button link type="primary" @click="showDetail(row)">编辑</el-button>
                  <el-dropdown
                    trigger="click"
                    popper-class="video-row-actions-popper"
                    @command="(command) => handleVideoRowAction(command, row)"
                  >
                    <el-button :icon="MoreFilled" circle aria-label="更多视频操作" title="更多视频操作" />
                    <template #dropdown>
                      <el-dropdown-menu>
                        <el-dropdown-item v-if="!row.cloud_only && row.status === 'ready' && row.duration_seconds >= 1800" command="storage" :disabled="!!estimatingVideo">预估节省空间</el-dropdown-item>
                        <el-dropdown-item v-if="!row.cloud_only && row.status !== 'cloud_pending'" command="retranscode">重新转码</el-dropdown-item>
                        <el-dropdown-item command="delete" class="danger-menu-item" :icon="Delete" divided>删除</el-dropdown-item>
                      </el-dropdown-menu>
                    </template>
                  </el-dropdown>
                </div>
              </template>
            </el-table-column>
          </el-table>
        </div>

        <div class="toolbar-row video-list-pagination-row">
          <el-button
            :icon="Refresh"
            :loading="listLoading"
            aria-label="刷新视频列表"
            title="刷新视频列表"
            @click="load"
          >
            刷新
          </el-button>
          <AdminTablePagination
            :current-page="query.page"
            :page-size="query.page_size"
            layout="total, prev, pager, next"
            :total="total"
            @current-change="setPage"
            @size-change="setPageSize"
          />
        </div>
      </SectionCard>

      <template v-if="!rotationSnapshot">
        <BulkActionBar :count="selectedRows.length" :actions="bulkActions" />
      </template>
    </div>

    <CloudPlayer v-if="cloudPreview" :path="cloudPreview.path" :video-id="cloudPreview.id" @cover="syncCloudCover" @close="cloudPreview = null" />
    <VideoQuickPreview v-if="preview" :start="preview.start" :filters="preview.filters"
      :remove="doDelete" @cover="syncPreviewCover" @close="closePreview" />

    <VideoRotationBatchPanel ref="rotationBatchPanel" @submitted="onBatchRotationSubmitted" />

    <el-drawer
      v-model="batchEditVisible"
      data-density="form"
      title="批量编辑"
      direction="rtl"
      size="min(100vw, 560px)"
      destroy-on-close
      :close-on-click-modal="!updatingBatch"
      :close-on-press-escape="!updatingBatch"
      :show-close="false"
      :before-close="handleBatchEditBeforeClose"
      @closed="handleBatchEditClosed"
    >
      <template #header="{ close, titleId, titleClass }">
        <AdminDrawerHeader title="批量编辑" :title-id="titleId" :title-class="titleClass" :close="close" />
      </template>
      <el-form label-width="108px" class="detail-drawer-form">
        <SectionCard dense>
          <template #title>应用范围</template>
          <el-form-item label="已选视频">
            <el-tag type="info">共 {{ selectedRows.length }} 项</el-tag>
          </el-form-item>
        </SectionCard>

        <SectionCard dense>
          <template #title>批量字段</template>
          <el-form-item>
            <el-checkbox v-model="batchEditForm.title_enabled">标题</el-checkbox>
            <el-input v-model="batchEditForm.title" :disabled="!batchEditForm.title_enabled" placeholder="统一覆盖为同一个标题" />
          </el-form-item>
          <el-form-item>
            <el-checkbox v-model="batchEditForm.image_collection_enabled">图片图集</el-checkbox>
            <el-select
              v-model="batchEditForm.image_collection_id"
              :disabled="!batchEditForm.image_collection_enabled"
              filterable
              remote
              reserve-keyword
              clearable
              :remote-method="searchImageCollections"
              :loading="loadingImageCollections"
              placeholder="统一覆盖为同一个图片图集"
              style="width: 100%"
            >
              <el-option
                v-for="collection in imageCollectionOptions"
                :key="collection.value"
                :label="collection.label"
                :value="collection.value"
              />
            </el-select>
          </el-form-item>
          <el-form-item>
            <el-checkbox v-model="batchEditForm.collection_enabled" :disabled="!canBatchEditCollections">所属合集</el-checkbox>
            <el-select
              v-model="batchEditForm.collection_ids"
              :disabled="!batchEditForm.collection_enabled || !canBatchEditCollections"
              multiple
              filterable
              remote
              reserve-keyword
              clearable
              collapse-tags
              collapse-tags-tooltip
              :remote-method="searchCollections"
              :loading="loadingCollections"
              placeholder="统一覆盖为同一个合集组合"
              style="width: 100%"
            >
              <el-option
                v-for="collection in collectionOptions"
                :key="collection.value"
                :label="collection.label"
                :value="collection.value"
              />
            </el-select>
          </el-form-item>
          <el-alert
            v-if="!canBatchEditCollections"
            type="info"
            :closable="false"
            title="当前选择包含非短视频，所属合集只对短视频可用。"
          />
          <el-form-item>
            <el-checkbox v-model="batchEditForm.tags_enabled">标签</el-checkbox>
            <div class="batch-tags-mode">
              <el-radio-group v-model="batchEditForm.tags_mode" :disabled="!batchEditForm.tags_enabled">
                <el-radio-button value="replace">统一覆盖</el-radio-button>
                <el-radio-button value="append">追加</el-radio-button>
                <el-radio-button value="remove">移除</el-radio-button>
              </el-radio-group>
              <el-select
                v-model="batchEditForm.tags"
                :disabled="!batchEditForm.tags_enabled"
                multiple
                filterable
                allow-create
                default-first-option
                clearable
                collapse-tags
                collapse-tags-tooltip
                placeholder="输入或选择标签"
                style="width: 100%"
              />
            </div>
          </el-form-item>
        </SectionCard>
      </el-form>

      <template #footer>
        <el-button @click="requestBatchEditClose">取消</el-button>
        <el-button type="primary" :loading="updatingBatch" @click="saveBatchEdit">保存批量修改</el-button>
      </template>
    </el-drawer>

    <el-drawer
      v-model="detailVisible"
      data-density="form"
      title="视频详情"
      direction="rtl"
      size="min(100vw, 560px)"
      destroy-on-close
      :show-close="false"
      :before-close="handleDetailBeforeClose"
      @close="handleDetailClose"
      @closed="handleDetailClosed"
    >
      <template #header="{ close, titleId, titleClass }">
        <AdminDrawerHeader title="视频详情" :title-id="titleId" :title-class="titleClass" :close="close" />
      </template>
      <div v-if="detail" class="detail-hero">
        <el-image
          v-if="getVideoThumbnailURL(detail)"
          :src="getVideoThumbnailURL(detail)"
          :alt="`${detail.title || detail.id} 封面`"
          :preview-src-list="[getVideoThumbnailURL(detail)]"
          fit="cover"
          preview-teleported
          class="detail-hero__cover"
        >
          <template #error>
            <div class="detail-hero__placeholder">暂无封面</div>
          </template>
        </el-image>
        <div v-else class="detail-hero__placeholder">暂无封面</div>
        <div class="detail-hero__copy">
          <h2 class="detail-hero__title">{{ detail.title || '未命名视频' }}</h2>
          <div class="detail-hero__meta">
            <StatusIndicator :label="statusLabel(detail.status)" :tone="videoStatusTone(detail.status)" />
            <span>{{ typeLabel(detail.type) }}</span>
            <span class="tabular-num">{{ formatVideoDuration(detail.duration_seconds) }}</span>
            <span class="tabular-num">{{ formatFileSize(detail.file_size) }}</span>
          </div>
        </div>
      </div>

      <el-form v-if="detail" label-width="90px" class="detail-drawer-form">
        <el-tabs v-model="detailTab" class="detail-tabs" @tab-change="onDetailTabChange">
        <el-tab-pane label="基本信息" name="basic">
        <SectionCard dense>
        <el-form-item v-if="detail.type === 'av' && detail.status === 'av_scrape_pending'" label="待确认">
          <div class="scrape-pending-panel">
            <el-alert
              type="warning"
              :closable="false"
              title="欧美 AV 已完成自动刮削，确认候选或弃刮后才会开始转码。"
            />
            <div class="scrape-pending-actions">
              <el-button type="primary" plain @click="openAVManualScrape">去确认候选</el-button>
              <el-button type="danger" plain @click="skipAVScrape">弃刮并转码</el-button>
            </div>
            <el-descriptions :column="1" border size="small">
              <el-descriptions-item label="候选数量">
                {{ avScrapePendingState().candidates.length }}
              </el-descriptions-item>
              <el-descriptions-item label="hash">
                {{ avScrapePendingState().attempt.os_hash || '-' }}
              </el-descriptions-item>
              <el-descriptions-item label="错误信息">
                {{ avScrapePendingState().attempt.error || '-' }}
              </el-descriptions-item>
            </el-descriptions>
            <div v-if="avScrapePendingState().candidates.length > 0" class="scrape-pending-candidates">
              <div class="scrape-pending-candidates__title">自动候选</div>
              <div
                v-for="(candidate, index) in avScrapePendingState().candidates"
                :key="`${candidate.external_id || candidate.title}-${index}`"
                class="scrape-pending-candidate"
              >
                <span>{{ candidate.title || '-' }}</span>
                <span class="scrape-pending-candidate__meta">
                  {{ avMatchSourceLabel(candidate.match_source || candidate.metadata?.match_source) }} / {{ candidate.scrape_source || '-' }}
                </span>
              </div>
            </div>
            <el-alert
              v-else
              type="info"
              :closable="false"
              title="自动刮削未命中候选，请手动输入关键字重试或弃刮。"
            />
          </div>
        </el-form-item>
        <el-form-item label="状态">
          <div class="status-field">
            <el-select
              v-model="detail.status"
              placeholder="请选择状态"
              style="width: 100%"
              :disabled="!canManuallyEditVideoStatus(detail.status)"
            >
              <el-option
                v-for="item in detailStatusOptions(detail.status)"
                :key="item.value"
                :label="item.label"
                :value="item.value"
                :disabled="item.disabled === true"
              />
            </el-select>
            <div v-if="!canManuallyEditVideoStatus(detail.status)" class="status-field__hint">
              {{ statusEditHint(detail.status) }}
            </div>
            <el-button
              v-if="shouldShowStuckScrapeAction(detail.status, detail.type)"
              type="warning"
              plain
              size="small"
              class="status-field__stuck-action"
              @click="openStuckScrape"
            >
              <el-icon><MagicStick /></el-icon>
              去刮削
            </el-button>
            <div
              v-if="shouldShowStuckScrapeAction(detail.status, detail.type)"
              class="status-field__hint status-field__hint--stuck"
            >
              刮削未推进，可手动重新刮削推进状态。
            </div>
          </div>
        </el-form-item>
        <el-form-item label="标题"><el-input v-model="detail.title" /></el-form-item>
        <el-form-item label="描述"><el-input v-model="detail.description" type="textarea" :rows="4" /></el-form-item>
        <el-form-item label="封面"><el-input v-model="detail.thumbnail_path" /></el-form-item>
        <el-form-item label="标签">
          <el-select
            v-model="detail.tags"
            multiple
            filterable
            remote
            reserve-keyword
            :remote-method="loadTagSuggestions"
            :loading="loadingTags"
            allow-create
            default-first-option
            clearable
            placeholder="可新增标签"
            style="width: 100%"
          >
            <el-option v-for="tag in tagOptions" :key="tag" :label="tag" :value="tag" />
          </el-select>
        </el-form-item>
        <el-form-item label="演员">
          <el-select
            v-model="detail.actor_tokens"
            multiple
            filterable
            remote
            reserve-keyword
            allow-create
            default-first-option
            clearable
            :remote-method="searchActors"
            :loading="loadingActors"
            placeholder="可搜索演员，也可输入新演员姓名"
            style="width: 100%"
          >
            <el-option v-for="actor in actorOptions" :key="actor.value" :label="actor.label" :value="actor.value" />
          </el-select>
        </el-form-item>
        <el-form-item v-if="detail.type === 'av' && detail.av_collection_options" label="AV 合集">
          <el-select
            v-model="detail.av_collection_ids"
            multiple
            filterable
            clearable
            :disabled="savingDetail"
            placeholder="搜索并选择合集，可多选"
            no-data-text="暂无合集，请先在 AV 合集管理中创建"
            style="width: 100%"
          >
            <el-option
              v-for="collection in detail.av_collection_options"
              :key="collection.id"
              :label="collection.active ? collection.title : collection.title + '（已停用）'"
              :value="collection.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="图片图集">
          <el-select
            v-model="detail.image_collection_id"
            filterable
            remote
            reserve-keyword
            clearable
            :remote-method="searchImageCollections"
            :loading="loadingImageCollections"
            placeholder="可选，仅可关联一个图片图集"
            style="width: 100%"
          >
            <el-option
              v-for="collection in imageCollectionOptions"
              :key="collection.value"
              :label="collection.label"
              :value="collection.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item v-if="detail.type === 'short' && detail.status !== 'pending_delete'" label="改为类型">
          <el-select v-model="detail.target_type" clearable placeholder="保持短视频" style="width: 100%">
            <el-option label="保持短视频" value="" />
            <el-option v-for="item in retagTypeOptions" :key="item.value" :label="item.label" :value="item.value" />
          </el-select>
        </el-form-item>
        <el-form-item v-if="detail.status !== 'pending_delete' && isRetaggingShortVideo(detail)" label="自动刮削">
          <el-alert
            type="info"
            :closable="false"
            title="保存后将自动清空短视频合集，并在后台按标题自动刮削（默认选第一个候选）。"
          />
        </el-form-item>
          <el-form-item v-if="detail.type === 'short' && !isRetaggingShortVideo(detail)" label="所属合集">
          <el-select
            v-model="detail.collection_ids"
            multiple
            filterable
            remote
            reserve-keyword
            clearable
            collapse-tags
            collapse-tags-tooltip
            :remote-method="searchCollections"
            :loading="loadingCollections"
            placeholder="可选，可多选"
            style="width: 100%"
          >
            <el-option
              v-for="collection in collectionOptions"
              :key="collection.value"
              :label="collection.label"
              :value="collection.value"
            />
          </el-select>
        </el-form-item>
        </SectionCard>
        </el-tab-pane>

        <el-tab-pane v-if="detail.type==='av' && detail.status==='ready'" label="AV 资料" name="av-profile">
          <el-alert v-if="detail.metadata?.av_queue_error" title="自动刮削未能排队，请手动补抓" type="warning" />
          <AVProfile
            v-if="detailVisible"
            :key="detail.id"
            :id="detail.id"
            :saving="savingDetail"
            :basic-dirty="detailDirty"
            @manual-scrape="openAVManualScrape"
            @actors-updated="syncAVActors"
            @actor-updating="actorUpdating = $event"
          />
        </el-tab-pane>
        <el-tab-pane label="文件与播放" name="playback">
        <SectionCard dense>
          <el-form-item label="修正方向">
            <VideoRotationPanel v-if="detailVisible" :key="detail.id" :video="detail" @completed="rotationCompleted().catch(() => ElMessage.warning('修正已完成，请刷新详情查看文件信息'))" />
          </el-form-item>
          <el-form-item label="转码后大小">
            {{ formatFileSize(detail.transcoded_file_size) }}
          </el-form-item>
          <el-form-item v-if="detail.status === 'ready' && detail.duration_seconds >= 1800" label="空间优化">
            <el-button plain :loading="estimatingVideo === detail.id" :disabled="!!estimatingVideo" @click="requestOptimization(detail)">预估节省空间</el-button>
          </el-form-item>
          <el-form-item v-if="detail.metadata?.compression?.mode" label="最近转码">
            <CompressionResult :result="detail.metadata.compression" />
          </el-form-item>
          <el-form-item label="播放预览">
          <span v-if="detail.status === 'cloud_pending'">关联 115 播放源后可预览</span>
          <el-button v-else-if="detail.cloud_only" type="primary" plain @click="openPreview(detail)">预览 115 云端视频</el-button>
          <div v-else class="play-preview">
            <div class="play-actions">
              <el-button
                v-if="detail.type === 'av'"
                type="warning"
                plain
                size="small"
                @click="openAVManualScrape"
              >
                <el-icon><MagicStick /></el-icon>
                去 AV 手动刮削
              </el-button>
              <el-button
                v-if="detail.type === 'movie'"
                type="warning"
                plain
                size="small"
                @click="openMovieManualScrape"
              >
                <el-icon><MagicStick /></el-icon>
                电影手动刮削
              </el-button>
              <el-button
                type="primary"
                plain
                size="small"
                :loading="loadingPlayURL"
                :disabled="!canPreviewVideoStatus(detail.status)"
                @click="refreshPlayURL()"
              >
                刷新播放链接
              </el-button>
              <el-button
                type="success"
                plain
                size="small"
                :loading="capturingThumbnail"
                :disabled="detail.status !== 'ready' || !playURL"
                @click="captureCurrentFrameThumbnail"
              >
                设为封面（当前帧）
              </el-button>
              <span v-if="playExpiresAt > 0" class="play-expire">有效期至：{{ formatDateTime(playExpiresAt * 1000) }}</span>
            </div>

            <el-alert
              v-if="!canPreviewVideoStatus(detail.status)"
              type="warning"
              :closable="false"
              title="当前视频未就绪，只有“可播放”或“待删除”状态才可预览。"
            />

            <el-alert
              v-else-if="!playURL"
              type="info"
              :closable="false"
              title="点击“刷新播放链接”后可预览播放。"
            />

            <video
              ref="previewPlayerRef"
              v-else
              class="preview-player"
              :src="playURL"
              controls
              preload="metadata"
            />
          </div>
        </el-form-item>
        </SectionCard>
        </el-tab-pane>

        <el-tab-pane v-if="supportsSubtitleManage(detail.type)" label="字幕" name="subtitles">
        <SectionCard dense>
          <el-form-item v-if="supportsSubtitleManage(detail.type)" label="字幕管理">
          <div class="subtitle-panel">
            <AVSubtitleJobs v-if="detail.type === 'av' && detailVisible && detailTab === 'subtitles'"
              :key="'ai-' + detail.id" :video="detail" :subtitles="subtitleItems" :loading="subtitleLoading"
              @completed="loadSubtitles(detail.id)" />
            <CloudSubtitles v-if="detail.cloud_only" :key="detail.id" :video-id="detail.id" :scan-note="subtitleScanNote" @changed="loadSubtitles(detail.id)" />
            <div class="subtitle-panel__actions">
              <el-button
                type="primary"
                plain
                size="small"
                :loading="subtitleLoading"
                @click="loadSubtitles(detail.id)"
              >
                刷新字幕列表
              </el-button>
              <el-button
                v-if="!detail.cloud_only"
                plain
                size="small"
                :loading="subtitleLoading"
                @click="rescanSubtitles"
              >
                重扫内嵌字幕
              </el-button>
            </div>

            <div class="drawer-table-wrap">
            <el-table :data="subtitleItems" border size="small" v-loading="subtitleLoading">
              <el-table-column label="来源" width="100">
                <template #default="{ row }">
                  {{ subtitleOrigin(row) }}
                </template>
              </el-table-column>
              <el-table-column prop="language_code" label="语言" width="120" />
              <el-table-column prop="label" label="名称" min-width="180" />
              <el-table-column prop="format" label="格式" width="90" />
              <el-table-column label="默认" width="90">
                <template #default="{ row }">
                  {{ subtitleDefaultLabel(row) }}
                </template>
              </el-table-column>
              <el-table-column label="附加信息" min-width="160">
                <template #default="{ row }">
                  <span v-if="row.source_type === 'embedded'">索引 {{ row.embedded_index || '-' }}</span>
                  <span v-else>{{ Math.round(Number(row.file_size || 0) / 1024) }} KB</span>
                </template>
              </el-table-column>
              <el-table-column label="操作" width="180">
                <template #default="{ row }">
                  <el-button
                    v-if="row.source_type === 'uploaded'"
                    size="small"
                    type="primary"
                    plain
                    @click="toggleSubtitleDefault(row)"
                  >
                    {{ row.is_default ? '取消默认' : '设默认' }}
                  </el-button>
                  <el-button
                    v-if="row.source_type === 'uploaded'"
                    size="small"
                    type="danger"
                    plain
                    @click="removeSubtitle(row)"
                  >
                    删除
                  </el-button>
                </template>
              </el-table-column>
            </el-table>
            </div>

            <div class="subtitle-upload">
              <el-upload
                ref="subtitleUploadRef"
                v-model:file-list="subtitleUploadFileList"
                :auto-upload="false"
                :limit="1"
                :accept="subtitleUploadAccept"
              >
                <el-button size="small">选择字幕文件</el-button>
              </el-upload>
              <el-input
                v-model="subtitleForm.language_code"
                placeholder="语言代码，如 zh-CN / en"
                clearable
              />
              <el-input
                v-model="subtitleForm.label"
                placeholder="字幕名称，可选"
                clearable
              />
              <el-checkbox v-model="subtitleForm.is_default">设为默认字幕</el-checkbox>
              <el-button type="success" :loading="subtitleUploading" @click="uploadSubtitle">上传字幕</el-button>
            </div>
          </div>
        </el-form-item>
        </SectionCard>
        </el-tab-pane>
        </el-tabs>
      </el-form>

      <template #footer>
        <el-button @click="requestDetailClose">{{ detailTab === 'av-profile' ? '关闭' : '取消' }}</el-button>
        <el-button v-if="detailTab !== 'av-profile' || detailDirty" type="primary"
          :disabled="actorUpdating" :loading="savingDetail" @click="saveDetail">
          {{ detail?.type === 'av' ? '保存基本信息' : '保存' }}
        </el-button>
      </template>
    </el-drawer>

    <el-drawer
      v-model="filterDrawerVisible"
      data-density="form"
      title="更多筛选"
      direction="rtl"
      size="min(100vw, 560px)"
      :show-close="false"
      @closed="syncFilterDraftFromQuery"
    >
      <template #header="{ close, titleId, titleClass }">
        <AdminDrawerHeader title="更多筛选" :title-id="titleId" :title-class="titleClass" :close="close" />
      </template>
      <el-form label-width="88px">
        <el-form-item label="搜索">
          <el-input v-model="filterDraft.q" placeholder="标题/标签搜索" clearable />
        </el-form-item>
        <el-form-item label="类型">
          <el-select v-model="filterDraft.type" placeholder="类型" clearable style="width: 100%">
            <el-option label="短视频" value="short" />
            <el-option label="电影" value="movie" />
            <el-option label="AV" value="av" />
          </el-select>
        </el-form-item>
        <el-form-item label="视频合集">
          <el-select
            v-model="filterDraft.collection_id"
            aria-label="按视频合集筛选"
            filterable
            remote
            clearable
            reserve-keyword
            placeholder="搜索视频合集"
            style="width: 100%"
            :remote-method="searchFilterCollections"
            :loading="loadingFilterCollections"
          >
            <el-option
              v-for="collection in filterCollectionOptions"
              :key="collection.value"
              :label="collection.label"
              :value="collection.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="filterDraft.status" placeholder="状态" clearable style="width: 100%">
            <el-option label="待关联 115" value="cloud_pending" />
            <el-option label="已上传" value="uploaded" />
            <el-option label="刮削中" value="scraping" />
            <el-option label="欧美 AV 待确认" value="av_scrape_pending" />
            <el-option label="处理中" value="processing" />
            <el-option label="可播放" value="ready" />
            <el-option label="待删除" value="pending_delete" />
            <el-option label="失败" value="failed" />
          </el-select>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="resetFilters">重置</el-button>
        <el-button type="primary" @click="applyFilterDrawer">应用筛选</el-button>
      </template>
    </el-drawer>
  </Layout>
</template>

<style scoped>
.video-list-page {
  --gap-page: var(--space-3);
  padding-bottom: var(--space-1);
}

.rotation-selection-actions {
  display: flex;
  flex-wrap: wrap;
  white-space: nowrap;
  align-items: center;
  gap: var(--space-2);
}

.rotation-selection-actions :deep(.el-tag) {
  min-width: 0;
  max-width: 20rem;
}

.rotation-selection-actions :deep(.el-tag__content) {
  overflow: hidden;
  text-overflow: ellipsis;
}

.rotation-selection-actions :deep(.el-button) {
  flex: none;
}

.rotation-selection-actions :deep(.el-button + .el-button) {
  margin-left: 0;
}

#app .video-list-pagination-row {
  flex-wrap: wrap;
  margin-top: var(--space-3);
}

.video-list-pagination-row :deep(.admin-table-pagination) {
  flex: 1 1 auto;
  width: auto;
  min-width: min(100%, 300px);
}

.video-header-actions,
.video-row-actions {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: var(--space-1);
}

.video-header-actions {
  flex-wrap: nowrap;
  gap: var(--space-2);
}

.video-row-actions {
  justify-content: flex-end;
}

.quick-search {
  width: 240px;
}

.column-settings {
  display: grid;
  gap: var(--space-2);
}

.detail-drawer-form {
  display: grid;
  gap: var(--space-3);
}

/* 详情顶部摘要：封面、标题、状态与文件关键指标集中一处 */
.detail-hero {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: var(--space-4);
  padding-bottom: var(--space-4);
  margin-bottom: var(--space-3);
  border-bottom: 1px solid var(--line-soft);
}

.detail-hero__cover,
.detail-hero__placeholder {
  width: 96px;
  height: 54px;
  flex: 0 0 auto;
  border: 1px solid var(--line-soft);
  border-radius: var(--radius-md);
  background: var(--bg-surface-muted);
  overflow: hidden;
}

.detail-hero__placeholder {
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--text-muted);
  font-size: var(--text-caption);
  line-height: var(--leading-caption);
  border-style: dashed;
}

.detail-hero__copy {
  display: grid;
  min-width: 0;
  gap: var(--space-2);
}

.detail-hero__title {
  margin: 0;
  color: var(--text-primary);
  font-size: var(--text-h2);
  line-height: var(--leading-h2);
  font-weight: 600;
  overflow-wrap: anywhere;
}

.detail-hero__meta {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: var(--space-2);
  flex-wrap: wrap;
  color: var(--text-muted);
  font-size: var(--text-caption);
  line-height: var(--leading-caption);
}

/* 详情分区：标签栏吸顶在 Drawer 内容顶部，切换分区不卸载表单（el-tabs 默认保留已渲染面板） */
.detail-tabs :deep(.el-tabs__header) {
  position: sticky;
  top: calc(-1 * var(--space-5));
  z-index: 2;
  margin-bottom: var(--space-3);
  background: var(--bg-surface);
}

.detail-tabs :deep(.el-tabs__nav-wrap::after) {
  background: var(--line-soft);
}

.detail-tabs :deep(.el-tabs__item) {
  height: 36px;
  padding: 0 var(--space-3);
  font-size: var(--text-small);
}

.detail-tabs :deep(.el-tabs__item:first-child) {
  padding-left: 0;
}

/* 媒体单元：封面 + 标题 + 次要信息，压缩横向阅读距离 */
.video-media-cell {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: var(--space-3);
}

.video-media-copy {
  display: grid;
  min-width: 0;
  gap: 2px;
}

.preview-options, .mode-label, .grid-meta {
  display: flex;
  align-items: center;
  gap: var(--space-2);
}

.preview-options { margin-left: auto; flex: none; gap: var(--space-4); }
.mode-label { gap: var(--space-1); }
.video-add-options { display: grid; gap: var(--space-2); }
.video-add-options .el-button { width: 100%; margin: 0; text-decoration: none; }
.video-list-page :deep(.section-card:has(.video-grid)) { padding-inline: 0; background: transparent; border-color: transparent; }
.video-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, max(143px, (100% - 96px) / 7)), 1fr));
  gap: var(--space-4);
}

.grid-video {
  position: relative;
  min-width: 0;
  border-radius: var(--radius-sm);
}
@media (min-width: 64rem) {
  .grid-video.is-focused :deep(.video-cover-cell) { outline: 2px solid var(--line-focus); outline-offset: 2px; }
  .grid-video.is-focused .video-media-title { color: var(--primary-text); }
}
.grid-video:has(.video-cover-cell:not(.is-poster)) { grid-column: span 2; }
.video-list-page { container-type: inline-size; }
@container (max-width: 304px) {
  .grid-video:has(.video-cover-cell:not(.is-poster)) { grid-column: 1 / -1; }
}
@media (max-width: 420px) {
  .video-grid { grid-template-columns: repeat(2, minmax(0,1fr)); gap: 14px 10px; }
}
.storage-hint { margin: 0; font-size: 13px; line-height: 1.6; color: var(--el-text-color-secondary); }
.grid-video:hover .video-media-title { color: var(--primary-text); }
.grid-video.is-selected { background: var(--selection-bg); }
.grid-check {
  position: absolute;
  top: 6px;
  left: 6px;
  display: grid;
  place-items: center;
  width: 28px;
  height: 28px;
  margin: 0;
  border-radius: var(--radius-sm);
  background: var(--bg-surface);
}

.grid-copy { display: grid; grid-template-columns: minmax(0, 1fr) auto; padding: 8px 0; gap: 4px; }
.grid-copy .grid-more {
  grid-column: 2;
  grid-row: 1 / 3;
  align-self: start;
  padding: 0;
  width: 28px;
  height: 28px;
  min-height: 28px;
  color: var(--text-muted);
}
.grid-options { display: grid; grid-template-columns: minmax(0,1fr); gap: 4px; }
.grid-options .el-button { margin: 0; justify-content: start; padding: 0 10px; }
.grid-options :deep(.cloud-actions), .grid-options :deep(.subtitle-badges) { padding: 6px 10px; }
:global(.admin-compact .video-grid) { grid-template-columns: repeat(auto-fill, minmax(min(100%, max(124px, (100% - 96px) / 8)), 1fr)); }
.grid-meta { flex-wrap: wrap; gap: 3px 6px; color: var(--text-muted); font-size: var(--text-caption); white-space: nowrap; }
.grid-meta > span { min-width: 0; overflow: hidden; text-overflow: ellipsis; }


.video-media-title {
  min-width: 0;
  text-align: left;
  padding: 0;
  background: transparent;
  border: 0;
  overflow: hidden;
  color: var(--text-primary);
  font-size: var(--text-body);
  line-height: var(--leading-body);
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.video-media-title:enabled { cursor: pointer; }
.video-media-title:enabled:hover { color: var(--primary-text); }
.video-media-title:focus-visible { outline: 2px solid var(--line-focus); outline-offset: -2px; }

.video-media-meta {
  overflow: hidden;
  color: var(--text-muted);
  font-size: var(--text-caption);
  line-height: var(--leading-caption);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.status-field {
  width: 100%;
  display: grid;
  gap: var(--space-2);
}

.status-field__hint {
  color: var(--el-color-warning);
  font-size: var(--text-caption);
  line-height: var(--leading-small);
}

.status-field__stuck-action {
  justify-self: start;
}

.status-field__hint--stuck {
  color: var(--el-color-info);
}

.play-preview {
  width: 100%;
}

.scrape-pending-panel {
  width: 100%;
  display: grid;
  gap: var(--space-3);
}

.scrape-pending-actions {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.scrape-pending-candidates {
  display: grid;
  gap: var(--space-2);
}

.scrape-pending-candidates__title {
  color: var(--text-secondary);
  font-size: var(--text-small);
}

.scrape-pending-candidate {
  display: flex;
  justify-content: space-between;
  gap: var(--space-3);
  padding: var(--space-2) var(--space-3);
  border-radius: var(--radius-md);
  background: color-mix(in srgb, var(--warning) 12%, transparent);
  color: var(--text-primary);
}

.scrape-pending-candidate__meta {
  color: var(--text-muted);
  font-size: var(--text-caption);
}

.play-actions {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  margin-bottom: var(--space-3);
  flex-wrap: wrap;
}

.play-expire {
  color: var(--text-muted);
  font-size: var(--text-caption);
}

.preview-player {
  width: 100%;
  max-height: 360px;
  border-radius: var(--radius-lg);
  border: 1px solid var(--line-soft);
  background: var(--slate-950);
}

.subtitle-panel {
  width: 100%;
  display: grid;
  gap: var(--space-3);
}

.drawer-table-wrap {
  width: 100%;
  min-width: 0;
  overflow-x: auto;
}

.subtitle-panel__actions {
  display: flex;
  gap: var(--space-2);
  flex-wrap: wrap;
}

.subtitle-upload {
  display: grid;
  gap: var(--space-3);
  justify-items: start;
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  border: 1px solid var(--line-soft);
  background: var(--bg-surface-muted);
}

.subtitle-upload :deep(.el-input),
.subtitle-upload :deep(.el-upload) {
  width: 100%;
}

@media (max-width: 63.9375rem) {
  .video-header-actions :deep(.el-button) {
    min-height: 44px;
  }

  .video-row-actions :deep(.el-button) {
    min-width: 44px;
    min-height: 44px;
  }

  :global(.video-column-settings-popper .el-checkbox) {
    min-height: 44px;
  }

  :global(.video-row-actions-popper .el-dropdown-menu__item) {
    min-height: 44px;
  }

  .quick-search {
    width: 100%;
  }

  .scrape-pending-candidate {
    flex-wrap: wrap;
  }

  .scrape-pending-candidate > span {
    min-width: 0;
    overflow-wrap: anywhere;
  }
}

@media (max-width: 47.9375rem) {
  .video-column-settings-label { display: none; }
  .video-header-actions { flex-wrap: wrap; }
  .preview-options { max-width: 100%; flex-wrap: wrap; gap: 8px; }
  .grid-copy .grid-more { width: 38px; height: 38px; }
}

@media (max-width: 24rem) {
  .video-header-actions { display: contents; }
  .video-column-settings-label { display: inline; }
}

.library-toolbar { display:grid; grid-template-columns:minmax(0,1fr); gap:10px; }
.library-toolbar .rotation-selection-actions { padding:0; border:0; margin:0; background:none; }
.library-toolbar :deep(.admin-toolbar) { padding:0; background:none; border:0; }
.library-toolbar :deep(.admin-toolbar__actions) { flex-wrap:wrap; }
.library-toolbar .el-segmented { margin-left:4px; }
.library-toolbar .mobile-options { display: none; }
.key-help { font-size: var(--text-caption); color: var(--text-muted); cursor: help; }
.grid-video:focus-within { outline: 2px solid var(--line-focus); outline-offset: 3px; border-radius: var(--radius-sm); }
.grid-video { scroll-margin-top: calc(var(--admin-header-height) + 18px); }
@media (max-width: 47.9375rem) {
  .library-toolbar .mobile-options { display: inline-flex; }
  .library-toolbar:not(.expanded) :deep(.admin-toolbar__actions),
  .library-toolbar:not(.expanded) > :not(.admin-toolbar, .rotation-selection-actions),
  .library-toolbar:not(.expanded, .selecting) .rotation-selection-actions,
  .library-toolbar:not(.expanded) .advanced, .key-help { display: none; }
  .library-toolbar :deep(.admin-toolbar__filters) { display: flex; width: 100%; flex-wrap: wrap; }
  .library-toolbar .quick-search { width: auto; flex: 1 1 50%; min-width: 0; }
}
</style>
