<script setup lang="ts">
import { computed, ref, shallowRef } from 'vue'
import { ArrowDown, ArrowUp, Download, Operation, Search } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'
import SectionCard from './base/SectionCard.vue'
import StatusIndicator from './base/StatusIndicator.vue'
import AdminTablePagination from './AdminTablePagination.vue'
import { ltx, type Overview } from '../api/ltx'
import { bytes, message, runLabels, runTones, states } from '../views/ltx'
import { formatAdminDateTime } from '../utils/dateTime'

type Runs = Awaited<ReturnType<typeof ltx.runs>>
const props = defineProps<{
  showQuota?: boolean
  overview?: Overview
  runs?: Runs
  version?: string
  syncing: boolean
  checking: boolean
  state: string
  scope: string
}>()
const emit = defineEmits<{
  filter: [filter: { scope?: string; state?: string }]
  settings: [name: 'network' | 'automation' | 'target']
  sync: []
  check: []
}>()
const latest = computed(() => props.runs?.items?.[0])
const stats = computed(() => props.overview?.stats)
const settings = computed(() => props.overview?.settings)
const logOpen = ref(false)
const expanded = ref(props.showQuota)
const olderRuns = shallowRef<Runs>()
const logLoading = ref(false)
const logs = computed(() => olderRuns.value || props.runs)
const statusFilters = ['available', 'waiting_links', 'matched', 'linked', 'queued', 'downloading', 'review', 'blocked', 'failed']
async function switchPage(page: number) {
  if (page === 1) {
    olderRuns.value = undefined
    return
  }
  logLoading.value = true
  try { olderRuns.value = await ltx.runs(page, 10) }
  catch (e) { ElMessage.error(message(e, '同步记录加载失败')) }
  finally { logLoading.value = false }
}
</script>

