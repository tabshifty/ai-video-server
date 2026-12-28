// 这些命令均由持有站点锁的脚本调用。查询及退出绝不调用会启动 Chrome 的 findPage。
const localCDP = 'http://127.0.0.1:9222/json';

function forumPage(address) {
  try {
    const url = new URL(address);
    if (!['https://sehuatang.org', 'https://www.sehuatang.org'].includes(url.origin) ||
        url.username || url.password) return '';
    if (/^\/thread-\d+-\d+-\d+\.html$/.test(url.pathname)) return 'viewthread';
    if (url.pathname !== '/forum.php') return '';
    const mod = url.searchParams.get('mod');
    if (mod === 'viewthread' && /^\d+$/.test(url.searchParams.get('tid'))) return mod;
    if (mod === 'forumdisplay' && url.searchParams.get('fid') === '95') return mod;
  } catch {}
  return '';
}

function canReadThread(from, to) {
  return Boolean(forumPage(from)) && forumPage(to) === 'viewthread' &&
    new URL(from).origin === new URL(to).origin;
}

async function idleTicket(browser = {}) {
  if (process.platform !== 'darwin' || PORT !== 9222 || !forumChromeListening(true)) return '';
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
  for (let i = 0; i < 20 && forumChromeListening(true); i++) await sleep(100);
}

async function boardNavigate(page, url) {
  // 过滤仅在版块首次导航的 CDP 会话内生效，验证、正文与图片兜底沿用原路径。
  try {
    await withWsSession(page.webSocketDebuggerUrl, async ({ send }) => {
      await send('Network.enable');
      await send('Network.setBlockedURLs', {
        urls: ['*.jpg*', '*.png*', '*.webp*', '*.gif*', '*.woff*', '*.mp4*'],
      }).catch(() => {});
      await send('Page.navigate', { url });
      await sleep(NAVIGATE_WAIT_MS);
    });
  } catch {
    await wsRequest(page.webSocketDebuggerUrl, 'Page.navigate', { url });
    await sleep(NAVIGATE_WAIT_MS);
  }
}

async function lightThread(url) {
  if (PORT !== 9222 || !forumChromeListening(true)) return null;
  const page = (await getJson(localCDP)).find(t => t.type === 'page' && canReadThread(t.url, url));
  if (!page) return null;
  return evaluate(page.webSocketDebuggerUrl, `(async () => {
    const url = ${JSON.stringify(url)};
    if (new URL(url).origin !== location.origin ||
        !document.querySelector('tbody[id^=normalthread_], [id^=postmessage_]')) return null;
    const response = await fetch(url, { mode: 'same-origin', redirect: 'error',
      cache: 'no-store', signal: AbortSignal.timeout(8000) });
    if (response.status !== 200 || !response.headers.get('content-type')?.includes('text/html')) return null;
    const html = await response.text();
    if (html.length > 2000000 || html.includes('\\uFFFD') || !/<\\/html>/i.test(html)) return null;
    const template = document.createElement('template');
    template.innerHTML = html;
    const root = template.content.querySelector('[id^=postmessage_]');
    if (!root || !root.textContent.trim()) return null;
    let preview = '';
    for (const img of root.querySelectorAll('img')) {
      const raw = img.getAttribute('zoomfile') || img.getAttribute('file') ||
        img.getAttribute('data-src') || img.getAttribute('src');
      if (!raw) continue;
      const src = new URL(raw, url);
      if (/(?:static|template|uc_server|source\\/plugin|avatar|face|smiley|common|images?)\\//i.test(src.pathname) ||
          /(?:avatar|smiley|logo|icon|loading|placeholder|blank|none)\\./i.test(src.pathname)) continue;
      if (/^https?:$/.test(src.protocol) && /\\.(jpe?g|png|gif|webp|bmp)$/i.test(src.pathname)) {
        preview = src.href;
        break;
      }
    }
    return {html, url: response.url, preview};
  })()`);
}

async function previewTab(targetUrl, image, outDir, basename) {
  if (!forumChromeListening(true) || !forumPage(targetUrl) || !/^https?:\/\//i.test(image.url)) {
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
