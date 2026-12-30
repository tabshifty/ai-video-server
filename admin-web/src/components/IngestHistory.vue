<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, shallowRef } from 'vue'
import { ArrowRight, Film, Search } from '@element-plus/icons-vue'
import { getAdminVideos } from '../api/admin'
import { formatAdminDateTime } from '../utils/dateTime'
import { getVideoStatusMeta, getVideoThumbnailURL, typeLabel, formatFileSize } from '../views/videoList.helpers'
import AdminTablePagination from './AdminTablePagination.vue'
import StatusIndicator from './base/StatusIndicator.vue'

type Item = { id: string; title: string; created_at: string; type: string; status: string; cloud_only?: boolean; file_size: number }
const rows = shallowRef<Item[]>([])
const term = ref('')
const query = ref('')
const page = ref(1)
const total = ref(0)
const busy = ref(false)
const error = ref(false)
const selected = ref('')
let request: AbortController | undefined

async function load(target = 1, q = query.value) {
  request?.abort()
  const controller = new AbortController()
  request = controller
  busy.value = true
  error.value = false
  try {
    const result = await getAdminVideos({ page: target, page_size: 20, q }, controller.signal)
    if (controller.signal.aborted) return
    rows.value = result.items || []
    total.value = result.total_count
    page.value = target
    query.value = q
    selected.value = ''
  } catch {
    if (!controller.signal.aborted) error.value = true
  } finally {
    if (!controller.signal.aborted) busy.value = false
  }
}
onMounted(() => load())
onBeforeUnmount(() => request?.abort())
</script>

<template>
  <section class="work-stack history" aria-label="视频入库记录">
    <div class="work-bar">
      <h2>入库记录 <small v-if="!error">片库视频 · {{ total }} 条</small></h2>
      <form role="search" @submit.prevent="load(1, term.trim())">
        <el-input v-model="term" placeholder="搜索影片或标签" aria-label="搜索入库视频" clearable @clear="load(1, '')">
          <template #append><el-button :icon="Search" native-type="submit" aria-label="查询入库记录" /></template>
        </el-input>
      </form>
    </div>
    <el-alert v-if="error" title="入库记录加载失败" :closable="false" type="warning">
      <el-button link @click="load(1, term.trim())">重试</el-button>
    </el-alert>
    <div v-else v-loading="busy" class="work-list">
      <div class="work-row is-label" aria-hidden="true">
        <span>影片</span><span>入库时间</span><span>播放来源</span><span>状态</span><span></span>
      </div>
      <template v-for="row in rows" :key="row.id">
        <button type="button" class="work-row" :aria-expanded="selected === row.id"
          @click="selected = selected === row.id ? '' : row.id">
          <span class="identity">
            <el-image :src="getVideoThumbnailURL(row)" fit="cover" lazy><template #error><el-icon><Film /></el-icon></template></el-image>
            <span><strong :title="row.title">{{ row.title || '未命名视频' }}</strong><small>{{ typeLabel(row.type) }} · {{ formatFileSize(row.file_size) }}</small></span>
          </span>
          <time>{{ formatAdminDateTime(row.created_at) }}</time>
          <span class="source">{{ row.status === 'cloud_pending' ? '待关联' : row.cloud_only ? '115 云端' : '本地' }}</span>
          <StatusIndicator :label="getVideoStatusMeta(row.status).label" :tone="getVideoStatusMeta(row.status).tagType || 'neutral'" />
          <el-icon><ArrowRight /></el-icon>
        </button>
        <div v-if="selected === row.id" class="record">
          <b>{{ row.title }}</b>
          <span>{{ formatAdminDateTime(row.created_at) }} · {{ row.status === 'cloud_pending' ? '待关联' : row.cloud_only ? '115 云端' : '本地' }}</span>
          <span>视频 ID　{{ row.id }}</span>
        </div>
      </template>
      <el-empty v-if="!busy && !rows.length" :description="query ? '没有匹配的影片' : '暂无视频入库记录'" />
      <AdminTablePagination v-if="total > 20" :total="total" :page-size="20" :current-page="page"
        :show-page-sizes="false" @current-change="load($event)" />
    </div>
  </section>
</template>

<style scoped>
.history { margin-top: 12px; }
.history form { width: min(100%, 280px); }
.history .work-row { grid-template-columns: minmax(0,1fr) 22% 14% 14% 18px; }
.identity { display: flex; gap: 14px; align-items: center; }
.identity > span { min-width: 0; }
.el-image { width: 48px; height: 64px; flex: none; border-radius: 5px; background: var(--bg-surface-muted); display: grid; place-items: center; }
[aria-expanded="true"] > .el-icon { transform: rotate(90deg); }
.record { padding: 14px; background: var(--bg-surface); display: grid; gap: 6px; overflow-wrap: anywhere; font-size: var(--text-small); }
.admin-table-pagination { margin-top: 16px; }
@media(max-width: 44rem) {
  .history .work-row { grid-template-columns: minmax(0,1fr) auto 18px; }
  .history .is-label, time, .source { display: none; }
  .identity { gap: 8px; }
  .el-image { width: 36px; height: 50px; }
}
</style>
