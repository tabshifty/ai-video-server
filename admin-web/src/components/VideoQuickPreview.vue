<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { ArrowLeft, ArrowRight, Camera, Close, Delete, EditPen, FullScreen, InfoFilled, Refresh, VideoPlay } from '@element-plus/icons-vue'
import { captureAdminVideoThumbnail, getAdminVideoDetail, getAdminVideoPlayURL, getAdminVideos } from '../api/admin'
import { formatFileSize, formatVideoDuration, getVideoThumbnailURL, shouldShowVideoThumbnail, typeLabel } from '../views/videoList.helpers'
import { captureCloudFrame } from './cloudFrame'
import { attachCloudPlayer } from './cloudPlayback'
import { findPreview, isPlayable, previewPreferences, previewSeek, reusableLink } from '../views/videoPreview'
import VideoRotationPanel from './VideoRotationPanel.vue'

type Row = Record<string, any>
type Cursor = { page: number, size: number, total: number, rows: Row[], index: number }
const props = defineProps<{
  start: Cursor
  filters: Record<string, any>
  remove?: (row: Row) => Promise<void>
}>()
const emit = defineEmits<{ close: [edit?: Row], cover: [row: Row] }>()
// 资源核对等只读入口只传单片，不提供管理操作。
const readOnly = computed(() => !props.remove)
const prefsKey = 'admin-video-preview-v1'
function readPrefs() {
  try { return previewPreferences(localStorage.getItem(prefsKey)) }
  catch { return previewPreferences('') }
}
const prefs = readPrefs()
const auto = ref(prefs.auto)
const visible = ref(true)
const showInfo = ref(true)
const cursor = shallowRef(props.start)
const row = computed(() => cursor.value.rows[cursor.value.index])
const position = computed(() => (cursor.value.page - 1) * cursor.value.size + cursor.value.index + 1)
const detail = shallowRef<Row>()
const panel = ref<HTMLElement>()
const strip = ref<HTMLElement>()
const player = ref<HTMLVideoElement>()
const loading = ref(true)
const moving = ref(false)
const action = ref('')
const error = ref('')
const infoError = ref(false)
const blocked = ref(false)
const busy = computed(() => !!action.value || moving.value)
let editAfterClose: Row | undefined
let current: AbortController | undefined
let navigation: AbortController | undefined
let expires = 0
let restored = false
let lastTime = 0
let resumeAt = 0
let playOnReady = true
let disposed = false
let prefetchStarted = false
const prefetched = new Map<string, { signed_url: string, expires_at: number }>()

function savePrefs() {
  const media = player.value
  if (!media || !media.hasAttribute('src')) return
  Object.assign(prefs, { volume: media.volume, muted: media.muted, rate: media.playbackRate, auto: auto.value })
  try { localStorage.setItem(prefsKey, JSON.stringify(prefs)) } catch { /* 偏好只在本次会话生效 */ }
}

function release() {
  current?.abort()
  const media = player.value
  if (media) {
    media.pause()
    media.removeAttribute('src')
    media.load()
  }
}

function stop() {
  if (disposed) return
  disposed = true
  navigation?.abort()
  release()
  prefetched.clear()
  window.removeEventListener('keydown', onKey, true)
}

async function play() {
  const media = player.value
  if (!media?.hasAttribute('src')) return
  blocked.value = false
  const request = current
  try {
    await media.play()
  } catch (e: any) {
    if (request !== current || disposed || e.name === 'AbortError') return
    if (e.name === 'NotAllowedError') blocked.value = true
  }
}

function metadata() {
  const media = player.value
  if (!media?.hasAttribute('src')) return
  media.playbackRate = prefs.rate
  if (resumeAt > 0) media.currentTime = previewSeek(resumeAt, 0, media.duration) ?? resumeAt
  loading.value = false
  if (playOnReady) play()
}

function mediaError() {
  if (disposed || !player.value?.hasAttribute('src')) return
  if (!restored) {
    restored = true
    loadMedia(lastTime)
  } else {
    loading.value = false
    error.value = '播放失败，请重试或切换到其他视频'
  }
}

function checkExpiry() {
  const media = player.value
  if (!media || loading.value || disposed || !expires || Date.now() < expires * 1000) return
  loadMedia(media.currentTime, !media.paused)
}