<template>
  <SectionCard dense>
    <button type="button" class="mobile-toggle" :aria-expanded="expanded" @click="expanded = !expanded">
      <span>待确认 {{ stats?.review ?? '—' }} · 本月剩余 {{ stats && stats.quota_total > 0 && stats.quota_remaining >= 0 ? stats.quota_remaining : '未知' }}</span>
      <span>同步与额度 {{ expanded ? '收起' : '展开' }}</span>
    </button>
    <div class="command">
      <div class="source">
        <a href="https://github.com/liqman/ltx-catalogue" rel="noopener noreferrer" target="_blank">liqman/ltx-catalogue</a>
        <span v-if="version" class="version" :title="version">{{ version.slice(0, 10) }}</span>
        <template v-if="latest">
          <StatusIndicator :label="runLabels[latest.status]" :tone="runTones[latest.status]" />
          <span>{{ formatAdminDateTime(latest.finished_at || latest.started_at) }}</span>
        </template>
        <el-button link @click="logOpen = true">同步记录</el-button>
      </div>
      <div class="actions">
        <el-button :icon="Operation" @click="emit('settings', 'network')">同步设置</el-button>
        <el-button :icon="Search" :loading="checking" :disabled="syncing || !stats?.total" @click="emit('check')">
          {{ checking ? '查重中' : '全库查重' }}
        </el-button>
        <el-button :icon="Download" type="primary" :loading="syncing" @click="emit('sync')">
          {{ syncing ? '同步中' : '立即同步' }}
        </el-button>
      </div>
    </div>

    <el-alert v-if="latest?.error" :title="latest.error" type="error" :closable="false" show-icon />
    <el-alert v-if="overview?.problem" :title="overview.problem" type="warning" :closable="false" show-icon />
    <el-alert v-if="overview?.quota_note" :title="overview.quota_note" type="warning" :closable="false" show-icon />
    <template v-if="stats && settings">
      <div class="work-summary highlights">
        <button type="button" :aria-pressed="scope === 'today'" @click="emit('filter', scope === 'today' ? {} : { scope: 'today' })">
          今日新增<b>{{ stats.today_new ?? '—' }}</b>
        </button>
        <button type="button" :aria-pressed="state === 'review'" @click="emit('filter', state === 'review' ? {} : { state: 'review' })">
          待确认<b>{{ stats.review ?? '—' }}</b>
        </button>
        <button type="button" :aria-pressed="scope === 'daily_today'" @click="emit('filter', scope === 'daily_today' ? {} : { scope: 'daily_today' })">
          今日已启动<b>{{ stats.daily_used ?? '—' }} <small v-if="stats.quota_total > 0 && stats.quota_remaining >= 0">/ {{ stats.daily_limit ?? '—' }}</small></b>
        </button>
        <button type="button" :aria-expanded="expanded" @click="expanded = !expanded">
          115 本月剩余<b>{{ stats.quota_total > 0 && stats.quota_remaining >= 0 ? stats.quota_remaining : '未知' }}</b>
        </button>
      </div>
      <button type="button" class="mobile-summary" :aria-expanded="expanded" @click="expanded = !expanded">
        <span>目录 {{ stats.total ?? '—' }} 条 · 去重 {{ stats.distinct_codes ?? '—' }} 个番号</span>
        <span>队列与容量 <el-icon><component :is="expanded ? ArrowUp : ArrowDown" /></el-icon></span>
      </button>
      <div class="coverage">
        <div class="counts">
          <button type="button" @click="emit('filter', {})">目录 <b>{{ stats.total }}</b> 条</button>
          <span>去重 <b>{{ stats.distinct_codes ?? '—' }}</b> 个番号</span>
          <button type="button" :aria-pressed="scope === 'covered'" @click="emit('filter', { scope: 'covered' })">
            已覆盖 <b>{{ stats.covered_codes }}</b> 个番号
          </button>
          <button type="button" :aria-pressed="scope === 'tasks'" @click="emit('filter', { scope: 'tasks' })">
            云下载任务 <b>{{ stats.task_count }}</b> 个
          </button>
          <button v-if="stats.background_wait" type="button" :aria-pressed="scope === 'background_wait'"
            @click="emit('filter', { scope: 'background_wait' })">
            后台等待 <b>{{ stats.background_wait }}</b> 个（不占并发名额）
          </button>
        </div>
        <span>可入库预计 {{ bytes(stats.estimated_bytes) }}，另有 {{ stats.unknown_sizes }} 个大小未知
          <el-tooltip content="只统计可入库的番号。同一番号有多个来源时按最大已知大小估算，未计入大小未知的番号。" placement="top">
            <el-button link aria-label="了解容量估算方式">估算说明</el-button>
          </el-tooltip>
        </span>
      </div>
      <div class="metrics" aria-label="按资源状态筛选">
        <button v-for="key in statusFilters" :key="key" type="button" :aria-pressed="state === key"
          @click="emit('filter', state === key ? {} : { state: key })">
          <span>{{ states[key].label }}</span>
          <b :class="stats[key] ? states[key].tone : ''">{{ stats[key] ?? 0 }}</b>
        </button>
      </div>
      <div class="queues">
        <div class="quota">
          <b>今日共享名额</b>
          <button type="button" :aria-pressed="scope === 'daily_today'" @click="emit('filter', { scope: 'daily_today' })">
            已启动 {{ stats.daily_used ?? '—' }} 个
          </button>
          <template v-if="stats.quota_remaining >= 0 && stats.quota_total > 0">
            <span>今日上限 {{ stats.daily_limit ?? '—' }}</span>
            <b>剩余 {{ stats.daily_left }}</b>
            <progress v-if="stats.daily_limit > 0" aria-label="今日共享名额已用" :max="stats.daily_limit" :value="stats.daily_used" />
            <span>本月自动提交 {{ stats.monthly_used }} / {{ stats.monthly_limit }} 次</span>
            <span>115 余额 {{ stats.quota_remaining }} / {{ stats.quota_total }} 次，预留 {{ stats.quota_reserved }} 次</span>
            <progress class="remaining" aria-label="115 本月剩余额度" :max="stats.quota_total" :value="stats.quota_remaining" />
          </template>
          <span v-else>等待核实 115 月额度</span>
        </div>
        <div>
          <b>新增优先</b>
          <span>{{ settings.auto_new ? '已开启' : '已暂停' }}</span>
          <button type="button" :aria-pressed="scope === 'today'" @click="emit('filter', { scope: 'today' })">今日新增 {{ stats.today_new ?? '—' }}</button>
          <button type="button" :aria-pressed="scope === 'new_today'" @click="emit('filter', { scope: 'new_today' })">已启动 {{ stats.new_used }}</button>
          <button type="button" :aria-pressed="scope === 'new_pending'" @click="emit('filter', { scope: 'new_pending' })">待处理 {{ stats.new_pending }}</button>
        </div>
        <div>
          <b>历史补录</b>
          <span>{{ !settings.auto_history ? '已暂停' : stats.history_protected ? '账号保护中' : overview?.waiting_for_sync ? '等待同步与查重' : '已开启' }}</span>
          <button type="button" :aria-pressed="scope === 'history_today'" @click="emit('filter', { scope: 'history_today' })">已启动 {{ stats.history_used }}</button>
          <button type="button" :aria-pressed="scope === 'history_pending'" @click="emit('filter', { scope: 'history_pending' })">待补录 {{ stats.history_pending }}</button>
        </div>
        <div>
          <span>自动翻译{{ settings.auto_translate ? '已开启' : '已关闭' }}</span>
          <el-button link type="primary" @click="emit('settings', 'automation')">管理自动入库</el-button>
          <el-button link @click="emit('settings', 'target')">115 专用目录</el-button>
        </div>
      </div>
    </template>
  </SectionCard>

  <el-drawer v-model="logOpen" size="min(620px, 100%)" title="LTX 同步记录" append-to-body @closed="olderRuns = undefined">
    <p v-if="!logs?.items?.length">暂无同步记录</p>
    <article v-for="run in logs?.items" :key="run.id" class="log">
      <div class="source">
        <StatusIndicator :label="runLabels[run.status]" :tone="runTones[run.status]" />
        <b>{{ run.trigger === 'manual' ? '手动同步' : '每日同步' }}{{ run.baseline ? ' · 首次导入' : '' }}</b>
        <span>{{ formatAdminDateTime(run.started_at) }}</span>
      </div>
      <div v-if="run.version" class="version">版本 {{ run.version }}</div>
      <div v-if="['success', 'unchanged'].includes(run.status)">
        {{ run.total }} 行　新增 {{ run.added }}　更新 {{ run.updated }}　移除 {{ run.removed }}　恢复 {{ run.restored }}
      </div>
      <small v-if="run.finished_at">结束于 {{ formatAdminDateTime(run.finished_at) }}</small>
      <span v-if="run.error" class="danger">{{ run.error }}</span>
    </article>
    <template v-if="logs && logs.total_count > 10" #footer>
      <AdminTablePagination :current-page="logs.page" :total="logs.total_count" :page-size="10" :disabled="logLoading"
        :show-page-sizes="false" @current-change="switchPage" />
    </template>
  </el-drawer>
