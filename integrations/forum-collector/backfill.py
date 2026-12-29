"""每轮仅推进一页，候选和已准备的通知都用具体帖子编号恢复。"""
import json
import time

import monitor
from runtime import STATE, log

CURSOR_PATH = STATE / 'sehuatang_forum95_backfill_cursor.json'


def load_cursor():
    raw = json.loads(CURSOR_PATH.read_text())
    if raw.get('mode') not in ('running', 'finished') or not 1 <= int(raw['page']) <= 2000:
        raise ValueError('补漏游标异常')
    return dict(page=int(raw['page']), mode=raw['mode'], save_cursor=save_cursor,
                candidates=monitor.merge_candidate_queue([], raw['queue']),
                notifications=monitor.merge_notification_queue([], raw.get('notifications') or []))


def save_cursor(state):
    payload = dict(mode=state['mode'], page=state['page'], queue=state['candidates'],
                   notifications=state['notifications'], updated_at=int(time.time()))
    monitor.atomic_write(CURSOR_PATH, json.dumps(payload, ensure_ascii=False, indent=2))


def collect(state, browser):
    if state['mode'] == 'finished':
        return []
    rows = monitor.fetch_page(browser, state['page'])
    if state['candidates']:
        latest = {r['tid']: r for r in rows}
        for item in state['candidates']:
            if item['tid'] in latest and not item['prepared']:
                row = latest[item['tid']]
                item.update(title=row['title'], url=row['url'])
    else:
        # 先保存具体条目，再调用 discover。中断后相同 tid 可以恢复 pending。
        state['candidates'] = [monitor.candidate_from_thread(item) for item in rows]
        save_cursor(state)
        results = monitor.discover_forum_threads(rows)
        state['candidates'] = [monitor.candidate_from_discovery(item, result)
                               for item, result in zip(rows, results) if result['disposition'] != 'duplicate']
        log('补漏查重', total=len(rows), pending=len(state['candidates']))
    save_cursor(state)
    errors = monitor.process_candidate_queue(state, browser)
    if not state['candidates']:
        if state['page'] <= 1:
            state['mode'] = 'finished'
        else:
            state['page'] -= 1
        save_cursor(state)
    return errors
