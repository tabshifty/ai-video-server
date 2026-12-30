<script setup>
import MediaShelf from '../components/base/MediaShelf.vue'
import { confirmAction } from '../utils/confirmAction'
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus, Search } from '@element-plus/icons-vue'
import AdminTablePagination from '../components/AdminTablePagination.vue'
import EmptyCollectionCleanupButton from '../components/EmptyCollectionCleanupButton.vue'
import Layout from '../components/Layout.vue'
import AdminDrawerHeader from '../components/base/AdminDrawerHeader.vue'
import EmptyState from '../components/base/EmptyState.vue'
import SectionCard from '../components/base/SectionCard.vue'
import StatusIndicator from '../components/base/StatusIndicator.vue'
import Toolbar from '../components/base/Toolbar.vue'
import { formatAdminDateTime } from '../utils/dateTime'
import { shouldShowCrudCollectionSkeleton } from './crudCollectionState'
import {
  createAdminImageCollection,
  deleteAdminImageCollection,
  getAdminImages,
  getAdminImageViewBlob,
  getAdminImageCollections,
  updateAdminImageCollection
} from '../api/admin'
import { buildImageCollectionPayload, IMAGE_COLLECTION_PREVIEW_PARAMS, revokePreviewURLs } from './imageCollectionManage.helpers'

const loading = ref(true)
const loadError = ref('')
const list = ref([])
const total = ref(0)
const editDrawerVisible = ref(false)
const editDrawerSaving = ref(false)
const editingID = ref('')
const imageDrawerVisible = ref(false)
const imageDrawerLoading = ref(false)
const imageDrawerCollection = ref(null)
const imageDrawerItems = ref([])
const imageDrawerTotal = ref(0)
const imageDrawerApplyingCoverID = ref('')
const imageDrawerPreviewURLs = ref({})
const imageDrawerPreviewErrors = ref({})
const imageDrawerCoverPreviewURL = ref('')

const query = reactive({
  page: 1,
  page_size: 20,
  q: '',
  active: '1'
})

function onCleanupCompleted() {
  query.page = 1
  load()
}

const imageDrawerQuery = reactive({
  page: 1,
  page_size: 18
})

const form = reactive(createEmptyForm())
const editDrawerSnapshot = ref(createEmptyForm())
const initialLoading = computed(() => shouldShowCrudCollectionSkeleton({
  loading: loading.value,
  rowCount: list.value.length
}))
const hasFilters = computed(() => String(query.q || '').trim() !== '' || String(query.active || '') !== '')
const editDrawerDirty = computed(() => (
  form.name !== editDrawerSnapshot.value.name
  || form.description !== editDrawerSnapshot.value.description
  || form.cover_url !== editDrawerSnapshot.value.cover_url
  || (form.cover_image_id ?? null) !== (editDrawerSnapshot.value.cover_image_id ?? null)
  || form.sort_order !== editDrawerSnapshot.value.sort_order
  || form.active !== editDrawerSnapshot.value.active
))
const activeDrawerCoverSrc = computed(() => {
  const collection = imageDrawerCollection.value
  if (!collection) return ''
  if (collection.cover_image_id) {
    return imageDrawerCoverPreviewURL.value
  }
  return collection.cover_url || ''
})

function createEmptyForm() {
  return {
    name: '',
    description: '',
    cover_url: '',
    cover_image_id: null,
    sort_order: 0,
    active: true
  }
}

function formatDateTime(value) {
  return formatAdminDateTime(value, '--')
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
  editDrawerSnapshot.value = createEmptyForm()
}