async function loadMedia(seconds = 0, autoplay = true) {
  release()
  const request = new AbortController()
  current = request
  const { signal } = request
  const id = row.value.id
  loading.value = true
  error.value = ''
  infoError.value = false
  blocked.value = false
  expires = 0
  lastTime = resumeAt = seconds
  playOnReady = autoplay
  const cached = prefetched.get(id)
  prefetched.clear()
  prefetchStarted = false
  // 详情慢或不可用时，播放不依赖详情请求。
  getAdminVideoDetail(id, signal).then(data => {
    if (!signal.aborted) detail.value = data
  }).catch(() => { if (!signal.aborted) infoError.value = true })
  try {
    if (row.value.cloud_only && player.value) {
      await attachCloudPlayer(player.value, '/videos/' + id + '/cloud/index.m3u8', signal, (message: string) => {
        loading.value = false
        error.value = message
      })
      return
    }
    const link = reusableLink(cached) ? cached : await getAdminVideoPlayURL(id, signal)
    if (signal.aborted || !player.value) return
    if (!link?.signed_url) throw new Error('未获取到播放地址')
    expires = Number(link.expires_at)
    const media = player.value
    media.volume = prefs.volume
    media.muted = prefs.muted
    media.defaultPlaybackRate = prefs.rate
    media.src = link.signed_url
    media.load()
  } catch (e: any) {
    if (signal.aborted) return
    loading.value = false
    error.value = e.message || '获取播放地址失败'
  }
}

// 仅在当前视频开始播放后预取同页相邻签名，不创建第二个播放器。
function prefetch() {
  if (!current || prefetchStarted || current.signal.aborted) return
  prefetchStarted = true
  const { signal } = current
  const { rows, index } = cursor.value
  for (const neighbor of [rows.slice(0, index).reverse().find(isPlayable), rows.slice(index + 1).find(isPlayable)]) {
    if (!neighbor || neighbor.cloud_only) continue
    getAdminVideoPlayURL(neighbor.id, signal).then(link => {
      if (!signal.aborted && reusableLink(link)) prefetched.set(neighbor.id, link)
    }).catch(() => {})
  }
}

function select(next: Cursor) {
  if (disposed) return
  cursor.value = next
  detail.value = undefined
  restored = false
  loadMedia()
  nextTick(() => strip.value?.querySelector('[aria-current="true"]')?.scrollIntoView({ block: 'nearest', inline: 'nearest' }))
}

async function move(direction: number) {
  if (readOnly.value || busy.value || disposed) return
  moving.value = true
  navigation = new AbortController()
  const { signal } = navigation
  try {
    const next = await findPreview(cursor.value, direction, page => getAdminVideos({ ...props.filters, page }, signal))
    if (signal.aborted) return
    if (next) select(next)
    else ElMessage.info(direction > 0 ? '已到最后一个可播放视频' : '已到第一个可播放视频')
  } catch (e: any) {
    if (!signal.aborted) ElMessage.error(e.message || '加载相邻视频失败')
  } finally {
    moving.value = false
  }
}

function updateCover(target: Row, thumbnail: string) {
  target.thumbnail_path = thumbnail
  target.coverRevision = Date.now()
  emit('cover', target)
}

async function capture() {
  const media = player.value
  if (readOnly.value || busy.value || loading.value || error.value || row.value.status !== 'ready' || !media || media.readyState < 2) return
  const target = row.value
  const seconds = media.currentTime
  action.value = 'capture'
  try {
    const result = target.cloud_only
      ? await captureCloudFrame(target.id, media)
      : await captureAdminVideoThumbnail(target.id, { time_seconds: seconds })
    updateCover(target, result.thumbnail_path)
    ElMessage.success('已将当前画面设为封面')
  } catch (e: any) {
    ElMessage.error(e.message || '更新封面失败')
  } finally {
    action.value = ''
  }
}

async function remove() {
  if (!props.remove || busy.value) return
  action.value = 'delete'
  const wasPlaying = !player.value?.paused
  player.value?.pause()
  try {
    await props.remove(row.value)
    visible.value = false
  } catch (e: any) {
    if (e !== 'cancel' && e !== 'close') ElMessage.error(e.message || '删除失败')
    if (wasPlaying && !disposed) play()
  } finally {
    action.value = ''
  }
}

