export function joinedAVCollectionIDs(options) {
  return (options || []).filter(option => option.joined).map(option => option.id)
}

// 仅提交当前编辑改动的关系，保留打开抽屉后从合集管理页添加的其他关联。
export function avCollectionChanges(options, selectedIDs) {
  if (!Array.isArray(options) || !Array.isArray(selectedIDs)) return
  const selected = new Set(selectedIDs)
  const add = []
  const remove = []
  for (const { id, joined } of options) {
    if (selected.has(id) === joined) continue
    if (joined) remove.push(id)
    else add.push(id)
  }
  if (add.length || remove.length) return { add, remove }
}

export function getVideoStatusMeta(status) {
  const normalized = String(status || '').trim().toLowerCase()
  const map = {
    cloud_pending: { label: '待关联 115', tagType: 'warning' },
    uploaded: { label: '已上传', tagType: 'info' },
    scraping: { label: '刮削中', tagType: 'info' },
    av_scrape_pending: { label: '欧美 AV 待确认', tagType: 'warning' },
    processing: { label: '处理中', tagType: 'info' },
    ready: { label: '可播放', tagType: 'success' },
    pending_delete: { label: '待删除', tagType: 'danger' },
    failed: { label: '失败', tagType: 'danger' }
  }
  return map[normalized] || { label: normalized || '-', tagType: 'info' }
}

export function normalizeVideoViewSnapshot(snapshot, allowedColumns, defaultColumns) {
  const allowed = new Set(allowedColumns)
  const storage = snapshot?.sort_by === 'storage' && snapshot?.sort_order === 'desc'
  const duration = snapshot?.sort_by === 'duration' && ['asc', 'desc'].includes(snapshot?.sort_order)
  const requested = Array.isArray(snapshot?.columns) ? snapshot.columns : defaultColumns
  const columns = requested.filter((key, index) => allowed.has(key) && requested.indexOf(key) === index)
  if (allowed.has('operations') && !columns.includes('operations')) columns.push('operations')
  return {
    q: String(snapshot?.q || ''),
    type: String(snapshot?.type || ''),
    status: String(snapshot?.status || ''),
    collection_id: String(snapshot?.collection_id || ''),
    sort_by: storage || duration ? snapshot.sort_by : '',
    sort_order: storage || duration ? snapshot.sort_order : '',
    columns: columns.length > 0 ? columns : [...defaultColumns]
  }
}

export function formatVideoDuration(value) {
  const seconds = Number(value)
  if (!Number.isFinite(seconds) || seconds <= 0) return '--'
  const total = Math.floor(seconds)
  const hours = Math.floor(total / 3600)
  const minutes = Math.floor((total % 3600) / 60)
  const remainder = total % 60
  return `${String(hours).padStart(2, '0')}:${String(minutes).padStart(2, '0')}:${String(remainder).padStart(2, '0')}`
}

export function createVideoBuiltInViews(defaultColumns) {
  const snapshot = (status) => ({ q: '', type: '', status, columns: [...defaultColumns] })
  return [
    { id: 'builtin-all', label: '全部视频', builtIn: true, snapshot: snapshot('') },
    { id: 'builtin-processing', label: '处理中', builtIn: true, snapshot: snapshot('processing') },
    { id: 'builtin-failed', label: '失败', builtIn: true, snapshot: snapshot('failed') }
  ]
}

export const subtitleUploadAccept = '.srt,.vtt,.ass,.ssa,.sup'

const manualVideoStatusValues = ['uploaded', 'scraping', 'av_scrape_pending', 'ready', 'failed']

export function getManualVideoStatusOptions() {
  return manualVideoStatusValues.map((status) => ({
    value: status,
    label: getVideoStatusMeta(status).label
  }))
}

export function canManuallyEditVideoStatus(status) {
  const normalized = normalizeVideoStatus(status)
  return normalized !== 'processing' && normalized !== 'pending_delete' && normalized !== 'cloud_pending'
}

export function getManualVideoStatusValue(status) {
  const normalized = normalizeVideoStatus(status)
  if (!canManuallyEditVideoStatus(normalized) || !manualVideoStatusValues.includes(normalized)) {
    return ''
  }
  return normalized
}

export function canPreviewVideoStatus(status) {
  const normalized = normalizeVideoStatus(status)
  return normalized === 'ready' || normalized === 'pending_delete'
}

export function buildAVManualScrapeRoute(video) {
  const videoID = toText(video?.id)
  const externalID = extractAVManualScrapeExternalID(video)
  return {
    path: '/av-scrape',
    query: {
      video_id: videoID,
      external_id: externalID,
      title: externalID || toText(video?.title)
    }
  }
}

export function buildMovieManualScrapeRoute(video) {
  const query = {
    video_id: toText(video?.id),
    type: 'movie',
    title: toText(video?.title)
  }
  const year = extractMovieManualScrapeYear(video)
  if (year > 0) {
    query.year = year
  }
  return {
    path: '/scrape',
    query
  }
}

