<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { VideoPlay, ZoomIn } from '@element-plus/icons-vue'
import { getAdminVideoPlayURL } from '../api/admin'
import { formatVideoDuration, getVideoThumbnailURL, getVideoStatusMeta, shouldShowVideoThumbnail } from '../views/videoList.helpers'
import { isPlayable } from '../views/videoPreview'

const props = defineProps<{ row: Record<string, any>, hover: boolean, grid?: boolean }>()
const emit = defineEmits<{ preview: []; inspect: [] }>()
const playable = computed(() => isPlayable(props.row))
const thumbnail = computed(() => getVideoThumbnailURL(props.row))
const name = computed(() => props.row.title || props.row.id)
const enlarged = ref(false)
const failed = ref(false)
const sample = ref<HTMLVideoElement>()
const position = ref({ left: '', top: '' })
const source = ref('')
const progress = ref(0)
let timer: ReturnType<typeof setTimeout>
let controller: AbortController | undefined
let frame = 0

function stop() {
  clearTimeout(timer)
  cancelAnimationFrame(frame)
  controller?.abort()
  controller = undefined
  if (sample.value) {
    sample.value.pause()
    sample.value.removeAttribute('src')
    sample.value.load()
  }
  source.value = ''
  progress.value = 0
  window.removeEventListener('scroll', stop, true)
  window.removeEventListener('resize', stop)
}

function enter(event: PointerEvent) {
  if (!props.hover || !playable.value || event.pointerType !== 'mouse') return
  const target = event.currentTarget as HTMLElement
  window.addEventListener('scroll', stop, true)
  window.addEventListener('resize', stop)
  timer = setTimeout(async () => {
    const rect = target.getBoundingClientRect()
    const left = Math.min(window.innerWidth - 332, Math.max(12, rect.left + rect.width / 2 - 160))
    const top = rect.top >= 204 ? rect.top - 192 : Math.min(window.innerHeight - 192, rect.bottom + 12)
    position.value = { left: left + 'px', top: top + 'px' }
    const request = new AbortController()
    controller = request
    try {
      const link = await getAdminVideoPlayURL(props.row.id, request.signal)
      if (!request.signal.aborted) source.value = link.signed_url
    } catch { /* 悬停失败仍可点击打开完整预览 */ }
  }, 500)
}

function scrub(event: PointerEvent) {
  const player = sample.value
  if (!player || !Number.isFinite(player.duration)) return
  const rect = (event.currentTarget as HTMLElement).getBoundingClientRect()
  const fraction = Math.min(0.999, Math.max(0, (event.clientX - rect.left) / rect.width))
  cancelAnimationFrame(frame)
  frame = requestAnimationFrame(() => {
    if (sample.value === player) player.currentTime = player.duration * fraction
  })
}

watch([thumbnail, playable, () => props.hover], () => {
  stop()
  failed.value = false
})
onBeforeUnmount(stop)
</script>

<template>
  <div class="video-cover-cell" :class="{ 'is-grid': grid, 'is-poster': grid && row.type !== 'av' }">
    <button
      type="button" class="cover-open" :disabled="!playable && !grid"
      :title="grid ? '查看影片详情' : playable ? '播放预览' : getVideoStatusMeta(row.status).label"
      :aria-label="grid ? '查看影片详情：' + name : playable ? '预览视频：' + name : name + ' 暂不可播放'"
      @pointerenter="enter" @pointerleave="stop" @pointermove="scrub" @click="stop(); grid ? emit('inspect') : emit('preview')"
    >
      <el-image v-if="shouldShowVideoThumbnail(row) && !failed" class="video-cover-image"
        :src="thumbnail" :alt="`${row.title || row.id} 封面`" fit="cover" loading="lazy" @error="failed = true" />
      <span v-else class="video-cover-placeholder">{{ playable ? '' : '未就绪' }}</span>
      <el-icon v-if="playable && !grid" class="play-mark"><VideoPlay /></el-icon>
      <span v-if="playable" class="duration">{{ formatVideoDuration(row.duration_seconds) }}</span>
    </button>
    <button v-if="grid && playable" class="quick-play" type="button" :aria-label="'预览视频：' + name"
      @click="stop(); emit('preview')"><el-icon><VideoPlay /></el-icon></button>
    <button v-if="shouldShowVideoThumbnail(row) && !failed" type="button" class="zoom"
      aria-label="放大封面" title="放大封面" @click="stop(); enlarged = true">
      <el-icon><ZoomIn /></el-icon>
    </button>
    <el-image-viewer v-if="enlarged" teleported hide-on-click-modal :url-list="[thumbnail]" @close="enlarged = false" />
    <Teleport to="body">
      <div v-if="source" class="hover-sample" :style="position">
        <video ref="sample" :src="source" muted autoplay playsinline loop @error="stop"
          @timeupdate="progress = sample?.duration ? sample.currentTime / sample.duration : 0" />
        <div :style="{ transform: 'scaleX(' + progress + ')' }" />
      </div>
    </Teleport>
  </div>
