import { describe, expect, it } from 'vitest'
import { subtitleBadges, subtitleOrigin, subtitleCoverage, missingSubtitles } from './subtitleStatus'

describe('字幕管理', () => {
  it('区分网盘外挂、本地上传与内嵌，提取缓存不会重复计数', () => {
    expect(subtitleOrigin({source_type:'uploaded', metadata:{sidecar_key:'x'}})).toBe('115 外挂')
    expect(subtitleOrigin({source_type:'uploaded'})).toBe('本地上传')
    expect(subtitleOrigin({source_type:'uploaded', metadata:{sidecar_key:'x', embedded_index:0}})).toBe('内嵌提取')
    expect(subtitleBadges({cloud:1, local:1, embedded:1, probed:3, sup:true}).map(t => t.text))
      .toEqual(['外挂 2','内嵌 3','SUP'])
  })
  it('未关联与扫描状态分开，已有字幕和错误可同时显示', () => {
    expect(subtitleBadges({})[0].text).toBe('未关联')
    expect(subtitleBadges({scanning:true})[0].text).toBe('扫描中')
    expect(subtitleBadges({local:1,failed:true}).map(t=>t.text)).toEqual(['外挂 1','扫描失败'])
  })
  it('按可播放集统计，未绑定和扫描中不能重复补齐', () => {
    const rows = [{playable:false}, ...[{cloud:2},{probed:1},{scanning:true},{failed:true},{}].map(subtitles=>({playable:true,subtitles}))]
    expect(subtitleCoverage(rows)).toEqual({covered:2,total:5})
    expect(rows.filter(missingSubtitles)).toEqual(rows.slice(4))
  })
})
