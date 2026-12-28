#!/usr/bin/env python3
"""检查并安装按需启动、轻量抓取与空闲退出。安装时需重载已有的用户启动项。"""
import argparse
from datetime import datetime
import fcntl
from pathlib import Path
import shutil
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parent
PLIST = 'ai.hermes.forum-chrome.plist'


def replace(source, old, new):
    if source.count(old) != 1:
        raise ValueError(f'找不到唯一的补丁位置：{old.splitlines()[0]}')
    return source.replace(old, new, 1)


def node_patch(source):
    light = (ROOT / 'light.js').read_text()
    original = (ROOT / 'forum-tabs.js').read_text().strip()
    managed = original.replace('function forumChromeListening()', 'function forumChromeListening(managed = false)')
    managed = replace(managed, '  return true;', "  return !managed || (command + ' ').includes(' --disable-extensions ');")
    if light in source and managed in source and "cmd === 'idle-ticket'" in source:
        return source
    source = replace(source, original, managed)
    source = replace(source, 'async function extract(targetUrl', "import { createHash } from 'node:crypto';\n" +
                     light + '\nasync function extract(targetUrl')
    source = replace(source, "  if (targetUrl) {\n    await wsRequest(page.webSocketDebuggerUrl, 'Page.navigate', { url: targetUrl });",
                     """  if (forumPage(targetUrl) === 'forumdisplay' && PORT === 9222) {
    await boardNavigate(page, targetUrl);
  } else if (targetUrl) {
    await wsRequest(page.webSocketDebuggerUrl, 'Page.navigate', { url: targetUrl });""")
    anchor = '  const downloaded = await withWsSession(page.webSocketDebuggerUrl, async ({ send, events }) => {'
    source = replace(source, anchor, """  return savePreview(page, targetUrl, image, outDir, basename);
}

async function savePreview(page, targetUrl, image, outDir, basename) {
""" + anchor)
    # 正常图片和降级图片都用临时页，避免切走当前版块。原下载仍是最后兜底。
    source = replace(source, '  return savePreview(page, targetUrl, image, outDir, basename);',
                     """  if (PORT === 9222 && forumChromeListening(true)) {
    try { return await previewTab(targetUrl, image, outDir, basename); } catch {}
  }
  return savePreview(page, targetUrl, image, outDir, basename);""")
    anchor = "  else if (cmd === 'extract') await extract(rest[0] || '');"
    return replace(source, anchor, """  else if (cmd === 'idle-ticket') console.log(await idleTicket());
  else if (cmd === 'idle-close') await closeIdle(rest[0]);
  else if (cmd === 'light-thread') console.log(JSON.stringify(await lightThread(rest[0])));
  else if (cmd === 'light-image') await previewTab(rest[0], { url: fs.readFileSync(0, 'utf8') }, rest[1], rest[2]);
""" + anchor)


