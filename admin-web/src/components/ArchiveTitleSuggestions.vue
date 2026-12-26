<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { previewAdminArchiveOrganization } from '../api/admin'
import { sameOrganizationSnapshot } from '../views/archiveWorkspace.helpers'
import { applyTitleAdvice, previewTitle, titleChanges, titleReview } from './archiveTitles'

const props = defineProps<{ batchId: string, data: any, scope: string, applying: boolean }>()
const emit = defineEmits<{ close: [], stale: [], apply: [changes: any[]] }>()
const { rows: proposed, manual, skipped } = titleReview(props.data, props.scope)
const rows = ref<any[]>(proposed)
const page = ref(1), filter = ref('all'), list = ref<HTMLElement>()
const pageSize = 12
const labels: Record<string, string> = { uniform: '统一标题', filename: '按文件名', review: '待核对' }
const answer = computed(() => titleChanges(rows.value))
const tabs = computed(() => [
  { id: 'all', label: '全部', count: rows.value.length },
  ...Object.entries(labels).map(([id, label]) => ({ id, label, count: rows.value.filter(r => r.suggestion === id).length }))
])
const filtered = computed(() => filter.value === 'all' ? rows.value : rows.value.filter(r => r.suggestion === filter.value))
const visible = computed(() => filtered.value.slice((page.value - 1) * pageSize, page.value * pageSize))
const eligible = (row: any) => row.suggestion === 'review' && !row.modeled && !row.edited
const reviewCount = computed(() => rows.value.filter(eligible).length)
const reviewing = ref(false), notice = ref(''), progress = ref('')
const messages: Record<string, string> = {
  busy: '千问正在处理其他任务，未复核项保留原设置。',
  disabled: '未启用本机千问，可以手动选择标题模式。',
  unavailable: '千问未返回有效结果，未复核项保留原设置。'
}
let request: AbortController | undefined
onUnmounted(() => request?.abort())
watch(filter, () => { page.value = 1 })
watch([filter, page], () => list.value?.scrollTo(0, 0))

async function review() {
  const pending = rows.value.filter(eligible)
  const controller = new AbortController()
  request = controller
  reviewing.value = true
  notice.value = ''
  filter.value = 'all'
  page.value = 1
  try {
    for (let i = 0; i < pending.length; i += pageSize) {
      const part = pending.slice(i, i + pageSize).filter(eligible)
      if (!part.length) continue
      progress.value = '正在复核第 ' + (i + 1) + ' 至 ' + Math.min(i + pageSize, pending.length) + ' 项，共 ' + pending.length + ' 项'
      const { version, revision, attempt } = props.data
      const result = await previewAdminArchiveOrganization(props.batchId, version, controller.signal, {
        title_file_ids: part.map(row => row.id), cursor: { revision, attempt }
      })
      if (controller.signal.aborted) return
      if (!sameOrganizationSnapshot(result, props.data)) { emit('stale'); return }
      if (result.model_status !== 'used' || !result.title_modes) {
        notice.value = messages[result.model_status] || messages.unavailable
        return
      }
      applyTitleAdvice(part, result.title_modes)
    }
    notice.value = '复核完成。请核对千问建议，仍待核对的文件默认保持原样。'
  } catch (err: any) {
    if (controller.signal.aborted) return
    if (err.code === 409) emit('stale')
    else notice.value = err.message || messages.unavailable
  } finally {
    reviewing.value = false
    if (controller.signal.aborted) notice.value = '已停止复核，保留已完成的建议。'
  }
}
function setChoices(keep: boolean) {
  for (const row of filtered.value) {
    row.choice = keep || row.suggestion === 'review' ? 'keep' : row.suggestion
    row.edited = keep
  }
}
function close() {
  if (!props.applying) emit('close')
}
</script>

