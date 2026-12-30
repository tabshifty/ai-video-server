<script setup>
import { onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import Layout from '../components/Layout.vue'
import Toolbar from '../components/base/Toolbar.vue'
import SectionCard from '../components/base/SectionCard.vue'
import EmptyState from '../components/base/EmptyState.vue'
import AdminTablePagination from '../components/AdminTablePagination.vue'
import { createAdminDrama, getAdminDramas } from '../api/admin'
import { formatAdminDateTime } from '../utils/dateTime'

const router = useRouter()

const loading = ref(false)
const loaded = ref(false)
const loadError = ref('')
const list = ref([])
const total = ref(0)
const pageSize = ref(20)
const page = ref(1)
const keyword = ref('')
const status = ref('')
const dialogVisible = ref(false)
const saving = ref(false)
const form = reactive({ title: '', description: '', year: undefined, region: '', tags: [], status: 'ongoing' })

const statusLabels = { ongoing: '连载中', completed: '已完结' }

function resetForm() {
  form.title = ''
  form.description = ''
  form.year = undefined
  form.region = ''
  form.tags = []
  form.status = 'ongoing'
}

async function load() {
  loading.value = true
  loadError.value = ''
  try {
    const data = await getAdminDramas({
      page: page.value,
      page_size: pageSize.value,
      keyword: keyword.value.trim(),
      status: status.value
    })
    list.value = data.items || []
    total.value = Number(data.total) || 0
    loaded.value = true
  } catch (err) {
    loadError.value = err?.message || '加载短剧列表失败'
  } finally {
    loading.value = false
  }
}

function search() {
  page.value = 1
  load()
}

function resetFilters() {
  keyword.value = ''
  status.value = ''
  page.value = 1
  load()
}

function openCreate() {
  resetForm()
  dialogVisible.value = true
}

async function submitCreate() {
  if (!form.title.trim()) {
    ElMessage.warning('请填写短剧标题')
    return
  }
  saving.value = true
  try {
    const drama = await createAdminDrama({
      title: form.title.trim(),
      description: form.description.trim(),
      year: form.year || null,
      region: form.region.trim(),
      tags: form.tags,
      status: form.status
    })
    dialogVisible.value = false
    ElMessage.success('短剧已创建')
    if (drama?.id) {
      router.push(`/dramas/${drama.id}`)
      return
    }
    load()
  } catch (err) {
    ElMessage.error(err?.message || '创建短剧失败')
  } finally {
    saving.value = false
  }
}

function openDrama(row) {
  router.push(`/dramas/${row.id}`)
}

function episodeSummary(row) {
  const totalCount = Number(row.episode_count) || 0
  const readyCount = Number(row.ready_episode_count) || 0
  if (totalCount === 0) return '0 集'
  return `${readyCount}/${totalCount} 集就绪`
}

onMounted(load)
</script>

<template>
  <Layout>
    <template #header-actions>
      <el-button :loading="loading" @click="load">刷新</el-button>
      <el-button type="primary" @click="openCreate">新建短剧</el-button>
    </template>

    <div class="page-shell drama-page">
      <Toolbar>
        <template #filters>
          <el-input
            v-model="keyword"
            class="toolbar-search"
            aria-label="短剧标题搜索"
            placeholder="按短剧标题搜索"
            clearable
            @keyup.enter="search"
          />
          <el-select v-model="status" class="toolbar-select" aria-label="短剧状态筛选" clearable placeholder="状态筛选">
            <el-option label="全部状态" value="" />
            <el-option label="连载中" value="ongoing" />
            <el-option label="已完结" value="completed" />
          </el-select>
        </template>
        <template #actions>
          <el-tag effect="plain">共 {{ total }} 部短剧</el-tag>
          <el-button :loading="loading" @click="search">查询</el-button>
          <el-button @click="resetFilters">重置</el-button>
        </template>
      </Toolbar>

      <el-alert v-if="loadError" type="error" :closable="false" :title="loadError">
        <template #default>
          <el-button link type="primary" @click="load">重试</el-button>
        </template>
      </el-alert>

      <SectionCard>
        <div v-if="loading && !loaded" class="drama-loading" role="status" aria-live="polite">正在加载短剧…</div>
        <EmptyState
          v-else-if="loaded && list.length === 0"
          title="还没有短剧"
          description="新建一部短剧，然后批量上传短剧集。"
        >
          <template #action>
            <el-button type="primary" @click="openCreate">新建短剧</el-button>
          </template>
        </EmptyState>
        <div v-else class="drama-grid series-covers">
          <article
            v-for="row in list"
            :key="row.id"
            class="drama-card"
            role="button"
            tabindex="0"
            @click="openDrama(row)"
            @keyup.enter="openDrama(row)"
          >
            <div class="drama-cover">
              <img v-if="row.cover_url" :src="row.cover_url" :alt="`${row.title} 封面`" loading="lazy" />
              <div v-else class="drama-cover-fallback">{{ row.title.slice(0, 2) }}</div>
              <el-tag :type="row.status === 'completed' ? 'success' : 'warning'" size="small" effect="plain">
                {{ statusLabels[row.status] || row.status }}
              </el-tag>
            </div>
            <div class="drama-body">
                <h3 class="drama-title" :title="row.title">{{ row.title }}</h3>
              <p class="drama-meta">{{ episodeSummary(row) }}</p>
              <p class="drama-meta">更新于 {{ formatAdminDateTime(row.updated_at) }}</p>
            </div>
          </article>
        </div>

        <div v-if="total > pageSize" class="drama-pagination">
          <AdminTablePagination
            v-model:current-page="page"
            v-model:page-size="pageSize"
            layout="total, prev, pager, next"
            :total="total"
            @current-change="load"
            @size-change="search"
          />
        </div>
      </SectionCard>
    </div>

    <el-dialog v-model="dialogVisible" title="新建短剧" width="min(560px, calc(100vw - 32px))">
      <el-form label-width="72px">
        <el-form-item label="标题" required>
          <el-input v-model="form.title" maxlength="200" show-word-limit placeholder="短剧标题" />
        </el-form-item>
        <el-form-item label="简介">
          <el-input v-model="form.description" type="textarea" :rows="3" maxlength="2000" show-word-limit />
        </el-form-item>
        <el-form-item label="年份">
          <el-input-number v-model="form.year" :min="1900" :max="2100" controls-position="right" />
        </el-form-item>
        <el-form-item label="地区">
          <el-input v-model="form.region" maxlength="60" placeholder="例如 中国大陆" />
        </el-form-item>
        <el-form-item label="标签">
          <el-select
            v-model="form.tags"
            multiple
            filterable
            allow-create
            default-first-option
            :reserve-keyword="false"
            placeholder="输入后回车创建标签"
            style="width: 100%"
          />
        </el-form-item>
        <el-form-item label="状态">
          <el-radio-group v-model="form.status">
            <el-radio value="ongoing">连载中</el-radio>
            <el-radio value="completed">已完结</el-radio>
          </el-radio-group>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="submitCreate">创建</el-button>
      </template>
    </el-dialog>
  </Layout>
</template>

<style scoped>
.toolbar-search {
  width: 20rem;
  max-width: 100%;
}

.toolbar-select {
  width: 9.5rem;
}

.drama-page {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.drama-loading {
  padding: 48px 0;
  text-align: center;
  color: var(--el-text-color-secondary);
}

.drama-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 320px), 1fr));
  gap: 16px;
}