function edit() {
  if (readOnly.value || busy.value) return
  editAfterClose = row.value
  visible.value = false
}

async function fullscreen() {
  try {
    if (document.fullscreenElement) await document.exitFullscreen()
    else await player.value?.requestFullscreen()
  } catch { ElMessage.warning('当前浏览器无法切换全屏') }
}

function onKey(event: KeyboardEvent) {
  const media = player.value
  const target = event.target as HTMLElement
  if (!media || !visible.value || action.value || event.isComposing || event.ctrlKey || event.metaKey || event.altKey) return
  if (!panel.value?.contains(target) && target !== document.body && !target.closest('.quick-preview-dialog')) return
  if (target.closest('input, textarea, select, [contenteditable=true]')) return
  const key = event.key.toLowerCase()
  if (key === 'escape' && document.fullscreenElement) {
    event.stopImmediatePropagation()
    return
  }
  if (![' ', 'arrowup', 'arrowdown', 'arrowleft', 'arrowright', 'f', 'm', 'e', 'c'].includes(key)) return
  event.preventDefault()
  event.stopImmediatePropagation()
  if (event.repeat && !['arrowleft', 'arrowright'].includes(key)) return
  if (key === ' ') media.paused ? play() : media.pause()
  if (key === 'arrowup' || key === 'arrowdown') move(key === 'arrowup' ? -1 : 1)
  if (key === 'arrowleft' || key === 'arrowright') {
    const seek = previewSeek(media.currentTime, (key === 'arrowleft' ? -1 : 1) * (event.shiftKey ? 30 : 5), media.duration)
    if (seek !== null) media.currentTime = seek
  }
  if (key === 'm') media.muted = !media.muted
  if (key === 'f') fullscreen()
  if (key === 'e') edit()
  if (key === 'c') capture()
}

watch(player, media => {
  if (media) select(cursor.value)
}, { once: true, flush: 'post' })
onMounted(() => window.addEventListener('keydown', onKey, true))
onBeforeUnmount(stop)
</script>

