
<script setup>
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { ArrowDown, ArrowUp, Search, Setting } from '@element-plus/icons-vue'
import { useRoute } from 'vue-router'
import AVNetworkSettings from '../components/AVNetworkSettings.vue'
import request from '../api/request'
import Layout from '../components/Layout.vue'
import EmptyState from '../components/base/EmptyState.vue'
import SectionCard from '../components/base/SectionCard.vue'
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
  enableJapaneseSource,
  buildAVManualScrapeConfirmPayload,
  buildAVManualScrapePreviewPayload,
  buildAVScrapeConfigPayload,
  usesAVProfile,
  cloudWesternSources,
  buildAVSelectionPayload
} from './avManualScrape.helpers'

const route = useRoute()
const configVisible = ref(false)
const optionsVisible = ref(false)
const manualEntry = ref(false)
const previewState = ref('idle')
const videoInput = ref(null)
const categoryNames = { fc2: 'FC2', japanese: '日系', western: '欧美' }
const cropLabels = { portrait_center: '居中裁剪', portrait_left: '靠左裁剪', portrait_right: '靠右裁剪' }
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

const canPreview = computed(() => Boolean(form.title.trim() || form.video_id.trim()))
const selectedCandidate = computed(() => {
  if (selectedIndex.value < 0 || selectedIndex.value >= candidates.value.length) {
    return null
  }
  return candidates.value[selectedIndex.value]
})

const prettyMetadata = computed(() => JSON.stringify(selectedCandidate.value?.metadata || {}, null, 2))

onMounted(async () => {
  applyAVManualScrapeRouteQuery(form, edit, route.query)
  manualEntry.value = !!edit.external_id
  await loadConfig()
})

const target = ref(null)
const previewSources = computed(() => cloudWesternSources(target.value, form.site_category,
  enabledSources.value.length ? enabledSources.value : AV_SITE_OPTIONS))
const useStashDB = computed(() => previewSources.value.includes('stashdb'))
watch(useStashDB, enabled => {
  if (!enabled && form.site_source === 'stashdb') form.site_source = ''
})
const targetLoading = ref(false)
const targetError = ref('')
const profileCode = ref('')
const saveReview = ref(null)
const choice = ref('')
const shared = computed(() => usesAVProfile(target.value?.video, target.value?.profile))
const needsChoice = computed(() => !saveReview.value?.profile.revision && !!saveReview.value?.matches?.length)
const profileEndpoint = computed(() => '/admin/av-scrape/profiles/' + form.video_id.trim())
const canSave = computed(() => !!target.value && !targetLoading.value && !previewLoading.value &&
  (shared.value ? !!profileCode.value.trim() : !!edit.external_id.trim()))

watch(() => form.video_id.trim(), async (id, previous, cleanup) => {
  // 可以先查候选再指定视频，但切换已选视频时不能沿用上一个视频的候选。
  if (previous && target.value) {
    candidates.value = []
    selectedIndex.value = -1
    manualEntry.value = false
    previewState.value = 'idle'
    syncEditFromCandidate(null)
    form.title = ''
    form.site_category = ''
    form.site_source = ''
  }
  target.value = null
  targetError.value = ''
  saveReview.value = null
  targetLoading.value = false
  if (!id) return
  if (!/^[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}$/i.test(id)) {
    targetError.value = '请填写完整的视频 ID'
    return
  }
  const controller = new AbortController()
  const { signal } = controller
  cleanup(() => controller.abort())
  targetLoading.value = true
  try {
    const video = await getAdminVideoDetail(id, signal)
    if (signal.aborted) return
    if (video.type !== 'av') throw new Error('请选择 AV 类型的视频')
    if (video.status === 'cloud_pending') throw new Error('请先关联 115 播放源')
    const data = video.status === 'ready' ? await request.get(profileEndpoint.value, { signal }) : null
    if (signal.aborted) return
    target.value = { video, ...data }
    if (shared.value && !selectedCandidate.value && (!form.title || form.title === route.query.title)) {
      form.title = useStashDB.value ? '' : data.original_code || data.code || form.title || video.title
    }
    if (!selectedCandidate.value && video.status === 'av_scrape_pending') loadPendingPreviewFromVideo(video)
  } catch (error) {
    if (!signal.aborted) targetError.value = extractErrorMessage(error, '读取目标视频失败')
  } finally {
    if (!signal.aborted) targetLoading.value = false
  }
})

