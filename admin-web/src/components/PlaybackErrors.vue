<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute } from 'vue-router'
import { ArrowDown, RefreshRight, Search, VideoPlay } from '@element-plus/icons-vue'
import SectionCard from './base/SectionCard.vue'
import EmptyState from './base/EmptyState.vue'
import request from '../api/request'
import { playbackGroups, playbackGroupLabel, playbackAdvice, playbackDiagnostics, playbackEntries, playbackParams, playbackPosition, playbackReason } from './playbackErrors'

type Row = {
  diagnostics?: Record<string, string | number>
  id: number, created_at: string, entry: string, title: string, video_id: string, code: string,
  http_status: number, position_ms: number, retries: number, device: string, version: string, cause: string
}
const defaults = { from: '', to: '', device: '', video: '', entry: '' }
const route = useRoute()
const filters = reactive({ ...defaults, video: typeof route.query.video_id === 'string' ? route.query.video_id : '' })
const rows = ref<Row[]>([])
const group = ref('')
const groups = computed(() => playbackGroups(rows.value))
const visibleRows = computed(() => group.value ? rows.value.filter(row => playbackGroupLabel(row) === group.value) : rows.value)
const loading = ref(false)
const error = ref('')
const more = ref(false)
const expanded = ref(new Set<number>())
function toggleDetails(id: number) {
  if (expanded.value.has(id)) expanded.value.delete(id)
  else expanded.value.add(id)
}
let applied = {}
async function load(append = false) {
  if (loading.value) return
  loading.value = true
  error.value = ''
  try {
    const params = append ? { ...applied, before: rows.value.at(-1)?.id } : playbackParams(filters)
    const result = await request.get('/admin/playback-errors', { params })
    if (!append) {
      applied = params
      group.value = ''
      expanded.value.clear()
    }
    rows.value = append ? [...rows.value, ...result.items] : result.items
    more.value = result.has_more
  } catch (e) {
    if (!append) {
      rows.value = []
      more.value = false
    }
    error.value = e instanceof RangeError
      ? e.message : '播放错误日志读取失败，请稍后重试'
  } finally {
    loading.value = false
  }
}

function reset(video = '') {
  Object.assign(filters, defaults, { video })
  load()
}
onMounted(() => load())
</script>

