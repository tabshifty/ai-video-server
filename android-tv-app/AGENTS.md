# AGENTS.md

## Scope
- 本文件适用于 `android-tv-app/` 整个独立 Android TV 工程。

## 验证与打包
- TV 安装包由用户自行构建和发布。除非用户另有明确要求，日常开发、验证和推送部署均跳过 TV APK 构建、签名、上传及发布。
- TV 单测可运行 `cd android-tv-app && ./gradlew :tv-app:testDebugUnitTest`。

## 版本管理
- 版本文件：`tv-app/build.gradle.kts`。
- TV 端功能修改必须同步更新 `versionCode` 和 `versionName`。
- 默认递增规则：`versionCode +1`，`versionName` 的 patch 位 `+1`，例如 `0.1.0` -> `0.1.1`。
- 功能更新后若形成长期有效的术语、决策、接口或踩坑经验，必须追加到根级 `CONTEXT.md`。

## Rules
- TV 与手机端目录隔离，禁止通过 `sourceSets`、相对路径源码引用或 Gradle project dependency 依赖 `../android-app` 源码。
- TV 工程能力以客厅遥控场景为准独立实现；当前除长视频主链路外，也允许首页 action-only 入口进入的独立短视频纯播放页。
- TV 端短视频必须留在 `feature/tv` 下独立维护，不要直接搬运或重新解封手机端 `feature/shorts`、`shortdiscover`、`shortsearch` 等源码。
- 若 TV 与手机端都需要同一逻辑，默认在 TV 工程内独立维护，除非任务明确要求抽共享层。
