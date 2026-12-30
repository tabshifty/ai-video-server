<script setup>
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { Back, Check, CircleCheck, Close, Delete, DocumentCopy, EditPen, FolderOpened, Picture, Plus, RefreshRight, UploadFilled, VideoCamera } from '@element-plus/icons-vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import AdminDrawerHeader from '../components/base/AdminDrawerHeader.vue'
import BulkActionBar from '../components/base/BulkActionBar.vue'
import EmptyState from '../components/base/EmptyState.vue'
import PageHeader from '../components/base/PageHeader.vue'
import SectionCard from '../components/base/SectionCard.vue'
import { formatAdminDateTime } from '../utils/dateTime'
import {
  assignAdminArchiveImportGroupFiles,
  batchUpdateAdminArchiveImportFiles,
  createAdminCollection,
  createAdminArchiveImportGroup,
  createAdminImageCollection,
  deleteAdminArchiveImportBatch,
  deleteAdminArchiveImportGroup,
  expandAdminArchiveImportNestedArchives,
  getAdminArchiveImportBatches,
  getAdminArchiveImportBatchDetail,
  getAdminArchiveImportFileImages,
  getAdminCollections,
  getAdminImageCollections,
  getAdminPopularVideoTags,
  getAdminVideoTags,
  processAdminArchiveImportGroup,
  processAdminArchiveImportFile,
  removeAdminArchiveImportGroupFiles,
  retryAdminArchiveImportExtract,
  updateAdminArchiveImportGroup,
  updateAdminArchiveImportFile,
  updateAdminArchiveImportFileImages,
  uploadAdminArchiveImport
} from '../api/admin'
import {
  archiveFilenameEditorMatchesPersistedText,
  buildArchiveFilenameBatchOptionalPatch,
  buildArchiveFilenameBatchPayload,
  buildArchiveFilenameBatchPreview,
  buildArchiveFilenameTitleDraft,
  canReplaceArchiveFilenameTitle,
  executeArchiveFilenameUpdate,
  isArchiveFilenameDraftSnapshotCurrent
} from './toolboxArchiveImport.helpers'
import {
  createRemoteSuggestionLoader,
  filterRemoteOptionsByValues,
  mergeRemoteStringOptions,
  mergeRemoteValueOptions
} from './videoUpload.remote'

const PROCESSABLE_ARCHIVE_FILE_STATUSES = new Set(['pending', 'failed', 'processing'])
const FROZEN_ARCHIVE_FILE_STATUSES = new Set(['ready', 'existing'])
const ARCHIVE_GROUP_FILTER_ALL = '__all__'
const ARCHIVE_GROUP_FILTER_UNGROUPED = '__ungrouped__'

const router = useRouter()
const loading = ref(false)
const batchDetailLoading = ref(false)
const uploadLoading = ref(false)
const processingBatch = ref(false)
const deletingBatchID = ref('')
const fileSaving = ref(false)
const batchEditSaving = ref(false)
const batchDrawerVisible = ref(false)
const batchExtractPollingTimer = ref(null)
const selectedFileDialogVisible = ref(false)
const uploadDialogVisible = ref(false)
const batchEditDialogVisible = ref(false)
const archiveGroupDialogVisible = ref(false)
const quickCollectionDialogVisible = ref(false)
const quickCollectionSaving = ref(false)
const archiveGroupSaving = ref(false)
const uploadRef = ref(null)
const uploadFiles = ref([])
const batchList = ref([])
const selectedBatch = ref(null)
const selectedBatchFiles = ref([])
const selectedBatchGroups = ref([])
const selectedFileIDs = ref([])
const selectedFileIndexAnchor = ref(-1)
const selectedFile = ref(null)
const selectedFileSnapshot = ref('')
const selectedFilenameDraftSnapshot = ref(null)
const retryExtractPassword = ref('')
const retryExtractEncodingMode = ref('auto')
const expandNestedPassword = ref('')
const expandNestedLoading = ref(false)
const fileSortMode = ref('original')
const viewportWidth = ref(readViewportWidth())
const tagOptions = ref([])
const loadingTags = ref(false)
const collectionOptions = ref([])
const loadingCollections = ref(false)
const imageCollectionOptions = ref([])
const loadingImageCollections = ref(false)
const batchEditSnapshot = ref('')
const archiveGroupSnapshot = ref('')
const archiveGroupDialogMode = ref('create')
const archiveGroupSourceFileIDs = ref([])
const activeGroupFilter = ref(ARCHIVE_GROUP_FILTER_ALL)
const assignGroupTargetID = ref('')

const fileSortOptions = [
  { label: '按原始顺序', value: 'original' },
  { label: '按类型排序', value: 'type' }
]

const batchTitleModeOptions = [
  { label: '不修改', value: 'none' },
  { label: '统一标题', value: 'uniform' },
  { label: '按各自文件名替换', value: 'filename' }
]

const archiveEncodingModeOptions = [
  { label: '自动判定', value: 'auto' },
  { label: 'UTF-8', value: 'utf8' },
  { label: 'GBK / CP936', value: 'gbk' }
]

const query = reactive({
  page: 1,
  page_size: 20
})

const uploadForm = reactive({
  title: '',
  default_description: '',
  default_tags: [],
  default_video_collection_ids: [],
  default_image_collection_ids: [],
  has_password: false,
  password: ''
})

const quickCollectionForm = reactive({
  kind: 'video',
  target: '',
  name: '',
  description: ''
})

const archiveGroupForm = reactive({
  id: '',
  name: '',
  note: '',
  media_kind: 'video',
  title: '',
  description: '',
  tags: [],
  video_type: 'short',
  video_collection_ids: [],
  image_collection_ids: []
})

const batchEditForm = reactive({
  title_mode: 'none',
  title: '',
  description_enabled: false,
  description: '',
  tags_enabled: false,
  tags: [],
  video_type_enabled: false,
  video_type: 'short',
  video_collection_enabled: false,
  video_collection_ids: [],
  video_image_collection_enabled: false,
  video_image_collection_ids: [],
  image_collection_enabled: false,
  image_collection_ids: []
})

const batches = computed(() => batchList.value || [])
const quickCollectionDialogTitle = computed(() => (quickCollectionForm.kind === 'image' ? '新建图片合集' : '新建视频合集'))
const archiveRealGroups = computed(() => selectedBatchGroups.value || [])
const filteredBatchFiles = computed(() => filterArchiveFilesByGroup(selectedBatchFiles.value, activeGroupFilter.value))
const displayedBatchFiles = computed(() => sortArchiveFiles(filteredBatchFiles.value))
const selectedBatchFileCount = computed(() => selectedFileIDs.value.length)
const selectedBatchFilesForActions = computed(() => {
  const selectedSet = new Set(selectedFileIDs.value)
  return displayedBatchFiles.value.filter((file) => selectedSet.has(String(file.id || '')))
})
const selectedMediaKinds = computed(() =>
  Array.from(new Set(selectedBatchFilesForActions.value.map((file) => archiveFileProcessKind(file)).filter(Boolean)))
)
const selectedMediaKind = computed(() => (selectedMediaKinds.value.length === 1 ? selectedMediaKinds.value[0] : ''))
const hasMixedSelectedMediaKinds = computed(() => selectedMediaKinds.value.length > 1)
const selectedContainsUnsupportedKinds = computed(() =>
  selectedBatchFilesForActions.value.some((file) => archiveFileProcessKind(file) === '')
)
const selectedProcessableFiles = computed(() => selectedBatchFilesForActions.value.filter((file) => canProcessArchiveFile(file)))
const selectedFrozenFiles = computed(() => selectedBatchFilesForActions.value.filter((file) => isArchiveGroupFrozenFile(file)))
const selectedUnprocessableCount = computed(() => selectedBatchFilesForActions.value.length - selectedProcessableFiles.value.length)
const selectedFileDirty = computed(() => !!selectedFile.value && serializeSelectedFileState() !== selectedFileSnapshot.value)
const batchFilenamePreview = computed(() =>
  batchEditForm.title_mode === 'filename'
    ? buildArchiveFilenameBatchPreview(selectedBatchFilesForActions.value, 5)
    : { ok: false, total: 0, items: [], remaining: 0, issues: [] }
)
const batchFilenameIssuePreview = computed(() => ({
  items: batchFilenamePreview.value.issues.slice(0, 5),
  remaining: Math.max(batchFilenamePreview.value.issues.length - 5, 0)
}))
const selectedFileDialogTitle = computed(() => {
  if (selectedFile.value?.media_kind === 'image') return '编辑图片文件'
  return '编辑视频文件'
})
const canProcessSelectedFiles = computed(() =>
  selectedBatchFilesForActions.value.length > 0
  && !processingBatch.value
  && !hasMixedSelectedMediaKinds.value
  && !selectedContainsUnsupportedKinds.value
  && selectedProcessableFiles.value.length > 0
)
const canOpenBatchEdit = computed(() =>
  selectedBatchFilesForActions.value.length > 1
  && !batchEditSaving.value
  && !hasMixedSelectedMediaKinds.value
  && !selectedContainsUnsupportedKinds.value
  && (selectedMediaKind.value === 'video' || selectedMediaKind.value === 'image')
)
const batchEditTargetLabel = computed(() => (selectedMediaKind.value === 'image' ? '已选图片' : '已选视频'))
const batchEditDialogTitle = computed(() => (selectedMediaKind.value === 'image' ? '批量编辑图片文件' : '批量编辑视频文件'))
const batchEditDirty = computed(() => serializeBatchEditState() !== batchEditSnapshot.value)
const archiveGroupDialogTitle = computed(() => (archiveGroupDialogMode.value === 'create' ? '创建分组' : '编辑分组'))
const archiveGroupDirty = computed(() => serializeArchiveGroupState() !== archiveGroupSnapshot.value)
const processSelectionActionLabel = computed(() => (selectedFileIDs.value.length === 1 ? '处理当前文件' : '处理所选'))
const currentBatchVideoCount = computed(() => selectedBatchFiles.value.filter((file) => archiveFileProcessKind(file) === 'video').length)
const currentBatchImageCount = computed(() => selectedBatchFiles.value.filter((file) => archiveFileProcessKind(file) === 'image').length)
const batchDrawerSize = computed(() => (viewportWidth.value < 1080 ? '100%' : '1100px'))
const currentArchiveGroupScopeLabel = computed(() => {
  if (activeGroupFilter.value === ARCHIVE_GROUP_FILTER_ALL) return '全部文件'
  if (activeGroupFilter.value === ARCHIVE_GROUP_FILTER_UNGROUPED) return '未分组'
  return archiveRealGroups.value.find((group) => String(group.id || '') === String(activeGroupFilter.value || ''))?.name || '全部文件'
})
const canCreateArchiveGroup = computed(() =>
  selectedBatchFilesForActions.value.length > 0
  && !hasMixedSelectedMediaKinds.value
  && !selectedContainsUnsupportedKinds.value
  && (selectedMediaKind.value === 'video' || selectedMediaKind.value === 'image')
  && selectedFrozenFiles.value.length === 0
)
const assignTargetGroup = computed(() =>
  archiveRealGroups.value.find((group) => String(group.id || '') === String(assignGroupTargetID.value || '')) || null
)
const canAssignSelectedFilesToGroup = computed(() =>
  canCreateArchiveGroup.value
  && !!assignTargetGroup.value
  && String(assignTargetGroup.value?.media_kind || '') === String(selectedMediaKind.value || '')
)
const canRemoveSelectedFilesFromGroup = computed(() =>
  selectedBatchFilesForActions.value.length > 0
  && selectedFrozenFiles.value.length === 0
)
const archiveGroupOptions = computed(() =>
  archiveRealGroups.value
    .filter((group) => !selectedMediaKind.value || String(group.media_kind || '') === String(selectedMediaKind.value || ''))
    .map((group) => ({
      value: String(group.id || ''),
      label: group.name
    }))
)
const archiveGroupCards = computed(() => {
  const ungroupedFiles = groupFilesForCard(ARCHIVE_GROUP_FILTER_UNGROUPED)
  const cards = [
    buildArchiveGroupCard({
      id: ARCHIVE_GROUP_FILTER_UNGROUPED,
      name: '未分组',
      note: '',
      media_kind: '',
      files: ungroupedFiles
    })
  ]
  for (const group of archiveRealGroups.value) {
    cards.push(buildArchiveGroupCard(group))
  }
  return cards
})
const archiveSelectedGroupCard = computed(() =>
  archiveGroupCards.value.find((group) => String(group.id || '') === String(activeGroupFilter.value || '')) || null
)
const archiveFileTreeRows = computed(() => buildArchiveFileTreeRows(selectedBatchFiles.value))
const selectedFileImageCandidates = computed(() => {
  const groupID = String(selectedFile.value?.group_id || '')
  return selectedBatchFiles.value.filter((file) =>
    file?.media_kind === 'image'
    && (!groupID || String(file.group_id || '') === groupID)
  )
})
const selectedVideoImageCollectionIDs = computed({
  get() {
    if (!selectedFile.value || selectedFile.value.media_kind !== 'video') return []
    return normalizeUUIDSelection(selectedFile.value.image_collection_ids)
  },
  set(value) {
    if (!selectedFile.value || selectedFile.value.media_kind !== 'video') return
    selectedFile.value.image_collection_ids = normalizeUUIDSelection(value)
  }
})
const batchEditVideoImageCollectionIDs = computed({
  get() {
    return normalizeUUIDSelection(batchEditForm.video_image_collection_ids)
  },
  set(value) {
    batchEditForm.video_image_collection_ids = normalizeUUIDSelection(value)
  }
})
const overviewCards = computed(() => {
  const needingAction = batches.value.filter((batch) => batchNeedsAction(batch)).length
  const needExtractRetry = batches.value.filter((batch) => batch.status === 'needs_password' || batch.status === 'needs_encoding').length
  const processing = batches.value.filter((batch) => batch.status === 'processing').length
  return [
    { key: '批次总数', label: '批次总数', value: batches.value.length },
    { key: '待继续处理', label: '待继续处理', value: needingAction },
    { key: '待纠偏', label: '待纠偏', value: needExtractRetry },
    { key: '处理中', label: '处理中', value: processing }
  ]
})
const selectionAlert = computed(() => {
  if (selectedBatchFilesForActions.value.length === 0) return { type: '', title: '' }
  if (selectedFrozenFiles.value.length > 0) {
    return { type: 'warning', title: '当前选择包含已入库文件；已入库文件允许继续查看，但不能再参与分组迁移。' }
  }
  if (hasMixedSelectedMediaKinds.value) {
    return { type: 'warning', title: '当前同时选中了视频和图片，请先按媒体类型拆开处理。' }
  }
  if (selectedContainsUnsupportedKinds.value) {
    return { type: 'warning', title: '当前选择包含非视频/图片项，无法进入批量编辑或批量处理。' }
  }
  if (selectedUnprocessableCount.value > 0) {
    return { type: 'info', title: `当前有 ${selectedUnprocessableCount.value} 项不是可处理状态，批量处理时会自动跳过。` }
  }
  return { type: '', title: '' }
})
const bulkActions = computed(() => [
  {
    label: '批量编辑',
    icon: EditPen,
    type: 'primary',
    disabled: !canOpenBatchEdit.value,
    onClick: openBatchEditDialog
  },
  {
    label: processSelectionActionLabel.value,
    icon: CircleCheck,
    type: 'primary',
    loading: processingBatch.value,
    disabled: !canProcessSelectedFiles.value,
    onClick: processSelectedArchiveFiles
  },
  {
    label: '清空选择',
    icon: Close,
    type: 'default',
    disabled: selectedFileIDs.value.length === 0 || processingBatch.value,
    onClick: clearArchiveFileSelection
  }
])

function readViewportWidth() {
  if (typeof window === 'undefined') return 1440
  return window.innerWidth
}

function updateViewportWidth() {
  viewportWidth.value = readViewportWidth()
}

function extractErrorMessage(error, fallback) {
  const responseMsg = error?.response?.data?.msg
  if (typeof responseMsg === 'string' && responseMsg.trim() !== '') return responseMsg.trim()
  const message = error?.message
  if (typeof message === 'string' && message.trim() !== '') return message.trim()
  return fallback
}

function isArchiveFilenameTargetConflict(error) {
  return error?.data?.reason === 'stale_target'
    || error?.data?.reason === 'ineligible_target'
}

function formatArchiveFilenameIssue(issue) {
  const path = String(issue?.relative_path || issue?.id || '当前文件')
  return `${path}：${issue?.message || '无法按文件名替换标题'}`
}

function formatDateTime(value, fallback = '--') {
  return formatAdminDateTime(value, fallback)
}

function formatFileSize(size) {
  const value = Number(size || 0)
  if (!Number.isFinite(value) || value <= 0) return '-'
  if (value < 1024) return `${value} B`
  if (value < 1024 * 1024) return `${(value / 1024).toFixed(1)} KB`
  if (value < 1024 * 1024 * 1024) return `${(value / (1024 * 1024)).toFixed(1)} MB`
  return `${(value / (1024 * 1024 * 1024)).toFixed(2)} GB`
}

function archiveMediaKindLabel(kind) {
  const map = {
    video: '视频',
    image: '图片',
    archive: '压缩包',
    directory: '目录',
    other: '不支持'
  }
  return map[kind] || kind || '未知'
}

function archiveFileProcessKind(file) {
  const kind = String(file?.media_kind || '').trim()
  if (kind === 'video' || kind === 'image') return kind
  return ''
}

function canEditArchiveFile(file) {
  return archiveFileProcessKind(file) !== ''
}

function isArchiveGroupFrozenFile(file) {
  return FROZEN_ARCHIVE_FILE_STATUSES.has(String(file?.status || '').trim())
}

function archiveGroupMediaKindLabel(kind) {
  if (kind === 'video') return '视频分组'
  if (kind === 'image') return '图片分组'
  return '虚拟区块'
}

function normalizeArchiveGroupFilter(value) {
  const normalized = String(value || '').trim()
  if (!normalized) return ARCHIVE_GROUP_FILTER_ALL
  return normalized
}