</template>

<style scoped>
.video-cover-cell {
  position: relative;
  width: 72px;
  height: 40px;
  flex: none;
  border-radius: var(--radius-sm);
  overflow: hidden;
  background: var(--bg-surface-strong);
}

.video-cover-cell.is-grid {
  width: 100%;
  height: auto;
  aspect-ratio: 16 / 9;
  border-radius: var(--radius-sm);
}
.video-cover-cell.is-poster { aspect-ratio: 2 / 3; }
.is-grid:not(.is-poster) :deep(.el-image__inner) { object-fit: contain !important; }
.quick-play {
  position: absolute;
  left: 6px;
  bottom: 6px;
  width: 32px;
  height: 32px;
  border: 0;
  color: var(--on-dark);
  border-radius: 50%;
  background: var(--bg-overlay);
  display: grid;
  place-items: center;
  font-size: 23px;
  padding: 0;
  cursor: pointer;
}
.quick-play:hover { color: var(--primary); }

.cover-open, .zoom {
  position: absolute;
  display: grid;
  place-items: center;
  border: 0;
  padding: 0;
  cursor: pointer;
  color: white;
}

.cover-open {
  inset: 0;
  width: 100%;
  height: 100%;
  background: #252932;
}

.cover-open:disabled { cursor: default; }
.cover-open:focus-visible, .zoom:focus-visible { outline: 2px solid white; outline-offset: -3px; }
.video-cover-image, .video-cover-placeholder {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  display: grid;
  place-items: center;
  color: #c9cdd6;
  font-size: var(--text-caption);
}

.play-mark, .zoom, .duration {
  background: rgb(0 0 0 / 65%);
  border-radius: 6px;
  transition: opacity 140ms;
}

.play-mark { font-size: 20px; border-radius: 50%; }
@media (hover: none) { .is-grid .zoom { opacity: 1; } }
.zoom { top: 0; right: 0; width: 22px; height: 22px; opacity: 0; }
.is-grid .zoom { top: 6px; right: 6px; width: 30px; height: 30px; }
.duration {
  position: absolute;
  bottom: 1px;
  left: 2px;
  font-size: 10px;
  line-height: 14px;
  font-variant-numeric: tabular-nums;
  padding: 0 3px;
  opacity: 0;
}

.is-grid .duration { left: auto; right: 6px; bottom: 6px; padding: 2px 5px; font-size: 12px; opacity: 1; }
.video-cover-cell:hover .zoom, .zoom:focus-visible, .cover-open:hover .duration { opacity: 1; }
.video-cover-cell:not(.is-grid):hover .play-mark { align-self: start; margin-top: 3px; }
.hover-sample {
  position: fixed;
  width: min(320px, 95vw);
  aspect-ratio: 16 / 9;
  z-index: 1800;
  pointer-events: none;
  background: black;
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-tier);
  overflow: hidden;
}

.hover-sample video { width: 100%; height: 100%; object-fit: contain; }
.hover-sample div { position: absolute; inset: auto 0 0; height: 3px; background: var(--primary); transform-origin: left; }
</style>
