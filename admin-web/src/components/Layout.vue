<script setup>
import WorkspaceTabs from './base/WorkspaceTabs.vue'
import WorkspaceNav from './base/WorkspaceNav.vue'
import brandIcon from '../assets/video-server.svg'
import AppearanceToggle from './base/AppearanceToggle.vue'
import CloudGuardNotice from './CloudGuardNotice.vue'
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  ArrowRight,
  Avatar,
  Connection,
  DataAnalysis,
  Delete,
  Expand,
  Files,
  Film,
  Fold,
  Link,
  List,
  Lock,
  MagicStick,
  Menu,
  Monitor,
  PictureFilled,
  Search,
  Setting,
  SwitchButton,
  Tools,
  UploadFilled,
  User,
  VideoCamera
} from '@element-plus/icons-vue'
import { profileApi } from '../api/auth'
import { useAuthStore } from '../stores/auth'
import CommandPalette from './base/CommandPalette.vue'
import {
  adminShellNavGroups,
  adminShellNavItems,
  findAdminNavItemByPath,
  openCommandPalette
} from './base/commandPalette.helpers'
import {
  ensureActiveGroup,
  parseExpandedGroupKeys,
  parseRecentRoutes,
  pushRecentRoute,
  serializeExpandedGroupKeys,
  serializeRecentRoutes
} from './adminShellPreferences'

const SIDEBAR_COLLAPSE_KEY = 'admin-sidebar-collapsed'
const COMPACT_COLLAPSE_KEY = 'admin-sidebar-compact-collapsed'
const RECENT_ROUTES_KEY = 'admin-recent-routes-v1'
const NAV_GROUPS_KEY = 'admin-nav-groups-v1'
const DRAWER_BREAKPOINT = 1024
const COLLAPSE_BREAKPOINT = 1280
const navGroups = adminShellNavGroups
const showDirectory = ref(false)
const today = new Intl.DateTimeFormat('zh-CN', { month: 'long', day: 'numeric', weekday: 'long' }).format(new Date())
const workspaceHeadings = { '/dashboard': '工作台', '/videos': '片库', '/tasks': '转码任务', '/upload': '入库' }
const validNavPaths = adminShellNavItems.map((item) => item.path)
const validGroupKeys = adminShellNavGroups.map((group) => group.key)

const iconMap = {
  Avatar,
  Connection,
  DataAnalysis,
  Delete,
  Files,
  Film,
  Link,
  List,
  Lock,
  MagicStick,
  Monitor,
  PictureFilled,
  Setting,
  Tools,
  UploadFilled,
  User,
  VideoCamera
}

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const mobileNavVisible = ref(false)
const mainContentRef = ref(null)
const navRef = ref(null)
const userCollapsed = ref(readStoredCollapsed(SIDEBAR_COLLAPSE_KEY, false))
const compactCollapsed = ref(readStoredCollapsed(COMPACT_COLLAPSE_KEY, true))
const shortcut = /Mac|iPhone|iPad/.test(globalThis.navigator?.platform || '') ? '⌘K' : 'Ctrl K'
const viewportWidth = ref(readViewportWidth())
const recentRoutePaths = ref(readStoredRecentRoutes())
const expandedGroupKeys = ref(readStoredExpandedGroups())
const profile = ref({
  username: '',
  role: auth.role || 'admin'
})

const matchedNavItem = computed(() => findAdminNavItemByPath(route.path))
const activeGroupKey = computed(() => matchedNavItem.value?.groupKey || '')
const siblingPages = computed(() => navGroups.find(group => group.key === activeGroupKey.value)?.items || [])
const pageTitle = computed(() => workspaceHeadings[route.path] || matchedNavItem.value?.title || route.meta?.title || '管理后台')
const pageGroupLabel = computed(() => matchedNavItem.value?.groupLabel || '管理后台')
const recentNavItems = computed(() => recentRoutePaths.value
  .filter((path) => path !== route.path)
  .map((path) => findAdminNavItemByPath(path))
  .filter((item) => item && !isSidebarCollapsed.value && !isGroupExpanded(item.groupKey)))
const showShellPageHeader = computed(() => !route.meta?.hideShellPageHeader)
const isDrawerMode = computed(() => viewportWidth.value < DRAWER_BREAKPOINT)
const isCompactDesktop = computed(() => viewportWidth.value < COLLAPSE_BREAKPOINT)
const isSidebarCollapsed = computed(() => !isDrawerMode.value && (isCompactDesktop.value ? compactCollapsed.value : userCollapsed.value))
const profileName = computed(() => profile.value.username || 'Admin')
const profileRole = computed(() => profile.value.role || auth.role || 'admin')
const profileInitial = computed(() => profileName.value.trim().slice(0, 1).toUpperCase() || 'A')

