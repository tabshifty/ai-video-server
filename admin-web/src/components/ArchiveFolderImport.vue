<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, shallowRef, watch } from 'vue'
import { ElMessageBox } from 'element-plus'
import { previewAdminArchiveFolders } from '../api/admin'
import { canImportFolder, folderChoices, folderSummary, type FolderRow } from './archiveFolderImport'
import { createArchiveRangeSelection } from './archiveRangeSelection'

type Cursor = { revision: number; attempt: string }
const props = defineProps<{
  batchId: string
  target: { ids: string[]; version: number; attempt: string; loose: number }
  workspace: Cursor & { version: number }
  config: Record<string, any>
  locked: boolean
  submitting: boolean
}>()
const emit = defineEmits(['close', 'submit'])
const rows = ref<FolderRow[]>([])
const cursor = shallowRef<Cursor>()
const checking = ref(false), error = ref(''), issuesOnly = ref(false)
const page = ref(1), pageSize = 12
const summary = computed(() => folderSummary(rows.value, props.config))
const available = computed(() => rows.value.filter(canImportFolder))
// 核对期间保留刚修改的行，避免同名冲突刚解除，输入框就消失。
const reviewing = shallowRef(new Set<string>())
const visible = computed(() => issuesOnly.value
  ? summary.value.entries.filter(e => e.issue || reviewing.value.has(e.row.directory_id))
  : summary.value.entries)
const currentPage = computed(() => Math.min(page.value, Math.max(1, Math.ceil(visible.value.length / pageSize))))
const entries = computed(() => visible.value.slice((currentPage.value - 1) * pageSize, currentPage.value * pageSize))
const folderRange = createArchiveRangeSelection(
  () => entries.value.map(entry => entry.row).filter(canImportFolder),
  row => row.directory_id,
  (row, checked) => { row.checked = checked }
)
watch([currentPage, issuesOnly], folderRange.reset)
const changed = computed(() => props.target.version !== props.workspace.version || props.target.attempt !== props.workspace.attempt)
const warning = computed(() => changed.value ? '草稿已变化，请关闭后重新选择文件夹' : error.value)
const blocked = computed(() => props.locked || checking.value || !!warning.value || !cursor.value ||
  !summary.value.count || summary.value.issues > 0)
let epoch = 0
let timer: ReturnType<typeof setTimeout> | undefined

// 修改标题后仅重新匹配一次整批候选。过期结果不能覆盖用户的下一次输入。
async function preview() {
  clearTimeout(timer)
  const request = ++epoch
  checking.value = true
  error.value = ''
  try {
    const previous = new Map(rows.value.map(row => [row.directory_id, row]))
    const folders = props.target.ids.map(directory_id => ({ directory_id, title: previous.get(directory_id)?.title }))
    const result = await previewAdminArchiveFolders(props.batchId, {
      version: props.target.version, batch_import: { cursor: { attempt: props.target.attempt }, folders }
    })
    if (request !== epoch) return
    cursor.value = result.cursor
    rows.value = result.folders.map((next: FolderRow) => {
      const old = previous.get(next.directory_id)
      const reuse = !!old?.reuse && old.title === next.title && old.video?.id === next.video?.id && old.image?.id === next.image?.id
      return { ...next, title: old?.title ?? next.title, checked: canImportFolder(next) && (old?.checked ?? true), reuse }
    })
  } catch (e: any) {
    if (request === epoch) error.value = e.message || '无法核对文件夹，请稍后重试'
  } finally {
    if (request === epoch) checking.value = false
  }
}
function editTitle(row: FolderRow) {
  ++epoch
  row.reuse = false
  row.video = row.image = undefined
  checking.value = true
  clearTimeout(timer)
  timer = setTimeout(preview, 450)
}
function toggleAll(checked: boolean) {
  folderRange.reset()
  for (const row of available.value) row.checked = checked
  issuesOnly.value = false
  page.value = 1
}
function focusIssues() {
  reviewing.value = new Set(summary.value.entries.filter(e => e.issue).map(e => e.row.directory_id))
  page.value = 1
}
async function confirmImport() {
  if (blocked.value) return
  const s = summary.value
  const text = `将处理 ${s.count} 个文件夹，含 ${s.videos} 个视频、${s.images} 张图片，其中已有 ${s.imported} 个文件只补关联。将新建 ${s.newVideos} 个视频合集、${s.newImages} 个图片合集。合集配对对已有成员也会生效。`
  try {
    await ElMessageBox.confirm(text, '确认批量编辑入库', { confirmButtonText: '确认入库', cancelButtonText: '返回预览' })
  } catch { return }
  if (!blocked.value) emit('submit', { cursor: cursor.value, folders: folderChoices(rows.value) })
}
onMounted(preview)
onUnmounted(() => { ++epoch; clearTimeout(timer) })
</script>