function captureFormSnapshot() {
  editDrawerSnapshot.value = {
    name: form.name,
    description: form.description,
    cover_url: form.cover_url,
    cover_image_id: form.cover_image_id ?? null,
    sort_order: form.sort_order,
    active: form.active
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
    const data = await getAdminImageCollections(buildListParams())
    if (sequence !== loadSequence) return
    list.value = data.items || []
    total.value = data.total_count || 0
  } catch (error) {
    if (sequence !== loadSequence) return
    loadError.value = extractErrorMessage(error, '加载图片合集列表失败')
  } finally {
    if (sequence === loadSequence) loading.value = false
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
  captureFormSnapshot()
  editDrawerVisible.value = true
}

function openEdit(row) {
  editingID.value = row.id
  Object.assign(form, {
    name: row.name || '',
    description: row.description || '',
    cover_url: row.manual_cover_url || '',
    cover_image_id: row.cover_image_id || null,
    sort_order: typeof row.sort_order === 'number' ? row.sort_order : 0,
    active: !!row.active
  })
  captureFormSnapshot()
  editDrawerVisible.value = true
}

async function confirmEditDrawerClose() {
  if (!editDrawerDirty.value) {
    return true
  }
  try {
    await ElMessageBox.confirm(
      '未保存的修改将会丢失，确认关闭吗？',
      '确认关闭',
      {
        type: 'warning',
        confirmButtonText: '确认丢弃',
        cancelButtonText: '继续编辑'
      }
    )
    return true
  } catch (_) {
    return false
  }
}

async function requestEditDrawerClose() {
  if (await confirmEditDrawerClose()) {
    // 先把 snapshot 对齐到 form，避免 v-model flip 后 el-drawer before-close 再次弹同款确认
    captureFormSnapshot()
    editDrawerVisible.value = false
  }
}

function handleEditDrawerBeforeClose(done) {
  if (!editDrawerDirty.value) {
    done()
    return
  }
  ElMessageBox.confirm(
    '未保存的修改将会丢失，确认关闭吗？',
    '确认关闭',
    {
      type: 'warning',
      confirmButtonText: '确认丢弃',
      cancelButtonText: '继续编辑'
    }
  )
    .then(() => {
      done()
    })
    .catch(() => {})
}

async function save() {
  if (!form.name || !form.name.trim()) {
    ElMessage.warning('请输入图片合集名称')
    return
  }
  editDrawerSaving.value = true
  try {
    const payload = buildImageCollectionPayload(form)
    if (editingID.value) {
      const updated = await updateAdminImageCollection(editingID.value, payload)
      replaceCollectionRow(updated)
      if (imageDrawerCollection.value?.id === updated.id) {
        imageDrawerCollection.value = updated
      }
      ElMessage.success('图片合集已更新')
    } else {
      await createAdminImageCollection(payload)
      ElMessage.success('图片合集已创建')
    }
    // 保存成功后 snapshot 对齐 form，避免随后 visible flip 触发 before-close 的「未保存」假弹
    captureFormSnapshot()
    editDrawerVisible.value = false
    await load()
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '保存图片合集失败'))
  } finally {
    editDrawerSaving.value = false
  }
}

async function doDelete(row) {
  const title = row?.name || '该图片合集'
  try {
    await confirmAction(`删除图片合集「${title}」将解除全部关联。原图保留，合集和关联无法自动恢复。`, '删除图片合集')
  } catch (error) {
    if (error === 'cancel' || error === 'close') {
      return
    }
    ElMessage.error('删除确认失败，请重试')
    return
  }

  try {
    const result = await deleteAdminImageCollection(row.id)
    const detached = Number(result?.detached_images || 0)
    ElMessage.success(`已删除图片合集，解除 ${detached} 张图片关联（图片未删除）`)
    await load()
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '删除图片合集失败'))
  }
}

function replaceCollectionRow(updated) {
  if (!updated?.id) return
  let replaced = false
  list.value = list.value.map((item) => {
    if (item.id !== updated.id) return item
    replaced = true
    return updated
  })
  if (!replaced) {
    return
  }
}

function clearImageDrawerPreviews() {
  imageDrawerPreviewURLs.value = revokePreviewURLs(imageDrawerPreviewURLs.value)
  imageDrawerPreviewErrors.value = {}
  if (imageDrawerCoverPreviewURL.value) {
    URL.revokeObjectURL(imageDrawerCoverPreviewURL.value)
    imageDrawerCoverPreviewURL.value = ''
  }
}

async function readPreviewBlob(blob, fallback) {
  if (!blob?.type?.includes('application/json')) {
    return blob
  }
  const text = await blob.text()
  try {
    const payload = JSON.parse(text)
    throw new Error(payload?.msg || fallback)
  } catch (error) {
    if (error instanceof Error) {
      throw error
    }
    throw new Error(fallback)
  }
}

async function loadImageDrawerPreviews(items, collectionID) {
  clearImageDrawerPreviews()
  if (!items.length) {
    return
  }
  const nextURLs = {}
  const nextErrors = {}
  await Promise.all(
    items.map(async (item) => {
      try {
        const blob = await getAdminImageViewBlob(item.id, IMAGE_COLLECTION_PREVIEW_PARAMS)
        const imageBlob = await readPreviewBlob(blob, '加载缩略图失败')
        nextURLs[item.id] = URL.createObjectURL(imageBlob)
      } catch (error) {
        nextErrors[item.id] = extractErrorMessage(error, '加载缩略图失败')
      }
    })
  )
  if (imageDrawerCollection.value?.id !== collectionID) {
    revokePreviewURLs(nextURLs)
    return
  }
  imageDrawerPreviewURLs.value = nextURLs
  imageDrawerPreviewErrors.value = nextErrors
}

