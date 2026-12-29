# 独立论坛采集服务

- 仅处理 95 版块、论坛通知和本人下载按钮。部署不需要 Hermes，禁止同时启动同一 Telegram Bot 的第二个接收端。
- Python 3.13 安装 requirements.txt，Node 运行时使用原生 WebSocket。目录、配置、运行、检查、定时和回滚见 README.md。
- 在本目录运行 `python3 -m unittest discover -p 'test_*.py'` 和 `node --test *.test.mjs`，测试不得向真实服务提交下载。
- 使用独立的 115 无痕环境，不改变默认窗口、网盘标签、下载目录、代理、账号或播放选项。任何情况下都不退出 115 进程。
