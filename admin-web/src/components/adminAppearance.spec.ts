import { afterEach, describe, expect, it, vi } from 'vitest'
import { appearance, readAppearance, setAppearance } from './adminAppearance'
import { fixedPaths, parsePins, pinned, pinnedLinks, pinOptions, setPinned } from './base/workspacePins'
import { adminShellNavItems } from './base/commandPalette.helpers'

afterEach(() => {
  vi.unstubAllGlobals()
  setAppearance(readAppearance(null))
  setPinned(parsePins(null))
})

describe('管理后台外观与入口偏好', () => {
  it('首次使用、存储损坏和非布尔值均回退到标准深色界面', () => {
    for (const raw of [null, '[]', 'null', '{', '{"compact":"false","light":1}']) {
      expect(readAppearance(raw)).toEqual({ light: false, compact: false })
    }
  })

  it('保存两个独立开关，站点存储受限仍能切换主题', () => {
    const toggle = vi.fn()
    const root = { dataset: {} as Record<string,string>, classList: { toggle } }
    const setItem = vi.fn().mockImplementationOnce(() => { throw new Error('浏览器禁用存储') })
    vi.stubGlobal('window', { localStorage: { setItem } })
    vi.stubGlobal('document', { documentElement: root })
    setAppearance({ light: true })
    expect(root.dataset.theme).toBe('light')
    setAppearance({ compact: true })
    expect(appearance.value).toEqual({ light: true, compact: true })
    expect(toggle).toHaveBeenLastCalledWith('admin-compact', true)
    expect(readAppearance(setItem.mock.calls[1][1])).toEqual(appearance.value)
  })

  it('固定入口和可选常用入口覆盖完整的导航目录，排除重复和未知路径', () => {
    expect([...fixedPaths, ...pinOptions.map(item => item.path)].sort())
      .toEqual(adminShellNavItems.map(item => item.path).sort())
    expect(parsePins('bad')).toEqual(['/cloud-downloads','/ltx','/av-scrape'])
    expect(parsePins('[]')).toEqual([])
    setPinned(['/actors', '/actors', '/videos', '/unknown', '/ltx'])
    expect(pinned.value).toEqual(['/actors','/ltx'])
    expect(pinnedLinks.value.map(item => item.label)).toEqual(['演员管理', 'LTX 资源库'])
  })
})
