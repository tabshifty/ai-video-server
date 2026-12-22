
<script setup>
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { Search } from '@element-plus/icons-vue'
import { useRoute } from 'vue-router'
import MovieScrapeTools from '../components/MovieScrapeTools.vue'
import request from '../api/request'
import Layout from '../components/Layout.vue'
import EmptyState from '../components/base/EmptyState.vue'
import SectionCard from '../components/base/SectionCard.vue'
import Toolbar from '../components/base/Toolbar.vue'
import { scrapeConfirm, scrapePreview } from '../api/admin'
import {
  buildScrapeConfirmPayload,
  buildScrapePreviewPayload,
  toPositiveInt
} from './scrapePreview.helpers'

const form = reactive({ video_id: '', title: '', year: null, type: 'movie' })
const edit = reactive({
  video_id: '',
  tmdb_id: 0,
  external_id: '',
  title: '',
  overview: '',
  poster_url: '',
  backdrop_url: '',
  release_date: '',
  metadata: {}
})
const candidates = ref([])
const selectedIndex = ref(-1)
const previewLoading = ref(false)
const saveLoading = ref(false)
const route = useRoute()

const selectedCandidate = computed(() => {
  if (selectedIndex.value < 0 || selectedIndex.value >= candidates.value.length) {
    return null
  }
  return candidates.value[selectedIndex.value]
})

const selectedMetadata = computed(() => {
  const metadata = selectedCandidate.value?.metadata
  if (!metadata || typeof metadata !== 'object') {
    return {}
  }
  return metadata
})

const prettyMetadata = computed(() => JSON.stringify(selectedMetadata.value, null, 2))

onMounted(() => {
  const videoID = typeof route.query.video_id === 'string' ? route.query.video_id.trim() : ''
  const title = typeof route.query.title === 'string' ? route.query.title.trim() : ''
  const type = typeof route.query.type === 'string' ? route.query.type.trim() : ''
  const year = toPositiveInt(route.query.year)
  if (videoID) {
    form.video_id = videoID
  }
  if (title) {
    form.title = title
  }
  if (type === 'movie') {
    form.type = type
  }
  if (year > 0) {
    form.year = year
  }
})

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

function mediaTypeLabel(type) {
  if (type === 'movie') {
    return '电影'
  }
  if (type === 'av') {
    return 'AV'
  }
  return type || '-'
}

function toText(value, fallback = '-') {
  if (value === null || typeof value === 'undefined') {
    return fallback
  }
  if (typeof value === 'number') {
    return String(value)
  }
  if (typeof value === 'string') {
    const trimmed = value.trim()
    return trimmed === '' ? fallback : trimmed
  }
  return fallback
}

function toNumberText(value, fallback = '-') {
  if (typeof value === 'number' && Number.isFinite(value)) {
    return String(value)
  }
  return fallback
}

function toArray(value) {
  return Array.isArray(value) ? value : []
}

function joinArray(value) {
  const rows = toArray(value).map((item) => toText(item, '')).filter(Boolean)
  return rows.length > 0 ? rows.join(' / ') : '-'
}

function joinObjectField(value, field) {
  const rows = toArray(value)
    .map((item) => {
      if (!item || typeof item !== 'object') {
        return ''
      }
      return toText(item[field], '')
    })
    .filter(Boolean)
  return rows.length > 0 ? rows.join(' / ') : '-'
}

function displayGenres(item) {
  if (Array.isArray(item?.genres) && item.genres.length > 0) {
    return item.genres.join(' / ')
  }
  return joinObjectField(item?.metadata?.genres, 'name')
}

function candidateMediaType(item) {
  return item?.media_type_hint || form.type
}

function candidateKey(item, index) {
  return item?.external_id || item?.tmdb_id || String(index)
}

function candidateIDLabel(item) {
  return candidateMediaType(item) === 'av' ? 'AVID' : 'TMDB'
}

function candidateIDValue(item) {
  if (candidateMediaType(item) === 'av') {
    return toText(item?.external_id)
  }
  return toText(item?.tmdb_id)
}

const tools = ref(null)
const poster = ref('')
watch(selectedCandidate, async (item, _, onCleanup) => {
  poster.value = ''
  const path = item?.poster_path || item?.poster_url
  if (!path) return
  const controller = new AbortController()
  let url
  onCleanup(() => {
    controller.abort()
    if (url) URL.revokeObjectURL(url)
  })
  try {
    const data = await request.get('/admin/movie-scrape/poster', { params: { path }, responseType: 'blob', signal: controller.signal })
    if (!controller.signal.aborted) {
      url = URL.createObjectURL(data)
      poster.value = url
    }
  } catch {
    if (!controller.signal.aborted) ElMessage.warning('预览海报加载失败，仍可确认电影')
  }
})

