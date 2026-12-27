// 两个定时任务调用 helper 时已持有同一把站点锁。只管理本机的论坛专用 Chrome。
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
  return true;
}

async function forumTabs() {
  const url = 'http://127.0.0.1:' + PORT + '/json';
  if (process.platform !== 'darwin' || PORT !== 9222) return getJson(url);

  if (!forumChromeListening()) {
    if (!fs.existsSync(PROFILE)) throw new Error('论坛 Chrome 配置目录不存在');
    const service = 'gui/' + process.getuid() + '/ai.hermes.forum-chrome';
    const start = spawnSync('/bin/launchctl', ['kickstart', service], { timeout: 12000 });
    if (start.status !== 0) throw new Error('论坛 Chrome 启动项调用失败');
    // open 返回时浏览器可能还未开始监听。
    for (let i = 0; !forumChromeListening(); i++) {
      if (i >= 24) throw new Error('等待论坛 Chrome 监听超时');
      await sleep(250);
    }
  }

  // macOS 关闭最后一个窗口后，进程和调试端口可能仍在。
  for (let i = 0; i < 12; i++) {
    const tabs = await getJson(url);
    if (tabs.some(tab => tab.type === 'page' && tab.webSocketDebuggerUrl)) return tabs;
    if (i === 3) {
      const browser = await getJson(url + '/version');
      await wsRequest(browser.webSocketDebuggerUrl, 'Target.createTarget', {
        url: 'about:blank', background: true,
      });
    }
    await sleep(250);
  }
  throw new Error('等待论坛 Chrome 页面超时');
}
