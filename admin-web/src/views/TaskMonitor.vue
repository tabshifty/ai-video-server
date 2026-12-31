<script setup>
import { taskLoadMessage } from './recovery'
import { useListState } from '../router/listState'
import { computed, onMounted, onUnmounted, reactive, ref } from 'vue'
import AdminTablePagination from '../components/AdminTablePagination.vue'
import StudioInspector from '../components/base/StudioInspector.vue'
import Layout from '../components/Layout.vue'
import CompressionResult from '../components/CompressionResult.vue'
import StatusIndicator from '../components/base/StatusIndicator.vue'
import SectionCard from '../components/base/SectionCard.vue'
import EmptyState from '../components/base/EmptyState.vue'
import { formatAdminDateTime } from '../utils/dateTime'
import { getAdminTasks, retryAdminTask } from '../api/admin'
import { useRoute } from 'vue-router'
import { confirmAction } from '../utils/confirmAction'
import { taskDiagnosis, taskFailures } from './taskDiagnostics'
import { copyTextToClipboard } from '../utils/clipboard'

const route = useRoute()
const videoFilter = typeof route.query.video_id === 'string' ? route.query.video_id : ''
const list = ref([])
const wideTable = ref(false)
const inspectedID = ref()
const selectedTask = computed(() => list.value.find(item => item.id === inspectedID.value))
const inspectedTask = computed(() => inspectedID.value === undefined ? list.value[0] : selectedTask.value ?? null)
const failures = computed(() => taskFailures(list.value))
const failureSummary = ref(null)
const retrying = ref(null)
const retryNotice = ref(null)
const total = ref(0)
const loading = ref(false)
const loaded = ref(false)
const loadError = ref('')
const loadDetail = ref('')
const query = reactive({ page: 1, page_size: 20, status: '' })
const lastRefreshedAt = ref('')
const copiedErrorID = ref('')
let timer = null
let copyTimer = null
let loadSeq = 0

const initialLoading = computed(() => loading.value && !loaded.value)
const backgroundRefreshing = computed(() => loading.value && loaded.value)
const hasStatusFilter = computed(() => query.status !== '' || !!videoFilter)
const statusOptions = [
  { label: '全部', value: '' },
  { label: '排队', value: 'pending' },
  { label: '处理中', value: 'running' },
  { label: '已完成', value: 'success' },
  { label: '失败', value: 'failed' },
  { label: '未恢复', value: 'unresolved' }
]
useListState(query, { status: statusOptions.map(option => option.value) }, {
  rows: list, inspected: inspectedID, table: wideTable, keep: ['video_id']
})