<template>
  <el-dialog v-model="visible" class="quick-preview-dialog" width="92vw" align-center append-to-body
    :show-close="false" :close-on-click-modal="!action" :close-on-press-escape="!action"
    title="视频快速预览" @close="stop" @closed="emit('close', editAfterClose)">
    <div ref="panel" class="preview-shell">
      <header>
        <el-icon class="brand"><VideoPlay /></el-icon>
        <strong :title="row.title">{{ row.title || '未命名视频' }}</strong>
        <span class="counter">{{ position }} / {{ cursor.total }}</span>
        <button type="button" title="视频信息" aria-label="视频信息" :aria-pressed="showInfo" @click="showInfo = !showInfo"><el-icon><InfoFilled /></el-icon></button>
        <button type="button" title="关闭预览 (Esc)" aria-label="关闭预览" :disabled="!!action" @click="visible = false"><el-icon><Close /></el-icon></button>
      </header>
      <div class="screen">
        <div class="stage">
          <video ref="player" controls playsinline preload="auto" :aria-label="row.title"
            @loadedmetadata="metadata" @error="mediaError" @playing="prefetch"
            @volumechange="savePrefs" @ratechange="savePrefs" @play="checkExpiry" @seeking="checkExpiry"
            @timeupdate="!loading && player && (lastTime = player.currentTime)" @ended="auto && move(1)" />
          <div v-if="error" class="message" role="alert">
            <span>{{ error }}</span>
            <button @click="loadMedia(lastTime)"><el-icon><Refresh /></el-icon>重试</button>
          </div>
          <div v-else-if="loading || moving" class="message" role="status">{{ moving ? '正在查找可播放视频…' : '正在加载视频…' }}</div>
          <button v-else-if="blocked" class="start" @click="play"><el-icon><VideoPlay /></el-icon>点击播放</button>
          <button v-if="!readOnly" class="arrow prev" aria-label="上一个视频" title="上一个视频 (↑)" :disabled="busy || position <= 1" @click="move(-1)"><el-icon><ArrowLeft /></el-icon></button>
          <button v-if="!readOnly" class="arrow next" aria-label="下一个视频" title="下一个视频 (↓)" :disabled="busy || position >= cursor.total" @click="move(1)"><el-icon><ArrowRight /></el-icon></button>
        </div>
        <aside v-if="showInfo">
          <template v-if="readOnly">
            <h3>{{ row.code || '影片详情' }}</h3>
            <p class="release">{{ row.title }}</p>
            <p class="release">{{ row.description || '暂无简介' }}</p>
            <p v-if="row.cloud_only" class="hint">若 115 还未生成播放版本，请稍后重试，无需重新入盘。</p>
          </template>
          <h3>视频信息</h3>
          <dl>
            <dt>类型</dt><dd>{{ typeLabel(row.type) }}</dd>
            <dt>时长</dt><dd>{{ formatVideoDuration(row.duration_seconds) }}</dd>
            <dt>大小</dt><dd>{{ formatFileSize(row.file_size ?? detail?.file_size) }}</dd>
            <dt>分辨率</dt><dd>{{ detail?.width && detail?.height ? detail.width + ' × ' + detail.height : '—' }}</dd>
            <dt>上传用户</dt><dd :title="row.upload_user">{{ row.upload_user || detail?.upload_user || '—' }}</dd>
          </dl>
          <p v-if="infoError" role="status">详细信息暂不可用</p>
          <template v-if="detail">
            <h3>合集与标签</h3>
            <div class="tags">
              <span v-for="collection in detail.collections" :key="collection.id" :title="collection.name">{{ collection.name }}</span>
              <span v-for="tag in detail.tags" :key="tag" :title="tag"># {{ tag }}</span>
              <small v-if="!detail.collections?.length && !detail.tags?.length">暂无合集或标签</small>
            </div>
            <VideoRotationPanel v-if="!readOnly && !row.cloud_only && row.status === 'ready'" :key="row.id" :video="detail" @click.capture="player?.pause()"
              @completed="updateCover(row, ''); loadMedia(player?.currentTime, !player?.paused)" />
          </template>
          <p class="hint">空格 播放 / 暂停<br><template v-if="!readOnly">↑ ↓ 切换视频　</template>← → 跳转 5 秒<br>按住 Shift 跳转 30 秒<br>M 静音　F 全屏　Esc 退出</p>
        </aside>
      </div>
      <div class="tools">
        <button v-if="!readOnly" :aria-pressed="auto" @click="auto = !auto; savePrefs()"><i class="auto-dot" />自动连播</button>
        <button title="全屏 (F)" aria-label="全屏" @click="fullscreen"><el-icon><FullScreen /></el-icon></button>
        <span class="spacer" />
        <button v-if="!readOnly" :disabled="busy || loading || !!error || row.status !== 'ready'" :title="row.cloud_only ? '无封面时使用当前画面，刮削海报优先 (C)' : '截帧设为封面 (C)'" @click="capture">
          <el-icon><Camera /></el-icon>{{ action === 'capture' ? '截帧中…' : '设为封面' }}
        </button>
        <button v-if="!readOnly" :disabled="busy" title="编辑视频 (E)" @click="edit"><el-icon><EditPen /></el-icon>编辑</button>
        <button v-if="!readOnly" class="danger" :disabled="busy" @click="remove"><el-icon><Delete /></el-icon>删除</button>
      </div>
      <nav v-if="!readOnly" ref="strip" aria-label="本页视频">
        <button v-for="(item, index) in cursor.rows" :key="item.id" :title="item.title"
          :aria-label="item.title || '视频 ' + (index + 1)" :aria-current="cursor.index === index"
          :disabled="busy || !isPlayable(item)" @click="select({ ...cursor, index })">
          <el-image v-if="shouldShowVideoThumbnail(item)" :src="getVideoThumbnailURL(item)" fit="cover" :alt="item.title" loading="lazy">
            <template #error><el-icon><VideoPlay /></el-icon></template>
          </el-image>
          <span>{{ isPlayable(item) ? formatVideoDuration(item.duration_seconds) : '未就绪' }}</span>
        </button>
      </nav>
    </div>
  </el-dialog>
</template>

<style scoped>
:global(.el-dialog.quick-preview-dialog) {
  padding: 0;
  overflow: hidden;
  background: #191b21;
  border: 1px solid #373941;
  border-radius: 16px;
}