watch([target, selectedCandidate], ([data, item]) => {
  profileCode.value = item?.av_code || data?.original_code || data?.code || ''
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

function loadPendingPreviewFromVideo(video) {
  const metadata = video.metadata || {}
  if (!Array.isArray(metadata.scrape_preview)) return
  if (!form.title) form.title = video.title || ''
  if (!form.site_category) form.site_category = metadata.site_category || ''
  candidates.value = metadata.scrape_preview
  if (candidates.value.length) {
    manualEntry.value = false
    selectedIndex.value = 0
    syncEditFromCandidate(candidates.value[0])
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
    oshash: '原文件指纹命中',
    stashid: '指定 StashID',
    'keyword:stashdb': '关键词候选，需核对',
    'keyword:scenes': '场景关键字',
    'keyword:movies': '影片关键字',
    manual_retry: '手动重搜'
  }
  return map[normalized] || (normalized || '-')
}

function chooseCandidate(item, index) {
  if (saveLoading.value) return
  form.site_source = item?.scrape_source || form.site_source
  if (selectedIndex.value === index) return
  selectedIndex.value = index
  syncEditFromCandidate(item)
}

async function doPreview() {
  if (!canPreview.value || targetLoading.value || previewLoading.value || saveLoading.value) return
  previewLoading.value = true
  recommendedSource.value = ''
  usedSource.value = ''
  if (selectedCandidate.value) syncEditFromCandidate(null)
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
      previewState.value = 'empty'
      if (manualEntry.value) ElMessage.warning('未找到匹配的影片，已保留手动填写的资料')
      return
    }
    manualEntry.value = false
    selectedIndex.value = 0
    syncEditFromCandidate(candidates.value[0])
  } catch (error) {
    previewState.value = 'error'
    candidates.value = []
    selectedIndex.value = -1
    ElMessage.error(extractErrorMessage(error, '查询 AV 刮削预览失败'))
  } finally {
    previewLoading.value = false
  }
}

async function doSave() {
  if (!canSave.value || saveLoading.value) return
  saveLoading.value = true
  try {
    if (shared.value) {
      if (selectedCandidate.value && !selectedCandidate.value.selection_key) {
        throw new Error('请重新查询预览，再保存到 AV 资料')
      }
      const data = await request.get(profileEndpoint.value, { params: { code: profileCode.value } })
      if (!data.code) throw new Error('请填写唯一有效的发行番号')
      if (data.profile.revision && data.profile.code !== data.code) {
        throw new Error('当前视频已关联 ' + data.profile.code + '，请先核对发行番号')
      }
      choice.value = ''
      saveReview.value = data
      return
    }
    await avScrapeConfirm(buildAVManualScrapeConfirmPayload(form, edit))
    ElMessage.success('AV 刮削结果已保存')
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '保存 AV 刮削结果失败'))
  } finally {
    saveLoading.value = false
  }
}

async function confirmProfile() {
  if (saveLoading.value || !saveReview.value || (needsChoice.value && !choice.value)) return
  saveLoading.value = true
  try {
    const body = buildAVSelectionPayload(saveReview.value, choice.value, selectedCandidate.value, edit)
    const result = await request.post(profileEndpoint.value, body, { timeout: 90000 })
    if (result.warning) ElMessage.warning('AV 资料已保存，' + result.warning)
    else ElMessage.success('已保存到视频管理的 AV 资料')
    saveReview.value = null
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '保存 AV 资料失败'))
    saveReview.value = null
  } finally {
    saveLoading.value = false
  }
}
</script>

