<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ArrowDown, ArrowLeft, ArrowRight, ArrowUp, FolderOpened } from '@element-plus/icons-vue'

const props = defineProps<{
  crumbs: { name: string, id?: string }[]
  disabled?: boolean
}>()
const emit = defineEmits<{ navigate: [index: number] }>()
const expanded = ref(false)
const last = computed(() => props.crumbs.length - 1)
const fullPath = computed(() => props.crumbs.map(dir => dir.name).join(' / '))
const toggleLabel = computed(() => expanded.value ? '收起完整路径' : '展开完整路径')
const compact = computed(() => !expanded.value && last.value >= 3)
watch(() => props.crumbs.at(-1), () => { expanded.value = false })
</script>

<template>
  <nav v-if="crumbs.length" class="cloud-path" aria-label="网盘目录" :class="{ expanded }">
    <button v-if="last" type="button" class="back" aria-label="返回上级" title="返回上级"
      :disabled="disabled" @click="emit('navigate', last - 1)"><ArrowLeft /></button>
    <div class="trail" :title="fullPath">
      <template v-for="(dir, i) in crumbs" :key="dir.id ?? i">
        <button v-if="compact && i === 1" type="button" class="more" aria-label="展开中间目录" @click="expanded = true">
          <ArrowRight aria-hidden="true" />…
        </button>
        <button v-else-if="!compact || !i || i >= last - 1" type="button" class="crumb" :class="{ root: i === 0 }"
          :aria-current="i === last ? 'location' : undefined" :aria-label="dir.name"
          :disabled="disabled" @click="emit('navigate', i)">
          <FolderOpened v-if="!i" aria-hidden="true" />
          <ArrowRight v-else aria-hidden="true" />
          <span>{{ dir.name }}</span>
        </button>
      </template>
    </div>
    <button v-if="last" type="button" class="expand" :title="toggleLabel" :aria-label="toggleLabel"
      :aria-expanded="expanded" @click="expanded = !expanded">
      <ArrowUp v-if="expanded" /><ArrowDown v-else />
    </button>
  </nav>
</template>

<style scoped>
.cloud-path, .trail, button { display: flex; align-items: center; min-width: 0; }
.cloud-path {
  container-type: inline-size;
  background: var(--bg-surface-muted);
  border: 1px solid var(--line-soft);
  border-radius: var(--radius-sm);
  padding: 4px;
  gap: 4px;
  margin: 12px 0;
}
.trail { flex: 1; gap: 2px; color: var(--text-muted); }
svg { flex: none; width: 16px; height: 16px; }
.trail button:not(.root) svg { width: 12px; height: 12px; color: var(--text-muted); }
button {
  justify-content: center;
  gap: 6px;
  min-height: 34px;
  padding: 4px 6px;
  background: transparent;
  color: var(--text-secondary);
  border: 0;
  border-radius: 6px;
  font-size: var(--text-small);
  line-height: 1.5;
  cursor: pointer;
}
.back, .expand { flex: none; width: 34px; }
.root { min-width: 30px; }
.more { flex: none; }
button[aria-current] { color: var(--text-primary); font-weight: 650; flex-shrink: 0; max-width: 52%; }
button:only-child { max-width: 100%; }
button:hover:enabled { background: var(--bg-surface-strong); color: var(--text-primary); }
button:focus-visible { outline: 2px solid var(--line-focus); outline-offset: -2px; }
button:disabled { cursor: wait; }
.crumb span { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.expanded { align-items: flex-start; }
.expanded .trail { flex-wrap: wrap; max-height: 28dvh; overflow-y: auto; }
.expanded .crumb { max-width: 100%; text-align: left; }
.expanded .crumb span, .crumb:only-child span { white-space: normal; overflow-wrap: anywhere; }
@container (max-width: 440px) {
  .cloud-path:not(.expanded) .root:not([aria-current]) span { display: none; }
  .trail { gap: 0; }
  button { padding-inline: 3px; min-height: 38px; gap: 3px; }
  .back, .expand { width: 30px; }
}
@container (max-width: 285px) {
  .more + .crumb { display: none; }
  .more ~ [aria-current] { max-width: calc(100% - 66px); }
}
</style>
