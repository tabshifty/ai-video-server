<script setup lang="ts">
import { Close } from '@element-plus/icons-vue'
import { useRoute } from 'vue-router'
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'

const props = defineProps<{ title: string; automatic?: boolean }>()
const emit = defineEmits<{ close: [] }>()
const small = window.matchMedia('(max-width: 63.9375rem)')
const drawer = ref(small.matches)
const storageKey = 'admin-inspector-' + useRoute().path
const hidden = ref(false)
const large = ref(false)
try {
  hidden.value = localStorage.getItem(storageKey) === 'hidden'
  large.value = localStorage.getItem('admin-inspector-wide') === '1'
} catch { /* 存储不可用时保留默认宽度 */ }

function close() {
  if (!drawer.value) {
    try { localStorage.setItem(storageKey, 'hidden') } catch { /* 仅当前页关闭 */ }
  }
  emit('close')
}
function resizePanel() {
  large.value = !large.value
  try { localStorage.setItem('admin-inspector-wide', large.value ? '1' : '0') } catch { /* 保留当前宽度 */ }
}
watch(() => props.automatic, automatic => {
  if (!automatic && !drawer.value) {
    hidden.value = false
    try { localStorage.removeItem(storageKey) } catch { /* 不影响查看详情 */ }
  }
}, { immediate: true })
function resize() { drawer.value = small.matches }
onMounted(() => small.addEventListener('change', resize))
onBeforeUnmount(() => small.removeEventListener('change', resize))
</script>

<template>
  <el-drawer v-if="drawer && !automatic" :model-value="true" :title="title" append-to-body size="min(94vw, 390px)"
    @update:model-value="!$event && emit('close')">
    <slot />
    <template v-if="$slots.actions" #footer><div class="inspector-actions"><slot name="actions" /></div></template>
  </el-drawer>
  <aside v-else-if="!drawer && !(automatic && hidden)" class="studio-inspector" :class="{ wide: large }"
    tabindex="-1" :aria-label="title" @keydown.esc.stop="close">
    <header><h2>{{ title }}</h2>
      <el-button class="resize-panel" text :aria-pressed="large" @click="resizePanel">{{ large ? '标准宽度' : '加宽' }}</el-button>
      <el-button text :icon="Close" :aria-label="'关闭' + title" @click="close" />
    </header>
    <section><slot /></section>
    <div v-if="$slots.actions" class="inspector-actions"><slot name="actions" /></div>
  </aside>
</template>

<style scoped>
.studio-inspector {
  position: fixed;
  z-index: 55;
  inset: 0 0 0 auto;
  width: var(--inspector-width);
  background: var(--bg-surface);
  border-left: 1px solid var(--line-soft);
  display: flex;
  flex-direction: column;
  --pad: clamp(18px, 1.55vw, 28px);
}
header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding-inline: var(--pad) 12px;
  min-height: var(--admin-header-height);
}
h2 { font-size: 18px; margin: 0; }
header .el-button { font-size: 20px; color: var(--text-muted); }
header .resize-panel { margin-left: auto; font-size: var(--text-small); }
.studio-inspector:focus-visible { outline: 2px solid var(--primary); outline-offset: -2px; }
section { min-height: 0; flex: 1; overflow: auto; overscroll-behavior: contain; padding: 4px var(--pad) 20px; }
.inspector-actions { display: flex; flex-wrap: wrap; gap: 10px; }
.studio-inspector .inspector-actions { padding: 14px var(--pad) 22px; }
.inspector-actions :deep(.el-button) { flex: 1 1 88px; min-width: 0; height: 40px; margin: 0; padding-inline: 8px; }
</style>
