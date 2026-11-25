import { describe, expect, it } from 'vitest'
import {
  buildDramaUploadOrder,
  buildDramaUploadRows,
  countReplaceRows,
  defaultEpisodeTitle,
  hasBlockingDramaRows,
  parseEpisodeNo,
  resolveRowStates
} from './dramaUpload.helpers'

describe('短剧上传集号解析', () => {
  it('识别常见文件名写法', () => {
    expect(parseEpisodeNo('01.mp4')).toBe(1)
    expect(parseEpisodeNo('第12集.mp4')).toBe(12)
    expect(parseEpisodeNo('EP03.mkv')).toBe(3)
    expect(parseEpisodeNo('S01E07.mp4')).toBe(7)
    expect(parseEpisodeNo('夜色正浓 08.mp4')).toBe(8)
    expect(parseEpisodeNo('第 5 话.mp4')).toBe(5)
  })

  it('无集号或超过四位数字时返回 0', () => {
    expect(parseEpisodeNo('trailer.mp4')).toBe(0)
    expect(parseEpisodeNo('1080p.mp4')).toBe(0)
    expect(parseEpisodeNo('12345.mp4')).toBe(0)
    expect(parseEpisodeNo('')).toBe(0)
  })

  it('集号标题使用第 N 集', () => {
    expect(defaultEpisodeTitle(3)).toBe('第3集')
    expect(defaultEpisodeTitle(0)).toBe('')
  })
})

describe('短剧上传确认表', () => {
  const files = [
    { name: '01.mp4' },
    { name: '02.mp4' },
    { name: '2.mp4' },
    { name: '无集号.mp4' }
  ]

  it('标记新增、替换、重复与待填集号', () => {
    const rows = buildDramaUploadRows(files, [2])
    expect(rows.map((row) => row.state)).toEqual(['new', 'replace', 'duplicate', 'invalid'])
    expect(rows[0].title).toBe('第1集')
    expect(hasBlockingDramaRows(rows)).toBe(true)
    expect(countReplaceRows(rows)).toBe(1)
  })

  it('手工修正集号后重新计算状态', () => {
    const rows = buildDramaUploadRows(files, [2])
    rows[3].episodeNo = 4
    const resolved = resolveRowStates(rows, [2])
    expect(resolved.map((row) => row.state)).toEqual(['new', 'replace', 'duplicate', 'new'])
    expect(hasBlockingDramaRows(resolved)).toBe(true)

    resolved[2].episodeNo = 5
    const fixed = resolveRowStates(resolved, [2])
    expect(fixed.map((row) => row.state)).toEqual(['new', 'replace', 'new', 'new'])
    expect(hasBlockingDramaRows(fixed)).toBe(false)
  })

  it('按集号升序上传', () => {
    const rows = resolveRowStates([
      { filename: 'b.mp4', episodeNo: 9, title: '第9集' },
      { filename: 'a.mp4', episodeNo: 2, title: '第2集' }
    ])
    expect(buildDramaUploadOrder(rows).map((row) => row.episodeNo)).toEqual([2, 9])
  })
})
