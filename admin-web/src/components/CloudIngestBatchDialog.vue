<script setup>
import CloudFolderPicker from './CloudFolderPicker.vue'
import AVCategorySelect from './AVCategorySelect.vue'
import { computed, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import {
  cloudDownloadStatuses,
  createAdminCollection,
  createCloudIngestBatch,
  createDriveShortIngestBatch,
  getAdminActors,
  getAdminCollections,
  getAdminImageCollections,
  getAdminVideoTags
} from '../api/admin'
import {
  CLOUD_INGEST_TITLE_MAX_RUNES,
  CLOUD_INGEST_TITLE_MODES,
  CLOUD_INGEST_VIDEO_TYPES,
  buildEd2kIngestLinks,
  buildEd2kIngestPayload,
  ed2kIngestKey,
  truncateTitle,
  validateEd2kIngestForm
} from '../views/ed2kIngest.helpers'
import { extractApiErrorMessage } from '../views/toolbox.helpers'
import { buildDriveIngestPayload, driveIngestItems } from './cloudPicker.helpers'

const props = defineProps({
  driveFiles: { type: Array, default: null },
  forum: { type: Object, default: null },
  modelValue: { type: Boolean, default: false },
  plan: { type: Object, default: () => ({ videos: [], notVideos: [], unknown: [] }) },
  duplicateCount: { type: Number, default: 0 },
  invalidCount: { type: Number, default: 0 }
})

const emit = defineEmits(['update:modelValue', 'submitted', 'closed'])

const PREVIEW_PAGE_SIZE = 10

const folderKey = 'admin.cloudIngest.folder'
const form = reactive({
  target: null, rememberFolder: false,
  cloudOnly: false, preIngest: false, avScrape: false,
  titleMode: 'filename',
  uniformTitle: '',
  videoType: 'short',
  siteCategory: 'auto',
  description: '',
  tags: [],
  collectionIDs: [],
  actorNames: [],
  imageCollectionID: ''
})

const tagOptions = ref([])
const actorOptions = ref([])
const collectionOptions = ref([])
const imageCollectionOptions = ref([])
const forcedKeys = ref(new Set())
const statuses = ref({})
const loading = ref(false)
const submitting = ref(false)
const errorMessage = ref('')
const previewPage = ref(1)
const driveResult = ref(null)

const isShortType = computed(() => form.videoType === 'short')
const isAVType = computed(() => form.videoType === 'av')
const countUnknown = computed(() => props.plan.unknown.length)
const countExcluded = computed(() => props.plan.notVideos.length)
const countVideos = computed(() => props.plan.videos.length)
const countSelected = computed(() => countVideos.value + countExcluded.value + countUnknown.value)

const items = computed(() => props.driveFiles ? driveIngestItems(props.driveFiles) : buildEd2kIngestLinks(props.plan, {
  forcedKeys: props.forum ? new Set(props.plan.unknown.map(ed2kIngestKey)) : forcedKeys.value
}))
const totalPages = computed(() => Math.max(1, Math.ceil(items.value.length / PREVIEW_PAGE_SIZE)))
const pagedItems = computed(() => {
  const start = (previewPage.value - 1) * PREVIEW_PAGE_SIZE
  return items.value.slice(start, start + PREVIEW_PAGE_SIZE)
})

function displayTitle(item) {
  if (!item) {
    return ''
  }
  return form.titleMode === 'uniform'
    ? String(form.uniformTitle || '').trim()
    : truncateTitle(item.title || '')
}

function statusLabel(item) {
  const status = statuses.value[item.infoHash]
  if (!status) {
    return item.forced ? '强制放行' : '新提交'
  }
  if (form.cloudOnly && !isShortType.value) return '已有任务，保留原方式'
  switch (status.status) {
    case 'completed':
      return '已下载·待入库'
    case 'failed':
    case 'blocked':
      return '将重试'
    default:
      return '下载中·待入库'
  }
}

function toggleForce(item) {
  const key = ed2kIngestKey(item)
  const next = new Set(forcedKeys.value)
  if (next.has(key)) {
    next.delete(key)
  } else {
    next.add(key)
  }
  forcedKeys.value = next
}

function forceAll() {
  forcedKeys.value = new Set(props.plan.unknown.map((item) => ed2kIngestKey(item)))
}

function clearForce() {
  forcedKeys.value = new Set()
}

function resetForm() {
  driveResult.value = null
  form.cloudOnly = false
  form.preIngest = false
  form.avScrape = false
  form.titleMode = 'filename'
  form.uniformTitle = ''
  form.videoType = 'short'
  form.siteCategory = 'auto'
  form.description = ''
  form.tags = []
  form.collectionIDs = []
  form.actorNames = []
  form.imageCollectionID = ''
  forcedKeys.value = new Set()
  errorMessage.value = ''
  previewPage.value = 1
}

// 候选一律远程检索：合集/演员/标签都可能超过一页，一次性拉 100 条会选不到。
function mergeSelected(options, selected, key) {
  const merged = new Map(options.map((option) => [option.value, option]))
  for (const value of selected || []) {
    if (!merged.has(value)) {
      merged.set(value, { value, label: value })
    }
  }
  return [...merged.values()]
}

async function fetchTags(keyword = '') {
  const data = await getAdminVideoTags({ q: keyword, limit: 20 }).catch(() => ({ items: [] }))
  return (data.items || [])
    .map((item) => String(item.tag || '').trim())
    .filter(Boolean)
    .map((tag) => ({ value: tag, label: tag }))
}

async function fetchActors(keyword = '') {
  const data = await getAdminActors({ q: keyword, active: 1, page: 1, page_size: 20 }).catch(() => ({ items: [] }))
  return (data.items || []).filter((item) => item.name).map((item) => ({ value: item.name, label: item.name }))
}

async function fetchCollections(keyword = '') {
  const data = await getAdminCollections({ q: keyword, active: 1, page: 1, page_size: 20 }).catch(() => ({ items: [] }))
  return (data.items || []).map((item) => ({ value: item.id, label: item.name }))
}

async function fetchImageCollections(keyword = '') {
  const data = await getAdminImageCollections({
    q: keyword,
    active: 1,
    page: 1,
    page_size: 20
  }).catch(() => ({ items: [] }))
  return (data.items || []).map((item) => ({ value: item.id, label: item.name }))
}

async function remoteTags(keyword) {
  tagOptions.value = mergeSelected(await fetchTags(keyword), form.tags)
}

async function remoteActors(keyword) {
  actorOptions.value = mergeSelected(await fetchActors(keyword), form.actorNames)
}

async function remoteCollections(keyword) {
  collectionOptions.value = mergeSelected(await fetchCollections(keyword), form.collectionIDs)
}

async function remoteImageCollections(keyword) {
  imageCollectionOptions.value = mergeSelected(
    await fetchImageCollections(keyword),
    form.imageCollectionID ? [form.imageCollectionID] : []
  )
}

async function loadOptions() {
  const [tags, actors, collections, imageCollections] = await Promise.all([
    fetchTags(''),
    fetchActors(''),
    fetchCollections(''),
    fetchImageCollections('')
  ])
  tagOptions.value = mergeSelected(tags, form.tags)
  actorOptions.value = mergeSelected(actors, form.actorNames)
  collectionOptions.value = mergeSelected(collections, form.collectionIDs)
  imageCollectionOptions.value = mergeSelected(imageCollections, form.imageCollectionID ? [form.imageCollectionID] : [])
}

async function loadStatuses() {
  const hashes = [...props.plan.videos, ...props.plan.unknown]
    .map((item) => item.infoHash)
    .filter(Boolean)
  if (hashes.length === 0) {
    statuses.value = {}
    return
  }
  try {
    const data = await cloudDownloadStatuses(hashes)
    statuses.value = data.statuses || {}
  } catch {
    // Status lookup is advisory: the submit endpoint re-checks conflicts.
    statuses.value = {}
  }
}

async function onOpen() {
  resetForm()
  form.target = null
  try {
    const saved = JSON.parse(localStorage.getItem(folderKey))
    if (saved?.id && saved.account && saved.path) form.target = saved
  } catch { /* 浏览器不允许存储时使用默认目录 */ }
  form.rememberFolder = !!form.target
  if (props.forum) {
    form.uniformTitle = truncateTitle(props.forum.title)
    Object.assign(form, props.forum.preset)
    statuses.value = props.forum.statuses
  }
  loading.value = true
  try {
    if (props.forum || props.driveFiles) await loadOptions()
    else await Promise.all([loadOptions(), loadStatuses()])
  } finally {
    loading.value = false
  }
}

function closeDialog() {
  emit('update:modelValue', false)
}

function handleBeforeClose(done) {
  if (submitting.value) {
    return
  }
  done()
}

watch(
  () => form.videoType,
  (type) => {
    if (type !== 'short' && form.collectionIDs.length > 0) {
      form.collectionIDs = []
    }
    if (type === 'av' && !form.siteCategory) {
      form.siteCategory = 'auto'
    }
  }
)

watch(
  () => items.value.length,
  () => {
    if (previewPage.value > totalPages.value) {
      previewPage.value = totalPages.value
    }
  }
)

async function createCollection() {
  const name = window.prompt('新建视频合集名称')
  if (!name || !name.trim()) {
    return
  }
  try {
    const created = await createAdminCollection({
      name: name.trim(),
      description: '',
      cover_url: '',
      sort_order: 0,
      active: true
    })
    const id = created?.id || created?.data?.id
    if (id) {
      collectionOptions.value = [...collectionOptions.value, { value: id, label: name.trim() }]
      form.collectionIDs = [...form.collectionIDs, id]
      ElMessage.success('合集已创建')
    }
  } catch (error) {
    ElMessage.error(extractApiErrorMessage(error, '创建合集失败'))
  }
}

function showDriveTasks(result) {
  emit('submitted', { batchId: result.batch?.id || '', result })
  closeDialog()
}

async function submitDrive() {
  const data = await createDriveShortIngestBatch(buildDriveIngestPayload(items.value, form))
  if (!data?.summary || !Array.isArray(data.items) || data.items.length !== items.value.length) {
    throw new Error('无法确认提交结果，请到 115 云下载任务中核对')
  }
  if (data.batch?.id && data.items.every(item => item.attached && !item.message)) {
    ElMessage.success(`已提交 ${items.value.length} 个短视频，下载完成后自动入库`)
    showDriveTasks(data)
    return
  }
  // 保留逐项结果，避免跳入新批次后看不到被跳过的旧任务或已过期的文件。
  driveResult.value = data
}

async function submit() {
  if (submitting.value || loading.value) return
  if (items.value.length === 0) {
    ElMessage.warning('没有可提交的链接')
    return
  }
  const invalid = validateEd2kIngestForm(form)
  if (invalid) {
    ElMessage.warning(invalid)
    return
  }
  submitting.value = true
  errorMessage.value = ''
  try {
    if (props.driveFiles) {
      await submitDrive()
      return
    }
    const payload = buildEd2kIngestPayload({ links: items.value, form })
    if (props.forum) payload.post_id = props.forum.id
    const remember = form.rememberFolder
    const data = await createCloudIngestBatch(payload)
    if (payload.cloud_only && data?.batch?.id) {
      try {
        if (remember && payload.target) localStorage.setItem(folderKey, JSON.stringify(payload.target))
        else localStorage.removeItem(folderKey)
      } catch {
        ElMessage.warning('任务已提交，浏览器未能更新目录偏好')
      }
    }
    if (props.forum) {
      emit('submitted', { result: data, preset: { ...form } })
      closeDialog()
      return
    }
    if (payload.cloud_only && !data?.batch?.id) {
      errorMessage.value = data?.items?.find(item => item.message)?.message || '没有新任务，请检查已存在的任务或链接。'
      return
    }
    const summary = data?.summary || {}
    const forced = summary.forced || 0
    if (payload.pre_ingest) {
      const skipped = summary.total - summary.submitted
      const message = `已预入库 ${summary.submitted} 条，等待关联 115 播放源`
      if (skipped) ElMessage.warning(`${message}，另有 ${skipped} 条重复或未提交`)
      else ElMessage.success(message)
    } else {
      ElMessage.success(
        forced > 0
          ? `已创建入库批，共 ${summary.total || items.value.length} 条（其中强制放行 ${forced} 条，下载后仍可能入库失败）`
          : `已创建入库批，共 ${summary.total || items.value.length} 条`
      )
    }
    emit('submitted', { batchId: data?.batch?.id || '', result: data })
    emit('update:modelValue', false)
  } catch (error) {
    errorMessage.value = extractApiErrorMessage(error, '批量入库失败')
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <el-dialog
    :model-value="modelValue"
    :width="'min(94vw, 900px)'"
    :top="forum || driveFiles ? '4vh' : undefined"
    :class="{ 'forum-batch-dialog': forum || driveFiles }"
    :append-to-body="!!driveFiles"
    data-density="form"
    :title="driveFiles ? '短视频入本地库' : '批量入库到媒体库'"
    :close-on-click-modal="false"
    :before-close="handleBeforeClose"
    @update:model-value="emit('update:modelValue', $event)"
    @open="onOpen"
    @closed="resetForm(); emit('closed')"
  >
    <div v-if="driveResult" class="ingest-dialog">
      <strong role="status">新建 {{ driveResult.summary.submitted }} 个下载任务，重试 {{ driveResult.summary.retried }} 个</strong>
      <ul class="ingest-list">
        <li v-for="(item, index) in driveResult.items" :key="index">
          <span class="ingest-list__name">{{ items[index]?.label }}</span>
          <span class="ingest-list__reason">{{ item.message || (item.attached ? '已提交' : '未提交') }}{{ item.task_id ? ' · #' + item.task_id : '' }}</span>
        </li>
      </ul>
    </div>
    <div v-else class="ingest-dialog">
      <slot name="selection" :submitting="submitting" />
      <div v-if="driveFiles" class="ingest-stats" role="status">
        <strong>已选 {{ items.length }} 个视频</strong>
        <span>从 115 直接下载到本地，完成后自动入库，网盘原件保留。</span>
        <span v-if="items.length > 20" class="ingest-stats__warn">本批文件较多，可能需要排队下载。</span>
      </div>
      <div v-else class="ingest-stats" aria-label="本批统计">
        <span v-if="!forum">共选 {{ countSelected }}</span>
        <span>视频 {{ countVideos }}</span>
        <span v-if="!forum">排除 {{ countExcluded }}</span>
        <span v-if="!forum">无法识别 {{ countUnknown }}</span>
        <span v-else-if="countUnknown">强制按视频 {{ countUnknown }}</span>
        <span v-if="duplicateCount">重复 {{ duplicateCount }}</span>
        <span v-if="invalidCount">无效 {{ invalidCount }}</span>
        <span v-if="items.length">将提交 {{ items.length }}</span>
        <span v-if="items.length > 20" class="ingest-stats__warn">
          本批将占用 {{ items.length }} 个下载槽位
        </span>
        <span v-if="loading">正在核对云端…</span>
      </div>

      <el-collapse v-if="countExcluded" class="ingest-excluded">
        <el-collapse-item :title="`已排除 ${countExcluded} 条（不是单文件视频，不会提交）`" name="excluded">
          <ul class="ingest-list">
            <li v-for="item in plan.notVideos" :key="ed2kIngestKey(item)">
              <span class="ingest-list__name">{{ item.label }}</span>
              <span class="ingest-list__reason">{{ item.reason }}</span>
            </li>
          </ul>
        </el-collapse-item>
      </el-collapse>

      <section v-if="countUnknown && !forum" class="ingest-unknown">
        <header class="ingest-unknown__header">
          <strong>无法识别 {{ countUnknown }} 条</strong>
          <span class="ingest-unknown__hint">后缀未知，可能下载完成后仍无法入库</span>
          <div class="ingest-unknown__actions">
            <el-button size="small" @click="forceAll">全部强制按视频</el-button>
            <el-button size="small" :disabled="forcedKeys.size === 0" @click="clearForce">
              全部取消
            </el-button>
          </div>
        </header>
        <div class="ingest-unknown__body">
          <el-checkbox
            v-for="item in plan.unknown"
            :key="ed2kIngestKey(item)"
            :model-value="forcedKeys.has(ed2kIngestKey(item))"
            :aria-label="`强制按视频：${item.label}`"
            @change="toggleForce(item)"
          >
            <span class="ingest-list__name">{{ item.label }}</span>
            <span class="ingest-list__reason">{{ item.reason }}</span>
          </el-checkbox>
        </div>
      </section>

      <el-form v-if="!forum || forum.hasCandidates" label-width="96px" class="ingest-form" :disabled="submitting">
        <el-form-item v-if="!driveFiles" label="视频类型">
          <el-select v-model="form.videoType" aria-label="视频类型">
            <el-option
              v-for="option in CLOUD_INGEST_VIDEO_TYPES"
              :key="option.value"
              :label="option.label"
              :value="option.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item v-if="!isShortType" label="存储方式">
          <el-radio-group v-model="form.cloudOnly">
            <el-radio-button :value="false">本地入库</el-radio-button>
            <el-radio-button :value="true">115 云端入库</el-radio-button>
          </el-radio-group>
          <div v-if="form.cloudOnly">新任务完成后保留在网盘，不下载到本地。已有任务保留原方式。</div>
          <div v-if="form.cloudOnly">
            <div>保存目录：{{ form.target?.path || '115 默认目录' }}</div>
            <CloudFolderPicker @select="form.target = $event" />
            <el-button v-if="form.target" link @click="form.target = null">恢复默认目录</el-button>
            <div v-if="form.target"><el-checkbox v-model="form.rememberFolder">在此浏览器记住保存目录</el-checkbox></div>
            <br v-else />
            <el-checkbox v-model="form.preIngest">先入库，下载完成后关联 115 播放源</el-checkbox>
            <div v-if="form.preIngest">提交后可在视频管理中编辑资料。关联前仅管理员可见，下载失败可在 115 云下载任务中重试或手动关联。</div>
            <el-checkbox v-if="isAVType" v-model="form.avScrape">{{ form.preIngest ? '关联成功后自动刮削 AV 资料' : '入库后自动刮削 AV 资料' }}</el-checkbox>
          </div>
        </el-form-item>
        <el-form-item v-if="isAVType" label="AV 地区">
          <AVCategorySelect v-model="form.siteCategory" aria-label="AV 地区" :names="items.map(item => item.label)" single-category />
        </el-form-item>
        <el-form-item label="标题模式">
          <el-radio-group v-model="form.titleMode" aria-label="标题模式">
            <el-radio
              v-for="option in CLOUD_INGEST_TITLE_MODES"
              :key="option.value"
              :value="option.value"
            >
              {{ option.label }}
            </el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item v-if="form.titleMode === 'uniform'" label="统一标题">
          <el-input
            v-model="form.uniformTitle"
            :maxlength="CLOUD_INGEST_TITLE_MAX_RUNES"
            show-word-limit
            placeholder="整批共用的标题"
          />
        </el-form-item>
        <el-form-item label="描述">
          <el-input v-model="form.description" type="textarea" :rows="2" placeholder="可选" />
        </el-form-item>
        <el-form-item label="视频标签">
          <el-select
            v-model="form.tags"
            multiple
            filterable
            allow-create
            default-first-option
            remote
            :remote-method="remoteTags"
            aria-label="视频标签"
            placeholder="可选"
          >
            <el-option
              v-for="option in tagOptions"
              :key="option.value"
              :label="option.label"
              :value="option.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item v-if="isShortType" label="所属合集">
          <div class="ingest-collection">
            <el-select
              v-model="form.collectionIDs"
              multiple
              filterable
              remote
              :remote-method="remoteCollections"
              aria-label="所属视频合集"
              placeholder="仅短视频可用"
            >
              <el-option
                v-for="option in collectionOptions"
                :key="option.value"
                :label="option.label"
                :value="option.value"
              />
            </el-select>
            <el-button text type="primary" @click="createCollection">新建视频合集</el-button>
          </div>
        </el-form-item>
        <el-form-item label="关联演员">
          <el-select
            v-model="form.actorNames"
            multiple
            filterable
            allow-create
            default-first-option
            remote
            :remote-method="remoteActors"
            aria-label="关联演员"
            placeholder="可选"
          >
            <el-option
              v-for="option in actorOptions"
              :key="option.value"
              :label="option.label"
              :value="option.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="图片图集">
          <el-select
            v-model="form.imageCollectionID"
            filterable
            clearable
            remote
            :remote-method="remoteImageCollections"
            aria-label="图片图集"
            placeholder="可选，只能选择已有图集"
          >
            <el-option
              v-for="option in imageCollectionOptions"
              :key="option.value"
              :label="option.label"
              :value="option.value"
            />
          </el-select>
        </el-form-item>
      </el-form>

      <section v-if="!forum || forum.hasCandidates" class="ingest-preview">
        <header class="ingest-preview__header">
          <strong>将提交 {{ items.length }} 条</strong>
          <span>每条最终标题（提交后仍可在视频详情里修改）</span>
        </header>
        <div class="table-wrap">
          <el-table :data="pagedItems" size="small" empty-text="没有可提交的链接">
            <el-table-column :label="driveFiles ? '网盘文件名' : '声明文件名'" min-width="160" show-overflow-tooltip>
              <template #default="{ row }">{{ row.label }}</template>
            </el-table-column>
            <el-table-column label="最终标题" min-width="180">
              <template #default="{ row }">
                <span class="ingest-preview__title">
                  {{ displayTitle(row) || (form.titleMode === 'uniform' ? '统一标题未填写' : '（文件名清洗为空）') }}
                </span>
              </template>
            </el-table-column>
            <el-table-column v-if="!driveFiles" label="类型" width="90">
              <template #default="{ row }">
                <el-tag v-if="row.forced" size="small" type="warning" effect="plain">强制</el-tag>
                <el-tag v-else size="small" effect="plain">视频</el-tag>
              </template>
            </el-table-column>
            <el-table-column v-if="!driveFiles" label="核对" width="120">
              <template #default="{ row }">{{ statusLabel(row) }}</template>
            </el-table-column>
          </el-table>
        </div>
        <div v-if="totalPages > 1" class="ingest-preview__pager">
          <el-button size="small" :disabled="previewPage <= 1" @click="previewPage -= 1">上一页</el-button>
          <span>{{ previewPage }} / {{ totalPages }}</span>
          <el-button size="small" :disabled="previewPage >= totalPages" @click="previewPage += 1">
            下一页
          </el-button>
        </div>
      </section>

      <el-alert v-if="errorMessage" :title="errorMessage" type="error" :closable="false" show-icon />
    </div>

    <template #footer>
      <el-button :disabled="submitting" @click="closeDialog">{{ driveFiles ? '返回选择' : '取消' }}</el-button>
      <el-button v-if="driveResult" type="primary" @click="showDriveTasks(driveResult)">
        {{ driveResult.batch?.id ? '查看本批进度' : '查看下载任务' }}
      </el-button>
      <el-button v-else type="primary" :loading="submitting" :disabled="loading || items.length === 0" @click="submit">
        提交入库
      </el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
:global(.forum-batch-dialog.el-dialog) {
  display: flex;
  flex-direction: column;
  max-height: 92dvh;
  margin-bottom: 4vh;
  padding: 0;
}
:global(.forum-batch-dialog .el-dialog__body) {
  overflow-y: auto;
  overscroll-behavior: contain;
}
@media (max-width: 600px) {
  :global(.forum-batch-dialog .el-dialog__body) { padding: 12px; }
}

.ingest-dialog {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 12px;
}

.ingest-stats {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  color: var(--text-secondary);
  font-size: 13px;
}

.ingest-list {
  margin: 0;
  padding-left: 16px;
}

.ingest-list li {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  padding: 2px 0;
}

.ingest-list__name {
  word-break: break-all;
}

.ingest-list__reason {
  color: var(--text-secondary);
}

.ingest-unknown {
  border: 1px solid var(--border-subtle);
  border-radius: 8px;
  padding: 8px 12px;
}

.ingest-unknown__header {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.ingest-unknown__hint {
  color: var(--warning-text, #b8860b);
  font-size: 12px;
}

.ingest-unknown__actions {
  margin-left: auto;
  display: flex;
  gap: 8px;
}

.ingest-unknown__body {
  max-height: 40vh;
  overflow-y: auto;
  overscroll-behavior: contain;
  display: grid;
  gap: 4px;
  margin-top: 8px;
}

.ingest-collection {
  display: flex;
  gap: 8px;
  width: 100%;
  align-items: center;
}

.ingest-preview__header {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  align-items: baseline;
  margin-bottom: 6px;
}

.ingest-preview__header span {
  color: var(--text-secondary);
  font-size: 12px;
}

.ingest-preview__title {
  overflow-wrap: anywhere;
}

.ingest-preview__pager {
  display: flex;
  justify-content: center;
  align-items: center;
  gap: 12px;
  margin-top: 8px;
}

@media (max-width: 63.9375rem) {
  .ingest-unknown__body :deep(.el-checkbox),
  .ingest-unknown__actions :deep(.el-button),
  .ingest-preview__pager :deep(.el-button),
  .ingest-form :deep(.el-select__wrapper),
  .ingest-form :deep(.el-radio-button__inner),
  .ingest-form :deep(.el-input__wrapper),
  :deep(.el-dialog__footer .el-button) {
    min-height: 44px;
  }
}

.ingest-stats__warn {
  color: var(--warning-text, #b8860b);
}
</style>
