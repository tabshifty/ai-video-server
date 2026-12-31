<script setup lang="ts">
import { useListState } from '../router/listState'
import { useRoute } from 'vue-router'
import { computed, onBeforeUnmount, onMounted, ref, shallowRef } from 'vue'
import { ElMessage } from 'element-plus'
import { Refresh, Search, SortDown, SortUp, VideoPlay } from '@element-plus/icons-vue'
import { ltx, type Overview, type Resource } from '../api/ltx'
import AdminTablePagination from '../components/AdminTablePagination.vue'
import Layout from '../components/Layout.vue'
import EmptyState from '../components/base/EmptyState.vue'
import SectionCard from '../components/base/SectionCard.vue'
import StatusIndicator from '../components/base/StatusIndicator.vue'
import LtxDashboard from '../components/LtxDashboard.vue'
import LtxResource from '../components/LtxResource.vue'
import LtxSettings from '../components/LtxSettings.vue'
import VideoQuickPreview from '../components/VideoQuickPreview.vue'
import { canStart, coverURL, message, progressLabel, scopes, sourceSummary, states, statusFor, titleFor, useResourceList } from './ltx'

const route = useRoute()
const { load, list, query, loading, error, reset } = useResourceList()
useListState(query, {
  scope: Object.keys(scopes), state: Object.keys(states), protocol: ['ed2k', 'magnet'],
  sort: ['added_at', 'date', 'score'], order: ['asc', 'desc']
}, { rows: () => list.value?.items })
const keyword = ref(query.q)
const detail = ref<number>()
const settingTab = ref<'network' | 'automation' | 'target'>()
const overview = shallowRef<Overview>()
const runs = shallowRef<Awaited<ReturnType<typeof ltx.runs>>>()
const warning = ref('')
const operation = ref('')
const pending = ref(new Set<number>())
const preview = shallowRef<Awaited<ReturnType<typeof ltx.video>>>()
const opening = ref('')
const syncing = computed(() => operation.value === 'sync' || ['queued', 'running'].includes(runs.value?.items?.[0]?.status || ''))
const checking = computed(() => operation.value === 'check' || !!overview.value?.checking)
const filtered = computed(() => !!(query.q || query.state || query.scope || query.protocol))
const showReset = computed(() => filtered.value || keyword.value || query.sort !== 'added_at' || query.order !== 'desc')
const sortOptions = { added_at: '收录日期', date: '发行日期', score: '评分' }
let serial = 0
let timer: number

function filter(filters: { state?: string; scope?: string } = {}) {
  keyword.value = ''
  load({ state: '', scope: '', protocol: '', q: '', ...filters })
}

function select(changes: Partial<typeof query>) {
  load({ q: keyword.value.trim(), ...changes })
}

function clear() {
  keyword.value = ''
  reset()
}

async function refresh() {
  const current = ++serial
  const [status, logs] = await Promise.allSettled([ltx.overview(), ltx.runs(1, 10), load()])
  if (current !== serial) return
  const issues: string[] = []
  if (status.status === 'fulfilled') overview.value = status.value
  else issues.push(message(status.reason, '队列状态加载失败'))
  if (logs.status === 'fulfilled') runs.value = logs.value
  else issues.push(message(logs.reason, '同步记录加载失败'))
  warning.value = issues.join('，')
}

async function run(name: 'sync' | 'check') {
  if (operation.value) return
  operation.value = name
  try {
    if (name === 'sync') await ltx.sync()
    else await ltx.recheck()
    ElMessage.success(name === 'sync' ? '已提交同步任务' : '已安排全库查重')
  } catch (e) { ElMessage.error(message(e, '任务提交失败')) }
  finally {
    await refresh()
    operation.value = ''
  }
}

async function ingest(row: Resource) {
  if (!canStart(row) || pending.value.has(row.id)) return
  pending.value.add(row.id)
  try {
    await ltx.action(row, { action: 'ingest' })
    ElMessage.success('已提交核对，请查看资源状态')
  } catch (e) { ElMessage.error(message(e, '提交失败，请检查专用目录及资源状态')) }
  finally {
    await refresh()
    pending.value.delete(row.id)
  }
}

async function play(id: string) {
  if (opening.value || preview.value) return
  opening.value = id
  try { preview.value = await ltx.video(id) }
  catch (e) { ElMessage.error(message(e, '影片详情暂不可用，请刷新后重试')) }
  finally { opening.value = '' }
}