function readStoredCollapsed(key, fallback) {
  try {
    const value = window.localStorage.getItem(key)
    return value === '1' || (value !== '0' && fallback)
  } catch (_) {
    return fallback
  }
}

function readStoredRecentRoutes() {
  if (typeof window === 'undefined') return []
  try {
    return parseRecentRoutes(window.localStorage.getItem(RECENT_ROUTES_KEY), validNavPaths)
  } catch (_) {
    return []
  }
}

function readStoredExpandedGroups() {
  if (typeof window === 'undefined') return [...validGroupKeys]
  try {
    return parseExpandedGroupKeys(window.localStorage.getItem(NAV_GROUPS_KEY), validGroupKeys)
  } catch (_) {
    return [...validGroupKeys]
  }
}

function persistShellPreference(key, value) {
  if (typeof window === 'undefined') return
  try {
    window.localStorage.setItem(key, value)
  } catch (_) {
    // storage 不可用时保留本次会话状态，不阻断壳层渲染与导航。
  }
}

function readViewportWidth() {
  if (typeof window === 'undefined') return 1440
  return window.innerWidth
}

function resolveIcon(iconName) {
  return iconMap[iconName] || List
}

function isActive(item) {
  return matchedNavItem.value?.path === item.path
}

function updateViewportWidth() {
  viewportWidth.value = readViewportWidth()
  if (!isDrawerMode.value) closeMobileNav()
}

function toggleSidebar() {
  const preference = isCompactDesktop.value ? compactCollapsed : userCollapsed
  preference.value = !isSidebarCollapsed.value
  persistShellPreference(isCompactDesktop.value ? COMPACT_COLLAPSE_KEY : SIDEBAR_COLLAPSE_KEY, preference.value ? '1' : '0')
}

function isGroupExpanded(key) {
  return expandedGroupKeys.value.includes(key)
}

function toggleGroup(key) {
  expandedGroupKeys.value = isGroupExpanded(key)
    ? expandedGroupKeys.value.filter((item) => item !== key)
    : [...expandedGroupKeys.value, key]
  persistShellPreference(NAV_GROUPS_KEY, serializeExpandedGroupKeys(expandedGroupKeys.value))
}

function closeMobileNav() {
  mobileNavVisible.value = false
}

function openMobileNav() {
  mobileNavVisible.value = true
}

function onSkipLinkClick() {
  window.scrollTo({ top: 0, behavior: 'auto' })
  mainContentRef.value?.focus({ preventScroll: true })
}

async function loadProfile() {
  try {
    const data = await profileApi()
    profile.value = {
      username: data?.username || '',
      role: data?.role || auth.role || 'admin'
    }
  } catch (error) {
    // 401 已由 axios 拦截器 handleAuthExpired 跳转登录页；这里只为其它错误（500 / 网络 / CORS）兜底
    profile.value = {
      username: '',
      role: auth.role || 'admin'
    }
    if (error?.response?.status !== 401) {
      console.warn('[Layout] loadProfile failed:', error)
    }
  }
}

async function onLogout() {
  await auth.logout()
  mobileNavVisible.value = false
  router.push('/login')
}

watch(
  () => route.fullPath,
  () => {
    const path = route.path
    mobileNavVisible.value = false
    recentRoutePaths.value = pushRecentRoute(recentRoutePaths.value, path, validNavPaths, 3)
    expandedGroupKeys.value = ensureActiveGroup(expandedGroupKeys.value, activeGroupKey.value, validGroupKeys)
    persistShellPreference(RECENT_ROUTES_KEY, serializeRecentRoutes(recentRoutePaths.value))
    persistShellPreference(NAV_GROUPS_KEY, serializeExpandedGroupKeys(expandedGroupKeys.value))
  },
  { immediate: true }
)

// mobile drawer 打开时锁 body / html 滚动，避免触摸事件穿透到 main 区域；
// 离开本组件时无条件恢复，防止任何分支跳出未恢复
const restoreOverflow = { html: '', body: '' }
watch(mobileNavVisible, (visible) => {
  if (typeof document === 'undefined') return
  const html = document.documentElement
  const body = document.body
  if (visible) {
    restoreOverflow.html = html.style.overflow
    restoreOverflow.body = body.style.overflow
    html.style.overflow = 'hidden'
    body.style.overflow = 'hidden'
  } else {
    html.style.overflow = restoreOverflow.html
    body.style.overflow = restoreOverflow.body
  }
})

