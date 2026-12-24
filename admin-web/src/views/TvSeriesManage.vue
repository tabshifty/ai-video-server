<script setup lang="ts">
import { computed, onMounted, ref, shallowRef } from 'vue'
import { ElMessage } from 'element-plus'
import { Plus, Refresh, Search, VideoCamera } from '@element-plus/icons-vue'
import Layout from '../components/Layout.vue'
import SectionCard from '../components/base/SectionCard.vue'
import CloudPicker from '../components/CloudPicker.vue'
import CloudPlayer from '../components/CloudPlayer.vue'
import { createAdminTvSeries, getAdminTvSeries, listAdminTvSeries, saveAdminTvEpisode } from '../api/admin'

type Info = { id:string, title:string, description:string, year:number, completed:boolean }
type Summary = Info & { ready:number, total:number, seasons:number }
type Episode = { id:string, season:number, number:number, title:string, video_id?:string, file?:string, playable:boolean }
type Choice = { token:string, name:string }

const shows = shallowRef<Summary[]>([])
const detail = shallowRef<Info & { episodes:Episode[] }>()
const search = ref('')
const loading = ref(false)
const error = ref('')
const saving = ref(false)
const creating = ref(false)
const adding = ref(false)
const draft = ref<Info>()
const season = ref(1)
const file = ref<Choice>()
const picker = ref()
const preview = ref('')
const episode = ref({ season:1, number:1, title:'' })
const visible = computed(() => shows.value.filter(s => s.title.toLowerCase().includes(search.value.trim().toLowerCase())))
const seasons = computed(() => Array.from(new Set(detail.value?.episodes.map(e => e.season))))
const rows = computed(() => detail.value?.episodes.filter(e => e.season === season.value) || [])
let generation = 0
async function load(id = detail.value?.id, preferred = season.value) {
  const version = ++generation
  loading.value = true
  error.value = ''
  try {
    const [list, show] = await Promise.all([listAdminTvSeries(), id ? getAdminTvSeries(id) : undefined])
    if (version !== generation) return
    shows.value = list.items || []
    detail.value = show
    season.value = seasons.value.includes(preferred) ? preferred : (seasons.value[0] ?? 1)
  } catch (err) {
    if (version === generation) error.value = err instanceof Error ? err.message : '读取剧库失败'
  } finally {
    if (version === generation) loading.value = false
  }
}
function create() {
  const id = Array.from(crypto.getRandomValues(new Uint8Array(16)), n => n.toString(16).padStart(2, '0')).join('')
  draft.value = { id, title:'', description:'', year:0, completed:false }
  creating.value = true
}
async function saveShow() {
  if (saving.value || !draft.value?.title.trim()) return
  saving.value = true
  try {
    const { id } = await createAdminTvSeries({ ...draft.value, year:draft.value.year || 0 })
    creating.value = false
    search.value = ''
    await load(id, 1)
  } catch (err) { ElMessage.error(err.message) }
  finally { saving.value = false }
}
function add(row?: Episode) {
  file.value = undefined
  episode.value = { season:season.value, number:row?.number ?? (rows.value.at(-1)?.number ?? 0) + 1, title:row?.title ?? '' }
  adding.value = true
}
async function saveEpisode(empty = false) {
  const id = detail.value?.id
  if (!id || saving.value || (!empty && !file.value)) return
  saving.value = true
  try {
    await saveAdminTvEpisode(id, { ...episode.value, empty, token:empty ? '' : file.value?.token })
    adding.value = false
    await load(id, episode.value.season)
    ElMessage.success(empty ? '已保留分集空位' : '已关联 115 文件')
  } catch (err) { ElMessage.error(err.message) }
  finally { saving.value = false }
}
onMounted(() => load())
</script>

