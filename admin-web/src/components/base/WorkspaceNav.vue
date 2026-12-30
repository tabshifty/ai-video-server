<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'
import { ArrowDown, Box, Cloudy, Files, Film, Grid, House, MagicStick, Plus, Setting, Tickets, Tools } from '@element-plus/icons-vue'
import WorkspacePinDialog from './WorkspacePinDialog.vue'
import { pinned, pinnedLinks } from './workspacePins'
import { findAdminNavItemByPath } from './commandPalette.helpers'

const props = defineProps<{ footer?: boolean; expanded?: boolean }>()
const emit = defineEmits<{ navigate: []; toggle: [] }>()
const route = useRoute()
const primary = [
  { path: '/dashboard', label: '工作台', icon: House },
  { path: '/videos', label: '片库', icon: Film },
  { path: '/upload', label: '入库', icon: Box },
  { path: '/tasks', label: '任务', icon: Tickets }
]
const bottom = [
  { path: '/toolbox', label: '工具箱', icon: Tools },
  { path: '/settings', label: '系统设置', icon: Setting }
]
const icons = new Map([['/cloud-downloads', Cloudy], ['/ltx', Files], ['/av-scrape', MagicStick]])
const pinsDialog = ref<InstanceType<typeof WorkspacePinDialog>>()
const current = computed(() => findAdminNavItemByPath(route.path))
const groupEntry: Record<string, string> = {
  content: '/videos', ingest: '/upload', system: '/settings', 'service-tools': '/toolbox'
}
const highlighted = computed(() => {
  const item = current.value
  if (!item || pinned.value.includes(item.path)) return item?.path
  return groupEntry[item.groupKey] || item.path
})
const links = computed(() => props.footer ? bottom : [
  ...primary,
  ...pinnedLinks.value.map(({ path, label }) => ({ path, label, icon: icons.get(path) ?? Files }))
])
</script>

<template>
  <div class="workspace-nav" :class="{ 'is-footer': footer }">
    <template v-for="(item, index) in links" :key="item.path">
      <div v-if="!footer && index === primary.length" class="workspace-pins">
        常用
        <button type="button" aria-label="自定义常用入口" title="自定义常用入口" @click="pinsDialog?.open()">
          <el-icon><Plus /></el-icon>
        </button>
      </div>
      <RouterLink :to="item.path" class="workspace-link" :class="{ active: highlighted === item.path }"
        :aria-current="current?.path === item.path ? 'page' : undefined" @click="emit('navigate')">
        <el-icon aria-hidden="true"><component :is="item.icon" /></el-icon>
        <span>{{ item.label }}</span>
      </RouterLink>
    </template>
    <template v-if="!footer">
      <button v-if="!pinned.length" class="workspace-link" type="button" @click="pinsDialog?.open()">
        <el-icon><Plus /></el-icon>添加常用入口
      </button>
      <button type="button" class="workspace-link expand-all" :aria-expanded="expanded" @click="emit('toggle')">
        <el-icon><Grid /></el-icon>全部功能
        <el-icon class="chevron" :class="{ open: expanded }"><ArrowDown /></el-icon>
      </button>
      <WorkspacePinDialog ref="pinsDialog" />
    </template>
  </div>
</template>

<style scoped>
.workspace-nav { display: grid; gap: 4px; min-width: 0; }
.workspace-nav.is-footer { padding: var(--space-3); border-top: 1px solid var(--line-soft); }
.workspace-link, .workspace-pins button {
  display: flex;
  align-items: center;
  padding: 0 14px;
  border: 0;
  border-radius: var(--radius-sm);
  color: var(--text-secondary);
  background: transparent;
  gap: 13px;
  min-height: 44px;
  text-decoration: none;
  font-size: 15px;
  font-weight: 500;
  cursor: pointer;
}
.workspace-link span { overflow-wrap: anywhere; }
.workspace-link .el-icon { font-size: 19px; flex: none; }
.workspace-link:hover, .workspace-pins button:hover { background: var(--bg-sidebar-hover); }
.workspace-link.active { background: var(--primary-soft); color: var(--primary-text); font-weight: 600; }
.workspace-pins {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-top: var(--space-3);
  padding: 12px 4px 0 14px;
  border-top: 1px solid var(--line-soft);
  color: var(--text-muted);
  font-size: var(--text-caption);
}
.workspace-pins button { min-height: 32px; padding-inline: 9px; }
.expand-all { margin-top: var(--space-2); color: var(--text-muted); font-size: var(--text-body); }
.expand-all .chevron { margin-left: auto; font-size: 13px; }
.chevron.open { transform: rotate(180deg); }
@media (max-width: 63.9375rem) {
  .workspace-pins button { min-width: 44px; min-height: 44px; }
  .workspace-nav.is-footer { padding-inline: 0; }
}
</style>