</template>

<style scoped>
.command, .source, .actions, .coverage, .queues, .queues > div, .counts {
  display:flex; align-items:center; flex-wrap:wrap; gap:var(--space-2) var(--space-3);
}
.command, .coverage, .queues { justify-content:space-between; }
.command, .coverage { padding-bottom:var(--space-3); }
.command { border-bottom:1px solid var(--line-soft); margin-bottom:var(--space-3); }
.el-button + .el-button { margin:0; }
.source, .coverage, .queues, .log { font-size:var(--text-small); color:var(--text-muted); }
.source a, b { font-weight:600; color:var(--text-primary); }
.source a:hover { text-decoration:underline; }
.version { font-size:var(--text-caption); font-family:var(--font-mono); overflow-wrap:anywhere; }
button:not(.el-button) {
  background:none; border:0; padding:0; font:inherit; color:var(--text-secondary); cursor:pointer; font-variant-numeric:tabular-nums;
}
button:not(.el-button):hover, button[aria-pressed="true"] { color:var(--el-color-primary); }
.metrics { display:flex; flex-wrap:wrap; gap:6px; }
.metrics button {
  background:var(--bg-surface-muted); padding:7px 10px; border-radius:var(--radius-sm);
  display:flex; align-items:center; text-align:left; gap:6px; font-size:var(--text-small);
}
.metrics button:hover, .metrics button[aria-pressed="true"] { outline:1px solid var(--el-color-primary); }
.metrics button[aria-pressed="true"] { background: var(--selection-bg); }
.quota progress { height: 6px; border: 0; width: 104px; appearance: none; background: var(--bg-surface-strong); border-radius: 8px; overflow: hidden; color: var(--info-600); }
.quota .remaining { color: var(--primary); }
.quota progress::-webkit-progress-bar { background: transparent; }
.quota progress::-webkit-progress-value { background: currentColor; }
.quota progress::-moz-progress-bar { background: currentColor; }
.metrics b { font-size:var(--text-small); font-variant-numeric:tabular-nums; }
.warning { color:var(--warning-600); }
.danger { color:var(--danger-600); }
.queues { margin-top:var(--space-3); }
.quota { flex-basis:100%; padding-bottom:var(--space-2); border-bottom:1px solid var(--line-soft); }
.log { display:grid; gap:6px; border-bottom:1px solid var(--line-soft); padding:14px 0; overflow-wrap:anywhere; }
.el-alert { margin-bottom:var(--space-3); }
button.mobile-summary { display:flex; align-items:center; justify-content:space-between; flex-wrap:wrap; gap:6px; width:100%; margin-block:12px; font-size:var(--text-small); }
.mobile-summary[aria-expanded="false"] ~ .metrics,
.mobile-summary[aria-expanded="false"] ~ .coverage,
.mobile-summary[aria-expanded="false"] ~ .queues { display:none; }
@container (max-width: 450px) {
  .metrics button { padding:8px 4px; text-align:center; font-size:var(--text-caption); }
  .metrics b { font-size:var(--text-body); }
  .queues > div { flex:1 1 100%; }
  .actions { gap:var(--space-1); display:grid; grid-template-columns:repeat(3, 1fr); width:100%; }
  .actions .el-button { padding-inline:4px; }
  .actions :deep(.el-icon:not(.is-loading)) { display:none; }
  .actions :deep(.el-button > span) { margin:0; }
}

.highlights button { padding:12px; font-size:var(--text-small); }
.highlights button:hover { background:var(--bg-surface-muted); }
.highlights button + button { box-shadow:inset 1px 0 var(--line-soft); }
@container (max-width: 740px) {
  .metrics { display:grid; grid-template-columns:repeat(3,minmax(0,1fr)); }
  .metrics button { padding:6px; flex-wrap:wrap; justify-content:space-between; min-height:44px; }
}
.work-summary.highlights { border:0; border-radius:0; }
button.mobile-toggle { display:none; }
@container (max-width: 670px) {
  button.mobile-toggle { display:flex; align-items:center; min-height:40px; width:100%; justify-content:space-between; gap:6px; flex-wrap:wrap; font-size:var(--text-small); }
  .mobile-toggle[aria-expanded="false"] ~ :is(.command, .highlights, .mobile-summary) { display:none; }
  .mobile-toggle[aria-expanded="true"] ~ .command { margin-top:12px; }
}
</style>
