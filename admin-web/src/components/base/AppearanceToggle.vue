<script setup lang="ts">
import { computed } from 'vue'
import { Moon, Sunny } from '@element-plus/icons-vue'
import { appearance, setAppearance } from '../adminAppearance'

const label = computed(() => appearance.value.light ? '切换到深色主题' : '切换到浅色主题')
</script>

<template>
  <button type="button" class="theme-switch" :title="label" :aria-label="label"
    @click="setAppearance({ light: !appearance.light })">
    <el-icon aria-hidden="true"><component :is="appearance.light ? Moon : Sunny" /></el-icon>
  </button>
</template>

<style scoped>
.theme-switch {
  display: grid;
  place-items: center;
  flex: none;
  width: 36px;
  height: 36px;
  padding: 0;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--text-muted);
  cursor: pointer;
  font-size: 20px;
}
.theme-switch:hover { background: var(--bg-surface-strong); color: var(--text-primary); }
@media (max-width: 63.9375rem) {
  .theme-switch { width: 44px; height: 44px; }
}
</style>
