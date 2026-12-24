import { readFileSync } from 'node:fs'
import { expect, it, vi } from 'vitest'
import { tvImports, tvImportLabel, tvImportPending } from '../api/tvImport'
import request from '../api/request'

vi.mock('../api/request', () => ({ default: { post: vi.fn(), get: vi.fn() } }))

it('分享凭据只在读取与确认时随请求体提交，重试只核对已有记录', () => {
  const jobs = tvImports('batch')
  const input = { link: 'https://115.com/s/abc12', password: '4321' }
  jobs.browse(input)
  jobs.receive({ ...input, item: { id: '12' } })
  jobs.retry('task')
  jobs.list()
  const base = '/admin/tv/batches/batch/imports'
  expect(request.get).toHaveBeenCalledWith(base)
  const [browse, submit, retry] = request.post.mock.calls
  expect(browse[0]).toBe(base + '/share/list')
  expect(browse[1].confirm).toBeFalsy()
  expect(submit[0]).toBe(base + '/share/receive')
  expect(submit[1]).toMatchObject({ ...input, confirm: true })
  expect(retry).toEqual([base + '/task/retry'])
})

it('云下载、转存核对和配集分开显示，失败后等待人工处理', () => {
  expect(tvImportLabel({ state: 'downloading', progress: 49.7 })).toContain('50%')
  expect(tvImportLabel({ state: 'waiting' })).toContain('转存')
  expect(tvImportLabel({ state: 'ready' })).toContain('配集')
  expect(tvImportLabel({ state: 'download_failed' })).toContain('下载')
  expect(tvImportPending({ state: 'scanning' })).toBe(true)
  for (const state of ['ready', 'download_failed', 'failed', 'expired']) {
    expect(tvImportPending({ state })).toBe(false)
  }
})

it('取消不写入，复用 115 保存目录和磁力识别，页面不持久化输入', () => {
  const source = readFileSync(new URL('./TvImportPanel.vue', import.meta.url), 'utf8')
  expect(source).toContain('CloudFolderPicker')
  expect(source).toContain('parseMagnets(')
  expect(source).toContain('确认转存')
  expect(source).toContain('确认下载')
  expect(source).not.toMatch(/localStorage|sessionStorage|router\.|window\.history/)
})
