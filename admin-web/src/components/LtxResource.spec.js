import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { readFileSync } from 'node:fs'
import { compileScript, parse } from '@vue/compiler-sfc'
import { transformSync } from 'esbuild'
import * as vue from 'vue'
import * as api from '../api/ltx'
import * as helpers from '../views/ltx'
import * as video from '../views/videoList.helpers'
import * as date from '../utils/dateTime'
import request from '../api/request'
const { createRenderer, h, nextTick } = vue
const ElMessageBox = { confirm: vi.fn() }
const { descriptor } = parse(readFileSync(new URL('./LtxResource.vue', import.meta.url), 'utf8'))
const script = compileScript(descriptor, { id: 'ltx-test', inlineTemplate: true })
const client = { exports: {} }
const modules = {
  vue, '../api/ltx': api, '../views/ltx': helpers, '../views/videoList.helpers': video, '../utils/dateTime': date,
  'element-plus': { ElMessageBox, ElMessage: { success: vi.fn(), error: vi.fn() } },
  '@element-plus/icons-vue': { Refresh: {} }
}
// Vitest 的 Node 环境默认将页面编译为服务端渲染版本，这里需运行客户端事件。
const code = transformSync(script.content, { loader: 'ts', format: 'cjs' }).code
new Function('require', 'module', 'exports', code)(name => {
  if (name.endsWith('.vue')) return () => null
  if (!(name in modules)) throw new Error(name)
  return modules[name]
}, client, client.exports)
const LtxResource = client.exports.default

vi.mock('../api/request', () => ({ default: { get: vi.fn(), post: vi.fn() } }))

// 使用 Vue 自带渲染器操作实际模板中的按钮，保留每次刷新后的禁用和可见状态。
const node = (type, text = '') => ({ type, text, props: {}, children: [] })
function remove(el) {
  if (el.parent) el.parent.children.splice(el.parent.children.indexOf(el), 1)
}
const renderer = createRenderer({
  createElement: type => node(type),
  createText: text => node('text', text),
  createComment: () => node('comment'),
  setText(el, text) { el.text = text },
  setElementText(el, text) { el.text = text },
  parentNode: el => el.parent,
  nextSibling: el => el.parent?.children[el.parent.children.indexOf(el) + 1],
  insert(el, parent, anchor) {
    remove(el)
    parent.children.splice(anchor ? parent.children.indexOf(anchor) : parent.children.length, 0, el)
    el.parent = parent
  },
  remove,
  patchProp(el, key, prev, value) { el.props[key] = value }
})

const content = el => el.text + el.children.map(content).join('')
const all = el => [el, ...el.children.flatMap(all)]
let app
let root
let resource
const flush = async () => { await new Promise(resolve => setTimeout(resolve, 0)); await nextTick() }
const buttons = label => all(root).filter(el => el.type === 'button' && content(el).trim() === label)

async function mount(workflow) {
  root = node('root')
  resource = { id: 8, code: 'ABC-0001', links: [], active: true, workflow: { revision: 2, ...workflow } }
  request.get.mockImplementation(async () => resource)
  app = renderer.createApp(LtxResource, { id: 8 })
  for (const tag of ['button', 'input', 'image', 'icon', 'skeleton', 'alert']) {
    app.component('el-' + tag, (attrs, { slots }) => h(tag, attrs, slots.default?.()))
  }
  app.component('el-drawer', (attrs, { slots }) => attrs.modelValue && h('section', [slots.header?.(), slots.default?.()]))
  app.mount(root)
  await flush()
}

beforeEach(() => {
  vi.stubGlobal('window', { setInterval, clearInterval })
  ElMessageBox.confirm.mockResolvedValue('confirm')
})
afterEach(() => {
  app?.unmount()
  vi.unstubAllGlobals()
  vi.resetAllMocks()
})

describe('LTX 资源核对交互', () => {
  it('等待补链时说明恢复条件，保留忽略，不提供重试或入库', async () => {
    await mount({ state: 'waiting_links' })
    expect(helpers.statusFor(resource)).toEqual({ label: '等待上游补链', tone: 'neutral' })
    expect(content(root)).toContain('不占用')
    expect(content(root)).toContain('自动入库')
    expect(content(root)).not.toContain('未知协议')
    expect(buttons('忽略资源')).toHaveLength(1)
    expect(buttons('重新核对并重试')).toHaveLength(0)
    expect(buttons('一键入 115 并关联')).toHaveLength(0)
    expect(request.post).not.toHaveBeenCalled()
  })

  it('两个文件无默认选择，取消不会绑定，双击只提交选中的候选一次', async () => {
    await mount({ state: 'review', task_id: 9, candidates: [
      { id: 'first', size: 1000000000, path: '目录/上.mp4' },
      { id: 'second', size: 999999999, path: '目录/下.mp4' }
    ] })
    expect(buttons('关联此正片')).toHaveLength(2)
    expect(request.post).not.toHaveBeenCalled()
    ElMessageBox.confirm.mockRejectedValueOnce('cancel')
    await buttons('关联此正片')[0].props.onClick()
    await flush()
    expect(request.post).not.toHaveBeenCalled()
    request.post.mockImplementation(async () => {
      resource = { ...resource, workflow: { state: 'linked', revision: 3, video_id: 'video1' } }
    })
    const confirm = buttons('关联此正片')[1].props.onClick
    await Promise.all([confirm(), confirm()])
    await flush()
    expect(request.post).toHaveBeenCalledTimes(1)
    expect(request.post).toHaveBeenCalledWith('/admin/ltx/resources/8/action', { action: 'bind', revision: 2, candidate_id: 'second' }, expect.anything())
    expect(buttons('关联此正片')).toHaveLength(0)
    expect(buttons('查看影片并试播')).toHaveLength(1)
  })

  it('旧版本确认失败显示刷新提示，刷新后采用另一管理员的忽略决定', async () => {
    await mount({ state: 'review', matches: [{ id: 'old', title: '相似片名', reason: '文件名相似' }] })
    request.post.mockRejectedValueOnce(new Error('资源状态已变化，请刷新'))
    await buttons('确认已有此片')[0].props.onClick()
    await flush()
    expect(all(root).find(el => el.type === 'alert').props.title).toContain('请刷新')
    resource = { ...resource, workflow: { state: 'ignored', revision: 3 } }
    await buttons('刷新')[0].props.onClick()
    await flush()
    expect(buttons('确认已有此片')).toHaveLength(0)
    expect(buttons('恢复并查重')).toHaveLength(1)
    expect(request.post).toHaveBeenCalledTimes(1)
  })

  it('补译简介只提交当前字段，不触发下载、重刮或标题翻译', async () => {
    const fields = { title: { source: '原文', translated: '保留的标题', state: '成功' }, overview: { source: '概要', state: '失败' } }
    await mount({ state: 'linked', video_id: 'video2', scrape_state: '成功', translation_state: '部分成功', fields })
    request.post.mockImplementation(async () => {
      resource = { ...resource, workflow: { ...resource.workflow, fields: { ...fields, overview: { source: '概要', translated: '新的简介', state: '成功' } } } }
    })
    await buttons('只补译简介')[0].props.onClick()
    await flush()
    expect(request.post).toHaveBeenCalledTimes(1)
    expect(request.post).toHaveBeenCalledWith('/admin/ltx/resources/8/action', { action: 'translate', field: 'overview', revision: 2 }, expect.anything())
    expect(content(root)).toContain('保留的标题')
    expect(content(root)).toContain('新的简介')
    expect(buttons('一键入 115 并关联')).toHaveLength(0)
  })
})
