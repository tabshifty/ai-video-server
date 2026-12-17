import { describe, expect, it } from 'vitest'
import { forumCandidates, selectForumVideos, updateForumSelection, forumReceipt } from './forumIngest.helpers'

const hash = n => String(n).padStart(32, '0')
const link = (n, ext = 'mp4') => `ed2k://|file|第${n}集.${ext}|100|${hash(n)}|/`

describe('论坛单帖批量入库', () => {
  it('保留排除原因，未知格式只能手动勾选', () => {
    const rows = forumCandidates([link(1), link(1), link(2, 'zip'), link(3, 'bin'), '无效', link(4), link(5), link(6)], {
      [hash(4)]: { import_status: 'imported' },
      [hash(5)]: { ingest_batch_id: 'batch' },
      [hash(6)]: { status: 'completed', local_file_deleted: true }
    })
    expect(rows.map(r => r.excluded || '')).toEqual(['', '重复链接', '压缩包请改用「压缩包批量入库」', '', '无效链接', '已入库', '已加入其他批次', '本地文件已删除'])
    expect([...selectForumVideos(rows)]).toEqual([hash(1)])
    expect(rows[3].kind).toBe('unknown')
  })

  it('按原帖顺序分批，手动取消后不会再预选，失败可再选', () => {
    const rows = forumCandidates(Array.from({ length: 80 }, (_, i) => link(i + 1)), {})
    const selected = selectForumVideos(rows)
    const omitted = new Set()
    expect(selected.size).toBe(50)
    updateForumSelection(selected, omitted, hash(51), true)
    expect(selected.size).toBe(50)
    updateForumSelection(selected, omitted, hash(1), false)
    const items = [...selected].map(info_hash => ({ info_hash, attached: info_hash !== hash(2) }))
    const receipt = forumReceipt({ items }, omitted)
    expect(receipt.accepted).toBe(48)
    expect(receipt.failed).toHaveLength(1)
    const next = selectForumVideos(rows, receipt.omitted, receipt.done)
    expect(next.size).toBe(31)
    expect(next.has(hash(1))).toBe(false)
    expect(next.has(hash(2))).toBe(true)
    updateForumSelection(next, receipt.omitted, hash(1), true)
    expect(receipt.omitted.size).toBe(0)
    expect(next.has(hash(1))).toBe(true)
  })
})
