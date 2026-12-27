import { beforeEach, describe, expect, it, vi } from 'vitest'
import { searchMenuItems } from '../components/base/commandPalette.helpers'
import request from '../api/request'
import { ltx } from '../api/ltx'
import { accountHint, attemptLabel, automationPayload, canChooseSource, canStart, canTranslate, coverURL, listQuery, sourceSummary, statusFor, syncPayload, useResourceList } from './ltx'

vi.mock('../api/request', () => ({ default: { get: vi.fn(), put: vi.fn(), post: vi.fn() } }))
beforeEach(() => vi.clearAllMocks())

describe('LTX 设置', () => {
  it('从采集与导入以及命令面板找到资源库', () => {
    expect(searchMenuItems('ltx')[0]).toMatchObject({ path: '/ltx', groupKey: 'ingest', title: 'LTX 资源库' })
  })

  it('入盘等待上限按整分钟保存，保留原有开关和按秒设置的提交间隔', () => {
    const form = { auto_history: true, auto_new: false, auto_translate: true, concurrency: 2, interval_seconds: 30, reserve_gb: 0,
      daily_limit: 0, monthly_total: 0, quota_percent: 60, reserve_percent: 30 }
    for (const wait_minutes of [1, 8, 1440]) {
      ltx.saveAutomation(automationPayload({ ...form, wait_minutes }))
      expect(request.post).toHaveBeenLastCalledWith('/admin/ltx/settings', { ...form, wait_minutes })
    }
    for (const wait_minutes of [null, undefined, 0, -1, 1.5, 1441]) {
      expect(() => automationPayload({ ...form, wait_minutes })).toThrow(/入盘等待上限/)
    }
  })

  it('新增和历史共用日上限，自动分摊与手动收紧均保留月预算及预留比例', () => {
    const form = { auto_history: true, auto_new: true, auto_translate: true, concurrency: 2, interval_seconds: 30, reserve_gb: 0,
      wait_minutes: 15, daily_limit: 0, monthly_total: 0, quota_percent: 60, reserve_percent: 30 }
    for (const extra of [{}, { daily_limit: 8, monthly_total: 1000 }, { quota_percent: 100, reserve_percent: 0 }]) {
      ltx.saveAutomation(automationPayload({ ...form, ...extra }))
      expect(request.post).toHaveBeenLastCalledWith('/admin/ltx/settings', { ...form, ...extra })
    }
    for (const extra of [{ daily_limit: -1 }, { daily_limit: null }, { monthly_total: 1.5 }, { monthly_total: 1000001 },
      { quota_percent: 0 }, { quota_percent: 71 }, { reserve_percent: 40.1 }, { reserve_percent: -1 }]) {
      expect(() => automationPayload({ ...form, ...extra })).toThrow()
    }
  })

  it('测试或保存代理不带回显标记，留空不重写已有凭据，清除时不再传密码', () => {
    const saved = { enabled: true, time: '09:00', proxy_enabled: true, proxy_url: 'http://localhost:1234', has_proxy_auth: true }
    const form = { ...saved, proxy_user: '', proxy_password: '', clear_proxy_auth: false }
    const body = syncPayload(form)
    expect(body).toEqual({ enabled: true, time: '09:00', proxy_enabled: true, proxy_url: saved.proxy_url })
    ltx.testSync(body)
    ltx.saveSync(body)
    expect(request.post).toHaveBeenCalledWith('/admin/ltx/sync-test', body, expect.any(Object))
    expect(request.put).toHaveBeenCalledWith('/admin/ltx/sync-settings', body)
    expect(syncPayload({ ...form, proxy_user: 'a', proxy_password: 'b', clear_proxy_auth: true }))
      .toEqual({ ...body, clear_proxy_auth: true })
    expect(() => syncPayload({ ...form, proxy_url: 'http://a:b@localhost' })).toThrow()
    expect(() => syncPayload({ ...form, proxy_user: 'a' })).toThrow()
  })

  it('目录核对和保存分别执行，只提交核对后的字符串编号，不能替换路径', () => {
    const account = '12345678'
    const id = '9876543210123456789'
    ltx.checkTarget()
    ltx.saveTarget({ account, id, path: '不可信路径', missing: false })
    ltx.saveTarget({ account, id: '', missing: true })
    expect(request.post.mock.calls.map(args => args.slice(0, 2))).toEqual([
      ['/admin/ltx/target/check', {}],
      ['/admin/ltx/target/save', { account, id, create: false }],
      ['/admin/ltx/target/save', { account, id: '', create: true }]
    ])
    expect(accountHint(account)).not.toContain(account)
    expect(accountHint(account)).toContain('5678')
    expect(accountHint('12')).not.toContain('12')
  })
})