<template>
  <el-dialog :model-value="true" title="批量编辑入库" width="min(1260px, 96vw)" top="5vh" append-to-body
    :close-on-click-modal="false" :close-on-press-escape="!locked" :show-close="!locked" @close="emit('close')">
    <div class="folder-layout" :inert="locked">
      <section class="defaults">
        <h3>公共设置</h3>
        <p>沿用上传时的设置，可统一调整。保留原有分组和单文件的其他属性。</p>
        <slot />
      </section>
      <section class="preview">
        <div class="toolbar">
          <h3>文件夹预览 <span>{{ summary.count }} / {{ rows.length }}</span></h3>
          <el-checkbox v-model="issuesOnly" @change="focusIssues">集中核对（{{ summary.issues }} 项待处理）</el-checkbox>
          <el-button size="small" :disabled="changed" :loading="checking" @click="preview">重新核对</el-button>
        </div>
        <p>每个文件夹包含子目录。标题用于视频和专属合集，图片沿用原名。视频至少 3 个建合集，有图片就建图集。公共与专属合集分别配对。</p>
        <p v-if="target.loose || (rows.length && rows.length < target.ids.length)" class="note">
          <span v-if="target.loose">单独勾选的 {{ target.loose }} 个文件不单列任务。</span>
          <span v-if="rows.length && rows.length < target.ids.length">已将 {{ target.ids.length - rows.length }} 个子目录并入选中的上级文件夹。</span>
        </p>
        <el-alert v-if="warning" :title="warning" type="warning" :closable="false" />
        <div :key="currentPage" class="table">
          <div class="folder-row heading">
            <el-checkbox aria-label="全选可入库文件夹" :disabled="!available.length"
              :model-value="!!available.length && available.length === summary.count"
              :indeterminate="!!summary.count && summary.count < available.length" @change="toggleAll(Boolean($event))" />
            <span>原目录 / 入库标题 · Shift 连选本页</span><span>视频</span><span>图片</span><span>核对</span>
          </div>
          <div v-for="{ row, videoSame, imageSame, issue, error: problem, needsReuse } in entries" :key="row.directory_id"
            class="folder-row task" :class="{ issue, unchecked: !row.checked }">
            <el-checkbox :model-value="row.checked" :aria-label="'处理' + row.name" :disabled="!canImportFolder(row)"
              @click.capture="folderRange.capture" @change="folderRange.toggle(row, Boolean($event))" />
            <div class="title">
              <div class="original" :title="row.name">{{ row.name }}</div>
              <el-input v-model="row.title" :aria-label="'入库标题 ' + row.name" :disabled="!row.checked" placeholder="填写标题" @input="editTitle(row)" />
              <small v-if="row.imported || row.skipped">已入库 {{ row.imported }} · 跳过 {{ row.skipped }}</small>
            </div>
            <div class="metric"><strong><span>视频 </span>{{ row.videos }} 个</strong>
              <small>{{ !row.checked || !row.videos ? '—' : row.videos <= 2 ? '仅公共' : row.video ? '已有同名' : videoSame ? '批内同名' : '新建合集' }}</small>
            </div>
            <div class="metric"><strong><span>图片 </span>{{ row.images }} 张</strong>
              <small>{{ !row.checked || !row.images ? '—' : row.image ? '已有同名' : imageSame ? '批内同名' : '新建图集' }}</small>
            </div>
            <div class="review">
              <span v-if="!canImportFolder(row)">无待入库文件</span>
              <span v-else-if="!row.checked">已取消</span>
              <span v-else-if="problem" class="warning">{{ problem }}</span>
              <el-checkbox v-else-if="needsReuse" v-model="row.reuse" :aria-label="'允许复用 ' + row.name">允许复用</el-checkbox>
              <span v-else-if="checking">核对中</span>
              <span v-else class="ready">可提交</span>
            </div>
          </div>
          <div v-if="!entries.length" class="empty">{{ checking ? '正在核对文件夹…' : issuesOnly ? '没有待核对的任务' : '暂无可预览的文件夹' }}</div>
        </div>
        <el-pagination v-if="visible.length > pageSize" layout="prev, pager, next" size="small" :pager-count="5"
          :total="visible.length" :page-size="pageSize" :current-page="currentPage" @current-change="page = $event" />
      </section>
    </div>
    <template #footer>
      <div class="footer">
        <span v-if="summary.issues" class="warning">还有 {{ summary.issues }} 项需核对，可改名、复用同名合集或取消勾选</span>
        <span v-else>已选 {{ summary.count }} 个文件夹 · 新建 {{ summary.newVideos }} 个视频合集、{{ summary.newImages }} 个图片合集</span>
        <div><el-button :disabled="locked" @click="emit('close')">取消</el-button>
          <el-button type="primary" :disabled="blocked" :loading="submitting" @click="confirmImport">批量入库</el-button>
        </div>
      </div>
    </template>
  </el-dialog>