.drama-card {
  display: flex;
  min-width: 0;
  gap: 14px;
  padding: 12px;
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 8px;
  cursor: pointer;
  transition: border-color 0.2s ease, box-shadow 0.2s ease;
}

.drama-card:hover,
.drama-card:focus-visible {
  border-color: var(--el-color-primary);
  box-shadow: 0 0 0 3px var(--el-color-primary-light-8);
  outline: none;
}

.drama-cover {
  flex: 0 0 84px;
  width: 84px;
  height: 112px;
  overflow: hidden;
  border-radius: 8px;
  background: var(--el-fill-color-light);
}

.drama-cover img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.drama-cover-fallback {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 100%;
  height: 100%;
  color: var(--el-text-color-secondary);
  font-size: 20px;
}

.drama-body {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
}

.drama-title-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.drama-title-row .el-tag {
  flex: none;
}

.drama-title {
  margin: 0;
  max-width: 100%;
  overflow: hidden;
  font-size: 15px;
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.drama-meta {
  margin: 0;
  color: var(--el-text-color-secondary);
  font-size: 12px;
}

.drama-pagination {
  display: flex;
  justify-content: flex-end;
  padding-top: 16px;
}

@media (max-width: 25rem) {
  .drama-card {
    gap: 10px;
    padding: 10px;
  }

  .drama-cover {
    flex-basis: 64px;
    width: 64px;
    height: 86px;
  }

  .drama-title-row {
    flex-wrap: wrap;
    row-gap: 4px;
  }
}

.series-covers { grid-template-columns:repeat(auto-fill,minmax(min(100%,178px),1fr)); gap:20px 16px; }
.series-covers .drama-card { display:grid; gap:10px; grid-template-columns:minmax(0,1fr); padding:0 0 10px; border:0; }
.series-covers .drama-cover { width:100%; height:auto; aspect-ratio:3/4; position:relative; }
.series-covers .drama-cover .el-tag { position:absolute; right:8px; bottom:8px; }
.series-covers .drama-body { padding:0 4px; gap:6px; }
.series-covers .drama-meta:last-child { font-size:var(--text-caption); color:var(--text-muted); }
@media(max-width:32rem) { .series-covers {grid-template-columns: repeat(2,minmax(0,1fr)); gap:12px;} }
</style>