// shouldShowStuckScrapeAction：详情顶部「去刮削」逃生按钮的显隐条件。
// 仅当视频卡在 scraping（上传后自动刮削未推进：worker 被 kill / 写库失败 /
// 欧美 AV 报错），且类型属于可手动刮削的 movie/av 时显示。short 等类型不刮削，不显示。
export function shouldShowStuckScrapeAction(status, type) {
  if (normalizeVideoStatus(status) !== 'scraping') {
    return false
  }
  const normalizedType = String(type || '').trim().toLowerCase()
  return normalizedType === 'av' || normalizedType === 'movie'
}

// buildStuckScrapeRoute：卡在 scraping 时「去刮削」按钮跳转的目标路由，按类型复用现有手动刮削入口。
export function buildStuckScrapeRoute(video) {
  const normalizedType = String(video?.type || '').trim().toLowerCase()
  if (normalizedType === 'av') {
    return buildAVManualScrapeRoute(video)
  }
  if (normalizedType === 'movie') {
    return buildMovieManualScrapeRoute(video)
  }
  return null
}

export function getVideoThumbnailURL(video) {
  const videoID = toText(video?.id)
  if (!videoID) return ''
  if (video?.coverRevision) return `/api/v1/videos/${videoID}/thumbnail?v=${video.coverRevision}`
  const match = toText(video?.thumbnail_path || video?.thumbnail).match(/rotation-([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})\.jpg$/i)
  return `/api/v1/videos/${videoID}/thumbnail${match ? `?v=${match[1]}` : ''}`
}

export function shouldShowVideoThumbnail(video) {
  return normalizeVideoStatus(video?.status) === 'ready' && getVideoThumbnailURL(video) !== ''
}

export function getVideoThumbnailPlaceholder(video) {
  return shouldShowVideoThumbnail(video) ? '暂无封面' : '未就绪'
}

export function extractAVScrapePendingState(metadata) {
  const source = metadata && typeof metadata === 'object' ? metadata : {}
  return {
    candidates: Array.isArray(source.scrape_preview) ? source.scrape_preview : [],
    attempt: source.scrape_attempt && typeof source.scrape_attempt === 'object' ? source.scrape_attempt : {},
    skipped: source.scrape_skipped === true,
    skipReason: toText(source.scrape_skip_reason)
  }
}

export function avMatchSourceLabel(value) {
  const normalized = toText(value).toLowerCase()
  const map = {
    oshash: 'hash 命中',
    'keyword:scenes': '场景关键字',
    'keyword:movies': '影片关键字',
    manual_retry: '手动重搜'
  }
  return map[normalized] || (normalized || '-')
}

export function teardownPreviewPlayer(player) {
  if (!player || typeof player !== 'object') {
    return
  }

  try {
    if (typeof player.pause === 'function') {
      player.pause()
    }
  } catch (_) {}

  try {
    if (typeof player.removeAttribute === 'function') {
      player.removeAttribute('src')
    }
    if ('src' in player) {
      player.src = ''
    }
  } catch (_) {}

  try {
    if (typeof player.load === 'function') {
      player.load()
    }
  } catch (_) {}
}

export function nextDetailRequestToken(currentToken) {
  return Number(currentToken || 0) + 1
}

export function isStaleDetailRequest(currentToken, expectedToken) {
  return Number(currentToken || 0) !== Number(expectedToken || 0)
}

function toText(value) {
  if (typeof value === 'string') {
    const trimmed = value.trim()
    return trimmed === '' ? '' : trimmed
  }
  if (typeof value === 'number' && Number.isFinite(value)) {
    return String(value)
  }
  return ''
}

function toPositiveInt(value) {
  const parsed = Number(value)
  if (!Number.isInteger(parsed) || parsed <= 0) {
    return 0
  }
  return parsed
}

function normalizeVideoStatus(status) {
  return String(status || '').trim().toLowerCase()
}

function extractAVManualScrapeExternalID(video) {
  const metadata = video && typeof video.metadata === 'object' && video.metadata !== null ? video.metadata : {}
  return toText(video?.external_id) || toText(video?.av_code) || toText(metadata.external_id) || toText(metadata.av_code) || toText(metadata.number)
}

function extractMovieManualScrapeYear(video) {
  const metadata = video && typeof video.metadata === 'object' && video.metadata !== null ? video.metadata : {}
  const tmdb = metadata.tmdb && typeof metadata.tmdb === 'object' ? metadata.tmdb : {}
  return parseReleaseYear(metadata.release_date) || parseReleaseYear(tmdb.release_date)
}

function parseReleaseYear(value) {
  const text = toText(value)
  const match = text.match(/^(\d{4})-\d{2}-\d{2}$/)
  if (!match) {
    return 0
  }
  return toPositiveInt(match[1])
}

export function formatFileSize(value) {
  const bytes = Number(value)
  if (!Number.isFinite(bytes) || bytes <= 0) return '--'
  if (bytes < 1024) return `${bytes} B`
  const units = ['KiB', 'MiB', 'GiB', 'TiB']
  let size = bytes / 1024
  let unitIndex = 0
  while (size >= 1024 && unitIndex < units.length - 1) {
    size /= 1024
    unitIndex += 1
  }
  return `${size.toFixed(size >= 100 ? 0 : 1)} ${units[unitIndex]}`
}

export function typeLabel(type) {
  const map = {
    short: '短视频',
    movie: '电影',
    av: 'AV'
  }
  return map[type] || type || '-'
}