onMounted(() => {
  refresh()
  let idle = 0
  timer = window.setInterval(() => {
    if (document.hidden || loading.value || operation.value || pending.value.size || preview.value) return
    const stats = overview.value?.stats
    if (!syncing.value && !checking.value && !stats?.queued && !stats?.downloading && ++idle < 6) return
    idle = 0
    refresh()
  }, 5000)
})
onBeforeUnmount(() => window.clearInterval(timer))

const extraFilters = ref(false)
</script>

<template>
  <Layout>
    <template #header-actions>
      <el-button :icon="Refresh" :loading="loading" @click="refresh">刷新</el-button>
    </template>
    <div class="page-shell ltx-page" data-density="compact">
      <el-alert v-if="warning" :title="warning" type="warning" show-icon :closable="false" />
      <LtxDashboard :show-quota="route.query.quota === '1'" :overview="overview" :runs="runs" :version="list?.stats?.version"
        :syncing="syncing" :checking="checking" :state="query.state" :scope="query.scope"
        @filter="filter" @settings="settingTab = $event" @sync="run('sync')" @check="run('check')" />

      <SectionCard dense>
        <form class="filters catalogue-search" :class="{ expanded: extraFilters }" role="search" @submit.prevent="load({ q: keyword.trim() })">
          <el-input v-model="keyword" aria-label="搜索资源" placeholder="番号、片名、演员或片商" clearable
            @clear="load({ q: '' })" maxlength="200">
            <template #append><el-button native-type="submit" :icon="Search" aria-label="搜索" /></template>
          </el-input>
          <el-button class="mobile-filter" :aria-expanded="extraFilters" @click="extraFilters = !extraFilters">
            筛选{{ query.state || query.scope || query.protocol || query.sort !== 'added_at' || query.order !== 'desc' ? ' · 已用' : '' }}
          </el-button>
          <el-select :model-value="query.state" placeholder="全部状态" aria-label="关联状态" @change="select({ state: $event })">
            <el-option label="全部状态" value="" />
            <el-option v-for="(state, key) in states" :key="key" :label="state.label" :value="key" />
          </el-select>
          <div class="sort">
            <el-select :model-value="query.sort" aria-label="排序字段" @change="select({ sort: $event })">
              <el-option v-for="(name, key) in sortOptions" :key="key" :label="name" :value="key" />
            </el-select>
            <el-button :icon="query.order === 'desc' ? SortDown : SortUp"
              :title="query.order === 'desc' ? '降序，点击切换升序' : '升序，点击切换降序'"
              :aria-label="query.order === 'desc' ? '切换升序' : '切换降序'"
              @click="select({ order: query.order === 'desc' ? 'asc' : 'desc' })" />
          </div>
          <div class="work-controls">
            <el-button class="desktop-filter" :aria-expanded="extraFilters" @click="extraFilters = !extraFilters">更多筛选{{ query.scope || query.protocol ? ' · 已用' : '' }}</el-button>
            <el-button v-show="showReset" text @click="clear">重置</el-button>
          </div>
          <div v-show="extraFilters" class="resource-filters">
            <el-select :model-value="query.scope" placeholder="全部资源" aria-label="资源范围" @change="select({ scope: $event })">
              <el-option label="全部资源" value="" />
              <el-option v-for="(name, key) in scopes" :key="key" :label="name" :value="key" />
            </el-select>
            <el-select :model-value="query.protocol" placeholder="全部链接" aria-label="链接类型" @change="select({ protocol: $event })">
              <el-option label="全部链接" value="" />
              <el-option label="ED2K" value="ed2k" />
              <el-option label="磁力链" value="magnet" />
            </el-select>
          </div>
        </form>

        <el-alert v-if="error" :title="error" type="error" :closable="false" show-icon>
          <el-button link @click="load()">重新加载</el-button>
        </el-alert>
        <el-skeleton v-if="!list && loading" :rows="7" animated />
        <template v-else-if="list?.items?.length">
          <div class="heading"><b>资源清单</b><span>共 {{ list.total_count }} 条</span></div>
          <article v-for="item in list.items" :key="item.id" class="resource catalogue-line">
            <button type="button" class="cover" :aria-label="'查看 ' + item.code" @click="detail = item.id">
              <el-image v-if="coverURL(item.cover)" :src="coverURL(item.cover)" fit="contain" loading="lazy"
                alt="" referrerpolicy="no-referrer">
                <template #error><span>封面不可用</span></template>
              </el-image>
              <span v-else>暂无封面</span>
            </button>
            <div class="identity">
              <div class="line">
                <button type="button" class="code" @click="detail = item.id">{{ item.code }}</button>
                <span>{{ !item.active ? '已移除' : item.historical ? '历史' : '新增' }}</span>
                <span>{{ item.score != null ? item.score + ' 分' : '暂无评分' }}{{ item.votes != null ? '（' + item.votes + ' 票）' : '' }}</span>
                <a v-if="coverURL(item.url)" :href="coverURL(item.url)" target="_blank" rel="noopener noreferrer">出处</a>
              </div>
              <button class="title" type="button" :title="titleFor(item)" @click="detail = item.id">{{ titleFor(item) }}</button>
              <p v-if="item.title_zh && item.title" :title="item.title">{{ item.title }}</p>
              <p :title="item.actors">{{ item.actors || '演员未知' }} · {{ item.maker || '片商未知' }} · 导演 {{ item.director || '未知' }}</p>
            </div>
            <details class="timeline">
              <summary>{{ item.workflow?.state === 'waiting_links' ? '暂无下载链接' : sourceSummary(item.links) }}</summary>
              <span>发行 {{ item.date || '未知' }}</span>
              <span>收录 {{ item.added_at || '未知' }}</span>
              <span :title="item.version">版本 {{ item.version?.slice(0, 10) || '未知' }}</span>
            </details>
            <div class="progress">
              <StatusIndicator v-bind="statusFor(item)" />
              <p v-if="item.workflow?.state === 'waiting_links'">补链后自动查重</p>
              <p v-else-if="item.workflow?.reason" :title="item.workflow.reason">{{ item.workflow.reason }}</p>
              <span v-if="item.workflow?.progress != null && item.workflow.state === 'downloading'">{{ progressLabel(item.workflow.progress) }}</span>
              <span v-if="item.workflow?.scrape_state">刮削 · {{ item.workflow.scrape_state }}</span>
              <span v-if="item.workflow?.translation_state">翻译 · {{ item.workflow.translation_state }}</span>
            </div>
            <div class="actions">
              <el-button v-if="item.workflow?.video_id" :icon="VideoPlay" type="primary" plain
                :loading="opening === item.workflow.video_id" @click="play(item.workflow.video_id)">查看并试播</el-button>
              <el-button v-else-if="canStart(item)" type="primary" plain :loading="pending.has(item.id)" @click="ingest(item)">
                一键入 115 并关联
              </el-button>
              <el-button :type="item.workflow?.state === 'review' ? 'primary' : 'default'"
                :disabled="pending.has(item.id)" @click="detail = item.id">
                {{ item.workflow?.state === 'review' ? '核对资源' : '详情' }}
              </el-button>
            </div>
          </article>
          <AdminTablePagination :current-page="query.page" :page-size="query.page_size" :total="list.total_count"
            @current-change="load({ page: $event })" @size-change="load({ page_size: $event })" />
        </template>
        <EmptyState v-else-if="!error && filtered" title="没有符合条件的资源" description="尝试其他关键词或筛选范围。">
          <template #action><el-button @click="clear">清除筛选</el-button></template>
        </EmptyState>
        <EmptyState v-else-if="!error" :title="syncing ? '正在同步清单' : '资源库暂无内容'"
          description="首次同步会导入历史清单并核对片库。确认 115 专用目录后可按需启用自动入库。">
          <template #action><el-button @click="settingTab = 'network'">配置同步与代理</el-button></template>
        </EmptyState>
      </SectionCard>
    </div>

    <LtxSettings v-if="settingTab" :initial="settingTab" @saved="refresh" @close="settingTab = undefined" />
    <LtxResource v-if="detail" :id="detail" :auto-translate="overview?.settings.auto_translate" :wait-minutes="overview?.settings.wait_minutes"
      @play="play" @changed="refresh" @close="detail = undefined" />
    <VideoQuickPreview v-if="preview" :start="{ page: 1, size: 1, total: 1, rows: [preview], index: 0 }"
      :filters="{}" @close="preview = undefined" />
  </Layout>
