<script setup>
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import AdminTablePagination from '../components/AdminTablePagination.vue'
import AVCollectionCover from '../components/AVCollectionCover.vue'
import SectionCard from '../components/base/SectionCard.vue'
import Toolbar from '../components/base/Toolbar.vue'
import { listAVCandidates, changeAVMembers, saveAVCollection } from '../api/avCollections'
import { CLOUD_INGEST_SITE_CATEGORIES } from './ed2kIngest.helpers'

const props = defineProps({ collection: { type: Object, required: true } })
const members = ref(true)
const query = reactive({ q: '', region: '', tag: '', page: 1, page_size: 20 })
const loading = ref(false)
const saving = ref(false)
const error = ref('')
const rows = ref([])
const selected = ref([])
const total = ref(0)
let revision = 0

async function load(page = query.page) {
  const request = ++revision
  query.page = page
  selected.value = []
  rows.value = []
  loading.value = true
  error.value = ''
  try {
    const result = await listAVCandidates(props.collection.id, { ...query, members: members.value ? 1 : 0 })
    if (request !== revision) return
    if (!result.items.length && page > 1) return load(1)
    total.value = result.total_count
    rows.value = result.items
  } catch (e) {
    if (request === revision) error.value = e.message || '查询失败'
  } finally {
    if (request === revision) loading.value = false
  }
}

async function change(items) {
  const removing = members.value
  const ids = items.map(item => item.id)
  saving.value = true
  try {
    if (removing) await ElMessageBox.confirm(`从当前合集移出 ${ids.length} 部影片？原影片和其他合集会保留。`, '移出影片')
    await changeAVMembers(props.collection.id, removing ? 'remove' : 'add', ids)
    ElMessage.success(removing ? '已移出合集' : '已加入合集')
    await load()
  } catch (e) {
    if (e instanceof Error) ElMessage.error(e.message)
  } finally {
    saving.value = false
  }
}

async function useCover(row) {
  const { id, title, description, sort_order, active } = props.collection
  saving.value = true
  try {
    await saveAVCollection(id, { title, description, sort_order, active, cover_action: 'video', cover_video_id: row.id })
    ElMessage.success('已设为合集封面')
  } catch (e) {
    ElMessage.error(e.message)
  } finally {
    saving.value = false
  }
}
onMounted(() => load())
</script>

<template>
  <div class="page-shell" data-density="compact">
    <SectionCard>
      <template #title>{{ collection.title }}</template>
      <template #actions>
        <el-radio-group v-model="members" :disabled="saving" @change="load(1)">
          <el-radio-button :value="true">已加入影片</el-radio-button>
          <el-radio-button :value="false">添加影片</el-radio-button>
        </el-radio-group>
      </template>
      <Toolbar>
        <template #filters>
          <el-input v-model="query.q" class="toolbar-search" placeholder="搜索番号、演员、标题" clearable @keyup.enter="load(1)" @clear="load(1)" />
          <el-select v-model="query.region" class="toolbar-select" placeholder="全部地区" clearable @change="load(1)">
            <el-option v-for="site in CLOUD_INGEST_SITE_CATEGORIES" :key="site.value" v-bind="site" />
          </el-select>
          <el-input v-model="query.tag" class="toolbar-select" placeholder="按标签筛选" clearable @keyup.enter="load(1)" @clear="load(1)" />
        </template>
        <template #actions>
          <el-button @click="load(1)">查询</el-button>
          <el-button :type="members ? 'danger' : 'primary'" :disabled="!selected.length || saving" @click="change(selected)">
            {{ members ? '批量移出' : '批量添加' }}（{{ selected.length }}）
          </el-button>
        </template>
      </Toolbar>
      <el-alert v-if="error" :title="error" :closable="false" type="error" />
      <div class="table-wrap">
        <el-table v-loading="loading" row-key="id" :data="rows" empty-text="暂无匹配影片" @selection-change="selected = $event">
          <el-table-column type="selection" width="46" :selectable="row => members || !row.joined" />
          <el-table-column label="海报" width="114">
            <template #default="{ row }"><AVCollectionCover :url="row.poster_url" /></template>
          </el-table-column>
          <el-table-column label="番号 / 标题" min-width="180" show-overflow-tooltip>
            <template #default="{ row }">
              <strong>{{ row.code || row.title }}</strong>
              <div v-if="row.code && row.title !== row.code">{{ row.title }}</div>
            </template>
          </el-table-column>
          <el-table-column label="演员" prop="actors" min-width="140" show-overflow-tooltip />
          <el-table-column label="规格" width="154">
            <template #default="{ row }">
              {{ row.status === 'ready' ? row.quality : '不可播放' }}
              {{ row.duration ? Math.ceil(row.duration / 60) + ' 分钟' : '' }}
            </template>
          </el-table-column>
          <el-table-column label="操作" width="162">
            <template #default="{ row }">
              <el-button v-if="members && row.poster_url && row.status === 'ready'" link type="primary" :disabled="saving" @click="useCover(row)">设为封面</el-button>
              <span v-if="!members && row.joined">已加入</span>
              <el-button v-else link :type="members ? 'danger' : 'primary'" :disabled="saving" @click="change([row])">{{ members ? '移出' : '添加' }}</el-button>
            </template>
          </el-table-column>
        </el-table>
      </div>
      <AdminTablePagination v-model:page-size="query.page_size" :current-page="query.page" :total="total" @current-change="load" @size-change="load(1)" />
    </SectionCard>
  </div>
</template>
