<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref, shallowRef, toRaw, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Back, Refresh, Folder, Document, Plus, Delete, UploadFilled, MoreFilled, CircleCheckFilled } from '@element-plus/icons-vue'
import ArchiveFolderImport from '../components/ArchiveFolderImport.vue'
import { createArchiveRangeSelection } from '../components/archiveRangeSelection'
import ArchiveViewport from '../components/ArchiveViewport.vue'
import ArchiveAssistant from '../components/ArchiveAssistant.vue'
import { applyArchivePlan } from '../api/archiveAssistant'
import type { ArchiveConfirmation } from '../api/archiveAssistant'
import { draftWithTitles } from '../components/archiveTitles'
import ArchiveWorkspaceConfig from '../components/ArchiveWorkspaceConfig.vue'
import { getAdminArchiveProgress, cancelAdminArchiveExtract, getAdminArchiveWorkspace, saveAdminArchiveWorkspace, submitAdminArchiveWorkspace, generateAdminArchiveWorkspaceGroups, retryAdminArchiveImportExtract, getAdminCollections, getAdminImageCollections, createAdminCollection, createAdminImageCollection, getAdminVideoTags, getAdminPopularVideoTags } from '../api/admin'
import { sameOrganizationSnapshot, applyArchiveProgress, archiveExtractMetrics, cloneWorkspace, descendantIDs, workspaceTree, directoryBreadcrumbs, selectedWorkspaceFiles, completedWorkspaceDirectories, workspaceContextRows, workspaceRowFiles, summarizeWorkspaceImport, resolveWorkspaceValues, fileTitle, newWorkspaceID, workspaceGroupStatuses, workspaceJobIndex, flattenWorkspaceTree } from './archiveWorkspace.helpers'

const route = useRoute(), router = useRouter(), batchID = String(route.params.id)
const data = shallowRef<any>(null), draft = ref<any>(null), batch = shallowRef<any>(null)
const loading = ref(true), errorText = ref(''), dirty = ref(false), saving = ref(false), conflict = ref(false), saveError = ref('')
const currentDirectory = ref(''), currentGroup = ref(''), editor = ref<'group' | 'file' | 'batch'>('group'), fileID = ref('')
const directoryTreeVisible = ref(false)
const groupView = ref<'desktop' | 'members'>('desktop'), memberSelection = ref<string[]>([])
const groupMenu = reactive({ open: false, id: '', x: 0, y: 0 })
const operation = ref(''), busy = computed(() => !!operation.value)
const planUndo = shallowRef<any>(null)
const canUndoPlan = computed(() => !dirty.value && !conflict.value && sameOrganizationSnapshot(planUndo.value, data.value))
const bulkConfig = ref<Record<string, any>>({})
const search = ref(''), cut = ref<{ ids: string[]; dirs: string[] } | null>(null), targetGroup = ref('')
const newDirectory = reactive({ open: false, name: '' })
type FileRow = { id: string; rowID: string; isDirectory?: boolean }
type DirectTarget = { name: string; isDirectory: boolean; ids: string[]; version: number }
const folderTarget = shallowRef<{ ids: string[]; version: number; attempt: string; loose: number } | null>(null)
const directTarget = shallowRef<DirectTarget | null>(null)
const groupDialog = reactive({ open: false, id: '', name: '', config: {} as Record<string, any> })
const collection = reactive({ open: false, kind: 'video', name: '', description: '', target: '' as string, targetKind: 'group-dialog' as 'group-dialog' | 'group' | 'file' | 'batch' })
const progress = shallowRef<any>(null)
const metrics = computed(() => archiveExtractMetrics(progress.value?.extract))
const stage = computed(() => progress.value?.extract?.stage || '')
const extractTitle = computed(() => {
  if (batch.value?.status === 'extracting') {
    return ({ preparing: '准备重新解压', queued: '排队等待解压', cancelling: '正在取消解压', indexing: '正在登记文件清单' } as Record<string, string>)[stage.value] || '正在解压，完成后自动打开工作台'
  }
  if (stage.value === 'cancelled') return '已取消解压'
  return ({ needs_password: '需要压缩包密码', needs_encoding: '需要确认文件名编码', failed: '解压失败' } as Record<string, string>)[batch.value?.status] || '等待完成解压'
})
const retry = reactive({ password: '', encoding_mode: 'auto' }), retrying = ref(false)
const contextMenu = reactive({ open: false, x: 0, y: 0, row: null as FileRow | null })
const renamingDirectory = ref('')
const videoOptions = ref<any[]>([]), imageOptions = ref<any[]>([]), tagOptions = ref<string[]>([])
let requestEpoch = 0
let fetching = false
let timer: ReturnType<typeof setTimeout> | undefined, poll: ReturnType<typeof setInterval> | undefined, savePromise: Promise<boolean> | null = null, editSerial = 0
const selection = reactive(new Map<string, FileRow>())
const selected = computed(() => Array.from(selection.values()))
const collapsed = reactive(new Set<string>())
const workspace = computed(() => ({ files: data.value.files, jobs: data.value.jobs, draft: draft.value }))
const jobIndex = computed(() => workspaceJobIndex(workspace.value))
const activeIDs = computed(() => data.value ? jobIndex.value.active : new Set())
const jobs = computed(() => jobIndex.value.jobs)
const sources = computed(() => new Map<string, any>(data.value.files.map((f: any) => [f.id, f])))
const groups = computed(() => new Map<string, any>(draft.value.groups.map((g: any) => [g.id, g])))
const group = computed(() => groups.value.get(currentGroup.value))
const groupCards = computed(() => [{ id: '', name: '未分组' }, ...draft.value.groups])
const groupOptions = computed(() => groupCards.value.map(g => ({ label: g.name, value: g.id })))
const groupStates = computed(() => workspaceGroupStatuses(workspace.value))
const groupMembers = computed(() => {
  const members = new Map<string, string[]>()
  for (const [id, file] of Object.entries(draft.value.files) as [string, any][]) {
    const key = file.group_id || ''
    if (!members.has(key)) members.set(key, [])
    members.get(key)!.push(id)
  }
  return members
})
const memberIDs = computed(() => groupMembers.value.get(currentGroup.value) || [])
const selectedMembers = computed(() => new Set(memberSelection.value))
const ungroupedCount = computed(() => groupMembers.value.get('')?.length || 0)
const editedFile = computed(() => draft.value?.files[fileID.value])
const fileLocked = (id: string) => activeIDs.value.has(id) || ['ready', 'existing', 'processing'].includes(sources.value.get(id)?.status)
const groupLocked = (id: string) => !!id && !!data.value && jobIndex.value.lockedGroups.has(id)
const fileMoveLocked = (id: string) => activeIDs.value.has(id) || sources.value.get(id)?.status === 'processing' || groupLocked(draft.value.files[id]?.group_id)
const directoryTree = computed(() => workspaceTree(draft.value.directories, '', '根目录'))
const directoryRows = computed(() => flattenWorkspaceTree(directoryTree.value, collapsed))
const directoryEntries = computed(() => {
  const entries = new Map<string, any[]>()
  function add(parent: string, row: any) {
    if (!entries.has(parent)) entries.set(parent, [])
    entries.get(parent)!.push(row)
  }
  for (const directory of draft.value.directories) {
    add(directory.parent_id, { id: directory.id, rowID: 'dir:' + directory.id, isDirectory: true, node: directory })
  }
  for (const [id, file] of Object.entries(draft.value.files) as [string, any][]) {
    add(file.directory_id, { id, rowID: id, node: file })
  }
  return entries
})
const rows = computed(() => {
  const keyword = search.value.toLowerCase()
  if (!keyword) return directoryEntries.value.get(currentDirectory.value) || []
  return Object.keys(draft.value.files)
    .filter(id => draft.value.files[id].name.toLowerCase().includes(keyword))
    .map(id => ({ id, rowID: id, node: draft.value.files[id] }))
})
const completedDirectories = computed(() => draft.value ? completedWorkspaceDirectories(draft.value, data.value.files) : new Set<string>())
const isCompletedDirectory = (row: FileRow) => !!row.isDirectory && completedDirectories.value.has(row.id)
const selectableRows = computed(() => rows.value.filter(row => !isCompletedDirectory(row)))
const fileRange = createArchiveRangeSelection<FileRow>(() => selectableRows.value, row => row.rowID, toggleRow)
watch([currentDirectory, search], fileRange.reset)
const checkedCount = computed(() => selection.size ? selectableRows.value.filter(row => selection.has(row.rowID)).length : 0)
watch(completedDirectories, completed => {
  // 进度更新时，已勾选的文件夹可能位于当前列表之外。
  for (const [key, row] of selection) {
    if (row.isDirectory && completed.has(row.id)) selection.delete(key)
  }
})
function toggleRow(row: FileRow, checked: boolean) {
  if (checked && isCompletedDirectory(row)) return
  if (checked) selection.set(row.rowID, { id: row.id, rowID: row.rowID, isDirectory: row.isDirectory })
  else selection.delete(row.rowID)
}
function toggleAll(checked: boolean) {
  fileRange.reset()
  for (const row of selectableRows.value) toggleRow(row, checked)
}
const selectedFolders = computed(() => selected.value.filter(row => row.isDirectory).map(row => row.id))
const selectedIDs = computed(() => draft.value ? workspaceRowFiles(draft.value, data.value.files, selected.value) : [])
const contextRows = computed(() => workspaceContextRows(contextMenu.row, selection))
const contextIDs = computed(() => workspaceRowFiles(draft.value, data.value.files, contextRows.value))
const editorConfig = computed({ get: () => editor.value === 'batch' ? bulkConfig.value : editor.value === 'file' ? editedFile.value?.config || {} : group.value?.config || {}, set: (value) => { if (editor.value === 'batch') bulkConfig.value = value; else if (editor.value === 'file' && editedFile.value) editedFile.value.config = value; else if (group.value) group.value.config = value } })
function effectiveValues(id: string) {
  return resolveWorkspaceValues(draft.value, id, sources.value.get(id)?.media_kind, groups.value)
}
const directoryPath = computed(() => directoryBreadcrumbs(draft.value?.directories || [], currentDirectory.value))
const breadcrumbs = computed(() => {
  const path = directoryPath.value
  return path.length > 5 ? [path[0], ...path.slice(-2)] : path
})
const ancestorOptions = computed(() => directoryPath.value.slice(1, -2).map((dir, i) => ({
  label: `第 ${i + 1} 层 · ${dir.name}`, value: dir.id
})))
const saveLabel = computed(() => conflict.value ? '保存冲突' : saving.value ? '正在保存…' : saveError.value ? '保存失败' : dirty.value ? '等待保存…' : '已自动保存')
const statusLabel = (row: any) => row.excluded ? '已排除' : row.job?.state === 'queued' ? '等待入库' : row.job?.state === 'running' ? '正在入库' : row.job?.state === 'failed' ? '入库失败' : ({ pending: '待入库', ready: '已入库', existing: '复用已有', processing: '处理中', failed: '失败', skipped: '不支持' } as any)[row.source?.status] || row.source?.status

