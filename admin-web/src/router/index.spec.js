import { describe, expect, it } from 'vitest'
import { readFileSync } from 'node:fs'
import { loginURL, returnPath, resolveRouterHistoryBase } from './historyBase'

describe('resolveRouterHistoryBase', () => {
  it('保留 Vite 生产构建的 /admin/ 基路径', () => {
    expect(resolveRouterHistoryBase('/admin/')).toBe('/admin/')
  })

  it('缺省时回落到根路径', () => {
    expect(resolveRouterHistoryBase('')).toBe('/')
    expect(resolveRouterHistoryBase()).toBe('/')
  })

  it('媒体集合页使用壳层标题且保持原有路由目标', () => {
    const routerSource = readFileSync(new URL('./index.js', import.meta.url), 'utf8')
    const pendingSource = readFileSync(new URL('../views/PendingDeleteShorts.vue', import.meta.url), 'utf8')
    const collectionSource = readFileSync(new URL('../views/ImageCollectionManage.vue', import.meta.url), 'utf8')

    expect(routerSource).toContain("{ path: '/short-pending-delete', component: PendingDeleteShorts },")
    expect(routerSource).toContain("{ path: '/image-collections', component: ImageCollectionManage },")
    expect(pendingSource).not.toContain('<PageHeader')
    expect(collectionSource).not.toContain('<PageHeader')
  })

  it('仪表盘使用壳层标题且保持原有路由目标', () => {
    const source = readFileSync(new URL('./index.js', import.meta.url), 'utf8')
    const dashboardRoute = source.split('\n').find((line) => line.includes("path: '/dashboard'"))

    expect(dashboardRoute).toContain("{ path: '/dashboard', component: Dashboard }")
    expect(dashboardRoute).not.toContain('hideShellPageHeader')
  })

  it('任务监控使用壳层标题且保持原有路由目标', () => {
    const source = readFileSync(new URL('./index.js', import.meta.url), 'utf8')
    const taskRoute = source.split('\n').find((line) => line.includes("path: '/tasks'"))

    expect(taskRoute).toContain("{ path: '/tasks', component: TaskMonitor }")
    expect(taskRoute).not.toContain('hideShellPageHeader')
  })

  it('论坛资源使用壳层标题并注册独立路由', () => {
    const source = readFileSync(new URL('./index.js', import.meta.url), 'utf8')
    const forumRoute = source.split('\n').find((line) => line.includes("path: '/forum-posts'")) || ''

    expect(forumRoute).toContain("{ path: '/forum-posts', component: ForumPostList }")
    expect(forumRoute).not.toContain('hideShellPageHeader')
  })

  it('Telegram 管理使用壳层标题并注册独立路由', () => {
    const source = readFileSync(new URL('./index.js', import.meta.url), 'utf8')
    const telegramRoute = source.split('\n').find((line) => line.includes("path: '/telegram'")) || ''

    expect(telegramRoute).toContain("{ path: '/telegram', component: TelegramManage }")
    expect(telegramRoute).not.toContain('hideShellPageHeader')
  })

  it('视频资源页使用壳层标题且保持原有路由目标', () => {
    const source = readFileSync(new URL('./index.js', import.meta.url), 'utf8')
    const videoRoute = source.split('\n').find((line) => line.includes("path: '/videos'"))

    expect(videoRoute).toContain("{ path: '/videos', component: VideoList }")
    expect(videoRoute).not.toContain('hideShellPageHeader')
  })

  it('视频上传页使用壳层标题且只移除对应兼容 meta', () => {
    const source = readFileSync(new URL('./index.js', import.meta.url), 'utf8')
    const uploadRoute = source.split('\n').find((line) => line.includes("path: '/upload'")) || ''

    expect(uploadRoute.trim()).toBe("{ path: '/upload', component: VideoUpload },")
    expect(uploadRoute).not.toContain('hideShellPageHeader')
  })

  it('媒体刮削工作台使用壳层标题且只移除对应兼容 meta', () => {
    const source = readFileSync(new URL('./index.js', import.meta.url), 'utf8')
    const routes = [
      ["path: '/scrape'", "{ path: '/scrape', component: ScrapePreview },"],
      ["path: '/av-scrape'", "{ path: '/av-scrape', component: AVManualScrape },"]
    ]

    routes.forEach(([path, expected]) => {
      const route = source.split('\n').find((line) => line.includes(path)) || ''

      expect(route.trim()).toBe(expected)
      expect(route).not.toContain('hideShellPageHeader')
    })
  })

  it('工具箱与系统设置使用壳层标题且只移除对应兼容 meta', () => {
    const source = readFileSync(new URL('./index.js', import.meta.url), 'utf8')
    const routes = [
      ["path: '/toolbox'", "{ path: '/toolbox', component: Toolbox },"],
      ["path: '/settings'", "{ path: '/settings', component: SystemSettings },"]
    ]

    routes.forEach(([path, expected]) => {
      const route = source.split('\n').find((line) => line.includes(path)) || ''

      expect(route.trim()).toBe(expected)
      expect(route).not.toContain('hideShellPageHeader')
    })
  })

  it('图片资产页使用壳层标题且保持原有路由目标', () => {
    const source = readFileSync(new URL('./index.js', import.meta.url), 'utf8')
    const imageRoute = source.split('\n').find((line) => line.includes("path: '/images'"))

    expect(imageRoute).toContain("{ path: '/images', component: ImageManage }")
    expect(imageRoute).not.toContain('hideShellPageHeader')
  })

  it('基础 CRUD 集合页使用壳层标题且只移除对应兼容 meta', () => {
    const source = readFileSync(new URL('./index.js', import.meta.url), 'utf8')
    const routes = [
      ["path: '/actors'", "{ path: '/actors', component: ActorManage }"],
      ["path: '/collections'", "{ path: '/collections', component: CollectionManage }"],
      ["path: '/users'", "{ path: '/users', component: UserManage }"]
    ]

    routes.forEach(([path, expected]) => {
      const route = source.split('\n').find((line) => line.includes(path)) || ''

      expect(route).toContain(expected)
      expect(route).not.toContain('hideShellPageHeader')
    })
  })

  it('服务资源集合页使用壳层标题且只移除对应兼容 meta', () => {
    const source = readFileSync(new URL('./index.js', import.meta.url), 'utf8')
    const routes = [
      ["path: '/iptv'", "{ path: '/iptv', component: IPTVManage }"],
      ["path: '/tv-app'", "{ path: '/tv-app', component: TvAppManage }"]
    ]

    routes.forEach(([path, expected]) => {
      const route = source.split('\n').find((line) => line.includes(path)) || ''

      expect(route).toContain(expected)
      expect(route).not.toContain('hideShellPageHeader')
    })
  })
})

describe('登录后返回管理页面', () => {
  it('在部署目录下跳转并保留查询与锚点', () => {
    const current = { pathname: '/admin/videos', search: '?q=abc&page=3', hash: '#list' }
    expect(loginURL(current, '/admin/')).toBe('/admin/login?redirect=%2Fvideos%3Fq%3Dabc%26page%3D3%23list')
    expect(loginURL({ ...current, pathname: '/videos' }, '/')).toBe('/login?redirect=%2Fvideos%3Fq%3Dabc%26page%3D3%23list')
    expect(loginURL({ pathname: '/admin/login' }, '/admin/')).toBeNull()
  })

  it('仅返回已注册的内部管理页面', () => {
    const resolve = path => ({ matched: path.startsWith('/videos') ? [{}] : [], meta: {} })
    expect(returnPath('/videos?q=abc#list', resolve)).toBe('/videos?q=abc#list')
    for (const path of ['//example.com', 'https://example.com', '/login', '/missing', ['/videos'], undefined]) {
      expect(returnPath(path, resolve)).toBe('/dashboard')
    }
    expect(returnPath('/login', () => ({ matched: [{}], meta: { public: true } }))).toBe('/dashboard')
  })
})
