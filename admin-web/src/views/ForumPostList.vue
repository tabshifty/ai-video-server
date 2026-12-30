<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { ArrowDown, ArrowUp, FolderAdd, Paperclip, Refresh, Search, TopRight } from '@element-plus/icons-vue'
import { useRouter } from 'vue-router'
import ForumIngestDialog from '../components/ForumIngestDialog.vue'
import AdminTablePagination from '../components/AdminTablePagination.vue'
import Layout from '../components/Layout.vue'
import EmptyState from '../components/base/EmptyState.vue'
import SectionCard from '../components/base/SectionCard.vue'
import StatusIndicator from '../components/base/StatusIndicator.vue'
import Toolbar from '../components/base/Toolbar.vue'
import { cloudDownloadStatuses, createCloudDownload, getAdminForumPosts, retryCloudDownload } from '../api/admin'
import { formatAdminDateTime } from '../utils/dateTime'
import { getEd2kInfoHash, getEd2kLinkLabel } from './toolbox.helpers'

const CLOUD_ACTIVE_STATUSES = new Set(['pending', 'submitting', 'queued', 'ready', 'downloading'])
const CLOUD_BLOCKED_REASON_LABELS = {
  login_required: '需要登录 115',
  quota_exhausted: '配额不足',
  browser_down: '浏览器未运行',
  needs_attention: '需要人工确认'
}

const router = useRouter()
const expanded = reactive(new Set())
const previewLimit = 3
const receipts = reactive(new Map())
const openingPost = ref('')
const ingest = ref(null)
const list = ref([])
const total = ref(0)
const loading = ref(false)
const loaded = ref(false)
const loadError = ref('')
const query = reactive({ page: 1, page_size: 20, q: '' })
const searchDraft = ref('')
const cloudStatuses = ref({})
const cloudSubmitting = ref(new Set())
let loadSequence = 0
let cloudStatusSequence = 0

const initialLoading = computed(() => loading.value && !loaded.value)
const hasAppliedSearch = computed(() => query.q.length > 0)

function extractErrorMessage(error, fallback) {
  const responseMessage = error?.response?.data?.msg
  if (typeof responseMessage === 'string' && responseMessage.trim()) {
    return responseMessage.trim()
  }
  if (typeof error?.message === 'string' && error.message.trim()) {
    return error.message.trim()
  }
  return fallback
}

async function load() {
  const sequence = ++loadSequence
  loading.value = true
  try {
    const data = await getAdminForumPosts({
      page: query.page,
      page_size: query.page_size,
      q: query.q
    })
    if (sequence !== loadSequence) return

    loadError.value = ''
    list.value = Array.isArray(data?.items) ? data.items : []
    expanded.clear()
    total.value = Number(data?.total_count || 0)
    refreshCloudStatuses()
  } catch (error) {
    if (sequence !== loadSequence) return
    loadError.value = extractErrorMessage(error, '加载论坛资源失败')
  } finally {
    if (sequence === loadSequence) {
      loaded.value = true
      loading.value = false
    }
  }
}

function setPage(page) {
  query.page = page
  list.value = []
  loaded.value = false
  loadError.value = ''
  load()
}

function setPageSize(size) {
  query.page_size = Number(size) || query.page_size
  query.page = 1
  list.value = []
  loaded.value = false
  loadError.value = ''
  load()
}

function applySearch() {
  query.q = searchDraft.value.trim()
  query.page = 1
  list.value = []
  loaded.value = false
  loadError.value = ''
  load()
}

function clearSearch() {
  searchDraft.value = ''
  applySearch()
}

function cloudLinkKey(link) {
  return getEd2kInfoHash(link) || String(link || '').trim()
}

function normalizeCloudStatuses(payload) {
  const statuses = payload?.statuses
  if (!statuses || typeof statuses !== 'object') {
    return {}
  }
  return Object.entries(statuses).reduce((result, [hash, status]) => {
    const key = String(hash || '').trim().toLowerCase()
    if (key && status) {
      result[key] = status
    }
    return result
  }, {})
}

