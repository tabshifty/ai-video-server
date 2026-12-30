<script setup lang="ts">
import { ref, shallowRef, watch } from 'vue'
import { Film, VideoPlay } from '@element-plus/icons-vue'
import { getAdminVideoDetail } from '../api/admin'
import { formatAdminDateTime } from '../utils/dateTime'
import {
  canPreviewVideoStatus, formatFileSize, formatVideoDuration, getVideoStatusMeta,
  getVideoThumbnailURL, shouldShowVideoThumbnail, typeLabel
} from '../views/videoList.helpers'
import StatusIndicator from './base/StatusIndicator.vue'
import SubtitleBadges from './SubtitleBadges.vue'

const props = defineProps<{ row: Record<string, any> }>()
defineEmits<{ preview: []; subtitles: [] }>()
const detail = shallowRef<{ description?: string; tags?: string[]; width: number; height: number }>()
const unavailable = ref(false)
const failedImage = ref(false)
// 详情只读，切换卡片时取消旧请求，不触发编辑器的播放地址、字幕探测或表单状态。
watch(() => props.row, async (row, _, onCleanup) => {
  const controller = new AbortController()
  onCleanup(() => controller.abort())
  detail.value = undefined
  unavailable.value = false
  failedImage.value = false
  try {
    const data = await getAdminVideoDetail(row.id, controller.signal)
    if (!controller.signal.aborted && data.id === row.id) detail.value = data
  } catch {
    if (!controller.signal.aborted) unavailable.value = true
  }
}, { immediate: true })
</script>

<template>
  <div class="movie-info">
    <button class="still" type="button" :disabled="!canPreviewVideoStatus(row.status)"
      :aria-label="'预览视频 ' + row.title" @click="$emit('preview')">
      <img v-if="shouldShowVideoThumbnail(row) && !failedImage" :src="getVideoThumbnailURL(row)" alt="" @error="failedImage = true" />
      <el-icon v-if="canPreviewVideoStatus(row.status)"><VideoPlay /></el-icon>
      <el-icon v-else><Film /></el-icon>
    </button>
    <h2>{{ row.title || '未命名视频' }}</h2>
    <p>{{ typeLabel(row.type) }}　·　{{ formatVideoDuration(row.duration_seconds) }}</p>
    <dl>
      <dt>视频状态</dt>
      <dd><StatusIndicator :label="getVideoStatusMeta(row.status).label" :tone="getVideoStatusMeta(row.status).tagType || 'neutral'" /></dd>
      <dt>视频来源</dt><dd>{{ row.cloud_only ? '115 网盘' : row.cloud_linked ? '本地 · 已关联 115' : '本地' }}</dd>
      <template v-if="detail?.width && detail.height">
        <dt>分辨率</dt><dd>{{ detail.width }} × {{ detail.height }}</dd>
      </template>
      <dt>文件大小</dt><dd>{{ formatFileSize(row.file_size) }}</dd>
      <dt>上传用户</dt><dd>{{ row.upload_user || '—' }}</dd>
      <dt>入库时间</dt><dd>{{ formatAdminDateTime(row.created_at, '—') }}</dd>
      <template v-if="row.subtitles && row.status === 'ready'">
        <dt>字幕</dt><dd><SubtitleBadges :summary="row.subtitles" :cloud="row.cloud_only" @click="$emit('subtitles')" /></dd>
      </template>
    </dl>
    <div v-if="detail?.tags?.length" class="tags">
      <el-tag v-for="tag in detail.tags" :key="tag" type="info" size="small">{{ tag }}</el-tag>
    </div>
    <h3 v-if="detail?.description">简介</h3>
    <p v-if="detail?.description" class="description">{{ detail.description }}</p>
    <p v-if="unavailable">暂时无法加载更多资料</p>
  </div>
</template>

<style scoped>
.movie-info { overflow-wrap: anywhere; }
.still { display: grid; place-items: center; isolation: isolate; position: relative; width: 100%; aspect-ratio: 16/9; border: none; padding: 0; background: var(--media-shade); border-radius: var(--radius-sm); overflow: hidden; }
.still:enabled { cursor: pointer; }
.still img { position: absolute; z-index: -1; inset: 0; width: 100%; height: 100%; object-fit: cover; }
.still .el-icon { color: var(--on-dark); font-size: 46px; border-radius: 50%; background: var(--bg-overlay); }
.still:enabled:hover .el-icon { color: var(--primary); }
h2 { font-size: 22px; line-height: 1.45; margin: 16px 0 6px; }
h3 { font-size: 15px; margin-bottom: 8px; }
p, dl { font-size: 13px; line-height: 1.7; }
p, dt { color: var(--text-muted); margin: 0; }
dl { display: grid; grid-template-columns: minmax(76px, 36%) 1fr; gap: 13px; margin: 20px 0; padding-block: 20px; border-block: 1px solid var(--line-soft); }
dd { margin: 0; min-width: 0; }
.description { color: var(--text-secondary); white-space: pre-wrap; }
.tags { display: flex; flex-wrap: wrap; gap: 6px; }
</style>