function applyResponse(result: any, replaceDraft = true) {
  if (data.value && result.version < data.value.version) return
  data.value = result
  batch.value = result.batch
  if (replaceDraft) draft.value = result.draft
}
function clearWorkspace() {
  fileRange.reset()
  planUndo.value = null
  draft.value = null
  collapsed.clear()
  data.value = null; selection.clear(); currentDirectory.value = ''; currentGroup.value = ''; editor.value = 'group'; fileID.value = ''
  renamingDirectory.value = ''; contextMenu.row = null; contextMenu.open = false; directTarget.value = null; folderTarget.value = null; cut.value = null; targetGroup.value = ''
  groupView.value = 'desktop'; groupMenu.open = false; memberSelection.value = []; newDirectory.open = false; groupDialog.open = false; collection.open = false; bulkConfig.value = {}
}
async function load(initial = false, receivedProgress?: any) {
  if (busy.value || (!initial && (fetching || saving.value || dirty.value || conflict.value))) return
  fetching = true
  const serial = editSerial, epoch = ++requestEpoch
  try {
    const obsolete = () => epoch !== requestEpoch || serial !== editSerial || saving.value || dirty.value || conflict.value
    if (!initial || !draft.value) {
      const update = receivedProgress ?? await getAdminArchiveProgress(batchID, data.value?.revision)
      if (obsolete()) return
      progress.value = update
      if (['uploaded', 'extracting', 'needs_password', 'needs_encoding'].includes(update.status) || (update.status === 'failed' && !update.version && !update.has_partial_files)) {
        if (draft.value) clearWorkspace()
        batch.value = update
        errorText.value = update.last_error || ''
        return
      }
      if (data.value && data.value.attempt !== update.attempt) clearWorkspace()
      const patched = applyArchiveProgress(data.value, update)
      if (patched) {
        applyResponse(patched, false)
        errorText.value = ''
        return
      }
    }
    const result = await getAdminArchiveWorkspace(batchID)
    if (obsolete()) return
    if (data.value && data.value.attempt !== result.attempt) clearWorkspace()
    applyResponse(result, initial || result.version !== data.value?.version)
    errorText.value = ''
  } catch (e: any) {
    if (epoch === requestEpoch) errorText.value = e.message || '加载失败'
  } finally {
    fetching = false
    loading.value = false
  }
}
function markDirty() {
  planUndo.value = null
  editSerial++; dirty.value = true
  clearTimeout(timer); timer = setTimeout(() => { void save() }, 600)
}
// 仅文件编辑器直接双向绑定草稿。批量操作在整批修改后统一标记。
watch(editedFile, (next, previous) => {
  if (next && next === previous) markDirty()
}, { deep: true, flush: 'sync' })
async function save(internal = false): Promise<boolean> {
  if (busy.value && !internal) return false
  clearTimeout(timer)
  if (savePromise) { const ok = await savePromise; return ok && dirty.value ? save(internal) : ok }
  if (!dirty.value) return !conflict.value
  if (conflict.value) return false
  ++requestEpoch
  const serial = editSerial, sent = cloneWorkspace(toRaw(draft.value))
  saving.value = true; saveError.value = ''
  savePromise = (async () => {
    try {
      const response = await saveAdminArchiveWorkspace(batchID, { version: data.value.version, draft: sent })
      // Keep edits made while this request was in flight; only advance the saved version.
      if (!data.value || response.version >= data.value.version) { data.value = response; batch.value = response.batch }
      dirty.value = serial !== editSerial
      if (!dirty.value && response.version === data.value.version) draft.value = response.draft
      return true
    } catch (e: any) { saveError.value = e.message || '保存失败'; conflict.value = e.code === 409; return false }
    finally { saving.value = false; savePromise = null }
  })()
  const ok = await savePromise
  if (ok && dirty.value) { timer = setTimeout(() => { void save() }, 200) }
  return ok && !dirty.value
}
function exportDraft() {
  const url = URL.createObjectURL(new Blob([JSON.stringify(draft.value, null, 2)], { type: 'application/json' }))
  const link = document.createElement('a'); link.href = url; link.download = `压缩包草稿-${batchID}.json`; link.click(); URL.revokeObjectURL(url)
}
async function reloadDraft() {
  try { await ElMessageBox.confirm('将重新加载服务器已保存的草稿。可先下载当前草稿以保留本地编辑。', '重新加载', { confirmButtonText: '重新加载', cancelButtonText: '取消', type: 'warning' }) } catch { return }
  if (busy.value || saving.value) return
  operation.value = 'reload'; clearTimeout(timer); ++requestEpoch
  try {
    const result = await getAdminArchiveWorkspace(batchID)
    applyResponse(result)
    conflict.value = false; dirty.value = false; saveError.value = ''; errorText.value = ''
  } catch (e: any) { ElMessage.error(e.message || '重新加载失败，当前草稿已保留') }
  finally { operation.value = '' }
}
function chooseGroup(node: any) { currentGroup.value = node.id; editor.value = 'group'; groupView.value = 'members'; memberSelection.value = []; collection.open = false }
function editGroup(id = '') {
  if (!draft.value || busy.value || (id && groupLocked(id))) return
  const target = draft.value.groups.find((g: any) => g.id === id)
  if (id && !target) return
  directTarget.value = null
  groupDialog.id = id; groupDialog.name = target?.name || ''
  groupDialog.config = cloneWorkspace(target?.config || draft.value.template || {})
  groupDialog.open = true
}
function showGroupMenu(event: MouseEvent, id: string) { contextMenu.open = false; event.preventDefault(); event.stopPropagation(); groupMenu.id = id; groupMenu.x = Math.max(0, Math.min(event.clientX, window.innerWidth - 210)); groupMenu.y = Math.max(0, Math.min(event.clientY, window.innerHeight - 150)); groupMenu.open = true }
function toggleMember(id: string, checked: boolean) { memberSelection.value = checked ? [...new Set([...memberSelection.value, id])] : memberSelection.value.filter((f) => f !== id) }