<template>
  <Layout>
    <template #header-actions>
      <el-button class="config-trigger" :icon="Setting" aria-label="刮削配置" title="刮削配置" @click="configVisible = true">刮削配置</el-button>
    </template>

    <div class="page-shell av-manual-scrape-page" data-density="form">
      <div class="lookup-workspace">
        <SectionCard class="lookup-source">
          <template #title><span class="step">1</span>查询影片</template>
          <template #description>填写任意一项即可预览。只填视频 ID 时，会自动读取视频标题或文件名。</template>
          <el-form class="av-filter-form" label-position="top" :disabled="previewLoading || saveLoading" @submit.prevent>
            <div class="query-row">
              <el-form-item :label="useStashDB ? '标题、文件名或 StashID' : '标题、文件名或番号'">
                <el-input v-model="form.title" @input="filename = ''" :placeholder="useStashDB ? '留空按原文件识别' : '例如 ABC-001'" clearable @keyup.enter="doPreview">
                  <template v-if="!useStashDB" #append><el-button :disabled="previewLoading || saveLoading || !form.title.trim()" @click="recognize">识别番号</el-button></template>
                </el-input>
              </el-form-item>
              <el-form-item label="视频 ID（保存时必填）">
                <el-input ref="videoInput" v-model="form.video_id" placeholder="输入目标视频 ID" clearable @keyup.enter="doPreview" />
              </el-form-item>
              <el-button type="primary" :icon="Search" :loading="previewLoading" :disabled="targetLoading || saveLoading || !canPreview" @click="doPreview">查询预览</el-button>
            </div>
            <p v-if="targetLoading" class="hint" role="status">正在读取目标视频…</p>
            <p v-else-if="targetError" class="review-note" role="alert">{{ targetError }}</p>
            <p v-else-if="target" class="hint">目标视频 · {{ target.video.title }} · {{ shared ? '保存到 AV 资料' : '覆盖视频刮削资料' }}</p>
            <p v-if="useStashDB" class="hint">留空时先查 115 原文件指纹，未命中再查文件名。也可输入片名、演员或 StashDB 场景链接。保存前请核对片商与日期。</p>
            <details v-if="filename" class="hint">
              <summary>查看原始输入<span v-if="bindingKey"> · 关联键 {{ bindingKey }}</span></summary>
              {{ filename }}
            </details>
            <div class="options-bar">
              <el-button text :icon="optionsVisible ? ArrowUp : ArrowDown" :aria-expanded="optionsVisible"
                aria-controls="av-options" @click="optionsVisible = !optionsVisible">查询选项</el-button>
              <span v-if="!optionsVisible" class="hint">
                {{ categoryNames[form.site_category] || '自动分类' }} · {{ form.site_source || '自动选站' }} · {{ form.bypass_cache ? '始终重抓' : '允许缓存' }}
              </span>
            </div>
            <div v-show="optionsVisible" id="av-options" class="query-options">
              <el-form-item label="站点分类">
                <el-select v-model="form.site_category" clearable placeholder="按标题自动判断">
                  <el-option label="自动判断" value="" />
                  <el-option v-for="(label, key) in categoryNames" :key="key" :label="label" :value="key" />
                </el-select>
              </el-form-item>
              <el-form-item label="目标站点">
                <el-select v-model="form.site_source" clearable filterable placeholder="使用自动推荐">
                  <el-option label="使用自动推荐" value="" />
                  <el-option v-for="site in previewSources" :key="site" :label="site" :value="site" />
                </el-select>
              </el-form-item>
              <el-form-item class="bypass-cache-item" label="绕过缓存">
                <el-switch v-model="form.bypass_cache" active-text="始终重抓" inactive-text="允许缓存" />
              </el-form-item>
            </div>
          </el-form>
        </SectionCard>

        <SectionCard v-if="previewLoading || (!candidates.length && !manualEntry)">
          <div role="status">
            <EmptyState v-if="previewLoading" :icon="Search" title="正在查询候选" description="正在获取站点资料，请稍候。" />
            <EmptyState
              v-else
              :icon="Search"
              :title="previewState === 'error' ? '查询失败' : previewState === 'empty' ? '未找到匹配的影片' : '等待查询'"
              :description="previewState === 'idle' ? '查询后，选择匹配的候选，核对资料后再保存到视频。' : '请检查标题或番号，也可以在查询选项中更换站点后重试。'"
            >
              <template #action>
                <el-button text @click="manualEntry = true">手动填写资料</el-button>
              </template>
            </EmptyState>
          </div>
        </SectionCard>

        <div v-else class="result-grid">
          <SectionCard v-if="selectedCandidate" class="candidate-panel">
            <template #title><span class="step">2</span>选择候选 <span class="hint">（{{ candidates.length }}）</span></template>
            <template #description>已选中第 {{ selectedIndex + 1 }} 项。切换候选会替换正在编辑的资料。</template>
            <div v-if="recommendedSource || usedSource" class="source-summary hint" role="status">
              <span v-if="recommendedSource">推荐站点 {{ recommendedSource }}</span>
              <span v-if="usedSource">实际使用 {{ usedSource }}</span>
            </div>
            <div class="candidate-list">
              <div
                v-for="(item, index) in candidates"
                :key="index + '-' + item.external_id"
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
                  <strong :title="item.title">{{ toText(item.title, '未命名影片') }}</strong>
                  <el-tag v-if="index === selectedIndex" class="candidate-selected" size="small" type="success" effect="plain" role="status">已选中</el-tag>
                </div>
                <div class="candidate-meta">
                  <span>{{ toText(item.av_code, item.external_id) }}</span>
                  <span>{{ item.scrape_source }}</span>
                  <span v-if="item.metadata?.studio">{{ item.metadata.studio }}</span>
                  <span>{{ item.release_date }}</span>
                  <span v-if="useStashDB && item.actors?.length">{{ item.actors.join('、') }}</span>
                  <span v-if="candidateMatchSource(item)">{{ matchSourceLabel(candidateMatchSource(item)) }}</span>
                </div>
                <p v-if="item.metadata?.match_reason || item.overview" class="hint">{{ item.metadata?.match_reason || item.overview }}</p>
                <p v-if="item.metadata?.selection_reason" class="hint">
                  {{ [item.metadata.category, item.metadata.content_id, item.metadata.selection_reason].filter(Boolean).join(' · ') }}
                </p>
                <p v-if="item.metadata?.scrape_trace?.review_reason" class="review-note">需人工核对</p>
              </div>
            </div>
          </SectionCard>

          <SectionCard class="save-panel" :class="{ 'manual-entry': !selectedCandidate }">
            <template #title><span class="step">{{ selectedCandidate ? 3 : 2 }}</span>{{ selectedCandidate ? '核对并保存' : '手动填写资料' }}</template>
            <template #description>{{ shared ? '与视频编辑共用 AV 资料。保留基本信息、播放来源、已有封面、手填和锁定字段。' : '保存会覆盖目标视频的刮削资料，请先核对视频 ID 和影片信息。' }}</template>
            <div v-if="selectedCandidate" class="detail-head">
              <img v-if="previewPoster" :src="previewPoster" :alt="'海报：' + toText(selectedCandidate.title, '未命名')" class="poster" />
              <div>
                <strong>{{ toText(selectedCandidate.title, '未命名影片') }}</strong>
                <p class="hint">站点：{{ toText(selectedCandidate.scrape_source) }}</p>
                <p class="hint">番号：{{ toText(selectedCandidate.av_code) }}</p>
              </div>
            </div>
            <p v-if="selectedCandidate?.metadata?.scrape_trace?.review_reason" class="review-note">
              请核对：{{ selectedCandidate.metadata.scrape_trace.review_reason }}
            </p>
            <el-form class="edit-form" label-position="top" :disabled="saveLoading" @submit.prevent>
              <el-form-item v-if="shared" :label="useStashDB ? '发行标识（自动填入）' : '发行番号（必填）'"><el-input v-model="profileCode" placeholder="例如 SONE-573" /></el-form-item>
              <el-form-item v-else label="AVID（必填）"><el-input v-model="edit.external_id" placeholder="影片在来源站点的 ID" /></el-form-item>
              <el-form-item label="发布日期"><el-input v-model="edit.release_date" placeholder="年-月-日" /></el-form-item>
              <el-form-item class="wide" label="标题"><el-input v-model="edit.title" type="textarea" :autosize="{ minRows: 1, maxRows: 5 }" /></el-form-item>
              <el-form-item class="wide" label="简介"><el-input v-model="edit.overview" type="textarea" :autosize="{ minRows: 3, maxRows: 8 }" /></el-form-item>
              <el-form-item v-if="!shared" class="wide" label="海报地址"><el-input v-model="edit.poster_url" placeholder="海报 URL" /></el-form-item>
            </el-form>
            <el-collapse v-if="selectedCandidate">
              <el-collapse-item v-if="selectedCandidate.metadata?.scrape_trace?.site_queries" title="实际检索词" name="search-queries">
                <p v-for="(terms, site) in selectedCandidate.metadata.scrape_trace.site_queries" :key="site">{{ site }}　{{ terms.join('、') }}</p>
              </el-collapse-item>
              <el-collapse-item title="原始资料（JSON）" name="metadata-json">
                <pre class="json-box">{{ prettyMetadata }}</pre>
              </el-collapse-item>
            </el-collapse>
            <div class="save-actions">
              <span v-if="form.video_id.trim()" class="hint">目标视频 ID：{{ form.video_id }}</span>
              <el-button v-else link @click="videoInput.focus()">请先填写视频 ID</el-button>
              <el-button type="primary" :loading="saveLoading" :disabled="!canSave" @click="doSave">{{ shared ? '保存到 AV 资料' : '确认覆盖保存' }}</el-button>
            </div>
          </SectionCard>
        </div>
      </div>
    </div>

    <el-dialog :model-value="!!saveReview" title="确认保存 AV 资料" width="min(520px, 94vw)"
      append-to-body :close-on-click-modal="false" :show-close="!saveLoading"
      :close-on-press-escape="!saveLoading" @close="saveReview = null">
      <div v-if="saveReview" class="profile-review">
        <strong>{{ target.video.title }} · {{ saveReview.original_code || saveReview.code }}</strong>
        <p v-if="saveReview.profile.revision">更新当前发行，影响 {{ saveReview.profile.versions?.length || 1 }} 个关联版本。</p>
        <template v-else-if="needsChoice">
          <p>已找到同号发行。关联已有发行会同步更新其全部版本，请核对后选择。</p>
          <el-radio-group v-model="choice" :disabled="saveLoading">
            <el-radio v-for="item in saveReview.matches" :key="item.id" :value="item.id">
              {{ [item.fields?.title || '待补资料', item.fields?.studio, item.fields?.release_date, item.id.slice(0,8)].filter(Boolean).join(' · ') }}
            </el-radio>
            <el-radio value="new">新建独立发行</el-radio>
          </el-radio-group>
        </template>
        <p v-else>将新建发行并关联当前视频。</p>
        <p>保存候选中的非空字段，保留手填和锁定值。基本信息及播放来源保持不变。</p>
      </div>
      <template #footer>
        <el-button :disabled="saveLoading" @click="saveReview = null">取消</el-button>
        <el-button type="primary" :loading="saveLoading" :disabled="needsChoice && !choice" @click="confirmProfile">确认保存</el-button>
      </template>
    </el-dialog>

    <el-drawer v-model="configVisible" title="AV 刮削配置" size="min(600px, 100vw)" append-to-body>
      <el-form v-loading="configLoading" class="config-form" data-density="form" label-position="top" @submit.prevent>
        <p class="hint">自动刮削和手动刮削共用这些设置。修改网络后，请先保存配置再检测。</p>
        <el-tabs>
          <el-tab-pane label="站点与会话">
            <AVNetworkSettings :network="network" :sites="configForm.enabled_sites.length ? configForm.enabled_sites : AV_SITE_OPTIONS" />
          </el-tab-pane>
          <el-tab-pane label="优先级与海报">
            <el-form-item label="启用站点">
              <el-select v-model="configForm.enabled_sites" multiple filterable clearable placeholder="选择参与刮削的站点">
                <el-option v-for="site in AV_SITE_OPTIONS" :key="site" :label="site" :value="site" />
              </el-select>
            </el-form-item>
            <p class="hint">分类顺序仅查询列出的已启用站点，用英文逗号分隔。</p>
            <el-form-item label="FC2 默认顺序">
              <el-input v-model="configForm.fc2_order" placeholder="fc2cmadb, fc2, javdb" />
            </el-form-item>
            <el-form-item label="欧美默认顺序">
              <el-input v-model="configForm.western_order" placeholder="theporndb, javdb" />
            </el-form-item>
            <el-form-item label="日系默认顺序">
              <el-input v-model="configForm.japanese_order" placeholder="javstash, javdb, jav321, r18dev" />
              <small>启用并加入日系顺序</small>
              <el-button v-for="item in ['javstash', 'r18dev', 'avwiki', 'xcity']" :key="item" link type="primary"
                @click="enableJapaneseSource(configForm, item)">{{ item === 'javstash' ? 'JAVStash' : item === 'r18dev' ? 'R18.dev' : item }}</el-button>
            </el-form-item>
            <el-form-item label="海报裁剪">
              <el-switch v-model="configForm.poster_crop_enabled" active-text="启用裁剪" inactive-text="仅保留原图" />
            </el-form-item>
            <el-form-item label="裁剪模式">
              <el-select v-model="configForm.poster_crop_mode" :disabled="!configForm.poster_crop_enabled">
                <el-option v-for="mode in AV_POSTER_CROP_MODE_OPTIONS" :key="mode" :label="cropLabels[mode]" :value="mode" />
              </el-select>
            </el-form-item>
          </el-tab-pane>
        </el-tabs>
      </el-form>
      <template #footer>
        <div data-density="form">
          <el-button @click="configVisible = false">关闭</el-button>
          <el-button type="primary" :loading="configSaving" :disabled="configLoading" @click="saveConfig">保存配置</el-button>
        </div>
      </template>
    </el-drawer>
  </Layout>
