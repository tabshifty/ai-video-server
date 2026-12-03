import importlib.util
import json
from pathlib import Path
from subprocess import CompletedProcess
import tempfile
import unittest
from unittest.mock import Mock

import sehuatang_verification_alert as alert

ROOT = Path(__file__).resolve().parent
BOARD = 'https://sehuatang.org/forum.php?mod=forumdisplay&fid=95'


class AlertTests(unittest.TestCase):
    def test_only_site_verification_failures_notify(self):
        self.assertTrue(alert.needs_alert(BOARD, {'reason': 'permission or verification required'}))
        self.assertTrue(alert.needs_alert('https://sehuatang.org/thread-1.html', {'reason': 'confirmation gate entry not found'}))
        for url, result in [
            (BOARD, {'ok': True}), (BOARD, {'reason': 'cdp fetch timed out'}),
            ('https://sehuatang.org/thread-1.html', {'reason': 'permission or verification required'}),
        ]:
            self.assertFalse(alert.needs_alert(url, result))

    def test_shared_throttle_and_failed_delivery_retries(self):
        with tempfile.TemporaryDirectory() as tmp:
            state = Path(tmp)
            run = Mock(return_value=CompletedProcess([], 0, '{"success":true}'))
            self.assertTrue(alert.notify(state, 'hermes', 'telegram', now=10000, run=run))
            self.assertFalse(alert.notify(state, 'hermes', 'telegram', now=10001, run=run))
            self.assertEqual(run.call_count, 1)
            run.return_value = CompletedProcess([], 0, '{"success":true,"skipped":true}')
            self.assertFalse(alert.notify(state, 'hermes', 'telegram', now=13600, run=run))
            self.assertEqual(json.loads((state / 'sehuatang_verification_alert.json').read_text())['last_sent_at'], 10000)
            run.return_value = CompletedProcess([], 0, '{"success":true}')
            self.assertTrue(alert.notify(state, 'hermes', 'telegram', now=13601, run=run))
            self.assertIn('--file', run.call_args.args[0])
            self.assertIn('验证你是真人', run.call_args.kwargs['input'])

    def test_bad_response_and_failed_process_do_not_suppress_retry(self):
        with tempfile.TemporaryDirectory() as tmp:
            state = Path(tmp)
            for status, body in [(1, '{"success":true}'), (0, 'bad'), (0, 'null'), (0, '{}')]:
                self.assertFalse(alert.notify(state, 'hermes', 'telegram', now=10000,
                                             run=Mock(return_value=CompletedProcess([], status, body))))
                self.assertFalse((state / 'sehuatang_verification_alert.json').exists())

    def test_simultaneous_tasks_only_send_once(self):
        from concurrent.futures import ThreadPoolExecutor
        import time
        with tempfile.TemporaryDirectory() as tmp:
            def send(*args, **kwargs):
                time.sleep(0.02)
                return CompletedProcess([], 0, '{"success":true}')
            run = Mock(side_effect=send)
            with ThreadPoolExecutor(max_workers=2) as pool:
                results = list(pool.map(lambda _: alert.notify(Path(tmp), 'hermes', 'telegram', now=10000, run=run), range(2)))
            self.assertEqual(sum(results), 1)
            self.assertEqual(run.call_count, 1)

    def test_wrapper_preserves_original_error_if_alert_fails(self):
        result = {'ok': False, 'reason': 'confirmation gate still present after clicking'}
        import io
        context = {'_cdp_fetch_without_verification_alert': lambda _: result,
                   'STATE_DIR': Path('/unused'), 'hermes_send_binary': lambda: 'hermes',
                   'HERMES_DELIVERY_TARGET': 'telegram', 'sys': Mock(stderr=io.StringIO())}
        exec((ROOT / 'alert-wrapper.py').read_text(), context)
        from unittest.mock import patch
        with patch.object(alert, 'notify', side_effect=OSError):
            self.assertIs(context['cdp_fetch'](BOARD), result)

    def test_install_is_reversible_idempotent_and_rejects_unknown_version(self):
        spec = importlib.util.spec_from_file_location('installer', ROOT / 'install-alerts.py')
        installer = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(installer)
        before = (ROOT / 'cdp-fetch-before.py').read_text().rstrip() + '\n\n'
        after = installer.patched(before, (ROOT / 'alert-wrapper.py').read_text())
        compile(after, '<patched>', 'exec')
        self.assertIn('reason = failure.get("reason")', after)
        import subprocess
        with tempfile.TemporaryDirectory() as tmp:
            scripts = Path(tmp) / 'scripts'; scripts.mkdir()
            target = scripts / 'watch_sehuatang_forum95.py'
            original = '# 其他功能\n' + before + 'def cdp_download_first_image(): pass\n'
            target.write_text(original)
            def install(*args):
                return subprocess.run(['python3', str(ROOT / 'install-alerts.py'), '--home', tmp, *args], capture_output=True)
            self.assertEqual(install('--check').returncode, 0)
            self.assertEqual(target.read_text(), original)
            self.assertEqual(install().returncode, 0)
            updated = target.read_text()
            self.assertIn(after, updated)
            self.assertEqual(install().returncode, 0)
            self.assertEqual(target.read_text(), updated)
            backups = list(scripts.glob('*.before-verification-alert-*'))
            self.assertEqual(len(backups), 1)
            self.assertEqual(backups[0].read_text(), original)
            target.write_text('unknown')
            self.assertNotEqual(install().returncode, 0)
            self.assertEqual(target.read_text(), 'unknown')


if __name__ == '__main__':
    unittest.main()