function summaryCount(status) {
  if (status === 'failed') return failureSummary.value?.attempts
  if (['pending', 'running', 'unresolved'].includes(status)) return failureSummary.value?.[status] ?? '—'
}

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
    if (videoFilter) params.video_id = videoFilter
    if (query.status) {
      params.status = query.status
    }
    const data = await getAdminTasks(params)
    if (seq !== loadSeq) {
      return
    }
    loadError.value = ''
    const lastPage = Math.max(1, Math.ceil((data.total_count || 0) / query.page_size))
    if (query.page > lastPage) {
      query.page = lastPage
      return load()
    }
    list.value = data.items || []
    failureSummary.value = data.failure_summary ?? null
    total.value = data.total_count || 0
    lastRefreshedAt.value = new Date().toLocaleTimeString('zh-CN', { hour12: false })
  } catch (error) {
    if (seq !== loadSeq) {
      return
    }
    loadError.value = taskLoadMessage(error)
    loadDetail.value = [error?.response?.status && 'HTTP ' + error.response.status, error?.message].filter(Boolean).join(' · ')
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

// 下载、转码中的进度统一使用蓝色，完成和失败使用各自的状态色。
function progressColor(row) {
  if (row.status === 'failed') return 'var(--danger-600)'
  if (row.status === 'success') return 'var(--success-600)'
  return 'var(--info-600)'
}

function resetQueryIdentity() {
  inspectedID.value = undefined
  lastRefreshedAt.value = ''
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

// 复制服务端返回的诊断摘要，超长历史日志由服务端截短。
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

async function retryTask(row) {
  if (retrying.value || !row.can_retry || row.status !== 'failed' || !row.video_id) return
  retrying.value = row.id
  try {
    await confirmAction(
      `重新转码「${taskTitle(row)}」？请先排除源文件与存储异常。将重新读取本地文件并占用转码资源，保留失败任务 #${row.id} 供核对。`,
      '重试转码任务', '确认重试', false
    )
    const result = await retryAdminTask(row.id, row.video_id)
    if (result?.enqueued !== true || result.video_id !== row.video_id) throw new Error('未收到对应视频的入队回执')
    retryNotice.value = { type: 'success', video: row.video_id, message: `任务 #${row.id} 已重新入队，工作进程开始后会生成新记录。请查看同片任务确认结果。` }
    await load()
  } catch (error) {
    if (error === 'cancel' || error === 'close') return
    retryNotice.value = {
      type: 'warning', video: row.video_id,
      message: `任务 #${row.id} 重试未确认。${error?.message || ''} 请先刷新同片任务，避免重复提交。`
    }
    await load()
  } finally {
    retrying.value = null
  }
}

onMounted(() => {
  load()
  timer = setInterval(() => load({ skipIfLoading: true }), 5000)
})

onUnmounted(() => {
  if (timer) clearInterval(timer)
  if (copyTimer) clearTimeout(copyTimer)
})

</script>

<template>
  <Layout>
    <template #inspector>
      <StudioInspector v-if="inspectedTask && !wideTable" title="任务详情" :automatic="!selectedTask" @close="inspectedID = null">
        <div class="task-detail">
          <StatusIndicator :label="statusLabel(inspectedTask.status)" :tone="taskStatusTone(inspectedTask.status)" />
          <h2>{{ taskTitle(inspectedTask) }}</h2>
          <el-progress :percentage="resolveProgress(inspectedTask)" :color="progressColor(inspectedTask)" />
          <dl>
            <dt>任务 ID</dt><dd>{{ inspectedTask.id }}</dd>
            <dt>视频 ID</dt><dd>{{ inspectedTask.video_id || '—' }}</dd>
            <dt>已耗时</dt><dd>{{ formatElapsed(inspectedTask) }}</dd>
            <dt>剩余时间</dt><dd>{{ formatRemaining(inspectedTask) }}</dd>
            <dt>开始时间</dt><dd>{{ formatDateTime(inspectedTask.started_at) }}</dd>
            <dt>进度更新</dt><dd>{{ formatDateTime(inspectedTask.progress_updated_at) }}</dd>
            <dt>自动重试</dt><dd>{{ inspectedTask.retry_count > 0 ? '第 ' + inspectedTask.retry_count + ' 次' : inspectedTask.failure_kind ? '首次' : '—' }}</dd>
            <template v-if="inspectedTask.video_failure_count > 0">
              <dt>同片累计失败</dt><dd>{{ inspectedTask.video_failure_count }} 次</dd>
            </template>
          </dl>
          <div v-if="inspectedTask.status === 'failed'" class="diagnosis">
            <b>{{ taskDiagnosis(inspectedTask).label }}</b>
            <p v-if="inspectedTask.video_status === 'ready'">视频已就绪，这条记录是历史失败。</p>
            <p v-else-if="['uploaded', 'processing'].includes(inspectedTask.video_status)">视频待处理或处理中。</p>
            <p v-else>{{ taskDiagnosis(inspectedTask).advice }}</p>
          </div>
          <div v-if="inspectedTask.error">
            <div class="error-header">错误信息
              <el-button link type="primary" @click="copyTaskError(inspectedTask)">
                {{ copiedErrorID === String(inspectedTask.id) ? '已复制' : '复制' }}
              </el-button>
            </div>
            <pre>{{ inspectedTask.error }}</pre>
          </div>
          <CompressionResult v-if="inspectedTask.compression?.mode" :result="inspectedTask.compression" />
          <div v-if="inspectedTask.video_id" class="task-links">
            <RouterLink v-if="!videoFilter" :to="{ path: '/tasks', query: { video_id: inspectedTask.video_id } }">同片任务</RouterLink>
            <RouterLink :to="{ path: '/settings', query: { video_id: inspectedTask.video_id } }">播放错误日志</RouterLink>
            <RouterLink v-if="inspectedTask.status === 'failed' && taskDiagnosis(inspectedTask).label === '空间不足'" to="/dashboard#storage">查看存储空间</RouterLink>
            <RouterLink v-if="inspectedTask.status === 'failed' && ['文件缺失', '源文件异常'].includes(taskDiagnosis(inspectedTask).label)" to="/settings?tab=logs">查看系统日志</RouterLink>
          </div>
          <p v-if="inspectedTask.status === 'failed'" class="work-caption">
            {{ inspectedTask.can_retry ? '可在此重试转码' : '这条失败记录不支持重试' }}
          </p>
        </div>
        <template v-if="inspectedTask.status === 'failed' && inspectedTask.can_retry" #actions>
          <el-button type="primary" :loading="retrying === inspectedTask.id" :disabled="!!retrying || !!loadError"
            @click="retryTask(inspectedTask)">重试转码</el-button>
        </template>
      </StudioInspector>
    </template>
    <template #header-actions>
      <el-button @click="wideTable = !wideTable">{{ wideTable ? '任务概览' : '完整表格' }}</el-button>
      <el-button class="task-refresh" :loading="loading" @click="load">立即刷新</el-button>
    </template>

    <div class="page-shell task-monitor-page" data-density="monitor">
      <div class="job-summary">
        <div class="work-bar">
          <h2>转码队列 <small>{{ hasStatusFilter ? '当前筛选 · 全部页' : '全库' }} · {{ lastRefreshedAt ? total : '—' }} 项</small></h2>
          <div class="work-controls">
            <span v-if="lastRefreshedAt" class="refresh-meta tabular-num">最后刷新 {{ lastRefreshedAt }}</span>
            <StatusIndicator
              :label="backgroundRefreshing ? '正在刷新' : '每 5 秒自动刷新'"
              :tone="backgroundRefreshing ? 'info' : 'neutral'"
            />
          </div>
        </div>
        <el-select class="mobile-status" placeholder="全部状态" aria-label="任务状态筛选" :model-value="query.status" @change="setStatus">
          <el-option v-for="option in statusOptions" :key="option.value" :value="option.value"
            :label="option.label + (lastRefreshedAt && summaryCount(option.value) != null ? ' · ' + summaryCount(option.value) : '')" />
        </el-select>
        <el-segmented class="status-filter" aria-label="任务状态筛选"
          :model-value="query.status" :options="statusOptions" @update:model-value="setStatus">
          <template #default="{ item }">
            {{ item.label }}
            <small v-if="lastRefreshedAt && summaryCount(item.value) != null">{{ summaryCount(item.value) }}</small>
          </template>
        </el-segmented>
        <div v-if="videoFilter" class="task-scope">
          <span>视频 ID {{ videoFilter }}</span>
          <RouterLink to="/tasks">清除视频筛选</RouterLink>
        </div>
        <details v-if="lastRefreshedAt && failureSummary" class="task-history tabular-num">
          <summary>{{ videoFilter ? '该视频' : '全库' }} · 全部页 · 未恢复 {{ failureSummary.unresolved }} 个视频 · 失败统计</summary>
          <div class="task-scope">
          <span>{{ videoFilter ? '该视频' : '全库' }}累计失败 {{ failureSummary.attempts }} 次</span>
          <span v-if="!videoFilter">涉及 {{ failureSummary.videos }} 个视频</span>
          <el-button link type="primary" @click="setStatus('unresolved')">未恢复 {{ failureSummary.unresolved }} 个</el-button>
          <span>视频和最新任务都失败时，计入未恢复。</span>
          </div>
        </details>
      </div>

      <el-alert v-if="retryNotice" :type="retryNotice.type" :title="retryNotice.message" @close="retryNotice = null">
        <RouterLink :to="{ path: '/tasks', query: { video_id: retryNotice.video } }" @click="videoFilter === retryNotice.video && setStatus('')">查看同片任务</RouterLink>
      </el-alert>

      <details v-if="failures.length" class="task-diagnostics">
        <summary>本页排查建议 · {{ failures.map(item => item.label + ' ' + item.count).join(' / ') }}</summary>
        <p v-for="item in failures" :key="item.label"><strong>{{ item.label }} × {{ item.count }}</strong>　{{ item.advice }}</p>
        <p>优先使用工作进程记录的原因，旧记录按错误文本分类。重试前会检查最新任务、视频状态与本地文件。</p>
      </details>

      <el-alert v-if="loadError" type="error" :closable="false" :title="loadError">
        <template #default>
          <el-button link type="primary" @click="load">重新加载</el-button>
          <details v-if="loadDetail"><summary>技术详情</summary>{{ loadDetail }}</details>
        </template>
      </el-alert>

      <el-skeleton v-if="initialLoading" :rows="12" animated />

      <SectionCard v-else-if="!loadError || list.length > 0" dense>
        <EmptyState
          v-if="list.length === 0"
          :title="hasStatusFilter ? '当前筛选无结果' : '暂无任务'"
          :description="hasStatusFilter ? '清除筛选后查看全部任务' : '任务创建后会显示在这里'"
        >
          <template v-if="hasStatusFilter" #action>
            <RouterLink v-if="videoFilter" to="/tasks">查看全部任务</RouterLink>
            <el-button v-else @click="setStatus('')">清除筛选</el-button>
          </template>
        </EmptyState>
        <template v-else>
          <div v-if="!wideTable" class="job-list">
            <div class="job-line job-head" aria-hidden="true">
              <span>任务</span><span>状态</span><span>进度</span><span class="elapsed">已耗时</span>
            </div>
            <button v-for="row in list" :key="row.id" class="job-line" type="button"
              :aria-pressed="inspectedTask?.id === row.id" @click="inspectedID = row.id">
              <div>
                <strong :title="taskTitle(row)">{{ taskTitle(row) }}</strong>
                <small v-if="row.status === 'failed'">{{ taskDiagnosis(row).label }} · {{ row.video_status === 'ready' ? '视频已就绪' : '任务 ' + row.id }}</small>
                <small v-else>任务 {{ row.id }} · {{ formatDateTime(row.progress_updated_at || row.started_at) }}</small>
              </div>
              <StatusIndicator :label="statusLabel(row.status)" :tone="taskStatusTone(row.status)" />
              <el-progress :percentage="resolveProgress(row)" :color="progressColor(row)" />
              <span class="elapsed">{{ formatElapsed(row) }}</span>
            </button>
          </div>
          <div v-else class="table-wrap">
            <el-table :data="list" border :row-class-name="taskRowClassName">
              <el-table-column prop="video_title" label="任务" min-width="160">
                <template #default="{ row }">
                  <div class="task-cell">
                    <strong :title="taskTitle(row)">{{ taskTitle(row) }}</strong>
                    <span :title="row.video_id">任务 ID：{{ row.id }} · 视频 ID：{{ row.video_id || '--' }}</span>
                  </div>
                  <div v-if="row.video_id" class="task-links">
                    <span v-if="row.video_failure_count > 0">同片累计失败 {{ row.video_failure_count }} 次</span>
                    <RouterLink v-if="!videoFilter" :to="{ path: '/tasks', query: { video_id: row.video_id } }">同片任务</RouterLink>
                    <RouterLink :to="{ path: '/settings', query: { video_id: row.video_id } }">播放日志</RouterLink>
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
              <el-table-column prop="retry_count" label="重试次数" width="84">
                <template #header>
                  <span title="本次入队后的自动重试序号。手动重试会重新计数，旧记录可能未记录序号。">自动重试</span>
                </template>
                <template #default="{ row }">
                  <span v-if="row.retry_count > 0">第 {{ row.retry_count }} 次</span>
                  <span v-else :title="row.failure_kind ? '首次执行' : '首次执行或旧记录未统计'">{{ row.failure_kind ? '首次' : '—' }}</span>
                </template>
              </el-table-column>
              <el-table-column prop="error" label="错误" min-width="170">
                <template #default="{ row }">
                  <div v-if="row.status === 'failed'" class="task-links">
                    <span :title="taskDiagnosis(row).advice">{{ taskDiagnosis(row).label }}</span>
                    <el-button v-if="row.can_retry" link :loading="retrying === row.id"
                      :disabled="!!retrying || !!loadError" @click="retryTask(row)">重试转码</el-button>
                    <span v-else-if="row.video_status === 'ready'">视频已就绪</span>
                    <span v-else-if="['uploaded', 'processing'].includes(row.video_status)">视频待处理或处理中</span>
                  </div>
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
.job-list { container-type: inline-size; }
.job-line {
  width: 100%;
  display: grid;
  gap: var(--space-3);
  grid-template-columns: minmax(0, 1fr) 80px 23% 80px;
  align-items: center;
  text-align: left;
  padding: 14px;
  background: transparent;
  color: var(--text-secondary);
  font: inherit;
  font-variant-numeric: tabular-nums;
  border: 0;
  border-bottom: 1px solid var(--line-soft);
  border-left: 3px solid transparent;
  cursor: pointer;
}
.job-head { background: var(--bg-surface-muted); color: var(--text-muted); font-size: 13px; cursor: default; padding-block: 10px; }
button.job-line:hover { background: var(--bg-surface-muted); }
@media (min-width: 64rem) {
  .job-line[aria-pressed="true"] { background: var(--selection-bg); border-left-color: var(--line-focus); }
}
.job-line strong, .job-line small { display: block; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.job-line strong { color: var(--text-primary); font-weight: 600; }
.job-line small { color: var(--text-muted); font-size: 12px; margin-top: 5px; }
.job-line :deep(.el-progress__text) { min-width: 42px; text-align: right; font-size: 13px !important; }
@container (max-width: 610px) {
  .job-line { grid-template-columns: minmax(0, 1fr) 68px 28%; padding-inline: 9px; }
  .elapsed { display: none; }
}
@container (max-width: 460px) {
  .job-head { display: none; }
  .job-line { grid-template-columns: minmax(0, 1fr) 68px; gap: 6px; }
  .job-line small { white-space: normal; overflow-wrap: anywhere; }
  .job-line .el-progress { grid-column: 1/-1; }
}
.task-detail { display: grid; gap: 18px; grid-template-columns: minmax(0, 1fr); overflow-wrap: anywhere; }
.task-detail h2 { font-size: 19px; line-height: 1.45; margin: 0; }
.task-detail dl { display: grid; gap: 12px; grid-template-columns: auto minmax(0,1fr); margin: 0; font-size: 13px; }
.task-detail dt { color: var(--text-muted); }
.task-detail dd { margin: 0; text-align: right; font-variant-numeric: tabular-nums; }
.error-header { display: flex; align-items: center; justify-content: space-between; }
.task-detail pre, .diagnosis { font-size: 13px; line-height: 1.7; padding: 12px; border-radius: var(--radius-sm); }
.task-detail pre { color: var(--text-secondary); background: var(--bg-canvas); white-space: pre-wrap; margin-bottom: 0; }
.diagnosis { background: var(--danger-surface); }
.diagnosis b { color: var(--danger-600); }
.diagnosis p { margin: 4px 0 0; }

.task-diagnostics {
  border: 1px solid var(--line-soft);
  border-radius: var(--radius-sm);
  padding: var(--space-3) var(--space-4);
  color: var(--text-secondary);
  background: var(--bg-surface);
  line-height: 1.65;
}
.task-diagnostics summary { cursor: pointer; font-weight: 600; color: var(--text-primary); }
.task-diagnostics p { margin: var(--space-2) 0 0; }
.task-links, .task-scope {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-2);
  font-size: var(--text-small);
  overflow-wrap: anywhere;
}
.task-monitor-page a { color: var(--text-primary); text-decoration: underline; text-underline-offset: 3px; }
.task-links .el-button { min-height: 24px; }
.task-history { column-gap: var(--space-4); color: var(--text-secondary); }
.task-history .el-button { margin: 0; }

.task-monitor-page {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
}

.task-monitor-page :deep(.el-table td.el-table__cell) {
  padding-block: var(--space-2);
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
  font-size: var(--text-small);
  line-height: var(--leading-caption);
}

.refresh-meta {
  color: var(--text-muted);
  font-size: var(--text-small);
  line-height: var(--leading-caption);
}

.task-time {
  font-size: var(--text-small);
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

@media (max-width: 31.25rem) {
  .status-filter {
    width: 100%;
    height: auto;
  }

  .status-filter :deep(.el-segmented__group) {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    width: 100%;
  }

  /* 单行滑块只跟随横坐标，换行后由每个选项自己显示选中背景。 */
  .status-filter :deep(.el-segmented__item-selected) {
    visibility: hidden;
  }

  .status-filter :deep(.el-segmented__item.is-selected) {
    background: var(--el-segmented-item-selected-bg-color);
    outline: 1px solid var(--line-strong);
    outline-offset: -1px;
  }
}

.job-summary { display:grid; grid-template-columns:minmax(0,1fr); gap:12px; }
.job-summary .status-filter { width:100%; height:auto; }
.job-summary .status-filter :deep(.el-segmented__item) { min-height:48px; flex:1 1 0; min-width:0; }
.status-filter small { display:block; font-size:var(--text-caption); opacity:.85; }
.mobile-status { display: none; }
summary { cursor: pointer; overflow-wrap: anywhere; }
@media (max-width: 47.9375rem) {
  .job-summary { gap: 8px; grid-template-columns:minmax(0,1fr) 42%; align-items:center; }
  .job-summary .work-bar h2 small { display:block; margin-left:0; }
  .job-summary > :is(.task-history, .task-scope) { grid-column:1/-1; }
  .job-summary .status-filter { display: none; }
  .job-summary .mobile-status { display: inline-flex; width: 100%; min-width: 0; }
  .mobile-status :deep(.el-select__wrapper) { width: 100%; }
  .job-summary .work-bar .work-controls { display: none; }
  .task-monitor-page { gap: 10px; }
  .task-diagnostics summary { font-size: var(--text-small); }
  .task-diagnostics { padding: 8px 12px; }
}
</style>
