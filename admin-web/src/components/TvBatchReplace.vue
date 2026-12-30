<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import request from '../api/request'
import { formatFileSize } from '../views/videoList.helpers'
import {
  episodeCounts, fileQuality, isChosen, replacementItems, replaceSeasons, selectSeason,
  type Candidate, type Groups, type ReplaceRow, type Selection
} from '../views/tvReplace'
import CloudPathText from './CloudPathText.vue'

const props = defineProps<{
  base: string
  rows: ReplaceRow[]
  groups: Groups
  shows: { id: string, title: string, year?: number }[]
  preferredSeason: number
  replaced: Set<string>
  scanning: boolean
  busy: boolean
}>()
defineEmits<{ preview: [url: string], ordinary: [] }>()

const seasons = computed(() => replaceSeasons(props.rows, props.groups).map(group => {
  const show = props.shows.find(s => s.id === group.seriesId)
  const title = (show?.title || '未命名电视剧') + (show?.year ? '（' + show.year + '）' : '')
  return { ...group, label: title + ' · 第 ' + group.season + ' 季' }
}))
const selectedKey = ref('')
const current = computed(() => seasons.value.find(s => s.key === selectedKey.value)
  || seasons.value.find(s => s.season === props.preferredSeason) || seasons.value[0])
const label = computed(() => current.value?.label || '')
const candidates = computed(() => current.value?.rows || [])
const chosen = ref<Selection>({})
const items = computed(() => replacementItems(candidates.value, chosen.value))
const counts = computed(() => episodeCounts(candidates.value))
const undecided = computed(() => {
  const picked = new Set(items.value.map(i => i.episode_id))
  return [...counts.value].filter(([id, n]) => n > 1 && !picked.has(id)).length
})
const excluded = computed(() => props.rows.filter(r => !r.replace_target && !r.published && !r.ignored))
const page = ref(1)
const chunk = computed(() => candidates.value.slice((page.value - 1) * 40, page.value * 40))
watch(() => current.value?.key, () => {
  page.value = 1
  chosen.value = {}
})
watch(candidates, rows => { page.value = Math.min(page.value, Math.max(1, Math.ceil(rows.length / 40))) })
defineExpose({ label, items })

function toggle(row: Candidate, checked: boolean) {
  const { episode_id, revision } = row.replace_target
  if (checked) chosen.value[episode_id] = { id: row.id, revision }
  else delete chosen.value[episode_id]
}

function info(file: { name: string, size: number }) {
  const quality = fileQuality(file.name)
  return (file.size > 0 ? formatFileSize(file.size) : '大小未知') + ' · ' + (quality ? '文件名标注 ' + quality : '清晰度未标注')
}

const loading = ref('')
const qualities = ref<Record<string, { old: string, next: string }>>({})
const qualityKey = (r: Candidate) => [r.id, r.replace_target.episode_id, r.replace_target.revision].join('/')
type Levels = { label: string }[] | null
const levels = (list: Levels) => list?.map(q => q.label).join('、') || '暂未查到'
async function compare(row: Candidate) {
  if (loading.value) return
  const key = qualityKey(row)
  loading.value = key
  try {
    const { episode_id, revision } = row.replace_target
    const result = await request.get<unknown, { current: Levels, candidate: Levels }>(
      props.base + '/qualities/' + row.id, { params: { episode_id, revision } })
    qualities.value[key] = { old: levels(result.current), next: levels(result.candidate) }
  } catch (e) {
    const reason = e instanceof Error ? e.message : '查询失败，可重试'
    qualities.value[key] = { old: reason, next: reason }
  } finally {
    loading.value = ''
  }
}
</script>

