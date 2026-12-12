<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef } from 'vue'
import { ElMessage } from 'element-plus'
import {
  confirmRotationBatch, createRotationBatch, discardRotationBatch,
  getRecentRotationBatches, getRotationBatch, stopRotationBatch
} from '../api/admin'
import { formatAdminDateTime } from '../utils/dateTime'

type Counts = {
  total: number
  checking: number
  ready: number
  queued: number
  starting: number
  cleanup: number
  succeeded: number
  skipped: number
  failed: number
  stopped: number
}
type Batch = {
  id: string
  angle: number
  created_at: string
  previewed_at: string | null
  submitted_at: string | null
  finished_at: string | null
  temporary_bytes: number
  counts: Counts
}
type Item = { id: string; video_id: string; title: string; status: string; reason: string; progress: number }
type Detail = { batch: Batch; items: Item[]; total_count: number }
type Draft = { id: string; video_ids: string[] } | { id: string; retry_of: string }

const emit = defineEmits<{ submitted: [origin: 'selection' | 'retry'] }>()
const angles = [
  { value: 90, label: '顺时针 90°' },
  { value: 180, label: '180°' },
  { value: 270, label: '逆时针 90°' }
]
const states: Record<string, string> = {
  checking: '检查中', ready: '可旋转', queued: '等待处理', starting: '开始处理', running: '正在旋转',
  cleanup: '画面已生效，正在清理旧文件', succeeded: '成功', skipped: '已跳过', failed: '失败', stopped: '已停止'
}
const pageSize = 20
const previewVisible = ref(false)
const draft = shallowRef<Draft | null>(null)
const preview = shallowRef<Detail | null>(null)
const previewPage = ref(1)
const showSkipped = ref(false)
const angle = ref<number | null>(null)
const submitting = ref(false)
const confirmedAngle = ref<number | null>(null)
const previewError = ref('')
const draftCreated = ref(false)
let creating = false
let previewTimer: ReturnType<typeof setTimeout> | undefined
let previewSequence = 0

const historyVisible = ref(false)
const recent = shallowRef<Batch[]>([])
const history = shallowRef<Detail | null>(null)
const selectedBatch = ref('')
const historyPage = ref(1)
const historyError = ref('')
const historyLoading = ref(false)
const stopping = ref(false)
let historyTimer: ReturnType<typeof setTimeout> | undefined
let historySequence = 0

const previewBatch = computed(() => preview.value?.batch)
const historyBatch = computed(() => history.value?.batch)
const previewing = computed(() => !previewBatch.value?.previewed_at && !previewError.value)
const isRetry = computed(() => !!draft.value && 'retry_of' in draft.value)
const canConfirm = computed(() => !!previewBatch.value?.previewed_at && previewBatch.value.counts.ready > 0 && angle.value !== null)

function requestID() {
  if (crypto.randomUUID) return crypto.randomUUID()
  const bytes = crypto.getRandomValues(new Uint8Array(16))
  bytes[6] = (bytes[6] & 15) | 64
  bytes[8] = (bytes[8] & 63) | 128
  const hex = Array.from(bytes, (byte) => byte.toString(16).padStart(2, '0')).join('')
  return [hex.slice(0, 8), hex.slice(8, 12), hex.slice(12, 16), hex.slice(16, 20), hex.slice(20)].join('-')
}

function angleLabel(value: number) {
  return angles.find((option) => option.value === value)?.label || ''
}

function formatBytes(bytes: number) {
  if (bytes >= 1024 ** 3) return `${(bytes / 1024 ** 3).toFixed(1)} GiB`
  return `${(bytes / 1024 ** 2).toFixed(1)} MiB`
}

function startDraft(input: Draft, originalAngle: number | null) {
  clearTimeout(previewTimer)
  previewSequence++
  draft.value = input
  draftCreated.value = false
  creating = false
  preview.value = null
  previewPage.value = 1
  previewError.value = ''
  angle.value = originalAngle
  confirmedAngle.value = null
  showSkipped.value = false
  previewVisible.value = true
  createDraft(input)
}

function openSelection(ids: string[]) {
  if (ids.length) startDraft({ id: requestID(), video_ids: ids }, null)
}

function openRetry(batch: Batch) {
  startDraft({ id: requestID(), retry_of: batch.id }, batch.angle)
}

async function createDraft(input: Draft) {
  if (creating) return
  creating = true
  previewError.value = ''
  try {
    await createRotationBatch(input)
    if (draft.value !== input) {
      discardRotationBatch(input.id).catch(() => {})
      return
    }
    draftCreated.value = true
    await refreshPreview()
  } catch (error: any) {
    if (draft.value === input) previewError.value = error?.message || '无法创建预检'
  } finally {
    if (draft.value === input) creating = false
  }
}

