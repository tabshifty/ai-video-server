import { getEd2kInfoHash, getEd2kLinkLabel } from './toolbox.helpers'
import { classifyEd2kIngestLink, ED2K_INGEST_VIDEO, ED2K_INGEST_NOT_VIDEO } from './ed2kIngest.helpers'

export const FORUM_BATCH_LIMIT = 50

function exclusion(task) {
  if (!task) return ''
  if (['imported', 'skipped_existing'].includes(task.import_status)) return '已入库'
  if (task.ingest_batch_id) return '已加入其他批次'
  if (task.local_file_deleted && task.status === 'completed') return '本地文件已删除'
  if (task.import_status === 'failed') return '入库失败，请到云下载任务重试'
  return task.import_status ? '入库中' : ''
}

export function forumCandidates(links, statuses, done = new Set()) {
  const seen = new Set()
  return links.map((href) => {
    const infoHash = getEd2kInfoHash(href)
    const label = getEd2kLinkLabel(href)
    const { kind, reason } = classifyEd2kIngestLink(label)
    let excluded = exclusion(statuses[infoHash])
    if (!infoHash) excluded = '无效链接'
    else if (seen.has(infoHash)) excluded = '重复链接'
    else if (done.has(infoHash)) excluded = '本帖已提交'
    else if (kind === ED2K_INGEST_NOT_VIDEO) excluded = reason
    seen.add(infoHash)
    return { href, infoHash, label, kind, excluded }
  })
}

export function selectForumVideos(rows, omitted = new Set(), done = new Set()) {
  return new Set(rows
    .filter(r => !r.excluded && r.kind === ED2K_INGEST_VIDEO && !omitted.has(r.infoHash) && !done.has(r.infoHash))
    .slice(0, FORUM_BATCH_LIMIT).map(r => r.infoHash))
}

export function updateForumSelection(selected, omitted, hash, checked) {
  if (!checked) {
    selected.delete(hash)
    omitted.add(hash)
  } else if (selected.size < FORUM_BATCH_LIMIT) {
    selected.add(hash)
    omitted.delete(hash)
  }
}

// 下载已完成或进行中也能成功归批，以实际归属判断是否需要续选。
export function forumReceipt(result, omitted, previous = {}) {
  const done = new Set(previous.done)
  const failed = []
  const items = result.items || []
  for (const item of items) {
    if (item.attached) done.add(item.info_hash)
    else failed.push(item)
  }
  const batches = [...(previous.batches || [])]
  if (result.batch?.id) batches.push(result.batch.id)
  return { accepted: items.length - failed.length, failed, done, omitted: new Set(omitted), batches }
}
