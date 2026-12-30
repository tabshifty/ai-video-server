<script setup>
import { computed, onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { Refresh, UploadFilled } from '@element-plus/icons-vue'
import Layout from '../components/Layout.vue'
import EmptyState from '../components/base/EmptyState.vue'
import SectionCard from '../components/base/SectionCard.vue'
import { formatAdminDateTime } from '../utils/dateTime'
import { shouldShowCrudCollectionSkeleton } from './crudCollectionState'
import {
  getAdminIPTVPlaylist,
  refreshAdminIPTVPlaylist,
  updateAdminIPTVSource,
  uploadAdminIPTVPlaylist
} from '../api/admin'

const loading = ref(true)
const loadError = ref('')
const uploadLoading = ref(false)
const saveSourceLoading = ref(false)
const refreshLoading = ref(false)
const uploadFiles = ref([])
const sourceUrl = ref('')
const playlist = ref(createEmptyPlaylist())

const channels = computed(() => (Array.isArray(playlist.value.channels) ? playlist.value.channels : []))
const groupCount = computed(() => {
  if (Array.isArray(playlist.value.groups)) {
    return playlist.value.groups.length
  }
  return new Set(channels.value.map((item) => item.group).filter(Boolean)).size
})
const updatedAtText = computed(() => formatDateTime(playlist.value.updated_at))
const hasChannels = computed(() => channels.value.length > 0)
const initialLoading = computed(() => shouldShowCrudCollectionSkeleton({
  loading: loading.value,
  rowCount: channels.value.length
}))
const stats = computed(() => [
  { key: 'channels', label: '频道数', value: Number(playlist.value.channel_count || 0), scope: '当前播放列表' },
  { key: 'skipped', label: '跳过数', value: Number(playlist.value.skipped_count || 0), scope: '当前播放列表' },
  { key: 'groups', label: '分组数', value: groupCount.value, scope: '当前播放列表' },
  { key: 'preview', label: '预览数', value: channels.value.length, scope: '当前载入' }
])

function createEmptyPlaylist() {
  return {
    source_url: '',
    updated_at: '',
    channel_count: 0,
    skipped_count: 0,
    groups: [],
    channels: []
  }
}

function extractErrorMessage(error, fallback) {
  const responseMsg = error?.response?.data?.msg
  if (typeof responseMsg === 'string' && responseMsg.trim() !== '') {
    return responseMsg.trim()
  }
  const message = error?.message
  if (typeof message === 'string' && message.trim() !== '') {
    return message.trim()
  }
  return fallback
}

function applyPlaylist(data) {
  playlist.value = {
    ...createEmptyPlaylist(),
    ...(data || {}),
    groups: Array.isArray(data?.groups) ? data.groups : [],
    channels: Array.isArray(data?.channels) ? data.channels : []
  }
  sourceUrl.value = playlist.value.source_url || ''
}

function formatDateTime(value) {
  return formatAdminDateTime(value, '暂无')
}

async function loadPlaylist() {
  loadError.value = ''
  loading.value = true
  try {
    applyPlaylist(await getAdminIPTVPlaylist())
  } catch (error) {
    loadError.value = extractErrorMessage(error, '加载 IPTV 状态失败')
  } finally {
    loading.value = false
  }
}

function onUploadChange(file, files) {
  uploadFiles.value = files.slice(-1)
}

function onUploadRemove(file, files) {
  uploadFiles.value = files
}

function beforeUpload(file) {
  const lowerName = String(file.name || '').toLowerCase()
  const valid = lowerName.endsWith('.m3u') || lowerName.endsWith('.m3u8')
  if (!valid) {
    ElMessage.warning('请选择 .m3u 或 .m3u8 文件')
  }
  return valid
}

async function uploadPlaylist() {
  const rawFile = uploadFiles.value[0]?.raw
  if (!rawFile) {
    ElMessage.warning('请先选择 M3U 文件')
    return
  }
  if (!beforeUpload(rawFile)) {
    return
  }
  const formData = new FormData()
  formData.append('file', rawFile)
  uploadLoading.value = true
  try {
    applyPlaylist(await uploadAdminIPTVPlaylist(formData))
    uploadFiles.value = []
    ElMessage.success('M3U 文件已上传并替换')
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '上传 M3U 文件失败'))
  } finally {
    uploadLoading.value = false
  }
}

