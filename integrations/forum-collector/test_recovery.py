"""断线恢复、页码、图文投递与任务隔离回归。"""
import json
import tempfile
import unittest
from pathlib import Path
from types import SimpleNamespace
from unittest.mock import AsyncMock, Mock, patch

import agents
import backfill
import delivery
import monitor
import runtime


def candidate(tid='101'):
    return monitor.normalize_candidate(dict(
        tid=tid, title='样本', url=f'https://sehuatang.org/thread-{tid}-1-1.html'))


def prepared(entry):
    return dict(monitor.candidate_item(entry), inspection_status='inspected',
                ed2k=['ed2k://sample'], attachments=[], source='115-cdp-fetch')


class RecoveryTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        root = Path(tmp.name)
        for module, key, path in [(monitor, 'MONITOR_STATE_PATH', 'monitor.json'),
                                  (backfill, 'CURSOR_PATH', 'cursor.json'),
                                  (monitor, 'LAST_THREADS_PATH', 'threads.json')]:
            hook = patch.object(module, key, root / path)
            hook.start()
            self.addCleanup(hook.stop)
        self.browser = SimpleNamespace(backend='115', verify=False)

    def test_inspection_response_lost_then_idempotent_replay(self):
        entry = candidate()
        state = dict(candidates=[entry], notifications=[])
        replies = [[dict(disposition=d, id='id', tid='101')] for d in ('created', 'duplicate')]
        with (patch.object(monitor, 'discover_forum_threads', side_effect=replies),
              patch.object(monitor, 'enrich_candidate', return_value=prepared(entry)) as enrich,
              patch.object(monitor, 'submit_forum_inspection', side_effect=[TimeoutError(), {}]) as submit):
            self.assertTrue(monitor.process_candidate_queue(state, self.browser))
            state = monitor.load_monitor_state()
            self.assertFalse(state['notifications'])
            self.assertTrue(state['candidates'][0]['prepared'])
            self.assertFalse(monitor.process_candidate_queue(state, self.browser))
            self.assertEqual(submit.call_args_list[0], submit.call_args_list[1])
            self.assertEqual(enrich.call_count, 1)
            self.assertEqual(len(state['notifications']), 1)
            self.assertFalse(state['candidates'])

    def test_discovery_failure_still_preserves_entire_page(self):
        batch = [candidate(str(i)) for i in range(20)]
        with (patch.object(monitor, 'fetch_page', return_value=batch),
              patch.object(monitor, 'discover_forum_threads', side_effect=TimeoutError()),
              self.assertRaises(TimeoutError)):
            monitor.discover_monitor_candidates(monitor.empty_monitor_state(), self.browser)
        self.assertEqual(monitor.load_monitor_state()['candidates'], batch)

    def test_backfill_never_advances_on_browser_failure(self):
        backfill.CURSOR_PATH.write_text('{"mode":"running","page":3,"queue":[]}')
        with (patch.object(monitor, 'fetch_page', side_effect=TimeoutError()),
              self.assertRaises(TimeoutError)):
            backfill.collect(backfill.load_cursor(), self.browser)
        self.assertEqual(backfill.load_cursor()['page'], 3)

    def test_backfill_retries_notification_without_reinspection(self):
        entry = candidate()
        backfill.CURSOR_PATH.write_text(json.dumps(dict(mode='running', page=4, queue=[entry])))
        with (patch.object(monitor, 'fetch_page', return_value=[entry]),
              patch.object(monitor, 'enrich_candidate', return_value=prepared(entry)),
              patch.object(monitor, 'discover_forum_threads', return_value=[dict(id='id', disposition='pending')]),
              patch.object(monitor, 'submit_forum_inspection', return_value={}),
              patch.object(delivery, 'deliver', side_effect=[(False, 'timeout'), (True, '')]) as send):
            state = backfill.load_cursor()
            self.assertFalse(backfill.collect(state, self.browser))
            self.assertTrue(monitor.deliver_notification_queue(state))
            resumed = backfill.load_cursor()
            self.assertEqual(resumed['page'], 3)
            self.assertEqual(len(resumed['notifications']), 1)
            self.assertFalse(monitor.deliver_notification_queue(resumed))
            self.assertFalse(backfill.load_cursor()['notifications'])
            self.assertTrue(send.call_args.args[0]['history'])

    def test_failed_page_is_not_an_empty_post(self):
        item = candidate()
        b = Mock(backend='chrome')
        b.command.return_value = dict(ok=True, html='<html>503 service unavailable</html>', url=item['url'])
        with patch.object(delivery, 'verification_alert'), self.assertRaises(RuntimeError):
            monitor.extract(b, item['url'])

    def test_deleted_or_moderated_post_keeps_original_resource_wait(self):
        entry = dict(candidate(), title='待补 115 资源', resource_wait_checks=65,
                     resource_wait_until=1)
        state = dict(candidates=[entry], notifications=[])
        notice = '<div id="messagetext" class="alert_error"><p>抱歉，指定的主题不存在或已被删除或正在被审核</p></div>'
        b = Mock(backend='115', verify=False)
        b.command.side_effect = [None, dict(ok=True, url=entry['url'], html=notice)]
        with (patch.object(monitor, 'discover_forum_threads', return_value=[
                dict(id='id', disposition='pending')]),
              patch.object(monitor, 'submit_forum_inspection') as submit,
              patch.object(delivery, 'verification_alert') as alert):
            self.assertEqual(monitor.process_candidate_queue(state, b), [])
        b.fallback.assert_not_called()
        alert.assert_not_called()
        submit.assert_not_called()
        self.assertEqual(state['candidates'][0]['resource_wait_checks'], 66)
        self.assertGreater(state['candidates'][0]['resource_wait_until'], 1)
        self.assertFalse(state['notifications'])

    def test_restricted_notice_does_not_refetch_preview_or_block_next_thread(self):
        first, second = candidate(), candidate('102')
        state = dict(candidates=[first, second], notifications=[])
        notice = '<div id="messagetext"><p>抱歉，本帖要求阅读权限高于 10 才能浏览</p></div>'
        b = Mock(backend='115', verify=False)
        b.command.side_effect = [None, dict(ok=True, url=first['url'], html=notice),
                                 None, dict(ok=True, url=second['url'], html='<td id="postmessage_9">正文</td>')]
        with (patch.object(monitor, 'discover_forum_threads', return_value=[
                dict(id=x['tid'], disposition='pending') for x in (first, second)]),
              patch.object(monitor, 'submit_forum_inspection') as submit,
              patch.object(monitor, 'preview', return_value='') as preview):
            self.assertFalse(monitor.process_candidate_queue(state, b))
        self.assertEqual([c.args[1]['inspection_status'] for c in submit.call_args_list],
                         ['restricted', 'inspected'])
        self.assertFalse(state['candidates'])
        self.assertEqual([x['tid'] for x in state['notifications']], ['101'])
        self.assertFalse(b.verify)
        b.fallback.assert_not_called()
        preview.assert_not_called()

    def test_reply_mentioning_access_confirmation_is_not_a_gate(self):
        html = ('<td id="postmessage_1">正文</td>'
                '<td id="postmessage_2">升级后可以先确认访问范围，再开放给其他人</td>')
        url = candidate()['url']
        b = Mock(backend='115', verify=False)
        b.command.return_value = dict(ok=True, url=url, html=html)
        self.assertEqual(monitor.extract(b, url)['html'], html)
        b.fallback.assert_not_called()
        self.assertFalse(monitor.readable_post('<div class="enter-btn">确认访问</div>'))
        self.assertFalse(monitor.readable_post('<div class="enter-btn">确认访问</div>' + html))
        self.assertFalse(monitor.readable_post('您即将访问，需要阅读权限'))
        reply = dict(url=url, html=html + '<a href="forum.php?mod=attachment&aid=2">附件</a>')
        b.command.return_value = reply
        self.assertEqual(monitor.quick_read(b, url), reply)

    def test_115_fallback_keeps_attachments_with_level_notice(self):
        item = candidate()
        b = Mock(backend='115')
        b.fallback.side_effect = lambda: setattr(b, 'backend', 'chrome')
        b.command.side_effect = [TimeoutError(), dict(ok=True, url=item['url'],
            html='<td id="postmessage_9">内容</td>阅读权限: 10<a href="forum.php?mod=attachment&aid=2">附件</a>')]
        data = monitor.extract(b,item['url'])
        b.fallback.assert_called_once()
        self.assertEqual(len(monitor.resources(data,item['url'])[0]),1)
        self.assertFalse(monitor.is_blocked_or_permission_text(data['html']))

    def test_agents_only_run_forum_components(self):
        for name, interval in [('monitor',900), ('backfill',1800), ('telegram',None)]:
            spec = agents.service(name)
            self.assertEqual(spec.get('StartInterval'),interval)
            self.assertEqual(spec.get('KeepAlive',False),interval is None)
            self.assertNotIn('TOKEN', str(spec))
        with patch.dict('os.environ', {'TELEGRAM_BOT_TOKEN':'secret'}):
            self.assertNotIn('TELEGRAM_BOT_TOKEN',runtime.Browser().env)

    def test_reuse_across_jobs_and_keep_challenge_during_chrome_fallback(self):
        owned = dict(context='forum', browser='browser', page='page')
        ready = dict(ok=True, lease=owned, reused=True)
        reply = dict(ok=True, html='<td id="postmessage_9">内容</td>', url=candidate()['url'])
        responses = [ready, dict(ok=False, reason='verification'), reply, dict(ok=False, reason='verification'),
                     ready, reply, dict(ok=True)]
        alert = Mock()
        with (patch.object(runtime, 'LOCK', monitor.LAST_THREADS_PATH.parent / 'lock'),
              patch.object(runtime.subprocess, 'run', side_effect=[
                  SimpleNamespace(stdout=json.dumps(r)) for r in responses]) as run,
              patch.object(runtime.subprocess, 'check_output', return_value='')):
            with runtime.browser_session(on_alert=alert) as browser:
                self.assertEqual(monitor.extract(browser, reply['url']), reply)
                self.assertEqual(browser.backend, 'chrome')
                self.assertNotIn('SEHUATANG_115_LEASE', browser.env)
                self.assertFalse(browser.verify)
            alert.assert_called_once_with({'115'}, False)
            with runtime.browser_session(on_alert=alert) as browser:
                self.assertEqual(monitor.extract(browser, reply['url']), reply)
                self.assertEqual(browser.backend, '115')
            self.assertEqual([a.args[0][2] for a in run.call_args_list],
                             ['acquire','extract','extract','park-ready','acquire','extract','park'])
            alert.assert_called_once()

    def test_115_finishes_during_chrome_run_no_stale_alert(self):
        lease = dict(context='forum', browser='browser', page='page')
        reply = dict(ok=True, html='<td id="postmessage_9">正文</td>', url=candidate()['url'])
        responses = [dict(ok=True, lease=lease, reused=True), dict(ok=False, reason='verification'),
                     reply, dict(ok=True)]
        alert = Mock()
        with (patch.object(runtime, 'LOCK', monitor.LAST_THREADS_PATH.parent / 'lock'),
              patch.object(runtime.subprocess, 'run', side_effect=[
                  SimpleNamespace(stdout=json.dumps(r)) for r in responses]) as run,
              patch.object(runtime.subprocess, 'check_output', return_value='')):
            with runtime.browser_session(on_alert=alert) as browser:
                self.assertEqual(monitor.extract(browser, reply['url']), reply)
            self.assertEqual(run.call_args.args[0][2], 'park-ready')
            self.assertEqual(json.loads(run.call_args.kwargs['env']['SEHUATANG_115_LEASE']), lease)
            self.assertEqual(run.call_args.kwargs['env']['FORUM_BROWSER'], '115')
            self.assertNotIn('SEHUATANG_115_LEASE', browser.env)
            alert.assert_not_called()

    def test_both_waits_expire_keep_queue_and_alert_once_after_recheck(self):
        lease = dict(context='forum', browser='browser', page='page')
        blocked = dict(ok=False, reason='verification')
        replies = [dict(ok=True, lease=lease, reused=True), None, blocked, blocked, blocked]
        alert = Mock()
        state = dict(candidates=[candidate(), candidate('102')], notifications=[])
        with (patch.object(runtime, 'LOCK', monitor.LAST_THREADS_PATH.parent / 'lock'),
              patch.object(runtime.subprocess, 'run', side_effect=[
                  SimpleNamespace(stdout=json.dumps(r)) for r in replies]) as run,
              patch.object(runtime.subprocess, 'check_output') as idle,
              patch.object(monitor, 'discover_forum_threads', return_value=[
                  dict(id=x['tid'], disposition='pending') for x in state['candidates']]),
              patch.object(monitor, 'submit_forum_inspection') as submit):
            with runtime.browser_session(on_alert=alert) as browser:
                self.assertTrue(monitor.process_candidate_queue(state, browser))
                alert.assert_not_called()
            alert.assert_called_once_with({'115', 'chrome'}, True)
            self.assertEqual([c.args[0][2] for c in run.call_args_list],
                             ['acquire', 'light-thread', 'extract', 'extract', 'park-ready'])
            idle.assert_not_called()
            submit.assert_not_called()
            self.assertEqual({x['tid'] for x in monitor.load_monitor_state()['candidates']}, {'101', '102'})

    def test_verification_time_fits_outer_deadline_and_is_not_repeated_after_timeout(self):
        b = runtime.Browser()
        success = SimpleNamespace(stdout='{"ok":true}')
        timeout = SimpleNamespace(stdout='{"ok":false,"reason":"verification"}')
        with patch.object(runtime.subprocess, 'run', side_effect=[success, success, timeout]) as run:
            b.command('extract', candidate()['url'])
            b.command('light-thread', candidate()['url'], timeout=15)
            b.command('download-image', candidate()['url'], timeout=55)
            self.assertEqual([c.kwargs['timeout'] for c in run.call_args_list], [65, 15, 85])
            self.assertEqual(b.challenges, {'115'})
            self.assertEqual(b.command('extract', candidate()['url'])['reason'], 'verification')
            self.assertEqual(run.call_count, 3)

    def test_timeout_falls_back_without_applying_115_lease_to_chrome(self):
        with (patch.object(runtime, 'LOCK', monitor.LAST_THREADS_PATH.parent / 'lock'),
              patch.object(runtime.subprocess, 'run', side_effect=runtime.subprocess.TimeoutExpired('node', 15)),
              patch.object(runtime.subprocess, 'check_output', return_value='')):
            with runtime.browser_session() as browser:
                self.assertEqual(browser.backend, 'chrome')
                self.assertNotIn('SEHUATANG_115_LEASE', browser.env)

    def test_alert_describes_actual_window_and_throttles_each_condition(self):
        state = monitor.LAST_THREADS_PATH.parent
        bot = AsyncMock()
        bot.__aenter__.return_value = bot
        bot.send_message.return_value = SimpleNamespace(message_id=42)
        with (patch.object(delivery, 'STATE', state),
              patch.object(delivery, 'config', return_value={'owner':1}),
              patch.object(delivery, 'telegram_bot', return_value=bot)):
            for _ in range(2):
                delivery.verification_alert({'115'}, False)
            bot.send_message.assert_awaited_once()
            first = bot.send_message.await_args.args[1]
            self.assertIn('115 浏览器', first)
            self.assertIn('30 秒', first)
            self.assertNotIn('Chrome', first)
            self.assertNotIn('受阻', first)
            delivery.verification_alert({'115','chrome'}, True)
            blocked = bot.send_message.await_args.args[1]
            self.assertIn('受阻', blocked)
            self.assertIn('115 浏览器', blocked)
            self.assertIn('Chrome', blocked)
            delivery.verification_alert({'115'}, False)
            self.assertEqual(bot.send_message.await_count, 2)

    def test_115_run_renews_interrupted_idle_check_for_private_chrome_only(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / 'chrome').mkdir()
            (root / 'chrome' / 'SingletonLock').symlink_to('pid')
            lock = root / 'site.lock'
            lock.touch()
            with (patch.object(runtime, 'ROOT', root), patch.object(runtime, 'LOCK', lock),
                  patch.object(runtime.subprocess, 'check_output', return_value='a' * 64) as ticket,
                  patch.object(runtime.subprocess, 'Popen') as timer):
                browser = runtime.Browser()
                browser.close()
                self.assertEqual(browser.backend, '115')
                self.assertEqual(ticket.call_args.kwargs['env']['FORUM_BROWSER'], 'chrome')
                self.assertEqual(timer.call_args.kwargs['env']['FORUM_BROWSER'], 'chrome')
                browser.verify = True
                browser.close()
                self.assertEqual(ticket.call_count, 2)
                self.assertEqual(timer.call_count, 2)
                browser.challenges.add('chrome')
                browser.close()
                self.assertEqual(ticket.call_count, 2)