function archiveFileBelongsToGroup(file, groupID) {
  const targetGroupID = normalizeArchiveGroupFilter(groupID)
  if (targetGroupID === ARCHIVE_GROUP_FILTER_ALL) return true
  const fileGroupID = String(file?.group_id || '').trim()
  if (targetGroupID === ARCHIVE_GROUP_FILTER_UNGROUPED) return fileGroupID === ''
  return fileGroupID === targetGroupID
}

function filterArchiveFilesByGroup(files, groupID) {
  return (Array.isArray(files) ? files : []).filter((file) => archiveFileBelongsToGroup(file, groupID))
}

function groupFilesForCard(groupID) {
  return filterArchiveFilesByGroup(selectedBatchFiles.value, groupID)
}

function countArchiveImportedFiles(files) {
  return files.filter((file) => isArchiveGroupFrozenFile(file)).length
}

function buildArchiveGroupCard(group) {
  const id = String(group?.id || '')
  const files = Array.isArray(group?.files) ? group.files : groupFilesForCard(id)
  const importedCount = countArchiveImportedFiles(files)
  const totalCount = files.length
  return {
    id,
    name: group?.name || '未分组',
    note: String(group?.note || ''),
    media_kind: String(group?.media_kind || '').trim(),
    total_count: totalCount,
    imported_count: importedCount,
    pending_count: Math.max(totalCount - importedCount, 0),
    processable_count: files.filter((file) => canProcessArchiveFile(file)).length,
    files
  }
}

function canProcessArchiveFile(file) {
  return archiveFileProcessKind(file) !== '' && PROCESSABLE_ARCHIVE_FILE_STATUSES.has(String(file?.status || '').trim())
}

function formatArchiveFormat(file) {
  const mime = String(file?.mime_type || '').trim()
  if (mime) {
    if (mime.startsWith('image/')) return mime.slice('image/'.length).toLowerCase()
    if (mime.startsWith('video/')) return mime.slice('video/'.length).toLowerCase()
    return mime
  }
  const relativePath = String(file?.relative_path || '').trim()
  const matched = relativePath.match(/\.([^.\/\\]+)$/)
  return matched ? matched[1].toLowerCase() : '-'
}

function formatArchiveFileType(file) {
  return `${archiveMediaKindLabel(file?.media_kind)} · ${formatArchiveFormat(file)}`
}

function formatArchiveReason(reason) {
  const value = String(reason || '').trim()
  const map = {
    directory: '目录项不入库',
    nested_archive_not_allowed: '嵌套压缩包已跳过',
    nested_archive_extract_failed: '嵌套压缩包未能继续解压（可能加密或格式不支持）',
    unsupported_file_type: '不支持的文件类型',
    empty_path: '路径为空'
  }
  return map[value] || value
}

function normalizeSelectionValues(values) {
  return Array.from(
    new Set(
      (Array.isArray(values) ? values : String(values || '').split(/[,，\n]/))
        .map((value) => String(value || '').trim())
        .filter(Boolean)
    )
  )
}

function normalizeUUIDSelection(values) {
  return normalizeSelectionValues(values).filter((value) =>
    /^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i.test(value)
  )
}

function normalizeTagSelection(values) {
  const out = []
  const seen = new Set()
  for (const item of normalizeSelectionValues(values)) {
    const value = String(item || '').trim().replace(/\s+/g, ' ').toLowerCase()
    if (!value) continue
    if (seen.has(value)) continue
    seen.add(value)
    out.push(value)
  }
  return out
}

function normalizeArchiveFileState(data) {
  if (!data || typeof data !== 'object') return data
  return {
    ...data,
    tags: normalizeTagSelection(data.tags),
    video_collection_ids: normalizeUUIDSelection(data.video_collection_ids),
    image_collection_ids: normalizeUUIDSelection(data.image_collection_ids),
    related_image_file_ids: normalizeUUIDSelection(data.related_image_file_ids)
  }
}

function createSelectedFileDraft(file) {
  return normalizeArchiveFileState({
    ...file,
    tags: [...(file?.tags || [])],
    video_collection_ids: [...(file?.video_collection_ids || [])],
    image_collection_ids: [...(file?.image_collection_ids || [])],
    related_image_file_ids: [...(file?.related_image_file_ids || [])]
  })
}

function formatBatchProgress(batch) {
  const processed = Number(batch?.processed_entries || 0)
  const total = Number(batch?.processable_entries || 0)
  if (total <= 0) return '暂无可处理项'
  return `已处理 ${processed}/${total}`
}

function batchNeedsAction(batch) {
  return batch?.status === 'needs_password'
    || batch?.status === 'needs_encoding'
    || batch?.status === 'failed'
    || batch?.status === 'partial'
    || Number(batch?.failed_entries || 0) > 0
    || Number(batch?.processed_entries || 0) < Number(batch?.processable_entries || 0)
}

function batchStatusLabel(status) {
  const map = {
    uploaded: '已上传',
    ready: '待处理',
    processing: '处理中',
    extracting: '解包中',
    partial: '部分完成',
    completed: '已完成',
    needs_password: '待密码',
    needs_encoding: '待编码',
    failed: '失败'
  }
  return map[status] || status || '-'
}

function batchStatusType(status) {
  if (status === 'completed') return 'success'
  if (status === 'partial' || status === 'needs_password' || status === 'needs_encoding') return 'warning'
  if (status === 'failed') return 'danger'
  if (status === 'processing' || status === 'extracting') return 'info'
  return 'primary'
}

function archiveEncodingModeLabel(mode) {
  const map = {
    auto: '自动判定',
    utf8: 'UTF-8',
    gbk: 'GBK / CP936'
  }
  return map[String(mode || '').trim().toLowerCase()] || '待确认'
}

function canRetryArchiveExtract(batch) {
  return ['uploaded', 'failed', 'needs_password', 'needs_encoding'].includes(batch?.status)
}
function canExpandArchiveNestedArchives(batch) {
  if (!batch?.id || ['uploaded', 'extracting', 'processing'].includes(String(batch.status || '').trim())) return false
  return selectedBatchFiles.value.some((file) => {
    const reason = String(file?.reason || '').trim()
    return reason === 'nested_archive_extract_failed' || reason === 'nested_archive_not_allowed'
  })
}


function batchSupportsEncodingRetry(batch) {
  return String(batch?.archive_format || '').trim().toLowerCase() === 'zip'
}

function currentBatchEncodingSummary(batch) {
  const effective = String(batch?.encoding_mode || '').trim().toLowerCase()
  if (effective) return archiveEncodingModeLabel(effective)
  if (batch?.status === 'needs_encoding') return '待确认'
  if (batchSupportsEncodingRetry(batch)) return archiveEncodingModeLabel(batch?.encoding_requested_mode || 'auto')
  return '-'
}

function fileStatusLabel(status) {
  const map = {
    pending: '待处理',
    processing: '处理中',
    ready: '已入库',
    existing: '已存在',
    skipped: '已跳过',
    failed: '失败'
  }
  return map[status] || status || '-'
}

function fileStatusType(status) {
  if (status === 'ready' || status === 'existing') return 'success'
  if (status === 'failed') return 'danger'
  if (status === 'processing') return 'warning'
  if (status === 'skipped') return 'info'
  return 'primary'
}

function sortArchiveFiles(files) {
  const list = Array.isArray(files) ? files.map((file, index) => ({ file, index })) : []
  if (fileSortMode.value !== 'type') {
    return list.map((item) => item.file)
  }

  const kindOrder = {
    video: 0,
    image: 1,
    archive: 2,
    directory: 3,
    other: 4
  }

  return list
    .sort((left, right) => {
      const leftKind = String(left.file?.media_kind || 'other')
      const rightKind = String(right.file?.media_kind || 'other')
      const kindDiff = (kindOrder[leftKind] ?? kindOrder.other) - (kindOrder[rightKind] ?? kindOrder.other)
      if (kindDiff !== 0) return kindDiff
      return left.index - right.index
    })
    .map((item) => item.file)
}

function selectedArchiveFileSet() {
  return new Set(selectedFileIDs.value.map((value) => String(value || '').trim()).filter(Boolean))
}

function findArchiveFileIndex(fileID) {
  return displayedBatchFiles.value.findIndex((item) => String(item?.id || '') === String(fileID || ''))
}

function findArchiveFileByID(fileID) {
  return selectedBatchFiles.value.find((item) => String(item?.id || '') === String(fileID || '')) || null
}

function buildArchiveFileTreeRows(files) {
  const root = { name: '根目录', path: '', children: new Map(), files: [] }
  for (const file of Array.isArray(files) ? files : []) {
    const path = String(file?.relative_path || '').replaceAll('\\', '/').replace(/^\/+|\/+$/g, '')
    if (!path) continue
    const segments = path.split('/').filter(Boolean)
    const fileName = segments.pop()
    let node = root
    let currentPath = ''
    for (const segment of segments) {
      currentPath = currentPath ? `${currentPath}/${segment}` : segment
      if (!node.children.has(segment)) {
        node.children.set(segment, { name: segment, path: currentPath, children: new Map(), files: [] })
      }
      node = node.children.get(segment)
    }
    node.files.push({ ...file, treeFileName: fileName })
  }

  const rows = []
  const appendNode = (node, depth) => {
    const group = archiveRealGroups.value.find((item) => String(item.directory_path || '') === node.path)
    const filesInTree = [...node.files]
    const descendants = []
    const collect = (child) => {
      descendants.push(...child.files)
      for (const nested of child.children.values()) collect(nested)
    }
    for (const child of node.children.values()) collect(child)
    rows.push({
      kind: 'directory',
      depth,
      name: node.name,
      path: node.path,
      groupID: group?.id || '',
      videoCount: [...filesInTree, ...descendants].filter((file) => file.media_kind === 'video').length,
      imageCount: [...filesInTree, ...descendants].filter((file) => file.media_kind === 'image').length
    })
    for (const file of [...node.files].sort((left, right) => String(left.treeFileName).localeCompare(String(right.treeFileName), 'zh-CN'))) {
      rows.push({ kind: 'file', depth: depth + 1, name: file.treeFileName, file })
    }
    for (const child of [...node.children.values()].sort((left, right) => left.path.localeCompare(right.path, 'zh-CN'))) {
      appendNode(child, depth + 1)
    }
  }
  appendNode(root, 0)
  return rows
}

function serializeSelectedFileState() {
  if (!selectedFile.value) return ''
  return JSON.stringify({
    id: String(selectedFile.value.id || ''),
    title: String(selectedFile.value.title || ''),
    description: String(selectedFile.value.description || ''),
    tags: [...normalizeTagSelection(selectedFile.value.tags)].sort(),
    video_type: String(selectedFile.value.video_type || ''),
    video_collection_ids: [...normalizeUUIDSelection(selectedFile.value.video_collection_ids)].sort(),
    image_collection_ids: [...normalizeUUIDSelection(selectedFile.value.image_collection_ids)].sort(),
    related_image_file_ids: [...normalizeUUIDSelection(selectedFile.value.related_image_file_ids)].sort()
  })
}

function captureSelectedFileSnapshot() {
  selectedFileSnapshot.value = serializeSelectedFileState()
}

function deactivateSelectedFilenameMode() {
  selectedFilenameDraftSnapshot.value = null
}

function captureSelectedFilenameDraftSnapshot() {
  if (!selectedFile.value) {
    deactivateSelectedFilenameMode()
    return
  }
  selectedFilenameDraftSnapshot.value = {
    id: String(selectedFile.value.id || ''),
    updated_at: String(selectedFile.value.updated_at || ''),
    relative_path: String(selectedFile.value.relative_path || ''),
    title: String(selectedFile.value.title || ''),
    description: String(selectedFile.value.description || '')
  }
}

function applySelectedFilenameTitleDraft() {
  if (!selectedFile.value || !canReplaceArchiveFilenameTitle(selectedFile.value)) return
  const persistedFile = findArchiveFileByID(selectedFile.value.id)
  if (!archiveFilenameEditorMatchesPersistedText(selectedFile.value, persistedFile)) {
    ElMessage.warning('标题或说明有未保存修改，请先保存或撤销后再使用文件名')
    return
  }
  const draft = buildArchiveFilenameTitleDraft(persistedFile)
  if (!draft.ok) {
    ElMessage.error(formatArchiveFilenameIssue(draft.issue))
    return
  }
  if (!draft.changed) {
    ElMessage.info('标题已与文件名一致')
    return
  }
  selectedFile.value.title = draft.title
  selectedFile.value.description = draft.description
  captureSelectedFilenameDraftSnapshot()
}

function captureSelectedFileMetadataDraft() {
  if (!selectedFile.value) return null
  return {
    id: String(selectedFile.value.id || ''),
    tags: [...normalizeTagSelection(selectedFile.value.tags)],
    video_type: String(selectedFile.value.video_type || 'short'),
    video_collection_ids: [...normalizeUUIDSelection(selectedFile.value.video_collection_ids)],
    image_collection_ids: [...normalizeUUIDSelection(selectedFile.value.image_collection_ids)]
  }
}

function restoreSelectedFileMetadataDraft(draft) {
  if (!draft || !selectedFile.value || String(selectedFile.value.id || '') !== draft.id) return false
  selectedFile.value.tags = [...draft.tags]
  selectedFile.value.video_type = draft.video_type
  selectedFile.value.video_collection_ids = [...draft.video_collection_ids]
  selectedFile.value.image_collection_ids = [...draft.image_collection_ids]
  return true
}

async function refreshSelectedFilenameDraftAfterConflict(metadataDraft) {
  const refreshed = await refreshBatchDetail({ skipConfirm: true })
  if (!refreshed || !restoreSelectedFileMetadataDraft(metadataDraft)) return

  const draft = buildArchiveFilenameTitleDraft(selectedFile.value)
  if (!draft.ok) {
    deactivateSelectedFilenameMode()
    ElMessage.warning(formatArchiveFilenameIssue(draft.issue))
    return
  }
  if (!draft.changed) {
    deactivateSelectedFilenameMode()
    return
  }
  selectedFile.value.title = draft.title
  selectedFile.value.description = draft.description
  captureSelectedFilenameDraftSnapshot()
}

function clearSelectedFileDraft() {
  deactivateSelectedFilenameMode()
  selectedFile.value = null
  selectedFileSnapshot.value = ''
}

function syncSelectedFileFromCurrentRow() {
  deactivateSelectedFilenameMode()
  if (selectedFileIDs.value.length !== 1) {
    clearSelectedFileDraft()
    return
  }
  const current = findArchiveFileByID(selectedFileIDs.value[0])
  if (!current) {
    clearSelectedFileDraft()
    return
  }
  selectedFile.value = createSelectedFileDraft(current)
  captureSelectedFileSnapshot()
}

function syncArchiveFileSelection(nextIDs, anchorIndex = selectedFileIndexAnchor.value) {
  selectedFileIDs.value = Array.from(
    new Set((nextIDs || []).map((value) => String(value || '').trim()).filter(Boolean))
  )
  selectedFileIndexAnchor.value = anchorIndex
  if (selectedFileIDs.value.length !== 1) {
    clearSelectedFileDraft()
    return
  }
  syncSelectedFileFromCurrentRow()
}

async function confirmDiscardUnsavedFileChanges(contextTitle = '确认切换') {
  if (!selectedFileDirty.value) return true
  try {
    await ElMessageBox.confirm('未保存的修改将会丢失，确认继续吗？', contextTitle, {
      type: 'warning',
      confirmButtonText: '确认丢弃',
      cancelButtonText: '继续编辑'
    })
    return true
  } catch (_) {
    return false
  }
}

async function requestArchiveFileSelection(nextIDs, anchorIndex = selectedFileIndexAnchor.value) {
  const normalized = Array.from(new Set((nextIDs || []).map((value) => String(value || '').trim()).filter(Boolean)))
  const current = selectedFileIDs.value.map((value) => String(value || '').trim())
  if (normalized.length === current.length && normalized.every((value, index) => value === current[index])) {
    return true
  }
  if (!(await confirmDiscardUnsavedFileChanges('确认切换文件'))) {
    return false
  }
  syncArchiveFileSelection(normalized, anchorIndex)
  return true
}

async function onArchiveFileRowClick(row) {
  if (!row?.id) return
  await requestArchiveFileSelection([row.id], findArchiveFileIndex(row.id))
}

async function preloadSelectedFileEditor(file) {
  const mediaKind = archiveFileProcessKind(file)
  if (!mediaKind) return
  const tasks = mediaKind === 'video'
    ? [
        { label: '标签', action: () => loadTagSuggestions('') },
        { label: '视频合集', action: () => loadCollectionSuggestions('') },
        { label: '图片合集', action: () => loadImageCollectionSuggestions('') }
      ]
    : [
        { label: '图片合集', action: () => loadImageCollectionSuggestions('') }
      ]
  const results = await Promise.allSettled(tasks.map((task) => task.action()))
  const failed = tasks.filter((_, index) => results[index]?.status === 'rejected').map((task) => task.label)
  if (failed.length > 0) {
    ElMessage.warning(`${failed.join('、')}选项加载失败，可稍后重试`)
  }
}

async function openArchiveFileEditor(row) {
  if (!row?.id || !canEditArchiveFile(row)) return
  const selected = await requestArchiveFileSelection([row.id], findArchiveFileIndex(row.id))
  if (!selected || !selectedFile.value) return
  await preloadSelectedFileEditor(row)
  if (row.media_kind === 'video') {
    try {
      const response = await getAdminArchiveImportFileImages(row.id)
      selectedFile.value.related_image_file_ids = normalizeUUIDSelection(response?.image_file_ids || response?.data?.image_file_ids || [])
      captureSelectedFileSnapshot()
    } catch (error) {
      ElMessage.warning(extractErrorMessage(error, '读取视频图片关系失败'))
    }
  }
  selectedFileDialogVisible.value = true
}

