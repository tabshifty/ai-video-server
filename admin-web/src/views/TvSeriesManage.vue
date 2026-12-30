<script setup lang="ts">
import { confirmAction } from '../utils/confirmAction'
import { computed, onMounted, ref, shallowRef } from 'vue'
import { ElMessage } from 'element-plus'
import { MoreFilled, Plus, Refresh, Search, VideoCamera, FolderOpened } from '@element-plus/icons-vue'
import Layout from '../components/Layout.vue'
import SectionCard from '../components/base/SectionCard.vue'
import { missingSubtitles, subtitleCoverage } from '../components/subtitleStatus'
import SubtitleBadges from '../components/SubtitleBadges.vue'
import CloudSubtitles from '../components/CloudSubtitles.vue'
import CloudPicker from '../components/CloudPicker.vue'
import CloudPlayer from '../components/CloudPlayer.vue'
import TvSkipGuard from '../components/TvSkipGuard.vue'
import TvSkipDialog from '../components/TvSkipDialog.vue'
import TvWatchInterval from '../components/TvWatchInterval.vue'
import TvBatchDialog from './TvBatchDialog.vue'
import TvMetadataDialog from './TvMetadataDialog.vue'
import { cloudSubtitle, createAdminTvSeries, getAdminTvSeries, listAdminTvSeries, saveAdminTvEpisode } from '../api/admin'
import { editTvEpisode, editTvSeries, editTvSeasonEnd, deleteTvSeries } from '../api/tvMetadata'
import { matchesSeries, episodeRequest, episodeStatus } from './tvMetadata.helpers'

type Info = {
  id:string, title:string, description:string, year:number, completed:boolean, revision?:number,
  poster?:string, backdrop?:string, tmdb_id?:number, rating?:number, genres?:string[], actors?:string[],
  first_air_date?:string, warnings?:string[]
  watch_interval_minutes?:number
}
type Summary = Info & { subtitle_covered:number, ready:number, bound:number, total:number, expected:number, missing:number, repair:number, pending:number, seasons:number }
type Episode = {
  subtitles?: { cloud:number, local:number, embedded:number, probed:number|null, scanning:boolean, failed:boolean, sup:boolean }
  id:string, season:number, number:number, title:string, video_id?:string, file?:string, playable:boolean,
  revision:number, still?:string, description?:string, air_date?:string, missing:boolean, invalid:boolean
}
type Season = { season:number, title:string, episode_count:number, completed:boolean }
type Choice = { token:string, name:string }

