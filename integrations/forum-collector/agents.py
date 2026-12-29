"""生成三个用户级启动项。生成配置不自动加载，以便先切走旧的 Bot 消费者。"""
from pathlib import Path
import plistlib
from runtime import ROOT

LABEL = 'local.forum-collector.'


def service(name):
    interval = {'monitor': 900, 'backfill': 1800}.get(name)
    if interval:
        args = ['collect.py', name]
    elif name == 'telegram':
        args = ['delivery.py']
    else:
        raise ValueError('未知服务')
    payload = {
        'Label': LABEL + name, 'LimitLoadToSessionType': 'Aqua',
        'ProgramArguments': [str(ROOT / '.venv/bin/python'), '-B', '-u', *args],
        'WorkingDirectory': str(ROOT / 'app'),
        'EnvironmentVariables': {
            'PATH': '/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin',
            'LANG': 'en_US.UTF-8', 'NO_PROXY': '127.0.0.1,localhost',
        },
        'Umask': 0o077, 'RunAtLoad': True, 'ProcessType': 'Background',
        'StandardOutPath': str(ROOT / 'logs' / (name + '.log')),
        'StandardErrorPath': str(ROOT / 'logs' / (name + '.err')),
    }
    if interval:
        payload['StartInterval'] = interval
    else:
        payload.update(KeepAlive=True, ThrottleInterval=25)
    return payload


if __name__ == '__main__':
    output = Path.home() / 'Library/LaunchAgents'
    output.mkdir(parents=True, exist_ok=True)
    for name in ('telegram', 'monitor', 'backfill'):
        file = output / (LABEL + name + '.plist')
        data = plistlib.dumps(service(name))
        if file.exists() and file.read_bytes() != data:
            raise FileExistsError('请先备份已有启动项 ' + file.name)
        file.write_bytes(data)
        file.chmod(0o600)
