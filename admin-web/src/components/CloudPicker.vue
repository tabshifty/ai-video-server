<script setup>
import { computed, h, ref, reactive, useId, watch } from 'vue'
import { canRecycle, driveRecycleTargets, driveStatus, filterDriveRows, reconcileDriveSelection, recycleDriveFiles, selectDrivePage } from './cloudPicker.helpers'
import { ElMessage, ElMessageBox } from 'element-plus'
import request from '../api/request'
import { getAdminCollections, getAdminImageCollections, getAdminImages, getAdminVideoDetail } from '../api/admin'
import AVCategorySelect from './AVCategorySelect.vue'
import { categoryForFile } from '../views/fc2Category'
import CloudPlayer from './CloudPlayer.vue'
import CloudIngestBatchDialog from './CloudIngestBatchDialog.vue'
import CloudFolderButton from './CloudFolderButton.vue'
import CloudPathNav from './CloudPathNav.vue'

const props = defineProps({ selectionOnly: Boolean, single: Boolean })
const pickerId = useId()
const emit = defineEmits(['completed', 'selected', 'short-submitted'])
function chooseFiles() {
  if (busy.value || !selected.value.length || (props.single && selected.value.length !== 1)) return
  emit('selected', selected.value.map(({ token, name }) => ({ token, name })))
  visible.value = false
}
const visible = ref(false)
const shortOnly = ref(false)
const shortDialog = ref(false)
const task = ref(null)
const binding = ref(null)
const magnet = ref(null)
const recycling = ref('')
const recycleMode = ref(false)
const recycleTokens = ref(new Set())
const recycleFailures = ref([])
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
const unlinkedOnly = ref(false)
const includeOthers = ref(false)
const visibleRows = computed(() => filterDriveRows(rows.value, unlinkedOnly.value))
const selectablePage = computed(() => visibleRows.value.filter(row => row.token && driveStatus(row).selectable))
const selectedOnPage = computed(() => selectablePage.value.filter(row => selected.value.some(f => f.id === row.id)).length)
const recyclable = computed(() => driveRecycleTargets(visibleRows.value))
const recycleSelection = computed(() => driveRecycleTargets(recyclable.value, recycleTokens.value))
const unlinkedCount = computed(() => rows.value.filter(row => driveStatus(row).selectable).length)
const linkedCount = computed(() => rows.value.filter(row => row.link).length)
const detailRow = ref(null)
const detailVisible = computed({
  get: () => !!detailRow.value,
  set: open => { if (!open) detailRow.value = null }
})
const detail = ref(null)
const detailError = ref('')
const detailLoading = ref(false)

watch(detailRow, async (row, _, onCleanup) => {
  if (!row) return
  const controller = new AbortController()
  onCleanup(() => controller.abort())
  detail.value = null
  detailError.value = ''
  detailLoading.value = true
  try {
    const data = await getAdminVideoDetail(row.link.video_id, controller.signal)
    if (!controller.signal.aborted) detail.value = data
  } catch {
    if (!controller.signal.aborted) detailError.value = '读取影片详情失败，请关闭后重试。'
  } finally {
    if (!controller.signal.aborted) detailLoading.value = false
  }
})