function chooseFile(row: any) { if (row.isDirectory) { currentDirectory.value = row.id; search.value = ''; return } fileID.value = row.id; editor.value = 'file'; collection.open = false }
function showContext(event: MouseEvent, row?: FileRow) {
  event.preventDefault(); event.stopPropagation()
  groupMenu.open = false
  contextMenu.row = row || null
  contextMenu.x = Math.max(0, Math.min(event.clientX, window.innerWidth - 215))
  contextMenu.y = Math.max(0, Math.min(event.clientY, window.innerHeight - 320))
  contextMenu.open = true
}
async function editFolders() {
  if (busy.value || saving.value || conflict.value || !selectedFolders.value.length) return
  operation.value = 'prepare'
  contextMenu.open = false
  try {
    if (!await save(true)) { ElMessage.warning('请先解决保存失败或冲突'); return }
    const { version, attempt } = data.value
    groupDialog.config = cloneWorkspace(draft.value.template || {})
    folderTarget.value = { ids: selectedFolders.value, version, attempt, loose: selected.value.length - selectedFolders.value.length }
  } finally { operation.value = '' }
}
async function editImport() {
  const row = contextMenu.row
  contextMenu.open = false
  if (!row || busy.value || conflict.value) return
  operation.value = 'prepare'
  try {
    if (!await save(true)) { ElMessage.warning('请先解决保存失败或冲突'); return }
    const node = row.isDirectory ? draft.value.directories.find((d: any) => d.id === row.id) : draft.value.files[row.id]
    if (!node) { ElMessage.warning('文件或目录已变更，请重新选择'); return }
    const ids = workspaceRowFiles(draft.value, data.value.files, [row])
    if (!ids.length) { ElMessage.info('此目录为空'); return }
    directTarget.value = { name: node.name, isDirectory: !!row.isDirectory, ids, version: data.value.version }
    groupDialog.id = ''; groupDialog.name = ''
    groupDialog.config = cloneWorkspace(draft.value.template || {})
    groupDialog.open = true
  } finally { operation.value = '' }
}
function setExcluded(excluded: boolean, targets = selectedIDs.value) {
  const ids = targets.filter((id: string) => !fileLocked(id))
  for (const id of ids) draft.value.files[id].excluded = excluded
  if (ids.length) markDirty()
  contextMenu.open = false
}
function assignToGroup(id = targetGroup.value, ids = selectedIDs.value) {
  if (id && !draft.value.groups.some((g: any) => g.id === id)) { targetGroup.value = ''; ElMessage.warning('目标分组已不存在，请重新选择'); return }
  if (id && groupLocked(id)) { ElMessage.warning('目标分组正在入库，暂不能加入'); return }
  let changed = 0
  for (const fid of ids) if (!fileMoveLocked(fid) && ['video', 'image'].includes((sources.value.get(fid) as any)?.media_kind)) { draft.value.files[fid].group_id = id; changed++ }
  if (changed) markDirty()
  else ElMessage.info('没有可调整归属的文件')
  contextMenu.open = false
}
function startDrag(event: DragEvent, row: any) {
  const ids = workspaceRowFiles(draft.value, data.value.files, workspaceContextRows(row, selection))
  event.dataTransfer?.setData('application/x-archive-files', JSON.stringify({ batch_id: batchID, ids }))
  if (event.dataTransfer) event.dataTransfer.effectAllowed = 'move'
}
function dropGroup(event: DragEvent, id: string) {
  event.preventDefault()
  try { const payload = JSON.parse(event.dataTransfer?.getData('application/x-archive-files') || '{}'); if (payload.batch_id === batchID && Array.isArray(payload.ids)) assignToGroup(id, payload.ids) } catch { ElMessage.warning('无法识别拖入的文件') }
}
function applyBulkConfig(clear = false) {
  const ids = selectedIDs.value.filter((id: string) => !fileLocked(id))
  for (const id of ids) draft.value.files[id].config = clear ? {} : { ...draft.value.files[id].config, ...cloneWorkspace(bulkConfig.value) }
  if (ids.length) markDirty()
  ElMessage.success(`已更新 ${ids.length} 个文件，未设置的批量字段保留原值`)
}
function archiveTitleToDescription() {
  const ids = editor.value === 'file' ? [fileID.value] : selectedIDs.value
  const eligible = ids.filter((id: string) => !fileLocked(id) && (sources.value.get(id) as any)?.media_kind === 'video')
  for (const id of eligible) { if (!fileTitle(draft.value.files[id].name)) { ElMessage.warning('存在清理后标题为空的文件，本次未执行'); return } }
  for (const id of eligible) {
    const old = effectiveValues(id), title = fileTitle(draft.value.files[id].name), previous = String(old.title || '').trim()
    const description = previous && previous !== title ? `${previous}${old.description ? `\n${old.description}` : ''}` : old.description
    draft.value.files[id].config = { ...draft.value.files[id].config, title_mode: 'uniform', title, description }
  }
  if (eligible.length) markDirty()
  ElMessage.success(`已为 ${eligible.length} 个视频替换标题并保留原说明`)
}
function cutSelection(targets = selected.value) {
  cut.value = { ids: targets.filter(r => !r.isDirectory).map(r => r.id), dirs: targets.filter(r => r.isDirectory).map(r => r.id) }
  contextMenu.open = false
}
function pasteSelection(target = currentDirectory.value) {
  if (!cut.value) return
  if (cut.value.dirs.length) {
    const moved = descendantIDs(draft.value.directories, cut.value.dirs)
    if (moved.has(target)) { ElMessage.warning('不能将目录移入自身或子目录'); return }
    for (const id of activeIDs.value) {
      if (moved.has(draft.value.files[id]?.directory_id)) { ElMessage.warning('目录包含处理中文件，暂不能移动'); return }
    }
    const roots = new Set(cut.value.dirs)
    for (const dir of draft.value.directories) if (roots.has(dir.id)) dir.parent_id = target
  }
  for (const id of cut.value.ids) if (!activeIDs.value.has(id)) draft.value.files[id].directory_id = target
  markDirty()
  cut.value = null; contextMenu.open = false
}
function addDirectory() {
  const name = newDirectory.name.trim(); if (!name) return
  if (draft.value.directories.some((d: any) => d.parent_id === currentDirectory.value && d.name.toLowerCase() === name.toLowerCase()) || Object.values(draft.value.files).some((f: any) => f.directory_id === currentDirectory.value && f.name.toLowerCase() === name.toLowerCase())) { ElMessage.warning('同目录已有此名称'); return }
  draft.value.directories.push({ id: newWorkspaceID(), parent_id: currentDirectory.value, name }); newDirectory.open = false; newDirectory.name = ''
  markDirty()
}
async function saveGroup() {
  if (!draft.value || busy.value || saving.value || conflict.value) return
  const name = groupDialog.name.trim()
  if (!name) { ElMessage.warning('请填写分组名称'); return }
  if (groupDialog.id && groupLocked(groupDialog.id)) { ElMessage.warning('分组正在入库，暂不能修改'); return }
  if (draft.value.groups.some((g: any) => g.id !== groupDialog.id && g.name.toLowerCase() === name.toLowerCase())) { ElMessage.warning('分组不能重名'); return }
  let target = draft.value.groups.find((g: any) => g.id === groupDialog.id)
  if (groupDialog.id && !target) { ElMessage.warning('分组已不存在，请关闭后重新选择'); return }
  if (!target) {
    target = { id: newWorkspaceID(), parent_id: '', name, config: {} }
    draft.value.groups.push(target)
    groupDialog.id = target.id
    target = draft.value.groups.find((g: any) => g.id === groupDialog.id)
  }
  target.name = name; target.config = cloneWorkspace(groupDialog.config)
  markDirty()
  if (await save()) { groupDialog.open = false; ElMessage.success('分组已保存') }
}
async function deleteGroup(id = currentGroup.value) {
  if (!id || groupLocked(id)) return
  try { await ElMessageBox.confirm('删除分组后成员回到未分组。源文件、已入库媒体、合集及历史关联保留。', '删除分组', { type: 'warning' }) } catch { return }
  if (groupLocked(id)) return
  for (const file of Object.values(draft.value.files) as any[]) if (file.group_id === id) file.group_id = ''
  draft.value.groups = draft.value.groups.filter((g: any) => g.id !== id)
  markDirty()
  if (targetGroup.value === id) targetGroup.value = ''
  if (currentGroup.value === id) { currentGroup.value = ''; groupView.value = 'desktop'; editor.value = 'group' }
}
async function persistPlan(confirmation?: ArchiveConfirmation) {
  const snapshot = confirmation?.snapshot ?? planUndo.value
  if (busy.value || dirty.value || saving.value || conflict.value || !sameOrganizationSnapshot(snapshot, data.value)) {
    throw new Error('草稿或任务进度已变化，请重新核对')
  }
  const cursor = { revision: snapshot.revision, attempt: snapshot.attempt }
  const before = toRaw(draft.value)
  operation.value = 'save-plan'
  ++requestEpoch
  try {
    const combined = confirmation && 'planID' in confirmation
    const collectionsOnly = combined && confirmation.collectionsOnly
    const result = combined
      ? await applyArchivePlan(batchID, confirmation.planID, confirmation.titles)
      : await saveAdminArchiveWorkspace(batchID, {
        version: snapshot.version, cursor,
        draft: confirmation ? draftWithTitles(before, confirmation.changes) : snapshot.draft
      })
    planUndo.value = confirmation ? { ...cursor, version: result.version, draft: before, combined, collectionsOnly } : null
    if ((combined && !collectionsOnly) || (snapshot.combined && !snapshot.collectionsOnly)) {
      currentGroup.value = ''; targetGroup.value = ''; memberSelection.value = []
      editor.value = 'group'; groupView.value = 'desktop'; groupMenu.open = false
    }
    applyResponse(result)
    if (collectionsOnly) ElMessage.success('已补齐主题合集，原分组与标题已保留，尚未入库')
    else if (snapshot.collectionsOnly) ElMessage.success('已撤销草稿中的合集调整，保留已创建的合集')
    else ElMessage.success(confirmation ? '已保存整理草稿，尚未入库' : snapshot.combined ? '已撤销分组和标题调整，保留已创建的合集' : '已撤销标题调整')
  } catch (e: any) {
    if (e.code === 409) {
      conflict.value = true
      saveError.value = '草稿或任务进度已变化，请重新加载后再整理'
    }
    throw e
  } finally { operation.value = '' }
}
async function undoPlan() {
  try { await persistPlan() } catch (e: any) { ElMessage.error(e.message || '撤销失败') }
}
async function generateGroups() {
  if (busy.value || saving.value) return
  operation.value = 'generate'; contextMenu.open = false
  try {
    if (!await save(true)) return
    ++requestEpoch
    const result = await generateAdminArchiveWorkspaceGroups(batchID, { version: data.value.version })
    applyResponse(result)
    ElMessage.success('已补充缺失的目录分组，已有归属保留')
  } catch (e: any) { if (e.code === 409) conflict.value = true; ElMessage.error(e.message) }
  finally { ++requestEpoch; operation.value = '' }
}
function renameSelection() {
  const row = contextMenu.row || selected.value[0]
  if (!row) return
  if (row.isDirectory) renamingDirectory.value = row.id
  else chooseFile(row)
  contextMenu.open = false
}
function openCollection(kind: string) { collection.kind = kind; collection.target = editor.value === 'file' ? fileID.value : currentGroup.value; collection.targetKind = (groupDialog.open || folderTarget.value) ? 'group-dialog' : editor.value; collection.name = ''; collection.description = ''; collection.open = true }
async function createCollection() {
  if (!collection.name.trim() || busy.value) return
  operation.value = 'collection'
  try {
    const result = await (collection.kind === 'video' ? createAdminCollection : createAdminImageCollection)({ name: collection.name.trim(), description: collection.description })
    const target = collection.targetKind === 'group-dialog' ? (groupDialog.open || folderTarget.value ? groupDialog : null) : collection.targetKind === 'batch' ? { config: bulkConfig.value } : collection.targetKind === 'file' ? draft.value.files[collection.target] : draft.value.groups.find((g: any) => g.id === collection.target)
    if (!target || (collection.targetKind === 'file' && fileLocked(collection.target))) { ElMessage.warning('合集已创建，当前编辑对象已改变，请重新选择'); collection.open = false; return }
    const key = collection.kind === 'video' ? 'video_collection_ids' : 'image_collection_ids'; target.config[key] = [...new Set([...(target.config[key] || []), result.id])]
    if (collection.targetKind === 'group' || collection.targetKind === 'file') markDirty()
    const list = collection.kind === 'video' ? videoOptions : imageOptions; list.value = [...list.value, { id: result.id, name: collection.name.trim() }]
    collection.open = false; ElMessage.success('合集已创建并选中；取消入库仍会保留')
  } catch (e: any) { ElMessage.error(e.message) }
  finally { operation.value = '' }
}
let videoQuery = 0, imageQuery = 0, tagQuery = 0
async function searchVideo(q = '') { const n = ++videoQuery; try { const r = await getAdminCollections({ q, page: 1, page_size: q ? 12 : 5 }); if (n === videoQuery) videoOptions.value = r.items || [] } catch { /* keep the selected options */ } }
async function searchImage(q = '') { const n = ++imageQuery; try { const r = await getAdminImageCollections({ q, page: 1, page_size: q ? 12 : 5 }); if (n === imageQuery) imageOptions.value = r.items || [] } catch { /* keep the selected options */ } }
async function searchTags(q = '') { const n = ++tagQuery; try { const r = await (q ? getAdminVideoTags({ q, limit: 12 }) : getAdminPopularVideoTags({ limit: 5 })); if (n === tagQuery) tagOptions.value = (r.items || r || []).map((t: any) => typeof t === 'string' ? t : t.name || t.tag) } catch { /* retain current choices */ } }
async function submit(ids: string[], direct?: DirectTarget) {
  if (busy.value || saving.value) { ElMessage.info('正在处理，请稍后提交'); return }
  operation.value = 'submit'; contextMenu.open = false
  let receipt
  try {
    if (!await save(true)) { ElMessage.warning('请先解决保存失败或冲突'); return }
    const confirmedSerial = editSerial
    const confirmedVersion = data.value.version
    if (direct && direct.version !== confirmedVersion) { ElMessage.warning('草稿已更新，请关闭编辑入库并重新选择'); return }
    const config = direct ? cloneWorkspace(groupDialog.config) : undefined
    const summary = summarizeWorkspaceImport(workspace.value, ids, config)
    if (!summary.ids.length) { ElMessage.info('没有可入库文件'); return }
    if (summary.missingVideoCollections || summary.missingImageCollections) { ElMessage.warning('请先选择目标合集，视频需要视频合集，图片需要图片合集'); return }
    if (summary.emptyTitles.length) { ElMessage.warning(`以下文件标题为空：${summary.emptyTitles.join('、')}`); return }
    let selectedGroups
    if (direct) {
      selectedGroups = [{ name: direct.name, config }]
    } else {
      const groupIDs = new Set(summary.ids.map((id: string) => draft.value.files[id].group_id))
      selectedGroups = draft.value.groups.filter((g: any) => groupIDs.has(g.id))
    }
    const pairs = selectedGroups.map((g: any) => {
      const v = g.config.video_collection_ids?.length || 0, i = g.config.image_collection_ids?.length || 0
      return g.separate_collections ? `${g.name}（${v} 个视频合集、${i} 个图片合集，共用和专属分开配对）` : `${g.name}（${v} 个视频合集 × ${i} 个图片合集）`
    })
    const skipped = ids.length - summary.ids.length
    const scope = direct
      ? `仅处理${direct.isDirectory ? '该文件夹及子目录' : '该文件'}${skipped ? `，跳过 ${skipped} 个文件` : ''}，保留原分组`
      : `未分组 ${ungroupedCount.value} 个文件不参与入库`
    const warnings = [scope, ...pairs, '合集配对对原有成员生效。已入库媒体只补关系，不覆盖内容']
    try { await ElMessageBox.confirm(`将入库 ${summary.videos} 个视频、${summary.images} 张图片。${warnings.join('；')}。确认后后台持续处理，离开页面不中断。`, '入库预览', { confirmButtonText: '确认入库', cancelButtonText: '取消' }) } catch { return }
    if (confirmedSerial !== editSerial || confirmedVersion !== data.value.version || dirty.value || saving.value) { ElMessage.warning('配置已变化，请重新预览并提交'); return }
    // 编辑入库单独携带文件清单。旧版服务端缺少顶层 file_ids 时会拒绝提交。
    const target = direct ? { submission_id: newWorkspaceID(), direct_import: { file_ids: summary.ids, config } } : { file_ids: summary.ids }
    receipt = await sendImport({ version: confirmedVersion, ...target })
  } finally { finishImport(receipt) }
}
async function submitFolders(batch: { cursor: { attempt: string; revision: number }; folders: unknown[] }) {
  const target = folderTarget.value
  if (!target || busy.value || conflict.value || saving.value || dirty.value || collection.open) return
  if (target.version !== data.value.version || target.attempt !== data.value.attempt) {
    ElMessage.warning('草稿已更新，请关闭后重新选择文件夹')
    return
  }
  operation.value = 'submit'
  let receipt
  try {
    const config = cloneWorkspace(groupDialog.config)
    receipt = await sendImport({ version: target.version, submission_id: newWorkspaceID(), batch_import: { ...batch, config } })
  } finally { finishImport(receipt) }
}
async function sendImport(payload: Record<string, any>) {
  ++requestEpoch
  try {
    const result = await submitAdminArchiveWorkspace(batchID, payload, data.value.revision)
    if (!result.submission_id) applyResponse(result, false)
    if (payload.direct_import) groupDialog.open = false
    if (payload.batch_import) folderTarget.value = null
    if (result.accepted === 0) ElMessage.info('没有新增任务，文件已处理或正在入库')
    else ElMessage.success('已提交，后台将持续处理')
    return result.submission_id ? result : null
  } catch (e: any) {
    if (e.code === 409) conflict.value = true
    ElMessage.error(e.message)
  }
}
function finishImport(receipt?: { progress?: any } | null) {
  ++requestEpoch; operation.value = ''
  if (receipt) void load(false, receipt.progress)
}
async function cancelExtract() {
  if (busy.value || !progress.value?.attempt) return
  operation.value = 'cancel'
  const attempt = progress.value.attempt
  try {
    try { await ElMessageBox.confirm('将清理解压半成品并保留原压缩包，之后可以重新解压。', '取消解压', { confirmButtonText: '取消解压', cancelButtonText: '继续解压' }) } catch { return }
    ++requestEpoch
    await cancelAdminArchiveExtract(batchID, attempt)
    ElMessage.success('已提交取消请求')
  } catch (e: any) { ElMessage.error(e.message) }
  finally { operation.value = ''; await load() }
}
async function retryExtract() {
  if (busy.value || saving.value) return
  operation.value = 'retry'; contextMenu.open = false
  let refreshAfterAttempt = false
  try {
    try { await ElMessageBox.confirm('重新解压会重置虚拟目录、分组和文件配置。有成功文件或正在入库时不允许执行。', '重新解压', { type: 'warning' }) } catch { return }
    if (draft.value && !await save(true)) { ElMessage.warning('请先解决保存失败或冲突'); return }
    retrying.value = true; clearTimeout(timer); ++requestEpoch; refreshAfterAttempt = true
    await retryAdminArchiveImportExtract(batchID, retry)
    clearWorkspace(); dirty.value = false; conflict.value = false; saveError.value = ''
  } catch (e: any) { ElMessage.error(e.message) }
  finally { ++requestEpoch; operation.value = ''; retrying.value = false }
  if (refreshAfterAttempt) await load(true)
}
const canRetryExtract = computed(() => batch.value && !['uploaded', 'extracting', 'processing'].includes(batch.value.status) && !activeIDs.value.size && !(data.value?.files || []).some((f: any) => ['ready', 'existing', 'processing'].includes(f.status) || f.linked_video_id || f.linked_image_id))
function beforeUnload(e: BeforeUnloadEvent) { if (dirty.value || saving.value) { e.preventDefault(); e.returnValue = '' } }
onBeforeRouteLeave(async () => { if (!dirty.value && !saving.value) return true; if (await save()) return true; try { await ElMessageBox.confirm('当前草稿尚未保存，离开会丢失本地编辑。可取消并下载草稿。', '离开工作台', { type: 'warning' }); return true } catch { return false } })
onMounted(() => { void load(true); void searchVideo(); void searchImage(); void searchTags(); poll = setInterval(() => { if (!document.hidden) void load() }, 4000); window.addEventListener('beforeunload', beforeUnload) })
onUnmounted(() => { clearTimeout(timer); clearInterval(poll); window.removeEventListener('beforeunload', beforeUnload) })
</script>

