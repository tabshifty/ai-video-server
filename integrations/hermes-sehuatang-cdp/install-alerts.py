#!/usr/bin/env python3
"""安装共用于监控与历史补漏的 Telegram 验证提醒。"""
import argparse
from datetime import datetime
from pathlib import Path
import shutil


def patched(before, wrapper):
    after = before.replace('def cdp_fetch(url):', 'def _cdp_fetch_without_verification_alert(url):', 1)
    after = after.replace('return {"ok": False, "reason": "cdp fetch failed"}',
                          '''try:
            failure = extract_json(proc.stdout)
            reason = failure.get("reason") or "cdp fetch failed"
        except Exception:
            reason = "cdp fetch failed"
        return {"ok": False, "reason": reason}''', 1)
    return after.rstrip() + '\n\n\n' + wrapper.strip() + '\n\n'


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--home', type=Path, default=Path.home() / '.hermes')
    parser.add_argument('--check', action='store_true')
    args = parser.parse_args()
    root = Path(__file__).resolve().parent
    target = args.home / 'scripts/watch_sehuatang_forum95.py'
    module = target.parent / 'sehuatang_verification_alert.py'
    before = (root / 'cdp-fetch-before.py').read_text().rstrip() + '\n\n'
    after = patched(before, (root / 'alert-wrapper.py').read_text())
    current = target.read_text()
    # 轻量采集在发送验证提醒前暂停自动退出。
    installed = current.replace('        sehuatang_idle.hold()\n', '').count(after) == 1
    if not installed and (current.count(before) != 1 or '_cdp_fetch_without_verification_alert' in current):
        raise SystemExit('监控脚本版本不兼容，未修改文件')
    module_source = (root / module.name).read_text()
    if module.exists() and module.read_text() != module_source:
        raise SystemExit('提醒模块版本不兼容，未修改文件')
    if args.check:
        print('验证提醒兼容检查通过')
        return
    if not installed:
        backup = target.with_name(target.name + '.before-verification-alert-' + datetime.now().strftime('%Y%m%d%H%M%S%f'))
        shutil.copy2(target, backup)
        module.write_text(module_source)
        target.write_text(current.replace(before, after, 1))
        print(f'已安装；回滚备份：{backup}')
    else:
        module.write_text(module_source)
        print('验证提醒已安装')


if __name__ == '__main__':
    main()