const subtitleEpisode = ref<Episode>()
const scanProgress = ref('')
async function scanSeason(onlyMissing = false) {
  const targets = rows.value.filter(e => e.playable && e.video_id && !e.subtitles?.scanning && (!onlyMissing || missingSubtitles(e)))
  if (!targets.length || scanProgress.value) return
  const failed:number[] = []
  let matched = 0
  try {
    for (const [i, e] of targets.entries()) {
      scanProgress.value = '扫描字幕 ' + (i + 1) + '/' + targets.length
      try {
        const data = await cloudSubtitle(e.video_id, 'scan')
        matched += data.matched
      } catch {
        failed.push(e.number)
      }
    }
    if (failed.length) ElMessage.warning('以下集数未完成扫描，请单独重试 ' + failed.join('、'))
    else ElMessage.success('已扫描 ' + targets.length + ' 集，匹配到 ' + matched + ' 条字幕，重复或已移除的字幕已跳过')
  } finally {
    await load()
    scanProgress.value = ''
  }
}
const shows = shallowRef<Summary[]>([])
const detail = shallowRef<Info & { episodes:Episode[], seasons:Season[] }>()
const search = ref('')
const filter = ref('全部')
const loading = ref(false)
const error = ref('')
const saving = ref(false)
const creating = ref(false)
const adding = ref(false)
const draft = ref<Info>()
const season = ref(1)
const skipOpen = ref(false)
const file = ref<Choice>()
const picker = ref()
const batch = ref()
const metadata = ref()
const preview = ref('')
const action = ref<'add' | 'edit' | 'replace'>('add')
const current = shallowRef<Episode>()
const episode = ref({ season:1, number:1, title:'' })
const visible = computed(() => shows.value.filter(s => matchesSeries(s, search.value, filter.value)))
const summary = computed(() => shows.value.find(s => s.id === detail.value?.id))
const seasons = computed(() => Array.from(new Set([
  ...(detail.value?.seasons?.map(s => s.season) || []), ...(detail.value?.episodes.map(e => e.season) || [])
])).sort((a, b) => a - b))
const selectedSeason = computed(() => detail.value?.seasons?.find(s => s.season === season.value))
const rows = computed(() => detail.value?.episodes.filter(e => e.season === season.value) || [])
const onlyMissing = ref(false)
const coverage = computed(() => subtitleCoverage(rows.value))
const missing = computed(() => rows.value.filter(missingSubtitles))
const displayedRows = computed(() => onlyMissing.value && coverage.value.total ? missing.value : rows.value)
function updateSubtitleStatus(videoId:string, subtitles:Episode['subtitles']) {
  const show = detail.value
  if (!show || !subtitles || !show.episodes.some(e => e.video_id === videoId)) return
  const episodes = show.episodes.map(e => e.video_id === videoId ? { ...e, subtitles } : e)
  detail.value = { ...show, episodes }
  const { covered } = subtitleCoverage(episodes)
  shows.value = shows.value.map(s => s.id === show.id ? { ...s, subtitle_covered:covered } : s)
}
const episodeTitle = computed(() => ({ add:'添加分集', edit:'编辑分集', replace:'换绑文件' })[action.value])
let generation = 0
async function load(id = detail.value?.id, preferred = season.value) {
  const version = ++generation
  loading.value = true
  error.value = ''
  try {
    const [list, show] = await Promise.all([listAdminTvSeries(), id ? getAdminTvSeries(id) : undefined])
    if (version !== generation) return
    shows.value = list.items || []
    if (detail.value?.id !== show?.id) onlyMissing.value = false
    detail.value = show
    season.value = seasons.value.includes(preferred) ? preferred : (seasons.value[0] ?? 1)
  } catch (err) {
    if (version === generation) error.value = err instanceof Error ? err.message : '读取剧库失败'
  } finally {
    if (version === generation) loading.value = false
  }
}
function closeSkip(episodesChanged: boolean) {
  skipOpen.value = false
  if (episodesChanged) void load()
}
async function mutate(change: () => Promise<void>) {
  if (saving.value) return
  saving.value = true
  try { await change() }
  catch (err) { ElMessage.error(err instanceof Error ? err.message : '保存失败，请重试') }
  finally { saving.value = false }
}
async function confirm(message:string, label:string) {
  try {
    await confirmAction(message, label, label, label !== '确认季终')
    return true
  } catch { return false }
}
function create() {
  const id = Array.from(crypto.getRandomValues(new Uint8Array(16)), n => n.toString(16).padStart(2, '0')).join('')
  draft.value = { id, title:'', description:'', year:0, completed:false }
  creating.value = true
}
function edit() {
  if (!detail.value) return
  const { id, title, year, description, completed, poster, revision } = detail.value
  draft.value = { id, title, year, description, completed, poster, revision }
  creating.value = true
}
function saveShow() {
  if (!draft.value?.title.trim()) return
  const body = { ...draft.value, year:draft.value.year || 0 }
  if (body.poster && !body.poster.startsWith('/api/v1/tv/art/') && !/^https:\/\/[^/\s]+/i.test(body.poster)) {
    ElMessage.warning('请使用 HTTPS 海报地址')
    return
  }
  return mutate(async () => {
    let id = body.id
    if (body.revision) await editTvSeries(id, body)
    else id = (await createAdminTvSeries(body)).id
    creating.value = false
    search.value = ''
    filter.value = '全部'
    await load(id, body.revision ? season.value : 1)
  })
}
async function remove() {
  const show = detail.value
  if (!show || !await confirm('删除《' + show.title + '》的全部分集、收藏和播放记录，无法恢复。115 原文件会保留。', '删除整剧')) return
  await mutate(async () => {
    await deleteTvSeries(show.id, show.revision)
    detail.value = undefined
    await load()
  })
}
async function toggleEnd() {
  const show = detail.value
  const target = selectedSeason.value
  if (!show || !target) return
  const completed = !target.completed
  if (completed && !await confirm('第 ' + target.season + ' 季已播完。末集看完后，电视可接着播放下一季第一集。', '确认季终')) return
  await mutate(async () => {
    await editTvSeasonEnd(show.id, { revision:show.revision, season:target.season, completed })
    await load(show.id, target.season)
  })
}
function add(row?: Episode, mode: 'add' | 'edit' | 'replace' = 'add') {
  file.value = undefined
  current.value = row
  action.value = mode
  episode.value = { season:season.value, number:row?.number ?? (rows.value.at(-1)?.number ?? 0) + 1, title:row?.title ?? '' }
  adding.value = true
}
function saveEpisode(empty = false) {
  const id = detail.value?.id
  if (!id || (!empty && action.value !== 'edit' && !file.value)) return
  return mutate(async () => {
    if (current.value && action.value !== 'add') {
      const body = episodeRequest(action.value, current.value, episode.value, file.value)
      await editTvEpisode(id, current.value.id, body)
    } else {
      await saveAdminTvEpisode(id, { ...episode.value, empty, token:empty ? '' : file.value?.token })
    }
    adding.value = false
    await load(id, episode.value.season)
    ElMessage.success(empty ? '已保留分集空位' : action.value === 'edit' ? '已保存分集' : '已关联 115 文件')
  })
}
async function changeSource(row:Episode, mode:'unbind'|'invalid') {
  const id = detail.value?.id
  const label = mode === 'unbind' ? '解除关联' : '确认失效'
  const message = mode === 'unbind' ? '保留本集、进度和网盘原片。重扫不会自动恢复此文件。' : '仅在确认原件已失效时标记待修复。登录失效或转码暂不可用时，请先重试播放。'
  if (!id || !await confirm('第 ' + row.number + ' 集 · ' + row.file + '。' + message, label)) return
  await mutate(async () => {
    await editTvEpisode(id, row.id, episodeRequest(mode, row, undefined, undefined))
    await load(id, row.season)
  })
}
onMounted(() => load())

