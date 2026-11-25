import { describe, expect, it } from 'vitest'
import {
  buildDramaUploadOrder,
  buildDramaUploadRows,
  countReplaceRows,
  defaultEpisodeTitle,
  hasBlockingDramaRows,
  isVideoFilename,
  parseEpisodeNo,
  resolveRowStates,
  retitleRows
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

  it('只把视频扩展名视为可上传文件', () => {
    expect(isVideoFilename('01.mp4')).toBe(true)
    expect(isVideoFilename('S01E02.MKV')).toBe(true)
    expect(isVideoFilename('02.jpg')).toBe(false)
    expect(isVideoFilename('第2集.srt')).toBe(false)
    expect(isVideoFilename('无扩展名')).toBe(false)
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

  it('手工改集号后同步未编辑的默认标题', () => {
    const previous = [
      { episodeNo: 1080, title: '第1080集' },
      { episodeNo: 2, title: '自定标题' }
    ]
    const next = [
      { episodeNo: 8, title: '第1080集' },
      { episodeNo: 3, title: '自定标题' }
    ]
    const retitled = retitleRows(previous, next)
    expect(retitled[0].title).toBe('第8集')
    expect(retitled[1].title).toBe('自定标题')
  })

  it('按集号升序上传', () => {
    const rows = resolveRowStates([
      { filename: 'b.mp4', episodeNo: 9, title: '第9集' },
      { filename: 'a.mp4', episodeNo: 2, title: '第2集' }
    ])
    expect(buildDramaUploadOrder(rows).map((row) => row.episodeNo)).toEqual([2, 9])
  })
})