async function refreshCloudStatuses() {
  const hashes = [...new Set(
    list.value.flatMap((row) => (Array.isArray(row?.ed2k_links) ? row.ed2k_links : [])
      .map(getEd2kInfoHash)
      .filter(Boolean))
  )]
  const sequence = ++cloudStatusSequence
  if (hashes.length === 0) {
    cloudStatuses.value = {}
    return
  }
  try {
    // 服务端仅处理前 200 个哈希，长帖较多时分组查询。
    const requests = []
    for (let i = 0; i < hashes.length; i += 200) {
      requests.push(cloudDownloadStatuses(hashes.slice(i, i + 200)))
    }
    const responses = await Promise.all(requests)
    if (sequence !== cloudStatusSequence) return
    cloudStatuses.value = Object.assign({}, ...responses.map(normalizeCloudStatuses))
  } catch (error) {
    if (sequence !== cloudStatusSequence) return
    console.warn('[ForumPostList] refreshCloudStatuses failed:', error)
  }
}

function visibleLinks(row) {
  return expanded.has(row.id) ? row.ed2k_links : row.ed2k_links.slice(0, previewLimit)
}

function toggleLinks(id) {
  if (expanded.has(id)) expanded.delete(id)
  else expanded.add(id)
}

async function openIngest(row) {
  if (openingPost.value || ingest.value) return
  openingPost.value = row.id
  try {
    const hashes = [...new Set(row.ed2k_links.map(getEd2kInfoHash).filter(Boolean))]
    const statuses = hashes.length ? normalizeCloudStatuses(await cloudDownloadStatuses(hashes)) : {}
    if (list.value.includes(row)) ingest.value = { row, statuses }
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '核对下载状态失败，请重试'))
  } finally {
    openingPost.value = ''
  }
}

function submitted(receipt) {
  receipts.set(ingest.value.row.id, receipt)
  refreshCloudStatuses()
}

function viewBatch(id) {
  router.push({ path: '/cloud-downloads', query: { ingest_batch_id: id } })
}

function cloudTaskFor(link) {
  const hash = getEd2kInfoHash(link)
  return hash ? cloudStatuses.value[hash] || null : null
}

function cloudBlockedReason(reason) {
  return CLOUD_BLOCKED_REASON_LABELS[reason] || reason || ''
}

function cloudActionFor(link) {
  const task = cloudTaskFor(link)
  if (!task) {
    return { label: '发送到115', disabled: false, action: 'create', tooltip: '' }
  }
  const status = String(task.status || '')
  if (CLOUD_ACTIVE_STATUSES.has(status)) {
    return { label: '进行中', disabled: true, action: '', tooltip: '' }
  }
  if (status === 'completed') {
    if (['imported', 'skipped_existing'].includes(task.import_status)) {
      return { label: '已入库', disabled: true, action: '', tooltip: '' }
    }
    return { label: '已下载', disabled: true, action: '', tooltip: '' }
  }
  if (status === 'failed') {
    return { label: '重试', disabled: false, action: 'retry', tooltip: '' }
  }
  if (status === 'blocked') {
    // blocked 任务需要人工处理后才能继续；允许在这里直接重新入队，
    // 避免扫码登录后任务永远停在「需处理」。
    return { label: '重试', disabled: false, action: 'retry', tooltip: cloudBlockedReason(task.blocked_reason) }
  }
  return { label: '进行中', disabled: true, action: '', tooltip: '' }
}

function isCloudSubmitting(link) {
  return cloudSubmitting.value.has(cloudLinkKey(link))
}

function setCloudSubmitting(link, active) {
  const key = cloudLinkKey(link)
  const next = new Set(cloudSubmitting.value)
  if (active) {
    next.add(key)
  } else {
    next.delete(key)
  }
  cloudSubmitting.value = next
}

