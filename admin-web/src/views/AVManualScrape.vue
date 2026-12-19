
<script setup>
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { Search } from '@element-plus/icons-vue'
import { useRoute } from 'vue-router'
import AVNetworkSettings from '../components/AVNetworkSettings.vue'
import request from '../api/request'
import Layout from '../components/Layout.vue'
import EmptyState from '../components/base/EmptyState.vue'
import SectionCard from '../components/base/SectionCard.vue'
import Toolbar from '../components/base/Toolbar.vue'
import {
  avScrapeConfirm,
  avScrapePreview,
  getAdminVideoDetail,
  getAVScrapeConfig,
  updateAVScrapeConfig
} from '../api/admin'
import {
  AV_POSTER_CROP_MODE_OPTIONS,
  applyAVManualScrapeRouteQuery,
  applyAVScrapeConfig,
  AV_SITE_OPTIONS,
  buildAVManualScrapeConfirmPayload,
  buildAVManualScrapePreviewPayload,
  buildAVScrapeConfigPayload
} from './avManualScrape.helpers'

const route = useRoute()
const previewLoading = ref(false)
const saveLoading = ref(false)
const configLoading = ref(false)
const configSaving = ref(false)
const candidates = ref([])
const selectedIndex = ref(-1)
const recommendedSource = ref('')
const usedSource = ref('')
const enabledSources = ref([])

const form = reactive({
  video_id: '',
  title: '',
  site_category: '',
  site_source: '',
  bypass_cache: true
})

const edit = reactive({
  video_id: '',
  external_id: '',
  title: '',
  overview: '',
  poster_url: '',
  release_date: '',
  metadata: {}
})

const network = ref({enabled:false,proxy:'http://127.0.0.1:15732',sites:{}})
const filename = ref('')
const bindingKey = ref('')
async function recognize(){
  filename.value = form.title
  try {
    const {code, original_code} = await request.post('/admin/av-scrape/recognize', {filename:filename.value})
    bindingKey.value = code || ''
    if(code) form.title=original_code || code
    else ElMessage.warning('无法确定唯一番号，请手动填写')
  } catch { ElMessage.error('识别失败，请稍后重试') }
}
const configForm = reactive({
  enabled_sites: [],
  fc2_order: '',
  western_order: '',
  japanese_order: '',
  poster_crop_enabled: true,
  poster_crop_mode: 'portrait_center'
})

const selectedCandidate = computed(() => {
  if (selectedIndex.value < 0 || selectedIndex.value >= candidates.value.length) {
    return null
  }
  return candidates.value[selectedIndex.value]
})

const prettyMetadata = computed(() => JSON.stringify(selectedCandidate.value?.metadata || {}, null, 2))

onMounted(async () => {
  applyAVManualScrapeRouteQuery(form, edit, route.query)
  await loadConfig()
  await loadPendingPreviewFromVideo()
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

function toText(value, fallback = '-') {
  if (value === null || typeof value === 'undefined') {
    return fallback
  }
  const text = String(value).trim()
  return text === '' ? fallback : text
}

const previewPoster = ref('')
watch(selectedCandidate,async (item,_,cleanup)=>{
  previewPoster.value=''
  if(!item?.poster_key) return
  const controller=new AbortController()
  cleanup(()=>{
    controller.abort()
    if(previewPoster.value) URL.revokeObjectURL(previewPoster.value)
  })
  try{
    const blob=await request.get('/admin/av-scrape/poster/'+item.poster_key,{responseType:'blob',signal:controller.signal})
    if(!controller.signal.aborted) previewPoster.value=URL.createObjectURL(blob)
  } catch { /* 海报不可用时仍能确认文字资料 */ }
})

async function loadPendingPreviewFromVideo() {
  if (!form.video_id) {
    return
  }
  try {
    const video = await getAdminVideoDetail(form.video_id)
    const metadata = video?.metadata && typeof video.metadata === 'object' ? video.metadata : {}
    if (video?.status !== 'av_scrape_pending' || !Array.isArray(metadata.scrape_preview)) {
      return
    }
    if (!form.title) {
      form.title = video.title || ''
    }
    if (!form.site_category && typeof metadata.site_category === 'string') {
      form.site_category = metadata.site_category
    }
    candidates.value = metadata.scrape_preview
    if (candidates.value.length > 0) {
      selectedIndex.value = 0
      syncEditFromCandidate(candidates.value[0])
    }
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '加载待确认候选失败'))
  }
}

