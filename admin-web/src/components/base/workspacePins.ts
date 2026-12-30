import { computed, readonly, shallowRef } from 'vue'
import { adminShellNavItems } from './commandPalette.helpers'

export const fixedPaths = ['/dashboard', '/videos', '/upload', '/tasks', '/toolbox', '/settings']
export const pinOptions = adminShellNavItems.filter(item => !fixedPaths.includes(item.path))
const key = 'admin-workspace-pins-v1'

export function parsePins(raw: string | null): string[] {
  try {
    const saved = JSON.parse(raw || 'null')
    if (Array.isArray(saved)) return [...new Set<string>(saved)].filter(path => pinOptions.some(o => o.path === path))
  } catch {
    // 存储异常时恢复默认常用入口。
  }
  return ['/cloud-downloads', '/ltx', '/av-scrape']
}

function loadPins() {
  try { return parsePins(localStorage.getItem(key)) }
  catch { return parsePins(null) }
}

const paths = shallowRef(loadPins())
export const pinned = readonly(paths)
export const pinnedLinks = computed(() => paths.value.map(path => pinOptions.find(o => o.path === path)!))

export function setPinned(next: string[]) {
  paths.value = parsePins(JSON.stringify(next))
  try {
    localStorage.setItem(key, JSON.stringify(paths.value))
  } catch {
    // 浏览器禁止站点存储时仍可在本次会话内使用。
  }
}