:global(.quick-preview-dialog > .el-dialog__header) { display: none; }
:global(.quick-preview-dialog > .el-dialog__body) { padding: 0; }

.release { white-space: pre-wrap; overflow-wrap: anywhere; }
.preview-shell {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  grid-template-rows: auto minmax(0, 1fr) auto auto;
  height: 90dvh;
  color: #f4f5f7;
  font-variant-numeric: tabular-nums;
  --edge: #343740;
}

header, .tools, nav, .tags {
  display: flex;
  align-items: center;
  gap: 8px;
}

header, .tools { padding: 10px 16px; }
header { border-bottom: 1px solid var(--edge); }
header strong, dd, .tags span {
  min-width: 0;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

header strong { font-size: 16px; }
.brand { font-size: 24px; color: #ff6980; flex: none; }
.counter { margin-left: auto; color: #c9cdd8; white-space: nowrap; padding: 0 10px; }
button {
  border: 0;
  padding: 0 12px;
  border-radius: 8px;
  height: 34px;
  display: inline-flex;
  flex: none;
  gap: 6px;
  align-items: center;
  justify-content: center;
  white-space: nowrap;
  cursor: pointer;
  color: inherit;
  background: #2b2e37;
  transition: background 150ms;
}

button .el-icon { font-size: 17px; }
header button { width: 34px; padding: 0; background: transparent; }
button:hover:not(:disabled) { background: #414550; }
button:disabled { opacity: .4; cursor: default; }
button:focus-visible { outline: 2px solid white; outline-offset: -3px; }
button[aria-pressed="true"] { color: #ff94a5; background: #482831; }
.tools { overflow-x: auto; border-top: 1px solid var(--edge); }
.tools .auto-dot { height: 7px; width: 7px; border-radius: 50%; background: currentColor; }
.spacer { flex: 1; }
.danger { color: #ffa799; }

.screen { min-height: 0; position: relative; display: flex; }
.stage {
  position: relative;
  min-width: 0;
  flex: 1;
  display: grid;
  place-items: center;
  background: #07080a;
}

video { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: contain; }
.arrow, .start { position: absolute; background: rgb(30 32 40 / 78%); border: 1px solid #ffffff38; }
.arrow { width: 40px; height: 52px; }
.prev { left: 14px; }
.next { right: 14px; }
.message {
  position: absolute;
  inset: 0;
  display: grid;
  align-content: center;
  justify-items: center;
  gap: 12px;
  padding: 0 70px;
  text-align: center;
  overflow-wrap: anywhere;
  background: #07080a;
  color: #cad0da;
}

aside {
  padding: 18px;
  width: clamp(220px, 20vw, 290px);
  background: #1e2129;
  overflow-y: auto;
  overscroll-behavior: contain;
  font-size: 13px;
}

h3 { font-size: 14px; margin: 0 0 16px; }
dl { display: grid; grid-template-columns: auto minmax(0, 1fr); gap: 14px; margin: 0 0 20px; padding-bottom: 20px; border-bottom: 1px solid var(--edge); }
dt, .hint, small { color: #b6bdcb; }
dd { text-align: right; margin: 0; }
.tags { flex-wrap: wrap; margin-bottom: 20px; }
.tags span { padding: 4px 8px; background: #303440; border-radius: 5px; max-width: 100%; }
.hint { margin: 20px 0 0; line-height: 2; font-size: 12px; }
aside :deep(.video-rotation-panel) { --text-muted: #c1c5ce; --text-secondary: #c1c5ce; }
nav { padding: 0 16px 12px; overflow-x: auto; scrollbar-width: thin; scrollbar-color: #636875 transparent; }
nav button {
  position: relative;
  width: 108px;
  height: 62px;
  padding: 0;
  border: 2px solid transparent;
  overflow: hidden;
}

nav .el-image { display: grid; place-items: center; width: 100%; height: 100%; }
nav span { position: absolute; bottom: 3px; right: 4px; background: #000b; padding: 2px 4px; font-size: 11px; border-radius: 4px; }
nav [aria-current="true"] { border-color: var(--primary); }
@media (max-width: 900px) {
  aside { position: absolute; inset: 0 0 0 auto; }
}
@media (max-height: 540px) {
  nav { display: none; }
  header, .tools { padding-block: 4px; }
}
</style>
