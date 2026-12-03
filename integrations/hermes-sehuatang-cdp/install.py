#!/usr/bin/env python3
"""为 Hermes CDP helper 安装可回滚的确认访问门禁修复。"""
import argparse
from datetime import datetime
from pathlib import Path
import shutil


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--home', type=Path, default=Path.home() / '.hermes')
    parser.add_argument('--check', action='store_true', help='只检查兼容性')
    args = parser.parse_args()
    root = Path(__file__).resolve().parent
    target = args.home / 'scripts/sehuatang_chrome_cdp.mjs'
    current = target.read_text(encoding='utf-8')
    versions = [(root / name).read_text(encoding='utf-8').strip()
                for name in ('gate-before.js', 'gate-confirm.js')]
    after = (root / 'gate.js').read_text(encoding='utf-8').strip()
    if current.count(after) == 1:
        print('门禁修复已安装')
        return
    matches = [version for version in versions if current.count(version) == 1]
    if len(matches) != 1:
        raise SystemExit('helper 版本不兼容，未修改文件')
    before = matches[0]
    if args.check:
        print('兼容检查通过，可以安装门禁修复')
        return
    backup = target.with_name(target.name + '.before-confirm-gate-' + datetime.now().strftime('%Y%m%d%H%M%S%f'))
    shutil.copy2(target, backup)
    target.write_text(current.replace(before, after, 1), encoding='utf-8')
    print(f'已安装；回滚备份：{backup}')


if __name__ == '__main__':
    main()
