<script setup lang="ts">
import { computed, ref, shallowRef } from 'vue'
import { getAdminCollections, getAdminImageCollections } from '../api/admin'
import { collectionMode } from './archiveCollections'

type Option = { id: string, name: string, active: boolean }
type CollectionChoice = { mode: 'existing' | 'create' | 'skip', name: string, existing: Option | null }
const props = defineProps<{
  kind: 'video' | 'image', groupName: string, skipNew: boolean,
  shared: string[], assigned: Set<string>, kept: string
}>()
const pick = defineModel<CollectionChoice>({ required: true })
const emit = defineEmits<{ options: [items: Option[]] }>()
const label = computed(() => props.kind === 'video' ? '视频合集' : '图片合集')
const mode = computed(() => collectionMode(pick.value, props.skipNew))
const items = shallowRef<Option[]>([])
const loading = ref(false), failed = ref(false), more = ref(false)
let serial = 0, page = 0
const query = ref('')
const options = computed(() => {
  const selected = pick.value.existing
  return selected && !query.value && !items.value.some(o => o.id === selected.id) ? [selected, ...items.value] : items.value
})

async function search(q = '', nextPage = 1) {
  const request = ++serial
  query.value = q
  page = nextPage - 1
  loading.value = true
  failed.value = more.value = false
  if (nextPage === 1) items.value = []
  try {
    const list = props.kind === 'video' ? getAdminCollections : getAdminImageCollections
    const result = await list({ q, active: 1, page: nextPage, page_size: 30 })
    if (request !== serial) return
    const found = (result.items || []).map((o: Option) => ({ id: o.id, name: o.name, active: o.active, kind: props.kind }))
    emit('options', found)
    items.value = [...items.value, ...found.filter((o: Option) => o.active && !props.shared.includes(o.id) && !props.assigned.has(o.id))]
    page = nextPage
    more.value = page * result.page_size < result.total_count
  } catch {
    if (request === serial) failed.value = true
  } finally {
    if (request === serial) loading.value = false
  }
}
function update(change: Partial<CollectionChoice>) {
  pick.value = { ...pick.value, ...change }
}
</script>

<template>
  <div class="picker">
    <div class="title">{{ label }}</div>
    <el-radio-group :model-value="mode" :aria-label="groupName + label + '处理方式'" size="small"
      @change="value => update({ mode: value as CollectionChoice['mode'] })">
      <el-radio-button value="existing">选择已有</el-radio-button>
      <el-radio-button value="create" :disabled="skipNew">新建合集</el-radio-button>
      <el-radio-button value="skip">不创建</el-radio-button>
    </el-radio-group>
    <el-select v-if="mode === 'existing'" :model-value="pick.existing" value-key="id"
      filterable remote clearable :loading="loading" :remote-method="search" :aria-label="groupName + '已有' + label"
      :placeholder="'搜索并选择已有' + label" @change="value => update({ existing: value || null })">
      <el-option v-for="item in options" :key="item.id" :value="item" :label="item.name" />
      <template #empty>
        <div class="el-select-dropdown__empty">{{ loading ? '加载中…' : failed ? '无法加载合集' : '暂无可选合集' }}</div>
      </template>
      <template v-if="more || failed" #footer>
        <el-button text type="primary" @click="search(query, page + 1)">{{ failed ? '搜索失败，重试' : '加载更多' }}</el-button>
      </template>
    </el-select>
    <el-input v-else-if="mode === 'create'" :model-value="pick.name" clearable :maxlength="120"
      :aria-label="groupName + '新建' + label" :placeholder="'输入新' + label + '名称'" @input="value => update({ name: value })" />
    <small v-else-if="!kept && !shared.length" class="missing">暂不设置，入库前需补选{{ label }}</small>
    <small v-else-if="!kept">沿用 ZIP 共用{{ label }}</small>
    <small v-if="kept">已保留 · {{ kept }}</small>
  </div>
</template>

<style scoped>
.picker{display:flex;flex-direction:column;align-items:stretch;gap:7px;min-width:0;margin-top:8px}
.title{font-weight:500}
.picker :deep(.el-radio-button){flex:1}
.picker :deep(.el-radio-button__inner){width:100%;padding-inline:4px}
small{color:var(--text-muted);line-height:1.5}
.missing{color:var(--el-color-warning-dark-2)}
</style>
