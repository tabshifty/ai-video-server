import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'

const css = readFileSync(new URL('./theme.css', import.meta.url), 'utf8')
const overrides = readFileSync(new URL('./element-overrides.css', import.meta.url), 'utf8')
const mainSource = readFileSync(new URL('../main.js', import.meta.url), 'utf8')
const sectionCard = readFileSync(new URL('../components/base/SectionCard.vue', import.meta.url), 'utf8')
const emptyState = readFileSync(new URL('../components/base/EmptyState.vue', import.meta.url), 'utf8')
const bulkActionBar = readFileSync(new URL('../components/base/BulkActionBar.vue', import.meta.url), 'utf8')
const VIEW_HEX_AUDIT_TARGETS = [
  '../views/Dashboard.vue',
  '../views/SystemSettings.vue',
  '../views/Toolbox.vue',
  '../views/ToolboxArchiveImport.vue',
  '../views/ToolboxOrphanFiles.vue',
  '../views/UserManage.vue',
  '../views/TaskMonitor.vue',
  '../views/IPTVManage.vue',
  '../views/CollectionManage.vue',
  '../views/ActorManage.vue',
  '../components/UploadProgress.vue',
  '../views/ScrapePreview.vue',
  '../views/AVManualScrape.vue',
  '../views/ImageCollectionManage.vue',
  '../views/VideoList.vue',
  '../views/ImageManage.vue',
  '../views/VideoUpload.vue'
]
const roseHexPatterns = [/#881337/i, /#be123c/i, /#7f1d1d/i]
const dashboardLegacyPatterns = [/#2563eb/i, /#eff6ff/i, /#64748b/i, /#e2e8f0/i, /#cad8f5/i, /#e11d48/i, /#fda4af/i]
const densityTokenContracts = [
  {
    density: 'compact',
    tokens: [
      ['--control-height', '36px'],
      ['--table-head-height', '40px'],
      ['--table-row-height', '44px'],
      ['--media-row-height', '56px'],
      ['--section-padding', '16px']
    ]
  },
  {
    density: 'monitor',
    tokens: [
      ['--control-height', '36px'],
      ['--table-head-height', '40px'],
      ['--table-row-height', '48px'],
      ['--media-row-height', '48px'],
      ['--section-padding', '16px']
    ]
  },
  {
    density: 'form',
    tokens: [
      ['--control-height', '40px'],
      ['--section-padding', '24px']
    ]
  }
]

describe('theme tokens', () => {
  it('locks the final admin geometry and semantic palette', () => {
    expect(css).toContain('--admin-sidebar-width: 224px')
    expect(css).toContain('--admin-sidebar-collapsed-width: 56px')
    expect(css).toContain('--admin-header-height: 68px')
    expect(css).toContain('--muted: #a2a8b1')
    expect(css).toContain('--success-600: #4fd398')
    expect(css).toContain('--warning-600: #f9bc62')
    expect(css).toContain('--danger-600: var(--error-text)')
    expect(css).toContain('--error-text: #ff796e')
    expect(css).toContain('--info-600: #69b7ff')
    expect(css).toMatch(/\[data-density="compact"\][\s\S]*--control-height:\s*36px/)
    expect(css).toMatch(/\[data-density="monitor"\][\s\S]*--table-row-height:\s*48px/)
    expect(css).toMatch(/\[data-density="form"\][\s\S]*--control-height:\s*40px/)
    expect(css).toMatch(/--radius-sm:\s*8px/)
    expect(css).toMatch(/--radius-md:\s*10px/)
    expect(css).toMatch(/--radius-lg:\s*12px/)
    expect(css).toMatch(/--radius-xl:\s*16px/)
  })

  it('exports the approved admin shell and semantic tokens', () => {
    expect(css).toContain('--admin-sidebar-width: 224px')
    expect(css).toContain('--admin-sidebar-collapsed-width: 56px')
    expect(css).toContain('--admin-header-height: 68px')
    expect(css).toContain('--canvas: #101215')
    expect(css).toContain('--bg-canvas: var(--canvas)')
    expect(css).toContain('--ink: #f2f3f5')
    expect(css).toContain('--text-primary: var(--ink)')
    expect(css).toContain('--primary: #ffb553')
    expect(css).toContain('--on-primary: #201607')
    expect(css).toContain('--primary-strong: #ffc36f')
  })

  it('fills the whole primary scale so Element hover states follow the amber palette', () => {
    for (const level of ['1', '2', '3', '4', '5', '6', '7', '8', '9']) {
      expect(css).toContain(`--el-color-primary-light-${level}:`)
    }
    expect(css).toContain('--el-color-primary-dark-2: var(--primary-strong)')
    expect(css).not.toMatch(/--el-color-primary-light-3:\s*#79bbff/i)
    expect(css).toContain('--el-input-focus-border-color: var(--ink)')
    expect(css).toContain('--el-input-hover-border-color: var(--ink)')
    expect(css).toContain('--el-text-color-placeholder: var(--text-muted)')
    expect(css).toContain('--primary-text: #a35800')
  })

  it('默认使用石墨画布，浅色主题与系统浮层共享映射', () => {
    expect(css).toMatch(/:root\s*\{\s*color-scheme: dark;/)
    expect(css).toContain(':root[data-theme="light"]')
    expect(css).toContain('--bg-sidebar: #191b1f')
    expect(css).toContain('--el-bg-color-overlay: var(--bg-surface)')
    expect(css).not.toMatch(/#ff385c|#ff8a9e/i)
  })

  it('保留消息框的组件宽度上限，长提示可以收缩换行', () => {
    expect(overrides).not.toMatch(/\.el-message-box\s*(?:,[^{]+)?\{[^}]*max-width\s*:/)
    expect(overrides).toMatch(/\.el-message\s*\{[^}]*max-width:\s*min\(420px,/)
    expect(overrides).toMatch(/\.el-message__content\s*\{[^}]*min-width:\s*0\b/)
  })

  it('对话框只在分区内留白，长表单在正文滚动并保留操作区', () => {
    const dialog = overrides.match(/\.el-dialog\s*\{([^}]*)\}/)?.[1] || ''
    expect(dialog).toContain('--el-dialog-padding-primary: 0px')
    expect(dialog).toContain('max-width: calc(100vw - var(--space-8))')
    expect(dialog).toContain('max-height: calc(100dvh')
    expect(dialog).toContain('flex-direction: column')
    expect(overrides).toMatch(/\.el-dialog__body\s*\{[^}]*overflow:\s*auto/)
    expect(overrides).toMatch(/\.el-dialog__header\.show-close\s*\{[^}]*padding-right:/)
    expect(overrides).toMatch(/\.el-dialog__footer[^{]*\{[^}]*flex-wrap:\s*wrap/)
  })

  it('长标题、文件名和错误详情在浮层内换行，保留小屏边距', () => {
    expect(overrides).toMatch(/\.el-popper\.is-dark[^{]*\{[^}]*max-width:\s*min\(420px,[^}]*overflow-wrap:\s*anywhere/)
    expect(overrides).toMatch(/\.el-message-box__title[^{]*\{[^}]*max-height:[^}]*overflow:\s*auto/)
    expect(overrides).toMatch(/\.el-message-box__content\s*\{[^}]*overflow:\s*auto/)
  })

  it('uses plain selectors for Element state overrides that :where() could not win', () => {
    expect(overrides).toContain('.el-button--primary:hover,')
    expect(overrides).toContain('.el-input__wrapper.is-focus,')
    expect(overrides).toContain('.el-card {\n  --el-card-border-radius: var(--radius-md);')
    expect(overrides).toContain('.el-tag {\n  --el-tag-border-radius: var(--radius-xs);')
    expect(overrides).not.toContain(':where(.el-button--primary)')
  })

  it('keeps semantic link buttons coloured while darkening default inline links', () => {
    const linkRule = overrides.slice(overrides.indexOf('.el-button.is-link:not(.is-disabled)'))
    expect(linkRule).toContain(':not(.el-button--success)')
    expect(linkRule).toContain(':not(.el-button--warning)')
    expect(linkRule).toContain(':not(.el-button--danger)')
    expect(linkRule).toContain(':not(.el-button--info)')
    expect(overrides).toContain('color: var(--primary-text);')
  })

  it('never neutralises typed semantic buttons when restyling the default button', () => {
    expect(overrides).toContain(".el-button:not([class*='el-button--']):not(.is-text):not(.is-link)")
    expect(overrides).not.toContain('.el-button:not(.el-button--primary):not(.is-text):not(.is-link)')
    for (const type of ['success', 'warning', 'danger', 'info']) {
      expect(overrides).not.toContain(`.el-button--${type} {`)
    }
    expect(css).toContain('--primary-soft: #302820')
    expect(css).toContain('--primary-disabled: #896642')
  })

  it('scopes compact sizing instead of applying it to every form', () => {
    expect(css).toContain('[data-density="compact"]')
    expect(css).toContain('[data-density="monitor"]')
    expect(css).toContain('[data-density="form"]')
    expect(overrides).toContain('min-width: 44px')
    expect(overrides).toContain('.el-button.is-circle')
    expect(overrides).toContain('.el-checkbox')
    expect(overrides).not.toMatch(/^:where\(\.el-button\)\s*\{[^}]*min-height:\s*32px/m)
  })

  it.each(densityTokenContracts)('exports every $density density token', ({ density, tokens }) => {
    const densityRule = css.match(new RegExp(`\\[data-density="${density}"\\]\\s*\\{([^}]*)\\}`))

    expect(densityRule).not.toBeNull()
    tokens.forEach(([token, value]) => {
      expect(densityRule?.[1]).toContain(`${token}: ${value}`)
    })
  })

  it('keeps component specificity in density overrides', () => {
    expect(overrides).not.toMatch(/:where\(\[data-density[^\n]*\)\s+:where\(/)

    const selectors = [
      ':where([data-density="compact"], [data-density="monitor"]) .el-select__wrapper',
      ':where([data-density="compact"], [data-density="monitor"]) .el-table th.el-table__cell',
      ':where([data-density="compact"], [data-density="monitor"]) .el-table td.el-table__cell',
      ':where([data-density="compact"]) .has-media-rows .el-table td.el-table__cell',
      ':where([data-density="form"]) .el-select__wrapper',
      ':where([data-density]) .el-pagination .btn-prev',
      ':where([data-density]) .el-pagination .btn-next',
      ':where([data-density]) .el-pager li',
      ':where([data-density]) .el-button.is-circle'
    ]

    selectors.forEach((selector) => {
      expect(overrides).toContain(selector)
    })
  })

  it('matches Element Plus pagination specificity in both narrow-screen rules', () => {
    expect(overrides).not.toContain(':where([data-density]) .el-pagination button')

    const paginationRules = [...overrides.matchAll(
      /:where\(\[data-density\]\) \.el-pagination \.btn-prev,\s*:where\(\[data-density\]\) \.el-pagination \.btn-next,\s*:where\(\[data-density\]\) \.el-pager li\s*\{([^}]*)\}/g
    )]

    expect(paginationRules).toHaveLength(2)
    paginationRules.forEach(([, body]) => {
      expect(body).toMatch(/min-height:\s*44px/)
    })
    expect(paginationRules.some(([, body]) => /min-width:\s*44px/.test(body))).toBe(true)
  })

  it('loads density overrides after Element Plus defaults and theme tokens', () => {
    const elementPlusStyles = mainSource.indexOf("import 'element-plus/dist/index.css'")
    const themeStyles = mainSource.indexOf("import './assets/theme.css'")
    const densityOverrides = mainSource.indexOf("import './assets/element-overrides.css'")

    expect(elementPlusStyles).toBeGreaterThan(-1)
    expect(themeStyles).toBeGreaterThan(elementPlusStyles)
    expect(densityOverrides).toBeGreaterThan(themeStyles)
  })

  it('通过官方 API 为 Element Plus 注入中文 locale', () => {
    expect(mainSource).toContain("import zhCn from 'element-plus/es/locale/lang/zh-cn'")
    expect(mainSource).toContain('app.use(ElementPlus, { locale: zhCn })')
    expect(mainSource).not.toMatch(/app\.use\(ElementPlus\)\s*$/m)
  })

  it('keeps narrow-screen touch targets at least 44px in both dimensions', () => {
    const touchTargetRule = overrides.match(
      /@media \(max-width: 63\.9375rem\) \{[\s\S]*?:where\(\[data-density\]\) \.el-button\.is-circle,[^{]*\{([^}]*)\}/
    )

    expect(touchTargetRule).not.toBeNull()
    expect(touchTargetRule?.[1]).toMatch(/min-width:\s*44px/)
    expect(touchTargetRule?.[1]).toMatch(/min-height:\s*44px/)
  })

  it('keeps Element Plus segmented keyboard focus visible on its rendered label', () => {
    const selector = '.el-segmented__item-input:focus-visible + .el-segmented__item-label'
    const start = overrides.indexOf(selector)
    const end = start >= 0 ? overrides.indexOf('}', start) : -1
    const rule = start >= 0 && end > start ? overrides.slice(start, end + 1) : ''

    expect(start).toBeGreaterThan(-1)
    expect(rule).toContain('outline: 2px solid var(--line-focus)')
    expect(rule).toContain('outline-offset: 2px')
  })

  it('keeps Drawer close controls visible for focus traps and touch-safe', () => {
    const selector = '.el-drawer__close-btn:focus,\n.el-drawer__close-btn:focus-visible'
    const start = overrides.indexOf(selector)
    const end = start >= 0 ? overrides.indexOf('}', start) : -1
    const focusRule = start >= 0 && end > start ? overrides.slice(start, end + 1) : ''
    const mediaStart = overrides.indexOf('@media (max-width: 63.9375rem)')
    const touchStart = overrides.indexOf(':where(.el-drawer__close-btn)', mediaStart)
    const touchEnd = touchStart >= 0 ? overrides.indexOf('}', touchStart) : -1
    const touchRule = touchStart >= 0 && touchEnd > touchStart ? overrides.slice(touchStart, touchEnd + 1) : ''

    expect(start).toBeGreaterThan(-1)
    expect(focusRule).toContain('outline: 2px solid var(--line-focus)')
    expect(focusRule).toContain('outline-offset: 2px')
    expect(touchStart).toBeGreaterThan(mediaStart)
    expect(touchRule).toContain('min-width: 44px')
    expect(touchRule).toContain('min-height: 44px')
  })

  it('contains scroll chaining inside every Drawer body', () => {
    const selector = '.el-drawer__body'
    const start = overrides.indexOf(selector)
    const end = start >= 0 ? overrides.indexOf('}', start) : -1
    const rule = start >= 0 && end > start ? overrides.slice(start, end + 1) : ''

    expect(start).toBeGreaterThan(-1)
    expect(rule).toContain('overscroll-behavior: contain')
  })

  it('keeps Element Plus dropdown menu items visibly focused from the roving group', () => {
    const selector = '.el-dropdown-menu__item:focus,\n.el-dropdown-menu__item:focus-visible'
    const start = overrides.indexOf(selector)
    const end = start >= 0 ? overrides.indexOf('}', start) : -1
    const rule = start >= 0 && end > start ? overrides.slice(start, end + 1) : ''

    expect(start).toBeGreaterThan(-1)
    expect(rule).toContain('outline: 2px solid var(--line-focus)')
    expect(rule).toContain('outline-offset: 2px')
  })

  it('exports the approved typography scale', () => {
    expect(css).toMatch(/--text-h1:\s*24px/)
    expect(css).toMatch(/--text-h2:\s*16px/)
    expect(css).toMatch(/--text-body:\s*14px/)
    expect(css).toMatch(/--text-small:\s*13px/)
    expect(css).toMatch(/--text-caption:\s*12px/)
    expect(css).toMatch(/--text-micro:\s*11px/)
    expect(css).toMatch(/--text-kpi:\s*32px/)
  })

  it('uses the approved base section geometry', () => {
    expect(sectionCard).not.toMatch(/\.section-card\s*\{[^}]*box-shadow:/)
    expect(emptyState).toMatch(/\.empty-state\s*\{[^}]*min-height:\s*160px/)
    expect(bulkActionBar).toMatch(/\.bulk-action-bar\s*\{[^}]*border-radius:\s*var\(--radius-md\)/)
    expect(bulkActionBar).toMatch(/\.bulk-action-bar\s*\{[^}]*box-shadow:\s*var\(--shadow-tier\)/)
  })

  it('keeps interactive card hover feedback without vertical displacement', () => {
    const hoverRule = css.match(/\.interactive-card:hover\s*\{([^}]*)\}/)?.[1] || ''

    expect(hoverRule).toContain('border-color: var(--line-strong)')
    expect(hoverRule).toContain('box-shadow: var(--shadow-tier)')
    expect(hoverRule).not.toContain('transform:')
  })

  it('removes the old rose palette and Fira stack', () => {
    expect(css).not.toMatch(/#881337/i)
    expect(css).not.toMatch(/#be123c/i)
    expect(css).not.toMatch(/#7f1d1d/i)
    expect(css).not.toContain('Fira Code')
    expect(css).not.toContain('Fira Sans')
    expect(css).not.toContain('--font-code')
  })
})

describe('view hex audit', () => {
  VIEW_HEX_AUDIT_TARGETS.forEach((relativePath) => {
    it(`${relativePath} 不含旧玫红 hex`, () => {
      const source = readFileSync(new URL(relativePath, import.meta.url), 'utf8')
      const patterns = relativePath.includes('Dashboard.vue')
        ? [...roseHexPatterns, ...dashboardLegacyPatterns]
        : roseHexPatterns
      patterns.forEach((pattern) => {
        expect(source).not.toMatch(pattern)
      })
    })
  })
})
