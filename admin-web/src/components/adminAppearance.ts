import { readonly, ref } from 'vue'

const key = 'video-admin-appearance-v1'
export type Appearance = { light: boolean; compact: boolean }

export function readAppearance(raw: string | null): Appearance {
  try {
    const value = JSON.parse(raw || '{}')
    return { light: value?.light === true, compact: value?.compact === true }
  } catch {
    return { light: false, compact: false }
  }
}

function load() {
  try {
    return readAppearance(window.localStorage.getItem(key))
  } catch {
    return readAppearance(null)
  }
}

const current = ref(load())
export const appearance = readonly(current)

function applyAppearance() {
  if (typeof document === 'undefined') return
  const root = document.documentElement
  root.dataset.theme = current.value.light ? 'light' : 'dark'
  root.classList.toggle('admin-compact', current.value.compact)
}

export function setAppearance(patch: Partial<Appearance>) {
  current.value = { ...current.value, ...patch }
  applyAppearance()
  try {
    window.localStorage.setItem(key, JSON.stringify(current.value))
  } catch {
    // 禁用站点存储时仍允许在本次会话中切换。
  }
}

applyAppearance()