</template>

<style scoped>
.profile-review,
.profile-review :deep(.el-radio-group) {
  display: grid;
  gap: var(--space-3);
  overflow-wrap: anywhere;
}

.profile-review :deep(.el-radio) {
  white-space: normal;
  height: auto;
  line-height: 1.6;
}

.av-manual-scrape-page,
.config-form {
  overflow-wrap: anywhere;
  container-type: inline-size;
}

.av-manual-scrape-page {
  grid-template-columns: minmax(0, 1fr);
}

.av-manual-scrape-page :deep(.el-switch) {
  min-height: var(--control-height);
}

.bypass-cache-item :deep(.el-switch) {
  flex: 0 0 auto;
  max-width: 100%;
  white-space: nowrap;
}

.step {
  display: inline-grid;
  width: 24px;
  height: 24px;
  margin-right: var(--space-2);
  place-items: center;
  border-radius: var(--radius-full);
  background: var(--selection-bg);
  color: var(--primary-text);
  font-size: var(--text-small);
  vertical-align: middle;
}

.hint,
.config-form :deep(small),
.candidate-meta {
  color: var(--text-secondary);
  font-size: var(--text-small);
  font-weight: 400;
  line-height: 1.6;
}

p {
  margin: 0;
}

.query-row,
.query-options,
.edit-form,
.result-grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  gap: var(--space-4);
  align-items: start;
}

