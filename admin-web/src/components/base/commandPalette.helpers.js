export const adminShellNavGroups = [
  {
    key: 'workspace',
    label: '工作台',
    items: [
      {
        path: '/dashboard',
        label: '仪表盘',
        title: '系统仪表盘',
        icon: 'DataAnalysis',
        alias: 'dashboard overview home ybp 工作台 gzt'
      }
    ]
  },
  {
    key: 'content',
    label: '内容管理',
    items: [
      { path: '/videos', label: '视频管理', title: '视频管理', icon: 'Film', alias: 'video videos sj spgl 片库 pk' },
      { path: '/tv-series', label: '电视剧管理', title: '电视剧管理', icon: 'VideoCamera', alias: 'tv series dianshiju dsj' },
      { path: '/dramas', label: '短剧管理', title: '短剧管理', icon: 'VideoCamera', alias: 'drama dramas short drama duanju dj' },
      { path: '/short-pending-delete', label: '待删除短视频', title: '待删除短视频', icon: 'Delete', alias: 'short pending delete cleanup dsc dsp dscdsp ql' },
      { path: '/actors', label: '演员管理', title: '演员管理', icon: 'Avatar', alias: 'actor actors yy' },
      { path: '/collections', label: '合集管理', title: '合集管理', icon: 'List', alias: 'collection collections hj 短视频合集' },
      { path: '/movie-collections', label: '电影合集', title: '电影合集', icon: 'Film', alias: 'movie collections dianying dyhj' },
      { path: '/av-collections', label: 'AV 合集', title: 'AV 合集', icon: 'Film', alias: 'av collections avhj' },
      { path: '/images', label: '图片管理', title: '图片管理', icon: 'PictureFilled', alias: 'image images tp' },
      { path: '/image-collections', label: '图片合集', title: '图片合集', icon: 'Files', alias: 'image collection tphj' }
    ]
  },
  {
    key: 'ingest',
    label: '采集与导入',
    items: [
      { path: '/upload', label: '上传视频', title: '上传中心', icon: 'UploadFilled', alias: 'upload uploader spsc 入库 rk' },
      { path: '/scrape', label: '通用刮削', title: '通用刮削', icon: 'MagicStick', alias: 'scrape tmdb ty' },
      { path: '/av-scrape', label: 'AV 手动刮削', title: 'AV 手动刮削', icon: 'MagicStick', alias: 'av scrape manual' },
      { path: '/forum-posts', label: '论坛资源', title: '论坛资源', icon: 'Link', alias: 'forum forums hermes forum-posts hermes-forum luntan ziyuan ltz y' },
      { path: '/ltx', label: 'LTX 资源库', title: 'LTX 资源库', icon: 'Files', alias: 'ltx catalogue ziyuanku zyk' },
      { path: '/cloud-guard', label: '115 账号保护中心', title: '115 账号保护中心', icon: 'Lock', alias: '115 保护 限流 预算 账号 guard' },
      { path: '/cloud-downloads', label: '115 云下载', title: '115 云下载', icon: 'Monitor', alias: '115 cloud download cloud-downloads yun xiazai yunxiazai wangpan yxz' }
    ]
  },
  {
    key: 'operations',
    label: '任务与运维',
    items: [
      {
        path: '/tasks',
        label: '任务监控',
        title: '任务监控',
        icon: 'List',
        alias: 'task tasks jobs rw 转码任务'
      }
    ]
  },
  {
    key: 'system',
    label: '应用与系统',
    items: [
      { path: '/tv-app', label: '安装包管理', title: '安装包管理', icon: 'Monitor', alias: 'tv app phone app apk tvapk dzb azb' },
      { path: '/users', label: '用户管理', title: '用户管理', icon: 'User', alias: 'user users yh' },
      { path: '/settings', label: '系统设置', title: '系统设置', icon: 'Setting', alias: 'settings system xt' }
    ]
  },
  {
    key: 'service-tools',
    label: '服务与工具',
    items: [
      { path: '/iptv', label: 'IPTV 管理', title: 'IPTV 管理', icon: 'Monitor', alias: 'iptv live' },
      {
        path: '/toolbox',
        label: '工具箱',
        title: '工具箱',
        icon: 'Tools',
        alias: 'toolbox tools ed2k orphan scan orphan-files 孤儿文件扫描 archive archive-import archive import zip rar 7z 压缩包导入 压缩包 password vault credentials 密码 密码库 密码管理 gjx'
      }
    ]
  }
]

