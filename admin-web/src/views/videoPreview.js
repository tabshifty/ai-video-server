import { canPreviewVideoStatus } from './videoList.helpers'

export function isPlayable(row) {
  return Boolean(row?.id) && canPreviewVideoStatus(row.status)
}

// 游标属于本次预览。翻页不改变主列表的 query、勾选和滚动位置。
export async function findPreview(cursor, direction, readPage) {
  let { page, size, total, rows, index } = cursor
  const currentID = rows[index]?.id
  while (true) {
    for (index += direction; index >= 0 && index < rows.length; index += direction) {
      if (isPlayable(rows[index]) && rows[index].id !== currentID) {
        return { page, size, total, rows, index }
      }
    }
    page += direction
    if (page < 1 || page > Math.ceil(total / size)) return null
    const data = await readPage(page)
    rows = data.items || []
    total = Math.min(total, data.total_count ?? total)
    index = direction > 0 ? -1 : rows.length
  }
}

export function previewPreferences(raw) {
  let data
  try { data = JSON.parse(raw) } catch { /* 忽略损坏的偏好 */ }
  return {
    volume: Number.isFinite(data?.volume) && data.volume >= 0 && data.volume <= 1 ? data.volume : 1,
    rate: Number.isFinite(data?.rate) && data.rate >= 0.25 && data.rate <= 4 ? data.rate : 1,
    muted: data?.muted === true,
    auto: data?.auto === true
  }
}

export function previewSeek(current, delta, duration) {
  if (!Number.isFinite(duration) || duration <= 0) return null
  return Math.min(duration, Math.max(0, current + delta))
}

export function reusableLink(link, now = Date.now() / 1000) {
  return Boolean(link?.signed_url) && Number(link.expires_at) > now + 10
}