async function onArchiveFileSelectToggle(row, event) {
  if (!row?.id) return
  const currentIndex = findArchiveFileIndex(row.id)
  if (currentIndex < 0) return

  const rowID = String(row.id)
  const selectedSet = selectedArchiveFileSet()
  const isSelected = selectedSet.has(rowID)
  const shouldRangeSelect = !!event?.shiftKey && selectedFileIndexAnchor.value >= 0

  if (shouldRangeSelect) {
    const start = Math.min(selectedFileIndexAnchor.value, currentIndex)
    const end = Math.max(selectedFileIndexAnchor.value, currentIndex)
    const shouldSelectRange = !isSelected
    for (let index = start; index <= end; index += 1) {
      const targetID = String(displayedBatchFiles.value[index]?.id || '').trim()
      if (!targetID) continue
      if (shouldSelectRange) {
        selectedSet.add(targetID)
      } else {
        selectedSet.delete(targetID)
      }
    }
    await requestArchiveFileSelection(
      displayedBatchFiles.value.filter((item) => selectedSet.has(String(item?.id || '').trim())).map((item) => item.id),
      selectedFileIndexAnchor.value
    )
    return
  }

  if (isSelected) {
    selectedSet.delete(rowID)
  } else {
    selectedSet.add(rowID)
  }
  await requestArchiveFileSelection(
    displayedBatchFiles.value.filter((item) => selectedSet.has(String(item?.id || '').trim())).map((item) => item.id),
    currentIndex
  )
}

async function clearArchiveFileSelection() {
  await requestArchiveFileSelection([], -1)
}

async function selectArchiveFilesByKind(kind) {
  const nextIDs = displayedBatchFiles.value
    .filter((file) => archiveFileProcessKind(file) === kind)
    .map((file) => file.id)
  await requestArchiveFileSelection(nextIDs, nextIDs.length > 0 ? findArchiveFileIndex(nextIDs[0]) : -1)
}

function applyBatchDetailData(data, options = {}) {
  const files = (data?.files || []).map((item) => normalizeArchiveFileState(item))
  const groups = Array.isArray(data?.groups) ? data.groups : []
  const previousBatchID = String(selectedBatch.value?.id || '')
  selectedBatch.value = data
  selectedBatchFiles.value = files
  selectedBatchGroups.value = groups
  retryExtractPassword.value = ''
  retryExtractEncodingMode.value = batchSupportsEncodingRetry(data)
    ? String(data?.encoding_requested_mode || data?.encoding_mode || 'auto').trim().toLowerCase() || 'auto'
    : 'auto'
  if (String(data?.id || '') !== previousBatchID) {
    activeGroupFilter.value = ARCHIVE_GROUP_FILTER_ALL
  } else if (
    activeGroupFilter.value !== ARCHIVE_GROUP_FILTER_ALL
    && activeGroupFilter.value !== ARCHIVE_GROUP_FILTER_UNGROUPED
    && !groups.some((group) => String(group.id || '') === String(activeGroupFilter.value || ''))
  ) {
    activeGroupFilter.value = ARCHIVE_GROUP_FILTER_ALL
  }
  if (
    assignGroupTargetID.value
    && !groups.some((group) => String(group.id || '') === String(assignGroupTargetID.value || ''))
  ) {
    assignGroupTargetID.value = ''
  }
  if (!assignGroupTargetID.value) {
    assignGroupTargetID.value = groups[0]?.id ? String(groups[0].id) : ''
  }

  let nextSelection = []
  if (Array.isArray(options.preferredSelectionIDs) && options.preferredSelectionIDs.length > 0) {
    const allowed = new Set(files.map((item) => String(item.id || '')))
    nextSelection = options.preferredSelectionIDs.map((value) => String(value || '')).filter((value) => allowed.has(value))
  } else if (options.preserveSelection === true) {
    const allowed = new Set(files.map((item) => String(item.id || '')))
    nextSelection = selectedFileIDs.value.filter((value) => allowed.has(String(value || '')))
  }

  syncArchiveFileSelection(nextSelection, nextSelection.length === 1 ? findArchiveFileIndex(nextSelection[0]) : -1)
  batchDrawerVisible.value = true
}

watch(
  () => [selectedBatch.value?.id, selectedBatch.value?.status],
  ([batchID, status], [previousBatchID, previousStatus] = []) => {
    if (!batchID || status !== 'extracting') {
      stopArchiveExtractPolling()
      return
    }
    if (batchID === previousBatchID && status === previousStatus && batchExtractPollingTimer.value) return
    startArchiveExtractPolling(batchID)
  },
  { immediate: true }
)

function startArchiveExtractPolling(batchID) {
  stopArchiveExtractPolling()
  batchExtractPollingTimer.value = window.setInterval(async () => {
    if (batchDetailLoading.value) return
    await refreshBatchDetail({ skipConfirm: true })
  }, 5000)
}

function stopArchiveExtractPolling() {
  if (!batchExtractPollingTimer.value) return
  window.clearInterval(batchExtractPollingTimer.value)
  batchExtractPollingTimer.value = null
}

async function loadBatches() {
  loading.value = true
  try {
    const data = await getAdminArchiveImportBatches({
      page: query.page,
      page_size: query.page_size
    })
    batchList.value = data.items || []
    if (selectedBatch.value) {
      const matched = batchList.value.find((item) => String(item.id || '') === String(selectedBatch.value?.id || ''))
      if (matched) {
        selectedBatch.value = {
          ...selectedBatch.value,
          ...matched
        }
      }
    }
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '加载压缩包批次失败'))
  } finally {
    loading.value = false
  }
}

async function loadBatchDetail(batchID, options = {}) {
  if (!batchID) return false
  if (!options.skipConfirm && !(await confirmDiscardUnsavedFileChanges('确认切换批次'))) {
    return false
  }
  batchDetailLoading.value = true
  try {
    const data = await getAdminArchiveImportBatchDetail(batchID)
    applyBatchDetailData(data, options)
    return true
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '加载批次详情失败'))
    return false
  } finally {
    batchDetailLoading.value = false
  }
}

async function openBatchDetail(batchID) {
  if (!batchID) return
  await router.push({ name: 'ArchiveImportWorkspace', params: { id: batchID } })
}

async function refreshBatchDetail(options = {}) {
  if (!selectedBatch.value?.id) return false
  return loadBatchDetail(selectedBatch.value.id, {
    preserveSelection: true,
    skipConfirm: options.skipConfirm === true
  })
}

function buildQuickCollectionPayload() {
  const payload = {
    name: quickCollectionForm.name.trim(),
    description: quickCollectionForm.description.trim(),
    cover_url: '',
    sort_order: 0,
    active: true
  }
  if (quickCollectionForm.kind === 'image') {
    payload.cover_image_id = null
  }
  return payload
}

function pushOption(optionsRef, option) {
  if (!option?.value) return
  const value = String(option.value)
  const existingIndex = optionsRef.value.findIndex((item) => String(item?.value) === value)
  if (existingIndex >= 0) {
    optionsRef.value.splice(existingIndex, 1, option)
    return
  }
  optionsRef.value.unshift(option)
}

function pushSelectedCollectionValue(target, collectionID) {
  if (!collectionID) return
  if (target === 'upload-video') {
    uploadForm.default_video_collection_ids = normalizeUUIDSelection([...uploadForm.default_video_collection_ids, collectionID])
    return
  }
  if (target === 'upload-image') {
    uploadForm.default_image_collection_ids = normalizeUUIDSelection([...uploadForm.default_image_collection_ids, collectionID])
    return
  }
  if (target === 'file-video' && selectedFile.value) {
    selectedFile.value.video_collection_ids = normalizeUUIDSelection([...(selectedFile.value.video_collection_ids || []), collectionID])
    return
  }
  if (target === 'file-image' && selectedFile.value) {
    selectedFile.value.image_collection_ids = normalizeUUIDSelection([...(selectedFile.value.image_collection_ids || []), collectionID])
    return
  }
  if (target === 'file-video-image' && selectedFile.value) {
    selectedFile.value.image_collection_ids = normalizeUUIDSelection([...(selectedFile.value.image_collection_ids || []), collectionID])
  }
}

function openQuickCollectionDialog(kind, target) {
  quickCollectionForm.kind = kind
  quickCollectionForm.target = target
  quickCollectionForm.name = ''
  quickCollectionForm.description = ''
  quickCollectionDialogVisible.value = true
}

function openCreateVideoCollection(target) {
  openQuickCollectionDialog('video', target)
}

function openCreateImageCollection(target) {
  openQuickCollectionDialog('image', target)
}

async function saveQuickCollection() {
  if (!quickCollectionForm.name.trim()) {
    ElMessage.warning(`请输入${quickCollectionForm.kind === 'image' ? '图片合集' : '视频合集'}名称`)
    return
  }
  quickCollectionSaving.value = true
  const target = quickCollectionForm.target
  try {
    const payload = buildQuickCollectionPayload()
    const created = quickCollectionForm.kind === 'image'
      ? await createAdminImageCollection(payload)
      : await createAdminCollection(payload)
    const option = {
      value: created.id,
      label: created.name
    }
    if (quickCollectionForm.kind === 'image') {
      pushOption(imageCollectionOptions, option)
    } else {
      pushOption(collectionOptions, option)
    }
    pushSelectedCollectionValue(target, created.id)
    quickCollectionDialogVisible.value = false
    ElMessage.success(`${quickCollectionForm.kind === 'image' ? '图片合集' : '视频合集'}已创建`)
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '创建合集失败'))
  } finally {
    quickCollectionSaving.value = false
  }
}

function onUploadChange(file, files) {
  uploadFiles.value = Array.isArray(files) ? files.slice(-1) : []
}

function onUploadRemove(file, files) {
  uploadFiles.value = Array.isArray(files) ? files : []
}

function clearUploadForm() {
  uploadForm.title = ''
  uploadForm.default_description = ''
  uploadForm.default_tags = []
  uploadForm.default_video_collection_ids = []
  uploadForm.default_image_collection_ids = []
  uploadForm.has_password = false
  uploadForm.password = ''
  uploadFiles.value = []
  uploadRef.value?.clearFiles?.()
}

function openUploadDialog() {
  uploadDialogVisible.value = true
}

async function uploadArchive() {
  const input = uploadFiles.value[0]?.raw
  if (!(input instanceof File)) {
    ElMessage.warning('请选择一个压缩包文件')
    return
  }

  const formData = new FormData()
  formData.append('file', input)
  if (uploadForm.title.trim()) formData.append('title', uploadForm.title.trim())
  if (uploadForm.default_description.trim()) formData.append('default_description', uploadForm.default_description.trim())
  const defaultTags = normalizeTagSelection(uploadForm.default_tags)
  if (defaultTags.length > 0) {
    formData.append('default_tags', JSON.stringify(defaultTags))
  }
  const defaultVideoCollectionIDs = normalizeUUIDSelection(uploadForm.default_video_collection_ids)
  if (defaultVideoCollectionIDs.length > 0) {
    formData.append('default_video_collection_ids', JSON.stringify(defaultVideoCollectionIDs))
  }
  const defaultImageCollectionIDs = normalizeUUIDSelection(uploadForm.default_image_collection_ids)
  if (defaultImageCollectionIDs.length > 0) {
    formData.append('default_image_collection_ids', JSON.stringify(defaultImageCollectionIDs))
  }
  formData.append('has_password', uploadForm.has_password ? '1' : '0')
  if (uploadForm.has_password && uploadForm.password.trim()) {
    formData.append('password', uploadForm.password.trim())
  }

  uploadLoading.value = true
  try {
    const batch = await uploadAdminArchiveImport(formData)
    ElMessage.success('压缩包已上传')
    clearUploadForm()
    uploadDialogVisible.value = false
    await loadBatches()
    const opened = await router.push({ name: 'ArchiveImportWorkspace', params: { id: batch.id } }).then(() => true)
    if (!opened) {
      ElMessage.info('新批次已创建，可稍后在列表中继续处理')
    }
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '上传压缩包失败'))
    await loadBatches()
    const recoverableBatchID = String(error?.data?.id || '').trim()
    if (recoverableBatchID) {
      await openBatchDetail(recoverableBatchID)
    }
  } finally {
    uploadLoading.value = false
  }
}

function canDeleteArchiveBatch(batch) {
  return !!batch?.id && !['uploaded', 'extracting', 'processing'].includes(batch.status)
}

async function removeArchiveBatch(batch) {
  if (!batch?.id || !canDeleteArchiveBatch(batch)) return
  try {
    await ElMessageBox.confirm(
      `删除后会清空该批次的压缩包记录、文件清单和解包目录，但不会删除已经入库的视频或图片。确认删除“${batch.title || batch.original_filename}”吗？`,
      '删除批次',
      {
        type: 'warning',
        confirmButtonText: '删除',
        cancelButtonText: '取消',
        distinguishCancelAndClose: true
      }
    )
  } catch {
    return
  }

  deletingBatchID.value = batch.id
  try {
    await deleteAdminArchiveImportBatch(batch.id)
    if (String(selectedBatch.value?.id || '') === String(batch.id || '')) {
      selectedBatch.value = null
      selectedBatchFiles.value = []
      clearSelectedFileDraft()
      selectedFileIDs.value = []
      selectedFileIndexAnchor.value = -1
      batchDrawerVisible.value = false
    }
    await loadBatches()
    ElMessage.success('批次已删除')
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '删除批次失败'))
  } finally {
    deletingBatchID.value = ''
  }
}

async function saveSelectedFile() {
  if (!selectedFile.value?.id || selectedFileIDs.value.length !== 1) return
  const filenameModeActive = isArchiveFilenameDraftSnapshotCurrent(selectedFilenameDraftSnapshot.value, selectedFile.value)
  if (selectedFilenameDraftSnapshot.value && !filenameModeActive) {
    deactivateSelectedFilenameMode()
  }
  const metadataDraft = filenameModeActive ? captureSelectedFileMetadataDraft() : null
  fileSaving.value = true
  try {
    const saveSelectedImageLinks = async () => {
      if (selectedFile.value?.media_kind !== 'video') return
      await updateAdminArchiveImportFileImages(selectedFile.value.id, {
        image_file_ids: normalizeUUIDSelection(selectedFile.value.related_image_file_ids)
      })
    }
    const payload = {
      title: selectedFile.value.title || '',
      description: selectedFile.value.description || '',
      tags: normalizeTagSelection(selectedFile.value.tags),
      video_type: selectedFile.value.video_type || 'short',
      video_collection_ids: normalizeUUIDSelection(selectedFile.value.video_collection_ids),
        image_collection_ids: selectedFile.value.media_kind === 'video'
        ? normalizeUUIDSelection(selectedVideoImageCollectionIDs.value)
        : normalizeUUIDSelection(selectedFile.value.image_collection_ids)
    }
    if (filenameModeActive) {
      const filenamePayload = buildArchiveFilenameBatchPayload([selectedFile.value], {
        update_tags: true,
        tags: normalizeTagSelection(selectedFile.value.tags),
        update_video_type: true,
        video_type: selectedFile.value.video_type || 'short',
        update_video_collection_ids: true,
        video_collection_ids: normalizeUUIDSelection(selectedFile.value.video_collection_ids),
        update_image_collection_ids: true,
        image_collection_ids: normalizeUUIDSelection(selectedVideoImageCollectionIDs.value)
      })
      const outcome = await executeArchiveFilenameUpdate({
        submit: async () => {
          await batchUpdateAdminArchiveImportFiles(filenamePayload)
        },
        refresh: () => refreshBatchDetail({ skipConfirm: true }),
        isConflict: isArchiveFilenameTargetConflict,
        recoverConflict: async (error) => {
          ElMessage.warning(extractErrorMessage(error, '文件状态已变化，已刷新最新信息'))
          await refreshSelectedFilenameDraftAfterConflict(metadataDraft)
        }
      })
      if (outcome.status === 'success') {
        await saveSelectedImageLinks()
        selectedFileDialogVisible.value = false
        ElMessage.success('已保存文件信息')
        return
      }
      if (outcome.status === 'refresh_failed') {
        ElMessage.warning('文件信息已保存，但刷新失败，请手动刷新')
        return
      }
      if (outcome.status === 'conflict') return
      ElMessage.error(extractErrorMessage(outcome.error, '保存文件失败'))
      return
    }

    await updateAdminArchiveImportFile(selectedFile.value.id, payload)
    await saveSelectedImageLinks()
    const refreshed = await refreshBatchDetail({ skipConfirm: true })
    if (!refreshed) {
      ElMessage.warning('文件信息已保存，但刷新失败，请手动刷新')
      return
    }
    selectedFileDialogVisible.value = false
    ElMessage.success('已保存文件信息')
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '保存文件失败'))
  } finally {
    fileSaving.value = false
  }
}

function resetArchiveGroupForm() {
  archiveGroupForm.id = ''
  archiveGroupForm.name = ''
  archiveGroupForm.note = ''
  archiveGroupForm.media_kind = 'video'
  archiveGroupForm.title = ''
  archiveGroupForm.description = ''
  archiveGroupForm.tags = []
  archiveGroupForm.video_type = 'short'
  archiveGroupForm.video_collection_ids = []
  archiveGroupForm.image_collection_ids = []
}

function serializeArchiveGroupState() {
  return JSON.stringify({
    id: String(archiveGroupForm.id || ''),
    name: String(archiveGroupForm.name || '').trim(),
    note: String(archiveGroupForm.note || '').trim(),
    media_kind: String(archiveGroupForm.media_kind || ''),
    title: String(archiveGroupForm.title || ''),
    description: String(archiveGroupForm.description || ''),
    tags: [...normalizeTagSelection(archiveGroupForm.tags)].sort(),
    video_type: String(archiveGroupForm.video_type || ''),
    video_collection_ids: [...normalizeUUIDSelection(archiveGroupForm.video_collection_ids)].sort(),
    image_collection_ids: [...normalizeUUIDSelection(archiveGroupForm.image_collection_ids)].sort()
  })
}

function captureArchiveGroupSnapshot() {
  archiveGroupSnapshot.value = serializeArchiveGroupState()
}

