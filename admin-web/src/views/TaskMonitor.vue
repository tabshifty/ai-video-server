<script setup>
import { computed, onMounted, onUnmounted, reactive, ref } from 'vue'
import AdminTablePagination from '../components/AdminTablePagination.vue'
import Layout from '../components/Layout.vue'
import Toolbar from '../components/base/Toolbar.vue'
import CompressionResult from '../components/CompressionResult.vue'
import MetricStrip from '../components/base/MetricStrip.vue'
import StatusIndicator from '../components/base/StatusIndicator.vue'
import SectionCard from '../components/base/SectionCard.vue'
import EmptyState from '../components/base/EmptyState.vue'
import { formatAdminDateTime } from '../utils/dateTime'
import { getAdminTasks } from '../api/admin'
import { copyTextToClipboard } from '../utils/clipboard'

const list = ref([])
const total = ref(0)
const loading = ref(false)
const loaded = ref(false)
const loadError = ref('')
const query = reactive({ page: 1, page_size: 20, status: '' })
const lastRefreshedAt = ref('')
const copiedErrorID = ref('')
let timer = null
let copyTimer = null
let loadSeq = 0

const queuedCount = computed(() => list.value.filter((item) => item.status === 'pending').length)
const runningCount = computed(() => list.value.filter((item) => item.status === 'running').length)
const failedCount = computed(() => list.value.filter((item) => item.status === 'failed').length)
const initialLoading = computed(() => loading.value && !loaded.value)
const backgroundRefreshing = computed(() => loading.value && loaded.value)
const hasStatusFilter = computed(() => query.status !== '')
const statusOptions = [
  { label: '全部', value: '' },
  { label: '排队', value: 'pending' },
  { label: '处理中', value: 'running' },
  { label: '已完成', value: 'success' },
  { label: '失败', value: 'failed' }
]
const summaryMetrics = computed(() => [
  { key: 'total', label: '任务总量', value: total.value, scope: query.status ? '当前筛选·全部页' : '全局' },
  { key: 'queued', label: '排队', value: queuedCount.value, scope: '本页', tone: 'info' },
  { key: 'running', label: '处理中', value: runningCount.value, scope: '本页', tone: 'warning' },
  { key: 'failed', label: '失败', value: failedCount.value, scope: '本页', tone: 'danger' }
])

function taskStatusTone(status) {
  if (status === 'success') return 'success'
  if (status === 'failed') return 'danger'
  if (status === 'running') return 'warning'
  if (status === 'pending') return 'info'
  return 'neutral'
}

async function load(options = {}) {
  const { skipIfLoading = false } = options
  if (skipIfLoading && loading.value) {
    return
  }
  const seq = ++loadSeq
  loading.value = true
  try {
    const params = {
      page: query.page,
      page_size: query.page_size
    }
    if (query.status) {
      params.status = query.status
    }
    const data = await getAdminTasks(params)
    if (seq !== loadSeq) {
      return
    }
    loadError.value = ''
    list.value = data.items || []
    total.value = data.total_count || 0
    lastRefreshedAt.value = new Date().toLocaleTimeString('zh-CN', { hour12: false })
  } catch (error) {
    if (seq !== loadSeq) {
      return
    }
    loadError.value = error?.message || '加载任务失败'
  } finally {
    if (seq === loadSeq) {
      loaded.value = true
      loading.value = false
    }
  }
}

function toNumber(value) {
  if (value === null || value === undefined || value === '') {
    return NaN
  }
  const n = Number(value)
  return Number.isFinite(n) ? n : NaN
}

function clampPercent(value) {
  if (!Number.isFinite(value)) return 0
  if (value < 0) return 0
  if (value > 100) return 100
  return Number(value.toFixed(2))
}

function resolveProgress(row) {
  const progress = toNumber(row.progress_percent)
  if (Number.isFinite(progress)) {
    return clampPercent(progress)
  }
  const source = toNumber(row.source_duration_seconds)
  const processed = toNumber(row.processed_seconds)
  if (source > 0 && Number.isFinite(processed) && processed >= 0) {
    return clampPercent((processed / source) * 100)
  }
  if (row.status === 'success') {
    return 100
  }
  return 0
}

function formatDuration(seconds) {
  if (!Number.isFinite(seconds) || seconds < 0) return '--'
  const totalSeconds = Math.floor(seconds)
  const h = Math.floor(totalSeconds / 3600)
  const m = Math.floor((totalSeconds % 3600) / 60)
  const s = totalSeconds % 60
  if (h > 0) {
    return `${String(h).padStart(2, '0')}:${String(m).padStart(2, '0')}:${String(s).padStart(2, '0')}`
  }
  return `${String(m).padStart(2, '0')}:${String(s).padStart(2, '0')}`
}

