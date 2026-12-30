<script setup lang="ts">
import MediaShelf from '../components/base/MediaShelf.vue'
import { confirmAction } from '../utils/confirmAction'
import { onMounted, onUnmounted, reactive, ref, shallowRef } from 'vue'
import { ElMessage } from 'element-plus'
import Layout from '../components/Layout.vue'
import Toolbar from '../components/base/Toolbar.vue'
import SectionCard from '../components/base/SectionCard.vue'
import AdminTablePagination from '../components/AdminTablePagination.vue'
import FilmCollectionCover from '../components/FilmCollectionCover.vue'
import FilmCollectionMembers from './FilmCollectionMembers.vue'
import { filmCollections, type FilmKind, type FilmCollection, type CollectionForm } from '../api/filmCollections'

const props = defineProps<{ kind: FilmKind }>()
const movie = props.kind === 'movie'
const api = filmCollections(props.kind)
const narrow = window.matchMedia('(max-width: 56rem)')
const compact = ref(movie && narrow.matches)
const updateWidth = () => { compact.value = movie && narrow.matches }
onMounted(() => narrow.addEventListener('change', updateWidth))
onUnmounted(() => narrow.removeEventListener('change', updateWidth))

const query = reactive({ page: 1, page_size: 20, q: '', active: '' })
const rows = shallowRef<FilmCollection[]>([])
const total = ref(0)
const loading = ref(false)
const saving = ref(false)
const error = ref('')
const editing = ref<(CollectionForm & { id?: string, poster_url?: string }) | null>(null)
const current = shallowRef<FilmCollection | null>(null)
const file = ref<HTMLInputElement | null>(null)
const preview = ref('')
const reading = ref(false)
let revision = 0

async function load(page = query.page) {
  const request = ++revision
  query.page = page
  loading.value = true
  error.value = ''
  try {
    const data = await api.list({ ...query })
    if (request !== revision) return
    if (!data.items.length && page > 1) return load(1)
    rows.value = data.items
    total.value = data.total_count
  } catch (e) {
    if (request === revision) error.value = e instanceof Error ? e.message : '加载失败'
  } finally {
    if (request === revision) loading.value = false
  }
}

function edit(row: Partial<FilmCollection> = {}) {
  const { id, title = '', description = '', active = true, sort_order = 0, poster_url } = row
  editing.value = { id, title, description, active, sort_order, poster_url, cover_action: '' }
  preview.value = ''
  reading.value = false
}

function chooseFile(event: Event) {
  const input = event.target as HTMLInputElement
  const selected = input.files?.[0]
  reading.value = false
  if (!selected || !editing.value) return
  if (!['image/png', 'image/jpeg'].includes(selected.type) || selected.size > 2 * 1024 ** 2) {
    input.value = ''
    ElMessage.warning('请选择不超过 2 MB 的 JPG 或 PNG 图片')
    return
  }
  const form = editing.value
  const reader = new FileReader()
  reading.value = true
  reader.onerror = () => {
    if (editing.value !== form || file.value?.files?.[0] !== selected) return
    reading.value = false
    ElMessage.error('封面读取失败，请重新选择')
  }
  reader.onload = () => {
    if (editing.value !== form || file.value?.files?.[0] !== selected) return
    reading.value = false
    preview.value = String(reader.result)
    form.cover_action = 'upload'
    form.cover_data = preview.value.split(',')[1]
  }
  reader.readAsDataURL(selected)
}

function resetCover() {
  if (!editing.value) return
  editing.value.cover_action = 'auto'
  delete editing.value.cover_data
  preview.value = ''
  reading.value = false
  if (file.value) file.value.value = ''
}

async function save() {
  if (!editing.value || reading.value || saving.value) return
  const { id, poster_url, ...body } = editing.value
  body.title = body.title.trim()
  if (!body.title) return ElMessage.warning('请填写合集标题')
  saving.value = true
  try {
    const saved = await api.save(id, body)
    editing.value = null
    ElMessage.success('合集已保存')
    if (movie && !id) {
      const { title, description, sort_order, active } = body
      current.value = { id: saved.id, title, description, sort_order, active, member_count: 0, video_count: 0 }
      return
    }
    await load(id ? query.page : 1)
  } catch (e) {
    ElMessage.error(e instanceof Error ? e.message : '保存失败')
  } finally {
    saving.value = false
  }
}

async function remove(row: FilmCollection) {
  try {
    await confirmAction(`删除「${row.title}」将解除 ${row.member_count} 条影片关联。原影片保留，合集和关联无法自动恢复。`, '删除合集')
    await api.remove(row.id)
    ElMessage.success('合集已删除')
    await load()
  } catch (e) {
    if (e instanceof Error) ElMessage.error(e.message)
  }
}

onMounted(() => load())
</script>

