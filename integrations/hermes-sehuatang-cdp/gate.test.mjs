import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import vm from 'node:vm';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';

const root = path.dirname(new URL(import.meta.url).pathname);
const source = fs.readFileSync(path.join(root, process.env.GATE_SOURCE || 'gate.js'), 'utf8');

function fixture({ legacy = false, stuck = false, missing = false, normal = false } = {}) {
  let clicks = 0;
  let gated = !normal;
  const el = {
    innerText: legacy ? '满18岁，请点此进入' : '确认访问 / Continue',
    id: '', className: legacy ? '' : 'button enter-btn',
    matches: (selector) => !legacy && selector === '.enter-btn',
    click() { clicks++; if (!stuck) gated = false; },
  };
  const document = {
    get body() { return { innerText: gated ? (legacy ? '满18岁，请点此进入' : '您即将访问 / You are about to visit\n确认访问 / Continue') : '普通帖子包含 Continue 单词' }; },
    get documentElement() { return { outerHTML: gated ? "<script>var safeid='example';</script>" : '<div>正常内容</div>' }; },
    querySelectorAll(selector) {
      if (!gated || missing) return [];
      return legacy || selector.includes('.enter-btn') ? [el] : [];
    },
  };
  const context = vm.createContext({
    evaluate: async (_, expression) => vm.runInNewContext(expression, { document }),
    sleep: async () => {},
  });
  vm.runInContext(source, context);
  return { run: () => context.passAgeGateIfPresent('test'), clicks: () => clicks };
}

test('新版 div 确认访问入口可点击并重新检查页面', async () => {
  const f = fixture(); await f.run(); assert.equal(f.clicks(), 1);
});
test('旧年龄确认入口保持兼容', async () => {
  const f = fixture({ legacy: true }); await f.run(); assert.equal(f.clicks(), 1);
});
test('正常帖子不会因 Continue 文本而被点击', async () => {
  const f = fixture({ normal: true }); await f.run(); assert.equal(f.clicks(), 0);
});
test('门禁无入口时明确失败', async () => {
  await assert.rejects(fixture({ missing: true }).run(), /entry not found/);
});
test('点击无效时有界重试并明确失败', async () => {
  const f = fixture({ stuck: true });
  await assert.rejects(f.run(), /still present/); assert.equal(f.clicks(), 3);
});
test('安装可预检、备份和重复执行；未知版本拒绝修改', () => {
  const home = fs.mkdtempSync(path.join(os.tmpdir(), 'hermes-gate-test-'));
  try {
    fs.mkdirSync(path.join(home, 'scripts'));
    const target = path.join(home, 'scripts/sehuatang_chrome_cdp.mjs');
    const before = '// 保留其他功能\n' + fs.readFileSync(path.join(root, 'gate-before.js'), 'utf8');
    fs.writeFileSync(target, before);
    const install = (...args) => spawnSync('python3', [path.join(root, 'install.py'), '--home', home, ...args]);
    assert.equal(install('--check').status, 0); assert.equal(fs.readFileSync(target, 'utf8'), before);
    assert.equal(install().status, 0);
    const after = fs.readFileSync(target, 'utf8');
    assert.ok(after.includes(fs.readFileSync(path.join(root, 'gate.js'), 'utf8').trim()));
    assert.equal(install().status, 0); assert.equal(fs.readFileSync(target, 'utf8'), after);
    const backups = fs.readdirSync(path.dirname(target)).filter(n => n.includes('.before-confirm-gate-'));
    assert.equal(backups.length, 1); assert.equal(fs.readFileSync(path.join(path.dirname(target), backups[0]), 'utf8'), before);
    fs.writeFileSync(target, 'unknown'); assert.notEqual(install().status, 0);
    assert.equal(fs.readFileSync(target, 'utf8'), 'unknown');
  } finally { fs.rmSync(home, { recursive: true, force: true }); }
});

test('已安装的确认访问版本可直接升级且备份原函数', () => {
  const home = fs.mkdtempSync(path.join(os.tmpdir(), 'hermes-gate-upgrade-'));
  try {
    fs.mkdirSync(path.join(home, 'scripts'));
    const target = path.join(home, 'scripts/sehuatang_chrome_cdp.mjs');
    const original = fs.readFileSync(path.join(root, 'gate-confirm.js'), 'utf8');
    fs.writeFileSync(target, original);
    const result = spawnSync('python3', [path.join(root, 'install.py'), '--home', home]);
    assert.equal(result.status, 0, result.stderr.toString());
    assert.ok(fs.readFileSync(target, 'utf8').includes('clickCloudflareCheckbox'));
    const backup = fs.readdirSync(path.dirname(target)).find(n => n.includes('.before-confirm-gate-'));
    assert.equal(fs.readFileSync(path.join(path.dirname(target), backup), 'utf8'), original);
  } finally { fs.rmSync(home, { recursive: true, force: true }); }
});
