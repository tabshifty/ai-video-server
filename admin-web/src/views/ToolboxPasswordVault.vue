<script setup>
import { confirmAction } from '../utils/confirmAction'
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { Back, CopyDocument, Delete, Edit, Key, Plus, Refresh, Search, View } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'
import AdminTablePagination from '../components/AdminTablePagination.vue'
import EmptyState from '../components/base/EmptyState.vue'
import PageHeader from '../components/base/PageHeader.vue'
import SectionCard from '../components/base/SectionCard.vue'
import Toolbar from '../components/base/Toolbar.vue'
import {
  createAdminPasswordVaultEntry,
  deleteAdminPasswordVaultEntry,
  getAdminPasswordVaultEntries,
  getAdminPasswordVaultPassword,
  updateAdminPasswordVaultEntry
} from '../api/admin'
import { formatAdminDateTime } from '../utils/dateTime'

const router = useRouter()
const insecurePage = typeof window !== 'undefined' && !window.isSecureContext
const loading = ref(false)
const saving = ref(false)
const passwordLoading = ref(false)
const deletingId = ref('')
const list = ref([])
const total = ref(0)
const dialogVisible = ref(false)
const formMode = ref('create')
const editingId = ref('')
const passwordDialogVisible = ref(false)
const passwordDialogTitle = ref('')
const passwordValue = ref('')
const query = reactive({
  page: 1,
  page_size: 20,
  q: ''
})
const form = reactive(createEmptyForm())

const hasEntries = computed(() => list.value.length > 0)
const dialogTitle = computed(() => (formMode.value === 'create' ? '新增密码条目' : '修改密码条目'))
const passwordPlaceholder = computed(() => (formMode.value === 'create' ? '请输入密码' : '留空则保持原密码'))

function createEmptyForm() {
  return {
    name: '',
    account: '',
    password: '',
    url: '',
    note: ''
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

function resetForm() {
  Object.assign(form, createEmptyForm())
}

function returnToToolbox() {
  router.push('/toolbox')
}

async function loadEntries() {
  loading.value = true
  try {
    const data = await getAdminPasswordVaultEntries({
      page: query.page,
      page_size: query.page_size,
      q: query.q
    })
    list.value = data.items || []
    total.value = Number(data.total_count || 0)
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '加载密码条目失败'))
  } finally {
    loading.value = false
  }
}

function applySearch() {
  query.page = 1
  void loadEntries()
}

function clearSearch() {
  query.q = ''
  applySearch()
}

function openCreateDialog() {
  formMode.value = 'create'
  editingId.value = ''
  resetForm()
  dialogVisible.value = true
}

function openEditDialog(row) {
  formMode.value = 'edit'
  editingId.value = row.id
  Object.assign(form, {
    name: row.name || '',
    account: row.account || '',
    password: '',
    url: row.url || '',
    note: row.note || ''
  })
  dialogVisible.value = true
}

function buildPayload() {
  return {
    name: form.name.trim(),
    account: form.account.trim(),
    password: form.password,
    url: form.url.trim(),
    note: form.note.trim()
  }
}

async function saveEntry() {
  const payload = buildPayload()
  if (!payload.name) {
    ElMessage.warning('请填写名称')
    return
  }
  if (formMode.value === 'create' && !payload.password.trim()) {
    ElMessage.warning('请填写密码')
    return
  }
  saving.value = true
  try {
    if (formMode.value === 'create') {
      await createAdminPasswordVaultEntry(payload)
      ElMessage.success('密码条目已新增')
    } else {
      await updateAdminPasswordVaultEntry(editingId.value, payload)
      ElMessage.success('密码条目已更新')
    }
    dialogVisible.value = false
    await loadEntries()
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '保存密码条目失败'))
  } finally {
    saving.value = false
  }
}

async function fetchPassword(row) {
  const data = await getAdminPasswordVaultPassword(row.id)
  return String(data?.password || '')
}

async function showPassword(row) {
  passwordLoading.value = true
  try {
    passwordValue.value = await fetchPassword(row)
    passwordDialogTitle.value = `密码：${row.name || row.account || row.id}`
    passwordDialogVisible.value = true
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '读取密码失败'))
  } finally {
    passwordLoading.value = false
  }
}

async function copyText(text, successMessage) {
  if (String(text || '') === '') {
    ElMessage.warning('没有可复制的内容')
    return
  }
  try {
    if (typeof navigator !== 'undefined' && navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text)
    } else if (typeof document !== 'undefined') {
      const input = document.createElement('textarea')
      input.value = text
      input.setAttribute('readonly', 'readonly')
      input.style.position = 'fixed'
      input.style.opacity = '0'
      document.body.appendChild(input)
      input.select()
      document.execCommand('copy')
      document.body.removeChild(input)
    } else {
      throw new Error('当前环境不支持复制')
    }
    ElMessage.success(successMessage)
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '复制失败'))
  }
}