async function loadConfig() {
  configLoading.value = true
  try {
    const payload = await getAVScrapeConfig()
    applyAVScrapeConfig(configForm, payload || {})
    if(payload.network) network.value={...payload.network,proxy:payload.network.proxy||'http://127.0.0.1:15732',sites:payload.network.sites||{}}
    enabledSources.value = Array.isArray(payload?.enabled_sites) ? payload.enabled_sites : []
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '加载 AV 刮削配置失败'))
  } finally {
    configLoading.value = false
  }
}

async function saveConfig() {
  configSaving.value = true
  try {
    const payload = buildAVScrapeConfigPayload(configForm)
    await updateAVScrapeConfig({...payload,network:network.value})
    enabledSources.value = payload.enabled_sites
    ElMessage.success('AV 刮削配置已保存')
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '保存 AV 刮削配置失败'))
  } finally {
    configSaving.value = false
  }
}

function syncEditFromCandidate(item) {
  edit.video_id = form.video_id
  edit.external_id = item?.external_id || ''
  edit.title = item?.title || ''
  edit.overview = item?.overview || ''
  edit.poster_url = item?.poster_url || ''
  edit.release_date = item?.release_date || ''
  edit.metadata = item?.metadata || {}
}

function candidateMatchSource(item) {
  return item?.match_source || item?.metadata?.match_source || ''
}

function matchSourceLabel(value) {
  const normalized = String(value || '').trim().toLowerCase()
  const map = {
    oshash: 'hash 命中',
    'keyword:scenes': '场景关键字',
    'keyword:movies': '影片关键字',
    manual_retry: '手动重搜'
  }
  return map[normalized] || (normalized || '-')
}

function chooseCandidate(item, index) {
  selectedIndex.value = index
  form.site_source = item?.scrape_source || form.site_source
  syncEditFromCandidate(item)
}

async function doPreview() {
  previewLoading.value = true
  try {
    const payload = buildAVManualScrapePreviewPayload(form)
    const data = await avScrapePreview(payload)
    candidates.value = Array.isArray(data?.candidates) ? data.candidates : []
    recommendedSource.value = data?.recommended_source || ''
    usedSource.value = data?.used_source || ''
    enabledSources.value = Array.isArray(data?.enabled_sources) ? data.enabled_sources : enabledSources.value
    if (data?.site_category) {
      form.site_category = data.site_category
    }
    if (candidates.value.length === 0) {
      selectedIndex.value = -1
      ElMessage.warning('未查询到匹配的 AV 候选')
      return
    }
    selectedIndex.value = 0
    syncEditFromCandidate(candidates.value[0])
  } catch (error) {
    candidates.value = []
    selectedIndex.value = -1
    ElMessage.error(extractErrorMessage(error, '查询 AV 刮削预览失败'))
  } finally {
    previewLoading.value = false
  }
}

