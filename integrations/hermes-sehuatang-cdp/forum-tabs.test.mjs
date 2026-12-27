import { test } from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import vm from 'node:vm';

const root = path.dirname(fileURLToPath(import.meta.url));
const source = fs.readFileSync(path.join(root, 'forum-tabs.js'), 'utf8');
const profile = '/home/test/.hermes/browser-profiles/sehuatang-cdp';
const chrome = '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome';
const page = { type: 'page', webSocketDebuggerUrl: 'ws://127.0.0.1:9222/page' };

function fixture(options = {}) {
  const calls = { starts: 0, creates: 0, reads: 0 };
  let polls = 0;
  const context = vm.createContext({
    PORT: options.port ?? 9222, PROFILE: profile, CHROME: chrome,
    process: { platform: 'darwin', getuid: () => 501 },
    fs: { existsSync: () => !options.missing },
    sleep: async () => {},
    spawnSync(bin, args) {
      if (bin === '/usr/sbin/lsof') {
        if (polls++ < (options.offline ?? 0)) return { status: 1, stdout: '', stderr: '' };
        return { status: 0, stdout: 'p321\nf68\nn' + (options.host ?? '127.0.0.1') + ':9222\n' };
      }
      if (bin === '/bin/ps') {
        assert.equal(args[2], '321');
        return { status: 0, stdout: chrome + ' --user-data-dir=' + (options.profile ?? profile) };
      }
      assert.equal(bin, '/bin/launchctl');
      assert.deepEqual([...args], ['kickstart', 'gui/501/ai.hermes.forum-chrome']);
      calls.starts++;
      return { status: options.fail ? 1 : 0 };
    },
    async getJson(url) {
      if (url.endsWith('/version')) return { webSocketDebuggerUrl: 'ws://browser' };
      if (calls.reads++ < (options.empty ?? 0)) return [{ type: 'service_worker' }];
      return [page];
    },
    async wsRequest(url, method, params) {
      assert.equal(url, 'ws://browser');
      assert.equal(method, 'Target.createTarget');
      assert.equal(params.url, 'about:blank');
      assert.equal(params.background, true);
      calls.creates++;
    },
  });
  vm.runInContext(source, context);
  return { read: context.forumTabs, calls };
}

test('浏览器退出时启动一次，等待端口和页面就绪，后续抓取复用', async () => {
  const f = fixture({ offline: 4, empty: 2 });
  assert.equal((await f.read())[0], page);
  assert.equal((await f.read())[0], page);
  assert.equal(f.calls.starts, 1);
  assert.equal(f.calls.creates, 0);
});

test('仅关闭窗口时只创建一个后台页面', async () => {
  const f = fixture({ empty: 6 });
  assert.equal((await f.read())[0], page);
  assert.equal(f.calls.starts, 0);
  assert.equal(f.calls.creates, 1);
});

test('其他配置、非回环监听和缺失的用户目录均不接管', async () => {
  for (const options of [{ profile: profile + '-other' }, { host: '*' }, { missing: true, offline: 1 }]) {
    const f = fixture(options);
    await assert.rejects(f.read(), /占用|监听|配置目录/);
    assert.deepEqual(f.calls, { starts: 0, creates: 0, reads: 0 });
  }
});

test('启动失败、端口超时和页面超时均停止重试', async () => {
  for (const options of [{ offline: 1, fail: true }, { offline: Infinity }, { empty: Infinity }]) {
    const f = fixture(options);
    await assert.rejects(f.read(), /失败|超时/);
    assert.equal(f.calls.starts + f.calls.creates, 1);
  }
});

test('自定义端口不触发本机启动项', async () => {
  const f = fixture({ port: 9333, offline: Infinity });
  assert.equal((await f.read())[0], page);
  assert.equal(f.calls.starts, 0);
});

test('安装同时覆盖抓取与图片入口，保留只读查询，备份可还原，未知版本拒绝改写', () => {
  const home = fs.mkdtempSync(path.join(os.tmpdir(), 'hermes-browser-'));
  try {
    const scripts = path.join(home, 'scripts');
    fs.mkdirSync(scripts);
    const target = path.join(scripts, 'sehuatang_chrome_cdp.mjs');
    const guard = `  if (!(await isRunning())) {
    console.log(JSON.stringify({ ok: false, reason: 'cdp chrome is not running', port: PORT }));
    return;
  }
`;
    const original = `import { spawn } from 'child_process';
async function findPage(targetUrl = '') {
  const tabs = await getJson(\`http://127.0.0.1:\${PORT}/json\`);
}
async function extract() {
${guard}  return findPage();
}
async function downloadFirstImage() {
${guard}  return findPage();
}
if (cmd === 'status') console.log(await isRunning());`;
    const install = (...args) => spawnSync('python3', [path.join(root, 'install-browser.py'), '--home', home, ...args]);
    fs.writeFileSync(target, original);
    assert.equal(install('--check').status, 0);
    assert.equal(fs.readFileSync(target, 'utf8'), original);
    assert.equal(install().status, 0);
    const updated = fs.readFileSync(target, 'utf8');
    assert.ok(updated.includes('const tabs = await forumTabs();'));
    assert.ok(!updated.includes(guard));
    assert.ok(updated.endsWith("if (cmd === 'status') console.log(await isRunning());"));
    assert.equal(install().status, 0);
    assert.equal(fs.readFileSync(target, 'utf8'), updated);
    const backups = fs.readdirSync(scripts).filter(name => name.includes('.before-browser-'));
    assert.equal(backups.length, 1);
    assert.equal(fs.readFileSync(path.join(scripts, backups[0]), 'utf8'), original);
    fs.writeFileSync(target, 'unknown');
    assert.notEqual(install().status, 0);
    assert.equal(fs.readFileSync(target, 'utf8'), 'unknown');
  } finally { fs.rmSync(home, { recursive: true, force: true }); }
});
