import { spawnSync } from 'node:child_process';
import { getJson, withWsSession, wsRequest } from './cdp.mjs';
import { readSession, saveSession } from './session-store.mjs';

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

// 只认本机 115 进程及本服务记录的隔离环境，不按页面顺序或域名认领已有窗口。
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

async function openShared(send, browser, previous, save) {
  let context, page = '';
  if (previous?.browser === browser && previous.context &&
      (await send('Target.getBrowserContexts')).browserContextIds.includes(previous.context)) {
    context = previous.context;
    const {targetInfos} = await send('Target.getTargets');
    const existing = targetInfos.find(t => t.targetId === previous.page);
    if (existing) {
      if (existing.browserContextId !== context || existing.type !== 'page' ||
          (existing.url !== 'about:blank' && !forumPage(existing.url))) {
        throw Error('论坛页面归属异常或正在人工操作');
      }
      page = existing.targetId;
    }
    // 子命令在下载图片过程中被强制退出时，只回收已经登记的那一页。
    if (previous.preview && previous.preview !== previous.page && targetInfos.some(t =>
        t.targetId === previous.preview && t.browserContextId === context && t.type === 'page')) {
      const {success} = await send('Target.closeTarget', {targetId: previous.preview});
      if (!success) throw Error('未能收起中断的图片页');
    }
  }
  const reused = Boolean(context);
  if (!reused) {
    ({browserContextId: context} = await send('Target.createBrowserContext', {disposeOnDetach: false}));
    if (!context) throw Error('无法创建隔离环境');
    try {
      save({browser, context, page});
    } catch (error) {
      await send('Target.disposeBrowserContext', {browserContextId: context});
      throw error;
    }
  }
  // 新建和复用都必须指定无痕环境。未能禁止下载时不能继续打开页面。
  await send('Browser.setDownloadBehavior', { behavior: 'deny', browserContextId: context });
  if (!page) {
    ({targetId: page} = await send('Target.createTarget', {
      url: 'about:blank', browserContextId: context, background: true,
    }));
    if (!page) throw Error('未创建论坛页面');
  }
  const lease = {browser, context, page};
  try {
    save(lease);
  } catch (err) {
    // 未登记的新页面还停在空白页。已有验证页不得因状态文件写入失败被关闭。
    if (page !== previous?.page) {
      const {targetInfo} = await send('Target.getTargetInfo', {targetId: page});
      if (targetInfo.browserContextId === context && targetInfo.targetId === page &&
          targetInfo.url === 'about:blank' && targetInfo.type === 'page') {
        await send('Target.closeTarget', {targetId: page});
      }
    }
    throw err;
  }
  return {lease, reused};
}

async function acquireShared() {
  const browser = await sharedBrowser();
  const previous = readSession();
  const {lease, reused} = await withWsSession(browser, ({send}) =>
    openShared(send, browser, previous, saveSession), 12000);
  await ownedTab(lease, lease.page);
  return {ok: true, lease, reused};
}

async function sharedLease() {
  const lease = JSON.parse(process.env.SEHUATANG_115_LEASE || '{}');
  if (!lease.context || !lease.page || lease.browser !== await sharedBrowser()) throw Error('缺失或过期的采集窗口');
  const record = readSession();
  if (!record || record.browser !== lease.browser || record.context !== lease.context ||
      record.page !== lease.page) throw Error('论坛会话已变化');
  const { browserContextIds } = await wsRequest(lease.browser, 'Target.getBrowserContexts');
  if (!browserContextIds.includes(lease.context)) throw Error('采集隔离环境已失效');
  return record;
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

async function parkShared(checkPage) {
  const lease = await sharedLease();
  const page = await ownedTab(lease, lease.page);
  await checkPage(page);
  const {success} = await wsRequest(lease.browser, 'Target.closeTarget', {targetId: lease.page});
  if (!success) throw Error('未能收起论坛页面');
  // 保留环境，下一轮只补开一个页面。即使更新记录前中断，旧编号也可识别为已关闭。
  saveSession({...lease, page: ''});
  return {ok: true};
}

async function sharedPreview(targetUrl, image, outDir, basename, savePreview) {
  if (forumPage(targetUrl) !== 'viewthread' || !/^https?:\/\//i.test(image.url)) throw Error('无效的预览地址');
  const lease = await sharedLease();
  if (lease.preview) throw Error('上次图片页尚未回收');
  const { targetId } = await wsRequest(lease.browser, 'Target.createTarget', {
    url: 'about:blank', browserContextId: lease.context, background: true,
  });
  if (!targetId || targetId === lease.page) throw Error('未创建独立图片页');
  // 无法验证页面归属时绝不对未知目标发出关闭命令。
  const page = await ownedTab(lease, targetId);
  try {
    saveSession({...lease, preview: targetId});
    return await savePreview(page, targetUrl, image, outDir, basename);
  } finally {
    const closed = await wsRequest(lease.browser, 'Target.closeTarget', {targetId}).catch(() => null);
    if (closed?.success) saveSession(lease);
  }
}

export { forumPage, canReadThread, sharedPage, sharedPreview, acquireShared, parkShared, sharedBrowser };
