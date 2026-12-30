import { describe, expect, it } from 'vitest'
import { fileQuality, replaceSeasons, selectSeason, replacementItems } from './tvReplace'

const candidate = (id, episode, season = 1, group = 'a') => ({
  id, number: episode, season, group_id: group, selected: true,
  replace_target: { episode_id: group+'-'+season+'-'+episode, revision: 3 }
})
const groups = { a: {series_id:'one'}, b: {series_id:'two'}, c: {series_id:'one'} }

describe('电视剧批量换源', () => {
  it('按剧、季划分，跨页整季选择，不提交空位、已发布、已忽略或无目标的文件', () => {
    const eligible = Array.from({length:45}, (_,i)=> candidate('a'+i, i+1))
    const rows = [...eligible, candidate('next',1,2), candidate('other',1,1,'b'),
      {...candidate('done',46), published:true}, {...candidate('skip',47),ignored:true},
      {...candidate('free',48),replace_target:null}]
    const seasons = replaceSeasons(rows, groups)
    expect(seasons).toHaveLength(3)
    const season = seasons.find(s=>s.seriesId==='one' && s.season===1)
    expect(season.rows).toEqual(eligible)
    const chosen = selectSeason(season.rows, {})
    expect(replacementItems(season.rows, chosen)).toHaveLength(45)
    expect(replacementItems(season.rows, {})).toEqual([])
    expect(replacementItems(season.rows, chosen).at(-1)).toEqual({id:'a44',episode_id:'a-1-45',revision:3})
  })
  it('同集多版本不自动选，保留手选版本，来源版本变化后旧选择失效', () => {
    const first = candidate('first',1)
    const alt = {...candidate('alt',1), group_id:'c'}
    const other = candidate('other',2)
    const rows = replaceSeasons([other,first,alt],groups)[0].rows
    const key = first.replace_target.episode_id
    expect(selectSeason(rows, {})).not.toHaveProperty(key)
    const chosen = selectSeason(rows, {[key]:{id:alt.id,revision:3}})
    expect(replacementItems(rows,chosen).map(x=>x.id)).toEqual(['alt','other'])
    alt.replace_target.revision++
    expect(replacementItems(rows, chosen).map(x=>x.id)).toEqual(['other'])
  })
  it('重试整季时不会用剩余候选覆盖本次已换过的集，仍可手动再换', () => {
    const alt = candidate('alt', 1)
    const rows = [alt, candidate('retry', 2)]
    const key = alt.replace_target.episode_id
    const done = new Set([key])
    expect(replacementItems(rows, selectSeason(rows, {}, done)).map(x=>x.id)).toEqual(['retry'])
    const manual = { [key]: { id: 'alt', revision: 3 } }
    expect(replacementItems(rows, selectSeason(rows, manual, done))).toHaveLength(2)
  })
  it('只从文件名的清晰度标记提取，不把集号、年份、大小当成画质', () => {
    expect(fileQuality('某剧.S02E18.1080p.WEB.mkv')).toBe('1080P')
    expect(fileQuality('某剧第03集【4K】.mp4')).toBe('4K')
    expect(fileQuality('某剧.3840x2160.H265.mkv')).toBe('3840×2160')
    expect(fileQuality('某剧.S01E1080.2026.264Kbps.mkv')).toBe('')
  })
})