async function doSave() {
  if (!form.video_id) {
    ElMessage.warning('请先填写视频 ID')
    return
  }
  if (!edit.external_id) {
    ElMessage.warning('请先查询并选择一个候选结果')
    return
  }
  saveLoading.value = true
  try {
    await avScrapeConfirm(buildAVManualScrapeConfirmPayload(form, edit))
    ElMessage.success('AV 刮削结果已保存')
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '保存 AV 刮削结果失败'))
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

    <div class="page-shell av-manual-scrape-page" data-density="form">
      <Toolbar class="av-filter-toolbar">
        <template #filters>
          <el-form label-position="top" class="av-filter-form">
            <el-form-item label="视频 ID">
              <el-input v-model="form.video_id" :disabled="previewLoading || saveLoading" @keyup.enter="doPreview" />
            </el-form-item>
            <el-form-item label="标题、文件名或番号">
              <el-input v-model="form.title" :disabled="previewLoading || saveLoading" @keyup.enter="doPreview">
                <template #append><el-button @click="recognize">识别番号</el-button></template>
              </el-input>
              <small v-if="filename">原始输入 {{ filename }} <span v-if="bindingKey">· 关联键 {{ bindingKey }}</span></small>
            </el-form-item>
            <el-form-item label="站点分类">
              <el-select v-model="form.site_category" clearable placeholder="按标题自动判断">
                <el-option label="自动判断" value="" />
                <el-option label="FC2" value="fc2" />
                <el-option label="欧美" value="western" />
                <el-option label="日系" value="japanese" />
              </el-select>
            </el-form-item>
            <el-form-item label="目标站点">
              <el-select v-model="form.site_source" clearable filterable placeholder="使用自动推荐">
                <el-option label="使用自动推荐" value="" />
                <el-option v-for="site in enabledSources.length ? enabledSources : AV_SITE_OPTIONS" :key="site" :label="site" :value="site" />
              </el-select>
            </el-form-item>
            <el-form-item class="bypass-cache-item" label="绕过缓存">
              <el-switch v-model="form.bypass_cache" active-text="始终重抓" inactive-text="允许缓存" />
            </el-form-item>
          </el-form>
        </template>
      </Toolbar>

      <div v-if="recommendedSource || usedSource" class="source-summary" role="status">
        <el-tag size="small" type="danger">自动推荐：{{ toText(recommendedSource) }}</el-tag>
        <el-tag size="small">实际使用：{{ toText(usedSource) }}</el-tag>
        <el-tag size="small" type="info">当前分类：{{ toText(form.site_category || '自动') }}</el-tag>
      </div>

      <SectionCard>
        <template #title>AV 刮削配置</template>
        <template #description>自动刮削与手动刮削共用这份站点策略和海报裁剪设置。</template>
        <el-form v-loading="configLoading" label-width="140px">
          <AVNetworkSettings :network="network" :sites="configForm.enabled_sites.length ? configForm.enabled_sites : AV_SITE_OPTIONS" />
          <el-form-item label="启用站点">
            <el-select v-model="configForm.enabled_sites" multiple filterable clearable placeholder="选择可参与 AV 刮削的站点" style="width: 100%">
              <el-option v-for="site in AV_SITE_OPTIONS" :key="site" :label="site" :value="site" />
            </el-select>
          </el-form-item>
          <el-form-item label="FC2 默认顺序">
            <el-input v-model="configForm.fc2_order" placeholder="如：fc2, fc2club, fc2hub" />
          </el-form-item>
          <el-form-item label="欧美默认顺序">
            <el-input v-model="configForm.western_order" placeholder="如：theporndb, javdb" />
          </el-form-item>
          <el-form-item label="日系默认顺序">
            <el-input v-model="configForm.japanese_order" placeholder="如：javdb, javbus, javlibrary" />
          </el-form-item>
          <el-form-item label="海报裁剪">
            <el-switch v-model="configForm.poster_crop_enabled" active-text="启用裁剪" inactive-text="仅保留原图" />
          </el-form-item>
          <el-form-item label="裁剪模式">
            <el-select
              v-model="configForm.poster_crop_mode"
              :disabled="!configForm.poster_crop_enabled"
              placeholder="选择海报裁剪锚点"
              style="width: 100%"
            >
              <el-option
                v-for="mode in AV_POSTER_CROP_MODE_OPTIONS"
                :key="mode"
                :label="mode"
                :value="mode"
              />
            </el-select>
          </el-form-item>
        </el-form>
        <Toolbar dense>
          <template #actions>
            <el-button type="primary" :loading="configSaving" @click="saveConfig">保存 AV 配置</el-button>
          </template>
        </Toolbar>
      </SectionCard>

      <div class="result-grid">
        <SectionCard class="candidate-panel">
          <template #title>候选列表</template>
          <template #description>默认不走缓存，会先按标题自动推荐站点，也可以手动切换站点后重新预览。</template>
          <div v-loading="previewLoading" class="candidate-list-shell">
            <EmptyState
              v-if="!candidates.length"
              title="暂无候选数据"
              description="先查询预览，再从候选中选择一个结果。"
            />
            <div v-else class="candidate-list">
              <div
                v-for="(item, index) in candidates"
                :key="item.external_id || String(index)"
                class="candidate-item"
                :class="{ active: index === selectedIndex }"
                role="button"
                tabindex="0"
                :aria-pressed="index === selectedIndex"
                @click="chooseCandidate(item, index)"
                @keydown.enter.prevent="chooseCandidate(item, index)"
                @keydown.space.prevent="chooseCandidate(item, index)"
              >
                <div class="candidate-heading">
                  <div class="candidate-title">{{ toText(item.title) }}</div>
                  <el-tag
                    v-if="index === selectedIndex"
                    class="candidate-selected"
                    size="small"
                    type="success"
                    effect="plain"
                    role="status"
                  >已选中</el-tag>
                </div>
                <div class="candidate-subtitle">{{ toText(item.av_code) }}　{{ item.metadata?.match_reason }}</div>
                <el-tag v-if="item.metadata?.scrape_trace?.review_reason" type="warning">{{ item.metadata.scrape_trace.review_reason }}</el-tag>
                <small v-if="item.metadata?.selection_reason">{{ item.metadata.category }} · {{ item.metadata.content_id }} · {{ item.metadata.selection_reason }}</small>
                <div class="candidate-meta">
                  <span>站点：{{ toText(item.scrape_source) }}</span>
                  <span>日期：{{ toText(item.release_date) }}</span>
                  <el-tag
                    v-if="candidateMatchSource(item)"
                    size="small"
                    :type="candidateMatchSource(item) === 'oshash' ? 'success' : 'info'"
                  >
                    {{ matchSourceLabel(candidateMatchSource(item)) }}
                  </el-tag>
                </div>
                <div class="candidate-overview">{{ toText(item.overview) }}</div>
              </div>
            </div>
          </div>
        </SectionCard>

        <SectionCard class="detail-panel">
          <template #title>候选详情</template>
          <template #description>检查海报、番号与原始 metadata 再决定是否写入视频。</template>
          <EmptyState
            v-if="!selectedCandidate"
            title="请先选择候选数据"
            description="从左侧候选列表选择一个结果后，这里会显示完整详情。"
          />
          <div v-else class="detail-wrap">
            <div class="detail-head">
              <img
                v-if="previewPoster"
                :src="previewPoster"
                :alt="'海报：' + toText(selectedCandidate.title, '未命名')"
                class="poster"
              />
              <div class="detail-head-info">
                <h3>{{ toText(selectedCandidate.title) }}</h3>
                <p class="origin-name">站点：{{ toText(selectedCandidate.scrape_source) }}</p>
                <div class="tag-line">
                  <el-tag size="small">{{ toText(selectedCandidate.external_id) }}</el-tag>
                  <el-tag size="small" type="warning">番号：{{ toText(selectedCandidate.av_code) }}</el-tag>
                </div>
              </div>
            </div>
            <p class="detail-overview">{{ toText(selectedCandidate.overview) }}</p>
            <el-collapse>
              <el-collapse-item v-if="selectedCandidate?.metadata?.scrape_trace?.site_queries" title="实际检索词" name="search-queries">
                <p v-for="(terms, site) in selectedCandidate.metadata.scrape_trace.site_queries" :key="site">{{ site }}　{{ terms.join('、') }}</p>
              </el-collapse-item>
              <el-collapse-item title="查看原始 metadata JSON" name="metadata-json">
                <pre class="json-box">{{ prettyMetadata }}</pre>
              </el-collapse-item>
            </el-collapse>
          </div>
        </SectionCard>

        <SectionCard class="save-panel">
          <template #title>覆盖保存</template>
          <template #description>把确认后的 metadata 写入当前视频。</template>
          <el-form label-width="90px">
            <el-form-item label="AVID"><el-input v-model="edit.external_id" :disabled="saveLoading" /></el-form-item>
            <el-form-item label="标题"><el-input v-model="edit.title" :disabled="saveLoading" /></el-form-item>
            <el-form-item label="简介"><el-input v-model="edit.overview" type="textarea" :rows="3" :disabled="saveLoading" /></el-form-item>
            <el-form-item label="海报 URL"><el-input v-model="edit.poster_url" :disabled="saveLoading" /></el-form-item>
            <el-form-item label="发布日期"><el-input v-model="edit.release_date" :disabled="saveLoading" /></el-form-item>
          </el-form>
          <Toolbar dense>
            <template #actions>
              <el-button type="primary" :loading="saveLoading" @click="doSave">保存到 AV</el-button>
            </template>
          </Toolbar>
        </SectionCard>
      </div>
    </div>
  </Layout>
