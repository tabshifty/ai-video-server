<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { Download, Folder, Link, Refresh } from '@element-plus/icons-vue'
import CloudFolderPicker from '../components/CloudFolderPicker.vue'
import CloudPathNav from '../components/CloudPathNav.vue'
import CloudPathText from '../components/CloudPathText.vue'
import { parseMagnets } from '../components/magnetBatch'
import { tvImports, tvImportLabel, tvImportPending } from '../api/tvImport'

type Target = { id: string, account: string, path: string }
type Item = { id: string, name: string, size: number, folder: boolean }
type Job = { id: string, task_id?: number, name: string, state: string, note: string, path: string, reused: boolean }
const props = defineProps<{ batchId: string }>()
const emit = defineEmits<{ changed: [] }>()
const jobs = ref<Job[]>([])
const progressError = ref('')
const details = ref(false)
const busy = ref(false)
const mode = ref<'share' | 'magnet'>('share')
const visible = ref(false)
const target = ref<Target>()
const link = ref('')
const pin = ref('')
const text = ref('')
const error = ref('')
const entries = ref<Item[]>([])
const selected = ref<Item>()
const stack = ref<Item[]>([])
const page = ref(1)
const total = ref(0)
const loaded = ref(false)
const plan = computed(() => parseMagnets(text.value))
const share = computed(() => mode.value === 'share')
const ready = computed(() => target.value && (share.value ? !!selected.value : plan.value.links.length && !plan.value.overflow))
const pending = computed(() => jobs.value.filter(tvImportPending).length)
const failures = computed(() => jobs.value.filter(j => !tvImportPending(j) && j.state !== 'ready').length)
const api = computed(() => tvImports(props.batchId))
let timer: ReturnType<typeof setTimeout>
let version = 0
let generation = 0

function clearList() {
  loaded.value = false
  entries.value = []
  selected.value = undefined
  stack.value = []
  page.value = 1
  total.value = 0
  error.value = ''
}
function clear() {
  target.value = undefined
  link.value = pin.value = text.value = ''
  clearList()
}
function open(kind: 'share' | 'magnet') {
  clear()
  mode.value = kind
  visible.value = true
}

async function refresh(announce = true) {
  clearTimeout(timer)
  const seq = ++version
  if (!props.batchId) return
  try {
    const data = await api.value.list()
    if (seq !== version) return
    const prior = new Map(jobs.value.map(j => [j.id, j.state]))
    jobs.value = data.items || []
    progressError.value = ''
    if (announce && jobs.value.some(j => j.state === 'ready' && prior.get(j.id) !== 'ready')) emit('changed')
  } catch (e) {
    if (seq === version) progressError.value = e instanceof Error ? e.message : '无法读取导入进度'
  } finally {
    if (seq === version && pending.value) timer = setTimeout(refresh, 5000)
  }
}

watch(() => props.batchId, () => {
  generation++
  visible.value = busy.value = details.value = false
  jobs.value = []
  progressError.value = ''
  clear()
  refresh(false)
}, { immediate: true })
onBeforeUnmount(() => {
  generation++
  version++
  clearTimeout(timer)
})

