"""只使用临时目录与假消息的协议测试。"""
import unittest
from unittest.mock import patch
from tempfile import TemporaryDirectory
from pathlib import Path

import monitor
import backfill
import delivery


class ForumTest(unittest.TestCase):
    def test_late_resource(self):
        self.assertTrue(monitor.should_defer_resource_inspection(
            dict(title='115', inspection_status='inspected', attachments=[], ed2k=[])))
        self.assertEqual([monitor.resource_recheck_delay(i) for i in range(1,6)], [1800,3600,7200,21600,21600])

    def test_broken_cursor_is_not_reset(self):
        with TemporaryDirectory() as d, patch.object(backfill,'CURSOR_PATH',Path(d)/'cursor'):
            backfill.CURSOR_PATH.write_text('{')
            with self.assertRaises(ValueError):
                backfill.load_cursor()

    def test_old_buttons(self):
        with TemporaryDirectory() as d:
            store=delivery.Store(Path(d)/'state.db')
            token=store.choice(dict(action='open'))
            store.bind(token,1,2)
            self.assertEqual(delivery.Store(store.path).get(token,1,2)['action'],'open')
            with self.assertRaises(ValueError):
                store.get(token,1,3)

    def test_message_content(self):
        item=dict(title='标题',url='https://sehuatang.org/thread-123-1-1.html',tid='123',
                  ed2k=['ed2k://example'],attachments=[],preview_media='/tmp/none')
        self.assertNotIn('/tmp/',delivery.caption(item))
        self.assertIn('标题',delivery.caption(item))
        self.assertIn(item['url'],delivery.caption(dict(item,title='中文'*2000)))


if __name__=='__main__':
    unittest.main()