async function saveSourceUrl() {
  const trimmed = sourceUrl.value.trim()
  if (!trimmed) {
    ElMessage.warning('请输入远程 M3U URL')
    return
  }
  saveSourceLoading.value = true
  try {
    applyPlaylist(await updateAdminIPTVSource({ source_url: trimmed }))
    ElMessage.success('远程 M3U URL 已保存')
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '保存远程 M3U URL 失败'))
  } finally {
    saveSourceLoading.value = false
  }
}

async function refreshPlaylist() {
  refreshLoading.value = true
  try {
    applyPlaylist(await refreshAdminIPTVPlaylist())
    ElMessage.success('IPTV 播放列表已刷新')
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '刷新 IPTV 播放列表失败'))
  } finally {
    refreshLoading.value = false
  }
}

onMounted(loadPlaylist)

const configure = ref(false)
</script>

<template>
  <Layout>
    <template #header-actions>
      <el-button :icon="Refresh" :loading="loading" @click="loadPlaylist">刷新</el-button>
    </template>

    <div class="page-shell iptv-page" data-density="compact">
      <header class="work-bar playlist-studio">
        <div>
          <h2>当前播放列表</h2>
          <small>{{ playlist.source_url ? '已配置远程来源' : '未配置远程来源' }} · 最后更新 {{ updatedAtText }}</small>
        </div>
        <div class="work-controls">
          <el-button :icon="Refresh" :loading="refreshLoading" @click="refreshPlaylist">远程拉取</el-button>
          <el-button type="primary" :icon="UploadFilled" :aria-expanded="configure || !hasChannels" :disabled="!hasChannels"
            @click="configure = !configure">{{ configure || !hasChannels ? '来源配置' : '换源 / 上传 M3U' }}</el-button>
        </div>
      </header>

      <el-alert v-if="loadError" type="error" :closable="false" :title="loadError">
        <template #default><el-button link type="primary" @click="loadPlaylist">重试</el-button></template>
      </el-alert>

      <section v-show="configure || (!initialLoading && !hasChannels)" class="source-section" aria-labelledby="iptv-source-title">
        <header class="source-section__header">
          <h2 id="iptv-source-title" class="source-section__title">播放列表来源</h2>
          <p class="source-section__description">上传本地文件或更新远程 M3U URL</p>
        </header>
        <div class="source-grid">
          <article class="source-panel">
            <div class="source-panel__title">本地 M3U 文件</div>
            <p class="source-panel__desc">选择 .m3u / .m3u8 文件后点击上传并替换。</p>
            <div class="source-panel__actions source-panel__actions--upload">
              <el-upload
                v-model:file-list="uploadFiles"
                drag
                :auto-upload="false"
                :limit="1"
                accept=".m3u,.m3u8"
                :on-change="onUploadChange"
                :on-remove="onUploadRemove"
              >
                <el-icon class="upload-icon"><UploadFilled /></el-icon>
                <div class="el-upload__text">拖拽文件到此处，或点击选择</div>
                <template #tip>
                  <div class="el-upload__tip">支持 .m3u / .m3u8，上传后会替换当前播放列表。</div>
                </template>
              </el-upload>
              <el-button type="primary" :loading="uploadLoading" @click="uploadPlaylist">上传并替换</el-button>
            </div>
          </article>

          <article class="source-panel">
            <div class="source-panel__title">远程 M3U URL</div>
            <p class="source-panel__desc">保存后可手动拉取最新频道列表。</p>
            <el-form label-position="top">
              <el-form-item label="播放列表地址">
                <el-input v-model="sourceUrl" clearable placeholder="请输入远程 M3U / M3U8 URL" />
              </el-form-item>
              <div class="source-panel__actions">
                <el-button type="primary" :loading="saveSourceLoading" @click="saveSourceUrl">保存 URL</el-button>
                <el-button :loading="refreshLoading" @click="refreshPlaylist">手动刷新</el-button>
              </div>
            </el-form>
          </article>
        </div>
      </section>

      <el-skeleton v-if="initialLoading" :rows="8" animated />

      <template v-else-if="!loadError || hasChannels">
        <div class="work-controls playlist-stats" aria-label="IPTV 摘要">
          <span v-for="stat in stats" :key="stat.key">{{ stat.label }} <b>{{ stat.value }}</b></span>
        </div>

        <SectionCard dense>
          <template #title>频道预览</template>
          <template #description>展示当前播放列表解析出的频道信息</template>
          <EmptyState
            v-if="!hasChannels"
            title="暂无频道"
            description="上传 M3U 文件或填入远程地址后刷新"
          />
          <div v-else class="table-wrap">
            <el-table v-loading="loading" :data="channels" border stripe class="channel-table" empty-text="暂无频道数据">
              <el-table-column prop="name" label="频道名" min-width="180" show-overflow-tooltip />
              <el-table-column prop="group" label="分组" min-width="130" show-overflow-tooltip>
                <template #default="{ row }">{{ row.group || '未分组' }}</template>
              </el-table-column>
              <el-table-column label="台标" width="96" align="center">
                <template #default="{ row }">
                  <el-image v-if="row.logo_url" class="logo-image" :src="row.logo_url" :alt="`${row.name || row.id}台标`" fit="contain" lazy>
                    <template #error>
                      <span class="logo-empty">无</span>
                    </template>
                  </el-image>
                  <span v-else class="logo-empty">无</span>
                </template>
              </el-table-column>
              <el-table-column label="播放地址" min-width="260" show-overflow-tooltip>
                <template #default="{ row }">
                  <el-link v-if="row.url" class="channel-link" :href="row.url" target="_blank" type="primary">{{ row.url }}</el-link>
                  <span v-else>暂无</span>
                </template>
              </el-table-column>
              <el-table-column prop="tvg_id" label="tvg-id" min-width="140" show-overflow-tooltip>
                <template #default="{ row }">{{ row.tvg_id || '暂无' }}</template>
              </el-table-column>
            </el-table>
          </div>
        </SectionCard>
      </template>
    </div>
  </Layout>
