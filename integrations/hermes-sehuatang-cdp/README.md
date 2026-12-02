# Hermes 色花堂确认访问兼容

站点新版确认页通过 `div.button.enter-btn` 展示「确认访问 / Continue」，事件由脚本绑定。旧版 CDP helper 只搜索链接、原生按钮和带 `onclick` 属性的元素，识别到门禁后仍无法点击。

本目录维护 `passAgeGateIfPresent` 的前后版本。安装器只替换完全匹配的旧函数，保留抓取、图片下载等其他逻辑；版本不匹配则拒绝修改。新函数兼容旧年龄确认入口，在无法点击或点击三次后门禁仍存在时明确失败，不返回门禁正文作为抓取成功结果。版块抓取和图片下载共用此函数。

在仓库根目录执行：

```bash
node --test integrations/hermes-sehuatang-cdp/gate.test.mjs
python3 integrations/hermes-sehuatang-cdp/install.py --check
python3 integrations/hermes-sehuatang-cdp/install.py
node --check ~/.hermes/scripts/sehuatang_chrome_cdp.mjs
```

可用 `--home /其他/Hermes目录` 指定目标。安装前自动保存带时间戳的 `sehuatang_chrome_cdp.mjs.before-confirm-gate-*`；重复安装不再改写。回滚时将安装器输出的备份复制回 `scripts/sehuatang_chrome_cdp.mjs`。每次抓取均启动独立 Node 进程，安装后下次定时执行即生效，无需重启 gateway。

现场验证应使用监控脚本的 `cdp_site_lock()` 串行访问浏览器，并只调用 `cdp_fetch()`、`parse_forum_threads()` 检查版块主题及帖子正文；不要为验证抓取而执行带 Telegram 推送的完整任务。
