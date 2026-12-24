import { expect, it } from 'vitest'
import { parseMagnets, memberStatus, suggestedFiles } from './magnetBatch'
const hash = '0'.repeat(40)
const link = 'magnet:?xt=urn:btih:' + hash
it('从混合文本提取，按十六进制和 Base32 表示的同一 BTIH 去重', () => {
  const plan = parseMagnets('影片（' + link + '&dn=test.mp4）\n重复 magnet:?xt=urn:btih:' + 'A'.repeat(32) + ' 无效 magnet:?xt=bad')
  expect(plan.links).toEqual([link + '&dn=test.mp4'])
  expect([plan.duplicates, plan.invalid]).toEqual([1, 1])
})
it('不同链接保留，超出 50 条禁止提交', () => {
  expect(parseMagnets(Array.from({length:51}, (_,i)=>link.slice(0,-2)+String(i).padStart(2,'0')).join('\n')).overflow).toBe(true)
})
it('预选时排除样片、已关联和未完成扫描的文件', () => {
  const files = [{id:'a'}, {id:'b',suspect:true}, {id:'c',linked:true}]
  expect(suggestedFiles([{state:'ready',files},{state:'scanning',files:[{id:'d'}]}]).map(file => file.id)).toEqual(['a'])
})
it('区分下载失败、扫描中、无视频、待选和已关联', () => {
  const row = { status: 'completed', state: 'ready', files: [] }
  expect(memberStatus(row)).toBe('无视频')
  expect(memberStatus({ ...row, state: 'pending' })).toBe('扫描中')
  expect(memberStatus({ ...row, status: 'blocked' })).toBe('失败')
  expect(memberStatus({ ...row, files: [{}, { linked: true }] })).toBe('待关联')
  expect(memberStatus({ ...row, files: [{ suspect: true }, { linked: true }] })).toBe('已关联')
})
