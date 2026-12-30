// 只管理独立备用 Chrome，任何失败都不触碰其他实例。
import { spawnSync } from 'node:child_process';
import { setTimeout as sleep } from 'node:timers/promises';
import { fileURLToPath } from 'node:url';
import { getJson, wsRequest, evaluate } from './cdp.mjs';
import { forumPage } from './shared-115.mjs';
import { protectPage } from './page-state.mjs';
import { createHash } from 'node:crypto';

const CHROME = '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome';
const PROFILE = fileURLToPath(new URL('../chrome', import.meta.url));
const localCDP = 'http://127.0.0.1:9222/json';

function forumChromeListening() {
  const opts = { encoding: 'utf8', timeout: 2000 };
  const result = spawnSync('/usr/sbin/lsof', ['-nP', '-iTCP:9222', '-sTCP:LISTEN', '-Fpn'], opts);
  if (result.status === 1 && !result.stdout && !result.stderr) return false;
  const match = result.stdout?.trim().match(/^p(\d+)\n(?:f[^\n]*\n)?n127\.0\.0\.1:9222$/);
  if (result.status !== 0 || !match) throw new Error('无法确认 9222 仅在本机监听');

  const owner = spawnSync('/bin/ps', ['-ww', '-p', match[1], '-o', 'command='], opts);
  const command = owner.stdout?.trim();
  if (owner.status !== 0 || !command?.startsWith(CHROME + ' ') ||
      !(command + ' ').includes(' --user-data-dir=' + PROFILE + ' ')) {
    throw new Error('9222 已被其他进程或浏览器配置占用');
  }
  if (!(command + ' ').includes(' --disable-extensions ')) throw Error('备用浏览器参数不匹配');
  return true;
}

export async function backupPage() {
  if (!forumChromeListening()) {
    const start = spawnSync('/usr/bin/open', ['-n','-g','-j','-a','/Applications/Google Chrome.app','--args',
      '--user-data-dir=' + PROFILE, '--remote-debugging-address=127.0.0.1', '--remote-debugging-port=9222',
      '--no-first-run', '--no-default-browser-check', '--disable-extensions', 'about:blank'], {timeout:8000});
    if (start.status !== 0) throw Error('无法启动备用 Chrome');
    for (let i = 0; i < 28 && !forumChromeListening(); i++) await sleep(250);
  }
  if (!forumChromeListening()) throw Error('备用 Chrome 未就绪');
  const pages = (await getJson(localCDP)).filter(t => t.type === 'page');
  if (pages.length === 1 && (pages[0].url === 'about:blank' || forumPage(pages[0].url))) return pages[0];
  if (pages.length) throw Error('备用 Chrome 正在人工操作');
  const {webSocketDebuggerUrl: ws} = await getJson(localCDP + '/version');
  const {targetId} = await wsRequest(ws, 'Target.createTarget', {url:'about:blank',background:true});
  return (await getJson(localCDP)).find(t => t.id === targetId);
}

async function idleTicket(browser = {}) {
  if (process.platform !== 'darwin' || !forumChromeListening()) return '';
  const info = await getJson(localCDP + '/version');
  browser.ws = info.webSocketDebuggerUrl;
  if (!browser.ws?.startsWith('ws://127.0.0.1:9222/devtools/browser/')) return '';
  // 后台标签页也可能报告 hasFocus；只依据 macOS 实际前台应用的 PID。
  const front = spawnSync('/usr/bin/osascript', ['-l', 'JavaScript', '-e',
    'ObjC.import("AppKit"); $.NSWorkspace.sharedWorkspace.frontmostApplication.processIdentifier'],
    { encoding: 'utf8', timeout: 3000 });
  if (front.status !== 0 || !/^\d+$/.test(front.stdout.trim())) return '';
  const processes = await wsRequest(browser.ws, 'SystemInfo.getProcessInfo');
  const owner = processes.processInfo.find(p => p.type === 'browser');
  if (!owner || owner.id === Number(front.stdout)) return '';
  const pages = (await getJson(localCDP)).filter(tab => tab.type === 'page');
  if (pages.length > 1) return '';
  const page = pages[0];
  if (page && page.url !== 'about:blank') {
    if (!forumPage(page.url)) return '';
    try { await protectPage(page); } catch { return ''; }
    const safe = await evaluate(page.webSocketDebuggerUrl, `(() => {
      if (document.querySelector('.enter-btn') || document.activeElement?.matches(
          'input, textarea, [contenteditable=true]')) return false;
      if (Array.from(document.querySelectorAll('input[type=password]')).some(el => el.value)) return false;
      if (/请稍候|Just a moment|正在进行安全验证|Verify you are human|确认访问|满18岁，请点此进入/i.test(
          document.title + ' ' + document.body.innerText)) return false;
      return Boolean(document.querySelector('tbody[id^=normalthread_], [id^=postmessage_], #messagetext'));
    })()`);
    if (!safe) return '';
  }
  return createHash('sha256').update(JSON.stringify([browser.ws, page?.id, page?.url])).digest('hex');
}

async function closeIdle(ticket) {
  const browser = {};
  if (!ticket || ticket !== await idleTicket(browser)) return;
  await wsRequest(browser.ws, 'Browser.close');
  for (let i = 0; i < 20 && forumChromeListening(); i++) await sleep(100);
}

async function chromePreview(targetUrl, image, outDir, basename, savePreview) {
  if (!forumChromeListening() || !forumPage(targetUrl) || !/^https?:\/\//i.test(image.url)) {
    throw new Error('无法复用预览图');
  }
  const ws = (await getJson(localCDP + '/version')).webSocketDebuggerUrl;
  const { targetId } = await wsRequest(ws, 'Target.createTarget', { url: 'about:blank', background: true });
  try {
    const page = (await getJson(localCDP)).find(t => t.id === targetId);
    if (!page?.webSocketDebuggerUrl) throw new Error('未取得预览图页面');
    await savePreview(page, targetUrl, image, outDir, basename);
  } finally {
    await wsRequest(ws, 'Target.closeTarget', { targetId }).catch(() => {});
  }
}

export { idleTicket, closeIdle, chromePreview };