<template>
  <SectionCard>
    <template #title>播放错误日志</template>
    <template #description>近 30 天的 TV 与 115 取流错误，按接收时间倒序显示。历史记录不能说明当前播放状态。</template>
    <template #actions>
      <el-button :loading="loading" :icon="RefreshRight" @click="load()">刷新</el-button>
    </template>
    <div class="playback-body">
      <form class="filters" @submit.prevent="load()">
        <label class="video-filter">影片
          <el-input v-model="filters.video" :prefix-icon="Search" clearable placeholder="片名或视频 ID" />
        </label>
        <label>设备型号<el-input v-model="filters.device" clearable placeholder="品牌或型号" /></label>
        <label>来源
          <el-select v-model="filters.entry" aria-label="来源" placeholder="全部来源">
            <el-option label="全部来源" value="" />
            <el-option v-for="(label, entry) in playbackEntries" :key="entry" :label="label" :value="entry" />
          </el-select>
        </label>
        <label class="time-filter">开始时间<input v-model="filters.from" type="datetime-local" /></label>
        <label class="time-filter">结束时间<input v-model="filters.to" type="datetime-local" /></label>
        <div class="buttons">
          <el-button type="primary" native-type="submit" :disabled="loading">查询</el-button>
          <el-button :disabled="loading" @click="reset()">重置</el-button>
        </div>
      </form>
      <el-alert v-if="error" :title="error" type="error" show-icon :closable="false" />
      <div v-if="rows.length" class="groups" role="group" aria-label="按已加载记录筛选">
        <button type="button" :aria-pressed="!group" @click="group = ''">全部 <span>{{ rows.length }}</span></button>
        <button v-for="item in groups" :key="item.label" type="button" :aria-pressed="group === item.label"
          @click="group = group === item.label ? '' : item.label">
          {{ item.label }} <span>{{ item.count }}</span>
        </button>
      </div>
      <div v-if="rows.length" :key="group" class="results">
        <div class="result-heading" aria-hidden="true">
          <span>时间与来源</span><span>影片</span><span>失败原因</span><span>设备与进度</span><span>详情</span>
        </div>
        <article v-for="row in visibleRows" :key="row.id">
          <div class="when">
            <time :datetime="row.created_at">{{ new Date(row.created_at).toLocaleString('zh-CN', { hour12: false }) }}</time>
            <span class="source">{{ row.entry === 'cloud' ? '115 · ' : 'TV · ' }}{{ playbackEntries[row.entry] }}</span>
          </div>
          <div>
            <strong>{{ row.title || '影片已移除' }}</strong>
            <div v-if="row.video_id" class="related">
              <button type="button" :disabled="loading" @click="reset(row.video_id)">同片记录</button>
              <RouterLink :to="{ path: '/tasks', query: { video_id: row.video_id } }">同片任务</RouterLink>
            </div>
          </div>
          <div>
            <strong>{{ playbackReason(row.code) }}</strong>
            <span v-if="row.http_status" class="status">HTTP {{ row.http_status }}</span>
            <div class="secondary">{{ row.cause }}</div>
          </div>
          <div v-if="row.entry !== 'cloud'">
            <div>{{ row.device }} · v{{ row.version }}</div>
            <div class="secondary">进度 {{ playbackPosition(row.position_ms) }} · 重试 {{ row.retries }} 次</div>
          </div>
          <span v-else class="no-device">—</span>
          <button class="expand" type="button" :aria-expanded="expanded.has(row.id)" :aria-controls="'detail-' + row.id"
            @click="toggleDetails(row.id)">
            排查建议 <el-icon aria-hidden="true"><ArrowDown /></el-icon>
          </button>
          <div v-if="expanded.has(row.id)" :id="'detail-' + row.id" class="diagnostics">
            <p>{{ playbackAdvice(row) }}</p>
            <div class="codes"><span>错误码 <code>{{ row.code }}</code></span>
              <span v-if="row.video_id">视频 ID <code>{{ row.video_id }}</code></span>
            </div>
            <div v-for="line in playbackDiagnostics(row.diagnostics)" :key="line">{{ line }}</div>
          </div>
        </article>
      </div>
      <EmptyState v-else-if="!error" :icon="VideoPlay" :title="loading ? '正在读取播放错误…' : '没有符合条件的播放错误'"
        :description="loading ? '' : '可以调整筛选条件，或重置后查看最近 30 天的记录。'" />
      <el-button v-if="more" class="load-more" :loading="loading" @click="load(true)">加载更早记录</el-button>
    </div>
  </SectionCard>
</template>

