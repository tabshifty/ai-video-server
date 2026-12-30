<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import QRCode from 'qrcode'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Download, Filter, FullScreen, InfoFilled, Refresh, UploadFilled } from '@element-plus/icons-vue'
import Layout from '../components/Layout.vue'
import EmptyState from '../components/base/EmptyState.vue'
import StatusIndicator from '../components/base/StatusIndicator.vue'
import Toolbar from '../components/base/Toolbar.vue'
import AdminTablePagination from '../components/AdminTablePagination.vue'
import { formatAdminDateTime } from '../utils/dateTime'
import { shouldShowCrudCollectionSkeleton } from './crudCollectionState'
import { buildTVAppDownloadPageURL, getTVAppDownloadQRCodeTitle } from './tvAppManage.qr'
import {
  buildTVAppReleaseRequest,
  isCurrentTVAppReleaseRequest,
  selectTVAppReleaseCache
} from './tvAppManage.requestState'
import {
  deleteAdminTVAppReleaseDraft,
  downloadAdminTVAppAPK,
  getAdminTVAppReleases,
  offlineAdminTVAppRelease,
  publishAdminTVAppRelease,
  restoreAdminTVAppRelease,
  updateAdminTVAppRelease,
  uploadAdminTVAppAPK
} from '../api/admin'

const CLIENTS = {
  android_tv: {
    label: 'TV 端',
    packageName: 'com.chee.videos.tv',
    supportsAbi: true,
    uploadTip: '上传正式版 APK，同版本的不同架构会自动合并。',
    emptyTitle: '暂无 TV 发布记录',
    emptyDesc: '先上传一个 APK 创建首条记录。',
  },
  android_phone: {
    label: '手机端',
    packageName: 'com.chee.videos',
    supportsAbi: false,
    uploadTip: '上传正式版 APK，每个版本对应一个文件。',
    emptyTitle: '暂无手机端发布记录',
    emptyDesc: '先上传一个 APK 创建首条记录。',
  }
}

const clientType = ref('android_tv')
const loading = ref(true)
const loadError = ref('')
const filtersVisible = ref(false)
const uploadVisible = ref(false)
const qrVisible = ref(false)
const editVisible = ref(false)
const editing = ref(null)
const downloadingId = ref(0)
const uploadLoading = ref(false)
const savingId = ref(0)
const actionId = ref(0)
const uploadFiles = ref([])
const downloadQRCodeDataURL = ref('')
const activeRequestKey = ref('')
const cachedRequestKey = ref(null)
let loadSequence = 0
let latestRequest = { sequence: 0, key: '' }
const query = reactive({
  page: 1,
  page_size: 20,
  q: '',
  status: '',
  abi_completeness: '',
  current_published: false
})
const data = reactive({
  items: [],
  total_count: 0
})

const clientMeta = computed(() => CLIENTS[clientType.value] || CLIENTS.android_tv)
const downloadQRCodeTitle = computed(() => getTVAppDownloadQRCodeTitle(clientType.value))
const currentCollection = computed(() => selectTVAppReleaseCache({
  activeRequestKey: activeRequestKey.value,
  cachedRequestKey: cachedRequestKey.value,
  items: data.items,
  totalCount: data.total_count
}))
const hasCurrentResult = computed(() => currentCollection.value.hasCurrentResult)
const currentItems = computed(() => currentCollection.value.items)
const currentTotalCount = computed(() => currentCollection.value.totalCount)
const visibleCount = computed(() => currentItems.value.filter((item) => item.visible_to_family).length)
const filterCount = ref(0)
const initialLoading = computed(() => shouldShowCrudCollectionSkeleton({
  loading: loading.value,
  rowCount: currentItems.value.length
}))

function extractErrorMessage(error, fallback) {
  const responseMsg = error?.response?.data?.msg
  if (typeof responseMsg === 'string' && responseMsg.trim() !== '') return responseMsg.trim()
  if (typeof error?.message === 'string' && error.message.trim() !== '') return error.message.trim()
  return fallback
}

function formatDateTime(value) {
  return formatAdminDateTime(value, '暂无')
}

function formatBytes(bytes) {
  const size = Number(bytes || 0)
  if (!Number.isFinite(size) || size <= 0) return '--'
  const units = ['B', 'KB', 'MB', 'GB']
  let value = size
  let unitIndex = 0
  while (value >= 1024 && unitIndex < units.length - 1) {
    value /= 1024
    unitIndex += 1
  }
  return `${value.toFixed(value >= 100 || unitIndex === 0 ? 0 : 1)} ${units[unitIndex]}`
}