function reviewMovie(row) {
  if (previewLoading.value || saveLoading.value) return
  Object.assign(form, { video_id: row.video_id, title: row.title, year: null, type: 'movie' })
  candidates.value = []
  selectedIndex.value = -1
  doPreview()
}

function syncEditFromCandidate(item) {
  const mediaType = item?.media_type_hint
  if (mediaType === 'movie' || mediaType === 'av') {
    form.type = mediaType
  }
  const tmdbID = Number(item?.tmdb_id || 0)
  edit.video_id = item.video_id || form.video_id
  edit.tmdb_id = Number.isFinite(tmdbID) && tmdbID > 0 ? Math.trunc(tmdbID) : 0
  edit.external_id = item.external_id || ''
  edit.title = item.title || ''
  edit.overview = item.overview || ''
  edit.poster_url = item.poster_url || item.poster_path || ''
  edit.backdrop_url = item.backdrop_url || item.backdrop_path || ''
  edit.release_date = item.release_date || ''
  edit.metadata = item.metadata || {}
}

async function doPreview() {
  if (saveLoading.value || previewLoading.value) return
  Object.assign(edit, { video_id: form.video_id, tmdb_id: 0, title: '', overview: '', poster_url: '', backdrop_url: '', release_date: '', metadata: {} })
  selectedIndex.value = -1
  previewLoading.value = true
  try {
    const data = await scrapePreview(buildScrapePreviewPayload(form))
    const list = Array.isArray(data?.candidates) ? data.candidates : []
    candidates.value = list
    if (list.length === 0) {
      selectedIndex.value = -1
      ElMessage.warning('未查询到匹配的刮削候选')
      return
    }
    selectedIndex.value = 0
    syncEditFromCandidate(list[0])
  } catch (error) {
    candidates.value = []
    selectedIndex.value = -1
    ElMessage.error(extractErrorMessage(error, '查询刮削信息失败'))
  } finally {
    previewLoading.value = false
  }
}

function choose(item, index) {
  selectedIndex.value = index
  syncEditFromCandidate(item)
}

async function doSave() {
  if (previewLoading.value || saveLoading.value) return
  if (!edit.video_id) {
    ElMessage.warning('请先填写视频ID')
    return
  }
  if (form.type === 'av') {
    if (!edit.external_id) {
      ElMessage.warning('请先查询并选择一个 AV 候选结果')
      return
    }
  } else {
    const tmdbID = Number(edit.tmdb_id)
    if (!Number.isFinite(tmdbID) || tmdbID <= 0) {
      ElMessage.warning('请先查询并选择一个候选结果')
      return
    }
    edit.tmdb_id = Math.trunc(tmdbID)
  }
  saveLoading.value = true
  try {
    if (form.video_id !== edit.video_id) {
      ElMessage.warning('视频已切换，请重新查询候选')
      return
    }
    await scrapeConfirm(buildScrapeConfirmPayload(form, edit, selectedCandidate.value))
    tools.value?.refresh()
    ElMessage.success('电影资料已保存，图片和演员将在后台补全')
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '保存刮削信息失败'))
  } finally {
    saveLoading.value = false
  }
}
</script>