def watch_patch(source):
    light = (ROOT / 'light-watch.py').read_text()
    if light in source and 'sehuatang_idle.schedule(CDP_LOCK_PATH)' in source:
        return source
    source = replace(source, 'from ddgs import DDGS', 'from ddgs import DDGS\nimport sehuatang_idle')
    anchor = '    if needs_alert(url, result):'
    source = replace(source, anchor, anchor + '\n        sehuatang_idle.hold()')
    source = replace(source, 'def fetch_thread_content(url):', light + '\n\ndef fetch_thread_content(url):')
    anchor = '    attempts = (\n        ("chrome-cdp", cdp_fetch),'
    source = replace(source, anchor, """    fast = light_thread(url)
    if fast:
        return fast
""" + anchor)
    anchor = 'def cdp_download_first_image(url, tid):'
    source = replace(source, anchor, """def cdp_download_first_image(url, tid, preview=None):
    if preview:
        result = _read_image(url, tid, preview)
        if result.get("ok"):
            return result
    return _read_image(url, tid, None)


def _read_image(url, tid, preview):""")
    source = replace(source, '            ["node", str(CDP_HELPER), "download-image", url, str(CRON_MEDIA_DIR), basename],',
                     '''            ["node", str(CDP_HELPER), "light-image" if preview else "download-image",
             url, str(CRON_MEDIA_DIR), basename],
            input=preview,''')
    source = replace(source, 'preview = cdp_download_first_image(item["url"], item.get("tid"))',
                     'preview = cdp_download_first_image(item["url"], item.get("tid"), fetch.get("preview"))')
    anchor = '''    with CDP_LOCK_PATH.open("w") as lock_file:
        fcntl.flock(lock_file.fileno(), fcntl.LOCK_EX)
        try:
            yield
        finally:
            fcntl.flock(lock_file.fileno(), fcntl.LOCK_UN)'''
    return replace(source, anchor, '''    with CDP_LOCK_PATH.open("a") as lock_file:
        fcntl.flock(lock_file.fileno(), fcntl.LOCK_EX)
        os.utime(CDP_LOCK_PATH, None)
        sehuatang_idle.begin()
        try:
            yield
        finally:
            sehuatang_idle.schedule(CDP_LOCK_PATH)
            fcntl.flock(lock_file.fileno(), fcntl.LOCK_UN)''')


def changes(home, plist):
    scripts = home / 'scripts'
    idle = scripts / 'sehuatang_idle.py'
    node = scripts / 'sehuatang_chrome_cdp.mjs'
    watch = scripts / 'watch_sehuatang_forum95.py'
    launch = (ROOT / PLIST).read_text()
    previous = launch.replace('<false/>', '<true/>').replace(' --disable-extensions', '')
    if plist.read_text() not in (launch, previous):
        raise ValueError('现有 Chrome 启动项不匹配')
    module = (ROOT / idle.name).read_text()
    if idle.exists() and idle.read_text() != module:
        raise ValueError('退出模块已有其他版本')
    updates = {idle: module, node: node_patch(node.read_text()), watch: watch_patch(watch.read_text()), plist: launch}
    for dest in (idle, watch):
        compile(updates[dest], str(dest), 'exec')
    subprocess.run(['node', '--input-type=module', '--check'], input=updates[node], text=True, check=True)
    subprocess.run(['plutil', '-lint', str(ROOT / PLIST)], check=True)
    return {p: data for p, data in updates.items() if not p.exists() or p.read_text() != data}


def write(path, content, mode):
    with tempfile.TemporaryDirectory(dir=path.parent) as tmp:
        staged = Path(tmp) / path.name
        staged.write_bytes(content)
        staged.chmod(mode)
        staged.replace(path)


def install(updates):
    suffix = '.before-light-' + datetime.now().strftime('%Y%m%d%H%M%S%f')
    backups = {}
    try:
        for target, data in updates.items():
            backup = None
            if target.exists():
                backup = target.with_name(target.name + suffix)
                shutil.copy2(target, backup)
            backups[target] = backup
            write(target, data.encode(), backup.stat().st_mode & 0o777 if backup else 0o600)
    except BaseException:
        for target, backup in reversed(list(backups.items())):
            if backup:
                write(target, backup.read_bytes(), backup.stat().st_mode & 0o777)
            else:
                target.unlink(missing_ok=True)
        raise
    print('已安装，原文件备份后缀为', suffix)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--home', type=Path, default=Path.home() / '.hermes')
    parser.add_argument('--check', action='store_true')
    args = parser.parse_args()
    home = args.home.resolve()
    plist = home.parent / 'Library/LaunchAgents' / PLIST
    if args.check:
        print('检查通过，待更新文件数', len(changes(home, plist)))
    else:
        with (home / 'state/sehuatang_cdp.lock').open('a') as lock:
            fcntl.flock(lock, fcntl.LOCK_EX)
            updates = changes(home, plist)
            if updates:
                install(updates)
            else:
                print('轻量抓取已安装')