function statusText(status) {
  if (status === 'draft') return '草稿'
  if (status === 'published_complete' || status === 'published_missing_abi') return '已发布'
  if (status === 'offline') return '已下线'
  return status || '--'
}

function statusTone(status) {
  if (status === 'published_complete') return 'success'
  if (status === 'published_missing_abi') return 'warning'
  if (status === 'offline') return 'info'
  return 'neutral'
}

function openNotes(row) {
  editing.value = { ...row }
  editVisible.value = true
}

function applyResult(result) {
  data.items = Array.isArray(result?.items) ? result.items : []
  data.total_count = Number(result?.total_count || 0)
}

function applyFilters() {
  query.page = 1
  load()
}

async function load() {
  const request = buildTVAppReleaseRequest({
    query,
    clientType: clientType.value,
    supportsAbi: clientMeta.value.supportsAbi
  })
  const token = { sequence: ++loadSequence, key: request.key }
  latestRequest = token
  activeRequestKey.value = request.key
  const { q, status, abi_completeness, current_published } = request.params
  filterCount.value = [q, status, abi_completeness, current_published].filter(Boolean).length
  loadError.value = ''
  loading.value = true
  try {
    const result = await getAdminTVAppReleases(request.params)
    if (!isCurrentTVAppReleaseRequest(token, latestRequest)) return
    applyResult(result)
    cachedRequestKey.value = request.key
  } catch (error) {
    if (!isCurrentTVAppReleaseRequest(token, latestRequest)) return
    loadError.value = extractErrorMessage(error, '加载安装包列表失败')
  } finally {
    if (isCurrentTVAppReleaseRequest(token, latestRequest)) {
      loading.value = false
    }
  }
}

function resetQuery() {
  query.page = 1
  query.q = ''
  query.status = ''
  query.abi_completeness = ''
  query.current_published = false
}

function clearFilters() {
  resetQuery()
  load()
}

async function refreshDownloadQRCode() {
  const client = clientType.value
  const image = await QRCode.toDataURL(
    buildTVAppDownloadPageURL(clientType.value, {
      currentOrigin: window.location.origin,
      isDev: import.meta.env.DEV,
      apiProxyTarget: import.meta.env.VITE_API_PROXY_TARGET
    }),
    {
      margin: 1,
      width: 220
    }
  )
  if (client === clientType.value) downloadQRCodeDataURL.value = image
}

async function openQRCode() {
  try {
    await refreshDownloadQRCode()
    if (downloadQRCodeDataURL.value) qrVisible.value = true
  } catch {
    ElMessage.error('生成下载二维码失败，请重试')
  }
}

function changeClientType(nextType) {
  if (!CLIENTS[nextType]) return
  if (clientType.value === nextType) return
  clientType.value = nextType
  resetQuery()
  uploadFiles.value = []
  filtersVisible.value = false
  downloadQRCodeDataURL.value = ''
  load()
}

function onUploadChange(file, files) {
  if (!String(file.name).toLowerCase().endsWith('.apk')) {
    uploadFiles.value = []
    ElMessage.warning('请选择 APK 文件')
    return
  }
  uploadFiles.value = files.slice(-1)
}

async function uploadAPK(replaceExisting = false) {
  const rawFile = uploadFiles.value[0]?.raw
  if (!rawFile) {
    ElMessage.warning('请先选择 APK 文件')
    return
  }
  if (uploadLoading.value) return
  if (replaceExisting) {
    try {
      await ElMessageBox.confirm('将替换同版本的原安装包，原文件会被删除。已发布版本需要先下线。', '确认替换安装包', {
        confirmButtonText: '替换上传', cancelButtonText: '取消', type: 'warning'
      })
    } catch {
      return
    }
  }
  const formData = new FormData()
  formData.append('file', rawFile)
  if (replaceExisting) formData.append('replace_existing', 'true')
  uploadLoading.value = true
  try {
    await uploadAdminTVAppAPK(formData, clientType.value)
    uploadVisible.value = false
    uploadFiles.value = []
    query.page = 1
    ElMessage.success(replaceExisting ? 'APK 已替换' : 'APK 已上传')
    await load()
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, replaceExisting ? '替换 APK 失败' : '上传 APK 失败'))
  } finally {
    uploadLoading.value = false
  }
}