async function loadImageDrawerCoverPreview(collection) {
  if (imageDrawerCoverPreviewURL.value) {
    URL.revokeObjectURL(imageDrawerCoverPreviewURL.value)
    imageDrawerCoverPreviewURL.value = ''
  }
  if (!collection?.cover_image_id) {
    return
  }
  try {
    const blob = await getAdminImageViewBlob(collection.cover_image_id, IMAGE_COLLECTION_PREVIEW_PARAMS)
    const imageBlob = await readPreviewBlob(blob, '加载合集封面失败')
    if (imageDrawerCollection.value?.id !== collection.id || imageDrawerCollection.value?.cover_image_id !== collection.cover_image_id) {
      return
    }
    imageDrawerCoverPreviewURL.value = URL.createObjectURL(imageBlob)
  } catch (_) {
    imageDrawerCoverPreviewURL.value = ''
  }
}

async function loadImageDrawerImages() {
  const collection = imageDrawerCollection.value
  if (!collection?.id) return
  imageDrawerLoading.value = true
  const collectionID = collection.id
  try {
    const data = await getAdminImages({
      page: imageDrawerQuery.page,
      page_size: imageDrawerQuery.page_size,
      collection_id: collection.id,
      active: 1
    })
    if (imageDrawerCollection.value?.id !== collectionID) {
      return
    }
    imageDrawerItems.value = data.items || []
    imageDrawerTotal.value = Number(data.total_count || 0)
    await Promise.all([
      loadImageDrawerPreviews(imageDrawerItems.value, collectionID),
      loadImageDrawerCoverPreview(imageDrawerCollection.value)
    ])
  } finally {
    if (imageDrawerCollection.value?.id === collectionID) {
      imageDrawerLoading.value = false
    }
  }
}

async function openImageDrawer(row) {
  imageDrawerCollection.value = { ...row }
  imageDrawerItems.value = []
  imageDrawerTotal.value = 0
  imageDrawerQuery.page = 1
  imageDrawerVisible.value = true
  await loadImageDrawerImages()
}

async function applyImageDrawerCover(row) {
  const collection = imageDrawerCollection.value
  if (!collection?.id || !row?.id) return
  imageDrawerApplyingCoverID.value = row.id
  try {
    const updated = await updateAdminImageCollection(
      collection.id,
      buildImageCollectionPayload({
        ...collection,
        cover_url: collection.manual_cover_url || collection.cover_url || '',
        cover_image_id: row.id
      })
    )
    imageDrawerCollection.value = updated
    replaceCollectionRow(updated)
    await loadImageDrawerCoverPreview(updated)
    ElMessage.success('已更新图片合集封面')
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '设置图片合集封面失败'))
  } finally {
    imageDrawerApplyingCoverID.value = ''
  }
}

function onImageDrawerClosed() {
  clearImageDrawerPreviews()
  imageDrawerCollection.value = null
  imageDrawerItems.value = []
  imageDrawerTotal.value = 0
  imageDrawerApplyingCoverID.value = ''
  imageDrawerLoading.value = false
}

function setPageSize(size) {
  query.page_size = Number(size) || query.page_size
  query.page = 1
  load()
}

function setImageDrawerPageSize(size) {
  imageDrawerQuery.page_size = Number(size) || imageDrawerQuery.page_size
  imageDrawerQuery.page = 1
  loadImageDrawerImages()
}

onMounted(() => {
  load()
})

onBeforeUnmount(() => {
  clearImageDrawerPreviews()
})
</script>