<style scoped>
.playback-body { container-type: inline-size; color: var(--text-secondary); font-size: var(--text-small); }
.filters {
  display: grid;
  grid-template-columns: minmax(0,1.6fr) minmax(0,1.1fr) 120px 212px 212px auto;
  align-items: end;
  gap: 12px;
  margin-bottom: 20px;
}
label { display: grid; grid-template-columns: minmax(0, 1fr); min-width: 0; gap: 7px; font-weight: 500; }
input {
  min-width: 0;
  width: 100%;
  height: var(--control-height);
  box-sizing: border-box;
  padding: 0 10px;
  border: 1px solid var(--line-strong);
  border-radius: var(--radius-sm);
  background: var(--bg-surface);
  color: var(--text-primary);
  font: var(--text-small) var(--font-sans);
}
.buttons, .groups, .related, .codes { display: flex; gap: 8px; align-items: center; }
.buttons .el-button { flex: 1; }
.groups { flex-wrap: wrap; margin: 20px 0 16px; }
.groups button, .related button, .expand {
  border: 0;
  background: transparent;
  padding: 0;
  cursor: pointer;
  color: inherit;
  font: inherit;
}
button:disabled { cursor: default; }
button:focus-visible, input:focus-visible { outline: 2px solid var(--line-focus); outline-offset: 2px; }
.groups button {
  padding: 7px 12px;
  border-radius: var(--radius-full);
  background: var(--bg-surface-muted);
  color: var(--text-secondary);
  line-height: 1.4;
}
.groups button span { margin-left: 4px; font-weight: 600; font-variant-numeric: tabular-nums; }
.groups button:hover { background: var(--bg-surface-strong); }
.groups button[aria-pressed="true"] { background: var(--ink); color: var(--bg-canvas); }
.results { max-height: 60dvh; overflow: auto; line-height: 1.6; }
.result-heading, article {
  display: grid;
  grid-template-columns: 158px minmax(0,1.1fr) minmax(0,1.4fr) minmax(0,1fr) 76px;
  gap: 16px;
  align-items: start;
  padding: 16px 14px;
  overflow-wrap: anywhere;
}
.result-heading {
  position: sticky;
  z-index: 1;
  top: 0;
  background: var(--bg-surface-muted);
  border-radius: var(--radius-sm);
  padding-block: 10px;
  color: var(--text-muted);
  font-weight: 550;
}
article + article { border-top: 1px solid var(--line-soft); }
strong { color: var(--text-primary); font-weight: 600; font-size: var(--text-body); }
time { display: block; font-variant-numeric: tabular-nums; }
.source, .secondary, .related { margin-top: 5px; color: var(--text-muted); }
.source { display: inline-block; font-size: var(--text-caption); }
.status {
  margin-left: 6px;
  display: inline-block;
  padding: 1px 6px;
  border-radius: var(--radius-xs);
  background: var(--danger-surface);
  color: var(--danger-600);
  font: var(--text-caption)/1.6 var(--font-mono);
}
.related { gap: 14px; flex-wrap: wrap; }
.related a, .related button { color: var(--primary-text); text-decoration: none; }
.related > :hover, .expand:hover { text-decoration: underline; }
.expand { display: inline-flex; align-items: center; gap: 4px; color: var(--text-primary); width: fit-content; }
.expand[aria-expanded="true"] .el-icon { transform: rotate(180deg); }
.diagnostics { grid-column: 1 / -1; background: var(--bg-surface-muted); padding: 14px 16px; border-radius: var(--radius-sm); }
.diagnostics p { margin: 0 0 6px; color: var(--text-primary); font-weight: 550; }
.codes { flex-wrap: wrap; gap: 4px 24px; color: var(--text-muted); margin-bottom: 4px; }
code { font-size: var(--text-caption); font-family: var(--font-mono); }
.load-more { display: flex; margin: 18px auto 0; }
@container (max-width: 1010px) {
  .filters { grid-template-columns: repeat(3, minmax(0, 1fr)); }
  .result-heading, article { gap: 12px; padding-inline: 8px; grid-template-columns: 150px minmax(0,1fr) minmax(0,1.2fr) minmax(0,1fr) 72px; }
}
@container (max-width: 850px) {
  .result-heading, .no-device { display: none; }
  .results { max-height: none; overflow: visible; }
  article { grid-template-columns: repeat(2, minmax(0, 1fr)); padding-inline: 0; }
  .when { display: flex; gap: 8px; flex-wrap: wrap; grid-column: 1 / -1; align-items: center; justify-content: space-between; }
  .source { margin: 0; }
  .expand, .related > * { min-height: 34px; display: inline-flex; align-items: center; }
}
@container (max-width: 680px) {
  .filters { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .video-filter, .buttons { grid-column: 1 / -1; }
}
@container (max-width: 465px) {
  .time-filter { grid-column: 1 / -1; }
  article { grid-template-columns: minmax(0, 1fr); gap: 10px; }
  .groups button { text-align: left; padding: 8px 12px; }
}
</style>
