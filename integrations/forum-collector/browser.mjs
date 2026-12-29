import fs from 'node:fs';
import path from 'node:path';
import { setTimeout as sleep } from 'node:timers/promises';
import { evaluate, wsRequest, withWsSession, waitForEvent } from './cdp.mjs';
import { forumPage, canReadThread, sharedPage, sharedPreview, keepShared } from './shared-115.mjs';
import { backupPage, chromePreview, idleTicket, closeIdle } from './chrome.mjs';

const backup = process.env.FORUM_BROWSER === 'chrome';
const currentPage = backup ? backupPage : sharedPage;
const previewTab = backup ? chromePreview : sharedPreview;

// 仅处理站内普通跳转。真人验证、权限或登录提示交由人工处理。
async function checkForum(ws) {
  for (let i = 0; i < 3; i++) {
    const state = await evaluate(ws, `(() => {
      if (!['https://sehuatang.org','https://www.sehuatang.org'].includes(location.origin)) return 'invalid';
      const text = document.title + ' ' + (document.body?.innerText || '').slice(0,2200);
      if (/请稍候|Just a moment|正在进行安全验证|Verify you are human|正在验证您是否是真人/i.test(text) ||
          document.querySelector('#challenge-running,#challenge-stage,iframe[src*="challenges.cloudflare.com"]')) return 'verify';
      const next = document.querySelector('.enter-btn');
      if (!next) return 'ok';
      if (next.closest('form') || !/确认访问|Continue/i.test(next.innerText) ||
          !/您即将访问|You are about to visit/i.test(text) || /同意|协议|年龄|满18岁|over 18/i.test(text)) return 'verify';
      next.click();
      return 'wait';
    })()`);
    if (state === 'ok') return;
    if (state !== 'wait') break;
    await sleep(4000);
  }
  throw Error('confirmation gate');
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
      await sleep(3600);
    });
  } catch {
    await wsRequest(page.webSocketDebuggerUrl, 'Page.navigate', { url });
    await sleep(3600);
  }
}