<template>
  <main class="archive-workspace" @click="contextMenu.open = false; groupMenu.open = false">
    <header class="workspace-header">
      <div class="header-title"><el-button :icon="Back" circle aria-label="返回批次列表" @click="router.push('/toolbox/archive-import')" /><div><small>压缩包入库工作台</small><h1>{{ batch?.title || '正在加载批次' }}</h1></div></div>
      <div class="header-actions"><el-tag v-if="draft" :type="saveError || conflict ? 'danger' : dirty || saving ? 'warning' : 'success'">{{ saveLabel }}</el-tag><el-button v-if="draft" :loading="saving" :disabled="conflict || busy" @click="save()">保存 / 重试</el-button><el-button :icon="Refresh" :disabled="dirty || saving || busy" @click="load(true)">刷新</el-button><el-button v-if="draft" type="primary" :icon="UploadFilled" :disabled="saving || conflict || busy" :loading="operation === 'submit'" @click="submit(Object.keys(draft.files))">全部入库</el-button></div>
    </header>
    <el-alert v-if="saveError || conflict" :title="saveError || '保存冲突'" type="error" :closable="false" show-icon><el-button text @click="exportDraft">下载当前草稿</el-button><el-button text @click="reloadDraft">重新加载服务器草稿</el-button></el-alert>
    <div v-if="!draft" v-loading="loading" class="workspace-waiting">
      <el-icon :size="42"><Folder /></el-icon>
      <h2>{{ extractTitle }}</h2>
      <section v-if="batch?.status === 'extracting'" class="extract-progress" aria-live="polite">
        <template v-if="['extracting', 'indexing'].includes(stage)">
          <el-progress v-if="metrics.percent !== null" :percentage="metrics.percent" :stroke-width="10" />
          <div class="extract-stat"><span>已解压 {{ metrics.volume }}</span><span>已处理 {{ progress.extract.done_entries || 0 }}<template v-if="progress.extract.total_entries"> / {{ progress.extract.total_entries }}</template> 项</span></div>
          <div v-if="stage === 'extracting' && metrics.speed" class="extract-stat"><span>平均速度 {{ metrics.speed }}</span><span v-if="metrics.remaining">预计还需 {{ metrics.remaining }}</span></div>
        </template>
        <el-button v-if="!['indexing', 'preparing'].includes(stage)" :loading="operation === 'cancel' || stage === 'cancelling'" :disabled="busy" @click="cancelExtract">取消解压</el-button>
      </section>
      <p v-if="errorText">{{ errorText }}</p>
      <div v-if="canRetryExtract" class="retry-form"><el-input v-model="retry.password" type="password" show-password placeholder="压缩包密码（可选）" /><el-select v-model="retry.encoding_mode" aria-label="文件名编码"><el-option label="自动识别编码" value="auto" /><el-option label="UTF-8" value="utf8" /><el-option label="GBK" value="gbk" /></el-select><el-button :loading="retrying" @click="retryExtract">重新解压</el-button></div></div>
    <el-alert v-if="draft && draft.layout_version < 2" title="旧批次正在执行任务，结束后将自动转换为平级分组" type="info" :closable="false" />
    <div v-if="draft" class="work-bar archive-desk">
      <div class="work-controls">
        <strong>虚拟整理</strong>
        <span>{{ Object.keys(draft.files).length }} 个文件 · 已选 {{ selectedIDs.length }}</span>
      </div>
      <span>保存仅记录分组，点击入库后才提交处理</span>
    </div>
    <div v-if="draft" class="workspace-columns" :inert="busy || draft.layout_version < 2" :aria-busy="busy">
      <section class="files-pane" aria-label="虚拟文件管理器">
        <div class="pane-heading"><div><h2>文件管理器</h2><small>按住 Shift 点击复选框可连续勾选或取消。整理目录不移动原文件。</small></div><el-button :icon="Plus" @click="newDirectory.open = !newDirectory.open">新建文件夹</el-button></div>
        <div v-if="newDirectory.open" class="inline-create"><el-input v-model="newDirectory.name" maxlength="200" placeholder="文件夹名称" @keyup.enter="addDirectory" /><el-button type="primary" @click="addDirectory">创建</el-button></div>
        <div class="file-toolbar"><el-button :icon="Folder" :aria-expanded="directoryTreeVisible" aria-controls="archive-directory-tree" :type="directoryTreeVisible ? 'primary' : undefined" @click="directoryTreeVisible = !directoryTreeVisible">目录</el-button><el-input v-model="search" clearable placeholder="搜索文件名称" aria-label="搜索文件" /><el-button :disabled="!selected.length" @click="cutSelection()">剪切</el-button><el-button :disabled="!cut" @click="pasteSelection()">粘贴到此目录</el-button></div>
        <div v-show="selectedIDs.length || selectedFolders.length" class="selection-toolbar">
          <span>已选 {{ selectedIDs.length }} 个文件</span>
          <el-button v-if="selectedFolders.length" type="primary" :disabled="conflict || busy || saving" @click="editFolders">批量编辑入库</el-button>
          <el-select-v2 v-model="targetGroup" :empty-values="[null, undefined]" filterable aria-label="批量目标分组" :options="groupOptions" /><el-button :disabled="!selectedIDs.length" @click="assignToGroup()">加入分组</el-button><el-button :disabled="!selectedIDs.length" @click="editor = 'batch'; bulkConfig = {}">批量属性</el-button><el-button :disabled="!selectedIDs.length" @click="setExcluded(true)">排除</el-button><el-button :disabled="!selectedIDs.length" @click="setExcluded(false)">恢复</el-button><el-button :type="selectedFolders.length ? 'default' : 'primary'" :disabled="!selectedIDs.length || conflict" @click="submit(selectedIDs)">入库所选</el-button>
        </div>
        <div class="file-browser">
          <ArchiveViewport v-if="directoryTreeVisible" id="archive-directory-tree" class="directory-tree"
            aria-label="目录导航" :items="directoryRows" :row-height="32" v-slot="{ items }">
            <div v-for="node in items" :key="node.id" class="directory-row" :class="{ current: node.id === currentDirectory }"
              @contextmenu="node.id && showContext($event, { id: node.id, rowID: 'dir:' + node.id, isDirectory: true })"
              :style="{ paddingLeft: Math.min(node.depth, 6) * 10 + 'px' }">
              <button v-if="node.hasChildren" :aria-expanded="node.expanded" :aria-label="(node.expanded ? '折叠' : '展开') + node.label"
                @click="node.expanded ? collapsed.add(node.id) : collapsed.delete(node.id)">{{ node.expanded ? '▾' : '▸' }}</button>
              <button class="file-link" :title="node.label" @click="currentDirectory = node.id; search = ''">{{ node.label }}</button>
              <el-icon v-if="completedDirectories.has(node.id)" color="var(--el-color-success)" title="已入库" aria-label="已入库"><CircleCheckFilled /></el-icon>
            </div>
          </ArchiveViewport>
          <div class="file-list" @contextmenu="showContext($event)">
            <nav class="breadcrumb" aria-label="当前目录路径">
              <template v-for="(directory, index) in breadcrumbs" :key="directory.id">
                <span v-if="index" aria-hidden="true">/</span>
                <template v-if="index === 1 && directoryPath.length > 5">
                  <el-select-v2 class="ancestor-picker" filterable aria-label="跳转到上级目录" placeholder="…"
                    :options="ancestorOptions" :model-value="undefined" :fit-input-width="260"
                    @change="(id: string) => { currentDirectory = id; search = '' }" />
                  <span aria-hidden="true">/</span>
                </template>
                <button class="file-link" :title="directory.name" :aria-current="directory.id === currentDirectory ? 'page' : undefined"
                  @click="currentDirectory = directory.id; search = ''">{{ directory.name }}</button>
              </template>
            </nav>
            <div class="file-row file-header">
              <el-checkbox aria-label="全选当前列表" :model-value="!!selectableRows.length && checkedCount === selectableRows.length"
                :indeterminate="checkedCount > 0 && checkedCount < selectableRows.length" :disabled="!selectableRows.length" @change="toggleAll(Boolean($event))" />
              <span>名称</span><span>分组</span><span>状态</span>
            </div>
            <ArchiveViewport v-if="rows.length" :key="JSON.stringify([currentDirectory, search])" class="file-rows"
              :items="rows" :row-height="42" v-slot="{ items }">
              <div v-for="row in items" :key="row.rowID" class="file-row"
                @dblclick="chooseFile(row)" @contextmenu="showContext($event, row)">
                <el-checkbox :aria-label="'选择' + row.node.name" :model-value="selection.has(row.rowID)" :disabled="isCompletedDirectory(row)"
                  @click.capture="fileRange.capture" @change="fileRange.toggle(row, Boolean($event))" @dblclick.stop />
                <div class="file-name" draggable="true" @dragstart="startDrag($event, row)">
                  <el-icon><Folder v-if="row.isDirectory" /><Document v-else /></el-icon>
                  <button class="file-link" :title="row.node.name" @click="chooseFile(row)">{{ row.node.name }}</button>
                </div>
                <span :title="groups.get(row.node.group_id)?.name">{{ row.isDirectory ? '文件夹' : groups.get(row.node.group_id)?.name || '未分组' }}</span>
                <el-tag v-if="isCompletedDirectory(row)" disable-transitions type="success" size="small">已入库</el-tag>
                <el-tag v-else-if="!row.isDirectory" disable-transitions :type="jobs.get(row.id)?.state === 'failed' ? 'danger' : row.node.excluded ? 'info' : undefined" size="small">
                  {{ statusLabel({ excluded: row.node.excluded, job: jobs.get(row.id), source: sources.get(row.id) }) }}
                </el-tag>
              </div>
            </ArchiveViewport>
            <p v-else class="member-note muted">{{ search ? '没有匹配的文件' : '此目录为空' }}</p>
          </div>
        </div>
        <div v-if="renamingDirectory && draft.directories.some((d: any) => d.id === renamingDirectory)" class="inline-create"><span>目录名称</span><el-input @input="markDirty" v-model="draft.directories.find((d: any) => d.id === renamingDirectory).name" :disabled="selectedWorkspaceFiles(draft, data.files, [], [renamingDirectory]).some((id: string) => activeIDs.has(id))" maxlength="200" /><el-button @click="renamingDirectory = ''">完成</el-button></div>

      </section>
      <section class="groups-pane" aria-label="入库分组">
        <div class="pane-heading organize-heading">
          <div><h2>入库分组</h2><small>拖入文件或文件夹，按媒体类型进入所选合集</small></div>
          <div class="organize-actions">
            <el-button v-if="canUndoPlan" text :disabled="busy || saving" @click="undoPlan">撤销整理</el-button>
            <ArchiveAssistant :batch-id="batchID" :workspace="data" :current-group="groupView === 'members' ? currentGroup : ''"
              :disabled="dirty || saving || conflict || busy" :apply-plan="persistPlan" />
            <el-button :icon="Plus" @click="editGroup()">新建分组</el-button>
          </div>
        </div>
        <ArchiveViewport v-if="editor === 'group' && groupView === 'desktop'" class="group-desktop"
          :items="groupCards" :row-height="178" :min-column-width="160" v-slot="{ items }">
          <article v-for="g in items" :key="g.id" class="group-folder" :class="{ 'is-locked': groupLocked(g.id) }"
            @dblclick="chooseGroup(g)" @contextmenu="g.id && showGroupMenu($event, g.id)" @dragover.prevent @drop="dropGroup($event, g.id)">
            <button class="folder-open" @dblclick.stop="chooseGroup(g)" @keydown.enter="chooseGroup(g)">
              <el-icon :size="42"><Folder /></el-icon>
              <strong :title="g.name">{{ g.name }}</strong>
              <small>{{ groupMembers.get(g.id)?.length || 0 }} 个文件<span v-if="g.id"> · {{ groupStates.get(g.id) }}</span></small>
            </button>
            <div class="folder-actions">
              <el-button text @click="chooseGroup(g)">打开</el-button>
              <el-button v-if="g.id" text :icon="MoreFilled" :aria-label="`${g.name}的操作菜单`" @click.stop="showGroupMenu($event, g.id)">操作</el-button>
            </div>
          </article>
        </ArchiveViewport>
        <div v-if="editor === 'group' && groupView === 'members'" class="group-members">
          <div class="group-actions">
            <el-button :icon="Back" @click="groupView = 'desktop'">返回分组</el-button><strong>{{ group?.name || '未分组' }}</strong>
            <el-button v-if="group" :disabled="groupLocked(currentGroup)" @click="editGroup(currentGroup)">编辑</el-button>
            <el-button v-if="group" type="primary" :disabled="conflict || groupLocked(currentGroup)" @click="submit(memberIDs)">入库本组</el-button>
          </div>
          <p v-if="!group" class="muted member-note">可在左侧右击文件或文件夹，选择“编辑入库”，也可以先加入分组再入库。</p>
          <div class="group-actions"><span>{{ memberIDs.length }} 个文件 · 已选 {{ memberSelection.length }} 个</span><el-button v-if="group" :disabled="!memberSelection.length || groupLocked(currentGroup)" @click="assignToGroup('', memberSelection); memberSelection = []">移出本组</el-button></div>
          <ArchiveViewport v-if="memberIDs.length" class="member-list" :items="memberIDs" :row-height="48" v-slot="{ items }">
            <div v-for="id in items" :key="id" class="member-row">
              <el-checkbox :model-value="selectedMembers.has(id)" :disabled="fileMoveLocked(id)" :aria-label="`选择${draft.files[id].name}`" @change="toggleMember(id, Boolean($event))" />
              <button class="file-link" :title="draft.files[id].name" @click="chooseFile({ id })">{{ draft.files[id].name }}</button>
              <small>{{ statusLabel({ excluded: draft.files[id].excluded, source: sources.get(id), job: jobs.get(id) }) }}</small>
            </div>
          </ArchiveViewport>
          <p v-else class="muted member-note">暂无文件，可从左侧拖入或通过“加入分组”添加。</p>
        </div>
        <div v-if="editor !== 'group'" class="properties">

          <div class="properties-heading"><h3>{{ editor === 'batch' ? '批量文件属性' : editor === 'file' ? '文件属性' : currentGroup ? '分组配置' : '未分组' }}</h3><el-button v-if="editor !== 'group'" text @click="editor = 'group'; groupView = 'members'">返回分组</el-button></div>
          <template v-if="editor === 'file' && editedFile"><el-input v-model="editedFile.name" :disabled="activeIDs.has(fileID)" maxlength="200" aria-label="虚拟文件名称" /><p class="muted">原路径：{{ (sources.get(fileID) as any)?.relative_path }}</p><el-alert v-if="fileLocked(fileID)" title="已入库或处理中：入库配置锁定" :closable="false" type="info" /><p v-if="(jobs.get(fileID) as any)?.last_error" class="error-text">{{ (jobs.get(fileID) as any).last_error }}</p><p class="resolved-title">有效标题：{{ effectiveValues(fileID).title || '（空，入库前须补填）' }}</p><el-button v-if="!fileLocked(fileID)" @click="archiveTitleToDescription">按文件名替换标题并转存原标题</el-button></template>
          <template v-else-if="editor === 'batch'"><p class="muted">作用于当前所选 {{ selectedIDs.length }} 个文件，跳过已入库和处理中成员。勾选字段后编辑，点击应用；未勾选字段不修改。</p><el-button type="primary" @click="applyBulkConfig()">应用批量字段</el-button><el-button @click="applyBulkConfig(true)">所选文件恢复全部继承</el-button><el-button @click="archiveTitleToDescription">按文件名替换标题并转存原标题</el-button></template>
          <ArchiveWorkspaceConfig v-if="editor === 'batch' || (editor === 'file' && editedFile)" v-model="editorConfig" :root="editor === 'group'" :content-only="editor !== 'group'" :image="editor === 'file' && (sources.get(fileID) as any)?.media_kind === 'image'" :disabled="editor === 'file' ? fileLocked(fileID) : editor === 'group' && groupLocked(currentGroup)" :video-options="videoOptions" :image-options="imageOptions" :tag-options="tagOptions" @search-video="searchVideo" @search-image="searchImage" @search-tags="searchTags" @create="openCollection" />
          <details v-if="canRetryExtract" class="reextract"><summary>重新解压并重置整理</summary><el-input v-model="retry.password" type="password" show-password placeholder="密码（可选）" /><el-button type="danger" plain :loading="retrying" @click="retryExtract">确认重置并重新解压</el-button></details>
        </div>
      </section>
    </div>
    <ArchiveFolderImport v-if="folderTarget && draft" :batch-id="batchID" :target="folderTarget" :workspace="data"
      :config="groupDialog.config" :locked="busy || saving || collection.open" :submitting="operation === 'submit'"
      @close="folderTarget = null" @submit="submitFolders">
      <ArchiveWorkspaceConfig v-model="groupDialog.config" root folder-batch :catalog="data.catalog"
        :video-options="videoOptions" :image-options="imageOptions" :tag-options="tagOptions"
        @search-video="searchVideo" @search-image="searchImage" @search-tags="searchTags" @create="openCollection" />
    </ArchiveFolderImport>
    <el-dialog v-model="groupDialog.open" :title="directTarget ? '编辑入库' : groupDialog.id ? '编辑分组' : '新建分组'" width="min(820px, 94vw)" append-to-body destroy-on-close :close-on-click-modal="false" :close-on-press-escape="!busy && !saving && !collection.open" :show-close="!busy && !saving && !collection.open" :before-close="(done: () => void) => { if (!busy && !saving && !collection.open) done() }">
      <div class="group-dialog-form" :inert="busy || saving || collection.open">
        <div v-if="directTarget" class="direct-target">
          <strong>{{ directTarget.name }}</strong>
          <p class="muted">{{ directTarget.isDirectory ? '含子目录共 ' + directTarget.ids.length + ' 个文件。' : '仅处理此文件。' }}本次设置仅用于入库，保留原分组和文件单独设置的属性。</p>
        </div>
        <el-form v-else label-position="top"><el-form-item label="分组名称" required><el-input v-model="groupDialog.name" maxlength="200" aria-label="分组名称" placeholder="请输入分组名称" :disabled="groupLocked(groupDialog.id)" /></el-form-item></el-form>
        <p v-if="directTarget" class="muted">视频和图片分别加入对应合集，所选视频合集与图片合集将两两关联。</p>
        <p v-else-if="groups.get(groupDialog.id)?.separate_collections" class="muted">视频与图片分别加入所选合集。总合集与总图集配对，主题合集与本组的主题图集配对。</p>
        <p v-else class="muted">本组配置独立保存。视频与图片分别加入对应合集，入库时两类合集会两两追加关联。</p>
        <el-alert v-if="groupLocked(groupDialog.id)" title="分组正在入库，暂不能修改" type="info" :closable="false" />
        <ArchiveWorkspaceConfig v-model="groupDialog.config" :catalog="data.catalog" root :disabled="groupLocked(groupDialog.id)" :video-options="videoOptions" :image-options="imageOptions" :tag-options="tagOptions" @search-video="searchVideo" @search-image="searchImage" @search-tags="searchTags" @create="openCollection" />
        <el-alert v-if="saveError || conflict" :title="saveError || '保存冲突，请关闭弹窗并重新加载草稿'" type="error" :closable="false" />
      </div>
      <template #footer>
        <el-button :disabled="saving || busy || collection.open" @click="groupDialog.open = false">取消</el-button>
        <el-button v-if="directTarget" type="primary" :loading="operation === 'submit'" :disabled="saving || busy || conflict || collection.open" @click="submit(directTarget.ids, directTarget)">确认入库</el-button>
        <el-button v-else type="primary" :loading="saving" :disabled="busy || conflict || collection.open || groupLocked(groupDialog.id)" @click="saveGroup">保存分组</el-button>
      </template>
    </el-dialog>
    <el-dialog v-model="collection.open" :title="`新建${collection.kind === 'video' ? '视频' : '图片'}合集`" width="min(520px, 94vw)" append-to-body destroy-on-close :close-on-click-modal="false" :close-on-press-escape="!busy" :show-close="!busy" :before-close="(done: () => void) => { if (!busy) done() }">
      <el-form label-position="top" :disabled="busy">
        <el-form-item label="合集名称" required><el-input v-model="collection.name" placeholder="请输入合集名称" maxlength="200" @keyup.enter="createCollection" /></el-form-item>
        <el-form-item label="合集说明"><el-input v-model="collection.description" type="textarea" :rows="3" placeholder="合集说明（可选）" /></el-form-item>
      </el-form>
      <p class="muted">创建后即正式保存，取消编辑仍会保留此合集。</p>
      <template #footer><el-button :disabled="busy" @click="collection.open = false">取消</el-button><el-button type="primary" :loading="operation === 'collection'" :disabled="!collection.name.trim() || busy" @click="createCollection">创建并选中</el-button></template>
    </el-dialog>
    <div v-if="groupMenu.open && !busy" class="context-menu" role="menu" :style="{ left: `${groupMenu.x}px`, top: `${groupMenu.y}px` }" @click.stop>
      <button role="menuitem" :disabled="groupLocked(groupMenu.id)" @click="editGroup(groupMenu.id); groupMenu.open = false">编辑</button><button role="menuitem" :disabled="groupLocked(groupMenu.id)" @click="deleteGroup(groupMenu.id); groupMenu.open = false">删除</button><button role="menuitem" :disabled="conflict || groupLocked(groupMenu.id)" @click="submit(Object.keys(draft.files).filter((id) => draft.files[id].group_id === groupMenu.id)); groupMenu.open = false">入库</button>
    </div>
    <div v-if="contextMenu.open && !busy" class="context-menu" :style="{ left: `${contextMenu.x}px`, top: `${contextMenu.y}px` }" @click.stop>
      <button v-if="contextMenu.row" :disabled="conflict" @click="editImport">编辑入库</button>
      <button :disabled="!contextRows.length" @click="renameSelection">重命名 / 文件属性</button>
      <button :disabled="!contextRows.length" @click="cutSelection(contextRows)">剪切</button>
      <button :disabled="!cut" @click="pasteSelection(contextMenu.row?.isDirectory ? contextMenu.row.id : currentDirectory)">粘贴到此目录</button>
      <button :disabled="!contextRows.length" @click="assignToGroup(targetGroup, contextIDs)">移入所选目标分组</button>
      <button :disabled="!contextRows.length" @click="setExcluded(true, contextIDs)">排除入库</button>
      <button :disabled="!contextRows.length" @click="setExcluded(false, contextIDs)">恢复入库</button>
      <button @click="newDirectory.open = true; contextMenu.open = false">新建文件夹</button>
    </div>
  </main>
