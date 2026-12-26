<script setup>
import { ref, computed, onMounted, onBeforeUnmount } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import request from '../api/request'
import AVActorPanel from './AVActorPanel.vue'
import { candidateDraft, candidateImages, reviewChoices } from './avScrapeReview'
import { avMediaOptions, avSortedImages } from './avProfileMedia'
import AVJobs from './AVJobs.vue'
import { AV_SITE_OPTIONS } from '../views/avManualScrape.helpers'
const props = defineProps({ id: String, saving: Boolean, basicDirty: Boolean, reviewOnly: Boolean })
const emit = defineEmits(['actors-updated', 'actor-updating', 'manual-scrape', 'recapture'])
const actorUpdating = ref(false)
const translating = ref('')
const endpoint = '/admin/av-scrape/profiles/' + props.id
const data = ref({}),
  draft = ref({}),
  code = ref(''),
  busy = ref(false),
  photos = ref({})
const labels = {
  title: '标题',
  overview: '简介',
  actors: '演员',
  tags: '标签',
  studio: '片商',
  publisher: '发行商',
  directors: '导演',
  runtime: '时长（分钟）',
  rating: '评分及量表',
  distribution_date: '上架日期',
  series: '系列',
  release_date: '发行日期',
  poster_url: '海报来源',
}
const sourceLabels = {
  ...labels, confirmed_date: '已确认日期', conflict: '冲突详情', queries: '检索词', match_reason: '匹配依据', category: '类别', selection_reason: '选择理由',
  external_id: '站点标识', content_id: '内容标识', code: '番号', thumb_url: '封面来源', extrafanart: '剧照', trailer_url: '预告片',
}
const sections = { actors: '演员关联', fields: '字段与来源', images: '封面与剧照', trailers: '预告片', history: '来源历史' }
const activeTab = ref(props.reviewOnly ? 'history' : 'actors')
function review(choice) {
  draft.value = candidateDraft(draft.value, choice, Object.keys(labels))
  activeTab.value = 'fields'
  ElMessage.success('已填入可修改字段，请核对后保存。锁定值和手填值保持不变')
}
const current = computed(() => data.value.profile || {})
const bound = computed(() => !!current.value.revision)
const jobs = ref(null)
const mediaOptions = computed(() => avMediaOptions([...latest.value, ...candidateImages(current.value.history)]))
const cachedImages = computed(() => avSortedImages(current.value.artwork))
const cachedTrailers = computed(() => (current.value.artwork || []).filter((art) => art.kind === 'trailer'))
const images = computed(() => cachedImages.value.map((art) => photos.value[art.id]).filter(Boolean))
const mediaKinds = { still: '剧照', cover: '横版封面', poster: '海报' }
const playingTrailer = ref('')
const latest = computed(() => {
  const m = new Map()
  for (const h of current.value.history || []) if (h.result === '成功' && !m.has(h.site)) m.set(h.site, h)
  return [...m.values()]
})
function clearPhotos() {
  Object.values(photos.value).forEach((url) => URL.revokeObjectURL(url))
  playingTrailer.value = ''
  photos.value = {}
}
async function previewTrailer(id) {
  const seq = requestNumber
  playingTrailer.value = id
  if (photos.value[id]) return
  try {
    const blob = await request.get('/videos/' + props.id + '/av-images/' + id, { responseType: 'blob', timeout: 90000 })
    if (seq === requestNumber && playingTrailer.value === id) photos.value[id] = URL.createObjectURL(blob)
  } catch {
    if (seq === requestNumber) {
      playingTrailer.value = ''
      ElMessage.error('读取本地预告片失败，请重新缓存')
    }
  }
}
function cacheMedia(item, crop = false) {
  return apply('download', { job_id: item.job_id, choice: item.choice, site: item.site, field: item.field, index: item.index, mediaKey: item.key, crop })
}
let requestNumber = 0
function setActorUpdating(value) {
  actorUpdating.value = value
  emit('actor-updating', value)
}
function syncActors(actors) {
  data.value.actors = actors
  emit('actors-updated', props.id, actors)
}
async function refreshActors() {
  const seq = ++requestNumber
  busy.value = true
  try {
    const result = await request.get(endpoint)
    if (seq === requestNumber) syncActors(result.actors)
  } catch {
    ElMessage.warning('请刷新资料核对演员关联')
  } finally {
    if (seq === requestNumber) busy.value = false
  }
}
onBeforeUnmount(() => {
  requestNumber++
  clearPhotos()
})
async function load(search = '') {
  const seq = ++requestNumber
  busy.value = true
  try {
    const result = await request.get(endpoint, { params: { code: search } })
    if (seq !== requestNumber) return
    data.value = result
    emit('actors-updated', props.id, result.actors)
    code.value = data.value.original_code || data.value.code
    const p = current.value
    draft.value = {
      fields: { ...p.fields },
      sources: { ...p.sources },
      orders: { ...p.orders },
      locks: { ...p.locks },
    }
    clearPhotos()
    await Promise.allSettled(
      cachedImages.value.map(async (art) => {
        const blob = await request.get('/videos/' + props.id + '/av-images/' + art.id, { responseType: 'blob' })
        if (seq === requestNumber) photos.value[art.id] = URL.createObjectURL(blob)
      }),
    )
  } catch (e) {
    ElMessage.error(e.message)
  } finally {
    busy.value = false
  }
}
onMounted(() => load())
function send(action, args = {}) {
  return request.post(
    endpoint,
    { action, profile: current.value.id, revision: current.value.revision, ...args },
    { timeout: action === 'translate' ? 150000 : 90000 },
  )
}
const fieldsChanged = computed(() => Object.keys(labels).some(key =>
  draft.value.fields?.[key] !== current.value.fields?.[key] ||
  !!draft.value.locks?.[key] !== !!current.value.locks?.[key] ||
  JSON.stringify(draft.value.orders?.[key]) !== JSON.stringify(current.value.orders?.[key])
))
function openManualScrape() {
  if (props.basicDirty || fieldsChanged.value) {
    ElMessage.warning('请先保存或取消未保存的修改')
    return
  }
  emit('manual-scrape')
}
async function apply(action, args = {}, prompt = '') {
  if (action !== 'save' && fieldsChanged.value) {
    ElMessage.warning('请先保存或取消字段修改')
    return
  }
  if (prompt)
    try {
      await ElMessageBox.confirm(prompt, '请确认')
    } catch {
      return
    }
  busy.value = true
  try {
    await send(action, args)
    await load()
    ElMessage.success('资料已更新')
  } catch (e) {
    ElMessage.error(e.message)
  } finally {
    busy.value = false
  }
}
function take(key, value, source) {
  draft.value.fields[key] = value
  draft.value.sources[key] = source
}
async function aggregate() {
  try {
    const next = await send('aggregate', { orders: draft.value.orders, locks: draft.value.locks })
    for (const key in labels)
      if (!draft.value.locks[key] && draft.value.sources[key] !== '手动' && next.fields[key])
        take(key, next.fields[key], next.sources?.[key])
    ElMessage.success('已预览重新聚合结果，保存后生效')
  } catch (e) {
    ElMessage.error(e.message)
  }
}
async function translate(field) {
  if (translating.value) return
  const seq = requestNumber
  const source = current.value.fields[field]
  const draftText = draft.value.fields[field]
  translating.value = field
  try {
    const { text } = await send('translate', { field })
    if (seq !== requestNumber) return
    if (draft.value.locks[field] || draft.value.fields[field] !== draftText) {
      ElMessage.warning('翻译期间字段已修改或锁定，已保留当前内容')
      return
    }
    await ElMessageBox.confirm('原文　' + source + '\n译文　' + text, '采用中文译文？')
    if (seq === requestNumber) take(field, text, '手动')
  } catch (e) {
    if (seq !== requestNumber || !(e instanceof Error)) return
    if (e.code === 'ECONNABORTED' || e.code === 'ETIMEDOUT') {
      ElMessage.error('等待翻译结果超时，请稍后重试。已保留原文。')
    } else {
      ElMessage.error(e.message)
    }
  } finally {
    translating.value = ''
  }
}
</script>