async function refreshPreview() {
  const input = draft.value
  if (!input || !previewVisible.value) return
  clearTimeout(previewTimer)
  const sequence = ++previewSequence
  previewError.value = ''
  try {
    const data: Detail = await getRotationBatch(input.id, { status: 'skipped', page: previewPage.value, page_size: pageSize })
    if (sequence !== previewSequence) return
    if (data.batch.submitted_at) {
      showSubmitted(input)
      return
    }
    preview.value = data
    if (!data.batch.previewed_at) previewTimer = setTimeout(refreshPreview, 1000)
  } catch (error: any) {
    if (sequence === previewSequence) previewError.value = error?.message || '读取预检结果失败'
  }
}

function cancelPreview() {
  clearTimeout(previewTimer)
  previewSequence++
  const current = draft.value
  draft.value = null
  if (current) discardRotationBatch(current.id).catch(() => {})
}

function showSubmitted(input: Draft) {
  if (draft.value !== input) return
  emit('submitted', 'retry_of' in input ? 'retry' : 'selection')
  ElMessage.success('批量旋转已提交')
  draft.value = null
  previewVisible.value = false
  openRecent(input.id)
}

async function confirmPreview() {
  const input = draft.value
  if (!input || !canConfirm.value || submitting.value || angle.value === null) return
  confirmedAngle.value ??= angle.value
  submitting.value = true
  previewError.value = ''
  try {
    await confirmRotationBatch(input.id, confirmedAngle.value)
    showSubmitted(input)
  } catch (error: any) {
    if (draft.value === input) previewError.value = error?.message || '提交失败，请重试同一批次'
  } finally {
    submitting.value = false
  }
}

function openRecent(id?: string) {
  if (id) {
    if (id !== selectedBatch.value) history.value = null
    selectedBatch.value = id
    historyPage.value = 1
  }
  historyVisible.value = true
  refreshHistory()
}

async function refreshHistory() {
  if (!historyVisible.value) return
  clearTimeout(historyTimer)
  const sequence = ++historySequence
  historyLoading.value = !history.value
  historyError.value = ''
  try {
    const data = await getRecentRotationBatches()
    if (sequence !== historySequence) return
    const batches: Batch[] = data.items || []
    recent.value = batches
    if (!batches.some((batch) => batch.id === selectedBatch.value)) {
      selectedBatch.value = batches[0]?.id || ''
      historyPage.value = 1
      history.value = null
    }
    if (selectedBatch.value) {
      const detail: Detail = await getRotationBatch(selectedBatch.value, { page: historyPage.value, page_size: pageSize })
      if (sequence !== historySequence) return
      history.value = detail
    }
    historyTimer = setTimeout(refreshHistory, 3000)
  } catch (error: any) {
    if (sequence === historySequence) historyError.value = error?.message || '读取批次进度失败'
  } finally {
    if (sequence === historySequence) historyLoading.value = false
  }
}

function selectBatch(id: string) {
  selectedBatch.value = id
  historyPage.value = 1
  history.value = null
  refreshHistory()
}

function closeHistory() {
  clearTimeout(historyTimer)
  historySequence++
}

async function stopRemaining(batch: Batch) {
  if (stopping.value) return
  stopping.value = true
  try {
    await stopRotationBatch(batch.id)
    ElMessage.success('已停止尚未开始的任务')
    await refreshHistory()
  } catch (error: any) {
    ElMessage.error(error?.message || '停止剩余任务失败')
  } finally {
    stopping.value = false
  }
}

onBeforeUnmount(() => {
  cancelPreview()
  closeHistory()
})

defineExpose({ openSelection, openRecent })
</script>

