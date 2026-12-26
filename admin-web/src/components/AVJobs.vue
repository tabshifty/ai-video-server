<script setup>
import { computed, ref } from 'vue'
import { ArrowDown, Refresh, Search, InfoFilled } from '@element-plus/icons-vue'
import AVDateReview from './AVDateReview.vue'
import AVJobRow from './AVJobRow.vue'
import { jobCounts, jobHistory, retryMode } from './avScrapeReview'
import request from '../api/request'
import { ElMessage, ElMessageBox } from 'element-plus'

const props = defineProps({
  dirty: Boolean,
  reviewOnly: Boolean,
  ids: { type: Array, default: () => [] },
  sites: { type: Array, default: () => [] },
})
const emit = defineEmits(['reviewed', 'recapture'])
const reviewing = ref(null)
function openReview(job) {
  if (props.dirty) {
    ElMessage.warning('请先保存或取消资料修改，再核对日期')
    return
  }
  reviewing.value = job
}
function reviewed() {
  reviewing.value = null
  emit('reviewed')
  if (visible.value) load()
}
async function recapture(site) {
  if (props.reviewOnly) {
    reviewing.value = null
    emit('recapture')
    return
  }
  const job = reviewing.value
  if (await submit('preview', [job.video], site)) reviewing.value = null
}
const modes = {
  missing: { label: '补抓缺失及过期来源', hint: '补抓缺失来源及上次成功抓取已满 30 天的来源。' },
  fc2_missing: { label: '补抓 FC2 缺失字段', hint: '保留已有资料，只补充缺失字段。非 FC2 影片将跳过。' },
  retry: { label: '重试失败来源', hint: '只重试所选影片中未成功的来源。' },
  preview: { label: '仅抓取供预览', hint: '只保存来源。请回到 AV 资料刷新并预览聚合结果，保存后生效。' },
  refresh: { label: '强制刷新', hint: '重新抓取所选来源，包括近期已成功抓取的来源。' },
}
const filters = { all: '全部', active: '进行中', attention: '需关注', done: '已完成' }
const visible = ref(false)
const jobs = ref([])
const loading = ref(false)
const busy = ref(false)
const mode = ref('missing')
const site = ref('')
const showSite = computed(() => props.sites.length && ['preview', 'refresh'].includes(mode.value))
const filter = ref('all')
const search = ref('')
const history = computed(() => jobHistory(jobs.value, filter.value, search.value))

function open() {
  mode.value = 'missing'
  site.value = ''
  filter.value = 'all'
  search.value = ''
  load()
}

async function load() {
  visible.value = true
  loading.value = true
  try {
    jobs.value = (await request.get('/admin/av-scrape/jobs')) || []
  } catch {
    ElMessage.error('任务读取失败')
  } finally {
    loading.value = false
  }
}

function modeLabel(mode) {
  return mode === 'preview_retry' ? '预览重试' : modes[mode]?.label || mode
}

async function submit(mode, ids, source) {
  busy.value = true
  try {
    const body = { mode, ids, site: source }
    const list = await request.post('/admin/av-scrape/jobs', body)
    const count = list.filter((x) => x.message === '待抓取').length
    await ElMessageBox.confirm(
      (mode === 'fc2_missing' ? '仅补充 FC2 缺失字段，保留已有资料。非 FC2 影片将跳过。\n' : '') +
        list.map((x) => (x.code || x.id) + ' · ' + x.message + ' ' + (x.sites || []).join('、')).join('\n'),
      '已选 ' + list.length + ' 项，待抓取 ' + count + ' 项',
      {
        customClass: 'av-job-plan',
        cancelButtonText: '取消',
        confirmButtonText: '提交任务',
      },
    )
    const result = await request.post('/admin/av-scrape/jobs', { ...body, commit: true })
    if (result.some((x) => x.message === '入队失败')) ElMessage.warning('有任务未能入队，请重试')
    filter.value = 'all'
    search.value = ''
    await load()
    return true
  } catch (e) {
    if (e instanceof Error) ElMessage.error(e.message)
  } finally {
    busy.value = false
  }
}
defineExpose({ load, openReview })
</script>
<template>
  <el-button v-if="!reviewOnly" @click="open">AV 刮削任务</el-button>
  <el-drawer v-model="visible" title="AV 刮削任务" size="min(820px, 100vw)" header-class="av-job-header" append-to-body>
    <template #header="{ titleId, titleClass }">
      <span :id="titleId" :class="titleClass" role="heading" aria-level="2">AV 刮削任务</span>
      <el-button text :icon="Refresh" :loading="loading" :disabled="busy" @click="load">刷新进度</el-button>
    </template>

    <section v-if="ids.length" class="composer">
      <div class="controls">
        <strong>已选 {{ ids.length }} 部影片</strong>
        <el-select v-model="mode" aria-label="刮削方式" :disabled="busy">
          <el-option v-for="(item, key) in modes" :key="key" :label="item.label" :value="key" />
        </el-select>
        <el-select v-if="showSite" v-model="site" clearable placeholder="全部站点" aria-label="抓取站点" :disabled="busy">
          <el-option v-for="name in sites" :key="name" :value="name" />
        </el-select>
        <el-button type="primary" :loading="busy" @click="submit(mode, ids, showSite ? site : '')">查看抓取计划</el-button>
      </div>
      <p>{{ modes[mode].hint }}</p>
    </section>
    <p v-else class="composer tip">
      <el-icon><InfoFilled /></el-icon>在视频列表勾选影片后，可批量提交刮削任务。
    </p>

    <div class="history-head">
      <h3>任务记录</h3>
      <span>最近 30 批</span>
      <el-input v-model="search" clearable :prefix-icon="Search" placeholder="搜索片名或批次" aria-label="搜索片名或批次" />
    </div>
    <div class="filters" role="group" aria-label="按任务状态筛选">
      <button v-for="(label, key) in filters" :key="key" :aria-pressed="filter === key" @click="filter = key">
        {{ label }} <span>{{ history.counts[key] }}</span>
      </button>
    </div>
    <el-empty v-if="!history.batches.length" :image-size="84"
      :description="loading ? '正在读取任务…' : jobs.length ? '没有符合条件的任务' : '暂无刮削任务'" />
    <component
      :is="batch.total > 1 ? 'details' : 'section'"
      v-for="(batch, index) in history.batches"
      :key="batch.id"
      class="batch"
      :open="batch.total > 1 && (index === 0 || filter !== 'all' || !!search)"
    >
      <summary v-if="batch.total > 1">
        <div class="batch-info">
          <strong>{{ modeLabel(batch.rows[0].mode) }}</strong>
          <span>批次 {{ batch.id.slice(0, 8) }}</span>
          <span v-if="batch.rows.length < batch.total">匹配 {{ batch.rows.length }} 项</span>
          <span v-for="(count, state) in jobCounts(batch.rows)" :key="state">{{ state }} {{ count }}</span>
        </div>
        <div class="progress">
          已结束 {{ batch.ended }} / {{ batch.total }}
          <el-progress :percentage="batch.ended / batch.total * 100" :stroke-width="4" :show-text="false"
            :color="batch.ended === batch.total ? 'var(--text-muted)' : 'var(--primary)'" />
        </div>
        <el-icon class="arrow"><ArrowDown /></el-icon>
      </summary>
      <AVJobRow
        v-for="job in batch.rows"
        :key="job.id"
        :job="job"
        :single-mode-label="batch.total === 1 ? modeLabel(job.mode) : ''"
        :busy="busy"
        @review="openReview(job)"
        @retry="submit(retryMode(job.mode), [job.video], job.site)"
      />
    </component>
  </el-drawer>
  <AVDateReview v-if="reviewing" :job="reviewing" @close="reviewing = null" @saved="reviewed" @recapture="recapture" />
