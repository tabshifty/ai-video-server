# Hermes 色花堂确认访问兼容

站点新版确认页通过 `div.button.enter-btn` 展示「确认访问 / Continue」，事件由脚本绑定。旧版 CDP helper 只搜索链接、原生按钮和带 `onclick` 属性的元素，识别到门禁后仍无法点击。

本目录维护 `passAgeGateIfPresent` 的前后版本。安装器只替换完全匹配的旧函数，保留抓取、图片下载等其他逻辑；版本不匹配则拒绝修改。新函数兼容旧年龄确认入口，在无法点击或点击三次后门禁仍存在时明确失败，不返回门禁正文作为抓取成功结果。版块抓取和图片下载共用此函数。

在仓库根目录执行：

```bash
node --test integrations/hermes-sehuatang-cdp/gate.test.mjs
node --test integrations/hermes-sehuatang-cdp/challenge.test.mjs
node integrations/hermes-sehuatang-cdp/browser-check.mjs
python3 integrations/hermes-sehuatang-cdp/install.py --check
python3 integrations/hermes-sehuatang-cdp/install.py
node --check ~/.hermes/scripts/sehuatang_chrome_cdp.mjs
```

可用 `--home /其他/Hermes目录` 指定目标。安装前自动保存带时间戳的 `sehuatang_chrome_cdp.mjs.before-confirm-gate-*`；重复安装不再改写。回滚时将安装器输出的备份复制回 `scripts/sehuatang_chrome_cdp.mjs`。每次抓取均启动独立 Node 进程，安装后下次定时执行即生效，无需重启 gateway。

现场验证应使用监控脚本的 `cdp_site_lock()` 串行访问浏览器，并只调用 `cdp_fetch()`、`parse_forum_threads()` 检查版块主题及帖子正文；不要为验证抓取而执行带 Telegram 推送的完整任务。

## 真人验证人工提醒

已支持现场 Cloudflare 的 300×65 真人验证组件：挑战页识别后，通过同一 CDP 会话的 `DOM.getDocument(pierce=true)` 穿透 closed shadow root，匹配官方 `challenges.cloudflare.com/cdn-cgi/challenge-platform/` iframe，获取可见位置并发送鼠标移动、按下和抬起事件。鼠标分四段接近复选框，悬停 120 毫秒，按下 80 毫秒后松开；每次抓取最多点击一次，之后等待验证完成并继续处理「确认访问」。组件不可见、来源或布局不匹配时不点击，有限等待后报错并进入人工提醒。此逻辑同时覆盖版块、帖子和预览图抓取；站点策略或布局变化仍可能需要人工处理。

`install.py` 支持从原版及已安装的确认访问版本升级，并保留运行文件备份。`browser-check.mjs` 使用独立临时 Chrome，在全部请求均被本地拦截的页面中验证 closed shadow iframe 点击与后续确认页恢复，不使用正在运行的论坛浏览器或凭据；可用 `HERMES_PLAYWRIGHT_PATH`、`HERMES_CHROME_PATH` 覆盖依赖位置。

真人验证可能间歇出现，不能假设它与普通「确认访问」按钮采用相同结构。`install-alerts.py` 为新帖监控与历史补漏共用的 `cdp_fetch()` 安装失败提醒：确认门禁明确失败，或版块页被判为验证／权限页面时，通过现有 `hermes send --to telegram --json --file -` 通道提醒人工打开 CDP 9222 浏览器检查。提醒是访问阻塞提示，不断言一定存在某种验证码；帖子自身的阅读权限不足不触发该提醒。

```bash
python3 -m unittest discover -s integrations/hermes-sehuatang-cdp -p 'test_*.py' -v
python3 integrations/hermes-sehuatang-cdp/install-alerts.py --check
python3 integrations/hermes-sehuatang-cdp/install-alerts.py
```

两任务共用 `~/.hermes/state/sehuatang_verification_alert.json` 与独立文件锁，持续阻塞每小时最多一次；只有退出码为 0、`success=true` 且未 `skipped` 才记录发送时间。投递失败会在后续触发时重试，不改变原始抓取结果、候选队列或历史游标。提醒模块只记录发送时间，不保存网页或凭据。当前进程不会热加载补丁，下次 cron 启动 Python 进程生效。

安装器备份 `watch_sehuatang_forum95.py.before-verification-alert-*`，回滚时恢复其输出的备份文件；独立提醒模块可以保留，不会被旧监控调用。安装器不修改 cron 配置或 Hermes 核心。