async function saveNotes(item) {
  savingId.value = item.id
  try {
    await updateAdminTVAppRelease(item.id, {
      release_notes: item.release_notes,
      remarks: item.remarks
    }, clientType.value)
    editVisible.value = false
    ElMessage.success('版本说明已保存')
    await load()
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '保存版本说明失败'))
  } finally {
    savingId.value = 0
  }
}

async function runDangerAction(item, action) {
  actionId.value = item.id
  try {
    if (action === 'publish') {
      await publishAdminTVAppRelease(item.id, {
        release_notes: item.release_notes,
        remarks: item.remarks
      }, clientType.value)
    } else if (action === 'offline') {
      await offlineAdminTVAppRelease(item.id, clientType.value)
    } else if (action === 'restore') {
      await restoreAdminTVAppRelease(item.id, clientType.value)
    } else if (action === 'delete') {
      await deleteAdminTVAppReleaseDraft(item.id, clientType.value)
    }
    ElMessage.success('操作已完成')
    await load()
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '操作失败'))
  } finally {
    actionId.value = 0
  }
}

async function confirmAction(item, action) {
  const actionText = action === 'offline'
    ? '下线'
    : action === 'restore'
      ? '恢复发布'
      : action === 'delete'
        ? '删除草稿'
        : '发布'
  if (action === 'publish') {
    await runDangerAction(item, action)
    return
  }
  try {
    await ElMessageBox.confirm(
      action === 'delete'
        ? `确认删除草稿 ${item.version_name} (${item.version_code}) 和对应的全部 APK 文件吗？`
        : `确认${actionText} ${item.version_name} (${item.version_code}) 吗？`,
      `${actionText}确认`,
      {
        type: action === 'delete' ? 'warning' : 'info',
        confirmButtonText: '确认',
        cancelButtonText: '取消'
      }
    )
  } catch (error) {
    if (error === 'cancel' || error === 'close') return
    ElMessage.error('操作确认失败，请重试')
    return
  }
  await runDangerAction(item, action)
}

async function downloadAPK(row, abi) {
  downloadingId.value = abi.id
  try {
    const blob = await downloadAdminTVAppAPK(row.id, abi.abi, clientType.value)
    if (blob.type.includes('application/json')) {
      const result = JSON.parse(await blob.text())
      throw new Error(result.msg || '安装包下载失败')
    }
    const link = document.createElement('a')
    const url = URL.createObjectURL(blob)
    link.href = url
    link.download = abi.file_name || 'release.apk'
    link.click()
    setTimeout(() => URL.revokeObjectURL(url), 1000)
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '安装包下载失败'))
  } finally {
    downloadingId.value = 0
  }
}

function setPageSize(size) {
  query.page_size = Number(size) || query.page_size
  query.page = 1
  load()
}

onMounted(load)

const versionChoice = ref(null)
const focusedVersion = computed(() =>
  currentItems.value.find(row => row.id === versionChoice.value)
  ?? currentItems.value.find(row => row.latest_recommended)
  ?? currentItems.value[0]
)
</script>