export const adminShellNavItems = adminShellNavGroups.flatMap((group) =>
  group.items.map((item) => ({ ...item, groupKey: group.key, groupLabel: group.label }))
)

const PINYIN_INITIAL = {
  仪: 'y',
  表: 'b',
  盘: 'p',
  媒: 'm',
  体: 't',
  库: 'k',
  视: 's',
  频: 'p',
  短: 'd',
  待: 'd',
  删: 's',
  除: 'c',
  审: 's',
  核: 'h',
  管: 'g',
  理: 'l',
  电: 'd',
  剧: 'j',
  演: 'y',
  员: 'y',
  合: 'h',
  集: 'j',
  图: 't',
  片: 'p',
  录: 'l',
  入: 'r',
  处: 'c',
  上: 's',
  传: 'c',
  中: 'z',
  心: 'x',
  通: 't',
  用: 'y',
  刮: 'g',
  册: 'c',
  历: 'l',
  史: 's',
  日: 'r',
  志: 'z',
  工: 'g',
  具: 'j',
  箱: 'x',
  削: 'x',
  手: 's',
  动: 'd',
  服: 'f',
  务: 'w',
  任: 'r',
  监: 'j',
  控: 'k',
  系: 'x',
  统: 't',
  设: 's',
  置: 'z',
  户: 'h'
}

export function normalizeQuery(query) {
  return String(query || '')
    .trim()
    .toLowerCase()
}

export function toPinyinInitials(label) {
  return [...String(label || '')]
    .map((ch) => PINYIN_INITIAL[ch] || ch.toLowerCase())
    .join('')
}

export function matchPinyinInitial(label, query) {
  const q = normalizeQuery(query)
  if (!q) return true
  return toPinyinInitials(label).includes(q)
}

export function matchMenuItem(query, item) {
  const q = normalizeQuery(query)
  if (!q) return { score: 0, matched: true }
  const path = String(item?.path || '').toLowerCase()
  const label = String(item?.label || '')
  const alias = String(item?.alias || '').toLowerCase()
  if (path === q || label.toLowerCase() === q || shortcutNames[item?.path] === q) return { score: 110, matched: true }
  if (item?.path === '/tasks' && q === '任务') return { score: 105, matched: true }
  if (path.startsWith(q)) return { score: 100, matched: true }
  if (label.toLowerCase().includes(q)) return { score: 80, matched: true }
  if (alias.includes(q)) return { score: 60, matched: true }
  if (matchPinyinInitial(label, q)) return { score: 40, matched: true }
  return { score: 0, matched: false }
}

const shortcutNames = {
  '/dashboard': '工作台', '/videos': '片库', '/tasks': '转码任务', '/upload': '入库', '/collections': '短视频合集'
}

const shortcuts = [
  ['/settings?tab=playback', '播放错误日志', '播放日志 播放记录'],
  ['/settings?tab=logs', '系统日志', '日志查询'],
  ['/settings?tab=cleanup', '暂存清理', '清理暂存'],
  ['/tasks?status=unresolved', '未恢复的转码任务', '转码失败'],
  ['/toolbox/orphan-files', '孤儿文件扫描', '孤儿文件'],
  ['/toolbox/archive-import', '压缩包导入', '解压'],
  ['/toolbox/password-vault', '密码库', '密码管理'],
  ['/toolbox/image-workbench', '图片工作台', '图片处理'],
  ['/toolbox/ed2k', 'ED2K 导入', '批量链接']
].map(([path, label, alias]) => ({
  path, label, title: label, alias, groupLabel: '快捷入口', icon: 'Tools'
}))

export function searchMenuItems(query, items = adminShellNavItems) {
  const candidates = items === adminShellNavItems && normalizeQuery(query) ? [...shortcuts, ...items] : items
  return candidates
    .map((item, index) => ({ ...item, displayLabel: shortcutNames[item.path] || item.label, ...matchMenuItem(query, item), index }))
    .filter((item) => item.matched)
    .sort((a, b) => b.score - a.score || a.index - b.index)
}

let commandPaletteOpener = null

export function registerCommandPaletteOpener(opener) {
  commandPaletteOpener = typeof opener === 'function' ? opener : null
}

export function openCommandPalette() {
  commandPaletteOpener?.()
}

export function findAdminNavItemByPath(path) {
  return adminShellNavItems
    .slice()
    .sort((a, b) => b.path.length - a.path.length)
    .find((item) => path === item.path || String(path || '').startsWith(`${item.path}/`))
}