</template>

<style scoped>
.av-manual-scrape-page {
  display: grid;
  gap: var(--space-5);
}

.av-manual-scrape-page :deep(.el-switch) {
  min-height: var(--control-height);
}

.bypass-cache-item :deep(.el-switch) {
  flex: 0 0 auto;
  max-width: 100%;
  white-space: nowrap;
}

.av-filter-toolbar :deep(.admin-toolbar__filters) {
  flex: 1 1 100%;
  width: 100%;
}

.av-filter-form {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1.5fr) repeat(2, minmax(0, 1.2fr)) max-content;
  gap: var(--space-2);
  width: 100%;
}

.av-filter-form :deep(.el-form-item) {
  min-width: 0;
  margin: 0;
}

.av-filter-form :deep(.el-form-item__content) {
  min-width: 0;
}

.av-filter-form :deep(.el-input),
.av-filter-form :deep(.el-select) {
  width: 100%;
}

.result-grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  gap: var(--space-4);
  align-items: start;
}

.candidate-panel {
  grid-row: span 2;
}

.source-summary {
  display: inline-flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  padding: var(--space-2) var(--space-3);
  border: 1px solid var(--line-soft);
  border-radius: var(--radius-md);
  background: var(--bg-surface-muted);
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

.candidate-item:hover {
  border-color: var(--ink);
  box-shadow: var(--shadow-xs);
}

.candidate-item.active {
  border-color: var(--ink);
  box-shadow: inset 3px 0 0 var(--ink), var(--shadow-xs);
}

.candidate-item:focus-visible {
  outline: 2px solid var(--line-focus);
  outline-offset: 2px;
}

.candidate-heading {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-2);
}