let sequence = 0
async function browse(target = 1) {
  recycleTokens.value.clear()
  recycleFailures.value = []
  const current = ++sequence
  busy.value = true
  error.value = ''
  rows.value = []
  try {
    const data = await request.get('/admin/cloud-drive/files', {
      params: { dir: crumbs.value.at(-1).id, magnet_id: magnet.value?.id, include_others: includeOthers.value, page: target, q: keyword.value.trim() }
    })
    if (current !== sequence) return
    if (data.items.some(row => !row.folder && row.link === undefined)) {
      throw new Error('无法读取关联状态，请确认服务端已更新后重试。')
    }
    rows.value = data.items
    const currentSelection = reconcileDriveSelection(selected.value, rows.value)
    if (currentSelection.length < selected.value.length) ElMessage.info('已从选择中移除已入库的视频')
    selected.value = currentSelection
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
function open(item = null, folder = null) {
  setRecycleMode(false)
  shortOnly.value = false
  shortDialog.value = false
  magnet.value = folder
  unlinkedOnly.value = false
  includeOthers.value = false
  binding.value = null
  task.value = item
  selected.value = item ? [{ id: item.id, name: item.declared_name, task_id: item.id }] : []
  Object.assign(form, { av_scrape:false, type: 'av', site_category: 'auto', title: '', description: '', tags: [], collection_ids: [], album_ids: [], image_ids: [] })
  error.value = ''
  configuring.value = false
  visible.value = true
  if (item) configure()
  else if (folder) navigate([{ name: folder.declared_name || '磁力链下载目录' }])
  else navigate([{ name: '我的网盘', id: '0' }])
}
function openBinding(row) {
  open()
  binding.value = row
}
async function openMagnet(row) {
  try {
    const result = row.result ? row : await request.get('/admin/cloud-drive/magnets/' + row.id)
    if (result.result === 'video') return open(result)
    if (result.result === 'folder') return open(null, result)
    if (result.result === 'linked') return ElMessage.info('此视频已关联播放')
    if (!result.result) return ElMessage.info('请等待 115 下载完成')
    ElMessage.info('未识别到可直接关联的视频，请在网盘中手动确认')
    open()
  } catch (e) {
    ElMessage.error(e.message)
  }
}
function openShort() {
  open()
  shortOnly.value = true
}
function onShortSubmitted({ batchId }) {
  visible.value = false
  emit('short-submitted', batchId)
}
defineExpose({ open, openShort, openBinding, openMagnet })

function toggleVideoPage(checked) {
  const exceedsLimit = checked && selected.value.length + selectablePage.value.length - selectedOnPage.value > 50
  selected.value = selectDrivePage(selected.value, selectablePage.value, checked)
  if (exceedsLimit) ElMessage.warning('每批最多选择 50 个视频，已保留之前的选择并按本页顺序补足')
}

function setRecycleMode(enabled) {
  recycleMode.value = enabled
  recycleTokens.value.clear()
  recycleFailures.value = []
}

function toggleRecyclePage(checked) {
  recycleTokens.value = new Set(checked ? recyclable.value.map(row => row.token) : [])
}

async function recycle(row) {
  if (busy.value || saving.value || props.selectionOnly) return
  const files = row ? driveRecycleTargets([row]) : recycleSelection.value
  if (!files.length || (!row && !recycleMode.value)) return
  const message = row
    ? '确定把「' + row.name + '」移入 115 回收站？如需恢复，请前往 115 回收站。'
    : h('div', [
        h('p', '确定把以下 ' + files.length + ' 个文件移入 115 回收站？'),
        h('ol', { style: { maxHeight: '32vh', overflow: 'auto', paddingLeft: '2em', overflowWrap: 'anywhere' } },
          files.map(file => h('li', file.name))),
        h('p', '已关联或内容重复的文件会被拦截。如需恢复，请前往 115 回收站。')
      ])
  try {
    await ElMessageBox.confirm(message, '移入 115 回收站', {
      type: 'warning', confirmButtonText: '移入回收站', cancelButtonText: '取消'
    })
  } catch { return }
  saving.value = true
  try {
    const { moved, failures } = await recycleDriveFiles(files, (token, index) => {
      recycling.value = '正在移入回收站 ' + (index + 1) + ' / ' + files.length
      return request.post('/admin/cloud-drive/recycle', { token, confirm: true })
    })
    if (moved.length) {
      selected.value = selected.value.filter(file => !moved.includes(file.id))
      emit('completed')
    }
    const lastPage = Math.max(1, Math.ceil((total.value - moved.length) / 50))
    recycling.value = '正在刷新网盘'
    await browse(Math.min(page.value, lastPage))
    recycleFailures.value = failures
    if (failures.length) ElMessage.warning('已移入 ' + moved.length + ' 个，未确认成功 ' + failures.length + ' 个')
    else ElMessage.success('已移入 115 回收站，共 ' + moved.length + ' 个文件')
  } finally {
    recycling.value = ''
    saving.value = false
  }
}
function toggle(file) {
  if (saving.value) return
  if (recycleMode.value) {
    if (!canRecycle(file)) return
    if (recycleTokens.value.has(file.token)) recycleTokens.value.delete(file.token)
    else recycleTokens.value.add(file.token)
    return
  }
  if (!driveStatus(file).selectable) return
  const index = selected.value.findIndex(f => f.id === file.id)
  if (index >= 0) selected.value.splice(index, 1)
  else if (binding.value || props.single) selected.value = [{ ...file }]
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
  if (!task.value && (busy.value || selected.value.some(file => !driveStatus(file).selectable))) return
  if (selected.value.length === 1) form.title = (selected.value[0].name || '').replace(/\.[^.]+$/, '').slice(0, 200)
  else form.title = ''
  configuring.value = true
  groups.forEach(group => lookup(group))
}
async function bindSelected() {
  if (saving.value || busy.value || selected.value.length !== 1 || !binding.value || !driveStatus(selected.value[0]).selectable) return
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
          ...form, token: file.token, task_id: file.task_id,
          site_category: form.type === 'av' ? categoryForFile(form.site_category, file.name) : ''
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
  <el-dialog v-model="visible" append-to-body destroy-on-close width="min(860px, 96vw)" class="drive-picker"
    :title="shortOnly ? '从 115 网盘导入短视频' : recycleMode ? '批量移入 115 回收站' : binding ? '手动关联 115 播放源' : configuring ? '115 云端入库' : '从 115 网盘选择视频'"
    :close-on-click-modal="false" :show-close="!saving" :close-on-press-escape="!saving"
    style="--el-dialog-padding-primary: 0px" top="6vh" @closed="preview = ''; selected = []; busy = false; sequence++">
    <template v-if="!configuring">
      <el-alert v-if="binding" class="binding-hint" type="info" :closable="false" :title="'为「' + (binding.ingest_title || binding.declared_name) + '」选择一个视频。关联后将保留原资料并结束此下载任务。'" />
      <div class="drive-browser" v-loading="!!recycling" :element-loading-text="recycling" :inert="!!recycling">
        <el-alert v-if="magnet" type="info" :closable="false" title="可进入子目录，跨目录勾选视频。每个视频单独入库，其他文件保留在 115。" />
        <div class="drive-bar">
          <el-button v-if="magnet" @click="magnet = null; navigate([{ name: '我的网盘', id: '0' }])">浏览全部网盘</el-button>
          <el-input v-model="keyword" aria-label="搜索文件名" :placeholder="selectionOnly ? '在当前目录搜索文件名' : '在当前目录搜索文件名或番号'" clearable @keyup.enter="browse()" @clear="browse()" />
          <el-button type="primary" @click="browse()">搜索</el-button>
        </div>
        <CloudPathNav :crumbs="crumbs" @navigate="i => navigate(crumbs.slice(0, i + 1))" />
        <div class="drive-filter">
          <div>
            <el-checkbox v-model="unlinkedOnly">仅看未关联</el-checkbox>
            <el-checkbox v-if="!binding && !shortOnly" v-model="includeOthers" @change="browse()">显示其他文件</el-checkbox>
          </div>
          <span v-if="!recycleMode" role="status">本页 {{ unlinkedCount }} 个未关联视频 · {{ linkedCount }} 个已关联或重复</span>
          <el-button v-if="!shortOnly && !selectionOnly && !binding && !magnet && !recycleMode" type="danger" plain size="small"
            :disabled="busy || saving" @click="setRecycleMode(true)">批量移入回收站</el-button>
        </div>
        <div v-if="!selectionOnly && !binding && !recycleMode" class="drive-filter drive-selection">
          <el-checkbox :disabled="busy || !selectablePage.length"
            :model-value="!!selectablePage.length && selectedOnPage === selectablePage.length"
            :indeterminate="selectedOnPage > 0 && selectedOnPage < selectablePage.length"
            @change="toggleVideoPage">全选本页视频</el-checkbox>
          <span role="status">已选 {{ selected.length }} / 50<span class="selection-hint"> · 搜索、翻页和切换目录保留选择</span></span>
          <el-button link :disabled="!selected.length" @click="selected = []">清空选择</el-button>
        </div>
        <div v-if="recycleMode" class="drive-filter recycle-bar">
          <el-checkbox :disabled="busy || saving || !recyclable.length"
            :model-value="!!recyclable.length && recycleSelection.length === recyclable.length"
            :indeterminate="recycleSelection.length > 0 && recycleSelection.length < recyclable.length"
            @change="toggleRecyclePage">全选本页可回收文件（{{ recyclable.length }}）</el-checkbox>
          <span>仅处理本页勾选的文件，翻页或切换目录会清空勾选。</span>
        </div>
        <div v-if="recycleFailures.length" class="recycle-failures" role="alert">
          <strong>以下文件未确认移入，请核对</strong>
          <div v-for="(reason, index) in recycleFailures" :key="index">{{ reason }}</div>
        </div>
        <el-alert v-if="error" :title="error" type="warning" :closable="false" />
        <ul v-loading="busy" class="drive-files" :class="{ 'select-files': selectionOnly }" aria-label="网盘文件">
          <li v-for="row in visibleRows" :key="(row.folder ? 'dir-' : 'file-') + row.id" class="drive-row" :class="{ 'folder-row': row.folder }">
            <CloudFolderButton v-if="row.folder" :name="row.name" @click="navigate([...crumbs, row])" />
            <template v-else>
              <el-checkbox
                :id="selectionOnly ? pickerId + '-' + row.id : undefined"
                :disabled="saving || !row.token || (recycleMode ? !canRecycle(row) : !driveStatus(row).selectable)"
                :aria-label="row.name" :model-value="recycleMode ? recycleTokens.has(row.token) : selected.some(f => f.id === row.id)"
                @change="toggle(row)"
              />
              <component :is="selectionOnly ? 'label' : 'div'" class="file-info" :for="selectionOnly ? pickerId + '-' + row.id : undefined">
                <span class="file-name" :title="row.name">{{ row.name }}</span>
                <span class="file-size">{{ (row.size / 1048576).toFixed(1) }} MB</span>
              </component>
              <div class="file-link">
                <el-tag size="small" :type="driveStatus(row).type">{{ driveStatus(row).label }}</el-tag>
                <el-button v-if="row.link" link :title="row.link.title" @click="detailRow = row">查看影片</el-button>
              </div>
              <div class="file-actions">
                <el-button link type="primary" v-if="!row.other" class="file-preview" @click="preview = '/admin/cloud-drive/preview/' + row.token + '/index.m3u8'">预览</el-button>
                <el-button v-if="!shortOnly && !selectionOnly && !recycleMode" link type="danger" :disabled="saving || !canRecycle(row)" :title="row.link ? '已关联或内容重复，不能移入回收站' : ''"
                  @click="recycle(row)">移入回收站</el-button>
              </div>
            </template>
          </li>
          <li v-if="!busy && !error && !visibleRows.length" class="drive-empty">
            {{ unlinkedOnly && linkedCount ? '本页没有未关联的视频，请翻页或取消筛选。' : '本页没有目录或支持的视频，请检查其他页或返回上级目录。' }}
          </li>
        </ul>
        <el-pagination size="small" layout="prev, pager, next" :pager-count="5" :current-page="page" :page-size="50" :total="total" @current-change="browse" />
      </div>
    </template>
    <template v-else>
      <el-alert type="info" :closable="false" title="视频保留在 115，仅保存媒体资料。无需下载或转码。已入库的文件将跳过。" />
      <el-form label-width="88px" :disabled="saving" class="drive-form">
        <el-form-item label="类型"><el-radio-group v-model="form.type"><el-radio-button value="av">AV</el-radio-button><el-radio-button value="movie">电影</el-radio-button></el-radio-group></el-form-item>
        <el-form-item v-if="form.type === 'av'" label="影片资料"><el-checkbox v-model="form.av_scrape">入库后自动刮削 AV 资料</el-checkbox></el-form-item>
        <el-form-item v-if="form.type === 'av'" label="AV 地区">
          <AVCategorySelect v-model="form.site_category" :names="ready.map(file => file.name)" />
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
      <div class="drive-footer" :class="{ 'drive-destinations': !shortOnly && !selectionOnly && !binding && !recycleMode && !configuring }">
        <span v-if="selectionOnly && !single" class="picked-count" role="status">已选 {{ selected.length }} / 50</span>
        <span v-if="binding && selected.length" class="binding-name" :title="selected[0].name">已选文件「{{ selected[0].name }}」</span>
        <el-button v-if="!recycleMode" class="drive-close" :disabled="saving" @click="visible = false">关闭</el-button>
        <template v-if="recycleMode">
          <el-button :disabled="saving" @click="setRecycleMode(false)">退出批量回收</el-button>
          <el-button type="danger" :loading="saving" :disabled="busy || !recycleSelection.length"
            @click="recycle()">移入回收站（{{ recycleSelection.length }}）</el-button>
        </template>
        <el-button v-else-if="selectionOnly" type="primary" :disabled="busy || !selected.length" @click="chooseFiles">使用所选文件（{{ selected.length }}）</el-button>
        <template v-else-if="binding">
          <el-button type="primary" :loading="saving" :disabled="busy || selected.length !== 1" @click="bindSelected">确认关联</el-button>
        </template>
        <template v-else-if="!configuring">
          <el-button v-if="!shortOnly" type="primary" plain :disabled="busy || !selected.length" @click="configure">电影 / AV 云端入库</el-button>
          <el-button type="primary" :disabled="busy || !selected.length" @click="shortDialog = true">短视频入本地库（{{ selected.length }}）</el-button>
        </template>
        <template v-else>
          <el-button v-if="!task && !selected.some(f => f.result)" :disabled="saving" @click="configuring = false">重新选择</el-button>
          <el-button v-if="ready.length" type="primary" :loading="saving" @click="submit">{{ selected.some(f => f.result) ? '重试失败项' : '确认云端入库' }}</el-button>
        </template>
      </div>
    </template>
  </el-dialog>
  <el-dialog v-model="detailVisible" title="已入库影片" width="min(520px, 94vw)" append-to-body destroy-on-close>
    <div v-if="detailRow" v-loading="detailLoading" class="drive-detail">
      <p>{{ detailRow.link.match === 'sha1' ? '此文件与以下影片内容相同。' : '此文件已关联以下影片。' }}</p>
      <h3>{{ detail?.title || detailRow.link.title || '未命名影片' }}</h3>
      <el-alert v-if="detailError" type="warning" :title="detailError" :closable="false" />
      <dl v-else-if="detail">
        <dt>演员</dt>
        <dd>{{ detail.actors?.map(actor => actor.name).join('、') || '暂未关联演员' }}</dd>
        <dt>类型</dt><dd>{{ detail.type === 'episode' ? '电视剧' : detail.type === 'av' ? 'AV' : '电影' }}</dd>
        <dt>片源</dt><dd>{{ detail.cloud_only ? '115 云端' : '已转本地' }}</dd>
        <dt v-if="detail.tags?.length">标签</dt><dd v-if="detail.tags?.length">{{ detail.tags.join('、') }}</dd>
        <dt>视频 ID</dt><dd>{{ detail.id }}</dd>
        <dt v-if="detail.description">简介</dt><dd v-if="detail.description">{{ detail.description }}</dd>
      </dl>
    </div>
  </el-dialog>
  <CloudIngestBatchDialog v-if="!selectionOnly" v-model="shortDialog" :drive-files="selected" @submitted="onShortSubmitted" />
  <CloudPlayer v-if="preview" :path="preview" @close="preview = ''" />
</template>
<style scoped>
:global(.drive-picker.el-dialog) {
  display: flex;
  flex-direction: column;
  max-height: 88dvh;
  margin-bottom: 6vh;
}

:global(.drive-picker .el-dialog__body) {
  overflow-y: auto;
  overscroll-behavior: contain;
}

.drive-browser {
  container-type: inline-size;
}

.drive-browser > .el-alert {
  margin-bottom: var(--space-3);
}

.drive-bar,
.drive-filter,
.drive-footer,
.file-actions,
.file-link {
  display: flex;
  gap: var(--space-2);
  align-items: center;
}

.drive-filter,
.drive-footer {
  flex-wrap: wrap;
}

.drive-filter {
  justify-content: space-between;
  padding-bottom: var(--space-2);
}

.recycle-bar,
.recycle-failures {
  background: var(--el-color-danger-light-9);
  padding: var(--space-2) var(--space-3);
  margin-bottom: var(--space-2);
  border-radius: var(--el-border-radius-base);
}

.recycle-failures {
  color: var(--el-color-danger);
  overflow-wrap: anywhere;
  max-height: 15vh;
  overflow-y: auto;
}

.drive-filter span,
.file-size,
.drive-empty,
.drive-detail dt,
.drive-detail p {
  font-size: var(--text-small);
  color: var(--text-secondary);
}

.drive-files {
  margin: 0;
  padding: 0;
  list-style: none;
  min-height: 5rem;
  max-height: 44vh;
  overflow-y: auto;
  border-block: 1px solid var(--line-soft);
}

.drive-row {
  display: grid;
  align-items: center;
  grid-template-columns: 24px minmax(0, 1fr) 150px auto;
  gap: var(--space-3);
  padding: var(--space-3) var(--space-2);
}

.drive-row + .drive-row {
  border-top: 1px solid var(--line-soft);
}

.drive-row:hover {
  background: var(--bg-surface-strong);
}

.drive-row .el-checkbox {
  margin: 0;
}

.drive-row.folder-row {
  display: block;
  padding: 0;
}

.select-files .drive-row:has(.el-checkbox.is-checked):not(:hover) {
  background: var(--bg-surface-muted);
}

.select-files .el-checkbox:not(.is-disabled) + .file-info {
  cursor: pointer;
}

.select-files .file-name {
  display: block;
  font-weight: 500;
  word-break: break-all;
}

.picked-count {
  margin-right: auto;
  color: var(--text-secondary);
  font-size: var(--text-small);
  font-variant-numeric: tabular-nums;
}

.binding-name,
.file-name {
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  overflow: hidden;
  overflow-wrap: anywhere;
  line-height: 1.5;
}

.file-name {
  color: var(--text-primary);
}

.file-actions .el-button {
  margin: 0;
  min-height: 28px;
}

.file-link .el-tag {
  min-width: 64px;
}

.drive-empty {
  padding: var(--space-6) 0;
  text-align: center;
}

.el-pagination {
  justify-content: center;
  margin-top: var(--space-3);
}

.drive-footer {
  justify-content: flex-end;
}

.drive-footer .el-button {
  margin-left: 0;
}

.binding-hint {
  margin-bottom: var(--space-3);
  overflow-wrap: anywhere;
}

.binding-name {
  flex: 1 1 15rem;
  text-align: left;
}

.drive-form {
  margin-top: var(--space-4);
}

.drive-detail {
  min-height: 8rem;
  overflow-wrap: anywhere;
  line-height: 1.6;
}

.drive-detail h3 {
  margin: var(--space-2) 0;
  color: var(--text-primary);
}

.drive-detail dl {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  gap: var(--space-3) var(--space-4);
}

.drive-detail dd {
  margin: 0;
}

@container (max-width: 520px) {
  .drive-selection .el-checkbox {
    margin: 0;
  }

  .selection-hint {
    display: none;
  }

  .drive-row {
    grid-template-columns: 20px minmax(0, 1fr) auto;
    gap: var(--space-1) var(--space-2);
    padding-inline: 0;
  }

  .file-link {
    grid-column: 2;
    grid-row: 2;
    flex-wrap: wrap;
    min-height: 32px;
  }

  .file-actions {
    flex-direction: column;
    grid-column: 3;
    grid-row: 1 / 3;
  }

  .drive-filter {
    gap: 0 var(--space-2);
  }
}

@media (max-width: 560px) {
  :global(.drive-picker .el-dialog__body),
  :global(.drive-picker .el-dialog__footer) {
    padding: var(--space-3);
  }

  .drive-destinations .drive-close {
    display: none;
  }

  .drive-destinations .el-button {
    flex: 1 1 auto;
    min-height: 44px;
    padding-inline: var(--space-2);
  }
}
</style>