function focusListSearch(event) {
  if (event.key !== '/' || event.defaultPrevented || event.ctrlKey || event.altKey || event.metaKey || event.isComposing) return
  if (event.target?.closest?.('input, textarea, select, [contenteditable], [role="dialog"], [role="combobox"]')) return
  if (document.querySelector('.el-overlay:not([style*="display: none"]), .el-image-viewer__wrapper')) return
  const input = mainContentRef.value?.querySelector('.quick-search input, form[role="search"] input')
  if (input?.getClientRects().length) {
    event.preventDefault()
    input.focus()
    input.select()
  }
}

onMounted(() => {
  window.addEventListener('keydown', focusListSearch)
  updateViewportWidth()
  loadProfile()
  navRef.value?.querySelector('.nav-link.is-active')?.scrollIntoView({ block: 'nearest' })
  window.addEventListener('resize', updateViewportWidth)
  // 部分 Android 浏览器横竖屏切换只发 orientationchange 不同步触发 resize，
  // 不监听会让 drawer 阈值（< 1024px）在转屏后滞留旧值
  window.addEventListener('orientationchange', updateViewportWidth)
})

onUnmounted(() => {
  window.removeEventListener('keydown', focusListSearch)
  if (typeof window !== 'undefined') {
    window.removeEventListener('resize', updateViewportWidth)
    window.removeEventListener('orientationchange', updateViewportWidth)
  }
  if (typeof document !== 'undefined') {
    document.documentElement.style.overflow = restoreOverflow.html
    document.body.style.overflow = restoreOverflow.body
  }
})
</script>