<template>
  <el-dialog :model-value="true" :title="scope ? '本组智能标题' : '智能标题 · 全部分组'" width="min(900px, 95vw)"
    align-center append-to-body :show-close="!applying" :close-on-click-modal="false" :before-close="close">
    <div class="title-review" :inert="applying">
      <div class="hint">按虚拟文件名和同组命名规律推荐。已保留 {{ manual }} 个单独设置标题的文件，另跳过 {{ skipped }} 个未分组、已排除或不可编辑的文件。</div>
      <template v-if="rows.length">
        <div class="actions">
          <nav aria-label="按标题建议筛选">
            <button v-for="tab in tabs" :key="tab.id" :aria-pressed="filter === tab.id" :disabled="reviewing"
              @click="filter = tab.id">{{ tab.label }} {{ tab.count }}</button>
          </nav>
          <el-button v-if="!reviewing && reviewCount" plain type="primary" size="small" @click="review">千问复核待定项（{{ reviewCount }}）</el-button>
          <el-button v-else-if="reviewing" size="small" @click="request?.abort()">停止复核</el-button>
        </div>
        <div v-if="notice || reviewing" class="hint" role="status">{{ reviewing ? progress : notice }}</div>
        <div class="actions">
          <span class="hint">待核对项默认保持原样。修改统一标题仅影响本组选择该模式的文件。</span>
          <div v-if="filtered.length">
            <el-button text size="small" @click="setChoices(true)">筛选结果全部保留原样</el-button>
            <el-button text size="small" @click="setChoices(false)">恢复推荐</el-button>
          </div>
        </div>
        <div ref="list" class="list">
          <template v-for="(row, index) in visible" :key="row.id">
            <div v-if="!index || row.group.id !== visible[index - 1].group.id" class="group">
              <strong>{{ row.group.name }}</strong>
              <label>统一标题
                <el-input v-model="row.group.uniform" :aria-label="row.group.name + '的统一标题'" maxlength="200"
                  placeholder="填写本组统一标题" size="small" />
              </label>
            </div>
            <article>
              <div class="source">
                <strong>{{ row.name }}</strong>
                <small>{{ row.kind === 'image' ? '图片' : '视频' }} · {{ row.modeled ? '千问建议' : '规则建议' }}{{ labels[row.suggestion] }} · {{ row.reason }}</small>
              </div>
              <el-radio-group v-model="row.choice" size="small" :aria-label="row.name + '标题处理方式'" @change="row.edited = true">
                <el-radio-button value="uniform">统一标题</el-radio-button>
                <el-radio-button value="filename" :disabled="!row.fromName">按文件名</el-radio-button>
                <el-radio-button value="keep">保持原样</el-radio-button>
              </el-radio-group>
              <div class="preview">
                <small>当前 · {{ row.current || '空' }}</small>
                <strong :class="{ changed: previewTitle(row) !== row.current }">{{ previewTitle(row) || '（标题为空）' }}</strong>
              </div>
            </article>
          </template>
          <p v-if="!visible.length" class="empty">没有符合此建议的文件</p>
        </div>
        <el-pagination v-if="filtered.length > pageSize" v-model:current-page="page" :page-size="pageSize"
          :total="filtered.length" :pager-count="5" layout="prev, pager, next" />
        <div v-if="answer.error" class="error" role="alert">{{ answer.error }}</div>
      </template>
      <div v-else class="empty">暂无可推荐标题的分组文件</div>
    </div>
    <template #footer>
      <div class="actions">
        <span class="hint">所有页共 {{ answer.changes.length }} 项变更，只保存草稿，不改文件名或执行入库。</span>
        <div>
          <el-button :disabled="applying" @click="close">取消</el-button>
          <el-button type="primary" :loading="applying" :disabled="reviewing || !!answer.error || !answer.changes.length"
            @click="emit('apply', answer.changes)">保存标题草稿</el-button>
        </div>
      </div>
    </template>
  </el-dialog>
</template>

<style scoped>
.title-review{display:flex;flex-direction:column;gap:10px;max-height:min(72dvh,750px);font-size:13px;overflow-wrap:anywhere;color:var(--text-primary)}
.hint,small{font-size:12px;color:var(--text-muted);line-height:1.55}
.actions,.group,nav,.group label{display:flex;align-items:center;gap:6px;flex-wrap:wrap}
.actions,.group{justify-content:space-between}
.actions .el-button+.el-button{margin-left:4px}
nav button{color:var(--text-muted);font:inherit;background:none;border:0;padding:6px 9px;cursor:pointer;border-radius:6px}
nav button[aria-pressed=true],nav button:hover{color:var(--el-color-primary);background:var(--el-color-primary-light-9)}
.list{overflow:auto;overscroll-behavior:contain;min-height:0}
.group{padding:9px 12px;background:var(--el-fill-color-light);border-radius:8px}
.group label{flex:0 1 360px}
.group .el-input{flex:1}
article{display:grid;grid-template-columns:minmax(0,1.3fr) auto minmax(0,1fr);gap:14px;align-items:center;border-bottom:1px solid var(--line-soft);padding:12px}
.source,.preview{display:grid;gap:4px}
.changed{color:var(--el-color-primary)}
.error{color:var(--el-color-danger)}
.empty{text-align:center;padding:20px;color:var(--text-muted)}
@media(max-width:700px){article{grid-template-columns:1fr;gap:6px;padding:8px}.title-review{gap:6px;max-height:66dvh}.preview{display:flex;flex-wrap:wrap;gap:8px}.group{padding:6px}.actions{gap:4px}nav{gap:0}nav button{padding:4px 6px}}
</style>
