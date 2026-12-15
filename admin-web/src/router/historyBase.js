export function resolveRouterHistoryBase(baseUrl = '/') {
  return baseUrl || '/'
}

// 浏览器地址包含部署目录，Vue Router 内的 fullPath 不含该目录。
export function loginURL({ pathname, search = '', hash = '' }, base) {
  const prefix = resolveRouterHistoryBase(base).replace(/\/$/, '')
  const path = pathname.slice(prefix.length)
  if (/^\/login\/?$/i.test(path)) return null
  return `${prefix}/login?redirect=${encodeURIComponent(path + search + hash)}`
}

export function returnPath(target, resolve) {
  if (typeof target === 'string' && /^\/(?![\/\\])/.test(target)) {
    const route = resolve(target)
    if (route.matched.length && !route.meta.public) return target
  }
  return '/dashboard'
}
