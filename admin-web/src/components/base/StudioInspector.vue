<script setup lang="ts">
import { Close } from '@element-plus/icons-vue'
import { onBeforeUnmount, onMounted, ref } from 'vue'

defineProps<{ title: string; automatic?: boolean }>()
const emit = defineEmits<{ close: [] }>()
const small = window.matchMedia('(max-width: 63.9375rem)')
const drawer = ref(small.matches)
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
  <aside v-else-if="!drawer" class="studio-inspector" :aria-label="title">
    <header><h2>{{ title }}</h2>
      <el-button text :icon="Close" :aria-label="'关闭' + title" @click="emit('close')" />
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
section { min-height: 0; flex: 1; overflow: auto; overscroll-behavior: contain; padding: 4px var(--pad) 20px; }
.inspector-actions { display: flex; flex-wrap: wrap; gap: 10px; }
.studio-inspector .inspector-actions { padding: 14px var(--pad) 22px; }
.inspector-actions :deep(.el-button) { flex: 1 1 88px; min-width: 0; height: 40px; margin: 0; padding-inline: 8px; }
</style>
