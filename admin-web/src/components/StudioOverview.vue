<script setup lang="ts">
import { reactive, computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { ArrowLeft, ArrowRight, Cloudy, Film, FolderOpened, MagicStick, VideoPlay, Warning } from '@element-plus/icons-vue'
import { getTaskOverview, getAdminVideos, listCloudDownloads } from '../api/admin'
import { ltx, type Overview } from '../api/ltx'
import { formatFileSize, formatVideoDuration, getVideoThumbnailURL } from '../views/videoList.helpers'
import VideoQuickPreview from './VideoQuickPreview.vue'

const props = defineProps<{ stats: Record<string, number> }>()
type Movie = { id: string; title: string; type: string; status: string; duration_seconds: number; cloud_only?: boolean; file_size: number }
type Job = { id: number; video_id?: string; video_title?: string; progress_percent?: number }
type Jobs = { items: Job[]; total_count: number; failure_summary?: { unresolved: number } }

const films = shallowRef<Movie[]>([])
const failedImages = ref(new Set<string>())
const focus = ref(0)
const current = computed(() => films.value[focus.value])
const strip = ref<HTMLElement>()
const preview = shallowRef<Movie>()
const jobs = shallowRef<Jobs>()
const resources = shallowRef<Overview>()
const blocked = ref<number>()
const filmState = ref<'loading'|'error'|'ready'>('loading')
const tasks = computed(() => [
  { key: 'jobs', name: '转码未恢复', caption: '检查失败原因并重试', to: '/tasks?status=unresolved', count: jobs.value?.failure_summary?.unresolved, icon: Warning, tone: 'danger' },
  { key: 'resources', name: '资源待确认', caption: '核对 LTX 影片匹配', to: '/ltx?state=review', count: resources.value?.stats?.review, icon: MagicStick, tone: 'warning' },
  { key: 'cloud', name: '云下载需处理', caption: '检查 115 阻塞原因', to: '/cloud-downloads?status=blocked', count: blocked.value, icon: Cloudy, tone: 'info' }
])
const quota = computed(() => resources.value?.stats)
const errors = reactive<Record<string, boolean>>({})
const feature = ref<HTMLElement>()
const featurePreference = ref<boolean>()
const urgent = computed(() => tasks.value.some(item => !!item.count || errors[item.key]))
const showFeature = computed(() => featurePreference.value ?? !urgent.value)
const diskFree = computed(() => {
  const total = props.stats.disk_total_bytes
  const free = props.stats.disk_free_bytes
  return total > 0 && free >= 0 && total >= free ? free : undefined
})
function movieLink(m: Movie) {
  return { path: '/videos', query: { type: 'movie', focus: m.id } }
}
function step(n: number) {
  focus.value = (focus.value + n + films.value.length) % films.value.length
}
function scroll(n: number) {
  const node = strip.value
  if (!node) return
  const start = n < 0 && node.scrollLeft < 1
  const end = n > 0 && node.scrollLeft + node.clientWidth >= node.scrollWidth - 1
  node.scrollTo({ left: start ? node.scrollWidth : end ? 0 : node.scrollLeft + n * node.clientWidth })
}
function toggleFeature() {
  featurePreference.value = !showFeature.value
  if (featurePreference.value) nextTick(() => feature.value?.scrollIntoView({ block: 'nearest' }))
}
onMounted(() => {
  if (location.hash === '#storage') document.getElementById('storage')?.scrollIntoView({ block: 'center' })
})
const revisions: Record<string, number> = {}
let disposed = false
// 每个分区独立控制响应顺序，重试一个分区不会重置片库或覆盖其他分区的新结果。
function refresh(only?: string) {
  function update<T>(key: string, request: () => Promise<T>, apply: (value?: T) => void) {
    if (only && key !== only) return
    const ticket = revisions[key] = (revisions[key] || 0) + 1
    errors[key] = false
    request().then(data => {
      if (!disposed && ticket === revisions[key]) apply(data)
    }, () => {
      if (disposed || ticket !== revisions[key]) return
      errors[key] = true
      apply()
    })
  }
  update('films', () => getAdminVideos({ page: 1, page_size: 14, type: 'movie', status: 'ready' }), data => {
    const rows: Movie[] = data?.items || []
    films.value = rows.filter(m => m.type === 'movie' && m.status === 'ready')
    focus.value = 0
    failedImages.value.clear()
    filmState.value = data ? 'ready' : 'error'
  })
  update('jobs', () => getTaskOverview(), data => { jobs.value = data })
  update('resources', () => ltx.overview(), data => { resources.value = data })
  update('cloud', () => listCloudDownloads({ page: 1, page_size: 1, archived: false, status: 'blocked' }), data => { blocked.value = data?.total_count })
}
watch(() => props.stats, () => refresh(), { immediate: true })
onBeforeUnmount(() => { disposed = true })
</script>

<template>
  <div class="overview" :class="{ urgent }">
    <div class="overview-top" :class="{ compact: !showFeature }">
      <section class="panel pending">
        <header><h2>待处理</h2><RouterLink to="/tasks">查看转码任务 <el-icon><ArrowRight /></el-icon></RouterLink></header>
        <div class="todo-list">
          <template v-for="item in tasks" :key="item.to">
            <div v-if="errors[item.key]" class="todo">
              <span>{{ item.name }}<small>暂时无法读取</small></span>
              <el-button link type="primary" @click="refresh(item.key)">重试</el-button>
            </div>
            <RouterLink v-else class="todo" :to="item.to">
              <el-icon :class="item.tone"><component :is="item.icon" /></el-icon>
              <span>{{ item.name }}<small>{{ item.caption }}</small></span>
              <strong>{{ item.count ?? '—' }}</strong>
              <el-icon><ArrowRight /></el-icon>
            </RouterLink>
          </template>
        </div>
      </section>
      <section v-if="showFeature" ref="feature" class="feature" aria-label="最近入库电影">
        <template v-if="current">
          <img v-if="!failedImages.has(current.id)" class="backdrop" :src="getVideoThumbnailURL(current)" alt=""
            @error="failedImages.add(current.id)" />
          <div class="feature-copy">
            <span class="feature-label"><el-icon><Film /></el-icon>最近入库 · 电影</span>
            <h2 :title="current.title">{{ current.title || '未命名电影' }}</h2>
            <p>{{ current.cloud_only ? '115 网盘' : '本地' }}　·　{{ formatVideoDuration(current.duration_seconds) }}　·　{{ formatFileSize(current.file_size) }}</p>
            <div class="feature-buttons">
              <button type="button" @click="preview = current"><el-icon><VideoPlay /></el-icon>预览</button>
              <RouterLink :to="movieLink(current)">影片详情</RouterLink>
            </div>
          </div>
          <div v-if="films.length > 1" class="feature-nav">
            <button type="button" aria-label="上一部电影" @click="step(-1)"><el-icon><ArrowLeft /></el-icon></button>
            <button type="button" aria-label="下一部电影" @click="step(1)"><el-icon><ArrowRight /></el-icon></button>
          </div>
        </template>
        <div v-else class="feature-copy">
          <span class="feature-label"><el-icon><Film /></el-icon>电影片库</span>
          <h2>{{ filmState === 'loading' ? '正在读取片库' : filmState === 'error' ? '影片暂不可用' : '暂无就绪电影' }}</h2>
          <div class="feature-buttons">
            <button v-if="filmState === 'error'" type="button" @click="refresh('films')">重试</button>
            <RouterLink to="/upload">上传视频</RouterLink>
            <RouterLink to="/cloud-downloads">115 云下载</RouterLink>
          </div>
        </div>
      </section>
    </div>
    <section class="arrivals" aria-label="最近入库">
      <header>
        <h2>最近入库</h2>
        <el-button link :aria-expanded="showFeature" @click="toggleFeature">{{ showFeature ? '收起大图' : '展开大图' }}</el-button>
        <RouterLink to="/videos?type=movie">查看片库 <el-icon><ArrowRight /></el-icon></RouterLink>
        <template v-if="films.length > 3">
          <el-button :icon="ArrowLeft" aria-label="上一组电影" @click="scroll(-1)" />
          <el-button :icon="ArrowRight" aria-label="下一组电影" @click="scroll(1)" />
        </template>
      </header>
      <p v-if="!showFeature && filmState === 'error'">影片暂不可用 <el-button link @click="refresh('films')">重试</el-button></p>
      <p v-else-if="!films.length && filmState === 'ready'" class="placeholder">暂无就绪电影</p>
      <div v-if="films.length" ref="strip" class="film-strip">
        <RouterLink v-for="movie in films" :key="movie.id" :to="movieLink(movie)" :title="movie.title">
          <div class="poster">
            <img v-if="!failedImages.has(movie.id)" :src="getVideoThumbnailURL(movie)" loading="lazy" alt=""
              @error="failedImages.add(movie.id)" />
            <el-icon v-else><Film /></el-icon>
          </div>
          <b>{{ movie.title || '未命名电影' }}</b>
          <small>{{ movie.cloud_only ? '115 网盘' : '本地' }} · {{ formatVideoDuration(movie.duration_seconds) }}</small>
        </RouterLink>
      </div>
    </section>
    <div class="overview-bottom">
      <section class="panel">
        <header><h2>正在转码</h2><span>{{ jobs?.total_count ?? '—' }}</span><RouterLink to="/tasks?status=running">查看进度 <el-icon><ArrowRight /></el-icon></RouterLink></header>
        <p v-if="!jobs?.items?.length" class="placeholder">{{ jobs ? '当前没有正在转码的任务' : '暂未获取转码信息' }}</p>
        <RouterLink v-for="job in jobs?.items" :key="job.id" class="running" :to="{ path: '/tasks', query: { video_id: job.video_id } }">
          <el-icon><Film /></el-icon><b>{{ job.video_title || '任务 ' + job.id }}</b>
          <progress v-if="job.progress_percent != null" max="100" :value="job.progress_percent" />
          <small>{{ job.progress_percent != null ? Math.round(job.progress_percent) + '%' : '处理中' }}</small>
        </RouterLink>
      </section>
      <section id="storage" class="panel">
        <header><h2>剩余资源</h2><RouterLink to="/cloud-guard">账号保护 <el-icon><ArrowRight /></el-icon></RouterLink></header>
        <div class="resource">
          <span><el-icon><FolderOpened /></el-icon>本地剩余</span>
          <small>{{ diskFree == null ? '—' : formatFileSize(diskFree) + ' / ' + formatFileSize(stats.disk_total_bytes) }}</small>
          <progress v-if="diskFree != null" :max="stats.disk_total_bytes" :value="diskFree" aria-label="本地存储剩余" />
        </div>
        <div class="resource">
          <span><el-icon><Cloudy /></el-icon>115 本月剩余</span>
          <small>{{ quota && quota.quota_total > 0 && quota.quota_remaining >= 0 ? quota.quota_remaining + ' / ' + quota.quota_total + ' 次' : '待核实' }}</small>
          <progress v-if="quota && quota.quota_total > 0 && quota.quota_remaining >= 0" :max="quota.quota_total" :value="quota.quota_remaining" aria-label="115 本月剩余额度" />
        </div>
      </section>
    </div>
    <VideoQuickPreview v-if="preview" :start="{ page: 1, size: 1, total: 1, rows: [preview], index: 0 }"
      :filters="{}" @close="preview = undefined" />
  </div>
</template>

<style scoped>
.overview {
  --gap: clamp(16px, 1.5vw, 26px);
  display: grid;
  gap: var(--gap);
  min-width: 0;
  grid-template-columns: minmax(0, 1fr);
  margin-bottom: 4px;
}
.overview-top, .overview-bottom {
  display: grid;
  grid-template-columns: minmax(0, 2.05fr) minmax(305px, 1fr);
  gap: var(--gap);
}
.overview-bottom { grid-template-columns: minmax(0, 1.3fr) minmax(320px, 1fr); }
a { color: inherit; text-decoration: none; }
a:hover, header a:hover { color: var(--primary-text); }
button { cursor: pointer; }
.feature, .panel {
  min-width: 0;
  border: 1px solid var(--line-soft);
  border-radius: var(--radius-lg);
  background: var(--bg-surface);
}
.feature {
  isolation: isolate;
  position: relative;
  overflow: hidden;
  display: flex;
  align-items: center;
  min-height: clamp(272px, 18.8vw, 336px);
  color: var(--on-dark);
  background: radial-gradient(ellipse at top right, #425165, var(--media-shade));
}
.backdrop, .feature::after {
  z-index: -2;
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  object-fit: cover;
  object-position: 50% 52%;
}
.feature::after {
  content: '';
  z-index: -1;
  background: linear-gradient(90deg, #060f18ef, #060f188a 45%, #060f1800 90%), linear-gradient(0deg, #060f1890, transparent 65%);
}
.feature-copy { padding: clamp(22px, 2.3vw, 42px); width: 100%; }
h2, p { margin: 0; }
h2 { font-size: 17px; line-height: 1.4; color: var(--text-primary); }
.feature-copy h2 {
  margin: 14px 0 10px;
  font-size: clamp(32px, 3vw, 52px);
  line-height: 1.22;
  color: inherit;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  overflow-wrap: anywhere;
}
.feature-copy p { font-size: 13px; color: #e3e7ea; }
.feature-label, .feature-buttons, .feature-nav, header, header a, .resource span {
  display: flex;
  align-items: center;
  gap: 10px;
}
.feature-label { font-size: 13px; font-weight: 600; }
.feature-label .el-icon { color: var(--primary); font-size: 17px; }
.feature-buttons { margin-top: 24px; flex-wrap: wrap; }
.feature-buttons a, .feature button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 7px;
  border: 1px solid #ffffff40;
  color: inherit;
  background: #ffffff19;
  border-radius: var(--radius-sm);
  font: inherit;
  font-size: 14px;
  font-weight: 600;
  height: 38px;
  padding-inline: 18px;
}
.feature-buttons button { color: var(--slate-950); background: var(--on-dark); }
.feature-nav { position: absolute; bottom: 16px; right: 18px; gap: 7px; }
.feature-nav button { background: #1114199e; width: 32px; height: 32px; border-radius: 50%; padding: 0; }
.feature button:hover, .feature-buttons a:hover { color: var(--on-primary); background: var(--primary); }
.panel { padding: 16px clamp(15px, 1.5vw, 26px); }
header { min-height: 28px; margin-bottom: 8px; }
header a, small, .placeholder { font-size: 13px; color: var(--text-muted); }
header a { margin-left: auto; gap: 4px; }
header > span { font-size: 12px; padding: 1px 7px; background: var(--bg-surface-strong); color: var(--text-secondary); border-radius: 5px; }
.pending { display: flex; flex-direction: column; padding-bottom: 8px; }
.todo, .running { display: flex; align-items: center; gap: 13px; }
.todo { flex: 1; min-height: 64px; font-size: 14px; font-weight: 600; }
.todo + .todo { border-top: 1px solid var(--line-soft); }
.todo small { display: block; margin-top: 3px; font-weight: 400; font-size: 12px; }
.todo strong { margin-left: auto; font-size: 19px; font-variant-numeric: tabular-nums; }
.todo .el-icon:first-child, .running .el-icon {
  font-size: 19px;
  border-radius: var(--radius-md);
  width: 38px;
  height: 38px;
  flex: none;
  background: color-mix(in srgb, currentColor 11%, transparent);
}
.danger { color: var(--danger-600); }
.warning { color: var(--warning-600); }
.info, .running .el-icon { color: var(--info-600); }
.todo .el-icon:last-child, .arrivals header > span { color: var(--text-muted); }
.arrivals header { margin-bottom: 13px; gap: 8px; flex-wrap: wrap; }
.arrivals header > span { background: none; padding: 0; }
.arrivals header .el-button:not(.is-link) { width: 29px; height: 29px; padding: 0; margin: 0; }
.film-strip {
  display: grid;
  grid-auto-flow: column;
  grid-auto-columns: calc((100% - 6 * var(--space)) / 7);
  --space: clamp(12px, 1.25vw, 22px);
  gap: var(--space);
  overflow: auto;
  scroll-snap-type: x mandatory;
  scrollbar-width: none;
}
.film-strip a { min-width: 0; scroll-snap-align: start; outline-offset: -2px; }
.poster {
  aspect-ratio: 2/3;
  background: var(--bg-surface-muted);
  border-radius: var(--radius-sm);
  display: grid;
  place-items: center;
  overflow: hidden;
  font-size: 32px;
  color: var(--text-muted);
}
.poster img { width: 100%; height: 100%; min-height: 0; object-fit: cover; transition: transform 200ms; }
.film-strip a:hover img { transform: scale(1.035); }
b, .film-strip small { display: block; text-overflow: ellipsis; white-space: nowrap; overflow: hidden; }
.film-strip b { margin: 9px 0 2px; font-weight: 600; }
.film-strip small { font-size: 12px; }
.running { margin-top: 12px; }
.running small { min-width: 46px; text-align: right; }
.running b { flex: 1; }
progress { height: 5px; color: var(--info-600); background: var(--bg-surface-strong); border: none; border-radius: 8px; overflow: hidden; appearance: none; }
progress::-webkit-progress-bar { background: transparent; }
progress::-webkit-progress-value { background: currentColor; border-radius: 8px; }
progress::-moz-progress-bar { background: currentColor; }
.running progress { width: 34%; }
.resource { display: grid; grid-template-columns: 1fr auto; gap: 7px; font-size: 13px; margin-top: 14px; }
.resource small { color: var(--text-secondary); }
.resource progress { width: 100%; grid-column: 1/-1; }
.resource:last-child progress { color: var(--primary); }
.placeholder { padding-block: 28px; text-align: center; }
@media (max-width: 1220px) {
  .film-strip { grid-auto-columns: calc((100% - 4 * var(--space)) / 5); }
}
@media (max-width: 800px) {
  .overview-top, .overview-bottom { grid-template-columns: minmax(0,1fr); }
  .film-strip { grid-auto-columns: calc((100% - 3 * var(--space)) / 4); }
  .feature-nav { bottom: 14px; right: 12px; }
}
@media (max-width: 560px) {
  .film-strip { grid-auto-columns: calc((100% - 2 * var(--space)) / 3); }
  .feature { align-items: flex-end; }
  .feature-copy { padding: 18px; }
  .feature-nav { bottom: auto; top: 12px; }
  .feature-buttons { margin-top: 18px; }
  .feature-buttons a, .feature-buttons button { padding-inline: 12px; }
  .arrivals header > span, .running .el-icon { display: none; }
  .running progress { width: 25%; }
}
@media (max-width: 23rem) {
  .film-strip { grid-auto-columns: calc((100% - var(--space)) / 2); }
}
@media (prefers-reduced-motion: no-preference) {
  .film-strip { scroll-behavior: smooth; }
}
.todo-list { display:flex; flex:1; flex-direction:column; }
.todo .el-button { margin-left:auto; }
.overview-top .feature { scroll-margin-top:calc(var(--admin-header-height) + 16px); order:-1; }
.overview-top.compact { grid-template-columns:minmax(0,1fr); }
.urgent .arrivals { order:1; }
#storage { scroll-margin-top:calc(var(--admin-header-height) + 16px); }
@media (min-width: 960px) {
  .compact .todo-list { flex-direction:row; gap:var(--gap); }
  .compact .todo + .todo { border-top:0; border-left:1px solid var(--line-soft); padding-left:var(--gap); }
}
@media (max-width: 800px) {
  .urgent .overview-top .feature { order:1; }
}
</style>