</template>

<style scoped>
:global(.av-job-header .el-drawer__close-btn) { display: grid; place-items: center; }
:global(.av-job-plan .el-message-box__message) {
  max-height: 55vh;
  overflow: auto;
  overflow-wrap: anywhere;
  white-space: pre-line;
}

.composer {
  margin: 0 0 24px;
  padding: 16px;
  border-radius: var(--radius-md);
  background: var(--bg-surface-muted);
  color: var(--text-primary);
}
.controls, .tip, .history-head, .filters, summary, .batch-info {
  display: flex;
  align-items: center;
  gap: 12px;
}
.controls strong { margin-right: auto; white-space: nowrap; }
.controls .el-select { max-width: 216px; min-width: 0; }
.controls .el-select + .el-select { max-width: 152px; }
.composer p, .tip, .history-head span, summary {
  color: var(--text-muted);
  font-size: var(--text-small);
  line-height: 1.6;
}
.composer p { margin: 8px 0 0; }
.tip { gap: 8px; padding-block: 12px; }
.tip .el-icon { flex-shrink: 0; font-size: 16px; }
.history-head h3 { margin: 0; font-size: var(--text-h2); }
.history-head .el-input { max-width: 240px; margin-left: auto; }
.filters { gap: 28px; margin-top: 6px; border-bottom: 1px solid var(--line-soft); }
.filters button {
  display: flex;
  align-items: center;
  gap: 6px;
  min-height: 46px;
  padding: 0;
  margin-bottom: -1px;
  border: 0;
  border-bottom: 2px solid transparent;
  background: none;
  font: inherit;
  color: var(--text-secondary);
  cursor: pointer;
}
.filters span { font-size: var(--text-caption); font-variant-numeric: tabular-nums; }
.filters button:hover, .filters button[aria-pressed=true] { color: var(--primary-text); }
.filters button[aria-pressed=true] { border-color: var(--primary); font-weight: 600; }
.batch { border-bottom: 1px solid var(--line-soft); }
summary {
  padding: 12px;
  margin: 12px 0 0;
  list-style: none;
  background: var(--bg-surface-muted);
  border-radius: var(--radius-sm);
  cursor: pointer;
}
details.batch { padding-bottom: 12px; }
summary::-webkit-details-marker { display: none; }
summary:hover { background: var(--bg-surface-strong); }
.batch-info { flex-wrap: wrap; gap: 2px 12px; }
.batch-info strong { color: var(--text-primary); }
.progress { flex: 0 0 auto; margin-left: auto; font-variant-numeric: tabular-nums; }
.progress .el-progress { margin-top: 4px; }
details[open] .arrow { transform: rotate(180deg); }
@media (max-width: 680px) {
  .controls :deep(.el-select__wrapper), .controls .el-button, .history-head :deep(.el-input__wrapper) { min-height: 40px; }
  .controls, .history-head { flex-wrap: wrap; gap: 8px; }
  .controls strong, .history-head .el-input { width: 100%; max-width: none; }
  .controls .el-select, .controls .el-select + .el-select { max-width: none; }
  .controls .el-button { width: 100%; }
  .filters { gap: 0; justify-content: space-between; }
  .filters button { gap: 4px; font-size: var(--text-small); flex-wrap: wrap; justify-content: center; }
  .batch-info strong, .batch-info strong + span { width: 100%; }
  summary { gap: 8px; padding: 10px; }
}
</style>