async function handleCloudAction(row, ed2kLink) {
  const action = cloudActionFor(ed2kLink)
  if (action.disabled || isCloudSubmitting(ed2kLink)) return
  setCloudSubmitting(ed2kLink, true)
  const hash = getEd2kInfoHash(ed2kLink)
  try {
    if (action.action === 'retry') {
      const task = cloudTaskFor(ed2kLink)
      if (!task?.task_id) {
        throw new Error('未找到云下载任务')
      }
      await retryCloudDownload(task.task_id)
      if (hash) {
        cloudStatuses.value = { ...cloudStatuses.value, [hash]: { ...task, status: 'pending', blocked_reason: '' } }
      }
      ElMessage.success('已提交重试')
    } else {
      await createCloudDownload({ post_id: row.id, link: ed2kLink })
      if (hash) {
        cloudStatuses.value = {
          ...cloudStatuses.value,
          [hash]: { task_id: null, status: 'pending', blocked_reason: '' }
        }
      }
      ElMessage.success('已发送到 115')
    }
    await refreshCloudStatuses()
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, action.action === 'retry' ? '重试云下载任务失败' : '发送到 115 失败'))
  } finally {
    setCloudSubmitting(ed2kLink, false)
  }
}

onMounted(load)

const readingId = ref(null)
const reading = computed(() => list.value.find(row => row.id === readingId.value) ?? list.value[0])
</script>