<template>
  <div class="replace-panel">
    <div v-if="current" class="actions">
      <el-select :model-value="current.key" aria-label="换源剧集和季号" :disabled="busy" @change="key => selectedKey = key">
        <el-option v-for="s in seasons" :key="s.key" :value="s.key" :label="s.label" />
      </el-select>
      <el-button :disabled="busy" @click="chosen = selectSeason(candidates, chosen, replaced)">整季全选</el-button>
      <el-button link :disabled="busy || !items.length" @click="chosen = {}">清空</el-button>
      <span>已选 {{ items.length }} / {{ counts.size }} 集</span>
      <span v-if="undecided" class="warning">{{ undecided }} 集有多个版本，请手选</span>
    </div>
    <div v-if="current" class="files">
      <article v-for="r in chunk" :key="r.id" :class="{ picked: isChosen(r, chosen) }">
        <div class="episode">
          <el-checkbox :model-value="isChosen(r, chosen)" :disabled="busy" :aria-label="'选择第 ' + r.number + ' 集 ' + r.name"
            @change="checked => toggle(r, !!checked)">第 {{ r.number }} 集</el-checkbox>
          <small v-if="replaced.has(r.replace_target.episode_id)" class="warning">本次已换</small>
          <small v-else-if="(counts.get(r.replace_target.episode_id) || 0) > 1" class="warning">多版本</small>
        </div>
        <div class="compare">
          <div class="source">
            <div class="meta"><b>当前</b>{{ info(r.replace_target) }}</div>
            <span>{{ r.replace_target.name }}</span>
            <small v-if="r.replace_target.invalid" class="warning">已标记失效</small>
            <small v-else-if="qualities[qualityKey(r)]">115 在线档位 · {{ qualities[qualityKey(r)].old }}</small>
          </div>
          <div class="source next">
            <div class="meta"><b>新源</b>{{ info(r) }}</div>
            <span>{{ r.name }}</span>
            <CloudPathText v-if="r.path" :path="r.path" />
            <small v-if="qualities[qualityKey(r)]">115 在线档位 · {{ qualities[qualityKey(r)].next }}</small>
          </div>
          <small v-if="r.failure" class="failure">{{ r.failure }}，可重新勾选换源</small>
        </div>
        <div class="ops">
          <el-button link type="primary" :disabled="busy" @click="$emit('preview', base + '/preview/' + r.id + '/index.m3u8')">预览新源</el-button>
          <el-button link :disabled="busy || !!loading" :loading="loading === qualityKey(r)" @click="compare(r)">查在线画质</el-button>
        </div>
      </article>
    </div>
    <el-empty v-else :image-size="54" :description="scanning ? '扫描完成后会按季集匹配新旧文件' :
      rows.length ? '当前范围没有可换源的分集' : '选择新目录或补选网盘文件，按季集匹配现有来源'" />
    <el-pagination v-if="candidates.length > 40" v-model:current-page="page" small :pager-count="5" :page-size="40" :total="candidates.length"
      layout="prev, pager, next, total" />
    <div v-if="excluded.length && !scanning" class="excluded">
      {{ excluded.length }} 个文件未匹配到可替换的分集，可能是新集、文件已占用或季集号未确认。
      <el-button link type="primary" :disabled="busy" @click="$emit('ordinary')">去普通配集核对</el-button>
    </div>
  </div>
</template>

<style scoped>
.replace-panel { min-height: 210px; display: flex; flex-direction: column; gap: 10px; flex: 1; }
.actions, .meta, .ops { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
.actions .el-select { width: min(100%, 290px); }
.actions, .excluded, small, .meta { font-size: var(--text-small); color: var(--text-muted); line-height: 1.6; }
.files { overflow: auto; min-height: 125px; }
article { display: grid; grid-template-columns: 96px minmax(0, 1fr) 88px; gap: 10px; padding: 12px 8px; border-bottom: 1px solid var(--line-soft); }
article:hover { background: var(--el-fill-color-lighter); }
article.picked { background: var(--bg-surface-muted); box-shadow: inset 3px 0 var(--el-color-primary); }
.episode .el-checkbox { height: 24px; margin: 0; }
.episode small { margin-left: 22px; }
.compare { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 8px 18px; overflow-wrap: anywhere; }
.source { min-width: 0; line-height: 1.5; }
.source span { display: block; color: var(--text-primary); }
.meta { margin-bottom: 3px; font-variant-numeric: tabular-nums; }
.meta b { color: var(--text-secondary); }
.next b { color: var(--primary-text); }
.ops { align-content: center; justify-content: flex-end; }
.ops .el-button { margin-left: 0; min-height: 26px; }
.warning { color: var(--el-color-warning-dark-2); }
.failure { grid-column: 1 / -1; color: var(--el-color-danger); }
.el-pagination { flex-wrap: wrap; row-gap: 4px; }
@container (max-width: 700px) {
  article { grid-template-columns: minmax(0, 1fr) auto; gap: 6px; }
  .episode { display: flex; align-items: center; flex-wrap: wrap; }
  .episode small { margin-left: 6px; }
  .compare { grid-column: 1 / -1; grid-row: 2; }
}
@container (max-width: 495px) {
  article, .compare { grid-template-columns: minmax(0, 1fr); }
  .ops { justify-content: flex-start; gap: 14px; }
}
@media (max-width: 800px) {
  .files { overflow: visible; }
}
</style>
