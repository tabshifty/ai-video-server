import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import vm from 'node:vm';

const source = fs.readFileSync(new URL(process.env.GATE_SOURCE || 'gate.js', import.meta.url), 'utf8');

function fixture({ stuck = false, missing = false, hidden = false, foreign = false, delayed = false } = {}) {
  let stage = 'challenge';
  let sleeps = 0;
  const calls = [];
  const document = {
    get title() { return stage === 'challenge' ? '请稍候…' : 'SEHUATANG.ORG'; },
    get body() { return { innerText: stage === 'challenge' ? '正在进行安全验证' : stage === 'confirm' ? '您即将访问 / You are about to visit' : '正常内容' }; },
    get documentElement() { return { outerHTML: stage === 'challenge' ? '<script src="/cdn-cgi/challenge-platform/a.js"></script>' : '' }; },
    querySelectorAll() { return stage === 'confirm' ? [{ innerText: '确认访问 / Continue', matches: () => true, click() { stage = 'normal'; } }] : []; },
  };
  const context = vm.createContext({
    evaluate: async (_, expression) => vm.runInNewContext(expression, { document }),
    sleep: async () => { sleeps++; },
    withWsSession: async (_, fn) => fn({ send: async (method, params) => {
      calls.push({ method, params });
      if (method === 'DOM.getDocument') {
        const iframe = { nodeName: 'IFRAME', nodeId: 35, attributes: ['src', foreign ? 'https://evil.example/challenge' : 'https://challenges.cloudflare.com/cdn-cgi/challenge-platform/test'] };
        return { root: { children: [{ shadowRoots: [{ children: missing || (delayed && sleeps === 0) ? [] : [iframe] }] }] } };
      }
      if (method === 'DOM.getBoxModel') return { model: { content: hidden ? [0, 0, 0, 0, 0, 0, 0, 0] : [416, 280, 716, 280, 716, 345, 416, 345] } };
      if (method === 'Page.getLayoutMetrics') return { cssVisualViewport: { clientWidth: 1727, clientHeight: 805 } };
      if (method === 'Input.dispatchMouseEvent' && params.type === 'mouseReleased' && !stuck) stage = 'confirm';
      return {};
    } }),
  });
  vm.runInContext(source, context);
  return { run: () => context.passAgeGateIfPresent('test'), calls, stage: () => stage };
}

test('closed shadow iframe 真人验证后继续点击站点确认页', async () => {
  const f = fixture(); await f.run(); assert.equal(f.stage(), 'normal');
  const events = f.calls.filter(c => c.method === 'Input.dispatchMouseEvent');
  assert.deepEqual(events.map(c => c.params.type), ['mouseMoved', 'mouseMoved', 'mouseMoved', 'mouseMoved', 'mousePressed', 'mouseReleased']);
  assert.equal(events[4].params.x, 437); assert.equal(events[4].params.y, 313);
  assert.equal(f.calls.find(c => c.method === 'DOM.getDocument').params.pierce, true);
});
test('挑战 iframe 延迟出现时等待后重试', async () => {
  const f = fixture({ delayed: true }); await f.run(); assert.equal(f.stage(), 'normal');
});
test('点击无效时最多点击一次，最终报错以触发提醒', async () => {
  const f = fixture({ stuck: true }); await assert.rejects(f.run(), /confirmation gate/);
  assert.equal(f.calls.filter(c => c.params?.type === 'mousePressed').length, 1);
});
for (const kind of ['missing', 'hidden', 'foreign']) {
  test(`${kind} 组件不盲点并明确失败`, async () => {
    const f = fixture({ [kind]: true }); await assert.rejects(f.run(), /confirmation gate/);
    assert.equal(f.calls.filter(c => c.method === 'Input.dispatchMouseEvent').length, 0);
  });
}
