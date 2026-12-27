export const DEFAULT_IMAGE_ACTIVE = '1'

export function resolveImagePreviewUrl(item, ownedUrls = {}) {
  return item?.view_url
    || item?.url
    || item?.thumbnail_url
    || ownedUrls?.[item?.id]
    || ''
}

export function revokeImagePreviewUrls(urlMap, revoke = (value) => URL.revokeObjectURL(value)) {
  for (const value of Object.values(urlMap || {})) {
    if (value) revoke(value)
  }
  return {}
}

export function normalizeImageViewSnapshot(snapshot) {
  const hasActive = snapshot !== null && snapshot !== undefined && Object.hasOwn(snapshot, 'active')
  const active = hasActive && typeof snapshot.active === 'string' && ['', '0', '1'].includes(snapshot.active)
    ? snapshot.active
    : DEFAULT_IMAGE_ACTIVE

  return {
    q: String(snapshot?.q || ''),
    status: String(snapshot?.status || ''),
    active,
    actor_id: String(snapshot?.actor_id || ''),
    collection_id: String(snapshot?.collection_id || ''),
    viewMode: snapshot?.viewMode === 'list' ? 'list' : 'grid'
  }
}

export function createImageBuiltInViews(defaultActive = DEFAULT_IMAGE_ACTIVE, defaultViewMode = 'grid') {
  const snapshot = (status) => normalizeImageViewSnapshot({
    status,
    active: defaultActive,
    viewMode: defaultViewMode
  })

  return [
    { id: 'builtin-all', label: '全部图片', builtIn: true, snapshot: snapshot('') },
    { id: 'builtin-ready', label: '可用', builtIn: true, snapshot: snapshot('ready') },
    { id: 'builtin-failed', label: '失败', builtIn: true, snapshot: snapshot('failed') }
  ]
}

export function hasImageActiveFilters(snapshot) {
  return String(snapshot?.q || '').trim() !== ''
    || String(snapshot?.status || '') !== ''
    || String(snapshot?.active) !== DEFAULT_IMAGE_ACTIVE
    || String(snapshot?.actor_id || '') !== ''
    || String(snapshot?.collection_id || '') !== ''
}

// 默认仅启用。只有不限定启用状态、关键词和其他条件时才是全库。
export function imageTotalScope(query) {
  const filtered = hasImageActiveFilters({ ...query, active: DEFAULT_IMAGE_ACTIVE })
  const active = { '1': '仅启用', '0': '仅停用' }[query.active]
  if (filtered) return active ? `筛选结果·${active}` : '筛选结果·全部页'
  return active ? `${active}·全部页` : '全库'
}
