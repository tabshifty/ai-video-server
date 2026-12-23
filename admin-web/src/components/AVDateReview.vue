<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import request from '../api/request'
import { dateOptions } from './avScrapeReview'

type Choice = {
  site: string, index: number, title: string, studio: string, code: string,
  release_date: string, poster_key?: string
}
type Review = {
  profile: string, revision: number, code: string, date: string,
  locked: boolean, versions: number, choices: Choice[]
}
const props = defineProps<{ job: { id: number, video: string, title?: string } }>()
const emit = defineEmits(['close', 'saved', 'recapture'])
const endpoint = '/admin/av-scrape/profiles/' + props.job.video
const review = ref<Review>()
const date = ref('')
const selected = ref(-1)
const saving = ref(false)
const error = ref('')
const images = ref<Record<string, string>>({})
const controller = new AbortController()
const dates = computed(() => review.value ? dateOptions(review.value) : [])

async function preview(key: string) {
  try {
    const blob = await request.get('/admin/av-scrape/poster/' + key, { responseType: 'blob', signal: controller.signal })
    if (!controller.signal.aborted) images.value[key] = URL.createObjectURL(blob)
  } catch {
    images.value[key] = ''
  }
}
onMounted(async () => {
  try {
    const data: Review = await request.get(endpoint, { params: { review_job: props.job.id }, signal: controller.signal })
    review.value = data
    if (data.locked) date.value = data.date
    for (const item of data.choices) if (item.poster_key) preview(item.poster_key)
  } catch (e) {
    error.value = e instanceof Error ? e.message : '候选读取失败'
  }
})
onBeforeUnmount(() => {
  controller.abort()
  for (const url of Object.values(images.value)) if (url) URL.revokeObjectURL(url)
})
async function confirm() {
  const data = review.value
  if (!data || !date.value || saving.value) return
  const choice = data.choices[selected.value]
  saving.value = true
  try {
    const result = await request.post(endpoint, {
      action: 'confirm_date', profile: data.profile, revision: data.revision, job_id: props.job.id,
      date: date.value, site: choice?.site, index: choice?.index,
    }, { timeout: 90000 })
    if (result.warning) ElMessage.warning('日期已保存，' + result.warning)
    else ElMessage.success('已确认发行日期 ' + date.value)
    emit('saved')
  } catch (e) {
    ElMessage.error(e instanceof Error ? e.message : '日期保存失败')
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <el-dialog :model-value="true" title="选择发行日期" width="min(620px, 95vw)" append-to-body align-center
    :close-on-click-modal="false" :show-close="!saving" :close-on-press-escape="!saving" @close="emit('close')">
    <div v-if="review" class="review">
      <strong>{{ review.code }} {{ job.title }}</strong>
      <p v-if="review.locked">发行日期已锁定。要换日期，请先在「字段与来源」解锁。仍可选择来源补图。</p>
      <p v-else>请选择发行日期。手动确认后，{{ review.versions }} 个关联版本将共用该日期。</p>
      <div class="dates">
        <label v-for="item in dates" :key="item.date" :class="{ chosen: date === item.date }">
          <input v-model="date" type="radio" name="release-date" :value="item.date" :disabled="review.locked || saving" />
          <span><strong>{{ item.date }}</strong><small>{{ item.sources.join(' · ') }}</small></span>
        </label>
      </div>
      <strong>补充资料与图片</strong>
      <p>选择来源可补齐空白字段并缓存海报。已有主图会保留。</p>
      <label :class="{ chosen: selected === -1 }">
        <input v-model="selected" type="radio" name="supplement" :value="-1" :disabled="saving" />只保存日期
      </label>
      <div v-for="(item, i) in review.choices" :key="i" class="option">
        <label :class="{ chosen: selected === i }">
          <input v-model="selected" type="radio" name="supplement" :value="i" :disabled="saving" />
          <img v-if="item.poster_key && images[item.poster_key]" :src="images[item.poster_key]" :alt="item.site + ' 海报'" />
          <small v-else class="placeholder">{{ !item.poster_key ? '暂无图片' : images[item.poster_key] === '' ? '图片加载失败' : '加载中…' }}</small>
          <span>
            <strong>{{ item.site }} · {{ item.release_date || '日期未知' }}</strong>
            <small>{{ [item.code, item.studio].filter(Boolean).join(' · ') }}</small>
            {{ item.title }}
          </span>
        </label>
        <el-button v-if="!item.poster_key || images[item.poster_key] === ''" link type="primary" :disabled="saving"
          @click="emit('recapture', item.site)">重新抓取预览 {{ item.site }}</el-button>
      </div>
    </div>
    <p v-else>{{ error || '正在读取候选…' }}</p>
    <template #footer>
      <el-button :disabled="saving" @click="emit('close')">取消</el-button>
      <el-button type="primary" :disabled="!date" :loading="saving" @click="confirm">确认保存</el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.review {
  max-height: min(68vh, calc(100dvh - 210px));
  overflow: auto;
  line-height: 1.6;
  overflow-wrap: anywhere;
  color: var(--text-secondary);
}
strong { color: var(--text-primary); }
small { display: block; color: var(--text-muted); font-size: var(--text-caption); }
p { margin: 4px 0 12px; }
.dates { display: flex; gap: 8px; flex-wrap: wrap; margin-bottom: 20px; }
.dates label { flex: 1 1 148px; }
label {
  display: flex;
  gap: 10px;
  padding: 10px;
  align-items: center;
  border: 1px solid var(--line-soft);
  border-radius: var(--radius-sm);
  cursor: pointer;
}
input { margin: 0; accent-color: var(--primary); }
.chosen { background: var(--primary-soft); border-color: var(--primary); }
.option { margin-top: 8px; }
.option .el-button { margin-top: 4px; }
img, .placeholder {
  flex: none;
  width: clamp(60px, 18vw, 112px);
  height: 82px;
  object-fit: contain;
  border-radius: var(--radius-sm);
  background: var(--bg-surface-muted);
}
.placeholder { display: grid; place-items: center; text-align: center; }
@media (max-width: 480px) {
  .option label { flex-wrap: wrap; gap: 6px; }
  .option span { flex: 1 1 110px; }
  .option strong { display: block; }
  .option img, .placeholder { width: 52px; height: 72px; }
}
</style>
