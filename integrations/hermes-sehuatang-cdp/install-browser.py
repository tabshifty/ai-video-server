#!/usr/bin/env python3
"""为论坛采集 helper 安装按需启动和缺页恢复逻辑。"""
import argparse
from datetime import datetime
from pathlib import Path
import shutil
import subprocess
import tempfile


IMPORT = "import { spawn } from 'child_process';"
PAGE = """async function findPage(targetUrl = '') {
  const tabs = await getJson(`http://127.0.0.1:${PORT}/json`);"""
GUARD = """  if (!(await isRunning())) {
    console.log(JSON.stringify({ ok: false, reason: 'cdp chrome is not running', port: PORT }));
    return;
  }
"""


def patch(source):
    helper = Path(__file__).with_name('forum-tabs.js').read_text(encoding='utf-8').strip()
    new_import = IMPORT.replace('spawn', 'spawn, spawnSync')
    new_page = helper + "\n\nasync function findPage(targetUrl = '') {\n  const tabs = await forumTabs();"
    # 兼容后续轻量补丁对受管实例的额外校验。
    base = source.replace('forumChromeListening(managed = false)', 'forumChromeListening()').replace(
        "return !managed || (command + ' ').includes(' --disable-extensions ');", 'return true;')
    if (base.count(new_page) == 1 and source.count(new_import) == 1 and GUARD not in source):
        return source
    if (source.count(IMPORT) != 1 or source.count(PAGE) != 1 or source.count(GUARD) != 2
            or 'forumTabs' in source or 'spawnSync' in source):
        raise SystemExit('论坛 helper 版本不兼容，未修改文件')
    return source.replace(IMPORT, new_import).replace(GUARD, '').replace(PAGE, new_page)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--home', type=Path, default=Path.home() / '.hermes')
    parser.add_argument('--check', action='store_true', help='只检查兼容性和语法')
    args = parser.parse_args()
    target = args.home / 'scripts/sehuatang_chrome_cdp.mjs'
    current = target.read_text(encoding='utf-8')
    updated = patch(current)
    subprocess.run(['node', '--input-type=module', '--check'], input=updated, encoding='utf-8', check=True)
    if current == updated:
        print('按需启动已安装')
        return
    if args.check:
        print('兼容检查通过，可以安装按需启动')
        return
    backup = target.with_name(target.name + '.before-browser-' + datetime.now().strftime('%Y%m%d%H%M%S%f'))
    shutil.copy2(target, backup)
    with tempfile.TemporaryDirectory(dir=target.parent) as tmp:
        staged = Path(tmp) / target.name
        staged.write_text(updated, encoding='utf-8')
        shutil.copymode(target, staged)
        staged.replace(target)
    print(f'按需启动已安装，回滚备份为 {backup}')


if __name__ == '__main__':
    main()
