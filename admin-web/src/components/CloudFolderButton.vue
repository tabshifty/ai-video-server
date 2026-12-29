<script setup lang="ts">
import { ArrowRight, Folder } from '@element-plus/icons-vue'

defineProps<{ name: string }>()
</script>

<template>
  <button type="button" class="cloud-folder" :title="name">
    <Folder aria-hidden="true" />
    <span>{{ name }}</span>
    <ArrowRight class="enter" aria-hidden="true" />
  </button>
</template>

<style scoped>
.cloud-folder {
  display: grid;
  grid-template-columns: 20px minmax(0, 1fr) 14px;
  gap: 10px;
  align-items: center;
  width: 100%;
  min-height: 46px;
  padding: 10px;
  text-align: left;
  overflow-wrap: anywhere;
  line-height: 1.5;
  color: var(--text-primary);
  background: transparent;
  border: none;
  cursor: pointer;
}
svg { width: 100%; color: var(--text-secondary); }
.enter { color: var(--text-muted); }
.cloud-folder:enabled:hover { background: var(--bg-surface-strong); }
.cloud-folder:enabled:hover svg { color: var(--text-primary); }
.cloud-folder:focus-visible { outline: 2px solid var(--line-focus); outline-offset: -2px; }
.cloud-folder:disabled { cursor: wait; }
</style>
