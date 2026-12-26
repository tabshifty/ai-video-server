<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Loading, MagicStick } from '@element-plus/icons-vue'
import ArchiveCollectionSuggestions from './ArchiveCollectionSuggestions.vue'
import { organizationSelection } from '../views/archiveWorkspace.helpers'

type Action = 'merge' | 'review' | 'keep'
type Suggestion = {
  id: string
  name: string
  groups: string[] | null
  videos: number
  images: number
  similar: number
  action: Action
  reason: string
  advice?: { action: string, why: string }
}
type Group = { name: string, config: { video_collection_ids?: string[], image_collection_ids?: string[] } }
const props = defineProps<{
  batchId: string
  defaults: any
  plan: { items: Suggestion[], model_status: string } | null
  groups: Map<string, Group>
  members: Map<string, string[]>
  applying: boolean
}>()
const emit = defineEmits<{ close: [], stale: [], apply: [ids: string[], changes?: any[]] }>()
const configuring = ref(false)
const checked = ref<string[]>([])
const filter = ref<'all' | Action>('all')
const page = ref(1)
const pageSize = 20
const labels = { merge: '可合并', review: '需复核', keep: '保留' }
const actions = { merge: '合并', review: '复核', keep: '保留' }
const differs = (item: Suggestion) => item.advice && item.advice.action !== actions[item.action]
const modelMessage: Record<string, string> = {
  disabled: '已关闭本地模型，以下为目录规则建议。',
  busy: '本地模型正在处理其他批次，以下为目录规则建议。',
  unavailable: '本地模型未返回有效结果，以下为目录规则建议。',
  limit: '来源超过 12 个，本次仅使用目录规则。',
}
const items = computed(() => props.plan?.items || [])
const tabs = computed(() => {
  const counts = { all: items.value.length, merge: 0, review: 0, keep: 0 }
  for (const item of items.value) counts[item.action]++
  return (['all','merge','review','keep'] as const).map(key => ({
    key, label: key === 'all' ? '全部' : labels[key], count: counts[key]
  }))
})
const filtered = computed(() => filter.value === 'all' ? items.value : items.value.filter(i => i.action === filter.value))
const visible = computed(() => filtered.value.slice((page.value - 1) * pageSize, page.value * pageSize))
const selection = computed(() => organizationSelection(props.plan, checked.value))
const body = ref<HTMLElement>()
watch(filter, () => { page.value = 1 })
watch([page, filter], () => body.value?.scrollTo(0, 0))
function missingTargets(item: Suggestion) {
  if (item.action !== 'merge') return ''
  const config = props.groups.get(item.id)?.config
  const missing = []
  if (item.videos && !config?.video_collection_ids?.length) missing.push('视频合集')
  if (item.images && !config?.image_collection_ids?.length) missing.push('图片合集')
  return missing.length ? '入库前需补选' + missing.join('和') : ''
}
function close() {
  if (!props.applying) emit('close')
}
</script>