const showProfile = ref(false)
</script>

<template>
  <Layout>
    <template #header-actions>
      <el-button class="refresh-series" aria-label="刷新" :icon="Refresh" :loading="loading" @click="load()" />
      <el-button :icon="FolderOpened" aria-label="批量配集" @click="batch.open(detail?.id, season)"><span class="batch-label">批量配集</span></el-button>
      <el-button type="primary" :icon="Plus" aria-label="添加电视剧" @click="create"><span class="create-label">添加电视剧</span></el-button>
    </template>
    <div class="page-shell">
      <TvSkipGuard v-if="!skipOpen" />
      <el-alert v-if="error" type="error" :title="error" :closable="false" />
      <div class="workspace">
        <SectionCard dense>
          <template #title>全部电视剧 · {{ shows.length }}</template>
          <div class="filters">
            <el-input v-model="search" :prefix-icon="Search" clearable placeholder="搜索剧名" aria-label="搜索剧名" />
            <el-select v-model="filter" aria-label="筛选电视剧">
              <el-option v-for="f in ['全部','连载中','已完结','缺集','缺字幕','待处理']" :key="f" :label="f" :value="f" />
            </el-select>
          </div>
          <div class="series-list">
            <button v-for="s in visible" :key="s.id" type="button" :disabled="saving" :aria-pressed="detail?.id === s.id" @click="load(s.id, 1)">
              <el-image v-if="s.poster" class="poster" :src="s.poster" fit="cover" lazy><template #error><el-icon><VideoCamera /></el-icon></template></el-image>
              <el-icon v-else class="poster"><VideoCamera /></el-icon>
              <span>
                <b :title="s.title">{{ s.title }}</b>
                <small>{{ s.year || '年份未知' }} · {{ s.seasons }} 季 · {{ s.completed ? '已完结' : '连载中' }}</small>
                <small>已关联 {{ s.bound ?? s.ready }} / {{ s.expected || '总数待定' }} · 可试播 {{ s.ready }}</small>
                <small v-if="s.ready" title="按可试播分集统计，含已探测到的原画内嵌轨道">字幕覆盖 {{ s.subtitle_covered ?? '—' }} / {{ s.ready }}</small>
                <small v-if="s.missing || s.repair || s.pending || s.warnings?.length" class="issues">
                  <span v-if="s.missing">缺 {{ s.missing }} 集</span>
                  <span v-if="s.repair">待修复 {{ s.repair }}</span>
                  <span v-if="s.pending">待配集 {{ s.pending }}</span>
                  <span v-if="s.warnings?.length">资料待核对</span>
                </small>
              </span>
            </button>
            <el-empty v-if="!loading && !visible.length" :image-size="58" :description="shows.length ? '没有符合条件的剧' : '还没有电视剧'" />
          </div>
        </SectionCard>
        <SectionCard v-if="detail">
          <template #title><span :title="detail.title">{{ detail.title }} {{ detail.year || '' }}</span></template>
          <template #description>{{ detail.completed ? '已完结' : '连载中' }}<span v-if="detail.first_air_date"> · {{ detail.first_air_date }} 首播</span><span v-if="detail.rating"> · {{ detail.rating.toFixed(1) }} 分</span></template>
          <template #actions><el-button type="primary" :disabled="loading" @click="add()">添加分集</el-button></template>
          <el-alert v-if="detail.warnings?.length" type="warning" :title="detail.warnings.join(' · ')" :closable="false" />
          <div class="series-console work-bar">
            <div class="work-controls">
              <b>分集管理</b>
              <span v-if="summary?.missing" class="issues">缺 {{ summary.missing }} 集</span>
              <el-button v-if="summary?.pending" @click="batch.open(detail.id, season)">待配集 {{ summary.pending }}</el-button>
            </div>
            <el-button :aria-expanded="showProfile" @click="showProfile = !showProfile">{{ showProfile ? '收起资料' : '整剧资料与追更' }}</el-button>
          </div>
          <div v-show="showProfile">
            <div v-if="detail.poster || detail.description || detail.actors?.length || detail.genres?.length || detail.backdrop" class="overview">
              <el-image v-if="detail.poster" class="cover" :src="detail.poster" fit="cover" :preview-src-list="[detail.poster]" alt="电视剧海报"><template #error><el-icon><VideoCamera /></el-icon></template></el-image>
              <div>
                <div v-if="detail.genres?.length">{{ detail.genres.join(' · ') }}</div>
                <small v-if="detail.actors?.length">主演　{{ detail.actors.join('、') }}</small>
                <p v-if="detail.description">{{ detail.description }}</p>
                <el-image v-if="detail.backdrop" class="backdrop" :src="detail.backdrop" fit="cover" :preview-src-list="[detail.backdrop]" alt="电视剧背景"><template #error><el-icon><VideoCamera /></el-icon></template></el-image>
              </div>
            </div>
            <div class="toolbar">
              <el-button :icon="Search" @click="metadata.open(detail)">{{ detail.tmdb_id ? '重新匹配' : '整剧刮削' }}</el-button>
              <el-button @click="edit">编辑资料</el-button>
              <TvWatchInterval v-if="!detail.completed" :key="detail.id" :series-id="detail.id" :title="detail.title"
                :minutes="detail.watch_interval_minutes" :revision="detail.revision" :disabled="loading || saving" @refresh="load()" />
              <small v-else>全剧已完结，已停止自动追更</small>
                <el-button link type="danger" :disabled="saving" @click="remove">删除整剧</el-button>
              </div>
          </div>
          <div v-if="seasons.length" class="toolbar season-bar">
            <el-radio-group v-model="season" class="seasons">
              <el-radio-button v-for="s in seasons" :key="s" :value="s">第 {{ s }} 季</el-radio-button>
            </el-radio-group>
            <el-button v-if="selectedSeason" link type="primary" :disabled="saving" @click="toggleEnd">{{ selectedSeason.completed ? '撤销季终' : '确认季终' }}</el-button>
            <el-button :disabled="loading || saving" @click="skipOpen = true">片头片尾与回放</el-button>
          </div>
          <small v-if="selectedSeason">{{ selectedSeason.title || '第 ' + season + ' 季' }} · {{ selectedSeason.episode_count ? '预计 ' + selectedSeason.episode_count + ' 集' : '总集数待定' }} · {{ selectedSeason.completed ? '已季终' : '未确认季终' }}</small>
          <div v-if="coverage.total" class="toolbar subtitle-tools">
            <strong title="按可试播分集统计，含已探测到的原画内嵌轨道">本季字幕 {{ coverage.covered }} / {{ coverage.total }}</strong>
            <el-checkbox v-model="onlyMissing">只看缺字幕（{{ missing.length }}）</el-checkbox>
            <span v-if="scanProgress" role="status">{{ scanProgress }}</span>
            <template v-else>
              <el-button size="small" type="primary" plain :disabled="!missing.length" @click="scanSeason(true)">批量补字幕</el-button>
              <el-button size="small" @click="scanSeason()">整季匹配字幕</el-button>
            </template>
          </div>
          <el-empty v-if="onlyMissing && coverage.total && !missing.length" description="暂无需要补字幕的分集，扫描中的分集会自动跳过" :image-size="56" />
          <div v-for="row in displayedRows" :key="row.id" class="episode">
            <el-image v-if="row.still || detail.poster" class="still" fit="cover" :src="row.still || detail.poster" alt="分集剧照" lazy><template #error><el-icon><VideoCamera /></el-icon></template></el-image>
            <span class="episode-copy">
              <b :title="row.title">第 {{ row.number }} 集　{{ row.title }}</b>
              <small v-if="row.air_date || row.description" class="synopsis" :title="row.description">{{ row.air_date }} {{ row.description }}</small>
              <small>{{ row.file ? '115 · ' + row.file : '尚未关联文件' }}</small>
              <SubtitleBadges v-if="row.playable" :summary="row.subtitles" cloud @click="subtitleEpisode = row" />
            </span>
            <el-tag :type="row.invalid ? 'danger' : row.playable ? 'success' : row.missing ? 'warning' : 'info'">{{ episodeStatus(row) }}</el-tag>
            <el-button v-if="row.playable" link type="primary" @click="preview = '/videos/' + row.video_id + '/cloud/index.m3u8'">试播</el-button>
            <el-button v-else-if="!row.file" link type="primary" @click="add(row)">补集</el-button>
            <el-button v-else link type="primary" @click="add(row, 'replace')">换绑</el-button>
            <el-dropdown trigger="click">
              <el-button link :icon="MoreFilled" :aria-label="'管理第 ' + row.number + ' 集'" />
              <template #dropdown>
                <el-dropdown-menu>
                  <el-dropdown-item @click="add(row, 'edit')">编辑季集和标题</el-dropdown-item>
                  <el-dropdown-item v-if="row.file" @click="add(row, 'replace')">换绑文件</el-dropdown-item>
                  <el-dropdown-item v-if="row.file && !row.invalid" @click="changeSource(row, 'invalid')">标记文件失效</el-dropdown-item>
                  <el-dropdown-item v-if="row.file" class="danger-menu-item" divided @click="changeSource(row, 'unbind')">解除关联</el-dropdown-item>
                </el-dropdown-menu>
              </template>
            </el-dropdown>
          </div>
          <el-empty v-if="!rows.length" description="还没有分集，添加时可直接指定季号" />
        </SectionCard>
        <SectionCard v-else>
          <el-empty :description="shows.length ? '选择一部电视剧查看分集' : '从 115 网盘关联分集，无需下载原片'">
            <el-button v-if="!shows.length" type="primary" @click="create">创建第一部剧</el-button>
            <el-button @click="batch.open()">批量配集</el-button>
          </el-empty>
        </SectionCard>
      </div>
    </div>
    <el-dialog v-model="creating" :title="draft?.revision ? '编辑资料' : '添加电视剧'" width="min(500px,94vw)" :close-on-click-modal="false">
      <el-form v-if="draft" label-position="top" @submit.prevent="saveShow">
        <el-form-item label="剧名" required><el-input v-model="draft.title" maxlength="150" /></el-form-item>
        <el-form-item label="首播年份"><el-input-number v-model="draft.year" :min="0" :max="9999" :precision="0" :formatter="v => v || ''" placeholder="选填" /></el-form-item>
        <el-form-item label="简介"><el-input v-model="draft.description" type="textarea" :rows="4" maxlength="10000" /></el-form-item>
        <template v-if="draft.revision">
          <el-form-item label="海报地址"><el-input v-model="draft.poster" maxlength="2048" placeholder="HTTPS 图片地址" clearable /></el-form-item>
          <el-checkbox v-model="draft.completed">全剧已完结</el-checkbox>
          <small v-if="draft.completed">完结后会停止本剧所有目录的追更。改回连载中会保留间隔，需手动重新开启。</small>
          <small v-else-if="detail?.completed">原有追更间隔会保留，请在「批量配集」中手动重新开启追更。</small>
          <small>重刮保留手工修改的字段。跨季连播需在分集列表确认季终。</small>
        </template>
      </el-form>
      <template #footer><el-button :disabled="saving" @click="creating=false">取消</el-button><el-button type="primary" :loading="saving" :disabled="!draft?.title.trim()" @click="saveShow">{{ draft?.revision ? '保存' : '创建' }}</el-button></template>
    </el-dialog>
    <el-dialog v-model="adding" :title="episodeTitle + ' · ' + detail?.title" width="min(530px,94vw)" :close-on-click-modal="false">
      <el-form label-position="top">
        <template v-if="action !== 'replace'">
          <div class="numbers">
            <el-form-item label="季号"><el-input-number v-model="episode.season" :min="1" :max="999" :precision="0" /></el-form-item>
            <el-form-item label="集号"><el-input-number v-model="episode.number" :min="1" :max="9999" :precision="0" /></el-form-item>
          </div>
          <el-form-item label="分集标题"><el-input v-model="episode.title" placeholder="选填" maxlength="200" /></el-form-item>
        </template>
        <p v-else class="filename">第 {{ current?.season }} 季第 {{ current?.number }} 集 · {{ current?.file }}<small>新文件核验成功后替换。原件留在 115，播放进度保留。</small></p>
        <el-form-item v-if="action !== 'edit'" label="115 播放文件"><el-button @click="picker.open()">{{ file ? '重新选择' : '从 115 网盘选择' }}</el-button>
          <el-button v-if="file" link type="primary" @click="preview='/admin/cloud-drive/preview/'+file.token+'/index.m3u8'">预览</el-button>
        </el-form-item>
        <p v-if="file" class="filename">{{ file.name }}</p>
      </el-form>
      <template #footer>
        <el-button :disabled="saving" @click="adding=false">取消</el-button>
        <el-button v-if="action === 'add' && !file" :loading="saving" @click="saveEpisode(true)">保留空位</el-button>
        <el-button type="primary" :disabled="action !== 'edit' && !file" :loading="saving" @click="saveEpisode()">{{ action === 'edit' ? '保存分集' : action === 'replace' ? '确认换绑' : '确认关联' }}</el-button>
      </template>
    </el-dialog>
    <el-dialog :model-value="!!subtitleEpisode" append-to-body destroy-on-close width="min(700px,94vw)"
      :title="'第 ' + subtitleEpisode?.season + ' 季第 ' + subtitleEpisode?.number + ' 集 · 字幕管理'" @close="subtitleEpisode = undefined">
      <CloudSubtitles v-if="subtitleEpisode?.video_id" :key="subtitleEpisode.video_id" :video-id="subtitleEpisode.video_id" manage @changed="updateSubtitleStatus" />
    </el-dialog>
    <TvSkipDialog v-if="skipOpen && detail" :key="detail.id + ':' + season"
      :series-id="detail.id" :title="detail.title" :season="season" @close="closeSkip" />
    <TvBatchDialog ref="batch" @changed="load()" />
    <TvMetadataDialog ref="metadata" @changed="load" />
    <CloudPicker ref="picker" selection-only single @selected="files => file=files[0]" />
    <CloudPlayer v-if="preview" :key="preview" :path="preview" @close="preview=''" />
  </Layout>
