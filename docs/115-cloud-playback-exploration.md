# 115 云盘视频在手机和 TV 上临时播放

2026-12-18 完成源码调研。尚未在部署机、手机或 TV 上验证，也未实现播放功能。本次只研究复用部署机已登录的 115 浏览器。

## 建议先验证什么

选取云盘中已有的单个视频，通过浏览器会话取得播放源，再由部署机上的 Go 服务按需转发给手机或 TV。先验证**能起播、能拖动、地址过期后能续播**。验证时不创建云下载任务，不下载完整文件到暂存目录，不入库，不触发本地转码。

最值得借鉴的是 115master 的临时代理。它把上游地址、请求头和过期时间保留在服务端，播放器只访问代理。它只监听本机回环地址，手机或 TV 访问 `127.0.0.1` 会指向设备自己。跨设备播放应走本项目已有的服务地址和鉴权。

## 上游源码确认了哪些能力

以下链接固定到调研时的 115master `7307c94` 和 115driver `4bb5cf8`。接口路径来自第三方实现，115 改版后可能变化。

| 能力 | 源码依据 | 对本项目的意义 |
|---|---|---|
| 选择视频 | 115master [目录和视频列表](https://github.com/cbingb666/115master/blob/7307c949ec794eb93bc582f6efe3355bcb9a4311/packages/drive115/src/clients/file/client.ts#L106-L158)、[文件字段](https://github.com/cbingb666/115master/blob/7307c949ec794eb93bc582f6efe3355bcb9a4311/packages/drive115/src/clients/file/res.ts#L40) | 文件列表中的 `pc` 对应文件提取码。目录或多文件任务需要先选定具体视频。 |
| 原画取源 | 115master [两种原文件接口](https://github.com/cbingb666/115master/blob/7307c949ec794eb93bc582f6efe3355bcb9a4311/packages/drive115/src/clients/video/client.ts#L52-L116)、[回退条件](https://github.com/cbingb666/115master/blob/7307c949ec794eb93bc582f6efe3355bcb9a4311/packages/drive115/src/clients/video/client.ts#L238-L258) | 优先请求 `proapi.115.com/app/chrome/downurl`，涉及请求编码和响应解码。普通接口 `webapi.115.com/files/download` 有大小限制。遇到限流、要求登录或验证时停止回退。 |
| 转码取源 | 115master [清晰度解析](https://github.com/cbingb666/115master/blob/7307c949ec794eb93bc582f6efe3355bcb9a4311/packages/drive115/src/clients/video/client.ts#L161-L236) | 请求 `https://115.com/api/video/m3u8/{pickcode}.m3u8`，检查 `#EXTM3U` 并解析 `#EXT-X-STREAM-INF`。只展示实际返回的清晰度，未取得清单时不能假定已有转码。 |
| 外部播放器 | 115master [IINA 和 MPV 调用](https://github.com/cbingb666/115master/blob/7307c949ec794eb93bc582f6efe3355bcb9a4311/apps/monkey/src/utils/weblink.ts)、115driver [请求头说明](https://github.com/SheltonZhu/115driver/blob/4bb5cf8e350124375cd9a7e20743b887fc1f30d6/README.md#L98-L119) | 原文件地址可供外部播放器使用，但可能依赖取链时的 User-Agent 或专用 Cookie。仅复制 URL 无法保证跨设备可播。 |
| Go 取源 | 115driver [DownloadWithUA 和 DownloadInfo](https://github.com/SheltonZhu/115driver/blob/4bb5cf8e350124375cd9a7e20743b887fc1f30d6/pkg/driver/download.go#L39-L108)、[请求头构造](https://github.com/SheltonZhu/115driver/blob/4bb5cf8e350124375cd9a7e20743b887fc1f30d6/pkg/driver/download.go#L173-L196) | 可参考文件提取码、地址和请求头的处理。其 `DownloadInfo.Get()` 用 `io.ReadAll` 读取整个响应，大视频应改用流式转发。 |
| 临时代理 | 115master [资源与凭据管理](https://github.com/cbingb666/115master/blob/7307c949ec794eb93bc582f6efe3355bcb9a4311/packages/mcp/src/downloadSource.ts#L16-L98)、[代理处理](https://github.com/cbingb666/115master/blob/7307c949ec794eb93bc582f6efe3355bcb9a4311/packages/mcp/src/localServer.ts#L152-L249)、[使用说明](https://github.com/cbingb666/115master/blob/7307c949ec794eb93bc582f6efe3355bcb9a4311/packages/mcp/docs/tools.md#L71-L75) | 随机令牌关联临时资源，支持 HEAD 和单段 Range，客户端断开即取消上游读取。代理链接最长 5 分钟是该项目的本机策略，不能据此推断 115 的链接寿命。 |

## 本项目的接入边界

1. **浏览器会话**。复用 [CDP 执行能力](../internal/cloud/browser.go#L153) 和 [登录探测](../internal/cloud/protocol.go#L99-L166)。先确认当前账号与目标文件匹配。网页可执行带凭证请求，但能否在当前页面取得可供 Go 使用的地址和专用认证信息仍需验证。保留浏览器登录态，不导出整套账号 Cookie。
2. **视频来源**。[云下载服务](../internal/services/cloud_download_service.go#L920-L967) 在云端完成后保存 `pick_code`，随后继续启动本地下载。已有任务可以提供候选标识，播放前仍应确认云端文件存在。要实现免落盘，优先从网盘只读列表选择文件。将来若支持只在云端完成的任务，需显式区分任务模式，保留原下载和导入流程。
3. **服务端播放会话**。现有 [视频源接口](../internal/handlers/video_source.go#L25-L45) 依赖视频库记录和本地路径。建议另设临时播放会话，按项目用户、目标设备和允许访问的文件授权。管理端的网盘访问权限不自动授予所有 App 用户。客户端只提交受控文件标识，服务端校验上游域名和重定向目标，不接受任意代理 URL。
4. **双端播放器**。[手机详情页](../android-app/app/src/main/java/com/chee/videos/feature/detail/DetailScreen.kt#L202-L210) 和 [TV 数据源](../android-tv-app/tv-app/src/main/java/com/chee/videos/feature/tv/TvPlaybackDataSource.kt#L12-L19) 会设置项目的 Bearer 请求头。该请求头只发给项目服务，不能随直链或重定向传给 115。两端均使用 Media3 1.4.1，若接入 HLS，需在[手机端](../android-app/app/build.gradle.kts#L100)和 [TV 端](../android-tv-app/tv-app/build.gradle.kts#L162)补齐同版本的 `media3-exoplayer-hls` 模块。

## 建议的播放过程

- **原画先行**。客户端请求项目内的播放地址，Go 按需向上游发起单段 Range 请求，正确处理 `206`、`416`、`Content-Range` 和 `Content-Length`。拖动或退出时取消旧请求。原画能否流畅播放取决于文件编码、设备解码能力和可用带宽。
- **会话与取源分开计时**。播放会话有效期间，上游地址过期时重新校验账号和文件身份，再取源并按原字节位置有限重试。仅在确认文件一致时续传。账号切换、退出登录或播放会话失效时停止转发。上游地址与凭据只短期保存在服务端内存中，日志和错误信息均需脱敏。
- **后续补充 HLS**。若 115 已生成转码版本，可按实际清晰度选择。代理要处理主清单、子清单、分片以及可能存在的密钥和初始化片段，重写其中的资源地址，避免播放器绕过代理。
- **评估直连**。外网观看会占用部署机上行带宽。只有在独立请求头、无账号凭据外发、跨网络播放及过期恢复均验证通过后，再评估让客户端直连 CDN。当前没有证据确认链接是否绑定出口 IP。

## 部署机验证清单

| 待验证项 | 通过条件 |
|---|---|
| 浏览器取源 | 从已有视频读取提取码，分别检查原文件地址和 HLS 清单。能区分未登录、无转码结果、限流及文件不存在。 |
| 按需读取 | 部署机分别读取文件头部和中间的一小段，确认返回 `206`、范围及总大小正确。上游忽略 Range 时及时中止，避免拉完整片。 |
| 双端播放 | 手机和 TV 各验证起播、暂停、跳至中间和接近片尾、退出。先用常规 MP4，再覆盖大体积 MKV 和 4K 视频。 |
| 网络与认证 | 对比同一局域网和手机移动网络下的代理播放，记录首帧耗时、持续码率和部署机上行占用。直连试验单独记录，不携带项目令牌。 |
| 失效恢复 | 等待上游链接过期后再次拖动，确认可续播。切换 115 账号后旧会话不能继续取源。 |
| 临时性 | 退出后上游传输停止，临时资源按期释放。下载目录、视频库和转码队列没有新增条目。 |

首轮只需验证单文件播放。目录浏览、搜索、最近播放、手机投放到 TV 和显式下载入库可在链路验证后单独评估。