<template>
  <div
    class="admin-shell"
    :class="{
      'is-collapsed': isSidebarCollapsed,
      'is-drawer': isDrawerMode,
      'is-mobile-nav-open': mobileNavVisible
    }"
  >
    <a class="skip-link" href="#main-content" @click.prevent="onSkipLinkClick">跳转到主要内容</a>

    <aside class="shell-aside" aria-label="分组导航">
      <div class="brand-block">
        <img class="brand-mark" :src="brandIcon" alt="" />
        <div class="brand-copy"><strong>Video Server</strong></div>
        <el-button
          class="collapse-button"
          :aria-expanded="!isSidebarCollapsed"
          text
          :aria-label="isSidebarCollapsed ? '展开侧栏' : '折叠侧栏'"
          :title="isSidebarCollapsed ? '展开侧栏' : '折叠侧栏'"
          @click="toggleSidebar"
        >
          <el-icon><component :is="isSidebarCollapsed ? Expand : Fold" /></el-icon>
        </el-button>
      </div>

      <nav class="nav-groups" ref="navRef" aria-label="分组导航">
        <WorkspaceNav v-if="!isSidebarCollapsed" :expanded="showDirectory" @toggle="showDirectory = !showDirectory" />
        <div v-show="showDirectory || isSidebarCollapsed">
        <section v-if="recentNavItems.length" class="nav-group nav-group--recent" aria-label="最近访问">
          <div v-if="!isSidebarCollapsed" class="nav-group__label">最近访问</div>
          <div class="nav-group__items">
            <el-tooltip
              v-for="item in recentNavItems"
              :key="item.path"
              :content="item.label"
              :disabled="!isSidebarCollapsed"
              placement="right"
            >
              <RouterLink
                class="nav-link"
                :class="{ 'is-active': isActive(item) }"
                :to="item.path"
                :aria-current="isActive(item) ? 'page' : undefined"
                :aria-label="item.label"
                @click="closeMobileNav"
              >
                <el-icon aria-hidden="true"><component :is="resolveIcon(item.icon)" /></el-icon>
                <span class="nav-link__label">{{ item.label }}</span>
              </RouterLink>
            </el-tooltip>
          </div>
        </section>

        <section v-for="group in navGroups" :key="group.key" class="nav-group" :aria-label="`${group.label}分组`">
          <el-tooltip
            v-if="!isSidebarCollapsed"
            :content="group.label"
            placement="right"
          >
            <button
              class="nav-group__label"
              type="button"
              :aria-expanded="isGroupExpanded(group.key)"
              :aria-label="`${group.label}分组，${isGroupExpanded(group.key) ? '点击收起' : '点击展开'}`"
              @click="toggleGroup(group.key)"
            >
              <span>{{ group.label }}</span>
              <el-icon
                aria-hidden="true"
                class="nav-group__chevron"
                :class="{ 'is-expanded': isGroupExpanded(group.key) }"
              >
                <ArrowRight />
              </el-icon>
            </button>
          </el-tooltip>
          <div
            v-show="isSidebarCollapsed || isGroupExpanded(group.key)"
            class="nav-group__items"
          >
            <el-tooltip
              v-for="item in group.items"
              :key="item.path"
              :content="item.label"
              :disabled="!isSidebarCollapsed"
              placement="right"
            >
              <RouterLink
                class="nav-link"
                :class="{ 'is-active': isActive(item) }"
                :to="item.path"
                :aria-current="isActive(item) ? 'page' : undefined"
                :aria-label="item.label"
                @click="closeMobileNav"
              >
                <el-icon aria-hidden="true"><component :is="resolveIcon(item.icon)" /></el-icon>
                <span class="nav-link__label">{{ item.label }}</span>
              </RouterLink>
            </el-tooltip>
          </div>
        </section>
        </div>
      </nav>
      <WorkspaceNav v-if="!isSidebarCollapsed" footer />

      <el-popover placement="top-start" trigger="click" popper-class="admin-profile-popper" :width="220">
        <template #reference>
          <button class="profile-chip" type="button" :aria-label="`账户菜单，${profileName}`">
            <span class="profile-chip__avatar">{{ profileInitial }}</span>
            <span class="profile-chip__copy">
              <strong>{{ profileName }}</strong>
              <em>{{ profileRole }}</em>
            </span>
          </button>
        </template>
        <div class="profile-panel">
          <div class="profile-panel__name">{{ profileName }}</div>
          <div class="profile-panel__role">{{ profileRole }}</div>
          <el-button class="profile-panel__logout" type="danger" text :icon="SwitchButton" @click="onLogout">
            退出登录
          </el-button>
        </div>
      </el-popover>
    </aside>

    <section class="shell-content">
      <header class="shell-header">
        <div class="shell-header__left">
          <el-button
            class="mobile-nav-btn"
            text
            :icon="Menu"
            aria-label="打开导航菜单"
            title="打开导航菜单"
            @click="openMobileNav"
          />
          <div v-if="showShellPageHeader" class="workspace-identity">
            <span class="workspace-identity__crumb">{{ pageGroupLabel }}</span>
            <span class="workspace-identity__divider" aria-hidden="true">›</span>
            <h1 :title="pageTitle">{{ pageTitle }}</h1>
            <template v-if="siblingPages.length > 1">
              <span class="switch-mark" aria-hidden="true">⌄</span>
              <select class="workspace-switch" :aria-label="'切换' + pageGroupLabel + '页面'"
                :value="matchedNavItem?.path" @change="router.push($event.target.value)">
                <option v-for="item in siblingPages" :key="item.path" :value="item.path">
                  {{ item.path === '/collections' ? '短视频合集' : workspaceHeadings[item.path] || item.label }}
                </option>
              </select>
            </template>
            <span v-if="route.path === '/dashboard'" class="dashboard-date">{{ today }}</span>
          </div>
        </div>
        <button
          class="command-trigger"
          type="button"
          aria-label="打开快速跳转"
          title="搜索页面名称、拼音首字母或路径"
          @click="openCommandPalette"
        >
          <el-icon><Search /></el-icon>
          <span>搜索页面</span>
          <kbd>{{ shortcut }}</kbd>
        </button>
        <AppearanceToggle class="shell-appearance" />
        <div v-if="$slots['header-actions']" class="shell-header__actions">
          <slot name="header-actions" />
        </div>
      </header>

      <main id="main-content" ref="mainContentRef" class="shell-main" tabindex="-1">
        <WorkspaceTabs />
        <CloudGuardNotice v-if="$route.path !== '/cloud-guard'" />
        <slot />
      </main>
    </section>
    <slot name="inspector" />

    <el-drawer
      v-model="mobileNavVisible"
      direction="ltr"
      size="calc(var(--admin-sidebar-width) + var(--space-8) + var(--space-2))"
      :with-header="false"
      class="mobile-nav-drawer"
      aria-label="管理端导航"
    >
      <div class="drawer-brand">
        <img class="brand-mark" :src="brandIcon" alt="" />
        <div>
          <strong>视频管理后台</strong>
          <span>分组导航</span>
        </div>
        <AppearanceToggle />
      </div>
      <nav class="drawer-nav" aria-label="移动端分组导航">
        <WorkspaceNav :expanded="showDirectory" @toggle="showDirectory = !showDirectory" @navigate="closeMobileNav" />
        <div v-show="showDirectory">
        <section v-if="recentNavItems.length" class="drawer-nav__group drawer-nav__group--recent" aria-label="最近访问">
          <div class="drawer-nav__label">最近访问</div>
          <div class="drawer-nav__items">
            <RouterLink
              v-for="item in recentNavItems"
              :key="item.path"
              class="drawer-nav__link"
              :class="{ 'is-active': isActive(item) }"
              :to="item.path"
              :aria-current="isActive(item) ? 'page' : undefined"
              @click="closeMobileNav"
            >
              <el-icon aria-hidden="true"><component :is="resolveIcon(item.icon)" /></el-icon>
              <span>{{ item.label }}</span>
            </RouterLink>
          </div>
        </section>

        <section v-for="group in navGroups" :key="group.key" class="drawer-nav__group">
          <button
            class="drawer-nav__label"
            type="button"
            :aria-expanded="isGroupExpanded(group.key)"
            @click="toggleGroup(group.key)"
          >
            <span>{{ group.label }}</span>
            <el-icon
              aria-hidden="true"
              class="nav-group__chevron"
              :class="{ 'is-expanded': isGroupExpanded(group.key) }"
            >
              <ArrowRight />
            </el-icon>
          </button>
          <div v-show="isGroupExpanded(group.key)" class="drawer-nav__items">
            <RouterLink
              v-for="item in group.items"
              :key="item.path"
              class="drawer-nav__link"
              :class="{ 'is-active': isActive(item) }"
              :to="item.path"
              :aria-current="isActive(item) ? 'page' : undefined"
              @click="closeMobileNav"
            >
              <el-icon aria-hidden="true"><component :is="resolveIcon(item.icon)" /></el-icon>
              <span>{{ item.label }}</span>
            </RouterLink>
          </div>
        </section>
        </div>
        <WorkspaceNav footer @navigate="closeMobileNav" />
      </nav>
      <el-button class="drawer-logout" text type="danger" :icon="SwitchButton" @click="onLogout">退出登录</el-button>
    </el-drawer>

    <CommandPalette />
  </div>