<template>
  <Layout>
    <template #header-actions>
      <el-button class="refresh-series" aria-label="刷新" :icon="Refresh" :loading="loading" @click="load()" />
      <el-button type="primary" :icon="Plus" aria-label="添加电视剧" @click="create"><span class="create-label">添加电视剧</span></el-button>
    </template>
    <div class="page-shell">
      <el-alert v-if="error" type="error" :title="error" :closable="false" />
      <div class="workspace">
        <SectionCard dense>
          <template #title>全部电视剧 · {{ shows.length }}</template>
          <el-input v-model="search" :prefix-icon="Search" clearable placeholder="搜索剧名" aria-label="搜索剧名" />
          <div class="series-list">
            <button v-for="s in visible" :key="s.id" type="button" :aria-pressed="detail?.id === s.id" @click="load(s.id, 1)">
              <el-icon><VideoCamera /></el-icon>
              <span><b>{{ s.title }}</b><small>{{ s.year || '年份未知' }} · {{ s.seasons }} 季 · 已关联 {{ s.ready }}/{{ s.total }} 集</small></span>
            </button>
            <el-empty v-if="!loading && !visible.length" :image-size="58" :description="search ? '没有匹配的剧名' : '还没有电视剧'" />
          </div>
        </SectionCard>
        <SectionCard v-if="detail">
          <template #title>{{ detail.title }} {{ detail.year || '' }}</template>
          <template #description>{{ detail.description || '视频保留在 115 网盘，每集关联一个文件。' }}</template>
          <template #actions><el-button type="primary" :disabled="loading" @click="add()">添加分集</el-button></template>
          <el-radio-group v-if="seasons.length" v-model="season" class="seasons">
            <el-radio-button v-for="s in seasons" :key="s" :value="s">第 {{ s }} 季</el-radio-button>
          </el-radio-group>
          <div v-for="row in rows" :key="row.id" class="episode">
            <span><b>第 {{ row.number }} 集　{{ row.title }}</b><small>{{ row.file || '尚未关联文件' }}</small></span>
            <el-tag :type="row.playable ? 'success' : 'info'">{{ row.playable ? '已关联' : row.video_id ? '待修复' : '缺集' }}</el-tag>
            <el-button v-if="row.playable" link type="primary" @click="preview = '/videos/' + row.video_id + '/cloud/index.m3u8'">试播</el-button>
            <el-button v-else-if="!row.video_id" link type="primary" @click="add(row)">补集</el-button>
          </div>
          <el-empty v-if="!rows.length" description="还没有分集，添加时可直接指定季号" />
        </SectionCard>
        <SectionCard v-else>
          <el-empty :description="shows.length ? '选择一部电视剧查看分集' : '从 115 网盘关联分集，无需下载原片'">
            <el-button v-if="!shows.length" type="primary" @click="create">创建第一部剧</el-button>
          </el-empty>
        </SectionCard>
      </div>
    </div>
    <el-dialog v-model="creating" title="添加电视剧" width="min(500px,94vw)" :close-on-click-modal="false">
      <el-form v-if="draft" label-position="top" @submit.prevent="saveShow">
        <el-form-item label="剧名" required><el-input v-model="draft.title" maxlength="150" /></el-form-item>
        <el-form-item label="首播年份"><el-input-number v-model="draft.year" :min="0" :max="9999" :precision="0" :formatter="v => v || ''" placeholder="选填" /></el-form-item>
        <el-form-item label="简介"><el-input v-model="draft.description" type="textarea" :rows="4" maxlength="10000" /></el-form-item>
      </el-form>
      <template #footer><el-button :disabled="saving" @click="creating=false">取消</el-button><el-button type="primary" :loading="saving" :disabled="!draft?.title.trim()" @click="saveShow">创建</el-button></template>
    </el-dialog>
    <el-dialog v-model="adding" :title="'添加分集 · ' + detail?.title" width="min(530px,94vw)" :close-on-click-modal="false">
      <el-form label-position="top">
        <div class="numbers">
          <el-form-item label="季号"><el-input-number v-model="episode.season" :min="1" :max="999" :precision="0" /></el-form-item>
          <el-form-item label="集号"><el-input-number v-model="episode.number" :min="1" :max="9999" :precision="0" /></el-form-item>
        </div>
        <el-form-item label="分集标题"><el-input v-model="episode.title" placeholder="选填" maxlength="200" /></el-form-item>
        <el-form-item label="115 播放文件"><el-button @click="picker.open()">{{ file ? '重新选择' : '从 115 网盘选择' }}</el-button>
          <el-button v-if="file" link type="primary" @click="preview='/admin/cloud-drive/preview/'+file.token+'/index.m3u8'">预览</el-button>
        </el-form-item>
        <p v-if="file" class="filename">{{ file.name }}</p>
      </el-form>
      <template #footer>
        <el-button :disabled="saving" @click="adding=false">取消</el-button>
        <el-button v-if="!file" :loading="saving" @click="saveEpisode(true)">保留空位</el-button>
        <el-button type="primary" :disabled="!file" :loading="saving" @click="saveEpisode()">确认关联</el-button>
      </template>
    </el-dialog>
    <CloudPicker ref="picker" selection-only single @selected="files => file=files[0]" />
    <CloudPlayer v-if="preview" :key="preview" :path="preview" @close="preview=''" />
  </Layout>
</template>

<style scoped>
.workspace { display:grid; grid-template-columns:minmax(240px, 29%) minmax(0, 1fr); gap:var(--space-4); align-items:start }
.series-list { margin-top:12px; max-height:62vh; overflow:auto }
.series-list button, .episode { display:flex; align-items:center; gap:12px; width:100%; color:var(--text-primary); text-align:left; padding:14px 10px; font:inherit }
.series-list button { border:1px solid transparent; border-radius:var(--radius-md); cursor:pointer; background:transparent }
.series-list button:hover { background:var(--el-fill-color-light) }
.series-list button[aria-pressed=true] { background:var(--el-color-primary-light-9); color:var(--el-color-primary); border-color:var(--el-color-primary-light-7) }
.episode { border-bottom:1px solid var(--line-soft); padding-inline:0 }
.episode span:first-child, .series-list button span { flex:1; min-width:0; overflow-wrap:anywhere }
small { display:block; margin-top:6px; color:var(--text-secondary); font-size:12px }
.numbers { display:flex; flex-wrap:wrap; gap:12px }
.filename { overflow-wrap:anywhere }
.seasons { gap:6px 0; margin-bottom:10px }
@media(max-width:520px) { .create-label { display:none } .refresh-series { display:none } }
@media(max-width:780px) { .workspace { grid-template-columns:1fr } .series-list { max-height:28vh } }
</style>
