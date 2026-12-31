import { describe, expect, it } from 'vitest'
import { readFileSync } from 'node:fs'
import { searchMenuItems } from '../components/base/commandPalette.helpers'
import { parseListQuery, serializeListQuery } from '../router/listState'
import { blockedAction, taskLoadMessage } from './recovery'

const source = name => readFileSync(new URL(name + '.vue', import.meta.url), 'utf8')

describe('管理后台操作连续性', () => {
  it('仅恢复白名单查询，分页合法，默认参数不污染地址', () => {
    const defaults = { page: 1, page_size: 20, q: '', status: '', archived: false }
    const result = parseListQuery(defaults, {
      page: '-1', page_size: '50', archived: 'true', status: 'invalid', q: '浪潮', token: '忽略'
    }, { status: ['running'] })
    expect(result).toEqual({ ...defaults, page_size: 50, q: '浪潮', archived: true })
    expect(serializeListQuery(defaults, result)).toEqual({ page_size: '50', archived: 'true', q: '浪潮' })
    expect(parseListQuery(defaults, { page: '1e8', page_size: '500', q: ['1','2'] })).toEqual(defaults)
    expect(serializeListQuery(defaults, { ...defaults, page: 5, status: 'running' })).toEqual({ page: '5', status: 'running' })
  })
  it.each([['转码任务','/tasks'],['任务','/tasks'],['短视频合集','/collections'],['播放日志','/settings?tab=playback'],['系统日志','/settings?tab=logs'],['孤儿文件','/toolbox/orphan-files'],['未恢复','/tasks?status=unresolved']])('%s 可精确跳转', (word, target) => {
    expect(searchMenuItems(word)[0]?.path).toBe(target)
  })
  it('按阻塞原因给出恢复入口，已重新登录时仍可重试', () => {
    expect(blockedAction('login_required', { up: true, logged_in: false })).toBe('login')
    expect(blockedAction('login_required', { up: true, logged_in: true })).toBe('retry')
    expect(blockedAction('quota_exhausted', {})).toBe('quota')
    expect(blockedAction('browser_down', { up: false })).toBe('browser')
    expect(blockedAction('needs_attention', {})).toBe('guide')
    expect(taskLoadMessage({ code: 503, message: 'request failed' })).toContain('暂不可用')
    expect(taskLoadMessage({ response: { status: 503 }, message: 'Request failed' })).toContain('暂不可用')
    expect(taskLoadMessage({ response: { data: { msg: '任务未找到' } } })).toBe('任务未找到')
  })
  it('保护设置防止离开丢失，窄屏保留未保存提示', () => {
    const guard = source('CloudGuard')
    expect(guard).toContain('onBeforeRouteLeave')
    expect(guard).toContain('beforeunload')
    expect(guard).not.toMatch(/\.actions span\s*\{\s*display:\s*none/)
  })
})