<template>
  <Layout>
    <template #header-actions>
      <el-tooltip content="刷新论坛资源" placement="bottom">
        <el-button
          class="forum-refresh"
          circle
          :icon="Refresh"
          :loading="loading"
          aria-label="刷新论坛资源"
          title="刷新论坛资源"
          @click="load"
        />
      </el-tooltip>
    </template>

    <div class="page-shell forum-resource-page" data-density="compact">
      <el-alert v-if="loadError" type="error" :closable="false" :title="loadError">
        <template #default>
          <el-button link type="primary" @click="load">重试</el-button>
        </template>
      </el-alert>

      <el-skeleton v-if="initialLoading" :rows="10" animated />

      <SectionCard v-else-if="!loadError || list.length > 0" dense>
        <Toolbar dense>
          <template #filters>
            <el-input
              v-model="searchDraft"
              class="forum-search"
              clearable
              :maxlength="200"
              :prefix-icon="Search"
              placeholder="按标题搜索"
              aria-label="按标题搜索论坛资源"
              @keyup.enter="applySearch"
              @clear="clearSearch"
            />
            <el-button :icon="Search" :loading="loading" @click="applySearch">搜索</el-button>
          </template>
          <template #actions>
            <span class="post-total tabular-num">共 {{ total }} 篇帖子</span>
          </template>
        </Toolbar>

        <EmptyState
          v-if="list.length === 0"
          :title="hasAppliedSearch ? '未找到匹配的论坛资源' : '暂无论坛资源'"
          :description="hasAppliedSearch ? '请调整标题关键词后重试' : '当前没有可展示的论坛资源'"
        />

        <template v-else>
          <div v-loading="loading" class="post-reader">
            <div class="work-list thread-index" aria-label="主题列表">
              <button type="button" v-for="post in list" :key="post.id" class="work-row" :aria-pressed="reading?.id === post.id"
                @click="readingId = post.id">
                <span>
                  <strong :title="post.title">{{ post.title }}</strong>
                  <small>{{ formatAdminDateTime(post.observed_at) }} · ED2K {{ post.ed2k_links?.length || 0 }} · 附件 {{ post.attachments?.length || 0 }}</small>
                </span>
                <StatusIndicator v-if="post.inspection_status === 'restricted'" label="受限" tone="warning" />
              </button>
            </div>
            <article v-for="row in reading ? [reading] : []" :key="row.id" class="forum-post">
              <div class="post-info">
                <div class="post-meta">
                  <time class="tabular-num" :datetime="row.observed_at">{{ formatAdminDateTime(row.observed_at) }}</time>
                  <StatusIndicator v-if="row.inspection_status === 'restricted'" label="受限" tone="warning" />
                </div>
                <a class="forum-link post-title" :href="row.url" target="_blank" rel="noopener noreferrer" :title="row.title">
                  {{ row.title }} <el-icon><TopRight /></el-icon>
                </a>
                <div v-if="row.attachments?.length" class="post-files" aria-label="文件链接">
                  <a
                    v-for="(attachment, index) in row.attachments"
                    :key="`${row.id}:attachment:${index}`"
                    class="forum-link post-file"
                    :href="attachment"
                    target="_blank"
                    rel="noopener noreferrer"
                    :title="attachment"
                  >
                    <el-icon><Paperclip /></el-icon> 文件 {{ index + 1 }}
                  </a>
                </div>
              </div>
              <section v-if="row.ed2k_links?.length" class="post-resources" aria-label="ED2K 资源">
                <header class="post-tools">
                  <strong class="tabular-num">ED2K <span>{{ row.ed2k_links.length }}</span></strong>
                  <el-button
                    type="primary" size="small" :icon="FolderAdd"
                    :loading="openingPost === row.id"
                    :disabled="!!openingPost && openingPost !== row.id"
                    @click="openIngest(row)"
                  >{{ receipts.get(row.id)?.remaining ? '继续下一批' : '批量入库' }}</el-button>
                </header>
                <div v-if="receipts.has(row.id)" class="post-receipt" role="status">
                  <span>本次已加入 {{ receipts.get(row.id).accepted }} 条</span>
                  <span v-if="receipts.get(row.id).remaining">剩余 {{ receipts.get(row.id).remaining }} 条可选</span>
                  <el-button
                    v-for="(id, i) in receipts.get(row.id).batches" :key="id" link type="primary" @click="viewBatch(id)"
                  >查看入库批次{{ receipts.get(row.id).batches.length > 1 ? i + 1 : '' }}</el-button>
                  <details v-if="receipts.get(row.id).failed.length">
                    <summary>{{ receipts.get(row.id).failed.length }} 条未加入</summary>
                    <div v-for="item in receipts.get(row.id).failed" :key="item.link">
                      {{ getEd2kLinkLabel(item.link) }} · {{ item.message || '请刷新后重试' }}
                    </div>
                  </details>
                </div>
                <div
                  v-for="(ed2kLink, index) in visibleLinks(row)"
                  :key="`${row.id}:ed2k:${index}`"
                  class="resource-link-row"
                >
                  <span class="link-number tabular-num">{{ String(index + 1).padStart(2, '0') }}</span>
                  <a class="forum-link" :href="ed2kLink" :title="ed2kLink">{{ getEd2kLinkLabel(ed2kLink) }}</a>
                  <el-tooltip
                    :content="cloudActionFor(ed2kLink).tooltip"
                    :disabled="!cloudActionFor(ed2kLink).tooltip"
                    placement="top"
                  >
                    <span class="resource-link-action">
                      <el-button
                        size="small" type="primary" plain
                        :disabled="cloudActionFor(ed2kLink).disabled || isCloudSubmitting(ed2kLink)"
                        :loading="isCloudSubmitting(ed2kLink)"
                        @click="handleCloudAction(row, ed2kLink)"
                      >{{ cloudActionFor(ed2kLink).label }}</el-button>
                    </span>
                  </el-tooltip>
                </div>
                <el-button
                  v-if="row.ed2k_links.length > previewLimit" class="expand-links" text
                  :icon="expanded.has(row.id) ? ArrowUp : ArrowDown"
                  :aria-expanded="expanded.has(row.id)" @click="toggleLinks(row.id)"
                >{{ expanded.has(row.id) ? '收起资源' : `展开其余 ${row.ed2k_links.length - previewLimit} 条` }}</el-button>
              </section>
              <span v-else class="empty-resource">暂无 ED2K 资源</span>
            </article>
          </div>

          <div class="action-row">
            <AdminTablePagination
              :current-page="query.page"
              :page-size="query.page_size"
              layout="total, prev, pager, next"
              :total="total"
              :disabled="loading"
              @current-change="setPage"
              @size-change="setPageSize"
            />
          </div>
        </template>
      </SectionCard>
    </div>
    <ForumIngestDialog
      v-if="ingest"
      :post="ingest.row"
      :statuses="ingest.statuses"
      :previous="receipts.get(ingest.row.id)"
      @submitted="submitted"
      @close="ingest = null"
    />
  </Layout>
</template>

<style scoped>
.forum-resource-page {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
}