<template>
  <Layout>
    <template #header-actions>
      <EmptyCollectionCleanupButton kind="image" @completed="onCleanupCompleted" />
      <el-button type="primary" :icon="Plus" @click="openCreate">创建合集</el-button>
    </template>

    <div class="page-shell image-collection-page" data-density="compact">
      <p class="page-context-note">图片合集用于归档图片，可在图片管理中关联。删除合集会保留原图。</p>
      <Toolbar dense>
        <template #filters>
          <el-input v-model="query.q" class="collection-search" aria-label="图片合集名称筛选" placeholder="按图片合集名称搜索" clearable @clear="applyFilters" @keyup.enter="applyFilters" />
          <el-select v-model="query.active" class="collection-status" aria-label="图片合集状态筛选" clearable placeholder="状态筛选" @change="applyFilters">
            <el-option label="全部状态" value="" />
            <el-option label="仅启用" value="1" />
            <el-option label="仅停用" value="0" />
          </el-select>
        </template>
        <template #actions>
          <el-tag effect="plain">共 {{ total }} 个合集</el-tag>
          <el-button :icon="Search" :loading="loading" @click="applyFilters">查询</el-button>
          <el-button @click="resetFilters">重置</el-button>
        </template>
      </Toolbar>

      <el-alert v-if="loadError" type="error" :closable="false" :title="loadError">
        <template #default><el-button link type="primary" @click="load">重试</el-button></template>
      </el-alert>

      <el-skeleton v-if="initialLoading" :rows="8" animated />

      <SectionCard v-else-if="!loadError || list.length > 0" dense>
        <EmptyState
          v-if="list.length === 0"
          :title="hasFilters ? '当前筛选无结果' : '暂无图片合集'"
          :description="hasFilters ? '重置筛选后查看全部图片合集' : '先创建一个图片合集，再为图片建立归档关系。'"
        >
          <template #action>
            <el-button v-if="hasFilters" @click="resetFilters">重置筛选</el-button>
            <el-button v-else type="primary" :icon="Plus" @click="openCreate">创建合集</el-button>
          </template>
        </EmptyState>

        <template v-else>
          <MediaShelf :rows="list" :loading="loading" kind="image" label="图片合集">
            <template #default="{ row }">{{ row.description || (row.cover_image_id ? '已绑定图片封面' : '暂无简介') }}</template>
            <template #details="{ row }">{{ row.description }}</template>
            <template #actions="{ row }">
              <el-button link type="primary" @click="openImageDrawer(row)">查看图片</el-button>
              <el-button link type="primary" @click="openEdit(row)">编辑</el-button>
              <el-button link type="danger" @click="doDelete(row)">删除</el-button>
            </template>
            <template #table>
              <div class="table-wrap">
                <el-table v-loading="loading" class="image-collection-table" :data="list" border>
                  <el-table-column prop="name" label="图片合集名称" min-width="160" show-overflow-tooltip />
                  <el-table-column prop="description" label="简介" min-width="106" show-overflow-tooltip />
                  <el-table-column label="封面" min-width="130">
                    <template #default="{ row }">
                      <div class="cover-cell">
                        <el-tag v-if="row.cover_image_id" type="success" size="small">已绑定图片封面</el-tag>
                        <span class="cover-text" :title="row.cover_url">{{ row.cover_url || '-' }}</span>
                      </div>
                    </template>
                  </el-table-column>
                  <el-table-column prop="sort_order" label="排序" width="56" show-overflow-tooltip />
                  <el-table-column label="状态" width="76">
                    <template #default="{ row }">
                      <StatusIndicator :label="row.active ? '启用' : '停用'" :tone="row.active ? 'success' : 'warning'" />
                    </template>
                  </el-table-column>
                  <el-table-column label="更新时间" width="160">
                    <template #default="{ row }">{{ formatDateTime(row.updated_at) }}</template>
                  </el-table-column>
                  <el-table-column label="操作" fixed="right" width="180">
                    <template #default="{ row }">
                      <el-button link type="primary" @click="openImageDrawer(row)">查看图片</el-button>
                      <el-button link type="primary" @click="openEdit(row)">编辑</el-button>
                      <el-button link type="danger" @click="doDelete(row)">删除</el-button>
                    </template>
                  </el-table-column>
                </el-table>
              </div>
            </template>
          </MediaShelf>

          <div class="collection-footer">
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
      v-model="editDrawerVisible"
      data-density="form"
      :before-close="handleEditDrawerBeforeClose"
      size="min(100vw, 560px)"
      destroy-on-close
      direction="rtl"
      :title="editingID ? '编辑图片合集' : '创建图片合集'"
      class="collection-edit-drawer"
      :show-close="false"
    >
      <template #header="{ close, titleId, titleClass }">
        <AdminDrawerHeader
          :title="editingID ? '编辑图片合集' : '创建图片合集'"
          :title-id="titleId"
          :title-class="titleClass"
          :close="close"
        />
      </template>
      <el-form label-width="110px" class="collection-edit-form">
        <SectionCard>
          <template #title>基础信息</template>
          <el-form-item label="图片合集名称">
            <el-input v-model="form.name" placeholder="请输入图片合集名称" />
          </el-form-item>
          <el-form-item label="图片合集简介">
            <el-input v-model="form.description" type="textarea" :rows="3" placeholder="可选，简介用于后台识别" />
          </el-form-item>
        </SectionCard>

        <SectionCard>
          <template #title>封面兜底</template>
          <el-form-item label="封面地址">
            <el-input v-model="form.cover_url" placeholder="https://..." />
          </el-form-item>
          <p class="form-tip">未选择封面图片时，回退使用这里的封面地址。</p>
        </SectionCard>

        <SectionCard>
          <template #title>发布设置</template>
          <el-form-item label="排序值">
            <el-input-number v-model="form.sort_order" :step="1" :precision="0" style="width: min(200px, 100%)" />
          </el-form-item>
          <el-form-item label="启用状态">
            <el-switch v-model="form.active" active-text="启用" inactive-text="停用" />
          </el-form-item>
        </SectionCard>
      </el-form>

      <div class="collection-edit-drawer__footer">
        <Toolbar dense>
          <template #actions>
            <el-button @click="requestEditDrawerClose">取消</el-button>
            <el-button type="primary" :loading="editDrawerSaving" @click="save">保存</el-button>
          </template>
        </Toolbar>
      </div>
    </el-drawer>

    <el-drawer
      v-model="imageDrawerVisible"
      data-density="form"
      title="合集关联图片"
      size="min(100vw, 920px)"
      destroy-on-close
      :show-close="false"
      @closed="onImageDrawerClosed"
    >
      <template #header="{ close, titleId, titleClass }">
        <AdminDrawerHeader title="合集关联图片" :title-id="titleId" :title-class="titleClass" :close="close" />
      </template>
      <div v-if="imageDrawerCollection" class="image-drawer">
        <div class="drawer-hero">
          <div class="drawer-cover-card">
            <div class="drawer-cover-media">
              <img v-if="activeDrawerCoverSrc" :src="activeDrawerCoverSrc" alt="合集封面" class="drawer-cover-image" />
              <div v-else class="drawer-cover-empty">暂无封面</div>
            </div>
            <div class="drawer-cover-meta">
              <div class="drawer-cover-title">{{ imageDrawerCollection.name }}</div>
              <div class="drawer-cover-desc">{{ imageDrawerCollection.description || '未填写合集简介' }}</div>
              <div class="drawer-cover-note">
                当前共关联 {{ imageDrawerTotal }} 张图片，点击下方缩略图可将任意关联图片设为合集封面。
              </div>
            </div>
          </div>
        </div>

        <div class="drawer-grid" v-loading="imageDrawerLoading">
          <div v-if="!imageDrawerItems.length && !imageDrawerLoading" class="drawer-empty">该合集下暂无关联图片。</div>
          <div v-else class="thumb-grid">
            <article v-for="item in imageDrawerItems" :key="item.id" class="thumb-card">
              <div class="thumb-media">
                <img v-if="imageDrawerPreviewURLs[item.id]" :src="imageDrawerPreviewURLs[item.id]" :alt="item.title || item.id" class="thumb-image" />
                <div v-else class="thumb-placeholder">
                  {{ imageDrawerPreviewErrors[item.id] ? '加载失败' : '加载中' }}
                </div>
              </div>
              <div class="thumb-body">
                <div class="thumb-title">{{ item.title || item.id }}</div>
                <div class="thumb-meta">{{ item.width }} × {{ item.height }}</div>
                <div class="thumb-actions">
                  <el-tag v-if="imageDrawerCollection.cover_image_id === item.id" type="success">当前封面</el-tag>
                  <el-button
                    v-else
                    size="small"
                    type="primary"
                    :loading="imageDrawerApplyingCoverID === item.id"
                    @click="applyImageDrawerCover(item)"
                  >
                    设为封面
                  </el-button>
                </div>
              </div>
            </article>
          </div>
        </div>

        <div class="action-row drawer-pagination">
          <AdminTablePagination
            v-model:current-page="imageDrawerQuery.page"
            v-model:page-size="imageDrawerQuery.page_size"
            layout="total, prev, pager, next"
            :total="imageDrawerTotal"
            @current-change="loadImageDrawerImages"
            @size-change="setImageDrawerPageSize"
          />
        </div>
      </div>
    </el-drawer>
  </Layout>