// 复制账号/密码合并为一个下拉：五个并排按钮会把操作列挤成两行
function handleCopyCommand(command, row) {
  if (command === 'account') {
    copyAccount(row)
    return
  }
  if (command === 'password') {
    copyPassword(row)
  }
}

async function copyAccount(row) {
  await copyText(row.account || '', '账号已复制')
}

async function copyPassword(row) {
  passwordLoading.value = true
  try {
    const password = await fetchPassword(row)
    await copyText(password, '密码已复制')
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '复制密码失败'))
  } finally {
    passwordLoading.value = false
  }
}

async function deleteEntry(row) {
  try {
    await confirmAction(`删除「${row.name || row.account || row.id}」的密码记录？无法恢复，外部服务账号不受影响。`, '删除密码条目')
  } catch (_) {
    return
  }

  deletingId.value = row.id
  try {
    await deleteAdminPasswordVaultEntry(row.id)
    ElMessage.success('密码条目已删除')
    await loadEntries()
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '删除密码条目失败'))
  } finally {
    deletingId.value = ''
  }
}

function setPageSize(size) {
  query.page_size = Number(size) || query.page_size
  query.page = 1
  loadEntries()
}

onMounted(loadEntries)

const entryId = ref(null)
</script>

<template>
  <main class="tool-workspace password-vault-tool" data-density="form">
    <div class="tool-workspace__inner">
      <div class="tool-workspace__topbar">
        <el-button :icon="Back" @click="returnToToolbox">返回工具箱</el-button>
      </div>

      <PageHeader title="密码管理" subtitle="记录外部服务、网站和设备的账号密码。" />
      <el-alert v-if="insecurePage" type="warning" show-icon :closable="false"
        title="浏览器未将当前页面识别为安全上下文。建议切换到可信 HTTPS 连接后再输入、显示或复制密码。" />

      <SectionCard data-density="compact">
        <Toolbar dense>
          <template #filters>
            <el-input
              v-model="query.q"
              class="password-vault-tool__search"
              clearable
              :prefix-icon="Search"
              placeholder="搜索名称、账号、网址、备注"
              aria-label="密码库搜索"
              @clear="clearSearch"
              @keyup.enter="applySearch"
            />
            <el-button :icon="Search" @click="applySearch">搜索</el-button>
          </template>
          <template #actions>
            <el-button :icon="Refresh" :loading="loading" @click="loadEntries">刷新</el-button>
            <el-button type="primary" :icon="Plus" @click="openCreateDialog">新增条目</el-button>
          </template>
        </Toolbar>

        <EmptyState
          v-if="!loading && !hasEntries"
          title="暂无密码条目"
          description="点击“新增条目”记录第一个外部账号密码"
        >
          <template #action>
            <el-button type="primary" :icon="Plus" @click="openCreateDialog">新增条目</el-button>
          </template>
        </EmptyState>

        <template v-else>
          <div v-loading="loading" class="vault-index work-list">
            <article v-for="row in list" :key="row.id">
              <button type="button" class="work-row" :aria-expanded="entryId === row.id"
                @click="entryId = entryId === row.id ? null : row.id">
                <el-icon><Key /></el-icon>
                <span><strong :title="row.name">{{ row.name }}</strong><small :title="row.account">{{ row.account }}</small></span>
                <time>{{ formatDateTime(row.updated_at) }}</time>
                <span>{{ entryId === row.id ? '收起' : '管理' }}</span>
              </button>
              <section v-if="entryId === row.id" class="work-stack vault-detail">
                <strong>{{ row.name }} · {{ row.account }}</strong>
                <a v-if="row.url" class="password-vault-tool__url" :href="row.url" target="_blank" rel="noopener noreferrer">
                  {{ row.url }}
                </a>
                <span v-if="row.note">{{ row.note }}</span>
                <small>更新于 {{ formatDateTime(row.updated_at) }}</small>
                <div class="password-vault-tool__actions">
                  <el-button size="small" :icon="View" :loading="passwordLoading" @click="showPassword(row)">显示密码</el-button>
                  <el-dropdown
                    trigger="click"
                    popper-class="password-vault-copy-popper"
                    @command="(command) => handleCopyCommand(command, row)"
                  >
                    <el-button size="small" :icon="CopyDocument" :loading="passwordLoading">复制</el-button>
                    <template #dropdown>
                      <el-dropdown-menu>
                        <el-dropdown-item command="account">复制账号</el-dropdown-item>
                        <el-dropdown-item command="password">复制密码</el-dropdown-item>
                      </el-dropdown-menu>
                    </template>
                  </el-dropdown>
                  <el-button size="small" :icon="Edit" @click="openEditDialog(row)">修改</el-button>
                  <el-button
                    size="small"
                    type="danger"
                    :icon="Delete"
                    :loading="deletingId === row.id"
                    @click="deleteEntry(row)"
                  >
                    删除
                  </el-button>
                </div>
              </section>
            </article>
          </div>
          <div class="password-vault-tool__pagination">
            <AdminTablePagination
              v-model:current-page="query.page"
              v-model:page-size="query.page_size"
              layout="total, sizes, prev, pager, next"
              :total="total"
              @current-change="loadEntries"
              @size-change="setPageSize"
            />
          </div>
        </template>
      </SectionCard>
    </div>

    <el-dialog v-model="dialogVisible" @closed="form.password = ''" class="crud-dialog" :title="dialogTitle" width="min(94vw, 560px)" data-density="form">
      <el-form label-width="88px" class="dialog-form">
        <el-form-item label="名称">
          <el-input v-model="form.name" placeholder="例如：家庭路由器" autocomplete="off" />
        </el-form-item>
        <el-form-item label="账号">
          <el-input v-model="form.account" placeholder="请输入账号" autocomplete="username" />
        </el-form-item>
        <el-form-item label="密码">
          <el-input v-model="form.password" type="password" show-password :placeholder="passwordPlaceholder" autocomplete="new-password" />
        </el-form-item>
        <el-form-item label="网址">
          <el-input v-model="form.url" placeholder="https://example.com" autocomplete="url" />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="form.note" type="textarea" :rows="3" resize="vertical" placeholder="补充说明" />
        </el-form-item>
      </el-form>

      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="saveEntry">保存</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="passwordDialogVisible" @closed="passwordValue = ''" class="crud-dialog" :title="passwordDialogTitle" width="min(94vw, 520px)" data-density="form">
      <el-input :model-value="passwordValue" readonly autocomplete="off" aria-label="密码内容" />
      <template #footer>
        <el-button @click="passwordDialogVisible = false">关闭</el-button>
        <el-button type="primary" :icon="CopyDocument" @click="copyText(passwordValue, '密码已复制')">复制密码</el-button>
      </template>
    </el-dialog>
  </main>
