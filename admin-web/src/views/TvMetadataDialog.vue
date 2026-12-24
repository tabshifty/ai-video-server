<script setup lang="ts">
import { ref, shallowRef } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Search, Picture } from '@element-plus/icons-vue'
import { searchTvMetadata, scrapeTvMetadata } from '../api/tvMetadata'

type Target = { id: string, title: string, year: number, tmdb_id?: number, revision?: number }
type Candidate = { tmdb_id: number, title: string, year: number, original_title: string, poster?: string, series_id?: string }
const emit = defineEmits<{ changed: [id: string] }>()
const target = shallowRef<Target>()
const visible = ref(false)
const loading = ref(false)
const saving = ref(false)
const error = ref('')
const title = ref('')
const year = ref<number>()
const tmdb = ref<number>()
const items = shallowRef<Candidate[]>([])
let version = 0

function open(show: Target) {
  target.value = show
  title.value = show.title
  year.value = show.year || undefined
  tmdb.value = undefined
  items.value = []
  visible.value = true
  search()
}
async function search() {
  const current = ++version
  loading.value = true
  items.value = []
  error.value = ''
  try {
    const result = await searchTvMetadata(tmdb.value ? { tmdb_id: tmdb.value } : { title: title.value, year: year.value })
    if (current === version) items.value = result.items || []
  } catch (err) {
    if (current === version) error.value = err instanceof Error ? err.message : '查询未成功，可稍后再试'
  } finally {
    if (current === version) loading.value = false
  }
}
function showExisting(id: string) {
  visible.value = false
  emit('changed', id)
}
async function confirm(id: number, missingOnly = false) {
  const current = target.value
  if (saving.value || !current) return
  if (current.tmdb_id && current.tmdb_id !== id) {
    try {
      await ElMessageBox.confirm('将改用新的整剧资料，清理原匹配自动生成的空位。手工编辑、文件和播放记录会保留。', '纠正匹配', { confirmButtonText: '确认改配', cancelButtonText: '取消' })
    } catch { return }
  }
  saving.value = true
  error.value = ''
  try {
    const result = await scrapeTvMetadata(current.id, { revision: current.revision, tmdb_id: id, missing_only: missingOnly })
    if (result.warnings?.length) ElMessage.warning('资料已保存，部分季集需要核对')
    else ElMessage.success('已更新整剧资料')
    showExisting(current.id)
  } catch (err) { error.value = err instanceof Error ? err.message : '刮削未成功，可稍后再试' }
  finally { saving.value = false }
}
defineExpose({ open })
</script>

<template>
  <el-dialog v-model="visible" width="min(660px,94vw)" :title="'整剧刮削 · ' + target?.title" :close-on-click-modal="false" :close-on-press-escape="!saving" :show-close="!saving">
    <div v-if="target?.tmdb_id" class="current">
      <span>已匹配 TMDB #{{ target.tmdb_id }}</span>
      <el-button link type="primary" :disabled="saving" @click="confirm(target.tmdb_id, true)">补齐缺少的季</el-button>
      <el-button link type="primary" :disabled="saving" @click="confirm(target.tmdb_id)">整剧重刮</el-button>
    </div>
    <form class="criteria" @submit.prevent="search">
      <el-input v-model="title" :disabled="!!tmdb || saving" maxlength="150" placeholder="剧名" aria-label="搜索电视剧资料" />
      <el-input-number v-model="year" :disabled="!!tmdb || saving" :precision="0" :min="1" :max="9999" :controls="false" placeholder="年份" aria-label="搜索年份" />
      <el-input-number v-model="tmdb" :disabled="saving" :precision="0" :min="1" :controls="false" placeholder="或 TMDB 编号" aria-label="TMDB 电视剧编号" />
      <el-button native-type="submit" type="primary" :loading="loading" :icon="Search" :disabled="saving || (!tmdb && !title.trim())">搜索</el-button>
    </form>
    <el-alert v-if="error" type="warning" :title="error" :closable="false" />
    <div v-loading="saving" element-loading-text="正在按季补齐资料" class="results">
      <div v-for="item in items" :key="item.tmdb_id" class="candidate">
        <el-image class="cover" :src="item.poster" fit="cover">
          <template #error><el-icon><Picture /></el-icon></template>
        </el-image>
        <div>
          <strong>{{ item.title }}</strong>
          <small>{{ item.original_title || '原名未知' }}</small>
          <small>{{ item.year || '年份未知' }} · TMDB #{{ item.tmdb_id }}</small>
        </div>
        <el-button v-if="item.series_id && item.series_id !== target?.id" @click="showExisting(item.series_id)">查看已有剧</el-button>
        <el-button v-else :disabled="saving" @click="confirm(item.tmdb_id)">{{ item.tmdb_id === target?.tmdb_id ? '重新刮削' : '确认匹配' }}</el-button>
      </div>
      <el-empty v-if="!items.length && !error && !loading" description="未找到候选，可更换剧名或按编号查找" :image-size="50" />
    </div>
  </el-dialog>
</template>

<style scoped>
.criteria { display:grid; grid-template-columns:minmax(0,1fr) 76px 128px auto; gap:8px; margin-bottom:12px }
.criteria .el-input-number { width:100% }
.results { max-height:46vh; overflow:auto; min-height:84px }
.current,.candidate { display:flex; align-items:center; gap:12px; margin-bottom:12px }
.current { flex-wrap:wrap }
.current span,.candidate div:nth-child(2) { flex:1; min-width:0; overflow-wrap:anywhere }
.candidate { padding-bottom:12px; border-bottom:1px solid var(--line-soft) }
.cover { width:50px; height:74px; border-radius:6px; display:grid; place-items:center; background:var(--el-fill-color-light) }
small { display:block; margin-top:4px; color:var(--text-secondary) }
@media (max-width:560px) { .criteria { grid-template-columns:minmax(0,1fr) 100px } }
</style>
