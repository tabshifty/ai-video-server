export function blockedAction(reason, browser) {
  if (reason === 'quota_exhausted') return 'quota'
  if (reason === 'needs_attention') return 'guide'
  if (reason === 'browser_down' && !browser.up) return 'browser'
  if (reason === 'login_required' || reason === 'browser_down') {
    if (!browser.up) return 'browser'
    if (!browser.logged_in) return 'login'
  }
  return 'retry'
}

export function taskLoadMessage(error) {
  const status = error?.response?.status ?? (typeof error?.code === 'number' ? error.code : undefined)
  if (status >= 500) return '任务服务暂不可用，请稍后重试'
  if (status === 401 || status === 403) return '请检查登录状态和管理权限后重试'
  const reason = error?.response?.data?.msg || error?.message || ''
  if (/[\u4e00-\u9fff]/.test(reason)) return reason
  if (status) return '任务请求未成功，请检查筛选条件后重试'
  return '无法连接任务服务，请检查网络后重试'
}