</template>

<style scoped>
.tool-workspace {
  min-height: 100vh;
  min-height: 100dvh;
  min-width: 0;
  overflow-x: clip;
  background: var(--bg-canvas);
}

.tool-workspace__inner {
  display: grid;
  width: min(100%, 88rem);
  margin: 0 auto;
  padding: var(--space-6);
  gap: var(--space-5);
}

.tool-workspace__topbar {
  display: flex;
  align-items: center;
  justify-content: flex-start;
}

.password-vault-tool__search {
  width: min(100%, 24rem);
}

.password-vault-tool__url {
  display: block;
  max-width: 100%;
  overflow: hidden;
  color: var(--text-primary);
  text-overflow: ellipsis;
  white-space: nowrap;
  text-decoration: underline;
  text-decoration-color: var(--line-strong);
  text-underline-offset: 3px;
}

.password-vault-tool__url:hover {
  color: var(--primary-text);
  text-decoration-color: currentColor;
}

.password-vault-tool__url:focus-visible {
  outline: 2px solid var(--line-focus);
  outline-offset: 2px;
}

.password-vault-tool__actions {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.password-vault-tool__actions :deep(.el-button + .el-button) {
  margin-left: 0;
}

.password-vault-tool__pagination {
  padding-top: var(--space-3);
}

@media (max-width: 63.9375rem) {
  .password-vault-tool__url {
    min-height: 44px;
    display: flex;
    align-items: center;
  }
}

@media (max-width: 48rem) {
  .tool-workspace__inner {
    padding: var(--space-4);
  }
}

.vault-index .work-row { grid-template-columns:24px minmax(0,1fr) auto auto; }
.vault-index .work-row[aria-expanded=true] { background:var(--selection-bg); }
.vault-index .work-row > :last-child { color:var(--primary-text); }
.vault-index .vault-detail { padding:16px; overflow-wrap:anywhere; background:var(--bg-surface-muted); font-size:var(--text-small); }
.vault-detail .password-vault-tool__actions { flex-wrap:wrap; gap:10px; }
.vault-detail .password-vault-tool__url { white-space:normal; }
@media(max-width:36rem) { .vault-index time { display:none; } .vault-index .work-row { grid-template-columns:20px minmax(0,1fr) auto; } }
</style>