async function lightThread(url) {
  const page = await currentPage();
  if (!canReadThread(page.url, url)) return null;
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
    const previews = [];
    for (const img of root.querySelectorAll('img')) {
      const raw = img.getAttribute('zoomfile') || img.getAttribute('file') ||
        img.getAttribute('data-src') || img.getAttribute('src');
      if (!raw) continue;
      const src = new URL(raw, url);
      if (/(?:static|template|uc_server|source\\/plugin|avatar|face|smiley|common|images?)\\//i.test(src.pathname) ||
          /(?:avatar|smiley|logo|icon|loading|placeholder|blank|none)\\./i.test(src.pathname)) continue;
      if (/^https?:$/.test(src.protocol) && /\\.(jpe?g|png|gif|webp|bmp)$/i.test(src.pathname)) {
        if (!previews.includes(src.href)) previews.push(src.href);
        if (previews.length >= 12) break;
      }
    }
    // 优先保留首张及不同图床的候选，避免同一主机中断时反复等待。
    const first = new Map();
    for (const src of previews) {
      const host = new URL(src).hostname;
      if (!first.has(host)) first.set(host, src);
    }
    return {html, url: response.url, previews: [...new Set([...first.values(), ...previews])].slice(0, 3)};
  })()`);
}

async function extract(targetUrl = '') {
  const page = await currentPage();
  if (forumPage(targetUrl) === 'forumdisplay') {
    await boardNavigate(page, targetUrl);
  } else if (targetUrl) {
    await wsRequest(page.webSocketDebuggerUrl, 'Page.navigate', { url: targetUrl });
    await sleep(3600);
  }
  await checkForum(page.webSocketDebuggerUrl);
  const value = await evaluate(page.webSocketDebuggerUrl, `(() => {
    const links = Array.from(document.links).map(a => ({url: a.href, text: (a.innerText || a.textContent || '').trim()}));
    return {url: location.href, title: document.title, text: document.body ? document.body.innerText : '', html: document.documentElement ? document.documentElement.outerHTML : '', links};
  })()`);
  if (!forumPage(value?.url)) throw Error('论坛地址异常');
  console.log(JSON.stringify({ ok: true, ...value }));
}

function extFromContentType(contentType) {
  const type = String(contentType || '').toLowerCase();
  if (type.includes('jpeg') || type.includes('jpg')) return 'jpg';
  if (type.includes('png')) return 'png';
  if (type.includes('gif')) return 'gif';
  if (type.includes('webp')) return 'webp';
  if (type.includes('bmp')) return 'bmp';
  return 'jpg';
}

function sameUrl(left, right) {
  return String(left || '').split('#', 1)[0] === String(right || '').split('#', 1)[0];
}

async function downloadFirstImage(targetUrl = '', outDir = '', basename = '') {
  if (!targetUrl || !outDir || !basename) {
    console.log(JSON.stringify({ ok: false, reason: 'usage: download-image <thread-url> <out-dir> <basename>' }));
    return;
  }

  const page = await currentPage();
  await wsRequest(page.webSocketDebuggerUrl, 'Page.navigate', { url: targetUrl });
  await sleep(3600);
  await checkForum(page.webSocketDebuggerUrl);
  const image = await evaluate(page.webSocketDebuggerUrl, `(() => {
    const skipPath = new RegExp('(?:static|template|uc_server|source/plugin|avatar|face|smiley|common|images?)/', 'i');
    const skipName = new RegExp('(?:avatar|smiley|logo|icon|loading|placeholder|blank|none)\\.', 'i');
    const root = document.querySelector('[id^="postmessage_"]') || document.querySelector('#postlist') || document.body;
    for (const el of Array.from(root.querySelectorAll('img'))) {
      const raw = el.getAttribute('zoomfile') || el.getAttribute('file') || el.getAttribute('data-src') || el.currentSrc || el.src || '';
      if (!raw || raw.startsWith('data:') || raw.startsWith('blob:')) continue;
      const url = new URL(raw, location.href).href;
      const width = el.naturalWidth || el.width || 0;
      const height = el.naturalHeight || el.height || 0;
      if (skipPath.test(url) || skipName.test(url)) continue;
      if (!/^https?:/i.test(url)) continue;
      if (!/\\.(?:jpe?g|png|gif|webp|bmp)(?:$|[?&#])/i.test(url) && (width < 80 || height < 80)) continue;
      return { url, width, height };
    }
    return null;
  })()`);
  if (!image?.url) {
    console.log(JSON.stringify({ ok: false, reason: 'no first post image found' }));
    return;
  }

  return previewTab(targetUrl, image, outDir, basename, savePreview);
}

async function savePreview(page, targetUrl, image, outDir, basename) {
  const downloaded = await withWsSession(page.webSocketDebuggerUrl, async ({ send, events }) => {
    await send('Network.enable');
    await send('Network.setCacheDisabled', { cacheDisabled: true });
    const nav = await send('Page.navigate', { url: image.url, referrer: targetUrl });
    if (nav.errorText || nav.isDownload) throw Error('图片连接失败');
    const requestEvent = await waitForEvent(events, (event) => (
      event.method === 'Network.requestWillBeSent' && sameUrl(event.params?.request?.url, image.url)
    ));
    const requestId = requestEvent.params.requestId;
    const responseEvent = await waitForEvent(events, (event) => {
      return event.method === 'Network.responseReceived' && event.params?.requestId === requestId;
    });
    const response = responseEvent.params.response;
    if (response.status !== 200 || !response.mimeType?.toLowerCase().startsWith('image/')) {
      throw Error('预览地址未返回图片');
    }
    const complete = await waitForEvent(events, (event) => (
      ['Network.loadingFinished', 'Network.loadingFailed'].includes(event.method) && event.params?.requestId === requestId
    ));
    if (complete.method === 'Network.loadingFailed') throw Error('图片传输中断');
    const body = await send('Network.getResponseBody', { requestId });
    return {
      source_url: response.url || image.url,
      content_type: response.mimeType || '',
      data: body?.base64Encoded ? body.body : Buffer.from(body?.body || '', 'utf8').toString('base64'),
    };
  });
  if (!downloaded?.data || !String(downloaded.content_type || '').toLowerCase().startsWith('image/')) {
    console.log(JSON.stringify({ ok: false, reason: 'image response body unavailable', source_url: image.url }));
    return;
  }

  fs.mkdirSync(outDir, { recursive: true, mode: 0o700 });
  const safeBase = basename.replace(/[^a-zA-Z0-9_.-]/g, '_').slice(0, 80) || 'image';
  const outPath = path.join(outDir, `${safeBase}.${extFromContentType(downloaded.content_type)}`);
  fs.writeFileSync(outPath, Buffer.from(downloaded.data, 'base64'), { mode: 0o600 });
  try { fs.chmodSync(outPath, 0o600); } catch {}
  console.log(JSON.stringify({
    ok: true,
    path: outPath,
    source_url: downloaded.source_url,
    content_type: downloaded.content_type,
    width: image.width,
    height: image.height,
    size: fs.statSync(outPath).size,
  }));
}

const [cmd, target, dir, name] = process.argv.slice(2);
try {
  if (cmd === 'keep' && !backup) await keepShared();
  else if (cmd === 'idle-ticket' && backup) console.log(await idleTicket());
  else if (cmd === 'idle-close' && backup) await closeIdle(target);
  else if (!forumPage(target)) throw Error('不在论坛采集范围内');
  else if (cmd === 'extract') await extract(target);
  else if (cmd === 'light-thread') console.log(JSON.stringify(await lightThread(target)));
  else if (cmd === 'light-image') await previewTab(target, { url: fs.readFileSync(0, 'utf8') }, dir, name, savePreview);
  else if (cmd === 'download-image') await downloadFirstImage(target, dir, name);
  else throw Error('未知采集操作');
} catch (e) {
  console.log(JSON.stringify({ok:false,reason:e.message === 'confirmation gate' ? e.message : '浏览器读取失败'}));
  process.exitCode = 1;
}
