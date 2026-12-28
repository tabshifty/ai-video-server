import unittest
from pathlib import Path
from unittest.mock import patch
from tempfile import TemporaryDirectory

import sehuatang_idle as idle


class IdleTest(unittest.TestCase):
    def test_recheck_generation(self):
        with TemporaryDirectory() as d:
            lock = Path(d) / 'site.lock'
            lock.touch()
            stamp = lock.stat().st_mtime_ns
            with patch.object(idle, 'command') as command, patch.object(idle.time, 'sleep') as sleep:
                idle.expire(lock, stamp, 'a' * 64)
                sleep.assert_called_once_with(60)
                command.assert_called_once_with('idle-close', 'a' * 64)
                command.reset_mock()
                idle.expire(lock, stamp - 1, 'a' * 64)
                command.assert_not_called()

    def test_verification_preserves_window(self):
        with patch.object(idle, 'command') as command:
            idle.hold()
            idle.schedule(Path('not-used'))
            command.assert_not_called()
            idle.begin()


class LightTest(unittest.TestCase):
    def setUp(self):
        import json
        import re
        import subprocess
        import runpy
        from types import SimpleNamespace
        self.url = 'https://sehuatang.org/thread-123-1-1.html'
        self.data = dict(url=self.url, html='ed2k://test', preview='https://example.org/a.jpg')
        self.args = dict(json=json, re=re, subprocess=subprocess, CDP_HELPER=Path('node.mjs'),
                         is_thread_url=lambda url: True, html_to_text=lambda html: html,
                         extract_html_links=lambda html, url: [],
                         extract_ed2k=lambda text: ['file'] if 'ed2k://' in text else [],
                         extract_attachments=lambda *args: [],
                         is_blocked_or_permission_text=lambda html: '需要阅读权限' in html)
        self.quick = runpy.run_path(str(Path(__file__).with_name('light-watch.py')), self.args)['light_thread']
        self.run = patch('subprocess.run', side_effect=lambda *a, **kw: SimpleNamespace(stdout=json.dumps(self.data)))
        self.run.start()
        self.addCleanup(self.run.stop)

    def test_resource_and_preview(self):
        self.assertEqual(self.quick(self.url)['preview'], self.data['preview'])

    def test_uncertain_pages_fall_back(self):
        for html in ['需要阅读权限 ed2k://test', 'ed2k://test 确认访问', 'ed2k://test mod=attachment', '只有文字']:
            self.data['html'] = html
            self.assertIsNone(self.quick(self.url))
        self.data.update(url=self.url + '?wrong', html='ed2k://test')
        self.assertIsNone(self.quick(self.url))


class InstallTest(unittest.TestCase):
    def test_refuse_unknown_and_restore_partial_write(self):
        import runpy
        installer = runpy.run_path(str(Path(__file__).with_name('install-light.py')))
        for fn in ['watch_patch', 'node_patch']:
            with self.assertRaises(ValueError):
                installer[fn]('unknown version')
        with TemporaryDirectory() as d:
            first = Path(d) / 'first'
            first.write_text('old')
            missing = Path(d) / 'missing' / 'last'
            with self.assertRaises(OSError):
                installer['install']({first: 'new', missing: 'error'})
            self.assertEqual(first.read_text(), 'old')

    def test_active_lock_blocks_close(self):
        import fcntl
        with TemporaryDirectory() as d:
            lock = Path(d) / 'active'
            with lock.open('a') as active, patch.object(idle, 'command') as command, patch.object(idle.time, 'sleep'):
                fcntl.flock(active, fcntl.LOCK_EX)
                idle.expire(lock, lock.stat().st_mtime_ns, 'a' * 64)
                command.assert_not_called()
