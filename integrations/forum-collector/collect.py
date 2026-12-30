"""由用户级 launchd 定时执行，任务没有对话模型和外部调度器依赖。"""
import argparse
import os
import sys

import backfill
import delivery
import monitor
from runtime import STATE, browser_session, config, locked, log


def run(kind):
    config()
    history = kind == 'backfill'
    with locked(STATE / (kind + '.lock'), nonblock=True):
        state = backfill.load_cursor() if history else monitor.load_monitor_state()
        errors = []
        try:
            if state.get('mode') != 'finished':
                with browser_session(on_alert=delivery.verification_alert) as browser:
                    if history:
                        errors.extend(backfill.collect(state, browser))
                    else:
                        monitor.discover_monitor_candidates(state, browser)
                        errors.extend(monitor.process_candidate_queue(state, browser))
        except Exception as exc:
            errors.append(type(exc).__name__)
        errors.extend(monitor.deliver_notification_queue(state))
        log('任务结束', kind=kind, page=state.get('page'), pending=len(state['candidates']),
            notifications=len(state['notifications']), errors=errors[:8])
        return int(bool(errors))


if __name__ == '__main__':
    os.umask(0o077)
    args = argparse.ArgumentParser(description=__doc__)
    args.add_argument('kind', choices=['monitor', 'backfill'])
    kind = args.parse_args().kind
    try:
        log('任务开始', kind=kind)
        sys.exit(run(kind))
    except Exception as exc:
        log('任务异常', kind=kind, error=type(exc).__name__)
        sys.exit(1)
