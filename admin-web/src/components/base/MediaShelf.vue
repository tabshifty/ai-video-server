<script setup lang="ts">
import { ref, watch } from 'vue'
import { ArrowDown, Collection, Picture, User } from '@element-plus/icons-vue'
import { getAdminImages, getAdminVideos } from '../../api/admin'
import FilmCollectionCover from '../FilmCollectionCover.vue'
import { formatAdminDateTime } from '../../utils/dateTime'
import ShelfImage from './ShelfImage.vue'

type RecordItem = {
  id: string; cover_image_id?: string; cover_url?: string; avatar_url?: string; poster_url?: string
  title?: string; name?: string; active: boolean; updated_at?: string; sort_order?: number
}
const props = defineProps<{
  kind: 'actor' | 'movie' | 'av' | 'short' | 'image'
  rows: RecordItem[]
  label: string
  loading: boolean
}>()
const selected = ref<string>()
const memberSummary = ref('')
// 列表没有成员总数。按需查询当前合集，快速切换时忽略先前响应。
watch(() => selected.value, async (collection_id, _, onCleanup) => {
  memberSummary.value = ''
  const image = props.kind === 'image'
  if (!collection_id || (!image && props.kind !== 'short')) return
  let stale = false
  onCleanup(() => { stale = true })
  memberSummary.value = '正在统计…'
  try {
    const params = { page: 1, page_size: 1, collection_id }
    const result = image
      ? await getAdminImages({ ...params, active: 1 })
      : await getAdminVideos({ ...params, type: 'short' })
    if (!stale) memberSummary.value = image ? '启用图片 ' + result.total_count + ' 张' : '短视频 ' + result.total_count + ' 部'
  } catch {
    if (!stale) memberSummary.value = '成员数量暂不可用'
  }
})
const table = ref(false)
watch(() => props.rows, () => { selected.value = undefined })
</script>

<template>
  <section class="work-stack" :class="'shelf-' + kind" :aria-label="label">
    <div class="work-bar">
      <h2>{{ label }} <small>本页 {{ rows.length }} 项</small></h2>
      <div class="work-mode" aria-label="浏览方式">
        <button type="button" :aria-pressed="!table" @click="table = false">卡片</button>
        <button type="button" :aria-pressed="table" @click="table = true">表格</button>
      </div>
    </div>
    <slot v-if="table || !rows.length" name="table" />
    <div v-else v-loading="loading" class="shelf">
      <article v-for="row in rows" :key="row.id" :class="{ selected: row.id === selected }">
        <button class="item" :aria-expanded="row.id === selected" @click="selected = selected === row.id ? undefined : row.id">
          <span class="art">
            <FilmCollectionCover v-if="kind === 'movie' || kind === 'av'" :portrait="kind === 'movie'" :url="row.poster_url" />
            <span v-else-if="kind === 'actor' && !row.avatar_url" class="initial">{{ Array.from(row.name || '?')[0] }}</span>
            <ShelfImage v-else :image-id="row.cover_image_id" :url="row.avatar_url || row.cover_url"
              :icon="kind === 'actor' ? User : kind === 'image' ? Picture : Collection" />
          </span>
          <span class="caption">
            <strong :title="row.title || row.name">{{ row.title || row.name }}</strong>
            <span class="info"><slot :row="row" /></span>
            <span class="state">
              <span><i class="shelf-dot" :class="{ active: row.active }" />{{ row.active ? '启用' : '停用' }}</span>
              <span>{{ selected === row.id ? '收起' : '管理' }} <el-icon><ArrowDown /></el-icon></span>
            </span>
          </span>
        </button>
        <div v-if="selected === row.id" class="more">
          <div class="work-controls"><slot name="actions" :row="row" /></div>
          <strong>{{ row.title || row.name }}</strong>
          <span v-if="memberSummary" role="status">{{ memberSummary }}</span>
          <slot name="details" :row="row" />
          <span v-if="row.sort_order != null">排序 {{ row.sort_order }}</span>
          <time v-if="row.updated_at">更新于 {{ formatAdminDateTime(row.updated_at) }}</time>
        </div>
      </article>
    </div>
  </section>
</template>

<style scoped>
.shelf { display:grid; grid-template-columns:repeat(auto-fill,minmax(min(100%,190px),1fr)); gap:18px; align-items:start; margin-bottom:18px; }
.shelf-actor .shelf { grid-template-columns:repeat(auto-fill,minmax(min(100%,275px),1fr)); }
.shelf-movie .shelf { grid-template-columns:repeat(auto-fill,minmax(min(100%,160px),1fr)); }
article { min-width:0; border:1px solid var(--line-soft); border-radius:var(--radius-md); background:var(--bg-surface); overflow:hidden; }
article.selected, article:hover { border-color:var(--line-focus); }
.item { width:100%; min-width:0; display:grid; grid-template-columns:minmax(0,1fr); text-align:left; background:none; cursor:pointer; color:inherit; border:0; padding:0; }
.item:focus-visible { outline-offset:-3px; }
.art { display:flex; align-items:center; justify-content:center; background:var(--bg-surface-muted); aspect-ratio:16/9; overflow:hidden; }
.art :deep(.cover) { width:100%; height:100%; min-width:0; min-height:0; object-fit:cover; border-radius:0; }
.shelf-movie .art { aspect-ratio:2/3; }
.shelf-image .art { aspect-ratio:4/3; }
.shelf-actor .item { grid-template-columns:72px minmax(0,1fr); align-items:center; padding-left:14px; }
.shelf-actor .art { aspect-ratio:1; border-radius:50%; }
.caption, .more { display:grid; gap:6px; padding:14px; color:var(--text-secondary); font-size:var(--text-small); }
.caption > * { overflow:hidden; white-space:nowrap; text-overflow:ellipsis; }
strong { font-size:var(--text-body); color:var(--text-primary); font-weight:600; }
.initial { font-size:24px; font-weight:550; color:var(--text-secondary); }
.state span:last-child { color:var(--primary-text); }
.state .el-icon { vertical-align:middle; }
[aria-expanded=true] .state .el-icon { transform:rotate(180deg); }
.state { display:flex; align-items:center; justify-content:space-between; font-size:var(--text-caption); color:var(--text-muted); }
.shelf-dot { display:inline-block; margin-right:6px; background:currentColor; border-radius:50%; width:6px; height:6px; vertical-align:middle; }
.shelf-dot.active { color:var(--el-color-success); }
.more { border-top:1px solid var(--line-soft); overflow-wrap:anywhere; }
.more :deep(.el-button) { margin:0; min-height:32px; }
@media(max-width:48rem) {
  .shelf, .shelf-movie .shelf { grid-template-columns:repeat(auto-fill,minmax(min(100%,138px),1fr)); gap:10px; }
  .caption, .more { padding:10px; }
}
</style>
