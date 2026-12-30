"""原 Bot 的唯一论坛接收端。只订阅下载按钮，不提供对话、命令或模型服务。"""
import asyncio
import json
import logging
import os
from pathlib import Path
import sys
import time

from telegram import Bot, Update
from telegram.ext import Application, CallbackQueryHandler
from telegram.request import HTTPXRequest

from runtime import API, MEDIA, STATE, config, locked, log

# 独立发布时只带同级的 bridge.py。旧插件中的平台工厂和 CLI 不参与运行。
if not Path(__file__).with_name('bridge.py').exists():
    sys.path.insert(0, str(Path(__file__).resolve().parent.parent / 'hermes-forum-download'))
from bridge import Bridge, Client, Store, entry_button, short

# 本机 API 请求不经过 Telegram 使用的系统代理。
os.environ['NO_PROXY'] = '127.0.0.1,localhost'
logging.getLogger('httpx').setLevel(logging.WARNING)
logging.getLogger('httpcore').setLevel(logging.WARNING)


def dependencies(settings):
    return (Client(API, settings['download_token'], int(settings['owner'])),
            Store(STATE / 'state.sqlite3'))


def caption(item):
    heading = '色花堂综合讨论区' + ('历史补漏' if item.get('history') else '新帖')
    links = item.get('ed2k') or []
    attachments = item.get('attachments') or []
    summary = f"附件 {len(attachments)} · ED2K {len(links)}"
    base = f"{heading}\n{short(item['title'], 300)}\n{item['url']}\n{summary}"
    if item.get('permission_note'):
        base += '\n' + short(item['permission_note'], 100)
    full = base + ''.join('\n' + url for url in (attachments + links)[:10])
    if len(full.encode('utf-16-le')) <= 2048:
        return full
    return base + '\n完整链接请打开帖子查看。'


def telegram_bot(settings):
    return Bot(settings['bot_token'], request=HTTPXRequest(proxy=settings['proxy'], read_timeout=25,
                                                         media_write_timeout=45))


async def send_item(item):
    settings = config()
    chat = int(settings['owner'])
    client, store = dependencies(settings)
    token, markup = None, None
    if item.get('ed2k'):
        post = await asyncio.to_thread(client.call, 'GET', '/posts?tid=' + str(int(item['tid'])))
        token, markup = entry_button(post, None, store)
        if not token:
            raise ValueError('下载资源尚未就绪')
    text = caption(item)
    photo = Path(item.get('preview_media') or '').resolve()
    async with telegram_bot(settings) as bot:
        sent = None
        if photo.is_relative_to(MEDIA.resolve()) and photo.is_file():
            try:
                with photo.open('rb') as stream:
                    sent = await bot.send_photo(chat, stream, caption=text)
            except Exception as exc:
                log('预览图发送失败，改发文字', error=type(exc).__name__)
        if sent is None:
            sent = await bot.send_message(chat, text, disable_web_page_preview=True)
        if sent.chat_id != chat or not sent.message_id:
            raise RuntimeError('Telegram 未确认发送')
        if token:
            store.bind(token, sent.chat_id, sent.message_id)
            edited = await bot.edit_message_reply_markup(chat_id=chat, message_id=sent.message_id,
                                                         reply_markup=markup)
            if not getattr(edited, 'reply_markup', None) or edited.reply_markup != markup:
                raise RuntimeError('Telegram 未确认按钮')
        log('投递确认', tid=item['tid'], message=sent.message_id, photo=bool(sent.photo),
            caption=bool(sent.caption), button=markup.inline_keyboard[0][0].text if markup else None)


def deliver(item):
    try:
        asyncio.run(send_item(item))
        return True, ''
    except Exception as exc:
        return False, type(exc).__name__


def verification_alert(challenges, blocked):
    windows = [label for name, label in [('115', '115 浏览器的论坛无痕窗口'), ('chrome', '备用 Chrome')]
               if name in challenges]
    message = '论坛采集受阻。' if blocked else '论坛需要人工验证。'
    if windows:
        message += '请在部署机的' + '和'.join(windows) + '完成验证，保留页面，下一轮自动复查。'
        if not blocked and challenges == {'115'}:
            message += '论坛页面读取失败时会改用备用 Chrome。'
    else:
        message += '未读取到完整论坛页面，请检查部署机网络与备用 Chrome。'
    stamp = STATE / 'sehuatang_verification_alert.json'
    key = ('blocked-' if blocked else 'verify-') + '-'.join(sorted(challenges))
    try:
        record = json.loads(stamp.read_text()) if stamp.exists() else {}
        previous = record.get(key, record.get('last_sent_at', 0) if key == 'blocked-chrome' and len(record) == 1 else 0)
        if time.time() - previous < 3600:
            return
        settings = config()

        async def notify():
            async with telegram_bot(settings) as bot:
                return await bot.send_message(int(settings['owner']), message)

        if asyncio.run(notify()).message_id:
            record[key] = record['last_sent_at'] = time.time()
            tmp = stamp.with_suffix('.tmp')
            tmp.write_text(json.dumps(record))
            tmp.replace(stamp)
            log('验证提醒已送达', condition=key)
    except Exception as exc:
        log('验证提醒失败', error=type(exc).__name__)


def receiver():
    settings = config()
    client, store = dependencies(settings)
    bridge = Bridge(client, store)
    task = None

    async def ready(app):
        nonlocal task
        task = asyncio.create_task(bridge.run(app.bot))
        log('论坛回调就绪')

    async def stop(app):
        if task:
            task.cancel()
            await asyncio.gather(task, return_exceptions=True)

    async def handle(update, ctx):
        query = update.callback_query
        await bridge.handle(query)
        log('收到按钮回调', owner=query.from_user.id == client.owner,
            message=getattr(query.message, 'message_id', None))

    async def failed(update, ctx):
        log('回调异常', error=type(ctx.error).__name__)

    app = (Application.builder().token(settings['bot_token']).proxy(settings['proxy'])
           .get_updates_proxy(settings['proxy']).post_init(ready).post_stop(stop).build())
    app.add_handler(CallbackQueryHandler(handle, pattern=r'^fd:[0-9a-f]{24}$'))
    app.add_error_handler(failed)
    app.run_polling(allowed_updates=[Update.CALLBACK_QUERY], drop_pending_updates=False,
                    bootstrap_retries=2, timeout=25)


if __name__ == '__main__':
    try:
        with locked(STATE / 'bot.lock', nonblock=True):
            receiver()
    except Exception as exc:
        log('论坛回调中断', error=type(exc).__name__)
        sys.exit(1)