<template>
  <el-dialog :model-value="true" :title="configuring ? '智能整理 · 合集与标签' : '智能整理 · 分组建议'" width="min(820px, 95vw)" align-center
    append-to-body :close-on-click-modal="false" :show-close="!applying" :before-close="close">
    <ArchiveCollectionSuggestions v-if="configuring && plan" :batch-id="batchId" :plan="plan" :defaults="defaults" :merge-ids="selection.ids"
      :groups="groups" :applying="applying" @back="configuring = false" @close="close" @stale="emit('stale')" @apply="changes => emit('apply', selection.ids, changes)" />
    <div v-else-if="!plan" class="loading" role="status">
      <el-icon class="is-loading" :size="26"><Loading /></el-icon>
      <strong>正在核对目录和分组</strong>
      <span>仅分析目录摘要，关闭窗口可取消。</span>
    </div>
    <div v-else-if="!items.length" class="loading">没有可整理的视频或图片。</div>
    <div v-else class="preview" :inert="applying">
      <div class="intro">
        <span>勾选需要合并的组，也可直接为现有分组配置合集。</span>
        <span v-if="plan.model_status === 'used'" class="local"><el-icon><MagicStick /></el-icon>本地千问 3.5 · 4B</span>
      </div>
      <p v-if="modelMessage[plan.model_status]" class="notice">{{ modelMessage[plan.model_status] }}</p>
      <nav class="tabs" aria-label="按整理建议筛选">
        <button v-for="tab in tabs" :key="tab.key" type="button" :aria-pressed="filter === tab.key"
          @click="filter = tab.key">{{ tab.label }} {{ tab.count }}</button>
      </nav>
      <div ref="body" class="rows">
        <article v-for="(item, index) in visible" :key="page + '-' + filter + '-' + index" :class="{ chosen: item.action === 'merge' && checked.includes(item.id) }">
          <div class="row-heading">
            <el-checkbox v-if="item.action === 'merge'" v-model="checked" :value="item.id" :aria-label="'合并为' + item.name" />
            <strong>{{ item.action === 'merge' ? '合并为 ' : '' }}{{ item.name }}</strong>
            <span class="status" :class="{ notice: item.action === 'review' }">{{ labels[item.action] }}</span>
          </div>
          <div class="stats">{{ item.videos }} 个视频 · {{ item.images }} 张图片 · {{ item.groups?.length || 0 }} 组{{ item.action === 'merge' ? ' → 1 组' : '' }}</div>
          <p>{{ item.reason }}</p>
          <p v-if="item.advice" :class="differs(item) ? 'notice' : 'opinion'">
            <strong v-if="differs(item)">与规则不一致，请核对。</strong>
            千问建议{{ item.advice.action }} · {{ item.advice.why }}
          </p>
          <p v-if="item.similar" class="notice">{{ item.similar }} 个文件与批次内其他同类文件大小相同，尚未核实内容。</p>
          <p v-if="missingTargets(item)" class="notice">{{ missingTargets(item) }}</p>
          <details v-if="item.groups?.length">
            <summary>查看原分组</summary>
            <ul><li v-for="id in item.groups" :key="id">{{ groups.get(id)?.name }} · {{ members.get(id)?.length || 0 }} 个文件</li></ul>
          </details>
        </article>
        <div v-if="!visible.length" class="loading">暂无此类建议</div>
      </div>
      <el-pagination v-if="filtered.length > pageSize" v-model:current-page="page" layout="prev, pager, next" :pager-count="5" :total="filtered.length" :page-size="pageSize" />
    </div>
    <template v-if="!configuring" #footer>
      <div class="actions">
        <span v-if="selection.ids.length" aria-live="polite">已选 {{ selection.ids.length }} 项，涉及 {{ selection.files }} 个文件，分组从 {{ groups.size }} 个减至 {{ groups.size - selection.reduction }} 个</span>
        <span v-else>下一步由本机千问参考目录与文件名，不执行入库</span>
        <div>
          <el-button :disabled="applying" @click="close">{{ plan ? '关闭' : '取消分析' }}</el-button>
          <el-button v-if="plan && selection.ids.length" :loading="applying" @click="emit('apply', selection.ids)">仅合并到草稿</el-button>
          <el-button v-if="plan && items.length" type="primary" :disabled="applying" @click="configuring = true">下一步，配置合集</el-button>
        </div>
      </div>
    </template>
  </el-dialog>
</template>

<style scoped>
.preview{display:flex;flex-direction:column;gap:12px;max-height: min(62dvh,640px);color:var(--text-primary);}
.intro,.actions,.row-heading,.tabs,.local{display:flex;align-items:center;gap:8px;}
.intro,.actions{justify-content:space-between;flex-wrap:wrap;}
.local,.stats,.opinion,.status,.actions>span{color:var(--text-muted);font-size:13px;}
.local{gap:4px;}
.tabs{gap:4px;flex-wrap:wrap;}
.tabs button{border:0;border-radius:6px;background:none;cursor:pointer;font:inherit;padding:6px 9px;color:var(--text-muted);}
.tabs button[aria-pressed=true],.tabs button:hover{color:var(--el-color-primary);background:var(--el-color-primary-light-9);}
.rows{overflow:auto;overscroll-behavior:contain;min-height:0;padding-right:4px;}
article{border:1px solid var(--line-soft);border-radius:10px;padding:14px;line-height:1.55;overflow-wrap:anywhere;}
article+article{margin-top:10px;}
.chosen{border-color:var(--el-color-primary);background:var(--el-color-primary-light-9);}
.row-heading strong{flex:1;font-size:15px;}
.row-heading .el-checkbox{margin:0;height:24px;}
.stats,p,details{margin:5px 0 0;}
.notice{color:var(--el-color-warning-dark-2);font-size:13px;}
summary{width:fit-content;cursor:pointer;color:var(--el-color-primary);font-size:13px;}
ul{padding-left:20px;margin:4px 0;}
.loading{display:grid;justify-items:center;gap:12px;padding:26px 0;color:var(--text-muted);}
.actions>span{text-align:left;}
.actions>div{display:flex;gap:6px;flex-wrap:wrap;justify-content:flex-end;margin-left:auto;}
.actions .el-button{margin:0;}
@media(max-width:540px){.preview{max-height:55dvh;gap:8px;}.actions>div{margin-left:auto;}.tabs button{font-size:12px;padding:7px 5px;}}
</style>
