<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { adminShellNavGroups, findAdminNavItemByPath } from './commandPalette.helpers'

const route = useRoute()
const nav = ref<HTMLElement>()
onMounted(() => {
  const el = nav.value
  const activeTab = el?.querySelector('a[aria-current]')
  if (!el || !activeTab) return
  const left = activeTab.getBoundingClientRect().left - el.getBoundingClientRect().left
  if (left + activeTab.clientWidth > el.clientWidth) el.scrollLeft = left - 16
})
const active = computed(() => findAdminNavItemByPath(route.path))
const group = computed(() => adminShellNavGroups.find(item => item.key === active.value?.groupKey))
const shortLabels: Record<string, string> = {
  '/videos': '视频', '/tv-series': '电视剧', '/dramas': '短剧', '/actors': '演员', '/images': '图片',
  '/collections': '短视频合集', '/cloud-guard': '账号保护', '/av-scrape': 'AV 刮削'
}
</script>

<template>
  <nav ref="nav" v-if="group && group.items.length > 1" :aria-label="group.label" class="workspace-tabs">
    <RouterLink v-for="item in group.items" :key="item.path" :to="item.path"
      :aria-current="item.path === active?.path ? 'page' : undefined">
      {{ shortLabels[item.path] || item.label }}
    </RouterLink>
  </nav>
</template>

<style scoped>
.workspace-tabs {
  display: flex;
  gap: 0 clamp(14px, 1.5vw, 26px);
  flex-wrap: wrap;
  margin-bottom: var(--space-4);
  border-bottom: 1px solid var(--line-soft);
}
a {
  display: inline-flex;
  min-height: 36px;
  align-items: center;
  color: var(--text-muted);
  text-decoration: none;
  font-size: var(--text-small);
  border-bottom: 3px solid transparent;
}
a:hover, a[aria-current] { color: var(--text-primary); }
a[aria-current] { font-weight: 600; border-bottom-color: var(--primary); }
@media (max-width: 63.9375rem) {
  a { min-height: 44px; }
  .workspace-tabs { flex-wrap: nowrap; overflow: auto; scrollbar-width: thin; }
  a { white-space: nowrap; }
}
@media (max-width: 47.9375rem) {
  .workspace-tabs { display: none; }
}
</style>