function formatDateTime(value) {
  return formatAdminDateTime(value, '--')
}

function formatRemaining(row) {
  if (row.status !== 'running') return '--'
  return formatDuration(toNumber(row.remaining_seconds))
}

function formatElapsed(row) {
  if (!row.started_at) return '--'
  const start = Date.parse(row.started_at)
  if (!Number.isFinite(start)) return '--'
  let end = Date.now()
  if (row.finished_at) {
    const finished = Date.parse(row.finished_at)
    if (Number.isFinite(finished)) {
      end = finished
    }
  }
  if (end < start) return '--'
  return formatDuration((end - start) / 1000)
}

function progressStatus(row) {
  if (row.status === 'failed') return 'exception'
  if (row.status === 'success') return 'success'
  return ''
}

// 进度条按状态取色：运行中用墨色，失败/完成才用语义色，避免与品牌红混淆
function progressColor(row) {
  if (row.status === 'failed') return 'var(--danger-600)'
  if (row.status === 'success') return 'var(--success-600)'
  return 'var(--ink)'
}

function resetQueryIdentity() {
  list.value = []
  total.value = 0
  loaded.value = false
  loadError.value = ''
}

function setStatus(status) {
  query.status = status
  query.page = 1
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

function statusLabel(status) {
  if (!status) return '全部'
  if (status === 'pending') return '排队'
  if (status === 'running') return '处理中'
  if (status === 'success') return '已完成'
  if (status === 'failed') return '失败'
  return status
}

function taskRowClassName({ row }) {
  if (row.status === 'failed') return 'task-row--failed'
  if (row.status === 'running') return 'task-row--running'
  return ''
}

// 长错误只在行内展示摘要，完整文本通过「复制」交给用户带走，避免整表被撑开
async function copyTaskError(row) {
  const text = String(row.error || '')
  if (!text) return
  const copied = await copyTextToClipboard(text)
  if (!copied) return
  copiedErrorID.value = String(row.id)
  if (copyTimer) clearTimeout(copyTimer)
  copyTimer = setTimeout(() => {
    copiedErrorID.value = ''
    copyTimer = null
  }, 2000)
}

function taskTitle(row) {
  const title = String(row.video_title || '').trim()
  return title || '未命名视频'
}

onMounted(async () => {
  await load()
  timer = setInterval(() => load({ skipIfLoading: true }), 5000)
})

onUnmounted(() => {
  if (timer) clearInterval(timer)
  if (copyTimer) clearTimeout(copyTimer)
})
</script>

<template>
  <Layout>
    <template #header-actions>
      <el-button class="task-refresh" :loading="loading" @click="load">立即刷新</el-button>
    </template>

    <div class="page-shell task-monitor-page" data-density="monitor">
      <Toolbar dense>
        <template #filters>
          <el-segmented
            class="status-filter"
            aria-label="任务状态筛选"
            :model-value="query.status"
            :options="statusOptions"
            @update:model-value="setStatus"
          />
        </template>
        <template #actions>
          <span v-if="lastRefreshedAt" class="refresh-meta tabular-num">最后刷新 {{ lastRefreshedAt }}</span>
          <StatusIndicator
            :label="backgroundRefreshing ? '正在刷新' : '每 5 秒自动刷新'"
            :tone="backgroundRefreshing ? 'info' : 'neutral'"
          />
        </template>
      </Toolbar>

      <MetricStrip :items="summaryMetrics" aria-label="任务摘要" />

      <el-alert v-if="loadError" type="error" :closable="false" :title="loadError">
        <template #default>
          <el-button link type="primary" @click="load">重试</el-button>
        </template>
      </el-alert>

      <el-skeleton v-if="initialLoading" :rows="12" animated />

      <SectionCard v-else-if="!loadError || list.length > 0" dense>
        <EmptyState
          v-if="list.length === 0"
          :title="hasStatusFilter ? '当前筛选无结果' : '暂无任务'"
          :description="hasStatusFilter ? '清除状态筛选后查看全部任务' : '任务创建后会显示在这里'"
        >
          <template v-if="hasStatusFilter" #action>
            <el-button @click="setStatus('')">清除筛选</el-button>
          </template>
        </EmptyState>
        <template v-else>
          <div class="table-wrap">
            <el-table :data="list" border :row-class-name="taskRowClassName">
              <el-table-column prop="video_title" label="任务" min-width="160">
                <template #default="{ row }">
                  <div class="task-cell">
                    <strong>{{ taskTitle(row) }}</strong>
                    <span>任务 ID：{{ row.id }} · 视频 ID：{{ row.video_id || '--' }}</span>
                  </div>
                  <el-popover v-if="row.compression?.mode" placement="bottom-start" trigger="click" width="min(360px, 85vw)" title="压缩结果">
                    <template #reference>
                      <el-button link type="primary" size="small">查看压缩结果</el-button>
                    </template>
                    <CompressionResult :result="row.compression" />
                  </el-popover>
                </template>
              </el-table-column>
              <el-table-column prop="status" label="状态" width="96">
                <template #default="{ row }">
                  <StatusIndicator :label="statusLabel(row.status)" :tone="taskStatusTone(row.status)" />
                </template>
              </el-table-column>
              <el-table-column label="进度" min-width="110">
                <template #default="{ row }">
                  <el-progress
                    :stroke-width="6"
                    :percentage="resolveProgress(row)"
                    :status="progressStatus(row)"
                    :color="progressColor(row)"
                  />
                </template>
              </el-table-column>
              <el-table-column label="剩余时间" width="92">
                <template #default="{ row }">
                  <span class="task-time tabular-num">{{ formatRemaining(row) }}</span>
                </template>
              </el-table-column>
              <el-table-column label="已耗时" width="96">
                <template #default="{ row }">
                  <span class="task-time tabular-num">{{ formatElapsed(row) }}</span>
                </template>
              </el-table-column>
              <el-table-column prop="retry_count" label="重试" width="56" />
              <el-table-column prop="error" label="错误" min-width="170">
                <template #default="{ row }">
                  <div class="task-error-cell">
                    <el-tooltip :content="row.error || '无错误'" placement="top">
                      <span class="task-error" tabindex="0" :aria-label="row.error || '无错误'">{{ row.error || '--' }}</span>
                    </el-tooltip>
                    <el-button
                      v-if="row.error"
                      class="task-error-copy"
                      link
                      type="primary"
                      :aria-label="`复制任务 ${row.id} 的错误信息`"
                      @click="copyTaskError(row)"
                    >
                      {{ copiedErrorID === String(row.id) ? '已复制' : '复制' }}
                    </el-button>
                  </div>
                </template>
              </el-table-column>
              <el-table-column label="开始时间" width="160">
                <template #default="{ row }">
                  <span class="task-time tabular-num">{{ formatDateTime(row.started_at) }}</span>
                </template>
              </el-table-column>
              <el-table-column label="进度更新时间" width="160">
                <template #default="{ row }">
                  <span class="task-time tabular-num">{{ formatDateTime(row.progress_updated_at) }}</span>
                </template>
              </el-table-column>
            </el-table>
          </div>
          <div class="toolbar-row toolbar-row--end">
            <AdminTablePagination
              :current-page="query.page"
              :page-size="query.page_size"
              layout="total, prev, pager, next"
              :total="total"
              @current-change="setPage"
              @size-change="setPageSize"
            />
          </div>
        </template>
      </SectionCard>
    </div>
  </Layout>
</template>

<style scoped>
.task-monitor-page {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
}

.task-cell {
  display: grid;
  min-width: 0;
  gap: var(--space-1);
}

.task-cell strong,
.task-cell span {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.task-cell strong {
  color: var(--text-primary);
}

.task-cell span {
  color: var(--text-secondary);
  font-size: var(--text-caption);
  line-height: var(--leading-caption);
}

.refresh-meta {
  color: var(--text-muted);
  font-size: var(--text-caption);
  line-height: var(--leading-caption);
}

.task-time {
  font-size: var(--text-caption);
  white-space: nowrap;
}

.task-error-cell {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: var(--space-2);
}

.task-error-copy {
  flex: 0 0 auto;
}

/* 异常行用极浅底色局部强调，不整块铺红；运行中同理用信息色 */
.task-monitor-page :deep(.task-row--failed > td.el-table__cell) {
  background: color-mix(in srgb, var(--danger-600) 5%, var(--bg-surface));
}

.task-monitor-page :deep(.task-row--running > td.el-table__cell) {
  background: color-mix(in srgb, var(--info-600) 4%, var(--bg-surface));
}

.task-error {
  min-width: 0;
  flex: 1 1 auto;
  display: block;
  min-width: 0;
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.task-error:focus-visible {
  outline: 2px solid var(--line-focus);
  outline-offset: 2px;
}

@media (max-width: 63.9375rem) {
  .task-refresh {
    min-height: 44px;
  }

  .task-error {
    min-height: 44px;
    align-content: center;
  }

  .status-filter {
    max-width: 100%;
    overflow-x: auto;
    overscroll-behavior-x: contain;
  }

  .status-filter :deep(.el-segmented__group) {
    width: max-content;
    min-width: max-content;
  }

  :deep(.el-segmented__item) {
    min-width: 72px;
    min-height: 44px;
    flex: 0 0 auto;
  }

  .status-filter :deep(.el-segmented__item-label) {
    overflow: visible;
    text-overflow: clip;
    white-space: nowrap;
  }
}
</style>