function fillArchiveGroupForm(group) {
  resetArchiveGroupForm()
  archiveGroupForm.id = String(group?.id || '')
  archiveGroupForm.name = String(group?.name || '')
  archiveGroupForm.note = String(group?.note || '')
  archiveGroupForm.media_kind = String(group?.media_kind || 'video') || 'video'
  archiveGroupForm.title = String(group?.title || '')
  archiveGroupForm.description = String(group?.description || '')
  archiveGroupForm.tags = normalizeTagSelection(group?.tags || [])
  archiveGroupForm.video_type = String(group?.video_type || 'short') || 'short'
  archiveGroupForm.video_collection_ids = normalizeUUIDSelection(group?.video_collection_ids || [])
  archiveGroupForm.image_collection_ids = normalizeUUIDSelection(group?.image_collection_ids || [])
}

async function confirmArchiveGroupDialogClose() {
  if (!archiveGroupDirty.value) return true
  try {
    await ElMessageBox.confirm('未保存的分组修改将会丢失，确认关闭吗？', '确认关闭', {
      type: 'warning',
      confirmButtonText: '确认丢弃',
      cancelButtonText: '继续编辑'
    })
    return true
  } catch (_) {
    return false
  }
}

function handleArchiveGroupDialogClosed() {
  archiveGroupSourceFileIDs.value = []
  resetArchiveGroupForm()
  captureArchiveGroupSnapshot()
}

async function requestArchiveGroupDialogClose() {
  if (await confirmArchiveGroupDialogClose()) {
    archiveGroupDialogVisible.value = false
  }
}

function handleArchiveGroupDialogBeforeClose(done) {
  confirmArchiveGroupDialogClose().then((confirmed) => {
    if (confirmed) {
      done()
    }
  })
}

async function setArchiveGroupFilter(groupID) {
  const nextGroupID = normalizeArchiveGroupFilter(groupID)
  if (nextGroupID === activeGroupFilter.value) return true
  if (!(await confirmDiscardUnsavedFileChanges('确认切换分组'))) {
    return false
  }
  activeGroupFilter.value = nextGroupID
  syncArchiveFileSelection([], -1)
  return true
}

async function openArchiveGroupFiles(groupID) {
  await setArchiveGroupFilter(groupID)
}

async function openCreateArchiveGroupDialog() {
  if (!canCreateArchiveGroup.value) return
  archiveGroupDialogMode.value = 'create'
  archiveGroupSourceFileIDs.value = selectedBatchFilesForActions.value.map((file) => String(file.id || '')).filter(Boolean)
  resetArchiveGroupForm()
  archiveGroupForm.media_kind = selectedMediaKind.value || 'video'
  captureArchiveGroupSnapshot()
  archiveGroupDialogVisible.value = true
  if (archiveGroupForm.media_kind === 'video') {
    loadTagSuggestions('')
    loadCollectionSuggestions('')
    loadImageCollectionSuggestions('')
  } else {
    loadImageCollectionSuggestions('')
  }
}

async function openEditArchiveGroupDialog(group) {
  if (!group?.id || group.id === ARCHIVE_GROUP_FILTER_UNGROUPED) return
  archiveGroupDialogMode.value = 'edit'
  archiveGroupSourceFileIDs.value = []
  fillArchiveGroupForm(group)
  captureArchiveGroupSnapshot()
  archiveGroupDialogVisible.value = true
  if (archiveGroupForm.media_kind === 'video') {
    loadTagSuggestions('')
    loadCollectionSuggestions('')
    loadImageCollectionSuggestions('')
  } else {
    loadImageCollectionSuggestions('')
  }
}

function buildArchiveGroupPayload() {
  return {
    name: String(archiveGroupForm.name || '').trim(),
    note: String(archiveGroupForm.note || '').trim(),
    title: archiveGroupForm.media_kind === 'video' || archiveGroupForm.media_kind === 'image'
      ? String(archiveGroupForm.title || '')
      : '',
    description: String(archiveGroupForm.description || ''),
    tags: archiveGroupForm.media_kind === 'video' ? normalizeTagSelection(archiveGroupForm.tags) : [],
    video_type: archiveGroupForm.media_kind === 'video' ? String(archiveGroupForm.video_type || 'short') : 'short',
    video_collection_ids: archiveGroupForm.media_kind === 'video'
      ? normalizeUUIDSelection(archiveGroupForm.video_collection_ids)
      : [],
    image_collection_ids: normalizeUUIDSelection(
      archiveGroupForm.media_kind === 'video'
        ? archiveGroupForm.image_collection_ids
        : archiveGroupForm.image_collection_ids
    )
  }
}

async function saveArchiveGroup() {
  if (!selectedBatch.value?.id) return
  const payload = buildArchiveGroupPayload()
  if (!payload.name) {
    ElMessage.warning('请输入分组名称')
    return
  }
  archiveGroupSaving.value = true
  try {
    let savedGroup = null
    if (archiveGroupDialogMode.value === 'create') {
      if (archiveGroupSourceFileIDs.value.length === 0) {
        ElMessage.warning('请先选中文件再创建分组')
        return
      }
      savedGroup = await createAdminArchiveImportGroup(selectedBatch.value.id, {
        ...payload,
        file_ids: archiveGroupSourceFileIDs.value
      })
      assignGroupTargetID.value = String(savedGroup?.id || '')
      activeGroupFilter.value = String(savedGroup?.id || ARCHIVE_GROUP_FILTER_ALL)
      ElMessage.success('分组已创建')
    } else {
      savedGroup = await updateAdminArchiveImportGroup(archiveGroupForm.id, payload)
      ElMessage.success('分组已更新')
    }
    archiveGroupDialogVisible.value = false
    await refreshBatchDetail({ skipConfirm: true })
    if (savedGroup?.id) {
      activeGroupFilter.value = String(savedGroup.id)
      assignGroupTargetID.value = String(savedGroup.id)
    }
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, archiveGroupDialogMode.value === 'create' ? '创建分组失败' : '保存分组失败'))
  } finally {
    archiveGroupSaving.value = false
  }
}

async function assignSelectedFilesToGroup() {
  if (!selectedBatch.value?.id || !canAssignSelectedFilesToGroup.value) return
  archiveGroupSaving.value = true
  try {
    await assignAdminArchiveImportGroupFiles(assignGroupTargetID.value, {
      file_ids: selectedBatchFilesForActions.value.map((file) => String(file.id || '')).filter(Boolean)
    })
    await refreshBatchDetail({ skipConfirm: true })
    ElMessage.success('已加入分组')
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '加入分组失败'))
  } finally {
    archiveGroupSaving.value = false
  }
}

async function removeSelectedFilesFromGroup() {
  if (!selectedBatch.value?.id || !canRemoveSelectedFilesFromGroup.value) return
  archiveGroupSaving.value = true
  try {
    await removeAdminArchiveImportGroupFiles(selectedBatch.value.id, {
      file_ids: selectedBatchFilesForActions.value.map((file) => String(file.id || '')).filter(Boolean)
    })
    await refreshBatchDetail({ skipConfirm: true })
    ElMessage.success('已移出分组')
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '移出分组失败'))
  } finally {
    archiveGroupSaving.value = false
  }
}

async function processArchiveGroupCard(group) {
  if (!group?.id) return
  if (group.id === ARCHIVE_GROUP_FILTER_UNGROUPED) {
    const fileIDs = group.files.filter((file) => canProcessArchiveFile(file)).map((file) => file.id)
    if (fileIDs.length === 0) {
      ElMessage.warning('当前未分组区块里没有可处理文件')
      return
    }
    if (!(await setArchiveGroupFilter(ARCHIVE_GROUP_FILTER_UNGROUPED))) {
      return
    }
    if (!(await requestArchiveFileSelection(fileIDs, fileIDs.length > 0 ? findArchiveFileIndex(fileIDs[0]) : -1))) {
      return
    }
    await processSelectedArchiveFiles()
    return
  }
  processingBatch.value = true
  try {
    await processAdminArchiveImportGroup(group.id)
    await refreshBatchDetail({ skipConfirm: true })
    ElMessage.success(`已处理分组“${group.name}”中的可处理文件`)
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '处理分组失败'))
  } finally {
    processingBatch.value = false
  }
}

async function removeArchiveGroup(group) {
  if (!group?.id || group.id === ARCHIVE_GROUP_FILTER_UNGROUPED) return
  try {
    await ElMessageBox.confirm(
      `删除分组“${group.name}”后，组内文件会回到未分组，但不会删除文件记录。确认继续吗？`,
      '删除分组',
      {
        type: 'warning',
        confirmButtonText: '删除',
        cancelButtonText: '取消'
      }
    )
  } catch (_) {
    return
  }

  archiveGroupSaving.value = true
  try {
    await deleteAdminArchiveImportGroup(group.id)
    if (String(activeGroupFilter.value || '') === String(group.id || '')) {
      activeGroupFilter.value = ARCHIVE_GROUP_FILTER_ALL
    }
    if (String(assignGroupTargetID.value || '') === String(group.id || '')) {
      assignGroupTargetID.value = ''
    }
    await refreshBatchDetail({ skipConfirm: true })
    ElMessage.success('分组已删除')
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '删除分组失败'))
  } finally {
    archiveGroupSaving.value = false
  }
}

function resetBatchEditForm() {
  batchEditForm.title_mode = 'none'
  batchEditForm.title = ''
  batchEditForm.description_enabled = false
  batchEditForm.description = ''
  batchEditForm.tags_enabled = false
  batchEditForm.tags = []
  batchEditForm.video_type_enabled = false
  batchEditForm.video_type = 'short'
  batchEditForm.video_collection_enabled = false
  batchEditForm.video_collection_ids = []
  batchEditForm.video_image_collection_enabled = false
  batchEditForm.video_image_collection_ids = []
  batchEditForm.image_collection_enabled = false
  batchEditForm.image_collection_ids = []
}

function serializeBatchEditState() {
  return JSON.stringify({
    title_mode: batchEditForm.title_mode,
    title: String(batchEditForm.title || ''),
    description_enabled: batchEditForm.description_enabled,
    description: String(batchEditForm.description || ''),
    tags_enabled: batchEditForm.tags_enabled,
    tags: [...normalizeTagSelection(batchEditForm.tags)].sort(),
    video_type_enabled: batchEditForm.video_type_enabled,
    video_type: String(batchEditForm.video_type || ''),
    video_collection_enabled: batchEditForm.video_collection_enabled,
    video_collection_ids: [...normalizeUUIDSelection(batchEditForm.video_collection_ids)].sort(),
    video_image_collection_enabled: batchEditForm.video_image_collection_enabled,
    video_image_collection_ids: [...normalizeUUIDSelection(batchEditForm.video_image_collection_ids)].sort(),
    image_collection_enabled: batchEditForm.image_collection_enabled,
    image_collection_ids: [...normalizeUUIDSelection(batchEditForm.image_collection_ids)].sort()
  })
}

function captureBatchEditSnapshot() {
  batchEditSnapshot.value = serializeBatchEditState()
}

function onBatchTitleModeChange(mode) {
  if (mode !== 'filename') return
  batchEditForm.description_enabled = false
  batchEditForm.description = ''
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

async function requestBatchEditClose() {
  if (await confirmBatchEditClose()) {
    batchEditDialogVisible.value = false
  }
}

function handleBatchEditBeforeClose(done) {
  confirmBatchEditClose().then((confirmed) => {
    if (confirmed) {
      done()
    }
  })
}

async function openBatchEditDialog() {
  if (!canOpenBatchEdit.value) return
  resetBatchEditForm()
  captureBatchEditSnapshot()
  batchEditDialogVisible.value = true
  if (selectedMediaKind.value === 'video') {
    loadTagSuggestions('')
    loadCollectionSuggestions('')
    loadImageCollectionSuggestions('')
  } else if (selectedMediaKind.value === 'image') {
    loadImageCollectionSuggestions('')
  }
}

function buildBatchEditPayloadForFile(file) {
  const current = normalizeArchiveFileState(file)
  const payload = {
    title: archiveFileProcessKind(file) === 'video' && batchEditForm.title_mode === 'uniform'
      ? String(batchEditForm.title || '')
      : current.title || '',
    description: batchEditForm.description_enabled ? batchEditForm.description : (current.description || ''),
    tags: archiveFileProcessKind(file) === 'video'
      ? (batchEditForm.tags_enabled ? normalizeTagSelection(batchEditForm.tags) : normalizeTagSelection(current.tags))
      : [],
    video_type: archiveFileProcessKind(file) === 'video'
      ? (batchEditForm.video_type_enabled ? batchEditForm.video_type || 'short' : current.video_type || 'short')
      : current.video_type || 'short',
    video_collection_ids: archiveFileProcessKind(file) === 'video'
      ? (batchEditForm.video_collection_enabled
        ? normalizeUUIDSelection(batchEditForm.video_collection_ids)
        : normalizeUUIDSelection(current.video_collection_ids))
      : normalizeUUIDSelection(current.video_collection_ids),
    image_collection_ids: archiveFileProcessKind(file) === 'video'
      ? (batchEditForm.video_image_collection_enabled
        ? normalizeUUIDSelection(batchEditForm.video_image_collection_ids)
        : normalizeUUIDSelection(current.image_collection_ids))
      : (archiveFileProcessKind(file) === 'image'
          ? (batchEditForm.image_collection_enabled
            ? normalizeUUIDSelection(batchEditForm.image_collection_ids)
            : normalizeUUIDSelection(current.image_collection_ids))
          : normalizeUUIDSelection(current.image_collection_ids))
  }
  return payload
}

function buildArchiveFilenameBatchPatch() {
  return buildArchiveFilenameBatchOptionalPatch({
    tags_enabled: batchEditForm.tags_enabled,
    tags: normalizeTagSelection(batchEditForm.tags),
    video_type_enabled: batchEditForm.video_type_enabled,
    video_type: batchEditForm.video_type || 'short',
    video_collection_enabled: batchEditForm.video_collection_enabled,
    video_collection_ids: normalizeUUIDSelection(batchEditForm.video_collection_ids),
    video_image_collection_enabled: batchEditForm.video_image_collection_enabled,
        image_collection_ids: normalizeUUIDSelection(batchEditForm.video_image_collection_ids)
  })
}

async function saveArchiveFilenameBatchUpdate(targets) {
  if (!batchFilenamePreview.value.ok) {
    const issue = batchFilenamePreview.value.issues[0]
    ElMessage.error(issue
      ? `无法保存：${formatArchiveFilenameIssue(issue)}`
      : '所选视频无法按文件名替换标题')
    return
  }

  batchEditSaving.value = true
  try {
    const payload = buildArchiveFilenameBatchPayload(targets, buildArchiveFilenameBatchPatch())
    const outcome = await executeArchiveFilenameUpdate({
      submit: async () => {
        const result = await batchUpdateAdminArchiveImportFiles(payload)
        return result
      },
      refresh: () => refreshBatchDetail({ skipConfirm: true }),
      isConflict: isArchiveFilenameTargetConflict,
      recoverConflict: async (error) => {
        ElMessage.warning(extractErrorMessage(error, '文件状态已变化，已刷新批次详情'))
        await refreshBatchDetail({ skipConfirm: true })
      }
    })
    if (outcome.status === 'refresh_failed') {
      ElMessage.warning('更新已提交，但刷新失败，请手动刷新')
      return
    }
    if (outcome.status === 'conflict') return
    if (outcome.status === 'success') {
      const apiUpdatedCount = outcome.data?.updated_count
      const updatedCount = Number.isInteger(apiUpdatedCount)
        && apiUpdatedCount >= 0
        && apiUpdatedCount <= targets.length
        ? apiUpdatedCount
        : targets.length
      batchEditDialogVisible.value = false
      ElMessage.success(`已更新 ${updatedCount} 个视频`)
      return
    }
    ElMessage.error(extractErrorMessage(outcome.error, '按文件名批量更新失败'))
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '按文件名批量更新失败'))
  } finally {
    batchEditSaving.value = false
  }
}

async function saveBatchEdit() {
  const targets = [...selectedBatchFilesForActions.value]
  if (targets.length <= 1 || batchEditSaving.value || !canOpenBatchEdit.value) return

  if (batchEditForm.title_mode === 'filename') {
    await saveArchiveFilenameBatchUpdate(targets)
    return
  }

  let changedFieldCount = 0
  if (selectedMediaKind.value === 'video' && batchEditForm.title_mode === 'uniform') changedFieldCount += 1
  if (batchEditForm.description_enabled) changedFieldCount += 1
  if (selectedMediaKind.value === 'video' && batchEditForm.tags_enabled) changedFieldCount += 1
  if (selectedMediaKind.value === 'video' && batchEditForm.video_type_enabled) changedFieldCount += 1
  if (selectedMediaKind.value === 'video' && batchEditForm.video_collection_enabled) changedFieldCount += 1
  if (selectedMediaKind.value === 'video' && batchEditForm.video_image_collection_enabled) changedFieldCount += 1
  if (selectedMediaKind.value === 'image' && batchEditForm.image_collection_enabled) changedFieldCount += 1

  if (changedFieldCount === 0) {
    ElMessage.warning('请至少勾选一个要批量修改的字段')
    return
  }

  batchEditSaving.value = true
  try {
    let successCount = 0
    let failureCount = 0
    for (const file of targets) {
      try {
        await updateAdminArchiveImportFile(file.id, buildBatchEditPayloadForFile(file))
        successCount += 1
      } catch (_) {
        failureCount += 1
      }
    }
    const refreshed = await refreshBatchDetail({ skipConfirm: true })
    if (!refreshed) {
      ElMessage.warning('更新已提交，但刷新失败，请手动刷新')
      return
    }
    batchEditDialogVisible.value = false
    if (failureCount > 0) {
      ElMessage.warning(`批量修改完成：成功 ${successCount} 项，失败 ${failureCount} 项`)
    } else {
      ElMessage.success(`已批量更新 ${successCount} 项`)
    }
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '批量修改失败'))
  } finally {
    batchEditSaving.value = false
  }
}

