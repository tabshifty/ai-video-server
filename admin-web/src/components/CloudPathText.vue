<script setup lang="ts">
import { computed } from 'vue'
import { ArrowDown, ArrowRight, Folder } from '@element-plus/icons-vue'

const props = defineProps<{ path: string }>()
const parts = computed(() => props.path.split(' / '))
</script>

<template>
  <details class="path-text">
    <summary :title="path" :aria-label="'目录路径 ' + path">
      <Folder aria-hidden="true" />
      <span v-if="parts.length > 2" class="prefix">…</span>
      <span v-if="parts.length > 1" class="parent">{{ parts.at(-2) }}</span>
      <ArrowRight v-if="parts.length > 1" class="separator" aria-hidden="true" />
      <span class="leaf">{{ parts.at(-1) }}</span>
      <ArrowDown class="toggle" aria-hidden="true" />
    </summary>
    <div class="full">{{ path }}</div>
  </details>
</template>

<style scoped>
.path-text { min-width: 0; max-width: 100%; font-size: var(--text-small); color: var(--text-muted); }
summary {
  display: flex;
  align-items: center;
  gap: 5px;
  width: fit-content;
  max-width: 100%;
  min-height: 24px;
  border-radius: 4px;
  cursor: pointer;
}
summary::-webkit-details-marker { display: none; }
summary:focus-visible { outline: 2px solid var(--line-focus); }
svg { width: 15px; height: 15px; flex: none; }
.separator, .toggle { width: 12px; height: 12px; }
.parent, .leaf { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.parent { max-width: 48%; }
.leaf { color: var(--text-secondary); }
summary:hover, summary:hover .leaf, details[open] .toggle { color: var(--primary-text); }
details[open] .toggle { transform: rotate(180deg); }
.full {
  margin-block: 4px;
  padding: 6px 10px;
  border-left: 2px solid var(--line-strong);
  color: var(--text-secondary);
  background: var(--bg-surface-muted);
  overflow-wrap: anywhere;
  white-space: pre-wrap;
  line-height: 1.6;
}
</style>
