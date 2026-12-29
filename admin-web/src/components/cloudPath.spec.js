import { h } from 'vue'
import { renderToString } from '@vue/server-renderer'
import { describe, expect, it } from 'vitest'
import CloudPathNav from './CloudPathNav.vue'
import CloudPathText from './CloudPathText.vue'

describe('网盘路径显示', () => {
  const names = ['我的云盘', '追剧片库', '海边 (2026)', '第二季', '4K 原盘']
  const crumbs = names.map((name, i) => ({ name, id: String(i) }))

  it('浏览深目录时保留根目录、上级和当前目录，提供完整路径和返回入口', async () => {
    const html = await renderToString(h(CloudPathNav, { crumbs }))
    expect(html).toContain('我的云盘')
    expect(html).toContain('第二季')
    expect(html).toContain('aria-current="location"')
    expect(html).toContain('4K 原盘')
    expect(html).toContain('展开完整路径')
    expect(html).toContain('返回上级')
    expect(html).not.toContain('>追剧片库<')
  })

  it('根目录无上级，短路径无需省略中间层级', async () => {
    const root = await renderToString(h(CloudPathNav, { crumbs: crumbs.slice(0, 1) }))
    expect(root).not.toContain('返回上级')
    const short = await renderToString(h(CloudPathNav, { crumbs: crumbs.slice(0, 3) }))
    expect(short).toContain('追剧片库')
    expect(short).not.toContain('…')
  })

  it('配集路径可展开核对原文，预览优先保留最近两级，同名目录不合并', async () => {
    const path = names.concat('4K 原盘').join(' / ')
    const html = await renderToString(h(CloudPathText, { path }))
    expect(html).toContain('<details')
    expect(html).toContain('<summary')
    expect(html).toContain('…')
    expect(html.match(/>4K 原盘</g)).toHaveLength(2)
    expect(html).toContain('>' + path + '<')
  })

  it('只有一个目录时不拆分名称中的斜线', async () => {
    const html = await renderToString(h(CloudPathText, { path: '春/夏 合集' }))
    expect(html).toContain('>春/夏 合集<')
    expect(html).not.toContain('…')
  })
})