</template>

<style scoped>
.image-collection-page {
  display: grid;
  gap: var(--space-4);
}

.collection-search {
  width: min(24rem, 100%);
}

.collection-status {
  width: 10rem;
}

.collection-footer {
  display: flex;
  justify-content: flex-end;
  margin-top: var(--space-2);
}

.image-collection-table :deep(.el-table__row) {
  height: 40px;
}

.image-collection-table :deep(tbody .el-table__cell) {
  padding-block: 0;
}

.collection-edit-form {
  display: grid;
  gap: var(--space-4);
}

.collection-edit-drawer :deep(.el-drawer__body) {
  display: grid;
  gap: var(--space-4);
  padding-bottom: 0;
}

.collection-edit-drawer__footer {
  position: sticky;
  bottom: 0;
  padding-top: var(--space-3);
  background: var(--bg-canvas);
}

.form-tip {
  margin-top: 6px;
  color: var(--text-muted);
  font-size: 12px;
  line-height: 1.5;
}

.cover-cell {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 8px;
}

.cover-text {
  min-width: 0;
  overflow: hidden;
  color: var(--text-muted);
  font-size: 12px;
  line-height: 1.5;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.image-drawer {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
  min-height: 100%;
}

.drawer-hero {
  padding-right: 12px;
}

.drawer-cover-card {
  display: grid;
  grid-template-columns: 220px minmax(0, 1fr);
  gap: var(--space-4);
  padding: var(--space-4);
  border: 1px solid var(--line-soft);
  border-radius: var(--radius-md);
  background: var(--bg-inverse);
}

.drawer-cover-media {
  aspect-ratio: 1 / 1;
  border-radius: var(--radius-md);
  overflow: hidden;
  background: color-mix(in srgb, var(--text-on-inverse) 8%, transparent);
}

.drawer-cover-image,
.thumb-image {
  width: 100%;
  height: 100%;
  display: block;
}

.drawer-cover-image {
  object-fit: cover;
}

.thumb-image {
  object-fit: contain;
}

.drawer-cover-empty,
.thumb-placeholder,
.drawer-empty {
  display: flex;
  align-items: center;
  justify-content: center;
  text-align: center;
}

.drawer-cover-empty,
.thumb-placeholder {
  width: 100%;
  height: 100%;
  color: color-mix(in srgb, var(--text-on-inverse) 72%, transparent);
  background: color-mix(in srgb, var(--text-on-inverse) 8%, transparent);
}

.drawer-cover-meta {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 10px;
  justify-content: center;
}

.drawer-cover-title,
.drawer-cover-desc,
.drawer-cover-note {
  min-width: 0;
  overflow-wrap: anywhere;
}

.drawer-cover-title {
  color: var(--text-on-inverse);
  font-size: var(--text-h2);
  font-weight: 700;
}

.drawer-cover-desc {
  color: color-mix(in srgb, var(--text-on-inverse) 78%, transparent);
  line-height: 1.7;
}

.drawer-cover-note {
  color: color-mix(in srgb, var(--text-on-inverse) 68%, transparent);
  font-size: 13px;
}

.drawer-grid {
  min-height: 240px;
}

.thumb-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(184px, 1fr));
  gap: 12px;
}

.thumb-card {
  display: flex;
  flex-direction: column;
  border: 1px solid var(--line-soft);
  border-radius: var(--radius-md);
  overflow: hidden;
  background: var(--bg-surface);
}

.thumb-media {
  aspect-ratio: 4 / 3;
  overflow: hidden;
  background: var(--bg-inverse);
}

.thumb-body {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 12px;
}

.thumb-title {
  font-size: 14px;
  font-weight: 600;
  line-height: 1.5;
  color: var(--el-text-color-primary);
  word-break: break-word;
}

.thumb-meta {
  color: var(--el-text-color-secondary);
  font-size: 12px;
}

.thumb-actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  min-height: 32px;
}

.drawer-empty {
  min-height: 240px;
  border: 1px dashed var(--line-strong);
  border-radius: var(--radius-md);
  color: var(--text-secondary);
  background: var(--bg-surface-muted);
}

.drawer-pagination {
  padding-top: var(--space-3);
  padding-bottom: 8px;
}

@media (max-width: 900px) {
  .drawer-cover-card {
    grid-template-columns: 1fr;
  }
}
</style>