.candidate-selected {
  flex: 0 0 auto;
  font-weight: 600;
}

.candidate-title {
  font-size: 15px;
  font-weight: 600;
  color: var(--text-primary);
}

.candidate-subtitle,
.candidate-meta,
.candidate-overview,
.origin-name,
.detail-overview {
  color: var(--text-secondary);
}

.candidate-meta {
  display: flex;
  gap: var(--space-2);
  margin-top: 8px;
  font-size: 12px;
  flex-wrap: wrap;
}

.candidate-overview {
  margin-top: 10px;
  font-size: 13px;
  line-height: 1.6;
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
  width: 180px;
  max-width: 40vw;
  aspect-ratio: 2 / 3;
  object-fit: cover;
  border-radius: var(--radius-lg);
  background: var(--line-soft);
}

.detail-head-info h3 {
  margin: 0;
  color: var(--text-primary);
}

.origin-name {
  margin: 6px 0;
}

.tag-line {
  display: flex;
  gap: var(--space-2);
  flex-wrap: wrap;
}

.detail-overview {
  margin: 0;
  line-height: 1.7;
}

.json-box {
  margin: 0;
  padding: 16px;
  background: var(--bg-inverse);
  color: var(--text-on-inverse);
  border-radius: var(--radius-md);
  font-size: 12px;
  line-height: 1.6;
  overflow: auto;
}

@media (max-width: 63.9375rem) {
  .av-manual-scrape-page :deep(.el-switch) {
    min-height: 44px;
  }
}

@media (max-width: 63.9375rem) {
  .av-filter-form {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 900px) {
  .result-grid {
    grid-template-columns: minmax(0, 1fr);
  }

  .candidate-panel {
    grid-row: auto;
  }

  .detail-head {
    flex-direction: column;
  }
}

@media (max-width: 768px) {
  .av-filter-form {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
