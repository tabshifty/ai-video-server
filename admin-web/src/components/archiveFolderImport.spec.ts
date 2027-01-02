import { expect, it } from 'vitest'
import { folderSummary, folderChoices, type FolderRow } from './archiveFolderImport'

function item(directory_id: string, videos: number, images: number): FolderRow {
  return { directory_id, name: directory_id, title: directory_id, videos, images, imported: 0, skipped: 0, checked: true, reuse: false }
}
const config = { video_collection_ids: ['v'] }

it('目录分别按三段视频和一张图片计算新合集，取消的任务不计入', () => {
  const rows = [item('春', 2, 1), item('夏', 3, 0), item('秋', 0, 1), { ...item('冬', 5, 5), checked: false }]
  expect(folderSummary(rows, config)).toMatchObject({ videos: 5, images: 2, newVideos: 1, newImages: 2, issues: 0 })
  expect(folderSummary(rows, {})).toMatchObject({ issues: 1 })
  expect(folderChoices(rows).map(c => c.directory_id)).toEqual(['春', '夏', '秋'])
})

it('同类同名的任务须逐行允许复用，改名或取消选择可解除冲突', () => {
  const rows = [item(' 春  Day ', 3, 1), item('春 day', 3, 1)]
  expect(folderSummary(rows, config).issues).toBe(2)
  rows[0].reuse = rows[1].reuse = true
  expect(folderSummary(rows, config)).toMatchObject({ newVideos: 1, newImages: 1, issues: 0 })
  rows[0].reuse = rows[1].reuse = false
  rows[1].checked = false
  expect(folderSummary(rows, config).issues).toBe(0)
  rows[1].checked = true
  rows[1].title = '夏'
  expect(folderSummary(rows, config).issues).toBe(0)
})

it('复用已有合集必须显式同意，停用、空标题和公共合集冲突不能复用', () => {
  const image = { id: 'img', name: '春', active: true }
  const row = { ...item('春', 1, 2), image }
  expect(folderSummary([row], config).issues).toBe(1)
  row.reuse = true
  expect(folderSummary([row], config)).toMatchObject({ newVideos: 0, newImages: 0, issues: 0 })
  expect(folderChoices([row])[0]).toMatchObject({ directory_id: '春', title: '春', reuse: true, image_id: 'img' })
  expect(folderSummary([row], { ...config, image_collection_ids: ['img'] }).issues).toBe(1)
  image.active = false
  expect(folderSummary([row], config).issues).toBe(1)
  expect(folderSummary([item(' ', 3, 0)], config).issues).toBe(1)
})
