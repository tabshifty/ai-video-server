import {setTimeout as sleep} from 'node:timers/promises';
import {evaluate} from './cdp.mjs';
import {forumPage} from './shared-115.mjs';

// 此函数在论坛页内执行。只允许在完成导航后处理站内普通确认跳转。
export function forumState(mode, pageType) {
  if (!['https://sehuatang.org', 'https://www.sehuatang.org'].includes(location.origin)) return 'invalid';
  const body = document.body?.innerText || '';
  const text = document.title + ' ' + body.slice(0, 2200);
  const content = document.querySelector('tbody[id^=normalthread_], [id^=postmessage_]');
  if (document.querySelector('#challenge-running,#challenge-stage,iframe[src*="challenges.cloudflare.com"]') ||
      (!content && /请稍候|请验证您是真人|Just a moment|正在进行安全验证|Verify you are human|正在验证您是否是真人/i.test(text))) {
    return 'verification';
  }
  const next = document.querySelector('.enter-btn');
  const notice = document.querySelector('#messagetext');
  const active = document.activeElement;
  if (Array.from(document.querySelectorAll('input[type=password]')).some(el => el.value) ||
      (notice && Array.from(document.querySelectorAll('input[name=username]')).some(el => el.value))) return 'manual';
  if (active?.matches('textarea, [contenteditable=true], input:not([type=hidden])')) {
    // Discuz 的单帖权限提示会自动聚焦登录框。只放行确认无人操作的空表单。
    const autoFocus = pageType === 'viewthread' && !content && !next &&
      /^抱歉，本帖要求阅读权限高于\s*\d+\s*才能浏览[。！]?$/.test(notice?.innerText.trim()) &&
      active.matches('input[type=text][name=username]') && active.value === '' &&
      navigator.userActivation?.hasBeenActive === false;
    if (!autoFocus) return 'manual';
  }
  if (mode === 'idle') {
    const fullText = document.title + ' ' + body;
    if (next || (!content && fullText.includes('确认访问')) ||
        /请稍候|Just a moment|正在进行安全验证|Verify you are human|满18岁，请点此进入/i.test(fullText)) return 'verification';
    return pageType && (content || notice) ? 'ok' : 'invalid';
  }
  if (!next) return 'ok';
  if (next.closest('form') || !/确认访问|Continue/i.test(next.innerText) ||
      !/您即将访问|You are about to visit/i.test(text) || /同意|协议|年龄|满18岁|over 18/i.test(text)) {
    return 'verification';
  }
  if (mode === 'advance') next.click();
  return 'wait';
}

// 归属和表单状态以同一时刻的实际页面为准，空闲复核与采集共用输入保护。
const inspect = (ws, mode) => evaluate(ws,
  `(${forumState})(${JSON.stringify(mode)}, (${forumPage})(location.href))`);

export async function canCloseIdlePage(page) {
  return await inspect(page.webSocketDebuggerUrl, 'idle') === 'ok';
}

// 下一轮可能在人工验证过程中启动。先读当前状态，绝不导航、收起或点击验证页。
export async function protectPage(page) {
  if (page.url === 'about:blank') return;
  const state = await inspect(page.webSocketDebuggerUrl, 'protect');
  if (state !== 'ok' && state !== 'wait') throw Error(state);
}

export async function checkForum(ws) {
  for (let i = 0; i < 3; i++) {
    const state = await inspect(ws, 'advance');
    if (state === 'ok') return;
    if (state !== 'wait') throw Error(state);
    await sleep(4000);
  }
  throw Error('普通跳转未完成');
}
