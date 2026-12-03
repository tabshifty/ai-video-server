"""共用 CDP 访问验证提醒，不保存网页正文或凭据。"""
import fcntl
import json
import subprocess
import time
from urllib.parse import parse_qs, urlparse


MESSAGE = (
    '⚠️ 色花堂定时任务需要检查浏览器验证\n'
    '抓取遇到访问验证，可能需要点击“验证你是真人”或“确认访问”。\n'
    '请打开 Hermes 使用的 Chrome（CDP 9222），检查 sehuatang.org 页面并完成验证。'
    '任务会在后续定时运行时重试。\n'
    '持续阻塞时每小时最多提醒一次。'
)


def needs_alert(url, result):
    if result.get('ok'):
        return False
    reason = str(result.get('reason') or '').lower()
    if 'confirmation gate' in reason:
        return True
    # 帖子阅读权限不足不等于整个站点需要真人验证。
    board = parse_qs(urlparse(url).query).get('mod') == ['forumdisplay']
    return board and 'permission or verification required' in reason


def notify(state_dir, binary, target, *, now=None, run=subprocess.run):
    state_dir.mkdir(parents=True, exist_ok=True)
    timestamp = time.time() if now is None else now
    state_path = state_dir / 'sehuatang_verification_alert.json'
    with (state_dir / 'sehuatang_verification_alert.lock').open('a') as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        try:
            state = json.loads(state_path.read_text())
            last = float(state.get('last_sent_at', 0))
        except (OSError, ValueError, TypeError, AttributeError):
            last = 0
        if 0 < last <= timestamp < last + 3600:
            return False
        result = run([binary, 'send', '--to', target, '--json', '--file', '-'],
                     input=MESSAGE, text=True, capture_output=True, timeout=20, check=False)
        try:
            payload = json.loads(result.stdout)
        except (TypeError, ValueError):
            return False
        if result.returncode != 0 or not isinstance(payload, dict) or payload.get('success') is not True or payload.get('skipped'):
            return False
        temp = state_path.with_suffix('.tmp')
        temp.write_text(json.dumps({'last_sent_at': timestamp}) + '\n')
        temp.chmod(0o600)
        temp.replace(state_path)
        return True
