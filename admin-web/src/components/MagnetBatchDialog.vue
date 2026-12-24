<script setup>
import { computed, onBeforeUnmount, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import request from '../api/request'
import { retryCloudDownload } from '../api/admin'
import { magnetModes, memberStatus, suggestedFiles } from './magnetBatch'

const emit = defineEmits(['changed'])
const visible = ref(false)
const busy = ref(false)
const working = ref(false)
const batch = ref(null)
const members = ref([])
const filter = ref('全部')
const selected = ref(new Set())
const expanded = ref(new Set())
let selectionEdited = false
const error = ref('')
const progress = ref('')
const failures = ref([])
const labels = ['全部', '下载中', '扫描中', '待关联', '已关联', '失败', '无视频']
const count = label => members.value.filter(m => label === '全部' || memberStatus(m) === label).length
const rows = computed(() => members.value.filter(m => filter.value === '全部' || memberStatus(m) === filter.value))
const failed = computed(() => members.value.filter(m => memberStatus(m) === '失败'))
const preset = computed(() => {
  const b = batch.value
  if (!b) return ''
  const type = b.video_type === 'av' ? 'AV · ' + ({ western: '欧美', fc2: 'FC2' }[b.site_category] || '日本') : '电影'
  const scrape = b.video_type === 'av' ? b.av_scrape : !b.skip_movie_scrape
  return [magnetModes[b.magnet_mode], type, scrape ? '自动刮削' : '不刮削', ...(b.actor_names || []), ...(b.tags || [])].join(' · ')
})

let batchId
let timer
let sequence = 0
function stop() {
  clearTimeout(timer)
  sequence++
}
onBeforeUnmount(stop)

function open(id) {
  stop()
  batchId = id
  visible.value = true
  batch.value = null
  members.value = []
  filter.value = '全部'
  failures.value = []
  selected.value = new Set()
  expanded.value = new Set()
  selectionEdited = false
  refresh()
}
defineExpose({ open })

async function refresh() {
  stop()
  const seq = sequence
  busy.value = true
  error.value = ''
  try {
    const data = await request.get('/admin/cloud-drive/magnet-batches/' + batchId)
    if (seq !== sequence) return
    const available = new Set(data.members.flatMap(m => m.files.filter(f => !f.linked).map(f => f.id)))
    selected.value = new Set([...selected.value].filter(id => available.has(id)))
    if (!selectionEdited) selected.value = new Set(suggestedFiles(data.members).map(f => f.id))
    members.value = data.members
    batch.value = data.batch
    if (count('下载中') || count('扫描中')) timer = setTimeout(refresh, 5000)
  } catch (e) {
    if (seq === sequence) error.value = e.message
  } finally {
    if (seq === sequence) busy.value = false
  }
}

function toggle(id, checked) {
  selectionEdited = true
  if (checked) selected.value.add(id)
  else selected.value.delete(id)
}

function selectFiles(files) {
  selectionEdited = true
  selected.value = new Set(files.map(f => f.id))
}

async function execute(items, retry) {
  if (working.value || busy.value || !items.length) return
  working.value = true
  stop()
  try {
    const message = retry ? '将重试 ' + items.length + ' 个失败任务。扫描失败只会重新扫描，下载失败重试可能消耗 115 配额。'
      : '将按本批预设关联 ' + items.length + ' 个视频，包含已折叠和其他筛选页中勾选的视频。'
    try {
      await ElMessageBox.confirm(message, retry ? '重试任务' : '确认关联播放', { confirmButtonText: '确认', cancelButtonText: '取消' })
    } catch { return }
    if (!retry) selectionEdited = true
    failures.value = []
    let completed = 0
    for (const [i, item] of items.entries()) {
      progress.value = '正在处理 ' + (i + 1) + ' / ' + items.length
      try {
        if (!retry) {
          await request.post('/admin/cloud-drive/magnet-files/' + item.id + '/import')
          selected.value.delete(item.id)
        } else if (item.status === 'completed') {
          await request.post('/admin/cloud-drive/magnets/' + item.id + '/rescan')
        } else {
          await retryCloudDownload(item.id)
        }
        completed++
      } catch (e) {
        failures.value.push((item.path || item.name || '#' + item.id) + ' · ' + e.message)
      }
    }
    if (completed) ElMessage.success((retry ? '已提交重试 ' : '已处理 ') + completed + ' 项')
    emit('changed')
  } finally {
    working.value = false
    progress.value = ''
    await refresh()
  }
}
function publish() {
  execute(members.value.flatMap(m => m.files.filter(f => !f.linked && selected.value.has(f.id))), false)
}
</script>

<template>
  <el-dialog v-model="visible" title="磁力链批次与选片" width="min(880px, 96vw)" top="5vh" append-to-body destroy-on-close
    :close-on-click-modal="false" :close-on-press-escape="!working" :show-close="!working" @close="stop">
    <div class="batch-body">
      <div class="batch-bar">
        <strong>{{ preset || '正在读取批次' }}</strong>
        <el-button :loading="busy" :disabled="working" @click="refresh">刷新</el-button>
      </div>
      <div v-if="members.length" class="destination">提交目录：{{ members[0].target_path || '115 默认目录' }}</div>
      <div class="filters">
        <el-button v-for="label in labels" :key="label" :type="filter === label ? 'primary' : 'default'" size="small" @click="filter = label">
          {{ label }} {{ count(label) }}
        </el-button>
      </div>
      <el-alert v-if="error" type="warning" :title="error" :closable="false" />
      <div v-if="failures.length" class="failures"><div v-for="(message, i) in failures" :key="i">{{ message }}</div></div>
      <div class="members" v-loading="busy && !batch" :inert="working">
        <section v-for="m in rows" :key="m.id">
          <div class="batch-bar">
            <strong>{{ m.name || '磁力链任务 #' + m.id }}</strong>
            <span>
              {{ memberStatus(m) }}
              <template v-if="memberStatus(m) === '下载中'">{{ Math.round(m.progress) }}%</template>
              <template v-if="m.files.length"> · {{ m.files.filter(f => f.linked).length }}/{{ m.files.length }} 已关联或重复</template>
              <el-button v-if="memberStatus(m) === '失败'" link type="primary" :disabled="busy" @click="execute([m], true)">重试</el-button>
              <el-button v-if="m.state === 'ready' && !m.files.length" link type="primary" :disabled="busy" @click="execute([m], true)">重新扫描</el-button>
            </span>
          </div>
          <p v-if="m.note" class="note">{{ m.note }}</p>
          <div v-for="f in (expanded.has(m.id) ? m.files : m.files.slice(0, 20))" :key="f.id" class="candidate">
            <el-checkbox :model-value="selected.has(f.id)" :disabled="f.linked" :aria-label="f.path" @change="toggle(f.id, $event)" />
            <span>{{ f.path }}</span>
            <small>{{ (f.size / 1048576).toFixed(1) }} MB</small>
            <el-tag v-if="f.linked" type="success" size="small">已关联或重复</el-tag>
            <el-tag v-else-if="f.suspect" type="warning" size="small">疑似附片</el-tag>
          </div>
          <el-button v-if="m.files.length > 20" link type="primary" @click="expanded.has(m.id) ? expanded.delete(m.id) : expanded.add(m.id)">
            {{ expanded.has(m.id) ? '收起' : '展开全部 ' + m.files.length + ' 个视频' }}
          </el-button>
        </section>
        <p v-if="!busy && !rows.length">暂无符合条件的任务</p>
      </div>
      <div class="batch-bar">
        <span>{{ progress || '仅关联勾选的视频，未选文件保留在 115。' }}</span>
        <div>
          <el-button link type="primary" :disabled="working" @click="selectFiles(suggestedFiles(rows))">仅选当前筛选的正片</el-button>
          <el-button link :disabled="working" @click="selectFiles([])">清空选择</el-button>
        </div>
      </div>
    </div>
    <template #footer>
      <div class="filters footer">
        <el-button :disabled="working" @click="visible = false">关闭</el-button>
        <el-button v-if="failed.length" :disabled="busy || working" @click="execute(failed, true)">重试失败项（{{ failed.length }}）</el-button>
        <el-button type="primary" :disabled="busy || working || !selected.size" @click="publish">关联入库（{{ selected.size }}）</el-button>
      </div>
    </template>
  </el-dialog>
</template>

<style scoped>
.batch-body { display: grid; gap: var(--space-3); overflow-wrap: anywhere; }
.batch-bar, .filters, .candidate { display: flex; gap: var(--space-2); align-items: center; flex-wrap: wrap; }
.batch-bar { justify-content: space-between; }
.batch-bar > strong { flex: 1 1 12rem; }
.destination, .batch-bar > span, small { color: var(--text-secondary); }
.filters .el-button { margin: 0; }
.members { max-height: 48vh; min-height: 6rem; overflow: auto; }
section { border-top: 1px solid var(--line-soft); padding-block: var(--space-3); }
.candidate { padding-left: var(--space-2); }
.candidate > span:first-of-type { flex: 1 1 8rem; }
.note, .failures { color: var(--el-color-danger); }
.failures { max-height: 12vh; overflow: auto; }
.footer { justify-content: flex-end; }
</style>