<template>
  <Layout>
    <template #header-actions>
      <el-button type="primary" :icon="Search" :loading="previewLoading" @click="doPreview">查询预览</el-button>
    </template>

    <div class="page-shell scrape-preview-page" data-density="form">
      <MovieScrapeTools ref="tools" @review="reviewMovie" />
      <Toolbar class="scrape-filter-toolbar">
        <template #filters>
          <el-form label-position="top" class="scrape-filter-form">
            <el-form-item label="视频ID">
              <el-input v-model="form.video_id" :disabled="previewLoading || saveLoading" @keyup.enter="doPreview" />
            </el-form-item>
            <el-form-item label="标题">
              <el-input v-model="form.title" :disabled="previewLoading || saveLoading" @keyup.enter="doPreview" />
            </el-form-item>
            <el-form-item label="年份">
              <el-input-number
                v-model="form.year"
                :min="1900"
                :disabled="previewLoading || saveLoading || form.type === 'av'"
              />
            </el-form-item>
            <el-form-item label="类型">
              <el-select v-model="form.type" :disabled="previewLoading || saveLoading">
                <el-option label="电影" value="movie" />
              </el-select>
            </el-form-item>
          </el-form>
        </template>
      </Toolbar>

      <SectionCard>
        <template #title>候选列表</template>
        <template #description>可输入电影名、资源文件名、tmdb-编号或 IMDb 编号。匹配分用于判断是否为同一部电影。</template>
        <div v-loading="previewLoading" class="candidate-list-shell">
          <EmptyState
            v-if="!candidates.length"
            title="暂无候选数据"
            description="先查询预览，再从候选中选择一个结果。"
          />
          <div v-else class="candidate-list">
            <div
              v-for="(item, index) in candidates"
              :key="candidateKey(item, index)"
              class="candidate-item"
              :class="{ active: index === selectedIndex }"
              role="button"
              tabindex="0"
              :aria-pressed="index === selectedIndex"
              @click="choose(item, index)"
              @keydown.enter.prevent="choose(item, index)"
              @keydown.space.prevent="choose(item, index)"
            >
              <div class="candidate-title">{{ toText(item.title) }}</div>
              <div class="candidate-subtitle">{{ toText(item.original_title) }}</div>
              <div class="candidate-meta">
                <span>类型：{{ mediaTypeLabel(candidateMediaType(item)) }}</span>
                <span>匹配 {{ item.match_score ?? '-' }} 分</span>
                <span>TMDB 评分 {{ toText(item.vote_average) }}</span>
              </div>
              <div class="candidate-meta">日期：{{ toText(item.release_date) }}</div>
              <div class="candidate-overview">{{ toText(item.overview) }}</div>
            </div>
          </div>
        </div>
      </SectionCard>

      <SectionCard>
        <template #title>候选详情</template>
        <template #description>检查海报、日期与原始 metadata，再确认是否写入视频。</template>
        <EmptyState
          v-if="!selectedCandidate"
          title="请先选择候选数据"
          description="从左侧候选列表选择一个结果后，这里会显示完整详情。"
        />
        <div v-else class="detail-wrap">
          <div class="detail-head">
            <img
              v-if="poster"
              :src="poster"
              :alt="'海报：' + toText(selectedCandidate.title, '未命名')"
              class="poster"
            />
            <div class="detail-head-info">
              <h3>{{ toText(selectedCandidate.title) }}</h3>
              <p class="origin-name">原名：{{ toText(selectedCandidate.original_title) }}</p>
              <div class="tag-line">
                <el-tag size="small" type="danger">{{ mediaTypeLabel(candidateMediaType(selectedCandidate)) }}</el-tag>
                <el-tag size="small">{{ candidateIDLabel(selectedCandidate) }}: {{ candidateIDValue(selectedCandidate) }}</el-tag>
                <el-tag size="small" type="warning">评分: {{ toText(selectedCandidate.vote_average) }}</el-tag>
              </div>
            </div>
          </div>

          <p class="detail-overview">{{ toText(selectedCandidate.overview) }}</p>

          <el-descriptions border :column="2" size="small" class="detail-table">
            <el-descriptions-item v-if="candidateMediaType(selectedCandidate) === 'av'" label="番号">
              {{ toText(selectedCandidate.av_code) }}
            </el-descriptions-item>
            <el-descriptions-item label="上映/首播日期">{{ toText(selectedCandidate.release_date || selectedMetadata.first_air_date) }}</el-descriptions-item>
            <el-descriptions-item label="大陆上映">{{ toText(selectedMetadata.cn_release_date) }}</el-descriptions-item>
            <el-descriptions-item label="别名">{{ joinArray(selectedMetadata.aliases) }}</el-descriptions-item>
            <el-descriptions-item label="题材">{{ displayGenres(selectedCandidate) }}</el-descriptions-item>
            <el-descriptions-item v-if="candidateMediaType(selectedCandidate) === 'av'" label="演员">
              {{ joinArray(selectedCandidate.actors || selectedMetadata.actors) }}
            </el-descriptions-item>
            <el-descriptions-item label="状态">{{ toText(selectedMetadata.status) }}</el-descriptions-item>
            <el-descriptions-item label="节目类型">{{ toText(selectedMetadata.type) }}</el-descriptions-item>
            <el-descriptions-item label="语言">{{ joinArray(selectedMetadata.languages) }}</el-descriptions-item>
            <el-descriptions-item label="原产国">{{ joinArray(selectedMetadata.origin_country) }}</el-descriptions-item>
            <el-descriptions-item label="平台">{{ joinObjectField(selectedMetadata.networks, 'name') }}</el-descriptions-item>
            <el-descriptions-item label="制作公司">{{ joinObjectField(selectedMetadata.production_companies, 'name') }}</el-descriptions-item>
          </el-descriptions>

          <el-collapse>
            <el-collapse-item title="查看原始 metadata JSON" name="metadata-json">
              <pre class="json-box">{{ prettyMetadata }}</pre>
            </el-collapse-item>
          </el-collapse>
        </div>
      </SectionCard>

      <SectionCard>
        <template #title>编辑并确认</template>
        <template #description>保存后在后台补全海报、横版背景和演员。保留现有播放源。</template>
        <el-form label-width="90px">
          <el-form-item v-if="form.type !== 'av'" label="TMDB ID">
            <el-input-number
              v-model="edit.tmdb_id"
              :min="1"
              :step="1"
              :precision="0"
              controls-position="right"
              :disabled="saveLoading"
              style="width: 220px"
            />
          </el-form-item>
          <el-form-item v-else label="AVID">
            <el-input v-model="edit.external_id" :disabled="saveLoading" />
          </el-form-item>
          <el-form-item label="标题"><el-input v-model="edit.title" :disabled="saveLoading" /></el-form-item>
          <el-form-item label="简介"><el-input v-model="edit.overview" type="textarea" :rows="3" :disabled="saveLoading" /></el-form-item>
          <el-form-item label="海报URL"><el-input v-model="edit.poster_url" :disabled="saveLoading" /></el-form-item>
          <el-form-item v-if="form.type === 'movie'" label="横向背景"><el-input v-model="edit.backdrop_url" :disabled="saveLoading" /></el-form-item>
          <el-form-item label="发布日期"><el-input v-model="edit.release_date" :disabled="saveLoading" /></el-form-item>
        </el-form>
        <Toolbar dense>
          <template #actions>
            <el-button type="primary" :loading="saveLoading" @click="doSave">保存</el-button>
          </template>
        </Toolbar>
      </SectionCard>
    </div>
  </Layout>