</template>

<style scoped>
.ltx-page { container-type:inline-size; }
.filters { display:grid; gap:8px; grid-template-columns:minmax(220px,1fr) 150px 120px 120px 160px auto; margin-bottom:16px; }
.sort, .line, .heading, .actions { display:flex; align-items:center; gap:8px; }
.line, .actions { flex-wrap:wrap; }
.sort .el-button { padding:0 8px; }
.heading, .resource { font-size:var(--text-small); color:var(--text-muted); }
.heading { padding:8px 0; }
.heading b, .timeline b { color:var(--text-secondary); font-weight:500; }
.resource {
  display:grid; grid-template-columns:150px minmax(0,1fr) 155px minmax(122px, 0.4fr) 155px;
  align-items:center; gap:16px; border-top:1px solid var(--line-soft); padding:16px 0; line-height:1.5;
}
.resource > * { min-width:0; }
.resource button:not(.el-button) { border:0; padding:0; font:inherit; cursor:pointer; }
.resource .cover { display:grid; place-items:center; height:98px; background:var(--bg-surface-muted); color:var(--text-muted); border-radius:var(--radius-sm); overflow:hidden; }
.cover .el-image { width:100%; height:98px; }
.resource button.code, .resource button.title { color:var(--text-primary); background:none; font-weight:600; text-align:left; }
.resource button.title { width:100%; font-size:var(--text-body); }
.resource button.code { font-family:var(--font-mono); overflow-wrap:anywhere; }
.resource button:not(.el-button):hover, .resource a { color:var(--el-color-primary); }
.identity, .timeline, .progress { display:grid; gap:4px; grid-template-columns:minmax(0,1fr); }
.identity p, .identity .title, .progress p { white-space:nowrap; overflow:hidden; text-overflow:ellipsis; margin:0; }
.actions { justify-content:flex-end; }
.actions .el-button { margin:0; }
.admin-table-pagination { margin-top:12px; }
@container (max-width: 990px) {
  .filters { grid-template-columns:repeat(4, minmax(0,1fr)); }
  .filters .el-input { grid-column:span 3; }
  .resource { grid-template-columns:120px minmax(0,1fr) 150px; gap:12px; }
  .timeline, .progress { grid-column:span 2; display:flex; flex-wrap:wrap; align-items:center; gap:8px; }
  .actions { grid-area:1 / 3 / 3 / 4; }
}
@container (max-width: 670px) {
  .filters { grid-template-columns:repeat(2, minmax(0,1fr)); }
  .filters .el-input { grid-column:span 2; }
  .filters > .el-button { grid-column:span 2; margin:0; }
  .resource { grid-template-columns:92px minmax(0,1fr); }
  .timeline, .progress, .actions { grid-column:1 / -1; grid-row:auto; }
  .actions { justify-content:flex-start; }
  .resource .cover, .cover .el-image { height:74px; }
}
@container (max-width: 350px) {
  .filters { grid-template-columns:minmax(0,1fr); }
  .filters .el-input, .filters > .el-button { grid-column:1; }
}