</template>

<style scoped>
.archive-workspace{height:100dvh;display:flex;flex-direction:column;background:var(--bg-canvas);color:var(--text-primary);padding:18px;gap:14px;box-sizing:border-box;overflow:hidden;}
.workspace-header{display:flex;align-items:center;justify-content:space-between;gap:16px;}
.header-title{display:flex;align-items:center;gap:14px;min-width:0;}
.header-title small{color:var(--text-muted);font-size:12px;letter-spacing:0;}
.header-title h1{font-size:21px;line-height:1.4;margin:3px 0 0;max-width:50vw;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;}
.header-actions{display:flex;align-items:center;gap:8px;flex-wrap:wrap;}
.workspace-columns{display:grid;grid-template-columns:minmax(0,1.2fr) minmax(360px,1fr);gap:14px;flex:1;min-height:0;}
.files-pane,.groups-pane{background:var(--bg-surface);border:1px solid var(--line-soft);border-radius:8px;display:flex;flex-direction:column;min-width:0;min-height:0;overflow:hidden;}
.pane-heading{display:flex;align-items:center;justify-content:space-between;gap:8px;padding:17px;border-bottom:1px solid var(--line-soft);}
.pane-heading h2{font-size:16px;margin:0 0 4px;}
.organize-heading,.organize-actions{flex-wrap:wrap;}
.organize-actions{display:flex;align-items:center;gap:6px;}
.organize-actions .el-button{margin:0;}
.pane-heading small,.muted{font-size:12px;color:var(--text-muted);line-height:1.6;}
.file-toolbar,.inline-create,.selection-toolbar,.group-actions{display:flex;align-items:center;gap:8px;padding:10px 14px;flex-wrap:wrap;}
.file-toolbar .el-input{flex:1;min-width:130px;}
.inline-create .el-input{flex:1;min-width:120px;}
.file-browser{display:flex;flex:1;min-height:0;}
.directory-tree{width:clamp(130px, 26%, 220px);flex:none;overflow:auto;padding:10px 4px;background:var(--bg-surface-muted);border-right:1px solid var(--line-soft);}
.file-list{flex:1;min-width:0;display:flex;flex-direction:column;}
.breadcrumb{min-height:34px;flex-shrink:0;font-size:12px;padding:0 8px;display:flex;align-items:center;overflow-x:auto;white-space:nowrap;}
.breadcrumb .file-link{flex-shrink:0;max-width:32%;padding:6px 8px;}
.breadcrumb .ancestor-picker{width:76px;flex-shrink:0;margin:0 4px;}
.breadcrumb .file-link[aria-current]{color:var(--el-color-primary);}
.file-row{display:grid;grid-template-columns:28px minmax(0,1fr) minmax(50px,22%) minmax(64px,18%);gap:6px;padding:0 10px;align-items:center;border-bottom:1px solid var(--line-soft);font-size:13px;}
.file-row>span{overflow:hidden;text-overflow:ellipsis;white-space:nowrap;justify-self:start;max-width:100%;}
.file-header{min-height:36px;font-weight:600;background:var(--bg-surface-muted);}
.file-row:hover,.directory-row:hover{background:var(--bg-surface-muted);}
.directory-row{display:flex;align-items:center;}
.directory-row.current{color:var(--el-color-primary);background:var(--el-color-primary-light-9);}
.directory-row button{background:none;color:inherit;cursor:pointer;border:0;}
.directory-row .file-link{flex:1;}
.file-link:hover{color:var(--el-color-primary);}
.file-name{display:flex;align-items:center;gap:7px;min-width:0;}
.file-name .el-icon{color:var(--text-muted);}
.file-link{background:none;border:0;text-align:left;color:inherit;cursor:pointer;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;padding:7px 0;font-size:13px;}
.selection-toolbar{border-top:1px solid var(--line-soft);font-size:12px;}
.selection-toolbar .el-select{width:130px;}
.group-tree{min-height:90px;max-height:24vh;overflow:auto;padding:10px 12px;background:var(--bg-surface-muted);}
.group-drop{display:flex;align-items:center;gap:8px;width:100%;padding:6px 0;min-height:24px;}
.group-drop small{margin-left:auto;margin-right:12px;color:var(--text-muted);}
.group-drop:hover{background:var(--bg-surface-strong);}
.group-actions{border-bottom:1px solid var(--line-soft);}
.group-desktop{padding:10px;}
.group-folder{margin:5px;display:flex;flex-direction:column;justify-content:space-between;border:1px solid var(--line-soft);border-radius:8px;padding:10px;min-width:0;}
.group-folder:hover{background:var(--bg-surface-muted);}
.folder-open{display:flex;flex-direction:column;align-items:center;gap:8px;width:100%;border:0;background:none;color:inherit;cursor:pointer;padding:8px 0;}
.folder-open .el-icon{color:var(--text-muted);}
.folder-open strong{max-width:100%;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;}
.folder-open small{font-size:12px;color:var(--text-muted);}
.folder-actions{display:flex;justify-content:center;}
.group-members{display:flex;flex-direction:column;min-height:0;flex:1;}
.member-list{overflow:auto;padding:0 14px;}
.member-note{padding:0 14px;}
.member-row .file-link{flex:1;min-width:0;}
.properties{flex:1;min-height:0;overflow:auto;padding:14px 18px;}
.properties-heading{display:flex;align-items:center;justify-content:space-between;}
.properties h3{font-size:14px;margin:0 0 12px;}
.properties :deep(.el-select){width:100%;}
.properties>.el-input,.properties>.el-select{margin-bottom:10px;}
.resolved-title{font-size:12px;background:var(--bg-surface-muted);padding:10px;border-radius:6px;}
.direct-target{overflow-wrap:anywhere;}
.group-dialog-form{max-height:65dvh;overflow:auto;padding:0 4px;}
.group-dialog-form>.el-alert{margin:12px 0;}
.member-preview{border-top:1px solid var(--line-soft);margin-top:18px;}
.member-preview h4{font-size:12px;color:var(--text-muted);}
.member-row{box-sizing:border-box;display:flex;justify-content:space-between;gap:8px;align-items:center;width:100%;border:0;border-bottom:1px solid var(--line-soft);background:var(--bg-surface);padding:9px 0;text-align:left;cursor:pointer;color:inherit;}
.member-row span,.member-row small{overflow:hidden;text-overflow:ellipsis;white-space:nowrap;max-width:50%;}
.member-row small{color:var(--text-muted);}
.context-menu{position:fixed;max-height:min(315px,100dvh);overflow-y:auto;z-index:2500;width:205px;padding:6px;background:var(--bg-surface);border:1px solid var(--line-soft);border-radius:8px;box-shadow:none;}
.context-menu button{display:block;width:100%;background:none;border:0;padding:9px 12px;text-align:left;cursor:pointer;color:inherit;}
.context-menu button:hover{background:var(--bg-surface-strong);}
.context-menu button:disabled{color:var(--text-muted);}
.workspace-waiting{flex:1;display:flex;flex-direction:column;align-items:center;justify-content:center;gap:12px;}
.workspace-waiting h2{font-size:18px;}
.extract-progress{width:min(460px,90%);display:grid;gap:12px;}
.extract-stat{display:flex;flex-wrap:wrap;justify-content:space-between;gap:8px;font-size:13px;font-variant-numeric:tabular-nums;color:var(--el-text-color-regular);}
.extract-progress .el-button{justify-self:center;margin-top:8px;}
.retry-form{display:flex;gap:10px;max-width:650px;}
.error-text{color:var(--danger-600);font-size:12px;}
.reextract{margin-top:24px;color:var(--text-muted);font-size:12px;}
.reextract .el-input{margin:12px 0;}

@media(max-width:1000px){.archive-workspace{padding:10px;overflow:auto;height:auto;min-height:100dvh;}
.workspace-header{align-items:flex-start;flex-direction:column;}
.workspace-columns{grid-template-columns:1fr;flex:none;}
.files-pane{height:65vh;min-height:420px;}
.groups-pane{height:70vh;min-height:520px;}

.directory-tree{width:130px;}
.group-tree{max-height:260px;}
.retry-form{flex-direction:column;}
;}


.archive-desk { padding:8px 14px; background:var(--bg-surface-muted); color:var(--text-muted); font-size:var(--text-small); border-radius:var(--radius-sm); }
.archive-desk strong { color:var(--text-primary); }
.files-pane .selection-toolbar { background:var(--selection-bg); flex-wrap:wrap; }
@media(max-width:48rem) { .archive-desk { gap:4px; } }
</style>