<template>
  <section v-loading="busy || actorUpdating" class="av-profile">
    <div class="profile-top">
      <h3>{{ bound ? current.code : '尚未关联发行' }}</h3>
      <div class="actions">
        <el-button link @click="load()">刷新资料</el-button>
        <el-button v-if="!reviewOnly" :disabled="saving || busy || actorUpdating" @click="openManualScrape">手动刮削</el-button>
        <AVJobs ref="jobs" :review-only="reviewOnly" @recapture="emit('recapture')" :ids="[id]" :sites="AV_SITE_OPTIONS" :dirty="fieldsChanged || saving || busy || actorUpdating"
          @reviewed="load()" />
      </div>
    </div>
    <details v-if="!reviewOnly" class="release" :open="!bound">
      <summary>{{ bound ? '管理发行 · ' + (current.versions?.length || 1) + ' 个版本' : '查找或新建发行' }}</summary>
      <p v-if="bound">关联版本：{{ current.versions?.join('、') }}</p>
      <p v-if="data.original_code">原始番号 {{ data.original_code }} · 关联键 {{ data.code }}</p>
      <div class="lookup">
        <el-input v-model="code" aria-label="发行番号" placeholder="填写番号" @keyup.enter.prevent="load(code)" />
        <el-button @click="load(code)">查询同号发行</el-button>
      </div>
      <div v-for="m in data.matches" :key="m.id" class="match">
        <span>{{ m.code }} · {{ m.fields?.title || '待补资料' }} · {{ m.fields?.studio }} {{ m.fields?.release_date }} · {{ m.id.slice(0, 8) }}</span>
        <el-button v-if="m.id !== current.id" link type="primary"
          @click="apply('link', { target: m.id, code: m.code }, '确认属于同一发行？')">关联此发行</el-button>
        <el-tag v-else type="info">当前发行</el-tag>
      </div>
      <div class="actions">
        <el-button v-if="code" @click="apply('link', { code, separate: true }, '为 ' + code + ' 新建独立发行并关联当前视频？')">
          新建发行
        </el-button>
        <el-button v-if="bound" @click="apply('unlink', {}, '只解除当前视频关联？')">解除发行关联</el-button>
      </div>
    </details>

    <template v-if="bound">
      <nav class="profile-tabs" aria-label="AV 资料分区">
        <button v-for="(title, key) in sections" :key="key" type="button" :aria-pressed="activeTab === key"
          @click="activeTab = key">{{ title }}</button>
      </nav>
      <AVActorPanel v-show="activeTab === 'actors'" :actors="data.actors || []" :names="current.fields?.actors"
        :send="send" :disabled="saving || busy" :draft-changed="draft.fields.actors !== current.fields?.actors"
        @updating="setActorUpdating" @updated="syncActors" :refresh="refreshActors" />

      <section v-show="activeTab === 'fields'">
        <p>字段由同一发行的所有版本共享。编辑演员姓名后，还需在“演员关联”中确认身份。</p>
        <div v-for="(label, key) in labels" :key="key" class="field">
          <div class="field-heading">
            <label :for="'av-' + key">{{ label }}</label>
            <small>{{ draft.sources[key] || '暂无来源' }}</small>
            <el-checkbox v-model="draft.locks[key]">锁定</el-checkbox>
          </div>
          <el-input :id="'av-' + key" v-model="draft.fields[key]"
            :type="['overview', 'actors', 'tags'].includes(key) ? 'textarea' : 'text'"
            :autosize="{ minRows: key === 'overview' ? 3 : 1, maxRows: 8 }"
            :disabled="draft.locks[key]" @input="draft.sources[key] = '手动'" />
          <details>
            <summary>对比来源与调整优先级</summary>
            <p>已保存：{{ current.fields?.[key] || '暂无' }}</p>
            <p>按选择顺序取值，未选站点不参与。演员和标签按顺序合并。</p>
            <el-select v-model="draft.orders[key]" multiple :aria-label="label + '来源顺序'" placeholder="默认择优，选择站点可指定顺序">
              <el-option v-for="site in AV_SITE_OPTIONS" :key="site" :value="site" />
            </el-select>
            <div class="actions">
              <el-button link @click="delete draft.orders[key]">恢复默认</el-button>
              <el-button v-if="['title', 'overview'].includes(key)" link type="primary"
                :loading="translating === key" :disabled="!!translating || draft.locks[key] || !current.fields?.[key]"
                @click="translate(key)">{{ translating === key ? '正在翻译…' : '翻译已保存原文' }}</el-button>
            </div>
            <div v-for="h in latest" :key="h.site" class="source">
              <el-button link type="primary" :disabled="draft.locks[key] || !h.fields?.[key]"
                @click="take(key, h.fields[key], h.site)">采用 {{ h.site }}</el-button>
              {{ h.fields?.[key] || '缺失' }}
            </div>
          </details>
        </div>
        <div class="actions">
          <el-button @click="aggregate">预览重新聚合</el-button>
          <el-button @click="load()">取消修改</el-button>
          <el-button type="primary" @click="apply('save', draft, '保存到全部关联版本？')">保存资料与策略</el-button>
        </div>
      </section>
      <section v-show="activeTab === 'history'">
        <p v-if="!current.history?.length">暂无来源记录。</p>
        <el-collapse>
          <el-collapse-item
            v-for="(h, i) in current.history"
            :key="i"
            :title="h.site + ' · ' + h.result + ' · ' + new Date(h.at).toLocaleString()"
          >
            <el-button v-if="h.job_id && h.fields?.conflict?.startsWith('发行日期不一致')" type="primary" plain
              @click="jobs.openReview({ id: h.job_id, video: id })">选择发行日期与图片</el-button>
            <template v-for="(value, k) in h.fields" :key="k">
              <p v-if="k !== 'choices' && value" class="source">{{ sourceLabels[k] || k }}　{{ value }}</p>
            </template>
            <div v-for="(choice, index) in reviewChoices(h.fields)" :key="index" class="source">
              {{ choice.code }} · {{ choice.title }} · {{ choice.studio || '片商未知' }} · {{ choice.release_date || '发行日期未知' }}
              <el-button link type="primary" @click="review(choice)">选入草稿并核对</el-button>
            </div>
          </el-collapse-item>
        </el-collapse>
      </section>
      <section v-show="activeTab === 'images'">
        <p v-if="mediaOptions.images.length">选择来源缓存图片。下载失败可单独重试，不会更换当前主图。</p>
        <p v-else-if="!cachedImages.length">暂无图片来源。</p>
        <div class="media-grid">
          <div v-for="item in mediaOptions.images" :key="item.key">
            <el-button @click="cacheMedia(item)">{{ item.site }} · {{ item.title }}</el-button>
            <el-button v-if="item.field !== 'extrafanart'" link @click="cacheMedia(item, true)">生成竖版</el-button>
          </div>
        </div>
        <p v-if="cachedImages.length">已缓存图片按实际像素从高到低排列，点击查看原图。</p>
        <div class="media-grid">
          <div v-for="art in cachedImages" :key="art.id">
            <el-image
              v-if="photos[art.id]"
              fit="contain"
              :src="photos[art.id]"
              :preview-src-list="images"
              :initial-index="images.indexOf(photos[art.id])"
              preview-teleported
            />
            <small v-else>缓存不可用，请重新下载</small>
            <div>{{ art.site }} · {{ mediaKinds[art.kind] }} · {{ art.width }}×{{ art.height }}</div>
            <el-button
              v-if="art.kind !== 'still'"
              link
              :disabled="!photos[art.id] || current.fields?.cover === art.id"
              @click="apply('cover', { target: art.id })"
              >{{ current.fields?.cover === art.id ? '当前主图' : '设为主图' }}</el-button
            >
          </div>
        </div>
      </section>
      <section v-show="activeTab === 'trailers'">
        <p>仅缓存不超过 64 MiB 的 MP4 直链。选择预告片后，关联版本共享本地文件。</p>
        <div class="media-grid">
          <el-button v-for="item in mediaOptions.trailers" :key="item.key" @click="cacheMedia(item)">
            缓存 {{ item.site }} · {{ item.title }}
          </el-button>
        </div>
        <el-empty v-if="!cachedTrailers.length && !mediaOptions.trailers.length" description="暂无预告片来源" />
        <div v-for="art in cachedTrailers" :key="art.id" class="source">
          <p>
            {{ art.site }} · {{ art.width }}×{{ art.height }}
            <el-button link type="primary" @click="previewTrailer(art.id)">预览本地视频</el-button>
            <el-button link :disabled="current.fields?.trailer === art.id" @click="apply('trailer', { target: art.id })">
              {{ current.fields?.trailer === art.id ? '当前预告片' : '采用预告片' }}
            </el-button>
          </p>
          <video
            v-if="activeTab === 'trailers' && playingTrailer === art.id && photos[art.id]"
            style="width: min(100%, 640px)"
            controls
            :src="photos[art.id]"
          />
        </div>
      </section>
    </template>
  </section>
