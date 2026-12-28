# Hermes 论坛采集与专用浏览器

## 确认访问兼容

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

## macOS 按需启动论坛专用 Chrome

网关负责调度，论坛脚本还需要独立的 Chrome。已有 `~/.hermes/browser-profiles/sehuatang-cdp` 配置且使用默认端口 9222 时，可在仓库根目录为当前用户安装以下启动项。图形登录只注册服务，采集时由脚本按需调用，通过 `open -n -g -j` 在后台打开空白页，供采集时导航。安装下方按需启动补丁后，误关浏览器会在下次采集时恢复。

```bash
label=ai.hermes.forum-chrome
file="$HOME/Library/LaunchAgents/$label.plist"
src="integrations/hermes-sehuatang-cdp/$label.plist"
plutil -lint "$src" &&
  mkdir -p "$HOME/Library/LaunchAgents" &&
  test ! -e "$file" &&
  install -m 600 "$src" "$file" &&
  launchctl bootstrap "gui/$(id -u)" "$file"
```

启动项发现同一配置已监听时直接退出，独立目录缺失或端口由其他配置占用时返回失败。它不接管其他浏览器。空闲时没有监听属正常。采集期间启动项退出码应为 0，Chrome 仅监听 `127.0.0.1:9222`，进程参数指向上述独立目录。脚本的 `status` 只检查端口可用性，不能独立确认配置目录。

```bash
launchctl print "gui/$(id -u)/ai.hermes.forum-chrome"
lsof -nP -iTCP:9222 -sTCP:LISTEN
ps -ww -p "$(lsof -nP -t -iTCP:9222 -sTCP:LISTEN)" -o command=
node ~/.hermes/scripts/sehuatang_chrome_cdp.mjs status
```

如需再次启动，执行 `launchctl kickstart "gui/$(id -u)/ai.hermes.forum-chrome"`。卸载会停用按需启动，保留当前浏览器及其登录态。

```bash
launchctl bootout "gui/$(id -u)/ai.hermes.forum-chrome" &&
  rm "$HOME/Library/LaunchAgents/ai.hermes.forum-chrome.plist"
```

## 采集时恢复误关的浏览器

先安装并加载上述启动项，再在仓库根目录执行以下命令。安装器会校验原脚本和修改后的 Node 语法，备份后原子替换 `~/.hermes/scripts/sehuatang_chrome_cdp.mjs`，下次采集生效。

```bash
node --test integrations/hermes-sehuatang-cdp/forum-tabs.test.mjs
python3 integrations/hermes-sehuatang-cdp/install-browser.py --check
python3 integrations/hermes-sehuatang-cdp/install-browser.py
```

新帖监控与历史补漏在同一站点锁内调用 `extract` 和 `download-image`。macOS 默认端口 9222 空闲时，脚本用 `launchctl kickstart` 调用原启动项并等待 Chrome 就绪。若进程仍在但没有页面，脚本只补开一个后台空白页。已有可用页面时直接复用。查询 `status` 不会启动浏览器。

无法确认本机回环监听、Chrome 进程或独立配置目录时，脚本停止本次浏览器操作。启动或页面等待超时会返回错误，保留监控原有的备用抓取路径。回滚时用安装器输出的 `.before-browser-*` 备份恢复 helper，再按需卸载登录启动项。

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

## 轻量抓取和空闲退出

安装顺序为门禁兼容、按需启动、验证提醒，最后安装轻量补丁。升级已有服务时，先等新帖和补漏完成，确认专用浏览器没有人工操作或待验证页面，再退出旧的专用实例。保留日常 Chrome 和独立浏览器目录。下面的操作在仓库根目录执行。

```bash
set -e
cd integrations/hermes-sehuatang-cdp
node --test *.test.mjs
python3 -m unittest discover -p 'test_*.py'
python3 install-light.py --check
python3 install-light.py
label=ai.hermes.forum-chrome
launchctl bootout "gui/$(id -u)/$label"
launchctl bootstrap "gui/$(id -u)" "$HOME/Library/LaunchAgents/$label.plist"
launchctl print "gui/$(id -u)/$label"
```

安装器校验脚本与现有启动项，持站点锁逐文件备份、原子替换，写入异常时还原。使用 `--home` 时，启动项在所给 Hermes 目录的上一级下的 `Library/LaunchAgents`。无需重启网关。启动项关闭登录即运行，保留图形模式，启动参数中的 `--disable-extensions` 只作用于论坛配置。

- 版块通过原页面访问，首次导航期间过滤常见图片、字体和视频资源。读取正文优先在同源论坛页面请求 HTML，并复用首帖预览图候选地址。下载在临时标签页执行，结束后清理该标签页。遇到重定向、验证、内容不完整或没有确定资源时，退回完整页面，再沿用原有备用来源。预览图失败保留旧下载逻辑及文字兜底。
- 两个任务释放站点锁时登记本轮实例和页面摘要，独立短时进程等待 60 秒再争取该锁。新一轮已开始、浏览器重启、页面变化、存在额外窗口、专用 Chrome 位于前台、检测到验证或输入状态时均放弃本轮退出。持续的验证提醒保持原来每小时最多一次的限制。下次抓取正常完成后重新计时。
- 验收时检查空闲状态无 9222 监听，抓取时监听者仅绑定本机回环且配置目录正确。数据库中轻量路径的抓取方式为 `chrome-cdp-fetch`。核对本轮检查状态、资源、队列和发送回执，最后确认专用进程退出。单独运行 Node 的 `extract` 不会建立 Python 计时器，现场检查应使用监控脚本的站点锁。
- 回滚时等任务和退出计时结束，将同一批次的 `.before-light-时间戳` 备份分别恢复到两个原脚本及用户启动项，移除本次新增的 `~/.hermes/scripts/sehuatang_idle.py`，再按上述命令重新加载启动项。保留浏览器配置、队列和补漏游标。仅恢复有完整三份备份的批次才能回到原常驻模式。
