import { expect, it } from 'vitest'
import { pendingActorNames, reconcileActorTokens, actorsChanged } from './avActors'

const first = { id: 'a', name: '演员甲' }
const second = { id: 'b', name: '演员乙', aliases: ['曾用名'] }

it('核对列表只保留尚未关联的名字，兼容合并后的别名、空格和大小写', () => {
  expect(pendingActorNames('演员甲、演员乙、曾用名、Case One、case  one、演员丙、', [first, second]))
    .toEqual(['Case One', '演员丙'])
})

it('关联后同步基本信息，再次保存不会覆盖关联', () => {
  const next = reconcileActorTokens([first], ['a'], [first, second])
  expect(next).toEqual(['a', 'b'])
  expect(actorsChanged(['b', 'a'], [first, second])).toBe(false)
  expect(actorsChanged([], [first])).toBe(true)
})

it('关联和合并时保留手动增删，去掉旧身份和重复的手输姓名', () => {
  expect(reconcileActorTokens([first], ['自填', '演员乙'], [first, second])).toEqual(['b', '自填'])
  expect(reconcileActorTokens([first], ['a', 'c'], [second])).toEqual(['b', 'c'])
  expect(reconcileActorTokens([first, second], ['b'], [first, second])).toEqual(['b'])
  expect(actorsChanged(['a', '自填'], [first])).toBe(true)
})
