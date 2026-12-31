"""独立采集环境。浏览器子进程不继承接口令牌和 Telegram 凭据。"""
from contextlib import contextmanager
import fcntl
import json
import os
from pathlib import Path
import subprocess
import sys
import time

ROOT = Path(__file__).resolve().parent.parent
STATE = ROOT / 'state'
MEDIA = ROOT / 'media'
CONFIG = ROOT / 'config' / 'forum.json'
CDP = Path(__file__).with_name('browser.mjs')
LOCK = STATE / 'sehuatang_cdp.lock'
API = 'http://127.0.0.1:8080'


def config():
    if CONFIG.stat().st_mode & 0o077:
        raise RuntimeError('请收紧论坛凭据权限')
    return json.loads(CONFIG.read_text())


def log(event, **values):
    print(json.dumps(dict(time=time.strftime('%Y-%m-%d %H:%M:%S'), event=event, **values),
                     ensure_ascii=False), flush=True)


@contextmanager
def locked(path, *, nonblock=False):
    path.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
    with path.open('a') as file:
        fcntl.flock(file, fcntl.LOCK_EX | (fcntl.LOCK_NB if nonblock else 0))
        yield


class Browser:
    def __init__(self):
        self.env = {k: os.environ[k] for k in ('PATH', 'HOME', 'LANG', 'TMPDIR') if k in os.environ}
        self.env['FORUM_BROWSER'] = '115'
        self.challenges = set()
        self.waiting_115 = None
        self.verify = False

    @property
    def backend(self):
        return self.env['FORUM_BROWSER']

    def start(self):
        result = self.command('acquire', timeout=15)
        lease = result.get('lease') or {}
        if not result.get('ok') or not all(lease.get(k) for k in ('context', 'browser', 'page')):
            raise RuntimeError('115 浏览器隔离窗口不可用')
        self.env['SEHUATANG_115_LEASE'] = json.dumps(lease)
        log('窗口就绪', browser='115', reused=result['reused'])

    def release(self):
        if 'SEHUATANG_115_LEASE' not in self.env:
            return
        try:
            if '115' not in self.challenges:
                result = self.command('park', timeout=10)
                if not result.get('ok'):
                    log('论坛页面保留', reason=result.get('reason'))
        except (OSError, ValueError, RuntimeError, subprocess.SubprocessError):
            log('论坛页面收起失败')
        finally:
            if '115' in self.challenges:
                self.waiting_115 = self.env.copy()
            self.env.pop('SEHUATANG_115_LEASE', None)

    def fallback(self):
        self.release()
        self.env['FORUM_BROWSER'] = 'chrome'
        log('启用独立备用 Chrome', verification='115' in self.challenges)

    def command(self, *args, data=None, timeout=35, env=None):
        env = self.env if env is None else env
        backend = env['FORUM_BROWSER']
        if args[0] in ('extract', 'download-image', 'park'):
            # 预览遇到验证后，同一轮不能为后续每个帖子反复等待或刷新原页。
            if backend in self.challenges:
                return dict(ok=False, reason='verification')
            timeout += 30
        if args[0] == 'light-thread' and backend in self.challenges:
            return None
        result = subprocess.run(['node', CDP, *args], input=data, text=True, capture_output=True,
                                timeout=timeout, env=env)
        if not result.stdout.strip():
            raise RuntimeError('浏览器无返回数据')
        data = json.loads(result.stdout)
        if isinstance(data, dict) and data.get('reason') == 'verification' and backend not in self.challenges:
            self.challenges.add(backend)
            log('论坛等待人工验证', browser=backend)
        return data

    def close(self):
        self.release()
        # 备用采集可能持续较久，提醒前再核实原 115 标签。此处不新建页面或重新等待。
        if self.waiting_115 and self.backend == 'chrome':
            try:
                result = self.command('park-ready', timeout=10, env=self.waiting_115)
                if result.get('ok'):
                    self.challenges.discard('115')
                    log('备用采集期间 115 验证已结束')
            except (OSError, ValueError, RuntimeError, subprocess.SubprocessError):
                log('115 验证状态复查失败')
        # 相邻任务会刷新站点锁，让前一次的空闲检查失效。即使本轮用了 115，
        # 若专用 Chrome 仍在也要重新计时，退出前仍核对进程、页面和前台状态。
        # 整轮读取失败不等于 Chrome 需要验证。只有当前页面通过两次安全检查才会退出。
        if 'chrome' not in self.challenges and (
                self.backend == 'chrome' or os.path.lexists(ROOT / 'chrome' / 'SingletonLock')):
            idle_env = dict(self.env, FORUM_BROWSER='chrome')
            try:
                ticket = subprocess.check_output(['node', CDP, 'idle-ticket'], env=idle_env,
                                                 timeout=8, text=True).strip()
                if len(ticket) == 64:
                    subprocess.Popen([sys.executable, __file__, str(LOCK.stat().st_mtime_ns), ticket],
                                     stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL,
                                     stderr=subprocess.DEVNULL, start_new_session=True, env=idle_env)
            except (OSError, subprocess.SubprocessError):
                log('备用 Chrome 空闲检查失败')


@contextmanager
def browser_session(*, on_alert=None):
    with locked(LOCK):
        os.utime(LOCK, None)
        browser = Browser()
        try:
            try:
                browser.start()
            except (OSError, ValueError, RuntimeError, subprocess.SubprocessError) as exc:
                log('115 隔离窗口不可用', error=type(exc).__name__)
                browser.fallback()
            yield browser
        finally:
            browser.close()
            if on_alert and (browser.challenges or browser.verify):
                on_alert(browser.challenges, browser.verify)


if __name__ == '__main__':
    time.sleep(60)
    try:
        with locked(LOCK, nonblock=True):
            if LOCK.stat().st_mtime_ns == int(sys.argv[1]):
                subprocess.run(['node', CDP, 'idle-close', sys.argv[2]], timeout=12, check=True)
    except BlockingIOError:
        pass