describe('LTX 浏览、查重和入库', () => {
  it('组合条件只发送选定字段，空条件不改变默认范围', () => {
    const filters = { q: '  ABC  ', page: 2, page_size: 20, scope: 'history', state: 'review', protocol: '', sort: 'score', order: 'desc' }
    expect(listQuery(filters)).toEqual({ q: 'ABC', page: 2, page_size: 20, scope: 'history', state: 'review', sort: 'score', order: 'desc' })
  })

  it('切换范围后迟到的旧结果不能改写列表，变更条件重置页码', async () => {
    let finish
    request.get.mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
    request.get.mockResolvedValueOnce({ items: [{ code: 'NEW' }], total_count: 1 })
    const { load, list, query } = useResourceList()
    const old = load({ page: 3 })
    await load({ state: 'review' })
    finish({ items: [{ code: 'OLD' }], total_count: 80 })
    await old
    expect(query.page).toBe(1)
    expect(query.state).toBe('review')
    expect(list.value.items).toEqual([{ code: 'NEW' }])
    expect(request.get).toHaveBeenLastCalledWith('/admin/ltx/resources', expect.objectContaining({ params: expect.objectContaining({ state: 'review', page: 1 }) }))
  })

  it('云下载达到等待上限后转为后台等待，不能重新提交或抢先换源', () => {
    const link = { id: 12, protocol: 'magnet', error: '' }
    const row = { active: true, links: [link], workflow: { state: 'downloading', task_id: 9 } }
    expect(statusFor(row).label).toBe('下载中')
    row.workflow.background_wait = true
    expect(statusFor(row).label).toBe('后台等待')
    expect(canStart(row)).toBe(false)
    expect(canChooseSource(row, link)).toBe(false)
    row.workflow.state = 'linked'
    expect(statusFor(row).label).toBe('已关联')
  })

  it('仅允许未关联且有可用来源的资源发起下载', () => {
    const row = { active: true, links: [{protocol: 'magnet', error: ''}] }
    expect(statusFor(row).label).toBe('待查重')
    expect(canStart(row)).toBe(false)
    expect(canStart({ ...row, workflow: { state: 'available' } })).toBe(true)
    for (const state of ['matched', 'review', 'ignored', 'linked', 'queued', 'downloading', 'blocked', 'failed']) {
      expect(canStart({ ...row, workflow: { state } })).toBe(false)
    }
    expect(canStart({ ...row, workflow: { state: 'available' }, active: false })).toBe(false)
    expect(canStart({ ...row, workflow: { state: 'available' }, links: [{ error: '坏链接' }] })).toBe(false)
    expect(sourceSummary(row.links)).toContain('磁力')
    expect(sourceSummary([{ protocol: 'ed2k', size_bytes: 1024 ** 3 }])).toContain('GiB')
    expect(sourceSummary([])).toContain('无可用')
  })

  it('不加载附带凭据、非网络协议或本地路径的上游图片', () => {
    for (const src of ['javascript:alert(1)', 'file:///tmp/file', '/admin/secret', 'https://a:b@example.com/a.jpg', '']) {
      expect(coverURL(src)).toBe('')
    }
    expect(coverURL('https://example.com/a.jpg')).toBe('https://example.com/a.jpg')
  })

  it('只有可入库、来源待选或明确失败时才提供未尝试链接，下载后只处理正片候选', () => {
    const link = { id: 2, error: '' }
    const check = (state, extra) => canChooseSource({ active: true, workflow: { state, ...extra } }, link)
    for (const state of ['available', 'review', 'failed']) expect(check(state)).toBe(true)
    for (const state of ['ignored', 'downloading', 'blocked', 'queued', 'matched', 'linked']) expect(check(state)).toBe(false)
    for (const state of ['review', 'blocked', 'failed']) {
      expect(check(state, { task_id: 1 })).toBe(false)
      expect(check(state, { task_id: 1, can_change_source: true })).toBe(true)
      expect(check(state, { task_id: 1, can_change_source: true, attempts: [{ link_id: 2 }] })).toBe(false)
    }
    expect(check('downloading', { task_id: 1, can_change_source: true })).toBe(false)
    expect(attemptLabel('linked')).toBe('已关联')
    expect(attemptLabel('matched')).toBe('库中已有')
    expect(attemptLabel('等待恢复')).toBe('等待恢复')
    expect(check('failed', { attempts: [{ link_id: 2 }] })).toBe(false)
    expect(check('failed', { attempts: [{ link_id: 1 }] })).toBe(true)
  })

  it('补译要求已有 JAVStash 原文，待确认及工作中的任务不能重复提交', () => {
    const ok = { state: 'linked', scrape_state: '成功', translation_state: '部分成功' }
    expect(canTranslate(ok)).toBe(true)
    expect(canTranslate({ ...ok, scrape_state: '部分成功' })).toBe(true)
    for (const scrape_state of ['等待', '执行中', '待核对', '失败', '待补排']) expect(canTranslate({ ...ok, scrape_state })).toBe(false)
    for (const translation_state of ['待补译', '翻译中']) expect(canTranslate({ ...ok, translation_state })).toBe(false)
    expect(canTranslate({ ...ok, state: 'matched' })).toBe(false)
  })

  it('看片使用现有影片详情里的中文发行资料，保留本地和 115 类型，播放地址交由现有播放器处理', async () => {
    const detail = { id: 'id1', title: '原视频', description: '简介', play_url: '私有地址', duration: 92 }
    request.get.mockResolvedValueOnce({ ...detail, cloud_only: true, av: { title: '中文标题', overview: '中文简介', code: 'AA-1' } })
    const item = await ltx.video('id1')
    expect(item).toMatchObject({ id: 'id1', title: '中文标题', description: '中文简介', code: 'AA-1', cloud_only: true, duration_seconds: 92 })
    expect(item).not.toHaveProperty('play_url')
    expect(request.get).toHaveBeenCalledWith('/videos/id1')
    request.get.mockResolvedValueOnce(detail)
    expect(await ltx.video('id1')).toMatchObject({ title: '原视频', description: '简介' })
  })

  it('当前页操作后变空能返回最后一页，清除条件保留每页行数', async () => {
    const { load, reset, query, list } = useResourceList()
    request.get.mockResolvedValueOnce({ items: [], total_count: 26 })
      .mockResolvedValueOnce({ items: [{ id: 26 }], total_count: 26 })
    await load({ page: 3, page_size: 20, scope: 'new_pending', q: 'XX', state: 'review' })
    expect(query).toMatchObject({ page: 2, page_size: 20, q: 'XX', scope: 'new_pending', state: 'review' })
    expect(list.value.items[0].id).toBe(26)
    request.get.mockResolvedValueOnce({ items: [], total_count: 0 })
    await reset()
    expect(query).toMatchObject({ page: 1, page_size: 20, q: '', scope: '', state: '' })
  })

  it('操作只提交当前版本和候选编号，预览令牌不进入绑定请求', async () => {
    const row = { id: 48, workflow: { revision: 7 } }
    ltx.action(row, { action: 'ingest', link_id: 120 })
    ltx.action(row, { action: 'translate', field: 'overview' })
    ltx.action(row, { action: 'correct', code: 'ABC-001' })
    ltx.action(row, { action: 'match', video_id: 'v1' })
    request.post.mockResolvedValueOnce({ token: 'preview-id' })
    const result = await ltx.preview(row, 'file1')
    expect(result).toBe('/admin/cloud-drive/preview/preview-id/index.m3u8')
    ltx.action(row, { action: 'bind', candidate_id: 'file1' })
    const url = '/admin/ltx/resources/48/'
    expect(request.post.mock.calls.map(args => args.slice(0, 2))).toEqual([
      [url + 'action', { revision: 7, action: 'ingest', link_id: 120 }],
      [url + 'action', { revision: 7, action: 'translate', field: 'overview' }],
      [url + 'action', { revision: 7, action: 'correct', code: 'ABC-001' }],
      [url + 'action', { revision: 7, action: 'match', video_id: 'v1' }],
      [url + 'preview', { revision: 7, candidate_id: 'file1' }],
      [url + 'action', { revision: 7, action: 'bind', candidate_id: 'file1' }]
    ])
  })
})
