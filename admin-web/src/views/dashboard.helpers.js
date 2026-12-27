function count(value) {
  const number = Number(value)
  return Number.isFinite(number) && number > 0 ? number : 0
}

function formatDiskFree(value) {
  return `${(count(value) / 1024 / 1024 / 1024).toFixed(2)} GiB`
}

export function buildDashboardMetricGroups(stats = {}) {
  return {
    runtime: [
      { key: 'today', label: '今日新增', scope: '视频记录', value: count(stats.today_uploads), tone: 'info' },
      { key: 'queue', label: '后台队列', scope: '全部任务', value: stats.queue_available === false ? '—' : count(stats.queue_length) },
      { key: 'disk', label: '磁盘剩余', scope: '媒体盘', value: stats.disk_total_bytes === 0 ? '—' : formatDiskFree(stats.disk_free_bytes) },
      { key: 'users', label: '总用户数', scope: '全站', to: '/users', value: count(stats.total_users) }
    ],
    inventory: [
      { key: 'short', label: '短视频', to: '/videos?type=short', value: count(stats.short_videos) },
      { key: 'movie', label: '电影', to: '/videos?type=movie', value: count(stats.movie_videos) },
      { key: 'av', label: 'AV', to: '/videos?type=av', value: count(stats.av_videos) },
      { key: 'drama', label: '短剧', to: '/dramas', value: count(stats.drama_count) },
      { key: 'drama-episode', label: '短剧集', to: '/dramas', value: count(stats.drama_episode_count) }
    ]
  }
}

export const dashboardQuickActions = [
  { path: '/upload', label: '上传视频' },
  { path: '/tasks', label: '查看任务' },
  { path: '/videos', label: '管理视频' },
  { path: '/images', label: '管理图片' }
]
