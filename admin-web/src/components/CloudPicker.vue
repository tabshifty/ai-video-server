<script setup>
import { computed, ref, reactive } from 'vue'
import { ElMessage } from 'element-plus'
import request from '../api/request'
import { getAdminCollections, getAdminImageCollections, getAdminImages } from '../api/admin'
import { CLOUD_INGEST_SITE_CATEGORIES } from '../views/ed2kIngest.helpers'
import CloudPlayer from './CloudPlayer.vue'

const emit = defineEmits(['completed'])
const visible = ref(false)
const task = ref(null)
const binding = ref(null)
const crumbs = ref([])
const keyword = ref('')
const selected = ref([])
const rows = ref([])
const page = ref(1)
const total = ref(0)
const preview = ref('')
const error = ref('')
const busy = ref(false)
const saving = ref(false)
const configuring = ref(false)
const form = reactive({})
const choices = reactive({})
const groups = [
  ['collection_ids', '视频合集', getAdminCollections],
  ['album_ids', '图片图集', getAdminImageCollections],
  ['image_ids', '关联图片', getAdminImages]
]
const ready = computed(() => selected.value.filter(f => !f.done))
let sequence = 0
async function browse(target = 1) {
  const current = ++sequence
  busy.value = true
  error.value = ''
  rows.value = []
  try {
    const data = await request.get('/admin/cloud-drive/files', {
      params: { dir: crumbs.value.at(-1).id, page: target, q: keyword.value.trim() }
    })
    if (current !== sequence) return
    rows.value = data.items
    page.value = target
    total.value = data.total
  } catch (e) {
    if (current === sequence) error.value = e.message
  } finally {
    if (current === sequence) busy.value = false
  }
}
function navigate(path) {
  crumbs.value = path
  keyword.value = ''
  browse()
}
function open(item = null) {
  binding.value = null
  task.value = item
  selected.value = item ? [{ id: item.id, name: item.declared_name, task_id: item.id }] : []
  Object.assign(form, { av_scrape:false, type: 'av', site_category: 'japanese', title: '', description: '', tags: [], collection_ids: [], album_ids: [], image_ids: [] })
  error.value = ''
  configuring.value = false
  visible.value = true
  if (item) configure()
  else navigate([{ name: '我的网盘', id: '0' }])
}
function openBinding(row) {
  open()
  binding.value = row
}
defineExpose({ open, openBinding })
function toggle(file) {
  const index = selected.value.findIndex(f => f.id === file.id)
  if (index >= 0) selected.value.splice(index, 1)
  else if (binding.value) selected.value = [{ ...file }]
  else if (selected.value.length >= 50) ElMessage.warning('每批最多选择 50 个视频')
  else selected.value.push({ ...file })
}
async function lookup([key, , load], q = '') {
  try {
    const data = await load({ q, page: 1, page_size: 30, active: 1 })
    choices[key] = data.items || []
  } catch (e) { ElMessage.error(e.message) }
}
function configure() {
  if (selected.value.length === 1) form.title = (selected.value[0].name || '').replace(/\.[^.]+$/, '').slice(0, 200)
  else form.title = ''
  configuring.value = true
  groups.forEach(group => lookup(group))
}
async function bindSelected() {
  if (saving.value || selected.value.length !== 1 || !binding.value) return
  saving.value = true
  error.value = ''
  try {
    await request.post('/admin/cloud-drive/bind', { task_id: binding.value.id, token: selected.value[0].token })
    ElMessage.success('已关联 115 播放源')
    visible.value = false
    emit('completed')
  } catch (e) {
    error.value = e.message
  } finally {
    saving.value = false
  }
}
async function submit() {
  saving.value = true
  try {
    for (const file of ready.value) {
      file.result = '正在校验'
      try {
        const data = await request.post('/admin/cloud-drive/import', {
          ...form, token: file.token, task_id: file.task_id
        })
        file.result = data.duplicate ? '已存在，跳过' : '已入库'
        file.done = true
      } catch (e) { file.result = e.message }
    }
    emit('completed')
    if (!ready.value.length) ElMessage.success('已处理全部视频')
  } finally { saving.value = false }
}
</script>
<template>
  <el-dialog v-model="visible" append-to-body destroy-on-close width="min(860px, 96vw)"
    :title="binding ? '手动关联 115 播放源' : configuring ? '115 云端入库' : '从 115 网盘选择视频'"
    :close-on-click-modal="false" :show-close="!saving" :close-on-press-escape="!saving"
    @closed="preview = ''; selected = []; sequence++">
    <template v-if="!configuring">
      <el-alert v-if="binding" type="info" :closable="false" :title="'为「' + (binding.ingest_title || binding.declared_name) + '」选择一个视频。关联后将保留原资料并结束此下载任务。'" />
      <div class="drive-bar">
        <el-input v-model="keyword" placeholder="在此目录搜索文件名或番号" clearable @keyup.enter="browse()" @clear="browse()" />
        <el-button type="primary" @click="browse()">搜索</el-button>
      </div>
      <div class="drive-path">
        <template v-for="(dir, i) in crumbs" :key="dir.id">
          <span v-if="i"> / </span>
          <el-button link @click="navigate(crumbs.slice(0, i+1))">{{ dir.name }}</el-button>
        </template>
      </div>
      <el-alert v-if="error" :title="error" type="warning" />
      <el-table v-loading="busy" :data="rows" max-height="44vh" empty-text="本页没有目录或视频">
        <el-table-column width="48">
          <template #default="{row}">
            <el-checkbox v-if="!row.folder" :disabled="saving" :aria-label="row.name" :model-value="selected.some(f => f.id === row.id)" @change="toggle(row)" />
          </template>
        </el-table-column>
        <el-table-column label="名称" min-width="200" show-overflow-tooltip>
          <template #default="{row}">
            <el-button v-if="row.folder" link type="primary" @click="navigate([...crumbs, row])">目录 · {{ row.name }}</el-button>
            <span v-else>{{ row.name }}</span>
          </template>
        </el-table-column>
        <el-table-column label="大小" width="110">
          <template #default="{row}">{{ row.folder ? '—' : (row.size / 1048576).toFixed(1) + ' MB' }}</template>
        </el-table-column>
        <el-table-column width="80">
          <template #default="{row}">
            <el-button v-if="!row.folder" link type="primary" @click="preview = '/admin/cloud-drive/preview/' + row.token + '/index.m3u8'">预览</el-button>
          </template>
        </el-table-column>
      </el-table>
      <el-pagination size="small" layout="prev, pager, next" :current-page="page" :page-size="50" :total="total" @current-change="browse" />
    </template>
    <template v-else>
      <el-alert type="info" :closable="false" title="视频保留在 115，仅保存媒体资料。无需下载或转码。已入库的文件将跳过。" />
      <el-form label-width="88px" :disabled="saving" class="drive-form">
        <el-form-item label="类型"><el-radio-group v-model="form.type"><el-radio-button value="av">AV</el-radio-button><el-radio-button value="movie">电影</el-radio-button></el-radio-group></el-form-item>
        <el-form-item v-if="form.type === 'av'" label="影片资料"><el-checkbox v-model="form.av_scrape">入库后自动刮削 AV 资料</el-checkbox></el-form-item>
        <el-form-item v-if="form.type === 'av'" label="AV 地区">
          <el-radio-group v-model="form.site_category">
            <el-radio-button v-for="option in CLOUD_INGEST_SITE_CATEGORIES" :key="option.value" :value="option.value">{{ option.label }}</el-radio-button>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="标题"><el-input v-model="form.title" maxlength="200" placeholder="留空时分别使用文件名" /></el-form-item>
        <el-form-item label="简介"><el-input v-model="form.description" type="textarea" /></el-form-item>
        <el-form-item label="标签"><el-select v-model="form.tags" multiple filterable allow-create default-first-option placeholder="输入后按回车添加" /></el-form-item>
        <el-form-item v-for="group in groups" :key="group[0]" :label="group[1]">
          <el-select v-model="form[group[0]]" multiple filterable remote :remote-method="q => lookup(group, q)" placeholder="搜索并选择">
            <el-option v-for="item in choices[group[0]]" :key="item.id" :label="item.name || item.title || item.original_name || item.id" :value="item.id" />
          </el-select>
        </el-form-item>
      </el-form>
      <el-table :data="selected" max-height="26vh">
        <el-table-column prop="name" label="视频" show-overflow-tooltip />
        <el-table-column label="处理结果"><template #default="{row}">{{ row.result || '待入库' }}</template></el-table-column>
      </el-table>
    </template>
    <template #footer>
      <el-button :disabled="saving" @click="visible = false">关闭</el-button>
      <template v-if="binding">
        <span v-if="selected.length" class="binding-name">已选文件「{{ selected[0].name }}」</span>
        <el-button type="primary" :loading="saving" :disabled="selected.length !== 1" @click="bindSelected">确认关联</el-button>
      </template>
      <el-button v-else-if="!configuring" type="primary" :disabled="!selected.length" @click="configure">确认选择（{{ selected.length }}）</el-button>
      <template v-else>
        <el-button v-if="!task && !selected.some(f => f.result)" :disabled="saving" @click="configuring = false">重新选择</el-button>
        <el-button v-if="ready.length" type="primary" :loading="saving" @click="submit">{{ selected.some(f => f.result) ? '重试失败项' : '确认云端入库' }}</el-button>
      </template>
    </template>
  </el-dialog>
  <CloudPlayer v-if="preview" :path="preview" @close="preview = ''" />
</template>
<style scoped>
.binding-name { margin:0 12px; overflow-wrap:anywhere }
.drive-bar { display:flex; gap:10px }
.drive-path { margin:12px 0; overflow-wrap:anywhere }
.drive-form { margin-top:16px }
.el-pagination { margin-top:12px; justify-content:center }
</style>