</template>

<style scoped>
.av-profile {
  width: 100%;
  min-width: 0;
  overflow-wrap: anywhere;
  container-type: inline-size;
  color: var(--text-primary);
  line-height: 1.6;
}

.profile-top,
.actions,
.match,
.field-heading {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  align-items: center;
}

.profile-top,
.match {
  justify-content: space-between;
}

h3 {
  margin: 0;
  font-size: var(--text-h2);
}

.actions .el-button {
  margin-left: 0;
}

.release {
  margin-block: var(--space-1) var(--space-4);
}

summary {
  cursor: pointer;
  font-size: var(--text-small);
  line-height: 2.4;
  color: var(--text-secondary);
}

.lookup {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: var(--space-2);
  margin-block: var(--space-2);
}

.match {
  padding-block: var(--space-2);
}

.profile-tabs {
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr));
  padding: var(--space-1);
  gap: var(--space-1);
  margin-bottom: var(--space-5);
  background: var(--bg-surface-muted);
  border-radius: var(--radius-md);
}

.profile-tabs button {
  border: 1px solid transparent;
  border-radius: var(--radius-sm);
  background: transparent;
  min-height: 38px;
  padding: var(--space-1);
  color: var(--text-secondary);
  font-size: var(--text-small);
  cursor: pointer;
}