.query-row {
  grid-template-columns: minmax(0, 1.4fr) minmax(0, 1fr) auto;
  align-items: end;
}

.query-options {
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) max-content;
  padding-top: var(--space-3);
}

.av-manual-scrape-page :deep(.el-form-item) {
  min-width: 0;
  margin: 0;
}

.av-manual-scrape-page :deep(.el-form-item__content),
.config-form :deep(.el-form-item__content) {
  min-width: 0;
}

.options-bar,
.source-summary,
.candidate-meta,
.save-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1) var(--space-3);
}

.options-bar,
.query-row + .hint {
  margin-top: var(--space-3);
}

.options-bar .el-button {
  padding-inline: var(--space-2);
  margin-left: calc(-1 * var(--space-2));
}

summary {
  cursor: pointer;
}

.source-summary {
  margin-bottom: var(--space-3);
}

.candidate-list {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-3);
  max-height: min(68vh, 48rem);
  overflow-y: auto;
  padding: 4px;
}

.candidate-item {
  padding: var(--space-4);
  border: 1px solid var(--line-soft);
  border-radius: var(--radius-md);
  cursor: pointer;
  line-height: 1.6;
  transition: border-color 0.16s ease, box-shadow 0.16s ease;
}

.candidate-item:hover {
  border-color: var(--ink);
  box-shadow: var(--shadow-xs);
}

