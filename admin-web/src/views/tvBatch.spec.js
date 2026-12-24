import { describe, expect, it } from 'vitest'
import { proposeNumbers, summarize, clash, changeSeason } from './tvBatch'

describe('电视剧配集预览', () => {
  const rows = Array.from({length:48}, (_,i) => ({ id:i, group_id:'a', season:1, number:i+1, name:(i+1)+'.mp4', selected:i>=24 }))
  it('只调整勾选的后 24 集并可撤销', () => {
    const next = proposeNumbers(rows, 2, 'offset', -24)
    expect(next.map(r => r.number)).toEqual(rows.slice(0,24).map(r => r.number))
    expect(next.every(r => r.season === 2)).toBe(true)
    expect(rows[24].number).toBe(25)
    expect(() => proposeNumbers(rows, 2, 'offset', -25)).toThrow()
  })
  it('自然排序，忽略、未选与已发布项不变', () => {
    const next = proposeNumbers([{name:'10.mp4'}, {name:'2.mp4'}, {name:'1.mp4',ignored:true},{name:'3.mp4',published:true}].map(r=>({...r, selected:true})),1,'sequence',4)
    expect(next.map(r => [r.name,r.number])).toEqual([['2.mp4',4],['10.mp4',5]])
  })
  it('两个分组同剧合并计冲突，跨季不冲突，缺号按集计', () => {
    const a = {group_id:'a', season:1, number:1, selected:true}
    const b = {...a, group_id:'b'}
    const group = {a:{series_id:'1'},b:{series_id:'1'}}
    const all=[a,b,{...b,season:2},{...a,number:3},{...a,ignored:true}]
    expect(summarize(all,group)).toMatchObject({conflicts:1, missing:1, ignored:1})
    expect(clash(a,b,group)).toBe(true)
    expect(clash(a,all[2],group)).toBe(false)
  })
  it('指定季时只补全裸数字，不猜测分辨率', () => {
    expect(changeSeason({name:'03.mkv'},2).number).toBe(3)
    expect(changeSeason({name:'1080.mkv'},2).number).toBeFalsy()
  })
})
