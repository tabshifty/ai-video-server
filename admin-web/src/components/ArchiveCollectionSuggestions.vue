<script setup lang="ts">
import { computed, h, onMounted, onUnmounted, ref, reactive, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { MagicStick } from '@element-plus/icons-vue'
import { getAdminCollections, getAdminImageCollections, getAdminVideoTags, getAdminPopularVideoTags, previewAdminArchiveOrganization } from '../api/admin'
import { sameOrganizationSnapshot } from '../views/archiveWorkspace.helpers'
import { collectionKey, collectionRow, selectedAdditions } from './archiveCollections'

const props = defineProps<{
  batchId: string, plan: any, groups: Map<string, any>, defaults: any, mergeIds: string[], applying: boolean
}>()
const emit = defineEmits<{ back: [], stale: [], apply: [changes: any[]] }>()
const kinds = ['video', 'image'] as const
const labels = { video: '视频', image: '图片' }
const catalog = reactive(new Map<string, any>())
const assigned = new Set<string>()
for (const group of props.groups.values()) {
  for (const kind of kinds) {
    const key = kind + '_collection_ids'
    for (const id of group.config[key] || []) if (!(props.defaults[key] || []).includes(id)) assigned.add(id)
  }
}
const names = reactive(new Map<string, string>())
const rows = ref<any[]>([])
const loading = ref(true), optimizing = ref(false), message = ref(''), error = ref('')
const page = ref(1), list = ref<HTMLElement>(), tagOptions = ref<string[]>([])
const pageSize = 6
const progress = ref('')
const visible = computed(() => rows.value.slice((page.value - 1) * pageSize, page.value * pageSize))
const selection = computed(() => selectedAdditions(rows.value, catalog, props.defaults))
const skipped = computed(() => props.groups.size - props.plan.items.filter((i: any) => props.mergeIds.includes(i.id) && i.action === 'merge').reduce((sum: number, i: any) => sum + i.groups.length - 1, 0) - rows.value.length)
const canAdd = (row: any) => !!(row.video.trim() || row.image.trim() || row.tags.length)
const allChecked = computed(() => visible.value.some(canAdd) && visible.value.every(r => r.selected || !canAdd(r)))
const messages: Record<string,string> = {
  busy: '千问正在处理其他批次，保留当前建议。',
  unavailable: '千问未返回可用结果，保留当前建议。',
  disabled: '本地模型未启用，使用目录和已有标签匹配。',
  limit: '本页文字过长，使用目录和已有标签匹配。',
  partial: '部分建议无法从目录和文件名中核实，已保留原建议。'
}
let request: AbortController | undefined, tagQuery = 0
onUnmounted(() => request?.abort())
watch(page, () => list.value?.scrollTo(0, 0))
function indexOptions(options: any[] = []) {
  for (const o of options) {
    names.set(o.id, o.name)
    catalog.set(collectionKey(o.kind, o.name), { ...o, assigned: assigned.has(o.id) })
  }
}
function displayIDs(ids: string[] = []) { return ids.map(id => names.get(id) || id).join('、') }
function action(kind: string, value: string) {
  if (!value.trim()) return '不追加'
  const existing = catalog.get(collectionKey(kind, value))
  return !existing ? '拟新建' : existing.assigned ? '已分配' : existing.active ? '复用' : '已停用'
}
async function search(kind: string, q: string, done: (items: any[]) => void) {
  try {
    const result = await (kind === 'video' ? getAdminCollections : getAdminImageCollections)({ q, page: 1, page_size: 15 })
    const options = (result.items || []).map((o: any) => ({ ...o, kind, value: o.name }))
    indexOptions(options)
    done(options.filter((o: any) => o.active && !assigned.has(o.id) && !(props.defaults[kind + '_collection_ids'] || []).includes(o.id)))
  } catch { done([]); ElMessage.warning('搜索合集失败，保存时将再次校验同名合集') }
}
async function searchTags(q = '') {
  const n = ++tagQuery
  try {
    const result = await (q ? getAdminVideoTags({ q, limit: 20 }) : getAdminPopularVideoTags({ limit: 12 }))
    if (n === tagQuery) tagOptions.value = result.items.map((v: any) => v.tag)
  } catch { if (n === tagQuery) ElMessage.warning('暂时无法搜索已有标签') }
}
async function preview(ids: string[] = []) {
  const controller = new AbortController()
  request = controller
  const result = await previewAdminArchiveOrganization(props.batchId, props.plan.version, controller.signal, {
    collections: true, merge_ids: props.mergeIds, suggest_ids: ids,
    cursor: { revision: props.plan.revision, attempt: props.plan.attempt }
  })
  if (controller.signal.aborted) return
  if (!sameOrganizationSnapshot(result, props.plan)) { emit('stale'); return }
  indexOptions(result.catalog)
  return result
}
function onFailure(e: any) {
  if (request?.signal.aborted) return
  if (e.code === 409) emit('stale')
  else error.value = e.message || '读取建议失败，请重试'
}
async function optimize(all = false) {
  const eligible = (r: any) => !r.edited && !r.selected && !r.modeled
  const candidates = (all ? rows.value : visible.value).filter(eligible)
  if (!candidates.length) { message.value = '分组已分析、勾选或手动调整，无需重新分析。'; return }
  optimizing.value = true
  error.value = message.value = ''
  try {
    for (let start = 0; start < candidates.length; start += pageSize) {
      const batch = candidates.slice(start, start + pageSize).filter(eligible)
      if (!batch.length) continue
      progress.value = all ? '第 ' + (start + 1) + ' 至 ' + Math.min(start + pageSize, candidates.length) + ' 组，共 ' + candidates.length + ' 组' : '本页目录和文件名'
      const result = await preview(batch.map(row => row.id))
      if (!result) return
      for (const t of result.targets || []) {
        const row = batch.find(r => r.id === t.id)
        // 分析期间允许编辑，迟到的模型回复不能覆盖用户的选择。
        if (t.modeled && row && eligible(row)) Object.assign(row, collectionRow(t, props.groups.get(t.id).config, props.defaults, catalog))
      }
      if (result.model_status !== 'used') {
        message.value = messages[result.model_status]
        if (result.model_status !== 'partial') return
      }
    }
    if (all && !message.value) message.value = '已完成其余分组的分析，请逐页核对并勾选。'
  } catch (e) { onFailure(e) }
  finally { optimizing.value = false }
}
async function load() {
  loading.value = true
  try {
    const result = await preview()
    if (!result) return
    rows.value = (result.targets || []).map((t: any) => collectionRow(t, props.groups.get(t.id).config, props.defaults, catalog))
    if (rows.value.length && props.plan.model_status !== 'disabled') void optimize()
  } catch (e) { onFailure(e) }
  finally { loading.value = false }
}
onMounted(() => { void load(); void searchTags() })
function edit(row: any) {
  row.edited = true
  row.selected = canAdd(row)
}
function togglePage(check: boolean) {
  for (const row of visible.value) row.selected = check && canAdd(row)
}
async function apply() {
  const s = selection.value
  if (!s.changes.length || s.error || props.applying || optimizing.value) return
  const detail = [
    h('p', '合并 ' + props.mergeIds.length + ' 项，配置 ' + s.changes.length + ' 组，复用 ' + s.reused + ' 个合集。'),
    ...(s.created.length ? [
      h('p', '将立即创建以下 ' + s.created.length + ' 个正式合集，撤销整理后仍会保留。'),
      h('ul', { style: 'max-height:32vh;overflow:auto;overflow-wrap:anywhere;padding-left:20px' }, s.created.map((label: string) => h('li', label)))
    ] : []),
    h('p', '只更新分组草稿，不执行入库。')
  ]
  try {
    await ElMessageBox.confirm(h('div', detail), '确认分组配置', {
      confirmButtonText: s.created.length ? '创建并保存草稿' : '保存草稿', cancelButtonText: '返回核对'
    })
  } catch { return }
  emit('apply', s.changes)
}
</script>

<template>
  <div class="config-preview">
    <div v-if="loading" class="empty" role="status">正在核对分组、共用合集和同名合集…</div>
    <template v-else>
      <div class="shared">
        <strong>ZIP 共用合集</strong>
        <span v-for="kind in kinds" :key="kind">{{ labels[kind] }} · {{ displayIDs(defaults[kind + '_collection_ids']) || '未设置' }}</span>
      </div>
      <div class="hint">勾选的组保留原配置和共用合集。入库时共用与专属各自配对，不交叉关联。{{ skipped ? '已跳过 ' + skipped + ' 个空组或含排除、非待入库成员的组。' : '' }}</div>
      <div v-if="rows.length" class="toolbar">
        <el-checkbox :model-value="allChecked" :disabled="applying || optimizing" @change="togglePage(Boolean($event))">选择本页</el-checkbox>
        <span v-if="optimizing" role="status">千问正在核对{{ progress }}…</span>
        <el-button v-if="optimizing" text @click="request?.abort()">停止分析</el-button>
        <div v-else-if="plan.model_status !== 'disabled'">
          <el-button :icon="MagicStick" :disabled="applying" @click="optimize()">千问优化本页</el-button>
          <el-button v-if="rows.length > pageSize" :disabled="applying" @click="optimize(true)">分析剩余分组</el-button>
        </div>
      </div>
      <p v-if="error || message" class="notice">{{ error || message }}</p>
      <div v-if="!rows.length && !error" class="empty">暂无可配置的待入库分组</div>
      <div v-else ref="list" class="list" :inert="applying">
        <article v-for="row in visible" :key="row.id" :class="{ checked: row.selected }">
          <div class="head">
            <el-checkbox v-model="row.selected" :aria-label="'配置' + row.name" :disabled="!canAdd(row)" />
            <strong>{{ row.name }}</strong>
            <span v-if="row.modeled" class="model">千问建议</span>
            <span>{{ row.videos }} 视频 · {{ row.images }} 图片</span>
          </div>
          <details>
            <summary>归属文件夹 · {{ row.owner }}</summary>
            <div v-for="path in row.folders" :key="path">{{ path }}</div>
            <div v-if="row.video_examples?.length">视频名 · {{ row.video_examples.join('、') }}</div>
            <div v-if="row.image_examples?.length">图片名 · {{ row.image_examples.join('、') }}</div>
          </details>
          <div class="fields">
            <template v-for="kind in kinds" :key="kind">
              <div v-if="row[kind + 's']">
                <div class="label"><span>{{ labels[kind] }}合集</span><span>{{ action(kind, row[kind]) }}</span></div>
                <el-autocomplete v-model="row[kind]" clearable :maxlength="120" :aria-label="row.name + labels[kind] + '合集'"
                  :fetch-suggestions="(q: string, cb: any) => search(kind, q, cb)" placeholder="搜索或填写新名称"
                  @input="edit(row)" @select="edit(row)" @clear="edit(row)" />
                <small v-if="row.kept[kind].length">已保留 · {{ displayIDs(row.kept[kind]) }}</small>
              </div>
            </template>
          </div>
          <div v-if="row.videos" class="tags">
            <div class="label">追加已有标签<span v-if="row.kept.tags.length">已保留 · {{ row.kept.tags.join('、') }}</span></div>
            <el-select v-model="row.tags" multiple filterable remote clearable :remote-method="searchTags"
              :aria-label="row.name + '已有标签'" placeholder="搜索已有标签，不创建新标签" @change="edit(row)">
              <el-option v-for="tag in [...new Set([...row.tags, ...tagOptions])]" :key="tag" :value="tag" :label="tag" :disabled="row.kept.tags.includes(tag)" />
            </el-select>
          </div>
        </article>
      </div>
      <el-pagination v-if="rows.length > pageSize" v-model:current-page="page" :page-size="pageSize" :total="rows.length" :pager-count="5"
        :disabled="applying || optimizing" layout="prev, pager, next" @current-change="message = ''" />
    </template>
    <p v-if="selection.error" class="notice">{{ selection.error }}</p>
    <div class="footer">
      <span>合并 {{ mergeIds.length }} 项 · 配置 {{ selection.changes.length }}/{{ rows.length }} 组 · 复用 {{ selection.reused }} · 新建 {{ selection.created.length }}</span>
      <div><el-button :disabled="applying" @click="emit('back')">上一步</el-button>
        <el-button type="primary" :disabled="!!selection.error || !selection.changes.length || optimizing" :loading="applying" @click="apply">确认配置</el-button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.config-preview{display:flex;flex-direction:column;gap:10px;max-height:min(76dvh,760px);font-size:13px;color:var(--text-primary);overflow-wrap:anywhere}
.shared,.toolbar,.footer,.head,.label{display:flex;align-items:center;gap:8px;flex-wrap:wrap}
.shared{background:var(--el-fill-color-light);border-radius:8px;padding:10px 12px;max-height:12vh;overflow:auto}
.shared span+span{margin-left:8px}
.hint,details,.label,.head>span,small,.footer>span{color:var(--text-muted);line-height:1.55}
.toolbar,.footer,.label{justify-content:space-between}
.toolbar .el-checkbox,.head .el-checkbox{margin:0;height:24px}
.list{overflow:auto;min-height:0;overscroll-behavior:contain;padding-right:4px}
article{padding:14px;border:1px solid var(--line-soft);border-radius:10px}
article+article{margin-top:10px}
.checked{border-color:var(--el-color-primary);background:var(--el-color-primary-light-9)}
.head strong{font-size:15px;flex:1}
.head .model,.label span:last-child{color:var(--el-color-primary)}
summary{cursor:pointer;width:fit-content}
details{margin:4px 0 0}
.fields{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:12px}
.fields :deep(.el-autocomplete){width:100%}
.label{margin:10px 0 4px}
.notice{margin:0;color:var(--el-color-warning-dark-2)}
.footer{border-top:1px solid var(--line-soft);padding-top:12px}
.footer>div{margin-left:auto}
.empty{text-align:center;padding:24px}
@media(max-width:540px){.fields{grid-template-columns:1fr;gap:0}.config-preview{gap:6px;max-height:73dvh}.shared{padding:6px}.head strong{min-width:110px}article{padding:10px}.hint{font-size:12px}}
</style>
