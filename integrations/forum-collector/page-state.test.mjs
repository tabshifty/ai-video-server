import {test} from 'node:test';
import assert from 'node:assert/strict';
import vm from 'node:vm';
import {forumState} from './page-state.mjs';

function probe({text = '', content = false, challenge = false, input = false, origin, advance = true} = {}) {
  let clicks = 0;
  const document = {
    title: '', body: {innerText: text},
    activeElement: {matches: () => input},
    querySelectorAll: () => [],
    querySelector(selector) {
      if (selector.startsWith('#challenge')) return challenge;
      if (selector.startsWith('tbody')) return content;
      if (selector === '.enter-btn' && text.includes('确认访问')) {
        return {innerText: '确认访问', closest: () => null, click() { clicks++; }};
      }
      return null;
    },
  };
  const state = vm.runInNewContext(`(${forumState})(${advance})`, {
    location: {origin: origin || 'https://sehuatang.org'}, document,
  });
  return [state, clicks];
}

test('真人验证、交互输入、跨站页面均保留，不点击', () => {
  for (const advance of [true, false]) {
    for (const text of ['Just a moment...', '请稍候…', '请验证您是真人', '您即将访问，请先同意协议并确认访问']) {
      assert.deepEqual(probe({text, advance}), ['verification',0]);
    }
    assert.deepEqual(probe({text:'您即将访问 确认访问', challenge:true, advance}), ['verification',0]);
    assert.deepEqual(probe({input:true, advance}), ['manual',0]);
    assert.deepEqual(probe({origin:'https://115.com', advance}), ['invalid',0]);
  }
});

test('正文含验证关键词仍可读，普通确认跳转仅在导航后执行', () => {
  assert.deepEqual(probe({text:'请稍候',content:true}), ['ok',0]);
  const text='您即将访问 确认访问';
  assert.deepEqual(probe({text,advance:false}), ['wait',0]);
  assert.deepEqual(probe({text,advance:true}), ['wait',1]);
});
