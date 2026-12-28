import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import vm from 'node:vm';
import { createHash } from 'node:crypto';

const source = fs.readFileSync(new URL('light.js', import.meta.url), 'utf8');
const board = 'https://sehuatang.org/forum.php?mod=forumdisplay&fid=95';
const thread = 'https://sehuatang.org/thread-123-1-1.html';
function fixture(options = {}) {
  const calls = [];
  const page = { type: 'page', id: 'p', url: board, webSocketDebuggerUrl: 'ws://page' };
  const env = vm.createContext({
    URL, createHash, PORT: options.port ?? 9222, process: { platform: 'darwin' },
    forumChromeListening: () => options.owned ?? true,
    getJson: async url => url.endsWith('/version')
      ? { webSocketDebuggerUrl: 'ws://127.0.0.1:9222/devtools/browser/' + (options.id || 'a') }
      : options.pages || [page],
    evaluate: async () => options.safe ?? true,
    spawnSync: () => ({status: 0, stdout: '55'}),
    wsRequest: async (ws, method) => method === 'SystemInfo.getProcessInfo'
      ? { processInfo: [{type: 'browser', id: options.front ? 55 : 66}] } : calls.push(method),
    sleep: async () => {},
  });
  vm.runInContext(source, env);
  return { env, calls };
}

test('空闲退出只接受同一个专用实例，不能自行启动浏览器', async () => {
  const { env, calls } = fixture();
  const ticket = await env.idleTicket();
  assert.match(ticket, /^[a-f0-9]{64}$/);
  for (const options of [{ id: 'b' }, { front: true }, { owned: false }, { safe: false }, { port: 9333 },
    { pages: [{ type: 'page', url: 'https://example.org/' }] },
    { pages: [{ type: 'page', url: board }, { type: 'page', url: board }] }]) {
    const other = fixture(options);
    await other.env.closeIdle(ticket);
    assert.deepEqual(other.calls, []);
  }
  await env.closeIdle('');
  assert.deepEqual(calls, []);
  await env.closeIdle(ticket);
  assert.deepEqual(calls, ['Browser.close']);
});

test('只使用同源 HTTPS 版块或帖子页面读取目标帖', () => {
  const { env } = fixture();
  assert.equal(env.canReadThread(board, thread), true);
  assert.equal(env.canReadThread(thread, board), false);
  for (const url of ['about:blank', 'https://sehuatang.org.evil.org/', 'https://sehuatang.org/login.php',
    'https://www.sehuatang.org/thread-123-1-1.html', 'http://sehuatang.org/thread-123-1-1.html'])
    assert.equal(env.canReadThread(url, thread), false);
});

test('正文请求脚本可执行，跨站、缺正文、验证页面都不接受', async () => {
  const calls = [];
  const data = { type: 'page', url: board, webSocketDebuggerUrl: 'ws://page' };
  const context = {
    URL, PORT: 9222, forumChromeListening: () => true, getJson: async () => [data],
    evaluate: (ws, expr) => vm.runInNewContext(expr, {
      URL, AbortSignal, location: new URL(board), document: {
        querySelector: () => true,
        createElement: () => ({content: {querySelector: () => null}}),
      },
      fetch: async (url, options) => {
        calls.push(options.mode);
        return { status: 200, headers: { get: () => 'text/html' }, text: () => '<html>确认访问</html>' };
      },
    }),
  };
  vm.runInNewContext(source, context);
  assert.equal(await context.lightThread(thread), null);
  assert.equal(await context.lightThread('https://example.org/thread-123-1-1.html'), null);
  assert.deepEqual(calls, ['same-origin']);
});

test('版块过滤会话故障时仍走原始导航', async () => {
  const { env, calls } = fixture();
  env.NAVIGATE_WAIT_MS = 5000;
  env.withWsSession = async () => { throw new Error('session closed'); };
  await env.boardNavigate({ webSocketDebuggerUrl: 'ws://page' }, board);
  assert.deepEqual(calls, ['Page.navigate']);
});

test('预览图下载失败只清理本次临时页', async () => {
  const { env } = fixture();
  const closed = [];
  env.getJson = async url => url.endsWith('/version') ? { webSocketDebuggerUrl: 'ws://browser' }
    : [{ id: 'board' }, { id: 'image', webSocketDebuggerUrl: 'ws://image' }];
  env.wsRequest = async (ws, method, params) => {
    if (method === 'Target.createTarget') return { targetId: 'image' };
    if (method === 'Target.closeTarget') closed.push(params.targetId);
  };
  env.savePreview = async () => { throw new Error('timeout'); };
  await assert.rejects(env.previewTab(thread, { url: 'https://example.org/image.jpg' }), /timeout/);
  assert.deepEqual(closed, ['image']);
});