.forum-resource-page :deep(.admin-toolbar__filters) { flex-wrap: nowrap; }
.forum-search { width: min(24rem, 100%); min-width: 0; }
.post-total, .post-meta, .empty-resource, .link-number {
  color: var(--text-muted);
  font-size: 12px;
}
.forum-list { border-top: 1px solid var(--line-strong); }
.forum-post {
  display: grid;
  grid-template-columns: minmax(0, 2fr) minmax(0, 3fr);
  gap: clamp(20px, 3vw, 48px);
  padding: 18px 4px;
  border-bottom: 1px solid var(--line-soft);
}
.post-info, .post-resources { min-width: 0; }
.post-meta, .post-files, .post-tools, .post-receipt {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  align-items: center;
}
.post-meta { min-height: 24px; margin-bottom: 4px; }
.forum-link {
  color: var(--text-primary);
  line-height: 1.55;
  overflow-wrap: anywhere;
  text-decoration: none;
  transition: color 160ms ease;
}
.forum-link:hover, .forum-link:focus-visible {
  color: var(--primary-text);
  text-decoration: underline;
  text-underline-offset: 3px;
}
.forum-link:focus-visible { outline: 2px solid var(--line-focus); outline-offset: 2px; }
.post-title { font-weight: 600; font-size: 15px; }
.post-title .el-icon { vertical-align: middle; color: var(--text-muted); }
.post-files { margin-top: 10px; }
.post-file {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 4px 8px;
  background: var(--bg-surface-muted);
  border-radius: 6px;
  font-size: 12px;
}
.post-tools { justify-content: space-between; margin-bottom: 6px; }
.post-tools strong { font-size: 12px; }
.post-tools strong span {
  background: var(--bg-surface-muted);
  border-radius: 6px;
  padding: 2px 7px;
  margin-left: 4px;
}
.post-receipt {
  padding: 8px 10px;
  background: var(--bg-surface-muted);
  border-radius: 6px;
  font-size: 13px;
  overflow-wrap: anywhere;
}
.post-receipt details { width: 100%; }
.post-receipt summary { cursor: pointer; color: var(--primary-text); }
.resource-link-row {
  display: grid;
  grid-template-columns: 2ch minmax(0, 1fr) auto;
  align-items: center;
  gap: 12px;
  padding: 5px 0;
  font-size: 13px;
}
.resource-link-row + .resource-link-row { border-top: 1px solid var(--line-soft); }
.resource-link-action { display: inline-flex; }
.resource-link-action :deep(.el-button) { min-width: 86px; }
.resource-link-action :deep(.el-button.is-disabled) {
  background: var(--bg-surface-muted);
  color: var(--text-secondary);
  border-color: transparent;
}
.expand-links { font-size: 13px; width: 100%; color: var(--text-secondary); }
.action-row { padding-top: var(--space-2); }

@media (max-width: 63.9375rem) {
  .forum-post { grid-template-columns: minmax(0, 1fr); gap: 14px; }
  .forum-link, .forum-refresh, .post-tools :deep(.el-button), .expand-links,
  .resource-link-action :deep(.el-button) {
    min-height: 44px;
    display: inline-flex;
    align-items: center;
  }
  .post-title .el-icon { flex-shrink: 0; }
}

@media (prefers-reduced-motion: reduce) {
  .forum-link { transition: none; }
}

.post-reader { display:grid; grid-template-columns:minmax(0,36%) minmax(0,1fr); gap:24px; margin-top:14px; align-items:start; }
.post-reader .forum-post { grid-template-columns:minmax(0,1fr); gap:18px; border-top:1px solid var(--line-strong); }
.thread-index { max-height:68vh; overflow:auto; overscroll-behavior:contain; }
.thread-index .work-row { grid-template-columns:minmax(0,1fr) auto; }
.thread-index strong { display:-webkit-box; white-space:normal; overflow-wrap:anywhere; -webkit-line-clamp:2; -webkit-box-orient:vertical; }
@media(max-width:63.9375rem) {
  .post-reader { grid-template-columns:minmax(0,1fr); gap:12px; }
  .thread-index { max-height:32vh; }
}
</style>
