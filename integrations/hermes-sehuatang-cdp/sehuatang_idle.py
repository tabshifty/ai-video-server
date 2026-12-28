"""只在一次论坛抓取结束后运行短时计时器。"""
import fcntl
import os
from pathlib import Path
import subprocess
import sys
import time

_held = False


def begin():
    global _held
    _held = False


def hold():
    global _held
    _held = True


def command(*args):
    helper = Path(__file__).with_name('sehuatang_chrome_cdp.mjs')
    return subprocess.run(['node', str(helper), *args], text=True, check=True,
                          capture_output=True, timeout=8).stdout.strip()


def schedule(lock):
    if _held or sys.platform != 'darwin' or os.environ.get('SEHUATANG_CDP_PORT', '9222') != '9222':
        return
    try:
        ticket = command('idle-ticket')
        if len(ticket) != 64:
            return
        subprocess.Popen([sys.executable, __file__, str(lock), str(lock.stat().st_mtime_ns), ticket],
                         start_new_session=True, close_fds=True, stdin=subprocess.DEVNULL,
                         stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    except (OSError, subprocess.SubprocessError) as exc:
        print(f'论坛浏览器退出计时未启动：{type(exc).__name__}', file=sys.stderr)


def expire(lock, stamp, ticket):
    time.sleep(60)
    with lock.open('r') as handle:
        try:
            fcntl.flock(handle, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            return
        if os.fstat(handle.fileno()).st_mtime_ns == stamp:
            command('idle-close', ticket)


if __name__ == '__main__':
    expire(Path(sys.argv[1]), int(sys.argv[2]), sys.argv[3])