.profile-tabs button:hover {
  color: var(--text-primary);
}

.profile-tabs button[aria-pressed="true"] {
  background: var(--bg-surface);
  color: var(--text-primary);
  border-color: var(--line-soft);
  box-shadow: var(--shadow-xs);
  font-weight: 600;
}

p, .source, small {
  font-size: var(--text-small);
  color: var(--text-secondary);
  margin: var(--space-2) 0;
}

.field {
  padding-block: var(--space-2);
  border-top: 1px solid var(--line-soft);
}

.field-heading label {
  font-weight: 600;
}

.field-heading .el-checkbox {
  margin: 0 0 0 auto;
}

.media-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 195px), 1fr));
  gap: var(--space-3);
  margin-block: var(--space-3);
}

.media-grid > .el-button {
  margin: 0;
  white-space: normal;
}

.media-grid > div {
  min-width: 0;
  font-size: var(--text-small);
}

.media-grid .el-image {
  width: 100%;
  height: 180px;
  border-radius: var(--radius-sm);
  background: var(--bg-surface-muted);
}

.av-profile :deep(.el-collapse-item__header) {
  min-height: 44px;
  height: auto;
  line-height: 1.5;
}

@container (max-width: 420px) {
  .profile-tabs {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
  .profile-tabs button {
    min-height: 44px;
  }
}
</style>