</template>

<style scoped>
.scrape-preview-page {
  display: grid;
  gap: var(--space-5);
}

.scrape-filter-toolbar :deep(.admin-toolbar__filters) {
  flex: 1 1 100%;
  width: 100%;
}

.scrape-filter-form {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--space-2);
  width: 100%;
}

.scrape-filter-form :deep(.el-form-item) {
  min-width: 0;
  margin: 0;
}

.scrape-filter-form :deep(.el-form-item__content) {
  min-width: 0;
}

.scrape-filter-form :deep(.el-input),
.scrape-filter-form :deep(.el-input-number),
.scrape-filter-form :deep(.el-select) {
  width: 100%;
}

/* 数字输入在表单里保持左对齐，与文本输入一致 */
.scrape-preview-page :deep(.el-input-number .el-input__inner) {
  text-align: left;
}

.candidate-list-shell {
  min-height: 12rem;
}

.candidate-list {
  display: grid;
  gap: var(--space-3);
}

.candidate-item {
  border: 1px solid var(--line-soft);
  border-radius: var(--radius-lg);
  padding: var(--space-3);
  background: var(--bg-surface);
  cursor: pointer;
  transition: transform 0.16s ease, border-color 0.16s ease, box-shadow 0.16s ease;
}

.candidate-item:hover,
.candidate-item.active {
  border-color: var(--ink);
  box-shadow: var(--shadow-xs);
}

.candidate-item:focus-visible {
  outline: 2px solid var(--line-focus);
  outline-offset: 2px;
}

.candidate-title {
  font-weight: 700;
  color: var(--text-primary);
}

.candidate-subtitle {
  color: var(--text-muted);
  margin-top: 2px;
  font-size: 13px;
}

.candidate-meta {
  color: var(--text-muted);
  font-size: 12px;
  margin-top: 6px;
  display: flex;
  gap: var(--space-2);
  flex-wrap: wrap;
}

.candidate-overview {
  font-size: 13px;
  line-height: 1.6;
  color: var(--text-secondary);
  max-height: 72px;
  overflow: auto;
  margin-top: 8px;
}

.detail-wrap {
  display: grid;
  gap: var(--space-3);
}

.detail-head {
  display: flex;
  gap: var(--space-3);
  align-items: flex-start;
}

.poster {
  width: 92px;
  height: 128px;
  object-fit: cover;
  border-radius: var(--radius-md);
  border: 1px solid var(--line-soft);
}

.detail-head-info h3 {
  margin: 0;
  color: var(--text-primary);
}

.origin-name {
  margin: 6px 0;
  color: var(--text-muted);
}

.tag-line {
  display: flex;
  gap: var(--space-2);
  flex-wrap: wrap;
}

.detail-overview {
  margin: 0;
  color: var(--text-secondary);
  line-height: 1.7;
}

.detail-table {
  margin-top: 4px;
}

.json-box {
  margin: 0;
  padding: 12px;
  background: var(--bg-inverse);
  color: var(--text-on-inverse);
  border-radius: var(--radius-md);
  max-height: 320px;
  overflow: auto;
  font-size: 12px;
  line-height: 1.5;
}

@media (max-width: 63.9375rem) {
  .scrape-filter-form {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 900px) {
  .detail-head {
    flex-direction: column;
  }
}

@media (max-width: 768px) {
  .scrape-filter-form {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