<template>
  <Layout>
    <template #header-actions>
      <el-button class="app-package-header-action" aria-label="刷新安装包列表" title="刷新安装包列表" :icon="Refresh" :loading="loading" @click="load">刷新</el-button>
      <el-button class="app-package-header-action" aria-label="上传 APK" title="上传 APK" type="primary" :icon="UploadFilled" :loading="uploadLoading" @click="uploadVisible = true">上传 APK</el-button>
    </template>

    <div class="page-shell app-package-page" data-density="compact">
      <Toolbar dense>
        <template #filters>
          <el-segmented class="client-type-switch" aria-label="选择应用" :model-value="clientType" :options="[
            { label: 'TV 端', value: 'android_tv' },
            { label: '手机端', value: 'android_phone' }
          ]" @update:modelValue="changeClientType" />
        </template>
        <template #actions>
          <el-button :icon="Filter" :aria-expanded="filtersVisible" aria-controls="package-filters" :class="{ 'is-active': filterCount }" @click="filtersVisible = !filtersVisible">
            筛选{{ filterCount ? ` (${filterCount})` : '' }}
          </el-button>
          <el-button :icon="FullScreen" :title="downloadQRCodeTitle" @click="openQRCode">下载二维码</el-button>
        </template>
      </Toolbar>

      <div v-show="filtersVisible" id="package-filters" class="package-filters">
        <el-input v-model="query.q" aria-label="安装包版本筛选" clearable placeholder="版本号、名称或时间" @clear="applyFilters" @keyup.enter="applyFilters" />
        <el-select v-model="query.status" aria-label="安装包状态筛选" clearable placeholder="全部状态" @change="applyFilters">
          <el-option label="草稿" value="draft" />
          <el-option v-if="clientMeta.supportsAbi" label="已发布 · 完整" value="published_complete" />
          <el-option v-if="clientMeta.supportsAbi" label="已发布 · 缺包" value="published_missing_abi" />
          <el-option v-else label="已发布" value="published_complete" />
          <el-option label="已下线" value="offline" />
        </el-select>
        <el-select v-if="clientMeta.supportsAbi" v-model="query.abi_completeness" aria-label="ABI 完整性筛选" clearable placeholder="架构完整性" @change="applyFilters">
          <el-option label="完整" value="complete" />
          <el-option label="缺少架构" value="missing" />
          <el-option label="空记录" value="empty" />
        </el-select>
        <el-switch v-model="query.current_published" aria-label="家庭可见筛选" active-text="只看家庭可见" inactive-text="查看全部" @change="applyFilters" />
        <el-button @click="applyFilters">查询</el-button>
        <el-button text @click="clearFilters">清空筛选</el-button>
      </div>

      <el-alert v-if="loadError" type="error" :closable="false" :title="loadError">
        <template #default><el-button link type="primary" @click="load">重试</el-button></template>
      </el-alert>
      <el-skeleton v-if="initialLoading" :rows="6" animated />
      <template v-else-if="!loadError || hasCurrentResult">
        <section class="release-panel" aria-label="发布记录" :aria-busy="loading">
          <EmptyState v-if="currentTotalCount === 0"
            :title="filterCount ? '没有符合条件的版本' : clientMeta.emptyTitle"
            :description="filterCount ? '请调整版本、状态或可见范围。' : clientMeta.emptyDesc"
          >
            <template #action>
              <el-button v-if="filterCount" @click="clearFilters">清空筛选</el-button>
              <el-button v-else type="primary" @click="uploadVisible = true">上传首个 APK</el-button>
            </template>
          </EmptyState>
          <template v-else>
            <div class="release-strip">
              <div class="release-index">
                <h2>{{ clientMeta.label }} · 版本</h2>
                <button v-for="row in currentItems" :key="row.id" type="button" :aria-pressed="focusedVersion?.id === row.id"
                  @click="versionChoice = row.id">
                  <strong :title="row.version_name">{{ row.version_name }}</strong>
                  <el-tag v-if="row.latest_recommended" type="success" size="small">推荐</el-tag>
                  <small>{{ statusText(row.publish_status) }} · {{ row.version_code }}</small>
                </button>
              </div>
              <article v-for="row in focusedVersion ? [focusedVersion] : []" :key="row.id"
                class="version-detail work-stack" :aria-label="`${clientMeta.label} ${row.version_name}`">
                <header class="work-bar">
                  <div class="version-cell">
                    <div class="version-main">
                      <el-tooltip :content="row.version_name" placement="top">
                        <strong class="compact-text version-name" tabindex="0" :aria-label="`版本名称：${row.version_name}`">{{ row.version_name }}</strong>
                      </el-tooltip>
                      <el-tag v-if="row.latest_recommended" size="small" type="success">推荐</el-tag>
                    </div>
                    <el-tooltip :content="`版本号 ${row.version_code}`" placement="top">
                      <span class="compact-text muted" tabindex="0" :aria-label="`版本号：${row.version_code}`">版本号 {{ row.version_code }}</span>
                    </el-tooltip>
                  </div>
                  <div class="status-cell">
                    <StatusIndicator :label="statusText(row.publish_status)" :tone="statusTone(row.publish_status)" />
                    <span class="muted" :title="`上传时间 ${formatDateTime(row.original_uploaded_at)}`">
                      {{ formatDateTime(row.original_uploaded_at).slice(0, 16) }} 上传
                    </span>
                  </div>
                </header>
                <section>
                  <h3>安装包下载</h3>
                  <div class="download-list">
                    <el-tooltip v-for="abi in row.abi_items" :key="abi.id" :content="abi.file_name" placement="top" :trigger="['hover', 'focus']" :trigger-keys="[]">
                      <button type="button" class="download-link" :disabled="!!downloadingId" @click="downloadAPK(row, abi)"
                        :aria-label="`下载 ${row.version_name} ${clientMeta.supportsAbi ? abi.abi : 'APK'}，${formatBytes(abi.file_size)}`"
                      >
                        <el-icon aria-hidden="true"><Download /></el-icon>
                        <span class="compact-text">{{ clientMeta.supportsAbi ? abi.abi : '下载 APK' }}</span>
                        <span class="muted">{{ downloadingId === abi.id ? '下载中…' : formatBytes(abi.file_size) }}</span>
                      </button>
                    </el-tooltip>
                    <template v-if="clientMeta.supportsAbi">
                      <span v-for="abi in row.missing_abis" :key="abi" class="missing-abi">缺少 {{ abi }}</span>
                    </template>
                    <span v-else-if="!row.abi_items?.length" class="muted">暂无 APK</span>
                  </div>
                </section>
                <section>
                  <h3>版本说明</h3>
                  <div class="notes-full" :title="row.release_notes">{{ row.release_notes || '暂无说明' }}</div>
                </section>
                <div class="release-actions">
                  <el-button text :aria-label="`编辑 ${row.version_name} 版本说明`" @click="openNotes(row)">编辑说明</el-button>
                  <el-dropdown trigger="click" placement="bottom-end">
                    <el-button :loading="actionId === row.id">更多操作<el-icon aria-hidden="true"><ArrowDown /></el-icon></el-button>
                    <template #dropdown>
                      <el-dropdown-menu>
                        <el-dropdown-item v-if="row.publish_status === 'draft'" @click="confirmAction(row, 'publish')">发布</el-dropdown-item>
                        <el-dropdown-item v-if="row.visible_to_family" @click="confirmAction(row, 'offline')">下线</el-dropdown-item>
                        <el-dropdown-item v-if="row.publish_status === 'offline'" @click="confirmAction(row, 'restore')">恢复发布</el-dropdown-item>
                        <el-dropdown-item v-if="row.publish_status === 'draft'" divided @click="confirmAction(row, 'delete')">删除草稿</el-dropdown-item>
                      </el-dropdown-menu>
                    </template>
                  </el-dropdown>
                </div>
              </article>
            </div>
          </template>
          <footer class="release-summary" aria-label="安装包摘要">
            <span>{{ filterCount ? '筛选结果' : '共' }} {{ currentTotalCount }} 个版本 · 当前页家庭可见 {{ visibleCount }} 个</span>
            <el-tooltip content="每个应用按版本号单独保留三版，包含草稿和已下线版本。同版本的多个架构只算一版。" placement="top">
              <span tabindex="0" class="retention-tip"><el-icon aria-hidden="true"><InfoFilled /></el-icon>上传后保留最新 3 版</span>
            </el-tooltip>
          </footer>
        </section>
        <AdminTablePagination
          v-if="currentTotalCount > query.page_size || query.page > 1"
          v-model:current-page="query.page"
          v-model:page-size="query.page_size"
          layout="total, prev, pager, next"
          :total="currentTotalCount"
          @current-change="load"
          @size-change="setPageSize"
        />
      </template>

      <el-dialog v-model="qrVisible" :title="downloadQRCodeTitle" width="min(320px, 92vw)" align-center>
        <div class="download-qr-card">
          <img v-if="downloadQRCodeDataURL" :src="downloadQRCodeDataURL" :alt="downloadQRCodeTitle" width="220" height="220">
        </div>
      </el-dialog>

      <el-dialog v-model="uploadVisible" :title="`${clientMeta.label} · 上传 APK`" width="min(480px, 92vw)" align-center
        :close-on-click-modal="false" :show-close="!uploadLoading" :close-on-press-escape="!uploadLoading" @closed="uploadFiles = []"
      >
        <div class="upload-panel">
          <div>
            <strong>{{ clientMeta.packageName }}</strong>
            <div class="muted">{{ clientMeta.uploadTip }}</div>
          </div>
          <el-upload v-model:file-list="uploadFiles" drag :auto-upload="false" :disabled="uploadLoading" accept=".apk" :on-change="onUploadChange">
            <el-icon class="upload-icon" aria-hidden="true"><UploadFilled /></el-icon>
            <div>{{ uploadFiles.length ? '点击或拖入新文件以重新选择' : '拖入 APK 或点击选择文件' }}</div>
          </el-upload>
          <div class="upload-policy">
            <strong>上传成功后仅保留最新 3 版</strong>
            <div>按版本号自动删除更早的版本和文件。草稿和已下线版本也计入，上传新版本后需手动发布。</div>
          </div>
          <span class="muted">同版本{{ clientMeta.supportsAbi ? '同架构' : '' }}的文件已存在时，请使用替换上传。已发布的版本需先下线。</span>
        </div>
        <template #footer>
          <el-button :disabled="!uploadFiles.length || uploadLoading" @click="uploadAPK(true)">替换上传</el-button>
          <el-button type="primary" :disabled="!uploadFiles.length" :loading="uploadLoading" @click="uploadAPK(false)">上传并建档</el-button>
        </template>
      </el-dialog>

      <el-dialog v-model="editVisible" title="编辑版本说明" width="min(520px, 92vw)" align-center
        :close-on-click-modal="false" :show-close="!savingId" :close-on-press-escape="!savingId"
      >
        <template v-if="editing">
          <div class="editing-version">{{ clientMeta.label }} · {{ editing.version_name }} ({{ editing.version_code }})</div>
          <el-form label-position="top">
            <el-form-item label="版本说明">
              <el-input v-model="editing.release_notes" :aria-label="`${editing.version_name} 版本说明`" type="textarea" :rows="4" placeholder="发布后家庭成员可见" />
            </el-form-item>
            <el-form-item label="管理端备注">
              <el-input v-model="editing.remarks" :aria-label="`${editing.version_name} 管理端备注`" type="textarea" :rows="2" placeholder="仅管理员可见" />
            </el-form-item>
          </el-form>
          <div class="muted">上传时间 {{ formatDateTime(editing.original_uploaded_at) }}</div>
          <div class="muted">首次发布 {{ formatDateTime(editing.published_at) }}</div>
          <div class="muted">状态变更 {{ formatDateTime(editing.last_status_changed_at) }}</div>
        </template>
        <template #footer>
          <el-button :disabled="!!savingId" @click="editVisible = false">取消</el-button>
          <el-button type="primary" :loading="!!savingId" @click="saveNotes(editing)">保存说明</el-button>
        </template>
      </el-dialog>
    </div>
  </Layout>
