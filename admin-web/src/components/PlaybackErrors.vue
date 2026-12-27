<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute } from 'vue-router'
import { RefreshRight } from '@element-plus/icons-vue'
import SectionCard from './base/SectionCard.vue'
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
    <form class="filters" @submit.prevent="load()">
      <label>开始时间<input v-model="filters.from" type="datetime-local" /></label>
      <label>结束时间<input v-model="filters.to" type="datetime-local" /></label>
      <label>来源
        <el-select v-model="filters.entry" aria-label="来源" placeholder="全部来源">
          <el-option label="全部来源" value="" />
          <el-option v-for="(label, entry) in playbackEntries" :key="entry" :label="label" :value="entry" />
        </el-select>
      </label>
      <label>设备型号<el-input v-model="filters.device" clearable placeholder="品牌或型号" /></label>
      <label>影片<el-input v-model="filters.video" clearable placeholder="片名或视频 ID" /></label>
      <div class="buttons">
        <el-button type="primary" native-type="submit" :disabled="loading">查询</el-button>
        <el-button :disabled="loading" @click="reset()">重置</el-button>
      </div>
    </form>
    <el-alert v-if="error" :title="error" type="error" show-icon :closable="false" />
    <div v-if="rows.length" class="groups" aria-label="按已加载记录筛选">
      <button type="button" :aria-pressed="!group" @click="group = ''">已加载 {{ rows.length }} 条</button>
      <button v-for="item in groups" :key="item.label" type="button" :aria-pressed="group === item.label"
        @click="group = group === item.label ? '' : item.label">
        {{ item.label }} × {{ item.count }}
      </button>
    </div>
    <div v-if="rows.length" :key="group" class="results">
      <article v-for="row in visibleRows" :key="row.id">
        <div>
          <time>{{ new Date(row.created_at).toLocaleString('zh-CN', { hour12: false }) }}</time>
          <div class="source">{{ row.entry === 'cloud' ? '115 · ' : 'TV · ' }}{{ playbackEntries[row.entry] }}</div>
        </div>
        <div>
          <strong>{{ row.title || '影片已移除' }}</strong>
          <small>{{ row.video_id }}</small>
          <el-button link type="primary" :disabled="loading" @click="reset(row.video_id)">同片记录</el-button>
          <RouterLink v-if="row.video_id" class="task-link" :to="{ path: '/tasks', query: { video_id: row.video_id } }">同片任务</RouterLink>
        </div>
        <div>
          <strong>{{ playbackReason(row.code) }}</strong>
          <span v-if="row.http_status" class="status">HTTP {{ row.http_status }}</span>
          <div>{{ row.cause }}</div>
          <small>{{ row.code }}</small>
          <details><summary>排查建议</summary>{{ playbackAdvice(row) }}</details>
        </div>
        <div v-if="row.entry !== 'cloud'">
          <div>{{ row.device }} · v{{ row.version }}</div>
          <div>进度 {{ playbackPosition(row.position_ms) }} · 已重试 {{ row.retries }} 次</div>
        </div>
        <div v-if="row.diagnostics" class="diagnostics">
          <div v-for="line in playbackDiagnostics(row.diagnostics)" :key="line">{{ line }}</div>
        </div>
      </article>
    </div>
    <p v-else-if="!error" class="empty">{{ loading ? '正在读取播放错误…' : '未找到符合条件的播放错误记录' }}</p>
    <el-button v-if="more" :loading="loading" @click="load(true)">加载更早记录</el-button>
  </SectionCard>
</template>

<style scoped>
.filters, .results { color: var(--text-secondary); font-size: var(--text-small); }
.filters {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 188px), 1fr));
  align-items: end;
  gap: 12px;
}
label { display: grid; min-width: 0; gap: 6px; }
input {
  min-width: 0;
  height: 32px;
  box-sizing: border-box;
  padding: 0 8px;
  border: 1px solid var(--el-border-color);
  border-radius: var(--el-border-radius-base);
  background: var(--bg-surface);
  color: var(--text-primary);
  font: inherit;
}
.groups { display: flex; flex-wrap: wrap; gap: var(--space-2); margin: var(--space-3) 0; }
.groups button {
  padding: 5px 10px;
  font: inherit;
  font-size: var(--text-small);
  border: 1px solid var(--line-strong);
  border-radius: var(--radius-sm);
  color: var(--text-secondary);
  background: var(--bg-surface);
  cursor: pointer;
}
.groups button[aria-pressed="true"] { background: var(--ink); color: var(--bg-surface); }
.task-link { margin-left: 8px; color: var(--text-primary); text-decoration: underline; }
summary { cursor: pointer; color: var(--text-primary); }
.results { max-height: 56vh; overflow: auto; }
article {
  display: grid;
  grid-template-columns: 164px 1.25fr 1.4fr 1fr;
  gap: 14px;
  padding: 14px 0;
  border-top: 1px solid var(--line-soft);
  overflow-wrap: anywhere;
  line-height: 1.65;
}
strong, time { color: var(--text-primary); }
time { font-variant-numeric: tabular-nums; }
.source { color: var(--primary-text); }
.diagnostics {
  grid-column: 1 / -1;
  padding: 8px 12px;
  border-left: 2px solid var(--line-soft);
  background: var(--bg-surface);
  font-variant-numeric: tabular-nums;
}
.diagnostics:empty { display: none; }
.status { color: var(--danger-600); margin-left: 8px; }
small { display: block; font: var(--text-caption)/1.6 var(--font-mono); color: var(--text-muted); }
.empty { text-align: center; color: var(--text-muted); }
@media (max-width: 1000px) {
  article { grid-template-columns: 1fr 1fr; gap: 8px; }
}
@media (max-width: 600px) {
  article { grid-template-columns: 1fr; }
  .source { display: inline; margin-left: 10px; }
}
</style>
