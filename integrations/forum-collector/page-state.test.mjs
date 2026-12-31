import {test} from 'node:test';
import assert from 'node:assert/strict';
import vm from 'node:vm';
import {forumState, verificationReader, checkForum, protectPage} from './page-state.mjs';

function simulation(states) {
  let elapsed = 0;
  const modes = [];
  const read = verificationReader({
    now: () => elapsed,
    pause: async ms => { elapsed += ms; },
    read: async (_ws, mode) => {
      modes.push(mode);
      const value = states.length > 1 ? states.shift() : states[0];
      if (value instanceof Error) throw value;
      return value;
    },
  });
  return {read, modes, elapsed: () => elapsed};
}

test('原页验证自动结束后继续，过渡文档和短暂断连不能当作成功', async () => {
  const sim = simulation(['verification', Error('导航中'), 'loading', 'ok']);
  await protectPage({url:'https://sehuatang.org/thread-1-1-1.html'}, sim.read);
  assert.equal(sim.elapsed(), 3000);
  assert.deepEqual(sim.modes, ['protect', 'resume', 'resume', 'resume']);
});

test('导航前后共用 30 秒，超时不触发确认点击，等待不消耗普通跳转次数', async () => {
  const sim = simulation(['verification', 'ok', 'verification']);
  await protectPage({url:'https://sehuatang.org/thread-1-1-1.html'}, sim.read);
  await assert.rejects(checkForum('ws', sim.read), /verification/);
  assert.equal(sim.elapsed(), 30000);
  assert.equal(sim.modes.filter(m => m === 'advance').length, 1);
  assert.equal(sim.modes.at(-1), 'resume');
});

test('验证后出现普通确认页需再核实，输入、跨站及普通错误不重复等待', async () => {
  const sim = simulation(['verification','verification','wait','ok']);
  await checkForum('ws', sim.read);
  assert.deepEqual(sim.modes, ['advance','resume','resume','advance']);
  for (const value of ['manual', 'invalid', Error('读取出错')]) {
    const probe = simulation([value]);
    await assert.rejects(checkForum('ws', probe.read));
    assert.equal(probe.elapsed(), 0);
  }
});

function probe({text = '', content = false, challenge = false, input = false, origin, advance = true,
                notice = '', username = null, password = '', activated = false, idle = false,
                thread = true, otherUsername = '', button = text.includes('确认访问'), resume = false} = {}) {
  let clicks = 0;
  const activeElement = {
    value: username,
    matches: selector => selector === 'input[type=text][name=username]' ? username !== null : input || username !== null,
  };
  const document = {
    title: '', body: {innerText: text},
    activeElement,
    querySelectorAll: selector => selector === 'input[type=password]' ? [{value:password}] :
      [activeElement, {value:otherUsername}],
    querySelector(selector) {
      if (selector.startsWith('#challenge')) return challenge;
      if (selector.startsWith('tbody')) return content;
      if (selector === '#messagetext' && notice) return {innerText: notice};
      if (selector === '.enter-btn' && button) {
        return {innerText: '确认访问', closest: () => null, click() { clicks++; }};
      }
      return null;
    },
  };
  const state = vm.runInNewContext(`(${forumState})(mode, pageType)`, {
    mode: resume ? 'resume' : idle ? 'idle' : advance ? 'advance' : 'protect',
    pageType: thread ? 'viewthread' : 'forumdisplay',
    navigator: {userActivation: {hasBeenActive: activated}},
    location: {origin: origin || 'https://sehuatang.org'}, document,
  });
  return [state, clicks];
}

test('验证后空白文档不能收起，已恢复的正文和权限提示才可继续', () => {
  assert.deepEqual(probe({resume:true}), ['loading',0]);
  assert.deepEqual(probe({resume:true,content:true}), ['ok',0]);
  assert.deepEqual(probe({resume:true,notice:'抱歉，本帖要求阅读权限高于 10 才能浏览',username:''}), ['ok',0]);
  assert.deepEqual(probe({resume:true,text:'您即将访问 确认访问'}), ['wait',0]);
  assert.deepEqual(probe({resume:true,input:true}), ['manual',0]);
});

test('明确的单帖阅读权限提示自动聚焦空用户名时可读取、复用和空闲回收', () => {
  const notice = '\n抱歉，本帖要求阅读权限高于 10 才能浏览\n';
  for (const mode of [{advance:true}, {advance:false}, {advance:false, idle:true}]) {
    const page = {...mode, text:notice, notice, username:''};
    assert.deepEqual(probe(page), ['ok',0]);
    for (const change of [{activated:true}, {username:'访客'}, {otherUsername:'访客'}, {password:'已填'}, {thread:false},
                          {username:null, input:true}, {content:true}, {notice:'阅读权限: 10'},
                          {notice:'请先登录'}, {notice:''}]) {
      assert.deepEqual(probe({...page,...change}), ['manual',0]);
    }
    assert.deepEqual(probe({...page,challenge:true}), ['verification',0]);
  }
});

test('空闲检查拒绝未知页面、人工输入和未完成的确认跳转', () => {
  const idle = {idle:true, advance:false};
  assert.notEqual(probe(idle)[0], 'ok');
  assert.deepEqual(probe({...idle,content:true}), ['ok',0]);
  assert.deepEqual(probe({...idle,content:true,input:true}), ['manual',0]);
  assert.notEqual(probe({...idle,text:'您即将访问 确认访问'})[0], 'ok');
});

test('回帖提到确认访问范围不阻止回收，实际的确认按钮与验证组件仍受保护', () => {
  const reply = {idle:true, content:true, text:'升级后可以先确认访问范围', button:false};
  assert.deepEqual(probe(reply), ['ok',0]);
  assert.deepEqual(probe({...reply,button:true}), ['verification',0]);
  assert.deepEqual(probe({...reply,challenge:true}), ['verification',0]);
  assert.deepEqual(probe({...reply,text:'正在进行安全验证'}), ['verification',0]);
  assert.deepEqual(probe({...reply,content:false,notice:'确认访问'}), ['verification',0]);
});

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
