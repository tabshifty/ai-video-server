<script setup>
import { ref, computed, onMounted, onBeforeUnmount } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import request from '../api/request'
import { getAdminActors } from '../api/admin'
import { candidateDraft, reviewChoices } from './avScrapeReview'
import { avMediaOptions, avSortedImages } from './avProfileMedia'
import AVJobs from './AVJobs.vue'
import { AV_SITE_OPTIONS } from '../views/avManualScrape.helpers'
const props = defineProps({ id: String })
const endpoint = '/admin/av-scrape/profiles/' + props.id
const data = ref({}),
  draft = ref({}),
  code = ref(''),
  busy = ref(false),
  photos = ref({}),
  found = ref([]),
  destination = ref('')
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
  ...labels, queries: '检索词', match_reason: '匹配依据', category: '类别', selection_reason: '选择理由',
  external_id: '站点标识', content_id: '内容标识', code: '番号', thumb_url: '封面来源', extrafanart: '剧照', trailer_url: '预告片',
}
const activeTab = ref('fields')
function review(choice) {
  draft.value = candidateDraft(draft.value, choice, Object.keys(labels))
  activeTab.value = 'fields'
  ElMessage.success('已填入可修改字段，请核对后保存。锁定值和手填值保持不变')
}
const current = computed(() => data.value.profile || {})
const bound = computed(() => !!current.value.revision)
const mediaOptions = computed(() => avMediaOptions(latest.value))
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
  return apply('download', { site: item.site, field: item.field, index: item.index, mediaKey: item.key, crop })
}
let requestNumber = 0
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
    { timeout: 90000 },
  )
}
async function apply(action, args = {}, prompt = '') {
  if (
    action !== 'save' &&
    Object.keys(labels).some(
      (key) =>
        draft.value.fields?.[key] !== current.value.fields?.[key] ||
        !!draft.value.locks?.[key] !== !!current.value.locks?.[key],
    )
  ) {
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
  try {
    const { text } = await send('translate', { field })
    await ElMessageBox.confirm('原文　' + current.value.fields[field] + '\n译文　' + text, '采用中文译文？')
    take(field, text, '手动')
  } catch (e) {
    if (e instanceof Error) ElMessage.error(e.message)
  }
}
async function actor(name) {
  try {
    const item = await send('actor', { name })
    await apply(
      'actor',
      { name, target: item.id, confirm: true },
      '请确认演员 ' +
        name +
        '，来源 ' +
        item.source +
        '，别名 ' +
        (item.aliases || []).join('、') +
        '。确认后关联并补全头像。',
    )
  } catch (e) {
    ElMessage.error(e.message)
  }
}
async function works(person) {
  try {
    const { actor, items } = await request.get('/actors/' + person.id, { params: { page_size: 100 } })
    await ElMessageBox.alert(
      '别名　' +
        (actor.aliases || []).join('、') +
        '\n出演影片\n' +
        (items || []).map((x) => x.title).join('\n'),
      actor.name,
      { customStyle: { whiteSpace: 'pre-line', maxHeight: '70vh', overflow: 'auto' } },
    )
  } catch (e) {
    if (e instanceof Error) ElMessage.error(e.message)
  }
}
async function lookup(q) {
  const items = await getAdminActors({ q, page: 1, page_size: 30, active: 1 })
  found.value = items.items || []
}
async function merge(person) {
  const target = found.value.find((x) => x.id === destination.value)
  if (!target) return
  const args = { from: person.id, target: target.id }
  try {
    const names = await send('merge', args)
    await apply(
      'merge',
      { ...args, confirm: true },
      '把 ' +
        person.name +
        ' 合并到 ' +
        target.name +
        '，保留目标资料和现有头像，补充缺失头像及别名。目标别名 ' +
        (target.aliases || []).join('、') +
        '。受影响影片 ' +
        (names || []).join('、'),
    )
  } catch (e) {
    ElMessage.error(e.message)
  }
}
</script>
<template>
  <section v-loading="busy" class="av-profile">
    <el-space wrap>
      <strong>共享发行资料</strong>
      <el-button @click="load()">刷新资料</el-button>
      <el-input v-model="code" placeholder="确认番号" style="width: 170px" @keyup.enter="load(code)" />
      <el-button @click="load(code)">查询同号发行</el-button>
      <el-button
        v-if="code"
        @click="apply('link', { code, separate: true }, '为 ' + code + ' 新建独立发行并关联当前视频？')"
        >新建发行</el-button
      >
      <el-button v-if="bound" @click="apply('unlink', {}, '只解除当前视频关联？')">解除关联</el-button>
      <AVJobs :ids="[id]" :sites="AV_SITE_OPTIONS" />
    </el-space>
    <p v-if="data.original_code">原始番号 {{ data.original_code }} · 关联键 {{ data.code }}</p>
    <p v-for="m in data.matches" :key="m.id">
      {{ m.code }} · {{ m.fields?.title || '待补资料' }} · {{ m.fields?.studio }} {{ m.fields?.release_date }} ·
      {{ m.id.slice(0, 8) }}
      <el-button
        v-if="m.id !== current.id"
        link
        type="primary"
        @click="apply('link', { target: m.id, code: m.code }, '确认属于同一发行？')"
        >关联此发行</el-button
      >
    </p>
    <template v-if="bound">
      <p>当前发行 {{ current.code }} · 关联版本 {{ current.versions?.join('、') }}</p>
      <el-tabs v-model="activeTab">
        <el-tab-pane label="字段与来源" name="fields">
          <p>按选择顺序取值，未选站点排除。点击恢复默认可沿用系统规则。演员、标签按顺序合并。</p>
          <div v-for="(label, key) in labels" :key="key" class="field">
            <strong>{{ label }}</strong>
            <div>
              <small
                >当前值 {{ current.fields?.[key] || '暂无' }} · 拟用来源
                {{ draft.sources[key] || '暂无' }}</small
              >
              <el-input
                v-model="draft.fields[key]"
                :type="key === 'overview' ? 'textarea' : 'text'"
                :disabled="draft.locks[key]"
                @input="draft.sources[key] = '手动'"
              />
              <el-select v-model="draft.orders[key]" multiple placeholder="默认择优，选择来源可指定顺序">
                <el-option v-for="site in AV_SITE_OPTIONS" :key="site" :value="site" />
              </el-select>
              <el-button link @click="delete draft.orders[key]">恢复默认</el-button>
              <el-button
                v-if="['title', 'overview'].includes(key)"
                link
                type="primary"
                :disabled="draft.locks[key] || !current.fields?.[key]"
                @click="translate(key)"
                >翻译已保存原文</el-button
              >
              <div v-for="h in latest" :key="h.site" class="source">
                <el-button
                  link
                  type="primary"
                  :disabled="draft.locks[key] || !h.fields[key]"
                  @click="take(key, h.fields[key], h.site)"
                  >采用 {{ h.site }}</el-button
                >
                {{ h.fields[key] || '缺失' }}
              </div>
            </div>
            <el-checkbox v-model="draft.locks[key]">锁定</el-checkbox>
          </div>
          <el-space wrap>
            <el-button @click="aggregate">预览重新聚合</el-button>
            <el-button @click="load()">取消修改</el-button>
            <el-button type="primary" @click="apply('save', draft, '保存到全部关联版本？')"
              >保存资料与策略</el-button
            >
          </el-space>
        </el-tab-pane>
        <el-tab-pane label="来源历史">
          <el-collapse>
            <el-collapse-item
              v-for="(h, i) in current.history"
              :key="i"
              :title="h.site + ' · ' + h.result + ' · ' + new Date(h.at).toLocaleString()"
            >
              <template v-for="(value, k) in h.fields" :key="k">
                <p v-if="k !== 'choices' && value" class="source">{{ sourceLabels[k] || k }}　{{ value }}</p>
              </template>
              <div v-for="(choice, index) in reviewChoices(h.fields)" :key="index" class="source">
                {{ choice.code }} · {{ choice.title }} · {{ choice.studio || '片商未知' }} · {{ choice.release_date || '发行日期未知' }}
                <el-button link type="primary" @click="review(choice)">选入草稿并核对</el-button>
              </div>
            </el-collapse-item>
          </el-collapse>
        </el-tab-pane>
        <el-tab-pane label="封面与剧照" name="images">
          <p>选择来源缓存图片。下载失败可单独重试，不会更换当前主图。</p>
          <el-space wrap>
            <div v-for="item in mediaOptions.images" :key="item.key">
              <el-button @click="cacheMedia(item)">{{ item.site }} · {{ item.title }}</el-button>
              <el-button v-if="item.field !== 'extrafanart'" link @click="cacheMedia(item, true)">生成竖版</el-button>
            </div>
          </el-space>
          <p v-if="cachedImages.length">已缓存图片按实际像素从高到低排列，点击查看原图。</p>
          <el-space wrap>
            <div v-for="art in cachedImages" :key="art.id">
              <el-image
                v-if="photos[art.id]"
                style="width: 176px; height: 180px"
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
          </el-space>
        </el-tab-pane>
        <el-tab-pane label="预告片" name="trailers">
          <p>仅缓存不超过 64 MiB 的 MP4 直链。选择预告片后，关联版本共享本地文件。</p>
          <el-space wrap>
            <el-button v-for="item in mediaOptions.trailers" :key="item.key" @click="cacheMedia(item)">
              缓存 {{ item.site }} · {{ item.title }}
            </el-button>
          </el-space>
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
        </el-tab-pane>
        <el-tab-pane label="演员关联">
          <el-button
            v-for="name in current.fields?.actors?.split('、').filter(Boolean)"
            :key="name"
            @click="actor(name)"
            >核对 {{ name }}</el-button
          >
          <p>确认后仅关联当前视频。需要合并时请先搜索要保留的演员。</p>
          <el-select
            v-model="destination"
            remote
            filterable
            :remote-method="lookup"
            placeholder="搜索要保留的演员"
          >
            <el-option
              v-for="a in found"
              :key="a.id"
              :label="a.name + ' · ' + (a.aliases || []).join('、')"
              :value="a.id"
            >
              <el-avatar v-if="a.avatar_url" :size="24" :src="'/api/v1/actors/' + a.id + '/avatar'" />
              {{ a.name }} · {{ a.source }} · {{ (a.aliases || []).join('、') }}
            </el-option>
          </el-select>
          <p v-for="a in data.actors" :key="a.id">
            <el-avatar v-if="a.avatar_url" :size="32" :src="'/api/v1/actors/' + a.id + '/avatar'" />
            <el-button link type="primary" @click="works(a)">{{ a.name }} · 查看出演影片</el-button>
            <el-button link :disabled="!destination || destination === a.id" @click="merge(a)"
              >预览合并</el-button
            >
          </p>
        </el-tab-pane>
      </el-tabs>
    </template>
  </section>
</template>
<style scoped>
.av-profile {
  width: 100%;
  padding: 12px 0;
}
.field {
  display: grid;
  grid-template-columns: 80px minmax(0, 1fr) 64px;
  gap: 10px;
  padding: 12px 0;
  border-top: 1px solid var(--el-border-color);
}
.source,
small {
  overflow-wrap: anywhere;
  color: var(--el-text-color-secondary);
}
@media (max-width: 640px) {
  .field {
    grid-template-columns: 1fr;
  }
}
</style>
