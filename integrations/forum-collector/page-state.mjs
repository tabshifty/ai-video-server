import {setTimeout as sleep} from 'node:timers/promises';
import {evaluate} from './cdp.mjs';

// 此函数在论坛页内执行。只允许在完成导航后处理站内普通确认跳转。
export function forumState(advance) {
  if (!['https://sehuatang.org', 'https://www.sehuatang.org'].includes(location.origin)) return 'invalid';
  const text = document.title + ' ' + (document.body?.innerText || '').slice(0, 2200);
  const content = document.querySelector('tbody[id^=normalthread_], [id^=postmessage_]');
  if (document.querySelector('#challenge-running,#challenge-stage,iframe[src*="challenges.cloudflare.com"]') ||
      (!content && /请稍候|请验证您是真人|Just a moment|正在进行安全验证|Verify you are human|正在验证您是否是真人/i.test(text))) {
    return 'verification';
  }
  if (document.activeElement?.matches('textarea, [contenteditable=true], input:not([type=hidden])') ||
      Array.from(document.querySelectorAll('input[type=password]')).some(el => el.value)) return 'manual';
  const next = document.querySelector('.enter-btn');
  if (!next) return 'ok';
  if (next.closest('form') || !/确认访问|Continue/i.test(next.innerText) ||
      !/您即将访问|You are about to visit/i.test(text) || /同意|协议|年龄|满18岁|over 18/i.test(text)) {
    return 'verification';
  }
  if (advance) next.click();
  return 'wait';
}

const inspect = (ws, advance) => evaluate(ws, `(${forumState})(${advance})`);

// 下一轮可能在人工验证过程中启动。先读当前状态，绝不导航、收起或点击验证页。
export async function protectPage(page) {
  if (page.url === 'about:blank') return;
  const state = await inspect(page.webSocketDebuggerUrl, false);
  if (state !== 'ok' && state !== 'wait') throw Error(state);
}

export async function checkForum(ws) {
  for (let i = 0; i < 3; i++) {
    const state = await inspect(ws, true);
    if (state === 'ok') return;
    if (state !== 'wait') throw Error(state);
    await sleep(4000);
  }
  throw Error('普通跳转未完成');
}
