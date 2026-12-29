# 部署机论坛采集

部署机通过用户级 launchd 运行 95 版块的采集、入库、Telegram 图文推送和下载回执。只要部署机的图形会话已登录，开发机就可以关机。部署机无需安装 Hermes、模型、微信或通用聊天服务。

| 启动项 | 触发方式 | 职责 |
| --- | --- | --- |
| `local.forum-collector.monitor` | 加载时及每 15 分钟 | 从第一页查新，保留待补资源和未送达通知 |
| `local.forum-collector.backfill` | 加载时及每 30 分钟 | 从历史游标向第一页补漏，处理完当前页候选后才翻页 |
| `local.forum-collector.telegram` | 常驻，退出后由 launchd 恢复 | 仅接收原 Bot 的论坛按钮，处理持久化下载操作和回执 |

## 发布

独立发布目录为 `~/deploy/forum-collector`。Go 服务和 worker 的推送不会更新此目录。用同一提交的文件组装 `app/`，包括本目录的 `*.py`、`*.mjs`、`requirements.txt` 和上级 `hermes-forum-download/bridge.py`。后者提供原有的按钮、SQLite 和回执协议，运行中只加载独立服务用到的部分。

在部署机上准备好上述文件，再以当前图形会话用户执行以下命令。已部署的环境更新前先备份程序，保留现有的配置和状态。

```sh
umask 077
cd ~/deploy/forum-collector
mkdir -p config state media logs chrome backups
python3.13 -m venv .venv
.venv/bin/python -m pip install -r app/requirements.txt
.venv/bin/python -m pip check
cd app
../.venv/bin/python -B -m unittest discover -p 'test_*.py'
node --test *.test.mjs
../.venv/bin/python -B agents.py
```

- 现场使用 Python 3.13 和带原生 WebSocket 的 Node 26。启动项通过 `/opt/homebrew/bin` 或 `/usr/local/bin` 查找 Node。生成配置不会立即启动服务。
- 在 `config/forum.json` 存放原 Bot 的 `bot_token`、本人私聊数字 ID `owner`、Telegram 代理地址 `proxy`、采集令牌 `collect_token` 和下载令牌 `download_token`。文件权限设为 600，所在目录设为 700。令牌与用户 ID 应匹配部署机服务端设置。配置、浏览器资料、队列、日志和备份均留在仓库外。
- 服务端限定为 `http://127.0.0.1:8080`。查重和检查使用 `/api/v1/integrations/hermes/forum-posts` 下的 `discover` 和 `{id}/inspection`。路径中的旧名称用于兼容现有接口。下载、回执及确认使用 `/api/v1/integrations/telegram-forum` 下的接口。
- 交接前停旧调度和旧 Bot 接收端，核对无在途写入。复制最新的 `sehuatang_forum95_monitor.json`、`sehuatang_forum95_backfill_cursor.json`、`sehuatang_forum95_last_threads.json`、`sehuatang_verification_alert.json` 和原插件的 `state.sqlite3` 到 `state/`。SQLite 用一致性备份。若有未发图片，一并转移到 `media/` 并调整队列里的绝对路径。
- 历史游标必须存在，`mode` 取 `running` 或 `finished`，`page` 是下一轮要处理的页号，`queue` 和 `notifications` 分别保存候选与待发消息。保留交接现场的页码。旧格式可缺省 `notifications`。

## 启用及检查

同一 Bot 同时只能由一处接收更新。确认旧接收端及其自动重启项都已停用后加载。加载会触发真实入库和推送。

```sh
for name in telegram monitor backfill
do
  launchctl bootstrap "gui/$(id -u)" "$HOME/Library/LaunchAgents/local.forum-collector.$name.plist"
done
launchctl list | grep local.forum-collector
cd ~/deploy/forum-collector
tail -n 8 logs/*.log
wc -c logs/*.err
curl --noproxy '*' -fsS http://127.0.0.1:8080/healthz
```

定时任务在两轮之间没有进程，末次退出码 0 表示成功。日志记录查重、检查入库、Telegram 消息编号、图文和按钮确认。新帖与补漏共用站点锁，先持久化候选，再查重和写检查结果。检查响应丢失时复用已保存的结果，推送失败时只重试通知。外部图床失败先换同帖候选图，仍不可用时保留文字、链接和适用的按钮。

采集仅在确认 `127.0.0.1:9333` 属于 115 浏览器后创建临时隔离环境。只对该环境禁用浏览器下载，结束或断连即回收。不得关闭 115、清除默认会话、改变网盘页面或修改下载与播放设置。115 不能建立隔离环境或无法读取完整论坛页时才尝试专用 Chrome，使用独立的 `chrome/` 和回环端口 9222。普通空闲页面经 60 秒复核后退出该备用实例。遇到验证时保留窗口并向本人限频提醒。

原 Bot 只接收本人且与消息绑定匹配的 `fd:` 回调。仅有论坛附件的帖子保留附件链接。单条待下载 ED2K 的「下载」会直接提交，多条可选择、确认或返回。验证提交和回执时可用仅含已完成任务的旧帖，确认面板显示全部跳过、零重试，核对回执及数据库没有新增云下载。

## 回滚与开发机恢复

1. 程序回退时等采集任务结束，再按 `monitor`、`backfill`、`telegram` 顺序执行 `launchctl bootout "gui/$(id -u)/local.forum-collector.$name"`。保留一份最新状态，回退 `app/` 后重新加载。不要用交接时的旧快照覆盖新消息绑定、游标和回执。
2. 开发机的网关、看门狗和论坛 Chrome 启动项分别为 `ai.hermes.gateway`、`com.hermes.gateway-pool-watchdog` 和 `ai.hermes.forum-chrome`。配置及启动项的交接副本在开发机 `~/.hermes/backups/forum-handoff-*/`。若仅恢复微信及其他任务，保留当前移除了 Bot 令牌的配置和两项已暂停的论坛任务。仅对网关和看门狗依次执行 `launchctl enable "gui/$(id -u)/$label"` 和 `launchctl bootstrap "gui/$(id -u)" "$HOME/Library/LaunchAgents/$label.plist"`。
3. 如需整套切回开发机，先等补漏待发队列清空，停掉部署机三个启动项并禁用其自动加载。将最新论坛 JSON 回传到 `~/.hermes/state/`，将最新 SQLite 一致性备份回传到 `~/.hermes/plugin-data/forum-download/state.sqlite3`，检查待发媒体。恢复原 Bot 凭据及所需启动项，恢复两条论坛定时任务。原命令菜单副本在部署机 `backups/cutover/legacy-bot-menu.json`，只在恢复聊天功能时使用。