async function processSelectedArchiveFiles() {
  const selectedFiles = [...selectedBatchFilesForActions.value]
  if (selectedFiles.length === 0) {
    ElMessage.warning('请先勾选要处理的文件')
    return
  }
  if (hasMixedSelectedMediaKinds.value) {
    ElMessage.warning('当前同时选中了视频和图片，请先按媒体类型拆开处理')
    return
  }
  if (selectedContainsUnsupportedKinds.value) {
    ElMessage.warning('当前选择包含非视频/图片项，无法批量处理')
    return
  }

  const processable = [...selectedProcessableFiles.value]
  if (processable.length === 0) {
    ElMessage.warning('当前选择里没有可处理的文件')
    return
  }

  processingBatch.value = true
  try {
    let processedCount = 0
    let failedCount = 0
    const remainingSelectedIDs = selectedFiles
      .filter((file) => !canProcessArchiveFile(file))
      .map((file) => String(file.id || ''))

    for (const file of processable) {
      try {
        await processAdminArchiveImportFile(file.id)
        processedCount += 1
      } catch (_) {
        failedCount += 1
        remainingSelectedIDs.push(String(file.id || ''))
      }
    }

    await refreshBatchDetail({ skipConfirm: true })
    syncArchiveFileSelection(remainingSelectedIDs, remainingSelectedIDs.length === 1 ? findArchiveFileIndex(remainingSelectedIDs[0]) : -1)

    const skippedCount = selectedFiles.length - processable.length
    if (failedCount > 0 || skippedCount > 0) {
      const parts = [`成功 ${processedCount}`]
      if (failedCount > 0) parts.push(`失败 ${failedCount}`)
      if (skippedCount > 0) parts.push(`跳过 ${skippedCount}`)
      ElMessage.warning(`批量处理完成：${parts.join('，')}`)
      return
    }
    ElMessage.success(`已处理 ${processedCount} 个文件`)
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '批量处理失败'))
  } finally {
    processingBatch.value = false
  }
}

async function runExpandArchiveNestedArchives() {
  if (!selectedBatch.value?.id) return
  expandNestedLoading.value = true
  try {
    await expandAdminArchiveImportNestedArchives(selectedBatch.value.id, {
      password: String(expandNestedPassword.value || '').trim()
    })
    expandNestedPassword.value = ''
    ElMessage.success('\u5df2\u7ee7\u7eed\u89e3\u538b\u5d4c\u5957\u538b\u7f29\u5305')
    await refreshBatchDetail({ skipConfirm: true })
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '\u7ee7\u7eed\u89e3\u538b\u5d4c\u5957\u538b\u7f29\u5305\u5931\u8d25'))
    await refreshBatchDetail({ skipConfirm: true })
  } finally {
    expandNestedLoading.value = false
  }
}

async function runRetryExtract() {
  if (!selectedBatch.value?.id) return
  const password = String(retryExtractPassword.value || '').trim()
  if (selectedBatch.value.status === 'needs_password' && !password) {
    ElMessage.warning('请输入密码后再重试')
    return
  }
  const encodingMode = batchSupportsEncodingRetry(selectedBatch.value)
    ? String(retryExtractEncodingMode.value || 'auto').trim().toLowerCase() || 'auto'
    : 'auto'
  processingBatch.value = true
  try {
    await retryAdminArchiveImportExtract(selectedBatch.value.id, {
      password,
      encoding_mode: encodingMode
    })
    retryExtractPassword.value = ''
    ElMessage.success('已重新解包')
    await refreshBatchDetail({ skipConfirm: true })
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '重试解包失败'))
    await refreshBatchDetail({ skipConfirm: true })
  } finally {
    processingBatch.value = false
  }
}

async function confirmBatchDrawerClose() {
  return confirmDiscardUnsavedFileChanges('确认关闭')
}

async function requestBatchDrawerClose() {
  if (await confirmBatchDrawerClose()) {
    batchDrawerVisible.value = false
  }
}

function handleBatchDrawerBeforeClose(done) {
  confirmBatchDrawerClose().then((confirmed) => {
    if (confirmed) {
      done()
    }
  })
}

function handleBatchDrawerClosed() {
  selectedFileIDs.value = []
  selectedFileIndexAnchor.value = -1
  clearSelectedFileDraft()
  selectedFileDialogVisible.value = false
  retryExtractPassword.value = ''
  retryExtractEncodingMode.value = 'auto'
  selectedBatchGroups.value = []
  activeGroupFilter.value = ARCHIVE_GROUP_FILTER_ALL
  assignGroupTargetID.value = ''
  archiveGroupDialogVisible.value = false
}

async function confirmSelectedFileDialogClose() {
  return confirmDiscardUnsavedFileChanges('确认关闭')
}

async function requestSelectedFileDialogClose() {
  if (await confirmSelectedFileDialogClose()) {
    selectedFileDialogVisible.value = false
  }
}

function handleSelectedFileDialogBeforeClose(done) {
  confirmSelectedFileDialogClose().then((confirmed) => {
    if (confirmed) {
      done()
    }
  })
}

function handleSelectedFileDialogClosed() {
  syncSelectedFileFromCurrentRow()
}

async function searchTags(keyword = '') {
  if (!keyword) {
    const data = await getAdminPopularVideoTags({ limit: 5 })
    const items = data.items || []
    return items
      .map((item) => String(item.tag || '').trim().toLowerCase())
      .filter((tag) => tag !== '')
  }

  const data = await getAdminVideoTags({ q: keyword, limit: 12 })
  return (data.items || [])
    .map((item) => String(item.tag || '').trim().toLowerCase())
    .filter((tag) => tag !== '')
}

async function searchCollections(keyword = '') {
  const data = await getAdminCollections({
    q: keyword,
    active: 1,
    page: 1,
    page_size: 20
  })
  return (data.items || []).map((item) => ({
    value: item.id,
    label: item.name
  }))
}

async function searchImageCollections(keyword = '') {
  const data = await getAdminImageCollections({
    q: keyword,
    active: 1,
    page: 1,
    page_size: 20
  })
  return (data.items || []).map((item) => ({
    value: item.id,
    label: item.name
  }))
}

function selectedArchiveTagValues() {
  return [
    ...normalizeTagSelection(uploadForm.default_tags),
    ...normalizeTagSelection(selectedFile.value?.tags),
    ...normalizeTagSelection(batchEditForm.tags),
    ...normalizeTagSelection(archiveGroupForm.tags)
  ]
}

function selectedArchiveCollectionValues() {
  return [
    ...normalizeUUIDSelection(uploadForm.default_video_collection_ids),
    ...normalizeUUIDSelection(selectedFile.value?.video_collection_ids),
    ...normalizeUUIDSelection(batchEditForm.video_collection_ids),
    ...normalizeUUIDSelection(archiveGroupForm.video_collection_ids)
  ]
}

function selectedArchiveImageCollectionValues() {
  return [
    ...normalizeUUIDSelection(uploadForm.default_image_collection_ids),
    ...normalizeUUIDSelection(selectedFile.value?.image_collection_ids),
    ...normalizeUUIDSelection(batchEditForm.video_image_collection_ids),
    ...normalizeUUIDSelection(batchEditForm.image_collection_ids),
    ...normalizeUUIDSelection(archiveGroupForm.image_collection_ids)
  ]
}

const loadTagSuggestions = createRemoteSuggestionLoader({
  fetcher: searchTags,
  getOptions: () => filterRemoteOptionsByValues(tagOptions.value, selectedArchiveTagValues()),
  setOptions: (next) => {
    tagOptions.value = next
  },
  setLoading: (next) => {
    loadingTags.value = next
  },
  mergeOptions: mergeRemoteStringOptions
})

const loadCollectionSuggestions = createRemoteSuggestionLoader({
  fetcher: searchCollections,
  getOptions: () => filterRemoteOptionsByValues(
    collectionOptions.value,
    selectedArchiveCollectionValues(),
    (item) => item?.value
  ),
  setOptions: (next) => {
    collectionOptions.value = next
  },
  setLoading: (next) => {
    loadingCollections.value = next
  },
  mergeOptions: mergeRemoteValueOptions
})

const loadImageCollectionSuggestions = createRemoteSuggestionLoader({
  fetcher: searchImageCollections,
  getOptions: () => filterRemoteOptionsByValues(
    imageCollectionOptions.value,
    selectedArchiveImageCollectionValues(),
    (item) => item?.value
  ),
  setOptions: (next) => {
    imageCollectionOptions.value = next
  },
  setLoading: (next) => {
    loadingImageCollections.value = next
  },
  mergeOptions: mergeRemoteValueOptions
})

async function returnToToolbox() {
  if (!(await confirmDiscardUnsavedFileChanges('确认离开'))) {
    return
  }
  router.push('/toolbox')
}

onMounted(async () => {
  window.addEventListener('resize', updateViewportWidth)
  await loadBatches()
  loadTagSuggestions('')
  loadCollectionSuggestions('')
  loadImageCollectionSuggestions('')
})

onUnmounted(() => {
  window.removeEventListener('resize', updateViewportWidth)
})

const nextBatch = computed(() => batches.value.find(batchNeedsAction))
const batchFilter = ref(0)
const visibleBatches = computed(() => {
  if (batchFilter.value === 1) return batches.value.filter(batchNeedsAction)
  if (batchFilter.value === 2) return batches.value.filter(batch => ['needs_password', 'needs_encoding'].includes(batch.status))
  if (batchFilter.value === 3) return batches.value.filter(batch => batch.status === 'processing')
  return batches.value
})
</script>