</template>

<style scoped>
.workspace { display:grid; grid-template-columns:minmax(275px, 30%) minmax(0, 1fr); gap:var(--space-4); align-items:start }
.filters { display:grid; grid-template-columns:minmax(0,1fr) 102px; gap:8px }
.series-list { margin-top:12px; max-height:62vh; overflow:auto }
.series-list button, .episode { display:flex; align-items:center; gap:12px; width:100%; color:var(--text-primary); text-align:left; padding:14px 10px; font:inherit }
.series-list button { border:1px solid transparent; border-radius:var(--radius-md); cursor:pointer; background:transparent }
.series-list button:hover { background:var(--el-fill-color-light) }
.series-list button[aria-pressed=true] { background:var(--el-color-primary-light-9); color:var(--primary-text); border-color:var(--el-color-primary-light-7) }
.poster,.cover,.still,.backdrop { display:grid; place-items:center; flex:none; width:46px; height:68px; border-radius:6px; background:var(--el-fill-color-light) }
.overview { display:flex; align-items:flex-start; gap:14px; overflow-wrap:anywhere; line-height:1.65 }
.overview p { max-width: 44em; margin:6px 0; font-size:var(--text-body); line-height:1.8 }
.cover { width:96px; height:142px }
.still { width:88px; height:52px }
.backdrop { width:128px; height:72px; margin-top:6px }
.toolbar,.issues { display:flex; align-items:center; flex-wrap:wrap; gap:8px }
.toolbar { margin:12px 0 }
.toolbar .el-button + .el-button { margin-left:0 }
.subtitle-tools { font-size:13px; gap:12px }
.subtitle-tools .el-checkbox { margin-right:auto }
.season-bar { justify-content:space-between; border-top:1px solid var(--line-soft); padding-top:16px }
.episode { border-bottom:1px solid var(--line-soft); padding-inline:0 }
.episode-copy, .series-list button > span { flex:1; min-width:0; overflow-wrap:anywhere }
small { display:block; margin-top:6px; color:var(--text-secondary); font-size:var(--text-small); line-height:1.6 }
.issues { color:var(--el-color-warning-dark-2) }
.synopsis { overflow:hidden; text-overflow:ellipsis; white-space:nowrap }
.numbers { display:flex; flex-wrap:wrap; gap:12px }
.filename { overflow-wrap:anywhere }
.seasons { gap:6px 0 }
.season-bar .seasons { margin-right:auto }
@media(max-width:520px) { .create-label,.refresh-series,.batch-label,.still { display:none } .episode { gap:6px } .cover { width:66px; height:98px } }
@media(max-width:780px) { .workspace { grid-template-columns:1fr } .series-list { max-height:28vh } }

.series-console { margin:4px 0 12px; border-block:1px solid var(--line-soft); padding:10px 0; }
.series-console b { font-weight:550; }
</style>
