import { reactive, ref, shallowRef } from 'vue'
import { ltx, type Automation, type Resource, type ResourceLink, type ResourceList, type SyncSettings } from '../api/ltx'
import { formatFileSize } from './videoList.helpers'

export const states: Record<string, { label: string; tone: string }> = {
  unchecked: { label: '待查重', tone: 'neutral' },
  waiting_links: { label: '等待上游补链', tone: 'neutral' },
  available: { label: '可入库', tone: 'info' },
  matched: { label: '库中已有', tone: 'success' },
  review: { label: '待确认', tone: 'warning' },
  queued: { label: '排队中', tone: 'info' },
  downloading: { label: '下载中', tone: 'info' },
  blocked: { label: '已阻塞', tone: 'warning' },
  failed: { label: '失败', tone: 'danger' },
  linked: { label: '已关联', tone: 'success' },
  ignored: { label: '已忽略', tone: 'neutral' }
}

export const scopes: Record<string, string> = {
  today: '今日新增', new: '全部新增', history: '全部历史', covered: '已覆盖的资源', tasks: '有云下载任务',
  new_pending: '新增待处理', background_wait: '后台等待',
  history_pending: '历史待补录', daily_today: '今日自动启动', new_today: '新增今日已启动',
  history_today: '历史今日已启动', removed: '来源已移除'
}
export const runLabels = { queued:'待同步', running:'同步中', success:'已同步', unchanged:'无变化', failed:'同步失败' }
export const runTones = { queued:'info', running:'info', success:'success', unchanged:'neutral', failed:'danger' }
export const attemptLabel = (state: string) => states[state]?.label || (/[\u4e00-\u9fff]/.test(state) ? state : '状态未知')
export const statusFor = (row: Resource) => row.workflow?.state === 'downloading' && row.workflow.background_wait
  ? { label: '后台等待', tone: 'info' }
  : states[row.workflow?.state || 'unchecked'] || states.unchecked
export const canStart = (row: Resource) => row.active && row.workflow?.state === 'available'
  && row.links?.some(link => !link.error)
export const titleFor = (row: Resource) => row.title_zh || row.title || '暂无片名'
const protocols: Record<string, string> = { magnet: '磁力链', ed2k: 'ED2K' }
export const protocolLabel = (name: string) => protocols[name] || '未知协议'
export const accountHint = (value: string) => value?.length > 4 ? '尾号 ' + value.slice(-4) : '已隐藏'
export const message = (error: any, fallback: string) => error?.response?.data?.msg || (error?.message && /[\u4e00-\u9fff]/.test(error.message) ? error.message : fallback)
export const progressLabel = (value: number) => Math.min(100, Math.max(0, Math.round(value * 10) / 10)) + '%'
export const bytes = (size?: number) => size === 0 ? '0 B' : size ? formatFileSize(size) : '大小未知'

export function coverURL(value: string) {
  try {
    const url = new URL(value)
    return ['https:', 'http:'].includes(url.protocol) && !url.username && !url.password ? url.href : ''
  } catch { return '' }
}

export function sourceSummary(links?: ResourceLink[]) {
  const available = links?.filter(l => !l.error)
  if (!available?.length) return '无可用链接'
  const summary = [...new Set(available.map(l => protocolLabel(l.protocol)))].join(' / ')
  return summary + ' · ' + (available.length > 1 ? available.length + ' 个来源' : bytes(available[0].size_bytes))
}