<template>
  <main class="tool-workspace archive-import-tool" data-density="form">
    <div class="tool-workspace__inner">
      <div class="tool-workspace__topbar">
        <el-button :icon="Back" @click="returnToToolbox">返回工具箱</el-button>
      </div>

      <PageHeader title="压缩包导入" subtitle="先继续处理已有批次；需要新建批次时，再从上传弹窗进入。">
        <template #actions>
          <el-button :icon="RefreshRight" :loading="loading" @click="loadBatches">刷新批次</el-button>
          <el-button type="primary" :icon="UploadFilled" @click="openUploadDialog">上传压缩包</el-button>
        </template>
      </PageHeader>

      <section class="batch-centre work-stack">
        <div v-if="nextBatch" class="work-bar resume-batch">
          <div>
            <small>最近待继续 · {{ batchStatusLabel(nextBatch.status) }}</small>
            <h2>{{ nextBatch.title || nextBatch.original_filename }}</h2>
          </div>
          <el-button type="primary" @click="openBatchDetail(nextBatch.id)">继续处理</el-button>
        </div>
        <div class="work-controls batch-browse" aria-label="压缩包批次摘要">
          <button v-for="(card, index) in overviewCards" :key="card.key" type="button" :aria-pressed="batchFilter === index"
            @click="batchFilter = index">{{ card.label }} <b>{{ card.value }}</b></button>
        </div>
        <p class="archive-overview-note">按上传时间倒序；待继续处理包含待处理、失败或待纠偏批次；待纠偏可补密码或确认编码后继续解包；处理中表示后台仍在解包或入库。</p>
      </section>

      <SectionCard class="archive-batch-panel" data-density="compact">
        <template #title>批次列表</template>
        <template #description>从这里继续处理已有批次。点击卡片后会打开批次详情抽屉；上传新包不再挤占主界面。</template>

        <EmptyState v-if="!batches.length" title="暂无压缩包批次" description="上传一个压缩包后，批次会出现在这里。">
          <template #action>
            <el-button type="primary" :icon="UploadFilled" @click="openUploadDialog">上传压缩包</el-button>
          </template>
        </EmptyState>

        <EmptyState v-else-if="!visibleBatches.length" title="此状态暂无批次">
          <template #action><el-button @click="batchFilter = 0">全部批次</el-button></template>
        </EmptyState>
        <div v-else class="archive-batch-grid">
          <button
            v-for="batch in visibleBatches"
            :key="batch.id"
            type="button"
            class="archive-batch-card"
            :class="{ 'is-active': selectedBatch?.id === batch.id && batchDrawerVisible }"
            @click="openBatchDetail(batch.id)"
          >
            <div class="archive-batch-card__head">
              <div class="archive-batch-card__copy">
                <strong>{{ batch.title || batch.original_filename }}</strong>
                <span>{{ batch.original_filename }}</span>
              </div>
              <el-tag effect="plain" size="small" :type="batchStatusType(batch.status)">{{ batchStatusLabel(batch.status) }}</el-tag>
            </div>

            <div class="archive-batch-card__stats">
              <div>
                <span>处理进度</span>
                <strong class="tabular-num">{{ formatBatchProgress(batch) }}</strong>
              </div>
              <div>
                <span>上传时间</span>
                <strong>{{ formatDateTime(batch.created_at) }}</strong>
              </div>
            </div>

            <div class="archive-batch-card__footer">
              <span>{{ batchNeedsAction(batch) ? '仍有待继续处理项' : '可直接查看批次记录' }}</span>
              <div class="archive-batch-card__actions">
                <el-button size="small" text @click.stop="openBatchDetail(batch.id)">继续处理</el-button>
                <el-button
                  v-if="canDeleteArchiveBatch(batch)"
                  size="small"
                  type="danger"
                  text
                  :icon="Delete"
                  :loading="deletingBatchID === batch.id"
                  @click.stop="removeArchiveBatch(batch)"
                >
                  删除
                </el-button>
              </div>
            </div>
          </button>
        </div>
      </SectionCard>

      <el-drawer
        v-model="batchDrawerVisible"
        class="archive-batch-drawer"
        title="批次详情"
        direction="rtl"
        :size="batchDrawerSize"
        destroy-on-close
        :show-close="false"
        :before-close="handleBatchDrawerBeforeClose"
        @closed="handleBatchDrawerClosed"
        data-density="form"
      >
        <template #header="{ close, titleId, titleClass }">
          <AdminDrawerHeader title="批次详情" :title-id="titleId" :title-class="titleClass" :close="close" />
        </template>
        <div v-if="selectedBatch" class="archive-drawer">
          <section class="archive-drawer__hero">
            <div class="archive-drawer__hero-copy">
              <span class="archive-drawer__eyebrow">当前批次</span>
              <h2>{{ selectedBatch.title || selectedBatch.original_filename }}</h2>
              <p>{{ selectedBatch.original_filename }} · {{ selectedBatch.archive_format }}</p>
            </div>
            <div class="archive-drawer__hero-actions">
              <el-button :loading="batchDetailLoading" @click="refreshBatchDetail">刷新详情</el-button>
              <el-button v-if="canRetryArchiveExtract(selectedBatch)" :loading="processingBatch" @click="runRetryExtract">重试解包</el-button>
              <el-button v-if="canExpandArchiveNestedArchives(selectedBatch)" :loading="expandNestedLoading" @click="runExpandArchiveNestedArchives">继续解压嵌套包</el-button>
            </div>
          </section>

          <section class="archive-batch-summary">
            <div><span>状态</span><strong>{{ batchStatusLabel(selectedBatch.status) }}</strong></div>
            <div><span>解包编码</span><strong>{{ currentBatchEncodingSummary(selectedBatch) }}</strong></div>
            <div><span>总项</span><strong class="tabular-num">{{ selectedBatch.total_entries }}</strong></div>
            <div><span>可处理</span><strong class="tabular-num">{{ selectedBatch.processable_entries }}</strong></div>
            <div><span>已处理</span><strong class="tabular-num">{{ selectedBatch.processed_entries }}</strong></div>
            <div><span>失败</span><strong class="tabular-num">{{ selectedBatch.failed_entries }}</strong></div>
            <div><span>视频项</span><strong class="tabular-num">{{ currentBatchVideoCount }}</strong></div>
            <div><span>图片项</span><strong class="tabular-num">{{ currentBatchImageCount }}</strong></div>
            <div><span>上传时间</span><strong>{{ formatDateTime(selectedBatch.created_at) }}</strong></div>
          </section>

          <el-alert
            v-if="selectedBatch.last_error"
            type="warning"
            :closable="false"
            :title="selectedBatch.last_error"
            class="archive-inline-alert"
          />

          <el-alert
            v-if="selectedBatch.status === 'extracting'"
            type="info"
            :closable="false"
            title="压缩包正在后台解包，完成后详情会自动刷新"
            class="archive-inline-alert"
          />

          <SectionCard v-if="canRetryArchiveExtract(selectedBatch)" dense class="archive-password-card">
            <template #title>纠偏后继续解包</template>
            <template #description>
              {{
                selectedBatch.status === 'failed'
                  ? '当前批次解包失败。可先补充密码（如已加密）后重试；ZIP 批次也可确认条目名编码。'
                  : selectedBatch.status === 'needs_password'
                    ? '当前批次在等待管理员重新输入密码；ZIP 批次也可以顺手确认条目名编码模式。'
                    : '当前批次在等待管理员确认 ZIP 条目名编码。默认先走自动判定，必要时改用 UTF-8 或 GBK / CP936。'
              }}
            </template>
            <div class="archive-password-card__form">
              <el-input
                v-model="retryExtractPassword"
                type="password"
                show-password
                :placeholder="selectedBatch.status === 'failed' ? '解包失败的批次如有密码请输入' : selectedBatch.status === 'needs_password' ? '请输入压缩包密码' : '如需补密码可一并填写'"
              />
              <el-select
                v-if="batchSupportsEncodingRetry(selectedBatch)"
                v-model="retryExtractEncodingMode"
                class="archive-password-card__encoding"
              >
                <el-option
                  v-for="item in archiveEncodingModeOptions"
                  :key="item.value"
                  :label="item.label"
                  :value="item.value"
                />
              </el-select>
              <el-button type="primary" :loading="processingBatch" @click="runRetryExtract">重试解包</el-button>
            </div>
          </SectionCard>

          <SectionCard v-if="canExpandArchiveNestedArchives(selectedBatch)" dense class="archive-password-card">
            <template #title>继续解压嵌套包</template>
            <template #description>
              当前批次还有未成功解压的嵌套压缩包。已入库的媒体不会被重建，新解压出的文件会补充到当前批次。若嵌套包有密码，请在下方填写；如使用分组工作区，请重新加载或重新生成分组以纳入新文件。
            </template>
            <div class="archive-password-card__form">
              <el-input
                v-model="expandNestedPassword"
                type="password"
                show-password
                placeholder="嵌套包密码（如有）"
              />
              <el-button type="primary" :loading="expandNestedLoading" @click="runExpandArchiveNestedArchives">开始继续解压</el-button>
            </div>
          </SectionCard>

          <SectionCard class="archive-group-panel">
            <template #title>分组工作区</template>
            <template #description>未分组固定置顶；先多选文件，再创建、加入或移出分组。</template>
            <template #actions>
              <div class="archive-group-panel__actions">
                <el-button @click="openArchiveGroupFiles(ARCHIVE_GROUP_FILTER_ALL)">全部文件</el-button>
                <el-select
                  v-model="assignGroupTargetID"
                  class="archive-group-panel__select"
                  clearable
                  filterable
                  placeholder="选择目标分组"
                >
                  <el-option v-for="group in archiveGroupOptions" :key="group.value" :label="group.label" :value="group.value" />
                </el-select>
                <el-button type="primary" :icon="Plus" :disabled="!canCreateArchiveGroup" @click="openCreateArchiveGroupDialog">创建分组</el-button>
                <el-button :disabled="!canAssignSelectedFilesToGroup" :loading="archiveGroupSaving" @click="assignSelectedFilesToGroup">加入分组</el-button>
                <el-button :disabled="!canRemoveSelectedFilesFromGroup" :loading="archiveGroupSaving" @click="removeSelectedFilesFromGroup">移出分组</el-button>
              </div>
            </template>

            <div class="archive-group-toolbar">
              <div class="archive-group-toolbar__selection">
                <strong>当前查看：{{ currentArchiveGroupScopeLabel }}</strong>
                <span>未分组、真实分组和全部文件共用同一份选择集；切换区块会清空当前勾选。</span>
              </div>
            </div>

            <div class="archive-file-tree" role="tree" aria-label="压缩包文件系统">
              <div
                v-for="row in archiveFileTreeRows"
                :key="row.kind === 'file' ? `file-${row.file.id}` : `dir-${row.path}`"
                class="archive-file-tree__row"
                :class="{
                  'is-file': row.kind === 'file',
                  'is-directory': row.kind === 'directory',
                  'is-selected': row.kind === 'file' && String(selectedFile?.id || '') === String(row.file.id || '')
                }"
                :style="{ '--tree-depth': row.depth }"
                role="treeitem"
                @click="row.kind === 'file' ? openArchiveFileEditor(row.file) : openArchiveGroupFiles(row.groupID || ARCHIVE_GROUP_FILTER_ALL)"
              >
                <span class="archive-file-tree__branch" aria-hidden="true"></span>
                <component :is="row.kind === 'directory' ? FolderOpened : (row.file.media_kind === 'video' ? VideoCamera : Picture)" class="archive-file-tree__icon" />
                <span class="archive-file-tree__name">{{ row.name }}</span>
                <span v-if="row.kind === 'directory'" class="archive-file-tree__stats">视频 {{ row.videoCount }} · 图片 {{ row.imageCount }}</span>
                <el-tag v-else size="small" effect="plain" :type="row.file.status === 'failed' ? 'danger' : row.file.status === 'ready' || row.file.status === 'existing' ? 'success' : 'info'">
                  {{ fileStatusLabel(row.file.status) }}
                </el-tag>
              </div>
            </div>

            <div class="archive-group-grid">
              <article
                v-for="group in archiveGroupCards"
                :key="group.id"
                class="archive-group-card"
                :class="{ 'is-active': String(activeGroupFilter || '') === String(group.id || '') }"
              >
                <div class="archive-group-card__head">
                  <div class="archive-group-card__copy">
                    <strong>{{ group.name }}</strong>
                    <span>{{ group.id === ARCHIVE_GROUP_FILTER_UNGROUPED ? '未归入任何真实分组' : (group.note || '分组默认值由此统一继承') }}</span>
                  </div>
                  <el-tag size="small" effect="plain">{{ group.id === ARCHIVE_GROUP_FILTER_UNGROUPED ? '未分组' : archiveGroupMediaKindLabel(group.media_kind) }}</el-tag>
                </div>

                <div class="archive-group-card__stats">
                  <div>
                    <span>成员</span>
                    <strong class="tabular-num">{{ group.total_count }}</strong>
                  </div>
                  <div>
                    <span>未入库</span>
                    <strong class="tabular-num">{{ group.pending_count }}</strong>
                  </div>
                  <div>
                    <span>已入库</span>
                    <strong class="tabular-num">{{ group.imported_count }}</strong>
                  </div>
                </div>

                <div class="archive-group-card__footer">
                  <span>{{ group.id === ARCHIVE_GROUP_FILTER_UNGROUPED ? '可直接处理未分组文件' : '可直接处理该组内仍未入库的文件' }}</span>
                  <div class="archive-group-card__actions">
                    <el-button size="small" text @click.stop="openArchiveGroupFiles(group.id)">
                      {{ String(activeGroupFilter || '') === String(group.id || '') ? '正在查看' : '查看文件' }}
                    </el-button>
                    <el-button
                      size="small"
                      text
                      :icon="CircleCheck"
                      :loading="processingBatch && String(activeGroupFilter || '') === String(group.id || '')"
                      @click.stop="processArchiveGroupCard(group)"
                    >
                      处理
                    </el-button>
                    <el-button v-if="group.id !== ARCHIVE_GROUP_FILTER_UNGROUPED" size="small" text :icon="EditPen" @click.stop="openEditArchiveGroupDialog(group)">编辑</el-button>
                    <el-button v-if="group.id !== ARCHIVE_GROUP_FILTER_UNGROUPED" size="small" type="danger" text :icon="Delete" :loading="archiveGroupSaving" @click.stop="removeArchiveGroup(group)">删除</el-button>
                  </div>
                </div>
              </article>
            </div>
          </SectionCard>

          <SectionCard class="archive-file-panel" data-density="compact">
            <template #title>文件清单</template>
            <template #description>优先看路径、状态和类型，再决定是否按类型拆开勾选、批量编辑或批量处理；当前视图为“{{ currentArchiveGroupScopeLabel }}”。</template>
            <template #actions>
              <el-segmented v-model="fileSortMode" class="archive-file-sort" :options="fileSortOptions" />
            </template>

            <div class="archive-file-toolbar">
              <div class="archive-file-toolbar__selection">
                <strong>已选 {{ selectedBatchFileCount }} 项</strong>
                <span>点击文件行会切换为单选精修；左侧勾选位支持多选和 Shift 连选。分组切换会清空当前勾选。</span>
              </div>
              <div class="archive-file-toolbar__actions">
                <el-button size="small" @click="selectArchiveFilesByKind('video')">全选视频</el-button>
                <el-button size="small" @click="selectArchiveFilesByKind('image')">全选图片</el-button>
                <el-button size="small" :disabled="selectedBatchFileCount === 0" @click="clearArchiveFileSelection">清空选择</el-button>
              </div>
            </div>

            <el-alert
              v-if="selectionAlert.title"
              :type="selectionAlert.type"
              :closable="false"
              :title="selectionAlert.title"
              class="archive-inline-alert"
            />

            <div class="archive-file-list">
              <div
                v-for="file in displayedBatchFiles"
                :key="file.id"
                class="archive-file-item"
                :class="{ 'is-active': selectedFileIDs.length === 1 && selectedFileIDs[0] === String(file.id), 'is-selected': selectedFileIDs.includes(String(file.id)), 'has-reason': file.reason }"
                role="button"
                tabindex="0"
                @click="onArchiveFileRowClick(file)"
                @keydown.enter.prevent="onArchiveFileRowClick(file)"
                @keydown.space.prevent="onArchiveFileRowClick(file)"
              >
                <span
                  class="archive-file-item__selection"
                  :class="{ 'is-selected': selectedFileIDs.includes(String(file.id)) }"
                  role="button"
                  tabindex="0"
                  :aria-label="selectedFileIDs.includes(String(file.id)) ? '取消选择文件' : '选择文件'"
                  @click.stop="onArchiveFileSelectToggle(file, $event)"
                  @keydown.enter.stop.prevent="onArchiveFileSelectToggle(file, $event)"
                  @keydown.space.stop.prevent="onArchiveFileSelectToggle(file, $event)"
                >
                  <el-icon v-if="selectedFileIDs.includes(String(file.id))"><Check /></el-icon>
                </span>

                <div class="archive-file-item__copy">
                  <strong>{{ file.relative_path }}</strong>
                  <span class="archive-file-item__meta">{{ formatArchiveFileType(file) }}</span>
                  <span class="archive-file-item__group">分组：{{ file.group_name || '未分组' }}</span>
                  <span class="archive-file-item__submeta">{{ formatFileSize(file.file_size) }}</span>
                  <el-tooltip
                    v-if="file.reason"
                    :content="formatArchiveReason(file.reason)"
                    trigger="focus"
                    placement="top"
                  >
                    <span class="archive-file-item__reason" tabindex="0">{{ formatArchiveReason(file.reason) }}</span>
                  </el-tooltip>
                </div>

                <div class="archive-file-item__aside">
                  <el-button
                    v-if="canEditArchiveFile(file)"
                    size="small"
                    text
                    type="primary"
                    class="archive-file-item__edit"
                    @click.stop="openArchiveFileEditor(file)"
                  >
                    编辑
                  </el-button>
                  <span class="archive-file-item__status">
                    <el-tag size="small" effect="plain" :type="fileStatusType(file.status)">{{ fileStatusLabel(file.status) }}</el-tag>
                  </span>
                </div>
              </div>
            </div>
          </SectionCard>

          <SectionCard dense class="archive-selection-card">
            <template #title>当前操作模式</template>
            <template #description>
              <template v-if="selectedFileIDs.length === 0">先从文件清单里勾选一组同类型文件，再走批量编辑或批量处理；需要例外修正时，直接点文件行右侧“编辑”。</template>
              <template v-else-if="selectedFileIDs.length === 1">当前已单选 1 个文件；如需例外修正，请点该文件行右侧“编辑”，处理动作仍走下方主动作区。</template>
              <template v-else>当前是多选模式；批量编辑和批量处理继续走下方主动作区，单文件弹窗不在这里打开。</template>
            </template>
          </SectionCard>
        </div>
        <template v-if="selectedFileIDs.length > 0" #footer>
          <BulkActionBar :count="selectedFileIDs.length" :actions="bulkActions" />
        </template>
      </el-drawer>

      <el-dialog
        v-model="selectedFileDialogVisible"
        :title="selectedFileDialogTitle"
        width="min(94vw, 720px)"
        destroy-on-close
        :before-close="handleSelectedFileDialogBeforeClose"
        @closed="handleSelectedFileDialogClosed"
        data-density="form"
      >
        <div v-if="!selectedFile" class="archive-file-editor__empty">
          <span>正在准备当前文件信息…</span>
        </div>

        <el-form v-else label-width="96px" class="archive-file-editor__form">
          <el-form-item label="相对路径"><el-input :model-value="selectedFile.relative_path" disabled /></el-form-item>
          <el-form-item label="文件类型"><el-input :model-value="formatArchiveFileType(selectedFile)" disabled /></el-form-item>
          <el-form-item v-if="selectedFile.reason" label="跳过原因">
            <el-input :model-value="formatArchiveReason(selectedFile.reason)" disabled />
          </el-form-item>
          <el-form-item label="视频类型" v-if="selectedFile.media_kind === 'video'">
            <el-select v-model="selectedFile.video_type" style="width: 100%">
              <el-option label="短视频" value="short" />
              <el-option label="电影" value="movie" />
              <el-option label="AV" value="av" />
            </el-select>
          </el-form-item>
          <el-form-item label="标题">
            <div class="archive-title-input">
              <el-input v-model="selectedFile.title" @input="deactivateSelectedFilenameMode" />
              <el-button
                v-if="canReplaceArchiveFilenameTitle(selectedFile)"
                :icon="DocumentCopy"
                @click="applySelectedFilenameTitleDraft"
              >使用文件名</el-button>
            </div>
          </el-form-item>
          <el-form-item label="说明">
            <el-input
              v-model="selectedFile.description"
              type="textarea"
              :rows="3"
              @input="deactivateSelectedFilenameMode"
            />
          </el-form-item>
          <el-form-item label="标签" v-if="selectedFile.media_kind === 'video'">
            <el-select
              v-model="selectedFile.tags"
              multiple
              filterable
              remote
              reserve-keyword
              allow-create
              default-first-option
              clearable
              :remote-method="loadTagSuggestions"
              :loading="loadingTags"
              placeholder="可选择或输入标签"
              style="width: 100%"
            >
              <el-option v-for="tag in tagOptions" :key="tag" :label="tag" :value="tag" />
            </el-select>
          </el-form-item>
          <el-form-item label="视频合集" v-if="selectedFile.media_kind === 'video'">
            <div class="collection-picker">
              <el-select
                v-model="selectedFile.video_collection_ids"
                class="collection-picker__select"
                multiple
                filterable
                remote
                reserve-keyword
                clearable
                default-first-option
                collapse-tags
                collapse-tags-tooltip
                :remote-method="loadCollectionSuggestions"
                :loading="loadingCollections"
                placeholder="可选，可多选"
              >
                <el-option
                  v-for="collection in collectionOptions"
                  :key="collection.value"
                  :label="collection.label"
                  :value="collection.value"
                />
              </el-select>
              <el-button class="collection-picker__button" @click="openCreateVideoCollection('file-video')">新建视频合集</el-button>
            </div>
          </el-form-item>
          <el-form-item label="视频关联的图片合集" v-if="selectedFile.media_kind === 'video'">
            <div class="collection-picker">
              <el-select
                v-model="selectedVideoImageCollectionIDs"
                class="collection-picker__select"
                filterable
                remote
                reserve-keyword
                clearable
                default-first-option
                :remote-method="loadImageCollectionSuggestions"
                :loading="loadingImageCollections"
                placeholder="可选，可多选"
              >
                <el-option
                  v-for="collection in imageCollectionOptions"
                  :key="collection.value"
                  :label="collection.label"
                  :value="collection.value"
                />
              </el-select>
              <el-button class="collection-picker__button" @click="openCreateImageCollection('file-video-image')">新建图片合集</el-button>
            </div>
          </el-form-item>
          <el-form-item label="关联图片文件" v-if="selectedFile.media_kind === 'video'">
            <el-select
              v-model="selectedFile.related_image_file_ids"
              multiple
              filterable
              clearable
              collapse-tags
              collapse-tags-tooltip
              placeholder="默认关联同目录全部图片，可手动调整"
              style="width: 100%"
            >
              <el-option
                v-for="imageFile in selectedFileImageCandidates"
                :key="imageFile.id"
                :label="imageFile.relative_path"
                :value="imageFile.id"
              />
            </el-select>
          </el-form-item>
          <el-form-item label="图片合集" v-if="selectedFile.media_kind === 'image'">
            <div class="collection-picker">
              <el-select
                v-model="selectedFile.image_collection_ids"
                class="collection-picker__select"
                multiple
                filterable
                remote
                reserve-keyword
                clearable
                default-first-option
                collapse-tags
                collapse-tags-tooltip
                :remote-method="loadImageCollectionSuggestions"
                :loading="loadingImageCollections"
                placeholder="可选，可多选"
              >
                <el-option
                  v-for="collection in imageCollectionOptions"
                  :key="collection.value"
                  :label="collection.label"
                  :value="collection.value"
                />
              </el-select>
              <el-button class="collection-picker__button" @click="openCreateImageCollection('file-image')">新建图片合集</el-button>
            </div>
          </el-form-item>
        </el-form>

        <template #footer>
          <el-button @click="requestSelectedFileDialogClose">取消</el-button>
          <el-button type="primary" :loading="fileSaving" @click="saveSelectedFile">保存文件</el-button>
        </template>
      </el-dialog>

      <el-dialog
        v-model="uploadDialogVisible"
        title="上传压缩包"
        width="min(94vw, 760px)"
        destroy-on-close
        data-density="form"
      >
        <div class="archive-upload-dialog">
          <p class="archive-upload-dialog__lead">支持密码包；上传成功后会自动打开新批次详情，并自动继续解压嵌套压缩包。</p>

          <el-upload
            ref="uploadRef"
            v-model:file-list="uploadFiles"
            drag
            :auto-upload="false"
            :limit="1"
            :show-file-list="true"
            accept=".zip,.rar,.7z"
            :on-change="onUploadChange"
            :on-remove="onUploadRemove"
          >
            <el-icon class="archive-upload-dialog__icon"><UploadFilled /></el-icon>
            <div class="archive-upload-dialog__hint">拖拽或点击选择压缩包文件</div>
            <div class="archive-upload-dialog__subhint">仅支持 zip、rar、7z</div>
          </el-upload>

          <el-form label-width="116px" class="archive-upload-form">
            <el-form-item label="视频默认标题"><el-input v-model="uploadForm.title" placeholder="可不填，默认取压缩包文件名" /></el-form-item>
            <el-form-item label="默认说明"><el-input v-model="uploadForm.default_description" type="textarea" :rows="2" /></el-form-item>
            <el-form-item label="默认标签">
              <el-select
                v-model="uploadForm.default_tags"
                multiple
                filterable
                remote
                reserve-keyword
                allow-create
                default-first-option
                clearable
                :remote-method="loadTagSuggestions"
                :loading="loadingTags"
                placeholder="可选择或输入标签"
                style="width: 100%"
              >
                <el-option v-for="tag in tagOptions" :key="tag" :label="tag" :value="tag" />
              </el-select>
            </el-form-item>
            <el-form-item label="默认视频合集">
              <div class="collection-picker">
                <el-select
                  v-model="uploadForm.default_video_collection_ids"
                  class="collection-picker__select"
                  multiple
                  filterable
                  remote
                  reserve-keyword
                  clearable
                  default-first-option
                  collapse-tags
                  collapse-tags-tooltip
                  :remote-method="loadCollectionSuggestions"
                  :loading="loadingCollections"
                  placeholder="可选，可多选"
                >
                  <el-option
                    v-for="collection in collectionOptions"
                    :key="collection.value"
                    :label="collection.label"
                    :value="collection.value"
                  />
                </el-select>
                <el-button class="collection-picker__button" @click="openCreateVideoCollection('upload-video')">新建视频合集</el-button>
              </div>
            </el-form-item>
            <el-form-item label="默认图片合集">
              <div class="collection-picker">
                <el-select
                  v-model="uploadForm.default_image_collection_ids"
                  class="collection-picker__select"
                  multiple
                  filterable
                  remote
                  reserve-keyword
                  clearable
                  default-first-option
                  collapse-tags
                  collapse-tags-tooltip
                  :remote-method="loadImageCollectionSuggestions"
                  :loading="loadingImageCollections"
                  placeholder="可选，可多选"
                >
                  <el-option
                    v-for="collection in imageCollectionOptions"
                    :key="collection.value"
                    :label="collection.label"
                    :value="collection.value"
                  />
                </el-select>
                <el-button class="collection-picker__button" @click="openCreateImageCollection('upload-image')">新建图片合集</el-button>
              </div>
            </el-form-item>
            <el-form-item label="有密码">
              <el-switch v-model="uploadForm.has_password" />
            </el-form-item>
            <el-form-item v-if="uploadForm.has_password" label="压缩包密码">
              <el-input v-model="uploadForm.password" type="password" show-password placeholder="由管理员填写密码" />
            </el-form-item>
          </el-form>
        </div>

        <template #footer>
          <el-button @click="uploadDialogVisible = false">取消</el-button>
          <el-button :disabled="uploadLoading" @click="clearUploadForm">清空表单</el-button>
          <el-button type="primary" :loading="uploadLoading" @click="uploadArchive">上传压缩包</el-button>
        </template>
      </el-dialog>

      <el-dialog
        v-model="batchEditDialogVisible"
        :title="batchEditDialogTitle"
        width="min(94vw, 720px)"
        destroy-on-close
        :before-close="handleBatchEditBeforeClose"
        @closed="handleBatchEditClosed"
        data-density="form"
      >
        <el-form label-width="112px" class="archive-batch-edit-form">
          <SectionCard dense>
            <template #title>应用范围</template>
            <el-form-item :label="batchEditTargetLabel">
              <el-tag type="info">共 {{ selectedBatchFilesForActions.length }} 项</el-tag>
            </el-form-item>
          </SectionCard>

          <SectionCard dense>
            <template #title>批量字段</template>
            <template v-if="selectedMediaKind === 'video'">
              <el-form-item label="标题处理" class="archive-title-mode-item">
                <div class="archive-title-mode-control">
                  <el-segmented
                    v-model="batchEditForm.title_mode"
                    class="archive-title-mode"
                    :options="batchTitleModeOptions"
                    @change="onBatchTitleModeChange"
                  />
                  <el-input
                    v-if="batchEditForm.title_mode === 'uniform'"
                    v-model="batchEditForm.title"
                    placeholder="统一覆盖为同一个标题；留空回到视频默认标题"
                  />

                  <div v-if="batchEditForm.title_mode === 'filename'" class="archive-title-preview">
                    <p class="archive-title-preview__summary">
                      共 {{ batchFilenamePreview.total }} 个视频
                      <span v-if="batchFilenamePreview.remaining > 0">，另有 {{ batchFilenamePreview.remaining }} 项未展示</span>
                    </p>
                    <ul v-if="batchFilenamePreview.items.length > 0" class="archive-title-preview__list">
                      <li
                        v-for="item in batchFilenamePreview.items"
                        :key="item.id"
                        class="archive-title-preview__row"
                      >
                        <div>
                          <span>原标题</span>
                          <strong>{{ item.old_title || '（空标题）' }}</strong>
                        </div>
                        <div>
                          <span>新标题</span>
                          <strong>{{ item.new_title }}</strong>
                        </div>
                      </li>
                    </ul>
                    <ul v-if="batchFilenameIssuePreview.items.length > 0" class="archive-title-preview__issues">
                      <li v-for="issue in batchFilenameIssuePreview.items" :key="`${issue.id}:${issue.relative_path}:${issue.message}`">
                        <strong>{{ issue.relative_path || issue.id || '未知文件' }}</strong>
                        <span>{{ issue.message }}</span>
                      </li>
                    </ul>
                    <p v-if="batchFilenameIssuePreview.remaining > 0" class="archive-title-preview__issue-summary">
                      另有 {{ batchFilenameIssuePreview.remaining }} 项问题未展示
                    </p>
                  </div>
                </div>
              </el-form-item>
            </template>

            <el-form-item>
              <el-checkbox
                v-model="batchEditForm.description_enabled"
                :disabled="batchEditForm.title_mode === 'filename'"
              >说明</el-checkbox>
              <el-input
                v-model="batchEditForm.description"
                :disabled="batchEditForm.title_mode === 'filename' || !batchEditForm.description_enabled"
                type="textarea"
                :rows="3"
                placeholder="统一覆盖为同一份说明"
              />
            </el-form-item>

            <template v-if="selectedMediaKind === 'video'">
              <el-form-item>
                <el-checkbox v-model="batchEditForm.tags_enabled">标签</el-checkbox>
                <el-select
                  v-model="batchEditForm.tags"
                  :disabled="!batchEditForm.tags_enabled"
                  multiple
                  filterable
                  remote
                  reserve-keyword
                  allow-create
                  default-first-option
                  clearable
                  collapse-tags
                  collapse-tags-tooltip
                  placeholder="统一覆盖为同一组标签"
                  style="width: 100%"
                  :remote-method="loadTagSuggestions"
                  :loading="loadingTags"
                >
                  <el-option v-for="tag in tagOptions" :key="tag" :label="tag" :value="tag" />
                </el-select>
              </el-form-item>
              <el-form-item>
                <el-checkbox v-model="batchEditForm.video_type_enabled">视频类型</el-checkbox>
                <el-select v-model="batchEditForm.video_type" :disabled="!batchEditForm.video_type_enabled" style="width: 100%">
                  <el-option label="短视频" value="short" />
                  <el-option label="电影" value="movie" />
                      <el-option label="AV" value="av" />
                </el-select>
              </el-form-item>
              <el-form-item>
                <el-checkbox v-model="batchEditForm.video_collection_enabled">视频合集</el-checkbox>
                <el-select
                  v-model="batchEditForm.video_collection_ids"
                  :disabled="!batchEditForm.video_collection_enabled"
                  multiple
                  filterable
                  remote
                  reserve-keyword
                  clearable
                  collapse-tags
                  collapse-tags-tooltip
                  placeholder="统一覆盖为同一组视频合集"
                  style="width: 100%"
                  :remote-method="loadCollectionSuggestions"
                  :loading="loadingCollections"
                >
                  <el-option
                    v-for="collection in collectionOptions"
                    :key="collection.value"
                    :label="collection.label"
                    :value="collection.value"
                  />
                </el-select>
              </el-form-item>
              <el-form-item>
                <el-checkbox v-model="batchEditForm.video_image_collection_enabled">视频关联的图片合集</el-checkbox>
                <el-select
                  v-model="batchEditVideoImageCollectionIDs"
                  :disabled="!batchEditForm.video_image_collection_enabled"
                  multiple
                  filterable
                  remote
                  reserve-keyword
                  clearable
                  placeholder="统一覆盖为同一组图片合集"
                  style="width: 100%"
                  :remote-method="loadImageCollectionSuggestions"
                  :loading="loadingImageCollections"
                >
                  <el-option
                    v-for="collection in imageCollectionOptions"
                    :key="collection.value"
                    :label="collection.label"
                    :value="collection.value"
                  />
                </el-select>
              </el-form-item>
            </template>

            <template v-else-if="selectedMediaKind === 'image'">
              <el-form-item>
                <el-checkbox v-model="batchEditForm.image_collection_enabled">图片入库后加入的合集</el-checkbox>
                <el-select
                  v-model="batchEditForm.image_collection_ids"
                  :disabled="!batchEditForm.image_collection_enabled"
                  multiple
                  filterable
                  remote
                  reserve-keyword
                  clearable
                  collapse-tags
                  collapse-tags-tooltip
                  placeholder="统一覆盖为同一组图片合集"
                  style="width: 100%"
                  :remote-method="loadImageCollectionSuggestions"
                  :loading="loadingImageCollections"
                >
                  <el-option
                    v-for="collection in imageCollectionOptions"
                    :key="collection.value"
                    :label="collection.label"
                    :value="collection.value"
                  />
                </el-select>
              </el-form-item>
            </template>
          </SectionCard>
        </el-form>

        <template #footer>
          <el-button @click="requestBatchEditClose">取消</el-button>
          <el-button
            type="primary"
            :loading="batchEditSaving"
            :disabled="batchEditForm.title_mode === 'filename' && !batchFilenamePreview.ok"
            @click="saveBatchEdit"
          >保存批量修改</el-button>
        </template>
      </el-dialog>

      <el-dialog
        v-model="archiveGroupDialogVisible"
        :title="archiveGroupDialogTitle"
        width="min(94vw, 720px)"
        destroy-on-close
        :before-close="handleArchiveGroupDialogBeforeClose"
        @closed="handleArchiveGroupDialogClosed"
        data-density="form"
      >
        <el-form label-width="112px" class="archive-group-form">
          <SectionCard dense>
            <template #title>分组信息</template>
            <el-form-item label="来源" v-if="archiveGroupDialogMode === 'create'">
              <el-tag type="info">已选 {{ archiveGroupSourceFileIDs.length }} 个{{ archiveGroupForm.media_kind === 'image' ? '图片' : '视频' }}</el-tag>
            </el-form-item>
            <el-form-item label="媒体类型">
              <el-input :model-value="archiveGroupForm.media_kind === 'image' ? '图片' : '视频'" disabled />
            </el-form-item>
            <el-form-item label="分组名称">
              <el-input v-model="archiveGroupForm.name" placeholder="同一批次内不可重复" />
            </el-form-item>
            <el-form-item label="分组备注">
              <el-input v-model="archiveGroupForm.note" type="textarea" :rows="2" placeholder="可选，仅用于管理员回看" />
            </el-form-item>
          </SectionCard>

          <SectionCard dense>
            <template #title>分组默认值</template>
            <template #description>组内未做文件级覆盖的字段，会跟随这里的默认值。</template>
            <el-form-item label="默认标题">
              <el-input v-model="archiveGroupForm.title" placeholder="留空时回到批次级默认标题" />
            </el-form-item>
            <el-form-item label="默认说明">
              <el-input v-model="archiveGroupForm.description" type="textarea" :rows="3" placeholder="留空时回到批次级默认说明" />
            </el-form-item>

            <template v-if="archiveGroupForm.media_kind === 'video'">
              <el-form-item label="默认标签">
                <el-select
                  v-model="archiveGroupForm.tags"
                  multiple
                  filterable
                  remote
                  reserve-keyword
                  allow-create
                  default-first-option
                  clearable
                  collapse-tags
                  collapse-tags-tooltip
                  :remote-method="loadTagSuggestions"
                  :loading="loadingTags"
                  placeholder="可选择或输入标签"
                  style="width: 100%"
                >
                  <el-option v-for="tag in tagOptions" :key="tag" :label="tag" :value="tag" />
                </el-select>
              </el-form-item>
              <el-form-item label="默认视频类型">
                <el-select v-model="archiveGroupForm.video_type" style="width: 100%">
                  <el-option label="短视频" value="short" />
                  <el-option label="电影" value="movie" />
                      <el-option label="AV" value="av" />
                </el-select>
              </el-form-item>
              <el-form-item label="默认视频合集">
                <el-select
                  v-model="archiveGroupForm.video_collection_ids"
                  multiple
                  filterable
                  remote
                  reserve-keyword
                  clearable
                  collapse-tags
                  collapse-tags-tooltip
                  placeholder="可选，可多选"
                  style="width: 100%"
                  :remote-method="loadCollectionSuggestions"
                  :loading="loadingCollections"
                >
                  <el-option
                    v-for="collection in collectionOptions"
                    :key="collection.value"
                    :label="collection.label"
                    :value="collection.value"
                  />
                </el-select>
              </el-form-item>
            </template>

            <el-form-item v-if="archiveGroupForm.media_kind === 'video'" label="默认图片合集">
              <el-select
                v-model="archiveGroupForm.image_collection_ids"
                multiple
                filterable
                remote
                reserve-keyword
                clearable
                placeholder="可选，可多选"
                style="width: 100%"
                :remote-method="loadImageCollectionSuggestions"
                :loading="loadingImageCollections"
              >
                <el-option
                  v-for="collection in imageCollectionOptions"
                  :key="collection.value"
                  :label="collection.label"
                  :value="collection.value"
                />
              </el-select>
            </el-form-item>

            <el-form-item v-else label="默认图片合集">
              <el-select
                v-model="archiveGroupForm.image_collection_ids"
                multiple
                filterable
                remote
                reserve-keyword
                clearable
                collapse-tags
                collapse-tags-tooltip
                placeholder="可选，可多选"
                style="width: 100%"
                :remote-method="loadImageCollectionSuggestions"
                :loading="loadingImageCollections"
              >
                <el-option
                  v-for="collection in imageCollectionOptions"
                  :key="collection.value"
                  :label="collection.label"
                  :value="collection.value"
                />
              </el-select>
            </el-form-item>
          </SectionCard>
        </el-form>

        <template #footer>
          <el-button @click="requestArchiveGroupDialogClose">取消</el-button>
          <el-button type="primary" :loading="archiveGroupSaving" @click="saveArchiveGroup">
            {{ archiveGroupDialogMode === 'create' ? '创建分组' : '保存分组' }}
          </el-button>
        </template>
      </el-dialog>

      <el-dialog
        v-model="quickCollectionDialogVisible"
        :title="quickCollectionDialogTitle"
        width="min(94vw, 560px)"
        destroy-on-close
        data-density="form"
      >
        <el-form label-width="104px" class="quick-collection-form">
          <el-form-item :label="quickCollectionForm.kind === 'image' ? '图片合集名称' : '视频合集名称'">
            <el-input v-model="quickCollectionForm.name" placeholder="请输入合集名称" @keyup.enter="saveQuickCollection" />
          </el-form-item>
          <el-form-item label="合集简介">
            <el-input v-model="quickCollectionForm.description" type="textarea" :rows="3" placeholder="可选，简介用于后台识别" />
          </el-form-item>
        </el-form>

        <template #footer>
          <el-button @click="quickCollectionDialogVisible = false">取消</el-button>
          <el-button type="primary" :loading="quickCollectionSaving" @click="saveQuickCollection">创建并选中</el-button>
        </template>
      </el-dialog>
    </div>
  </main>
