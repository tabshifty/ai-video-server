import { onBeforeUnmount, watch } from 'vue'
import { onBeforeRouteUpdate, useRoute, useRouter } from 'vue-router'

const uuid = /^[\da-f]{8}-(?:[\da-f]{4}-){3}[\da-f]{12}$/i

export function parseListQuery(defaults, raw, choices = {}) {
  const result = { ...defaults }
  for (const key of Object.keys(defaults)) {
    const value = raw[key]
    if (typeof value !== 'string' || !value) continue
    if (key === 'page' && /^[1-9]\d{0,5}$/.test(value)) result.page = Number(value)
    else if (key === 'page_size' && ['10', '20', '50', '100'].includes(value)) result.page_size = Number(value)
    else if (key === 'archived' && value === 'true') result.archived = true
    else if (key === 'q' && value.length <= 200) result.q = value
    else if (key.endsWith('_id') && uuid.test(value)) result[key] = value
    else if (choices[key]?.includes(value)) result[key] = value
  }
  return result
}

export function serializeListQuery(defaults, current) {
  const result = {}
  for (const key of Object.keys(defaults)) {
    const value = current[key]
    if (value != null && value !== '' && value !== defaults[key]) result[key] = String(value)
  }
  return result
}

// 筛选条件可分享。滚动位置、展开项和视图仅跟随本条历史记录，不恢复批量勾选。
export function useListState(query, choices, { rows, inspected, table, keep = [], initial = {} }) {
  const route = useRoute()
  const router = useRouter()
  const path = route.path
  const defaults = { ...query }
  Object.assign(query, parseListQuery(defaults, { ...route.query, ...initial }, choices))
  const saved = history.state?.adminList
  if (saved?.path === path) {
    if (inspected && saved.id !== undefined) inspected.value = saved.id
    if (table && typeof saved.table === 'boolean') table.value = saved.table
  }

  // 仅自身同步查询时复用页面，外部深链仍按完整地址初始化。
  let target = ''
  onBeforeRouteUpdate((to, from) => {
    if (to.fullPath === target) to.meta.listKey = from.meta.listKey || from.fullPath
    else if (to.fullPath === from.meta.listKey) to.meta.listKey = Symbol('list')
  })
  watch(query, async () => {
    if (route.path !== path) return
    const params = serializeListQuery(defaults, query)
    for (const key of keep) {
      if (typeof route.query[key] === 'string') params[key] = route.query[key]
    }
    const location = { path, query: params, hash: route.hash }
    const next = router.resolve(location).fullPath
    if (next === route.fullPath) return
    target = next
    try { await router.replace(location) }
    finally { if (target === next) target = '' }
  })

  function remember() {
    if (route.path !== path || history.state?.current !== route.fullPath) return
    const adminList = { path, y: window.scrollY, id: inspected?.value, table: table?.value }
    try { history.replaceState({ ...history.state, adminList }, '') }
    catch { /* 浏览器限制历史记录写入时，仍可使用地址中的筛选条件 */ }
  }
  let timer
  function onScroll() {
    if (!timer) timer = setTimeout(() => { timer = undefined; remember() }, 120)
  }
  const stop = watch(rows, items => {
    if (!items?.length) return
    stop()
    window.scrollTo(0, saved?.path === path ? saved.y : 0)
    remember()
    window.addEventListener('scroll', onScroll, { passive: true })
  }, { flush: 'post' })
  if (inspected || table) watch([inspected, table].filter(Boolean), remember)
  onBeforeUnmount(() => {
    clearTimeout(timer)
    window.removeEventListener('scroll', onScroll)
  })
}