function shareInput(path: Item[], current: number) {
  return { target: target.value, link: link.value.trim(), password: pin.value.trim(), dir: path.at(-1)?.id || '0', page: current }
}
async function browse(path: Item[] = [], current = 1) {
  if (busy.value || !target.value || !link.value.trim()) return
  const seq = generation
  busy.value = true
  error.value = ''
  selected.value = undefined
  try {
    const data = await api.value.browse(shareInput(path, current))
    if (seq !== generation) return
    entries.value = data.items
    total.value = data.total
    page.value = current
    stack.value = path
    loaded.value = true
  } catch (e) {
    if (seq === generation) error.value = e instanceof Error ? e.message : '分享读取失败，请检查链接和提取码'
  } finally {
    if (seq === generation) busy.value = false
  }
}
async function submit() {
  if (busy.value || !ready.value) return
  const seq = generation
  busy.value = true
  error.value = ''
  try {
    if (share.value) {
      await api.value.receive({ ...shareInput(stack.value, page.value), item: selected.value })
      if (seq !== generation) return
      ElMessage.success('已提交转存，将从本人网盘核对实际结果')
    } else {
      const receipt = await api.value.magnets(target.value, plan.value.links)
      if (seq !== generation) return
      const summary = '新增 ' + receipt.submitted + ' 条下载，复用 ' + receipt.reused + ' 条任务'
      if (receipt.rejected.length) {
        text.value = receipt.rejected.map((i: number) => plan.value.links[i - 1]).join('\n')
        error.value = summary + '。已留下未提交的链接，请核对下载任务、账号和链接后重试。'
        return
      }
      ElMessage.success(summary)
    }
    visible.value = false
    clear()
  } catch (e) {
    if (seq === generation) error.value = e instanceof Error && !('isAxiosError' in e) ? e.message : '结果未知，请先关闭并核对进度，勿重复提交'
  } finally {
    if (seq === generation) {
      busy.value = false
      details.value = true
      await refresh()
    }
  }
}
async function retry(job: Job) {
  if (busy.value) return
  const seq = generation
  busy.value = true
  try {
    await api.value.retry(job.id)
  } catch (e) {
    if (seq === generation) ElMessage.warning(e instanceof Error ? e.message : '请刷新后重试')
  } finally {
    if (seq === generation) {
      busy.value = false
      await refresh()
    }
  }
}
</script>

