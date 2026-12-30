<script setup>
import MediaShelf from '../components/base/MediaShelf.vue'
import { confirmAction } from '../utils/confirmAction'
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import AdminTablePagination from '../components/AdminTablePagination.vue'
import EmptyCollectionCleanupButton from '../components/EmptyCollectionCleanupButton.vue'
import Layout from '../components/Layout.vue'
import AdminDrawerHeader from '../components/base/AdminDrawerHeader.vue'
import Toolbar from '../components/base/Toolbar.vue'
import SectionCard from '../components/base/SectionCard.vue'
import EmptyState from '../components/base/EmptyState.vue'
import StatusIndicator from '../components/base/StatusIndicator.vue'
import { formatAdminDateTime } from '../utils/dateTime'
import { shouldShowCrudCollectionSkeleton } from './crudCollectionState'
import {
  createAdminCollection,
  deleteAdminCollection,
  getAdminCollections,
  updateAdminCollection
} from '../api/admin'

const loading = ref(false)
const loaded = ref(false)
const loadError = ref('')
const list = ref([])
const total = ref(0)
const dialogVisible = ref(false)
const saving = ref(false)
const editingID = ref('')

const query = reactive({
  page: 1,
  page_size: 20,
  q: '',
  active: '1'
})

const form = reactive(createEmptyForm())

const initialLoading = computed(() => shouldShowCrudCollectionSkeleton({
  loading: loading.value,
  rowCount: list.value.length
}))
const hasFilters = computed(() => String(query.q || '').trim() !== '' || String(query.active || '') !== '')

function createEmptyForm() {
  return {
    name: '',
    description: '',
    cover_url: '',
    sort_order: 0,
    active: true
  }
}

function extractErrorMessage(error, fallback) {
  const responseMsg = error?.response?.data?.msg
  if (typeof responseMsg === 'string' && responseMsg.trim() !== '') {
    return responseMsg.trim()
  }
  const message = error?.message
  if (typeof message === 'string' && message.trim() !== '') {
    return message.trim()
  }
  return fallback
}

function formatDateTime(value) {
  return formatAdminDateTime(value, '--')
}

function buildListParams() {
  const params = {
    page: query.page,
    page_size: query.page_size,
    q: query.q
  }
  if (query.active === '1') {
    params.active = 1
  } else if (query.active === '0') {
    params.active = 0
  }
  return params
}

function resetForm() {
  Object.assign(form, createEmptyForm())
}

function normalizeSortOrder(raw) {
  const value = Number(raw)
  if (!Number.isFinite(value)) return 0
  return Math.trunc(value)
}

function buildPayloadFromForm() {
  return {
    name: form.name?.trim() || '',
    description: form.description?.trim() || '',
    cover_url: form.cover_url?.trim() || '',
    sort_order: normalizeSortOrder(form.sort_order),
    active: !!form.active
  }
}

function applyFilters() {
  query.page = 1
  load()
}

let loadSequence = 0

async function load() {
  const sequence = ++loadSequence
  loadError.value = ''
  loading.value = true
  try {
    const data = await getAdminCollections(buildListParams())
    if (sequence !== loadSequence) return
    list.value = data.items || []
    total.value = data.total_count || 0
  } catch (error) {
    if (sequence !== loadSequence) return
    loadError.value = extractErrorMessage(error, '加载合集列表失败')
  } finally {
    if (sequence === loadSequence) {
      loaded.value = true
      loading.value = false
    }
  }
}

function resetFilters() {
  query.page = 1
  query.q = ''
  query.active = ''
  load()
}

function openCreate() {
  editingID.value = ''
  resetForm()
  dialogVisible.value = true
}

function openEdit(row) {
  editingID.value = row.id
  Object.assign(form, {
    name: row.name || '',
    description: row.description || '',
    cover_url: row.cover_url || '',
    sort_order: typeof row.sort_order === 'number' ? row.sort_order : 0,
    active: !!row.active
  })
  dialogVisible.value = true
}

async function save() {
  if (!form.name || !form.name.trim()) {
    ElMessage.warning('请输入合集名称')
    return
  }
  saving.value = true
  try {
    const payload = buildPayloadFromForm()
    if (editingID.value) {
      await updateAdminCollection(editingID.value, payload)
      ElMessage.success('合集已更新')
    } else {
      await createAdminCollection(payload)
      ElMessage.success('合集已创建')
    }
    dialogVisible.value = false
    await load()
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '保存合集失败'))
  } finally {
    saving.value = false
  }
}

async function doDelete(row) {
  const title = row?.name || '该合集'
  try {
    await confirmAction(`删除短视频合集「${title}」将解除全部关联。原视频保留，合集和关联无法自动恢复。`, '删除合集')
  } catch (error) {
    if (error === 'cancel' || error === 'close') {
      return
    }
    ElMessage.error('删除确认失败，请重试')
    return
  }

  try {
    const result = await deleteAdminCollection(row.id)
    const detached = Number(result?.detached_videos || 0)
    ElMessage.success(`已删除合集，解除 ${detached} 个视频关联（视频未删除）`)
    await load()
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '删除合集失败'))
  }
}

function setPageSize(size) {
  query.page_size = Number(size) || query.page_size
  query.page = 1
  load()
}

onMounted(load)

function onCleanupCompleted() {
  query.page = 1
  load()
}
</script>