.candidate-item.active {
  border-color: var(--line-focus);
  background: var(--selection-bg);
  box-shadow: inset 3px 0 0 var(--line-focus);
}

.candidate-item:focus-visible {
  outline: 2px solid var(--line-focus);
  outline-offset: 2px;
}

.candidate-heading,
.detail-head {
  display: flex;
  align-items: flex-start;
  gap: var(--space-3);
}

.candidate-heading {
  justify-content: space-between;
}

.candidate-heading strong,
.candidate-item p,
.detail-head strong {
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  overflow: hidden;
}

.candidate-selected {
  flex: none;
  font-weight: 600;
}

.candidate-meta,
.candidate-item p,
.detail-head p {
  margin-top: var(--space-1);
}

.review-note {
  color: var(--warning-600);
  font-size: var(--text-small);
}

.manual-entry,
.wide {
  grid-column: 1 / -1;
}

.save-panel :deep(.section-card__body),
.config-form :deep(.el-tab-pane) {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
}

.detail-head {
  line-height: 1.6;
}

.poster {
  flex: none;
  width: min(30%, 112px);
  max-height: 168px;
  object-fit: contain;
  border-radius: var(--radius-sm);
  background: var(--bg-surface-muted);
}

.json-box {
  margin: 0;
  padding: var(--space-3);
  background: var(--bg-inverse);
  color: var(--text-on-inverse);
  border-radius: var(--radius-sm);
  font-size: var(--text-caption);
  line-height: 1.6;
  white-space: pre-wrap;
  max-height: 20rem;
  overflow-y: auto;
}

