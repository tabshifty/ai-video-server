<script setup>
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import Layout from '../components/Layout.vue'
import Toolbar from '../components/base/Toolbar.vue'
import SectionCard from '../components/base/SectionCard.vue'
import AdminTablePagination from '../components/AdminTablePagination.vue'
import AVCollectionCover from '../components/AVCollectionCover.vue'
import AVCollectionMembers from './AVCollectionMembers.vue'
import { deleteAVCollection, listAVCollections, saveAVCollection } from '../api/avCollections'

const query = reactive({ page: 1, page_size: 20, q: '', active: '' })
const rows = ref([])
const total = ref(0)
const loading = ref(false)
const saving = ref(false)
const error = ref('')
const editing = ref(null)
const current = ref(null)
const file = ref(null)
const preview = ref('')
const reading = ref(false)
let revision = 0

async function load(page = query.page) {
  const request = ++revision
  query.page = page
  loading.value = true
  error.value = ''
  try {
    const data = await listAVCollections({ ...query })
    if (request !== revision) return
    if (!data.items.length && page > 1) return load(1)
    rows.value = data.items
    total.value = data.total_count
  } catch (e) {
    if (request === revision) error.value = e.message || '加载失败'
  } finally {
    if (request === revision) loading.value = false
  }
}

function edit(row = {}) {
  const { id, title = '', description = '', active = true, sort_order = 0, poster_url } = row
  editing.value = { id, title, description, active, sort_order, poster_url, cover_action: '' }
  preview.value = ''
  reading.value = false
}

function chooseFile(event) {
  const selected = event.target.files[0]
  reading.value = false
  if (!selected) return
  if (!['image/png', 'image/jpeg'].includes(selected.type) || selected.size > 2 * 1024 ** 2) {
    event.target.value = ''
    ElMessage.warning('请选择不超过 2 MB 的 JPG 或 PNG 图片')
    return
  }
  const form = editing.value
  const reader = new FileReader()
  reading.value = true
  reader.onerror = () => {
    if (editing.value !== form || file.value?.files[0] !== selected) return
    reading.value = false
    ElMessage.error('封面读取失败，请重新选择')
  }
  reader.onload = () => {
    if (editing.value !== form || file.value?.files[0] !== selected) return
    reading.value = false
    preview.value = reader.result
    form.cover_action = 'upload'
    form.cover_data = reader.result.split(',')[1]
  }
  reader.readAsDataURL(selected)
}

function resetCover() {
  editing.value.cover_action = 'auto'
  delete editing.value.cover_data
  preview.value = ''
  reading.value = false
  file.value.value = ''
}

async function save() {
  if (reading.value || saving.value) return
  const { id, poster_url, ...body } = editing.value
  if (!body.title.trim()) return ElMessage.warning('请填写合集标题')
  saving.value = true
  try {
    await saveAVCollection(id, body)
    editing.value = null
    ElMessage.success('合集已保存')
    await load(id ? query.page : 1)
  } catch (e) {
    ElMessage.error(e.message || '保存失败')
  } finally {
    saving.value = false
  }
}

async function remove(row) {
  try {
    await ElMessageBox.confirm(`删除「${row.title}」将解除全部关联，原影片会保留。`, '删除合集', { type: 'warning' })
    await deleteAVCollection(row.id)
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
      <el-button v-if="current" @click="current = null; load()">返回合集列表</el-button>
      <el-button v-else type="primary" @click="edit()">新建合集</el-button>
    </template>
    <AVCollectionMembers v-if="current" :collection="current" />
    <div v-else class="page-shell" data-density="compact">
      <Toolbar>
        <template #filters>
          <el-input v-model="query.q" class="toolbar-search" clearable placeholder="搜索合集标题" @keyup.enter="load(1)" @clear="load(1)" />
          <el-select v-model="query.active" class="toolbar-select" aria-label="合集状态" @change="load(1)">
            <el-option label="全部状态" value="" />
            <el-option label="启用" value="1" />
            <el-option label="停用" value="0" />
          </el-select>
        </template>
        <template #actions><el-button @click="load(1)">查询</el-button></template>
      </Toolbar>
      <el-alert v-if="error" type="error" :closable="false" :title="error" />
      <SectionCard>
        <template #description>电视仅展示已启用且有可播放影片的合集，排序值越大越靠前。</template>
        <div class="table-wrap">
          <el-table v-loading="loading" :data="rows" row-key="id" empty-text="暂无合集">
            <el-table-column label="封面" width="112">
              <template #default="{ row }"><AVCollectionCover :url="row.poster_url" /></template>
            </el-table-column>
            <el-table-column label="合集标题" prop="title" min-width="160" show-overflow-tooltip />
            <el-table-column label="可播放 / 总数" width="125">
              <template #default="{ row }">{{ row.video_count }} / {{ row.member_count }}</template>
            </el-table-column>
            <el-table-column label="排序" prop="sort_order" width="80" />
            <el-table-column label="状态" width="85">
              <template #default="{ row }"><el-tag :type="row.active ? 'success' : 'info'">{{ row.active ? '启用' : '停用' }}</el-tag></template>
            </el-table-column>
            <el-table-column label="操作" width="205">
              <template #default="{ row }">
                <el-button link type="primary" @click="current = row">管理影片</el-button>
                <el-button link type="primary" @click="edit(row)">编辑</el-button>
                <el-button link type="danger" @click="remove(row)">删除</el-button>
              </template>
            </el-table-column>
          </el-table>
        </div>
        <AdminTablePagination v-model:page-size="query.page_size" :current-page="query.page" :total="total" @current-change="load" @size-change="load(1)" />
      </SectionCard>
    </div>
    <el-dialog :model-value="!!editing" width="min(540px, 94vw)" :title="editing?.id ? '编辑合集' : '新建合集'" @close="editing = null">
      <el-form v-if="editing" label-position="top" @submit.prevent="save">
        <el-form-item label="合集标题" required><el-input v-model="editing.title" maxlength="120" /></el-form-item>
        <el-form-item label="简介"><el-input v-model="editing.description" type="textarea" maxlength="2000" /></el-form-item>
        <el-form-item label="封面">
          <div class="cover-options">
            <img v-if="preview" :src="preview" width="120" alt="新封面" />
            <AVCollectionCover v-else-if="editing.poster_url && !editing.cover_action" :url="editing.poster_url" />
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
        <el-button type="primary" :loading="saving" :disabled="reading" @click="save">保存</el-button>
      </template>
    </el-dialog>
  </Layout>
</template>

<style scoped>
.cover-options { display: grid; gap: 8px; max-width: 100%; line-height: 1.5; }
.cover-options input { width: 100%; }
</style>