.catalogue-search { grid-template-columns:minmax(0,1fr) 140px 175px auto; }
.resource-filters { display:grid; grid-column:1/-1; grid-template-columns:repeat(2,minmax(0,1fr)); gap:8px; }
.catalogue-line { padding-block:12px; }
.catalogue-line details { display:block; overflow-wrap:anywhere; }
.catalogue-line summary { cursor:pointer; color:var(--text-secondary); }
.catalogue-line details span { display:block; }
@container(max-width:850px) { .catalogue-search {grid-template-columns:repeat(2,minmax(0,1fr));} .catalogue-search > .el-input {grid-column:1/-1;} }
@container(max-width:420px) { .catalogue-search, .resource-filters {grid-template-columns:minmax(0,1fr);} }
.mobile-filter { display:none; }
@container (max-width: 670px) {
  .catalogue-search { grid-template-columns:minmax(0,1fr) auto; gap:8px; }
  .catalogue-search > .el-input { grid-column:1; }
  .catalogue-search .mobile-filter { display:inline-flex; grid-column:2; }
  .catalogue-search > :is(.el-select, .sort, .work-controls) { grid-column:1/-1; }
  .catalogue-search:not(.expanded) > :is(.el-select, .sort, .work-controls),
  .catalogue-search .desktop-filter { display:none; }
}
</style>