</template>

<style scoped>
.folder-layout { display:grid; grid-template-columns: minmax(230px, 25%) minmax(0, 1fr); gap:20px; height:min(680px, 70dvh); color:var(--el-text-color-primary); }
h3 { font-size:15px; margin:0; }
h3 span, p, small, .original, .heading, .review, .footer { font-size:12px; color:var(--el-text-color-secondary); }
p { line-height:1.6; margin:8px 0 12px; }
.defaults { overflow:auto; padding:6px 16px 0 0; border-right:1px solid var(--el-border-color-lighter); }
.defaults :deep(.workspace-config) { grid-template-columns:1fr; gap:6px; }
.preview { display:flex; flex-direction:column; min-height:0; }
.toolbar,.footer { display:flex; align-items:center; flex-wrap:wrap; gap:10px; }
.toolbar h3 { margin-right:auto; }
.footer { justify-content:space-between; text-align:left; }
.table { flex:1; min-height:0; overflow:auto; border:1px solid var(--el-border-color-lighter); border-radius:6px; }
.folder-row { display:grid; grid-template-columns:20px minmax(0,1fr) 60px 60px 100px; align-items:center; gap:10px; padding:10px 12px; border-bottom:1px solid var(--el-border-color-lighter); }
.heading { position:sticky; top:0; z-index:2; padding-block:3px; background:var(--el-fill-color-light); font-weight:600; }
.title { min-width:0; }
.original { white-space:nowrap; overflow:hidden; text-overflow:ellipsis; margin-bottom:5px; }
.metric strong { font-size:13px; font-weight:500; }
.metric strong span { display:none; }
small { display:block; margin-top:4px; }
.review :deep(.el-checkbox__label) { font-size:12px; padding-left:5px; }
.issue { background:var(--el-color-warning-light-9); }
.warning,.note { color:var(--el-color-warning); }
.ready { color:var(--el-color-success); }
.unchecked .metric { color:var(--el-text-color-secondary); }
.empty { text-align:center; padding:40px 0; }
.el-pagination { margin-top:10px; align-self:end; }
@media(max-width:900px) {
  .folder-layout { display:block; overflow:auto; }
  .defaults { border:0; padding:0; overflow:visible; }
  .defaults :deep(.workspace-config) { grid-template-columns:repeat(2,minmax(0,1fr)); }
  .preview { margin-top:12px; }
  .table { flex:none; overflow:visible; }
}
@media(max-width:650px) {
  .folder-row { grid-template-columns:18px 1fr 1fr 100px; gap:6px; }
  .title { grid-column:2/-1; }
  .title + .metric { grid-column:2; }
  .metric strong span { display:inline; }
  .heading span { display:none; }
  .heading::after { grid-column:2/-1; content:'全选可入库文件夹'; }
  .footer div { margin-left:auto; }
  .footer { gap:6px; }
}
</style>