<template>
  <div class="tv-import">
    <div class="actions">
      <el-button :icon="Link" :disabled="busy || !batchId" @click="open('share')">115 分享</el-button>
      <el-button :icon="Download" :disabled="busy || !batchId" @click="open('magnet')">磁力链</el-button>
      <el-button v-if="jobs.length" link :type="failures ? 'warning' : 'primary'" :aria-expanded="details" @click="details = !details">
        {{ details ? '收起' : '导入进度' }} · {{ jobs.length }} 项
        <template v-if="pending"> · 处理中 {{ pending }}</template>
        <template v-if="failures"> · 待处理 {{ failures }}</template>
      </el-button>
      <el-button v-if="jobs.length || progressError" link :icon="Refresh" aria-label="刷新导入进度" @click="refresh()" />
    </div>
    <el-alert v-if="progressError" type="warning" :title="progressError" :closable="false" />
    <div v-if="details && jobs.length" class="jobs">
      <div v-for="job in jobs" :key="job.id" class="task">
        <div class="grow">
          <b>{{ job.task_id ? '磁力 #' + job.task_id : '分享' }}</b>　{{ job.name }}
          <small>{{ job.path || '115 默认目录' }}{{ job.reused ? ' · 沿用原任务的保存和入库方式' : '' }}</small>
          <small v-if="job.note">{{ job.note }}</small>
          <small v-if="job.state === 'download_failed'">请检查 115 登录和云下载配额。{{ job.reused ? '已有任务请在原下载页处理。' : '' }}</small>
        </div>
        <span>{{ tvImportLabel(job) }}</span>
        <el-button v-if="job.state === 'failed' || (job.state === 'download_failed' && !job.reused)" type="primary" link :disabled="busy" @click="retry(job)">
          {{ job.state === 'download_failed' ? '重试下载' : job.task_id ? '重新扫描' : '重新核对' }}
        </el-button>
      </div>
    </div>
    <el-dialog v-model="visible" append-to-body destroy-on-close :title="share ? '从 115 分享转存' : '磁力链下载到 115'" width="min(580px,94vw)" top="6vh"
      class="tv-import-dialog" style="--el-dialog-padding-primary: 0px"
      :show-close="!busy" :close-on-click-modal="false" :close-on-press-escape="!busy" @closed="clear">
      <div class="body" :inert="busy">
        <template v-if="share">
          <el-input v-model="link" autocomplete="off" aria-label="115 分享链接" placeholder="粘贴 115 分享链接，可包含提取码" @input="clearList" />
          <el-input v-model="pin" autocomplete="off" type="password" maxlength="4" aria-label="提取码" placeholder="四位提取码，链接已包含时可留空" @input="clearList" />
        </template>
        <template v-else>
          <el-input v-model="text" type="textarea" :rows="4" aria-label="磁力链" placeholder="粘贴磁力链，自动去重，每次最多 50 条" />
          <small>有效 {{ plan.links.length }} 条 · 重复 {{ plan.duplicates }} 条 · 无效 {{ plan.invalid }} 条</small>
          <el-alert v-if="plan.overflow" type="warning" title="超过 50 条，请分批提交" :closable="false" />
        </template>
        <div class="actions">
          <div class="grow destination">
            <span>保存到</span>
            <CloudPathText v-if="target" :key="target.id" :path="target.path" />
            <span v-else>未选择</span>
          </div>
          <CloudFolderPicker @select="target = $event; clearList()" />
          <el-button v-if="share" :disabled="!target || !link.trim()" @click="browse()">读取分享</el-button>
        </div>
        <template v-if="share">
          <CloudPathNav v-if="stack.length" :crumbs="[{ id: '0', name: '分享根目录' }, ...stack]"
            @navigate="i => browse(stack.slice(0, i))" />
          <div v-if="loaded" class="entries">
            <div v-for="row in entries" :key="row.id" class="task">
              <el-radio :model-value="selected?.id" :value="row.id" class="grow" @change="selected = row">
                <el-icon v-if="row.folder"><Folder /></el-icon> {{ row.name }}
              </el-radio>
              <el-button v-if="row.folder" link type="primary" @click="browse([...stack, row])">进入</el-button>
            </div>
            <small v-if="!entries.length">该目录没有文件</small>
          </div>
          <el-pagination v-if="total > 50" size="small" :pager-count="5" :current-page="page" layout="prev, pager, next" :page-size="50" :total="total" @current-change="browse(stack, $event)" />
          <span v-if="selected">将转存{{ selected.folder ? '整个目录' : '文件' }}「{{ selected.name }}」</span>
        </template>
        <small>{{ share ? '确认后在所选目录下新建独立文件夹并转存，已手动转存的文件可直接从网盘补选。' : '确认后会占用 115 云下载配额，已有任务保留原保存目录和入库方式。' }}取消配集不会删除云端文件。</small>
        <el-alert v-if="error" type="warning" :title="error" :closable="false" />
      </div>
      <template #footer>
        <el-button :disabled="busy" @click="visible = false">取消</el-button>
        <el-button type="primary" :loading="busy" :disabled="!ready" @click="submit">
          {{ share ? '确认转存' : '确认下载 ' + plan.links.length + ' 条' }}
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.tv-import { min-width: 0 }
:global(.tv-import-dialog.el-dialog) { display: flex; flex-direction: column; max-height: 88dvh; margin-bottom: 6vh }
:global(.tv-import-dialog .el-dialog__body) { overflow-y: auto }
.destination { display: flex; gap: 8px; align-items: baseline }
.destination > span { flex: none }
.body .cloud-path { margin: 0 }
.actions, .task { display: flex; flex-wrap: wrap; gap: 8px; align-items: center }
.grow { flex: 1 1 12rem; min-width: 0; overflow-wrap: anywhere }
.actions .el-button + .el-button { margin-left: 0 }
.jobs, .entries { max-height: 24vh; overflow: auto }
.task { padding-block: 8px; border-bottom: 1px solid var(--line-soft); font-size: 13px }
.task .el-radio { margin-right: 0; height: auto; white-space: normal; line-height: 1.6 }
.body { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--space-3); overflow-wrap: anywhere }
small { display: block; margin-top: 3px; color: var(--text-secondary); line-height: 1.6 }
@media (max-width: 560px) {
  .destination { flex-basis: 100% }
  :global(.tv-import-dialog .el-dialog__body),
  :global(.tv-import-dialog .el-dialog__footer) { padding: 12px }
}
</style>
