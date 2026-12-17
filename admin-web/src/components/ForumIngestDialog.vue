<script setup>
import { computed, onMounted, ref } from 'vue'
import CloudIngestBatchDialog from './CloudIngestBatchDialog.vue'
import { buildEd2kIngestPlan, ED2K_INGEST_UNKNOWN } from '../views/ed2kIngest.helpers'
import {
  FORUM_BATCH_LIMIT, forumCandidates, forumReceipt, selectForumVideos, updateForumSelection
} from '../views/forumIngest.helpers'

const props = defineProps({
  post: { type: Object, required: true },
  statuses: { type: Object, required: true },
  previous: { type: Object, default: () => ({}) }
})
const emit = defineEmits(['close', 'submitted'])
const visible = ref(false)
onMounted(() => { visible.value = true })

// 本次弹窗固定一份状态快照，后台刷新不能覆盖管理员的选择。
const rows = forumCandidates(props.post.ed2k_links, props.statuses, props.previous.done)
const omitted = new Set(props.previous.omitted)
const selected = ref(selectForumVideos(rows, omitted))
const candidates = rows.filter(row => !row.excluded)
// 续选时先显示尚未处理的链接，原帖中的顺序在每组内保持不变。
const displayRows = props.previous.done?.size
  ? [...candidates, ...rows.filter(row => row.excluded)]
  : rows
const videos = candidates.filter(row => row.kind !== ED2K_INGEST_UNKNOWN)
const plan = computed(() => buildEd2kIngestPlan(candidates.filter(row => selected.value.has(row.infoHash))))
const forum = {
  id: props.post.id,
  title: props.post.title,
  statuses: props.statuses,
  preset: props.previous.preset,
  hasCandidates: candidates.length > 0
}

function selectAll() {
  for (const row of videos) updateForumSelection(selected.value, omitted, row.infoHash, true)
}

function clearSelection() {
  for (const hash of [...selected.value]) updateForumSelection(selected.value, omitted, hash, false)
}

function submitted({ result, preset }) {
  const receipt = forumReceipt(result, omitted, props.previous)
  const remaining = videos.filter(r => !receipt.done.has(r.infoHash) && !omitted.has(r.infoHash)).length
  emit('submitted', { ...receipt, remaining, preset })
}
</script>

<template>
  <CloudIngestBatchDialog
    v-model="visible"
    :forum="forum"
    :plan="plan"
    @submitted="submitted"
    @closed="emit('close')"
  >
    <template #selection="{ submitting }">
      <section class="forum-selection" aria-label="选择本帖资源">
        <strong>{{ post.title }}</strong>
        <div v-if="!candidates.length">本帖暂无可入库的视频，排除原因如下。</div>
        <div v-else class="selection-tools">
          <span aria-live="polite">已选 {{ selected.size }} / {{ FORUM_BATCH_LIMIT }} · 本帖 {{ rows.length }} 条</span>
          <el-button size="small" :disabled="submitting || !videos.length" @click="selectAll">
            {{ videos.length > FORUM_BATCH_LIMIT ? '选满本批' : '全选视频' }}
          </el-button>
          <el-button size="small" :disabled="submitting || !selected.size" @click="clearSelection">取消全选</el-button>
        </div>
        <div v-if="previous.remaining">已沿用上一批资料，手动取消的资源需重新勾选。</div>
        <div v-if="videos.length > FORUM_BATCH_LIMIT">每批最多 50 条，提交后可沿用资料继续下一批。</div>
        <div v-if="videos.length !== candidates.length">未知格式需勾选「强制按视频」，下载后仍可能无法入库。</div>
        <div class="selection-rows">
          <label v-for="(row, index) in displayRows" :key="index" :class="{ excluded: row.excluded }">
            <input
              type="checkbox"
              :checked="!row.excluded && selected.has(row.infoHash)"
              :disabled="submitting || !!row.excluded || (selected.size >= FORUM_BATCH_LIMIT && !selected.has(row.infoHash))"
              @change="updateForumSelection(selected, omitted, row.infoHash, $event.target.checked)"
            />
            <span>{{ row.label }}</span>
            <span v-if="row.excluded">{{ row.excluded }}</span>
            <span v-else-if="row.kind === ED2K_INGEST_UNKNOWN" class="force-label">强制按视频</span>
          </label>
        </div>
      </section>
    </template>
  </CloudIngestBatchDialog>
</template>

<style scoped>
.forum-selection {
  display: grid;
  gap: 8px;
  min-width: 0;
  overflow-wrap: anywhere;
  color: var(--text-secondary);
  font-size: 13px;
}
.forum-selection strong { font-size: 15px; color: var(--text-primary); }
.selection-tools { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.selection-tools span { margin-right: auto; font-variant-numeric: tabular-nums; }
.selection-tools .el-button { margin-left: 0; }
.selection-rows {
  border: 1px solid var(--line-strong);
  border-radius: 8px;
  max-height: min(30vh, 260px);
  overflow: auto;
  overscroll-behavior: contain;
}
.selection-rows label {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) fit-content(42%);
  align-items: center;
  gap: 10px;
  padding: 8px 12px;
  min-height: 36px;
  cursor: pointer;
}
.selection-rows label + label { border-top: 1px solid var(--line-soft); }
.selection-rows label:hover, .selection-rows label:focus-within { background: var(--bg-surface-muted); }
.selection-rows input { width: 16px; height: 16px; accent-color: var(--primary-text); margin: 0; }
.selection-rows label:has(:disabled) { cursor: default; }
.excluded { color: var(--text-muted); }
.force-label { color: var(--primary-text); }
@media (max-width: 768px) {
  .selection-rows label { min-height: 44px; }
}
</style>