</template>

<style scoped>
.app-package-page {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
}

.client-type-switch {
  width: 180px;
}

.package-filters,
.release-actions,
.release-summary,
.retention-tip,
.version-main,
.download-link {
  display: flex;
  align-items: center;
  gap: var(--space-2);
}

.package-filters {
  flex-wrap: wrap;
  padding: var(--space-3);
  background: var(--bg-surface-muted);
  border-radius: var(--radius-md);
}

.package-filters .el-input { flex: 1 1 175px; }
.package-filters .el-select { width: 150px; }
.package-filters .el-button + .el-button { margin-left: 0; }

.release-panel {
  min-width: 0;
  border: 1px solid var(--line-soft);
  border-radius: var(--radius-md);
  background: var(--bg-surface);
  container-type: inline-size;
}

.release-summary { border-top: 1px solid var(--line-soft); }

.version-cell,
.status-cell,
.download-list {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-1);
}

.version-name {
  font-size: var(--text-h2);
  font-variant-numeric: tabular-nums;
}

.version-main .el-tag { flex-shrink: 0; }

.compact-text {
  display: block;
  min-width: 0;
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.muted,
.missing-abi,
.release-summary {
  color: var(--text-muted);
  font-size: var(--text-caption);
  line-height: var(--leading-caption);
}

.download-link {
  width: fit-content;
  max-width: 100%;
  min-height: 26px;
  border: 0;
  padding: 0;
  color: var(--text-primary);
  background: none;
  font: inherit;
  font-size: var(--text-small);
  font-weight: 500;
  cursor: pointer;
}

.download-link .el-icon { color: var(--primary-text); }
.download-link .muted { flex: none; font-weight: 400; }
.download-link:hover .compact-text { text-decoration: underline; }
.download-link:disabled { cursor: wait; opacity: 0.7; }
.missing-abi { color: var(--warning-600); }

.download-link:focus-visible,
.retention-tip:focus-visible,
.compact-text:focus-visible {
  outline: 2px solid var(--line-focus);
  outline-offset: 2px;
  border-radius: var(--radius-sm);
}

.release-actions { justify-content: flex-end; }
.release-actions .el-icon { margin-left: var(--space-1); }

.release-summary {
  flex-wrap: wrap;
  justify-content: space-between;
  padding: var(--space-3) var(--space-5);
}

.retention-tip { gap: var(--space-1); cursor: help; }

.download-qr-card {
  display: grid;
  justify-content: center;
}

.upload-panel {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
  line-height: var(--leading-body);
}

.upload-icon { font-size: var(--text-kpi); color: var(--text-muted); }

.upload-policy {
  padding: var(--space-3);
  background: var(--bg-surface-muted);
  border-radius: var(--radius-sm);
  color: var(--text-secondary);
  font-size: var(--text-small);
}

.editing-version {
  font-weight: 600;
  overflow-wrap: anywhere;
  margin-bottom: var(--space-4);
}

@container (max-width: 620px) {
  .status-cell { justify-items: end; }
  .status-cell :deep(.status-indicator) { justify-self: end; }
  .download-list {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    align-items: center;
    gap: var(--space-2);
    margin-top: var(--space-1);
  }
  .download-link {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: 0 var(--space-2);
    width: 100%;
    min-height: 44px;
    padding: var(--space-1) var(--space-2);
    border-radius: var(--radius-sm);
    text-align: left;
    line-height: var(--leading-caption);
    background: var(--bg-surface-muted);
  }
  .download-link .el-icon { grid-row: span 2; }
  .download-link .muted { grid-column: 2; }
  .missing-abi { text-align: center; }
  .release-summary { padding-inline: var(--space-4); }
}

@media (max-width: 63.9375rem) {
  .client-type-switch :deep(.el-segmented__item) {
    min-height: 44px;
  }
  .download-link { min-height: 44px; }
}

@media (max-width: 30rem) {
  .client-type-switch { width: 100%; }
  .app-package-page :deep(.admin-toolbar__actions) { width: 100%; }
  .app-package-page :deep(.admin-toolbar__actions .el-button) { flex: 1; }
  .package-filters .el-input, .package-filters .el-switch { flex-basis: 100%; }
  .package-filters .el-select { flex: 1 1 110px; }
  .app-package-header-action {
    width: 44px;
    min-width: 44px;
    padding: 0;
    font-size: 0;
  }

  .app-package-header-action :deep(.el-icon) {
    margin-right: 0;
    font-size: var(--el-font-size-base);
  }

  .app-package-header-action :deep(.el-icon + span) {
    margin-left: 0;
  }
}

.release-strip { display:grid; grid-template-columns:minmax(190px,29%) minmax(0,1fr); gap:20px; padding:16px; }
.release-index { border-right:1px solid var(--line-soft); padding-right:16px; min-width:0; }
.release-index h2, .version-detail h3 { font-size:var(--text-body); margin:0 0 12px; }
.release-index button { width:100%; display:flex; align-items:center; flex-wrap:wrap; padding:14px; gap:8px; text-align:left; cursor:pointer; border:0; background:transparent; border-radius:var(--radius-sm); color:var(--text-primary); overflow-wrap:anywhere; }
.release-index button:hover { background:var(--bg-surface-muted); }
.release-index button[aria-pressed=true] { background:var(--selection-bg); color:var(--primary-text); }
.release-index strong { overflow:hidden; white-space:nowrap; text-overflow:ellipsis; }
.version-detail .version-name { white-space:normal; overflow-wrap:anywhere; }
.release-index small { width:100%; color:var(--text-muted); }
.version-detail > section { border-top:1px solid var(--line-soft); padding-top:14px; }
.version-detail .download-list { display:flex; flex-wrap:wrap; gap:12px; }
.version-detail .download-link { max-width:100%; }
.version-detail .release-actions { flex-wrap:wrap; }
.version-detail .work-bar > * { min-width:0; max-width:100%; }
.notes-full { white-space:pre-wrap; overflow-wrap:anywhere; font-size:var(--text-small); }
@media(max-width:48rem) {
  .release-strip { grid-template-columns:minmax(0,1fr); padding:12px; }
  .release-index { display:flex; flex-wrap:wrap; border-right:0; padding:0; gap:6px; }
  .release-index h2 { width:100%; }
  .release-index button { flex:1 1 120px; padding:8px; }
}
</style>