<template>
  <Layout>
    <template #header-actions>
      <el-button v-if="current" @click="current = null; load()">{{ compact ? '返回列表' : '返回合集列表' }}</el-button>
      <el-button v-else type="primary" @click="edit()">{{ movie && !compact ? '新建电影合集' : '新建合集' }}</el-button>
    </template>
    <FilmCollectionMembers v-if="current" :collection="current" :kind="kind" :compact="compact" />
    <div v-else class="page-shell" data-density="compact">
      <Toolbar>
        <template #filters>
          <el-input v-model="query.q" class="toolbar-search" clearable placeholder="搜索合集标题" @keyup.enter="load(1)" @clear="load(1)" />
          <el-select v-model="query.active" class="toolbar-select" aria-label="合集状态" placeholder="全部状态" @change="load(1)">
            <el-option label="全部状态" value="" />
            <el-option label="启用" value="1" />
            <el-option label="停用" value="0" />
          </el-select>
        </template>
        <template #actions><el-button @click="load(1)">查询</el-button></template>
      </Toolbar>
      <el-alert v-if="error" type="error" :closable="false" :title="error" />
      <SectionCard :dense="compact">
        <template #description>
          <template v-if="movie">启用且有可播放电影的合集会显示在电视「全部电影 → 电影合集」中。</template>
          <template v-else>这里仅管理 AV 合集。电视仅展示已启用且有可播放影片的合集。</template>
          排序值越大越靠前。
        </template>
        <MediaShelf :rows="rows" :loading="loading" :kind="movie ? 'movie' : 'av'" :label="movie ? '电影合集' : 'AV 合集'">
          <template #default="{ row }">可播放 {{ row.video_count }} / {{ row.member_count }} 部</template>
          <template #actions="{ row }">
            <el-button link type="primary" @click="current = row">管理影片</el-button>
            <el-button link type="primary" @click="edit(row)">编辑</el-button>
            <el-button link type="danger" @click="remove(row)">删除</el-button>
          </template>
          <template #table>
            <div class="table-wrap">
              <el-table v-loading="loading" :data="rows" row-key="id" :empty-text="query.q || query.active ? '未找到匹配合集，请调整筛选' : '暂无合集。点击右上角新建合集，再添加影片'">
                <el-table-column v-if="!compact" label="封面" :width="movie ? 84 : 112">
                  <template #default="{ row }"><FilmCollectionCover :portrait="movie" :url="row.poster_url" /></template>
                </el-table-column>
                <el-table-column v-if="compact" label="电影合集" min-width="124">
                  <template #default="{ row }">
                    <strong>{{ row.title }}</strong>
                    <div>{{ row.active ? '启用' : '停用' }} · 排序 {{ row.sort_order }}</div>
                    <div>可播放 {{ row.video_count }} / {{ row.member_count }}</div>
                  </template>
                </el-table-column>
                <el-table-column v-else label="合集标题" prop="title" min-width="160" show-overflow-tooltip />
                <el-table-column v-if="!compact" label="可播放 / 总数" width="125">
                  <template #default="{ row }">{{ row.video_count }} / {{ row.member_count }}</template>
                </el-table-column>
                <el-table-column v-if="!compact" label="排序" prop="sort_order" width="80" />
                <el-table-column v-if="!compact" label="状态" width="85">
                  <template #default="{ row }"><el-tag :type="row.active ? 'success' : 'info'">{{ row.active ? '启用' : '停用' }}</el-tag></template>
                </el-table-column>
                <el-table-column label="操作" :width="compact ? 94 : 205">
                  <template #default="{ row }">
                    <div :class="{ 'stacked-actions': compact }">
                      <el-button link type="primary" @click="current = row">管理影片</el-button>
                      <el-button link type="primary" @click="edit(row)">编辑</el-button>
                      <el-button link type="danger" @click="remove(row)">删除</el-button>
                    </div>
                  </template>
                </el-table-column>
              </el-table>
            </div>
          </template>
        </MediaShelf>
        <AdminTablePagination v-model:page-size="query.page_size" :show-page-sizes="!compact" :layout="compact ? 'prev, next' : undefined"
          :current-page="query.page" :total="total" @current-change="load" @size-change="load(1)" />
      </SectionCard>
    </div>
    <el-dialog :model-value="!!editing" width="min(540px, 94vw)" :title="editing?.id ? '编辑合集' : movie ? '新建电影合集' : '新建合集'" @close="editing = null">
      <el-form v-if="editing" label-position="top" @submit.prevent="save">
        <el-form-item label="合集标题" required><el-input v-model="editing.title" maxlength="120" /></el-form-item>
        <el-form-item label="简介"><el-input v-model="editing.description" type="textarea" maxlength="2000" /></el-form-item>
        <el-form-item label="封面">
          <div class="cover-options">
            <img v-if="preview" :src="preview" width="120" alt="新封面" />
            <FilmCollectionCover v-else-if="editing.poster_url && !editing.cover_action" :portrait="movie" :url="editing.poster_url" />
            <input ref="file" type="file" aria-label="上传封面" accept="image/png,image/jpeg" @change="chooseFile" />
            <el-button link type="primary" @click="resetCover">自动取最新可播放影片海报</el-button>
            <small>支持 2 MB 以内、最大 4096 × 4096 的 JPG、PNG，也可以在管理影片中指定海报。</small>
          </div>
        </el-form-item>
        <el-form-item label="排序"><el-input-number v-model="editing.sort_order" :precision="0" :min="-999999" :max="999999" /></el-form-item>
        <el-form-item label="启用"><el-switch v-model="editing.active" /></el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="editing = null">取消</el-button>
        <el-button type="primary" :loading="saving" :disabled="reading" @click="save">{{ movie && !editing?.id ? '保存并选片' : '保存' }}</el-button>
      </template>
    </el-dialog>
  </Layout>
</template>

<style scoped>
.cover-options { display: grid; gap: 8px; max-width: 100%; line-height: 1.5; }
.cover-options input { width: 100%; }
.stacked-actions { display: grid; justify-items: start; }
.stacked-actions .el-button { min-height: 38px; margin: 0; }
</style>