class DeliveryTest(unittest.IsolatedAsyncioTestCase):
    async def test_photo_failure_falls_back_but_preserves_direct_button(self):
        with tempfile.TemporaryDirectory() as root:
            path = Path(root)
            photo = path / '1.jpg'
            photo.write_bytes(b'test')
            store = delivery.Store(path / 'store.db')
            post = dict(id='id', fingerprint='fp', resources=[dict(id='resource',status='')])
            client = Mock()
            client.call.return_value = post
            bot = AsyncMock()
            bot.__aenter__.return_value = bot
            bot.send_photo.side_effect = TimeoutError()
            bot.send_message.return_value = SimpleNamespace(chat_id=1, message_id=5, photo=None, caption=None)
            bot.edit_message_reply_markup.side_effect = lambda **k: SimpleNamespace(reply_markup=k['reply_markup'])
            with (patch.object(delivery, 'config', return_value={'owner':1}),
                  patch.object(delivery,'MEDIA',path),
                  patch.object(delivery,'dependencies',return_value=(client,store)),
                  patch.object(delivery,'telegram_bot',return_value=bot)):
                await delivery.send_item(dict(prepared(candidate()),preview_media=str(photo)))
            button = bot.edit_message_reply_markup.call_args.kwargs['reply_markup'].inline_keyboard[0][0]
            action = store.get(button.callback_data[3:], 1, 5)
            self.assertEqual(button.text,'下载')
            self.assertTrue(action['direct'])
            self.assertEqual(action['resource_ids'],['resource'])
            self.assertEqual(list(store.pending()),[])


class PreviewRetryTest(unittest.TestCase):
    def test_next_image_on_failure(self):
        with tempfile.TemporaryDirectory() as tmp, patch.object(monitor, 'MEDIA', Path(tmp)):
            b = Mock()
            photo = Path(tmp) / 'preview.jpg'
            photo.write_bytes(b'image')
            b.command.side_effect = [dict(ok=False), dict(ok=True, path=str(photo))]
            self.assertEqual(monitor.preview(b, candidate(), ['https://one/image.jpg','https://two/image.jpg']),
                             str(photo.resolve()))
            self.assertEqual(b.command.call_args.kwargs['data'], 'https://two/image.jpg')

    def test_fallback_is_bounded_and_keeps_text(self):
        b = Mock()
        b.command.return_value = dict(ok=False)
        self.assertEqual(monitor.preview(b, candidate(), ['https://one/'+str(i) for i in range(20)]), '')
        self.assertEqual(b.command.call_count, 4)
        self.assertEqual(b.command.call_args.args[0], 'download-image')