<template>
  <Layout>
    <template #header-actions>
      <EmptyCollectionCleanupButton kind="video" @completed="onCleanupCompleted" />
      <el-button :loading="loading" @click="load">刷新</el-button>
      <el-button type="primary" @click="openCreate">新增合集</el-button>
    </template>

    <div class="page-shell collection-page" data-density="compact">
      <p class="page-context-note">这里管理短视频合集。电影、AV 和图片各有独立的合集入口。</p>

      <Toolbar>
        <template #filters>
          <el-input v-model="query.q" class="toolbar-search" aria-label="合集名称筛选" placeholder="按合集名称搜索" clearable @clear="applyFilters" @keyup.enter="applyFilters" />
          <el-select v-model="query.active" class="toolbar-select" aria-label="合集状态筛选" clearable placeholder="状态筛选" @change="applyFilters">
            <el-option label="全部状态" value="" />
            <el-option label="仅启用" value="1" />
            <el-option label="仅停用" value="0" />
          </el-select>
        </template>
        <template #actions>
          <el-tag effect="plain">共 {{ total }} 个合集</el-tag>
          <el-button :loading="loading" @click="applyFilters">查询</el-button>
          <el-button @click="resetFilters">重置</el-button>
        </template>
      </Toolbar>

      <el-alert v-if="loadError" type="error" :closable="false" :title="loadError">
        <template #default>
          <el-button link type="primary" @click="load">重试</el-button>
        </template>
      </el-alert>

      <el-skeleton v-if="initialLoading" :rows="8" animated />

      <SectionCard v-else-if="!loadError || list.length > 0" dense>
        <EmptyState
          v-if="list.length === 0"
          :title="hasFilters ? '当前筛选无结果' : '暂无合集'"
          :description="hasFilters ? '重置筛选后查看全部合集' : '点击“新增合集”创建第一个合集'"
        >
          <template #action>
            <el-button v-if="hasFilters" @click="resetFilters">重置筛选</el-button>
            <el-button v-else type="primary" @click="openCreate">新增合集</el-button>
          </template>
        </EmptyState>
        <template v-else>
          <MediaShelf :rows="list" :loading="loading" kind="short" label="短视频合集">
            <template #default="{ row }">{{ row.description || '暂无简介' }}</template>
            <template #details="{ row }">{{ row.description }}</template>
            <template #actions="{ row }">
              <el-button link type="primary" @click="openEdit(row)">编辑</el-button>
              <el-button link type="danger" @click="doDelete(row)">删除</el-button>
            </template>
            <template #table>
              <div class="table-wrap">
                <el-table v-loading="loading" :data="list" border>
                  <el-table-column prop="name" label="合集名称" min-width="160" show-overflow-tooltip />
                  <el-table-column prop="description" label="简介" min-width="106" show-overflow-tooltip />
                  <el-table-column prop="cover_url" label="封面地址" min-width="130" show-overflow-tooltip />
                  <el-table-column prop="sort_order" label="排序" width="56" show-overflow-tooltip />
                  <el-table-column label="状态" width="76">
                    <template #default="{ row }">
                      <StatusIndicator :label="row.active ? '启用' : '停用'" :tone="row.active ? 'success' : 'warning'" />
                    </template>
                  </el-table-column>
                  <el-table-column label="更新时间" width="160">
                    <template #default="{ row }">{{ formatDateTime(row.updated_at) }}</template>
                  </el-table-column>
                  <el-table-column label="操作" fixed="right" width="120">
                    <template #default="{ row }">
                      <el-button link type="primary" @click="openEdit(row)">编辑</el-button>
                      <el-button link type="danger" @click="doDelete(row)">删除</el-button>
                    </template>
                  </el-table-column>
                </el-table>
              </div>
            </template>
          </MediaShelf>

          <div class="action-row">
            <AdminTablePagination
              v-model:current-page="query.page"
              v-model:page-size="query.page_size"
              layout="total, prev, pager, next"
              :total="total"
              @current-change="load"
              @size-change="setPageSize"
            />
          </div>
        </template>
      </SectionCard>
    </div>

    <el-drawer
      v-model="dialogVisible"
      data-density="form"
      class="crud-drawer"
      :title="editingID ? '编辑合集' : '新增合集'"
      direction="rtl"
      size="min(100vw, 560px)"
      destroy-on-close
      :show-close="false"
    >
      <template #header="{ close, titleId, titleClass }">
        <AdminDrawerHeader
          :title="editingID ? '编辑合集' : '新增合集'"
          :title-id="titleId"
          :title-class="titleClass"
          :close="close"
        />
      </template>
      <el-form label-width="100px" class="dialog-form">
        <el-form-item label="合集名称">
          <el-input v-model="form.name" placeholder="请输入合集名称" />
        </el-form-item>
        <el-form-item label="合集简介">
          <el-input v-model="form.description" type="textarea" :rows="3" placeholder="可选，简介用于后台识别" />
        </el-form-item>
        <el-form-item label="封面地址">
          <el-input v-model="form.cover_url" placeholder="https://..." />
        </el-form-item>
        <el-form-item label="排序值">
          <el-input-number v-model="form.sort_order" :step="1" :precision="0" style="width: 200px" />
        </el-form-item>
        <el-form-item label="启用状态">
          <el-switch v-model="form.active" active-text="启用" inactive-text="停用" />
        </el-form-item>
      </el-form>

      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="save">保存</el-button>
      </template>
    </el-drawer>
  </Layout>
</template>

<style scoped>
.collection-page {
  display: grid;
  gap: var(--space-4);
}

.toolbar-search {
  width: 20rem;
  max-width: 100%;
}

.toolbar-select {
  width: 9.5rem;
}

.action-row {
  padding-top: var(--space-2);
}
</style>
