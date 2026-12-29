import { spawnSync } from 'node:child_process';
import { getJson, withWsSession, wsRequest } from './cdp.mjs';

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

// 采集进程持有浏览器连接。子命令只使用本轮隔离环境，不能枚举后挑选默认窗口。
const sharedCDP = 'http://127.0.0.1:9333/json';

async function sharedBrowser() {
  const opts = { encoding: 'utf8', timeout: 2500 };
  const result = spawnSync('/usr/sbin/lsof', ['-nP', '-iTCP:9333', '-sTCP:LISTEN', '-Fpn'], opts);
  const match = result.stdout?.trim().match(/^p(\d+)\n(?:f[^\n]*\n)?n127\.0\.0\.1:9333$/);
  if (result.status !== 0 || !match) throw Error('未找到回环监听的 115 浏览器');
  const owner = spawnSync('/bin/ps', ['-ww', '-p', match[1], '-o', 'comm='], opts);
  if (owner.status !== 0 || owner.stdout.trim() !== '/Applications/115Browser.app/Contents/MacOS/115Browser') {
    throw Error('调试端口不属于 115 浏览器');
  }
  const version = await getJson(sharedCDP + '/version');
  if (!version['User-Agent']?.includes('115Browser/') ||
      !/^ws:\/\/127\.0\.0\.1:9333\/devtools\/browser\/[\w-]+$/.test(version.webSocketDebuggerUrl)) {
    throw Error('非预期的 115 浏览器端点');
  }
  return version.webSocketDebuggerUrl;
}

async function openShared(send) {
  const { browserContextId: context } = await send('Target.createBrowserContext', { disposeOnDetach: true });
  if (!context) throw Error('无法创建隔离环境');
  // 仅限制新开的无痕环境，绝不写默认下载策略或下载目录。
  await send('Browser.setDownloadBehavior', { behavior: 'deny', browserContextId: context });
  const { targetId: page } = await send('Target.createTarget', {
    url: 'about:blank', browserContextId: context, background: true,
  });
  if (!page) throw Error('未创建论坛页面');
  return { context, page };
}

async function keepShared() {
  const browser = await sharedBrowser();
  await withWsSession(browser, async ({ send }) => {
    const owned = await openShared(send);
    console.log(JSON.stringify({ ...owned, browser }));
    // 父进程正常完成或异常退出都会关闭管道。意外断连也由浏览器回收隔离环境。
    for await (const _ of process.stdin) { /* 只等 EOF */ }
    await send('Target.disposeBrowserContext', { browserContextId: owned.context });
  }, 3600000);
}

async function sharedLease() {
  const lease = JSON.parse(process.env.SEHUATANG_115_LEASE || '{}');
  if (!lease.context || !lease.page || lease.browser !== await sharedBrowser()) throw Error('缺失或过期的采集窗口');
  const { browserContextIds } = await wsRequest(lease.browser, 'Target.getBrowserContexts');
  if (!browserContextIds.includes(lease.context)) throw Error('采集隔离环境已失效');
  return lease;
}

async function ownedTab(lease, id) {
  if (!id) throw Error('缺少标签编号');
  const { targetInfo: target } = await wsRequest(lease.browser, 'Target.getTargetInfo', { targetId: id });
  if (target.targetId !== id || target.type !== 'page' || target.browserContextId !== lease.context ||
      (target.url !== 'about:blank' && !forumPage(target.url))) throw Error('标签不属于本轮论坛采集');
  const page = (await getJson(sharedCDP)).find(t => t.id === id);
  if (!page || page.type !== 'page' || page.url !== target.url ||
      page.webSocketDebuggerUrl !== 'ws://127.0.0.1:9333/devtools/page/' + id) throw Error('论坛标签已变化');
  return page;
}

async function sharedPage() {
  const lease = await sharedLease();
  return ownedTab(lease, lease.page);
}

async function sharedPreview(targetUrl, image, outDir, basename, savePreview) {
  if (forumPage(targetUrl) !== 'viewthread' || !/^https?:\/\//i.test(image.url)) throw Error('无效的预览地址');
  const lease = await sharedLease();
  const { targetId } = await wsRequest(lease.browser, 'Target.createTarget', {
    url: 'about:blank', browserContextId: lease.context, background: true,
  });
  if (!targetId || targetId === lease.page) throw Error('未创建独立图片页');
  // 无法验证页面归属时只依赖本轮隔离环境回收，绝不对未知目标发出关闭命令。
  const page = await ownedTab(lease, targetId);
  try {
    return await savePreview(page, targetUrl, image, outDir, basename);
  } finally {
    // 只清理刚创建的临时页。连接断开时由本轮隔离环境兜底。
    await wsRequest(lease.browser, 'Target.closeTarget', { targetId }).catch(() => {});
  }
}

export { forumPage, canReadThread, sharedPage, sharedPreview, keepShared, sharedBrowser };