</template>

<style scoped>
.admin-shell {
  --shell-current-sidebar-width: var(--admin-sidebar-width);
  min-height: 100vh;
  min-height: 100dvh;
  background: var(--bg-canvas);
}

.admin-shell.is-collapsed {
  --shell-current-sidebar-width: var(--admin-sidebar-collapsed-width);
}

.admin-shell.is-drawer {
  --shell-current-sidebar-width: 0;
}

.skip-link {
  position: fixed;
  top: var(--space-3);
  left: var(--space-3);
  z-index: 2000;
  padding: var(--space-2) var(--space-3);
  border: 1px solid var(--line-strong);
  border-radius: var(--radius-md);
  color: var(--text-primary);
  background: var(--bg-surface);
  box-shadow: var(--shadow-sm);
  transform: translateY(calc(-100% - var(--space-6)));
  transition: transform var(--motion-duration-base) var(--motion-easing-standard);
}

.skip-link:focus {
  transform: translateY(0);
}

.shell-aside {
  position: fixed;
  inset: 0 auto 0 0;
  z-index: 60;
  display: grid;
  width: var(--shell-current-sidebar-width);
  grid-template-columns: minmax(0, 1fr);
  grid-template-rows: auto minmax(0, 1fr) auto auto;
  border-right: 1px solid var(--line-soft);
  background: var(--bg-sidebar);
  transition: width var(--motion-duration-slow) var(--motion-easing-standard);
}

.admin-shell.is-drawer .shell-aside {
  display: none;
}

.brand-block {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: var(--space-2);
  min-height: var(--admin-header-height);
  padding: var(--space-3);
  border-bottom: 1px solid var(--line-soft);
}

.brand-mark {
  flex: none;
  width: 31px;
  height: 28px;
}

.brand-copy,
.profile-chip__copy {
  display: grid;
  min-width: 0;
}

.brand-copy {
  flex: 1 1 auto;
}