<template>
  <el-dialog
    v-model="previewVisible"
    :title="isRetry ? '重试失败项' : '批量旋转'"
    width="min(560px, 94vw)"
    append-to-body
    :show-close="!submitting"
    :close-on-press-escape="!submitting"
    :close-on-click-modal="false"
    @close="cancelPreview"
  >
    <el-form label-position="top">
      <el-form-item label="相对当前画面的角度">
        <el-radio-group v-model="angle" aria-label="相对当前画面的角度" :disabled="isRetry || submitting || confirmedAngle !== null">
          <el-radio-button v-for="option in angles" :key="option.value" :value="option.value">{{ option.label }}</el-radio-button>
        </el-radio-group>
      </el-form-item>
    </el-form>
    <p v-if="previewing" role="status">
      正在检查旋转标记<span v-if="previewBatch">（{{ previewBatch.counts.total - previewBatch.counts.checking }} / {{ previewBatch.counts.total }}）</span>
    </p>
    <template v-if="previewBatch?.previewed_at">
      <p role="status">可旋转 {{ previewBatch.counts.ready }} 个，跳过 {{ previewBatch.counts.skipped }} 个</p>
      <p v-if="previewBatch.counts.ready">逐条处理最多预计需要 {{ formatBytes(previewBatch.temporary_bytes) }} 临时空间。成功后删除旧文件。</p>
      <el-button v-if="previewBatch.counts.skipped" link type="primary" :aria-expanded="showSkipped" @click="showSkipped = !showSkipped">
        {{ showSkipped ? '收起跳过原因' : '查看跳过原因' }}
      </el-button>
      <template v-if="showSkipped && preview">
        <ul class="rotation-results">
          <li v-for="item in preview.items" :key="item.id">
            <strong>{{ item.title || item.video_id }}</strong>
            <span>{{ item.reason }}</span>
          </li>
        </ul>
        <el-pagination
          v-if="preview.total_count > pageSize"
          v-model:current-page="previewPage"
          :total="preview.total_count"
          :page-size="pageSize"
          layout="prev, pager, next"
          @current-change="refreshPreview"
        />
      </template>
    </template>
    <el-alert v-if="previewError" type="error" :title="previewError" :closable="false" />
    <template #footer>
      <el-button :disabled="submitting" @click="previewVisible = false">{{ previewBatch?.previewed_at && !previewBatch.counts.ready ? '关闭' : '取消' }}</el-button>
      <el-button v-if="previewError && !canConfirm && draft" @click="draftCreated ? refreshPreview() : createDraft(draft)">重试预检</el-button>
      <el-button v-if="!previewBatch?.previewed_at || previewBatch.counts.ready" type="primary" :disabled="!canConfirm" :loading="submitting" @click="confirmPreview">
        确认旋转
      </el-button>
    </template>
  </el-dialog>

  <el-drawer v-model="historyVisible" title="最近旋转批次" size="min(560px, 100vw)" append-to-body @close="closeHistory">
    <el-alert v-if="historyError" type="error" :title="historyError" :closable="false">
      <el-button link type="primary" @click="refreshHistory">刷新</el-button>
    </el-alert>
    <p v-if="historyLoading && !recent.length" role="status">正在读取批次</p>
    <p v-else-if="!recent.length && !historyError">暂无旋转批次</p>
    <el-select v-if="recent.length" :model-value="selectedBatch" aria-label="旋转批次" :teleported="false" @change="selectBatch">
      <el-option
        v-for="batch in recent" :key="batch.id" :value="batch.id"
        :label="`${formatAdminDateTime(batch.created_at, '')} · ${angleLabel(batch.angle)} · ${batch.finished_at ? '已结束' : '进行中'}`"
      />
    </el-select>
    <template v-if="historyBatch && history">
      <p role="status">
        共 {{ historyBatch.counts.total }} 项，成功 {{ historyBatch.counts.succeeded }}，跳过 {{ historyBatch.counts.skipped }}，失败 {{ historyBatch.counts.failed }}，已停止 {{ historyBatch.counts.stopped }}
      </p>
      <p v-if="!historyBatch.finished_at">待处理 {{ historyBatch.counts.queued }}，处理中 {{ historyBatch.counts.starting }}</p>
      <p v-if="historyBatch.counts.cleanup">画面已生效，旧文件待清理 {{ historyBatch.counts.cleanup }} 项</p>
      <el-button v-if="!historyBatch.finished_at && historyBatch.counts.queued" :loading="stopping" @click="stopRemaining(historyBatch)">停止剩余</el-button>
      <el-button v-if="historyBatch.finished_at && historyBatch.counts.failed" type="primary" @click="openRetry(historyBatch)">重试失败项</el-button>
      <ul class="rotation-results">
        <li v-for="item in history.items" :key="item.id">
          <strong>{{ item.title || item.video_id }}</strong>
          <span>{{ states[item.status] }}<template v-if="item.status === 'running'"> · {{ Math.round(item.progress) }}%</template></span>
          <span v-if="item.reason">{{ item.reason }}</span>
        </li>
      </ul>
      <el-pagination
        v-if="history.total_count > pageSize"
        v-model:current-page="historyPage"
        :total="history.total_count"
        :page-size="pageSize"
        layout="prev, pager, next"
        @current-change="refreshHistory"
      />
    </template>
  </el-drawer>
</template>

<style scoped>
.el-select { width: 100%; }
.rotation-results {
  max-height: 19rem;
  overflow: auto;
  padding: 0;
  list-style: none;
}
.rotation-results li {
  display: grid;
  gap: var(--space-1);
  padding: var(--space-2) 0;
  border-bottom: 1px solid var(--line-soft);
  overflow-wrap: anywhere;
}
.rotation-results span { color: var(--text-secondary); }
</style>
