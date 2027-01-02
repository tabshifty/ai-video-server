type Collection = { id: string; name: string; active: boolean }
type Config = { video_collection_ids?: string[]; image_collection_ids?: string[] }
export type FolderRow = {
  directory_id: string
  name: string
  title: string
  videos: number
  images: number
  imported: number
  skipped: number
  video?: Collection
  image?: Collection
  checked: boolean
  reuse: boolean
}

export const canImportFolder = (row: FolderRow) => row.videos + row.images > row.imported
const normalized = (title: string) => title.trim().replace(/\s+/g, ' ').toLowerCase()

export function folderChoices(rows: FolderRow[]) {
  return rows.filter(row => row.checked && canImportFolder(row)).map(row => ({
    directory_id: row.directory_id, title: row.title, reuse: row.reuse,
    video_id: row.video?.id, image_id: row.image?.id
  }))
}

export function folderSummary(rows: FolderRow[], config: Config) {
  const names = { video: new Map<string, number>(), image: new Map<string, number>() }
  const created = { video: new Set<string>(), image: new Set<string>() }
  const selected = rows.filter(row => row.checked && canImportFolder(row))
  let videos = 0, images = 0, imported = 0, issues = 0
  for (const row of selected) {
    videos += row.videos
    images += row.images
    imported += row.imported
    const key = normalized(row.title)
    for (const kind of ['video', 'image'] as const) {
      if (kind === 'video' ? row.videos <= 2 : !row.images) continue
      names[kind].set(key, (names[kind].get(key) || 0) + 1)
      if (key && !row[kind]) created[kind].add(key)
    }
  }
  const entries = rows.map(row => {
    const key = normalized(row.title)
    const videoSame = row.videos > 2 && (names.video.get(key) || 0) > 1
    const imageSame = row.images > 0 && (names.image.get(key) || 0) > 1
    const needsReuse = !!(row.video || row.image || videoSame || imageSame)
    let error = ''
    if (!key || [...row.title.trim()].length > 120) error = '请填写 1 至 120 字的标题'
    else if (row.videos > 0 && row.videos <= 2 && !config.video_collection_ids?.length) error = '请选择公共视频合集'
    else if (row.video?.active === false || row.image?.active === false) error = '同名合集已停用，请改名'
    else if ((row.video && config.video_collection_ids?.includes(row.video.id)) ||
        (row.image && config.image_collection_ids?.includes(row.image.id))) error = '与公共合集同名，请改名'
    const issue = canImportFolder(row) && row.checked && (!!error || (needsReuse && !row.reuse))
    if (issue) issues++
    return { row, videoSame, imageSame, needsReuse, error, issue }
  })
  return { entries, count: selected.length, videos, images, imported, newVideos: created.video.size, newImages: created.image.size, issues }
}