.brand-copy strong,
.profile-chip__copy strong {
  overflow: hidden;
  color: var(--text-primary);
  font-size: var(--text-body);
  line-height: var(--leading-body);
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.brand-copy strong { font-size: 18px; font-weight: 650; }
.brand-block .collapse-button { width: 28px; padding: 0; margin: 0; }

.brand-copy span,
.profile-chip__copy em {
  overflow: hidden;
  color: var(--text-muted);
  font-size: var(--text-caption);
  font-style: normal;
  line-height: var(--leading-caption);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.collapse-button {
  margin-left: var(--space-2);
  flex: 0 0 auto;
}

.admin-shell.is-collapsed .brand-block {
  flex-direction: column;
  align-items: center;
  gap: var(--space-2);
  padding: var(--space-3) 0 var(--space-2);
}

.admin-shell.is-collapsed .brand-copy,
.admin-shell.is-collapsed .nav-link__label,
.admin-shell.is-collapsed .profile-chip__copy {
  display: none;
}

.admin-shell.is-collapsed .collapse-button {
  display: inline-flex;
  width: var(--space-8);
  height: var(--space-8);
  margin-left: 0;
  padding: 0;
  justify-content: center;
  border: 1px solid var(--line-soft);
  border-radius: var(--radius-md);
  color: var(--text-secondary);
  background: var(--bg-surface);
}

.admin-shell.is-collapsed .collapse-button:hover {
  color: var(--text-primary);
}

.nav-groups {
  min-width: 0;
  overflow-y: auto;
  overscroll-behavior: contain;
  scrollbar-width: thin;
  padding: var(--space-3);
}

.admin-shell.is-collapsed .nav-groups { padding-inline: var(--space-2); }

.nav-group {
  display: grid;
  gap: var(--space-1);
  margin-top: var(--space-2);
}

.nav-group + .nav-group {
  padding-top: var(--space-2);
  border-top: 1px solid color-mix(in srgb, var(--line-soft) 70%, transparent);
}

.nav-group__items,
.drawer-nav__items {
  display: grid;
  gap: var(--space-1);
}

.nav-group__label,
.drawer-nav__label {
  padding: 0 var(--space-2);
  color: var(--text-muted);
  font-size: var(--text-caption);
  font-weight: 600;
  letter-spacing: 0;
  line-height: var(--leading-caption);
}

button.nav-group__label,
button.drawer-nav__label {
  display: flex;
  width: 100%;
  align-items: center;
  justify-content: space-between;
  border: 0;
  background: transparent;
  cursor: pointer;
  text-align: left;
}

button.nav-group__label {
  min-height: var(--space-6);
}

/* 折叠态不渲染分组按钮：所有菜单项平铺为图标轨道，分组之间以细线分隔 */
.admin-shell.is-collapsed button.nav-group__label {
  min-height: var(--space-8);
  justify-content: center;
  padding: 0;
}

button.nav-group__label:hover,
button.drawer-nav__label:hover {
  color: var(--text-secondary);
}

.nav-group__chevron {
  flex: 0 0 auto;
  transition: transform var(--motion-duration-base) var(--motion-easing-standard);
}

.nav-group__chevron.is-expanded {
  transform: rotate(90deg);
}

.nav-link,
.drawer-nav__link {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  min-width: 0;
  border-radius: var(--radius-md);
  color: var(--text-secondary);
  font-size: var(--text-small);
  line-height: var(--leading-small);
  font-weight: 500;
  text-decoration: none;
}

.nav-link {
  justify-content: flex-start;
  min-height: calc(var(--space-8) + var(--space-2));
  padding: 0 var(--space-3);
  border-radius: var(--radius-sm);
  font-size: var(--text-body);
  font-weight: 500;
}

.admin-shell.is-collapsed .nav-link {
  justify-content: center;
  padding: 0;
}

.nav-link:hover,
.drawer-nav__link:hover {
  color: var(--text-primary);
  background: var(--bg-sidebar-hover);
}

.nav-link__label {
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.nav-link .el-icon,
.drawer-nav__link .el-icon {
  flex: none;
  font-size: 17px;
}

.admin-shell.is-collapsed .nav-group--recent {
  display: none;
}

.nav-link {
  position: relative;
}

.nav-link.is-active,
.drawer-nav__link.is-active {
  color: var(--primary-text);
  background: var(--primary-soft);
  font-weight: 600;
}

.nav-link.is-active::before {
  position: absolute;
  inset-block: calc(var(--space-2) - 2px);
  inset-inline-start: 0;
  width: 2px;
  border-radius: var(--radius-full);
  background: var(--primary-text);
  content: '';
}

.profile-chip {
  display: flex;
  width: calc(100% - var(--space-4));
  text-align: left;
  min-width: 0;
  align-items: center;
  gap: var(--space-3);
  margin: var(--space-2);
  padding: var(--space-1) var(--space-2) var(--space-1) var(--space-1);
  border: 1px solid var(--line-soft);
  border-radius: var(--radius-sm);
  background: var(--bg-sidebar);
  cursor: pointer;
  transition: box-shadow var(--motion-duration-base) var(--motion-easing-standard);
}

.profile-chip:hover {
  box-shadow: var(--shadow-tier);
}

.profile-chip__avatar {
  display: grid;
  width: var(--space-8);
  height: var(--space-8);
  flex: 0 0 auto;
  place-items: center;
  border: 1px solid var(--line-strong);
  border-radius: var(--radius-full);
  color: var(--text-primary);
  background: var(--bg-surface-strong);
  font-size: var(--text-small);
  font-weight: 600;
}

.admin-shell.is-collapsed .profile-chip {
  justify-content: center;
  width: auto;
  padding: var(--space-2) 0;
}

.shell-content {
  min-height: 100vh;
  min-height: 100dvh;
  margin-left: var(--shell-current-sidebar-width);
  transition: margin-left var(--motion-duration-slow) var(--motion-easing-standard);
}

.shell-header {
  position: sticky;
  top: 0;
  z-index: 50;
  display: flex;
  height: var(--admin-header-height);
  min-height: var(--admin-header-height);
  align-items: center;
  justify-content: flex-start;
  gap: var(--space-4);
  padding: 0 var(--space-6);
  box-sizing: border-box;
  border-bottom: 1px solid var(--line-soft);
  background: var(--bg-canvas);
}

.shell-header__left {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: var(--space-3);
}

.workspace-identity {
  display: flex;
  min-width: 0;
  align-items: baseline;
  gap: var(--space-2);
}

.workspace-identity span,
.workspace-identity h1 {
  overflow: hidden;
  letter-spacing: 0;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.workspace-identity__crumb {
  flex: 0 1 auto;
  color: var(--text-muted);
  font-size: var(--text-caption);
  line-height: var(--leading-caption);
}

.workspace-identity__divider {
  flex: 0 0 auto;
  color: var(--text-muted-soft);
  font-size: var(--text-caption);
  line-height: var(--leading-caption);
}

.workspace-identity h1 {
  min-width: 0;
  margin: 0;
  color: var(--text-primary);
  font-size: var(--text-h1);
  line-height: var(--leading-h1);
  font-weight: 600;
}

.mobile-nav-btn {
  display: none;
}

/* 快速跳转保留页面搜索快捷键。 */
.command-trigger {
  display: inline-flex;
  flex: none;
  align-items: center;
  gap: var(--space-2);
  min-height: 38px;
  margin-left: auto;
  padding: 0 var(--space-3);
  border: 1px solid var(--line-soft);
  border-radius: var(--radius-sm);
  color: var(--text-muted);
  background: var(--bg-surface);
  cursor: pointer;
  white-space: nowrap;
}
.command-trigger:hover { border-color: var(--line-strong); color: var(--text-primary); }
.command-trigger kbd {
  margin-left: auto;
  padding: 2px var(--space-1);
  font: var(--text-micro) var(--font-sans);
  border: 1px solid var(--line-strong);
  border-radius: var(--radius-xs);
}
.shell-header__actions {
  display: flex;
  min-width: 0;
  flex: 0 1 auto;
  max-width: 58%;
  overflow-x: auto;
  scrollbar-width: thin;
  align-items: center;
  gap: var(--space-2);
  padding-block: var(--space-1);
}

.shell-header__actions :deep(.el-button) {
  min-height: calc(var(--space-8) + var(--space-1));
  padding-inline: var(--space-3);
  margin-left: 0;
  text-decoration: none;
  flex: none;
}

.shell-main {
  min-width: 0;
  padding: var(--space-6);
}
.shell-main:has(> .workspace-tabs) { padding-top: var(--space-2); }

.shell-main:focus-visible {
  outline: calc(var(--space-1) / 2) solid var(--line-focus);
  outline-offset: calc(var(--space-1) / 2);
}

.drawer-brand {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  padding: var(--space-4);
  border-bottom: 1px solid var(--line-soft);
}
.drawer-brand .theme-switch { margin-left: auto; }

.drawer-brand strong,
.drawer-brand span {
  display: block;
}

.drawer-brand strong {
  color: var(--text-primary);
  font-weight: 600;
}

.drawer-brand span {
  color: var(--text-muted);
  font-size: var(--text-caption);
}

.drawer-nav {
  display: grid;
  gap: var(--space-3);
  padding: var(--space-4);
}

.drawer-nav__group {
  display: grid;
  gap: var(--space-1);
}

.drawer-nav__label {
  padding: 0 var(--space-3);
}

button.drawer-nav__label,
.drawer-nav__link {
  min-height: 44px;
}

.drawer-nav__link {
  padding: 0 var(--space-3);
}

:global(.admin-profile-popper) {
  padding: var(--space-2);
}

:global(.admin-profile-popper .profile-panel) {
  display: grid;
  gap: var(--space-2);
}

.drawer-logout {
  margin: var(--space-4);
}

:global(.admin-profile-popper .profile-panel__name) {
  overflow-wrap: anywhere;
  color: var(--text-primary);
  font-weight: 600;
}

:global(.admin-profile-popper .profile-panel__role) {
  display: inline-flex;
  width: fit-content;
  padding: calc(var(--space-1) / 2) var(--space-2);
  border-radius: var(--radius-sm);
  color: var(--text-primary);
  background: var(--bg-surface-strong);
  font-size: var(--text-caption);
}

:global(.admin-profile-popper .profile-panel__logout) {
  justify-content: flex-start;
}

:deep(.mobile-nav-drawer .el-drawer__body) {
  padding: 0;
}

@media (max-width: 63.9375rem) {
  .mobile-nav-btn {
    display: inline-flex;
    width: 44px;
    height: 44px;
    min-width: 44px;
    padding: 0;
  }

  .shell-header {
    padding: 0 var(--space-4);
  }

  .command-trigger {
    min-width: 44px;
    min-height: 44px;
  }

  .shell-header__actions :deep(.el-button) {
    min-width: 44px;
    min-height: 44px;
  }

  .shell-main {
    padding: var(--space-4);
  }
}

@media (max-width: 47.9375rem) {
  .shell-header {
    gap: var(--space-2);
    padding: 0 var(--space-3);
  }

  .shell-header__actions {
    max-width: 45%;
  }

  .shell-header__left {
    gap: var(--space-2);
  }

  .workspace-identity__crumb,
  .workspace-identity__divider,
  .command-trigger span,
  .command-trigger kbd {
    display: none;
  }

  .workspace-identity h1 {
    font-size: 20px;
    line-height: 28px;
  }

  .command-trigger {
    width: 44px;
    height: 44px;
    min-width: 44px;
    justify-content: center;
    padding: 0;
  }

  .shell-main {
    padding: var(--space-3);
  }
}

.admin-shell:has(> .studio-inspector.wide) { --inspector-width: clamp(350px, 30vw, 496px); }
.admin-shell:has(> .studio-inspector) .shell-content { margin-right: var(--inspector-width); }
.shell-content { min-width: 0; }
.shell-header__left { flex: 0 1 auto; }
.workspace-identity__crumb, .workspace-identity__divider { display: none; }
.shell-header { gap: var(--space-3); }
.dashboard-date {
  border-left: 1px solid var(--line-strong);
  padding-left: 16px;
  margin-left: 8px;
  color: var(--text-muted);
  font-size: 14px;
}
.shell-header:has(.video-header-actions) .shell-header__actions { max-width: 70%; }
@media (min-width: 80rem) {
  .admin-shell:not(:has(> .studio-inspector)) .command-trigger { min-width: 210px; }
}
@media (max-width: 79.9375rem) {
  .command-trigger span, .command-trigger kbd { display: none; }
  .shell-header__actions { max-width: 75%; }
}
@media (min-width: 64rem) and (max-width: 74.9375rem) {
  .admin-shell:has(> .studio-inspector) .shell-header:has(.cloud-refresh),
  .admin-shell:has(> .studio-inspector) .shell-header:has(.video-header-actions) {
    height: auto;
    flex-wrap: wrap;
    padding-block: 8px;
    row-gap: 0;
  }
  .admin-shell:has(> .studio-inspector) .shell-header:has(.cloud-refresh) .shell-header__actions,
  .admin-shell:has(> .studio-inspector) .shell-header:has(.video-header-actions) .shell-header__actions { flex-basis: 100%; max-width: 100%; }
}
@media (max-width: 63.9375rem) {
  .admin-shell:has(> .studio-inspector) .shell-content { margin-right: 0; }
  .shell-appearance, .dashboard-date { display: none; }
  .command-trigger { justify-content: center; padding: 0; }
}
@media (max-width: 47.9375rem) {
  .shell-header { height: auto; gap: 0 var(--space-2); flex-wrap: wrap; padding-block: var(--space-2); }
  .shell-header__left { max-width: calc(100% - 56px); }
  .shell-header__actions { max-width: 100%; flex-wrap: wrap; overflow: visible; }
  .shell-header__actions:not(:has(> :only-child)) { flex-basis: 100%; }
  .shell-header__actions :deep(.el-button) { padding-inline: 9px; }
  .shell-header:has(.video-header-actions) .shell-header__actions { max-width: 100%; gap: 6px; }
  .shell-header__actions:empty { display: none; }
}
@media (max-width: 24rem) {
  .shell-header:has(.video-header-actions) { position: relative; }
  .shell-header:has(.video-header-actions) .shell-header__actions {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
@media (max-height: 30rem) {
  .shell-header { position: relative; }
}
.workspace-switch, .switch-mark { display: none; }
@media (max-width: 47.9375rem) {
  .workspace-identity { position: relative; align-items: center; gap: 4px; min-height: 44px; }
  .workspace-identity .switch-mark { display: inline; color: var(--text-muted); font-size: 17px; flex-shrink: 0; }
  .workspace-switch { display: block; position:absolute; inset:0; width:100%; opacity:0; cursor:pointer; }
  .workspace-identity:focus-within { outline:2px solid var(--line-focus); }
}
</style>