</template>

<style scoped>
.iptv-page {
  display: grid;
  gap: var(--space-4);
}

.source-section {
  display: grid;
  width: 100%;
  min-width: 0;
  gap: var(--space-3);
}

.source-section__header {
  display: grid;
  gap: var(--space-1);
}

.source-section__title,
.source-section__description {
  margin: 0;
}

.source-section__title {
  color: var(--text-primary);
  font-size: var(--text-h2);
  line-height: var(--leading-h2);
  font-weight: 600;
}

.source-section__description {
  color: var(--text-muted);
  font-size: var(--text-small);
  line-height: var(--leading-small);
}

.source-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-4);
}

.source-panel {
  display: grid;
  gap: var(--space-3);
  padding: var(--space-4);
  border: 1px solid var(--line-soft);
  border-radius: var(--radius-md);
  background: var(--bg-surface-muted);
}

.source-panel__title {
  color: var(--text-primary);
  font-size: var(--text-body);
  line-height: var(--leading-body);
  font-weight: 600;
}

.source-panel__desc {
  margin: 0;
  color: var(--text-secondary);
  font-size: var(--text-small);
  line-height: var(--leading-small);
}

.source-panel__actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-2);
}

/* 上传区独占一行，拖拽框铺满卡片宽度，按钮落到下一行左对齐，避免窄拖拽框旁挤一个按钮 */
/* 上传区独占一行：网格布局让拖拽框铺满卡片宽度，按钮自然落到下一行 */
.source-panel__actions--upload {
  display: grid;
  gap: var(--space-2);
}

.source-panel__actions--upload :deep(.el-upload) {
  display: block;
  width: 100%;
}

.source-panel__actions--upload :deep(.el-upload-dragger) {
  width: 100%;
}

.upload-icon {
  color: var(--text-muted);
}

.channel-table {
  width: 100%;
}

.channel-table :deep(.el-table__row) {
  height: var(--table-row-height);
}

.channel-link {
  max-width: 100%;
}

.channel-link :deep(.el-link__inner) {
  display: block;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.logo-image {
  width: 44px;
  height: 28px;
  vertical-align: middle;
}

.logo-empty {
  color: var(--text-muted);
  font-size: var(--text-caption);
}

@media (max-width: 75rem) {
  .source-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 46rem) {
  .source-grid {
    grid-template-columns: 1fr;
  }
}

.playlist-studio h2 { margin-bottom:6px; }
.playlist-stats { gap:14px; color:var(--text-muted); font-size:var(--text-small); }
.playlist-stats b { margin-left:5px; color:var(--text-primary); font-size:var(--text-body); }
</style>