export function automationPayload(form: Automation): Automation {
  if (!Number.isInteger(form.wait_minutes) || form.wait_minutes < 1 || form.wait_minutes > 1440) {
    throw new Error('入盘等待上限须为 1 至 1440 的整数分钟')
  }
  if (![form.concurrency, form.interval_seconds, form.reserve_gb].every(Number.isInteger)) {
    throw new Error('请填写完整的并发数、提交间隔和预留空间')
  }
  if (![form.daily_limit, form.monthly_total].every(v => Number.isInteger(v) && v >= 0 && v <= 1000000)) {
    throw new Error('每日上限和备用月总额须为 0 至 1000000 的整数')
  }
  if (![form.quota_percent, form.reserve_percent].every(Number.isInteger) ||
      form.quota_percent < 1 || form.reserve_percent < 0 || form.quota_percent + form.reserve_percent > 100) {
    throw new Error('LTX 分配比例至少为 1%，与预留比例之和不能超过 100%')
  }
  return { ...form }
}

export function syncPayload(form: SyncSettings): SyncSettings {
  const { enabled, time, proxy_enabled, proxy_url = '', clear_proxy_auth, proxy_user = '', proxy_password = '' } = form
  if (!time) throw new Error('请设置每日同步时间')
  if (proxy_enabled || proxy_url.trim()) {
    let url: URL | undefined
    try { url = new URL(proxy_url.trim()) } catch { /* 下面统一提示 */ }
    if (!url || !['http:', 'https:'].includes(url.protocol) || url.username || url.password || url.pathname !== '/' || url.search || url.hash) {
      throw new Error('请填写 HTTP 或 HTTPS 代理地址，账号和密码单独填写')
    }
  }
  const body: SyncSettings = { enabled, time, proxy_enabled, proxy_url: proxy_url.trim() }
  if (clear_proxy_auth) return { ...body, clear_proxy_auth: true }
  if (!proxy_enabled) return body
  if (!!proxy_user.trim() !== !!proxy_password) throw new Error('请同时填写代理账号和密码')
  return proxy_user.trim() ? { ...body, proxy_user: proxy_user.trim(), proxy_password } : body
}

function initialQuery() {
  return { page: 1, page_size: 20, q: '', scope: '', state: '', protocol: '', sort: 'added_at', order: 'desc' }
}
type Filters = ReturnType<typeof initialQuery>

export function listQuery(query: Filters) {
  return Object.fromEntries(Object.entries({ ...query, q: query.q.trim() }).filter(([, v]) => v !== ''))
}

export function useResourceList() {
  const query = reactive(initialQuery())
  const list = shallowRef<ResourceList>()
  const loading = ref(false)
  const error = ref('')
  let serial = 0
  async function load(changes?: Partial<Filters>) {
    const current = ++serial
    if (changes) {
      Object.assign(query, { page: 1 }, changes)
      list.value = undefined
    }
    loading.value = true
    try {
      const result = await ltx.resources(listQuery(query))
      if (current !== serial) return
      if (!result.items?.length && query.page > 1) {
        const lastPage = Math.max(1, Math.ceil(result.total_count / query.page_size))
        if (lastPage < query.page) return load({ page: lastPage })
      }
      list.value = result
      error.value = ''
    } catch (e) {
      if (current === serial) error.value = message(e, '资源库加载失败')
    } finally {
      if (current === serial) loading.value = false
    }
  }
  return { load, list, query, loading, error, reset: () => load({ ...initialQuery(), page_size: query.page_size }) }
}

export function canChooseSource(row: Resource, link: ResourceLink) {
  if (!row.active || link.error || !row.workflow) return false
  const { state, attempts, task_id } = row.workflow
  if (attempts?.some(item => item.link_id === link.id)) return false
  if (task_id) return !!row.workflow.can_change_source && ['review', 'blocked', 'failed'].includes(state)
  return ['available', 'failed', 'review'].includes(state)
}

export function metadataBusy(workflow: Resource['workflow']) {
  return ['等待', '执行中'].includes(workflow?.scrape_state || '')
    || ['待翻译', '待补译', '翻译中'].includes(workflow?.translation_state || '')
}

export function canTranslate(workflow: Resource['workflow']) {
  return workflow?.state === 'linked' && ['成功', '部分成功'].includes(workflow.scrape_state || '')
    && !metadataBusy(workflow)
}
