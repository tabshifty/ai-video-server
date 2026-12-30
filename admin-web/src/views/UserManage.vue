<script setup>
import { confirmAction } from '../utils/confirmAction'
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import AdminTablePagination from '../components/AdminTablePagination.vue'
import Layout from '../components/Layout.vue'
import AdminDrawerHeader from '../components/base/AdminDrawerHeader.vue'
import Toolbar from '../components/base/Toolbar.vue'
import SectionCard from '../components/base/SectionCard.vue'
import EmptyState from '../components/base/EmptyState.vue'
import { formatAdminDateTime } from '../utils/dateTime'
import { createAdminUser, getAdminUsers, updateUserRole } from '../api/admin'
import { shouldShowCrudCollectionSkeleton } from './crudCollectionState'

const list = ref([])
const total = ref(0)
const loading = ref(false)
const loaded = ref(false)
const loadError = ref('')
const dialogVisible = ref(false)
const saving = ref(false)
const query = reactive({ page: 1, page_size: 20 })
const roleUpdatingMap = reactive({})
const form = reactive(createEmptyForm())

const initialLoading = computed(() => shouldShowCrudCollectionSkeleton({
  loading: loading.value,
  rowCount: list.value.length
}))
const hasFilters = computed(() => false)

function createEmptyForm() {
  return {
    username: '',
    email: '',
    password: '',
    role: 'user'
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

async function load() {
  loadError.value = ''
  loading.value = true
  try {
    const data = await getAdminUsers(query)
    list.value = data.items || []
    total.value = data.total_count || 0
  } catch (error) {
    loadError.value = extractErrorMessage(error, '加载用户列表失败')
  } finally {
    loaded.value = true
    loading.value = false
  }
}

function isRoleUpdating(userID) {
  return !!roleUpdatingMap[userID]
}

async function onRoleChange(row, nextRole) {
  if (!row?.id || !nextRole || row.role === nextRole || isRoleUpdating(row.id)) {
    return
  }

  roleUpdatingMap[row.id] = true
  try {
    const change = nextRole === 'admin' ? '将获得后台管理权限' : '将改为普通用户并失去后台管理权限'
    await confirmAction(`账号「${row.username || row.id}」${change}。其他管理员可再次修改。请确认账号和权限范围。`, '更改用户角色', '确认变更')
    await updateUserRole(row.id, { role: nextRole })
    row.role = nextRole
    ElMessage.success('角色已更新')
  } catch (error) {
    if (error === 'cancel' || error === 'close') return
    ElMessage.error(extractErrorMessage(error, '角色更新失败'))
  } finally {
    delete roleUpdatingMap[row.id]
  }
}

function openCreateDialog() {
  Object.assign(form, createEmptyForm())
  dialogVisible.value = true
}

async function saveUser() {
  if (!form.username.trim() || !form.email.trim() || !form.password.trim()) {
    ElMessage.warning('请填写用户名、邮箱和密码')
    return
  }
  saving.value = true
  try {
    await createAdminUser({
      username: form.username.trim(),
      email: form.email.trim(),
      password: form.password,
      role: form.role
    })
    dialogVisible.value = false
    ElMessage.success('用户已创建')
    await load()
  } catch (error) {
    ElMessage.error(extractErrorMessage(error, '创建用户失败'))
  } finally {
    saving.value = false
  }
}

function setPageSize(size) {
  query.page_size = Number(size) || query.page_size
  query.page = 1
  load()
}

onMounted(load)
</script>

<template>
  <Layout>
    <template #header-actions>
      <el-button :loading="loading" @click="load">刷新</el-button>
      <el-button type="primary" @click="openCreateDialog">添加用户</el-button>
    </template>

    <div class="page-shell user-page" data-density="compact">

      <Toolbar dense>
        <template #filters>
          <el-tag effect="plain">共 {{ total }} 个账号</el-tag>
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
          title="暂无用户"
          description="点击“添加用户”创建第一个账号"
        >
          <template #action>
            <el-button type="primary" @click="openCreateDialog">添加用户</el-button>
          </template>
        </EmptyState>
        <template v-else>
          <div class="work-bar account-list">
            <h2>账号与权限 <small>本页 {{ list.length }} 个账号</small></h2>
            <small>管理员 {{ list.filter(user => user.role === 'admin').length }} 人</small>
          </div>
          <div class="table-wrap">
            <el-table v-loading="loading" :data="list" border>
              <el-table-column label="用户" min-width="208">
                <template #default="{ row }">
                  <div class="account-id">
                    <el-avatar :size="36">{{ Array.from(row.username || '?')[0] }}</el-avatar>
                    <div>
                      <strong :title="row.username">{{ row.username }}</strong>
                      <small :title="row.email">{{ row.email || '未填写邮箱' }}</small>
                      <small>注册于 {{ formatDateTime(row.created_at) }}</small>
                    </div>
                  </div>
                </template>
              </el-table-column>
              <el-table-column label="角色" width="144">
                <template #default="{ row }">
                  <el-select
                    :model-value="row.role"
                    :aria-label="`调整用户 ${row.username || row.id} 的角色`"
                    :disabled="isRoleUpdating(row.id)"
                    @change="(value) => onRoleChange(row, value)"
                  >
                    <el-option label="普通用户" value="user" />
                    <el-option label="管理员" value="admin" />
                  </el-select>
                </template>
              </el-table-column>
            </el-table>
          </div>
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
      title="添加用户"
      direction="rtl"
      size="min(100vw, 560px)"
      destroy-on-close
      :show-close="false"
    >
      <template #header="{ close, titleId, titleClass }">
        <AdminDrawerHeader
          title="添加用户"
          :title-id="titleId"
          :title-class="titleClass"
          :close="close"
        />
      </template>
      <el-form label-width="88px" class="dialog-form">
        <el-form-item label="用户名">
          <el-input v-model="form.username" placeholder="请输入用户名" autocomplete="username" />
        </el-form-item>
        <el-form-item label="邮箱">
          <el-input v-model="form.email" placeholder="请输入邮箱" autocomplete="email" />
        </el-form-item>
        <el-form-item label="密码">
          <el-input v-model="form.password" type="password" show-password placeholder="至少 6 位" autocomplete="new-password" />
        </el-form-item>
        <el-form-item label="角色">
          <el-select v-model="form.role" style="width: 100%">
            <el-option label="普通用户" value="user" />
            <el-option label="管理员" value="admin" />
          </el-select>
        </el-form-item>
      </el-form>

      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="saveUser">创建</el-button>
      </template>
    </el-drawer>
  </Layout>
</template>

<style scoped>
.user-page {
  display: grid;
  gap: var(--space-4);
}

.action-row {
  padding-top: var(--space-2);
}

.account-list { padding:0 0 16px; }
.account-id { display:flex; align-items:center; gap:12px; padding:5px 0; }
.account-id .el-avatar { flex:none; background:var(--selection-bg); color:var(--primary-text); }
.account-id small { display:block; color:var(--text-muted); line-height:1.6; }
.account-id strong, .account-id small { display:block; white-space:nowrap; overflow:hidden; text-overflow:ellipsis; }
.account-id > div { min-width:0; overflow-wrap:anywhere; }
</style>