</template>

<style scoped>
.tool-workspace {
  min-width: 0;
  min-height: 100vh;
  min-height: 100dvh;
  overflow-x: clip;
  background: var(--bg-canvas);
}

.tool-workspace__inner {
  display: grid;
  min-width: 0;
  width: min(100%, 84rem);
  margin: 0 auto;
  padding: var(--space-6);
  gap: var(--space-5);
}

.tool-workspace__topbar {
  display: flex;
  align-items: center;
  justify-content: flex-start;
}

.archive-overview-note {
  margin: 0;
  color: var(--text-secondary);
  font-size: var(--text-small);
  line-height: var(--leading-small);
  overflow-wrap: anywhere;
}

.archive-drawer,
.archive-file-editor__form,
.archive-upload-dialog,
.archive-upload-form,
.archive-batch-edit-form,
.archive-group-form,
.quick-collection-form {
  min-width: 0;
  max-width: 100%;
}

:global(.archive-batch-drawer .el-drawer__close-btn) {
  width: 36px;
  height: 36px;
  min-width: 36px;
  min-height: 36px;
}

.archive-batch-panel {
  min-width: 0;
}

.archive-batch-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(19rem, 1fr));
  gap: var(--space-3);
}

.archive-batch-card {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
  padding: var(--space-4);
  border: 1px solid var(--line-soft);
  border-radius: var(--radius-lg);
  background: var(--bg-surface-muted);
  text-align: left;
  color: var(--text-primary);
  cursor: pointer;
  transition: border-color var(--motion-duration-base) var(--motion-easing-standard),
    background-color var(--motion-duration-base) var(--motion-easing-standard),
    box-shadow var(--motion-duration-base) var(--motion-easing-standard),
    transform var(--motion-duration-fast) var(--motion-easing-standard);
}

.archive-batch-card:hover,
.archive-batch-card:focus-visible,
.archive-batch-card.is-active {
  border-color: var(--ink);
  background: var(--bg-surface);
  box-shadow: var(--shadow-sm);
}

.archive-batch-card:focus-visible {
  outline: 3px solid var(--line-focus);
  outline-offset: 2px;
}

.archive-batch-card__head,
.archive-batch-card__footer {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-3);
}

.archive-batch-card__copy {
  display: grid;
  min-width: 0;
  gap: var(--space-1);
}

.archive-batch-card__copy strong,
.archive-batch-card__copy span {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.archive-batch-card__copy strong {
  color: var(--text-primary);
  font-size: var(--text-body);
  line-height: var(--leading-body);
}

.archive-batch-card__copy span,
.archive-batch-card__footer span {
  color: var(--text-secondary);
  font-size: var(--text-small);
  line-height: var(--leading-small);
}

.archive-batch-card__stats {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3);
}

.archive-batch-card__stats div {
  display: grid;
  gap: var(--space-1);
  min-width: 0;
}

.archive-batch-card__stats span {
  color: var(--text-muted);
  font-size: var(--text-caption);
}

.archive-batch-card__stats strong {
  min-width: 0;
  color: var(--text-primary);
  font-size: var(--text-small);
  line-height: var(--leading-small);
}

.archive-batch-card__actions {
  display: inline-flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: var(--space-1);
}

.archive-drawer {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.archive-drawer__hero {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-4);
  padding: var(--space-4);
  border: 1px solid var(--line-soft);
  border-radius: var(--radius-lg);
  background: var(--bg-surface-muted);
}