.save-actions {
  justify-content: space-between;
  gap: var(--space-3);
}

.save-actions .el-button {
  margin-left: 0;
}

.config-form :deep(.el-form-item) {
  margin: 0;
}

.config-form :deep(.el-form-item__content) {
  gap: var(--space-2);
}

.config-form :deep(.el-button + .el-button) {
  margin-left: 0;
}

@media (max-width: 63.9375rem) {
  .av-manual-scrape-page :deep(.el-switch) {
    min-height: 44px;
  }
}

@media (max-width: 900px) {
  .result-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (max-width: 359px) {
  .config-trigger :deep(span) {
    display: none;
  }
}

@container (max-width: 840px) {
  .result-grid {
    grid-template-columns: minmax(0, 1fr);
  }

  .candidate-list {
    max-height: clamp(14rem, 42vh, 28rem);
  }
}

@container (max-width: 660px) {
  .query-row,
  .query-options {
    grid-template-columns: minmax(0, 1fr);
  }

  .av-manual-scrape-page :deep(.section-card) {
    padding: var(--space-4);
  }
}

@container (max-width: 440px) {
  .edit-form {
    grid-template-columns: minmax(0, 1fr);
  }

  .save-actions .el-button--primary {
    width: 100%;
  }

  .candidate-item {
    padding: var(--space-3);
  }
}

.lookup-workspace { display:grid; align-items:start; gap:var(--space-4); grid-template-columns:minmax(0,1fr); }
.lookup-workspace > *, .lookup-workspace .result-grid > * { min-width:0; }
.lookup-workspace .result-grid { display:contents; }
@media(min-width:64rem) {
  .lookup-workspace { grid-template-columns:minmax(320px,39%) minmax(0,1fr); grid-template-rows:auto 1fr; }
  .lookup-source .query-row, .lookup-source .query-options { grid-template-columns:minmax(0,1fr); }
  .lookup-workspace .candidate-panel { grid-column:1; grid-row:2; }
  .lookup-workspace .save-panel { grid-column:2; grid-row:1/3; }
}
</style>