.archive-drawer__hero-copy {
  display: grid;
  gap: var(--space-1);
  min-width: 0;
}

.archive-drawer__hero-copy h2,
.archive-drawer__hero-copy p {
  margin: 0;
  overflow-wrap: anywhere;
}

.archive-drawer__hero-copy h2 {
  color: var(--text-primary);
  font-size: var(--text-h1);
  line-height: var(--leading-h1);
  font-weight: 600;
}

.archive-drawer__hero-copy p {
  color: var(--text-secondary);
  font-size: var(--text-small);
  line-height: var(--leading-small);
}

.archive-drawer__eyebrow {
  color: var(--text-muted);
  font-size: var(--text-caption);
  line-height: var(--leading-caption);
  font-weight: 600;
}

.archive-drawer__hero-actions {
  display: inline-flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: var(--space-2);
}

.archive-batch-summary {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(10rem, 1fr));
  gap: var(--space-3);
}

.archive-batch-summary div {
  display: grid;
  gap: var(--space-1);
  padding: var(--space-3) var(--space-4);
  border: 1px solid var(--line-soft);
  border-radius: var(--radius-md);
  background: var(--bg-surface-muted);
}

.archive-batch-summary span {
  color: var(--text-muted);
  font-size: var(--text-caption);
}

.archive-batch-summary strong {
  min-width: 0;
  color: var(--text-primary);
  overflow-wrap: anywhere;
}

.archive-inline-alert {
  margin: 0;
}

.archive-password-card__form {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto auto;
  gap: var(--space-2);
  align-items: start;
}

.archive-password-card__encoding {
  width: 160px;
}

.archive-group-panel,
.archive-file-panel,
.archive-selection-card {
  min-width: 0;
}

.archive-group-panel__actions {
  display: inline-flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: var(--space-2);
}

.archive-group-panel__select {
  width: min(18rem, 100%);
}

.archive-group-toolbar {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-3);
}

.archive-group-toolbar__selection {
  display: grid;
  min-width: 0;
  gap: var(--space-1);
}

.archive-group-toolbar__selection strong {
  color: var(--text-primary);
  font-size: var(--text-body);
  line-height: var(--leading-body);
}

.archive-group-toolbar__selection span {
  color: var(--text-secondary);
  font-size: var(--text-small);
  line-height: var(--leading-small);
  overflow-wrap: anywhere;
}

.archive-group-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(16rem, 1fr));
  gap: var(--space-3);
}

.archive-file-tree {
  display: grid;
  gap: 1px;
  padding: var(--space-2) 0;
  border: 1px solid var(--line-soft);
  border-radius: var(--radius-md);
  background: var(--bg-surface-muted);
}

.archive-file-tree__row {
  position: relative;
  display: flex;
  align-items: center;
  min-height: 36px;
  gap: var(--space-2);
  padding: 5px var(--space-3) 5px calc(var(--space-3) + (var(--tree-depth) * 1.35rem));
  color: var(--text-secondary);
  cursor: pointer;
  transition: background-color var(--motion-duration-fast) var(--motion-easing-standard), color var(--motion-duration-fast) var(--motion-easing-standard);
}

.archive-file-tree__row:hover,
.archive-file-tree__row.is-selected {
  color: var(--text-primary);
  background: var(--bg-surface);
}

.archive-file-tree__row.is-directory {
  font-weight: 600;
}

.archive-file-tree__branch {
  position: absolute;
  top: 0;
  bottom: 0;
  left: calc(var(--space-3) + (var(--tree-depth) * 1.35rem) - 0.65rem);
  width: 1px;
  background: var(--line-soft);
}

.archive-file-tree__icon {
  flex: 0 0 auto;
  width: 16px;
  height: 16px;
  color: var(--text-muted);
}

.archive-file-tree__name {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.archive-file-tree__stats {
  margin-left: auto;
  color: var(--text-muted);
  font-size: var(--text-caption);
  white-space: nowrap;
}

.archive-group-card {
  display: grid;
  gap: var(--space-3);
  min-width: 0;
  padding: var(--space-4);
  border: 1px solid var(--line-soft);
  border-radius: var(--radius-lg);
  background: var(--bg-surface-muted);
  transition: border-color var(--motion-duration-base) var(--motion-easing-standard),
    background-color var(--motion-duration-base) var(--motion-easing-standard),
    box-shadow var(--motion-duration-base) var(--motion-easing-standard);
}

.archive-group-card.is-active {
  border-color: var(--ink);
  background: var(--bg-surface);
  box-shadow: var(--shadow-xs);
}

.archive-group-card__head,
.archive-group-card__footer {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-3);
}

.archive-group-card__copy {
  display: grid;
  min-width: 0;
  gap: var(--space-1);
}

.archive-group-card__copy strong {
  color: var(--text-primary);
  font-size: var(--text-body);
  line-height: var(--leading-body);
  overflow-wrap: anywhere;
}

.archive-group-card__copy span,
.archive-group-card__footer span {
  color: var(--text-secondary);
  font-size: var(--text-small);
  line-height: var(--leading-small);
  overflow-wrap: anywhere;
}

.archive-group-card__stats {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-2);
}

.archive-group-card__stats div {
  display: grid;
  gap: var(--space-1);
  min-width: 0;
}

.archive-group-card__stats span {
  color: var(--text-muted);
  font-size: var(--text-caption);
}

.archive-group-card__stats strong {
  color: var(--text-primary);
  font-size: var(--text-body);
  line-height: var(--leading-body);
}

.archive-group-card__actions {
  display: inline-flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: var(--space-1);
}

.archive-file-sort {
  min-width: 13rem;
}

.archive-file-sort :deep(.el-segmented__item) {
  min-height: var(--control-height);
}

.archive-file-toolbar {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-3);
}

.archive-file-toolbar__selection {
  display: grid;
  min-width: 0;
  gap: var(--space-1);
}

.archive-file-toolbar__selection strong {
  color: var(--text-primary);
  font-size: var(--text-body);
  line-height: var(--leading-body);
}

.archive-file-toolbar__selection span {
  color: var(--text-secondary);
  font-size: var(--text-small);
  line-height: var(--leading-small);
  overflow-wrap: anywhere;
}

.archive-file-toolbar__actions {
  display: inline-flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: var(--space-2);
}

.archive-file-list {
  display: grid;
  gap: var(--space-2);
}

.archive-file-item {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  align-items: center;
  gap: var(--space-3);
  width: 100%;
  min-height: var(--media-row-height);
  padding: var(--space-3) var(--space-4);
  border: 1px solid var(--line-soft);
  border-radius: var(--radius-md);
  background: var(--bg-surface-muted);
  color: var(--text-primary);
  text-align: left;
  cursor: pointer;
  transition: border-color var(--motion-duration-base) var(--motion-easing-standard),
    background-color var(--motion-duration-base) var(--motion-easing-standard),
    box-shadow var(--motion-duration-base) var(--motion-easing-standard);
}

.archive-file-item:hover,
.archive-file-item:focus-visible,
.archive-file-item.is-selected,
.archive-file-item.is-active {
  border-color: var(--ink);
  background: var(--bg-surface);
  box-shadow: var(--shadow-xs);
}

.archive-file-item:focus-visible {
  outline: 3px solid var(--line-focus);
  outline-offset: 2px;
}

.archive-file-item__selection {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: var(--control-height);
  height: var(--control-height);
  min-width: var(--control-height);
  min-height: var(--control-height);
  flex-basis: var(--control-height);
  border: 1px solid var(--line-strong);
  border-radius: var(--radius-sm);
  background: var(--bg-surface);
  color: var(--text-muted);
  box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--bg-surface) 80%, transparent);
  transition: border-color var(--motion-duration-fast) var(--motion-easing-standard),
    background-color var(--motion-duration-fast) var(--motion-easing-standard),
    color var(--motion-duration-fast) var(--motion-easing-standard);
}

.archive-file-item__selection:hover,
.archive-file-item__selection:focus-visible,
.archive-file-item__selection.is-selected {
  border-color: var(--ink);
  background: var(--bg-surface-strong);
}

.archive-file-item__selection:focus-visible {
  outline: 2px solid var(--line-focus);
  outline-offset: 2px;
}

.archive-file-item__copy {
  display: grid;
  min-width: 0;
  gap: 0.125rem;
}

.archive-file-item__copy strong,
.archive-file-item__copy span {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.archive-file-item__copy strong {
  color: var(--text-primary);
  font-size: var(--text-body);
  line-height: var(--leading-body);
}

.archive-file-item__meta {
  color: var(--text-secondary);
  font-size: var(--text-small);
  line-height: var(--leading-small);
}

.archive-file-item__group {
  color: var(--text-muted);
  font-size: var(--text-caption);
  line-height: var(--leading-caption);
}

.archive-file-item__submeta {
  color: var(--text-muted);
  font-size: var(--text-caption);
  line-height: var(--leading-caption);
}

.archive-file-item__reason {
  display: block;
  max-width: 100%;
  min-height: var(--control-height);
  overflow: hidden;
  color: var(--text-muted);
  font-size: var(--text-caption);
  line-height: var(--control-height);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.archive-file-item__reason:focus-visible {
  outline: 2px solid var(--line-focus);
  outline-offset: 2px;
}

.archive-file-item__aside {
  display: inline-flex;
  min-width: 0;
  max-width: 100%;
  align-items: center;
  justify-self: end;
  gap: var(--space-2);
}

.archive-file-item__edit {
  opacity: 0;
  pointer-events: none;
  transition: opacity var(--motion-duration-fast) var(--motion-easing-standard);
}

.archive-file-item:hover .archive-file-item__edit,
.archive-file-item:focus-within .archive-file-item__edit,
.archive-file-item.is-selected .archive-file-item__edit,
.archive-file-item.is-active .archive-file-item__edit {
  opacity: 1;
  pointer-events: auto;
}

.archive-file-item__status {
  justify-self: end;
}

.archive-file-editor__empty {
  display: flex;
  align-items: center;
  min-height: 5rem;
  color: var(--text-secondary);
  font-size: var(--text-small);
}

.archive-file-editor__form {
  min-width: 0;
}

.archive-title-input {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: var(--space-2);
  width: 100%;
}

.archive-title-mode-control {
  display: grid;
  gap: var(--space-3);
  width: 100%;
  min-width: 0;
}

.archive-title-mode {
  width: 100%;
}

.archive-title-mode :deep(.el-segmented__group) {
  width: 100%;
}

.archive-title-mode :deep(.el-segmented__item) {
  flex: 1;
  min-width: 0;
}

.archive-title-mode :deep(.el-segmented__item-label) {
  white-space: normal;
  overflow-wrap: anywhere;
  line-height: 1.25;
}

.archive-title-preview {
  display: grid;
  gap: var(--space-2);
  width: 100%;
  min-width: 0;
  padding-top: var(--space-2);
  border-top: 1px solid var(--line-soft);
}

.archive-title-preview__summary {
  margin: 0;
  color: var(--text-secondary);
  font-size: var(--text-small);
  line-height: var(--leading-small);
}

.archive-title-preview__list,
.archive-title-preview__issues {
  display: grid;
  gap: var(--space-2);
  margin: 0;
  padding: 0;
  list-style: none;
}

.archive-title-preview__row {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3);
  padding-block: var(--space-2);
  border-bottom: 1px solid var(--line-soft);
}

.archive-title-preview__row div,
.archive-title-preview__issues li {
  display: grid;
  min-width: 0;
  gap: var(--space-1);
}

.archive-title-preview__row span,
.archive-title-preview__issues span {
  color: var(--text-muted);
  font-size: var(--text-caption);
  line-height: var(--leading-caption);
}

.archive-title-preview__row strong,
.archive-title-preview__issues strong {
  min-width: 0;
  color: var(--text-primary);
  font-size: var(--text-small);
  line-height: var(--leading-small);
  font-weight: 500;
  overflow-wrap: anywhere;
  word-break: break-word;
}

.archive-title-preview__issues {
  color: var(--danger);
}

.archive-title-preview__issues strong,
.archive-title-preview__issues span {
  color: inherit;
}

.archive-title-preview__issue-summary {
  margin: 0;
  color: var(--danger);
  font-size: var(--text-caption);
  line-height: var(--leading-caption);
}

.archive-upload-dialog {
  display: grid;
  gap: var(--space-4);
}

.archive-upload-dialog__lead {
  margin: 0;
  color: var(--text-secondary);
  font-size: var(--text-small);
  line-height: var(--leading-small);
}

.archive-upload-dialog :deep(.el-upload) {
  width: 100%;
}

.archive-upload-dialog :deep(.el-upload-dragger) {
  width: 100%;
  min-height: 13rem;
  border: 1px dashed var(--line-strong);
  border-radius: var(--radius-lg);
  background: var(--bg-surface-muted);
}

.archive-upload-dialog__icon {
  margin-top: var(--space-2);
  font-size: 2.25rem;
  color: var(--text-muted);
}

.archive-upload-dialog__hint {
  margin-top: var(--space-3);
  color: var(--text-primary);
  font-size: var(--text-body);
  font-weight: 600;
}

.archive-upload-dialog__subhint {
  color: var(--text-muted);
  font-size: var(--text-small);
}

.archive-upload-form,
.archive-batch-edit-form {
  min-width: 0;
}

.collection-picker {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: var(--space-2);
  width: 100%;
}

.collection-picker__select {
  min-width: 0;
  width: 100%;
}

.collection-picker__button {
  white-space: nowrap;
}

.tabular-num {
  font-variant-numeric: tabular-nums;
}

@media (max-width: 80rem) {
  .tool-workspace__inner {
    padding: var(--space-4);
  }
}

@media (max-width: 63.9375rem) {
  .archive-import-tool :deep(.page-header-shell) {
    flex-wrap: wrap;
  }

  .archive-import-tool :deep(.page-header-shell__actions),
  .archive-batch-panel :deep(.section-card__actions),
  .archive-group-panel :deep(.section-card__actions),
  .archive-file-panel :deep(.section-card__actions) {
    width: 100%;
    min-width: 0;
    margin-left: 0;
    flex-wrap: wrap;
  }

  .archive-batch-panel :deep(.section-card__header),
  .archive-group-panel :deep(.section-card__header),
  .archive-file-panel :deep(.section-card__header) {
    flex-wrap: wrap;
  }

  .archive-group-toolbar,
  .archive-file-toolbar,
  .archive-drawer__hero,
  .archive-password-card__form {
    grid-template-columns: 1fr;
    flex-direction: column;
  }

  .archive-group-panel__actions,
  .archive-file-toolbar__actions,
  .archive-drawer__hero-actions {
    width: 100%;
    flex-wrap: wrap;
    justify-content: flex-start;
  }

  .archive-file-item__selection {
    min-width: 44px;
    min-height: 44px;
    width: 44px;
    height: 44px;
    flex-basis: 44px;
  }

  .archive-file-item__reason {
    min-height: 44px;
    line-height: 44px;
  }

  :global(.archive-batch-drawer .el-drawer__close-btn) {
    width: 44px;
    height: 44px;
    min-width: 44px;
    min-height: 44px;
  }

  .archive-file-sort :deep(.el-segmented__item) {
    min-height: 44px;
  }

  .archive-password-card__form {
    display: grid;
  }

  .archive-password-card__encoding {
    width: 100%;
  }
}

@media (max-width: 48rem) {
  .archive-batch-grid,
  .archive-batch-card__stats,
  .archive-group-card__stats,
  .archive-batch-summary {
    grid-template-columns: minmax(0, 1fr);
  }

  .archive-group-grid {
    grid-template-columns: minmax(0, 1fr);
  }

  .archive-file-sort {
    min-width: 0;
    width: 100%;
  }

  .archive-file-item {
    grid-template-columns: auto minmax(0, 1fr);
  }

  .archive-file-item__aside {
    grid-column: 2;
    justify-self: start;
    flex-wrap: wrap;
  }

  .collection-picker {
    grid-template-columns: 1fr;
  }

  .archive-file-editor__form :deep(.el-form-item),
  .archive-upload-form :deep(.el-form-item),
  .archive-batch-edit-form :deep(.el-form-item),
  .archive-group-form :deep(.el-form-item),
  .quick-collection-form :deep(.el-form-item) {
    display: block;
  }

  .archive-file-editor__form :deep(.el-form-item__label),
  .archive-upload-form :deep(.el-form-item__label),
  .archive-batch-edit-form :deep(.el-form-item__label),
  .archive-group-form :deep(.el-form-item__label),
  .quick-collection-form :deep(.el-form-item__label) {
    width: auto !important;
    height: auto;
    margin-bottom: var(--space-2);
    justify-content: flex-start;
  }

  .archive-file-editor__form :deep(.el-form-item__content),
  .archive-upload-form :deep(.el-form-item__content),
  .archive-batch-edit-form :deep(.el-form-item__content),
  .archive-group-form :deep(.el-form-item__content),
  .quick-collection-form :deep(.el-form-item__content) {
    margin-left: 0 !important;
    min-width: 0;
    width: 100%;
  }
}

@media (max-width: 40rem) {
  .archive-title-mode-item {
    display: block;
  }

  .archive-title-mode-item :deep(.el-form-item__label) {
    width: auto !important;
    height: auto;
    margin-bottom: var(--space-2);
    justify-content: flex-start;
  }

  .archive-title-mode-item :deep(.el-form-item__content) {
    margin-left: 0 !important;
  }

  .archive-title-input,
  .archive-title-preview__row {
    grid-template-columns: 1fr;
  }
}

.resume-batch { border:1px solid var(--line-strong); border-left:3px solid var(--line-focus); background:var(--bg-surface); border-radius:var(--radius-md); padding:18px; }
.resume-batch > div { flex:1 1 240px; min-width:0; overflow-wrap:anywhere; }
.resume-batch h2 { margin-top:6px; }
.batch-browse button { cursor:pointer; border:0; background:transparent; color:var(--text-secondary); border-radius:6px; padding:10px 14px; }
.batch-browse button[aria-pressed=true] { background:var(--selection-bg); color:var(--primary-text); }
</style>
