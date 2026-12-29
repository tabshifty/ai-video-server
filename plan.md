# plan.md

## 2026-12-29 16:42 +0800 完成配集选取样式与浏览器回归
- 调整目录分隔符、窄屏根目录图标和分页换行。TvImportPanel 的分享目录及分享、磁力保存位置沿用相同的路径展示。全量检查发现选中行直接使用品牌底色，已按管理端规范改为中性色并复验。
- 管理端 npm run test 通过 101 个文件共 1221 项，npm run build 通过，保留大分块提示。本地 Chromium 使用模拟接口验证 320、375、768、1024、1440 像素宽度及明暗主题，覆盖选取、键盘展开、逐级返回、跨目录保留选择、禁选项、分享和磁力保存目录、提交参数与取消。600 集模拟批次在 320 至 1440 像素间的 9 种宽度复验无横向溢出。未连接真实 115，未部署。
- 仅纳入 admin-web/src/components 下 CloudFolderButton、CloudFolderPicker、CloudPathNav、CloudPathText、CloudPicker 与 cloudPath.spec.js，admin-web/src/views 下 TvBatchDialog、TvImportPanel，以及 CONTEXT.md、plan.md。保留原有未跟踪的 docs/examples/。

## 2026-12-29 16:36 +0800 接入网盘路径导航与配集预览
- CloudPathNav、CloudFolderButton 由 CloudPicker 和 CloudFolderPicker 复用，深目录收起中间层，展开后按原层级返回。TvBatchDialog 通过 CloudPathText 显示分组和候选路径，文件名可勾选，预览操作按宽度重新排布。
- 路径组件 4 项测试通过。模拟接口下，文件名勾选、路径展开、上级与跨级返回、目录和文件提交内容符合原约定。320 像素视口的长目录压缩了根目录图标，待调整后再检查各宽度、明暗主题和构建。

## 2026-12-29 16:31 +0800 复现配集路径拥挤并补显示测试
- 本地浏览器模拟七级目录。在 375 × 812 视口，补选文件的路径折为多行，配集弹窗高 956 像素，页脚需额外滚动。桌面预览重复展示多行长路径，文件夹名换行居中。
- admin-web/src/components/cloudPath.spec.js 覆盖长短路径、返回入口、重复目录名与完整原文。定向测试因新组件尚未实现而失败，待实现后复验。

## 2026-12-29 16:28 +0800 计划优化电视剧批量配集的网盘选取与路径显示
- 对照选目录、补选文件和配集预览。浏览时区分当前目录与上级，深路径可展开并按层返回。预览中突出文件名与季集，长目录不挤占勾选和操作区，仍可核对原路径。
- 影响范围为 admin-web 的 CloudFolderPicker、CloudPicker、TvBatchDialog 和相关路径组件、测试，以及 plan.md、CONTEXT.md。保留网盘账号、目录编号、文件令牌、配集规则与保存流程。
- 待用本地模拟数据复现深层目录及中英文长文件名，检查桌面和窄屏交互、明暗主题，运行管理端测试、构建和差异检查。

## 2026-12-29 15:43 +0800 完成时间轴修复验收与发布前核查
- 12 个播放文件已完成加锁切换与回读，登记时长和修订号一致。修复前后现存 1316767 帧全部解码通过，媒体数据区逐一同哈希，线上 60 个抽检点通过。原件和回滚清单留在家用机独立备份目录。音画终点接近不代表全片口型完全一致，缺少原片时的长停顿不补帧、不裁声音。
- 最终策略通过隔离 PostgreSQL 和 VideoToolbox 环境下的 go test -p 1 -count=1 ./...，复测 4K 分数帧率、AVC 和 HEVC 跳跃、软硬解对照、源异常重试与方向修正。补齐盒边界测试后 pkg/ffmpeg 全包竞态通过，新增时间轴实现覆盖 84.2%。转码和发布关键路径竞态、go build ./...、go vet ./...、增量 golangci-lint 和 git diff --check 通过。
- 仅提交 pkg/ffmpeg、internal/services、internal/queue 对应代码测试及 CONTEXT.md、plan.md。不含原有未跟踪 docs/examples/、任何媒体或运维清单。发布前无活跃转码与旋转，推送后核验远端提交、二进制、双进程和健康状态。

## 2026-12-29 15:41 +0800 完成 MP4 刻度保护、时间轴校验与隔离回归
- pkg/ffmpeg 在选择正片后按流 ID 检查对应 stts，不扫描媒体区。每秒至少 10000 刻度时连续 8 个单刻度间隔触发异常。入库转码、试压、转封装、方向修正和云转本地共用安全封装策略。internal/queue/transcode_publish_test.go 增补源损坏拒绝发布和后续手动重试验证。
- 初版固定 90000 刻度使 60000/1001 的硬件回归发生舍入。internal/services/compression.go 现传递正片时间基，保留不高于每秒 100 万刻度的整数精度，未知或更高时使用 90000。原有 4K AVC 5.2 硬编与转封装精确断言已通过，正在复跑全量。
- 家用机 12 份原件由新逻辑全部识别，修复版通过逐包校验、媒体区哈希、全片解码和抽检。在逐片锁内交换文件并更新播放修订号、时长与大小，已切换 12 个，待复核线上状态。

## 2026-12-29 15:33 +0800 复现高刻度 MP4 封装与校验问题
- pkg/ffmpeg/mp4_timing_test.go 使用带 3 秒停顿的 150 帧合成样本，原流程探测、方向修正均未拦截，转封装沿用每秒 15 亿刻度。TestMP4OutputTimebase、TestMP4JumpAndCollapsedTimeline 如预期失败。
- 12 个目标的原件备份已与诊断时的 SHA-256 逐一匹配，均无字幕、云播放源和有效观看进度。已在隔离目录按原时间表重建前置索引并重算数据偏移，正在核验成片。

## 2026-12-29 15:28 +0800 计划修复 12 个历史 MP4 并防止转码时间轴压缩
- 确认历史视频的单刻度间隔和源文件哈希。仅按已验证的候选时间表处理指定 12 个任务，10 个收起音轨空档，8720、25679 保留声音和停顿。隔离生成前置索引，逐包核验、解码抽检、备份并加锁切换，更新实际时长、文件大小和播放修订号，保留回滚路径。
- pkg/ffmpeg、internal/services 增加 MP4 封装时间刻度保护和连续异常帧间隔校验，保留可变帧率、正常停帧和源文件保护。先补失败测试，再做可控跳跃、软硬解、转封装、复用和方向修正回归，记录 CONTEXT.md。推送前核查任务，部署后核对运行版本、服务及实际播放文件。

## 2026-12-29 13:42 +0800 完成入库转码优化回归与发布前检查
- 启用隔离 PostgreSQL、合成 HEVC 软硬解对照、VideoToolbox 和半小时长片样本的 go test -p 1 -count=1 ./... 通过。补齐两个缩略图入口的日志限长后，pkg/ffmpeg 全包竞态、转码发布、旋转、音频、硬编和低分兼容回归通过。go build ./...、go vet ./...、golangci-lint 增量检查、管理端 1217 项测试与生产构建通过。管理端保留原有大包提示。
- 家用机用纯合成同画面分两种时基，比对默认配对和最近时间戳，VMAF 分别为 69.79 和 99.97。发布前只读确认转码共 44654 条，628 条失败涉及 278 个视频，未恢复 15 个。无运行转码，云队列三条过期空引用不作处理。仅提交本次端到端转码改动与文档，不含 docs/examples/。不回填、不启动旧片批处理，推送后核对分支、服务、迁移、资源及作业数。

## 2026-12-29 13:39 +0800 核对源文件重试、软硬解对照和任务监控边界
- internal/queue 与 pkg/ffmpeg 已复现并修复源文件变化后误入重复校验、读盘或权限异常与损坏信息并存时误停重试。补充真实空 AVI、非空媒体列表、存储故障、历史长日志、重试序号、迁移回滚再升级测试。隔离 PostgreSQL 和跨五包定向竞态回归通过。
- 半小时 1080p 合成片仍按试压从 1200 kbps 升到 2500 kbps，三组评分约从 86.5 到 92.3。短片 AVC 5.2、HEVC、空间优化和必要兼容发布通过。软硬解输出有一字节差异，trace_headers 确认是首包未注册 SEI。internal/services/compression_decode_test.go 按编码包（排除 H.264 SEI）及未处理成片的解码帧和时间戳分别比对，连续两次通过。线上 FFmpeg 8.1.1 已支持最近时间戳同步。
- 管理端用隔离数据在 1440 与 390 像素宽度验证未恢复筛选、同片任务跳转、汇总及重试序号，页面无横向溢出。正在启用硬件与长片样本全量复跑，待静态检查、提交和部署核验。

## 2026-12-29 13:33 +0800 转码源文件预检、故障恢复与任务监控联调
- pkg/ffmpeg 按容器边界识别超出文件的 mdat 和无数据的 AVI，限制错误输出。internal/queue 区分明确的源损坏、成片校验和临时错误，失败落库成功才允许停止自动重试，进度写入失败后退避。隔离库用真实低分样本验证必要转换与发布。
- 0090 仅新增诊断字段与索引。internal/{repository,handlers,models} 与 admin-web/src/views 记录队列重试序号、故障分类、每片失败次数和未恢复汇总，兼容历史日志及试压结果。隔离 PostgreSQL 下全量 Go 测试、管理端 1217 项测试和构建已通过，待复核边界、竞态与部署。

## 2026-12-29 13:27 +0800 画质时基复现与必要转换选档
- pkg/ffmpeg/quality_test.go 复现无损换时基评分 66.69 和 66.89。完整文件保留共同寻址偏移，独立样片按各自首帧归零，libvmaf 使用最近时间戳。实测三组同画面均约 99.96，内容错帧和变速分别为 44.49、29.83。
- internal/services 跳过必要转换中无选档作用的末档试压，记录 direct_kbps 并保留各窗口成片复验。可选压缩、硬解回退、真实 HEVC 硬编通过。隔离库必要转换测试原用单档试压模拟低分，现直接复验达到 99 分，需改用真实低分样本。pkg/ffmpeg 与 internal/queue 已复现媒体数据截断、空 AVI、缺索引及日志无界。

## 2026-12-29 13:23 +0800 入库转码优化与部署计划
- 先用可控的时间戳差异复现画质评分偏低，按共同时间轴及最近时间戳配对，保留真实缺帧、变速和不合格画质的保护。仅跳过必要兼容转换中无法改变选档的末档试压，保留成片评分、原有码率、90 分门槛及并发。
- 对确定截断的 MP4、空 AVI 和可证实的源片损坏提前结束无效重试，保留原件与手动重试。限制错误记录体积，进度写入故障退避，记录真实队列重试序号和错误类别，任务监控按视频统计与筛选当前失败。
- 涉及 pkg/ffmpeg、internal/services、queue、repository、models、handlers、migrations、admin-web 和根文档。先补定向测试，在本地隔离 PostgreSQL、FFmpeg 与管理端回归，复核后推送并核验家用机和远端。旧片不批处理、不发起重转或修复，不纳入已有 docs/examples/。

## 2026-12-28 21:27 +0800 完成 LTX 等待上游补链及回归
- 隔离库启用 7 组测试连接后，go test -p 1 -count=1 ./... 全量复跑通过。handlers、repository、services 的 LTX 与云下载重试定向竞态测试、go vet ./...、go build ./... 通过。最终代码再次回放同版完整快照，四个场景的等待数与筛选数均为 662。管理端测试及构建通过，临时数据库、快照和页面测试服务已清理。
- 1ea1464 单独补齐旧测试表。本次功能提交仅含 0089 迁移、LTX 解析与工作流、接口及回归测试、管理端和根级 CONTEXT.md、plan.md。保留原有 docs/examples/。家用库仅只读核对，未实际提交 115 下载、推送或部署。

## 2026-12-28 21:26 +0800 完整快照、并发边界与后台交互复核
- 同步合并与查重共用设置行锁。手动选定的链接在认领前撤回时保留待确认。internal/handlers 增加 HTTP 统计、筛选与空数组断言。补充服务端迁移回退、原新增队列恢复及手选来源测试。
- 只读预检迁移条件匹配家用库 662 条新增失败记录。隔离库回放相同版本快照的 12141 行，首次导入、升级、回退重建及同版本同步均有 662 条等待，保留另两条真实链接错误，未创建下载任务。管理端 1215 项测试和生产构建通过，仍有既有大包提示。Chromium 模拟接口在 1366、1024、390 和 320 像素宽度验证筛选、详情、卡片与页面无横向溢出。
- 启用全部隔离测试库变量后，TestCloudDownloadRetryAndReopen 遇到旧临时表缺少 0088 的 guard_transfer 列。仅补齐 internal/repository/cloud_download_repository_test.go 的测试表，原有 LTX 禁止通用重试断言与整项用例通过，正在复跑全量。

## 2026-12-28 21:21 +0800 接入等待状态与补链后查重
- 0089 增加 waiting_links 和旧占位摘要校验。internal/services 过滤空值，internal/repository 将空来源与无效来源分开，补链后重新查重，保留已有播放关联与任务。管理端接入概览统计、筛选、清单和详情说明。
- 隔离数据库下空值、重试拦截、切换来源、忽略恢复、补链后认领与已有任务保护通过。管理端两份定向测试 19 项通过。下一步验证迁移、真实快照回放和全量回归。

## 2026-12-28 21:19 +0800 空链接与管理端回归红灯
- internal/services/ltx_waiting_links_test.go 与 admin-web/src/components/LtxResource.spec.js 已复现空字段生成一条伪来源、等待状态筛选被拒绝、详情回落到待查重。旧占位按两位小数评分重算空链接摘要的只读验证命中 662 条，排除另外两条非空超长链接。隔离 PostgreSQL 16 基线迁移用例通过。

## 2026-12-28 21:18 +0800 LTX 等待上游补链方案
- 已对照部署机只读查询与同版上游快照。空 links 被旧解析器当作一条坏链接。新增独立等待状态，空值不生成下载来源，非空坏链接仍保留错误。迁移以原始行摘要确认旧占位，保护在途任务、真实失败、人工决定与既有名额。补链后重新查重，沿用原新增或历史队列的设置与额度。
- 涉及 migrations、internal/services、internal/repository、admin-web 的 LTX 页面及根级文档。先补空值、旧记录、补链恢复、管理端交互测试，再用仅监听本机 Unix 套接字的隔离 PostgreSQL、Go 和管理端回归验证。本次未要求部署，保留原有 docs/examples/。

## 2026-12-28 20:52 +0800 完成统一 115 账号保护及播放隔离复核
- 服务端 086a1ea、管理端 bd100d4。复核发现电视剧导入候选预览未标记播放，取消测试中的显式标记后复现了重复验证，改为在共用播放取片入口自动标记后通过。为较大的受控字幕读取单独预留限速时间。CONTEXT.md 记录 0088、播放隔离、额度与风险、受控下载续传和回退条件。
- Go 全量测试、go vet 和相对 2937bcd 的增量 lint 通过。隔离 PostgreSQL 16 的 handlers、repository 串行竞态测试和 services、cloud 竞态验证通过，最终改动后四包相关测试再次通过。管理端 100 个测试文件的 1214 项用例和生产构建通过，仍有既有大包提示。模拟云播放验证暂停、预算耗尽、账号风险叠加时仍可读片，浏览器标签和会话校验不跨账号复用。
- 仅使用隔离环境和模拟接口，未访问真实 115、未向 Telegram 发消息、未做实体 TV 验证，未推送或部署。已停止临时数据库和管理端测试服务。保留原有 docs/examples/。

## 2026-12-28 20:42 +0800 管理后台、事件通知与隔离测试
- 接入管理端保护中心、登录检查降频、LTX 生效提示和大批量本地下载确认。风险通知默认仅管理端，Telegram 需管理员另行开启并加密配置。服务端新增续传落盘、事件票据、会话缓存及播放隔离测试。
- 管理端首轮提示视图清单和圆角规范，修正后 1214 项通过。模拟 Chromium 1366、390、320 宽度下保存、暂停、解除风险通过。PostgreSQL 16 验证 12 路抢占、冷却、过期扣费、跨日、迁移回退重建。扩大并行测试后碰到 Gin 全局模式竞争、不同测试包并发创建扩展冲突，继续分包串行复核。

## 2026-12-28 20:32 +0800 共享额度、播放让行与下载路径
- 增加 0088、internal/cloudguard 及 server、worker 接入。已实现共用预算、租约、风险票据、播放独立并发、只读会话缓存、原文件分段限速和续传、转本地分片节流、取样与扫描让行、LTX 叠加限制。
- 首轮 PostgreSQL 测试发现自动历史和多并发用例未声明保护前提。明确旧场景的放行条件并补双重授权回归，隔离库 CloudGuard、TVSkip、CloudVideo、LTX 通过。下一步接入后台、确认与通知并复核任务恢复。

## 2026-12-28 20:25 +0800 保护策略与管理界面红灯
- internal/repository/cloud_guard_test.go、admin-web/src/views/cloudGuard.spec.js 补跨进程额度、播放让行、事件票据及字段边界测试。首次运行分别因 cloudguard 包和前端策略缺失失败，已启动仅监听独立 Unix 套接字的 PostgreSQL 16 验证环境。

## 2026-12-28 20:24 +0800 统一 115 账号保护中心方案
- 复核 server、worker、TV 既有播放心跳和后台各入口。计划共用 PostgreSQL 保护状态、并发租约、日流量和风险恢复凭据。正常播放独立通道，后台任务在播放、额度不足、风险或人工暂停时让行。复用原有 LTX 和取样设置，减少无效会话验证与重复轮询。
- 范围覆盖 migrations、internal、main.go、admin-web 与根级文档。先补策略和界面红灯用例，再验证并发、恢复、预算、播放隔离、迁移兼容、管理端测试构建及 Go 回归。保留未跟踪 docs/examples/，本次未要求发布。

## 2026-12-28 20:01 +0800 完成片头片尾分析保护及边界复核
- 服务端 186dc3e、管理端 0e52826、TV 222f090。补充账号与文件匹配、旧票据、崩溃预扣、删除后的结算、剩余预算不足、配置切换和异常文本识别用例。缩小窄屏弹窗间距，复核播放有效期内暂停新匹配，补充 CONTEXT.md 的限额、时间、错误处置和心跳约定。
- Go 全量测试、go vet、相对改动前版本的 golangci-lint 通过。全仓 lint 仍有既有未检查返回值及未使用函数等告警。隔离 PostgreSQL 16 运行取样、权限、观看进度和队列定向竞态测试通过，含迁移回退及重建。管理端 1208 项测试和生产构建通过，保留既有大包警告。Chromium 使用模拟接口在 1366、390、320 像素宽验证两处入口、保存、恢复默认值与解除暂停。TV 679 项 JVM 测试通过。
- 未请求真实 115，未做物理电视实测、构建 APK、推送或部署。仅提交上述功能涉及的 Go、迁移、管理端、TV 及根级 CONTEXT.md 和 plan.md，未纳入原有 docs/examples/。

## 2026-12-28 19:57 +0800 管理后台分析保护设置与首轮回归
- admin-web 的 TvSeriesManage、TvSkipDialog 共用 TvSkipGuard，全剧库可查看额度、取样和暂停原因，设置日流量、集数、带宽、间隔、播放暂停和优先本地。风险事件恢复需单独确认，配置保存不清零也不解锁。新增 API、校验和 Vitest 用例。
- 前端新测试先因缺少模块失败。首轮管理端 1208 项测试、构建、TV 679 项 JVM 测试、Go 全量、vet、增量 lint 通过。Chromium 模拟接口验证两处入口和保存恢复，320 像素宽底部按钮换行，待调整并补测边界。

## 2026-12-28 19:53 +0800 接入实际限速、风险处置与电视播放状态
- internal/cloud 识别 429、鉴权异常和明确的安全提示，按取样任务共享令牌桶。internal/services 与 main.go 支持已有受管下载的本地取样、跨日停止与播放让行。internal/handlers 增加管理员查询、保存、指定事件恢复和登录播放心跳。TV 复用前台播放器状态，版本更新至 0.1.184。
- 模拟分片、取消、HTTP 权限与隔离数据库中途播放、账号异常、12 分钟本地合成样片测试均通过。TV 用例先因缺少心跳实现失败，已接入并开始 JVM 回归。

## 2026-12-28 19:49 +0800 取样保护数据库与队列
- 新增 migrations/0087_tv_skip_guard 与 internal/repository/tv_skip_guard.go，调整 tv_skip_jobs.go 和生命周期用例，采用独立单行锁和运行票据，保留跨换源、重启预算及分集结束间隔。检查播放、今日余量、风控事件编号，取样超时随带宽调整。
- 新增用例起初因缺少保护接口编译失败。隔离 PostgreSQL 16 已通过 TestTVSkip 生命周期、并发、配额、跨日、旧事件确认和上下迁移测试，云端错误分类、限速、服务接入与界面待完成。

## 2026-12-28 19:47 +0800 计划为片头片尾分析增加全局保护
- 迁移 0087 增加独立的全局配置和北京时间日预算，统一约束各季的领取、带宽、间隔与人工解除风控。按尝试计数，领取时预扣、完成后按实际分片结算，异常退出保守保留预扣。下载目录中按账号和网盘文件核验已有文件，优先本地取样。暂停不清除旧结果。
- 修改 internal/cloud、repository、services、handlers、main.go、admin-web 电视剧管理页以及 android-tv-app。直连播放没有持续的服务端分片请求，TV 增加仅登录时的播放心跳并更新版本。用隔离 PostgreSQL、模拟上游、真实本地 FFmpeg、Go 测试、管理端测试与构建、TV 单测复核，不调用真实 115 或部署。

## 2026-12-28 18:01 +0800 完成转码硬件解码与回退验证
- 增加普通 SDR 成片丢失原有色彩标记时的回退，9 个服务层场景覆盖试压、正式成片与错误分支。更新 CONTEXT.md 的解码选择、矩阵与统计约定。提交范围限 pkg/ffmpeg 的 ffmpeg.go、rotation.go、decode.go、decode_test.go，internal/services 的 compression.go、compression_samples.go、compression_decode_test.go 和两份根级文档。
- go test ./... -count=1、go vet ./...、本机 TEST_VIDEO_HARDWARE=1 的长片试压和 4K 等级测试通过。最终 M4 复测 4 个约 3 秒片段，均未回退且与原流程文件逐字节一致。未测完整真实长片或其他 HDR 格式。未更改并发、部署或重启服务，未纳入已有 docs/examples/。

## 2026-12-28 18:00 +0800 试压与正式转码接入同一硬解回退
- internal/services/compression.go、compression_samples.go 让试压和正式转码共用解码选择，硬解或成片检查失败清理独立文件后同档软解一次，取消、存储错误及缺失编码器不触发解码重试。记录实际硬解与回退，累计重试耗时。补充测试覆盖静默少帧、失败清理和试压降级。
- 实机 FFprobe 的 JSON 会省略未知场序，调整 pkg/ffmpeg 探测及测试。首轮 Go 全量、8 项回退场景、本机真实硬件长片试压与 AVC 5.2 通过。临时测试程序在 M4 上对 4 条原片各截取约 3 秒，AVC、HEVC、1080p 和 4K 杜比视界 8.4 成片均命中硬解且与软解输出完全相同。待最终复核。

## 2026-12-28 17:57 +0800 限定硬解输入并验证参数
- pkg/ffmpeg 的探测增加场序、颜色范围和矩阵信息，复用 rotation.go 的矩阵解析。decode.go 对普通 8 位直连及杜比视界 8.4 回传分别构建参数。保留软件旋转、10 位滤镜输入和原编码选项。
- decode_test.go 先因缺少硬解选择方法失败，接入后参数、探测及旋转测试通过。internal/services/compression_decode_test.go 在接入前 8 个场景均只调用软解，待补试压和成片校验回退。

## 2026-12-28 17:55 +0800 计划启用入库转码硬件解码
- 依据家用 M4 实测，普通 H.264/HEVC 8 位 SDR 直连 VideoToolbox 编码器，已验证的杜比视界 8.4 HLG 10 位片源硬解后回到原有软件旋转和 SDR 映射。保留两路并发、码率、时基、音轨、长片评分和成片校验，跳过复用、特殊矩阵、缩放及未经验证的色彩路径。硬解或成片校验失败只回退一次，取消不重试。
- 范围为 pkg/ffmpeg、internal/services 压缩流程、定向测试及根级 CONTEXT.md 和 plan.md。先验证原流程缺少硬解，再测参数、试压与正式回退、真实 M4 片段和 Go 回归。只提交代码，不改线上配置，不部署。

## 2026-12-28 15:11 +0800 完成 TV 电视剧与合集播放侧栏方案 A
- TvPlaybackDrawer 根据可用播放区域缩放背景、文字与图片，单季不再展示无法切换的按钮，自动连播补充无障碍状态。TvPlaybackDrawerTest 将检查范围收窄到选集弹层，避免与原有片尾倒计时背景混淆。CONTEXT.md 记录原型选择、模糊范围及遥控约定。
- TV :tv-app:testDebugUnitTest 定向 144 项、全量 678 项通过，无跳过。验证覆盖焦点初值、跨季、缺集、图片来源、播放进度及原有长视频回归。未在模拟器或实体电视检查磨砂、遥控和真实图片加载，未构建或发布 APK。
- 提交限 TvPlaybackDrawer、TvSeriesPlayerScreen、TvCollectionPlayback、TvLongFormPlaybackChrome、TvLongFormPlayerScreen、TvAvCatalog、TvShellApp、TvPlaybackDrawerTest、tv-app/build.gradle.kts 及根级 CONTEXT.md、plan.md。保留原有 docs/examples/，HTML 留在原型分支。

## 2026-12-28 15:09 +0800 接入 TV 播放侧栏并核对原有选集调用
- TvPlaybackDrawerTest 在改动前验证两个入口尚未共享侧栏，1 项失败。新增 TvPlaybackDrawer.kt，TvSeriesPlayerScreen、TvCollectionPlayback 统一使用有限大小的右侧窗口。TvLongFormPlaybackChrome 复用行样式并支持跨季切换。TvShellApp、TvLongFormPlayerScreen 提供图片上下文，TvAvCatalog 复用原有鉴权和图片回退。TV 升至 0.1.183（183）。
- 首轮主代码编译通过，测试编译发现 TvSeriesPolicyTest 仍通过单参数调用 episodeOptions。图片地址改用可省略的服务地址与统一资源解析，保留旧接口，复测中。

## 2026-12-28 15:05 +0800 计划将选集与合集方案 A 接入 TV 长视频播放
- 依据原型分支 codex/tv-playlist-prototype 的 c7073b0，统一 TvSeriesPlayerScreen 与 TvCollectionPlayback 的右侧悬浮面板、缩略图、进度及当前播放信息。局限窗口模糊范围，旧设备回退蓝灰半透明渐变。保留换季、缺集、连播、跳过设置、分页、重试及顺序切换。短剧及其他功能面板不变。
- 相关文件为 TV 播放器、路由、封面、共享组件、测试、tv-app/build.gradle.kts、CONTEXT.md 与 plan.md。先运行定向回归，再跑 TV JVM 单测与差异检查。按模块约定不打包，保留原有 docs/examples/。

## 2026-12-28 10:10 +0800 完成论坛轻量化、后台调度实测和收尾
- 10:09 新帖任务由网关自然调度，从无监听冷启动，约 12.7 秒内完成 1 条新帖检查入库及通知，下载按钮绑定 Telegram 消息 ID，通知队列归零。专用浏览器采样峰值 367 MB，从计时器开始到监听消失约 60.3 秒，两项任务均已回到 scheduled。真实任务均未触发人工验证，该分支由模拟与回归测试覆盖。
- 提交范围为 integrations/hermes-sehuatang-cdp/ 本次启动项、补丁、安装器、测试与 README.md，以及 CONTEXT.md、plan.md。Node 24 项、Python 12 项、安装兼容检查、启动项语法与差异编码检查通过。保留原有未跟踪 docs/examples/。

## 2026-12-28 10:06 +0800 确认真实历史补漏、Telegram 发送与空闲退出
- 真实补漏登记 30 条，沿用单轮 8 条上限，余 22 条待处理。8 条均走 chrome-cdp-fetch，入库 10 个附件和 3 个 ED2K。按原页面路径只读回查全部 8 条，链接逐项一致。8 条通知均得到发送成功确认，3 条下载按钮消息另有消息 ID 绑定，未触发下载。专用浏览器从计时器启动到端口释放约 60.7 秒，日常 Chrome 保持运行。
- 在 light.js 和 light.test.mjs 补齐版块过滤会话异常时原始导航兜底及临时页清理验证，先复现失败后修复。24 项 Node、12 项 Python 测试通过，含旧版提醒、权限和并发保护。README.md 和 CONTEXT.md 记录安装、回滚与浏览器生命周期。已从初始备份重建并核对安装结果一致，等待新帖任务自然调度。

## 2026-12-28 10:02 +0800 安装轻量采集并校正后台焦点判断
- 临时副本验证安装两次、备份逐字节一致、旧安装器仍能识别。已备份并安装到本机 ~/.hermes/scripts 与 ~/Library/LaunchAgents，重载后无自启动。用本机独立配置冷启动读到 26 条主题，正文同源读取、WebP 预览图一次成功。
- 正常版块也有密码框且隐藏窗口会报告 hasFocus。light.js 改为核对 macOS 前台 PID、活动输入控件与实际验证提示，light.test.mjs 补前台保护。复测已能创建计时器，待确认真实退出和调度。

## 2026-12-28 10:00 +0800 完成轻量浏览器补丁与临时安装校验
- integrations/hermes-sehuatang-cdp/ 的 install-light.py 按原有脚本结构接入 light-watch.py、light.js 与 sehuatang_idle.py，兼容旧安装器检查。未识别帖子、缺资源、权限提示等均沿用原抓取；临时页获取预览图失败可退回旧路径。

## 2026-12-28 09:58 +0800 补充轻量采集与退出保护
- 在 integrations/hermes-sehuatang-cdp/ 增加 light.test.mjs 和 test_light.py，先确认缺少实现时失败。light.js、sehuatang_idle.py 与启动项开始接入同源正文请求、预览图临时页、空闲检查和禁用扩展。初步 4 项测试通过，待补齐脚本安装、兜底和实机验证。

## 2026-12-28 09:56 +0800 计划实施 Hermes 论坛专用 Chrome 按需运行与轻量抓取
- 仅改 integrations/hermes-sehuatang-cdp/、CONTEXT.md 和 plan.md。调整登录启动项为按需调用，禁用扩展，保留独立配置和本机监听。版块保留验证处理，正文优先同源读取，无法确认完整性时退回原流程。预览图复用首帖地址，保留图文推送与文字兜底。
- 拟在站点锁内登记本轮浏览器，空闲 60 秒后重新校验实例、锁及验证状态再退出。先做定向测试，再备份安装，实测新帖、补漏、入库、Telegram 回执及退出。保留已有 docs/examples/。

## 2026-12-28 09:13 +0800 完成 TV 文本字幕透明背景与回归验证
- 定向 TvLongFormMedia3PlayerTest、TvMedia3TrackSupportTest、TvSupIndexTest 共 22 项通过。TV 的 :tv-app:testDebugUnitTest 全量 674 项通过，无跳过。图片字幕验证使用生成的 SUP 样本，未在实机上检查画面，未打包或发布。
- 提交限 TvLongFormMedia3Player.kt、TvSubtitlePlayback.kt、TvLongFormMedia3PlayerTest.kt、tv-app/build.gradle.kts、CONTEXT.md 与 plan.md。原有 docs/examples/ 未纳入。

## 2026-12-28 09:11 +0800 切换 TV 长视频默认字幕样式
- TvLongFormMedia3PlayerTest 新增回归用例，修改前命中 CaptionStyleCompat.DEFAULT 黑底分支，定向运行 1 项失败。TvSubtitlePlayback.kt 定义白字透明底和黑描边，仅为文本描边添加轻微投影。TvLongFormMedia3Player.kt 保留系统字幕优先，tv-app/build.gradle.kts 升级至 0.1.182（182）。
- 正在验证播放器、轨道与 SUP 样本测试，待执行 TV 全量单测。

## 2026-12-28 09:09 +0800 计划去除 TV 长视频默认文本字幕黑底
- 调整 TvLongFormMedia3Player.kt 的默认字幕样式，使用透明底、略粗白字和黑色描边，核对 Media3 叠加轻微阴影的方式。保留系统无障碍样式、图片字幕和字号、位置、时间调节。
- 涉及 TV 播放器、对应测试、tv-app/build.gradle.kts、CONTEXT.md 和 plan.md。先做定向回归，再跑 TV 单测与差异检查。保留原有 docs/examples/，不打包或发布。

## 2026-12-28 02:08 +0800 完成电视剧跳过的换源防护、跨端回归与真实五集核对
- internal/handlers/tv_viewer.go、repository/tv_viewer.go 和 TV 串联分集修订号。详情与开播之间换绑会拒绝旧目标，旧客户端省略版本仍兼容。TV 刷新分集后再取视频详情，跨季或上集版本改变时仅提示回放。管理端、仓储和电视统一拒绝零秒开始的片尾以及终点距片末不超过两秒的非片尾。CONTEXT.md 记录接口、回滚、时间轴和取样约束。
- 《今天是太阳雨》第一季前五集正式取样清单均命中 1080P 混流，与实测 304 片范围完全一致，分片正文共 1,127,460,064 字节。家中 M4 取源和取片 207.85 秒，两轮缓存解码与指纹分别 132.08 和 131.99 秒。五集片头至 106.6 秒，片尾均到片末，第三集和第五集回放分别为 107.2 至 145.0、107.2 至 123.6 秒，仅提示。另在隔离 PostgreSQL 用相同缓存逐集输入，领取、更新、指纹复用、观众及管理端投影一致。两台机器临时样本、测试程序及测试库已清理，报告仅含时间与统计，放在仓库外。
- 隔离 PostgreSQL 16 下 go test -p 1 -parallel 1 ./... -count=1、五个相关包的定向竞态检测、go vet ./... 和 golangci-lint 增量检查通过。并发领取复测 12 轮，接口复测 3 轮，临时清单模糊测试 35,918 次未越界。指纹包语句覆盖 100%，真实样本枚举参考与通道共 150 种。管理端 1205 项测试及生产构建通过，保留既有大包提示，Chrome 使用模拟接口验证 320、390、768、1280 像素宽度。TV 0.1.181 的 673 项 JVM 测试通过，含真实时间轴逐 250 毫秒模拟。没有连接实机，未打包、发布或部署。
- 本次提交限服务端、迁移 0086、管理页、TV 及根级文档。格式、UTF-8 和暂存差异检查通过。保留原有未跟踪目录 docs/examples/。

## 2026-12-28 01:59 +0800 接入按季分析队列、音画比对、管理页与电视播放
- internal/cloud/tv_skip.go、internal/services/tv_skip*.go、main.go 新增串行取样。独立音轨优先默认音轨，否则读取最低档混流。首尾各五分钟，向外取完整分片，总量限制 512 MiB，限制超时、协议、主机和解码输出。internal/tvskip 以 200 毫秒为单位保存频谱和画面特征，回放排除片尾与片尾后的预告，低置信度仅提示。
- 管理端新增按季启停、重试、累计用量与校正面板。管理端 98 个文件 1205 项测试、生产构建和四种宽度的本地模拟接口验证通过。TV 增加按账号和类别设置、保留每季首集片头、5 秒撤销及可取消连播。首轮 JVM 669 项通过，未连接实体电视。
- 独立复核推动 0086、repository 与 handlers 调整。改为取最多四份相近参考，避免第一、末集参考数不足。按分区约束播放查询与匹配保存，领取锁住绑定行，定期复查租约，分集版本随详情下发，开播支持可选校验。实测五集缓存复跑得到两个仅提示的回放和十段强证据首尾。正在复测新增并发、独立音轨和跨端一致性。

## 2026-12-28 01:53 +0800 加入分集指纹存储、人工校正与播放读取
- migrations/0086_tv_skip、internal/repository/tv_skip*.go 和 tv_viewer.go 建立按季领取与按绑定失效的摘要。相邻分集只比较同季有效来源，每侧至多两份，缺号不匹配回放。换绑删除旧样本、旧票据失效。仅向可播放分集返回有效时间段。
- internal/handlers/router.go、tv_series.go 接入管理员查询、启停、失败重试、人工覆盖和恢复。自动结果与人工覆盖分开，空数组可关掉单集，手动修正检查分集版本和时间边界。隔离 PostgreSQL 16 的 TestTVSkip、TestTVViewerProgress 与 TestSeriesHTTP 已通过，含迁移往返、权限、旧版本及租约过期，初测五集共 304 片、1,127,460,064 字节。下一步接入云端取样、解码和客户端回归。

## 2026-12-28 01:44 +0800 计划验证并实现电视剧智能跳过
- 先在仓库外对《今天是太阳雨》连续五集首尾各五分钟做音画指纹实测。用户随后确认继续到功能完成。现有 115 分集绑定支持换源、分集编号可编辑，详情与进度独立，直接按视频或集号复用分析结果会误跳。依赖实际绑定，复用同季指纹，上一集必须连续。
- 开发涉及 internal/tvskip、cloud、services、repository、handlers、main.go、迁移、admin-web、android-tv-app、CONTEXT.md 和 plan.md。后台按季启用，控制 115 读取量，串行取样，旧库不自动整库回扫。管理端显示用量和可修正的标记，TV 兼容旧接口，尊重显式续看、手动定位和自动连播取消。
- 验证包括真实五集对照、算法边界、隔离数据库迁移与并发换绑、接口鉴权、管理端交互与构建、TV 遥控与进度单测、Go 回归和独立复核。不发布 APK、不部署。原有 docs/examples/ 不纳入。

## 2026-12-28 00:04 +0800 完成 115 网盘搜索批选与本地短视频入库验证
- 在隔离 PostgreSQL 16 配置网盘与入库批测试库，`go test -p 1 ./... -count=1`、`go vet ./...` 和 handlers、repository、services、cloud 四包定向 `-race` 通过。管理端 `npm test` 通过 97 个文件共 1181 项，`npm run build` 通过，保留已有大包提示。
- Chrome 模拟 115 接口验证两个入口的搜索、跨目录和翻页批选、返回编辑、部分失败及进度跳转，兼测原电影云端入库。未登录真实 115、未操作线上数据、未部署。
- 提交仅含 admin-web/src 相关页面和测试、internal 下网盘与入库逻辑和测试、迁移 0085、CONTEXT.md、plan.md。差异、Go 格式与中文编码检查通过，原有未跟踪的 docs/examples/ 保持不动。

## 2026-12-28 00:03 +0800 复核重复选择、原始文件名和网盘回收边界
- internal/handlers/drive_ingest_test.go 在隔离 PostgreSQL 验证搜索令牌、身份隔离、部分失败、重复提交和重试保留原预设。用 FFmpeg 生成测试视频，实际探测并保存短视频，核对标签、合集及一次转码投递。测试发现原名带上暂存编号，internal/services/cloud_download_import_service.go 已改用所选文件原名。
- 新增回收用例复现父目录缺失时旧逻辑查询离线任务，internal/services/cloud_file_deletion_service.go 和相应测试已改为拒绝。管理端调整窄屏选择栏和任务页入口，桌面与手机宽度的两个入口及原电影云端入库均在模拟接口下通过。CONTEXT.md 记录接口、任务身份及回滚约束。
- 初次并行运行临时库测试时多个包同时创建 pgcrypto 出现冲突，改为按包串行执行。四个相关包的定向竞态检测已通过，待完整回归结束及暂存检查。

## 2026-12-27 23:55 +0800 接入管理端搜索选片与短视频本地入库
- admin-web/src/components/CloudPicker.vue 与 cloudPicker.helpers.js 在视频管理提供短视频本地入库、当前页批选和跨搜索结果保留。CloudIngestBatchDialog.vue 复用原预设及标题清洗，提交时仅携带文件令牌与标题。api/admin.js、VideoList.vue、CloudDownloadList.vue 增加专用接口、任务页直达入口与批次筛选，部分失败逐项展示。
- CloudDownloadImportDialog.vue、cloudDownloadImport、cloudDramaImport 辅助函数和 Go 导入服务限制本入口的重试类型。管理端定向 7 组 141 项及生产构建通过。模拟接口下 Chrome 在桌面和 390 像素宽度从两个入口各选 5 项，检验翻页、跨目录、搜索、全选、返回、统一标题或文件名、部分失败及跳转。窄屏头部和选择栏尚需优化。

## 2026-12-27 23:51 +0800 打通网盘短视频入库批与本地下载任务
- internal/handlers、models、services、cloud 增加管理员 POST /admin/cloud-drive/short-ingest-batches。服务端仅用当前管理员短期令牌解析单文件，复用 ED2K 的短视频预设校验。后台用原账号、文件编号、提取码与可用的 SHA-1 复核，下载到按任务编号区分的暂存文件，完成后复用自动导入。禁止按外链强制重提。
- migrations/0085_drive_short_ingest 与 internal/repository 为文件选择增加 drive 协议和内容摘要，复用任务唯一索引、文件锁及两个入口的回收保护。已有记录时禁止向下迁移丢失文件身份。
- 新增仓储用例起初因未实现 CreateDriveTask 编译失败。隔离 PostgreSQL 现已通过迁移往返、重复与跨账号、关联和回收保护测试。Go 定向下载、恢复、预设、归档与原有网盘操作通过，待接口和管理端联调。

## 2026-12-27 23:47 +0800 补齐网盘批选和本地下载回归用例
- internal/services/drive_ingest_test.go 首次、重试、恢复、换号与文件变更 5 项在原实现均进入 115 离线流程。admin-web/src/components/cloudPicker.spec.js 的 2 项新增测试因缺少本页批选和短视频参数构造而失败，原 8 项通过。
- 本机另启隔离 PostgreSQL 16。2026-12-27 尝试核对 115 开放平台[文件列表](https://www.yuque.com/115yun/open/kz9ft9a7s57ep868)、[文件搜索](https://www.yuque.com/115yun/open/ft2yelxzopusus38)和[文件详情](https://www.yuque.com/115yun/open/rl8zrhe2nag21dfw)，语雀未能访问。本功能沿用现有 115 浏览器登录会话、网盘选择和本地下载接口，不新增开放平台请求或凭证。

## 2026-12-27 23:43 +0800 计划支持从 115 网盘搜索并批量导入本地短视频
- 在视频管理的 115 选择器保留按文件名搜索、跨目录和翻页勾选、预览与关联保护，增加本页批选和短视频本地入库。复用 ED2K 批量入库表单、每批 50 条上限、下载列表与自动导入，保持电影、AV 云端关联和电视剧选片原流程。
- 服务端按管理员短期令牌解析单视频，保存账号与文件身份，队列直接拉取本地文件。正常处理、重试及任务恢复都跳过 115 离线任务和配额检查，原件留在网盘。涉及 admin-web、internal/cloud、handlers、models、services、repository、migrations、CONTEXT.md 和 plan.md。
- 待验证选择有效性、搜索与批选、同名与重复、重试、实际迁移和入库，执行 Go 定向与全量、管理端测试和构建、浏览器模拟及差异检查。

## 2026-12-27 22:34 +0800 完成 TV 0.1.180 选集联动和电影末行修复
- 提交仅包含 android-tv-app/tv-app 的 build.gradle.kts、TvSeriesCatalog.kt、TvCatalogScreen.kt、TvPosterWallScreen.kt、TvSeriesPolicyTest.kt、TvPosterWallFocusLayoutSpecTest.kt 及根级 CONTEXT.md、plan.md。未纳入已有 docs/examples/。
- 复核 tv-app:testDebugUnitTest 的 130 组 656 项全部通过，无跳过。差异和新增中文编码检查通过。0.1.179 真机已复现两个问题，返回全部电影后手动滚到底，末行海报底部位于 952 像素。依 TV 模块约定未生成或安装 APK，0.1.180 尚未实机复测。

## 2026-12-27 22:32 +0800 TV 0.1.180 统一选集结果并调整电影海报墙滚动
- TvSeriesCatalog.kt 在详情内容中读取当前分集，卡片获得焦点即写入分集编号。边框、文字、状态、播放与简介使用同一结果。切集按编号重算介绍位置，仅进入页面或切季时定位分集行。TvCatalogScreen.kt 的焦点滚动计算支持不同首尾边距，TvPosterWallScreen.kt 按网格上方 26 dp、下方 56 dp 设置，保留六列及 1.08 倍聚焦。
- 版本文件升至 0.1.180。八组定向 56 项通过，覆盖首末行、空简介、同长度文案、选集、合集与返回定位。真机尺寸下第七张未缩放时的纵向偏移需再修正 128 像素。待全量回归及差异检查。

## 2026-12-27 22:30 +0800 锁定两处 TV 回归检查
- TvSeriesPolicyTest.kt 与 TvPosterWallFocusLayoutSpecTest.kt 新增分集状态绑定、等长和空简介、首尾滚动边距检查。定向 44 项中只有两项新界面检查失败，按编号选择分集与读取文案本身正确。下一步把选中集的读取放在详情内容内，合并卡片高亮与正文的状态，并将焦点滚动余量应用到电影网格。

## 2026-12-27 22:29 +0800 确认分集焦点与正文错位、电影末行无滚动余量
- 0.1.179 上连续横移至第二、三、四、五、七集，焦点边框已移动，但状态文案、选集高亮和 149 字正文停在第一集。向上离开选集行后才更新为第七集及其 199 字正文。核对服务端 ViewerDetail 已按分集返回描述。
- 全部电影第七张聚焦时片名纵向可见范围为 1059 至 1080 像素，再按向下不动。上移再下移和第九张也复现。计划在 TvSeriesCatalog.kt 让卡片、集号与正文直接观察同一分集状态，在 TvCatalogScreen.kt 和 TvPosterWallScreen.kt 复用带上下余量的焦点滚动计算，验证 1.08 倍放大及阴影。

## 2026-12-27 22:26 +0800 核对 TV 0.1.179 分集切换与电影末行显示
- 在已更新的电视上比较每次切集后的焦点、当前集号和分集正文，追踪详情页选中状态、阅读位置与接口数据。电影页实测九部影片排成六列，末行放大后的片名被底边裁切。计划在海报墙局部为焦点滚动保留上下安全空间，核对首行、末行、返回定位和分页。
- 影响范围为 android-tv-app/tv-app 的 TvSeriesCatalog.kt、TvPosterWallScreen.kt、相关策略与测试、版本号及根级 CONTEXT.md、plan.md。先做真机复现与失败用例，再跑 TV 定向、全量测试。按模块约定不生成安装包。

## 2026-12-27 21:51 +0800 完成 TV 0.1.179 横排边距、电视剧顶图和分集阅读修复
- 提交仅包含 android-tv-app/tv-app 的 build.gradle.kts、TvCatalogScreen.kt、TvSeriesCatalog.kt、TvSeriesPolicy.kt、TvCatalogFocusLayoutSpecTest.kt、TvSeriesPolicyTest.kt 及根级 CONTEXT.md、plan.md。保留原有 docs/examples/。
- 分集获焦自动显示底部介绍。长文可用上下键继续阅读，快速向下先补齐页面位置再滚动正文。读到开头后向上回选季，换集重置阅读位置。真机 0.1.178 复核触控可将页面再向上移动 120 像素，旧版正文仍限三行，检查结束时停在详情页第一集。
- 定向 9 组 58 项通过。执行 ./gradlew :tv-app:testDebugUnitTest，130 组 652 项全部通过。差异与新增中文编码检查通过。按 TV 工程约定未生成或安装 APK，新版视觉与焦点行为尚未在真机上复验。

## 2026-12-27 21:49 +0800 复现分集介绍三行限制并确定遥控阅读方式
- TvSeriesPolicyTest.kt 新增介绍展示与方向键回归检查，定向 12 项中仅新用例因三行限制失败。TvSeriesCatalog.kt 计划将分集卡片和常规介绍一起滚入屏幕，更长的介绍在卡片下独立滚动。TvSeriesPolicy.kt 支持按行距和阅读区高度限制步长，向上读到开头后交回原有选季导航。

## 2026-12-27 21:48 +0800 复核顶栏回位并排查 TV 电视剧分集介绍截断
- TvCatalogScreen.kt 显式清零固定顶栏或顶栏获焦时的偏移。TvSeriesCatalog.kt 仅对待恢复的栏目定位海报。复跑 54 项定向与 650 项全量 TV 单测通过。
- 真机既有详情页分集卡片获焦后，213 字介绍从纵坐标 1024 开始，只露出 56 像素，连续向下仍无滚动。TvSeriesCatalog.kt 对分集正文另有限制三行。计划让选集自动显示介绍，长文支持上下阅读并保留左右选集与确认播放，切集重置阅读位置。范围包括电视剧详情、滚动策略及测试、根级说明，待定向与全量复验。

## 2026-12-27 21:43 +0800 接入电视剧顶部背景和首页横排的焦点留白
- TvCatalogScreen.kt 让首页和电视剧分别用自己的列表位置控制同一顶栏。TvSeriesCatalog.kt 将推荐背景向上延伸 64 dp，正文保留原位置，推荐区与顶栏重新获焦时回到顶部，详情返回仍按保存的栏目和剧集恢复。首页横排与设置面板复用带边距的局部焦点滚动策略。
- TvCatalogFocusLayoutSpecTest.kt 的首页横排与推荐图检查在改动前失败。改动后含 1920 像素宽、七张海报首尾往返，以及首页两端边距修正的八组定向测试共 54 项通过。待全量测试和差异复核。

## 2026-12-27 21:40 +0800 固定电视剧横排边距并核对首页与顶部导航
- TvSeriesCatalog.kt 已将 44 dp 留白移到滚动区外，标题和卡宽共用边距，保留 14 dp 卡片间隔。TV 版本升至 0.1.179。TvCatalogFocusLayoutSpecTest、TvSeriesPolicyTest、TvBringIntoViewSpecTest、TvHomeNavigationTest 合计 34 项通过。
- 补充实测首页「最近更新」首张未聚焦时左缘由 96 变成 85 像素，标题仍在 96。TvCatalogScreen.kt 内首页横排计划复用设置页为焦点放大预留的滚动距离，保留既有页面宽度和缩放。
- 电视剧推荐背景从顶栏下方 128 像素处起画。按用户补充问题，让背景延伸至导航栏下，保留正文与按钮安全区，并验证浏览、返回顶部和详情返回时的焦点行为。涉及 TvCatalogScreen.kt、TvSeriesCatalog.kt、焦点滚动和布局测试，待定向与全量复验。

## 2026-12-27 21:35 +0800 确认 TV 电视剧两侧边距随列表滚动丢失
- 在 1920×1080、密度 320 的旧版 TV 上，方向键实测「最近更新」和「最近入库」第七张右缘均到 1920，左移回首张后左缘均为 0，标题仍从 88 开始。「继续追剧」「我的收藏」复用同一行实现。电影和短剧目录采用纵向网格。
- TvCatalogFocusLayoutSpecTest.kt 新增双侧固定留白检查，定向执行 5 项中仅新增用例失败。TvSeriesCatalog.kt 将以同一 44 dp 页边距约束两端、标题与卡宽，不接管方向键或修改全局焦点策略。

## 2026-12-27 21:32 +0800 排查 TV 电视剧「最近更新」回到首张后丢失左边距
- 在 0.1.178 真机上核对方向键焦点与首尾卡片边界。计划将 TvSeriesCatalog.kt 中电视剧列表的横向页边距固定在滚动区域外，保持现有列数、海报间距、焦点恢复及其他页面行为。
- 范围为 android-tv-app/tv-app 的电视剧目录、布局回归测试、版本文件及根级 CONTEXT.md、plan.md。先复现再跑定向与全量 TV 单测，按 TV 模块约定跳过安装包构建和发布。

## 2026-12-27 20:29 +0800 完成 LTX 候补刮削与横竖海报回归
- 提交仅包含 internal/services 的 LTX 刮削、海报、翻译、站点解析及测试，internal/repository/ltx_translation.go 的注释，admin-web/src 的 LTX 提示及测试说明，以及根级 CONTEXT.md 与本任务的 plan.md 记录。保留原有 docs/examples/。
- 本机隔离 PostgreSQL 执行 go test -p 1 -count=1 -json ./...，20 个有测试的包通过，含子测试 1965 项通过，17 项真实站点、硬件或外部样本测试跳过。定向测试加 -race 通过，ltx_scrape.go 语句覆盖率约 90%。go vet ./...、go build ./...、golangci-lint 增量检查、管理端全量测试及生产构建通过。
- 外站和翻译响应使用模拟数据，未对真实影片批量补刮，未推送或部署。

## 2026-12-27 20:29 +0800 补齐跨站发行校验与存量横图处理
- internal/services/ltx_scrape.go 和测试覆盖候补站日期冲突、字段锁定、手填来源及自选站点。模拟网页走 JavDB 和 Jav321 实际解析器，验证前者按原号补标题，后者可从独立的 thumb_url 取得横版封套。保留旧主图，从本地横图补齐缺少的正面，主站限流也可完成。重新补刮按采用译文的原文判缺，防止误替换简短中文简介。
- CONTEXT.md 记录队列兼容、字段来源、候补顺序及图片配对规则。管理端 15 项 LTX 定向测试、全量 97 个文件 1178 项测试和生产构建通过，保留既有大分块提示。Go 定向竞态检测、构建、静态检查和增量检查通过，正用回环 PostgreSQL 复跑完整集成测试。

## 2026-12-27 20:21 +0800 接通 LTX 逐站补刮、翻译和海报配对
- internal/services/ltx_scrape.go 独立执行原任务，按启用列表取候补站。主站无匹配、被限流、缺密钥或图片失效均可继续，遇到歧义停止。横图与正面共用单次解码并按修订保存，补刮复用本地主图。翻译与重新聚合认可三站原文。
- 调整 internal/services 的站点解析、资料聚合和测试，internal/repository/ltx_translation.go 说明保留的任务标识。admin-web/src 的 LTX 详情与设置说明补刮顺序和翻译范围。
- 隔离数据库下发布、译文、歧义核对、回环播放、图片配对和候补测试通过。另用真实解析器与模拟 GraphQL 响应复现空标题时丢弃整条资料，修正为仅 LTX 可保留其余有效字段，复验通过。待补充冲突、保护字段及全量回归。

## 2026-12-27 20:19 +0800 完成后台体验核查与隔离回归
- 提交范围为 admin-web/src、internal/handlers、internal/models、internal/repository 及 internal/queue、internal/forumdownload 的测试和根级 CONTEXT.md、plan.md。仅纳入本次后台核查记录，保留同时进行的 LTX 开发与原有 docs/examples/。
- 独立代码副本以本机临时 PostgreSQL 执行 go test -p 1 -count=1 ./...，20 个有测试的包通过，含子测试 1953 项通过、18 项跳过。另补跑批量旋转 PostgreSQL 与 FFmpeg 用例通过。其余为真实服务、硬件或外部样本用例。go build ./...、go vet ./...、变更增量检查、定向竞态检测通过。共享工作区曾因并行修改缺少 LTX 符号，增量检查复跑通过。
- 管理端 npm test 通过 97 个文件 1178 项，npm run build 通过并提示部分分块超过 500 kB。拦截请求的本地浏览器复测确认焦点与取消、统计与分页、仪表盘跳转和重置后刷新、同片定位、失败重试、重复提交保护和草稿提醒，覆盖 1440、1280、960 和 390 像素宽度。
- 未部署、未推送、未恢复 Telegram。未访问现场或操作业务数据，真实上游 502 原因、完整上传与刮削入库播放链路、设备、生产权限和备份恢复、负载与硬件转码效果仍未验证。

## 2026-12-27 20:16 +0800 补齐同片恢复验证和危险操作保护
- internal/handlers/cloud_segment_test.go 在本地协议桩模拟上游 503，验证当前请求 502，恢复后同片同分片返回 200，隔离库只保留对应的脱敏分片错误。admin_task_retry_test.go 将接口投递载荷交给真实 FFmpeg 工作进程，验证新作业成功、视频就绪且历史失败仍在。
- internal/handlers、internal/repository 在文件处理前按扫描版本锁定记录。核对孤儿清单重复提交、任务重试取消与失败回退、8 个管理路由的权限拒绝以及临时库随机密码样本的存储与读取范围。定向竞态检测通过。
- admin-web/src 缩短窄屏指标区，分页空间不足时换行，视频列表重置清除库存链接中的类型，刮削提示无效视频 ID，图片空态说明重置只查看启用项。补跑的 internal/forumdownload 用例只加载了旧版任务表，改用全部本地迁移复验，不启动 Telegram。

## 2026-12-27 20:16 +0800 复现 LTX 缺项、图片失效及主站不可用时停止刮削
- 在 internal/services/ltx_scrape_test.go 新增隔离数据库测试，使用模拟站点和本地生成的 JPEG，检查原号、来源、按需停止、翻译、横竖配对、重复补刮和并发编辑清理。
- 改动前原有发布翻译与歧义核对测试通过。新增测试确认无匹配、限流、缺密钥、停用主站或坏图时都未查询候补站。保存冲突清理单图的基线通过，待改为两图后复验。

## 2026-12-27 20:13 +0800 计划为 LTX 自动关联和补刮增加候补站与横竖海报
- 现有 LTX 独立任务强制单站，发布后只缓存一张原图，译文也限定来源。沿用原任务、绑定复核和站点快照，按 JAVStash、JavDB、Jav321 串行补齐缺失的标题、独立简介、演员和海报。仅访问启用站点，保留精确匹配、冲突核对与人工字段保护。
- 在 internal/services 复用封套正面裁剪和配对保存，处理补刮与保存冲突。同步调整翻译来源、admin-web 的 LTX 提示及 CONTEXT.md。保持普通 AV 任务与下载流程不变。
- 待用临时 PostgreSQL、模拟站点和测试图验证顺序、字段来源、异常回退、裁剪、翻译与幂等，执行 Go 和管理端回归。保留工作区其他管理端改动。

## 2026-12-27 20:08 +0800 核对统计范围并验证管理端交互
- admin-web/src 的仪表盘按实际数据源改为今日新增、后台队列，库存卡可跳转。通用刮削要求明确选择或手动填写，短剧保留未保存的草稿，任务与图片补齐加载、范围和更新时间。
- 管理端全量 97 个文件 1178 项通过，生产构建通过并保留大分块提示。用本地产物和拦截请求覆盖取消焦点、历史错误与任务互跳、模拟重试、刮削防重、分页空态及 1440、1280、960、390 像素宽度。
- Go 全量首次运行暴露 internal/repository/cloud_download_repository_test.go 的两处临时表缺少既有来源列，补齐并增加 LTX 来源隔离断言后定向通过。多个包共用隔离数据库时创建扩展冲突，改为按包串行复验。

## 2026-12-27 19:58 +0800 接通同片排障和高风险操作预览
- internal/handlers、internal/repository、internal/models 提供按视频读任务、最新失败作业重试、临时文件预览及孤儿文件版本校验。保留入队失败回退，密码库列表与单项密码响应增加禁止缓存标头。
- admin-web/src 已接入播放与任务分组和互跳、统计占位与时间、弃用入口移除及清理确认。危险操作将显式区分取消和执行，批量预览列出数量和样例。
- 隔离 PostgreSQL 的重试与临时目录预览测试通过。首次定向竞态检测发现并行测试写入 Gin 全局模式，去掉孤儿文件测试中的重复设置后，handlers、repository 和 queue 定向 -race 通过。待继续核对 UI 流程和全量回归。

## 2026-12-27 19:52 +0800 核对管理端契约并建立隔离回归样本
- 临时 PostgreSQL 仅监听本机。现有 TestCloudSegmentFailure、TestCloudQualityFailure、TestPlaybackErrors、TestTranscodeMissingPackets 和 TestTranscodePublish 均通过，覆盖模拟 502、日志字段、损坏样本及替换源文件后转码恢复。没有读取现场日志。
- 在 internal/handlers 和 admin-web/src/views 新增重试、清理预览、错误分类和范围测试。实现前 Go 缺少两个接口及可重试标记，Vitest 缺少任务分类模块，符合预期。图片列表默认只取启用项，即使没有手动筛选也不能标作全库。

## 2026-12-27 19:49 +0800 计划核查并优化家用后台桌面体验
- 核对 admin-web 和 Go 接口。任务的重试列是次数，刷新失败的重试只重新读列表。任务和图片已有本页标签但首屏会显示零，刮削候选详情方向提示错误，导航已有命令搜索。历史播放 502 和失败任务不能证明当前故障。
- 在 internal/handlers、internal/repository、internal/models 和 admin-web/src 补齐错误分组与同片定位、受保护的重试、清理预览和危险确认。统一统计加载态、刮削步骤与导航，处理高频列表的可读性和未保存提醒。移除 Telegram 的常用入口，不恢复服务。更新 CONTEXT.md。
- 待用隔离测试样本验证失败、恢复和取消路径，执行 Go 定向测试与静态检查、管理端 Vitest、构建和本地浏览器检查。不连接家用服务，不部署，不操作真实数据或生产配置。

## 2026-12-27 19:36 +0800 核实 Hermes 定时任务自动拉起论坛浏览器
- 已补充 integrations/hermes-sehuatang-cdp/README.md 和 CONTEXT.md。用临时本机监听验证 extract 与 download-image 遇到其他进程均停止且未建立连接。19 项 Node 与 6 项 Python 测试、语法和安装兼容检查通过，备份重放结果与本机脚本一致。
- 专用 Chrome 完全退出后未手动触发任务。19:35:31 网关按原计划运行新帖监控，同秒自动打开独立配置，仅监听 127.0.0.1:9222。19:35:38 读到 26 条主题，19:36:26 成功完成，3 条通知均已出队。历史补漏使用同一入口，未额外执行整轮推送。
- 仅提交按需启动相关脚本、测试、集成说明和根级记录，保留已有 docs/examples/。

## 2026-12-27 19:31 +0800 安装按需启动补丁并验证两种关闭方式
- integrations/hermes-sehuatang-cdp 下新增 forum-tabs.js、forum-tabs.test.mjs 和 install-browser.py，已原子更新本机 helper，原版备份后缀为 .before-browser-20261227193012327861。保留原登录启动项及 Python 站点锁。
- 6 项新测试通过。真实脚本在无进程时触发启动项并读取 26 条主题。关闭专用 Chrome 最后一个页面后，确认进程仍在且页面数为 0，脚本复用同一 PID 补开一个页面，再次解析 26 条主题。待验证网关定时触发和回归结果。

## 2026-12-27 19:28 +0800 计划在 Hermes 论坛任务执行时恢复误关的浏览器
- 现场专用 Chrome 已退出，原 helper 的 extract 直接返回 cdp chrome is not running。新帖监控和历史补漏持同一站点锁，复用 Node 的页面读取和预览图下载入口。
- 在 integrations/hermes-sehuatang-cdp 增加按需恢复补丁、可回滚安装器和定向测试。端口空闲时调用既有登录启动项，核对本机监听和独立配置后再抓取；仅关闭窗口时补开一个页面。保持 status 只读和原定时周期，更新 README.md 与 CONTEXT.md。
- 待验证冷启动、缺页恢复、重复使用、端口冲突、等待超时、安装幂等与真实定时采集结果。

## 2026-12-27 19:23 +0800 完成论坛任务恢复与登录启动验证
- 新帖监控 19:19 重试成功，历史补漏 19:21 由网关完成，第 490 页本批处理 8 条，剩余 22 条。两个任务均为 ok，保持 15 分钟和 30 分钟周期，未清空队列或重置游标。
- 在采集锁内退出本次打开的专用 Chrome 后重新加载启动项，自动拉起原配置且仅监听 127.0.0.1:9222，重复启动后进程和页面数量不变。用已安装的监控只读解析到 26 条主题。本次通过重新加载模拟登录，未重启 Mac。
- 补充 CONTEXT.md 排查说明，仓库与本机 plist 一致。6 项 Python、13 项 Node 测试、配置语法和差异检查通过。提交范围仅含该启动项、集成说明、CONTEXT.md 与 plan.md。

## 2026-12-27 19:21 +0800 安装用户级论坛 Chrome 启动项
- 新增 integrations/hermes-sehuatang-cdp/ai.hermes.forum-chrome.plist 和 README.md 安装、核查及回滚说明。本机 ~/Library/LaunchAgents 已加载该配置，独立目录缺失及其他配置占用端口时拒绝启动。
- plist 和 shell 语法通过，原进程运行时加载退出码为 0 且 PID 未变。新帖重跑成功，已观察到通知队列从 3 条归零；网关执行的历史补漏已处理 8 条，待核实退出状态和冷启动。

## 2026-12-27 19:19 +0800 计划恢复 Hermes 论坛任务并补齐登录启动项
- 现场确认网关和两个定时任务都已启动，登录后缺少论坛独立 Chrome。后台打开原配置后已读取 26 条主题，首次提交遇到 macOS 本地网络授权提示，正在复核入库和补漏。
- 按用户选择，在 integrations/hermes-sehuatang-cdp 增加仅图形登录时运行的用户级启动项及安装、回滚说明，沿用独立目录和本机 9222 端口。保持网关、日常 Chrome 和定时周期不变，结论写入 CONTEXT.md。
- 待验证配置语法、后台冷启动、重复加载、回环监听与真实任务结果。只提交此次配置和文档。

## 2026-12-27 18:25 +0800 完成媒体损坏分类与队列回归
- 仅提交 pkg/ffmpeg 中的 ffmpeg.go、check.go、timeline.go 和 check_test.go，internal/services/compression.go、internal/queue 中的 tasks.go 和测试、CONTEXT.md、plan.md，未纳入 docs/examples/。
- 真实原件隔离复验识别 19270 帧头损坏、18479 视频数据块长度异常和 40091 缺少 moov。隔离 PostgreSQL 全量 go test ./... -count=1、go vet ./...、定向竞态、格式与差异检查通过。

## 2026-12-27 18:25 +0800 区分损坏证据与探测故障并复验实际原件
- pkg/ffmpeg 仅认可明确的数据块长度、帧头与 moov 错误。internal/services 区分错误来自原件或成片，internal/queue 在重复确认无有效媒体参数、抽查无帧时使用相同的提前结束规则。
- 初次样片验证中 19270 先输出切片异常再报告坏帧头，多行诊断测试按预期失败。timeline.go 现遇到异常后最多读取 16 条记录辅助定位，异常时间轴始终不能放行。待复跑定向、全量及部署机隔离验证。

## 2026-12-27 18:23 +0800 复现损坏原件与执行故障提示相同
- pkg/ffmpeg/check_test.go 模拟命令返回成功但出现帧头和数据块损坏、缺少 moov 索引、权限和读写失败。TestProbeMediaFailureClassification 中 3 种明确的媒体错误未能正确分类。
- 仅按解码器明确诊断分类，待验证源与成片区分、失败状态、隐私路径和自动重试。

## 2026-12-27 18:22 +0800 计划识别复核时明确报告的媒体损坏
- 部署后重试发现，部分原件存在视频数据块或帧头损坏、缺失 moov、无有效正片时长等情况。通用的探测失败信息不能区分这些确定性错误与进程故障，导致重复执行。
- 拟在 pkg/ffmpeg、internal/services 和 internal/queue 复用无效媒体与校验失败分类，标明出错侧并保留临时故障重试。待用脱敏诊断和真实样片验证，队列空闲后部署。

## 2026-12-27 18:14 +0800 完成转码帧率复核与重复失败处理
- 仅提交 internal/queue 的 tasks.go 和测试、internal/services 的 compression.go 和测试、pkg/ffmpeg 的 check.go、check_test.go、timeline.go、CONTEXT.md 和 plan.md，保留原有 docs/examples/。
- 隔离 PostgreSQL 下 go test ./... -count=1、go vet ./...、转码与队列定向竞态、格式及差异检查通过。部署机临时目录实测 44511 和 45876 完整解码通过。当前未安装 golangci-lint。

## 2026-12-27 18:12 +0800 阻止不完整解码计数通过校验，保留帧率诊断
- pkg/ffmpeg/check.go 和 check_test.go 复现并修复无索引片源解码报错仍获得部分帧数的问题。timeline.go 仅接受已知标记组合，并区分探测失败和明确不匹配。
- 首次全量测试中，internal/services/compression_test.go 的丢帧与补帧断言发现时间轴复核失败时缺少源与输出帧率。已在 compression.go 补回并通过定向测试，增加成片侧预读包和错位错误分类断言。
- 隔离实测 44511 和 45876 输出分别为 105 和 13606 帧，完整解码通过。待最终全量、竞态与格式检查。

## 2026-12-27 18:10 +0800 限制重复校验重试并检查异常时间轴
- internal/services/compression.go 为已完成探测的成片校验失败增加错误类型，internal/queue/tasks.go 仅在失败已落库、自动重试、原路径一致且文件没有更新、前次失败信息相同时提前结束。队列与隔离 PostgreSQL 定向测试通过。
- pkg/ffmpeg/check_test.go 对损坏、重复标记、时间倒退和解码器错误增加检查。重复标记 DD_ 仍会被原字符集合识别为预读包，需按位置校验。

## 2026-12-27 18:08 +0800 补充成片校验重复失败的队列边界测试
- internal/queue/tasks_test.go 覆盖首次执行、相同错误、错误变化、同文的非校验错误、更新原件和旧文件可用的场景。定向测试因缺少判定函数和错误类型未通过。
- 44511 原件隔离生成 105 帧成片，完整解码通过。待完成队列实现及回归。

## 2026-12-27 18:07 +0800 实现跨封装可见帧时间轴复核
- pkg/ffmpeg/timeline.go 对首条正片流流式比对包标记、解码帧数与每帧相对时间。internal/services/compression.go 在帧率和索引数均异常时使用，保留 AVI 独立规则，已确认帧数的其他封装也可对照中点停帧。pkg/ffmpeg/check.go 移除只看单侧标记的旧路径。
- 剪辑定向测试通过，待复验历史原片、错误输入和自动重试。

## 2026-12-27 18:05 +0800 复现剪辑帧率误报和中间画面错位漏检
- internal/services/compression_test.go 在同一组合成剪辑样片上增加跨封装、复制视频流与中间时间戳改变用例。
- go test ./internal/services -run TestPlaybackEditedMP4 -count=1 按预期失败。原逻辑在容器标识不匹配时拒绝正确成片，且无法识别帧数和总时长一致的局部错位。

## 2026-12-27 18:04 +0800 计划统一转码异常复核与重复失败处理
- 近 30 天 24 条帧率失败来自 6 个视频，每个自动执行 4 次。涉及剪辑、空索引项与缺失视频数据，不能统一放宽校验。
- 拟调整 pkg/ffmpeg、internal/services 和 internal/queue。跨封装复核原片和成片的可显示帧、时间戳和停帧，保留 AVI 专有索引边界。对已落库且重试时重复的成片校验失败提前结束自动重试，保留人工重转及临时故障重试。
- 待用真实 FFmpeg 样片、反例、隔离数据库、竞态与全量测试验证。

## 2026-12-27 14:52 +0800 完成 AVI 空索引项与中点停帧校验修复
- 仅提交 internal/services 下的 compression.go、compression_test.go，pkg/ffmpeg 下的 check.go、check_test.go，以及 CONTEXT.md、plan.md，保留原有 docs/examples/。
- go test ./... -count=1、go vet ./...、转码定向竞态、格式与差异检查通过。部署机临时测试用 45876 原件转出 576×1280 AVC 和 AAC，13606 帧，视频轨 665.483146 秒，完整解码通过。临时文件已清理，未部署或修改线上任务，当前环境未找到 golangci-lint。

## 2026-12-27 14:52 +0800 对照原件复核 AVI 中点停帧
- internal/services/compression.go 与 pkg/ffmpeg/check.go 仅对已通过帧数复核的 AVI 中点无帧进行补验。两端同一起点的下一帧都要在 0.6 至 2 秒内出现，时间差不超过 50 毫秒。片头、片尾和解码错误仍按原规则处理。
- pkg/ffmpeg/check_test.go 的正常停帧、单边缺帧和停帧错位测试及相关竞态检查通过。待复核完整成片。

## 2026-12-27 14:50 +0800 真实 AVI 复验发现中点抽查落入原有停帧区间
- 原片 332.584 至 333.528 秒之间没有新画面，成片 332.742 秒起 0.6 秒抽查因无新帧失败。原件同一窗口也无帧。调整 pkg/ffmpeg 与 internal/services，在 AVI 帧数复核通过且仅中点抽查无帧时比较源与成片下一帧时间。
- 待补相同停帧、单边缺帧和错位回归，重新执行真实成片严格解码。

## 2026-12-27 14:49 +0800 增加 AVI 正片时间轴和解码帧数复核
- pkg/ffmpeg/check.go 流式读取首条正片流的时间戳、单包时长、标记和实际解码帧数。internal/services/compression.go 在 AVI 帧率超差且声明帧数偏大时启用，仍须通过时长、音轨、色彩与分段解码检查。
- 两个包的定向竞态测试与 go vet ./... 通过，覆盖真实空索引项、缺帧、重复时间戳、损坏与丢弃标记及异常诊断。部署机原件的帧数复核通过，继续验证完整转码成片。

## 2026-12-27 14:47 +0800 合成 AVI 样片复现帧率误判
- internal/services/compression_test.go 生成含 100 个时间位置、80 个画面的 AVI，并按可变帧率重编码 MP4。go test ./internal/services -run TestPlaybackAVIEmptySlots -count=1 如预期失败。
- 同时增加多一帧、少一帧和末包未到索引终点的拦截断言，待实现后验证。

## 2026-12-27 14:47 +0800 计划修复 AVI 空索引项造成的转码帧率误报
- 任务 45876 的 AVI 索引包含 14807 个视频项，其中 1201 个为零长度占位。FFmpeg 实际读取 13606 个正片包、解码 13606 帧，末帧到达声明终点，与转码输出帧数一致。
- 拟在 pkg/ffmpeg 和 internal/services 对帧率超差且源索引帧数较大的 AVI 复核包时间轴与解码计数。待用合成样片及部署机临时隔离输出验证，保留真实丢帧、损坏和时长异常拦截。

## 2026-12-27 14:34 +0800 完成电影合集管理与电视入口验证
- internal/repository/movie_collection.go 为改类型成员保留脱敏占位，原片和其他合集不变。TV 空态可聚焦入口或刷新，翻页时合集被停用会清空旧成员。补测鉴权封面、错误目录、停用后翻页。管理端收紧窄屏操作区和分页，长期约定已写入 CONTEXT.md。
- 隔离 PostgreSQL 16 下 go test -p 1 ./... -count=1、go vet ./...、电影与 AV 合集定向 -race 及 golangci-lint 变更检查通过。管理端 96 个文件 1171 项测试与生产构建通过，保留原有大分块提示。Chrome 在 320、390、1440 像素下用本地 Go 接口联测，覆盖封面上传与鉴权读取、片库隔离、选片、排序、停用、移出与删除。TV 130 个测试类共 645 项全部通过。
- 提交仅包含迁移 0084、internal 合集接口与仓储、admin-web 合集页与导航、android-tv-app 电影墙及版本、相关测试、CONTEXT.md 和 plan.md。差异与中文编码检查通过。隔离服务和数据库已停止，保留原有 docs/examples/。未连接电视真机，未打包、发布或部署。

## 2026-12-27 14:31 +0800 管理端与 TV 接口联测和类型变更检查
- 用 Chrome 加载生产构建并连接隔离的 Go 路由与 PostgreSQL。新建、演员搜索、批量添加、电视目录与排序、移出、停用、删除、切换 AV 合集通过。FilmCollections.vue 和 FilmCollectionMembers.vue 改为窄屏合并信息列，修复操作列遮挡，在 320、390、1440 像素下复验。管理端 1171 项测试和构建通过。
- Go 全量测试与 vet 首次通过。追加 movie_collection_test.go 的影片改类型用例后，确认已改类型关联仍被计入总数但管理页无法移出，计划加仅可移出的占位项；TV 补测鉴权封面和异常响应。

## 2026-12-27 14:27 +0800 电视电影墙加入合集目录与成员浏览
- TV 版本更新至 0.1.178（178）。UrlBuilder、VideoRepository、TvModels、TvPresentation、TvRoutes、TvShellApp 与 TvPosterWallScreen、TvPosterWallViewModel 增加目录和成员路径、数量标识、鉴权封面、空态及逐层返回。目录采用管理排序，成员保留电影的排序和分页；标题直接取导航解码后的字符串。
- TV 定向 53 项通过。adb 暂无设备，未构建安装包。准备在隔离环境联测管理端与 TV 接口，并做全量复验。

## 2026-12-27 14:24 +0800 接入管理端电影合集页面
- admin-web 的路由、菜单和命令面板增加「电影合集」。FilmCollections、FilmCollectionMembers、FilmCollectionCover 和 filmCollections.ts 共用管理操作，电影与 AV 分开请求。新建电影合集支持保存后直接选片，支持按片名、演员、上映年份和标签查询。
- 管理端 75 项定向测试与生产构建通过，保留已有大分块提示。Go 静态检查发现原手动回滚未接收错误，film_collection.go 改用 pgx.BeginFunc 统一管理事务，定向测试与变更检查通过。

## 2026-12-27 14:22 +0800 接入独立电影合集数据和接口
- 迁移 0084 新增 movie_collections 和 movie_collection_videos，internal/models、repository 与 handlers 共用影片合集管理流程，表名由服务端按类型固定绑定。选片与电视成员查询分别限定电影，保留 AV 专属资料、海报和单片编辑。
- 隔离 PostgreSQL 16 下，电影合集 HTTP 与登录校验、原 AV 选片和单片编辑、封面校验、TV 路由定向测试通过。已核实批量回滚、停用不可见、分页排序、移出与回滚不删视频。待管理端、TV 端及全量复核。

## 2026-12-27 14:20 +0800 验证电影合集功能缺口
- 新增 internal/handlers/movie_collection_test.go、管理端 filmCollections.spec.js 与菜单测试、TV TvMovieCollectionsTest.kt。隔离 PostgreSQL 16 下原 AV 相关定向测试通过，新接口返回 404，管理端缺少接口和菜单，TV 尚无合集路径、计数及页面跳转，均符合实施前预期。
- SearchVideosOrdered 中 collectionID 仅适用短视频。电影目录和成员各使用专用路径及查询，避免旧服务端返回全部电影。待接入各端后复验。

## 2026-12-27 14:17 +0800 规划电影合集管理与电视片库入口
- 在电视「全部电影」工具栏加「电影合集」，经目录、成员海报墙进入原电影详情。按层返回，保留原有排序及分页。管理端在内容管理新增「电影合集」，复用现有选片、封面、启停、排序和删除交互。
- 计划修改 migrations/0084、internal 的仓储、接口、路由与测试、admin-web 的合集页及导航、android-tv-app 的海报墙与版本。电影独立建表，只收录 movie，电视只展示已启用且有 ready 电影的合集。移出或删除合集保留原片，不改变短视频或 AV 合集语义。
- 先做接口、管理端与 TV 定向用例，再在隔离数据库检查迁移、数据隔离与分页，执行 Go、管理端和 TV 单测及管理端构建。更新 CONTEXT.md，不构建或发布 TV 安装包，保留原有 docs/examples/。

## 2026-12-27 14:12 +0800 完成视频删除可选回收 115 文件的验证
- 只提交 admin-web/src 的视频删除确认、接口与测试，internal 的管理列表、删除处理、回收互斥及相关测试，CONTEXT.md 和本任务的 plan.md。原有 docs/examples/ 未纳入，无数据库迁移，无手机或 TV 应用改动。
- 隔离 PostgreSQL 16 下 go test -p 1 ./... -count=1、go vet ./...、相关三包定向竞态测试通过。按静态检查结果明确模拟连接清理策略后，golangci-lint 变更检查及接口竞态复测通过。管理端 95 个文件共 1169 项测试和生产构建通过，保留已有大分块提示。
- Chrome 使用模拟接口在 320、390、1440 像素下复查默认、取消、重开、勾选、混合批量、预览及长标题。暂存差异和中文编码检查通过。已停止临时数据库与开发服务，未部署，未操作真实云盘。

## 2026-12-27 14:10 +0800 完善回收互斥与批量回执，完成定向复验
- internal/repository/cloud_drive_recycle.go 在认领时同步验证精确来源，cloud_video.go 在同一文件锁内排除其他入口近期已提交的回收。internal/services/cloud_file_deletion_service.go 报告正在回收并释放本任务认领。admin-web/src/views/videoDelete.ts 按服务端明确回执统计成功数量，缺少回执时提醒核对。
- 竞态检查发现 admin_batch_delete_test.go 两个并行删除测试改写 Gin 全局模式，已移除这两处设置。修正 admin_video_recycle_test.go 的账号不一致断言，增加无效参数、禁用服务、实际父目录、回执校验。管理端定向 63 项通过，隔离 PostgreSQL 下仓储、服务和接口的回收定向竞态复跑两轮通过。

## 2026-12-27 14:07 +0800 复核已转本地影片的并发回收
- internal/repository/cloud_video_test.go 复现视频管理已认领回收后，云下载任务仍能通过最后一次引用检查。已转本地的来源不再依赖云盘播放，现有检查只看播放依赖。准备在同一文件锁内增加回收记录检查，internal/services/cloud_file_deletion_service_test.go 验证该情况应提示其他入口已提交回收。

## 2026-12-27 14:05 +0800 管理端统一单条、预览和批量删除确认
- admin-web/src/views/videoDelete.ts 为每次确认单独创建未勾选的复选框，VideoList.vue 与 api/admin.js 只在勾选时传回收参数。批量提示显示关联数量，按照每项回执报告结果。补充 videoDelete.spec.js、videoListPage.spec.js、admin.spec.js。
- 管理端定向 62 项及全量 1168 项测试通过，生产构建通过，保留已有大分块提示。隔离 PostgreSQL 下 go test -p 1 ./... -count=1 通过。Chrome 在 1440 和 390 像素宽下模拟列表、网格、快速预览和混合批量，核实取消、重开、长标题转义与请求参数。待复核并发与异常路径。

## 2026-12-27 14:02 +0800 接入视频删除与 115 回收保护
- internal/models/admin.go 和 internal/repository/admin_repository.go 为视频列表增加 cloud_linked。internal/handlers/admin.go 单条使用 recycle_cloud_file，批量只允许 recycle_cloud_video_ids 指定删除集合内的项。旧请求保持原删除行为。
- internal/repository/cloud_drive_recycle.go 按视频读取来源，在同一文件锁内核对视频、账号、文件和提取码。internal/handlers/cloud_drive_actions.go 复用已登录浏览器、回收结果检查和审计。无法确认时保留视频，明确回收后再清理本地。
- 隔离 PostgreSQL 下单条、混合批量、历史父目录、拒绝、结果不明、账号及文件不符、选择器回收和并发入库定向测试通过。待接通管理端并做全量复验。

## 2026-12-27 14:01 +0800 验证原删除接口忽略云盘选项
- 在 internal/handlers/admin_video_recycle_test.go 使用隔离数据库和模拟浏览器复现勾选参数被忽略、未确认回收仍删除视频、转本地后列表缺失关联标识。未勾选用例符合原行为。
- admin-web 的 videoDelete.spec.js、admin.spec.js 先确认缺少弹窗逻辑和回收参数。2026-12-27 查看 115 开放平台[目录](https://www.yuque.com/115yun/open)、[更新记录](https://www.yuque.com/115yun/open/huv9x8m1opivdokg)和[删除文件](https://www.yuque.com/115yun/open/kt04fu8vcchd2fnb)公开摘要。实际集成沿用现有网页登录会话和 rb/delete，不新增开放平台请求或凭据。

## 2026-12-27 13:58 +0800 规划视频管理删除时可选回收关联的 115 文件
- 管理端列表、网格、预览和批量删除共用确认逻辑。以 video_cloud_sources 为关联依据，包含已转本地但仍保留来源的视频。每次弹窗默认仅删除视频，勾选后只对本次明确选中的关联项执行 115 回收。
- 计划修改 admin-web 的 VideoList 与管理 API、internal 的视频列表、删除接口和回收认领逻辑。复用既有 115 网页会话、文件身份核验和回收记录。回收未确认时保留视频及关联，禁止自动重发。保留剧集、其他引用和并发保护。
- 待补回归测试，在隔离 PostgreSQL 和模拟 115 环境验证默认、勾选、取消、混合批量及失败处理，再执行 Go 和管理端检查、更新 CONTEXT.md。原有 docs/examples/ 不纳入。

## 2026-12-27 13:12 +0800 完成 TV 0.1.177 电影与电视剧片尾重播验证
- 已在 CONTEXT.md 追加当前集重播、快捷入口、旧进度兼容及整剧续看目标的约定。核对电影与单集详情的主操作、明确续看、遥控器确定与返回、片尾退出、选集和下一集。手机端、短剧、服务端与原型分支未改动。
- android-tv-app 下执行 ./gradlew --no-daemon :tv-app:testDebugUnitTest，129 个测试类共 639 项全部通过，无跳过。暂存差异和 UTF-8 检查通过。未构建、安装或发布 APK，尚未做电视真机遥控器验收。

## 2026-12-27 13:11 +0800 复核 TV 退出和暂停，兼容旧版电影与剧集记录
- 119 项定向单测通过。首次全量检查发现 TvMedia3TrackSupportTest 约束返回时必须直接调用统一回调。TvLongFormPlayerScreen 已将进度交还合入返回回调，无延迟、无黑色遮罩。原测试保留，修复后 637 项全部通过。
- 遥控器独立暂停键和打开选集面板也会收起片尾提示。TvPresentation 对有明确时长的首页兜底历史使用相同的试播和片尾规则，TvSeriesPolicyTest 增加旧完成标记与中途新进度并存的验证。待最终全量复验及文档记录。

## 2026-12-27 13:08 +0800 统一电影与本集的观看入口、片尾提示和退出处理
- TvWatchProgress、TvLongFormDetailScreen、TvSeriesCatalog 共用主操作、片尾次操作和进度说明。TvSeriesPolicy 将旧版带完成标记的片尾记录按可用秒数恢复，分集卡与选集面板保持一致。TvRoutes 和 TvShellApp 区分直接点选分集、明确续看和下一集。
- TvSeriesStore 新上报在片尾保留本集续看目标，正常结束按实际总时长上报，避免采样偏差让已播完的内容又回到最后一秒。切集或退出时先保存再关闭会话。
- TvSeriesPolicyTest 补测选中集、片尾进度、连播与提前退出，新用例先确认缺少分集观看策略。TvRoutesTest 增加快捷入口验证，正在复验 TV 长视频相关用例。

## 2026-12-27 13:04 +0800 将 TV 重播与续看范围扩展到电视剧
- 按用户补充，电影和电视剧共用观看进度与详情操作策略。电视剧按当前集处理，保留选季选集、自动连播和首页续看目标。核对 tv_viewer.go 后确认剧集详情保留每集实际秒数，片尾上报完成标记会影响整剧下一集推荐，不能据此丢掉当前集片尾位置。
- 计划调整 TvSeriesPolicy、TvSeriesCatalog、TvSeriesPlayerScreen、TvSeriesStore 和长视频播放器，补测本集重播、片尾续看、退出与切集。电影首页续看、上报顺序和播放入口相关定向单测已通过。

## 2026-12-27 13:01 +0800 接通 TV 电影快捷播放、返回详情与退出进度
- TvCatalogScreen 和 TvShellApp 按用户选择标记立即播放，明确续看保持静默。TvMoviePlayback 与 TvLongFormPlayerScreen 将本次位置直接交还对应详情，快捷播放进入片尾和自然结束可返回详情。TvCatalogViewModel 按顺序提交电影进度，避免播放器退出取消上报。
- TvMoviePlaybackTest 的返回与迟到回调测试先确认缺少会话处理，已通过定向复验。新增 TvCinemaHomeTest 和 TvHomeNavigationTest 的片尾续看卡片与串行写入验证，待调整首页旧筛选并验证定位菜单。

## 2026-12-27 12:58 +0800 接入 TV 电影观看进度策略与详情首选操作
- TV 升至 0.1.177（177）。TvMoviePlayback 按历史秒数区分试播、中段、片尾与自然结束，TvRoutes 新增仅用于立即播放的可选参数。TvLongFormDetailScreen 保留首焦与原有片源校验，按进度显示时间、进度条和可用动作。
- TV 电影策略、历史窗口、旧路由及控制栏会话定向测试通过。待接通导航返回、片尾轻提示、进度上报和主页。

## 2026-12-27 12:57 +0800 完成 LTX 共享名额与月度分配复核
- 隔离 PostgreSQL 16 中最终 go test -p 1 ./... -count=1、go vet ./...、golangci-lint 变更检查与云盘、仓储、接口和服务四包 LTX 竞态用例均通过。管理端全量测试、生产构建和桌面及手机宽度模拟交互通过。复查迁移兼容、预留线、换源记账和旧配置，已停止临时数据库。
- 提交只含 internal 中的 LTX 代码和测试、迁移 0083、admin-web 的 LTX 自动入库与统计、CONTEXT.md 及本任务的 plan.md 段落。并行 TV 工作及原有 docs/examples/ 保留。差异和中文编码检查通过，未部署或调整线上开关。

## 2026-12-27 12:57 +0800 建立 TV 电影重看与误触回归用例
- TvMoviePlaybackTest 覆盖试播、时长未知、中途、片尾、播完、遥控器最左边界、返回进度与快捷入口区分。确认服务端历史里的完成动作可长期保留，不能单独据此推断本次已经播完。
- TV 定向测试先确认缺少 TvMovieProgress、片尾返回进度处理及快捷入口参数，待接通电影策略和界面。

## 2026-12-27 12:55 +0800 核实 115 额度，验证月底加速与异常恢复
- 通过家用部署机的现有 cloud.QuotaInfo 只读确认可同时取得月总额、已用和余额。按用户选定的剩余天数分摊，默认不额外限制整月日均量。未改远端代码、数据、调度设置或提交下载。核对了 115 开放平台的[配额文档](https://www.yuque.com/115yun/open/gif2n3smh54kyg0p)，本次不新增开放平台请求。
- internal/repository/ltx_quota_test.go 覆盖月末、闰年、外部用量、两条队列等待同步与查重、并发争抢最后一次可用额度、账号变更和 0083 回退再升级。internal/services 的刷新与换源用例复现了查询出错后使用旧余额认领，现让快照失效并核对自动提交次数，复验通过。
- 第一轮 Go 全量、go vet、golangci-lint 变更检查通过。管理端 94 个文件共 1164 项测试及生产构建通过，保留原有分块体积提示。通过隔离模拟接口在 Chrome 390 与 1440 像素宽下核实名额展示、今日筛选、保存设置及无横向溢出。待竞态和最终全量复验。

## 2026-12-27 12:54 +0800 按已确认原型接入 TV 电影片尾重看与续播防误触
- 依据 codex/tv-replay-prototype 的 488e368。上次位置进入最后 5% 且不超过最后 5 分钟时，电影详情优先从头播放，可向右选择续看。中途只续看，播放中不加重播或撤销入口。首页明确续看不提示，立即播放落在片尾时给 5 秒无焦点提示，返回详情能直接重看。区分片尾与自然结束，处理详情返回的最新进度。
- 涉及 android-tv-app/tv-app 的播放策略、详情、首页、导航、播放器、相关测试及版本，根级 CONTEXT.md、plan.md。先做定向测试，再做 TV 全量单测和复核。保持其他视频类型原有行为，按模块规则不构建 APK。并行 LTX 工作区及原型文件不纳入。

## 2026-12-27 12:48 +0800 接入 LTX 共享调度、月额度保护和管理端设置
- 迁移 0083 增加比例、可选日上限、备用月总额、账号余额快照与自动提交时间。internal/repository 以设置行锁串行记账，检测定时同步和待查重新增，按首次发现日期优先清理积压。internal/services 在自动化开启时刷新余额，提交前重新检查。internal/models、internal/handlers 兼容旧版保存。
- admin-web 的 LtxSettings、LtxDashboard 与接口、筛选和校验已调整。旧管理端在新增比例及日上限的非法输入用例下按预期失败。仓储共享额度和 112 条跨日新增验证通过，修正跨日测试误给未提交任务标记时间的用例后，TestLTXDailyWorkflow、TestLTXCatalogueHTTP 复验通过。待补月界、预留保护、同步和异常用例，复核构建与迁移。

## 2026-12-27 12:42 +0800 复现新增绕过共享名额，明确按月总额分配
- 原调度在新增与历史混合、连续 112 条新增两种场景均放行了第 31 个任务。隔离库 TestLTXBackfill、TestLTXLargeIncrement 按预期失败，涉及 internal/repository/ltx_test.go 和 internal/services/ltx_workflow_test.go。
- 按用户补充的总额口径，LTX 自动提交每月最多占 60%，账户保留 30%，其余 10% 不主动分配。每日按月预算余量与扣除预留后的真实余额较小值分摊，含今天，支持额外日上限。按首次建任务的番号统计日名额，另按实际取得提交权的次数记月账。复用已有 115 登录、配额读取及提交前复核，不新增授权。

## 2026-12-27 12:40 +0800 规划 LTX 共享名额与 115 月额度分配
- 新增和历史按北京时间共用每日启动名额，保留独立开关、手动操作及原任务续跑规则。先消化积压新增，两类都开启时历史等当天定时同步与查重结束再补位。沿用现有 115 会话查询月余额，为其他用途预留后按剩余天数分摊，并提供可调的每日上限。余额失效或跨月需重新核实，提交前继续检查。
- 范围为 migrations/0083、internal 的 LTX 模型、仓储、工作进程和接口、admin-web 的自动入库设置与统计，以及相关测试、CONTEXT.md 和 plan.md。已用隔离 PostgreSQL 16 验证原历史补录用例。待复现新增绕过名额，再验证并发、跨日、月末、其他入口消耗、人工及失败重试、旧版设置、迁移回退和管理端构建。

## 2026-12-27 12:26 +0800 完成 TV 0.1.176 检查更新的收尾复核
- 提交仅含 android-tv-app/tv-app 的检查更新、设置、导航、版本、清单、资源与对应测试，以及 CONTEXT.md 和 plan.md。家庭服务和管理端接口不变，原有 docs/examples/ 未纳入。
- 624 项 TV 单测通过。最终复查设备测试全量编译，仍仅有基线相同的 26 条错误，设置焦点等六个测试类可单独编译。已核对差异、中文编码和提交范围。遵循 TV 模块约定未打包、签名、上传或发布，BA102 仅做兼容性核验，未执行新版安装。

## 2026-12-27 12:25 +0800 修复从系统页面返回或取消后重复提示的问题
- 新增用例复现返回授权页后关闭提示、取消手动检查两种情形下，刷新登录令牌会再次弹窗。TvUpdateViewModel 记住本次前台已经处理过检查，静默检查失败时仍可用新令牌重试。TvUpdateHost 在屏保时让出焦点，系统入口不可用时显示原因和扫码指引。TvSettingsFocusIntegrationTest 补遥控定位与单次确认断言。
- TV 定向复验通过，全量 testDebugUnitTest 624 项全部通过。通过外部临时 Gradle 脚本仅排除已复现的三个旧设备测试，其余六个设备测试类包括设置焦点测试均编译成功，未执行真机安装。核验两个 ARM 架构合并清单中的 0.1.176、安装请求权限和 FileProvider 限定路径。

## 2026-12-27 12:22 +0800 验证 TV 更新弹窗接线与登录下载
- TvShellApp 与 TvUpdateHost 只在登录后检查，在目录显示可取消的更新提示，提供下载进度、安装授权、系统确认和家庭下载页二维码。TvUpdateRepositoryTest 使用现有 OkHttp 拦截器与 Retrofit 验证请求路径、令牌、响应及清理，二维码地址去掉凭据和查询参数。
- TV 全部 622 项单测通过。额外编译设备测试时，TvCinemaHomeFocusTest、TvCloudPlaybackTest 和 TvPlaybackErrorFocusTest 引用了已删除的菜单及旧播放器参数。在隔离目录使用变更前的 2145b20 复现，26 条错误逐行相同。本次不修改无关设备测试，待复核设置焦点及收尾。

## 2026-12-27 12:17 +0800 接入 TV 更新状态与安装包校验
- 先用 TvUpdateViewModelTest 确认缺少状态处理。TvUpdateViewModel、TvUpdateRepository、TvUpdateInstaller、TvRepositoryModule、UrlBuilder 和清单资源接入登录请求、下载前重查、流式缓存、证书及包身份校验。FileProvider 只开放专用缓存子目录的临时读取权限。
- TV 定向测试通过，覆盖静默检查、手动接管请求、忽略取消后的迟到结果、重复下载拦截与返回前台。待接入导航和对话框并补网络验证。

## 2026-12-27 12:14 +0800 完成版本比较、按设备架构选包和设置入口
- TV 升至 0.1.176（176）。TvAppRelease、TvUpdate 按家庭接口字段读取已发布版本，先比较 versionCode 再匹配设备 ABI。TvAccountMenuAction、TvCatalogScreen 在原有设置操作后显示检查入口和本机版本。
- 选包、设置菜单和首页导航定向测试通过。待接入自动检查、更新对话框、鉴权下载与系统安装。

## 2026-12-27 12:13 +0800 核实 BA102 更新条件并建立选包测试
- 只读连接用户指定设备。Android 14（API 34）、armeabi-v7a，系统可以解析 APK 查看和未知应用来源授权意图，当前用户无安装限制。现装 0.1.174 与工作区已有同架构正式包的 SHA-256 一致，旧版未声明请求安装权限。已断开调试连接，未改设置或安装。
- TV 的 TvUpdateTest、TvAccountMenuActionTest 和 TvHomeNavigationTest 覆盖选包和设置入口。定向测试先确认缺少选包函数、模型和检查动作，待实现。

## 2026-12-27 12:10 +0800 规划 TV 检查更新与设备兼容性核验
- 复用登录后家庭 TV 发布列表和下载接口。每次进入前台静默检查，首页提示可用新版，设置提供手动检查。只认更高的 versionCode 和设备支持的 ARM 包，确认后下载、校验身份并交给系统安装。保留稍后更新和设备不支持时的手动下载指引。
- 范围为 android-tv-app/tv-app 的更新逻辑、清单、设置与登录后导航、单测和版本，以及 CONTEXT.md、plan.md。先验证选包和交互，再跑 TV 全量单测、差异和编码检查。只读核验用户指定的 192.168.1.12，默认调试端口暂拒连。按 TV 模块约定不构建、签名、上传或发布 APK。

## 2026-12-27 12:01 +0800 完成部署机日志轮转修复与收尾检查
- 取流修复已提交 86cf04b。日志轮转提交仅含 main.go、internal/services/log_rotation.go 及测试、docs/家用部署机.md、CONTEXT.md 和 plan.md。依据部署机日志路径与本机 newsyslog 手册同步轮转说明。两类进程轮转、独立进程输出、全量和竞态验证均通过，格式、差异及中文编码检查通过。
- 已停止隔离 PostgreSQL 16 和临时 Android 15 模拟器。保留原有 docs/examples/，未推送部署、未在 BA102 真机或生产环境复播。

## 2026-12-27 12:00 +0800 完成大分片复验，分开提交取流与日志轮转修复
- 补测浏览器取消传输失败会掩盖超限的情况，internal/cloud/drive.go 保留已确认的超限结论，压缩的响应按解压后计数。错误正文不入日志。用隔离浏览器协议桩和临时 Go 测试覆盖代理整条路径，17,327,772、16,843,860、33,554,428 字节合成分片均一次取回、HTTP 200、逐字节一致。再次通过 Go 全量测试、go vet 及云端、接口和日志轮转定向竞态。
- 取流提交范围为 internal/cloud、internal/handlers、手机与 TV 的 CloudDirect、对应测试和版本、云端视频决策文档、CONTEXT.md 与 plan.md。日志轮转单独提交，便于独立回滚。未修改生产环境、未构建 TV 安装包，也未纳入原有 docs/examples/。

## 2026-12-27 11:58 +0800 完成日志轮转接入和双端模拟器取流验证
- main.go 与 internal/services/log_rotation.go 只跟随启动时已重定向到配置普通文件的输出，每秒检查文件身份。轮转测试先确认缺少跟随实现，再覆盖两种进程、连续轮转、延迟重建、符号链接、管道和其他文件。独立进程实际重命名日志后，Gin、slog 和标准错误均写进新文件。已只读核对部署机两组 launchd 路径。
- 在隔离 Android 15 模拟器上分别载入双端已编译的 CloudDirect 和 Media3 1.4.1，用本机 HTTP 响应验证。两个现场大小的合成 TS 均读至末尾，有标记的 502 停止重试，普通分片 502 保留默认重试。手机 197 项、TV 611 项单测通过。隔离 PostgreSQL 下 Go 全量测试、go vet、定向竞态通过。待收尾复查和文档记录。

## 2026-12-27 11:52 +0800 接通云端分片上限、错误标记及双端重试分流
- internal/handlers/cloud_segment_test.go 用本地浏览器协议桩复现旧逻辑取两次且日志缺少序号与画质。internal/cloud、internal/handlers 现对超限返回带 X-Cloud-Error 的 502，提前取消过大的响应，区分完整字节数与已读下界。浏览器脚本按现场两个大小读取成功，无长度、错误长度、清单上限和正常 503 刷新用例通过。
- 手机 0.1.21、TV 0.1.175 的 CloudDirect 与 CloudDirectTest 独立更新。双端定向测试初次确认缺少大分片读取和重试判断，补齐后通过。检查 Okio 实现后将整片缓冲改为循环读取，新增截断用例，复验中。日志轮转和全量验证待开展。

## 2026-12-27 11:44 +0800 修复云端大分片取流和部署机日志轮转
- 线上两处失败的 TS 分片分别为 17,327,772 和 16,843,860 字节，均超过原有 16 MiB 限制。拟将 internal/cloud 的取片与音频修正、手机及 TV 的 CloudDirect 统一为 32 MiB，保持清单独立限制和鉴权边界。明确超限时跳过刷新及重复重连，使用既有来源回退。通过 internal/handlers 的错误记录保留安全的分片编号、大小和画质。
- 对照 main.go 和 docs/家用部署机.md，解决 macOS 启动的服务及工作进程在 newsyslog 轮转后仍写旧文件的问题，保护终端、管道和其他重定向。同步两端版本及 CONTEXT.md。
- 待用两个现场大小的合成数据、超限与正常重试、脱敏及日志文件轮转做定向验证，再运行 Go 和双端单测。不改线上配置，不构建 TV 安装包。

## 2026-12-27 00:29 +0800 完成 TV 0.1.174 四入口诊断与短视频解码器回退验证
- TvShortFeedScreen、TvRemotePlaybackScreen 共用允许候选回退的播放器。TvShortPlaybackDiagnostics、TvLongFormMedia3Player 和 TvDramaPlayerScreen 按媒体项采集输入格式和解码组件。测试覆盖重试隔离、敏感字段、诊断码与上报大小。版本和 CONTEXT.md 已更新，TV 单测 125 类、608 项全部通过。
- 在临时 Android 15 模拟器中使用已编译的诊断类与 Media3 1.4.1 构造跨重试事件，确认旧错误归属、音频诊断码与脱敏。临时进程没有应用的系统音频设置访问能力，另用无音轨合成片、仅视频渲染器和相同的候选回退设置验证。模拟首选不可用时备用解码器收到首帧并播放至结束，全部不可用时获得带组件、尺寸、格式及设备支持状态的错误。
- 用该上报数据复验 Go 接口、隔离 PostgreSQL 16 和 0082 回退再迁移，回退保留基础记录。Chrome 在 390、500、1024、1440 像素宽度下使用隔离接口输出验证新旧记录共存、诊断展示及无横向溢出。Go 全量测试、go vet、定向竞态、差异检查通过。提交仅含 TV、服务端、迁移、管理端详情、测试和根级记录，排除原有 docs/examples/。无 BA102 真机验证，未打包、部署或批量处理已有视频。

## 2026-12-27 00:18 +0800 接通诊断存储与管理端展示，补充 TV 上报边界用例
- 迁移 0082 为 playback_errors 增加可空 JSONB 字段，internal/models、handlers、repository 仅读写有限格式标识、解码组件和数值。隔离 PostgreSQL 的 TestPlaybackErrors 通过。admin-web 播放错误日志区分初始化和解码过程中失败，诊断按轨道显示。定向与 1,163 项全量测试、生产构建均通过，构建保留已有分块提示。
- TV 测试先确认缺少尝试隔离与格式诊断，再补齐 TvPlaybackError、TvPlaybackErrors 和 TvCodecDiagnostics 的字段、脱敏及事件采集。待接入四入口、验证回退和全量回归。

## 2026-12-27 00:14 +0800 补充错误诊断存储与展示的回归用例
- internal/handlers/playback_errors_test.go 在隔离 PostgreSQL 验证旧记录兼容、敏感字段拦截和结构化诊断往返。原接口忽略新增字段，未拒绝非法诊断。admin-web 的 playbackErrors.spec.js 两项新断言按预期失败，管理端缺少初始化错误分类和诊断格式化。待实现和复验。

## 2026-12-27 00:11 +0800 实测并修正短视频 AVC 高帧率等级
- 合成竖屏 2160×3840、60000/1001 帧样片复现默认 VideoToolbox 输出 5.1。pkg/ffmpeg、internal/services 定向测试先确认缺少等级判定，再补上宏块速率判断、硬编参数、已知低标流的转封装修正和成片复核。仅对后续处理生效，不扫描存量。临时 PostgreSQL 16 的原上报测试通过。
- AVCLevel52、BuildTranscodeVideoArgs、CompatiblePlayback 及 TEST_VIDEO_HARDWARE=1 的 TestShortAVCLevel52Hardware 均通过。转封装和硬编实际输出均为 5.2，尺寸、帧数和帧率未变，转封装前后的解码画面哈希相同。待接入 TV 与管理端诊断。

## 2026-12-27 00:07 +0800 规划 TV 短视频解码兼容与错误诊断
- 针对竖屏 4K 约 60 帧 AVC 的初始化失败，先用合成素材复核 VideoToolbox 实际输出等级。保留原有显示尺寸、帧率和同源播放约定，短视频与投放启用 Media3 初始化候选回退。检查现有重试边界，不自动重转片库或改动文件超时策略。
- 在 android-tv-app、internal、migrations、admin-web 扩展现有错误日志，按播放尝试记录脱敏的解码器、音视频输入格式和底层诊断码，兼容旧版和云端记录。同步 TV 版本、CONTEXT.md。待验证 pkg/ffmpeg、internal/services、隔离 PostgreSQL、TV 单测及管理端测试和构建，不部署或打包。

## 2026-12-26 23:54 +0800 TV 0.1.173 补测跳转提示消失前的确认操作
- 服务端修改已独立提交为 fbc75cc。复查 TvLongFormPlaybackChrome.kt 和 TvLongFormPlaybackSession.kt 时发现 300 毫秒自动提交与提示消失之间仍可能误暂停。此时按确认只收起跳转提示，尚未提交则先执行一次跳转，后续单独的确认恢复原行为。
- TvLongFormPlaybackSessionTest.kt 增加回归用例。重新执行 :tv-app:testDebugUnitTest，125 个测试类共 606 项全部通过。TV 版本、播放与展示修改、测试、片库说明及 CONTEXT.md 一起提交，保留原有 docs/examples/ 未跟踪文件。

## 2026-12-26 23:53 +0800 补齐兼容场景并复核 TV 背景兜底
- internal/cloud/quality_test.go 和两处联机用例兼容单清单与分离清单，检查固定画质、独立音轨和刷新后的时间线。go test -p 2 ./... -count=1、go test -race ./internal/cloud -count=1 和 go vet ./... 均通过。依赖指定数据库、浏览器的条件用例按默认配置跳过，真实媒体链路另用上述只读方式验证。
- LongFormAudioPreferenceFallbackTest 复现仅保存语言时从已选 AAC 回到 DTS，调整 LongFormAudioTrackSupport.kt 后定向回归通过。CloudDirect.kt 保护 Gson 反射模型，TvLongFormMedia3Player.kt 的音频启动告警限定为当前片源首次输出。
- TvSeriesCatalog.kt 与 TvLongFormDetailScreen.kt 共享遮罩并保留竖图模糊和缺图兜底，docs/AV合集与电视片库.md 更新裁切说明。:tv-app:testDebugUnitTest 共 605 项通过，git diff --check 通过。未打包或部署，界面与遥控交互仅做代码和单元测试核验。

## 2026-12-26 23:46 +0800 TV 云端原画选轨、一次定位与只读设备复验
- TvCloudAudio.kt、TvSubtitlePlayback.kt、TvLongFormMedia3Player.kt 和 TvLongFormPlayerScreen.kt 在云端初选时兼顾同语言、同角色和相同声道的 AAC，起播时短暂等待音频入队，续播点在准备前设置，避免再次定位。CloudPlayback.kt 和 TvLongFormPlaybackChrome.kt 在自动档缺轨时只尝试一次原画，允许查看单轨和手选音轨。相关定向及 TV 全量单测通过。
- 使用模拟器验证 800P，使用 BA102 在临时静音诊断进程中验证 1600P 分片能列出四轨、切换立体声、暂停恢复。原画两轮均自动选到第三条 AAC 5.1，四次恢复音频时钟在 26 至 242 毫秒内推进。对照组 DTS 也未重现长时间静音，不能据此断言实际听感或证明加速。未装包、未改系统音量，诊断程序、端口、模拟器和临时文件已清理。
- 复核现有联机测试对纯分片清单的假设、直连模型混淆保护和语言偏好恢复，随后重跑服务端及 TV 测试。

## 2026-12-26 23:30 +0800 服务端和 TV 分片直连已按轨道隔离
- internal/cloud/{quality,drive,direct}.go 与 internal/handlers/cloud_drive.go 生成固定画质的相对地址主清单，视频和独立音轨各自走同一鉴权入口。CloudDirect.kt 只为合法子清单建独立会话，音轨重取失败不拖累视频直连。
- 云盘与接口定向测试通过。TV CloudDirectTest 先因缺少独立会话失败，接入后和 CloudQualityTest 一同通过。只读实片复验两档各五条子清单，每条 593 片，逐轨首片经直连、代理均匹配对应媒体类型，未改动线上服务。

## 2026-12-26 23:26 +0800 分离音轨回归用例确认缺口
- internal/cloud/quality_test.go 覆盖同名声道、分组、固定画质、非法轨道和未授权域名。定向运行按预期失败，旧画质结构和取片逻辑未携带音轨。

## 2026-12-26 23:24 +0800 实片定位到 115 分离音轨被丢弃，补充服务端方案
- 用户指定的 BA102 运行 Android 14 和 TV 0.1.172。只读核验《杯雪·一战成名》，1600P 和 800P 只含 H.264 视频，115 主清单另列四条 AAC 音轨（三条同名 5.1 和一条立体声），原画 MKV 有 DTS、E-AC-3、两条 AAC。internal/cloud/quality.go 只保留视频，问题可在进入 TV 前复现。
- 扩展 internal/cloud、internal/handlers/cloud_drive.go 与 TV CloudDirect，保留固定画质下的本地多轨主清单，视频和音轨分别取子清单、校验、刷新及代理回退。保留单流兼容与现有鉴权，不向主清单泄露上游地址。原画优先同语言兼容音轨并移除二次定位。待验证真实分片、协议隔离、TV 选轨和完整回归。

## 2026-12-26 23:16 +0800 完成 TV 快捷跳转和确认按键隔离
- TvLongFormPlaybackChrome.kt、TvLongFormPlaybackSession.kt 与 TvLongFormPlayerScreen.kt 区分隐藏控件下的 300 毫秒合并跳转和进度条预览。进度确认由外层消费，同次重复按下和抬起不会传给播放按钮。换画质或遮挡时清空待提交跳转。
- TvLongFormPlaybackSessionTest、TvSeriesPolicyTest、TvLongFormMedia3PlayerTest 通过，含反向连按、首尾范围、精确确认后焦点转移和独立播放按键。

## 2026-12-26 23:13 +0800 完成 TV 详情和封面布局调整
- TvSeriesCatalog.kt 与 TvLongFormDetailScreen.kt 共用双向渐变背景，电影信息左对齐，保留旧 18+ 详情的独立面板。TvAvCatalog.kt 取消图片留边，TvShortFeedScreen.kt 使用 25sp 字号和 33sp 行高。TV 版本更新为 0.1.173（173）。
- 详情、片库与短视频定向单测通过。下一步验证快进操作和云端音轨。

## 2026-12-26 23:10 +0800 规划 TV 详情、海报与长短视频播放修复
- 电影详情对齐电视剧的铺屏背景、双向渐变和左侧信息，保留焦点与软刷新。检查 TvAvCatalog.kt 详细和海报模式的图片裁切、简介弹窗与元数据，给 TvShortFeedScreen.kt 的多行标题明确行高。
- 在 TvLongFormPlaybackChrome.kt 恢复隐藏状态下的左右键连按合并跳转，保留进度条精确预览并隔离确认键。沿 CloudDirect、CloudPlayback、TvLongFormMedia3Player 和服务端清单检查音轨识别、回退、起播定位和暂停恢复，避免反复切换或错误显示音轨。
- 补定向回归，执行 :tv-app:testDebugUnitTest、复核差异，更新 TV 版本与 CONTEXT.md。遵循 TV 模块约定跳过 APK 构建和发布，当前 adb 未连接设备。

## 2026-12-26 19:23 +0800 提交视频管理的 115 批量移入回收站功能
- 提交范围仅含 admin-web/src/components 的 CloudPicker.vue、cloudPicker.helpers.js、cloudPicker.spec.js、根级 CONTEXT.md 和 plan.md。差异和中文编码检查通过。保留原有 docs/examples/，未操作真实网盘。

## 2026-12-26 19:23 +0800 完成 115 独立批量回收模式与交互验证
- admin-web/src/components/CloudPicker.vue、cloudPicker.helpers.js 支持按本页勾选或全选、列出文件名二次确认、逐个回收与集中刷新。回收勾选与入库勾选隔离。
- cloudPicker.spec.js 定向 8 项通过。npm test 全部 1162 项通过，npm run build 通过，仍有大分包提示。模拟浏览器在桌面和手机宽度验证取消、翻页清空、部分失败后继续、单次刷新、保留入库勾选和单文件操作通过。

## 2026-12-26 19:21 +0800 验证 115 批量回收能力缺口
- admin-web/src/components/cloudPicker.spec.js 新增本页可回收范围、过期勾选与逐条执行测试。定向测试原有 5 项通过，新增 3 项因缺少实现按预期失败。

## 2026-12-26 19:20 +0800 规划视频管理的 115 批量回收
- 在 admin-web/src/components/CloudPicker.vue 增加独立的批量回收勾选和本页全选，沿用单文件接口逐个核验，确认前列出文件名，完成后刷新一次并反馈失败项。cloudPicker.helpers.js 与 cloudPicker.spec.js 覆盖保护规则和部分失败。
- 待验证定向与全量前端测试、管理端构建及模拟浏览器操作，技术约定追加至 CONTEXT.md。

## 2026-12-26 17:58 +0800 家用机 LTX 可配置等待上限上线核验
- 功能提交 `1dc0ff6` 已部署，迁移 0081 生效，服务二进制及签名、管理端新版资源、服务和工作进程、健康检查通过。部署机向 GitHub 的镜像推送未成功，已从开发机直接推送并比对提交。只读查询确认等待上限 15 分钟，历史补录与翻译开启、每日新增关闭，并发 2、提交间隔 30 秒、预留空间 0 均未变化。
- 17:58 核对当日历史已启动 30 个，已关联 28 个，2 个仍在下载，后台等待统计与筛选一致。先前两项 99% 任务中一项已完成并关联，另一项继续后台等待，两项都只有一次提交，12 条待确认及候选不变。未在线上修改配置或重新提交任务。

## 2026-12-26 17:55 +0800 LTX 等待上限上线前验收通过
- 独立 PostgreSQL 环境执行 `go test -p 1 ./... -count=1`、`go vet ./...`、云盘、仓储、接口及服务四包 LTX 竞态测试均通过。复核了 1 和 1440 的边界、非法值拒绝、旧版保存、调整上限后在途任务让出及重新占用名额、回滚后再升级保留既有设置。
- 部署前核查家用机现为迁移 0080，历史补录及翻译开启、每日新增关闭、并发 2、提交间隔 30 秒、预留空间 0。发布后按该基线核验，不修改线上配置。

## 2026-12-26 17:54 +0800 LTX 等待上限已接入队列和管理端
- 迁移 `0081_ltx_wait_minutes` 与 Go 设置接口已接入分钟配置，旧版管理端省略字段时沿用原值。队列、详情、统计和筛选共用 `ltxBackgroundWait`，`admin-web` 自动入库表单明确单位和生效范围，后台详情显示当前上限。`CONTEXT.md` 记录已提交任务的行为与回退方法。
- 定向迁移、HTTP、任务认领与恢复用例通过。管理端定向 14 项、全量 94 个文件 1,159 项及构建通过，构建保留已有体积提示。`golangci-lint` 变更检查通过，等待 Go 全量和竞态验证完成。

## 2026-12-26 17:52 +0800 LTX 等待配置回归用例复现缺口
- `internal/repository/ltx_test.go`、`internal/handlers/ltx_catalogue_test.go` 及 `admin-web/src/views/ltx.spec.js` 覆盖升级默认、旧版保存、范围、缩短和延长等待上限、队列名额与后台查询。在独立 PostgreSQL 和管理端定向运行，旧实现按预期缺少迁移、返回字段及表单校验，原有管理端 13 项通过。

## 2026-12-26 17:49 +0800 LTX 入盘等待上限配置方案
- 在 `ltx_settings` 和管理端「管理自动入库」增加分钟数，默认 15，允许 1 至 1440 的整数。兼容旧请求，保存其他设置时保留已配置的上限。继续使用原提交时间和任务，复用调度、后台等待统计及筛选共用的判断，保留并发数、最短提交间隔和轮询频率。
- 先补接口、队列、迁移与管理端验证，再改 `internal`、`migrations`、`admin-web` 并更新 `CONTEXT.md`。隔离验证通过后推送家用机与 GitHub，核实迁移、线上开关、队列与服务健康，不在线上试改设置。

## 2026-12-26 17:44 +0800 家用服务器已验证 LTX 真实顺延
- 家用机与 GitHub 同步 `7249a42`，签名、健康、管理端构建产物、服务和工作进程均已核实。保留历史补录开启、每日新增关闭、自动翻译开启、并发 2、最短提交间隔 30 秒。部署机的镜像推送失败后由开发机直接推送 GitHub。
- 两个已等待超过 15 分钟的 99% 任务保留原任务且均只有一次提交。管理端统计与后台等待筛选均返回两条。17:44 抽查时今日已启动从 3/30 推进到 8/30，8 个不同番号，部署后新增的前 4 个均已完成播放关联，原 12 条待确认及候选未变化。旧任务尚未回报完成，迟到发布已通过两种协议的隔离联测。仅记录验收，不触发服务重启。

## 2026-12-26 17:41 +0800 LTX 15 分钟顺延规则通过回归
- 临时 PostgreSQL 中运行 `go test -p 1 ./... -count=1`、`go vet ./...`、`golangci-lint` 变更检查通过。全量测试结束后单独运行四包 `go test -race -p 1` 的 LTX 用例两轮通过。管理端 `npm test` 94 个文件、1,158 项通过，`npm run build` 通过，保留原有产物体积提示。
- 本次提交仅包含 LTX 后端队列与筛选、管理端展示及测试、`CONTEXT.md` 和 `plan.md`，保留既有未跟踪 `docs/examples/`。家用机上线前两个原任务均停在 99%，已等待超过 15 分钟，今日历史已启动 3/30，待部署复核真实顺延。

## 2026-12-26 17:40 +0800 LTX 后台等待与迟到完成验证
- `internal/repository` 复用云端提交时间和原任务，释放超时项占用的前台名额。原状态仍为下载中，已提交任务降为约一分钟核对一次，受提交频率和前台容量约束时仍可查询云端。管理端提供后台等待标志、筛选与并发说明。
- `internal/services`、`internal/repository` 模拟跨 15 分钟、已提交回执未知、进度更新、重启、暂停和两个协议迟到发布均通过。管理端 1,158 项测试和构建通过。并行启动全量和竞态测试导致临时库同时创建 pgcrypto 扩展，首次竞态验证数据库初始化失败，待串行复验。用户确认验证通过后部署并保留既有开关。

## 2026-12-26 17:34 +0800 复现长时间等待占满 LTX 并发
- `internal/repository/ltx_test.go` 复现 115 已排队及提交回执未知两种场景。并发 1 时，旧调度在第 15 分钟仍取回旧任务。管理端 `admin-web/src/views/ltx.spec.js` 新增后台等待状态用例，旧标签仍是下载中。定向用例均按预期失败。
- 只读核对家用环境时，历史补录已由现有设置开启，每日新增关闭。开发和验证不改开关。待验证原任务延后轮询和复用、暂停、迟到完成及限额。

## 2026-12-26 17:32 +0800 LTX 入盘等满 15 分钟后放行下一条
- 现有并发统计包含全部下载中任务，慢资源会长期阻塞后续提交。改为按 115 任务持久化的 `started_at` 计算，提交中或云端排队满 15 分钟后释放调度名额，原任务按原哈希在后台继续查询。保留同号互斥、每日历史额度、暂停与限速，完成后沿用选片、发布、刮削和翻译。未发出的任务、明确失败与扫描处理沿用原规则。
- 涉及 `internal/repository`、`internal/models`、`internal/services`、`admin-web/src`、`CONTEXT.md` 和 `plan.md`。管理端标识后台等待并解释并发。用隔离 PostgreSQL 和模拟 115 覆盖 15 分钟边界、长时间排队、回执未知、重启与迟到完成，验证并发及额度和页面显示。保持现有自动入盘开关。

## 2026-12-26 17:06 +0800 LTX 家用服务器定向复查完成
- `269c4e2` 已推送至家用服务器与 GitHub，核对签名、运行文件、服务进程和健康检查通过。仅将严格匹配原号、修订和无任务条件的 16 条记录交给工作进程复查，未启用全库重算、自动新增入盘或历史补录。
- 16 条均已转为可入库，对应 15 个不同查重键。可入库共 11,209 条，待确认从 28 条降至 12 条。其余 11,243 条记录的完整状态摘要一致，包括原 12 条待确认的 15 个候选和版本。已有 2 条播放关联保持不变，未新增下载、占用历史名额或改写人工决定。本次只更新 `plan.md` 验收记录。

## 2026-12-26 17:05 +0800 LTX 番号规则与定向查重验证通过
- 更新 `internal/services/av_numbers.go`、`internal/services/av_numbers_test.go`、`internal/services/ltx_workflow_test.go`、`CONTEXT.md` 与 `plan.md`。已知年份形系列号与 GETCHU 七位号可识别，保留真实日期、格式噪声与多号冲突保护。补测连续域名水印和栏目名中的 TV 数字，修复前两例失败，修复后通过。
- 在隔离 PostgreSQL 验证定向复查与长短号排队互斥。全量 `go test -p 1 ./... -count=1`、四包定向竞态、`go vet ./...`、`golangci-lint` 本次服务包增量检查通过。部署前只读试算全部 11,259 条，16 条识别为 15 个键，其他键无变化。14 条直接匹配文件名，2 条双番号保留选源保护。未跟踪的 `docs/examples/` 不纳入。待上线后限定这 16 条复查。

## 2026-12-26 16:59 +0800 LTX 番号识别回归用例复现
- 在 `internal/services/av_numbers_test.go` 覆盖 16 个目录原号、带域名前缀的文件名、年份日期、格式噪声、超长号、双番号与历史发行键。修复前运行 `go test ./internal/services -run '^TestAVCatalogueSerial' -count=1`，16 条全部识别为空，双番号也会漏识别一方。
- 同批的长短号 LUXU-1901 片名、日期、演员相同，沿用已有系列映射在新识别的年份形短号上补足查重前缀，站点检索仍用原号。待验证新旧键边界及去重。

## 2026-12-26 16:57 +0800 LTX 未识别番号修复与定向复查方案
- 家用服务器只读核对得到 28 条待确认。其中 16 条尚无检索键，10 条属于已知系列四位号，4 条是尾四位像年份的五位号，2 条为 GETCHU 七位号。另 12 条已有 15 个候选，保留原决定、版本与候选。记录原始匹配快照与任务总数作部署前后比对。
- 调整 `internal/services` 番号识别并补回归测试，同步 `CONTEXT.md` 和 `plan.md`。先用全部 16 条及日期、画质、错号反例验证。核对带前缀与短号重叠的处理边界，保留清单原号。部署后只对核实过的 16 条重跑片库查重，检查原 12 条、已有播放源、任务数、健康和两项自动入盘开关。

## 2026-12-26 16:14 +0800 完成工单 19 家用服务器真实联测
- 更新 `.scratch/ltx-catalogue-115/issues/19-end-to-end.md` 与 `.scratch/ltx-catalogue-115/验收记录.md`。部署 `c4e3e19` 后，ED2K 单条补译通过。两个样本均完成 115 目标核验、纯云端播放关联、JAVStash 单站资料和两字段自动采用，合计两次下载尝试与两次刮削。磁力目录内四个未选文件保留。
- 实际观众接口核对匿名拒绝、登录后列表取流、首片解码、续播 23 秒与刷新后中文资料。临时测试普通账号、观看记录与刷新会话已清理。复核两个入盘开关均关闭、历史名额占用 0、服务健康。真实服务验证范围及隔离用例区别已写入验收记录。

## 2026-12-26 16:10 +0800 LTX 自动翻译保留已核验演员原名
- 更新 `internal/services` 的翻译结果、正文和编号校验、自动翻译缓存及回归用例，同步 `CONTEXT.md`。翻译器记录自己还原的假名姓名，LTX 核对出现次数后单独检查其余正文和整段编号。手动翻译不变。
- 修复前合法姓名用例失败，修复后 5 组用例通过。使用临时 PostgreSQL 运行 `go test -p 1 ./... -count=1`、`go vet ./...` 以及云盘、仓储、接口、服务四个包的 LTX 和 HY 竞态用例均通过。待部署并复验真实补译及播放。

## 2026-12-26 16:06 +0800 LTX 真实联测发现演员原名导致中文译文被拒
- 两个手动来源已各入盘一次且各自完成播放关联与 JAVStash 刮削，磁力样本两字段自动采用。ED2K 的 HY-MT 译文在还原合法演员原名后被 LTX 再次判为含假名。分别重放两字段，仅完整原名含假名，其他正文均无假名。
- 在 `internal/services` 增加针对演员原名回退、正文残留假名及错号的测试，在受保护演员名还原前核验中文正文。保持内容缓存隔离和人工翻译行为，验证后重新部署，仅补译同一条记录。待验证普通观众鉴权播放、刷新和临时测试会话清理。

## 2026-12-26 16:00 +0800 LTX 工单 19 家用环境联测方案
- 发布已验收代码并核对迁移、健康和首轮同步，历史补录与新增自动入盘均保持关闭。限定 ED2K、磁力各一条，先复核资料和已有影片，再从正常工作流入盘。检查真实目录、正片、鉴权取流、固定来源与中文落库，不在文档写入云盘标识、原始链接或凭据。
- 涉及 `.scratch/ltx-catalogue-115/issues/19-end-to-end.md`、`.scratch/ltx-catalogue-115/验收记录.md` 和 `plan.md`。家用服务健康，首轮同步成功，实盘链路待核实。

## 2026-12-26 15:50 +0800 LTX 服务端、管理端和完整隔离验收
- 完成 `internal`、`main.go`、迁移 0079 与 0080、`admin-web/src`、`CONTEXT.md`、`plan.md` 和本地 19 张工单。版本冲突需选源，目录扫描单列阶段，管理员与观众沿用现有鉴权路由。HTTP 集成用例从管理员发起同步到同一影片的中文详情和鉴权视频分片，并保留收藏和进度。
- 临时 PostgreSQL 16 与 Redis 7 套接字环境下，`go test -p 1 ./... -count=1`、四个包 36 项 LTX 定向竞态测试与 `go vet ./...` 通过。跨日、鉴权和并发用例补充断言后三轮竞态复验通过。单独实测公开清单，11,259 条历史、11,242 个查重编号，空库 16 条需核实。管理端 `npm test` 94 个文件共 1,157 项通过，`npm run build` 通过并保留体积提示，模拟接口和无声 HLS 完成浏览器验证。
- 分开提交后端、管理端和工单记录。保留既有未跟踪目录 `docs/examples/`，不修改手机或 TV 工程、不部署、不连接正式库。真实 115、JAVStash、翻译及部署机联测保留在工单 19。

## 2026-12-26 15:35 +0800 LTX 跨日、并发与播放验证
- `internal` 的预约、查重、来源切换、云盘复核、资料补排、普通入口隔离和管理端权限补齐。复核纠正手动标识跨状态后绕过名额、补译前置、原号修改、缓存上下文与未提交来源撤回。调整旧 AV 回滚测试，按依赖顺序移除 0080、0079 后再回滚 0062。目录每日检查默认北京时间 09:00，自动入盘默认关闭。
- 隔离库 35 条基线、两日补录、3 条新增优先、当日额度受阻恢复、112 条新增及重启、手动自动竞争、首选 ED2K 失败切磁力、既有播放源复用、人工过期保护与原文补译通过。模拟 115 返回首个分片，FFmpeg 可解码无声测试图。Go 首轮全量通过，新增的角色与匿名接口测试通过。待最终回归、竞态、管理端构建与工单逐条记录。

## 2026-12-26 15:23 +0800 LTX 单条入库、固定站点与翻译恢复
- 接通 `main.go`、管理端专属路由、`internal/cloud`、`internal/services` 和 `internal/repository` 的目录核实、云端扫描、发布、人工决策、JAVStash 任务和字段译文。独立检查后修复旧执行者写回、未提交任务重启后绕过暂停和间隔、未知结果换源、人工重试受自动化开关阻挡等问题。
- 公开上游快照通过本机代理在隔离数据库建基线，11,259 条均为历史，今日新增 0。模拟 115 的单文件和嵌套目录发布、固定站点、标题成功与简介失败后单独补译、人工锁定和隔离库 LTX 服务及仓储测试通过。待补全跨日、冲突、权限与前端回归。

## 2026-12-26 15:09 +0800 LTX 资源核对与调度首轮验证
- 先复现管理端缺少 LTX 请求模块、服务端缺少任务来源与覆盖率、调度方法。新增 0079 目录与 0080 独立进度、任务来源、选片依据和尝试记录，通用队列排除 LTX。对接 `internal/models` 和 `internal/repository` 的号码核对、已有关联、队列占额及认领。
- 本机临时 Unix 套接字 PostgreSQL 16 隔离库的已有播放入口、LTX 来源隔离、35 条覆盖率和 30 个历史名额测试通过。待接通人工确认、实际发布和资料队列，并复验完整链路。

## 2026-12-26 14:59 +0800 按 19 张 LTX 工单开始并行开发
- 并行推进 GitHub 网络与快照、115 专用目录、管理端入口，随后按依赖接通资源查重、云端发布、JAVStash 与翻译、异常保护和新旧队列。涉及 `internal`、`main.go`、`migrations`、`admin-web`、技术沉淀、计划与工单。复用现有播放契约，目标目录固定，自动入盘需管理员在设置中启用。
- 先写定向失败用例，使用本机隔离 PostgreSQL、模拟外部服务验证权限、回退、重复保护及完整流程。最后运行 Go 和管理端回归与构建、独立审查和逐项复核。不接入正式库，不修改已有 `docs/examples/`。真实 115 成片联测单独记录。

## 2026-12-26 14:55 +0800 发布 19 张 LTX 资源库开发票据
- 在 `.scratch/ltx-catalogue-115/issues/` 按已确认的编号发布 19 张 `ready-for-agent` 票据，合计 106 条验收条件。01、02 可独立开始。13、14 分别验收中文自动采用与按字段补译，19 区分隔离验收及真实 115、JAVStash 和翻译服务联测。
- 已逐项核对 26 条直接依赖和 71 个链接，无循环、冗余前置或断链。前 18 张覆盖全部 44 条用户故事，末张覆盖 10 步主验收。中文编码、父规格原文和历史计划已检查。仅发布文档，未实施功能或执行联测。

## 2026-12-26 14:48 +0800 规划 LTX 资源库与 115 自动入库票据拆分
- 用户已确认 19 张票据的粒度及直接依赖。在 `.scratch/ltx-catalogue-115/issues/` 按前置顺序发布独立的中文票据，附用户故事、可观察的验收条件、双向依赖链接和父规格。01 同步网络与 02 专用目录可立即开始，08 打通单条 ED2K 播放，19 汇总完整验收。
- 待核对依赖、入口、链接、44 条故事和 10 步验收覆盖、中文编码、父规格和历史计划。本次只拆分票据，不实施功能或发起联测。

## 2026-12-26 14:45 +0800 发布 LTX 资源库与 115 自动入库中文规格
- 在本地议题库发布 `docs/wayfinder/tickets/ltx-catalogue-115.md`，标为 `ready-for-agent`。以同号已关联跳过、历史每日最多启动 30 个不同番号为默认口径。新增全部排队，手动及自动发布都限定目标目录，按 JAVStash 原文自动翻译标题与简介，保留人工锁定和播放可用性。
- 已核对票据元数据及唯一标识、7 节正文、44 条用户故事、10 步主验收、6 个表格、中文编码与计划历史。仅修改规格和 `plan.md`，未执行应用构建、真实入盘、刮削或翻译联测。

## 2026-12-26 14:37 +0800 规划 LTX 资源库、115 播放关联及自动中文翻译规格
- 按本地议题库惯例在 `docs/wayfinder/tickets/ltx-catalogue-115.md` 编写一份中文规格，沿用 `ready-for-agent` 标签。明确全量快照的增量识别、同号查重、历史每日 30 个与新增分流、固定目录、磁力选片、人工核对、JAVStash 单站刮削与标题和简介自动翻译。
- 已核对上游快照、现有云端片源和发行资料流程。用户确认以管理端同步到现有播放页可播且展示中文资料为主验收流程，外部依赖模拟测试与受控实测分开。待核对票据结构、业务边界、验收步骤、中文编码和计划历史。本次只发布规格。

## 2026-12-26 10:16 +0800 完成整批与单组智能标题的工作台验证
- `ArchiveTitleSuggestions.vue` 支持筛选建议、分组修改统一标题、逐项换模式、分页核对和停止千问复核。`ArchiveImportWorkspace.vue` 将整批及单组入口接入工作台版本检查、保存和上一次撤销。补齐长编号、录屏、站点标记、混合编码和数据库冲突测试，更新设计文档及 `CONTEXT.md`。
- 管理端 92 个测试文件、1138 项通过，含 28 项标题规则测试，生产构建通过并保留体积提示。隔离页面验证了跨页编辑、待定项模拟复核、空值阻止保存、本组保存与撤销。对比请求确认只调整选中的三份标题配置，说明、组配置和另一组文件保持原值，原有合并请求仍正常。
- Go 初次全量运行在未涉及的 `TestArchiveConcurrentWorkCleanup` 创建临时目录时失败，独立复跑 10 次均通过。隔离 PostgreSQL 下 `go test -p 1 ./... -count=1`、标题定向竞态测试及 `go vet ./...` 通过。混合组标题保存、旧版本冲突与撤销均已验证，入库作业为零。环境未安装 `golangci-lint`。只提交标题功能、测试及说明，保留原有未跟踪目录 `docs/examples/`。未联调真实千问，未连接正式批次、部署或入库。

## 2026-12-26 10:04 +0800 完成标题判定与可选的千问复核
- 先验证新增的管理端测试缺少 `archiveTitles` 模块、Go 测试缺少 `reviewTitles`。补齐管理端文件名清理、同组同类型尾号比较、显式配置保护、按有效标题生成最小差异及对应单测，23 项通过。
- `archive_organize.go` 在同一只读快照中按 `title_file_ids` 读取待核对文件，新增 `archive_organize_titles.go` 复用现有推理通道并校验受限枚举。Go 模拟本机模型测试通过。待接入预览与草稿保存并验证整套流程。

## 2026-12-26 10:01 +0800 为已分组的压缩包媒体增加逐文件标题推荐
- 在 `admin-web/src/views/ArchiveImportWorkspace.vue` 提供整批与本组入口，复用有效标题解析和有版本、任务游标保护的草稿保存与撤销。新增独立预览组件与标题判定函数，按当前虚拟文件名、同组命名规律区分统一标题、按文件名、待复核。保留单文件手动标题、说明与其他配置，跳过未分组、排除、处理中的组及非待入库文件。
- 沿用 `internal/services/archive_organize.go` 的只读预览和本机千问通道，仅应用户点击复核不确定的文件，限制数量与返回值。模型不生成新标题。先写管理端与 Go 定向测试，再验证保存、撤销和异常分支，运行相关构建与回归。同步 `CONTEXT.md` 和设计文档，不部署、不执行入库。

## 2026-12-26 09:53 +0800 验证智能整理按媒体类型选择已有合集或跳过新建
- 修正 `ArchiveCollectionPicker.vue` 展开下拉框时重复发起检索的问题，空结果或接口失败时保持下拉框可见。统一 `ArchiveCollectionSuggestions.vue` 的勾选与高亮状态，`archiveCollections.js` 只统计通过完整校验的分组。已更新 `archiveCollections.spec.js`、`CONTEXT.md` 和 `docs/design/2026-12-25-archive-classification.md`。
- 管理端 `npm test` 共 91 个文件、1110 项通过，`npm run build` 通过，保留包体积提示。隔离浏览器验证选择、分页、空结果、失败重试、跨页禁用新建及新建确认清单。模拟接口核对双侧复用、单侧跳过和仅合并三次保存的请求，空操作关闭无写入。未连接正式批次，未部署或入库。

## 2026-12-26 09:41 +0800 分离选已有、新建和跳过的显示及提交行为
- 定向测试先复现 7 项失败，原来只保存一段文字，无法区分搜索意图和新建意图。将视频和图片的选择各自保存为处理方式、已有选项与新建名称，按明确方式提交。8 项规则测试通过。
- 在 `ArchiveCollectionPicker.vue` 中提供按类型独立搜索、分页、重试和跳过入口。`ArchiveCollectionSuggestions.vue` 新增全页不新建选项，跳过全部配置后可仅合并或关闭，沿用 `ArchiveOrganization.vue` 的原有保存与关闭流程。生产构建通过，待检查交互和最终请求内容。

## 2026-12-26 09:38 +0800 为智能整理的合集配置增加明确的选择方式
- 原有智能整理通过名称自动判断新建或复用，搜索文字也可能变成待建名称。计划在 `admin-web/src/components/ArchiveCollectionSuggestions.vue`、`archiveCollections.js` 及其测试中为每组视频、图片分别提供「选择已有」「新建合集」「不创建」，支持整批不新建。保留默认合集、已有配置和标签，全部跳过时允许仅合并或直接关闭。
- 复用管理员视频和图片合集检索、工作台保存接口。按编号复用已有合集，只为明确新建的项提交名称。先验证模式切换、部分跳过和空变更，再运行管理端测试、生产构建和隔离页面验证。不修改正式批次，不执行入库。

## 2026-12-26 09:14 +0800 完成 TV 聚焦反馈复验
- 全量单测首次运行发现 TvTypographySpecTest 要求在 TvShellApp.kt 显式注入电视字体。将 TvTheme 移到该入口并同步 TvFocusSpecTest，保留原有字体约束，AppChrome.kt 无最终改动。CONTEXT.md 记录默认蒙层与自定义反馈的边界。
- 复跑 :tv-app:testDebugUnitTest，125 个测试套件共 593 项全部通过，无跳过。未连接电视，尚未真机目测。按 TV 模块要求跳过 APK 构建与发布。

## 2026-12-26 09:10 +0800 统一 TV 聚焦绘制并补齐独立控件反馈
- core/ui/AppChrome.kt 新增 TvTheme，TvShellApp 包住连接、配对、目录与播放器。使用 Material 3 的 LocalRippleConfiguration 关闭系统聚焦和按压状态层。TvIconAction 支持禁用，TvRemotePlaybackScreen、TvDramaCatalog 与 AvExtras 复用 TV 按钮，TvDramaPlayerScreen 的选集及倍速保留手写描边且关闭默认阴影。TV 版本更新至 0.1.172。
- TvFocusSpecTest 新增两项检查，改动前均失败。接入主题和自定义按钮后，焦点、按钮、海报墙与投放的 44 项定向单测通过。

## 2026-12-26 09:08 +0800 规划移除 TV 端默认聚焦蒙层
- 检查 android-tv-app 的 TvShellApp、共享按钮、目录、播放器、设置与面板，确认 Material 3 主题向 clickable、selectable 和 toggleable 提供默认水波纹。计划在 TV 主题统一关闭这层绘制，保留 A 版手写的缩放、描边、选中色和按压反馈。
- 先新增焦点样式回归检查，再为仅依赖默认反馈的图集、短剧分页和投放按钮补齐自定义提示，更新 TV 版本、CONTEXT.md 并执行定向与完整 TV 单测。按模块约定不构建 APK。

## 2026-12-26 03:44 +0800 验证 TV 全景影院 A 版并收口提交
- 新增 TvSavedVideos 电影片单与短视频收藏，按类型过滤混合分页。TvShellApp 统一浏览区比例，TvFocus 支持交互节点接管焦点，短视频支持长按确定，短剧选集内可调倍速。TvLongFormMedia3Player 与播放面板读取真实章节和文字对白，补齐定位、搜索隔离、合集跨行及收藏选片测试。技术约定追加至 CONTEXT.md。
- TV 工程 :tv-app:testDebugUnitTest 通过，包含原生 Kotlin 编译与 125 个测试套件共 591 项，零跳过。git diff --cached --check、改动范围与 UTF-8 检查通过。未连接 adb 设备，尚未真机检查画面、按键和媒体解码。按模块规则跳过 APK 构建和发布，仅提交 TV 工程与根级两份记录，保留原有 docs/examples/。

## 2026-12-26 03:35 +0800 串联短剧、片库与真实播放操作
- 在 TvDramaCatalog、TvDramaPlayerScreen、TvRoutes、TvShellApp 等接入短剧联动预览与跨页选集，18+ 片库保留完整海报模式，合集目录改为三列带叠层的封面，保留队列上下文。短视频支持菜单操作、喜欢、收藏及单条循环。
- TvLongFormPlaybackChrome、TvLongFormMedia3Player 与会话策略接入预览确认、倍速、预计结束时间和按账号保存的收藏时刻。短剧、片库、长视频定向验证通过。首次全量测试 587 项中两项发现旧圆角和启动底色约束，对齐窗口、图标、横幅及测试后全量通过。

## 2026-12-26 03:26 +0800 接入全景首页、横向顶栏和混合续播
- 调整 core/ui/AppChrome、共享按钮和 feature/tv/TvCatalogScreen、TvHomeNavigation、TvPresentation、TvCatalogViewModel、TvRepository、TvSeriesCatalog 等。顶栏与内容使用上下切换，片单复用电影收藏，电影与电视剧交替展示，短剧精选单独取数，取消首页成人货架。版本更新至 0.1.171。
- 先修改导航和色彩测试，首次因顶栏方法尚不存在失败。补齐顶栏并恢复设置面板所需实验 API 标记后，首页、电影续播、色彩对比度与焦点定向单测通过。

## 2026-12-26 03:19 +0800 规划 TV 原生 A 版全景影院改版
- 在 codex/tv-luma-a 分支对照原型 e02c077 的 A 版，将 android-tv-app 的首页、短剧、短视频、18+、合集及长视频播放控件串联。采用全景片头、横向顶栏和薄荷色焦点，沿用真实目录、账号、播放与返回栈，保持 18+ 内容独立。
- 先调整导航及交互测试，分区修改 feature/tv、core/ui 与 TV 版本文件。计划跑 TV 定向和完整单测，检查差异与编码，按模块约定跳过打包发布。当前无已连接的 adb 设备，真机验收待补。

## 2026-12-26 01:43 +0800 验证字幕标识、来源区分与直接管理
- 隔离 PostgreSQL 下 go test -p 1 ./... -count=1、go vet ./...、分集和字幕生命周期定向竞态测试通过。管理端 91 个测试文件共 1106 项通过，生产构建通过。已核对部署机迁移版本为 0077，服务健康。
- 提交限定于管理端字幕组件、电影和电视剧视图及测试，服务端字幕与列表接口、迁移 0078、CONTEXT.md 和 plan.md。保留原有 docs/examples/。按用户要求推送部署，跳过 TV 构建。

## 2026-12-26 01:43 +0800 接入电影与分集的字幕摘要和覆盖筛选
- 迁移 0078 将按需探测数量保存在当前 115 来源，按视频和绑定信息校验迟到写入。internal 的模型、查询、字幕服务和管理接口返回来源、缓存格式、扫描状态，整剧按已就绪可播分集去重统计。
- admin-web 共用字幕标识并直接打开管理，增加缺字幕筛选、分季覆盖和批量补齐。初始测试因缺少字段和组件失败，定向测试实现后通过。修正详情标签页测试并保留默认编辑入口验证。

## 2026-12-26 01:37 +0800 规划后台字幕标识、覆盖率和批量补齐
- 电影表格及卡片与可播分集共用可点击标识。区分 115 外挂、本地上传、内嵌探测及 SUP。按可播放集统计整剧和分季覆盖，支持筛选缺失和批量补齐。只保存按需探测结果，列表不访问网盘。
- 涉及 internal、迁移、admin-web、CONTEXT.md。先测状态、来源、换绑与覆盖口径，再执行隔离库和管理端验证。推送家用部署机并核查健康和镜像，跳过 TV 构建。

## 2026-12-26 01:24 +0800 完成连续全零视频包拦截和重试验证
- 仅纳入 pkg/ffmpeg/source_check.go、internal/services 的 compression.go 及其测试、internal/queue 的 tasks.go、transcode_publish.go 及其测试、CONTEXT.md 和 plan.md，排除原有 docs/examples/。
- 设置本机隔离库 TRANSCODE_TEST_DSN 后 go test ./... -count=1、go vet ./...、队列和媒体定向竞态、格式与差异检查通过。未安装 golangci-lint。两次导入每对原件抽取的 9 个正常包逐字节相同，缺失区域也一致。未找到关联云端原件或同名就绪副本，仍需完整来源。临时程序已清理，未更改线上数据或部署。

## 2026-12-26 01:23 +0800 提前识别源片连续全零视频包并限制队列重试
- pkg/ffmpeg/source_check.go 少量抽读本地 MOV、MP4，遇到全零块后按主视频包位置核实，internal/services/compression.go 在编码前拦截。internal/queue 的 tasks.go 和 transcode_publish.go 仅在确认原件缺失且状态持久化成功时停止自动重试。
- 修改队列与服务测试覆盖失败写库、重新上传、合法填充、非零损坏和剪辑校验。隔离 PostgreSQL 定向与竞态验证通过。部署机临时程序只读抽查 44512、44514、45707、45742，四份均确认缺失，每份检查耗时约 0.21 至 0.26 秒。

## 2026-12-26 01:19 +0800 隔离队列复现缺失数据仍反复执行
- internal/queue/transcode_publish_test.go 使用索引保留、后半段置零的真实 MOV 验证失败状态、原件保留和自动重试，另用带容器填充的完整片源模拟替换与手动重试。
- 本机临时 PostgreSQL 下 TestTranscodeMissingPackets 按预期失败，抽查返回 183，队列仍会重试。待实现提前检测与停止重试条件。

## 2026-12-26 01:18 +0800 排查 12 月 25 日以来转码重复失败并计划提前识别原件缺失
- 8 条失败来自两份重新导入的 MOV，每份执行 4 次。与 23 日原件的连续零字节区间逐一相同，当前文件哈希均与各自入库记录一致。对原件按视频轨定位，存在连续全零的完整 HEVC 包，相关区间严格解码失败。
- 拟在 pkg/ffmpeg 和 internal/services 对 MOV、MP4 的 AVC、HEVC 正片抽查数据包，确认连续全零包时保留原件并提示更换片源。internal/queue 在失败状态成功落库后仅对该确定性错误跳过自动重试。待验证正常片、容器填充、剪辑、真实损坏源及本机隔离队列测试。

## 2026-12-26 00:47 +0800 完成 115 字幕管理与原画内嵌选轨的隔离验证
- admin-web 电影与分集新增字幕管理、整季匹配、候选与扫描提示。TV 即使在线流缺少内嵌轨道也可从字幕菜单切原画，同语种换集优先恢复轨道类型。补充 internal、pkg/ffmpeg、TV 测试与 CONTEXT.md。
- 隔离 PostgreSQL 全量 Go 测试、go vet 和定向竞态检查通过。生成 PGS 校验显示、清屏和回退，合成双字幕 MKV 完成探测与提取。管理端 1103 项测试与生产构建、TV 583 项单测通过。未打 TV 包，未访问真实 115 或电视，未部署。

## 2026-12-26 00:37 +0800 接入字幕缓存、源文件探测与 TV 播放
- 新增迁移 0077、internal/cloud、repository、services 和 handlers 字幕链路，覆盖目录候选、后台关联、解绑隔离与管理员按需探测。文件头最多读取 12 MiB，完整提取限 128 MiB 以内的小文件，大文件走 TV 原画选轨。
- TV 0.1.170 接入 Media3 字幕轨、SUP 索引与位图解码、遥控器调整。服务层与接口测试通过，TV 单测和管理端接入进行中。

## 2026-12-26 00:24 +0800 规划电影与分集的 115 字幕关联和 SUP 播放
- 保留单文件播放，字幕作为独立轨道。管理端补网盘选择、自动匹配、本地上传和分集管理，服务端缓存字幕并限制来源和体积。TV 处理带时间戳的蓝光 SUP、内嵌轨道与字幕调整。
- 涉及 internal、admin-web、android-tv-app、迁移和 CONTEXT.md。先做匹配、位图时间轴及关联测试，再跑隔离库、管理端与 TV 单测。遵循约定不构建 TV 安装包，不访问真实网盘或部署。

## 2026-12-25 23:13 +0800 暂缓 FansDB 接入，等待邀请码
- 用户确认优先考虑 18+ 片库中 OnlyFans 和 Fansly 的视频与创作者资料，收到邀请后再评估接入。下方为备选方案，尚未实施。
- 仅保留 plan.md 记录。初步测试已确认当前缺少对应来源与预览入口，已撤除临时测试并停止隔离库。无业务代码、配置、迁移、正式数据或部署变更。

## 2026-12-25 23:10 +0800 为 18+ 片库补充 OnlyFans 和 Fansly 视频及创作者资料
- 在管理端手动刮削为已就绪的本地和 115 影片增加可选 FansDB 来源。按场景、片名或平台账号只读查询，沿用候选缓存、同发行核对、字段保护。区分发布账号与出演者，按来源身份核对后再补入演员库，避免跨站误合并。无密钥不访问 FansDB，不改后台默认策略或客户端。
- 影响 main.go、.env.example、internal 的配置、资料、刮削和确认逻辑、admin-web 与技术文档。先用模拟 GraphQL 和前端规则测试复现缺口，再用隔离库验证保存与身份冲突。待邀请通过后才能验证真实收录与接口。保留已有 docs/examples/。

## 2026-12-25 19:07 +0800 完成智能整理专属合集功能验证
- 启用本机隔离 PostgreSQL 执行 `go test -p 2 ./... -count=1`，整理、工作台处理器与配对判定的定向竞态检查、`go vet ./...`、`go build ./...` 均通过。管理端 90 个测试文件共 1103 项通过，生产构建通过，仍有原有的大文件提示。
- 已核对后端、管理端、相关测试、设计文档和技术约定的编码、链接、格式及提交范围。临时联调程序和隧道已清理。未改正式草稿、未在正式库创建合集、未执行入库，未发布本次增强。保留原有未跟踪的 `docs/examples/`。

## 2026-12-25 19:07 +0800 完善整批推理、目录主题保留及重复配置保护
- 在整理服务、管理端组件和工作台规则中按文件名词干频次选样，保留上级来源和多层子主题。可串行分析剩余分组、随时停止，跳过勾选和编辑项。已分配给其他组的专属合集不可重复分配，移回普通组时按快照判断需补齐的配对。已同步 `CONTEXT.md` 与 `docs/design/2026-12-25-archive-classification.md`。
- 两轮只读整包预览耗时 93.53 秒和 89.54 秒，五个大目录的判断一致。模拟合并后 29 组均有建议，无重名。第二轮 22 组沿用原建议名，9 组有标签候选。草稿版本 3，前后草稿摘要和作业计数一致，千问已卸载。浏览器用隔离库验证逐页分析、合并、复用视频合集、新建图集、名称回显及单步撤销，零入库作业。

## 2026-12-25 18:58 +0800 贯通合集预览、同名复用及分组草稿保存
- 更新工作台预览与保存处理器、整理服务、合集仓储和管理端弹窗。复用原有合集及视频标签搜索，保留 ZIP 模板、既有组配置和单文件覆盖。新建合集与更新草稿在同一事务中提交，按勾选范围处理。工作台返回已配置的合集名称，避免编辑时只显示编号。
- 已在隔离库验证重复名称导致整笔回滚、错误类型与无效标签被拒绝、分组配对和撤销。浏览器发现千问润色可能错过已有同名合集，已优先匹配原目录规则名。已收紧多层来源与主题校验，正在用只读连接分批复核整包建议。

## 2026-12-25 18:44 +0800 按真实目录和文件名补充归属判断
- 扩展工作台预览和保存参数，复用合集创建逻辑与已有上传模板。已补充隔离库测试，先复现缺少配置建议与保存参数的编译失败。在作业快照记录共用目标，分别处理共用与专属合集关系。
- 依据补充要求，给本机模型提供清理过的虚拟目录层级和分类型代表文件名，让模型从真实上级目录中选择归属，结合主题生成合集名称并挑选已有标签。预览展示目录依据，模型输出不能移动原文件。待验证同源图片与视频、嵌套主题、混合来源及异常回答。

## 2026-12-25 18:42 +0800 为智能整理增加分组专属合集、共用合集与标签复用
- 在工作台原整理预览和草稿保存接口上扩展两步流程。先选分组，再为合并后的组或保留的各组配置目标。沿用现有合集、标签搜索与创建逻辑，提供同名复用、编辑、按页本机千问优化与逐组确认。默认合集和原有配置保留，标签只可追加已有词。预览不创建记录，确认后的创建与草稿保存同事务，撤销只还原草稿。
- 影响 `internal/services`、`internal/repository`、`internal/handlers`、`admin-web` 和相关文档。智能配置的组区分共用和专属合集配对，避免把某组的图片扩散至其他组。保留旧草稿、旧作业与普通分组的既有语义。计划在隔离 PostgreSQL、浏览器和本机模型验证，不改正式批次、不执行入库。

## 2026-12-25 16:45 +0800 工作台智能整理初版验证完成
- 在目录与媒体类型不符时转为复核。管理端明确标记千问和规则的分歧，补充分组成员计数。工作台接口、服务配置、管理端、配套测试、`CONTEXT.md`、`docs/design/2026-12-25-archive-classification.md` 与本记录纳入提交。保留原有未跟踪的 `docs/examples/`。
- 两次使用只读连接和部署机千问预览真实清单，用时 10.07 秒和 9.63 秒。规则保留 A、C，允许分别合并 B、D，复核 E。千问两次均建议另核对 D。清单和草稿摘要未变，版本 1、32 组、零作业、零已处理，模型已卸载。未部署应用、未提交入库。
- 已验证 `go test -p 2 ./... -count=1`（启用本地隔离工作台数据库）、工作台接口及整理服务定向竞态检查、`go vet ./...`、`go build ./...`。管理端 89 个测试文件共 1098 项通过，生产构建通过并有大文件提示。浏览器回放 1440 与 390 像素宽度下的取消、筛选、勾选、意见分歧、应用、撤销、规则回退和冲突处理。已核查编码、文档相对链接与差异。

## 2026-12-25 16:40 +0800 完成工作台智能整理预览、应用和撤销链路
- 在 `internal/services/archive_organize*.go` 和工作台处理器增加只读预览、匿名目录摘要和本地千问调用。保存时在原有批次锁内重算选中项。通过 `internal/config`、`main.go` 和 `.env.example` 配置本机端口。在 `admin-web` 增加逐项勾选、筛选、合并前后统计、缺失合集提示、取消分析和单步撤销。
- 先补规则与选择测试，再运行定向测试和管理端构建。独立 PostgreSQL 样例的 745 个文件从 32 组变为 29 组，撤销后 32 组，作业数为零。浏览器回放验证取消、选择、保存、撤销和冲突。首次模型调用超时，缩短输出并明确介质和主题区别后样例五项吻合，用时 10.10 秒。待复核实际批次、异常响应和全量回归。

## 2026-12-25 16:27 +0800 开发压缩包工作台智能整理初版
- 按 12 月 25 日的分类试验，在 `internal/services`、`internal/handlers` 和 `admin-web` 增加手动预览和逐项采纳。按一级虚拟目录汇总，程序核对重复候选、介质目录、配置和人工调整，部署机本地千问提供第二意见。模型不可用时保留规则预览。只合并明确选定的同配置自动组，其他保持不动，允许在后续编辑前撤销。
- 预览不初始化或保存草稿，推理不持有事务。应用沿用保存事务，复核版本、进度、解压编号和成员资格。无自动入库、部署、建合集或 App 修改。计划检查规则、模型异常、隔离数据库、管理端交互与构建，更新 `CONTEXT.md` 和设计文档。

## 2026-12-25 16:15 +0800 完成部署机千问分类和局域网播放对照
- 在 `docs/design/2026-12-25-archive-classification.md` 补充实际 MLX 版本、四种分类输入、顺序敏感性、推理耗时、峰值内存和播放对照。目录摘要方案七轮共 31/35 项吻合预期。五轮 60 秒实时解码、300 次区间读取和两组六次起播完成。正式测试前首次探测的一次 503 单独记录。
- 清单、草稿摘要与版本未变，作业及已入库文件均为零。模型已卸载，独立本地服务与模型文件保留，测试程序和试验缓存已清理。文档相对链接、样本及成本计算、编码和差异检查通过。本次未修改应用代码，未验证实体设备、4K 或并发转码。

## 2026-12-25 16:07 +0800 复核本地分类与播放并行时的行为
- 按要求在家用部署机隔离部署千问 3.5 4B，仅读取待入库批次清单。实际拉取的是 MLX 量化版本。整包直接推理两次都误合并了多主题目录，接下来验证分开输入的效果。
- 拟将影响选型的实测结论补入 `docs/design/2026-12-25-archive-classification.md`。正在比较局域网播放解码、随机区间读取和系统资源，完成后再核对批次、草稿、作业、服务及文档。

## 2026-12-25 15:35 +0800 补充本地分类模型的容量评估
- `docs/design/2026-12-25-archive-classification.md` 记录家用部署机 66 秒内 7 次采样、现有翻译服务用量和低峰试跑建议。采样期间无新增换出，未用内存约 678～763 MiB。尚未验证加载分类模型后的峰值、推理速度或并发播放体验。
- 核对翻译健康状态、内存和交换单位换算、文档相对链接、编码及差异检查。只读采样未安装模型、调整系统服务或操作批次。仅改设计文档和 `plan.md`，无需构建。

## 2026-12-25 15:32 +0800 整理压缩包分类建议与模型费用
- 新增 `docs/design/2026-12-25-archive-classification.md`，区分五个一级目录与正式分组，记录重复副本、跨合集关联影响、预览与入库边界、按量估价及验证方案。仅记录建议，未改工作台或调用分类模型。
- 已核对 745 个文件和 32 个分组的汇总、重复份数、模型官方价格与费用计算，中文编码、仓库相对链接和差异格式检查通过。部署机资源评估待只读采样。

## 2026-12-25 15:31 +0800 记录压缩包智能整理方案并评估部署机余量
- 先在 `docs/design/2026-12-25-archive-classification.md` 汇总脱敏的批次分析、工作台边界、模型选择与估价，再只读采样家用部署机，区分现有负载、资源预算与待实测项。仅涉及设计文档和 `plan.md`。
- 待核对样本计数、官方价格及成本口径、相对链接、中文编码与差异。保留现有草稿和线上服务，不安装模型或改动部署配置。

## 2026-12-25 11:27 +0800 完成压缩包优化、巡检部署与主分支复核
- 家用部署机独立发布 0227c7c 和 fd302c9。核对 0076 迁移、两个索引、运行二进制、管理端静态资源、server 和 worker 状态、归档队列单并发、局域网与本机健康检查通过。唯一就绪批次保留，无执行中作业。部署机自动同步 GitHub 缺少凭据，镜像未更新，不影响本机服务。
- 定时任务使用签名后的服务程序，时间为每周日 04:30。手动触发 LaunchAgent 退出码为 0，与逐项复查的 65 个候选源文件、29229195407 字节完全一致。仅提供核对清单，未删除源文件。
- 本地主分支合并后，隔离 PostgreSQL 16 下 go test -p 2 ./... -count=1、go vet ./...、管理端 1096 项测试和生产构建通过。两项无关功能未随本次发布，既有 docs/examples/ 未纳入。此次合并仅包含已发布巡检实现、相关测试、部署文档和记录。

## 2026-12-25 11:26 +0800 验证服务只读巡检并准备单独发布
- main.go 新增 archive-audit 模式，internal/services/archive_audit.go 在两次只读事务之间扫描正式源文件目录，跳过近期变更、链接和已登记文件，数据库异常或无引用时停止。移除 scripts/archive-source-audit.py，go.mod 沿用原有依赖版本。更新 docs/家用部署机.md 与 CONTEXT.md。
- 新增 archive_audit_test.go。隔离 PostgreSQL 16 下定向竞态测试、go test -p 2 ./... -count=1、go vet ./... 和定时任务安装片段语法检查通过。仅提交上述文件及计划，待发布后按实际 LaunchAgent 入口核对数量、字节和退出码。

## 2026-12-25 11:24 +0800 改用服务自身的外盘访问权限执行每周只读巡检
- 0227c7c 发布后，Go 服务、独立归档消费者、管理端、迁移 0076 和健康检查通过。后台 Python 进程能以只读方式查库，访问 large 时返回 PermissionError 1，手动 SSH 的成功结果不能代替定时任务验证。已移除未生效的定时配置。
- 在 main.go 和 internal/services 添加只读巡检模式，沿用已签名的服务程序及其现有存储和数据库配置，替换独立 Python 脚本，保留人工复核边界。补充隔离库引用、链接和时间规则用例，更新 docs/家用部署机.md，待验证定时执行结果。

## 2026-12-25 11:20 +0800 完成归档队列、工作台进度和只读源文件巡检的联调与复核
- main.go、internal/config、internal/queue 拆分归档消费者，internal/services、internal/handlers、admin-web 增加取消、故障恢复和增量进度。迁移 0076 只新增列与索引。独立复核发现入队超时可能误写失败，隔离库复现运行中、已完成和新尝试三种覆盖，改为匹配解压编号及排队阶段后更新。失败批次也无需反复读取完整清单。
- scripts/archive-source-audit.py、docs/家用部署机.md、CONTEXT.md 记录调度、恢复和只读核对方法。部署机两次只读巡检结果一致，包括 65 个待核对源文件，未进行删除。待单独发布并验证服务及定时任务。
- 隔离 PostgreSQL 16 下定向竞态测试、go test -p 2 ./... -count=1 和 go vet ./... 通过，管理端 89 个文件的 1095 项测试、生产构建及 Chrome 模拟接口验证通过。构建保留原有大分块提示。仅纳入归档相关代码、迁移、测试、文档与巡检脚本，排除本地主分支的两项未发布改动和 docs/examples/。

## 2026-12-25 11:05 +0800 完成解压执行保护与大批次处理首轮联调
- internal/services 的清单写入改为事务内 COPY，解决 3450 条及以上失败。补解同步草稿，修复已缺少节点的旧草稿。上传改同目录临时文件，视频直接查重、保存失败核查后补偿。上述红灯和隔离库生命周期用例复验通过。
- 解压器拆分为 archive_extract.go、archive_zip.go、archive_limits.go。原生 ZIP 可取消，明文填密码和真实加密批量解压定向测试通过。迁移 0076、internal/queue 和 main.go 实现解压编号、执行锁、中断恢复、独立队列及批次进度。待接入管理端、补充取消与增量测试、复核资源边界。

## 2026-12-25 10:59 +0800 复现解压任务的重入与删除冲突
- internal/services/archive_attempt_test.go 在本机独立数据库执行，重复消费已就绪批次触发 23505，解压中直接删除未被阻止。拟以数据库尝试编号、事务级执行锁及队列任务 ID 共同保护，同批次的新重试拒绝过期投递，取消完成前禁止删除。

## 2026-12-25 10:56 +0800 分阶段优化压缩包入库与解压
- 以部署版 02335d8 为基线，并行处理 internal/services 的清单容量、补解草稿同步、入库文件流转与失败补偿、解压兼容和容量预检。我负责批次任务的幂等、取消与中断恢复、管理端进度及增量轮询、巡检核验和整体集成。涉及 internal/queue、internal/handlers、main.go、migrations、admin-web、巡检工具、CONTEXT.md 与相关测试。保持正式源文件与解压目录相互独立，历史文件只预览，不自动删除。
- 待按模块复现并修复，在本机隔离 PostgreSQL 16 验证大批次、密码、嵌套、重复投递、重启和失败补偿，完成管理端测试与构建、Go 全量测试及静态检查。单独部署并复核，保留未发布功能及原有未跟踪目录。

## 2026-12-25 10:29 +0800 完成压缩包暂存清理部署及合并
- 部署机仅发布 02335d8，核对当前程序与构建产物一致，服务端和任务进程均在运行，部署机与开发机健康检查通过。两个压缩包目录均无孤儿批次，唯一在册批次的原包和解压目录正常。备份位于部署机 ~/deploy/ai-video-server/repair-backups/archive-empty-20261225-102748.tar.gz。部署钩子因缺少 GitHub 凭据未同步镜像。
- 合并回本地 master 后，隔离 PostgreSQL 的压缩包定向测试再次通过。仅纳入 archive_import.go、相关三个测试文件、CONTEXT.md 和 plan.md。原有 docs/examples/ 保持未跟踪。

## 2026-12-25 10:28 +0800 回收压缩包工作副本并清理部署机历史目录
- internal/services/archive_import.go 将单文件工作副本改为独占目录，只在共享批次目录为空时回收它。上传失败回收未登记的原包，批次删除后清理旧版暂存树。同步 CONTEXT.md 和压缩包测试。
- 隔离 PostgreSQL 16 下压缩包定向测试、go test ./... -count=1、go vet ./... 通过。并发复制与失败清理用例通过 50 轮竞态检测。
- 部署机先备份并校验目录与 Finder 元数据，再逐个删除 170 个无登记暂存批次和 1 个无登记原包批次，共 969 个目录、135 个 .DS_Store。暂存批次归零，唯一在册批次保留。待发布与复核。

## 2026-12-25 10:24 +0800 复现压缩包目录残留
- 新增 internal/services/archive_temp_test.go，扩展 archive_import_process_test.go、archive_workspace_integration_test.go。隔离 PostgreSQL 16 上定向测试按预期失败，确认上传中断遗留空原包目录、上传暂存未回收、复制或保存失败和入库成功均遗留工作目录、删除批次遗漏旧暂存目录。

## 2026-12-25 10:24 +0800 回收压缩包入库暂存目录
- 在部署版 915ed84 的独立工作区修复 internal/services/archive_import.go 上传、单文件入库和删除批次的暂存清理，补充测试、CONTEXT.md。避免将本地两项无关功能带到部署机。
- 待验证并发、成功与失败、历史目录和批次隔离。部署机只处理已确认无批次且无业务文件的历史目录，备份后清理并对照数据库复核。

## 2026-12-25 09:29 +0800 完成单个 AV 视频的合集选择
- `VideoList.vue` 与 `videoList.helpers.js` 支持回显、搜索、多选、清空和关闭提醒。单片编辑接口与仓储按变更更新合集，校验类型和冲突，维持封面规则。仅提交上述前后端实现、相关模型与测试、`CONTEXT.md` 和 `plan.md`，未纳入原有 `docs/examples/`。
- 隔离 PostgreSQL 16 上 `go test -p 1 ./... -count=1` 各包通过，单片编辑和 TV 合集定向复验、`go vet ./...`、管理端 1093 项测试和生产构建通过。构建仍提示已有大分块。Chrome 使用模拟接口验证停用回显、检索多选、关闭提醒、保存重开及清空请求。未部署。

## 2026-12-25 09:24 +0800 验证单片 AV 合集功能缺口
- 新增 `internal/handlers/av_collection_test.go` 单片读写用例与 `admin-web/src/views/videoList.helpers.spec.js` 勾选差异用例。旧接口未返回可选及已加入合集，前端缺少回显与增删计算，两项均按预期失败。
- 待实现详情选项、事务内更新和基本信息多选框，再复验。

## 2026-12-25 09:23 +0800 支持管理端单个 AV 视频选择合集
- 在视频管理的基本信息页加入可搜索的 AV 合集多选，回显已有关系和停用状态，支持清空并纳入未保存提醒。保持短视频合集、批量编辑和共享资料独立。
- 修改 `admin-web/src/views/VideoList.vue` 及辅助函数、测试，扩展 `internal/handlers`、`internal/models`、`internal/repository` 的单片详情与保存。在同一事务按变更增删关联，移出指定封面时恢复自动封面，更新 `CONTEXT.md`。
- 待用隔离 PostgreSQL 验证读写、回滚、并发变更保留及类型隔离，运行管理端测试、构建与 Go 验证。

## 2026-12-25 09:18 +0800 完成 TV 18+ 欧美列表及合集片名修复
- `internal/repository/tv_av.go` 将欧美片名与编号分开，缺少共享片名时回退原视频标题，两者均不可用时显示「未知片名」。搜索兼容片名、原番号和平台编号。仅提交该文件、`internal/repository/tv_av_test.go`、`CONTEXT.md` 和 `plan.md`，保留原有未跟踪目录 `docs/examples/`。
- 隔离 PostgreSQL 16 的 TV 片库和合集测试、`go test ./... -count=1` 与 `go vet ./...` 均通过。未修改客户端，未部署。

## 2026-12-25 09:17 +0800 复现 TV 欧美片名与搜索问题
- 在 `internal/repository/tv_av_test.go` 增加列表与合集用例。隔离 PostgreSQL 16 上的 `TestTVAVCardsPostgres` 按预期失败，列表返回平台编号或旧番号，搜索遗漏共享片名和被旧番号遮住的平台编号。
- 待分开展示标题与检索字段，复验两种平台编号和非欧美番号。

## 2026-12-25 09:16 +0800 调整 TV 18+ 欧美卡片标题
- 计划修改 `internal/repository/tv_av.go` 与同目录测试，让欧美影片优先显示刮削片名，缺失时使用原视频标题。保留日本和 FC2 的番号规则，平台编号仍可搜索。
- 待用隔离的 PostgreSQL 16 复现并验证列表、合集、搜索和标题回退，再运行 Go 测试并更新 `CONTEXT.md`。

## 2026-12-25 08:59 +0800 明确 TV 安装包由用户自行构建
- 按用户要求更新 android-tv-app/AGENTS.md，后续开发、验证与推送部署默认跳过 TV 安装包构建和发布。保留单元测试与版本号约定。
- 仅修改协作说明，已检查差异和中文显示。本次未构建或发布 TV 包。

## 2026-12-25 02:26 +0800 验证电影与电视剧详情的文字清晰度
- 在 1280×720 的 Android 15 模拟器上，用相同的本地样例分别打开 TV 0.1.168 和 0.1.169 的电影与电视剧详情。旧版电影面板整块模糊，新版标题、简介、演员及操作按钮清晰。电视剧详情两版截图逐字节相同，主演和选集均清晰。
- 已在 CONTEXT.md 记录模糊范围和截图测试方法。移除临时样例后复验 TvDetailGlassPanelTest、TV 单测和双架构调试构建通过。未连接真实片库或实体电视。

## 2026-12-25 02:24 +0800 分离 TV 详情底色与内容
- TvDetailPanelBackground.kt 将模糊限制在与面板等大的背景上，前景 Surface 独立承载文字、头像和按钮。TV 版本升至 0.1.169。TvSeriesCatalog.kt 的电视剧详情单独绘制背景渐变与内容，不使用此面板。
- 新增 TvDetailGlassPanelTest 检查中文笔画边缘。在 Android 15 模拟器上，旧面板未通过，修复后通过。TV 580 项单测与两种架构的调试构建通过，待用本地样例核对电影、电视剧整页。

## 2026-12-25 02:22 +0800 排查 TV 电影详情面板模糊
- 已定位到 TvDetailPanelBackground.kt 在 Android 12 及以上对承载内容的整个 Surface 使用模糊。计划将效果限定在独立背景层，保留渐变、圆角和旧系统底色，保持简介、演员与操作区的布局及焦点逻辑。
- 涉及 TV 面板、渲染回归测试、tv-app/build.gradle.kts 和 CONTEXT.md。待在模拟器复现并复验，运行 TV 单测与调试构建。

## 2026-12-25 02:16 +0800 完成 115 电视剧七步隔离联测并记录未验项
- 新增 internal/repository/tv_journey_test.go，贯通甲剧 40 集、乙剧 10 集、人工选版、迟到进度、追平后再补第 11 集、换绑解绑和移除监控。更新 03、04、06、07、11、12、19 的验证记录。按用户选择将真实磁力与双电视保留待验，未在正式媒体库部署或发布。
- 隔离 PostgreSQL 16 串行全量 Go 测试、vet 和四包定向竞态通过。管理端 89 个文件 1092 项通过，构建仍有既有大分块提示。TV 0.1.168 共 580 项单元测试通过，生成 arm64-v8a 和 armeabi-v7a 调试 APK。检查工单链接、中文编码、变更空白及测试分享敏感信息均通过。

## 2026-12-25 02:16 +0800 核对跨组发布、目录恢复与追更边界
- internal/repository/tv_batch 对文件名和年份给出建议，拆组与移入同事务。发布时重新锁定分组，防止核验期间开始扫描仍然写回。TV 预览支持整组勾选和改号版本保护。测试复现偏移规则误套其他剧、其他季，已让冲突项留待确认。
- TestTVPreviewStaleScanAndSplit、TestTVWatchOffsetAndMismatches、TestTVFiftyGroupsAndRecovery、TestTVWatchAndRoot 和 TestTVFullRouterRequiresLogin 均通过，覆盖 50 部剧、不可读子目录恢复、重启过期租约、父子监控交叠与登录保护。管理端 1092 项、构建和模拟浏览器改号重开复测通过。

## 2026-12-25 02:08 +0800 收紧分集维护和来源复核边界
- 已注册批次、TMDB、来源任务和观众路由，启用 115 云下载时启动目录和导入任务。旧会话在换绑后失效。internal/cloud 验证已有与实时文件指纹，通用管理拒绝删除、批改与重转码分集，internal/utils 排除特别篇、纠正中文名截断和清晰度后缀。
- 通用批改和解析边界新增测试先失败，修复后定向回归及 TestTVSeriesJourney 通过。管理端模拟 1320、375 像素场景通过；TV 已完成 580 个本地测试及两种 ABI 调试构建，新增播放保护后再跑。

## 2026-12-25 02:03 +0800 接通统一配集、追更、刮削与跨设备进度
- internal/handlers/tv_batch、repository/tv_watch、services/tv_scan 和 main.go 已接入统一预览与目录任务。分组独立扫描，两次核对范围，目录任务用租约防止暂停后写回。管理端配集对接分享、磁力、刮削、分组和编号。内部测试共用 tvHTTPTestPool 创建隔离库。
- Go 全量和 vet、管理端 1092 项测试及构建通过。页面清单起初缺少三个新组件，补入后复测通过。模拟界面完成改号预览、撤销、重开与 24 集确认。TestTVSeriesJourney 隔离库贯通两剧 50 集、选版、754 秒、追平、增量和换绑解绑。用户已明确保留真实磁力、双电视待验。

## 2026-12-25 01:52 +0800 验证配集批次与并发保护
- 迁移 0072、internal/repository/tv_batch 和 internal/utils/tv_match 加入按管理员保存的批次、组和候选。先验证用例因缺实现失败，再通过同集冲突、重开、重扫、过期决定、部分成功与单行重试，以及季号矛盾、多集和附片识别。
- 0073 剧库维护和 0074 观众进度已分别通过隔离库定向验证。分享单文件匹配增加同名不同内容、目录及账号边界验证。继续接入分段扫描、管理界面和 TV 端，未进行更多真实写入。

## 2026-12-25 01:46 +0800 并行推进电视剧配集、刮削维护、导入和 TV 观影
- 01 已完成，02 已证明真实转存可行。按获批依赖先建立 03 共用批次和 04 目录扫描，再接 06、07、08、09 与 11、12。并行推进 05、10 的刮削和维护，13 到 18 的 TV 客户端及观众接口，按依赖合并，最后按 19 核对。全程保留单集单文件约束。
- 影响 migrations、internal、admin-web、android-tv-app、各子票据和技术沉淀。仅使用本地独立数据库和模拟上游做新增验证。真实磁力、双 TV 等环境有待确认，未实际核验的条件保留未完成。

## 2026-12-25 01:46 +0800 核验电视剧首集及分享转存基础能力
- 隔离库通过实测管理接口建剧、重复关联已转存的一个样本、播放清单和首段。修复已关联分集仍可作为空位重复提交的问题，更新 01、02 和 CONTEXT.md。真实掉线、超时与同名目标未专门制造，保留 02 未验项，已断开测试隧道。
- Go 全量、定向竞态、修正后定向回归及 vet 通过。管理端 1070 项通过，构建通过且仍有大分块警告。用模拟接口在 1320 和 375 宽度核对建剧、选择和补集交互。

## 2026-12-25 01:41 +0800 接通首集关联与受控分享验证
- 迁移 0071 和 internal/repository、handlers 已支持单集确认、空位、文件互斥与已发布取源，admin-web 提供电视剧管理、选片及试播。internal/cloud 实测发现 115 网页没有 Number.isSafeInteger，改用精确范围校验，空目录扫描恢复。
- 关联、重复提交、回收保护和搜索隔离用例通过，管理端定向单测和构建通过。已在用户授权的根目录「电视剧关联测试」下验证单文件与目录转存，分别核对内容指纹、大小、归属，均读到 2466560 字节首段。未在正式库发布视频。待全量、界面和竞态回归。

## 2026-12-25 01:30 +0800 验证电视剧管理缺口
- internal/repository 新增云端关联、并发、查重和隔离用例，admin-web 将旧的整页下线断言改为仅限制通用入口。
- Go 定向用例因缺少建剧模型和仓储方法无法编译，管理端缺少独立路由的断言失败，符合预期。

## 2026-12-25 01:28 +0800 启动 115 电视剧建库、关联与播放
- 从 01 手工建剧和试播入手，按票据关系推进配集、管理与 TV。复用云端视频与鉴权播放，按剧、季、集区分分集身份，单集只绑定一个文件。02 需受控分享样本和允许写入的目录，当前未对网盘发起操作。
- 影响 migrations、internal、admin-web、后续 android-tv-app、票据、CONTEXT.md 和 plan.md。已在独立 Unix 套接字启动本地 PostgreSQL，先做失败用例，再验证迁移、并发查重、回收、入口隔离与管理端构建。不连接家庭数据库，不部署。

## 2026-12-25 01:21 +0800 发布 115 电视剧开发任务
- 在 .scratch/tv-series-115/issues/ 发布 19 份 ready-for-agent 票据，附前置与后续任务、父规格、对应用户故事及 101 条验收条件。分享自动转存单独验证，手动补选不能替代验收。
- 已逐项核对获批的 27 条依赖与 73 个链接，无循环或冗余前置。前 18 项覆盖全部 42 条故事，第 19 项覆盖 7 步联测。父规格与历史计划保持原样，中文编码检查通过。仅拆分本地任务，未执行开发、真实转存或设备联测。

## 2026-12-25 01:18 +0800 规划 115 电视剧开发任务拆分
- 按用户确认的 19 个可独立验收的任务及 27 条直接依赖，在 .scratch/tv-series-115/issues/ 建立本地票据。01 手工建剧与单集试播、02 分享转存验证可并行，19 汇总三种来源与双电视联测。
- 仅新增票据并追加 plan.md，保留父规格和其他工作。待核对前置链接、环路、用户故事覆盖、验收清单、标签与中文编码。

## 2026-12-25 01:12 +0800 发布 115 电视剧管理与 TV 追剧规格
- 在 docs/wayfinder/tickets/tv-series-115.md 发布本地规格并标记 ready-for-agent。覆盖网盘、分享与磁力链统一配集、批量建剧、单集单文件、目录自动追更、TV 选集及跨设备续播。分享自动转存列为待实测能力。
- 按用户确认的完整流程编写验收场景。已核对票据元数据、7 节正文、42 条用户故事、7 步验收、5 个表格、中文编码与 plan.md 历史。本次仅更新文档，无需应用构建或测试。

## 2026-12-25 01:10 +0800 完成短视频智能随机验证
- TV 实测按确认键切换后开关失焦，已让开关独占焦点并使用主题色边框。API 35 模拟器连续两次通过遥控开关、焦点与滚动测试。手机 194 项、TV 572 项单测和两端调试构建通过，手机另验证了点踩后保留当前页、清理待播重复项。
- 隔离库 go test ./... -count=1、go vet ./...、选片与接口定向竞态通过。最终 5 万条样本复测 7 次智能取片约 45～76 毫秒。提交仅含 internal/handlers 与 repository 短视频代码和测试、手机及 TV 功能与版本、CONTEXT.md、plan.md。未改动 docs/examples/，未部署或使用真实片库及实体电视。

## 2026-12-25 01:08 +0800 修复兴趣查询性能与小片库回退
- 在临时 PostgreSQL 中生成 5 万条短视频与 1 万条观看记录。初版兴趣匹配触发嵌套循环，超过 20 秒后中止；改为物化短视频兴趣标签与匹配编号，7 次智能抽取为 68～148 毫秒。数据和用时仅代表本机隔离库。
- 模拟器配合临时登录、片源及实际 Go 选片接口验证手机切换、重启和连续刷视频。小库回归复现预取尾部重复，已调整 internal/repository 队尾处理和手机端同编号当前页定位、预取后点踩过滤。TV 仪器用例增加实际确认键切换校验，待最终回归。

## 2026-12-25 01:06 +0800 规划 115 电视剧管理与 TV 追剧规格
- 将三种来源统一配集、总目录批量识别、按目录自动追更和 TV 选集续播整理为 docs/wayfinder/tickets/tv-series-115.md。每集仅关联一个 115 文件，保留同一文件的画质选择。
- 仅新增本地规格票据和本次 plan.md 记录。待核对领域约定、用户故事、验收场景、标签及中文编码，不改应用代码和现有短视频工作。

## 2026-12-25 01:01 +0800 接入双端短视频模式与有界排除列表
- 手机 0.1.20 和 TV 0.1.167 复用鉴权刷新、分别保存智能随机偏好，手机切换时重建队列并丢弃失效请求，TV 设置增加遥控开关。排除列表限队尾 60 条。TV 长会话用例最初一次塞入 80 条，被测试替身按 20 条截断，已改为连续加载四批后再检查。
- 隔离库下全量 Go 测试、双端全部单测及调试包、TV 仪器测试包构建通过。待模拟器检查、vet、定向竞态与最终复核。

## 2026-12-25 00:57 +0800 接通按账号选片并验证两端缺口
- internal/handlers 沿用 /short/random，传 mode 时要求登录。internal/repository 按 7 天新片、30 天短视频兴趣及观看历史分配名额，先放宽观看时间再复用队列，始终排除点踩。隔离库及接口定向用例连续三轮通过。
- android-app、android-tv-app 已补登录、切换记忆和排除长度回归。首次定向构建均因尚未实现模式字段和方法失败。

## 2026-12-25 00:53 +0800 验证智能随机的缺口
- internal/repository/short_feed_test.go 覆盖配比、重叠候选、跨批次合集、账号隔离、点踩撤销及最近观看时间。定向测试按预期因选片与打散方法尚未实现而编译失败。已启动仅使用临时 Unix 套接字的 PostgreSQL 16。

## 2026-12-25 00:51 +0800 规划手机与 TV 短视频智能随机
- 保留旧版匿名随机接口。新版按登录账号排除点踩，默认每 20 条目标为未看 10、新入库 4、兴趣 4、旧片 2；近 7 天看过的延后，候选不足逐级补足，尽量错开合集。纯随机可切换，两端沿用观看历史，限制排除列表长度。
- 影响 internal/handlers、services、repository 和两端短视频、设置、版本、CONTEXT.md。先验证配比、点踩与回退，再用隔离 PostgreSQL、Go 测试和双端单测与调试构建验证。保留未跟踪的 docs/examples/。

## 2026-12-25 00:44 +0800 验证 TV 启动器图标与横幅
- android-tv-app 调试构建及全部 570 项单测通过，包含 TvLauncherIdentitySpecTest 的 4 项检查。分别从 arm64-v8a 和 armeabi-v7a 调试包加载资源，两包在 API 35 模拟器渲染的图标、横幅均与设计预览一致。git diff --check 通过。未在实体电视上验证。

## 2026-12-25 00:43 +0800 接入 TV 胶片播放图标
- 更新 android-tv-app/tv-app 的 ic_launcher_glyph.xml、ic_launcher_background.xml 和 tv_banner.xml。胶片折面围出播放键，横幅按比例居中复用图形。build.gradle.kts 已升至 166（0.1.166），在 CONTEXT.md 记录裁切和缩放规则。
- 用 Android 35 模拟器渲染矢量资源，检查了圆形和圆角方形裁切，修正齿孔遮挡和星光间隙。待完成全量单测、调试构建和成包复核。

## 2026-12-25 00:36 +0800 设计 TV 视频娱乐图标
- 计划在 android-tv-app/tv-app 的启动器矢量资源中用电影胶片、播放三角和星光替换电视轮廓，延续暖金与暗玻璃色板。同步检查普通图标、圆形图标和电视桌面横幅，保留应用名和开屏资源。
- 待更新 TV 版本和 CONTEXT.md，执行启动器资源单测、调试构建并检查实际渲染。

## 2026-12-24 23:33 +0800 FC2 补充 JAVStash
- 完成 internal/services 的 FC2 查询归一、同号过滤回归、补抓及默认策略，更新 CONTEXT.md。定向测试、全量 Go 测试、vet 和差异检查通过。仅部署以上变更与 plan.md，不含 115 批量下载和 docs/examples/，待线上只读复测。

## 2026-12-24 23:32 +0800 FC2 补充 JAVStash
- internal/services/av_javstash_test.go 复现两种 FC2 格式均未发起请求且默认列表缺失，待校验前导零、错号与缺项补抓。

## 2026-12-24 23:30 +0800 FC2 补充 JAVStash
- 部署机 32 个库内编号全称与纯数字均无匹配，JAVStash 站内 8 个对照均命中。计划在 internal/services 接入完整前缀、严格同号、默认末位与缺项补抓，回归后隔离部署，不带入未发布的 115 改动。

## 2026-12-24 23:03 +0800 完成 115 批量磁力链与选片
- 提交范围为 main.go、internal、admin-web、migrations/0070、CONTEXT.md 和 plan.md。格式、差异和新增行中文编码检查通过。未使用真实 115 配额，未更改部署环境，保留原有 docs/examples/。

## 2026-12-24 23:03 +0800 收紧扫描范围并复核批量处理流程
- internal/cloud、internal/services 保护目录身份、分页完整性、数值标识精度及单文件来源，避免重复核验。internal/repository 及 admin-web 的批次弹窗显示原提交目录，手动改变选择后不再随轮询追加勾选，长列表默认折叠。
- 隔离库验证迁移回退再升级保留已关联视频。模拟 115 的四组模式联测通过，自动关联数量依次为 0、1、0、2，三条 AV 刮削任务均写入。前端 86 个测试文件共 1066 项、构建、浏览器模拟、Go 全量、静态检查和定向竞态通过。

## 2026-12-24 22:58 +0800 接入视频管理批量提交和云下载选片
- admin-web/src/components 新增提取、批次选片和重试，视频管理及云下载任务页复用相同弹窗，保留旧单条磁力链入口兼容。
- npm 构建通过，首次前端全量测试 1065 项通过、1 项关联保护断言失败，已恢复原保护提示并保留批次按钮，待复测。模拟浏览器验证新建和记忆目录、去重、关联、重试及重新打开批次通过。Go 全量、静态检查和定向竞态测试通过。

## 2026-12-24 22:52 +0800 接通磁力链批次和独立扫描任务
- migrations/0070 追加批次模式、任务扫描状态和逐文件快照。main.go 启动串行扫描，internal 的管理员接口、下载队列、云盘与仓库复用原有云端发布链路。结果目录有页数和文件数上限，禁止回退扫描公共父目录。
- 修正接口遗漏的 uuid 导入后，服务、接口和隔离数据库测试通过，覆盖不落盘、重复来源、任务租约、重扫和资料传递。admin-web 提取去重和状态判定 4 项测试通过。

## 2026-12-24 22:46 +0800 确认批量磁力链能力缺口
- internal/services/magnet_batch_test.go 和 admin-web/src/components/magnetBatch.spec.js 已覆盖免落盘限制、递归扫描失败、智能与全部模式、混合文本及重复项。Go 缺少扫描与批次字段，管理端缺少提取逻辑，定向验证按预期失败。

## 2026-12-24 22:45 +0800 规划 115 批量磁力链与后台选片
- 沿用 115 云下载独立任务、批次筛选和资料预设。磁力链批次仅存云端，默认智能入库，另有仅下载和全部入库。下载完成与选片分开记录，后台有界遍历结果目录，单个任务扫描不全时不自动发布，按账号、文件和内容判重，保留人工勾选及批量重试。
- 影响 main.go、internal 的云盘、服务、仓库、模型和管理端接口、迁移 0070、admin-web 的视频管理弹窗和云下载任务。先验证提取去重、扫描和模式，再用隔离 PostgreSQL、Go、管理端和模拟浏览器验证。

## 2026-12-24 22:34 +0800 完成 MP4 剪辑帧数校验修复
- 仅提交 internal/services/compression.go、internal/services/compression_test.go、pkg/ffmpeg/check.go、CONTEXT.md 和 plan.md。保留未跟踪的 docs/examples/。
- go test ./... -count=1、go vet ./...、相关包定向竞态测试、格式及差异检查通过，未安装 golangci-lint。真实片源复核通过，部署机临时测试文件已清理。

## 2026-12-24 22:34 +0800 按不显示的源视频包与实际解码结果复核剪辑帧数
- internal/services/compression.go 仅在重编码 MP4、MOV 的帧率超差且索引帧数大于成片时复核。pkg/ffmpeg/check.go 先核对正片包总数与 D、C 标记，差额匹配才进一步解码计数。
- 本地剪辑、丢帧、补帧和变速测试通过。部署机临时测试用 44511 原件实际转出 105 帧、4.416 秒的 AVC 与 AAC 成片，整片严格解码通过。44512 和 44514 均不符合剪辑条件。未修改线上任务。

## 2026-12-24 22:32 +0800 复现剪辑预读帧导致的帧率误报
- internal/services/compression_test.go 用变帧率片头和非关键帧剪切生成 MP4，索引 114 帧，重编码 105 帧。go test ./internal/services -run TestPlaybackEditedMP4 -count=1 按预期在帧率校验失败。
- 用例同时要求拒绝少一帧、多一帧和缩短正片时长的结果。待实现剪辑复核并验证损坏片源。

## 2026-12-24 22:31 +0800 计划修正 MP4 剪辑信息引起的帧数误判
- 44511 原件声明 114 帧，其中 9 个包标记为不显示，实际解码与成片均为 105 帧。拟在 internal/services 与 pkg/ffmpeg 仅对帧率超差且声明帧数多于输出的 MOV、MP4 复核源文件，要求不显示的包和实际解码帧数均可验证。
- 待验证正常剪辑、额外丢帧、损坏数据和时长变化，运行 Go 检查后按要求推送部署。

## 2026-12-24 21:54 +0800 完成磁力链自选保存目录验证
- 提交仅包含 DriveMagnetDialog.vue 及测试、internal/handlers 和 internal/services 相关代码与测试、CONTEXT.md、plan.md。未纳入原有 docs/examples/，无需变更数据库。
- go test ./... -count=1、go vet ./...、定向竞态测试、管理端 1062 项测试及生产构建通过，构建有现有分包大小提示。模拟浏览器验证通过，未操作真实网盘，未部署。

## 2026-12-24 21:53 +0800 接入磁力链目录选择、账号校验和路径回显
- DriveMagnetDialog.vue 复用 CloudFolderPicker，支持选择任意层级、创建并进入、恢复默认。internal/handlers 和 services 在提交前检查目录及账号，按既有规则存储并保留重复任务的原路径。
- 定向 Go 和管理端测试通过。模拟浏览器已验证新建子目录、19 位编号、显式根目录、恢复默认与重复提交后轮询回显。待确认全量测试和管理端构建。

## 2026-12-24 21:51 +0800 确认磁力链接口未处理指定目录
- 新增 internal/services/cloud_download_service_test.go 和 internal/handlers/cloud_drive_actions_test.go 用例。服务提交方法缺少目录参数，旧接口将不完整的目录当作默认目录并返回成功，定向测试按预期失败。

## 2026-12-24 21:51 +0800 规划磁力链保存目录选择与新建
- 复用 admin-web/src/components/CloudFolderPicker.vue 和既有目录浏览、新建接口，在 DriveMagnetDialog.vue 展示选择与任务实际提交路径。internal/handlers 和 services 复用云端批量入库的账号与目录校验，沿用 target_folder 存储和 worker 提交流程，无需新增迁移。
- 验证默认目录、根目录、新建子目录、长编号、账号变化和重复任务保留旧目录，再跑 Go 与管理端回归。

## 2026-12-24 19:53 +0800 完成视频管理 115 功能验证与提交范围复核
- 本次提交仅含 admin-web 的入口、对话框、任务页和测试，internal 的云盘、任务、接口、仓库代码和测试，迁移 0069、CONTEXT.md 及 plan.md。既有 docs/examples/ 不纳入。
- 隔离 PostgreSQL 16 中迁移正向、回滚、再正向通过，四个 Go 包定向竞态测试及全量 go test ./... -count=1、go vet ./... 通过。管理端测试与构建、模拟浏览器选片和回收通过。未连接真实 115、未部署。

## 2026-12-24 19:52 +0800 完成混合目录与回收并发验证
- admin-web/src/components/CloudPicker.vue、internal/cloud/drive.go 增加按需显示附件，附件不能预览或入库。internal/handlers、repository 测试覆盖结果分类、拒绝无效令牌、任务重复完成、恢复后重新选取与并发互斥。
- 浏览器模拟已覆盖桌面和窄屏，首次续选脚本沿用了单片响应，修正模拟数据后任务列表续选通过。Go 全量、vet、管理端 1061 项测试及构建通过。

## 2026-12-24 19:46 +0800 接通磁力链队列、网盘回收和管理端入口
- internal 的任务提交和完成、管理员接口、网盘令牌与 migrations/0069 已实现，按文件加锁并保留最近一次回收记录。admin-web/src/views 和 components 已移入入口，支持任务进度与继续选片。
- Go 定向测试、隔离库 TestCloudDriveRecycle 和 TestCloudVideoLifecycle 通过。管理端 84 个文件共 1059 项测试和构建通过，保留现有大分包提示。待检查模拟浏览器、并发与全量回归。

## 2026-12-24 19:42 +0800 复现磁力链提交和网盘回收能力缺口
- internal/services/cloud_download_service_test.go、internal/repository/cloud_video_test.go 和 admin-web/src/components/cloudPicker.spec.js 已补用例。Go 缺少提交与回收方法，Vitest 缺少回收判定函数，红灯符合预期。临时 PostgreSQL 16 已启动。

## 2026-12-24 19:40 +0800 规划视频管理的 115 磁力链与网盘回收
- 视频管理并列放置磁力链、网盘选择和本地上传。复用 115 浏览器和任务队列，磁力链仅存云盘，完成后按实际结果确认单视频或逐层选择目录内视频，支持从任务列表继续。
- 影响 admin-web、internal/cloud、handlers、services、repository 和迁移。网盘单文件回收需校验选择令牌、文件身份与关联，和入库互斥，保留操作记录。先验证失败用例，再跑隔离库、Go 与管理端测试及构建。

## 2026-12-24 19:14 +0800 完成 TV 0.1.165 混合封面布局与回归验证
- TvAvCatalog.kt 的详细卡片和简介按实际图片比例调整，横图卡片下方放日期与时长，海报模式保留整图。补充 TvAvIntroTest.kt，更新 build.gradle.kts 和 CONTEXT.md。演示数据仅在原型分支 692c06c。
- Go 全量测试与 vet 通过，TV 片库使用临时 PostgreSQL 16 测试。TV 570 项单测和两个架构调试构建通过。首次模拟器回归受系统桌面无响应弹窗影响，解除遮挡后 14 项全通过，包含图片边缘、备用图切换、长按收藏、方向键和错误上报。未连接真实片库、部署服务或安装到实体电视。

## 2026-12-24 19:08 +0800 完成 TV 封面选择规则与布局复现
- internal/repository/tv_av.go、av_collection.go 和 tv_av_test.go 已覆盖欧美来源、明确配对、同高旧图与原始缩略图。TvAvIntroTest.kt 以缓存色条验证实际画面边界。
- 临时 PostgreSQL 16 中复现未配对横图被裁，修复后 TestTVAV 全部通过。模拟器旧版详细卡片竖图通过，横图未达到目标宽度，待修改布局。

## 2026-12-24 19:05 +0800 规划 TV 18+ 横竖封面适配
- 仅调整 internal/repository 的 TV 选图和 android-tv-app 的片库布局。欧美未配对的封面使用完整原图，保留手动配对和日系既有规则。详细卡片、长按简介按图片比例分配宽度，海报模式保留整图，播放页与上报不变。
- 先用临时 PostgreSQL 和 TV 用例复现，再验证混排、备用图、遥控器与构建，更新版本及 CONTEXT.md。

## 2026-12-24 18:41 +0800 完成 TV 0.1.164 首页验证
- 提交范围为 TV 首页、展示模型、已有接口的 TV 仓库适配、测试、版本、CONTEXT.md 和 plan.md。原型与演示素材留在原型分支，已有 docs/examples/ 未纳入。未改 AV 播放和上报实现，未部署。
- TV 570 项单测通过，arm64-v8a 和 armeabi-v7a 调试包构建成功。只读 Android 15 模拟器下 10 项测试通过，覆盖首页方向键和确认键、AV 长按简介和合集、错误诊断和 Media3 502 脱敏上报。截图使用本地示例素材，未接入真实片库或实体电视。

## 2026-12-24 18:40 +0800 校正影院首页遥控焦点和布局
- TvCatalogScreen.kt 将推荐主操作的左键绑定当前菜单，调匀横卡两侧间距并保留横图渐变。TvContentReferenceStyleSpecTest.kt 校验真实侧栏金底前景和共享操作按钮，替换已删除的续播横幅断言。
- 首次全量 570 项有一项旧文案结构断言失败。新增 TvCinemaHomeFocusTest.kt，在只读 Android 15 模拟器上转用系统方向键后，验证左侧返回、向下续看、推荐首尾、跨行滚动和焦点可见性均通过。已移除临时截图用例，待最终全量复验。

## 2026-12-24 18:33 +0800 接入 A 方案的电影推荐与续播
- 调整 TvCatalogScreen、TvCatalogViewModel、TvModels、TvPresentation、TvMappers、TvRepository 与测试替身，TV 版本升到 0.1.164（164）。手动切换推荐，详情按当前影片加载，续播卡按账号历史筛选。
- 首页导航、数据映射、推荐动效定向测试通过，待模拟器检查并复核全量测试。

## 2026-12-24 18:29 +0800 锁定 TV 电影首页的真实数据边界
- TvCinemaHomeTest.kt 覆盖推荐优先级、类型隔离、续播去重、剩余时长、旧接口与详情错配。现有 TV 首页只组装一条历史，沿用现成的继续观看和详情接口补齐。
- 定向测试按预期因缺少 recommendations 等映射逻辑而编译失败，待接入实现。

## 2026-12-24 18:28 +0800 落实 TV 原型 A 沉浸影院首页
- 依据原型分支 codex/tv-layout-prototype 的 692a3eb，改造 TV 侧栏、电影推荐、继续观看横卡和最近更新海报。复用首页、观看历史和详情读取，按电影类型隔离，继续使用现有播放和详情路由。保持 AV 片库、播放器、上报和服务端不变。
- 范围为 android-tv-app 的首页视图、数据映射、测试、版本、CONTEXT.md 和 plan.md。待验证稀疏数据、断网回退、遥控操作、全量单测和调试包。

## 2026-12-24 12:30 +0800 完成 115 关联欧美 AV 的 StashDB 刮削验证
- 提交范围为 main.go、.env.example、internal 下相关配置、管理接口与服务、pkg/oshash、admin-web 查询与任务入口、CONTEXT.md 和 plan.md。未纳入已有 docs/examples/ 或私有环境配置。没有部署、迁移或批量修改真实片库。
- 隔离 PostgreSQL 下 go test ./... -count=1、go vet ./...、相关包定向竞态测试、管理端 npm test（1058 项）及 npm run build 通过。只读验证 StashDB 的实际指纹反查，未提供 DRIVE_TEST_CDP，115 分段和异常使用测试替身验证。

## 2026-12-24 12:30 +0800 补齐手动刮削入口并复核场景冲突
- admin-web 的 AVManualScrape、AVJobRow、查询接口及辅助函数支持指纹来源、StashID、候选核对入口。选站辅助函数测试先按预期失败，补齐后管理端 1058 项单测、构建均通过。构建保留体积提示。
- internal/services 对不同场景标识做严格比对，保护已有发行，阻止 API 密钥跟随跳转，读取前校验云端文件。StashDB 站内样本用 OSHash 反查同一场景成功。已补充分段短响应、双站凭据隔离及冲突回归，待最终复验。

## 2026-12-24 12:24 +0800 接通 115 欧美 AV 自动任务与手动预览
- main.go、internal/config、internal/services、internal/handlers、pkg/oshash 和 .env.example 已接通原画读取、指纹缓存、StashDB 查询与共享发行采用。保留日本、FC2 和本地上传原有路径。未修改 App。
- 只读实测 GraphQL 三种查询通过。隔离 PostgreSQL 下 AVCloudProfileJob、CloudWesternJobs 及定向用例通过，115 取源使用替身。待管理端和全量验证。

## 2026-12-24 12:18 +0800 确认远程指纹和欧美文件名回归用例
- 新增 pkg/oshash/oshash_test.go 和 internal/services/av_western_test.go 用例。定向测试按预期因缺少分段计算、StashDB 客户端和文件名解析失败。
- StashDB 只读接口以合成查询验证通过。计划复用现有 JavStash 的 GraphQL 传输与资料转换，隔离端点及密钥，后台与手动预览共用远程读取。

## 2026-12-24 12:16 +0800 规划 115 关联欧美 AV 指纹识别
- 仅对已关联的欧美 AV 扩展资料任务和手动预览。复用原画分段读取、持久化 OSHash，接入 StashDB、ThePornDB 与清洗后的文件名检索，弱匹配保留手动选择。保持发布状态，不增加转码、整片下载或 pHash。
- 影响 main.go、internal 下配置、服务、仓库和管理接口、pkg/oshash、admin-web、示例配置及技术文档。待验证分段、降级、无番号采用、凭据隔离及后台兼容性。

## 2026-12-24 11:28 +0800 完成 TV 长简介阅读与兼容验证
- TvAvCatalog.kt 根据正文可见高度限制滚动步长，调整海报和操作按钮样式。TvAvIntroTest.kt 增加两倍字号下的滚动覆盖检查与触控长按、关闭回归。
- TV 单测 566 项全部通过，调试包与测试包构建成功，两个 ARM 架构的 APK 均为 0.1.163。Android 15 横屏模拟器 6 项测试通过，使用模拟卡片与回调，未在实体电视上联调。未改动手机端和服务端。

## 2026-12-24 11:26 +0800 实现 TV 作品信息浮层并通过首轮验证
- TvAvCatalog.kt 已增加原地阅读、上下滚动、左右切换操作、播放和返回恢复焦点，旧服务端隐藏收藏。CONTEXT.md 已记录原型选择及接口约定。
- TV 单测 566 项、调试包与测试包构建通过，Android 15 模拟器 4 项按键回归通过。继续检查大字号滚动和触控长按。

## 2026-12-24 11:23 +0800 增加 TV 影片卡片遥控器回归并验证原行为
- 将 TvAvCatalog.kt 的 AvTile 设为模块内可见，新增 TvAvIntroTest.kt，构建调试包与测试包后在 Android 15 模拟器执行。原行为下 4 项中合集目录通过，3 项影片浮层用例失败，确认长按仍直接收藏、旧服务端无法打开简介。
- 开始将长按入口改为作品信息，移除卡片上的直接收藏操作，TV 版本递增到 0.1.163（163）。待完成浮层后复验。

## 2026-12-24 11:21 +0800 规划 TV 片库方案二的完整简介浮层
- 在 TvAvCatalog.kt 沿用短按播放、合集目录打开成员的行为，影片长按确认打开原地浮层，上下阅读、左右选择播放与收藏，返回原卡片。复用已有片库数据，兼容旧服务端。
- 在 TvAvIntroTest.kt 覆盖遥控器与焦点，递增 TV 版本并补充 CONTEXT.md。待验证 TV 单测、调试构建及模拟器操作。

## 2026-12-24 09:55 +0800 完成 115 关联播放回退与请求次数复验
- TvCloudPlaybackTest 在 Android 15 模拟器上先复现原画 404 后被 Media3 请求四次，再将双端 CloudDirect 的清单与原文件错误策略限定在 401、403、404、502。复验仅原画时只请求一次原文件，清单失败时按直连、代理、原画各一次结束。增加服务端浏览器不可用时的 502 脱敏回归，更新 CONTEXT.md。
- Go 全量、vet、定向竞态，手机 191 项和 TV 566 项单测、双端调试构建、TV 模拟器取流与失败焦点等 4 项测试通过，已关闭模拟器。原片只验证范围读取，未在实体设备完整播放。提交仅含 internal/handlers、双端相关代码和测试、版本与两份记录，排除原有 docs/examples/，未部署。

## 2026-12-24 09:53 +0800 接入双端按可用来源起播，复核两部故障片
- 手机 0.1.19、TV 0.1.162 的 CloudPlayback、CloudDirect 和长视频页等待画质探测，保留旧入口，支持有限切源。Go 全量、vet、定向竞态及双端定向单测通过。通过部署机现有代码和临时测试覆盖文件只读核对，故障两片均只返回经单字节校验的原画，对照片为一档在线和原画。未操作转码、未拉取整片。待模拟器和调试构建复验。

## 2026-12-24 09:48 +0800 复现起播选择与失败诊断缺口
- 双端 CloudQualityTest 新增探测等待、仅原画、双源切换、手动选档、旧接口和重试场景，确认缺少探测状态与结果处理。internal/handlers/cloud_original_test.go 先确认缺少双路错误摘要，再补充单字节读取失败处理及 502 安全响应。待接入双端并验证。

## 2026-12-24 09:46 +0800 规划 115 关联播放自动选择可用来源
- 复用服务端并行画质探测和原文件单字节校验。手机与 TV 在探测完成后优先选在线画质，只有原文件时直接起播原画，播放中切换保留位置。限制重复请求和相互回退，双路失败显示脱敏原因，保留旧服务端兼容。
- 涉及 internal/handlers、android-app、android-tv-app、CONTEXT.md 和 plan.md。先补定向回归，验证探测、默认与手动选档、双路失败、重试及旧接口，再跑 Go 与双端测试和调试构建。不部署。

## 2026-12-24 09:22 +0800 完成 TV 播放错误日志与失败页遥控操作复验
- android-tv-app 0.1.161 累计实际重试次数，更新重试回调测试。internal/cloud、handlers、repository 补齐安全原因、分来源限流和回归测试，避免正常原画传输误报。admin-web 系统设置支持同片查询与翻页，CONTEXT.md 已记录契约。Go 全量测试、vet、隔离 PostgreSQL 定向竞态、管理端 1057 项测试和构建、Chrome 模拟接口多宽度复验、TV 563 项单测及双 ABI 调试构建均通过。Android 15 模拟器通过遥控操作及 Media3 实际接收 502 后向本机测试服务脱敏上报的两项测试。管理端构建仍提示大分块，未做实体电视或线上验证。临时服务和模拟器已停止，未部署，排除原有 docs/examples/。

## 2026-12-24 09:16 +0800 接入管理端播放日志并验证长视频失败焦点
- admin-web 系统设置新增 PlaybackErrors.vue 和筛选测试。TV 失败页首焦与按键由 TvStateFeedback 接管，底层控件暂时停用。修正设置页旧测试两个失效参数后，Android 15 模拟器先复现重试按钮没有焦点，修复后遥控器方向、确定、诊断返回、重试和原画用例通过。继续核对真实播放器的 HTTP 错误及保留策略。

## 2026-12-24 09:09 +0800 追加长视频失败页遥控操作修复
- TV 0.1.161 已接入四个播放入口的异步错误上报，定向测试已通过。根据新增反馈检查到 TvStateFeedback.kt 没有为失败页指定首焦，TvLongFormPlaybackChrome.kt 仍保留底层焦点。计划在长视频范围修正焦点和按键接管，在隔离模拟器验证重试、返回、诊断和原画选项，同时完成管理端查询。

## 2026-12-24 09:04 +0800 完成服务端播放日志初步验证
- internal/handlers 的新集成测试先确认上报和查询方法缺失，再接通 migrations/0068、internal/models、repository、handlers 和 cloud。隔离 PostgreSQL 验证时间、影片、设备和翻页条件，拒收敏感内容，云盘诊断仅使用安全摘要。待 TV 与管理端接入及全量复验。

## 2026-12-24 09:01 +0800 规划 TV 播放错误上报与云端取流诊断
- 在 android-tv-app 各播放器接入异步脱敏上报，在 migrations、internal 下新增错误记录、云端失败分类和管理员筛选接口，在 admin-web 系统设置中提供查询。默认保留 30 天，失败不影响播放与重试。待验证隔离数据库、TV 单测及构建、管理端测试及构建、日志脱敏和筛选交互。

## 2026-12-24 01:21 +0800 完成 AV 发行日期核对与候选图片修复
- 只提交 internal 下的发行资料与任务逻辑、管理端相关组件与测试、CONTEXT.md 和 plan.md。已确认的纯日期冲突进入已完成，混合问题保留原状态。Go 全量、vet、隔离 PostgreSQL 定向竞态、管理端 1054 项测试、构建、差异检查和 Chrome 模拟接口复验通过。构建仍有大分块提示，本机无 golangci-lint。临时数据库和开发服务已停止，排除原有 docs/examples/，未部署或修改线上资料。

## 2026-12-24 01:17 +0800 接入任务和来源历史的日期选择
- admin-web/src/components 新增 AVDateReview.vue 并接入任务、资料与图片组件。管理端 1052 项测试、构建、Go 全量、vet、隔离数据库定向竞态通过。Chrome 模拟接口验证 320、375、1440 像素下的日期选择、跨站补图、取消和单站预览。复查发现纯日期冲突确认后仍显示待处理，待修正。

## 2026-12-24 01:12 +0800 打通 AV 冲突确认与图片缓存
- internal/models、repository、services、handlers 增加按任务核对、独立选择日期和补充来源、受保护图片预览与缓存。隔离 PostgreSQL 已验证跨站选择、过期修订回滚、锁定保护和坏图保留原主图。待接入管理端并扩大验证。

## 2026-12-24 01:10 +0800 复现日期冲突丢失海报
- internal/services/av_evidence_test.go 的 TestAVDateConflictKeepsPrivateMedia 失败，冲突快照只保留文字。待补充私有图片、任务确认与管理端交互。

## 2026-12-24 01:10 +0800 规划 AV 发行日期冲突选择与图片恢复
- 在 internal/services、models、repository、handlers 和 admin-web 任务及资料页按任务展示日期和候选图片，确认后写入共享资料，保留锁定、原封面和预览边界。为旧快照提供补抓入口。待执行冲突回归、隔离数据库、管理端测试与构建。

## 2026-12-24 00:44 +0800 完成 AV 刮削任务抽屉排版与交互验证
- 调整 admin-web/src/components/AVJobs.vue、AVJobRow.vue 的批次标题、窄屏间距、等待状态和计划滚动区，更新 CONTEXT.md。管理端 1050 项测试和生产构建通过，仍有既有大分块提示。Chrome 模拟接口验证 320、375、768、1440 像素视口及深浅主题、批次折叠、筛选、详情、单片站点选择、预览重试与批量取消，未提交真实任务。

## 2026-12-24 00:40 +0800 拆分 AV 任务提交区和记录列表
- 更新 admin-web/src/components/AVJobs.vue、AVJobRow.vue、avScrapeReview.js 及其测试，按模式显示站点和说明，按批次汇总进度，增加状态筛选、搜索和可展开的来源结果。已启动本地开发服务，待用模拟任务检查交互和布局。

## 2026-12-24 00:37 +0800 整理视频管理的 AV 刮削任务抽屉
- 计划调整 admin-web/src/components/AVJobs.vue 及相关展示逻辑与测试，分离任务提交、记录筛选和来源详情。保留批量与单片入口、提交确认和重试范围。已检查现有接口与状态，待执行管理端测试、构建和宽窄屏交互验证。

## 2026-12-23 20:21 +0800 完成 AV 长简介翻译修复与验证
- 提交 internal/config、internal/services 翻译实现与测试、管理端 AVProfile.vue、.env.example、deploy/docker-compose.telegram.yml、CONTEXT.md 和 plan.md，排除原有 docs/examples/。Go 全量、vet、隔离 PostgreSQL 定向竞态、管理端 1048 项测试、构建和差异检查通过。构建仍有大分块提示，临时数据库已关闭。部署时同步更新家用机显式长文本时限。

## 2026-12-23 20:20 +0800 补充翻译失败原因并延长等待
- internal/services 保留重试错误，向管理员显示超时、取消、服务状态、解析和校验等原因，失败日志仅记录字段、字数、耗时和分类说明。internal/config、.env.example、deploy/docker-compose.telegram.yml 的长文本默认值改为 120 秒。admin-web/src/components/AVProfile.vue 翻译等待 150 秒并防重复和迟到覆盖。隔离数据库、配置与翻译定向用例通过，待全量验证。

## 2026-12-23 20:19 +0800 复现长简介翻译超时与错误信息丢失
- 在部署机用当前已保存的 557 字简介只读复测，120 秒预算下 45.1 秒通过，不写回资料。临时数据库与 internal/config、internal/services 测试确认默认 30 秒，超时、重试 HTTP 503、校验失败都会被统一为笼统错误。待修改配置、翻译异常和管理端等待逻辑。

## 2026-12-23 20:17 +0800 规划长简介翻译超时修复
- 部署机 20:11:34 资料请求耗时 30.008 秒，翻译模型日志有取消记录。计划在 internal/config、internal/services、admin-web 资料页和配置示例延长长文本预算并区分错误，验证真实 557 字简介、Go 回归与管理端构建，更新部署机长文本配置。

## 2026-12-23 16:42 +0800 完成 AV 竖图定位及 TV 双布局封面
- 仅提交 internal/services、handlers、models、repository 的封面实现与回归、TV 0.1.160 代码与测试、docs/AV合集与电视片库.md、CONTEXT.md、plan.md。排除已有 docs/examples/。Go 全量、vet、定向竞态、隔离 PostgreSQL 与 13 张样本的接口回放通过，检查了全高、原图一致性、跨视频拒绝和缓存不可写回退。TV 561 项单测和双架构 Debug 构建通过。临时库已关闭，临时样本已清理。未连接真机，未部署或改写线上资料，本机无 golangci-lint。

## 2026-12-23 16:38 +0800 完成 AV 双图主链路
- internal/services、handlers、models 支持一次下载保留横图与竖图及鉴权后按需缓存。internal/repository 和 android-tv-app 0.1.160 按详情与海报模式选图并完整显示。13 张样本算法回放、裁切定向测试、临时 PostgreSQL 的 TestTVAVCardsPostgres 和 TvAvCatalogTest 通过。待补去重、旧图、并发缓存与全量测试。

## 2026-12-23 16:36 +0800 AV 封面边界实测与回归
- 只读分析 13 张横版，800×538 样本常见书脊右界 x=421，2184×1466 样本 x=1148。旧右裁分别从 442、1207 起。internal/services、internal/repository、TV 的定向用例已分别因缺裁切定位、横版字段为空、缺布局选图方法失败。待本地识别、配对、鉴权派生图与复验。

## 2026-12-23 16:34 +0800 规划 AV 横竖封面与电视布局适配
- 在 internal/services、handlers、repository 和 android-tv-app 调整竖图裁切、原图保留和布局选图。先只读分析现有横版的分界位置，补充裁切、选图和兼容性回归，再验证 Go、临时数据库及 TV 构建。保留手动主图和现有鉴权，不批改线上资料。

## 2026-12-23 15:14 +0800 发行信息冲突校验修复
- 完成 internal/services 发行校验、任务冲突详情、回归与 admin-web 来源历史标签及 CONTEXT.md。部署机 RLMP-035 两条原始候选只读回放均通过。Go 全量、vet、管理端 1048 项测试、构建及差异检查通过，构建有大分块提示。仅提交本次文件，排除 docs/examples/，待上线验收。

## 2026-12-23 15:13 +0800 发行信息冲突校验修复
- internal/services/av_evidence_test.go 已复现同号同名不同片商被拒和冲突无明细，待实施与复验。

## 2026-12-23 15:12 +0800 发行信息冲突校验修复
- 计划针对 RLMP-035 在 internal/services 统一多候选与历史比对，日系精确同号同名且无日期矛盾时允许片商口径不同。任务与 admin-web 来源历史展示具体冲突，验证回归后部署并只读回放。

## 2026-12-23 14:43 +0800 JAVStash 接入与部署
- 完成 internal/services 站点、认证和聚合、admin-web 选站及样本检测，更新 .env.example、CONTEXT.md。Go 全量测试、vet、管理端 1048 项测试和构建通过，构建保留大分块提示。本地与部署机只读探针均命中 5/5，部署机环境已配置。提交仅含上述文件和 plan.md，排除 docs/examples/，待推送与上线复测。

## 2026-12-23 14:41 +0800 JAVStash 接入与部署
- internal/services/av_javstash_test.go 定向测试已复现站点未启用，待实现固定终点认证、精确过滤、详情复核与多源字段优选。

## 2026-12-23 14:40 +0800 JAVStash 接入与部署
- 计划在 internal/services 接入固定地址 GraphQL，优先有效简介与演员，admin-web 支持选择和样本检测。定向与全量验证后提交，通过部署机私有环境配置密钥，保留原顺序并启用 JAVStash、R18.dev，检查迁移、健康与只读样本。

## 2026-12-23 11:37 +0800 完成 AV 多站刮削修复与样本验证
- internal/services 新增 AVWiki、片商译名兼容、JavBus 会话反馈及回归，internal/handlers 和 admin-web 补充默认配置及一键选站，更新 CONTEXT.md。部署机只读复测 R18.dev 4/5、AVWiki 2/5、XCity 1/5。JavBus、AIRAV、MGStage 访问受限，三站聚合复测在第二条遇 JavDB 登录停止，别名和日期冲突用本地回归覆盖。AVSox 连接失败，JavStash 未授权，未启用。go test ./...、go vet ./...、定向竞态、管理端 1047 项测试、构建及差异检查通过，构建有大分块提示。未部署或改写生产数据。

## 2026-12-23 11:32 +0800 接入新来源与管理端样本检测
- internal/services、internal/handlers、admin-web 已接入 R18.dev、AIRAV、MGStage、XCity、分页修复与只读样本统计。部署机独立程序中 R18.dev 命中 4/5，ThePornDB 三条返回无匹配，受限站停止。多源复验发现三个片商译名引发误冲突，待补精确别名与回归。管理端测试和构建通过。

## 2026-12-23 11:27 +0800 AV 来源接入和可用性修复
- internal/services 增加 R18.dev 双重编号校验、修复 ThePornDB 分页、AIRAV 搜索、MGStage 变体和受限状态；admin-web 接入选站。按样本复测并排查 JavBus 和候补来源；保留自定义站点顺序，不写生产数据。

## 2026-12-22 23:40 +0800 完成 115 电影中文刮削与网络策略验证
- 提交电影服务、115 关联、任务队列、网络与管理接口、通用刮削页面、迁移 0067、依赖、测试及 CONTEXT.md、plan.md。未纳入无关 docs/examples/，未修改安卓工程，未部署或批量处理线上电影。
- 临时 PostgreSQL 16 执行仓库迁移、播放与重试回归后已关闭。go test ./... -count=1、go vet ./...、电影与关联模块定向竞态、管理端 npm test（1046 项）、npm run build、格式、差异与乱码检查通过。构建有大分块提示，本机未安装 golangci-lint。代理与 TMDB 采用本地模拟，未联调生产网络。

## 2026-12-22 23:38 +0800 完成中文优选、管理端待处理与代理接入
- admin-web 的通用刮削页增加网络设置、检测、待确认和失败重试、115 存量补刮；筛选海报通过鉴权接口读取。internal/handlers、repository、services、utils 与队列统一匹配及中文演员展示。确认只提交实际覆盖值，海报使用任务版本号刷新缓存。
- 首轮 Go 全量、vet、定向竞态、管理端 1046 项及构建通过。新增过期租约恢复、三次失败重试、代理切换、重刮防旧数据回写和地区时长测试已通过，待最后复验。

## 2026-12-22 23:31 +0800 接入电影识别与独立资料任务
- internal/services/movie*、scraper.go、av_network.go、internal/repository/movie_jobs*、cloud_video.go、admin_settings_repository.go、internal/models/movie.go、0067 迁移、main.go、queue 与 handlers 接入独立认领、确认、回写和 TMDB 网络策略。新增 115 播放源才排队，按任务编号拒绝过期回写。
- 已跑通 Go 电影定向测试和隔离 PostgreSQL 的 TestMovieJobsCloudPlayback，验证重复绑定、人工确认、旧任务、演员和播放状态。待管理界面及网络回归验证。

## 2026-12-22 23:25 +0800 建立电影刮削回归用例
- internal/services/movie_test.go 覆盖繁体、双语、片源标签、同名歧义及选图，go test ./internal/services -run TestMovie 因缺少解析与本地化方法如预期失败。go.mod、go.sum 引入内嵌词典的 gocc，待实现。

## 2026-12-22 23:23 +0800 规划 115 电影中文识别、资料补全与 TMDB 代理
- 影响 internal/services、repository、queue、handlers、models、main.go、migrations、admin-web 及文档。115 绑定播放源后独立排队，保留 ready 和手工关联，禁止电影重刮触发转码。按文件名、ID、年份及候选差距识别，歧义交管理端，分字段优选中文、图片、演员。TMDB 独立设置兼容继承 AV 代理，覆盖预览图片。
- 待验证解析、匹配、翻译、代理、重刮保护和任务恢复，执行 Go 及管理端测试与构建。

## 2026-12-22 19:41 +0800 完成转码解码错误提示与原件保护验证
- 仅纳入 pkg/ffmpeg/check.go、internal/services/compression.go 及两者测试、CONTEXT.md 和 plan.md，排除原有 docs/examples/。
- go test ./... -count=1、go vet ./...、转码相关定向竞态测试、格式及差异检查通过。未安装 golangci-lint。部署机仅做只读核查，未部署、未重试或改动任务和源文件。未发现同名就绪副本或关联的云端来源，恢复全片需要完整片源。

## 2026-12-22 19:40 +0800 区分无效媒体数据与普通进程错误
- pkg/ffmpeg/check.go 从失败命令的标准错误中识别明确的无效数据，保留进程错误并标明抽查起点。internal/services/compression.go 仅对直接复用原件的任务提示更换文件。新增原件保护及重编码故障不能归因于源文件的测试。
- 分段解码、延迟音轨、原件破损、兼容回退定向测试通过，待执行全量、静态与竞态检查。

## 2026-12-22 19:39 +0800 复现中点解码错误只显示退出码
- internal/services/compression_test.go 使用索引完整、后段损坏的 9.40 秒 MP4 复现 4.70 秒处退出 183。pkg/ffmpeg/check_test.go 覆盖无效视频包、无效音频、无诊断与权限错误。
- 两项定向回归如预期失败，现有错误均未区分无效媒体数据。待实现后验证原件保留、无成片发布与诊断边界。

## 2026-12-22 19:38 +0800 定位 4.70 秒解码失败并计划补齐诊断
- 部署机只读核查发现四次失败来自同一份 9.40 秒短视频。原件 SHA-256 与入库记录一致，整片严格解码和中点抽查均返回 183，H.264 数据单元长度无效且 AAC 解码失败，视频仅能读出 88/282 帧。保留原件与失败状态。
- 拟在 pkg/ffmpeg 按解码器明确的无效数据诊断给出中文提示，internal/services 对直接复用原片的任务提示更换来源。不按退出码猜测损坏，不放宽发布检查。待合成损坏样片、验证错误分类与原件保护并执行 Go 检查。

## 2026-12-22 19:25 +0800 TV 合集播放
- 完成 TV 播放页、合集页、导航、详情模型、TvCollectionPlayback 及单测、版本与 CONTEXT.md 更新。:tv-app:testDebugUnitTest 560 项全通过，:tv-app:assembleDebug 与差异检查通过。无已连接设备，未做遥控器实测。排除原有 docs/examples/。

## 2026-12-22 19:24 +0800 TV 合集播放
- 已接入 AV 合集侧栏、播放模式、分页续播与 TV 0.1.159。首次全测 560 项中焦点审计 1 项失败，改用 LaunchedTvInitialFocus 并复验。

## 2026-12-22 19:23 +0800 TV 合集播放
- TvCollectionPlaybackTest 红灯通过，定向单测因 nextCollectionIndex 尚未实现而编译失败。

## 2026-12-22 19:22 +0800 TV 合集播放
- 计划在 TvShellApp 复用合集页分页状态，长视频播放页用上键打开半透明侧栏，在 DetailViewModel 内换片。待验证顺序末尾、随机排除当前项、跨页与 TV 构建。

## 2026-12-22 17:26 +0800 批量云端目录验证
- 提交范围为 admin-web 目录选择、批量入库与列表，internal 云盘、接口、任务持久化与测试，0066 正反迁移、CONTEXT.md 和 plan.md。go test ./... -count=1、go vet ./...、管理端 1045 项测试与构建、差异检查通过。未连接真实 115 或隔离 PostgreSQL，未部署。排除原有 docs/examples/。

## 2026-12-22 17:25 +0800 云端目录接入
- 首轮测试复现前端缺失目录参数、后端缺少任务目录字段。已在 admin-web 批量弹窗、任务列表与 internal/cloud、handlers、services、models、repository 和 0066 迁移接入目录读写，补充提交前目录检查和预入库断言，待复验。

## 2026-12-22 17:22 +0800 批量云端入库目录方案
- 在 admin-web 共用批量弹窗支持选择、新建和记忆目录，在 internal 云盘会话和任务仓储、migrations 保存每个新任务的目录快照，重试沿用，旧任务不动。待验证目录参数、提交、前端测试及构建。

## 2026-12-22 16:36 +0800 完成 AV 简介兜底与演员分类过滤
- internal/services 的 av_quality、av_profiles、av_selection、fc2_recovery、scraper 与 scraper_av_framework 统一处理自动发布和补抓，更新 CONTEXT.md。av_quality_test 先复现空简介、站点宣传和分类混入，再验证真实简介优先、译文复用、锁定保护和 FC2 补抓。go test ./...、go vet ./... 和 git diff --check 通过，未批量改库。

## 2026-12-22 16:34 +0800 AV 简介与演员清洗方案
- 在 internal/services 的候选、资料聚合和发布入口识别推广文案与分类标签，保留真实简介优先级和手填锁定值，仅在发布时以标题补缺。待 Go 回归验证。

## 2026-12-22 15:54 +0800 切换家用部署机至 HY-MT1.5-7B
- 部署机独立启动 7B，已验证健康、模型别名及日译中。更新 CONTEXT.md 和 docs/家用部署机.md 中的端口、启动项与隧道约定。待部署后验证服务端及任务进程，再卸载旧启动项并保留回滚文件。

## 2026-12-22 15:42 +0800 完成演员译名、长文本与编号校验
- 识别中文简介括号内带“饰”的日文演员署名，internal/services/translation_test.go 先复现漏识别再通过。原 50 条复测中，49 条外语样本按缺字段、残余假名（排除已知演员）及代称初筛，7B 通过 48 条，1.8B 通过 43 条；7B 16 条编号全部保留。中文对照单独复测 7B 用时 18.83 秒。未切换服务或回写影片库。
- 仅纳入翻译实现及测试、刮削和资料页入口、队列回归、超时配置、环境示例、编排及根文档。定向竞态、全量 Go 测试、go vet 和 git diff --check 通过。golangci-lint 未安装，未纳入已有 docs/examples/。

## 2026-12-22 15:36 +0800 修正队列编号回归
- 全量测试暴露 internal/queue/scrape_tasks_test.go 旧用例期望丢失编号。internal/services/translation_fields.go 对唯一且空格分隔的前缀编号补回原值，错号或重复号仍拒收。同步更新队列回归断言和 translation_test.go，定向测试、全量 go test ./... -count=1 和 go vet ./... 均通过。

## 2026-12-22 15:32 +0800 影视翻译实现及定向验证
- internal/services 的 AV 刮削和手动入口传递原始名单。重试前校验编号及人名代称，恢复编号大小写，再单独请求译名。手动缓存纳入名单及策略版本。internal/config、main.go、环境示例和 Telegram 编排加入长文本超时，默认合计 150 字起使用 30 秒。
- 定向竞态测试已通过。实机通过临时端口复测 50 条，标题、简介与上次样本逐条一致。

## 2026-12-22 15:30 +0800 演员名翻译红灯验证
- internal/services/translation_test.go 增加独立译名、原名回退、重叠名字、编号篡改重试用例。首次运行因原接口缺少演员参数失败，改用现有接口的可变参数传递。

## 2026-12-22 15:29 +0800 演员译名与编号保护复测计划
- HY-MT 在有演员清单的刮削和手动翻译中分开翻译已识别姓名，保留原始演员关系。校验编号、允许姓名回退，验证长文本 30 秒预算，并隔离手动翻译缓存。
- 涉及 internal/services 翻译、刮削及测试，internal/handlers 管理端翻译入口、超时配置和根文档。先做定向失败测试，后用原 50 条只读复测，生产不切换。

## 2026-12-22 15:05 +0800 完成 HY-MT 隔离对照
- 仅提交 internal/services/translation.go、translation_test.go、CONTEXT.md、plan.md，未纳入 docs/examples/。未部署，保留线上 1.8B。
- 优化后 12 组构造样例串行测试，7B 字段齐全 12 组、均值 2.66 秒，1.8B 齐全 11 组、均值 0.67 秒。单字段分别齐全 22/22 和 21/22。字段齐全不代表语义正确，仍有人名改写。定向竞态、go test ./... -count=1、go vet ./...、git diff --check 通过，本机未安装 golangci-lint。

## 2026-12-22 15:04 +0800 影视翻译字段恢复与实机复测
- internal/services/translation.go 和对应测试为 HY-MT 使用单条翻译指令。实测仅指定 JSON 格式仍会出现无效响应，故改用异常时按非空字段各重试一次，复用总超时。无有效字段时报错，避免单字段失败被缓存。
- 定向竞态、全量 Go 测试和 go vet 已通过，待串行计时复核。

## 2026-12-22 14:59 +0800 翻译重试红灯验证
- internal/services/translation_test.go 增加假名残留、空译、重试无效与结构异常用例，原实现只发一次请求，定向测试按预期失败。7B 校验通过，独立端口已启动。

## 2026-12-22 14:58 +0800 影视翻译对照计划
- 在部署机独立端口验证 HY-MT1.5-7B，复用原 12 条样例比较提示词及字段回退，不切换生产服务。
- 范围为 internal/services/translation.go、对应测试和根文档。待验证定向测试、全量测试、静态检查及实机对照。

## 2026-12-22 11:32 +0800 完成 115 预览截帧与海报优先验证
- 仅提交管理端两个预览组件、截帧模块和测试、视频列表、云端封面处理与仓储、AV 详情和列表选图、测试及两份根文档。已有 docs/examples/ 未纳入。
- 管理端 1044 项测试、构建、Go 全量测试与 go vet 通过。隔离 PostgreSQL 生命周期测试通过。Chrome 使用 1080p 模拟 HLS 和项目实际截帧、上传、读图代码，三次选帧内容一致，既有 AV 海报拒绝替换。未连接真实 115 账号，未部署。

## 2026-12-22 11:28 +0800 115 截图补缺实现
- 云端封面接口按 source=frame 条件更新，保护旧海报、资料封面与上传图片。AV 详情和 TV 列表优先使用后来取得的资料海报。管理端两个入口通过 cloudFrame.js 上传原尺寸 JPEG 并同步列表。
- 隔离 PostgreSQL 的 TestCloudVideoLifecycle 通过，待前端验证及全量检查。

## 2026-12-22 11:27 +0800 115 截帧回归用例
- cloudFrame.spec.js 和 cloud_video_test.go 覆盖原分辨率、未就绪、独立海报及手动上传优先级。定向验证因缺少截帧模块和仓储方法失败，已修正测试变量冲突，待实现。

## 2026-12-22 11:26 +0800 115 云端预览截图补缺计划
- 管理端快速预览与已入库详情共用浏览器截帧，复用云端封面上传接口，服务端条件更新保护已有海报与上传图片。独立 AV 资料后续补齐时优先展示海报。
- 影响 admin-web、internal/handlers、internal/repository、CONTEXT.md。待验证前后端定向测试、隔离库、构建和静态检查。

## 2026-12-22 09:27 +0800 完成 115 转码直连与按档回退
- internal/cloud/direct.go、internal/handlers/cloud_drive.go 及测试提供受项目鉴权保护的临时直连清单。手机 0.1.18、TV 0.1.158 在各自 CloudDirect.kt 与播放器入口按分片直连。定向测试先因缺少实现失败，现已覆盖域名限制、同档刷新、时间线变化、取消与代理回退。
- 开发机通过部署机已登录浏览器取源，TestDirectLive 实测 1080P 首段、中段和刷新。两端在临时 Android 模拟器经本地测试接口用真实分片直连，关闭代理分片时手机播放到 13 秒，TV 取消加载复查后连续快进到 73 秒。禁用模拟器外网、保留测试服务时，两端均只刷新一次同档地址，代理成功续播。未测试自然过期、长播与实体设备。
- Go 全量测试、go vet 和定向竞态测试通过。手机 188 项、TV 557 项单测及调试构建通过。仅纳入上述模块代码、版本和测试、CONTEXT.md、决策 0041 与 plan.md，保留已有 docs/examples/。未推送部署。

## 2026-12-22 09:18 +0800 115 转码视频优先直连方案
- internal/cloud 和 internal/handlers 增加登录用户按档位取得临时分片地址的接口。清单与鉴权保留在服务端，视频由手机和 TV 直接读取，原画沿用已有代理。
- 双端独立实现 Media3 分片请求，限定 CDN 域名和请求头。失败重新取一次地址，再回同一档位的项目分片。保持本地视频和字幕链路，递增双端版本并更新 CONTEXT.md。待运行服务端和客户端定向验证、双端构建及取源实测。

## 2026-12-22 04:41 +0800 完成 115 双端选档与原画代理复核
- 手机端 0.1.17、TV 端 0.1.157 分别通过 185、554 项单测和调试构建。仅原文件可用时继续由用户主动选择，TV 出错页可直接选择原画。模拟器使用合成样片和模拟接口，真实设备、长播自然过期及 4K 解码仍待实测。
- internal/cloud 与 internal/handlers 收紧取源请求匹配，限制画质探测等待时间，长请求分块时重新校验过期来源。部署机只读 TestCloudPlaybackLive 带竞态检测通过，覆盖冷启动查询、真实 1080P 档位和原画范围读取。全量 go test ./... -count=1、go vet ./...、定向竞态检查通过。
- 仅纳入两端播放器及其网络、模型、测试和版本，以上服务端复核文件、docs/adr/0041、CONTEXT.md、plan.md。已清理部署机探针，未推送、部署或更改常驻服务。保留原有 docs/examples/。

## 2026-12-22 04:39 +0800 第三阶段客户端清晰度选择与续播
- android-app、android-tv-app 的接口、仓库、详情和播放器接入档位选择，版本分别更新至 0.1.17、0.1.157。选档测试先因缺少地址与回退逻辑失败，后通过定向、全量测试及调试构建。
- 临时 Android 模拟器用本机模拟接口和带秒数的合成样片验证两端默认、原画、720P、原画 502 回退。TV 方向键可打开菜单、暂停换源、快进后保持时间。待复核仅原文件时的手动选择、超时和自动回退边界。

## 2026-12-22 04:31 +0800 第二阶段服务端验证完成
- go test ./... -count=1、go vet ./...、internal/cloud 与 internal/handlers 定向竞态测试通过。仅纳入 Go 取源、清单与处理器、路由、回归测试、CONTEXT.md 及 plan.md，未部署。

## 2026-12-22 04:28 +0800 第二阶段接入鉴权原画代理与分档清单
- internal/cloud 和 internal/handlers 新增按分辨率及码率选档、分片锁定档位、原画按 8 MiB 分块、单段范围、原画探测和一次失效重取。定向测试先因缺少 parseVariants、originalRange 失败，补齐实现后通过。
- 部署机独立 TestCloudPlaybackLive 实测一个 MP4 的 HEAD、文件头、跨块中段、尾部、416、1080P 默认清单及分片。此片只有一个在线档位，另以合成清单验证多档排序。正在运行全量 Go 测试和静态检查，待双端接入。

## 2026-12-22 04:26 +0800 第一阶段完成原文件范围读取
- 纳入 internal/cloud 下 browser、drive、original 及测试，go.mod、go.sum、CONTEXT.md 和 plan.md。测试先因缺少 Original 失败，当前 go test ./internal/cloud -count=1 通过。保留 docs/examples/。
- 部署机独立 TestOriginalLive 实测一个大于 100 MB 的 MP4，头部、中部、重新取源后相邻区间、尾部均返回匹配的 206 与 4096 字节。未测自然过期或长播。待接入鉴权代理与客户端。

## 2026-12-22 04:24 +0800 原画取源验证基线
- internal/cloud 独立只读探针复现禁止跳转时请求失败、仅传地址时返回 403。复用 115 浏览器发起请求并由服务端处理指定 CDN 跳转，在部署机校验身份并读取文件头 4096 字节，返回 206。
- go.mod、go.sum 引入与 Go 1.22 兼容的 115driver 协议库。待验证范围边界、中段、末尾和刷新续读。

## 2026-12-22 04:17 +0800 115 原画与多清晰度分期实施方案
- 第一阶段在 internal/cloud 使用部署机已登录会话只读核验原文件身份、头部和中段范围读取，禁止记录凭证或地址。无法验证时独立保留转码播放。
- 第二阶段扩展 internal/cloud、internal/handlers 的鉴权代理，按可用清单选择最高档，分档隔离，原画按需转发。第三阶段在 android-app、android-tv-app 接入选档、切换续播和失败回退，更新版本与 CONTEXT.md。
- 待执行取源实测、Go 测试与静态检查、双端单测与构建。保留已有 docs/examples/，不更新常驻服务。

## 2026-12-21 19:23 +0800 完成 AV 手动合集与电视片库交付验证
- 仅纳入 docs/AV合集与电视片库.md、plan.md、CONTEXT.md、迁移 0065、internal 中的合集和 TV 查询、admin-web 的管理页面与导航、android-tv-app 的 AV 浏览和对应测试。补充取消收藏后焦点回退、上传封面读取保护及鉴权图片范围。保留原有 docs/examples/，没有修改手机端或部署。
- 最终 go test ./... -count=1、go vet ./...、定向竞态测试通过。后台 1040 项测试、生产构建通过，保留包体警告。TV 550 项单测与调试构建通过。Chrome 和 Android 模拟器使用模拟数据，服务端使用隔离 PostgreSQL，未连接真实电视或实际片库。环境未安装 golangci-lint。

## 2026-12-21 19:20 +0800 完成 TV 连续浏览并验证跨屏焦点
- android-tv-app 0.1.156 增加独立菜单、合集中选片、详细与海报视图偏好、按批预加载和返回后局部刷新。模拟器复现网格跨屏跳回第一列，改为按目标行列移动，实测第 23、27、31 项连续跨批，返回目录定位第 31 项。TV 单测与调试构建通过。
- Chrome 模拟接口验证后台新建、批量添加、移出、删除和 375 像素布局。临时 PostgreSQL 全量迁移和 HTTP 管理端到 TV 查询、停用、删除、回滚通过。复核发现历史影片标题可为空，internal/repository/av_collection.go 已加入回退。待收尾复验。

## 2026-12-21 19:10 +0800 完成后台 AV 合集页和批量选片
- admin-web/src 的路由、命令面板、AVCollections、AVCollectionMembers、AVCollectionCover 和接口接入独立管理页面。修复混合大小写菜单搜索，登记新增视图归属。
- npm test 1040 项通过，构建通过并保留已有包体提示。待浏览器交互复核与 TV 验证。

## 2026-12-21 19:07 +0800 完成 AV 合集服务端首轮实现
- migrations/0065、internal/models、internal/repository、internal/handlers 增加独立表、鉴权目录和管理接口。TV 使用专用合集路径，旧服务端不会将合集请求解释为完整片库。上传封面限制为 2 MB 的 PNG 或 JPEG，随合集存储。
- 临时 PostgreSQL 的 TestTVAVCardsPostgres 通过，已覆盖重复追加、跨合集隔离、失效批次回滚、停用隐藏、原片删除级联。待补封面测试和客户端。

## 2026-12-21 19:03 +0800 AV 合集验证基线
- internal/repository/tv_av_test.go 缺少合集读写与过滤方法，后台 commandPalette.helpers.spec.js 和 TV TvHomeNavigationTest 均因缺少入口按预期失败。已启动隔离的本地临时 PostgreSQL 用于验证迁移和多对多关系。

## 2026-12-21 19:01 +0800 AV 手动合集与 TV 连续浏览方案
- 后台在 admin-web 独立增加 AV 合集页，支持标题、简介、启停、排序、删除、本地封面或成员海报。按番号、标题、演员、地区和标签筛选，批量添加、移出、标记已加入。同片可进多个合集，删除合集或移出时保留原片。
- 服务端在 migrations 和 internal 新增独立合集及成员表，保留现有导入和短视频语义。TV 仅展示启用且有可播放 AV 的合集，数量同口径。封面未设置时回退最近可播放成员海报和占位。
- android-tv-app 首页与 18+ 并列新增 AV 合集，四列封面、标题和数量，进入四列影片墙。原片库支持双列详细和四列海报，记住选择。目录与两种片库均连续预加载、恢复焦点和位置，复用搜索、排序、筛选、进度、确认播放、长按收藏。递增 TV 版本并追加 CONTEXT.md。
- 首版不做智能规则、手机端改动或部署。待验证数据库关系和接口、后台单测和构建、TV 单测和构建，复查删除与焦点边界。

## 2026-12-20 22:00 +0800 完成 12 月 17 日以来转码报错复核与恢复
- 仅纳入 internal/repository 下 admin_repository、video_rotation_repository，internal/services 下 compression，pkg/ffmpeg 下 check、ffmpeg 及相关回归测试、CONTEXT.md、plan.md。沿用缺少 FFmpeg 工具时跳过媒体样本测试的约定。保留既有 docs/examples/。
- 初查 111 次失败涉及 26 个视频，19 个此前已恢复，本次修正 1 个状态、成功重试 5 个，25 个已就绪。另关闭 2 条已被成功重试取代的旧记录。已核对就绪文件大小，43175 至 43177 抽查三段，43178 至 43182 整片严格解码通过。41447 仍需完整来源。部署机仅运行一次性恢复程序，未更新常驻服务。
- 隔离 PostgreSQL 及真实硬件下 go test ./... -count=1、go vet ./...、相关包定向竞态测试、格式与差异检查通过。未安装 golangci-lint。

## 2026-12-20 21:54 +0800 修正过期任务、音轨和视频轨校验
- internal/repository 按视频文件锁、最新作业及处理状态限制超时更新。pkg/ffmpeg 按相对音轨起点补验、解析顶层 TS 正片帧数。internal/services 对分片 MP4 复核实际源轨时长，TS 转封装校验失败可保留标记包重试一次并强制完整解码。
- 隔离库和合成片定向验证通过。部署机使用临时构建的现有转码处理器单独恢复 43179 至 43182，另有一条高位深视频正在处理。41447 源文件与导入哈希一致，独立抢救出 2.365 秒可解码片段，未覆盖原文件或发布残片。待全量验证。

## 2026-12-20 21:49 +0800 核验转码现场并复现误判
- 已核验任务 43175 至 43177 成片大小与三段解码，恢复 43176 对应的视频状态并关闭两条中断旧记录。对旧版拒绝的高位深源启动现有转码处理器。其余源中两份分片 MP4 的音视频包晚于头部时长，一份音轨晚约 9.4 秒，一份 TS 显示重复帧数且丢弃标记包会破坏画面，另一份源数据截断。
- internal/repository 隔离库测试复现旧任务覆盖就绪、重试与持锁任务。pkg/ffmpeg 实测延迟音轨及 TS 帧数读取均失败。待修复并用真实文件验证。

## 2026-12-20 21:46 +0800 排查 12 月 17 日以来的转码失败并恢复可播放视频
- 部署机初查 111 条失败记录涉及 26 个视频，19 个已就绪，1 个旧任务超时覆盖新成片，另有 2 个同类遗留运行记录。核验成片后修正状态，逐个诊断余下 6 个源。计划修改 internal/repository 超时处理和按实测必要的 pkg/ffmpeg、internal/services 校验，保留历史失败记录。
- 待验证源文件音视频时间戳、逐帧解码、成片质量、已发布视频保护、隔离库和部署机实际结果。

## 2026-12-20 15:34 +0800 完成 115 云下载归档及取消归档
- 仅提交 migrations/0064、internal 下云下载仓储、模型、服务、路由、接口与测试、admin-web/src 下云下载接口与列表及测试、CONTEXT.md、plan.md。保留既有 docs/examples/。管理端支持单条与批量归档、查看和还原，切换模式清空勾选，修正末页和窄屏布局。
- 隔离 PostgreSQL 下 go test ./... -count=1、go vet ./...、归档与播放保护定向竞态、管理端 1032 项测试和构建通过。浏览器模拟验证归档与还原、末页回退、播放源保护、Shift 和全选，检查 390、1024、1320 像素布局。未安装 golangci-lint，未部署或变更正式库。

## 2026-12-20 15:28 +0800 接通云下载归档存储与接口
- migrations/0064 与 internal 下 models、repository、services、handlers 增加独立归档时间和显式批量设置接口，按可见范围统一列表与入库批筛选。未更改任务心跳和下载状态。
- 新测试先暴露仓储缺少归档方法、前端缺少请求函数。隔离库复验归档与还原、分页、去重、过滤、活动任务及迁移回退通过。待补接口校验和管理端交互。

## 2026-12-20 15:27 +0800 规划 115 云下载归档与还原
- 通过 migrations/0064 增加归档时间，仅 internal 下管理端分页与计数按归档范围查询。保留哈希过滤、同链接去重、任务执行、入库批和播放关联。admin-web 增加独立批量归档选择、已归档入口与取消归档。
- 待验证默认隐藏、状态及批次组合筛选、重复操作、执行中任务、播放源保护、列表切换及末页回退，执行隔离库测试与管理端构建。

## 2026-12-20 11:15 +0800 完成 115 云下载播放源保护
- 仅纳入 internal/models、repository、services、handlers 的播放关联查询、清理拦截及测试，admin-web/src/views 云下载列表、清理判断及测试，以及 CONTEXT.md、plan.md。保留原有 docs/examples/。列表标明关联状态，刷新时排除已关联项，实际清理前仍加锁复查。
- 隔离 PostgreSQL 下 go test ./... -count=1、go vet ./...、相关仓储和清理接口及服务定向竞态测试通过。管理端 1029 项测试和构建通过，模拟浏览器验证禁选、单条菜单、全选、Shift、刷新剔除及批量请求。未安装 golangci-lint，未部署或操作真实云盘。

## 2026-12-20 11:13 +0800 复现播放源被勾选和清理提示不明确
- internal/models 增加播放关联与专用错误定义，internal/repository、services、handlers 和 admin-web/src/views 补回归测试。
- 隔离 PostgreSQL 测试复现普通下载任务缺少播放引用，服务测试复现已关联仍认领清理，接口未提示原因，管理端仍允许勾选。待修复复验。

## 2026-12-20 11:12 +0800 保护 115 云下载的云盘播放源
- 计划在 internal/repository、models、services 和 handlers 按当前云端播放引用提前拦截删除，保留实际删除前的加锁复查。admin-web 云下载列表同步禁选、隐藏单条清理、刷新时剔除失效选择。
- 待验证普通任务关联、云端入库、转本地、批量与单条错误提示、管理端选择和构建。

## 2026-12-20 10:46 +0800 完成管理端 AV 手动保存与发行核对
- admin-web 的 AVManualScrape、AVProfile、VideoList 和辅助函数已接入共享发行，手动保存前核对目标与同号发行。internal 下仅管理端预览生成短期候选标识，事务在取得视频锁后读取最新关联。CONTEXT.md 记录保存边界。未纳入原有 docs/examples/。
- 隔离 PostgreSQL 下 go test ./... -count=1、go vet ./...、AV 云端资料与预览定向竞态测试通过。管理端 1027 项测试和构建通过。模拟接口浏览器验证编辑入口、首次保存、同号选择、清空目标和欧美待确认。未安装 golangci-lint，未部署或写入正式库。

## 2026-12-20 10:39 +0800 打通 AV 候选确认与共享资料写入
- internal/services、internal/handlers、internal/repository 增加服务端候选确认、同号核对和关联事务，复用发行修订校验，保护手填、锁定字段及播放来源。修复域名前缀干扰番号识别。
- 原文件名测试先复现识别为空，修复后与隔离 PostgreSQL 云端视频首次保存、同号关联、旧修订回滚、演员与预览定向测试一起通过。待完成管理端入口与联调。

## 2026-12-20 10:34 +0800 排查 AV 手动刮削与视频编辑保存差异
- 范围为 admin-web 手动刮削与视频编辑入口、相关 AV 服务与接口。已发布视频优先复用共享发行，保护播放、手填和锁定字段，待确认视频保留原有转码门控。核对批次所涉文件名识别。
- 待验证选择视频、候选保存、同号与版本冲突、已有资料保护和待确认路径，执行定向测试与管理端构建。

## 2026-12-20 00:56 +0800 完成 FC2 刮削增强与首轮真实对照
- 复核补抓前跳过非 FC2、无交集不跨分类、图片请求保留保存时间、备图来源及无成功快照的处理。仅纳入 internal/services、internal/handlers、admin-web/src 的相关改动、十二张本地工单、docs/FC2刮削验收.md、CONTEXT.md 与 plan.md。保留 docs/examples/，未改动并行提交的转码工作。
- 通过隔离 PostgreSQL 下 go test ./... -count=1、go vet ./...、FC2 与 AV 定向竞态，管理端 1025 项及构建、模拟浏览器、双端 AV 详情单测。首轮 49/50 有资料、48/50 封面可解码，F44 和 F26 补查成功，未并入首轮。第三方受限、JavDB 登录后与真机展示待验，未部署或修改正式库。

## 2026-12-20 00:48 +0800 接通 FC2 站点、资料补全与管理端操作
- internal/services 与 handlers 接入 FC2CMADB、官方商品核验、第三方及 JavDB 号段核对、双路查询与受限暂停，支持同号合并、封面失败保留文字及按字段补抓。admin-web 增加分类推荐、真实番号检测和历史补抓。
- 定向服务及接口测试、并发竞态、隔离数据库原云视频资料任务、管理端 1025 项测试、构建及模拟浏览器操作通过。手机与 TV 详情相关单测通过，暂无真机连接。复核 50 条实际样本中目录与详情的标题差异。

## 2026-12-20 00:43 +0800 冻结 FC2 公开样本并复现资料丢失
- 独立导出 d349082，将目录中的 50 部影片冻结到本机私有目录。internal/services/fc2_baseline_test.go 通过部署机专用代理只读核对，独立验证标题及封面解码。
- 旧版本测试复现封面 404 中断文字保存、FC2 前缀变体未合并、近 30 天成功的站点被遗漏。管理端缺少 FC2CMADB，后台单站点串行超时。正在补齐对应路径。

## 2026-12-20 00:40 +0800 完成容器裁剪转码回归
- 本次提交仅包含 pkg/ffmpeg 下 ffmpeg.go、primary_test.go，internal/services 下 compression.go、compression_samples.go、compression_test.go、transcode.go，以及 CONTEXT.md 和 plan.md 的转码记录。保留其他并行开发与 docs/examples/ 文件。
- go test ./... -count=1、go vet ./...、开启 TEST_VIDEO_HARDWARE=1 的转码定向竞态测试通过。另用本机生成的 AVC 和 HEVC 裁剪旋转样片验证硬编、转封装和入库，尺寸、时长、帧数均符合预期。未安装 golangci-lint，未部署或重试原任务。

## 2026-12-20 00:40 +0800 统一按裁剪和旋转后的尺寸校验转码
- pkg/ffmpeg/ffmpeg.go 读取首条正片的 Frame Cropping，保留原始宽高并拒绝非法裁剪。internal/services 下 compression.go、transcode.go、compression_samples.go 使用显示尺寸选档、缩放、校验和入库。
- 定向测试和本机 MOV 样片复验通过。硬编与转封装均为 59 帧、2.95 秒，入库 1308×1744。补充探测参数及分辨率分档断言，继续全量和竞态检查。

## 2026-12-20 00:39 +0800 复现裁剪视频硬编误报和转封装入库偏差
- internal/services/compression_test.go 和 pkg/ffmpeg/primary_test.go 新增裁剪、旋转、异常尺寸与非法边界回归。go test ./pkg/ffmpeg ./internal/services -run FrameCropping -count=1 如预期失败。
- 用临时 Go 测试载入本机 MOV 样片，硬编复现 1440×1920 与 1308×1744 的原始报错，转封装成功但显示宽高仍为 1440×1920。待修复后复验。

## 2026-12-20 00:38 +0800 确认 FC2 刮削增强十二张工单
- 在 .scratch/fc2-scraper/issues 按依赖建立本地工单。先冻结样本，再并行验证数据源、完善上传及资料保存，接入多源合并、补抓和管理端诊断。影响 internal、admin-web、docs、CONTEXT.md 和 plan.md。
- 待进行联网对照、单元与集成测试、竞态检查、管理端测试和构建。保持正式资料只读，保留既有 docs/examples/。

## 2026-12-20 00:38 +0800 计划修复转码忽略容器裁剪的尺寸误报
- 本地生成 2.95 秒 MOV，1920×1440 编码帧含左右各 88、上下各 66 像素的裁剪和 -90° 旋转。ffprobe 报告原宽高，FFmpeg 解码得到 1308×1744，服务只按旋转预计 1440×1920。
- 拟在 pkg/ffmpeg 探测正片裁剪信息，internal/services 的转码参数、尺寸校验与入库共用裁剪后再旋转的显示尺寸。待补定向回归、样片硬编与转封装验证，更新 CONTEXT.md 并执行 Go 检查。

## 2026-12-20 00:13 +0800 完成 AV 演员关联修复与资料布局复验
- 仅纳入 admin-web/src/components 的 AVProfile、AVActorPanel、avActors 及测试，views 下的 VideoList 与 videoListPage 测试，internal/handlers 的 av_profiles 和 av_profile_actor_test、internal/models/admin.go、internal/repository/actor_repository.go、CONTEXT.md、plan.md。保留原有 docs/examples/。
- 本地隔离库验证预览不创建演员、头像服务失败、保存标题保留演员和关系来源、合并后别名回填。go test ./... -count=1、go vet ./...、接口与服务定向竞态检查、管理端 1003 项测试和构建通过。模拟浏览器复验核对取消与确认、保存、合并、手工移除及 320、375、768 像素和桌面布局。构建保留大分包提示，未安装 golangci-lint，未部署或修改线上数据。

## 2026-12-20 00:11 +0800 同步 AV 演员关系并重排视频详情
- internal/handlers、models、repository 返回已提交的演员名单和独立头像提示。AVProfile、AVActorPanel 与 VideoList 同步名单和编辑基线，按是否改动演员决定提交字段。默认打开演员关联，折叠重复演员合并、发行管理和字段来源策略。
- 隔离库接口测试、前端 26 项定向测试及模拟浏览器通过。复测确认后修改标题再保存，载荷没有演员字段，原演员及新演员均保留。合并后手动移除也生效，继续验证边界和全量测试。

## 2026-12-20 00:07 +0800 复现详情保存覆盖与头像失败误报
- 浏览器模拟确认演员乙后，详情保存仍只提交演员甲。新增 internal/handlers/av_profile_actor_test.go 和 admin-web/src/components/avActors.spec.js 验证核对、关联、合并和基本信息的草稿处理。
- 隔离库测试因头像失败返回接口错误，前端测试因同步逻辑缺失而失败，符合预期。

## 2026-12-20 00:05 +0800 计划修复 AV 演员关联被详情保存覆盖及资料排版
- 检查到 AVProfile.vue 关联成功只更新子组件，VideoList.vue 总是提交旧演员全量列表。拟同步关联和合并结果，保留未提交的基本信息，未修改演员时不重写关联。区分关联与头像补全状态，整理发行、演员、资料来源和媒体布局。
- 待在隔离库与模拟浏览器复现并验证确认、取消、头像失败、再次保存、手工增删、合并以及窄屏布局。

## 2026-12-19 22:58 +0800 完成 115 网盘选片关联状态和窄屏复验
- 提交范围为 internal/handlers/cloud_drive.go、internal/repository/cloud_video.go 及其测试、admin-web/src/components 下的 CloudPicker.vue、cloudPicker.helpers.js、cloudPicker.spec.js，以及 CONTEXT.md 与 plan.md。保留原有 docs/examples/ 未跟踪文件。
- 隔离 PostgreSQL 下 go test ./... -count=1、go vet ./...、仓储定向竞态测试和管理端 999 项测试、生产构建通过。Chrome 模拟接口验证两入口、长文件名和目录、详情演员、筛选、跨页更新、搜索及提交，320 至 1350 像素未见横向溢出。构建有既有分包提醒，未安装 golangci-lint。未访问真实网盘或部署。

## 2026-12-19 22:56 +0800 完成 115 选片关联批量匹配和详情查看
- internal/repository/cloud_video.go 与 internal/handlers/cloud_drive.go 每页批量匹配并返回已有视频，admin-web/src/components/CloudPicker.vue 和 cloudPicker.helpers.js 负责筛选、禁选、跨页更新和按需读取影片详情。
- 本机隔离 PostgreSQL 的 Go 全量测试、go vet 和仓储定向竞态测试通过。管理端定向测试与模拟浏览器两条选片流程通过，继续复核窄屏和长文本。

## 2026-12-19 22:52 +0800 补充 115 选片身份与跨页选择测试
- internal/repository/cloud_video_test.go 覆盖同账号文件、同内容、同名、跨账号、目录、转本地、匹配优先级和私有标识。admin-web/src/components/cloudPicker.spec.js 覆盖状态、筛选和跨页刷新。
- 本机隔离 PostgreSQL 上已有云端生命周期测试通过，新测试因尚无批量匹配方法与前端辅助函数按预期失败。

## 2026-12-19 22:51 +0800 计划展示 115 网盘选片时的入库关联
- 在 internal/repository 与 internal/handlers 按当前页批量匹配同账号的文件 ID 和 SHA-1，复用云端入库判重规则。admin-web 的 CloudPicker 在视频上传和手动关联入口展示状态，支持筛选、禁选和查看已有影片及演员。保留 115 原始分页和目录导航。
- 待执行仓储隔离库测试、管理端回归、构建与浏览器交互验证。

## 2026-12-19 22:44 +0800 完成可变帧率转码修复
- 提交范围为 internal/services/compression.go 及其测试、pkg/ffmpeg 的 check.go、ffmpeg.go 及 ffmpeg_test.go、CONTEXT.md 和 plan.md。保留原有 docs/examples/ 未跟踪内容。
- go test ./... -count=1、go vet ./... 通过。启用 TEST_VIDEO_HARDWARE=1 后，长片硬编与 VMAF 复验、受保护 HEVC 及 SDR 转换、可变帧率和异常拦截定向测试均通过。使用本地生成的样片，未部署或重试线上任务。

## 2026-12-19 22:43 +0800 修正硬编时基并复核异常帧率
- pkg/ffmpeg 的 AVC、HEVC 硬编采用源时基与可变帧率模式。internal/services 在平均帧率超差时复核主视频帧数及同口径时长，补充丢帧、补帧、变速和帧数未知的测试。
- 两条复现测试、转码参数、兼容视频处理及视频轨提前结束测试通过，待全量验证。

## 2026-12-19 22:41 +0800 复现转封装误报与硬编丢帧
- 在 internal/services/compression_test.go 增加可变帧率转封装测试，在 pkg/ffmpeg/ffmpeg_test.go 增加 AVC、HEVC 硬编测试。
- go test ./pkg/ffmpeg ./internal/services -run VariableFrameRate -count=1 如预期失败，转封装报“输出帧率发生变化”，两种硬编均只保留 241/300 帧。

## 2026-12-19 22:40 +0800 计划修复可变帧率视频转码失败
- 在 pkg/ffmpeg 保留硬编时间戳精度，在 internal/services 对平均帧率超差的成片复核正片帧数和时长。保留原有音轨、色彩和解码校验，补充测试与 CONTEXT.md。
- 本地样片已复现两种问题。MKV 转封装前后均为 80 帧却被判为帧率变化，混合 30/60 帧的 MP4 默认硬编从 300 帧降到 241 帧。待补回归并运行 Go 测试。

## 2026-12-19 20:49 +0800 完成 ED2K 预入库和 115 延后关联
- 在 admin-web 的入库参数与任务状态辅助函数中区分预入库、普通云端入库和本地入库，增加参数与状态测试。提交范围为 internal、admin-web/src、迁移 0063、CONTEXT.md 和 plan.md。未纳入原有 docs/examples/。
- 隔离 PostgreSQL 下 go test ./... -count=1、go vet ./...、云端入库定向竞态测试全部通过。管理端 78 个测试文件共 996 项通过，构建通过并提示部分产物较大。未部署，未使用真实 115 账号联调。

## 2026-12-19 20:46 +0800 接通 ED2K 预入库和云端绑定
- 迁移 0063 增加批次模式、任务视频引用与待关联状态。internal 的入库仓储原子创建任务和视频，发布时复用原视频。管理端批量入库、视频管理及云下载任务支持选择模式、查看状态、编辑资料和手动关联。
- 隔离 PostgreSQL 已通过预建、重复、失败重试、延后刮削、并发手动关联与迁移回退测试。管理端 994 项测试与构建通过。首次 Go 全量检查发现“我的上传”条件被源码测试锁定，已保留原条件并验证待关联记录不可见。待复验全量。

## 2026-12-19 20:38 +0800 验证预入库入口缺口
- 在 internal/services/cloud_ingest_batch_test.go 和 admin-web/src/components/CloudIngestBatchDialog.spec.js 增加模式校验与延迟刮削文案测试。
- Go 测试缺少预入库字段，管理端测试缺少预入库选项，均符合预期。隔离 PostgreSQL 上原云视频生命周期通过。

## 2026-12-19 20:37 +0800 计划新增 ED2K 预入库与 115 延后关联
- 在 migrations、internal 和 admin-web 复用云端批量入库。电影和 AV 可显式选择预入库，新任务与待关联视频同事务创建，绑定时保留原视频和编辑资料。失败或阻塞可重试或手动选取网盘文件，绑定前不刮削。
- 待验证重复、失败、并发、状态保护、资料保留及兼容性，执行 Go、隔离 PostgreSQL 和管理端测试与构建。

## 2026-12-19 19:51 +0800 完成 AV 资料手动生成竖版靠右裁剪
- 仅纳入 internal/services/av_artwork.go、internal/services/av_artwork_test.go、CONTEXT.md 和 plan.md，未纳入既有 docs/examples/。未部署。
- go test ./... -count=1、go vet ./...、Go 格式、差异及乱码检查均通过。

## 2026-12-19 19:51 +0800 修改 AV 竖版海报的水平裁剪位置
- internal/services/av_artwork_test.go 新增三色图测试，原实现左边缘为红色，未达到预期的绿色。internal/services/av_artwork.go 将横向偏移改为原宽减目标宽，CONTEXT.md 记录手动裁剪规则。
- AV 媒体缓存、代理图片和刮削裁剪模式的定向测试通过，全量 Go 验证进行中。

## 2026-12-19 19:50 +0800 计划调整 AV 资料手动生成竖版的取景
- 仅修改 internal/services/av_artwork.go 中的手动裁剪，保留右侧，维持 2:3 比例和纵向居中。已有主图与刮削配置不变。
- 待在 internal/services/av_artwork_test.go 用三色图验证取景，执行 Go 回归并同步 CONTEXT.md。

## 2026-12-19 18:56 +0800 完成 TV 端 A 版片库复验
- TvAvCatalog.kt 将遥控器确认键统一在松开时分派，短按播放、长按收藏。TvAvCatalogViewModel.kt 兼容只返回 id 的旧海报墙。纳入 TV 工程、TV 片库服务与测试、CONTEXT.md 和 plan.md，保留已有 docs/examples/ 不纳入。
- TV 单测 547 项通过，调试包两种架构构建成功。隔离 Android 35 模拟器连接本地新旧模拟接口，验证 18+ 入口、海报 404 与空地址、缺简介、跨页焦点、一次长按仅切换一次收藏、短按直接播放及返回、发售时间排序和旧服务端提示。未连接真实片库、未部署或在实体电视测试。

## 2026-12-19 18:50 +0800 完成 TV 端双列卡片并检查遥控操作
- TV 版本 155 / 0.1.155，接入 TvAvCatalog、TvAvCatalogViewModel、视频仓库与路由。全量 TV 单测与 assembleDebug 通过。
- 1920×1080 Android 模拟器配合模拟接口，核对缺失资料、404 海报、单击播放和跨页返回。发现长按确认被识别为播放，待修正。

## 2026-12-19 18:42 +0800 接入按账号查询的 AV 卡片数据
- internal/handlers/tv.go、internal/services/tv_auth.go、internal/models/app.go、internal/repository/tv_av.go 为独立的 AV 卡片视图增加关键词、片单、画质与缺失资料筛选，按视频 ID 稳定分页。未绑定资料时仍返回视频，原海报墙查询不变。
- PostgreSQL 临时表用例通过，go test ./... -count=1 与 go vet ./... 通过。待接入 TV。

## 2026-12-19 18:39 +0800 补齐 TV 片库的边界用例
- internal/repository/tv_av_test.go 以 PostgreSQL 临时表覆盖有无共享资料、未就绪视频、账号隔离与筛选排序。TvAvCatalogTest.kt 覆盖占位、播放标识与奇数末行焦点。
- Go 与 Android 定向测试确认新查询和映射函数尚未实现，待接入后复验。

## 2026-12-19 18:37 +0800 将选定的 A 版接入 TV 端 AV 片库
- 设计依据为独立分支 codex/tv-av-h5-prototype 的 388f168。18+ 入口打开全屏双列卡片，复用 TV 海报墙路由和播放器。海报缺失或加载失败保留占位，简介缺失保留等高信息区。应用内不包含原型切换器或演示数据。
- 在 internal 的 TV 片库接口增加 AV 卡片查询，按账号取得收藏与进度，关联可选共享资料，保留未绑定影片和原海报墙契约。android-tv-app 接入分页、排序、筛选、搜索、直接播放和返回焦点，递增 TV 版本，更新 CONTEXT.md。
- 待验证缺失资料、用户隔离、筛选与排序，执行 TV 单测与调试构建、Go 测试和代码复核。

## 2026-12-19 16:56 +0800 完成管理端 AV 刮削布局与窄屏复验
- 仅提交 admin-web/src/views/AVManualScrape.vue、precisionOpsRollout.spec.js、admin-web/src/components/AVNetworkSettings.vue、AVSiteSession.vue、CONTEXT.md 和 plan.md。消除列表外溢，窄屏改用单栏和图标配置入口，站点限速提示跟随对应字段，步骤圆角使用主题变量。未纳入既有 docs/examples/。
- 管理端 npm test 991 项与 npm run build 通过，构建保留包体积提示。Chrome 模拟接口覆盖 320 至 1440 像素的长文本、识别、站点与会话、键盘选择、保存、空结果、手动输入和待确认回填，未发现容器横向溢出。未访问真实站点或写入视频。

## 2026-12-19 16:52 +0800 完成 AV 手动刮削主流程重排
- AVManualScrape.vue 将查询选项折叠，整合详情和编辑，按选择显示候选及目标视频提示。配置抽屉分站点会话和站点海报两页。
- 定向测试 75 项通过，双栏选择器断言待对齐。模拟接口完成查询、键盘选候选、保存、手动填写及待确认回填。浏览器发现候选列表负外边距超出 4 像素，窄屏页头和限速提示仍需调整。

## 2026-12-19 16:49 +0800 确认 AV 刮削页面的回归检查
- admin-web/src/views/precisionOpsRollout.spec.js 增加查询位置、独立配置抽屉、输入提示与结果顺序检查，保留通用刮削页头约束。
- 旧页面定向测试 3 项按预期失败，63 项通过。浏览器复现手机端固定标签宽度挤压站点选择和提示文字。

## 2026-12-19 16:48 +0800 规划管理端 AV 手动刮削页面重排
- 调整 admin-web 的 AVManualScrape.vue、站点配置组件及页面回归测试。查询按钮贴近输入区，配置移至独立抽屉，选择候选后集中核对和保存。保留手动填写、待确认回填及站点会话操作，不调整服务端接口。
- 待验证定向测试、管理端测试和构建，以及窄屏、长文本、配置与保存流程。

## 2026-12-19 15:17 +0800 完成 AV 会话检测复核并更新工单范围
- 补齐管理接口不回显测试、JavDB 退出入口和公开详情区分、会话失效提示、旧配置过滤与分站限速回归。更新 CONTEXT.md、docs/AV刮削质量基线.md 和 .scratch/av-scraper-core/issues/ 下的 05、06、08、09、13，保留历史结果。
- 已通过隔离 PostgreSQL 的 go test ./... -count=1、go vet ./...、刮削定向竞态测试、管理端 npm test（990 项）与 npm run build。构建存在包体积提醒。AV 专用代理匿名复测中 JavDB 前四条匹配后要求登录，JavBus 要求年龄验证。未提供已验证会话，工单 13 保留后续实站验收，未批量更新影片或部署。

## 2026-12-19 15:12 +0800 移除 DMM 并接入 JavDB、JavBus 独立会话
- 已删除 DMM 抓取和站点选择逻辑。internal/services、internal/repository、main.go 与管理接口支持按站加密、环境变量回退、真实详情检测、受限冷却与小数限速。admin-web 增加会话操作、任务提示及检测入口。
- 先用定向测试复现旧站点可用及受限分类混淆。修复后隔离 PostgreSQL 全量 Go 测试、管理端 990 项测试与构建通过。正在复查实际代理请求和凭据边界。

## 2026-12-19 15:04 +0800 调整 AV 站点范围并优先处理登录与验证
- 按用户决定移除 DMM 新请求、配置及入口，保留历史资料。先用失败用例覆盖 JavDB 登录、JavBus 年龄验证和跨站隔离，再在 internal/services、internal/repository、internal/handlers 与 admin-web 接入分站加密 Cookie、失效提示和真实详情检测。保留 AV 专用代理，兼容既有环境变量。
- 计划验证后端定向、全量与竞态测试，管理端测试和构建。已登录实站验证依赖管理员完成官方登录或验证。

## 2026-12-19 11:16 +0800 提交 AV 刮削工单 01 至 12 的开发成果并记录工单 13 阻塞
- 后端与 CONTEXT.md 见 b3edbc0，管理端见 2f25eed，手机和 TV 见 4121a6c。修正整页登录误判、带下划线的 Jav321 详情、404 误报、跨站海报代理归属和预览敏感信息。更新 .scratch/av-scraper-core/issues/ 的验证状态及 docs/AV刮削质量基线.md，保留原有 docs/examples/ 不纳入。
- 带隔离 PostgreSQL 运行 go test ./... -count=1、go vet ./... 和刮削定向竞态通过。上架日期统计口径单独复验通过。管理端测试与构建、双端单测及调试构建通过，未真机安装。已只读复验 3 条线上污染简介，均可过滤。固定组实际确认命中 3/30，Jav321 片商及上架日期各 3/3。额外 24 条 Jav321 探测取得 23 条待核实详情。
- JavDB 需登录，JavBus 年龄核验，DMM 地区限制。三站详情及双端真机未通过实测，工单 13 保留未通过，按已确认依赖暂不开展 14。未部署、未写入线上资料。

## 2026-12-19 11:08 +0800 接入四站解析、任务诊断、媒体及双端展示
- internal/services 四站按明确番号或内容标识核验。Jav321 单独保留上架日，实测带下划线的详情链接先失败后修复。JavDB 登录面板在 nav 内，新增回归并识别为需要登录。JavBus 和 DMM 返回年龄及地区限制，记录受限并停止同站重复实测。
- internal/handlers、repository、admin-web 新增部分成功、预览重试、待确认候选、字段选择及受保护媒体。独立评审提出的多番号、跨来源数字前缀冲突和分站代理问题已修正。隔离库用例更新后定向复验通过。管理端 988 项通过并完成构建。手机 0.1.16、TV 0.1.154 新增作品信息，单测 182 和 543 项及调试构建通过。待最终全量与竞态复验，未安装真机。

## 2026-12-19 10:55 +0800 复现旧版误匹配并接入原号和候选证据
- 基线 13541d0 在隔离目录复现唯一近似项漏选、多义未提示和重复查询。internal/services/av_numbers、av_evidence 及抓取入口接入原号与历史关联键分离、逐站变体、精确优先和歧义保护。internal/models、repository、handlers 使用扩展 JSON 兼容老发行。无效页面、简介及图片过滤已接入新旧流程。
- 定向回归已通过候选、欧美原文件及预览回退。新增站点用例复现错误请求相近号、JavDB 字段缺失、Jav321 未取详情及标题冒充品番。实测部分站点返回受限页，继续做逐站解析和任务展示。

## 2026-12-19 10:48 +0800 启动 AV 刮削内核工单开发
- 以 13541d0 为基线，先对照 .scratch/av-scraper-core/issues/ 记录真实样本验证条件、实现番号与无效内容回归，再按依赖接入候选核验、站点解析、共享资料与任务诊断。涉及 internal、管理端、必要的客户端和文档。仅做开发验证，不部署，不自动更新线上历史资料。
- 待验证实际站点与脱敏样本、Go 定向及全量、受影响前端及客户端测试和构建。各站受限与无法实测部分独立记录，保留原有 docs/examples/。

## 2026-12-19 10:42 +0800 确认 AV 刮削内核重构计划
- 在 .scratch/av-scraper-core/issues/ 单独发布 14 张本地工单，保留上一轮工单。先建立真实质量基线、规范番号与过滤无效内容，再按站点改造 JavDB、JavBus、Jav321 和 DMM / FANZA，完善多源资料、图片及任务诊断。对照 Amane 的规则，用 Go 独立实现，保留 AV 专用代理与电影、115 播放的隔离。
- 计划按至少 30 个真实样本及原有 3 部问题影片验收，四站实际抓取验证通过后才进入可预览、可回退的历史资料修复。本轮仅拆单，开发及真实验收待执行。

## 2026-12-18 23:47 +0800 完成 AV 任务、资料和双端展示的本地复验
- 补齐站点原始字段保存、代理预览图、图片鉴权、仅抓取供预览、同一发行并发去重、演员合并核对和入队失败保护。记录于 docs/AV刮削验收.md、决策 0041、CONTEXT.md 和 16 张本地工单。仅纳入本轮 Go、0062 迁移、管理端、双端及相关文档，保留已有 docs/examples/。
- 隔离 PostgreSQL 的 Go 全量、go vet、定向竞态通过。管理端 984 项、手机 180 项、TV 541 项及各端构建通过，管理端有大包提示。Chrome 模拟接口复验通过，开发机三个站点入口经指定代理跟随重定向后均为 200。未部署，真实片源和双端真机待验。

## 2026-12-18 23:35 +0800 接入共享资料、云端任务和手机及 TV 详情
- 0062 新增发行、关联、来源快照、翻译缓存与独立任务。接入 Go 管理与详情接口、云端预设、管理端视频列表及双端展示。手机 0.1.15，TV 0.1.153。
- 新仓储用例先因接口缺失失败。隔离库模拟云端刮削发现旧预览聚合会丢失站点专有字段，已改用聚合前候选并通过部分失败、只重试失败站点、缓存、回滚测试。管理端修正组件目录和标签页约束后 984 项通过。两端单测与调试构建通过，继续检查并发与权限。

## 2026-12-18 23:22 +0800 接入 AV 专用代理、站点检测和番号预览
- 修改 internal/services、models、handlers 与管理端 AV 刮削页。新测试先因缺少网络策略和识别入口失败，接入后发现 DMM 旧超时约定和图片模拟客户端需要适配，修正后服务与处理器测试通过。
- 管理端刮削助手 8 项测试和构建通过，有大包提示。模拟代理验证了重定向、代理故障不直连和站点显式直连。未连接真实上游。下一步用隔离 PostgreSQL 验证资料和云端任务。

## 2026-12-18 23:15 +0800 实施 AV 刮削 16 张工单
- 先在 Go 服务及管理端隔离 AV 网络、检测站点、规范化番号。再以增量迁移关联发行与视频，接入 115 异步补资料、来源和聚合，最后完成资源、任务及手机和 TV 展示。保留电影路径及欧美本地待确认门控。
- 计划按工单组执行模拟网络、服务及仓储测试、管理端测试构建和双端测试构建。保留已有 docs/examples/，不部署。

## 2026-12-18 23:14 +0800 发布 AV 刮削本地工单
- 在 [工单目录](.scratch/av-scraper/issues/) 写入 16 张工单，共 66 项验收条件。可从 [01 AV 刮削专用代理](.scratch/av-scraper/issues/01-proxy.md) 和 [04 番号识别与规范化](.scratch/av-scraper/issues/04-code-recognition.md) 独立开始。
- 已核对 21 条依赖与确认方案一致，链接指向正确且无环，中文编码、状态与未勾选验收项检查通过。本次只发布工单，未运行应用测试或实测代理。

## 2026-12-18 23:12 +0800 规划 AV 刮削本地工单
- 按已确认的五阶段方案，在 `.scratch/av-scraper/issues/` 创建 16 张独立中文工单，保留原编号、依赖和双端范围。只规划 AV 功能，不改运行时、部署配置或电影流程。
- 计划核对工单格式、依赖图及验收条件，重点检查代理隔离、115 播放兼容和同番号误关联风险。

## 2026-12-18 22:48 +0800 修正 115 在线播放部分片段的音频时长
- 在 internal/cloud/audio_clock.go 与 drive.go 校验单音轨 AAC 帧数和 PES 时间戳。仅对确认偏差的在线播放片段修正音频并复制视频，internal/handlers/cloud_drive.go 切换到播放专用读取。同步 CONTEXT.md 和 audio_clock_test.go。
- 真实样本只读复验 7 个异常片段，修正前后解码画面哈希一致，连续片段音频衔接偏差不超过一帧 AAC。普通和混合片段原样返回。Go cloud、handlers、services 测试及 cloud、handlers 静态检查通过。修正后的手机体验待复测。

## 2026-12-18 22:44 +0800 排查 115 手机播放短暂停顿
- 部署机日志显示 17 个分片均在一秒内返回。抽样发现部分片段 AAC 帧按 44.1 kHz 解码为 10.89 秒，实际时间轴约 10 秒。计划在 internal/cloud 验证音频时钟，按检测结果只修正异常片段，保持视频和正常片段不变。用合成分片、真实样本只读对照和 Go 回归验证。

## 2026-12-18 20:36 +0800 完成 115 云端入库一期复验与接入记录
- 完善 internal/services/cloud_localize.go 的清单时长核对和提交结果不确定时的文件保护，补充管理员令牌隔离与封面关联测试，更新管理端 HLS 预览与 AV 地区选择。补充 CONTEXT.md、docs/adr/0041、播放调研文档和本地工单状态。
- 启用两组隔离数据库测试后 Go 全量、go vet、定向竞态检查通过。管理端 75 个测试文件共 984 项通过，构建成功，有大包提示。Chrome 用测试 HLS 验证鉴权、起播、跳转和失败项重试。未部署，仍需验证手机和 TV 真机、上游真实过期及长时间播放。

## 2026-12-18 20:31 +0800 接入 115 选片、云端入库、双端播放和转本地
- 新增 migrations/0061、internal/cloud、repository、services、handlers 与 main.go 接线。管理端支持网盘多选、已完成任务、工具箱和论坛批量入口。手机及 TV 启用 Media3 HLS 并升级版本。新流程不调用刮削。
- 隔离 PostgreSQL 完成迁移、回滚和生命周期测试，Go 全量测试、管理端 982 项测试与构建、双端单测和调试构建通过。部署机只读取目录、搜索、清单及首段和中段，本机模拟接口验证跨目录选择及失败重试。待补充时长保护和回归。

## 2026-12-18 20:09 +0800 115 云端 AV、电影双存储一期
- 按已确认的 11 张本地工单推进。先实现选片与受控 HLS 转发，再新增独立云源绑定、双端播放、关系及批量导入、免落盘任务和转本地。涉及 migrations、internal、main.go、管理端、双端与文档。保持本地入库原样，新增入口禁止刮削。计划验证 Go、管理端、双端测试构建与迁移。

## 2026-12-18 16:20 +0800 记录 115 跨机 HLS 播放验证结论
- 更新 `docs/115-cloud-playback-exploration.md`。部署机浏览器读取清单和分片时，本机 Chrome 两个 1080p 样本均可起播并跳转。首个样本的清单直连和分片直连失败。原画未取得地址，双端和续期待验证。
- 已关闭 SSH 隧道，临时程序已移入本机废纸篓，检查新增内容和差异格式。未修改项目运行时或部署配置。

## 2026-12-18 16:20 +0800 补录 115 跨机播放测试计划
- 将部署机 115 浏览器取源与本机 Chrome 的直连、部分转发、完整转发对照结果补入 `docs/115-cloud-playback-exploration.md`，区分已验证现象与未确认原因。检查文档差异及敏感信息，不保留媒体地址、文件标识和临时测试程序。

## 2026-12-18 15:17 +0800 完成 115 云盘临时播放调研文档
- 新增 `docs/115-cloud-playback-exploration.md`，记录原画和 HLS 取源、临时代理、现有云下载自动落盘行为及手机与 TV 的验证条件。仅记录方案，未接入播放功能。
- 已对照两个上游提交和当前项目核对 20 处源码与文档链接。纯文档变更，未运行应用构建或实机播放测试。

## 2026-12-18 15:16 +0800 记录 115 云盘临时播放调研计划
- 在 `docs/115-cloud-playback-exploration.md` 整理两个上游仓库的取源和代理实现、现有浏览器会话与双端播放器的接入点，以及部署机验证清单。仅讨论已登录的 115 浏览器，不改动运行时。
- 待核对源码引用、文档链接和差异格式。实机验证留作后续工作。

## 2026-12-17 22:49 +0800 主视频轨取样验证通过
- pkg/ffmpeg 按主轨相对起点和时长检查解码，internal/services 对比源与成片视频轨结束时间。补充测试、验收文档和 CONTEXT.md。任务 40513 旧版重试生成的临时成片与原视频轨均为 137612 帧、4591.653733 秒。只读验证旧采样位置 0 帧，按视频轨提前约一秒可正常解出画面。
- 先复现音频尾声误报及实际截断漏检，再通过定向测试、go vet、含硬编和临时 PostgreSQL 的 Go 全量测试、定向竞态检查。未新增历史任务。

## 2026-12-17 22:47 +0800 修正音频拖尾导致的播放文件末段误报
- 任务 40510 在容器结束前一秒 4591.66 秒处未解出视频。部署机原片主视频轨起点 0.012 秒、时长 4591.653733 秒、最后画面时间戳 4591.632367 秒，音频 4592.661333 秒。按旧校验在原片复现 0 帧，前移一秒可解出 18 帧。旧版未执行该分段检查。
- 在 pkg/ffmpeg 使用主视频轨相对起点和时长选择首中尾窗口，无有效轨道时长再使用容器时长。internal/services 继续核对输入输出视频轨，防止误放行真实截断。用真实音频拖尾和损坏样本、硬编及全量回归验证，不改变压缩码率、VMAF 或历史任务。

## 2026-12-17 21:08 +0800 兼容版常规码率和单次编码验证完成
- internal/services 兼容转换在片源码率可用时限制首档和补试预算，停用额外上浮和独立高档，成片复验分数不足时不再整片重编。可选压缩规则、SDR 转换与事务清理不变。管理端统一显示兼容播放版，已更新测试、CONTEXT.md、docs/视频硬件压缩验收.md。
- 先复现 5000 kbps 回退和二次编码，再验证 1080p 59 分钟封顶 2550 kbps、720p 81 分钟封顶 1100 kbps，以及高帧率和低码率源。隔离 PostgreSQL 硬件测试完成兼容发布、清理和整片解码。Go 全量、go vet、定向竞态、管理端 7 项测试与构建通过，仍有大分块提示。

## 2026-12-17 21:02 +0800 兼容播放使用常规码率，取消独立高码率档
- 上一版必要兼容转换在试压或复验失败时直接按分辨率升至最高档，且可能重复编码整片。将必要转换限制在对应时长的常规档内，结合片源视频和音频预算控制目标，不再为成片评分不足额外硬编。保留可选压缩每段 90 分与 10% 收益要求、SDR 转换、播放验证、事务发布与清理。
- 更新 internal/services、管理端结果标识、测试与文档。验证不同帧率、低码率源、试压失败和成片复验不足、隔离库硬编发布。部署前检查旧任务状态，避免重启打断处理。

## 2026-12-17 20:34 +0800 高码率兼容版通过硬件、发布及清理验证
- internal/services 将必须转换的低分或缺测候选转入高码率兼容档，成片复验失败最多补编一次。管理端展示 playback_fallback 与真实评分和体积变化。复用现有事务发布及旧文件清理，更新 internal/queue 集成测试、服务端和管理端测试、CONTEXT.md 与验收文档。
- 先复现试压及成片低分时未生成播放文件，再验证低分、评分不可用、解码失败、原流可播与存量回退。隔离 PostgreSQL 及真实 VideoToolbox 测试对 301 秒 Main 10 合成片模拟试压低分，生成 AVC 和 AAC，发布 ready、旧片清理和整片解码均通过。Go 全量、go vet、定向竞态、管理端 7 项测试与构建通过，仍有大分块提示。部署机只读样段测得 5 Mbps 三段均超过 90 分。仅部署，历史重试由用户手动完成。

## 2026-12-17 20:29 +0800 必要兼容转换在压缩未达标时仍生成可播放版本
- 部署机任务 40501 至 40504 实为同一条 Main 10 SDR 视频，长片两档试压失败后任务直接结束，未生成主播放文件。将节省空间的画质判断与可播放交付分开。原流可播及存量优化继续执行逐段 VMAF 90 分和收益回退。
- 对必须转换的源，试压不合格、无法评分或成片评分不合格时启用独立高码率硬件兼容档，保留音视频、色彩、时长与解码校验。涉及 internal/services、发布流程及必要的元数据、测试、管理端与文档。用隔离数据库和硬编样本验证发布，避免批量重试历史任务。

## 2026-12-17 20:21 +0800 长视频逐段 90 分验证完成
- 修改 internal/services 的试压、成片复验、88 分补试分界及存量预估版本，更新管理端提示与测试、CONTEXT.md 和 docs/视频硬件压缩验收.md。保留 SDR 转换与同色彩参考评分，未更改硬编参数或历史视频。
- 测试先复现 89.99 分被接受及 88 分未触发补试，再确认边界、历史样段拒绝和成片回退。go vet、开启硬编、长片样段与隔离 PostgreSQL 的 Go 全量测试、定向竞态、管理端 6 项测试与生产构建通过，管理端仍有分块体积提示。

## 2026-12-17 20:19 +0800 恢复长视频逐段 VMAF 90 分，保留短视频 SDR 转换
- 仅回退 c91968a 放宽的长视频画质判定，试压及成片复验每段至少 90 分，低于 88 分使用提高后的补试预算。保留按时长选档与节省空间上限、短视频 10bit、HDR、杜比视界转 8bit SDR 及同色彩参考画面。
- 同步管理端确认提示和预估版本、服务端边界与回退测试、验收文档和 CONTEXT.md。进行硬件及隔离数据库验证，按已有部署约定不重试或替换历史视频。

## 2026-12-17 20:05 +0800 短视频 SDR 转换及长视频节省空间策略验证完成
- internal/services 与 pkg/ffmpeg 对短视频分类启用 SDR 转换并复用同一评分参考流，长视频调整为样段平均至少 75 且每段至少 60，试压与复验一致。管理端确认前提示降位深和实际收益条件，更新 CONTEXT.md、docs/视频硬件压缩验收.md。
- Go 全量测试、go vet、定向竞态与管理端 6 项测试及生产构建通过，启用了本机硬编和隔离 PostgreSQL。部署机补装并校验 MoltenVK 1.4.2。合成片验证三条 SDR 转换路径，未实测真实杜比视界片源。任务 40498 的片源仅隔离试压，1350 kbps 最低 66.22、平均 76.15，已清理临时文件。按用户选择只部署，不重试历史任务。

## 2026-12-17 19:56 +0800 短视频统一输出 SDR，长视频优先节省空间
- 任务 40498 的 81 分钟 HEVC Main 10 SDR 在长片试压之前被分类限制拦住。对 short 的新策略启用 10bit 降位深、HDR 和杜比视界转 BT.709 SDR，保留其他分类和旧策略的色彩边界。验证输出色彩和同基准试压，不直接改写色彩标签。
- 按既有 5 分钟长片界限降低试压与复验门槛，约束必要兼容转换的补试预算，保留存量替换的收益和事务保护。涉及 internal/services、pkg/ffmpeg、相关测试和文档。先做部署机管道试压和本机硬编验证，不批量替换历史原片。

## 2026-12-17 19:36 +0800 长视频节省空间策略完成本地验证
- 本次仅纳入服务端压缩、管理接口、后台队列与事务发布、管理端排序和确认、测试、CONTEXT.md、plan.md 与 docs/视频硬件压缩验收.md。无数据库迁移、客户端改动或生产批处理。保留原有 docs/examples/ 未跟踪内容。
- Go 全量测试、go vet 和定向竞态检查通过。启用本机硬件与临时 PostgreSQL，验证合成片、过期版本、重复任务、写库失败、共享文件拦截及封面保护。通过临时测试覆盖管理 API 预估、拒绝旧版本与模拟入队。管理端 74 个测试文件、981 项用例及生产构建通过，仍有大分块提示。未部署。

## 2026-12-17 19:30 +0800 长视频试压校准与存量优化入口
- 先用时长边界测试复现 5、30、60 分钟原先没有改变预判档位的问题。internal/services 统一候选与预估，internal/queue 和 repository 引入带版本校验的单文件后台任务，admin-web 增加大文件排序、预估与确认。高位深、额外音轨、内嵌字幕与无法确认的文件跳过存量优化。
- 30 分钟 1080p 合成片在 1.2、2 Mbps 下分别为 86.61、89.79 分。保持两次试压上限，首档最低分小于 88 时在收益预算内允许补试档上浮至多 25%，2.5 Mbps 实测 91.62。半小时低分辨率合成片走完实际发布。回退、取消提交、存量文件不换路径的定向测试通过，待全量复验。

## 2026-12-17 19:21 +0800 按时长优化长视频并为存量文件提供单条入口
- 在 internal/services 统一入库预判、试压和预估。5、30、60 分钟分档，1080p HEVC 候选分别为 1500～2500、1200～2000、1000～1800 kbps，AVC 与其他分辨率独立适配。保留画质 90、收益 10%、硬件编码、色彩与终端限制。
- 管理端视频列表优先列出长时、高码率且体积大的文件，管理员可预估单条并确认后提交后台优化。沿用视频锁、实际源复核和事务切换，保护现有文件、附件与元数据，不批量处理生产片库。涉及 admin-web、internal/handlers、queue、repository、main.go、测试和文档。
- 先验证时长边界、同类短视频按时长选档、失败回退与旧文件保护，再做隔离数据库、真实硬件、全量 Go 和管理端验证。

## 2026-12-17 19:10 +0800 区分 10bit SDR 与 HDR 的播放限制
- internal/services/compression.go、compression_test.go 分开报告已确认 BT.709 的 HEVC 10bit SDR、HDR、其他高位深或广色域。用本次任务参数复现后通过回归，默认播放能力边界不变。
- go vet、Go 全量与开启硬件的 SDR、PQ、HLG 定向测试通过。部署机原片全程读取成功，首中尾可解出画面与声音。隔离临时目录启用短视频 HEVC 复用，服务输出与输入均为 687650660 字节，SHA-256 一致。未改线上数据及配置。

## 2026-12-17 19:08 +0800 排查短视频 HEVC Main 10 兼容性提示
- 部署机任务 40389 为 HEVC Main 10、BT.709 SDR，原视频流约 2.07 Mbps。短视频的 HEVC 未开放，原错误把位深与 HDR 混在一起。三个 3 秒 AVC 试压样本在 1.75 与 3.2 Mbps 均有画质不达标的窗口。
- 先在 internal/services/compression_test.go 复现并在 compression.go 分开给出 SDR 与 HDR 的处理原因，保持真实 HDR、杜比视界和未知色彩保护。按授权决定是否复用原画。

## 2026-12-17 16:55 +0800 复核竖屏尺寸并记录 07、10 的实测边界
- internal/services/transcode.go 与 compression_test.go 统一按显示尺寸写库，带旋转矩阵及附图样本通过。新增 compression_compare_test.go 隔离样本对照入口，docs/视频硬件压缩验收.md 记录参数、计时范围、放行条件与回退方法。更新 .scratch/video-hardware-compression/issues 下十张票据，未实测的验收条件保持未勾选。
- Apple M2 两路短片组合计节省 13.38%，5 分钟动静混合合成片单列节省 76.23%。短片总体及 1080p 并发速度未达初始目标。无真实片库副本和已连接的目标终端，未开放额外 HEVC 类型，未改生产配置。
- 最终 go vet、开启硬件与隔离数据库的全量 Go 测试、服务与队列等定向竞态检查通过。管理端 978 项测试及构建通过。

## 2026-12-17 16:51 +0800 09 管理端显示实际压缩结果
- admin-web 任务监控页和视频详情共用中文压缩结果组件。显示实际文件精确字节、节省或反增、编码及采样耗时、试压档位和复验分数。缺测与零收益分别展示，任务号不匹配时不展示其他批次结果。
- 修正任务标题与编号布局回归后，管理端 74 个测试文件、978 项用例及生产构建通过，构建有大分块提示。服务端 go vet、全量测试、隔离 PostgreSQL、硬件编码与 10bit 样本验证已通过。

## 2026-12-17 16:50 +0800 视频硬件压缩 01、03～08 的安全发布与编码决策
- internal/services、pkg/ffmpeg、internal/queue、internal/repository、internal/handlers 及配置接入独立主文件、事务切换和受管清理。兼容流优先复用或只处理音轨和封装，硬编以实际节省至少 10% 为可选替换门槛。限制追加 HEVC 类型，保留旧编码策略开关。
- 中长片分段比较非关键帧负载，最多试两档，成片复验同一窗口。合成竖屏 60fps AVC 在 5 Mbps 下低于 90 分，改为 9 Mbps。10bit 测试暴露部分容器标记缺失，已改用码流标记构造样本并阻断不明高位深源。
- 已验证隔离数据库事务失败与重复投递、共享文件保护、真实 FFmpeg 帧一致性、HDR 标记、硬编失败、取消、评分缺失与画质回退。定向竞态检查通过。全量复验进行中。手机、TV 和管理网页实播尚未验证，不扩大 HEVC 默认范围。

## 2026-12-17 16:24 +0800 02 正片、码率和方向探测
- pkg/ffmpeg 的正片与兼容探测排除封面并区分位深和 HDR，按流估算视频预算；internal/services 转码档位归一长短边。
- 先复现封面误选与竖屏分档失败，修复后正片、容器未知开销、旋转、帧率与转码计划定向测试通过，差异检查通过。

## 2026-12-17 16:19 +0800 视频硬件压缩 01～10 实施方案
- 先以独立输出路径和任务持久化切换保护主播放文件，校准正片探测。随后接入兼容流复用、硬编、色彩保护和抽样验收，最后展示管理端收益并做硬件对照。范围涉及 pkg/ffmpeg、internal/services、internal/queue、管理端、相关配置和测试。
- 每阶段先做定向验证，收尾进行全量与独立复核。HEVC 扩展需对应终端实播通过，未验证类型保持原兼容路径。仅用隔离媒体测试，不重压存量片库或部署。

## 2026-12-17 16:16 +0800 视频硬件压缩子任务本地发布
- 在 .scratch/video-hardware-compression/issues/ 新增 01 至 10 共 10 张独立票据，均标记为 ready-for-agent，附前置任务和父规格链接。原规格保持开放且未修改。
- 已核对 43 项验收条件、13 条前置依赖、链接、UTF-8 和历史计划保留情况。仅 01、02 无前置任务。仅发布本地文档，无需应用构建或测试，未推送。

## 2026-12-17 16:15 +0800 视频硬件压缩任务拆分方案
- 按已确认的 10 张票据及前置关系，在 .scratch/video-hardware-compression/issues/ 分别发布本地 Markdown 任务。01 安全切换与 02 正片探测可以先行，其他任务按依赖解锁。
- 范围为本地任务与 plan.md，保持父规格、业务代码和已有未跟踪目录不变。待核对 43 项验收条件、状态、依赖与引用。

## 2026-12-17 16:04 +0800 视频硬件压缩规格本地发布
- docs/wayfinder/tickets/video-hardware-compression.md 标记为 ready-for-agent。列明免转码与兼容转换、硬编试压、主播放文件安全切换及失败恢复规则，以真实片源校准体积、质量和速度目标。
- 已检查票据标签、七节规格、19 条用户故事、UTF-8 和 plan.md 的历史内容。仅更新文档，无需构建或运行应用测试，未发起公开议题或推送。

## 2026-12-17 16:03 +0800 视频硬件压缩规格整理方案
- 根据媒体存储空间优先、转码音轨映射策略、主播放文件大小和杜比视界安全播放约定，整理 docs/wayfinder/tickets/video-hardware-compression.md，以现有视频转码任务为验收入口。
- 范围为本地规格票据和 plan.md。待检查票据标签、模板完整性、测试依据和中文编码，不执行功能开发或重压媒体。

## 2026-12-17 09:42 +0800 论坛单帖批量入库与排版验收
- 提交范围为管理端 ForumPostList、ForumIngestDialog、CloudIngestBatchDialog、forumIngest.helpers 及相关测试，Go 云下载和入库批模型、仓储、服务与测试，CONTEXT.md、ADR 0040、plan.md。保留既有未跟踪目录 docs/examples/。
- 管理端 73 个文件共 974 项测试通过，生产构建通过，保留既有大分包提示。临时 PostgreSQL 验证受限帖、排除帖、普通导入和短剧导入状态。Go 全量测试、go vet 及云下载服务与仓储定向竞态检测通过。本机无 golangci-lint。
- Chrome 使用生产包及模拟接口验证四种宽度、深浅主题、展开收起、单条操作、关闭重开、部分失败、续选与批次跳转。83 条链接排除重复、压缩包、已入库、已归批各一条，手动取消一条、放行未知格式一条，两批分别提交 50 和 28 条。未连接真实 115，未部署。

## 2026-12-17 09:38 +0800 论坛页接入与初步验收
- ForumPostList 按帖子分栏并在窄屏堆叠，前三条以外折叠。ForumIngestDialog 处理整帖选择、延续资料、回执与按批查看。前端定向 23 项通过，全量样式审计发现自定义字距，已移除。
- Chrome 模拟接口在 375、768、1024、1440 像素宽度无页面横向溢出，83 条链接分批提交 50 和 28 条。Go 全量测试、静态检查、定向竞态通过。新增仓储集成用例发现已按短剧导入的任务未排除，已调整查询和移动端弹窗，待复验。

## 2026-12-17 09:32 +0800 论坛单帖入库服务与选择逻辑
- 云下载模型和仓储提供帖子链接、入库记录、文件清理与批次信息。服务复核帖子，返回每条实际归属并清理空批。共用 CloudIngestBatchDialog 允许论坛传入原帖、已选资源与上批资料。
- Go 服务、接口及仓储定向测试通过，forumIngest.helpers 和共用弹窗 10 项测试通过。待接入论坛页面并验证响应式布局和连续提交。

## 2026-12-17 09:30 +0800 论坛入库定向测试初验
- 新增 cloud_ingest_batch_test.go 用例和 forumIngest.helpers.spec.js，覆盖来源、跨帖、已导入和归批冲突、去重、手动取消与续选。
- Go 测试因缺少帖子、入库状态和归属结果字段未编译，管理端因缺少选择逻辑未加载。状态接口单次最多查询 200 条，列表需分组查询。

## 2026-12-17 09:30 +0800 论坛单帖批量入库与页面排版实施方案
- 第二轮已确认。复用生成器表单，整帖去重并分批，排除已入库、已归批及非视频，未知格式手动放行。取消项不自动补选。提交后留在原页，支持继续下一批和按批查看。
- 调整 Go 云下载模型、仓储与服务，核对原帖链接、保留首次来源、返回入库状态。管理端 ForumPostList 改为响应式帖子列表，折叠长列表，保留标题搜索、原生链接和逐条操作。
- 先补 Go、Vue 定向测试，再实现并检查构建、全量测试、竞态和浏览器模拟。同步 CONTEXT.md 和 ADR 0040。

## 2026-12-17 09:24 +0800 论坛单帖批量入库第一轮确认
- 在 CONTEXT.md 补充单帖分批的含义，在 ADR 0040 记录从论坛显式发起入库和保留原帖来源的决定。仅更新设计文档。
- 每帖有一条 ED2K 即可打开「批量入库」。弹窗按原帖顺序预选可识别的视频，允许全选、取消和逐项调整。每批最多 50 条，超限时提供「选择剩余资源」，沿用上批资料，每批单独确认。
- 默认以清洗后的各文件名为标题。切换到统一标题时带入可编辑的帖名。保留原有逐条下载按钮。
- 已核对 ADR 0028、0038 和现有提交行为。待明确已有任务的预选、手动取消后的续选范围和提交回执。

## 2026-12-17 09:22 +0800 论坛批量入库来源核对
- CONTEXT.md 已追加「论坛单帖批量入库」术语。核对 cloud_download_service.go 与 CloudDownloadList.vue，现有批量提交创建的新任务均显示为工具箱来源，论坛逐条下载则关联原帖。建议论坛新建任务保留帖子关联，复用任务保留首次来源。
- ADR 0038 将自动入库入口限定在工具箱，论坛新增入口需在方案确认后记录例外。仅更新文档，已检查术语及差异格式。

## 2026-12-17 09:21 +0800 论坛单帖批量入库需求梳理
- 对照 ForumPostList.vue、ToolboxEd2k.vue、云下载批量入库服务和 ADR 0038，在 CONTEXT.md 中明确单帖批量入库的含义。
- 已核对一行对应一篇帖子，附件与 ED2K 分列。待确认选择方式、大帖分批和标题规则。本轮仅梳理需求，现有下载行为保持不变。

## 2026-12-15 17:53 +0800 压缩包工作台大批次验收
- 仅提交管理端 ArchiveViewport、ArchiveImportWorkspace、辅助函数和测试，Go 工作台规则、响应、旧批次转换与规则测试，以及 CONTEXT.md、plan.md。保留原有未跟踪目录 docs/examples/。
- Chrome 生产包配合模拟接口最终复测，1500 个同目录文件打开耗时 457 毫秒，500 层目录展开 65 毫秒。1 万文件、2000 层目录、2000 个分组分别覆盖滚动与选择、跨目录跳转、批量恢复、成员调整、搜索、入库预览、延迟保存和轮询，解压等待可自动进入工作台。
- 管理端 971 项测试、生产构建、Go 全量测试、go vet 和工作台定向竞态检测通过，工作台集成测试使用本机临时 PostgreSQL。构建仍提示分包较大。未部署。

## 2026-12-15 17:52 +0800 压缩包工作台服务端查询和保存优化
- 调整 archive_workspace.go、archive_workspace_desktop.go、archive_workspace_rules.go 与规则测试。批量解析复用分组索引，保存时复用活动分组和目录映射，按已访问路径校验层级。新批次直接生成平级分组。前端初次加载优先读取工作台，长路径提供可搜索的上级目录。
- 本地独立 PostgreSQL 完成工作台生命周期与保存集成验证，管理端 971 项测试和构建通过。待最终检查并发保存和大批次浏览。

## 2026-12-15 17:47 +0800 压缩包工作台前端按需渲染
- 新增 ArchiveViewport，调整 ArchiveImportWorkspace 和 archiveWorkspace.helpers。按滚动范围渲染文件、目录、分组与成员，按标识维护选择，复用分组、目录与任务索引，批量操作统一标记修改。轮询优先读取工作台，版本一致时沿用草稿。
- 新增深目录和状态聚合测试最初缺少实现，完成后 15 项通过。首轮本地模拟 Chrome 对比，1500 文件打开从 1577 毫秒降至 356 毫秒，500 层展开从 4449 毫秒降至 67 毫秒。待扩大样本并复验交互和后端。

## 2026-12-15 17:43 +0800 压缩包解压后工作台性能优化方案
- 检查 ArchiveImportWorkspace、archiveWorkspace.helpers 和 Go 工作台查询、提交与目录校验。计划按视口渲染文件、目录和成员，复用文件与分组索引，消除批量编辑的逐项全量监听，减少轮询对编辑与滚动的干扰。
- 用本地 Chrome 和模拟接口对比大批次与深层目录，覆盖跨视口勾选、搜索、批量编辑、保存和入库预览。补充定向用例，运行管理端全量测试、构建与 Go 验证。

## 2026-12-15 11:20 +0800 115 云下载压缩包入库弹窗验收
- CloudArchiveImport 在等待时显示文件名，CloudDownloadList 忽略切换到其他压缩包后才返回的预览。仅提交管理端列表、弹窗、共用表单、路由与三份测试，以及 CONTEXT.md 和 plan.md，保留原有未跟踪目录 docs/examples/。
- 管理端 72 个文件共 969 项测试通过，生产构建通过，仍有现有的大分包提示。Chrome 使用模拟接口检查 1366×768 和 1024×650 下的配置、合集弹窗、放弃与保留编辑、密码、失败重试、重导、等待中关闭、旧链接、继续导入和批次跳转。未调用真实入库或部署。

## 2026-12-15 11:18 +0800 115 云下载压缩包入库弹窗实现
- CloudDownloadList 在本地打开 CloudArchiveImport，沿用视频导入表单容器与宽度，关闭时停止轮询。路由保留历史链接，列表直接打开时复用首次预览。更新入口、弹窗和页面分类测试。
- 修改前 4 项定向断言失败。修正将弹窗滚动高度误判为整页高度的断言后，5 个文件共 125 项通过，待检查生产包交互。

## 2026-12-15 11:17 +0800 115 云下载压缩包入库弹窗方案
- 调整管理端 CloudDownloadList、CloudArchiveImport、共用导入表单和路由。压缩包初次配置、重试、重新导入与创建批次等待均在列表弹窗内完成，保留旧链接、未提交保护和批次工作台。
- 待更新定向测试验证入口和关闭行为，运行管理端测试、生产构建并用模拟接口检查交互。

## 2026-12-15 10:31 +0800 PC 视频预览验收
- 在 CONTEXT.md 补充预览分页、播放签名与封面刷新约定。变更仅涉及管理端视频列表、两个预览组件、接口封装、辅助函数、测试和根级文档。
- 最终管理端 72 个测试文件共 968 项通过，生产构建通过，仍有现有的大分包提示。Chrome 生产包用隔离接口和本地横竖屏测试视频检查 1024、1366、1440、1920 像素，覆盖列表与网格、悬停退出、跨页播放、快捷键、过期恢复、乱序响应、删除确认和编辑抽屉刷新签名及截帧后列表同步。未触发真实删除、转码、方向修正或部署。

## 2026-12-15 10:30 +0800 快速预览实播与操作区修正
- 调整 VideoQuickPreview、VideoList、videoListPage.spec.js、videoListFilters.spec.js 和 videoList.helpers.spec.js。改为播放器挂载后取流，每次加载只预取一次相邻签名，进入方向修正时暂停。网格选中态沿用中性主题。隐藏视频列时，备用播放按钮超出单元格 15 像素，操作列改为按需增加至 136 像素。编辑抽屉截帧将结果回写到对应视频，隔离关闭后返回的旧请求。
- 管理端 968 项测试通过，构建通过。隔离 Chrome 实播已验证过期续播、横竖屏、自动连播、音量与倍速、跨页与快速切换、删除确认与勾选。隐藏标题列的播放按钮已在 1024 像素下复测，待重新构建做最终验证。

## 2026-12-15 10:24 +0800 视频快速预览与列表入口实现
- 新增 videoPreview.js、VideoPreviewCover.vue、VideoQuickPreview.vue 与队列偏好测试，调整 VideoList、videoList.helpers.js 和 api/admin.js。预览与详情独立，悬停默认关闭，网格和列表复用选中逻辑。编辑抽屉按需请求播放链接，修复刷新按钮事件被当成请求标识的问题。
- 预览辅助用例首次因缺少实现失败，完成后与原视频辅助测试共 35 项通过。页面测试有三处仍依赖旧封面位置或原标签属性，待同步到新组件并在 Chrome 上用测试视频复验。

## 2026-12-15 10:17 +0800 视频列表快速预览与网格浏览方案
- 在 admin-web 的 VideoList、独立预览与封面组件、视频 API 和辅助函数中实现单击播放、悬停静音预览、网格与列表切换、跨页连续浏览、胶片条和快捷键。复用签名播放、详情、截帧、方向修正和删除确认，不改后端。预览独立记录当前位置，关闭后保留原列表筛选、分页、滚动与勾选。
- 先验证分页跳过未就绪项与播放偏好，再做组件、生产构建和 Chrome 实播检查，重点检查并发切换、过期恢复、确认弹窗与退出释放。

## 2026-12-15 10:01 +0800 PC 管理端布局与交互验收
- 仅纳入 admin-web/src 下本次布局、登录、筛选、分页、仪表盘与相关测试，以及 CONTEXT.md、plan.md。保留既有 docs/examples/，未部署，未访问真实业务数据。
- 管理端 71 个测试文件、958 项测试通过，生产构建通过并保留现有大分包提示。Chrome 生产预览使用模拟接口检查 30 个页面在 1024、1280、1366、1440、1920 像素下的首屏，未见整页横向溢出。详情和导入页仅覆盖模拟响应可到达的状态，未验证真实文件处理。
- 交互复验覆盖登录回跳与过期重登、侧栏记忆、快速跳转键盘选项、图表重排、分页和乱序筛选。差异与中文编码检查通过。

## 2026-12-15 10:00 +0800 PC 管理端桌面细节与回归
- Dashboard 与 MetricStrip 按四项运行指标和五项库存排布，趋势图改为观察容器尺寸。VideoList 根据可用宽度收纳次要列且不改保存视图。调整演员、合集、图片、密码库的列宽和操作间距，修复待删除队列长标题挤压播放器的问题。
- Chrome 隔离模拟验证登录、返回、键盘选择、翻页、筛选并发和图表缩放。补充 videoListFilters.spec.js 的列宽行为用例，首次运行发现测试环境缺少日期函数，已接入正式格式化函数，待最终复验。

## 2026-12-15 09:54 +0800 PC 管理端共用操作与列表布局
- 调整 Layout、CommandPalette、Toolbar、SectionCard、StatusIndicator、分页、登录与路由逻辑。演员、合集、图片合集、安装包筛选回到第一页，避免旧响应覆盖新结果。刮削筛选改为标签在上、控件同排。
- 侧栏与路由 30 项定向检查通过。Chrome 复测 1024、1280 像素的刮削页和图片合集已无原有溢出、折行。首轮全量测试有两项旧断言不匹配，继续校准查询入口和登录布局，并解决视频表格固定列遮挡、仪表盘图表缩放问题。

## 2026-12-15 09:49 +0800 PC 管理端问题复现与用例
- Chrome 模拟列表发现 1280 像素下 AV 手动刮削页面实际宽 1301 像素，图片合集、安装包和待删除列表出现控件折行，仪表盘五项库存按四列显示。补充 Layout.spec.js 与 router/index.spec.js，新增三个用例在原实现下失败，待修复侧栏偏好与登录返回。

## 2026-12-15 09:47 +0800 PC 管理端布局与交互优化
- 检查 admin-web 共用导航、列表工具栏、卡片、表格与分页，在保留现有中文界面及业务契约的基础上处理桌面窄窗、长文本与操作拥挤，修正侧栏自动折叠时无法手动展开的问题。
- 计划使用隔离浏览器模拟接口检查不同宽度与操作流程，补充回归用例，执行管理端测试、生产构建与差异检查。

## 2026-12-13 23:38 +0800 压缩包工作区虚拟名称兼容验收
- 修正全角空格被转义、重名仅提示一方的问题，补充规则测试与 CONTEXT.md。隔离 PostgreSQL 16 下 Go 全量测试、go vet、工作区定向竞态检查通过。格式与差异检查通过。
- 仅提交工作区服务、校验规则、集成与单元测试及两份根文档。未部署或修改线上批次，既有 docs/examples/ 不纳入。

## 2026-12-13 23:36 +0800 工作区分组保存回归
- 隔离 PostgreSQL 16 使用三个带前导空格的 WebP 文件复现旧报错。调整 archive_workspace.go 与 archive_workspace_rules.go 的虚拟文件和目录名称处理及错误提示。新建、历史读取、旧页面直接提交及原路径保持的集成测试已通过，继续验证重名、非法名称及缺失记录。

## 2026-12-13 23:35 +0800 修复压缩包分组保存校验
- 在 Go 工作区初始化、历史草稿读取和保存时统一处理虚拟名称首尾空白，保留源路径，区分缺失、非法名称及重名提示。通过工作区规则测试、本机 PostgreSQL 保存回归与全量检查验证。

## 2026-12-13 20:25 +0800 补下载与原生传输保护验收
- 服务回归复现并修复同名半成品、稀疏文件误判和超长中文名直传。同步更新 Go 云下载服务与仓储、管理端云下载列表及辅助函数、相关测试和 CONTEXT.md。
- 隔离 PostgreSQL 16 下 Go 全量测试、静态检查、下载定向竞态检查通过。管理端 953 项测试和构建通过，保留原有分包提示。未部署，未修改现有 115 任务和文件，浏览器内部校验卡顿原因尚未证实。既有 docs/examples/ 不纳入。

## 2026-12-13 20:23 +0800 115 原生校验与长路径保护
- 部署机只读检查发现两组同名正式文件与正在写入的临时文件共存，正式文件逻辑长度远大于已分配空间。扩展 Go 云下载服务与测试，排除同名传输中的文件及稀疏文件，限制提交给下载器的文件名长度，验证长中文名、同名冲突与正常完成。

## 2026-12-13 20:21 +0800 补下载误判复现与修复
- Go 服务用例复现带同名 .cfg 的等长文件被接受，隔离 PostgreSQL 16 复现重开后保留旧进度。修正服务文件匹配、仓储重开更新和管理端进度展示，补测下载记录消失后可正常完成。管理端 953 项测试通过，继续检查后端与构建。

## 2026-12-13 20:18 +0800 排查补下载提前完成
- 计划在 Go 云下载服务与仓储隔离带下载记录的文件并重置旧进度，管理端列表区分云端进度与本地落盘。补充文件、状态与列表回归，执行定向测试、构建和全量检查。

## 2026-12-13 20:10 +0800 115 压缩包重新导入实现与验收
- 修改管理端云下载列表、压缩包配置页与表单，补充 Go 云导入模型、管理接口、服务、仓储及测试，更新 `CONTEXT.md`。明确区分补下载和手动重新导入，原批次存在时保留工作台，防止重复提交与旧作业覆盖结果。
- 使用隔离 PostgreSQL 16 和真实 ZIP 验证删除批次、仅删除原包后重新解压，以及原包存在、处理中、重复请求和过期作业的保护。Go 全量测试、静态检查和云下载定向竞态测试通过。管理端 952 项测试与构建通过，仍有原有大分包提示。
- Chrome 配合模拟接口验证两种恢复入口及缺少本地文件的提示。未操作真实 115 任务或用户文件。

## 2026-12-13 20:06 +0800 已复现压缩包批次删除后无法重建
- 新增隔离 PostgreSQL 与真实 ZIP 试验，首次导入和解压成功，删除批次后补回文件仍返回旧的已导入记录，未重新入队。管理端三个定向断言也复现了配置页、入口和提示的缺口。

## 2026-12-13 20:04 +0800 115 压缩包误删后重新导入计划
- 通过 0045 外键与解压服务确认，删除批次仅将云导入的批次编号置空。管理端为失去批次的已导入压缩包重开配置页；旧批次还在但原包丢失时提供显式恢复入口。后端先校验下载文件和批次状态，再按尝试次数条件重排，创建独立新批次，保留既有工作台与正式媒体。
- 范围为管理端云下载列表和压缩包配置、Go 云导入接口与仓储、相关测试和长期约定。验证计划包含本机隔离 PostgreSQL、真实 ZIP 解压、重复提交、旧作业隔离、前端表单及全量检查。

## 2026-12-13 19:59 +0800 已导入任务补下载实现和验收
- 调整管理端列表与提示、Go 管理接口文案和仓储重开条件。入库批自动执行及定时补偿均跳过已有结果，保留原关联和本地文件。同步更新 `CONTEXT.md` 与相关测试。
- 隔离 PostgreSQL 16 下 `go test ./... -count=1`、`go vet ./...`、云下载定向竞态测试通过。管理端 950 项测试和构建通过，保留原有大分包提示。Chrome 模拟接口确认已导入批次可补下载、仅发一次请求并保留已导入入口。未对真实 115 任务执行下载。
- 仅提交上述范围和 `plan.md`，既有 `docs/examples/` 不纳入。

## 2026-12-13 19:57 +0800 已导入任务补下载限制复现
- `internal/repository/cloud_download_repository_test.go` 与 `admin-web/src/views/cloudDownloadImport.helpers.spec.js` 新增用例均在已导入任务上失败。准备同步放开这两处并验证自动入库跳过已有结果。

## 2026-12-13 19:56 +0800 开放已导入任务重新下载计划
- 范围为 Go 补下载条件、管理端操作和提示、回归测试、长期约定。已导入、已存在和已完成短剧可按原入口补回本地文件，保留导入结果和活动任务保护，不因补下载重复入库。
- 验证计划覆盖隔离 PostgreSQL、前端状态与确认提示、批次入库幂等、管理端构建和 Go 全量检查。

## 2026-12-13 19:23 +0800 115 云下载重试与误删恢复验收
- 确认 115 查询失败不会当作任务缺失处理。复用已完成响应并对临时查询失败沿用队列重试。原下载触发过且云端记录消失时，优先查找名称和字节数匹配的落盘文件。补下载按记录的原文件名匹配，排除其他编号副本。
- 使用隔离 PostgreSQL 16 执行 `go test ./... -count=1`、`go vet ./...` 及云下载相关 `-race` 检查通过。管理端 `npm test` 共 949 项通过，`npm run build` 通过并保留原有大分包提示。Chrome 模拟接口验证取消、确认单次提交和恢复后出现入库按钮。未使用真实 115 账号，未部署。
- 提交范围为浏览器任务查询、Go 云下载服务与仓储、管理接口和路由、管理端云下载列表及对应回归测试、`CONTEXT.md` 和 `plan.md`。入库批空数组修复独立提交于 `94ef1f8`，原有 `docs/examples/` 保持不动。

## 2026-12-13 19:22 +0800 云下载联测中的入库参数和测试并发修复
- 开启隔离 PostgreSQL 联测后发现，入库批仓储直写空切片会违反非空约束。为 `internal/repository/cloud_ingest_batch_repository.go` 补齐空数组兜底，为对应测试补齐删除守卫依赖的临时任务表。三个入库相关真库回归通过。
- 并行运行管理端接口测试发现旧用例并发设置 Gin 全局模式，移除云下载导入、云端清理、本地清理三个并行测试文件中重复的全局写入，复跑定向竞态检查通过。
- 另行提交入库批修复，下载主流程与测试随后提交。既有 `docs/examples/` 不纳入。

## 2026-12-13 19:18 +0800 115 云下载补下载与重试主流程
- Go 侧将配额检查延后到需要提交链接时，保留普通重试的触发记录并用原时间戳条件更新。下载器未返回成功时继续观察落盘，115 提供实际大小时严格校验。管理接口和列表增加未入库任务补下载，保留入库批次，文件恢复后清理删除标记。
- 服务、管理接口、管理端列表及入库辅助函数定向测试通过。隔离 PostgreSQL 16 条件更新测试通过，管理端 71 个文件 949 项测试和构建通过。待补查同名文件、查询错误与全量验证。

## 2026-12-13 19:14 +0800 115 云下载问题复现
- 影响文件为 `internal/services/cloud_download_service_test.go`、`admin-web/src/views/cloudDownloadImport.helpers.spec.js`。
- 定向测试已复现普通重试重复触发、配额耗尽阻塞旧任务、下载响应丢失后误报失败，以及补下载状态被旧删除标记遮挡。待实现并复验。

## 2026-12-13 19:13 +0800 115 云下载重试与误删恢复计划
- 范围为 Go 下载服务、仓储、管理接口、管理端云下载列表和回归测试。普通重试保留下载触发记录，检查本地落盘和云端任务后再决定是否重新下载；已完成但未入库的任务通过独立确认入口补回缺失文件，保留原批次与导入记录。
- 验证计划覆盖原生下载调用次数、部分文件、配额、状态竞争、恢复后入库入口及原有批量去重，再运行 Go 和管理端全量检查。
- 现有实现使用 115 浏览器会话与原生下载桥。2026-12-13 尝试访问[更新记录](https://www.yuque.com/115yun/open/huv9x8m1opivdokg)、[任务列表](https://www.yuque.com/115yun/open/av2mluz7uwigz74k)和[添加链接](https://www.yuque.com/115yun/open/zkyfq2499gdn3mty)未能读取正文，本次沿用仓库浏览器协议，不改开放平台接口。

## 2026-12-12 15:48 +0800 批量视频方向修正验收完成
- 浏览器实测：隔离 PostgreSQL、Redis 和真实 API、worker。按合集全选 24 项后新增匹配视频，跨页排除一条；确认提交 23 项，最终成功 2 项、跳过 21 项。390px 检查角度控件和批次抽屉无横向溢出，模拟写入失败后从界面按原 180° 重新预检并重试成功，FFprobe 读出预期的合成标记。
- 定向验证：本地 PostgreSQL 16 联测覆盖状态、确认幂等、开始前后分别停止、失败重试和 0060 回滚重放；实际 FFmpeg 检查编码流散列、版本变化跳过、发布后清理恢复；既有单条旋转数据库联测通过。
- 全量验证：`go test ./... -count=1`、`go vet ./...`、旋转相关 PostgreSQL 和 FFmpeg `-race`、`npm test`（71 文件、945 用例）、`npm run build`、文档及文案 UTF-8 和差异检查通过。构建保留既有大分包提示。
- 提交范围：管理端视频列表、批次组件与 API，Go 批量方向修正、相关回归测试、0060 迁移与设计文档。仅本地验收与提交，既有 `docs/examples/` 未纳入。

## 2026-12-12 15:38 +0800 批量视频方向修正核心实现与定向回归
- 实现：管理端全选快照、预检与批次详情；0060 批次与逐项状态；后台持续预检、串行提交无损单条任务、停止与失败重试。停止与执行开始对同一作业状态原子竞争；已发布且清理失败的作业交给已有清理恢复，批次继续处理其余项。
- 定向验证：隔离 PostgreSQL 16 检查选择快照、确认幂等、执行前停止、执行中停止和失败项重试；真实 FFmpeg 8 检查音视频流散列、已有标记合成、版本变化跳过、失败后继续及清理恢复。管理端列表测试覆盖跨页排除与过期筛选响应。
- 影响文件：视频管理页面和旋转批次组件、管理 API、Go 后端视频旋转模块、0060 迁移及联测。
- 待执行：前后端全量检查、竞态检查、独立的 API 与浏览器验收、迁移回滚检查。

## 2026-12-12 15:12 +0800 批量视频方向修正实施计划
- 管理端复用现有列表应用条件，服务端一次读取筛选结果的视频 ID，前端保存选择快照和手动排除项。跨页全选仅用于旋转，原有列表批量编辑和删除沿用当前页选择。
- 新增批次和条目持久状态。后台异步预检，确认后同批逐项交给现有无损旋转作业。通过原子领取与停止保护未开始项，用确定的条目作业标识恢复执行；失败重试复用原角度并核对原输入版本。
- 影响文件：管理端视频列表、批量旋转弹窗、管理 API，后端管理 handler、仓储、服务、worker 与新增迁移，以及 `CONTEXT.md`、设计文档和 `plan.md`。不涉及手机或 TV App。
- 验证：先锁定 PostgreSQL 状态转换和真实 FFmpeg 输出风险，再验证管理端选择与操作、Go 与前端全量检查及必要的浏览器交互。

## 2026-12-12 15:12 +0800 批量视频方向修正设计收口
- 确认：可停止尚未开始的条目；失败项沿用原角度重新预检并确认，排除已发布和播放文件版本已变化的条目；列表入口显示全部进行中批次和最近一次结束的批次。
- 结果：补齐实施设计及六项验收场景，覆盖筛选快照、输出安全、空间不足、后台恢复、停止和重试。此次完成设计记录，功能待实现。
- 影响文件：`docs/batch-video-rotation-design.md`、`CONTEXT.md`、`plan.md`。
- 验证：文档差异与 UTF-8 检查通过，纯文档无需构建。

## 2026-12-12 15:07 +0800 批量视频方向修正交互与逐条执行规则确认
- 确认：筛选结果全选时固定成员，跨页排除，换筛选清空；开窗自动预检，展示汇总和可展开的跳过原因；视频列表提供最近批次进度入口；批内逐条处理，记录空间不足项并继续。
- 待确认：停止剩余项、重试失败项、最近批次的展示范围。功能待实现。
- 影响文件：`docs/batch-video-rotation-design.md`、`CONTEXT.md`、`plan.md`。
- 验证：文档差异与 UTF-8 检查通过，纯文档无需构建。

## 2026-12-12 15:00 +0800 批量视频方向修正收敛为仅修改旋转标记
- 需求：每批统一相对角度，系统自动逐项判断是否支持旋转标记，无法使用的项跳过。原方案中的批量重编码确认从批量流程移除。
- 进度：核对现有单条预检、文件版本校验及无损输出检查，记录已确认的处理范围。选择快照、预检展示及后台行为继续讨论，功能待实现。
- 影响文件：`docs/batch-video-rotation-design.md`、`CONTEXT.md`、`plan.md`。
- 验证：文档差异与 UTF-8 检查通过，纯文档无需构建。

## 2026-12-12 08:56 +0800 音轨选择修复完成与原文件验证
- 结果：未知首轨不会遮蔽后续 AAC，编码／声道元数据与映射同轨；音频参数突变容错跟随实际选择，正常多声道与无音轨兼容保留，全部未知音轨明确拒绝。
- 原文件：从部署机只读复制用户提供的源文件，在开发机临时目录执行真实 `TranscodeService.Process` 全流程，成功产出 H.264、2160×3794、单条双声道 AAC 与缩略图；AAC 时长 25.385 秒、1191 个音频包，完整音频解码检查通过。未覆盖生产成品、未修改任务状态，临时副本与验证程序随后清理。
- 验证：`go test ./... -count=1`、`go vet ./...`、FFmpeg 与服务选轨定向 `-race` 均通过；真实合成未知首轨回归同时覆盖 AVC／HEVC 输出。差异、UTF-8 和乱码检查完成后提交。
- 复核：选择索引按音频序号计算，不混用全局流索引；仅选择编码已识别音轨，不承诺任意构建包含对应解码器；不改变视频编码、色彩策略、旋转、码率或字幕处理。
- 范围：仅 `pkg/ffmpeg/ffmpeg.go`、`pkg/ffmpeg/audio_selection_test.go`、`internal/services/transcode.go`、`internal/services/transcode_audio_test.go`、`CONTEXT.md`、`plan.md`；已有 `docs/examples/` 保留。按此前用户部署授权在提交后发布，线上历史失败任务仍需重新转码。

## 2026-12-12 08:53 +0800 音轨选择修复与真实 FFmpeg 回归
- 红灯：新增服务测试复现旧逻辑仍映射未知首轨，普通选轨未显式传递，全未知音轨被直接提交 FFmpeg；新增探测／参数测试因缺少选择索引失败。
- 实现：`VideoProbe` 记录音频相对索引（不改变持久化 JSON），只选择首条非空且非 `none/unknown` 的编码，编码与声道保持同轨；服务传递所选索引，`-map` 与输入侧 `-drop_changed` 使用同一索引；全部未知音轨在转码前拒绝，探测失败和无音轨保留兼容回退。
- 真实验证：只读 ffprobe 确认用户原文件为未知首轨四声道＋第二轨双声道 AAC；合成双音轨 MOV 后仅替换首轨采样描述为 `apac`，旧映射真实复现无解码器错误，新版 AVC／HEVC 输出均成功且 AAC 可解码。服务测试覆盖选轨、无音轨、全部未知拒绝和探测失败回退，定向测试通过。
- 影响文件：`pkg/ffmpeg/ffmpeg.go`、`pkg/ffmpeg/audio_selection_test.go`、`internal/services/transcode.go`、`internal/services/transcode_audio_test.go`、`plan.md`；继续执行原文件临时副本验证与 Go 全量检查，不覆盖生产成品或修改任务状态。

## 2026-12-12 08:51 +0800 修复未知空间音频位于首轨时转码失败（方案）
- 根因：日志源文件第一音轨是当前 FFmpeg 不识别的 `apac`，第二音轨为 AAC；现有命令固定 `-map 0:a:0?`，错误选择第一音轨后报无解码器。探测中的编码与声道数还可能分别来自不同音轨。
- 方案：探测时记录第一条编码已识别音轨的音频相对索引，编码和声道取自同一音轨；转码显式映射该索引，输入侧 `drop_changed` 同步应用于该音轨。探测成功但有音轨且全部未知时明确失败，无音轨允许正常输出，探测失败保留原有回退。
- 影响文件：`pkg/ffmpeg/ffmpeg.go`、`internal/services/transcode.go`、定向回归测试、`CONTEXT.md`、`plan.md`；不改 App、数据库或部署配置，已有 `docs/examples/` 不纳入。
- 验证：先复现未知首轨／后续 AAC 及声道混取，再验证双输出规格参数作用域、无音频和全未知边界及服务选轨传递；执行 Go 定向／全量测试、vet 和必要真实 FFmpeg 实验；读取部署机原文件仅做只读验证，验证结果单独记录。

## 2026-12-11 14:04 +0800 视频合集筛选验证完成与提交范围
- 结果：视频列表“更多筛选”加入可搜索／清空的合集选择，工具栏右侧提供“重置”“查询”；组合筛选、分页、保存视图、移除条件与完整重置同步。后端 UUID 校验及参数化 `EXISTS` 过滤已接通，无数据库迁移／App 版本变更。
- 验证：前端 `npm test`（71 文件／943 用例）与 `npm run build` 通过；`go test ./... -count=1`、`go vet ./...`、新增 Go 用例定向 `-race` 通过。生产构建保留既有大分包提示，无构建错误。
- 浏览器：使用临时 Vite 模拟 API 与隔离会话，在 1440px 验证右侧操作位置、选择合集、筛选总数、带合集翻页、关键词组合查询和重置恢复全部；390px 无横向溢出，两个操作按钮均为 44px 高且在可视范围。模拟数据验证不等同于真实 PostgreSQL／线上联调；本机未配置专用数据库，未运行真实数据库验证；本机无 `golangci-lint`，使用现有 Go vet 检查。
- 复核：检查改动未影响视频详情编辑器，仅筛选抽屉增加合集控件；长期接口与兼容约定已追加 `CONTEXT.md`。差异及 UTF-8／乱码检查完成后提交。
- 提交范围：仅视频列表 Vue、helper、三份前端测试，后端 handler／model／repository 及两份新增测试，`CONTEXT.md`、`plan.md`；既有 `docs/examples/` 不纳入。未部署。

## 2026-12-11 14:02 +0800 视频合集筛选核心实现与定向验证
- 红灯：旧实现缺少合集快照字段与选项加载入口，前端回归失败；非法合集 UUID 请求直接进入仓储，后端回归失败。
- 实现：列表接口校验 `collection_id`；提取原有 WHERE 构造为可直接测试的纯函数，新增关联表 `EXISTS` 条件，计数和分页共享过滤；抽屉独立加载所有合集并保护异步竞态，工具栏右侧增加重置／查询；保存视图、条件标签、分页、草稿取消和完整重置联动。
- 影响文件：视频列表 Vue／helper／前端回归、`internal/handlers/admin.go`、`internal/models/admin.go`、`internal/repository/admin_repository.go`、新增 Go 过滤测试、`plan.md`。
- 验证：Go 定向过滤、非法参数、已有列表与排序测试通过；前端行为测试及 helper 测试通过，既有源文契约已同步新增快照字段；继续执行全量检查与浏览器交互验证。

## 2026-12-11 14:00 +0800 视频列表合集筛选与查询操作（方案）
- 需求：管理端视频列表支持按视频合集筛选，列表工具栏右侧增加“重置”“查询”按钮。
- 方案：沿用“更多筛选”抽屉新增可远程搜索、可清空的视频合集单选；独立加载所有合集（含停用），避免复用编辑器仅启用合集的选项。列表 API 新增可选 UUID 参数 `collection_id`，通过关联表 `EXISTS` 同时过滤列表与总数；与关键词、类型、状态及排序组合，不改变分页约定。
- 状态：保存视图保留合集条件，旧视图缺省不限制合集；条件标签可移除，重置同时清空关键词、类型、状态、合集与排序并回到第一页。
- 影响文件：`admin-web/src/views/VideoList.vue`、视频列表 helper 与回归测试、`internal/handlers/admin.go`、`internal/models/admin.go`、`internal/repository/admin_repository.go`、相关 Go 测试、`CONTEXT.md`、`plan.md`。
- 验证：先补合集筛选与非法 UUID 回归，再执行前端测试和生产构建、Go 定向测试／全量测试与 vet、差异及中文编码检查；真实数据库与浏览器验证按本机可用环境执行。已有 `docs/examples/` 不纳入。

## 2026-12-10 14:32 +0800 带密码 ZIP 修复与验证完成
- 红灯：真实加密 ZIP 在修复前复现 Windows GBK 名称退出码 11、方括号选错条目、星号／问号拼接多个条目；错误密码也被名称失败遮蔽。
- 实现：unzip 名称参数按字面转义，退出码 11 按原始压缩数据构造临时单条目 ZIP 后提取；保留加密／压缩元数据，删除旧 Unicode 路径扩展；明确识别静默密码错误 82，CRC 猜测提示不再误判密码；取消信号原样返回。
- 验证：真实 zip／unzip 定向测试全部通过（包含中文、通配符、错误密码、CRC、取消和清理）；`go test ./... -count=1`、`go vet ./...`、`go build ./...`、定向 `go test -race` 通过。
- 范围：仅提交 `internal/services/archive_import.go`、新增 `internal/services/archive_zip_password_test.go`、`CONTEXT.md`、`plan.md`；原压缩包路径／批次 ID 尚未提供，未验证原包、未部署；已有 `docs/examples/` 保留且不纳入。

## 2026-12-10 14:23 +0800 修复带密码 ZIP 条目名称匹配失败（方案）
- 证据：真实 Info-ZIP 6.00 对 Windows 创建、GBK 名称 ZIP 按原始名称提取返回 `exit status 11: caution: filename not matched`；Unix 创建的同名 ZIP 正常，方括号名称亦能复现该错误。现有密码分支按名称调用 `unzip -p`，把外部工具的名称解释与业务路径解码耦合。
- 方案：保留 Go 条目规划、路径安全与编码模式；选取参数转义通配符，仅在 unzip 返回 11 时按已选条目原始压缩数据生成临时单条目 ZIP，以 ASCII 名称提取，保留加密与压缩元数据、移除旧 Unicode 路径元数据，结束清理临时文件；密码、CRC 和取消错误不进入该兼容回退。
- 影响文件：`internal/services/archive_import.go`、压缩包定向测试、`CONTEXT.md`、`plan.md`；不修改 App、API 或部署环境，密码不落库、不写入提交。
- 验证：先补真实 unzip 失败回归（Windows GBK、通配符、内容不串条目），再执行密码正确／错误、CRC、取消、残留清理和服务包验证；已有 `docs/examples/` 不纳入。

## 2026-12-09 14:28 +0800 批量视频方向修正：需求访谈第一轮确认
- 进度：用户确认支持列表多选和筛选结果全选、每批统一相对旋转角度、少数不同角度的视频移出当前批次单独处理；逐项预检，异常不阻塞其余项，重编码明确确认，提交前展示汇总。
- 范围：本轮仅记录需求与领域术语；后台执行、选择快照、预检交互、失败恢复及进度入口仍待后续访谈，不实施功能。
- 影响文件：`docs/batch-video-rotation-design.md`、`CONTEXT.md`、`plan.md`。
- 验证：`git diff --check` 及三个文档 UTF-8／乱码检查通过；纯文档无需构建。已有未跟踪目录 `docs/examples/` 不纳入。

## 2026-12-04 10:50 +0800 115 云下载列表勾选支持 Shift 区间选择
- 需求：115 云下载列表的勾选框要能按住 Shift 做范围选择，替代逐行点击。
- 方案：新增 `admin-web/src/views/cloudDownloadSelection.helpers.js` 纯函数（按行 id 定位当前页顺序、区间加入／移出、跳过不可勾选行）；`CloudDownloadList.vue` 用 window `keydown/keyup/blur` 跟踪 Shift、按行 id 记录锚点，在 `@select` 里计算区间后用 `clearSelection` + `toggleRowSelection` 重放；区间只覆盖当前页可见顺序，锚点不在当前页时退化为单行勾选。
- 边界：不可勾选行（`canDeleteCloudFileRow` 为假）不参与区间；`select` 先于 `selection-change` 触发，因此区间以点击前的已选集合为基线；重放期间忽略中间态 `selection-change`，结束后以 `getSelectionRows()` 为准；表头全选把锚点设为当前页首行，清空选择时锚点复位。
- 影响文件：`admin-web/src/views/CloudDownloadList.vue`、`cloudDownloadSelection.helpers.js`(新增)、`cloudDownloadSelection.helpers.spec.js`(新增)、`cloudDownloadShiftSelection.spec.js`(新增)、`cloudDownloadList.spec.js`、`cloudDownloadLogin.spec.js`（Node 生命周期 harness 需注入 `window`/`nextTick`/新 helper）、`CONTEXT.md`、`plan.md`。
- 验证：`cd admin-web && npx vitest run`（70 文件 / 935 用例通过，含 6 项真实执行 setup 的区间勾选行为测试）、`npm run build` 通过。
- 未做：未在真实浏览器里手工点验；跨页区间不成立（翻页本就清空选择），未新增跨页选择能力。

## 2026-12-03 19:44 +0800 Hermes 真人验证自动点击已安装并验证
- 实现：Cloudflare 官方可见组件通过同一 CDP 会话定位，鼠标四段移动后悬停 120 毫秒、按下 80 毫秒再松开；每次抓取最多一次点击，有限等待后继续站点确认访问或报错进入既有 Telegram 提醒。版块、帖子、预览图共用处理。
- 红绿验证：原门禁函数在 6 项新增挑战回归中全部失败，新版 13 项 Node 测试与 6 项 Python 提醒测试均通过。真实独立 Chrome 使用 closed shadow root 与跨域 iframe 的本地拦截页面，验证鼠标点击、确认访问和正文恢复通过；实验初次因响应缺 UTF-8 解码失败，补齐测试响应 charset 后通过。
- 运行时：可回滚安装及幂等预检、Node 语法检查通过；持 CDP 锁调用已安装监控的抓取函数，真实版块解析 26 条主题，帖子正文读取成功。本轮真实访问未再次遇到挑战，不把本地组件实验等同于所有 Cloudflare 策略均可自动通过。
- 回滚：恢复 `~/.hermes/scripts/sehuatang_chrome_cdp.mjs.before-confirm-gate-20261203194300458375`。无需重启 gateway，下次独立 Node 抓取直接生效；未知布局或验证持续失败仍保留人工提醒。
- 提交范围：仅 `integrations/hermes-sehuatang-cdp/`、`CONTEXT.md`、`plan.md`；差异和中文编码检查通过，既有 `docs/examples/` 保留且不纳入。

## 2026-12-03 19:39 +0800 Hermes 自动点击真人验证方案
- 证据：现场 Cloudflare「请验证您是真人」位于 closed shadow root 中的 iframe，普通页面选择器无法定位；CDP `DOM.getDocument(pierce=true)` 加 `DOM.getBoxModel` 得到组件位置，点击可见复选框后可恢复到确认访问页及论坛列表。
- 方案：共用门禁函数识别挑战页，在同一 CDP 会话获取挑战 iframe 的可见位置并发送鼠标按下／抬起事件；有限轮询后继续处理站点确认访问，仍受限则明确失败，沿用 Telegram 提醒。仅在站点挑战页定位 Cloudflare 官方组件，不盲点普通页面。
- 范围：`integrations/hermes-sehuatang-cdp/`、`CONTEXT.md`、`plan.md`；安装器支持从旧版确认访问补丁升级并备份；不修改 cron、业务队列或游标。
- 验证：先补挑战定位／点击／失败回归，再执行 Python 与 Node 测试、可见 closed shadow iframe 浏览器实验、运行时只读抓取与差异检查，完成后提交。

## 2026-12-03 17:29 +0800 提醒补丁格式与现场验证复核
- 修正：旧函数快照移除多余文件末尾空行，由安装器规范化替换分隔；运行时补丁内容不变。
- 验证：历史补漏通过 importlib 单独载入监控模块，不能用 Python 函数对象身份判断共享入口；已分别模拟两个已安装模块的验证失败，两者均正确调用提醒。6 项 Python 测试、安装兼容检查与 `git diff --check` 通过。
- 范围：仅补丁快照、安装器、对应测试及本记录；未发送模拟故障消息。

## 2026-12-03 17:26 +0800 Hermes 验证阻塞提醒安装与验证完成
- 实现：失败提醒模块、精确函数补丁与备份安装器已安装到本机监控；历史补漏复用同一入口，无需修改 cron 或重启 gateway。持续阻塞共用一小时节流，确认投递后才记时间。
- 验证：6 项 Python 测试通过，覆盖同时触发只发送一次、失败／skipped 重试、正文权限不误报、提醒异常保留原错误、安装备份与幂等；原门禁 6 项 Node 测试通过。已安装模块导入／语法通过，模拟验证失败正确触发提醒；监控真实 CDP 正常读取 26 条主题。
- 限制：当前未出现真人验证，无法验收该按钮真实交互；因此未发送假故障提醒，Telegram 实际投递待下次真实阻塞触发。提醒请求人工检查，不把通用权限提示断言为特定真人验证。
- 回滚：恢复 `~/.hermes/scripts/watch_sehuatang_forum95.py.before-verification-alert-20261203172600738399`，旧监控不再调用独立提醒模块。
- 提交范围：`integrations/hermes-sehuatang-cdp/`、`CONTEXT.md`、`plan.md`；差异和中文编码检查通过，既有 `docs/examples/` 不纳入。

## 2026-12-03 17:25 +0800 Hermes 真人验证阻塞 Telegram 提醒
- 需求：遇到无法继续的真人验证时，通过现有 Telegram 投递提醒人工点击；当前未复现按钮，不猜测第三方挑战 DOM。
- 定位：最新监控和历史补漏均曾报 CDP 验证失败；当前两个域名版块抓取成功。两任务共用 `cdp_fetch`，在该边界检测确认门禁错误与版块验证失败，复用现有发送目标。
- 方案：独立提醒状态与文件锁，首次失败提醒、持续故障一小时最多一次；仅投递确认成功才记时间，发送故障不覆盖原始抓取错误。保持原队列和游标语义。
- 影响：`integrations/hermes-sehuatang-cdp/`、`CONTEXT.md`、`plan.md`，通过带备份安装器更新本机运行文件。
- 验证：提醒节流／失败重试／并发状态、安装兼容与幂等测试，现场只读抓取及一条明确标注的 Telegram 配置确认。

## 2026-12-02 09:23 +0800 Hermes 确认访问修复已安装并验证
- 实现：新增精确版本检查与备份安装器，更新共用门禁函数识别 `div.enter-btn`，点击失败及重试耗尽显式报错；本机 helper 已安装，下次 Node 抓取直接生效。
- 红绿验证：旧函数在新版按钮、缺入口、点击无效三项回归失败；新函数 6 项测试全通过，安装预检、重复安装、备份及未知版本拒绝修改通过；运行 helper 的 Node 语法检查通过。
- 现场：持有 CDP 站点锁后，监控自身 `cdp_fetch/parse_forum_threads` 读取版块成功（26 条主题），帖子 `3954882` 抓取成功且含 `postmessage` 正文；未主动执行完整推送任务。现有 cron 自行运行中，本记录不把只读验证等同于全流程投递验收。
- 回滚：运行文件原版备份为 `~/.hermes/scripts/sehuatang_chrome_cdp.mjs.before-confirm-gate-20261202092055020207`；恢复该文件即可撤销运行时修复。
- 提交范围：仅 `integrations/hermes-sehuatang-cdp/`、`CONTEXT.md`、`plan.md`；差异与中文编码检查通过，既有 `docs/examples/` 未纳入。

## 2026-12-02 09:16 +0800 修复 Hermes 新版确认访问门禁
- 定位：9222 CDP 页面出现「确认访问 / Continue」，入口为无 onclick 属性的 `div.enter-btn`，旧 helper 无法选中；定时日志持续报验证失败。
- 方案：保留旧年龄门禁兼容，新增精确入口与文案匹配；门禁点击失败或重试耗尽必须报错，避免把门禁当帖子正文。通过版本化补丁维护本机 helper，安装前备份。
- 影响文件：`integrations/hermes-sehuatang-cdp/`、`CONTEXT.md`、`plan.md`；运行文件为 `~/.hermes/scripts/sehuatang_chrome_cdp.mjs`。
- 验证：先用真实新版 DOM 构造回归，再运行 Node 测试、语法检查及只读版块／帖子抓取；不主动触发 Telegram 推送。

## 2026-11-30 11:50 +0800 115 支持删除任务并重新提交
- 新增 `ac=task_del`（`hash[0]=info_hash`）与 `ForceRetry`：先删除 115 旧任务，再重新提交原始链接；仅允许 `failed/blocked` 任务，并发/删除失败直接报错。
- 管理端失败任务的更多菜单新增「删除 115 任务并重新提交」，二次确认后调用 `POST /admin/cloud-downloads/:id/retry-force`。
- 部署提交 `4bb4564`；实测三个卡死任务：`mack7213.rar` 重新提交后下载完成（8.5GB，`completed`），`mack7212.rar` 已生成 16GB 临时文件、继续下载，`mack721.rar` 在处理中。
- 说明：此操作会删除 115 云任务并重新从 ed2k 源拉取，能否成功取决于源是否仍可用。

## 2026-11-30 10:05 +0800 修复 115 本地下载未开始时长时间空等
- 现象：`www.98T.la@mack721.rar` 等任务一直 `downloading`，本地目录没有任何文件；115 传输列表显示“文件不存在或已删除”。
- 根因：115 云任务已完成但云盘文件已被删除，浏览器下载器未创建文件；程序只等文件落盘（5 小时），不感知“下载没开始”，`download_triggered_at` 又阻止重试重新触发。
- 修复：新增 5 分钟启动判定，目录中没有同名文件或 `.115chrome_*` 临时文件即返回 `ErrDownloadNotStarted`；任务标记失败并清理触发标记，重试可重新创建下载任务；新增等待器测试。
- 部署提交 `9cc1e5a`；340/342 已在 5 分钟内转为 `failed` 并给出“云盘文件可能已被删除或文件名过长”提示，341 处理中。
- 说明：若 115 云盘文件确实已删除，点重试会重新提交 ed2k，能否恢复取决于 115 侧是否还有源；115 传输列表里另有“文件路径过长”的失败项，属于浏览器下载器限制。

## 2026-11-29 01:45 +0800 修复 115 云下载任务一直“下载中”
- 现象：任务停在 `pending/queued`，115 浏览器云下载列表看不到；worker 每 2 分钟 reconcile 却无进展。
- 定位：任务实际已在 115 完成（stat 0 第 34 页、状态“下载成功”），但 `FindTask` 只扫描 `stat=12/13` 第一页；该账号完成列表约 3762 条，任务被埋在后面，`WaitForTask` 一直轮询不到。
- 修复：`task_lists` 改用 `info_hash` 过滤精确定位（115 支持该参数），`FindTask`/`FindTaskDeep`/`FindUniqueTaskDeep` 全部切换；分页表达式保留给后台列表。
- 部署提交 `125ecf4`；重启后 342、343 已进入 `downloading`（115 显示下载成功，开始本地落盘），340/341 排队等待下载槽位；344-347 等待前序任务释放。
- 影响：历史上因同一原因卡住的任务在 worker 重启后会自动恢复，无需手工改库。

## 2026-11-28 16:35 +0800 损坏音频参数突变修复验证
- 实现：首个音频流在输入前设置 `-drop_changed:a:0 1`；HEVC/AVC 共用该策略，不改变正常音轨声道数或视频参数变化处理。追加长期容错约定。
- 验证：新增双 profile 输入选项作用域回归测试先失败后通过；`go test ./pkg/ffmpeg -count=1`、`go test ./internal/services -run 'TestBuildTranscode|TestResolveProbe' -count=1`、`go vet ./pkg/ffmpeg` 通过，差异与中文编码检查通过。
- 实验：FFmpeg 8.1.2 合成单声道／双声道／单声道 AAC；默认行为两次重建滤镜，修复参数丢弃中间 23 帧、恢复后继续编码，保持单声道及约 1.602 秒时间跨度。
- 限制：当前机器无日志所指原始 MOV，不能宣称该源文件已成功完整转码；丢弃帧不能恢复损坏媒体，合法音频参数变化也会被丢弃。
- 提交范围：仅 `pkg/ffmpeg/ffmpeg.go`、`pkg/ffmpeg/ffmpeg_test.go`、`CONTEXT.md`、`plan.md`；既有 `docs/examples/` 保留且不纳入。

## 2026-11-28 16:32 +0800 诊断并计划修复损坏音频参数突变
- 进度：日志表明 AAC 损坏后从单声道突变为 45 声道，滤镜重建失败；H.264 同时有损坏帧，不能将问题归因于硬件编码器。原始媒体在当前机器不存在。
- 方案：在第一音轨输入上启用 `-drop_changed:a:0 1`，丢弃参数突变帧，保留正常声道与现有容错策略；不强制单声道、不自动去掉整条音轨。
- 影响文件：`pkg/ffmpeg/ffmpeg.go`、`pkg/ffmpeg/ffmpeg_test.go`、`CONTEXT.md`、`plan.md`；既有 `docs/examples/` 不纳入。
- 验证：先补输入选项作用域回归测试，再跑 FFmpeg 包及服务定向测试；以合成音频验证参数变化帧丢弃行为，最后检查差异与中文编码。

## 2026-11-28 09:30 +0800 115 任务无可执行操作时隐藏更多菜单
- 操作列“更多”图标改为按实际条目渲染：仅当存在短剧导入入口/短剧批次、可删除本地文件或可移入 115 回收站时才显示；普通已入库且本地已删除的任务不再出现空菜单。
- 部署提交 `cb523be`，管理端产物 `index-OauORu5T.js`，管理端 919 个用例通过。

## 2026-11-26 16:47 +0800 手机短剧自动化验证完成
- 结果：已完成设计范围内的手机短剧功能，独立评审问题已修复；屏幕常亮改为监听实际播放状态，复验通过。
- 验证：`cd android-app && ./gradlew --no-daemon :app:testDebugUnitTest :app:assembleDebug` 通过，179 项单测零失败；Debug APK 为 `android-app/app/build/outputs/apk/debug/app-debug.apk`，版本 `0.1.13（14）`。差异与 UTF-8 编码检查通过。
- 提交范围：手机功能、版本、相关测试、短剧设计、长期接口沉淀及本任务进度记录（含续接前已有的同任务实施记录）；既有 `docs/examples/` 保留且不纳入。
- 验收限制：`adb devices` 超时，未安装到设备；实际滑动、横竖屏、锁屏与手机／TV 共享续播、断网补传仍待设备验收，未创建完成验收标记。

## 2026-11-26 16:45 +0800 手机短剧实现与评审修复
- 实现：首页短剧分类、可刷新分页网格、专用有序播放器、竖横屏切集、选集、5 秒跳转、进度条、前后台暂停恢复与账号隔离离线补传；版本升至 `0.1.13（14）`。
- 独立评审：修复网络重试后丢失位置、HTTP 404 删除识别、连续 5 秒操作取值；统一自动下一集触发点，补尝试标识与账号切换防护。复查无新阻塞项。
- 验证：短剧与导航定向测试通过；Debug APK 构建通过，全量 179 项单测仅屏幕常亮约束失败，按实际播放状态补齐后复验。`adb devices` 查询超时，设备交互、跨端与离线补传未做真机验收。
- 影响文件：手机短剧模型、网络、仓储、目录、播放器、导航、版本及单测；设计文档、`CONTEXT.md`、`plan.md`；既有 `docs/examples/` 不纳入。

## 2026-11-26 16:39 +0800 手机短剧续接实施与红灯验证
- 进度：核对已确认设计，继续既有实施计划；定向测试确认缺少账号分区、跳转和生命周期规则实现而编译失败。
- 影响文件：手机短剧专用网络、模型、目录与播放器、首页导航、规则测试；沿用现有登录刷新，不放宽通用内容白名单。
- 验证：待实现后运行定向／全量单测与 Debug 构建；既有 `docs/examples/` 不纳入。

## 2026-11-26 16:37 +0800 手机短剧开始实施
- 用户已确认完整设计并授权实现；接入既有短剧 API，新增专用目录与有序播放会话，保持通用 short/av 白名单边界。
- 顺序：先补规则测试，再实现账号隔离的进度补传、首页入口、网格目录和竖横屏播放器；同步递增手机版本并补文档。
- 验证计划：手机定向与全量单测、Debug 构建、必要独立评审、差异与中文编码检查；真机滑动、方向、锁屏和跨端续播列为设备验收。
- 工作区既有 `docs/examples/` 不纳入变更。

## 2026-11-26 15:55 +0800 手机短剧设计收口
- 进度：用户确认第二轮全部按推荐执行，明确横屏持续连播、控制手势优先、后台保存与恢复、目录刷新和不新增我的短剧历史。所有设计问题已收口，待最终整体确认后实施。
- 交付：完善手机短剧设计、实现边界和验收清单；追加横屏连播、操作优先级、前后台恢复领域语言。尚未改动功能或版本号。
- 影响文件：`docs/手机短剧播放设计.md`、`CONTEXT.md`、`plan.md`。
- 验证：文档差异与 UTF-8 编码检查通过；仅文档，无需构建。既有 `docs/examples/` 未纳入提交。

## 2026-11-26 15:41 +0800 手机短剧设计访谈（第一轮确认）
- 进度：用户确认首页新增短剧分类、网格点击直达播放、纵向滑动切集、5 秒按钮与选集面板、横版全屏和手机／TV 账号续播；继续收口横屏及异常规则，尚未修改功能代码。
- 现状：手机端无短剧 API 接入，通用白名单仅 short/av；既有短视频横屏会强制循环，短剧需独立维护连续播放行为。
- 影响文件：`docs/手机短剧播放设计.md`、`CONTEXT.md`、`plan.md`。
- 验证：仅文档，执行差异与 UTF-8 编码检查；既有 `docs/examples/` 不纳入提交，无需构建。

## 2026-11-26 14:09 +0800 TV 短剧功能实现与评审修复
- 实现：普通登录账号短剧目录、就绪集列表与独立续播接口；新增可回滚迁移 `0059_drama_watch_progress`，保留删除集身份以支持首集回退。TV 新增短剧网格、有序 Media3 播放、上下翻页、5 秒快进退、菜单选集、自动连播、账号续播与离线补传，版本升至 `0.1.151 (151)`。
- 测试过程：续播规则测试先因缺少模型／实现失败，补齐后通过；新增网络方法导致旧详情测试假实现编译失败，补全假实现后通过。用户明确要求删除固定期待 Release APK 版本 121 的旧测试，已执行。
- 独立评审：修复后台加载完成重新起播、目录无法刷新、焦点请求过早；为保留后续页滚动位置，采用显式刷新按钮，播放返回不自动替换第一页。复查确认阻塞项均已解决。
- 验证：`go test ./... -count=1`、`go vet ./...` 通过；短剧定向 `-race` 通过，handler／仓储整包竞态采用 `-parallel 1` 通过（现有 Gin 并行测试共享全局模式会产生竞态）。最终退出保存补强后，TV 全部 540 项单测与 Debug 构建再次通过；暂存差异与全部本次文本的 UTF-8 编码检查通过。
- 影响文件：后端模型、短剧仓储与接口、迁移及测试；TV 网络层、账号分区、短剧目录与播放器、导航、版本及测试；`CONTEXT.md`、`docs/TV短剧播放设计.md`、`plan.md`。既有 `docs/examples/` 未纳入。
- 验收限制：未配置 `DRAMA_TEST_DATABASE_URL`，真实 PostgreSQL 集成用例跳过；未部署／执行生产迁移。`adb devices` 没有设备，遥控焦点、动画、跨设备续播与断网补传需真机验收；不创建 DONE 标记。

## 2026-11-26 14:00 +0800 TV 短剧开始实施
- 用户已确认最终设计并授权实现；按客户端只读目录、账号续播、TV 网格目录和有序播放会话依次落地。
- 后端新增可回滚的账号短剧进度表，隔离通用继续观看；TV 不依赖管理权限或手机端源码。
- 影响范围：后端短剧模型、仓储、接口、迁移；TV 网络层、短剧界面、导航、版本；设计与上下文文档。
- 待验证：后端定向测试与 vet、TV 规则单测与 Debug 构建、文档编码和差异检查；设备交互另行记录。

## 2026-11-26 13:51 +0800 TV 短剧设计访谈收口
- 进度：用户确认新集优先续播、播放期间不主动刷新、重试刷新与删除回退，以及账号记录最后接收优先、离线补传；设计问题已收口，待最终整体确认后实施。
- 交付：补齐最终设计、实现范围及验收清单，追加新集续播与账号记录领域术语；本次不改 App、后端或版本号。
- 影响文件：`docs/TV短剧播放设计.md`、`CONTEXT.md`、`plan.md`。
- 验证：文档差异与 UTF-8 编码检查通过；仅文档，无需构建。既有 `docs/examples/` 未纳入提交。

## 2026-11-26 13:48 +0800 TV 短剧设计访谈（第二轮确认）
- 进度：用户确认原比例留黑、菜单键选集、手动切集从头、缺集顺播、失败重试、网格目录与返回焦点；快进退按用户要求改为每次 5 秒。
- 范围：账号级续播，本期不扩展全局搜索、首页继续观看、收藏或手机遥控；继续确认更新与记录边界，尚未实现功能。
- 影响文件：`docs/TV短剧播放设计.md`、`CONTEXT.md`、`plan.md`。
- 验证：文档差异与中文编码检查通过；仅文档，无需构建。既有 `docs/examples/` 不纳入提交。

## 2026-11-26 11:52 +0800 TV 短剧设计访谈（第一轮确认）
- 进度：用户确认新增「短剧」栏目、列表直达播放、遥控上下切集、自动连播和直接续播；继续收口画面、选集及异常边界，尚未实施 App 或接口改动。
- 现状：TV 电视剧入口已删除；短剧现有列表与详情仅供管理端，本次需要扩展客户端读取能力。
- 影响文件：`docs/TV短剧播放设计.md`、`CONTEXT.md`、`plan.md`。
- 验证：文档差异与中文编码检查通过；本轮仅文档，无需构建。仅提交本轮三个文档文件，既有 `docs/examples/` 未纳入。

## 2026-11-26 11:04 +0800 短剧导入成功后删除 115 下载源
- 批次状态为 `completed` 时删除压缩包/单文件源，并调用 `MarkLocalFileDeleted` 在任务上记录本地已删除；`partial`/`failed` 保留源文件，目录源一律不自动删除。
- worker 通过 `SetTaskStore(cloudRepo)` 获得 115 任务仓储；服务端构造时直接复用。
- 部署提交 `a87656e`；线上自检：zip 导入 2 集 `completed` 后源文件已删除、任务 `local_file_deleted_at=true`，短剧保持 `drama_import=completed`。

## 2026-11-26 09:31 +0800 修正 115 短剧导入后的状态与入口
- 短剧导入状态优先于普通入库：列表“入库状态”列展示短剧已导入/导入中/部分导入/失败；操作列对应显示“短剧已导入 / 短剧导入中 / 短剧导入未完成”，不再显示“入媒体库”。
- `GET /admin/cloud-downloads/:id/drama-import` 统一返回 `{batch}`（含逐文件结果），修复点“查看短剧导入”仍显示新建表单的问题。
- 部署提交 `2cc1be7`，管理端产物 `index-BHvcSsZN.js`；线上自检确认列表返回 `drama_import=completed`、按任务查询与按批次查询都返回 1 个文件结果。

## 2026-11-26 09:08 +0800 115 单文件视频支持导入短剧
- 迁移 `0057/0058`：批次增加 `episode_no`，源类型约束扩展为 `archive/directory/file`。
- 单文件源在预览接口返回 `source_kind=file` 与文件名解析的默认集号；管理端弹窗随之显示集号输入，允许 1..9999，未填且文件名无集号时拒绝提交。
- 后台导入对 `file` 源只处理一个文件，使用批次集号覆盖文件名解析结果，其余绑定、替换、转码流程与压缩包一致。
- 部署提交 `ec93386`；端到端自检：无集号文件名的单文件任务预览为 `file`，指定第 9 集导入后批次 `completed`、1 集 `ready`，删除短剧后批次与短剧视频归零。

## 2026-11-25 16:45 +0800 115 短剧入口按普通入库状态隐藏并固定操作列
- 入口判定抽到 `cloudDramaImport.helpers.js`：已完成任务只有在没有短剧批次、且普通入库不是 `imported/skipped_existing/queued/hashing/copying/creating` 时才显示“导入为短剧”；失败入库仍允许转短剧。
- 操作列改为右侧固定 `210px`；更多按钮加 `cloud-more-button` 固定 24px 宽并禁止收缩，修复被挤压成椭圆的问题。
- 部署提交 `72f0697`，管理端产物 `index-Bd9d3ccn.js`；线上 CSS 已确认 `width:24px;min-width:24px;flex:0 0 auto`。
- 说明：若先导入短剧后又删除该短剧，批次随 `dramas` 级联删除，任务会重新出现入口；这是数据删除后的预期结果。

## 2026-11-25 16:36 +0800 修正 115 任务短剧导入入口状态与操作列布局
- 任务列表新增 `drama_import` 摘要（批次状态、目标短剧、已导入数）；已存在批次时不再显示“导入为短剧”，改为下拉中的“查看短剧导入 / 短剧导入中 / 短剧导入未完成”。
- “导入为短剧”移入“更多”下拉，与删除本地文件、移入 115 回收站并列。
- 操作列由 160 加宽到 200，`.cloud-actions` 改为不换行且子元素 `flex: 0 0 auto`，修复更多按钮被挤扁。
- 部署提交 `6e562a1`，管理端产物 `index-Czv5lEXd.js`；线上任务列表接口已验证返回 `drama_import` 摘要。

## 2026-11-25 16:20 +0800 短剧支持从 115 云下载批量入库
- 新增迁移 `0056_drama_import`：`drama_import_batches`（每任务唯一）与 `drama_import_files`（逐文件结果），记录源路径、压缩格式、替换开关、计数与终态。
- 新增 `DramaImportService` 与 `drama:import` 后台任务：压缩包先解压再递归扫描，目录直接扫描；按文件名解析集号，复用短剧上传的哈希校验、视频行创建、集号绑定与转码入队；解析失败/同批重复/未允许替换的已存在集跳过，单文件失败不中断整批。
- 新增 115 任务「导入为短剧」接口与批次进度接口；管理端新增 `DramaImportDialog`，支持选择或新建短剧、解压密码、替换开关、进度轮询与失败重试。
- 部署提交 `e7ac0bd`：迁移 `0056` 已应用，管理端产物 `index-CVFqdVTn.js`。
- 端到端自检：构造含 `01.mp4`/`02.mp4` 的 zip 与临时 115 任务 → 导入批次 `completed`，2 集全部 `imported` 并转码为 `ready`（1s/2s、320x568），删除短剧后批次、文件、`videos(type='drama')` 均归零。
- 已知边界：两个字节完全相同的视频会被哈希规则判定为重复而跳过（自检中同参数生成的视频即如此）；这是“短剧集拒绝秒传”的预期行为。

## 2026-11-25 15:20 +0800 短剧功能部署并完成端到端自检
- `git push deploy master` 发布提交 `1d27296`：hook 重建管理端（`assets/index-CPrLYola.js`）、重新编译 Go、执行迁移 `0055_short_drama` 并重启 launchd，`/healthz` 返回 OK。
- 数据库确认 `schema_migrations` 最高版本为 `0055_short_drama.up.sql`，`dramas`/`drama_episodes` 已建，短剧接口 `/api/v1/admin/dramas` 返回鉴权信封而非 404，公开封面路由对不存在短剧返回 404。
- 端到端自检：临时创建管理员账号（完成后删除）→ 新建短剧 → 上传 2 秒 320x568 测试视频 → 分片 complete → 转码 `ready`（时长 2s、缩略图 200）→ 上传并读取封面（PNG 200）→ 列表统计 1 集/1 就绪 → 删除短剧。删除后数据库 `dramas/drama_episodes/videos(type='drama')` 均为 0，`videos/<id>` 与 `dramas/<id>` 目录已移除，测试账号与临时文件清理完毕。
- 管理端需强制刷新一次以加载新 bundle；手机端与 TV 端播放仍不在本期范围。

## 2026-11-25 15:12 +0800 按独立评审修复短剧上传与删除边界
- 上传顺序改为“先入队转码、再绑定集”：入队失败只丢弃新视频，旧集保持可用，修复替换时先删旧集导致的不可逆丢失。
- 短剧上传强制绑定 `drama_id`/`episode_no`，归档导入的视频类型收回 `short|movie|av` 白名单，堵住无主 `type='drama'` 视频行占用哈希的漏洞。
- 替换、删单集、删整剧前占用视频文件锁并与转码/旋转互斥；删除时同时清理 `subtitles/<videoID>`，不再只删 `videos/<videoID>`。
- 集号限制为 1..9999；短剧集拒绝关联图片图集；绑定 SQL 校验目标视频必须是 `type='drama'`。
- 搜索、继续观看、我的上传、收藏/喜欢、推荐候选与演员作品在服务端排除 `drama`；孤儿扫描加入 `dramas` 目录并登记封面引用。
- 回滚迁移先把 `videos`/`dramas` 路径写入 `short_drama_purge_files`；补充依赖删除、内容排除、绑定要求与迁移断言。
- 验证：`go build ./...` 通过；`go test ./...` 仅剩既有 `TestParseTVAPKMetadataParsesReleaseAPK` 失败；`admin-web` 913 用例通过，`npm run build` 通过。

## 2026-11-25 14:45 +0800 短剧功能后端与管理端落地
- 迁移 `0055_short_drama`：`videos.type` 增加 `drama`，新增 `dramas` 与 `drama_episodes`（`(drama_id, episode_no)` 主键、`video_id` 全局唯一、双向级联）；回滚会删除全部 `type='drama'` 视频行，不可逆已在迁移注释写明。
- 后端：新增短剧仓储（列表/详情/创建/更新/封面/删除/替换集/删集/改标题/重排/统计）与 `/admin/dramas*` 管理接口；封面公开读取 `/api/v1/dramas/:id/cover`；分片上传 `init` 接收 `drama_id`/`episode_no` 并写入会话 `extra`，`complete` 事务内替换集号并清理旧视频目录；短剧集拒绝一切哈希命中；管理端视频列表排除 `drama`；仪表盘新增短剧与短剧集计数。
- 管理端：新增 `/dramas` 列表与 `/dramas/:id` 详情页，支持新建、封面、元数据、批量上传（文件名解析集号、逐行修正、替换确认）、改标题、替换、重转码、删集、重排为 1..N、输入标题确认删剧；导航、命令面板、路由与仪表盘指标同步接入。
- 验证：`go build ./...` 通过；`go test ./...` 仅剩既有 `TestParseTVAPKMetadataParsesReleaseAPK`（版本号 148 vs 121）失败；`admin-web` 67 个测试文件 909 用例通过，`npm run build` 通过。
- 未完成：尚未部署到部署机；未做真实上传手工验证；手机端与 TV 端播放不在本期范围。

## 2026-11-25 14:30 +0800 短剧功能设计收口
- 与用户完成两轮设计问答并全部按推荐方案收口：短剧=单季、按集号顺序；每集复用 `videos` 行并新增 `type='drama'`；本期只做后端与管理端；批量多选/文件夹上传，文件名解析集号且可逐行修正；纯手工元数据；封面独立上传、缺省回退首集缩略图；无上架/下架，转码成功即可播放。
- 新增 `docs/短剧功能设计.md`（存储、上传、接口、页面、验证计划）与 `docs/adr/0039-short-drama-episodes-as-video-rows.md`；`CONTEXT.md` 增加短剧领域术语与接口兼容约定。

## 2026-11-25 13:56 +0800 管理端电视剧残留清理并重新部署
- 将视频详情中仅服务 AV 待确认的 `tv-pending-*` 样式/节点统一改名为 `scrape-pending-*`，去掉管理端残留的电视剧命名；同步更新页面源码断言。
- 新增 `admin-web/src/views/tvSeriesRemoval.spec.js`，锁定管理端不再注册 `/tv-series` 路由、导航、命令面板、电视剧 API，且上传/列表/刮削页不再出现 `episode` 类型或“剧集分集”。
- 验证：`npm test -- --run` 64 文件 891 用例通过；`npm run build` 通过；`git push deploy master` 发布提交 `696ba3d`，hook 重新构建前端，部署产物 `index-CY5qi-Km.js` 中“电视剧/剧集/tv-series/episode/TvSeries”计数均为 0。

## 2026-11-25 13:53 +0800 部署机执行电视剧数据与文件清理并上线新版本
- 访问部署机 `chee@192.168.1.24`：确认 `STORAGE_ROOT=/Volumes/large/videos`，剧集视频与系列图片实际位于该外挂盘；部署库与 `.env.remote-local` 指向同一实例。
- 文件清理：按迁移生成的 630 条清单过滤出 340 条 `/Volumes/large/` 绝对路径，删除 277 个现存文件（约 164.2 GB）；另删除 `episode` 视频专属目录残留文件（约 2.9 GB）与 `/Volumes/large/videos/tv/series`（26 个文件，约 5.9 MB），复核清单内路径已全部不存在、`tv` 目录已移除。
- 数据库：确认 `series/seasons/episodes` 表不存在、`videos(type='episode')` 为 0，删除 `tv_series_purge_files` 清单表；删除前备份仍保留在开发机 `/tmp/tv-series-backup-20261125-120650.json`。
- 部署：`git push deploy master` 发布提交 `754cb48`，hook 完成 admin-web 构建、Go 编译、签名、migration 检查与 launchd 重启；`/healthz` 返回 `{"status":"ok"}`，`/api/v1/tv/series/1` 与 `/api/v1/admin/tv/series` 均返回 404，当前 admin bundle 不再包含“电视剧管理”。
- 待人工：旧版 TV APK 仍带电视剧入口，需安装新构建 `android-tv-app/tv-app/build/outputs/apk/debug/tv-app-arm64-v8a-debug.apk`（0.1.150，另含 armeabi-v7a 产物）；安装后电视剧入口才会从电视端消失。

## 2026-11-25 12:07 +0800 远程开发库执行电视剧数据删除
- 对 `.env.remote-local` 指向的开发库执行迁移 `0054_remove_tv_series`，执行前已将 `series/seasons/episodes` 与 `videos(type='episode')` 全量导出到 `/tmp/tv-series-backup-20261125-120650.json`。
- 结果：`series/seasons/episodes` 表已删除，`videos` 中 `type='episode'` 由 69 条降为 0；迁移生成了 630 条待清理文件路径，保留在 `tv_series_purge_files` 供部署主机执行 `purge-tv-series-files`。
- 磁盘文件未在本机删除：清单中的 `/Volumes/large/...` 属于远程主机存储，本机不可访问；需在部署主机运行 `go run ./cmd/purge-tv-series-files`（可先 `-dry-run`）清理，命令会在清单清空后删除清单表。

## 2026-11-25 12:05 +0800 下线电视剧能力并清理剧集数据
- 范围：后端、管理端、Android TV App、数据库与磁盘数据同步下线电视剧（series/seasons/episodes）与 `episode` 视频类型；电影、`18+`、短视频、IPTV、TV 配对/遥控/屏保保持不变。
- 数据：新增迁移 `0054_remove_tv_series`，先把剧集视频原片/转码/缩略图/字幕/系列图片路径写入 `tv_series_purge_files`，再删除 `type='episode'` 视频与 `episodes/seasons/series`；新增 `cmd/purge-tv-series-files` 读取清单删除磁盘文件并清理 `storage/tv/series`，默认支持 `-dry-run`。回滚迁移只恢复空表结构，已删数据不可恢复。
- 后端：删除 `/tv/series/*`、`/admin/tv/series|seasons|episodes/*` 路由与处理器/仓库；TV 首页与搜索/海报墙仅保留 movie/av，`kind` 缺省回落 movie；删除 TMDB 剧集刮削、剧集自动连播失败态、series/season/episode 模型与统计；上传/分片/压缩包/云导入/ED2K 均不再接受 `episode`。
- 管理端：删除「电视剧管理」页面、路由、导航、命令面板入口与 API；移除视频详情待绑定面板/季集字段/剧集刮削入口、通用刮削剧集类型、上传与导入的「剧集分集」选项、仪表盘电视剧集指标。
- TV App：首页菜单固定为「电影、18+、短视频、搜索、设置」；删除电视剧首页分区、详情页、播放器、追剧续看、自动连播设置、剧集搜索/海报墙跳转与对应路由；保留电影/18+ 的长视频详情与播放器。
- 版本：`android-tv-app` versionCode 149→150，versionName 0.1.149→0.1.150；手机端无涉及，不升版本。
- 验证：`go build ./...`、`go test ./...`（仅既有 `TestParseTVAPKMetadataParsesReleaseAPK` 夹具版本码失败）；`admin-web` 64 文件 889 用例通过、`npm run build` 通过；`./gradlew :tv-app:testDebugUnitTest` 通过、`:tv-app:assembleDebug` 通过。
- 部署注意：迁移会永久删除电视剧相关数据，执行前必须先备份；迁移后运行 `go run ./cmd/purge-tv-series-files`（可先 `-dry-run`）清理磁盘文件；确认无残留后再删除 `tv_series_purge_files`（命令会自动删除空表）。

## 2026-11-24 17:45 +0800 修复：导入成功被并发失败写入覆盖
- 现象：一条已入库（视频 ready、有 video_id、有 imported_at）的导入记录 `status=failed`，列表显示入库失败。
- 根因：`recordAutoImportFailure` 是"先读状态、再写失败"的两步。成功那次在 `Process` 里消费掉源文件后 `Finish(imported)`；与此同时修复扫描仍在跑，`Create` 拿不到文件 → 报文件缺失 → 按读到的旧状态（copying/queued）判定非终态 → 无条件 `UpdateProgress(failed)` 覆盖了刚提交的成功。`MarkFailed` 与 `failImport` 同样是先读后写。
- 修复：新增 `MarkFailedIfActive`，用一条带 `status IN ('queued','hashing','copying','creating')` 的 UPDATE 做条件写；`recordAutoImportFailure`、`MarkFailed`、`failImport` 全部改用它。无记录时才插入 failed。
- 测试：两条服务级用例（已 imported 不被覆盖 / 进行中仍会置失败）+ 一条 gated 真库用例（条件更新的原子语义）。
- 顺带：日志调用改为 nil-safe（测试构造的服务没有 logger）。
- 验证：`go build ./...`、`go vet ./...`；`go test ./internal/services ./internal/handlers ./internal/repository ./internal/queue ./internal/config` 仅既有 `TestParseTVAPKMetadataParsesReleaseAPK` 失败。
- 数据修复：部署后把生产上那条被误写的记录改回 `imported`（video_id 与 imported_at 均已存在）。

## 2026-11-24 09:31 +0800 入库批筛选：选中态永远显示中文（未部署）
- 现象：从批量入库跳到云下载列表后，入库批筛选选中时显示 UUID，有时空白。
- 根因：选项标签原先拼了 `id.slice(0,8)`；且选项是异步加载的，首帧没有匹配项时 `el-select` 会直接把原始值当文本渲染；深链的批不在最近若干条里时同样回退成 id。
- 修复：新增 `#label` 插槽，选中项文案统一由纯函数 `ingestBatchSelectedLabel` 产出——空值为「全部入库批」，加载中为「入库批（加载中…）」，找不到批为「入库批（当前批）」，命中时为「入库批 · 类型 · N 条 · 时间」，**任何分支都不返回 id**；挂载时先把选中项补成占位选项再发请求，消除首帧回退；标签超长省略。
- 测试：4 条行为用例锁住「任何输入都不含 UUID 且必含中文」，覆盖未选择/加载中/找不到/命中四种状态。
- 验证：`admin-web` 917 用例全绿、`npm run build` 通过；**按要求未部署**。

## 2026-11-24 09:24 +0800 自动入库二次修复：入队队列写错 + 独立下载执行器
- 真因一：`EnqueueCloudIngest` 仍调用 `buildCloudIngestTaskOptions(e.cloudQueue, …)`（上一轮的替换未生效）。TaskID 与卡在下载队列里的旧任务冲突，`asynq.ErrTaskIDConflict` 被当成"已排队"静默吞掉，于是修复扫描每 2 分钟"成功"一次却什么都没投递。表现为导入记录永远 `queued`、无任何 WARN。
- 真因二：即使队列对了，asynq 的并发槽位也是全局的。`concurrency=3` 被 3 条最长 6 小时的下载占满时，任何队列都拿不到槽位，队列权重只在槽位释放时才有意义。
- 修复：`EnqueueCloudIngest` 改用 `e.cloudIngestQueue`；下载任务改由独立的 asynq server 执行（`CLOUD_DOWNLOAD_CONCURRENCY`，默认 2），主 worker 只消费转码/解包/`cloud-ingest`，下载再也占不到主槽位。
- 护栏：新增源码级回归用例，禁止导入再写回下载队列字段；配置校验强制四个队列名互不相同。
- 验证：`go build ./...`、`go vet ./...`；`go test ./internal/config ./internal/queue` 通过；部署后确认 `cloud-ingest` 队列出现任务且导入状态推进。

## 2026-11-24 09:15 +0800 云下载列表筛选排版与自动入库饿死
- 现象：入库批筛选控件排版歪斜；选中后标签不可读；已完成任务的入库状态长期停在「入库中」。
- 排版根因：`el-select` 默认宽度 128px，新增的 `.cloud-ingest-filter` 没设宽度，标签被挤断。
- 选中态根因：选项标签是裸 UUID 片段，且清空时 `el-select` 可能写入 `undefined`，导致 `hasStatusFilter` 与「全部入库批」失配；深链进来的批不在最近 50 条选项里时会显示裸 UUID。
- 修复（前端）：入库批筛选给足宽度（`min(22rem, 62vw)`，窄屏 100%）；标签改为「入库批 · 类型 · N 条 · MM-DD HH:mm」；`:value-on-clear="''"` + 统一字符串化；选中项不在选项里时补占位项；下拉展开时刷新选项。
- 饿死根因（后端）：worker 并发 3 是全局槽位，3 条下载任务各可跑 6 小时，`cloud:ingest` 与下载同队列 → 导入永远排队。实测 `cloud` active 全为 `cloud:download`，`cloud:ingest` 两条停在 pending。
- 修复（后端）：新增 `CLOUD_INGEST_QUEUE`（默认 `cloud-ingest`，权重 30），`cloud:ingest` 不再复用下载队列；配置校验强制四个队列名互不相同；修复扫描的「卡住」阈值从 30 分钟收紧到 10 分钟（重复投递幂等）。
- 验证：`go build ./...`、`go vet ./...`；`go test ./internal/config ./internal/queue` 通过；`admin-web` 913 用例与 `npm run build` 通过。

## 2026-11-23 17:19 +0800 云下载批量入库：补齐已知遗留
- 迁移 `0053`：`cloud_download_tasks.ingest_forced`（NOT NULL DEFAULT false），把「强制放行」从只在响应里出现的标签落到任务行；`AttachTask` 在同一条件更新里写入，列表页据此单行标注「强制」。
- 管理端：入库弹窗的四类候选（标签/演员/视频合集/图片图集）全部改为远程检索（`remote-method` + `q`/`limit`），不再一次性拉 100 条导致超量选不到；已选项在远端结果里合并保留。
- 测试：新增「四类候选都走远程检索」与「列表页入库批筛选/入库状态列/强制标记/真实 import」断言；`cloudDownloadList.spec.js` 显式锁住 `resolveIngestStatusMeta` 的 import（漏 import 曾导致运行期崩溃且被 stub 掩盖）。
- 验证：`go build ./...`、`go vet ./...`；`go test ./internal/services ./internal/handlers ./internal/repository` 仅既有 `TestParseTVAPKMetadataParsesReleaseAPK` 夹具失败；`admin-web` 65 文件 913 用例全绿、`npm run build` 通过。
- 仍待人工执行：迁移 `0052`/`0053` 未在真实 PostgreSQL 上跑过 up→down→up；`CLOUD_INGEST_TEST_DATABASE_URL` gated 用例需真库。

## 2026-11-23 16:46 +0800 云下载批量入库：复审与收敛
- 复审：同一对子代理复核 `5f82ed1`。后端阻塞项全部关闭；前端两个阻塞项关闭，但复审发现我在改 `close-on-click-modal` 时多留了一个引号，弹窗挂载即抛 `InvalidCharacterError`（build 与字符串断言都发现不了）。
- 修复：修掉多余引号；补 `CloudIngestBatchDialog.spec.js` 用属性名正则真解析模板，拦住这类「引号错位变成伪属性」的问题（同类缺陷此前只在运行时暴露）。
- 修复：`applyRouteBatchQuery` 在地址栏移除 `ingest_batch_id` 时清空筛选；弹窗窄屏 44px 补齐 footer 按钮与 `.el-select__wrapper`（`.el-select` 根是 inline-block，抬高根高无效）。
- 修复：`recordAutoImportFailure` 对已存在的非终态记录改用 `UpdateProgress` 固化 `failed`，否则放宽后的修复扫描会在「记录建好但文件被删」时每 2 分钟重试永不收敛。
- 修复：`Delete` 加 `NOT EXISTS` 守卫，把「只在无成员时回收」从隐含前提变成 SQL 不变量；提交请求内的即时导入上限 5 条、每轮修复扫描上限 10 条，避免 50 次串行 ffprobe 占住请求与 reconcile 循环。
- 验证：`go build ./...`、`go vet ./...`；`go test ./internal/services ./internal/handlers ./internal/repository` 仅既有 `TestParseTVAPKMetadataParsesReleaseAPK` 夹具失败；`admin-web` 65 文件 911 用例全绿、`npm run build` 通过。

## 2026-11-23 16:40 +0800 云下载批量入库：独立评审与修复
- 评审方式：两个独立子代理只读评审提交 `cd47d7e`（后端 / 管理端前端），逐项给出阻塞/应修/可接受。
- 修复（阻塞）：`cloud_ingest_batches` 的数组列是 NOT NULL，而 `normalizeIngestTextList` 空时返回 nil、pgx 会编码成 SQL NULL，最常见请求（无标签/无演员/无合集）必然 500；改为永不返回 nil 并用 `nonNilUUIDs` 兜住 `actor_ids`/`collection_ids`。
- 修复（阻塞）：云下载列表页调用 `resolveIngestStatusMeta` 却漏了 import，任何非空列表都会运行期崩；评审同时指出该缺陷被 spec 里的 `() => null` stub 掩盖，现已改成注入真实实现。
- 修复（阻塞）：入库弹窗读标签候选的 `item.name`，而 `/admin/video-tags` 返回 `{tag,used_count}`，会把 `"undefined"` 写成标签；改读 `item.tag` 并过滤空值。
- 修复（应修）：逐条标题未按 200 字截断会让整批 400（新增 `truncateTitle`）；`buildEd2kIngestLinks` 丢掉 `label`/`infoHash` 导致预览与云端核对失效；混合括号 `[中文字幕 1080p]` 把画质标记连坐丢弃（改为画质优先 unwrap）；`_2` 重复后缀未剥（`Show_01` 仍保留）；超过 20 条未提示下载槽位；uniform 空标题预览文案误导；遮罩点击会丢弃已填表单（改为不可点遮罩 + 提交中冻结表单）；URL 移除 `ingest_batch_id` 后筛选仍生效；工具箱 44px 断点从 48rem 收敛到 63.9375rem 并补齐弹窗内控件；两个单选组补中文可访问名称。
- 修复（应修）：ffprobe 自身失败曾被包成 `ErrCloudImportUnsupported`，会让自动入库把它固化成永久失败；新增 `ErrCloudImportProbeFailed` 按瞬态处理，并更新既有 `TestCloudImportPreviewRejectsUnsupportedFile` 区分「无视频流」与「探测失败」。
- 修复（应修）：修复扫描原先只能补「完全没有导入记录」，卡在 `queued` 的记录会永久停住；`ListAwaitingAutoImport` 放宽为「无记录，或非终态且 30 分钟未推进」，并新增 `Delete` 在提交失败时回收未挂成员的空批。
- 新增测试：`normalizeCloudIngestBatchInput` 数组非 nil、状态查询失败回收批、无候选不建批、前端 `buildEd2kIngestLinks` 形状/混合括号/`_2`/截断/四段解析共 6 条；新增 gated 真库用例 `TestCloudIngestBatchRepositoryPersistsEmptyArrays`（`CLOUD_INGEST_TEST_DATABASE_URL`，顺带验证短视频专属合集 CHECK 与 Delete）。
- 验证：`go build ./...`、`go vet ./...`；`go test ./internal/services ./internal/handlers ./internal/repository ./internal/models ./internal/queue` 仅既有 `TestParseTVAPKMetadataParsesReleaseAPK` 夹具失败（与本改动无关）；`admin-web` 64 文件 904 用例全绿、`npm run build` 通过。
- 已知未覆盖：合成器把合集/演员候选固定为 `page_size: 100` 且无远程检索，超过 100 个候选无法选中；`batch.forced_count` 统计全部 forced 输入而 `summary.Forced` 只统计进入提交循环的项，两者可能不等；`forced` 未按行落库，列表页无法单行标注。

## 2026-11-23 16:22 +0800 云下载批量入库：实现与验证
- 需求：按 ADR 0038 在 ED2K 工具箱新增「批量入库到媒体库」，一次点击完成提交 115 → 下载落盘 → 带入库前置要求自动入库。
- 后端：新增迁移 `0052`（`cloud_ingest_batches` 批级前置要求 + `cloud_download_tasks.ingest_batch_id/ingest_title` + 两条索引 + 短视频专属合集 CHECK）；新增 `CloudIngestBatchRepository`、`CloudIngestBatch` 模型与 `SubmitIngestBatch`；把 `SubmitBatch` 的逐条循环抽成 `submitBatch(..., decorate)` 并保留原契约，冲突矩阵只有一份；`Process` 落盘后恒调用自动入库（由导入侧按 `ingest_batch_id` 自行短路），reconciler 每 2 分钟补投「已完成但无导入记录」的成员；导入侧新增 `AutoImportFromBatch`，永久拒绝（非法输入/不支持内容/源文件缺失）落 `failed` 记录止损。
- 接口：`POST/GET /api/v1/admin/cloud-downloads/ingest-batches`；任务列表新增 `ingest_batch_id` 过滤（新增 `ListByBatch`，不改既有 `List` 签名）。
- 前端：`ed2kIngest.helpers.js` 提供三分法分类、文件名清洗、payload/表单校验、入库状态派生；新增 `CloudIngestBatchDialog.vue`（批级统计、排除折叠、无法识别强制分区、入库前置表单、逐条标题预览分页）；工具箱新增并列按钮并把勾选守卫收敛为 `busy`；云下载列表新增入库批筛选、入库状态列与 `ingest_batch_id` 路由参数。
- 修正：ADR 0038 原写「提交前查库层 `hash+size`」是错的——ED2K 的 `info_hash` 是 MD4、本地存 SHA-256，不下载拿不到内容哈希；已改为「提交前只查任务层，库层命中只能在导入阶段判定」，并同步 `CONTEXT.md`。
- 一致性：前端 ED2K 解析放宽到与服务端相同的四段规则并容忍缺尾斜杠，避免本可入库的链接被判无效。
- 验证：`go build ./...`、`go vet ./...`；`go test ./internal/services ./internal/handlers ./internal/models ./internal/repository ./internal/queue` 仅既有 `TestParseTVAPKMetadataParsesReleaseAPK` 夹具失败（与本改动无关）；`admin-web` 64 文件 897 用例全绿、`npm run build` 通过；新增 29 条前端纯函数用例与 2 条 handler 用例。
- 未验证：migration 0052 未在真实 Postgres 上跑 up→down→up；115 侧同名文件与 `.chrome` 后缀的真实行为未复现。
- 范围：服务端与管理端；不改 Android/TV，不升 App 版本号；`docs/examples/` 不纳入提交。

## 2026-11-23 16:05 +0800 云下载批量入库：需求收口与领域文档（待实现）
- 需求：ED2K 工具箱新增一条龙「批量入库」——一次点击完成"提交 115 → 下载落盘 → 带元数据入库"，不再逐条去云下载列表点导入。
- 收口方式：`grill-with-docs` 六轮，三路并行只读勘查（ED2K 工具箱、上传/合集、115 云能力）后逐条裁决；定稿 14 条决策 + 4 条实现边界。
- 关键决策：只判视频不判单文件（`|file|` 已保证）；三分法（视频/明确不是/无法识别），压缩包排除并指向压缩包工作台；无扩展名走汇总式"取消或强制按视频"，强制项标 `forced` 且只承诺照下不误；提交前只查任务层 `info_hash` 与库层 `hash+size`，不新建 115 目录查询；入库前置要求整批一份、字段等于上传页入库前字段，非 `short` 隐藏并清空视频合集；新写文件名清洗纯函数只服务新链路，既有四套标题实现不收敛；新增 `cloud_ingest_batches` + `ingest_batch_id`（推翻 ADR 0029「无 batch 表」）；自动入库只对批成员生效；不做取消与滚动投递。
- 文档：新增 `docs/adr/0038-cloud-download-batch-ingest-from-ed2k-toolbox.md`；`CONTEXT.md` 新增「云下载批量入库领域语言」与接口约定，并给四条冲突词条（`115 云下载`、`115 云下载任务`、`115 云下载批量提交`、`admin ED2K 链接生成器`）补上指向 ADR 0038 的边界说明。
- 明确不做：图片/图片合集入库通道、115 目录/文件列表查询、取消状态与批取消、集数字段、标题清洗全量收敛、Android/TV 改动。
- 验证：文档变更，无构建与测试；UTF-8 与中文编码检查通过。
- 待实现：尚未拆任务、未改代码；下一步按 ADR 0038 出实现计划（批表迁移、自动入库触发、批量确认框与前端清洗函数）。

## 2026-11-14 15:35 +0800 已存在视频合集关系追加：实现、修复与验证
- 实现：新增 `internal/services/existing_video_collections.go` 共享追加逻辑（幂等并集、待删除短路、图片合集仅在为空且实际写入时置位）；`repository` 新增 `AddVideoCollectionsByIDsAnyTypeReturningAdded` 与 `FillVideoImageCollectionIfEmpty`；上传命中与竞态分支、压缩包主链路与 `existing/ready` 早退对齐、工作台关系对齐（去掉 GroupRelations/layout 门禁，悬空视频按无视频处理）、115 云导入命中均接入。
- 接口：新增 `POST /api/v1/upload/attach`（管理员、`hash+file_size` 反查、类型冲突 409、待删除只报告不写入），`/upload/check` 保持只读并把 hash 归一为小写；`/upload` 与 `/upload/complete` 的已存在响应补 `added_collections/added_image_collection/pending_delete`；OpenAPI 已重新生成。
- 压缩包：`existing` 视频纳入批次重跑（仅做关系对齐）；对齐失败只写 `reason` 并返回错误，不改媒体状态；reason 文案区分“新增 N 个视频合集/合集无变化/待删除未关联”。
- 115：入口拒绝非短视频携带合集；追加快照失败改 `failed` 可重试；类型冲突单独中文提示。
- 管理端：秒传命中后调用 attach，文案区分“已存在/新增 N 个合集（并补齐图片合集）/已补齐图片合集/无变化/待删除未关联”，attach 失败中文可见且不伪装成上传失败；`/upload/complete` 竞态命中复用同一文案。
- 测试：新增共享逻辑单测（幂等、待删除、图片仅空补、错误包装）、115 三例、压缩包 filter/reason、真实 PG 集成两例（追加幂等/并发/待删除、压缩包对齐与 reason）与 handler 集成一例（鉴权/幂等/409/2008/待删除/真实落库），均按既有 DSN 环境变量 gating。
- 评审：两个独立子代理各两轮。首轮修复阻塞项（仅补齐图片合集时误报“合集无变化”）、测试 FK 与 409 假绿、ready 文件被打成 failed、115 入口缺 short-only、无选择时不报待删除、图片补齐虚报、hash 大小写、悬空视频导致 job 失败；复审又修 swagger requestBody 漏生成、handler 409 用例被入口校验短路、`ready` 文件失败 reason 残留、reload 失败被吞，以及前端取消复查与布尔判定。
- 验证：`go build ./...`、`go vet ./...`；`go test ./internal/services ./internal/handlers ./internal/repository ./internal/queue`（仅既有 `TestParseTVAPKMetadataParsesReleaseAPK` 夹具失败，与本改动无关）；`admin-web` 62 文件 861 用例与 `npm run build`；`go generate ./...` 后 swagger 无漂移；`git diff --check` 与 UTF-8 检查通过。本机无 PostgreSQL/Docker，两个真实库集成测试按约定 skip。
- 残余风险：压缩包 existing 全量对齐仍在同步请求内逐文件执行，万级批次可能超时；115 类型冲突进入永久 failed。已记录在 ADR 0037。
- 范围：服务端与管理端；不改 Android/TV，不升版本号；`docs/examples/` 不纳入。

## 2026-11-14 15:13 +0800 Hermes 单资源直接下载：验证与安装完成
- 实现：单条可下载资源直接显示「下载」，失败或阻塞显示「重试下载」；点击持久化提交并回复提示，不编辑图文。多资源保留「选择下载」，已完成、进行中或无效资源显示状态入口。
- 安全与兼容：本人授权、消息绑定、资源指纹、固定重试次数和事件幂等继续生效；指纹变化时只打开新面板重新选择，不提交；历史按钮继续兼容。
- 验证：新增用例先红灯再修复；全部 19 项 Python 测试、真实插件发现、重复安装及补丁兼容检查通过；差异与中文编码检查通过，未执行真实下载或主动发送测试消息。
- 安装：旧插件备份 `~/.hermes/plugin-backups/forum-download-direct-20261114-151107/`，安装后 gateway 已重启，15:12:15 重新连接 Telegram；活动插件与仓库逐字节一致。
- 提交范围：仅 Hermes 插件与测试、相关三份文档、`CONTEXT.md`、`plan.md`；保留用户上传/合集相关工作区变更及 `docs/examples/`，不纳入提交。

## 2026-11-14 15:10 +0800 Hermes 单资源直接下载：实施计划
- 需求：省去单资源推送先打开资源面板的步骤；单资源可下载时直接提供下载或重试按钮，多资源提供选择下载入口，保留图文合并。
- 方案：直接提交仍校验本人、消息绑定与固定资源指纹，持久化后仅回复提交提示，不编辑原图；快照变化时打开新面板，旧按钮兼容。
- 影响文件：Hermes 插件与定向测试、已有设计和安装及讨论文档、`CONTEXT.md`、`plan.md`；其它上传/合集工作区改动不纳入。
- 验证：单资源各状态、直接提交幂等、快照变化、原图不编辑和既有 Python 全量；通过后备份安装并重启 gateway。

## 2026-11-14 15:05 +0800 已存在视频合集关系追加：需求收口与实施方案（待实现）
- 需求：上传页秒传、压缩包批次/工作台、115 云导入在哈希命中已有视频时不再只跳过，而是把本次携带的视频合集关系追加到已有视频；本次未选合集时不写库。
- 决策（grilling 三轮确认）：追加不覆盖；只补关系不同步标题/说明/标签/演员；图片合集仅在已有视频为空时补；视频合集仍等于短视频合集，上传入口继续 short-only，压缩包既有 any-type 能力保留；类型冲突继续 409；待删除视频不追加；失败可见且不回滚已写入关系。
- 接口：`POST /api/v1/upload/check` 保持只读；新增 `POST /api/v1/upload/attach`（管理员，`hash + file_size` 反查，不信任 video_id），返回实际新增合集数。
- 压缩包：`existing` 早退前做幂等关系对齐，覆盖 layout v1 工作台；新增数写入文件行 reason 文本，不加 schema。
- 115：命中追加失败改为 `failed` 可重试，不新增记录字段。
- 反馈：区分「已存在」「已存在，新增 N 个合集」「已存在，合集无变化」「已存在（该视频待删除），未关联合集」。
- 影响文件（预计）：`internal/services/upload.go`、新增共享追加服务、`internal/services/archive_import.go`、`internal/services/archive_workspace.go`、`internal/services/cloud_download_import_service.go`、`internal/repository/collection_repository.go`、`internal/handlers/upload_check.go` 或新增 handler、`internal/handlers/router.go`、`admin-web/src/views/VideoUpload.vue`、`admin-web/src/api/video.js`、`admin-web/src/views/ToolboxArchiveImport.vue`、`CONTEXT.md`、`docs/adr/0037-*.md`。
- 验证（计划）：服务层与 handler 单测 + 前端 helper 单测；真实 Postgres 集成测试覆盖幂等与上传并发竞态；不涉及 Android/TV，不升版本号。
- 状态：文档已落（`CONTEXT.md`、ADR 0037、本计划），代码实现待用户确认后开始。

## 2026-11-14 11:31 +0800 Hermes 图文合并：验证、独立评审与安装完成
- 实现：单图与短正文合并；超长正文改为标题、完整帖子链接和资源数量摘要；图文入口打开独立回复面板，按钮与下载请求绑定面板消息，旧按钮继续兼容，无图或图片失败回退完整文字。
- 测试：新增图文发送、超长 emoji 说明、媒体失败回退、面板独立绑定与提交、真实 PTB General 话题回归；修正安装测试对本机脚本尚未安装补丁的过时假设，只在临时目录还原测试夹具。
- 评审：独立评审发现 PTB 自动继承 General 话题 ID=1，红灯复现后显式传 None 修复；复评无阻塞。
- 验证：Python 全部 16 项测试通过，含真实插件发现与临时目录重复安装；安装兼容检查、`git diff --check`、中文 UTF-8 检查通过。未发送真实测试消息或执行真实下载，图文外观待后续正常推送验收。
- 安装：旧插件备份至 `~/.hermes/plugin-backups/forum-download-20261114-112913/`；独立安装后重启 gateway，11:29:48 重新连接 Telegram，PID 17946，活动插件三个文件与仓库逐字节一致。
- 提交范围：插件源码及测试、讨论与设计和接入文档、`CONTEXT.md`、`plan.md`；不涉及 Android/TV 版本及 Go 服务，既有 `docs/examples/` 不纳入。

## 2026-11-14 11:10 +0800 Hermes 图文合并：确认后实施计划
- 决策：用户同意超长文字使用图片说明摘要，保留标题、帖子链接和资源概况；下载按钮位于图文消息下，点击后回复独立资源选择面板，原图文保持可读。
- 范围：修改独立插件发送与新按钮交互，兼容历史文字消息按钮；正常短文字直接作为图片说明，无图及媒体失败保留纯文字投递。
- 影响文件：插件源码与 Python 测试、论坛下载设计及安装文档、讨论文档、`CONTEXT.md`、`plan.md`。
- 验证：先补图文、长文、多资源分页、媒体失败和旧按钮兼容测试；运行现有 Python 测试、真实插件发现、安装兼容检查及差异编码检查。通过后备份、独立安装并重启现有 gateway，不主动发送真实测试消息。

## 2026-11-14 11:02 +0800 Hermes 定时推送图文合并：需求调查
- 范围：按用户指定的 grill-with-docs 调查 Telegram 图片、文字和下载按钮的组合展示；当前只收口需求，不实施发送逻辑或修改运行配置。
- 事实：仓库 `send_post()` 先以空文字参数发送媒体，再单独发送文字；按钮绑定最后一段文字，交互使用文字消息编辑接口。
- 运行核实：活动 Hermes 已启用该扩展，含 ED2K 的新帖及复用通知逻辑的历史补漏会走该路径；当前每帖单张预览图，通用发送器已有单图说明文字能力。
- 待确认：超长说明文字和下载选择面板的位置；本轮无需新增多图策略。
- 影响文件：`docs/hermes-telegram-image-text-exploration.md`、`plan.md`；尚无已收口的新领域术语，不改 `CONTEXT.md`。
- 验证：文档差异和中文编码检查通过；无需构建；既有 `docs/examples/` 不纳入。

## 2026-11-14 10:55 +0800 115 本地暂存删除：实现、评审修复与验证
- 实现：migration `0051` 增加 `local_file_deleted_at/local_file_deleted_by`；模型与仓储补字段与幂等 `MarkLocalFileDeleted`；新增 `CloudLocalFileDeletionService`（仅 completed、活动导入 409、`DOWNLOAD_DIR` 包含校验、软链根缺失文件幂等、空路径拒绝、副作用后写库与回读兜底）；新增 `GET /admin/cloud-downloads/:id/local-file` 与 `POST .../local-file/delete`（confirm 校验、中文错误映射）；main/router 接线；`localSourceOrImported` 放宽为显式本地删除也算来源已处置。
- 管理端：列表「更多 → 删除本地文件」、确认框（路径/实际大小/不可恢复）、「本地已删除」标签与停用导入、归档失败时保留「查看批次」入口、115 回收站唯一副本警告；新增 helper/API 测试。
- 评审：独立子代理两轮。阻断项 B1（软链 `DOWNLOAD_DIR` + 文件缺失被误判 409）已修复并补软链用例；S1/S2/S3/S4/S6/S7 与 Q1 已修；S5 导入创建与删除的 check-then-act 窗口、Q2 stale 活动导入记录为残余风险（ADR 0036）。
- 文档：CONTEXT 增补「115 本地暂存删除」；新增 `docs/adr/0036-local-cloud-staging-deletion.md` 并链接 ADR 0031。
- 验证：`go build ./...`、`go vet ./...`；services/handlers/cloud 定向与整包（排除既有 TV APK 版本夹具失败）；admin-web 61 文件 853 用例与 `npm run build`；migration up/down 在部署库事务内执行后回滚；`git diff --check` 与 UTF-8 检查通过。
- 范围：仅服务端与管理端；不涉及手机/TV 版本号；未纳入无关的 `docs/examples/`。

## 2026-11-14 10:40 +0800 115 本地暂存删除：实施计划（需求已收口）
- 需求：已完成且已下载到本地的 115 云下载任务，管理员手动确认资源已在库后，可显式删除 `DOWNLOAD_DIR` 中的本地暂存文件；只删本地，不动 115 云盘、不删任务记录。
- 决策（grilling 两轮确认）：`status` 保持 `completed`，新增 `local_file_deleted_at`/`local_file_deleted_by` 表示正交维度；列表显示「本地已删除」并禁用导入；仅 `completed` 可删；活动导入（`queued/hashing/copying/creating`）拒绝，`failed` 导入允许但确认框提示无法重试；`failed/blocked/进行中` 不开放；v1 单行入口、无批量、无重新下载；文件已不存在视为幂等成功；路径必须在 `DOWNLOAD_DIR` 内。
- 联动：「移入 115 回收站」的前置条件放宽为 `local_file_deleted_at` 非空也算来源已处置，避免先删本地导致云端文件无法清理。
- 接口：`GET /admin/cloud-downloads/:id/local-file`（返回路径、是否存在、大小）；`POST /admin/cloud-downloads/:id/local-file/delete`（与 `cloud-file/delete` 同构，返回最新任务）。
- 影响文件：`migrations/0051_*`、`internal/models/cloud_download.go`、`internal/repository/cloud_download_repository.go`、新增 `internal/services/cloud_local_file_deletion_service.go` 及测试、`internal/services/cloud_file_deletion_service.go`、`internal/handlers/admin_cloud_download*.go`、`internal/handlers/router.go`、`main.go`、管理端 `CloudDownloadList.vue`、`cloudDownloadFileDeletion.helpers.js`、新增 `cloudDownloadLocalFileDeletion.helpers.js` 及测试、`api/admin.js`、`CONTEXT.md`、`plan.md`。不涉及手机/TV 版本号。
- 验证：Go 定向单测（服务守卫、幂等、路径边界、清理前置放宽）、handlers 路由测试、前端 helper 测试、`npm run build`、`go vet`、独立子代理评审后复验。

## 2026-11-14 09:10 +0800 修复：115 扫码成功后需人工点击“进入网盘”
- 现象：管理端扫码登录 115 成功后，状态仍显示未登录；必须在 115Browser 窗口里手动点一下“进入网盘”按钮，后续轮询才认到登录态。
- 根因：扫码确认后 115 停在登录落地页，`USER_ID` 与原生桥只在网盘页存在，`Probe` 因而判未登录；状态接口只找网盘页，`EnsureSession` 也只在探测成功后退出，没有人执行“进入网盘”这一步。
- 修复：新增 `CheckLogin`（只依赖 cookie 会话，另外检测页面是否出现“进入网盘/进入云盘/登录成功”提示）；`Inspect` 在登录落地页发现会话有效且提示存在时自动导航到 `PanPageURL`，`EnsureSession` 同样在等待循环里补这一步；仅限 115 登录落地页（`/` 或 `/login`），其它 115 页面不劫持。
- 影响文件：`internal/cloud/protocol.go`、`internal/cloud/lifecycle.go`、新增 `internal/cloud/login_entry_test.go`、`CONTEXT.md`、`plan.md`。仅服务端变更，不涉及手机/TV 版本号与管理端代码。
- 验证：新增 4 个定向用例（自动进入、已登出不动、无提示不劫持、落地页判定）通过；`internal/cloud`、`internal/services`（排除既有 TV APK 版本夹具失败）、`internal/handlers` 通过；`go vet ./internal/cloud/...` 通过。真实扫码现场未复现（会打断当前会话），以受控 CDP 假服务覆盖。

## 2026-11-13 10:36 +0800 空合集清理：实现、验证与独立评审
- 实现：后台两页新增公共清理按钮与全量数量预览、永久删除确认、结果刷新；新增管理员签名候选接口与事务重查删除、JSON 配置引用视图及新增引用约束，迁移 0050 可撤销。
- 保护：包含正式关系、历史压缩包配置、工作台草稿和快照、TV 遥控搜索上下文、全部分片上传会话；新上传与清理互斥，元数据原子替换，取消后慢分片请求不能复活旧会话。
- 评审：独立评审发现上传会话遗漏及取消复活竞争，均补实现和确定性回归测试；最终复评无阻塞。调整工作台隔离测试迁移回滚顺序，先撤销依赖它的 0050。
- 验证：真实隔离 PostgreSQL 引用矩阵/双向并发/迁移回滚/历史兼容、真实接口上传引用保护、定向 race、Go vet/build 通过；管理端相关测试与构建通过。Chrome 模拟接口验证视频确认执行/结果刷新、图片取消及390px布局无横向溢出。
- 全仓：原始测试仅既有 TV APK 夹具版本148/121失败；显式排除该用例后全仓通过。未安装 `golangci-lint`。
- 交付范围：本功能源码、迁移、测试及三个中文文档；提交前复核差异与编码。不纳入既有 `docs/examples/`，未部署、未清理生产数据、不调整手机/TV版本、不创建用户验收 DONE 标记。

## 2026-11-13 10:20 +0800 空合集清理：开始实现
- 授权：用户确认最终方案并开始实现。
- 方案：服务端生成绑定管理员、合集类型和候选集合的短期签名预览，执行仅使用签名候选；事务锁定候选并重查成员与全部保留引用，返回实际删除及跳过数量。管理端两页复用确认流程。
- 并发：检查压缩包 JSONB 引用的并发写入路径，必要时用可撤销的附加数据库约束保护引用与删除竞争，保留历史数据兼容。
- 影响：后端仓储、管理接口与路由、管理端 API/公共交互/两个合集页、定向测试、设计文档与 `CONTEXT.md`；不改手机/TV 版本。
- 验证：先补并运行引用保护与确认边界测试，再实现；执行真实隔离 PostgreSQL 场景、Go 定向测试和 race/vet、管理端定向测试与构建，按风险复核后提交。

## 2026-11-13 10:13 +0800 空合集清理：最终需求设计收口
- 进度：用户第二轮全部采用推荐方案；历史压缩包配置引用同样保护，预览数量后二次确认，仅执行预览候选并重新检查，永久删除合集记录且不删除媒体，结果显示实际删除数和跳过数。
- 交付：补全 `docs/空合集清理设计.md`，向 `CONTEXT.md` 追加引用保护、候选范围及永久清理术语；无必须新增的架构决策记录。
- 边界：本轮仅需求文档，依用户指定访谈流程等待最终共同理解确认后进入实现；未修改功能、未部署、未清理实际数据。
- 验证：`git diff --check` 及三个文档的 UTF-8 编码、替换字符检查通过；仅提交本任务三个文档，不纳入既有 `docs/examples/`。

## 2026-11-13 09:45 +0800 空合集清理：需求访谈首轮确认
- 进度：按用户指定的 grill-with-docs 流程调查现有代码并确认入口、空合集口径和全量清理范围；尚未开始功能实现。
- 已确认：后台图片合集、视频合集各设入口，分别覆盖对应类型全部合集；有任何实际成员或其他业务引用时保留，不按可播放状态判断空。
- 调查：跨视频/合集正式引用及压缩包 JSONB 配置引用均需考虑；现有单项删除不能直接作为安全批量清理依据。
- 影响文件：`CONTEXT.md`、`docs/空合集清理设计.md`、`plan.md`。
- 验证：`git diff --check` 通过，文档未检出替换字符；交互、引用保护细节和最终设计仍待访谈确认。不纳入既有未跟踪 `docs/examples/`。

## 2026-11-12 14:40 +0800 修复：删除压缩包批次后遗留空目录
- 现象：完成压缩包入库后删除批次，界面提示成功，但磁盘 `STORAGE_ROOT/archive-imports/` 下留下大量空文件夹（349 个，其中 2 个含 `.DS_Store`）。
- 根因：`DeleteBatch` 只递归删除 `<batchID>/original` 与 `<batchID>/extracted`，从不删除 `<batchID>/` 本身；每个已删批次因此留下一个空目录。
- 修复：抽出 `removeArchiveBatchFiles`，在删除登记路径后清理受管批次根目录；新增 `archiveBatchRootPath`，只接受 `archive-imports` 的直接子目录，自定义/历史布局只删登记路径，避免误删父目录；`.DS_Store` 随 `RemoveAll` 一并清除。
- 影响文件：`internal/services/archive_import.go`、`internal/services/archive_import_test.go`、`CONTEXT.md`、`plan.md`。仅服务端变更，不涉及手机/TV 版本号与管理端代码。
- 运维：确认数据库 `archive_import_batches` 与活动作业均为 0 后，一次性删除部署机 349 个孤立批次目录（释放约 16 KB；目录本身为空，仅占 inode）。
- 验证：新增 4 个定向用例（受管布局、非受管父目录、历史布局、根路径判定）通过；services 整包除既有 TV APK 版本夹具失败外通过；`internal/handlers` 通过；`go vet ./internal/services/...` 通过。

## 2026-11-12 视频方向修正：最终验证与提交范围
- 交付：管理端“视频管理 → 编辑 → 文件与播放 → 修正方向”；无损优先，重编码明确确认，持续可播放，发布后删除旧文件，任务幂等与失败恢复。
- 验证：隔离PG16集成与race、真实FFmpeg流摘要/画面方向/VideoToolbox重编码通过；Chrome真实H.264无损标记显示160×96→96×160，模拟管理端完整交互及390px布局通过；前端54个定向用例及构建、go vet ./...、go build ./...通过。
- 全仓：原始go test ./...仅既有APK夹具148/121失败；显式跳过该既有用例后全仓通过。相关包race默认并行遇到既有Gin.SetMode全局竞争，改以-race -parallel 1完整验证通过；功能集成race无需此限制即通过。未安装golangci-lint。
- 文档：设计更新实际入口、支持范围、接口、0049迁移与回滚约束；CONTEXT追加长期处理、文件归属与缓存契约。差异与中文编码检查通过后精确提交。
- 范围：仅本功能源码、迁移、测试及文档；不纳入既有docs/examples/。未部署或修改生产数据，手机/TV真机及用户实际视频仍待验收，不创建DONE标记。

## 2026-11-12 视频方向修正：实现与独立评审
- 实现：管理端详情“文件与播放”增加方向修正，预检无损优先、确认重编码；新增0049持久化作业及保护触发器、跨进程文件锁、异步处理与定期恢复、版本切换及成功后旧文件清理。
- 保护：处理保持 ready；手动封面保留、自动截图版本化；显示尺寸与兼容元数据更新；清理失败独立恢复；媒体精确ETag；孤儿删除重查引用；旧详情版本拒绝覆盖。
- 评审：独立评审发现并修复队列归档后无法重试、手动封面来源、目录软链接、孤儿快照竞态、秒级缓存误判、普通详情保存读取缺失等问题；最终定向复评无阻塞。
- 已验证：真实FFmpeg无损流摘要和画面方向、带标记反向旋转、VideoToolbox三个角度重编码；隔离PG16完整迁移/回滚及作业生命周期和恢复集成通过（含race）；前端54个定向用例及构建通过，浏览器模拟接口实际交互与390px无溢出通过。
- 限制：Go全仓原始测试仅既有TV APK夹具148/121失败；未安装golangci-lint；尚未进行手机/TV真机及用户实际视频验收，未部署。本次不改App源码和版本；既有docs/examples/不纳入。
- 待收尾：最终定向与竞态检查、文档差异及编码检查后精确提交。

## 2026-11-12 视频方向修正：实施计划
- 范围：管理端详情方向修正入口、服务端探测与无损优先处理、明确确认的重编码、持久化任务及恢复、成功后旧文件清理。手机/TV 播放文件契约沿用，不修改 App。
- 方案：独立数据库作业与现有 Asynq 唤醒，当前播放文件固定输入；处理期间保持 ready，发布条件校验后清理旧文件，防重复旋转。
- 验证：真实 FFmpeg 样本与流摘要、定向 Go/竞态测试、隔离 PostgreSQL 集成验证、前端测试与构建、独立评审及差异/编码检查。
- 影响：FFmpeg、services/repository/handlers/queue、迁移、worker、管理端与设计文档；既有 docs/examples/ 不纳入。

## 2026-11-12 09:36 +0800 视频方向修正：采用优先无损策略
- 确认：管理后台视频详情操作，优先修改旋转元数据并直拷媒体流；仅在无法满足兼容要求时重新编码，提交前明确提示且须确认，不静默降级。
- 修订：设计区分编码尺寸与显示尺寸、旋转标记保留与消除；作业固定处理方式，元数据方式失败不得自动转为重编码。旧文件仍在成功切换后删除，临时空间要求不变。
- 边界：无损指不重新编码媒体流，不代表原地修改或无需输出空间；各端及下载播放器兼容性尚未验证，杜比视界首期排除策略不变。
- 影响文件：`docs/video-rotation-exploration.md`、`docs/adr/0035-video-rotation-without-source-retention.md`、`CONTEXT.md`、`plan.md`；仅更新设计，未实现功能。
- 验证：文档差异与中文编码检查通过后提交，无需构建；既有 `docs/examples/` 不纳入。

## 2026-11-12 09:30 +0800 视频方向修正：设计收口
- 确认：以当前显示画面为旋转基准；自动截图封面更新、自定义海报保留；处理期间旧文件继续可播放，成功后切换，不主动中断播放会话；首期排除杜比视界源。
- 方案：独立方向修正作业保持视频 ready，以当前播放文件作为固定输入；新文件校验后条件切换，持久化旧文件清理任务，重试不得重复旋转。
- 空间：处理只产生必要临时输出，不长期保留历史视频；空间不足或切换前失败保持旧文件，清理失败单独重试并展示，不能误报全部完成。
- 产物：补齐设计、异常恢复规则与验收清单，追加稳定术语；仅设计文档，尚未实施、部署或实际视频验收。
- 影响文件：`docs/video-rotation-exploration.md`、`CONTEXT.md`、`plan.md`；既有 `docs/examples/` 保留。
- 验证：文档差异、中文编码与引用文件存在性检查通过后提交，无需构建。

## 2026-11-12 09:25 +0800 视频方向修正：范围与空间策略确认
- 确认：管理员在详情逐条选择顺时针 90°、180°、逆时针 90°，服务器永久修正，全端播放及下载修正文件生效；用户要求成功后不保留旧文件。
- 产物：更新探索文档，追加领域术语与空间取舍决定；明确旧文件清理发生在新文件校验、切换成功后，处理仍需临时空间，尚未实施功能。
- 待确认：旋转基准与封面行为、处理期间播放、杜比视界等特殊源范围；未定项不作为已接受决策。
- 影响文件：`docs/video-rotation-exploration.md`、`docs/adr/0035-video-rotation-without-source-retention.md`、`CONTEXT.md`、`plan.md`。
- 验证：仅文档，提交前执行差异与中文编码检查；既有 `docs/examples/` 不纳入。

## 2026-11-12 09:21 +0800 视频方向修正：可行性探索
- 范围：按用户指定的 grill-with-docs 调查现有服务端转码与播放链路，只探索和记录，不实现功能。
- 事实：已有 FFmpeg 异步转码，可加入旋转滤镜；现有重转码会阻断播放、原片可能已清理，杜比视界源受保真限制。
- 待确认：全端永久修正或临时播放旋转、下载效果、操作者与单条或批量范围；后续再确定处理与回退边界。
- 影响文件：`docs/video-rotation-exploration.md`、`plan.md`；没有已确认的新领域术语，暂不修改 `CONTEXT.md`。
- 验证：只读源码调查及本机 FFmpeg 合成画面顺时针 90° 滤镜执行成功；文档执行差异与编码检查，无需构建。既有 `docs/examples/` 不纳入。

## 2026-11-09 17:38 +0800 Telegram 论坛下载：实现与验证完成
- 后端：新增独立机器令牌及本人 ID 校验，完整 ED2K 资源投影、事件幂等操作、逐项 savepoint、事务内任务行锁与确认重试次数校验、受理和终态租约回执；下载复用原队列及 reconciler，不自动入库。
- Hermes：独立平台工厂扩展保留原 sender/接收生命周期；新推送文字按钮、每页 10 条、跨页选择及 50 条上限、全下确认、持久化提交与通知恢复；新增可重复安装器、监控补丁和回滚备份。源码在本仓库维护，未修改运行中的 Hermes。
- 评审：独立评审修复资源变化无法刷新、回调阻塞、UTF-16 分块、ED2K 变体状态关联、跨网站入口重试竞态；定向复评无剩余阻塞项。
- 验证：本地隔离 PostgreSQL 16 实际应用 0037/0042/0043/0044/0046/0048，4 个集成用例及定向 Go 竞态测试通过，覆盖并发回放、部分失败、队列恢复、回执租约、重试与回滚；Python 11 个测试通过（真实插件发现、本地 HTTP、临时目录安装），监控补丁 dry-run 通过。go vet ./...、go build ./...、差异与中文编码检查通过；本机未安装 golangci-lint。
- 全仓限制：go test ./... -count=1 仅既有 TestParseTVAPKMetadataParsesReleaseAPK 失败，两个 APK 实际 versionCode=148，夹具要求 121；其余包通过，不修改无关夹具。隔离数据库为本地临时 PostgreSQL 二进制实例，未访问远程生产库。
- 交付：新增接入/回滚文档及模块维护规则，部署手册为 integrations/* 明确独立安装分桶。尚未部署、填写生产凭据、重启 Bot 或执行真实 Telegram/115 资源验收；本次只完成编码与离线验证，既有 docs/examples/ 不纳入提交。

## 2026-11-09 17:15 +0800 Telegram 论坛下载：实施计划
- 范围：后端专用机器鉴权、论坛资源读取、事务性幂等操作与回执；仓库内维护 Hermes 独立平台扩展和监控脚本接入补丁，不修改 Hermes 核心。
- 方案：下载任务及操作在同一事务内保存，提交后唤醒现有下载队列，现有 reconciler 兜底；回执采用持久化待发送记录，Hermes 发送成功再确认。
- 验证：后端定向与竞态测试、隔离 PostgreSQL 迁移验证、Python 交互与真实插件发现路径验证；不触发真实资源下载或发送测试消息。
- 工作区：既有 docs/examples/ 保留；手机和 TV 不受影响。

## 2026-11-09 16:14 +0800 Telegram 论坛下载：方案收口
- 确认：沿用现有 Bot，由 Hermes 固定规则处理按钮并调用后端；资源选择与受理、终态回执均留在原推送会话，按钮仅挂文字说明消息。
- 产物：首版设计改为已确认，新增架构决定 0034 记录同一 Bot 的接收归属、跨仓库交付边界及网站任务复用；补充操作会话术语。
- 范围：仅设计文档，编码另行开始；尚未执行运行配置核实或真实环境验收。
- 验证：差异、中文编码和新增文档相对链接检查通过后提交，无需构建；既有 `docs/examples/` 不纳入。

## 2026-11-09 16:11 +0800 Telegram 论坛下载：异常边界确认与接入核实
- 确认：批量逐条处理、部分失败继续；持久化操作关联并恢复跟踪及补发；列表每页 10 条、全帖资源来自数据库、单次 50 条上限。
- 核实：Hermes 已有长轮询及按钮回调，同一 Bot 不能再由 Go 独立长轮询；一帖可能多条消息，正文资源存在前 10 条截断。
- 产物：新增首版设计文档，区分已确认行为、源码事实、待确认接入与通知位置；不实施代码。
- 影响文件：`docs/telegram-forum-download-design.md`、`CONTEXT.md`、`plan.md`；差异与中文编码检查通过后提交，无需构建；既有 `docs/examples/` 不纳入。

## 2026-11-09 16:07 +0800 Telegram 论坛下载：首轮选择确认
- 确认：用户接受单链接直接下载、多链接逐条选择及确认后全下，仅本人 Telegram 用户 ID 可操作，仅新推送带按钮；受理即回复、本地完成或失败通知，沿用网站去重与显式重试，不自动入库。
- 进度：继续核实 Hermes 实际推送接入；批量失败与恢复等边界尚在讨论，不实施功能。
- 影响文件：`CONTEXT.md`、`plan.md`；仅文档，差异与中文编码检查通过后提交，既有 `docs/examples/` 不纳入。

## 2026-11-09 16:04 +0800 Telegram 论坛下载：需求讨论
- 范围：用户明确第一版仅处理已入库论坛帖子的 ED2K 资源，沿用网站论坛资源下载流程；当前只讨论并记录术语，不实施功能。
- 待确认：消息按钮覆盖、多链接选择、操作者授权、通知范围和历史消息兼容；未定选项不作为已接受决策。
- 影响文件：`CONTEXT.md`、`plan.md`；既有 `docs/examples/` 不纳入。
- 验证：文档变更执行差异与中文编码检查，无需构建；已核对论坛页面逐条提交和独立导入边界。

## 2026-11-09 导入媒体库详情合集弹窗：完成验证
- 实现：合集创建容器不再继承详情页 inline 属性，固定使用弹窗；创建中禁止关闭，保留自动回填。
- 验证：回归用例修复前失败、修复后通过，相关 3 文件 12 个测试及管理端构建通过（既有大包体警告），差异及中文编码检查通过；未执行真实导入链路。
- 提交范围：CloudDownloadImportDialog.vue、CloudDownloadImportDialog.spec.js、CONTEXT.md、plan.md；既有 docs/examples/ 保留。

## 2026-11-09 导入媒体库详情合集弹窗：计划
- 原因：云下载导入详情的内联布局透传到合集创建容器，导致新建视频/图片合集显示在页面内。
- 方案：仅合集创建固定弹窗，保留详情内联布局及创建后自动选中；创建请求期间禁止关闭。
- 影响文件：CloudDownloadImportDialog.vue、对应测试、CONTEXT.md、plan.md。
- 验证：定向测试、管理端构建及差异/编码检查；既有 docs/examples/ 不纳入。

## 2026-11-09 14:50 +0800 修复：115 云下载无后缀压缩包无法导入
- 现象：pick_code `ayh1l3w7q5eenhfj9` 的 115 云下载文件实际是 RAR，但落盘文件名没有后缀，管理端无法识别为压缩包；手工改成 `.zip` 后预览/导入报 `cloud: downloaded file is missing: ...part2`。
- 根因：压缩包识别与 `ImportLocalArchive` 都只按扩展名判定格式；`resolveCloudImportSource` 严格匹配任务记录的 `local_path`，文件被改名即视为缺失。原文件无后缀时既识别不了压缩包，改名又会破坏导入路径。
- 修复：新增按魔数识别 zip/rar/7z 的 `detectArchiveFormatByContent` 和内容优先的 `detectArchiveFormatForFile`；云下载导入分类、归档参数校验与 `ImportLocalArchive` 改为内容优先，扩展名 + 归档 MIME 仅作空/截断文件后备；预览 MIME 统一由检测到的格式给出；源文件缺失错误补充改名提示。
- 影响文件：`internal/services/archive_import.go`、`internal/services/cloud_download_import_service.go`、对应三个测试文件、`CONTEXT.md`、`plan.md`。仅服务端变更，不涉及手机/TV 版本号与管理端代码。
- 验证：`go build ./...` 通过；新增 5 个定向用例通过；services 整包除既有 TV APK 版本夹具失败（148/121，与本轮无关）外通过；`internal/handlers`、`internal/cloud` 通过；`go vet ./internal/services/...` 通过。
- 后续：既有任务需把文件恢复到记录的 `local_path`（原名，无后缀）再导入，或把 `local_path` 更新为实际文件名；部署新版本后无后缀文件无需再手工补后缀。

## 2026-11-09 分组及合集弹窗：实现与验证完成
- 实现：新建和编辑分组统一完整弹窗，使用独立表单副本；合集使用叠加弹窗，创建后回填外层表单；保留组配置锁定、重名检查及失败重试。
- 验证：组件与工作台定向 15 个测试通过，管理端构建通过（既有大包体警告）；浏览器隔离模拟接口核验完整字段、新建视频合集回填、分组保存、右键编辑和取消不保存，无控制台错误。未执行真实入库链路。
- 范围：仅 ArchiveImportWorkspace.vue、CONTEXT.md、plan.md；既有 docs/examples/ 保留。

## 2026-11-09 分组及合集弹窗：实施计划
- 范围：新建和编辑分组共用完整弹窗，提供名称、标题规则、标题、说明、标签、视频类型及两类合集；新建合集改为独立弹窗，创建后回填分组表单。
- 方案：分组弹窗使用独立表单副本，确认后应用并保存，取消不写入草稿；合集独立正式创建，关闭时保留外层表单，沿用处理中锁定与自动保存。
- 影响文件：ArchiveImportWorkspace.vue、CONTEXT.md、plan.md。
- 验证：管理端组件与工作台定向测试、构建、差异及编码检查；既有 docs/examples/ 不纳入。

## 2026-11-09 分组空字段编辑修复：完成验证
- 验证：组件与工作台规则 15 个测试通过，npm run build 通过（既有大包体警告），差异和中文编码检查通过。
- 提交范围：ArchiveWorkspaceConfig.vue、ArchiveWorkspaceConfig.spec.js、CONTEXT.md、plan.md；不纳入既有 docs/examples/。

## 2026-11-09 分组空字段编辑修复：实现与定向验证
- 进度：独立分组的空字段直接展示控件，保留文件逐字段继承和显式清空规则；补充真实组件渲染回归用例。
- 验证：修复前空字段用例复现失败，修复后组件与工作台规则共 15 个测试通过；管理端构建待结束。
- 范围：仅配置组件、组件测试、CONTEXT.md、plan.md，既有 docs/examples/ 保留。

## 2026-11-09 分组空字段编辑修复：计划
- 原因：独立分组复用文件继承提示，接口省略空字段时隐藏标签和合集选择器，且分组没有覆盖开关。
- 方案：分组始终展示字段控件，文件与批量属性继续保留按字段继承。
- 影响文件：ArchiveWorkspaceConfig.vue、组件回归测试、CONTEXT.md、plan.md。
- 验证：先用接口省略空字段的组件渲染用例复现，再运行组件测试及管理端构建；既有 docs/examples/ 不纳入。

## 2026-11-09 桌面分组：实施完成与验证
- 进度：实现平级文件夹网格、按需配置、单组换组、已入库补关系、事务追加合集配对、旧草稿转换与批次删除边界；独立评审三项问题已修复复核。
- 验证：前端 57 文件 821 测试及构建通过；工作台规则与本机 PostgreSQL 隔离集成带 race 通过；go vet ./...、差异与中文编码检查通过；浏览器模拟 API 验证新建/打开/编辑/右键/删除及 390px 视口。
- 限制：全量 Go 测试仅 TV APK 元数据两个架构用例失败（预期版本 121，实际 148）；services 排除此测试后通过。未安装 golangci-lint，未执行；未运行真实上传及 Redis/worker 部署验收。
- 提交范围：仅管理端工作台与配置/helper/测试、后端工作台规则与补关系及测试、需求文档、CONTEXT.md、plan.md；无手机/TV 变更，既有 docs/examples/ 保留。

## 2026-11-09 桌面分组：实施计划
- 范围：按已确认验收清单实施平级文件夹分组、独立配置、单组移动、分组合集目标、已入库关系追加、旧草稿扁平转换和批次级联清理。
- 方案：草稿增加布局版本及上传模板；在批次锁下且无活动任务时固化旧有效值；任务快照携带组标识，沿用持久队列，成功媒体补关系时不复制源文件或改元数据；自动合集配对采用追加语义。
- 影响文件：工作台 Vue/配置组件/helper、archive_workspace 服务与规则/测试、媒体关系仓储、需求验收文档与 CONTEXT.md；不修改手机和 TV。
- 验证：先更新业务规则与导航测试观察红灯，再实现；执行 Go 定向与数据库集成测试、管理端定向测试和构建、Go vet、差异及中文编码检查。既有 docs/examples/ 不纳入。

## 2026-11-09 11:15 +0800 分组桌面化：需求收口
- 进度：用户确认末轮规则，补充分组随压缩包批次删除；形成最终需求与验收清单，记录单组移动、旧批次转换和正式数据独立生命周期。代码核对批次删除已有事务锁、活动任务保护及草稿级联。
- 影响文件：需求访谈文档、ADR 0033、CONTEXT.md、plan.md；本轮仅文档，未实施业务代码。
- 验证：文档严格 UTF-8、替换字符与 git diff --check；保留既有 docs/examples/。

## 2026-11-09 11:10 +0800 分组桌面化：第二轮修正
- 进度：用户取消多分组归属，采用其余建议；同步术语、需求与 ADR，取消多组元数据冲突分支，剩余兼容及单组边界待确认；未修改业务代码。
- 影响文件：需求访谈文档、ADR 0033、CONTEXT.md、plan.md。
- 验证：文档 UTF-8、替换字符及差异检查；仅提交本轮文档，保留既有 docs/examples/。

## 2026-11-09 11:03 +0800 分组桌面化：首轮决策记录
- 进度：用户确认平级独立分组、多组引用、单媒体追加关系、合集两两关联及显式入库，补充保留统一标题和按文件名策略；记录代码差异与第二轮待决问题，未修改业务代码。
- 影响文件：需求访谈文档、ADR 0033、CONTEXT.md、plan.md。
- 验证：文档 UTF-8、替换字符与差异检查；仅提交本轮文档，保留既有 docs/examples/。

## 2026-11-09 10:49 +0800 分组桌面化：需求访谈开始
- 进度：按 grill-with-docs 开展访谈，确认用户要求的文件多分组引用、独立分组配置和桌面文件夹交互；核对旧单分组与成功冻结规则，待收口入库冲突及合集关联语义。当前仅记录需求，不实施功能。
- 影响文件：docs/design/2026-11-09-archive-group-desktop.md、CONTEXT.md、plan.md。
- 验证：文档检查待执行；保留既有 docs/examples/，不运行代码构建。

## 2026-11-09 目录导航精简：完成验证
- 进度：默认隐藏目录树，新增目录开关并同步当前目录高亮；完整路径面包屑支持返回任意上级，长路径可横向滚动。根节点改称根目录；界面显隐不写入草稿。
- 验证：路径规则测试先确认新增用例失败，实施后 archiveWorkspace.helpers.spec.js 全部 9 项通过；npm run build 通过（存在产物体积提示）；git diff --check 通过。未进行浏览器人工验收。
- 提交范围：工作台 Vue、导航 helper 及测试、CONTEXT.md、plan.md；既有未跟踪 docs/examples/ 不纳入。

## 2026-11-09 目录导航精简：实施计划
- 进度：压缩包详情默认收起目录树，提供目录开关和完整路径面包屑，目录树根节点改为根目录。
- 影响文件：工作台 Vue、导航 helper 与定向测试、CONTEXT.md、plan.md；保留既有 docs/examples/。
- 验证：待执行路径导航单测、管理端构建及差异检查。

## 2026-11-05 16:45 +0800 修复：115 云下载反复新开标签页
- 现象：部署机 115Browser 持续累积新的 115.com 标签页，未能复用浏览器常开且不可关闭的 115 标签页。
- 根因：`isPanPage` 只认字面量 `mode=wangpan`，而 115 经常把网盘页跳到 `?goto=<urlencoded pan url>`（`mode%3Dwangpan`）；匹配失败后每次 `EnsureSession` 都 `OpenTab` 新开一个网盘页。旧版登录取码还会新开 `/login`。
- 修复：`isPanPage` 解析 `goto` 内层 URL，并兼容 `ct=file`/`ct=lixian` 与 `/storage` 路径；`ensurePanTarget` 优先复用任意 `115.com` 页面并用 `Page.navigate` 导航到网盘页，只有完全没有 115 页面时才新开；`LoginQR` 在复用页找不到二维码时导航同一 tab 回首页，不再新开。新增 `Session.Navigate` 与 `isPanPage`/`is115Page` 单测。
- 验证：本地 115Browser（9333）实测 `EnsureSession` 前后 tab 数不变（2→2），首页 tab 被导航到网盘页（`?goto=...mode%3Dwangpan`）；`go build ./...`、cloud/services 定向测试通过。
- 影响文件：`internal/cloud/lifecycle.go`、`internal/cloud/browser.go`、`internal/cloud/lifecycle_test.go`、`internal/services/cloud_download_service.go`、`CONTEXT.md`、`plan.md`。

## 2026-11-05 14:35 +0800 PC 后台样式改版交接：文档完成
- 进度：完成 GitHub 参考、源码基线、视觉规范、导航与页面建议、三阶段实施顺序和验收清单；明确推荐范围与可选功能增强，供其他 agent 实施。
- 验证：文档及 plan 的严格 UTF-8、替换字符检查、文档表格列数与 `git diff --check` 通过；纯文档未运行前端构建，未修改功能代码、版本或 CONTEXT。
- 提交范围：仅 `docs/design/2026-11-05-admin-web-style-redesign.md` 和本次 `plan.md` 新增记录；既有未跟踪 `docs/examples/` 不纳入。

## 2026-11-05 14:32 +0800 PC 后台样式改版交接：文档计划
- 进度：将本轮 GitHub 后台参考分析整理为中文设计与实施交接文档，明确源码基线、建议范围、分阶段任务和验收标准；本轮仅生成文档，不实施业务代码。
- 影响文件：`docs/design/2026-11-05-admin-web-style-redesign.md`、`plan.md`；保留既有未跟踪 `docs/examples/`。
- 验证：待执行文档 UTF-8、替换字符与差异空白检查；纯文档无需前端构建或 App 版本递增。

## 2026-11-05 10:25 +0800 修复：115 云下载落盘文件匹配
- 现象：部署机 6 个 `failed` 云下载任务全部报“等待文件落盘失败: timed out waiting for ...”，但文件已完整躺在 `DOWNLOAD_DIR`。
- 根因：115Browser 自带下载器把文件写成 `<name>.115chrome_<task>_<seq>`，且 115 会把文件名非法字符（如 `?`）改写成 `_`；`findDownloadedFile` 只认精确名和 `name (n).ext`，这两类文件都被忽略，5 小时超时后判失败。
- 修复：匹配时剥离 `.115chrome_N_M` 后缀并做非法字符归一化（`?`→`_`/去除）；文件大小与 mtime 稳定后把带后缀文件重命名回干净名，避免 `local_path` 扩展名错误导致压缩包识别失败；新增 `.cfg` 边车过滤与 5 项单测。
- 影响文件：`internal/services/cloud_download_service.go`、`internal/services/cloud_download_service_test.go`、`CONTEXT.md`、`plan.md`。
- 验证：`go build ./...`；services 定向匹配/登录测试 11 项通过。
- 后续：部署后需在管理端对 6 个 `failed` 任务逐个“重试”，重试会直接复用已落盘文件并重命名归档。

## 2026-10-28 115 会话失效提示：最终收尾
- 验证补充：services 云下载定向测试及 `go build ./...` 均已完成通过；前端 44 项定向测试、生产构建、后端 cloud race 与接口/队列测试、现场过期会话只读验证均通过。全 services 包既有 TV APK 版本夹具断言失败已记录，不属于本次变更。
- 复查：确认探针异常通过 session_error 展示、不会触发扫码；未登录时不因缺少原生桥掩盖扫码入口；页面不会并发探测，卸载后不会恢复计时器或弹窗。UTF-8 与差异检查通过。
- 提交范围：仅本次 9 个实现/测试/文档文件，保留既有未跟踪 docs/examples；本次未部署，未自动重试或清理任务。

## 2026-10-28 115 会话失效检测与自动扫码提示：实现与验证
- 实施：登录探针使用真实服务端会话验证，状态接口增加 session_error 并禁止缓存；列表每 10 秒单独检查会话，确认未登录自动弹码，登录恢复关闭并清码，手动关闭本轮不重复提示；卸载停止计时器、忽略迟到响应。
- 定向验证：后端 cloud 包与 race、handlers/queue 包、services 云下载相关测试通过；前端 4 个测试文件共 44 项通过，npm run build 通过（保留既有大包提示）。Go 全 services 包只有既有 TestParseTVAPKMetadataParsesReleaseAPK 夹具版本 148/预期 121 不符，未修改无关测试。
- 现场验证：通过临时 SSH 转发在部署机原有网盘页只读执行实际新探针，结果 hasStaleUserID=true、loggedIn=false、error 为空；转发已停止。未扫码、未重试下载或删除、未部署；扫码成功后的交互以受控回归覆盖，未冒称现场验证。
- 收尾：同步 CONTEXT 长期会话与扫码契约；UTF-8 与差异空白检查通过。Go 全项目构建进行中，完成后仅提交本次 9 个文件，保留用户既有未跟踪 docs/examples。

## 2026-10-28 115 会话失效检测与自动扫码提示：实施计划
- 现场证据：部署机网页仍保留 USER_ID，但只读请求 `https://my.115.com/?ct=ajax&ac=nav` 返回 `state=false`、`请先登录,后操作！`；与回收站 990001 登录超时一致。
- 方案：登录探针增加带凭证、禁用缓存且有超时的服务端会话验证；网络/响应异常单独提示，不误判为需扫码。列表页独立轮询会话，首次确认未登录自动弹码；关闭后本轮不重复弹出，登录恢复关闭弹窗并允许下次失效提示；卸载清理计时器和异步结果。
- 验证：后端实际探针表达式与 CDP 回归、前端运行行为回归、相关 Go 测试与 Vue 构建；同步 CONTEXT 并提交。本次不部署、不自动重试下载或清理。

## 2026-10-28 09:10 +0800 实施完成：TV 设置页底部留白与焦点高亮
- 进度：设置页全部操作项统一 2dp 白色描边与中性提亮，保留既有缩放和已选时间金底；新增滚动视口外 32dp 固定安全区，局部焦点滚动额外预留上下 8dp，保留内容末尾 56dp。TV 版本更新为 0.1.149（149），同步 CONTEXT 局部例外与需求文档。
- 验证：131 个测试类、651 项单测通过；assembleDebug 与 assembleDebugAndroidTest 通过。API 35 ARM64 只读模拟器以 1920×1080 / 320dpi 视口运行新增设备测试通过，覆盖逐项遥控下移完整可见、末行至少 32dp 留白、10 分钟已选与 15 分钟聚焦区分及实际白边像素，截图人工检查通过。
- 评估：局部修饰器只观察并复用既有焦点/缩放节点，禁用值沿用原有 selectable/toggleable，确认回调及其它页面共享焦点规则不受影响。为设备测试将设置面板改为 internal，并同步三份既有源码检查的截取标记，修复首轮检查越界误报。
- 边界：仅本次只读模拟器安装调试包；手机镜像模拟 TV 视口，无实体电视或真实服务器验收。保留用户既有未跟踪 docs/examples；最终差异、UTF-8/乱码检查后仅提交本任务文件，并关闭本次模拟器。

## 2026-10-28 09:08 +0800 实施计划：TV 设置页间距与焦点可见性
- 授权：用户回复“都按推荐来”，确认 Q1～Q3 全部推荐，开始实施。
- 方案：设置页滚动视口外增加 32dp 固定底部安全区，保留滚动内容末尾留白并预留缩放空间；设置页局部焦点修饰器复用既有缩放，增加 2dp 浅色边框及适度提亮，统一账户操作、播放步长、连播、屏保开关与时间选项。选中金底、确认才修改、禁用不可聚焦语义继续保留。
- 验证：执行 TV 单测与 Debug 构建，按设备环境验证遥控逐项移动、选中/焦点区分及底部几何；同步 TV patch 版本和 CONTEXT 长期约定，最终检查并提交本任务变更。保留既有未跟踪 `docs/examples/`。

## 2026-10-28 09:02 +0800 需求访谈：TV 设置页间距与焦点可见性
- 进度：用户指定 grill-with-docs；核实设置页已有滚动内容底部 56dp 间距，时间按钮仅 1.04 倍焦点缩放。实际底部贴边原因尚待布局/设备验证，不能仅凭源码间距断言已修复。
- 待决：Q1 设置页全部操作项或仅时间按钮；Q2 浅色边框加提亮或仅边框，并区分聚焦与已选值；Q3 始终可见底部安全区或仅末尾滚动留白。推荐值均待用户确认，未修改功能代码、未递增版本。
- 影响文件：`docs/design/2026-10-28-tv-settings-focus-spacing.md`、`plan.md`；已有领域术语可复用，无新术语或难以逆转的架构决策，暂不新增 CONTEXT 条目或 ADR。保留既有未跟踪 `docs/examples/`。
- 验证：待文档差异、严格 UTF-8 与乱码检查；纯访谈文档不构建 App。

## 2026-10-27 17:58 +0800 实施完成：TV 前台图库屏保
- 进度：默认开启、闲置 10 分钟、单图 5 秒，三项设备级设置与全图库随机轮播完成；暂停/结束/失败计时、播放/准备/缓冲阻止、完整输入唤醒、账号服务器隔离、下一张预加载及有界失败恢复均落地。同步 TV 版本 0.1.148（148），更新需求状态、验收证据与 CONTEXT 长期契约及旧亮屏规则。
- 评审：独立只读复查确认前后台/播放瞬时往返代次、令牌刷新稳定身份和媒体源、跨闲置边界触摸取消、远程实际播放阻止与关闭时间项禁用等修复无剩余阻塞问题，新增回归已包含在最终测试中。
- 验证：TV 131 个测试类 651 项单测全部通过，assembleDebug 与 assembleDebugAndroidTest 通过；API 35 ARM64 模拟器 3 项 instrumentation 通过，验证完整唤醒与焦点/无穿透、多持有者亮屏与稳定 Factory 续期鉴权。仅本次隔离模拟器装包，生成 ARM64/ARMv7 Debug APK。
- 模拟器：本机模拟 API 与合成图片/视频验证设置持久化、关闭置灰及亮屏释放、实际 1 分钟触发/5 秒轮播、横竖图片完整显示及黑底、全屏隐藏系统栏、普通键回原页；投放真实解码连续播放超过 1 分钟无屏保，暂停后进入，首次确认键唤醒原视频画面/进度完全一致且仍暂停，屏保中远程切下一条退出并播放新视频。首次手机系统全屏提示已在测试设备确认；无实体电视安装或待机兼容性验收。
- 后端：Go build/vet、屏保 handler/repository 定向 race 通过；隔离 PostgreSQL 18.4 临时表验证过滤、未归合集、游标与删除后续读、空库通过。Go 全量仅既有 TestParseTVAPKMetadataParsesReleaseAPK 的夹具 144/断言 121 不一致失败，排除该项后全量通过；golangci-lint 未安装。不读业务数据库，不部署，不改手机端。
- 提交：仅本任务 37 个代码/测试/文档文件，保留用户既有未跟踪 docs/examples；差异空白与严格 UTF-8/替换字符检查通过。完成后提交，并停止本次创建的模拟服务、模拟器和隔离 PostgreSQL。

## 2026-10-27 17:44 +0800 实施进展：屏保主链路与评审修复
- 进度：已完成普通登录全图库游标接口、设备级三项设置、可取消闲置/轮播会话、成功加载计时与下一张预加载、黑底完整显示和输入唤醒；四类播放状态接入。亮屏按持有者合并；独立只读评审发现的令牌刷新误清会话、触摸抬起穿透和瞬时前后台/播放状态往返丢失均已修复并加回归。
- 兼容：正常令牌刷新以稳定账号身份维持屏保，三类媒体组件复用播放器和 HTTP Factory 仅更新鉴权头；取消取图过程中的令牌刷新不再误清登录。屏保主动隐藏系统栏并按进入前状态恢复，原页面/焦点和暂停会话保留。
- 验证：TV 首轮全量 644 项与 Debug 构建通过，新增边界与仓库读取测试正在最终复验；真实 PostgreSQL 18.4 隔离实例验证候选过滤、未归合集、游标删除后续读与空库通过，接口定向 race 通过，Go build/vet 通过。Go 全量仅既有 APK 夹具 144/121 断言失败，跳过该单项全量通过；未连接业务库。
- 模拟器：仅在本次启动的隔离 ARM64 模拟器安装测试 APK、使用本机模拟 API 与合成图片；已看到设置三项、1 分钟触发与 5 秒横竖图轮播。继续设备输入/亮屏 instrumentation 与设置/前后台验证，不部署或安装真实电视。

## 2026-10-27 17:21 +0800 实施计划：TV 全图库闲置屏保
- 授权与范围：用户已确认完整需求并要求开始实现；按已确认的 Q1～Q14 与 A01～A16 执行。仅修改 Go 后端、TV 独立工程和相关文档，不部署、不改手机端，保留既有未跟踪 `docs/examples/`。
- 方案：新增需普通登录的 TV 全图库候选游标接口，只返回启用且就绪图片身份与查看地址，不按合集限制；TV 分页取完整候选后随机去重。沿用 DataStore 添加设备级屏保三项设置；独立可测试的协程会话处理闲置、取消、轮播、预加载和有界失败恢复。
- 接入：Activity 记录用户操作并吞掉完整唤醒按键/触摸；根层按登录会话与前后台管理屏保，使用非导航覆盖保留焦点和暂停播放器；四类本地/远程播放器上报播放、准备和缓冲状态。共享亮屏效果改为按持有者合并，避免播放器与屏保互相清除亮屏。
- 顺序：先补接口与设置持久化及核心状态测试，再实现轮播与覆盖 UI、播放和输入接入，最后验证、独立评审、修复复验、TV 版本递增与文档收尾并提交。
- 验证：Go 接口与候选边界定向测试及 race、build/vet；TV 设置与虚拟时间状态/轮播/取消/输入测试、现有单测及 assembleDebug；按可用环境补数据库/设备检查并如实记录未实测边界。当前方案已记录，尚未完成实现。

## 2026-10-27 17:01 +0800 访谈收口文档验证
- 进度：两轮已确认决策、完整需求、实施范围及验收条件已整理，等待最终整体理解确认，未开始实现或运行功能验收。
- 验证：三份文档严格 UTF-8、替换字符、`git diff --check` 通过；Q1～Q14 与 A01～A16 连续唯一，全部产品问题已决及整体理解待确认边界检查、设置表三列结构检查通过。仅精确暂存提交本任务三份文档，保留既有未跟踪目录。

## 2026-10-27 17:00 +0800 访谈收口：TV 屏保十四项决策与验收条件
- 进度：用户再次确认全部按推荐，Q7～Q14 正式收口，包含前台等待及轮播保持亮屏、暂停可进入但不自动续播、首次操作只唤醒、账号/服务器图片池隔离和 GIF 静态展示。整理完整设置表、边界推演、五项实施工作包与 A01～A16 验收条件；产品分支全部已决，仅待用户确认整体理解后实施，当前无功能代码变更。
- 影响文件：本任务需求文档、CONTEXT 与 plan；既有旧亮屏约定明确标为实施前基线，在实施时同步更新，不把目标行为宣称为现有能力。既有未跟踪 `docs/examples/` 保留。
- 验证：待执行文档差异、严格 UTF-8、Q1～Q14 与 A01～A16 连续唯一性、确认边界及 Markdown 表格检查；纯文档不构建 App、不递增版本。

## 2026-10-27 16:55 +0800 访谈第二轮文档验证
- 进度：首轮已确认与第二轮待决已明确分开，待用户回答 Q7～Q14，未进入功能实现。
- 验证：三份文档严格 UTF-8、替换字符及 `git diff --check` 通过；Q1～Q14 连续唯一，Q1～Q6 已确认、Q7～Q14 待决检查通过。仅提交本任务三份文档，不运行 App 构建。

## 2026-10-27 16:54 +0800 访谈第二轮：确认首轮与运行边界
- 进度：用户确认 Q1～Q6 全部按推荐，固化 App 前台屏保、全图库、随机无重复、完整显示与两组时间档位。第二轮 Q7～Q14 继续确认播放/暂停、前后台/账号、退出/投放、系统熄屏、失败/缓存、设置持久化、图库更新与 GIF 静态展示；全部新建议保持待决，不修改业务代码。
- 事实：GIF 为正式图库允许格式但 TV 未注册动图解码器；既有图片查看路由可在无登录中间件时访问，因此图片池生命周期不能以 URL 是否可访问代替登录状态。
- 影响文件：本任务需求文档、CONTEXT 与 plan；保留既有未跟踪 `docs/examples/`。
- 验证：待执行文档差异、严格 UTF-8、已确认与待决边界检查；纯文档无需 App 构建或版本递增。

## 2026-10-27 16:49 +0800 访谈首轮核实与文档检查
- 进度：只读核实普通客户端仅有图片合集与图片查看接口，全图库含未归合集图片需要补充普通客户端候选接口；设置已有 DataStore 通道，播放器常亮与远程投放边界留待范围确定后确认。全部首轮建议保持待决，未实现功能。
- 影响文件：本任务需求文档、CONTEXT 与 plan；保留既有未跟踪 `docs/examples/`。
- 验证：文档差异检查与三个文件严格 UTF-8、替换字符检查通过；纯文档不运行 App 构建、不递增版本。仅精确暂存并提交本任务三份文档。

## 2026-10-27 16:47 +0800 访谈补充：可配置的闲置等待时间
- 进度：用户明确新增“无操作多久后进入屏保”设置，默认 10 分钟；将其与默认 5 秒的单图停留时间区分。作用范围和播放状态边界仍待确认。
- 影响文件：本任务需求文档、CONTEXT 与 plan；无业务代码变更。
- 验证：与首轮访谈文档一并检查差异、严格 UTF-8 与建议/确认边界。

## 2026-10-27 16:46 +0800 需求访谈：TV 待机屏保首轮
- 进度：使用用户指定的 grill-with-docs、grilling 与 domain-modeling；记录默认开启、图库自动取图、单图默认 5 秒及设置开关和停留时间的明确要求。核实现有系统屏保约定和 TV 历史图库源码边界，第一轮确认作用范围、图库来源、顺序、显示和时间档位；建议均未视为已确认，不修改业务代码。
- 影响文件：`docs/design/2026-10-27-tv-idle-screensaver.md`、`CONTEXT.md`、`plan.md`。既有未跟踪 `docs/examples/` 不纳入。
- 验证：待执行文档差异与严格 UTF-8 检查；纯文档无需 App 构建或版本递增。

## 2026-10-27 09:17 +0800 实施完成：115 压缩包入口直达全屏工作台
- 进度：全屏初始配置、内联新建两类合集、任务创建等待与刷新恢复、失败重新填写、已创建批次直达、列表活动继续入口已完成；只读状态接口按任务定位，不依赖源文件或列表分页。独立评审两项竞态已修复复验，补异步失败后取消返回修复。
- 验证：管理端55个文件804项全套及build通过；Go相关云导入定向race、handler/service全包测试（仅跳过已知APK夹具版本不一致测试）及build/vet通过。浏览器模拟API验证列表→全屏无表单弹窗、主分组payload/内联合集、合集创建期间禁止提交、活动任务重新进入不增加POST、批次自动直达、缺批次停止等待、异步失败恢复及取消返回、390px无横向溢出、原视频弹窗打开关闭兼容。
- 验证边界：浏览器使用真实组件和模拟API，未连接真实115下载/Redis/worker端到端；无迁移，无App或版本变更，不部署。golangci-lint本机未安装，执行仓库已有build/vet/race检查。既有docs/examples未跟踪目录保留不纳入。
- 提交范围：仅本任务管理端页面/表单容器/云列表/路由/API/helpers及测试、Go导入查询/接口及测试、CONTEXT和plan；执行差异、UTF-8检查后精确暂存并提交。

## 2026-10-27 09:13 +0800 实施进展：115 全屏入口与恢复查询落地
- 进度：新增全屏配置/等待路由及只读导入任务查询，复用主分组表单和内联合集创建；云列表压缩包入口、活动任务继续入口、已导入结果均可准确定位批次。独立评审修复内联合集创建与导入提交互斥、缺失批次终态停止等待，补源移除后恢复和路径安全回归。
- 验证：定向 Go handler/service race、112 项入口/样式测试及68项新增关联定向测试通过；管理端初轮全套804项与构建、Go build/vet通过。浏览器模拟已验证列表→全屏、无表单弹窗、合集内联创建、主分组提交 payload、异步等待；继续验证恢复/错误与视频兼容。
- 影响文件：管理端全屏页面、表单容器、云列表/路由/API/helpers及测试；Go查询接口/服务及测试；plan。无迁移、不改115平台协议、不部署。

## 2026-10-27 09:08 +0800 实施计划：115 压缩包入口衔接全屏工作台
- 进度：用户授权补齐 115 云下载压缩包导入。新增按云任务 ID 定位的全屏配置/等待页，复用现有表单并以内联方式新建合集；后台批次创建后直达全屏工作台，已导入入口按 archive_batch_id 精确跳转。增加只读任务导入状态接口以支持刷新恢复，避免依赖列表分页或已移除的下载源。
- 边界：仅管理端及 Go 云导入查询接口，不改下载、115 开放平台协议、物理文件、媒体入库规则和 App，不部署；保留既有 docs/examples 未跟踪目录。
- 验证：先补定向接口/服务和路径/恢复规则回归，再跑相关 Go race/build/vet、管理端测试/build、浏览器模拟异步状态与窄屏、独立代码评审；最终更新 CONTEXT 和提交。

## 2026-10-26 15:06 +0800 实施收尾：全屏入库工作台验证完成
- 进度：管理端、后端、0047 兼容迁移与后台作业已完成。独立评审后修复自动保存/补建/提交/重载竞态、活动目录改名、右键选择、入队失败和源成功后的恢复、重解压清理失败与前端旧草稿残留；记录实现契约与实际验收边界。用户实际上传验收尚待进行，不标记任务 DONE。
- 验证：Go build/vet 与全套通过（仅跳过既有 APK 版本夹具不一致的 TestParseTVAPKMetadataParsesReleaseAPK）；工作台 handler/service 定向 race 通过；本机 PostgreSQL 18.4 隔离库全迁移及 0047 重复执行/down/up、真实 service/repository 生命周期与 race 通过。Docker 不可用，采用临时本机原生 PostgreSQL，不连接业务数据库。队列故障用替身验证，未进行真实 Redis/worker 全链路。
- 管理端：53 个文件 792 项测试及 build 通过；浏览器模拟 API 验证递归混合拖拽/批量属性/新建合集/冲突保留/重载失败/补建和提交串行化/任务锁定/重解压失败恢复；390px 单栏无横向溢出。独立只读代码评审问题已修复复验。
- 影响与提交：仅本任务 Go、Vue、0047 迁移、测试、需求/ADR、CONTEXT 与 plan；既有未跟踪 docs/examples 保留不暂存。手机/TV 未变更，不需要 App 版本递增；未部署。最后执行精确暂存、差异/UTF-8 检查并提交。

## 2026-10-26 14:53 +0800 实施进展：工作台、快照队列与兼容保护
- 进度：已完成全屏双栏、虚拟目录右键/多选/拖拽、分组继承和批量属性；新增乐观版本草稿、持久逐文件作业、后台恢复与旧接口保护。独立评审后修复重复媒体源路径保留、图片合集完整追加、旧批次标题/路径兼容、队列唤醒恢复和前端补建/提交/重载竞态。
- 影响文件：本任务 Go 服务/handler/queue/repository、0047 迁移、Vue 工作台及入口、规则测试；未触碰既有 docs/examples。
- 验证：Go build/vet、Go 全套（排除既有 APK 元数据夹具版本不匹配）、定向 race、管理端定向 245 项与 build 已通过；正在补本机 PostgreSQL 迁移/作业集成验证及最终管理端全套，浏览器初步全屏/自动保存已验证。

## 2026-10-26 14:05 +0800 实施计划：压缩包全屏工作台与可恢复入库
- 进度：用户已确认整体理解并授权实现。采用独立工作台草稿表保存虚拟目录、分组树和逐字段覆盖，通过版本号实现乐观锁；现有文件物理路径不变。新批次按目录初始化继承树，旧批次保留原配置。显式提交以事务保存逐文件有效配置快照，asynq 唤醒后台任务并由数据库持久化状态与恢复；关闭或刷新页面不取消。前端新增独立全屏路由，替换批次抽屉入口，提供页面内属性编辑、右键、多选、递归拖拽与提交预览。
- 顺序：先实现并验证领域规则与前向兼容迁移，再接入草稿和后台接口，最后实现界面、兼容入口与关系追加，进行独立评审并修复复验。
- 影响文件：新增工作台服务/规则测试、handlers、queue、migration；更新现有 archive 服务保护、媒体关联追加、main；新增 Vue 工作台及 helper/tests，更新 router/API/列表入口，最后更新需求状态与 CONTEXT。
- 验证：领域单测、服务与 handler 定向测试及 race，Go build/vet 与按风险扩展测试，管理端 Vitest/build，迁移本地可用环境验证及差异/编码检查；不修改既有 `docs/examples/`，不改手机与 TV、不部署。

## 2026-10-26 13:59 +0800 访谈收口记录：完整需求与二十五项验收清单
- 进度：Q1～Q28 产品决策均已逐项确认，已汇总最终需求概览、关系图、媒体映射、交付范围、实施工作包和 A01～A25 验收清单；更新领域词条与 ADR，明确主分组根节点、独立未分组区、后台快照及页面内编辑。需求访谈产物完成，等待用户最终共同理解确认后进入技术方案与实现，当前功能未实现。
- 影响文件：仅四份本任务文档；既有未跟踪 `docs/examples/` 保留，不纳入提交。
- 验证：`git diff --check`、四份文档严格 UTF-8 与替换字符检查、Q1～Q28 编号覆盖及 A01～A25 连续唯一性检查通过；纯文档未运行构建或业务测试，验收清单尚未执行。

## 2026-10-26 13:57 +0800 访谈收口计划：汇总二十八项决策与验收场景
- 进度：用户确认 Q24～Q28 全部按推荐；更新主分组结构、缺省配置、未选合集提示、后台入库快照和页面内编辑规则，整理完整需求、媒体关系映射与可执行验收清单。全部产品问题已逐项确认，最终共同理解与实施授权待汇总后确认，当前不修改业务代码。
- 影响文件：`docs/design/2026-10-26-archive-import-workspace.md`、`docs/adr/0032-archive-import-virtual-workspace.md`、`CONTEXT.md`、`plan.md`；仅文档。
- 验证：待执行决策编号完整性、文档差异、UTF-8 和替换字符检查；既有 `docs/examples/` 不纳入。

## 2026-10-26 13:44 +0800 访谈第四轮记录：确认主分组术语与成功成员保护
- 进度：已写入主分组等同上传配置、成功成员不可换组或排除、含成功成员分组树不可删除，以及新入库仅通过图片合集关联的确认结果；第四轮建议明确标记为待确认，未将术语澄清扩大为根节点和成员规则已获确认。仅修改文档，未进入功能实现。
- 影响文件：仅四份本任务文档；既有未跟踪 `docs/examples/` 保留。
- 验证：`git diff --check`、四份文档严格 UTF-8 与替换字符检查通过；纯文档未运行构建或业务测试。

## 2026-10-26 13:43 +0800 访谈第四轮计划：主分组定义与最终执行边界
- 进度：用户明确主分组就是上传时填写的内容，并确认 Q22 成功文件归属冻结、含成功成员的分组及祖先禁止删除，Q23 新流程仅通过图片合集关联并保留历史直接图片关系。记录已确认定义，继续确认主分组结构、根目录与未分组回退、缺省配置及执行和编辑界面边界。
- 影响文件：`docs/design/2026-10-26-archive-import-workspace.md`、`docs/adr/0032-archive-import-virtual-workspace.md`、`CONTEXT.md`、`plan.md`；仅文档。
- 验证：待执行文档差异、UTF-8 和替换字符检查；既有 `docs/examples/` 不纳入。

## 2026-10-26 11:51 +0800 访谈第三轮记录：第二轮十一项决策已固化
- 进度：已记录 Q10～Q20 确认结果，补充目录建组、集合覆盖、虚拟文件名标题、成功冻结、重复媒体复用、现场新建合集与草稿冲突术语，更新 ADR 中草稿与正式媒体边界。下一轮只确认主分组、含成功成员操作和直接图片关联；依赖主分组的细节留到定义明确后再定，尚未进入实现。
- 影响文件：仅四份本任务文档；既有未跟踪 `docs/examples/` 不纳入提交。
- 验证：`git diff --check`、四份文档严格 UTF-8 与替换字符检查通过；纯文档未执行构建或业务测试。

## 2026-10-26 11:49 +0800 访谈第三轮计划：固化第二轮规则并收口主分组
- 进度：用户确认第二轮 Q10～Q20 全部按推荐，记录目录建组与递归操作、删组与继承、标题、新建合集、执行冻结与重试、重复媒体追加关联、保存冲突、旧批次和 App 展示范围。继续确认主分组定义、包含已入库成员的操作边界及直接视频图片关联；依赖主分组的根目录与顶层默认值暂不预设。
- 影响文件：`docs/design/2026-10-26-archive-import-workspace.md`、`docs/adr/0032-archive-import-virtual-workspace.md`、`CONTEXT.md`、`plan.md`；仅文档。
- 验证：待执行差异、UTF-8 和替换字符检查；既有 `docs/examples/` 不纳入。

## 2026-10-26 11:41 +0800 访谈第二轮记录：确认领域边界并核实关联消费
- 进度：已将首轮九项决策记入需求文档与领域语言，建立 ADR 0032 说明虚拟目录、分组、物理文件和显式入库的边界；只读核实 App 仍展示单个图片合集、重复视频关联可能全量替换、重解压后端保护缺口及图片字段差异，供第二轮确认范围和行为。访谈尚未收口，业务代码未修改。
- 影响文件：仅本轮四份文档；既有未跟踪 `docs/examples/` 保留。
- 验证：`git diff --check`、四份文档严格 UTF-8 解码和替换字符检查通过；纯文档未运行构建或业务测试。

## 2026-10-26 11:38 +0800 访谈第二轮计划：记录首轮确认并展开边界
- 进度：用户以“按推荐”确认首轮九项建议；同步记录独立页面、虚拟文件操作、单组归属与混合媒体、两棵独立树、逐字段继承、合集多选、标题模式、显式入库和批次自动保存。继续梳理按目录建组、目录拖拽、排除恢复、删组、合集创建和提交恢复的具体边界，主分组仍待用户后续说明。
- 影响文件：`docs/design/2026-10-26-archive-import-workspace.md`、`docs/adr/0032-archive-import-virtual-workspace.md`、`CONTEXT.md`、`plan.md`；仅文档。
- 验证：待执行差异、UTF-8 和替换字符检查；已有 `docs/examples/` 不纳入。

## 2026-10-26 11:20 +0800 访谈首轮记录：需求边界与现状差异
- 进度：记录用户已明确要求的全屏、虚拟文件整理与入库分组术语，列出首轮九项待决问题。核实当前分组平级、按目录自动建组、混合媒体与图片合集多选存在不同路径行为不一致；尚未完成需求收口，不修改业务代码，不将建议写成已接受的决策。
- 影响文件：仅提交 `docs/design/2026-10-26-archive-import-workspace.md`、`CONTEXT.md` 和本文件的访谈记录；既有未跟踪 `docs/examples/` 保留。
- 验证：`git diff --check`、三份文档严格 UTF-8 解码与替换字符检查通过；纯文档未运行构建或业务测试。

## 2026-10-26 11:18 +0800 需求访谈：压缩包全屏入库工作台
- 进度：使用用户指定的 grill-with-docs，结合 grilling 与 domain-modeling 梳理现有流程；先记录用户明确要求的领域术语与待决问题，分轮确认关系、继承、合集和执行边界。当前处于需求访谈阶段，尚未确认实施方案。
- 影响文件：`docs/design/2026-10-26-archive-import-workspace.md`、`CONTEXT.md`、`plan.md`；业务代码暂不修改。
- 验证：待执行文档差异、UTF-8 与乱码检查；纯文档无需构建。已有未跟踪 `docs/examples/` 不纳入本任务。

## 2026-10-23 09:30 +0800 完成：压缩包解压兼容与失败恢复
- 进度：完成 RAR 头部错误回退、原生工具命令修正、解压失败清理、密码和取消边界及中文诊断；复查差异确认未改 API、数据库或 App。仅提交本任务 5 个文件，保留既有未跟踪 `docs/examples/`。
- 影响文件：`internal/services/archive_import.go`、`internal/services/archive_extract_test.go`、`docs/家用部署机.md`、`CONTEXT.md`、`plan.md`。
- 验证：14 组工具链恢复场景及头部诊断、文件名误判、取消用例通过；`go test ./internal/services -run 'Test.*Archive|TestExtract.*|TestZip.*' -race -count=1`、`go test ./internal/handlers -run 'Test.*Archive' -race -parallel 1 -count=1`、`go test ./... -skip '^TestParseTVAPKMetadataParsesReleaseAPK$' -count=1`、`go vet ./...`、`go build ./...`、`git diff --check` 及本次 5 文件严格 UTF-8 和替换字符检查均通过。原生 unrar 对普通和加密中文文本归档实测解压并逐字节比对通过。
- 验证边界：未跳过时全量测试存在既有 APK 版本断言失败（144 vs 121）；handlers 默认并行 race 存在既有 Gin.SetMode 全局变量竞争，串行复验通过；未安装 golangci-lint，仓库未提供对应配置，未执行额外 lint。未部署、未复验原始问题归档，部署后需要对失败批次手动重试，实际恢复取决于原归档完整性与兼容工具是否可用。

## 2026-10-23 09:28 +0800 实施：压缩包解压兼容与失败恢复
- 进度：新增 RAR 头部错误兼容回退，修正 unrar 参数并补齐无交互密码参数；兼容工具逐次清理半成品，最终失败保留合并诊断且删除输出；区分 7z、CRC、密码和取消，头部错误按诊断行识别而非文件名匹配。原始问题归档不在开发机，不执行现场内容操作。
- 影响文件：`internal/services/archive_import.go`、`internal/services/archive_extract_test.go`、`docs/家用部署机.md`、`CONTEXT.md`、`plan.md`。
- 验证：新用例先在旧实现失败；首轮定向测试、services 解压 race 检查、build/vet 通过；RAR 官方 7.30 beta 1 工具生成普通和加密的中文文件名文本归档，两种 unrar 命令实际解压并逐字节比对通过。全量测试仅遇既有 TV APK fixture 版本断言（144 vs 121）；扩展 handlers race 检查发现既有并行测试反复写 Gin 全局模式，准备串行复验并记录范围，避免修改无关模块。最终代码的补充密码和诊断边界测试与复验运行中。

## 2026-10-23 计划：压缩包解压兼容与失败恢复
- 进度：确认 RAR 头部错误缺少兼容回退、unrar 参数顺序错误、备用工具间半成品未隔离；计划对 RAR 的 Headers Error/Unsupported Method 尝试原生 unrar 与 unar，保留密码/CRC/取消边界，修正无交互命令参数并清理解压失败残留，收敛头部错误中文诊断。
- 影响文件：`internal/services/archive_import.go`、解压回归测试、`docs/家用部署机.md`、`CONTEXT.md`、`plan.md`。
- 验证：先补工具链模拟回归测试，之后运行定向测试（含 race）、后端测试、构建与 vet；当前开发机不存在报错归档，不能据日志断定真实文件损坏或宣称真实归档已恢复。

## 2026-10-23 00:35 +0800 修复：115 云下载扫码登录取码
- 进度：登录二维码改为复用 115Browser 默认常开的 `https://115.com/` 标签页，不再打开已返回 404 的 `/login`；从 `.qrcode-login .pic img`（`#js_login_qrcode_img`）读取 data URL，二维码过期（“二维码失效/请点击刷新”）时先点击 `.ql-refresh` 再取图；非 data URL 时按二维码元素 rect 调 `Page.captureScreenshot` 裁剪，不再用整页截图兜底。`loginTarget` 会等待并优先选择无 query 的 115 首页，只有完全不存在 115 页面时才新开标签页。
- 影响文件：`internal/services/cloud_download_service.go`、`internal/services/cloud_download_service_test.go`、`internal/cloud/browser.go`、`CONTEXT.md`、`plan.md`。
- 验证：`go build ./...`；`go test ./internal/services -skip '^TestParseTVAPKMetadataParsesReleaseAPK$'`、`go test ./internal/cloud ./internal/handlers` 通过；真实 115Browser（9333）实测：复用默认 `https://115.com/` tab，约 0.41s 返回 334×334 GIF data URL，前后目标列表一致（未新增 tab）；新增 `preferredLoginTarget`/`loginPageScore` 单测 4 项通过。历史 APK fixture 失败（version_code 144 vs 121）与本次无关。

## 2026-10-22 17:27 +0800 计划：云下载状态列统一 Tag 展示
- 进度：状态列将任务状态、需处理原因和 115 回收站状态统一以 Tag 呈现，并用间距与自动换行区分多个状态。
- 影响文件：`admin-web/src/views/CloudDownloadList.vue`、`admin-web/src/views/cloudDownloadList.spec.js`、`plan.md`。
- 验证：新增断言先失败后通过；定向 Vitest 14 项通过；`npm run build` 通过（存在既有 chunk 大小提示）；`git diff --check` 通过；本次文件未发现乱码。

## 2026-10-22 00:05 +0800 实施完成：115 云盘源文件手动移入回收站
- 进度：新增 migration `0046_cloud_download_file_deletions`（task 增加 cloud_file_id/cloud_parent_id/cloud_user_id/cloud_file_category，清理记录 task_id 唯一，状态 deleting/deleted/failed）；新增 `cloud.DeleteFile` 使用已登录 115 页面的 `POST https://webapi.115.com/rb/delete`，严格校验 state；云下载任务 ready 时保存 `delete_file_id`/`wp_path_id`/账号/文件类型；新增同步管理接口 `POST /admin/cloud-downloads/:id/cloud-file/delete`（必须 confirm=true），独立 service/记录摘要；历史任务按 info_hash 有界分页唯一匹配、文件名/大小/普通文件校验；本地源或导入终态放行、活动导入/缺失本地拒绝；目录/非普通文件拒绝；账号不一致拒绝；并发 claim 409；5 分钟 stale 可重试；终态写库用 WithoutCancel + attempt CAS；前端“更多 → 移入 115 回收站”确认框、状态标签、导入终态/超时重试、登录错误打开二维码。
- 评审采纳：只使用 delete_file_id 作 fid[0]、file_id 不当删除目标；新增 cloud_user_id/file_category 守卫；Start 在浏览器前落 failed 记录；Mark 返回 rowsAffected 并重读权威状态；115 文件不存在按幂等 deleted；发现 after-import 本地源已删后允许以导入终态放行。
- 影响文件：`migrations/0046_*`、`internal/cloud/protocol.go`、`internal/models/cloud_download*.go`、`internal/repository/cloud_download*repository.go`、`internal/services/cloud_file_deletion_service.go`、`internal/services/cloud_download_service.go`、`internal/handlers/admin_cloud_file_deletion.go`、`router.go`、`main.go`、`admin-web/src/{api/admin.js,views/CloudDownloadList.vue,views/cloudDownloadFileDeletion.helpers.js}` 及测试、`docs/adr/0031-manual-115-cloud-source-cleanup.md`、`CONTEXT.md`、`docs/家用部署机.md`。
- 验证：`go build ./...`；`go test ./... -skip '^TestParseTVAPKMetadataParsesReleaseAPK$'` 全绿（含新增 deletion service/handler/migration tests）；前端 52 文件 780 测试通过；`npm run build` 通过；受控测试任务 10 已真实调用 115 `/rb/delete` 返回 state=true 并移入回收站，本地/任务记录未改。
- 残余风险：115 删除是私有 web 接口，未覆盖全部 errno/账号切换/大量请求；历史任务无创建时 115 账号快照，保留有界懒解析的理论跨账号风险；无独立回收站只读核对，ambiguous 超时按 failed 允许手动重试；未部署、未做真实端到端 UI 点击。

## 2026-10-18 15:15 +0800 修复：压缩包批次批量操作条不显示
- 进度：`BulkActionBar` 原先放在批次详情抽屉正文末尾，长文件清单下虽为 sticky 但初始在视口外，勾选后看不到批量入口。现改为 `el-drawer` 的 `footer` 插槽，选中 ≥1 项时固定在抽屉底部立即显示；删除失效的 `.archive-drawer :deep(.bulk-action-bar)` 移动端规则，保留共享组件自身的响应式布局。更新抽屉/批量条测试断言。
- 影响文件：`admin-web/src/views/ToolboxArchiveImport.vue`、`ToolboxArchiveImport.spec.js`、`CONTEXT.md`、`plan.md`。
- 验证：`npm test -- --run` 51 文件 773 测试通过；`npm run build` 通过；待提交并推送 `deploy`（仅前端重建）。

## 2026-10-18 15:00 +0800 前端修复：压缩包导入弹窗支持新建合集
- 进度：压缩包入媒体库弹窗的“默认视频合集/默认图片合集”增加“新建视频合集/新建图片合集”按钮；复用管理端 collection/image-collection 创建 API，弹出名称+简介小对话框，创建成功后把新合集合并进候选并自动加入当前默认合集数组，随导入表单提交。视频弹窗未改。
- 影响文件：`admin-web/src/components/CloudDownloadImportDialog.vue`、`CloudDownloadImportDialog.spec.js`、`CONTEXT.md`、`plan.md`。
- 验证：`npm test -- --run` 51 文件 773 测试通过；`npm run build` 通过；`git diff --check` 干净。
- 收尾：提交并推送 `deploy`，触发前端重建（Go 不在变更桶，不重启 server/worker）。

## 2026-10-18 01:21 +0800 实施完成/评审修复：云下载任务显式导入媒体库
- 进度：后端、前端、迁移、文档已完成，独立评审的阻塞/重要问题已修复并复验。新增 `cloud:ingest`（`cloud` 队列，2h/2 retry，TaskID 含 import id + attempt）与 `cloud_download_imports`（task_id 唯一，状态 queued/hashing/copying/creating/imported/skipped_existing/failed，UUID FK）；服务端 preview/import，任务列表 import 摘要；视频 SHA-256/size 查重、hash 命中（含 pending_delete）删下载源不改已有视频、未命中复制到 `STORAGE_ROOT/videos/<videoID>/source-original`、建 videos 入现有队列、转码成功删导入源（DV `source-dv` 播放产物保留）；压缩包复制到 `archive-imports/<batchID>/original`、异步解包、工具箱处理，批次删除不触碰 DOWNLOAD_DIR；修 `RetryExtract` encoding_mode。
- 评审修复：`Process`/`MarkFailed` 校验 payload attempt，旧 asynq 重试不再覆盖新尝试；活动导入 10 分钟后 UI 允许“重新导入”，后端用同一 attempt/TaskID 幂等补投（队列丢失可自救，表单需重填）；视频 `SaveImportedFile` 成功但 `video_id` 未回写时按 metadata `source=cloud_download`+`cloud_task_id` 走 resume，不误判 skipped；压缩包重试只有 uploaded/failed 才 RetryExtract，已入队/已解包批次只关联完成；补 copy 父目录、ready 孤儿源清理、target 缺失时非 ready/processing 失败保源、sha256 持久化。
- 影响文件：`migrations/0045_cloud_download_imports.{up,down}.sql`、`internal/models/cloud_download_import.go`、`internal/repository/cloud_download_import_repository.go`、`internal/services/cloud_download_import_service.go`、`internal/queue/cloud_ingest.go`、`internal/handlers/admin_cloud_download_import.go`、`internal/handlers/router.go`、`internal/queue/tasks.go`、`internal/services/{upload,archive_import,cloud_download_service}.go`、`main.go`、`admin-web/src/{api/admin.js,views/CloudDownloadList.vue,views/cloudDownloadImport.helpers.js,components/CloudDownloadImportDialog.vue}` 及测试、`CONTEXT.md`、`docs/adr/0028`、`docs/adr/0030`、`docs/家用部署机.md`。
- 验证：`go build ./...`；`go test ./... -skip 'TestParseTVAPKMetadataParsesReleaseAPK'`（全绿；历史 APK 测试仍失败，已知）；前端 `npm test -- --run` 51 文件 772 测试通过，`npm run build` 成功；`gofmt`/`git diff --check` 干净。未跑真实 115/ffprobe 端到端，未部署。
- 残余风险：无独立 import reconciler（活动记录靠 10 分钟重新提交自救）；`SetArchiveBatch` 失败时批次已创建但未关联，重试可能产生第二个批次；弹窗未加“新建合集/图片合集”入口；本次收尾提交包含以上改动，未部署。

## 2026-10-18 00:55 +0800 计划/实施：云下载任务显式导入媒体库
- 进度：grilling 已收口，开始实现。入口只在 CloudDownloadList 的 completed 单文件；点击“入媒体库”后端探测实际文件，视频/压缩包分流；异步 `cloud:ingest` + `cloud_download_imports`（task_id 唯一，状态 queued/hashing/copying/creating/imported/skipped_existing/failed，2h/2 retry）。视频先 SHA-256 + size，hash 命中不判断类型、关联已有视频并直接删除下载原文件（含 pending_delete）；未命中复制到 `STORAGE_ROOT/videos/<videoID>/source-original`，建 videos 并入现有转码/刮削，转码成功删除导入源文件（DV 的 `source-dv` 是播放产物，保留；original_path 若已 move 成播放路径则跳过），失败保留。压缩包新增本地文件入口，复制到 `STORAGE_ROOT/archive-imports/<batchID>/original`，异步解包，工具箱继续处理，永不把 DOWNLOAD_DIR 写进批次 original_path。一次性/失败重试；不自动、不等待转码/解压；不做多文件/目录/ISO；顺手修 RetryExtract encoding_mode。
- 影响文件：迁移 0045、models/repository/services/queue/handlers/main、admin-web CloudDownloadList/两个弹窗/admin.js/tests、CONTEXT/ADR 0028/0030/部署文档。
- 验证：待后端/前端完成，执行 go build/定向测试、admin tests/build、独立评审。
- 备注：部署机尚未更新。

## 2026-10-17 23:58 +0800 评审修复：无效结果映射、确认框无效计数与并发重试
- 进度：第二轮独立评审提出两个阻塞项并已修复。无效项只按 info_hash/link 单键索引，导致前端用 hash 查不到后端 invalid 结果、不显示“无效”也不保持勾选；现 `indexCloudBatchItems` 同时登记 info_hash、原始 link 和 link 解析出的 hash。确认框缺少“无效”且无 hash 项被计为“新提交”；现 `summarizeEd2kBatchSelection` 分离无 hash 的 invalid，确认框显示无效/重复/将提交/已存在/重试，并列出被忽略的非 ED2K 行，invalid 不再计入新提交。
- 重要项：`BumpRetry` 改为 `WHERE status IN ('failed','blocked')` 并返回 RowsAffected；并发重试已被抢占时 `Submit`/`Retry` 不再二次入队。部分失败/无效的结果提示从 success 改为 warning。`CLOUD_DOWNLOAD_QUEUE` 增加 asynq 队列名字符校验。修正 handler 路由注释。补 50 条接受/503、50 条 service、状态查询失败、source 不覆盖、并发抢占、invalid 映射与确认计数测试。
- 影响文件：`internal/repository/cloud_download_repository.go`、`internal/services/cloud_download_service{,_test}.go`、`internal/handlers/admin_cloud_download{,_test}.go`、`internal/config/config{,_cloud_download_test}.go`、`admin-web/src/views/ToolboxEd2k{,.spec}.vue`、`admin-web/src/views/toolbox.helpers{,.spec}.js`、`plan.md`。
- 验证：`go build ./...`、`go vet` 目标包、`go test ./... -skip 'TestParseTVAPKMetadataParsesReleaseAPK'` 全部通过；admin-web 739 项测试与 `npm run build` 通过；`git diff --check` 通过。

## 2026-10-17 23:53 +0800 评审修复：入队失败语义与超 50 全选
- 进度：独立评审确认无阻塞，但指出两个重要项并已修复。其一，`Submit` 在 enqueue 失败时行仍为 `pending`，reconciler 会继续跑，而单条/批量却报失败；现与 `Retry` 一致，enqueue 失败调用 `s.fail` 落为 `failed` 并返回错误。其二，工具箱有效链接超过 50 时“全选→发送”必然超限；现全选只选前 50 条，达到 50 后其余行复选框禁用并提示“取消一条后可改选其他链接”。
- 影响文件：`internal/services/cloud_download_service.go`、`internal/services/cloud_download_service_test.go`、`admin-web/src/views/ToolboxEd2k.vue`、`admin-web/src/views/ToolboxEd2k.spec.js`、`plan.md`。
- 验证：service 定向测试（含新增 `TestSubmitMarksFailedWhenEnqueueFails`）通过；admin-web 737 项测试与 `npm run build` 通过。

## 2026-10-17 23:51 +0800 完成：工具箱批量 115 提交与论坛按钮样式
- 进度：批量接口、source、cloud 队列、工具箱勾选/全选/确认/逐条状态、论坛按钮样式、任务来源列、ADR/CONTEXT/部署文档均已完成。论坛右侧操作列按用户要求延期；未执行部署。
- 评审修复：独立方案子代理在实现前后审阅 WIP，指出并已修复——handler 先过滤空项导致响应不 1:1；批量忽略 `created` 导致并发创建误报 submitted；source 仓库兜底 manual 与 DB 默认不一致；队列名未 trim；关闭功能时路由 404 而非 503；invalid 项未保留勾选；输入变化后选中集残留；窄屏操作目标不足 44px。
- 影响文件：`migrations/0044_cloud_download_source.{up,down}.sql`、`internal/models/cloud_download.go`、`internal/repository/cloud_download_repository.go`、`internal/services/cloud_download_service{,_test}.go`、`internal/handlers/admin_cloud_download{,_test}.go`、`internal/handlers/router.go`、`internal/queue/{tasks,cloud_download,cloud_download_test}.go`、`internal/config/{config,config_test,config_cloud_download_test}.go`、`main.go`、`cmd/telegram-ingestor/main.go`、`admin-web/src/api/{admin,admin.spec}.js`、`admin-web/src/views/{ToolboxEd2k,ToolboxEd2k.spec,toolbox.helpers,toolbox.helpers.spec,ForumPostList,ForumPostList.spec,CloudDownloadList,cloudDownloadList.spec,precisionOpsRollout.spec}.{vue,js}`、`CONTEXT.md`、`docs/adr/0028-...md`、`docs/adr/0029-...md`、`docs/家用部署机.md`、`.env.example`、`plan.md`。
- 验证：`go build ./...`、`go vet` 目标包、`go test ./... -skip 'TestParseTVAPKMetadataParsesReleaseAPK' -count=1` 全部通过；admin-web `npm test -- --run` 737 项通过、`npm run build` 通过；`git diff --check` 与乱码扫描通过。历史失败 `TestParseTVAPKMetadataParsesReleaseAPK`（version_code 144 vs 121）未触碰。
- 备注：论坛操作列/`>2 条弹层` 留待后续；部署机尚未更新到本提交。

## 2026-10-17 23:48 +0800 实施：工具箱批量 115 提交与 cloud 队列
- 进度：已落地 migration 0044（`cloud_download_tasks.source`，默认 `forum_post`，check 三值）、任务来源读写与“来源”列、批量接口 `POST /admin/cloud-downloads/batch`（handler/service 双重 50 条上限、空项保留为 invalid、逐条结果、completed/进行中跳过、failed/blocked 重试、`created`/状态竞态分类）、独立 `cloud` 队列（权重 1，server/worker 配置一致，关闭功能时 worker 不消费）、工具箱勾选/全选/确认/逐条状态/失败保留勾选、论坛行内按钮改为普通 `plain` 按钮（不加操作列）、ADR 0029/CONTEXT/ADR 0028/部署文档/.env.example。
- 影响文件：见本轮 plan 计划条目；另新增 `internal/handlers/admin_cloud_download_test.go`、`migrations/0044_cloud_download_source.{up,down}.sql`、`docs/adr/0029-explicit-batch-cloud-download-from-ed2k-toolbox.md`。
- 验证：`go build ./...` 通过；`go vet` 目标包通过；`go test ./internal/handlers ./internal/config ./internal/queue ./internal/repository ./internal/cloud -count=1` 通过；service 定向测试（批量/Source/Process）通过；admin-web `npm test -- --run` 736 项通过，`npm run build` 通过；`git diff --check` 与乱码扫描通过。已知 `TestParseTVAPKMetadataParsesReleaseAPK` 为历史失败（version_code 144 vs 121），未在本轮触碰。
- 评审：独立子代理评审进行中；发现问题后修复并复审。

## 2026-10-17 23:34 +0800 计划：工具箱批量 115 提交与论坛按钮样式
- 进度：按 grilling 结论实施。工具箱 ED2K 生成器增加勾选/全选、单批最多 50 条、确认后显式批量提交；新增 `POST /admin/cloud-downloads/batch` 逐条返回结果；云下载任务改走独立 `cloud` 队列（权重 1），避免批量任务占满转码槽位；任务新增 `source`（`forum_post`/`toolbox`/`manual`）。论坛仍逐条，仅把行内 `el-button link` 改成普通 `size="small"` 按钮，重试保留原位；右侧操作列改造延后。新增 ADR 0029，更新 CONTEXT/部署文档。
- 影响文件：`migrations/0044_cloud_download_source.{up,down}.sql`、`internal/models/cloud_download.go`、`internal/repository/cloud_download_repository.go`、`internal/services/cloud_download_service.go`、`internal/handlers/admin_cloud_download.go`、`internal/queue/cloud_download.go`、`internal/queue/tasks.go`、`internal/config/config.go`、`main.go`、`admin-web/src/api/admin.js`、`admin-web/src/views/ToolboxEd2k.vue`、`admin-web/src/views/toolbox.helpers.js`、`admin-web/src/views/ForumPostList.vue`、`admin-web/src/views/CloudDownloadList.vue`、对应测试、`CONTEXT.md`、`docs/adr/0029-explicit-batch-cloud-download-from-ed2k-toolbox.md`、`docs/adr/0028-...md`、`docs/家用部署机.md`、`.env.example`、`plan.md`。
- 验证：待执行 `GOPROXY=off GOSUMDB=off go build ./...`、`go vet` 目标包、Go 定向测试、`admin-web npm test -- --run` 与 `npm run build`，并做 `git diff --check` 与乱码扫描。

## 2026-10-17 23:07 +0800 修复：cloud_download_tasks.post_id 改为 UUID
- 进度：部署 hook 在 `0042_cloud_download_tasks` 失败：`collected_forum_posts.id` 是 UUID，原 `post_id BIGINT` 无法建立外键（`incompatible types: bigint and uuid`）。已把 migration 0042 的 `post_id` 改为 `UUID`，`CloudDownloadTask.PostID`、service `Submit`、handler 请求体统一为 `*uuid.UUID`；新增 `TestCloudDownloadTasksMigration` 锁定列类型，新增 `TestSubmitKeepsForumPostUUID` 锁定提交链路。部署机确认未创建该表、未写入 0042/0043 版本记录，修正后可直接重放迁移。
- 影响文件：`migrations/0042_cloud_download_tasks.up.sql`、`internal/models/cloud_download.go`、`internal/services/cloud_download_service.go`、`internal/services/cloud_download_service_test.go`、`internal/handlers/admin_cloud_download.go`、`internal/repository/migrations_test.go`、`CONTEXT.md`、`plan.md`。
- 验证：`GOPROXY=off GOSUMDB=off go build ./...` 通过；`go vet` 目标包通过；`go test ./internal/cloud ./internal/config ./internal/handlers ./internal/queue ./internal/repository -count=1` 通过；service 定向测试（16 项，含 UUID 提交）通过；admin-web 730 项测试与 `npm run build` 通过。本机 Go 默认 `GOPROXY` 会因访问 `proxy.golang.org` 卡住，验证统一加 `GOPROXY=off`。

## 2026-10-17 20:02 +0800 补充：重试后的 pending 任务也先查 115
- 进度：`pending` 且 `retry_count > 0` 的任务（手动重试或失败重置）在提交前同样调用 `FindTask`；115 侧已有该任务时直接进入等待，避免对已完成的旧任务重复提交。新增 `TestProcessSkipsSubmitWhenRetriedPendingTaskExistsOn115`。
- 影响文件：`internal/services/cloud_download_service.go`、`internal/services/cloud_download_service_test.go`、`plan.md`。
- 验证：`go test ./internal/services -run 'TestProcessResubmits|TestProcessSkipsSubmit|TestProcessWritesBlocked|TestProcessBlocksWhenQuota|TestProcessDoesNotBlock|TestProcessSkipsTrigger|TestRetry|TestSubmitResets|TestReconcile|TestMarkFailed|TestFindDownloaded|TestExpectedDownload' -count=1` 通过（15 项云下载状态机/落盘测试）；`go build ./...` 通过。

## 2026-10-17 19:58 +0800 完成：115 云下载失败恢复与幂等修复
- 进度：已按计划完成。① `submitting` 先查 115 是否已有该 info_hash，查到则直接等待、查不到才重新提交，消除一次 CDP/网络错误后的永久挂起；② `block`/`fail`/`MarkFailed` 使用 `context.WithoutCancel` + 10 秒写终态，asynq 最后一次重试失败时由 `HandleCloudDownload` 调用 `MarkFailed`；worker 启动及每 2 分钟对账非终态任务；③ `blocked` 在云下载页和论坛资源页均可直接重试；④ asynq 任务 ID 为 `cloud:download:<id>:<retry_count>`，重复入队返回 `ErrTaskIDConflict` 视为成功，新增 `download_triggered_at` 一次性触发标记与 migration 0043，手动重试清空标记；⑤ 落盘校验优先使用 115 返回大小，要求文件大小/mtime 稳定一个轮询周期，跳过常见临时后缀；⑥ 页面展开行展示错误信息/本地路径/pick_code/重试次数；⑦ 开启功能时校验 CDP URL 与端口，补齐 handler 404/409、docs/ADR/CONTEXT。
- 影响文件：`internal/cloud/browser.go`、`internal/cloud/protocol.go`、`internal/services/cloud_download_service.go`、`internal/services/cloud_download_service_test.go`、`internal/repository/cloud_download_repository.go`、`internal/models/cloud_download.go`、`internal/queue/cloud_download.go`、`internal/queue/cloud_download_test.go`、`internal/queue/tasks.go`、`internal/handlers/admin_cloud_download.go`、`internal/config/config.go`、`internal/config/config_test.go`、`internal/config/config_cloud_download_test.go`、`main.go`、`migrations/0043_cloud_download_triggered.{up,down}.sql`、`admin-web/src/views/CloudDownloadList.vue`、`admin-web/src/views/cloudDownloadList.spec.js`、`admin-web/src/views/ForumPostList.vue`、`admin-web/src/views/ForumPostList.spec.js`、`CONTEXT.md`、`docs/adr/0028-explicit-cloud-download-from-forum-resources.md`、`docs/家用部署机.md`、`.gitignore`、`go.mod`、`plan.md`。
- 验证：`GOCACHE=/tmp/ai-video-go-cache go build ./...` 通过；`go vet` 目标包通过；`go test ./internal/cloud ./internal/config ./internal/handlers ./internal/queue ./internal/repository -count=1` 通过；`go test ./internal/services -run 'TestProcessResubmits|TestProcessSkipsSubmit|TestProcessWritesBlocked|TestProcessBlocksWhenQuota|TestProcessDoesNotBlock|TestProcessSkipsTrigger|TestRetry|TestSubmitResets|TestReconcile|TestMarkFailed|TestFindDownloaded|TestExpectedDownload' -count=1` 通过（14 项云下载状态机/落盘测试）；`admin-web npm test -- --run` 730 项通过；`npm run build` 通过；`git diff --check` 与乱码扫描通过。未执行 `go test ./...`（既有 `TestParseTVAPKMetadataParsesReleaseAPK` 夹具版本不一致，与本次无关）；本机 9333 无 CDP 监听，未做 115 真机端到端。

## 2026-10-17 19:23 +0800 计划：115 云下载失败恢复与幂等修复
- 进度：复核工作区中未提交的 115 浏览器云下载功能后，确认三类阻塞问题：① `submitting` 状态在提交失败后不可重入；② asynq 超时/重启时终态写库使用已取消 ctx，且没有非终态任务对账；③ `blocked` 任务在管理端没有恢复入口。另确认重复入队/重复触发下载、落盘校验使用链接声明大小、失败原因不可见等问题。本轮按 P0→P1 修复：重提交幂等、终态写库脱离取消的 ctx、worker 启动与周期对账、asynq TaskID 去重、`download_triggered_at` 触发标记、使用 115 返回大小并做稳定性校验、管理端 blocked 重试与详情、配置校验及文档收口。
- 影响文件：`internal/cloud/browser.go`、`internal/services/cloud_download_service.go`、`internal/repository/cloud_download_repository.go`、`internal/models/cloud_download.go`、`internal/queue/cloud_download.go`、`internal/queue/tasks.go`、`internal/handlers/admin_cloud_download.go`、`internal/config/config.go`、`main.go`、`migrations/0043_cloud_download_triggered.{up,down}.sql`、`admin-web/src/views/CloudDownloadList.vue`、`admin-web/src/views/ForumPostList.vue`、对应测试、`CONTEXT.md`、`docs/adr/0028-explicit-cloud-download-from-forum-resources.md`、`docs/家用部署机.md`、`plan.md`。
- 验证：待实现后执行 `GOCACHE=/tmp/ai-video-go-cache go build ./...`、`go vet` 目标包、`go test ./internal/cloud ./internal/services ./internal/config ./internal/handlers ./internal/queue ./internal/repository -count=1`、`admin-web npm test -- --run` 与 `npm run build`，并做 `git diff --check` 与乱码扫描。

## 2026-10-14 RAR 新版压缩算法不兼容解压诊断优化
- 进度：收到部署机真实报错 `7zz 26.03 ERROR: Unsupported Method`（RAR5 + `Method = v6:32M:m0:m1:m3` + `QuickOpen` + `Blocks = 55`），确认不是密码误判，而是 7zz 不支持该 RAR 压缩方法；现有实现把 7zz 全部输出原样写入 `last_error`，既缺中文归因也缺可执行建议。计划新增“压缩算法不兼容”错误分类、精简错误文本与工具回退建议，并按 TDD 补纯逻辑单测。
- 影响文件：`internal/services/archive_import.go`、`internal/services/archive_import_test.go`、`CONTEXT.md`、`plan.md`。未纳入既有未跟踪目录 `docs/examples/`。
- 验证：待执行 `go test ./internal/services -run 'TestArchive'` 定向测试；回退链是否引入 unar/unrar 依赖需先确认部署机可用工具。

## 2026-10-14 视频管理列表刷新按钮完成
- 进度：已在视频列表底部左侧增加带 Refresh 图标、加载状态和可访问名称的“刷新”按钮，复用 `load()` 保留当前查询条件；分页区域继续在同一行右侧对齐，并允许窄屏换行。
- 影响文件：`admin-web/src/views/VideoList.vue`、`admin-web/src/views/videoListPage.spec.js`、`plan.md`。未纳入既有未跟踪目录 `docs/examples/`。
- 验证：`npm test -- --run src/views/videoListPage.spec.js` 通过（19/19）；`npm run build` 通过；`git diff --check` 和本次文件乱码检查通过。待提交本次任务文件。

## 2026-10-14 视频管理列表增加刷新按钮
- 进度：确认视频列表底部现有分页仅靠右显示；计划在左侧增加带 Refresh 图标和加载状态的“刷新”按钮，复用当前查询条件下的 `load()`。
- 影响文件：`admin-web/src/views/VideoList.vue`、`admin-web/src/views/videoListPage.spec.js`、`plan.md`。
- 验证：先补充底部刷新按钮与当前查询复用契约测试，再运行视频列表定向测试和管理端构建。

## 2026-10-13 压缩包解压兼容与误判修复完成
- 进度：收紧密码错误识别为明确的密码/passphrase 诊断；统一保留 7zz、7z、bsdtar、unzip 的原始错误文本；ZIP 元数据检测加密条目；Go ZIP 遇到不支持的压缩算法时清理半成品并自动回退 7zz/7z。
- 影响文件：`internal/services/archive_import.go`、`internal/services/archive_import_test.go`、`CONTEXT.md`、`plan.md`。未纳入既有未跟踪目录 `docs/examples/`。
- 验证：归档相关定向测试通过；`git diff --check` 与乱码扫描通过。`go test ./internal/services -count=1` 受沙箱禁止 `httptest` 监听端口影响，既有 `TestMDCxMigratedSitesSearchCandidates` 失败，非本次改动。

## 2026-10-13 压缩包密码误判优化
- 进度：确认解压器错误被按模糊关键词归类为 `needs_password`，导致损坏、CRC、格式兼容性错误被误报为密码错误；计划收紧密码错误识别并保留外部解压器诊断文本。
- 影响文件：`internal/services/archive_import.go`、`internal/services/archive_import_test.go`、`plan.md`。
- 验证：先补充密码误判与错误诊断回归测试并确认红灯，再运行服务端归档定向测试。

## 2026-10-10 11:38 +0800
- 进度：排查压缩包上传后 7zz 报 `ERRORS: Headers Error`。确认 7zz 调用参数正确；补充上传落盘字节数与 multipart 声明大小校验，并完整合并 7zz 标准输出/错误输出，避免截断归档进入解包阶段且保留完整头部诊断。
- 影响文件：`internal/services/archive_import.go`、`internal/services/archive_import_test.go`、`plan.md`。
- 验证：归档定向测试通过；`git diff --check` 与乱码扫描通过；`go test ./internal/services -count=1` 仅失败于既有 `TestParseTVAPKMetadataParsesReleaseAPK`（测试期望版本 121，当前 release APK 为 144）。

## 2026-09-30 开放环境复验
- 验证：开放本机端口后运行 `GOCACHE=/tmp/ai-video-go-cache go test ./... -count=1`；网络监听型测试已通过。仅 `internal/services/TestParseTVAPKMetadataParsesReleaseAPK` 失败，仓库中的测试期望版本 `121 / 0.1.121`，当前 release APK 元数据为 `144`，TV 工程 Gradle 为 `147 / 0.1.147`，属于既有测试夹具与构建产物版本不一致，与本次压缩包媒体导入改动无关。

## 2026-09-30 收尾：补齐 HEIC/HEIF 识别与多图片合集配置
- 进度：归档扫描按图片扩展名返回稳定 MIME，HEIC/HEIF 在内容探测器无法识别时仍能进入图片流程；工作台移除视频关联图片合集的单选截断，保持视频级、分组级和批量编辑的多合集契约。
- 影响文件：`internal/services/archive_import.go`、`internal/services/archive_import_test.go`、`admin-web/src/views/ToolboxArchiveImport.vue`、`plan.md`。
- 验证：`GOCACHE=/tmp/ai-video-go-cache go test ./... -run '^$' -count=1` 通过；HEIC/HEIF、TS 和图片 MIME 定向测试通过；管理端定向 60 项测试和 `npm run build` 通过；`git diff --check` 与乱码扫描通过。完整包测试中的 `httptest` 监听型既有测试受沙箱禁止本机端口影响，未能运行。
- 提交范围：仅纳入本次压缩包导入、媒体关系、格式识别和相关文档/测试文件；保留工作区既有未跟踪目录 `.reasonix/`、`docs/examples/`。

## 2026-09-30 实施：压缩包目录树、媒体关系与格式扩展
- 进度：已实现第一阶段。新增 `video_image_collections`、`video_collection_image_collections`、`video_images`、`archive_import_file_images` 关系表及旧 `videos.image_collection_id` 回填；归档扫描按目录生成导入组并默认建立同目录视频到全部图片的候选关系；新增网页 API 可查询/替换视频条目的图片文件关系；管理端增加文件系统层级树、目录统计、视频图片关系多选编辑和视频关联图片合集多选。
- 媒体识别：归档视频新增 `.ts`、`.mts`、`.m2ts`、`.mpeg`、`.mpg`、`.vob`、`.3gp`、`.ogv`；图片新增 `.heic`、`.heif`，图片服务支持按扩展名回退识别 HEIC/HEIF。
- 影响文件：`migrations/0040_archive_media_relations.{up,down}.sql`、`internal/repository/media_relation_repository.go`、`internal/services/archive_import_relations.go`、归档服务/模型/路由/管理端工作台及对应测试、`CONTEXT.md`。
- 验证：`GOCACHE=/tmp/ai-video-go-cache go test ./... -run '^$' -count=1` 通过；归档/关系定向 Go 测试和迁移测试通过；管理端定向 60 项测试通过；`npm run build` 通过（仅有既有 bundle 体积提示）；`git diff --check` 与 UTF-8 乱码扫描通过。完整 Go 测试未执行网络监听型测试，之前定向完整包测试受沙箱禁止 `httptest` 监听端口影响。

## 2026-09-30 设计：压缩包视频图片导入重构
- 进度：需求已确认。上传 ZIP 后递归扫描并按媒体所在目录生成导入组；同组每个视频默认关联同组全部图片；网页支持批次默认、导入组覆盖和单文件修正；视频可加入多个视频合集，图片可加入多个图片合集，视频合集可关联多个图片合集并向视频继承；确认入库后逐项处理，成功项保留、失败项可重试。
- 影响文档：`docs/superpowers/specs/2026-09-30-zip-media-import-redesign-design.md`、`plan.md`。本阶段未修改运行时代码、数据库或 App 版本。
- 验证：设计规格待用户评审；提交前执行 Markdown 差异检查、占位符扫描和 UTF-8 乱码扫描。

## 2026-09-30 需求补充：压缩包工作台使用文件系统层级展示
- 进度：工作台改为左侧目录树、右侧详情编辑；目录按路径段构造父子节点，用连接线显示层级，视频和图片作为叶子节点，目录节点提供统计和批量选择，视频节点提供同目录图片关系编辑。
- 影响文档：`docs/superpowers/specs/2026-09-30-zip-media-import-redesign-design.md`、`docs/superpowers/plans/2026-09-30-zip-media-import-redesign.md`、`plan.md`。尚未修改运行时代码。
- 验证：待实现后执行管理端源码测试、构建和差异检查。

## 2026-09-29 09:13 +0800 完成：手机端搜索改为点击后提交
- 进度：`updateAvQuery` 现在只更新输入并在清空时恢复默认浏览；新增 `submitAvQuery`，由放大镜按钮和键盘 Search 动作触发远程搜索。新增 `submittedQuery`，确保编辑待提交关键词时分页加载/下拉刷新不会隐式搜索新词；手机端版本升级为 `versionCode 12`、`versionName 0.1.11`。
- 影响文件：`android-app/app/src/main/java/com/chee/videos/feature/home/HomeViewModel.kt`、`android-app/app/src/main/java/com/chee/videos/feature/home/HomeScreen.kt`、`android-app/app/src/test/java/com/chee/videos/feature/home/HomeViewModelTest.kt`、`android-app/app/build.gradle.kts`、`CONTEXT.md`、`plan.md`。
- 验证：`cd android-app && ./gradlew --no-daemon :app:testDebugUnitTest --tests com.chee.videos.feature.home.HomeViewModelTest` 通过；`cd android-app && ./gradlew --no-daemon :app:testDebugUnitTest` 通过；`git diff --check` 通过；本次文件乱码扫描无结果；已提交 `3b3f479`。

## 2026-09-29 计划：手机端搜索改为点击后提交
- 进度：已定位 `HomeViewModel.updateAvQuery` 的防抖实时搜索，以及首页搜索框缺少显式提交动作的问题；计划改为输入仅更新状态，放大镜按钮/键盘搜索动作提交请求。
- 影响文件：`android-app/app/src/main/java/com/chee/videos/feature/home/HomeViewModel.kt`、`android-app/app/src/main/java/com/chee/videos/feature/home/HomeScreen.kt`、`android-app/app/src/test/java/com/chee/videos/feature/home/HomeViewModelTest.kt`、`android-app/app/build.gradle.kts`、`CONTEXT.md`、`plan.md`。
- 验证：待补充输入阶段无请求、提交后请求的单测，并运行手机端定向单测与差异检查。

## 2026-09-28 11:47 +0800 部署：启用 7zip 解包依赖
- 进度：部署机通过 Homebrew 安装 `sevenzip` 26.03，`/opt/homebrew/bin/7zz` 已存在；launchd server/worker 的 `PATH` 均包含 `/opt/homebrew/bin`，因此新解包逻辑会优先命中 7zz。提交 `b066f17` 已推送到 `deploy/master`，远端 Go 构建、签名、迁移、重启全部成功。
- 验证：部署 hook 报告 `/healthz OK — deploy succeeded`；部署机 server 与 worker 均为 `running`，HTTP `/healthz` 返回 200，7-Zip 输出版本 `26.03`。尚未使用用户原始归档做端到端导入复现，若安装 7zip 后仍报 CRC，应重新上传或校验归档完整性。

## 2026-09-28 11:45 +0800 验证：修复 RAR/7z 压缩包 CRC 导入失败
- 进度：定位到无密码 RAR/7z 强制走旧版 `bsdtar`，导致兼容格式被报为 `Header CRC error`。已让两种格式无论是否有密码都优先调用 `7zz`/`7z`；只有命令不存在时才回退 `bsdtar`，7zip 的真实 CRC、密码或格式错误直接返回。新增回归测试锁定无密码 RAR 的 7zip 优先级。
- 影响文件：`internal/services/archive_import.go`、`internal/services/archive_import_test.go`、`CONTEXT.md`、`plan.md`。未纳入既有未跟踪目录 `.reasonix/`、`docs/examples/`。
- 验证：新增测试及归档相关测试通过；`go test ./internal/services -count=1` 仅失败于既有 `TestParseTVAPKMetadataParsesReleaseAPK`（部署样本 version_code=144、测试期望 121），与本次改动无关；`git diff --check` 通过。部署机当前未安装 `7zz`/`7z`，生产环境仍会回退 `bsdtar`，需安装 7zip 后再验证真实归档。

## 2026-09-25 15:01 +0800 验证：管理端视频列表按时长排序
- 进度：实现与复核完成。默认查询仍按上传时间倒序；时长排序与关键词/类型/状态筛选和服务端分页共用接口；新列在旧列设置中自动迁移为默认显示，之后可以隐藏；旧保存视图加载为默认排序。
- 影响文件：`CONTEXT.md`、`admin-web/src/views/VideoList.vue`、`admin-web/src/views/videoList.helpers.js`、`admin-web/src/views/videoList.helpers.spec.js`、`admin-web/src/views/videoListPage.spec.js`、`internal/models/admin.go`、`internal/handlers/admin.go`、`internal/repository/admin_repository.go`、`internal/repository/admin_repository_test.go`、`plan.md`。未纳入既有未跟踪目录 `.reasonix/`、`docs/examples/`。
- 验证：`go test ./internal/repository ./internal/handlers ./internal/models -count=1` 通过；`npm test -- --run src/views/videoList.helpers.spec.js src/views/videoListPage.spec.js` 的 47 项测试通过；`npm run build` 通过（仅报告 bundle 大小提示）；`git diff --check` 通过；乱码扫描无结果；Vite 开发服务 `/` 返回 HTTP 200。

## 2026-09-25 计划：管理端视频列表按时长排序
- 进度：需求经 `grill-with-docs` 访谈确认。仅修改管理端 `/videos`；新增默认/时长升序/时长降序排序，服务端分页与现有筛选组合；未知时长（NULL/0）始终置后；同长度按上传时间倒序、视频 ID 升序稳定排序；保存视图包含排序；时长列默认显示且可通过列设置隐藏。
- 影响文件：`admin-web/src/views/VideoList.vue`、`admin-web/src/views/videoList.helpers.js`、对应前端测试、`internal/models/admin.go`、`internal/handlers/admin.go`、`internal/repository/admin_repository.go`、对应 Go 测试、`CONTEXT.md`、`plan.md`。不涉及 Android App 版本。
- 验证：先运行新增定向测试确认红灯，再执行 Go handler/repository 测试、管理端定向测试与构建；完成后追加验证记录。

## 2026-09-25 15:00 +0800 实施：管理端视频列表按时长排序
- 进度：后端列表新增 `duration_seconds`、受控时长升降序和未知时长置后；时长并列时按上传时间倒序、ID 升序稳定排序；默认排序保持原 `created_at DESC`。前端新增排序下拉和时长列，排序随筛选及分页请求，保存视图记住排序，并把已有列设置迁移为默认显示时长列。
- 影响文件：`admin-web/src/views/VideoList.vue`、`admin-web/src/views/videoList.helpers.js`、`admin-web/src/views/videoList.helpers.spec.js`、`admin-web/src/views/videoListPage.spec.js`、`internal/models/admin.go`、`internal/handlers/admin.go`、`internal/repository/admin_repository.go`、`internal/repository/admin_repository_test.go`、`CONTEXT.md`、`plan.md`。
- 验证：`go test ./internal/repository ./internal/handlers ./internal/models -count=1`、前端定向 47 项测试及 `npm run build` 已通过；待最终复跑和差异检查。

## 2026-09-20 11:20 +0800
- 进度：核查凌晨迁移后的上传暂存与记录关联，并修复发现的缺口。① `uploads/assembled/` 迁移后 33 个文件中 28 个有记录引用，5 个为孤儿（清单归档 `repair-backups/orphan-files-20260920-111616.txt`；其中 `fb4ff09a-…ASMR Puffin 熟客限定` 经确认是重复上传，同一视频另有 session `9f65e51f` 的记录已 `ready`），在 `archive_import_files` 引用校验为 0 后删除，释放约 6.4 GB；② 未转码记录共 25 条（全部 `short` 类型、9/19 21:11–22:18 创建），源文件 25/25 全部存在，不存在"记录缺文件"；③ 其中 23 条为 `uploaded` 且 `transcoding_jobs` 计数为 0（对照：近 3 天 82 条 `ready` 记录 82/82 都有 job 行），属"记录已落库但转码任务未入队"的缺口；另 2 条 `failed` 的 job 错误信息为「转码任务长时间无进度，系统已自动标记失败」。
- 进度：用管理端 `POST /api/v1/admin/videos/:id/retranscode` 逐条补齐这 25 条。触发前先校验"记录存在且源文件存在"（25/25 通过、缺失 0，否则整体中止），全部返回 `200` 且 `enqueued:true`、`input_source:original`。
- 关键约束：上传的"写记录"与"入队转码"是两步、非同一事务，入队失败会留下 `status=uploaded` 且 `transcoding_jobs` 为 0 的哑记录，只能靠人工 `retranscode` 恢复；该缺口恰好发生在 `server.log` 轮转空档期内，具体入队报错已丢失。已作为 `上传转码入队缺口` 写入 `CONTEXT.md`。
- 影响文件：`CONTEXT.md`（新增 `上传转码入队缺口`）、`plan.md`；部署机侧仅删除 5 个孤儿暂存文件并触发 25 条重转码，未修改应用代码、配置或 Android 版本。
- 验证：触发后 `asynq:{transcode}` 为 `pending=23`、`active=2`，两个 `ffmpeg` 进程以 `tmp/uploads/assembled/...` 相对路径读取源文件；`transcoding_jobs` 出现新的 `running` 行、对应视频状态转为 `processing`；`videos` 近 3 天状态分布由 `ready 82 / uploaded 23 / failed 2` 变为 `ready 82 / uploaded 23 / processing 2`。25 条全部转码完成需数小时（worker 并发 2），本轮未等待完成。

## 2026-09-20 00:47 +0800
- 进度：清理家用部署机内盘的构建/包管理缓存，共释放约 8 GB（`/System/Volumes/Data` 已用 124 GB → 115 GB，可用 71 GB → 79 GB）：`~/.npm` 2.4 GB → 6.3 MB、`~/Library/Caches/Homebrew` 2.3 GB → 797 MB、`~/Library/Caches/Google/Chrome` 1.6 GB、`~/Library/Caches/go-build` 598 MB → 8 KB、`~/Library/Caches/115Browser` 605 MB、`~/.cache/huggingface/hub`（翻译模型下载缓存）1.1 GB、`~/.docker/modules` 176 MB。按约定未触碰 Android 开发环境（`~/Library/Android/sdk` 11 GB、`~/.android/avd` 6.7 GB、`~/.gradle` 5.1 GB、`Android Studio.app` 3 GB）与 Chrome 用户数据（`~/Library/Application Support/Google` 7.5 GB），也保留了 `~/Library/Caches/Google/AndroidStudio2025.3.3`（810 MB）。
- 关键约束：翻译服务的 `llama-server` 实际由 `~/.docker/bin/inference/llama-server`（Docker Desktop 卸载后的残留二进制）提供，因此 `~/.docker/bin` 不能跟着残留一起清理；它用绝对路径 `-m` 加载 `~/Library/Caches/llama.cpp/` 下的 gguf，所以 `~/.cache/huggingface/hub` 的同源下载缓存可以安全删除。已作为 `部署机翻译服务运行时依赖` 写入 `CONTEXT.md`。
- 影响文件：`CONTEXT.md`（新增 `部署机翻译服务运行时依赖`）、`plan.md`；本次只做部署机缓存清理，未修改应用代码、配置或 Android 版本。
- 验证：清理后 `curl 127.0.0.1:8000/health` 返回 200（模型 gguf 1,133,080,512 字节仍在、`llama-server` 进程存活）、`curl 127.0.0.1:8080/healthz` 返回 200；各缓存目录清理后大小逐一复核，`df -h /System/Volumes/Data` 确认释放约 8 GB。

## 2026-09-20 00:47 +0800
- 进度：修正上一则条目的遗留 ①。`0d3ca1be-f41c-4cfb-9c5c-b96aa8b49e4b` 并未停留在 `failed`：symlink 生效后 asynq 重试队列重新取回该任务，worker 已再次开始转码，因此无需人工执行「重新转码」；遗留 ②（`server.log` 轮转空档）与 ③（Postgres 绑定 `0.0.0.0:5432`）仍然成立。
- 验证：`pgrep -fl ffmpeg` 同时可见 `689edf6e`（pid 45721）与 `0d3ca1be`（pid 45860）两个转码进程，两者命令行都以 `tmp/uploads/assembled/...` 相对路径读取外盘源文件；`/Volumes/large/videos/videos/689edf6e-.../video-avc.mp4` 已写入 466 MB 且持续增长；`asynq:{transcode}:active` = 2、`pending` = 0。

## 2026-09-20 00:41 +0800
- 进度：恢复家用部署机服务并完成上传暂存目录外盘化的收尾。部署机上 `com.aivideo.server` / `com.aivideo.worker` 两个 launchd 服务当时已不存在（plist 仍在、非 disabled 状态），8080 无监听，因此客户端无法访问；机器本身连续在线 116 天，Postgres（OrbStack）/Redis/翻译端点均正常，DB 数据完整（171397 条 `videos`、schema `0039_telegram_management`）。根因是 2026-09-20 00:19～00:21 的容器运行时迁移（卸载 Docker Desktop、改用 OrbStack）期间停了服务但没有恢复：worker 于 00:19:40 收到 SIGTERM 并 graceful shutdown，Postgres 容器 00:21:20 重新启动。处置：用 `launchctl bootstrap` 重新加载两个 plist，服务恢复，`/healthz` 在本机与 LAN 均返回 200。
- 进度：完成 `~/deploy/ai-video-server/current/tmp/uploads` 到 `/Volumes/large/ai-video-server/tmp/uploads` 的迁移收尾。rsync 复制此前已完成，核对两边 1286 个文件、73,718,611,048 字节以及「相对路径 + 大小」清单完全一致后删除内置盘副本，根盘可用空间由 2.4 GB 恢复到 71 GB（占用 192 GB → 124 GB）；同时清理外盘 `chunk-sessions` 中 1251 个全部超过 30 天的废弃分片（4.9 GB），清单留档 `repair-backups/chunk-sessions-list-20260920-003746.txt`。
- 关键约束：`UPLOAD_TEMP_DIR` 必须维持相对路径 `./tmp/uploads`，靠 `current/tmp/uploads -> 外盘` 的 symlink 生效。`videos.original_path` 与 asynq 任务参数里持久化的是 `tmp/uploads/assembled/...` 这类相对 launchd 工作目录（`current/`）的路径，直接改成外盘绝对路径会让历史记录与队列任务全部报 `ffmpeg ... No such file or directory`（本次已在删除内置盘副本的窗口内实测到该失败）。
- 影响文件：`CONTEXT.md`（改写 `admin 上传暂存目录`，新增 `launchd 日志轮转空档`）、`docs/家用部署机.md`（新增「上传暂存目录：实体在外盘，配置保持相对路径」小节，更新 `.env` 示例注释与「只做服务器时的权限收口方案」第 1 条）、`plan.md`；部署机侧改动 `~/deploy/ai-video-server/.env`（备份 `.env.bak-20260920003742`，最终值与迁移前一致）与 `current/tmp/uploads` symlink。未修改应用代码，未改 Android 版本。
- 遗留：① `0d3ca1be-f41c-4cfb-9c5c-b96aa8b49e4b` 在删除窗口内被 worker 重试到 `MaxRetry(3)` 上限并置为 `failed`（它原本就是卡住的 stale `processing`），需在管理端对该视频执行「重新转码」（`POST /api/v1/admin/videos/:id/retranscode`，源文件现已可通过 symlink 解析）；② `server.log` 自 2026-09-14 10:30 newsyslog 轮转后连续 6 天零输出，轮转方案需另行处理；③ Postgres 容器端口当前绑定 `0.0.0.0:5432`，与文档约定的 `127.0.0.1:5432` 不一致。
- 验证：部署机 `curl 127.0.0.1:8080/healthz` 与开发机 `curl 192.168.1.24:8080/healthz` 均返回 `{"status":"ok"}`；删除内置盘副本后 worker 经 symlink 正常转码（`ffmpeg -i tmp/uploads/assembled/3083dce6-...mp4 ... /Volumes/large/videos/videos/689edf6e-.../video-avc.mp4` 实测读取成功）；`df -h /System/Volumes/Data` 确认释放 69 GB；`lsof` 确认无进程仍占用被删目录；`launchctl print` 确认两个服务 running。

## 2026-09-12 计划：删除 53 条失效视频记录
- 进度：已完成。最终核对 53/53 个 ID 仍存在且全部为 `ready`、`short`、标题 `#迁移`；在部署机 PostgreSQL 单事务内锁定目标后删除 53 条 `videos` 记录，事务保护条件未触发异常。
- 影响范围：部署机 PostgreSQL 中明确列出的 53 个视频 ID、数据库关联数据及这些记录自身引用的媒体文件；不修改应用代码，不触碰工作树已有 `.reasonix/`、`docs/examples/`。
- 安全措施：删除前备份目录为 `/Users/chee/deploy/ai-video-server/repair-backups/delete-invalid-videos-20260912-1558`，包含 53 行视频快照、107 行关联快照、53 行路径来源、267 行路径状态、删除 SQL/结果及全表数据备份；清单 `SHA256SUMS.ALL` 的 SHA-256 为 `03b3b07d2b25227236e0eae4b2808c7100ee6046dc7aca634afaba1c27db646a`，全表备份 SHA-256 为 `50a0d792c67a5f6b9549b792ecd704088daf51726c859846558c19dcc7b894c`。
- 删除语义：显式清理 `transcoding_jobs`、`user_video_actions`、`video_subtitles` 后删除 `videos`；数据库外键级联清理 `video_tags`、`file_hashes`、`video_actors`、`video_collections`，`episodes`/`telegram_media` 的设置为空约束保持一致。目标记录的主视频路径均已缺失，因此没有应用层媒体文件可删除；特殊记录的 `/Volumes/large/videos/videos/1e450f13-ea2e-4740-9166-7d9592af97ed/source-original.mp4` 不在记录路径字段中，保留为待后续人工确认的孤立文件（1,484,461 字节，MD5 `3dad85b48a2281b5213c7609332c539a`）。
- 验证：删除后上述 10 个关联表按目标 ID 查询均为 0 行；删除结果 UUID 共 106 行、去重后 53 个，快照 53 行；目标旧/新视频目录均不存在（特殊 `source-original` 目录除外），4 类视频路径缺失 212 项、53 个 metadata 封面仍存在；`GET /api/v1/videos/1e450f13-ea2e-4740-9166-7d9592af97ed/thumbnail` 返回 `404 video not found`，部署健康检查 `/healthz` 返回 200。

## 2026-09-12 15:20 +0800
- 进度：完成部署机媒体路径修复。事务内更新 4,107 条 `ready` 短视频记录的 `original_path`、`transcoded_path`、`thumbnail_path`，将 `storage/videos/...` 统一归一化为 `/Volumes/large/video-server-storage/videos/...`；未搬动媒体文件，未改状态、创建时间或数据库结构。
- 影响文件：`plan.md`；部署机 PostgreSQL `videos` 表 4,107 条记录；远程备份 `/Users/chee/deploy/ai-video-server/repair-backups/relative-video-paths-20260912-1510.csv`（4,108 行含表头，SHA-256 `c12d260f6888dbe74f41b0017717f57a4fcdb9d10f694e514581fd6d3df5e0a6`）。未纳入仓库无关未跟踪目录 `.reasonix/`、`docs/examples/`。
- 验证：数据库 `ready` 相对路径剩余 0；备份中的 4,107 个 ID 全部找到且仍为 `ready`，路径逐条匹配、4,107 × 3 个文件均为现存非空普通文件；修复记录与现用存储记录的 signed source 抽样均返回 `206 video/mp4`。

## 2026-09-12 15:10 +0800
- 进度：确认部署机 4,107 条 `ready` 短视频记录的三类媒体路径均为 `storage/videos/...` 相对路径，实际文件全部存在于 `/Volumes/large/video-server-storage/videos/...`；计划在部署机导出原路径快照后，将 `original_path`、`transcoded_path`、`thumbnail_path` 统一归一化为该旧存储根下的绝对路径，不搬动媒体文件。
- 影响文件：`plan.md`；部署机 PostgreSQL `videos` 表中的上述 4,107 条记录及远程路径快照文件。未修改应用代码、数据库结构或 Android 版本。
- 验证：已完成全量文件元数据核对，三类路径均为现存非空普通文件；待执行快照校验、事务更新、更新后计数与播放接口抽样验证。

## 2026-09-12 10:53 +0800
- 进度：管理端「视频管理」列表新增「大小」列。列表接口 `AdminListVideos` 在 SQL 内一次带出大小，口径为「已转码优先 `videos.transcoded_file_size`，缺失回落 `file_hashes.file_size`（上传原始大小）」，都缺失返回 0、前端显示 `--`，不再需要为看大小逐行打开详情；列设置新增 `size` 项并默认可见，窄屏不隐藏。用户已确认该口径。
- 影响文件：`internal/models/admin.go`、`internal/repository/admin_repository.go`、`admin-web/src/views/VideoList.vue`、`internal/repository/admin_repository_test.go`、`admin-web/src/views/videoListPage.spec.js`、`CONTEXT.md`、`plan.md`。未修改运行时代码以外的数据库结构或 Android 版本，未纳入既有未跟踪 `docs/examples/`。
- 验证：`go test ./internal/repository/ ./internal/handlers/ ./internal/models/` 通过（含新增源码守卫 `TestAdminListVideosFileSizeSourceGuard`）；`npx vitest run src/views/videoListPage.spec.js src/views/videoList.helpers.spec.js` 44 项通过；`npm test` 715/716 通过，唯一失败为既有 `precisionOpsRollout.spec.js` 的 views 清单断言（写死 26 个 `.vue`，目录实际 27 个），与本次改动无关。未连接数据库，未执行列表接口的真实数据回放。

## 2026-09-08 10:29 +0800
- 进度：完成日本 AV 元数据目录第三轮设计。ThePornDB 官方 OpenAPI 能力与政策缺口已写入来源台账；新增可实施的数据与同步契约，覆盖审批证据、准入/运行双状态、目录发行与来源快照、人物/分类/图片、人工覆盖、本地视频关联、运行游标、适配接口、页事务、增量重叠水位、限速重试、自动暂停和管理 API。来源仍未获准，未调用目录数据接口。
- 影响文件：`tasks/2026-09-08-japanese-av-catalog/{prd.md,implement.md,review.md,source-audit.md,domain-model.md,data-and-sync-contract.md}`、`plan.md`；未修改运行时代码、数据库或 Android 版本，未纳入既有未跟踪 `docs/examples/`。
- 验证：官方 OpenAPI 实时回放确认版本 `v3.24.747`、Bearer 认证、`/jav`、`/changes/{type}`、`jav` 变化类型和每页上限 100，同时确认 `termsOfService` 与 `license` 均为空；`git diff --check` 通过；相关 Markdown 均存在且非空，U+FFFD 扫描无结果。

## 2026-09-08 10:24 +0800
- 进度：进入日本 AV 元数据目录第三轮设计。ThePornDB 官方 OpenAPI 只读审计确认其提供 `/jav` 列表、`/changes/jav` 增量变化、Bearer Token、最大每页 100 条，以及标题、简介、日期、时长、演员、标签、导演、站点、图片和更新时间字段；但规范未声明 Terms、License、Rate Limit、缓存或再展示授权，站点也未提供可访问的条款页，因此继续保持“待证据”。本轮将新增数据与同步契约，细化核心 schema、来源适配接口、事务水位、失败暂停和管理 API。
- 影响文件：预计新增 `tasks/2026-09-08-japanese-av-catalog/data-and-sync-contract.md`，更新 `source-audit.md`、`prd.md`、`implement.md`、`review.md` 与 `plan.md`；不修改运行时代码、数据库、Android 版本或既有未跟踪 `docs/examples/`。
- 验证：待执行文档差异/乱码检查，并逐项核对 OpenAPI 版本、路径、分页上限、认证和缺失政策声明；来源未批准前不得调用目录数据接口或实施生产调度。

## 2026-09-08 10:19 +0800
- 进度：完成日本 AV 元数据目录第二轮设计沉淀。新增来源准入状态与证据门禁、现有 35 个抓取器盘点、五个候选来源的只读 `robots.txt` 检查、目录领域模型，以及“目录发行条目与本地视频分离”的提议中 ADR；明确当前没有已批准来源，禁止启动全量或周期抓取。
- 影响文件：`tasks/2026-09-08-japanese-av-catalog/{prd.md,implement.md,review.md,source-audit.md,domain-model.md}`、`docs/adr/0027-av-catalog-separate-from-local-video.md`、`plan.md`；未修改运行时代码、数据库或 Android 版本，未纳入既有未跟踪 `docs/examples/`。
- 验证：代码计数确认 `newAVCrawlerProvider` 注册 35 个抓取器、`defaultAVEnabledSites` 启用 15 个；`git diff --check` 通过；相关 Markdown U+FFFD 扫描无结果；ADR 和领域模型均保持“提议中”。

## 2026-09-08 10:18 +0800
- 进度：继续日本 AV 元数据目录需求收口。代码审计确认现有 35 个 AV 抓取器只支持按查询搜索和详情读取，统一候选模型缺少分类、片商、系列、导演、时长及目录发现/同步状态；首批五个候选来源的 `robots.txt` 只读检查未产生可直接上线的授权证据。将新增来源准入台账、领域模型草案和“外部目录与本地视频分离”的提议中 ADR，不进入运行时代码。
- 影响文件：预计新增 `tasks/2026-09-08-japanese-av-catalog/source-audit.md`、`tasks/2026-09-08-japanese-av-catalog/domain-model.md`、`docs/adr/0027-av-catalog-separate-from-local-video.md`，更新任务三段文档与 `plan.md`；保留既有未跟踪 `docs/examples/`。
- 验证：待执行 Markdown 差异检查、U+FFFD 乱码扫描、来源数量与默认启用来源对照检查；ADR 保持“提议中”，用户未确认前不写入 `CONTEXT.md` 作为已接受术语。

## 2026-09-08 10:12 +0800
- 进度：完成“日本 AV 元数据目录”长期任务骨架，建立访谈中的 PRD、分阶段实现草案和评审门禁。文档明确复用现有单片刮削能力，但在产品范围、使用范围、来源许可、采集规模、业务主键、字段冲突、图片版权、语言、删除策略和本地视频关联十项决策完成前不进入实现。
- 影响文件：`tasks/2026-09-08-japanese-av-catalog/prd.md`、`tasks/2026-09-08-japanese-av-catalog/implement.md`、`tasks/2026-09-08-japanese-av-catalog/review.md`、`plan.md`；未修改运行时代码，未纳入既有未跟踪 `docs/examples/`。
- 验证：`git diff --check` 通过；任务三段文档均存在且非空；`plan.md` 与任务目录 U+FFFD 扫描无结果。长期目标仍处于需求访谈阶段，不标记功能完成。

## 2026-09-08 10:10 +0800
- 进度：启动“日本 AV 元数据目录”长期任务并进入需求访谈。现有系统已经具备本地视频刮削、候选确认、演员关联、封面落地、文本翻译及多站点适配；本任务需要先确认是仅补全本地媒体，还是建立独立于本地视频的外部完整目录，并收口来源授权、采集规模、更新策略、数据溯源和内容安全边界后再实施。
- 影响文件：新增 `tasks/2026-09-08-japanese-av-catalog/{prd.md,implement.md,review.md}`，更新 `plan.md`；不修改运行时代码、数据库、Android 版本或既有未跟踪 `docs/examples/`。
- 验证：待执行 Markdown 差异检查、U+FFFD 乱码扫描和任务三段文档完整性检查；需求关键决策未完成，当前不得进入实现或宣称任务完成。

## 2026-09-07 16:50 +0800
- 进度：完成暖金深色导航精修。侧栏固定文字与图标、加载期间常驻；内容返回先回当前侧栏，浏览操作取消退出确认；侧栏右键及当前项重复确认进入内容，首目标未挂载时回退可见方向寻焦；搜索保留原生输入焦点与 IME 搜索动作，加载改行内指示；首分区请求器只绑定首个非空分区；推荐区去浮卡阴影并裁剪背景动画。
- 影响文件：`TvCatalogScreen.kt`、`TvShellApp.kt`、导航/焦点回归测试、TV 版本文件（147 / 0.1.147）、`CONTEXT.md`、`plan.md`。排除既有 `docs/examples/`。
- 验证：TV 全量 630 项单测与 debug 构建通过；独立评审发现重复确认在首目标卸载时缺少回退，已修复并新增覆盖，最终导航/焦点定向单测和 debug 构建通过。`git diff --check` 与 U+FFFD 扫描通过；无连接的 ADB 设备，本机只有手机模拟器配置，未执行真实 TV 截图、IME 返回或遥控焦点验收，不能以源码约束单测替代实机结果。

## 2026-09-07 16:42 +0800
- 进度：用户确认沿用暖金深色精修，希望靠近主流 TV UI 与操作习惯。第二批聚焦导航可识别性与焦点连续性：侧栏固定宽度图标配中文名称，分类加载不卸载侧栏，内容返回先回当前侧栏，侧栏再返回走退出确认；检查搜索输入的原生焦点与键盘行为，避免嵌套焦点妨碍输入。
- 影响文件：预计修改 TV 目录、导航壳层及对应测试、TV 版本、`CONTEXT.md`、`plan.md`。保留既有 `docs/examples/`。
- 验证：TV 全量单测与 debug 构建、独立评审、差异和编码检查；已询问常用设备与可用 ADB 地址，实机验证依赖设备可用性。

## 2026-09-07 16:09 +0800
- 进度：完成 TV 整体优化的第一批确定性改进：设置页可滚动、连播整行单一开关与步长单选语义、账户动作区分图标；共享状态页收口主次按钮并支持换行；海报墙保存影片 ID 并恢复跨页焦点；重复确认当前菜单不重载或清空搜索。视觉方向与返回键偏好尚未收到答复，本批沿用原视觉和退出语义，整体重设计及实机验收仍待继续。
- 影响文件：TV 设置/目录与 ViewModel、海报墙及焦点策略、共享状态组件、对应回归测试、`android-tv-app/tv-app/build.gradle.kts`（146 / 0.1.146）、`CONTEXT.md`、`plan.md`。既有 `docs/examples/` 不纳入。
- 验证：搜索重复确认回归测试先失败后修复；完整 `:tv-app:testDebugUnitTest :tv-app:assembleDebug` 通过。独立评审发现返回期间刷新结束不触发焦点恢复，已补 `refreshing` effect key 并保留一次性抢焦保护；修复后 `:tv-app:testDebugUnitTest --tests '*TvPosterWall*' :tv-app:assembleDebug` 通过。差异与中文 U+FFFD 检查通过。ADB 无连接设备，尚未执行真实电视截图与遥控焦点验收。

## 2026-09-07 16:00 +0800
- 进度：启动 TV App 整体 UI 与遥控操作优化。已读取实际 TV 入口、共享视觉组件、目录/海报墙、设置与历史约定；确认设置页不可滚动、连播开关重复焦点、状态按钮独立样式等问题。先收口共享组件与设置可达性，再处理浏览恢复与导航；视觉方向和返回语义已向用户征询。
- 影响文件：预计涉及 `android-tv-app/tv-app/src/main/java/com/chee/videos/core/ui/`、`feature/tv/`、`tv/` 及对应测试、TV 版本文件、`CONTEXT.md`、`plan.md`；排除既有未跟踪 `docs/examples/`。
- 验证：按风险执行 TV 定向单测、全量单测与 debug 构建，收尾检查差异和中文编码；当前 `adb devices -l` 无连接设备，实机焦点与视觉验收仍需设备。

## 2026-09-04 17:41 +0800
- 进度：完成 Telegram 管理台收尾。部署手册契约已改为校验管理页面、手机号/二维码授权、来源预解析确认、失败恢复和重新回填，并明确移除旧的交互式登录、直接来源 API 和手工媒体 SQL 流程；环境示例测试同步覆盖控制令牌。
- 影响文件：`deploy/telegram_deploy_test.go`、`docs/telegram-video-ingestion.md`、`.env.example`、Telegram 管理 API/服务/采集器/管理端页面及其测试、`CONTEXT.md`；用户既有未跟踪目录 `docs/examples/` 明确不纳入。
- 验证：Telegram 定向 Go 测试、精确 `-race` 测试、部署契约、`go vet ./...`、`go build ./...`、管理端 55 项定向测试、`npm run build`、`git diff --check` 和 U+FFFD 乱码扫描通过。全量 `go test ./... -count=1` 仅因既有 `internal/services/tv_apk_test.go` 固定期望 `versionCode=121` 而实际为 `144` 失败；该问题与本次改动无关。待精确暂存并提交。

## 2026-09-04 16:56 +0800
- 进度：继续 Telegram 管理台页面实现。将在 `admin-web` 增加受保护的 `/telegram` 工作区、控制 API 封装和定向测试，覆盖手机号/二维码授权、验证码与二次验证、来源预解析确认、来源运行控制、进度与审计；授权秘密、确认票据和私密邀请引用仅保留当前页面内存。轮询按授权中 2 秒、普通状态 5 秒执行，禁止请求重入，页面隐藏或离开时停止。
- 影响文件：预计修改 `admin-web/src/api/admin.js`、`admin-web/src/api/admin.spec.js`、`admin-web/src/router/index.js`、导航配置及新增 Telegram 管理视图/帮助函数和测试，后续更新 Telegram 运维文档、ADR、`CONTEXT.md`、`plan.md`；继续排除用户既有 `docs/examples/`。
- 验证：先运行新增 API/轮询 helper 的 Vitest 定向测试，再运行 `npm run build`；收尾复跑 Telegram Go 定向测试、race、vet、差异检查与乱码扫描。

## 2026-09-04 16:36 +0800
- 进度：继续 Telegram 管理 API 接线。确认新增 handler 草稿当前红灯仅因局部 `ok` 布尔变量遮蔽统一响应函数，且 `API` 尚未注入管理服务；下一步将用管理服务替换旧的原始 `chat_ref` 直写路由，补管理端权限/票据/API 覆盖，并保持私密邀请链接不落库、不入审计。
- 影响文件：`internal/handlers/admin_telegram_management.go`、`internal/handlers/admin_telegram_test.go`、`internal/handlers/router.go`、`main.go`、`plan.md`；后续继续处理来源恢复、Vue 管理页、文档与长期约定；继续排除用户既有 `docs/examples/`。
- 验证：`GOPROXY=off go test ./internal/handlers ./internal/services ./internal/telegram -run 'Test(AdminTelegram|TelegramManagement|TelegramConfirmation|TelegramSource|ControlClient)' -count=1` 当前预期红灯，报错为 handler 内 `ok` 遮蔽；服务与控制客户端相关测试已通过。

## 2026-09-04 16:14 +0800
- 进度：进入 Telegram 管理 API 阶段。将新增 API 到采集器的受控 HTTP 客户端、管理员密码确认的一次性短期票据，以及预览确认后按 canonical chat ID 创建来源的服务边界；随后接入现有 admin 路由、审计、失败恢复和 Vue 工作区。旧的直接 `chat_ref` 新增路径不再作为管理台正常流程。
- 影响文件：预计新增 `internal/telegram/control_client.go`、`internal/services/telegram_management.go` 及测试，修改 `internal/handlers/`、`internal/services/telegram_source.go`、`main.go`、`CONTEXT.md`、`plan.md`；后续修改 `admin-web/src/`；继续排除用户既有 `docs/examples/`。
- 验证：先建立控制客户端、票据消费和已确认来源创建的无网络红灯测试；随后运行 Telegram/API 相关 Go 包测试、race、vet 和管理端构建。

## 2026-09-04 16:11 +0800
- 进度：完成采集器常驻控制面接线。`-mode run` 通过运行时门控重建已授权 MTProto 客户端及其采集/订阅/Asynq 实例，不再创建 stdin 登录输入器；私有控制 HTTP、立即及 30 秒心跳独立常驻，未授权 session 时页面仍可查询并启动手机号或二维码授权。补充真实监听器集成测试，覆盖控制状态响应、初始心跳和取消后的优雅关闭。
- 影响文件：`cmd/telegram-ingestor/main.go`、新增 `cmd/telegram-ingestor/control_service.go`、`cmd/telegram-ingestor/heartbeat.go`、`cmd/telegram-ingestor/control_service_test.go`、`CONTEXT.md`、`plan.md`；继续排除用户既有 `docs/examples/`。
- 验证：`GOPROXY=off go test ./cmd/telegram-ingestor -count=1`、`GOPROXY=off go test -race ./cmd/telegram-ingestor -count=1`、`GOPROXY=off go vet ./cmd/telegram-ingestor`、`GOPROXY=off go build ./cmd/telegram-ingestor`、`git diff --check` 通过；`golangci-lint` 未安装。构建产生的临时根目录二进制已移入系统废纸篓，未纳入工作区或提交。

## 2026-09-04 16:05 +0800
- 进度：续接 Telegram 管理控制面。新增采集器内进程控制服务与心跳的定向测试已通过，下一步把授权服务、来源预览、运行时门控和仅内部可达的控制 HTTP 接入 `-mode run`；采集连接恢复后将重建消费服务与订阅，未授权状态仍保留页面管理能力。
- 影响文件：新增 `cmd/telegram-ingestor/control_service.go`、`cmd/telegram-ingestor/heartbeat.go`、`cmd/telegram-ingestor/control_service_test.go`；预计修改 `cmd/telegram-ingestor/main.go`、后续 API/管理端文件、`CONTEXT.md`、`plan.md`；继续排除用户既有 `docs/examples/`。
- 验证：`GOPROXY=off go test ./cmd/telegram-ingestor -run 'Test(IngestorControlService|WriteTelegramHeartbeat)' -count=1` 通过；待继续运行采集器包测试、race、vet 和构建。

## 2026-09-04 15:56 +0800
- 进度：完成来源预解析确认票据层。控制协议的预览响应新增加入/审批标记且不再包含原始 `chat_ref`；`SourcePreviewService` 仅保存操作者、过期时间、Telegram 返回的展示结果和输入 SHA-256 指纹，确认时校验操作者/引用/类型/canonical ID，并且只有返回可保存 chat ID 后才消费票据。
- 影响文件：`internal/telegram/control.go`、`internal/telegram/source_preview.go`、`internal/telegram/source_preview_test.go`、`CONTEXT.md`、`plan.md`；继续排除用户既有 `docs/examples/`。
- 验证：`GOPROXY=off go test ./internal/telegram -count=1`、对应 `-race`、`GOPROXY=off go vet ./internal/telegram`、`git diff --check` 通过；待精确提交后将服务接入采集器控制 HTTP。

## 2026-09-04 15:52 +0800
- 进度：完成控制通道配置与采集器运行时门控子步骤。配置新增地址、API 访问 URL 和必填共享令牌，Compose 与示例环境同步注入；新运行时状态机在未授权后停驻等待页面授权恢复、在授权开始时取消并等待旧连接释放 session、恢复后以新客户端重连，控制操作仅在已授权运行态可用。
- 影响文件：`internal/config/config.go`、`internal/config/config_test.go`、`cmd/telegram-ingestor/runtime.go`、`cmd/telegram-ingestor/runtime_test.go`、`.env.example`、`deploy/docker-compose.telegram.yml`、`CONTEXT.md`、`plan.md`；继续排除用户既有 `docs/examples/`。
- 验证：`GOPROXY=off go test ./internal/config ./cmd/telegram-ingestor -count=1`、对应 `-race`、`GOPROXY=off go vet ./internal/config ./cmd/telegram-ingestor` 通过；待检查 Compose 解析、精确提交后实现控制服务与心跳入口接线。

## 2026-09-04 15:42 +0800
- 进度：提交 `8436e85` 后进入采集器常驻控制阶段。将增加 `TELEGRAM_CONTROL_ADDR`、`TELEGRAM_CONTROL_URL`、`TELEGRAM_CONTROL_TOKEN`，在独立运行时管理器中把未授权空闲、授权暂停、session 重载和已授权采集连接收敛为可测试状态；随后启动仅内部可达的控制 HTTP 并按 30 秒写入心跳。
- 影响文件：预计修改 `internal/config/`、`cmd/telegram-ingestor/`、`internal/telegram/control.go` 及测试，后续同步 Compose、`.env.example`、运维文档、`CONTEXT.md`、`plan.md`；继续排除用户既有 `docs/examples/`。
- 验证：先为配置与运行时状态机建立无网络红灯测试；阶段性运行 `GOPROXY=off go test ./internal/config ./cmd/telegram-ingestor -count=1`、对应 `-race`、`go vet` 与 `go build ./cmd/telegram-ingestor`。

## 2026-09-04 15:38 +0800
- 进度：完成第二阶段采集器运行时基础的客户端子步骤。`GotdClient.RunAuthorized` 仅验证现有 persistent session 的授权状态，未授权时返回可识别错误且不进入 stdin 登录；来源解析已拆为不入群的 `PreviewChat` 与确认后才可能执行邀请导入的 `ConfirmChat`，保留 `ResolveChat` 的既有兼容语义。私密邀请的审批加入请求不会自动入群或生成来源。
- 影响文件：`internal/telegram/client.go`、`internal/telegram/gotd_client.go`、`internal/telegram/client_test.go`、`CONTEXT.md`、`plan.md`；继续排除用户既有 `docs/examples/`。
- 验证：`GOPROXY=off go test ./internal/telegram -count=1`、`GOPROXY=off go test -race ./internal/telegram -count=1`、`GOPROXY=off go vet ./internal/telegram`、`git diff --check` 通过；待精确提交后进入常驻控制 HTTP、授权维护 gate 与心跳接线。

## 2026-09-04 15:32 +0800
- 进度：授权服务层已提交 `1cb50d0`，开始第二阶段采集器运行时基础：为 gotd 客户端增加仅使用现有 session 的无交互运行入口，并将来源引用拆成不入群的预解析和确认后入群两步；随后把该能力接入常驻控制 HTTP、授权维护 gate 和心跳。旧 `-mode run` 不再依赖 stdin，页面化授权成为正常路径。
- 影响文件：预计修改 `internal/telegram/client.go`、`internal/telegram/gotd_client.go` 及测试，后续修改 `cmd/telegram-ingestor/`、`internal/config/`、`.env.example`、Compose、`CONTEXT.md`、`plan.md`；继续排除用户既有 `docs/examples/`。
- 验证：先建立无网络的客户端状态/引用解析测试，阶段性运行 `GOPROXY=off go test ./internal/telegram`、`go vet` 和采集器构建；真实 session、私密邀请和在线运行仍在部署环境验证。

## 2026-09-04 15:26 +0800
- 进度：完成页面化 Telegram 授权服务的首个可提交层：单例授权服务将账号元数据、审计、管理员所有权和取消/过期清理与短期 session 分离；首次绑定仅允许手机号，二维码仅允许已有绑定且成功后校验 Telegram 用户 ID。新增 gotd 临时 session adapter，验证码、二次验证密码、二维码 token 均不进入仓储、审计或日志；临时文件在同目录经原子替换提升为正式 session。二维码图片过期独立于授权会话总时限，避免 token 刷新导致授权提前过期。
- 影响文件：新增 `internal/telegram/authorization_service.go`、`internal/telegram/authorization_service_test.go`、`internal/telegram/authorization_session_gotd.go`、`internal/telegram/authorization_session_gotd_test.go`；修改 `internal/telegram/auth_state.go`、`internal/telegram/auth_state_test.go`、`CONTEXT.md`、`plan.md`。
- 验证：`GOPROXY=off go test ./internal/telegram -count=1`、`GOPROXY=off go test -race ./internal/telegram -count=1`、`GOPROXY=off go vet ./internal/telegram`、`git diff --check` 通过；二维码登录、手机号验证码和 session 切换仍需在具备真实 Telegram 凭据的部署环境验收。待提交本层，继续采集器常驻控制端口与运行时 gate。

## 2026-09-04 14:54 +0800
- 进度：已提交 Telegram 管理状态与控制协议基线 `ec96d66`。继续实现页面化授权运行时：采集器常驻内部控制端口、手机号验证码/二次验证、二维码短期图像、临时 session 校验和原子替换，以及 30 秒心跳；之后接入管理 API、来源预解析确认、失败恢复和 Vue 工作区。
- 影响文件：预计新增/修改 `internal/telegram/` 授权服务与 gotd adapter、`cmd/telegram-ingestor/`、`internal/config/`、`internal/handlers/`、`internal/services/`、`admin-web/src/`、`deploy/docker-compose.telegram.yml`、`.env.example`、ADR、`CONTEXT.md`、`plan.md`；继续排除用户既有 `docs/examples/`。
- 验证：每层先补定向单测，阶段性运行 Telegram 相关 Go 测试与 `go vet`；前端阶段运行 `npm run build`；收尾运行差异检查、乱码扫描。真实 Telegram 授权、二维码扫描、私密邀请和 Compose 端到端仍需具备凭据的部署环境验收。

## 2026-09-04 继续 +0800
- 进度：接续 Telegram 管理台控制平面实现。已确认上轮红灯测试进程退出，开始实现 `0039` 管理状态 schema、账号/心跳/授权/审计模型与仓储；随后接入授权状态机、内部控制 HTTP 和管理 API/页面。
- 影响文件：预计新增 `migrations/0039_telegram_management.*.sql`、`internal/models/telegram_management.go`、`internal/repository/telegram_management_repository.go`、`internal/telegram/auth_state.go`、`internal/telegram/control.go` 及后续管理服务、页面和部署配置；保留用户既有 `docs/examples/` 不纳入。
- 验证：已确认 `TestTelegramManagementMigration` 与 `TestAuthorizationStateMachine|TestControlHandler` 按预期红灯；实现后分阶段运行 Go 定向测试、`go vet`、管理端构建、差异检查和乱码扫描。真实 Telegram 凭据与 Docker 端到端验收仍待部署环境。

## 2026-09-03 13:05 +0800
- 进度：开始实现 Telegram 管理台控制平面。第一阶段锁定 `0039` 账号状态、采集器心跳、短期授权元数据和追加式审计表，并建立内部控制协议、常量时间 token 校验、敏感字段脱敏和单例授权状态机的红灯测试；不改变既有 `0038` 来源/媒体表及采集队列语义。
- 影响文件：预计新增 `migrations/0039_telegram_management.*.sql`、`internal/models/telegram_management.go`、`internal/repository/telegram_management_repository.go`、`internal/telegram/control.go`、`internal/telegram/auth_state.go` 及对应测试；保留用户既有 `docs/examples/` 不纳入。
- 验证：先运行新增定向测试确认因实现缺失而失败；随后按阶段运行 Go 定向测试、`go vet`、管理端构建和差异/乱码检查。真实 Telegram 手机号、二维码、私密邀请和重启恢复继续留待具备凭据与 Docker 的部署机验收。

## 2026-09-03 12:20 +0800
- 进度：用户确认采用 Telegram 管理台全部推荐方案，开始进入实现。新增能力将以 `telegram-ingestor` 独占 session、API 仅经 Docker 内网控制通道转发为边界；引入前向兼容的账号状态/采集器心跳/审计 migration，保留现有来源 API 与队列语义。首次以手机号验证码绑定，二维码仅用于已绑定账号重新授权；高风险操作使用当前管理员密码确认与一次性短期凭据；来源采用预解析后确认、canonical chat ID 去重和来源级失败恢复。
- 影响文件：预计新增 `migrations/0039_telegram_management.*.sql`、`docs/adr/0026-telegram-ingestor-control-plane.md`、Telegram 控制/管理 service 与测试；修改 `internal/telegram/`、`cmd/telegram-ingestor/`、`internal/handlers/`、`internal/repository/`、`internal/config/`、`main.go`、`deploy/docker-compose.telegram.yml`、`admin-web/src/`、`.env.example`、`CONTEXT.md`、`plan.md`。保留用户既有 `docs/examples/` 不纳入。
- 验证：先建立 migration、控制协议、权限/脱敏和页面轮询的红灯测试；实现后运行相关 Go 测试、`go vet`、管理端 `npm run build` 与差异/乱码检查。真实手机号、二维码、私密群组、回填及重启恢复仅能在具备 Telegram 凭据与 Docker 的部署环境验收。

## 2026-09-03 11:57 +0800
- 进度：`grill-with-docs` 第五轮全部采用推荐方案。沿用现有 `admin` 权限；首次绑定、重新授权和私密邀请解析需要管理员密码确认及页面二次确认；授权会话全局单例且发起者独占秘密提交；二维码只返回短期图像；重新授权有限排空现有下载/导入；账号、采集器、来源状态分层；首期限定群组/超级群组/频道、预解析短期有效、无自定义别名；审计保留一年；普通状态 5 秒、授权状态 2 秒轮询且不重入。
- 影响文件：`CONTEXT.md`、`plan.md`；当前仅记录领域术语和设计共识，未修改运行时代码、接口或管理端页面。
- 验证：待最后一轮确认页面字段、接口响应、危险操作文案和端到端验收清单；用户确认共享理解前不进入实现。

> 2026-08-11 压缩整理版：按用户要求删除纯部署、推送、重启、健康检查和镜像同步流水；将同一事项的访谈、开始、红灯、实现、复核、待提交等过程记录合并为最终有效结论。历史精确差异与验证细节以 Git 提交、`CONTEXT.md`、ADR 和 `tasks/*/DONE.md` 为准。后续仍按反向时间顺序在顶部追加计划与进度。

## 2026-09-03 11:36 +0800
- 进度：`grill-with-docs` Telegram 管理台设计访谈完成前三轮。用户确认采用完整页面化管理、单个系统 Telegram 采集账号、固定导入归属用户、添加来源前确认并自动历史回填、暂停/恢复/重新回填、失败恢复和轮询状态；新增二维码授权，但首次绑定仍要求手机号验证码，二维码只用于重新授权或恢复。页面不编辑部署级 API ID/hash、手机号或服务生命周期；验证码和二次验证密码属于短期授权输入，不持久化。二维码重新授权必须校验首次绑定的 Telegram 用户 ID；新 session 仅在校验成功后替换旧 session。来源先预解析再确认加入、按 canonical chat ID 去重，采集器运行状态通过心跳观测，页面不启动容器。
- 影响文件：`CONTEXT.md`、`plan.md`；当前仅记录领域术语与设计共识，未修改运行时代码、接口或管理端页面。
- 验证：已核对现有 Vue 管理端、管理员认证、Telegram gotd 客户端和二维码 API 能力；待继续完成登录状态机、来源生命周期、错误恢复和页面验收边界访谈，用户确认共享理解前不进入实现。

## 2026-09-03 11:52 +0800
- 进度：`grill-with-docs` 第四轮完成。用户确认 API 通过仅内部可达的采集器控制通道转发授权交互；新增单例 Telegram 账号状态元数据与追加式管理审计；私密邀请 token 解析后丢弃；采集器以 30 秒心跳、90 秒超时提供结构化运行状态；管理台 PC 优先并保证窄视口无溢出，不展示原始采集器日志。
- 影响文件：`CONTEXT.md`、`plan.md`；当前仅补充领域语言和设计进度，未修改运行时代码、接口或管理端页面。
- 验证：已核对现有 Compose session 挂载边界、Telegram 客户端 QR 能力和管理端路由/日志现状；待继续确认控制通道认证、管理员权限、审计保留和异常恢复细节，用户确认共享理解前不进入实现。

## 2026-09-02 21:47 +0800
- 进度：Task 7 自动实现与仓库内验收完成。部署契约覆盖统一镜像、三服务共享路径、session 隔离、非 root 运行、容器服务名连接、固定容器端口、敏感构建上下文排除和手册必备操作；最终包级测试还发现并修复 Task 1 测试行扫描器缺少 Go `int` 目标支持的问题，生产仓储逻辑未改。
- 影响文件：`.dockerignore`、`.gitignore`、`.env.example`、`deploy/video-server.Dockerfile`、`deploy/docker-compose.telegram.yml`、`deploy/telegram_deploy_test.go`、`docs/telegram-video-ingestion.md`、`CONTEXT.md`、`internal/repository/telegram_repository_test.go`、`plan.md`；提交时明确排除用户既有 `docs/examples/`。
- 验证：`go test ./deploy ./internal/repository -count=1`、计划包集与全仓测试在跳过既有 `TestParseTVAPKMetadataParsesReleaseAPK` 后通过；`go vet ./...`、两个 `CGO_ENABLED=0 GOOS=linux go build`、`git diff --check`、U+FFFD 扫描通过。未跳过时计划包集和 `go test ./... -count=1` 仅因既有 TV APK 实际 version code `144`、断言仍为 `121` 失败。当前机器没有 `docker` 命令，故 `docker compose ... config`、镜像实际构建和测试群组登录/回填/重启/实时采集需在 OrbStack 部署机按运行手册执行，未冒充已验证。

## 2026-09-02 18:41 +0800
- 进度：Task 7 核心实现完成。新增 Go 1.22 多阶段镜像和三服务 Compose，统一共享媒体/暂存路径并隔离个人 session；Compose 同步透传既有 API/worker 的外部服务配置，避免容器部署丢失原有能力；补齐中文运维手册和 Telegram 长期架构约定。Dockerfile 只复制 Go 构建必需源码，`.dockerignore` 进一步阻止本地 `.env`、session 和媒体目录进入构建上下文。
- 影响文件：`.dockerignore`、`.gitignore`、`deploy/video-server.Dockerfile`、`deploy/docker-compose.telegram.yml`、`deploy/telegram_deploy_test.go`、`docs/telegram-video-ingestion.md`、`.env.example`、`CONTEXT.md`、`internal/repository/telegram_repository_test.go`、`plan.md`；保留用户既有 `docs/examples/` 未跟踪内容。
- 验证：`go test ./deploy -count=1`、`git diff --check` 通过，目标文件 U+FFFD 扫描无输出；本机缺少 `docker` 命令，Compose CLI 解析和真实 Telegram 测试待最终验收时如实记录。

## 2026-09-02 18:27 +0800
- 进度：Task 7 部署契约红灯已建立，覆盖三服务统一镜像/共享挂载、session 仅由非 root 采集器挂载、`ffmpeg`/`ffprobe`、采集器 `-mode run` 和 Telegram 环境变量完整性。
- 影响文件：`deploy/telegram_deploy_test.go`、`plan.md`。
- 验证：`go test ./deploy -count=1` 按预期失败，原因仅为 `deploy/docker-compose.telegram.yml`、`deploy/video-server.Dockerfile` 和三个宿主挂载变量尚未实现。

## 2026-09-02 18:24 +0800
- 进度：进入 Task 7。开始建立 OrbStack 部署契约测试，并补齐统一应用镜像、三服务 Compose、Telegram 一次性登录与日常运维手册；三个应用服务共享媒体和上传暂存容器路径，个人 session 仅由非 root 采集器持有。
- 影响文件：预计新增 `deploy/video-server.Dockerfile`、`deploy/docker-compose.telegram.yml`、`deploy/telegram_deploy_test.go`、`docs/telegram-video-ingestion.md`，修改 `.env.example`、`CONTEXT.md`、`plan.md`；保留用户既有 `docs/examples/`，不修改 Android 工程。
- 验证：先运行 `go test ./deploy -count=1` 确认部署契约红灯；实现后执行 Task 7 定向测试、全量 Go 测试、`go vet ./...`、Compose 配置解析、差异及乱码检查。

## 2026-09-02 18:14 +0800
- 进度：Task 6 完成。管理员接口已覆盖来源列表、新增、暂停、恢复、重新回填和进度查询；新增来源统一保存规范化 `chat_ref`，恢复保留游标，重新回填清零游标，控制任务异步投递。
- 影响文件：`internal/services/telegram_source.go`、`internal/services/telegram_source_test.go`、`internal/handlers/admin_telegram.go`、`internal/handlers/admin_telegram_test.go`、`internal/handlers/router.go`、`main.go`、`plan.md`；未纳入用户既有 `docs/examples/`。
- 验证：Task 6 定向测试、handler 全量测试、`go vet` 和主程序构建通过；待提交 `增加 Telegram 群组管理接口`。

## 2026-09-02 18:02 +0800
- 进度：进入 Task 6。按已批准计划实现 Telegram 来源管理服务和管理员 API；HTTP 请求只更新 PostgreSQL 状态并投递 control 任务，群组解析与历史扫描继续由独立采集器执行。
- 影响文件：`internal/services/telegram_source.go`、`internal/services/telegram_source_test.go`、`internal/handlers/admin_telegram.go`、`internal/handlers/admin_telegram_test.go`、`internal/handlers/router.go`、`main.go`、`plan.md`；保留用户既有 `docs/examples/`。
- 验证：`go test ./internal/services ./internal/handlers -run 'TestAdminTelegram|TestTelegramSource' -count=1` 已按预期红灯，待实现后复跑定向测试、`go vet` 和主入口构建。

## 2026-09-02 17:51 +0800
- 进度：Task 5 完成。补齐暂停来源的 claim 前检查、超时下载/导入记录恢复、下载并发限制、转码与下载双重 reconcile，并新增独立 `telegram-ingestor` 的登录/运行入口；实时与回填队列按 `10:1` 权重消费。
- 影响文件：`internal/services/telegram_ingestion.go`、`internal/services/telegram_ingestion_test.go`、`internal/services/upload.go`、`internal/repository/telegram_repository.go`、`internal/queue/telegram_processor.go`、`internal/queue/telegram_processor_test.go`、`cmd/telegram-ingestor/main.go`、`cmd/telegram-ingestor/main_test.go`、`plan.md`；保留用户既有 `docs/examples/` 未跟踪内容。
- 验证：`go test ./internal/services ./internal/queue -run 'TestTelegram(Ingestion|Processor)' -count=1`、`go test ./cmd/telegram-ingestor ./internal/services ./internal/queue ./internal/telegram -run 'TestTelegram' -count=1`、`go vet ./internal/services ./internal/queue ./internal/telegram ./cmd/telegram-ingestor`、`go build ./cmd/telegram-ingestor` 通过；Task 5 包级测试仅因既有 `TestParseTVAPKMetadataParsesReleaseAPK` 断言 `121` 与当前 APK 实际版本 `144` 不一致而失败。
- 提交：待提交 `实现 Telegram 视频采集与回填`，随后进入 Task 6 管理 API。

## 2026-09-02 16:31 +0800
- 进度：进入 Task 5。开始建立 Telegram 来源同步、下载处理、三层幂等和转码补偿的服务/队列处理器边界；独立采集器入口继续保持与现有 `server`/`worker` 入口隔离。
- 影响文件：预计新增 `internal/services/telegram_ingestion.go`、`internal/services/telegram_ingestion_test.go`、`internal/queue/telegram_processor.go`、`internal/queue/telegram_processor_test.go`、`cmd/telegram-ingestor/main.go`，必要时最小修改 `main.go` 与本记录；保留用户既有 `docs/examples/`，不修改 Android 工程。
- 验证：先运行 `go test ./internal/services ./internal/queue -run 'TestTelegram(Ingestion|Processor)' -count=1` 验证红灯，再按 Task 5 完成定向测试、`go vet` 和入口构建。

## 2026-09-02 16:18 +0800
- 进度：Task 4 完成。固定 `github.com/gotd/td v0.99.2`，封装个人账号 session、chat 解析、历史分页、实时订阅、消息刷新、document 流式下载和 FloodWait 错误；元数据构造规则已覆盖 caption 标题与文件名回退。
- 影响文件：`internal/telegram/client.go`、`internal/telegram/client_test.go`、`internal/telegram/gotd_client.go`、`internal/services/telegram_metadata.go`、`internal/services/telegram_metadata_test.go`、`go.mod`、`go.sum`、`plan.md`；未纳入用户既有 `docs/examples/`。
- 验证：`go test ./internal/telegram ./internal/services -count=1`、`go vet ./internal/telegram ./internal/services`、`gofmt -d`、`git diff --check` 通过；准备精确提交 Task 4。

## 2026-09-02 16:00 +0800
- 进度：进入 Task 4。接口、FloodWait 包装类型和 Telegram 元数据测试已建立；待固定 `github.com/gotd/td` 稳定版本并实现个人账号 session、群组解析、历史分页、实时消息订阅、消息刷新和 document 流式下载适配器。
- 影响文件：`internal/telegram/client.go`、`internal/telegram/client_test.go`、`internal/telegram/gotd_client.go`、`internal/services/telegram_metadata.go`、`internal/services/telegram_metadata_test.go`、`go.mod`、`go.sum`、`plan.md`；保留 `docs/examples/` 未跟踪内容，不修改 Android 工程。
- 验证：现有 `go test ./internal/telegram ./internal/services -run 'Test(Client|BuildTelegramVideoMetadata)' -count=1` 待适配器完成后复跑；随后执行 `go vet`、竞态定向测试和提交前差异/乱码检查。

## 2026-09-02 15:47 +0800
- 进度：Task 3 完成。抽取 `UploadService` 的本地文件保存核心；手动上传保留重复时刷新可替换原片路径的既有语义，`SaveImportedFile` 在重复内容时不写入临时导入路径，并覆盖 hash 竞态分支。
- 影响文件：`internal/services/upload.go`、`internal/services/upload_test.go`、`internal/services/import_file.go`、`internal/services/import_file_test.go`、`plan.md`。
- 验证：`go test ./internal/services -run 'TestSaveImportedFile|TestShouldUpdateExistingVideoOriginalPath|TestShouldRefreshExistingVideoOriginalPath|TestPredictedUploadStatus' -count=1`、`go vet ./internal/services`、`git diff --check` 通过；完整 `go test ./internal/services -count=1` 仅受既有 TV APK 测试版本断言 `144 != 121` 失败，未涉及本次代码。

## 2026-09-02 15:41 +0800
- 进度：Task 2 完成。新增 Telegram API ID/hash、电话、session、导入归属用户、实时/历史/控制队列及下载限流配置；`Load` 保持 Telegram 配置可选，`ValidateTelegramIngestor` 单独校验采集器凭据、UUID 和并发边界；新增仅携带 UUID 的 Asynq 采集任务和默认队列。
- 影响文件：`internal/config/config.go`、`internal/config/config_test.go`、`internal/queue/telegram_tasks.go`、`internal/queue/telegram_tasks_test.go`、`.env.example`、`plan.md`。
- 验证：`go test ./internal/config ./internal/queue -run 'Test(LoadIncludesTelegram|LoadDefaultsTelegram|ValidateTelegram|TelegramTask|NewTelegram)' -count=1`、`go test ./internal/config ./internal/queue -count=1`、`go vet ./internal/config ./internal/queue`、`git diff --check` 均通过；待提交 `增加 Telegram 配置与采集队列`。

## 2026-09-02 15:24 +0800
- 进度：根据 `docs/superpowers/plans/2026-09-02-telegram-video-ingestion.md` 开始实现 Telegram 指定群组视频采集、历史回填和管理 API。当前进入 Task 1，先建立可回滚 migration、来源/媒体模型和仓储边界；保持个人 MTProto session 独占、短视频导入、三层幂等及队列/数据库状态分工。
- 影响文件：预计涉及 `migrations/0038_*`、`internal/models/telegram.go`、`internal/repository/telegram_*`、`internal/config`、`internal/queue`、`internal/services`、`internal/telegram`、`internal/handlers`、`cmd/telegram-ingestor`、`deploy`、`docs/telegram-video-ingestion.md`、`CONTEXT.md`、`plan.md`；保留既有 `docs/examples/` 和其它工作区差异，不修改 Android 工程。
- 验证：待按 Task 1 至 Task 7 逐项执行定向测试、`go vet`、构建、迁移/Compose 静态检查及最终全量验证；每个任务完成后独立使用中文提交。

## 2026-09-02 15:32 +0800
- 进度：Task 1 完成。新增 `0038` Telegram 来源/媒体 migration 及可回滚 down migration，建立来源、消息、document ID、SHA-256、导入/转码状态、重试字段和索引；新增模型与 VideoRepository 仓储边界，支持消息幂等登记、同事务游标推进、行锁 claim、部分更新、转码补偿查询和状态统计。
- 影响文件：`migrations/0038_telegram_video_ingestion.up.sql`、`migrations/0038_telegram_video_ingestion.down.sql`、`internal/models/telegram.go`、`internal/repository/telegram_repository.go`、`internal/repository/telegram_repository_test.go`、`internal/repository/migrations_test.go`、`plan.md`。
- 验证：`go test ./internal/repository -run 'TestTelegram|Test.*Migration' -count=1`、`go test ./internal/repository -count=1`、`go vet ./internal/repository`、`git diff --check` 均通过；待提交 `新增 Telegram 采集状态模型`。

## 2026-09-02
- 进度：完成 Telegram 指定群组视频采集与全部历史回填的设计确认，生成实现计划 `docs/superpowers/plans/2026-09-02-telegram-video-ingestion.md`。方案固定多群组数据库来源、实时/历史独立下载队列、`(source_id,message_id)` + Telegram document ID + `SHA-256/文件大小` 三层幂等、短视频导入及转码投递补偿；尚未修改业务代码。
- 影响文件：`docs/superpowers/specs/2026-09-02-telegram-video-ingestion-design.md`、`docs/superpowers/plans/2026-09-02-telegram-video-ingestion.md`、`plan.md`；不修改 Android/TV 版本号。设计提交为 `b187a8e`，实现计划待确认执行方式。
- 验证：设计文档自检通过；计划完成占位词、接口一致性和 `git diff --check` 检查，待用户选择按任务执行方式后进入实现。

## 2026-08-14 09:25 +0800
- 进度：论坛资源改动完成提交前复核，代码、测试、接口契约、ADR 与长期上下文一致；提交仅纳入本任务文件及本任务 `plan.md` 记录，保留既有历史重抓记录和 `docs/examples/` 工作区内容。
- 影响文件：本任务文件同 09:24 记录；不修改 Android/TV 版本号。
- 验证：`git diff --check`、Go 格式检查及本任务中文文件 U+FFFD 扫描通过，暂存后继续核对 staged diff 并提交。

## 2026-08-14 09:24 +0800
- 进度：论坛资源标题搜索、受限帖子展示及保留规则实现完成。管理员列表接口新增最多 200 字符的标题字面子串查询，投影纳入并标记 `restricted + included`；有效 Hermes `discover` 触发的 30 天清理现在保护当前 `pending` 与 `restricted`，其余无资源旧帖规则不变。管理端采用独立搜索草稿和显式提交，刷新/翻页保留已提交查询，清空恢复完整列表；长期契约已同步至 `CONTEXT.md` 与 ADR-0025。
- 影响文件：`internal/models/hermes_forum.go`、`internal/handlers/hermes_forum.go`、`internal/handlers/hermes_forum_test.go`、`internal/services/hermes_forum.go`、`internal/services/hermes_forum_test.go`、`internal/repository/hermes_forum_repository.go`、`internal/repository/hermes_forum_repository_test.go`、`internal/repository/hermes_forum_repository_integration_test.go`、`admin-web/src/api/admin.spec.js`、`admin-web/src/views/ForumPostList.vue`、`admin-web/src/views/ForumPostList.spec.js`、`CONTEXT.md`、`docs/adr/0021-admin-forum-resource-list.md`、`docs/adr/0023-hermes-resource-aware-retention.md`、`docs/adr/0025-admin-forum-restricted-search-retention.md`、`plan.md`；不修改 Android/TV 版本号，不纳入既有 `docs/examples/` 与无关 `plan.md` 记录。
- 验证：论坛定向 Go 测试与对应 `-race` 通过，`go vet ./...` 通过；管理端定向 36 项、全量 705 项测试及 `npm run build` 通过；浏览器桌面与 390px 视口验证搜索提交、空态、清空恢复、受限标记、容器滚动及控制台均通过。PostgreSQL 集成测试因未设置 `HERMES_TEST_DATABASE_URL` 按既有机制跳过，`golangci-lint` 本机未安装；`go test ./... -count=1` 的无关 TV APK 固件版本 144/旧断言 121 失败，整包 `-race` 的无关并行 Gin `SetMode` 基线竞态仍存在。待执行提交前差异、乱码与暂存范围检查。

## 2026-08-14 09:12 +0800
- 进度：论坛资源标题搜索与受限帖子展示/保留红灯已建立。Go 定向测试因旧代码缺少搜索参数、受限状态字段、查询构造及超长错误类型而按预期编译失败；管理端定向测试 36 项中 4 项按预期失败，覆盖搜索控件与提交状态、受限标记和搜索空态，API 请求包装既有测试保持通过。
- 影响文件：`internal/handlers/hermes_forum_test.go`、`internal/services/hermes_forum_test.go`、`internal/repository/hermes_forum_repository_test.go`、`admin-web/src/api/admin.spec.js`、`admin-web/src/views/ForumPostList.spec.js`、`plan.md`。
- 验证：红灯命令为 `go test ./internal/handlers ./internal/services ./internal/repository -run 'TestAdminForumPosts|TestHermesForumService(ListsAdminReadModel|RejectsLongAdminSearchQuery)|TestBuildAdminForumPostListSQL|TestDiscoverForumPostsCleanup' -count=1` 与 `npm test -- --run src/api/admin.spec.js src/views/ForumPostList.spec.js`；待实现后复跑转绿。

## 2026-08-14 09:08 +0800
- 进度：用户确认 PC 管理端论坛资源完整方案，进入实现。列表新增服务端标题字面子串搜索并展示 `restricted + included`，标题旁标记“受限”；当前为 `pending` 或 `restricted` 的记录不再参与 30 天无资源清理，豁免仅跟随当前状态，不恢复已删除历史。先补 Handler、Service、Repository 与 Vue 页面红灯测试，再做最小实现。
- 影响文件：预计涉及 `internal/models/hermes_forum.go`、`internal/handlers/hermes_forum*`、`internal/services/hermes_forum*`、`internal/repository/hermes_forum*`、`admin-web/src/api/admin.spec.js`、`admin-web/src/views/ForumPostList*`、`CONTEXT.md`、`docs/adr/0021-admin-forum-resource-list.md`、`docs/adr/0023-hermes-resource-aware-retention.md`、`docs/adr/0025-admin-forum-restricted-search-retention.md`、`plan.md`；不修改 Android/TV 版本号。
- 验证：待执行后端定向红灯与回归、`go test ./... -count=1`、`go test -race` 定向包、`go vet ./...`、管理端定向与全量 Vitest、`npm run build`、页面桌面/窄视口检查、`git diff --check` 与中文乱码扫描。

## 2026-08-13 17:24 +0800
- 进度：中国行政区划地图生产解析故障修复完成。Go 管理端静态服务现在于 SPA 回退前原样提供 `/admin/china-map/**` 下的 `.json` 与 `.geojson`，设置正确 MIME 和每次复验缓存策略；缺失、越界或非允许扩展统一 404，不再返回 `index.html`。
- 影响文件：`internal/handlers/router.go`、`internal/handlers/admin_static_test.go`、`CONTEXT.md`、`plan.md`；无关 Hermes 记录与 `docs/examples/115LocalNatManager/` 不纳入提交。
- 验证：静态路由红灯已复现并转绿；`go test ./internal/handlers -count=1`、定向 `-race`、`go vet ./...`、`go build ./...`、管理端 46 个文件 704/704、`npm run build`、`npm run china-map:validate`、差异/乱码/控制字符检查通过。`go test ./... -count=1` 仅有既有 TV release APK 元数据漂移失败：产物 `versionCode=144`，测试仍期望 `121`，未修改无关 TV 产物或测试。待提交、推送部署机并按生产 JSON/GeoJSON 响应和浏览器地图加载复验。

## 2026-08-13 17:19 +0800
- 进度：修复中国行政区划地图部署后数据解析失败。生产取证确认 `/admin/china-map/catalog.json` 与 `manifest.json` 被 Go 管理端静态服务错误回退为 `index.html`；先补后端红灯测试，再为地图 JSON/GeoJSON 增加受路径边界保护的静态文件服务，缺失文件保持 404，不得伪装成 SPA 页面。
- 影响文件：`internal/handlers/router.go`、`internal/handlers/admin_static_test.go`、`CONTEXT.md`、`plan.md`。
- 验证：待执行后端定向测试、全量 Go 测试与 `go vet ./...`、管理端构建/地图校验、生产响应 Content-Type/正文及浏览器地图加载复验；完成后提交并推送部署机。

## 2026-08-13 15:32 +0800
- 进度：中国行政区划地图完成提交前收口。启动数据明确为目录与清单必需、南海诸岛附图可选，附图加载失败不阻塞主地图；地图信息弹层补齐打开后聚焦、Tab 焦点约束、Esc 关闭和触发按钮焦点恢复。无关 Hermes 记录与 `docs/examples/115LocalNatManager/` 保留在工作区，不纳入本次提交。
- 影响文件：`admin-web/src/views/ToolboxChinaMap.vue`、`admin-web/src/views/chinaMap.data.js`、对应测试、地图功能既有代码与快照、`CONTEXT.md`、`plan.md`。
- 验证：定向回归 19/19、全量 Vitest 46 个文件 704/704、`npm run build`、`npm run china-map:validate` 和浏览器控制台检查通过；1024×768 实测画布与视口同为 1024×768、画布像素非空、悬浮控件无重叠，弹层焦点闭环正常；模拟 `CN-63` 图层首次网络失败时保留全国地图，点击重试后恢复“中国 / 青海省”。构建仅有项目既有的大包体积警告。

## 2026-08-13 15:22 +0800
- 进度：中国行政区划地图完成代码、数据和浏览器收尾。新页面作为 `/toolbox/china-map` 管理员认证独立工作区接入工具箱，画布覆盖完整视口；支持全国、省、地、县可变层级钻取、末级高亮、全局搜索、URL/历史恢复、缩放复位、错误重试、数据说明及不可交互南海诸岛附图。正式提交固定 OSM 时间点的 34 个省级范围与港澳台分层快照，并补齐生成、完整性校验、语义色门禁、首屏返回状态和窄屏按钮可访问性。
- 影响文件：`admin-web/package*.json`、`admin-web/src/App.vue`、`admin-web/src/assets/theme.css`、`admin-web/src/router/*`、`admin-web/src/views/Toolbox.vue`、`admin-web/src/views/ToolboxChinaMap.vue`、地图 helper/loader 与测试、`admin-web/scripts/china-map/*`、`admin-web/public/china-map/*`、`docs/adr/0024-admin-china-administrative-map-data.md`、`CONTEXT.md`、`plan.md`。
- 验证：定向 Precision Ops 门禁 227/227、地图与工具箱回归 20/20、全量 Vitest 702/702、`npm run build`、`npm run china-map:validate`、`git diff --check`、U+FFFD 与控制字符扫描均通过；数据门禁为 3631 个区域、34 个省级范围、3245 个末级区域、386 个图层、3630 个面要素。Chrome 验收覆盖 1440×900 与 375×812：画布非空且等于视口，控件无重叠，搜索“乌丘”可定位并恢复完整路径，URL/浏览器后退正常，控制台无报错；无关 Hermes 记录与 `docs/examples/` 不纳入本次提交。最终全量复验与独立审阅待提交前完成。

## 2026-08-13 14:57 +0800
- 进度：中国行政区划地图主体与正式数据已完成，收尾复现全量测试剩余的 5 个 Precision Ops 门禁失败：新视图尚未登记到独立页面边界、工具箱数量仍锁定为 5，以及地图视图存在直接颜色、3 处常驻面板阴影和 2 处直接百分比圆角。按现有门禁修复页面和接入清单，不放宽审计规则。
- 影响文件：`admin-web/src/assets/theme.css`、`admin-web/src/views/ToolboxChinaMap.vue`、`admin-web/src/views/precisionOpsRollout.spec.js`、`plan.md`。
- 验证：定向 `npm test -- --run src/views/precisionOpsAudit.spec.js src/views/precisionOpsRollout.spec.js` 已按预期出现 5 项红灯；待重跑定向与全量测试、管理端构建、地图数据校验和浏览器多视口验收。

## 2026-08-13 10:18 +0800
- 进度：用户确认中国行政区划地图完整方案，进入管理端实现。采用现有 Vue 3、Vue Router、ECharts 与 Element Plus；新增 `/toolbox/china-map` 认证独立路由和工具箱新标签页入口，页面保持无 shell 且地图占满视口。实现按静态索引与父级拆分 GeoJSON 契约分离层级、搜索、URL 恢复、缓存和错误处理，并先补红灯测试；正式数据只接受许可与来源可追溯的快照，不把临时无许可证样本纳入仓库。
- 影响文件：预计涉及 `admin-web/src/views/Toolbox.vue`、`admin-web/src/views/ToolboxChinaMap.vue`、地图 helper/测试、`admin-web/src/router/*`、`admin-web/public/china-map/*`、数据构建脚本与说明、`CONTEXT.md`、ADR-0024、`plan.md`。
- 验证：待执行管理端定向 Vitest、全量 `npm test`、`npm run build`、数据完整性校验、`git diff --check`、中文乱码扫描，以及 1024/1440/窄视口浏览器截图核验。

## 2026-08-13 09:42 +0800
- 进度：开始处理 Hermes 权限误判修复后的历史重抓。目标为 `source=sehuatang` 且 `inspection_status=restricted` 的最终帖子；先只读统计并按旧权限误判、已有资源和真实登录/验证受限分类，再备份数据库行、资源行、Hermes 任务定义和相关状态，暂停新帖与历史补漏调度后逐条执行 `discover -> cdp_fetch -> enrich_thread -> inspection`。仅新发现资源的帖子允许产生通知，避免重复投递。
- 影响文件：`plan.md`；运行时目标为远程 Hermes Forum API、PostgreSQL、`~/.hermes/cron/jobs.json` 与 `~/.hermes/state/`，不修改 Android/TV 版本号。
- 验证：待完成 restricted 统计、备份完整性、重抓结果、通知队列清理及调度恢复核对。

## 2026-08-13 09:50 +0800
- 进度：按用户确认改用状态机恢复方案：将 `source=sehuatang` 的 150 条 `restricted` 终态重置为 `pending`，保留帖子身份和观察时间，清空旧检查结论与指纹；恢复两个论坛 cron，让其按既有 `discover -> inspection` 流程重抓。由于历史补漏游标可能已越过旧页，重置后核对并在必要时把明确候选加入持久队列。
- 影响文件：`plan.md`；运行时目标为远程 `collected_forum_posts` / `collected_forum_post_resources`、Hermes 任务定义和补漏队列。
- 验证：待执行事务行数与约束核对、cron 入队/检查进度、资源结果、重复通知防护及任务恢复状态检查。

## 2026-08-13 09:31 +0800
- 进度：修复 Hermes 将附件提示“阅读权限: 10”误判为整页权限门禁的问题。外部活动脚本 `~/.hermes/scripts/watch_sehuatang_forum95.py` 仅移除 `is_blocked_or_permission_text()` 中的裸“阅读权限”词项，保留明确的“需要阅读权限”“阅读权限高于”“本帖隐藏的内容需要”及登录/验证门禁；已生成可回滚备份 `~/.hermes/scripts/watch_sehuatang_forum95.py.pre-attachment-permission-fix-20260813-0920`。
- 影响文件：外部 Hermes 脚本及其回滚备份；仓库仅追加 `CONTEXT.md`、`docs/adr/0020-hermes-forum-post-ingestion.md`、`plan.md`，既有 `docs/adr/0024-admin-china-administrative-map-data.md` 与 `docs/examples/` 不纳入。
- 验证：临时回归 `/tmp/hermes_attachment_regression_test.py` 修改前按预期红灯，修改后通过；Hermes venv `py_compile` 通过；真实 CDP 页面和 `/tmp/hermes-2526602-cdp.json` 均确认正文含“阅读权限: 10”时 `cdp_fetch()` 为 `ok=true`，`extract_attachments()` 返回 `mod=attachment` 链接；09:21 新帖任务保持 `last_status=ok`。只读数据库核对显示 `tid=2526602` 当前历史终态仍为 `restricted/included`、附件数 0；根据检查结果不可覆盖约束，本次不直接改写记录、不补发通知，待明确授权后另行走可回滚修复流程。

## 2026-08-11 16:42 +0800
- 进度：`grill-with-docs` 数据治理轮全部采用推荐方案。行政边界以固定版本 OpenStreetMap 快照为几何来源，结合可追溯公开中文行政区目录离线规范化并生成分层 GeoJSON；生成数据遵守 ODbL 归属和相同方式共享要求，页面运行时不访问第三方地图服务。区域统一使用仓库稳定 `region_code` 作为“区划标识”，来源行政编码另存且允许为空。数据构建对完整省级范围与港澳台、父子闭合、标识唯一、中文名、有效几何和末级可达实行失败即停止门禁；快照只允许人工触发、审核差异后随管理端版本发布。新增 ADR-0024 固化该难以逆转的数据选择。
- 影响文件：`CONTEXT.md`、`docs/adr/0024-admin-china-administrative-map-data.md`、`plan.md`；生产代码仍未修改。
- 验证：待用户确认完整共同理解后执行文档差异、乱码与术语一致性检查并提交；确认前不进入实现。

## 2026-08-11 15:53 +0800
- 进度：`grill-with-docs` 第三轮全部采用推荐方案。静态行政区划按父级编码拆分并逐层懒加载；切层时保留旧图和轻量加载反馈，数据失败保留上一层并提供重试/返回；县级浮层只显示名称、完整路径和编码；搜索支持即时候选、键盘选择、回车定位和无结果反馈；全国视图包含不参与钻取的南海诸岛附图；层级动画为 200–260ms 且尊重减弱动效；数据来源、版本和许可放入按需地图信息浮层；缓存仅使用静态资源 HTTP 缓存与会话内存。
- 影响文件：`CONTEXT.md`、`plan.md`；生产代码仍未修改。
- 验证：数据源核查确认现成数据均有关键缺口：无许可证、离线再分发条款不明确，或虽开放许可但中国县级数据代表年份为 2017、英文名称且无行政区编码。需要最后确认采用可追溯数据构建方案及编码口径。

## 2026-08-11 15:37 +0800
- 进度：`grill-with-docs` 第二轮全部采用推荐方案。县级点击仅高亮并展示完整行政路径；直辖市、港澳台等按真实父子关系使用可变层级；面包屑可跳祖先、地图返回逐级回退、浏览器历史与 URL 行政区编码同步，退出工具箱独立；全局搜索覆盖省/地/县并以完整路径消歧；标签只显示当前层级且碰撞时隐藏、悬停可查；地图沿用管理端中性语义色与暖金选中态，支持滚轮缩放、拖拽、按钮缩放和复位；正式支持不低于 1024px 的 PC，窄窗口只保证基本可用。
- 影响文件：`CONTEXT.md`、`plan.md`；仍未修改管理端生产代码、依赖、路由或 App 版本。
- 验证：行政区划数据来源事实核查重新执行中；待完成加载、异常、数据版本和验收边界的最后一轮访谈。

## 2026-08-11 09:58 +0800
- 进度：`grill-with-docs` 第一轮确认地图定位。页面是只读的完整中国行政区划浏览工具，包含台湾，不承载业务统计、热力、选择、绑定或编辑；按全国省级轮廓 → 地级层级 → 县级行政区逐级进入，“县级行政区”包含市辖区、县级市、自治县、旗等同级单位。行政区划 GeoJSON 随前端版本静态打包，入口位于工具箱并以新标签页打开，地图浮层提供返回、当前位置、搜索、缩放和复位。
- 影响文件：`CONTEXT.md`、`plan.md`；尚未修改 `admin-web` 代码、路由、依赖或 App 版本。
- 验证：已核对管理端现有 ECharts 5.6 依赖与无 shell 工具页路由模式；行政区划数据来源、许可和体积正在核查，待完成后继续访谈与文档静态检查。

## 2026-08-11 09:51 +0800
- 进度：开始规划 PC 管理端中国行政区划地图页面。已确认页面采用 `admin 全屏地图工作区`：无后台 shell，地图画布占满浏览器视口，返回、搜索和层级操作只能以地图浮层呈现；尚未决定地图用途、县级交互、数据新鲜度和入口位置。
- 影响文件：`CONTEXT.md`、`plan.md`；尚未修改 `admin-web` 代码、路由或依赖。
- 验证：待完成需求访谈后执行文档差异、乱码和结构检查。

## 2026-08-11 09:18 +0800
- 进度：完成 `plan.md` 压缩清理，并明确今后纯部署等非开发操作无需写入开发账本。1133 条、5707 行历史流水按事项和月份归并；纯部署记录删除，已完成事项只保留最终结论，未发现仍待验收的任务目录。
- 影响文件：`AGENTS.md`、`plan.md`；既有未跟踪 `docs/examples/` 不纳入。
- 验证：`git diff --check -- AGENTS.md plan.md` 通过；U+FFFD 与 C0/DEL 控制字符扫描无输出；确认 `tasks/` 下 13 个任务目录均有 `DONE.md`；`plan.md` 压缩为 88 行，工作区范围仅含 `AGENTS.md`、`plan.md`，既有未跟踪 `docs/examples/` 未纳入。

## 当前状态

- 当前没有进行中的仓库实现任务；`tasks/` 下现有 13 个任务目录均已有 `DONE.md`。
- 最近一次功能提交为 `3262790`（修复 Hermes 编辑后资源漏检）。
- 工作区既有未跟踪 `docs/examples/` 不属于本次清理范围。

## 2026-08-09：Hermes 论坛采集可靠性

- 完成编辑后补资源的延迟定稿：标题含 `115` 或 `ed2k` 且首次无资源时保持 `pending`，按 30 分钟、1 小时、2 小时、之后每 6 小时复查；普通空帖立即定稿，历史最终态不追溯重开。7 项隔离回归、脚本编译和真实调度验证通过（`3262790`）。
- 补录漏通知帖子 `tid=3680933`，重新检查后以 `included` 入库 1 个 115 附件并完成单次通知，任务和队列恢复正常（`6fcf4c2`）。
- 修复历史补漏游标停滞：公开列表页的通用权限文案不再误判为访问受限，真实抓取失败不推进游标，空页或无待处理项正常推进；第 1991 页 30 条候选完成处理（`4646a37`）。
- 修复新帖监控遗漏：候选、检查和通知改为可恢复队列，只有明确投递成功才出队；抓取或投递失败非零退出并保留重试，故障恢复和幂等回归通过（`417a6cf`）。

## 2026-08-08：Hermes 队列与保留策略

- 历史补漏改为持久化稳定候选队列，检查成功后才移除，队列清空后才翻页；既有 102 条 `pending` 完成恢复处理，真实调度验证队列可跨批次续跑（`fce95b0`）。
- 论坛记录采用资源感知保留策略：超过 30 天且无附件、无 ED2K 才清理；30 天内记录和有资源的旧记录保留，管理端读取使用同一边界。仓储单测、可选 PostgreSQL 集成测试和 `go vet` 通过（`15e3cc0`）。

## 2026-08-07：TV App 精简

- 新版 TV App 完整移除 IPTV 客户端入口、路由、页面、状态、客户端 API/Repository 和专属资源；后端、管理端、频道数据、旧 APK、通用 LibVLC 与双 ABI 分发继续保留。TV 版本升至 `0.1.145 (145)`，617 项单测和 Debug 双 ABI 构建通过（`87ff990`）。

## 2026-08-06：手机 App 精简

- 手机端移除电影、电视剧入口与专属实现，只允许 `short`、`av` 内容进入列表、详情和播放器；混合来源支持跨页补读，异常旧入口提示不可用并回退。TV 扫码授权、短视频投屏和遥控链路保留。手机版本升至 `0.1.10 (11)`，165 项单测和 Debug 构建通过（`509ba89`）。

## 2026-08-04：论坛资源管理

- 新增管理端论坛资源列表与详情能力，统一展示帖子、附件和 ED2K 资源，并补齐后端读取模型、前端交互、ADR 和领域术语；管理端构建与 Go 定向验证通过（`09875fb`）。
- 完成 Hermes 两阶段论坛采集接口与脚本切换：以 `source + tid` 去重，区分 `dedupe_only`、`pending` 和最终检查态，支持多附件/多 ED2K 与机器 Token 鉴权；历史基线成功导入且重复导入幂等（`0663a8d`、`e07924b`）。

## 2026-08-02：文件大小与管理端标签

- 转码完成后记录主播放文件大小，新增历史回填命令并保持未知值为 `NULL`；服务层、仓储和命令测试通过（`c40e134`、`a82e3f5`）。
- 修复管理端视频标签远程候选，统一已有标签选择与新标签输入语义，管理端构建通过（`5a122cf`）。

## 2026-08-01：转码与资源链路修复

- 修复转码封面流误选、异常媒体流探测、进度假失败、AVC 硬编超长边和源文件兼容等问题；补充 ffmpeg 计划测试与长期兼容约束。
- 收口视频、图片、演员、合集等管理端资源链路的状态反馈、分页、预览与危险操作保护；定向测试和管理端构建通过。

## 2026-07：管理端、TV 与 115 能力

- 完成管理端 Precision Ops 分阶段改造：统一 compact 页面壳、加载/错误/空态、Drawer、分页、状态指示器、危险确认和键盘可达性；修复旧响应覆盖、查询身份错配、窄屏溢出、长文本裁剪等问题。各阶段均以定向测试、全量测试和生产构建收口。
- 完成 TV 首页、海报墙、短视频、长视频详情/播放器、焦点、字幕音轨、软刷新和状态反馈的多轮优化；相关 App 更新均同步递增版本并完成 TV 单测或构建验证。
- 完成 ED2K 下载工作台与 aMule 退役，保留浏览器端 ED2K 链接生成器和已入库成品；数据库历史表保持前向兼容，不再保留运行时代码与部署资产（`3c8fdd6`）。
- 完成 115 开放平台 OAuth/PKCE、令牌刷新、云下载与本地暂存链路设计及实现边界，保持“云下载完成”与“本地落盘/媒体入库”语义分离。
- 完成压缩包导入的编码纠偏、多分组、批量编辑/处理、稳定源路径、删除和去重兼容等能力；后端、管理端和相关文档验证通过。

## 2026-06：播放器、压缩包导入与管理端工具

- TV 长视频播放器完成软准备、软刷新、重试取消、焦点守卫、LibVLC 迁移和音轨/字幕偏好恢复；对应任务均已通过自动化与用户验收并写入 `DONE.md`。
- TV 短视频迁入独立全屏播放页，后续补齐单条失败非阻塞切换、播放提示、返回焦点和导航语义；相关 TV 版本、测试和构建同步更新。
- 压缩包导入完成从上传、扫描、批次详情、分组、编码纠偏到视频/图片处理的完整工作流；错误文本统一为合法 UTF-8，ZIP 编码模式与 RAR/7z 外部解压器边界明确。
- 管理端工具箱完成自适应布局和密码管理简单 CRUD；不引入乐观锁、导入导出、密码生成或额外验证。
- 修复 TV release APK 元数据测试随固件版本漂移、视频稳定源路径、WebP/压缩包处理和管理端页面交互等回归。

## 2026-05：Android/TV 主功能与任务闭环

- 建立独立 Android TV 工程，完成扫码配对、首页分类、搜索、海报墙、长视频/电视剧/IPTV 播放、字幕音轨、断点续播、焦点与遥控交互，并持续按功能更新版本。
- 手机端完成短视频、AV、电视剧、图集、演员详情、搜索、喜欢/收藏、统一播放器和 TV 授权协作等主链路；后续精简边界见 2026-08 记录。
- 后端完成电影/电视剧/AV 转码码率、字幕抽取、播放源、历史记录、刮削与媒体关联等多轮修复。
- 管理端完成演员、合集、图片、视频状态、手动刮削、APK 分发和工具页等能力，并统一分页、反馈与中文文案。
- `tasks/2026-05-23-*`、`tasks/2026-05-24-*`、`tasks/2026-05-25-*`、`tasks/2026-05-26-*` 均已通过对应 `review.md` 和用户验收，完成标记见各目录 `DONE.md`。

## 2026-04：项目基础能力

- 建立 Go 服务、PostgreSQL migration、管理端 Web、上传/分片/秒传、异步刮削、转码任务、签名播放与 Swagger/OpenAPI 基础链路。
- 建立视频、图片、演员、标签、合集、电视剧和 AV 领域模型及管理能力；补齐删除级联、并发竞态、空值扫描、源文件保留和失败恢复。
- 创建手机 Android 首版，完成服务发现、登录、分类、短视频竖滑播放、AV 详情、图集和统一长视频播放器。
- 统一中文 Markdown/界面文案、UTF-8 无乱码、开发脚本、环境文件加载和本地启动约定。

## 历史追溯规则

- 精确实现差异：`git log -- plan.md` 定位对应提交，再用 `git show <commit>` 查看。
- 长期术语与兼容约束：查阅 `CONTEXT.md`。
- 架构取舍：查阅 `docs/adr/`。
- 有 PRD/实现/评审流程的任务：查阅 `tasks/<任务>/prd.md`、`implement.md`、`review.md` 和 `DONE.md`。
- 本文件不再记录纯部署流水；只有部署暴露新的长期兼容约束或未解决阻塞时，才记录结论。
## 2026-09-29 计划：手机端短视频合集支持显式名称搜索
- 进度：需求访谈已确认。仅改手机端短视频合集目录及其后端接口；新增可选 `q` 参数，按名称做去首尾空格、大小写不敏感的字面子串匹配，最多 200 个字符；空词恢复完整目录，搜索提交后从第一页开始，翻页/刷新沿用已提交词；取消置顶能力，不新增字段、管理配置、特殊排序或标注。手机端只保留搜索草稿，显式提交后请求；旧请求响应不得覆盖新查询状态；搜索失败按已有列表/无列表分别反馈。手机端版本按规则升级。
- 影响文件：`internal/handlers/app_short_collection.go`、`internal/services/app.go`、`internal/repository/collection_repository.go`、对应 Go 测试；`android-app/app/src/main/java/com/chee/videos/core/network/ApiService.kt`、`core/repository/VideoRepository.kt`、`feature/shortcollections/ShortCollectionsViewModel.kt`、`ShortCollectionsScreen.kt`、对应测试；`android-app/app/build.gradle.kts`、`CONTEXT.md`。
- 验证：先运行后端与手机端新增定向测试确认红灯，再完成实现；收尾运行 Go 定向测试、`go vet ./...`、手机端 `:app:testDebugUnitTest` 与 `:app:assembleDebug`，并检查乱码、差异和提交范围。

## 2026-09-29 实施：手机端短视频合集支持显式名称搜索
- 进度：后端 `GET /api/v1/short/collections` 接受可选 `q`，服务层按 200 Unicode 字符限制并去首尾空格，仓储层对合集名称执行大小写不敏感字面子串匹配并转义 `%`、`_`、反斜杠；缺省 `q` 保持旧客户端完整目录行为。手机端新增搜索草稿/已提交词、显式按钮与键盘 Search 提交、空词恢复、分页/刷新沿用已提交词、请求代次 latest-wins、搜索空态和错误态；未实现置顶能力。
- 影响文件：`internal/handlers/app_short_collection.go`、`internal/services/app.go`、`internal/repository/collection_repository.go`、`internal/services/app_test.go`、`internal/repository/collection_search_test.go`；`android-app/app/src/main/java/com/chee/videos/core/network/ApiService.kt`、`core/repository/VideoRepository.kt`、`feature/shortcollections/ShortCollectionsViewModel.kt`、`ShortCollectionsScreen.kt`、测试替身与 `ShortCollectionsSearchStateTest.kt`；`android-app/app/build.gradle.kts`、`CONTEXT.md`。
- 验证：新增 Go/Kotlin 定向测试已按 TDD 先红后绿；手机端 `:app:testDebugUnitTest` 通过。Go 受影响包测试中既有 `TestParseTVAPKMetadataParsesReleaseAPK` 仍因仓库当前 APK versionCode 144 与旧断言 121 失败，其余 handlers/repository 测试通过；待执行 `go vet ./...`、Android assemble、乱码与提交前差异检查。

## 2026-09-29 验证：手机端短视频合集搜索
- 进度：实现完成，未增加置顶能力。手机端版本已升级为 `versionCode 13`、`versionName 0.1.12`。
- 验证：`go test ./internal/handlers ./internal/repository -count=1` 通过；`go vet ./...` 通过；`cd android-app && ./gradlew --no-daemon :app:testDebugUnitTest` 通过；`cd android-app && ./gradlew --no-daemon :app:assembleDebug` 通过；本次涉及文件乱码扫描通过，`git diff --check` 待提交前复核。`go test ./internal/services ./internal/repository ./internal/handlers -count=1` 中 services 仍有既有 `TestParseTVAPKMetadataParsesReleaseAPK` 失败（当前 APK versionCode 144、旧断言 121），与本任务无关。

## 2026-10-14 RAR 新版压缩算法回退与错误诊断
- 进度：基于真实 18GB RAR5 报错确认 `7zz 26.03` 不支持 `Method = v6:32M...`；新增 Unsupported Method 错误分类与中文收敛诊断，避免 49 条逐项错误、7zz 横幅或密码误判。RAR/7z 在 7zz 返回该分类时清理半成品并尝试 `unar`/`unrar` 回退，失败保留原始压缩算法不兼容诊断。
- 影响文件：`internal/services/archive_import.go`、`internal/services/archive_import_test.go`、`CONTEXT.md`、`plan.md`。未纳入既有未跟踪目录 `docs/examples/`。
- 验证：`go test ./internal/services -count=1 -run 'TestArchiveCommandError|TestExtractArchive'` 通过；`go test ./internal/services -count=1 -run 'TestArchive|TestExtractArchive|TestScanArchive'` 通过；`git diff --check` 通过。部署机需安装 `unar` 或 `unrar`（`brew install unar`）后重试该批次。

## 2026-10-14 修复失败压缩包无法重试解包
- 进度：定位到前端 `canRetryArchiveExtract` 仅允许 `needs_password` / `needs_encoding`，导致 `failed` 批次既不显示重试按钮也不显示补密码卡片，但后端 `/retry-extract` 本身支持任意非处理中批次。计划将该判定扩展到 `failed`，并让失败批次的说明文案/密码占位按是否可补密区分；补前端契约测试锁定失败批次可重试。
- 影响文件：`admin-web/src/views/ToolboxArchiveImport.vue`、`admin-web/src/views/ToolboxArchiveImport.spec.js`、`plan.md`。
- 验证：`npm test -- --run src/views/ToolboxArchiveImport.spec.js` 通过（31/31）；`npm run build` 通过；`git diff --check` 通过。后端 `/retry-extract` 无需改动；部署机可直接重新解包失败批次。

## 2026-10-14 排查大压缩包上传接口 ERR_EMPTY_RESPONSE
- 进度：部署机日志显示 `/admin/archive-import/upload` 实际返回 HTTP 200，耗时 7m48s/7m44s；`ERR_EMPTY_RESPONSE` 来自浏览器端连接中断，而不是服务端崩溃。上传本身已完成 18GB 落盘、复制与批次入库；卡在同步解压，期间批次状态停在 `uploaded`，无子进程、无磁盘活动、无 CPU，疑似 RAR5 QuickOpen/压缩算法路径在外部解压器启动或等待处卡死。已关闭部署机低功耗模式复测观察。
- 影响文件：暂无代码变更；记录 `plan.md`。
- 验证：检查 server/worker 日志、PostgreSQL 批次状态、进程表、lsof 与 iostat；确认 `/healthz` 正常。后续需把上传后的同步解压改为可观测状态或异步任务，避免浏览器与代理等待长请求。

## 2026-10-14 新增解包中状态约束
- 进度：修复异步解压入队时 `extracting` 违反既有 status check 的问题，新增 migration 0041 扩展 `archive_import_batches_status_check`。部署机迁移、重启和健康检查通过。
- 影响文件：`migrations/0041_archive_import_extracting.up.sql`、`migrations/0041_archive_import_extracting.down.sql`、`plan.md`。
- 验证：`git push deploy master` 触发构建、迁移与 `/healthz OK`。

## 2026-10-14 允许 uploaded 批次重试解压
- 进度：异步解压上线后，历史卡住的批次状态是 `uploaded`，但前端重试入口此前只覆盖 `failed / needs_password / needs_encoding`，导致没有按钮。已把 `uploaded` 纳入 `canRetryArchiveExtract`，并更新契约测试。
- 影响文件：`admin-web/src/views/ToolboxArchiveImport.vue`、`admin-web/src/views/ToolboxArchiveImport.spec.js`、`plan.md`。
- 验证：`npm test -- --run src/views/ToolboxArchiveImport.spec.js` 通过（31/31）。

## 2026-10-14 压缩包导入异步解压
- 进度：按用户确认，把上传与重试后的同步解压改为 asynq `archive:extract` 任务。上传/重试只落盘、清理旧文件并立即返回 `extracting`，worker 执行 `ProcessExtractTask` 完成解包、扫描、统计与失败归档；队列任务 12 小时超时且不自动重试，避免同一 18GB 包反复重解。前端补充 `extracting=解包中` 状态显示。已知全量测试仍仅失败于既有 TV APK 版本夹具 144/121。
- 影响文件：`main.go`、`internal/queue/tasks.go`、`internal/queue/archive_extract.go`、`internal/services/archive_import.go`、`admin-web/src/views/ToolboxArchiveImport.vue`、`plan.md`。
- 验证：`go test ./... -count=1` 除既有 `TestParseTVAPKMetadataParsesReleaseAPK` 外通过；`git diff --check` 通过。待推送部署机后真实验证。
## 2026-10-15 09:25 压缩包解压队列与详情状态

- 变更：压缩包解压任务改用独立 `archive` 队列，worker 增加 `ARCHIVE_EXTRACT_WORKERS=1` 专用并发；批次详情在 `extracting` 状态每 5 秒自动刷新并显示后台解包提示。
- 影响文件：`internal/config/config.go`、`internal/queue/archive_extract.go`、`main.go`、`admin-web/src/views/ToolboxArchiveImport.vue`。
- 验证：`go build ./...`、`go test ./internal/config ./internal/queue`、`admin-web npm run build` 均通过。


## 2026-10-16 09:43 +0800
- 进度：管理端视频列表新增「原始标题」列。原始标题没有独立数据库列，只能从 `videos.metadata` JSONB 派生：刮削链路统一写入 `metadata.title_original`（`withLocalizedScrapeMetadata`，刮削确认/同步时落库），上传/Telegram/压缩包链路不写该键，仅有 `metadata.original_filename`。计划在列表 SQL 用 `metadata->>'title_original'` 带出，无该键时回退显示当前标题（而非空），避免把已等同的标题渲染成空列；同时新增 `original_title` 列设置项、窄屏归为 secondary。
- 影响文件：`internal/models/admin.go`、`internal/repository/admin_repository.go`、`internal/repository/admin_repository_test.go`、`admin-web/src/views/VideoList.vue`、`admin-web/src/views/videoListPage.spec.js`、`CONTEXT.md`、`plan.md`。
- 验证：待执行 `go test ./internal/repository -run 'TestAdminListVideos' -count=1`、`go vet ./internal/repository ./internal/models`、`npm test -- --run src/views/videoListPage.spec.js`、`npm run build`、`git diff --check`、乱码扫描。

## 2026-10-16 09:55 +0800
- 进度：管理端视频列表「原始标题」列完成。后端 `AdminVideoListItem` 新增 `OriginalTitle`，`AdminListVideos` 在既有列表 SQL 内以 `COALESCE(v.metadata->>'title_original','')` 带出，无需新增列或迁移；前端新增 `original_title` 列（默认可见、窄屏归为 secondary、可经列设置隐藏），取值 helper `videoOriginalTitle` 按 `original_title` → `metadata.title_original` → 当前标题回退，上传/Telegram/压缩包等未写原始标题的视频退化为当前标题而非空值。历史用户列设置的 localStorage 版本号从 `2` 提到 `3`，升级时补齐 `duration` 与 `original_title`。
- 影响文件：`internal/models/admin.go`、`internal/repository/admin_repository.go`、`internal/repository/admin_repository_test.go`、`admin-web/src/views/VideoList.vue`、`admin-web/src/views/videoList.helpers.js`、`admin-web/src/views/videoList.helpers.spec.js`、`admin-web/src/views/videoListPage.spec.js`、`CONTEXT.md`、`plan.md`。未纳入既有未跟踪目录 `docs/examples/`。
- 验证：`go build ./...`、`go vet ./internal/repository ./internal/models`、`go test ./internal/repository ./internal/models -count=1` 通过；`admin-web` `npx vitest run src/views/videoListPage.spec.js`（19/19）、`npx vitest run src/views/videoList.helpers.spec.js`（30/30）、`npm run build` 通过；`npm test` 全量仅 `src/views/precisionOpsRollout.spec.js` 视图清单用例失败，`git stash` 后复现为既有失败，与本任务无关。待提交。

## 2026-10-16 19:36 +0800
- 进度：按需求移除管理端视频列表「原始标题」列，整体回退提交 `62d4ebe` 的功能改动。7 个代码文件按字节校验已回到该提交父版本，列表不再展示原始标题，`AdminListVideos` 列表 SQL 与 `AdminVideoListItem` 不再带出 `original_title`（避免留下无消费方的死字段），列设置 localStorage 版本号随之回到 `2`（旧用户存储中的 `original_title` 会被 `ALL_COLUMNS` 白名单过滤丢弃，无需额外迁移）。
- 影响文件：`internal/models/admin.go`、`internal/repository/admin_repository.go`、`internal/repository/admin_repository_test.go`、`admin-web/src/views/VideoList.vue`、`admin-web/src/views/videoList.helpers.js`、`admin-web/src/views/videoList.helpers.spec.js`、`admin-web/src/views/videoListPage.spec.js`、`CONTEXT.md`、`plan.md`。未纳入既有未跟踪目录 `docs/examples/`。
- 验证：`go build ./...`、`go vet ./internal/repository ./internal/models`、`go test ./internal/repository ./internal/models -count=1` 通过；`admin-web` `npx vitest run src/views/videoListPage.spec.js src/views/videoList.helpers.spec.js` 通过（19+29=48 用例，helper 用例数由 30 回到 29，与新列移除一致）、`npm run build` 通过；7 个代码文件与 `62d4ebe^` 逐字节 diff 一致；`git diff --check` 通过，改动文件 UTF-8 校验通过、无替换字符。

## 2026-11-05 15:50 +0800 PC 管理端样式改版（对照 docs/design/2026-11-05-admin-web-style-redesign.md）
- 进度：按建议文档完成三阶段改版。阶段一统一视觉令牌与 Element Plus 公共覆盖：页面标题 22/30、区块标题 15/22、关键数字 26/34，圆角分层 6/8/10/12/16，卡片改为细边框无阴影（阴影只留浮层），表格优先横向分隔、表头压淡、纵向网格线弱化；同时补上深色主题下 Element Plus 变量映射（原先只有 `data-theme` 变量、未映射 `--el-*`，导致深色表格/输入退化为亮底）。壳层按工作目的重排为「工作台 / 内容管理 / 采集与导入 / 任务与运维 / 应用与系统 / 服务与工具」六组，页头改为「分组 › 页面」面包屑 + 22px 标题，折叠态改为全量图标轨道并隐藏分组折叠按钮；分组键变更时旧偏好回退为全部展开，避免升级后入口消失。
- 进度（样板页）：视频列表把封面并入「视频」媒体单元，第二行仅在对应列被隐藏或窄屏收起时补类型/时长/大小/时间；列宽收敛到不产生表内横滚，分页不再重复展示总量，行操作改为「编辑 + 更多」。视频详情新增封面/标题/状态摘要头与「基本信息 / 文件与播放 / 字幕」分区，`el-tabs` 保持非 lazy 以保留未保存输入，底部保存/取消固定。任务监控补「最后刷新」时间、异常行极浅语义底色、错误摘要 + 复制全文入口，不引入全局 toast；状态语言与视频、云下载统一为 `StatusIndicator`。推广：仪表盘分区标题与说明、系统设置清理确认与日志复制、用户/演员/合集工具条单行化、工具箱卡片脚注对齐、云下载状态改用统一状态组件。
- 影响文件：`admin-web/src/assets/theme.css`、`admin-web/src/assets/element-overrides.css`、`admin-web/src/components/Layout.vue`、`admin-web/src/components/adminShellPreferences.js`、`admin-web/src/components/base/commandPalette.helpers.js`、`admin-web/src/components/base/{SectionCard,MetricStrip,StatCard,StatusIndicator}.vue`、`admin-web/src/views/{VideoList,TaskMonitor,Dashboard,SystemSettings,UserManage,ActorManage,CollectionManage,Toolbox,CloudDownloadList}.vue`、新增 `admin-web/src/utils/clipboard.js` 及其单测；合约测试 `admin-web/src/assets/themeTokens.spec.js`、`admin-web/src/components/Layout.spec.js`、`admin-web/src/components/adminShellPreferences.spec.js`、`admin-web/src/components/base/commandPalette.helpers.spec.js`、`admin-web/src/views/{videoListPage,taskMonitorPage,precisionOpsRollout}.spec.js`；`CONTEXT.md`、`plan.md`、`docs/design/screenshots/2026-11-05-admin-web/*.png`。未纳入既有未跟踪目录 `docs/examples/`。
- 验证：`cd admin-web && npx vitest run` 通过（57 文件 / 815 用例）；`npm run build` 通过。用本地 mock API + Vite dev + headless Chrome（CDP）实机走查 1440×900、1920×1080、1024×900、390×844 与 `data-theme=dark`：视频列表媒体单元与状态标签、任务监控异常行与复制入口、视频详情分区切换后标题输入仍保留、深色主题表格/分页正常，截图存于 `docs/design/screenshots/2026-11-05-admin-web/`。未验证项：真实后端数据、115 云下载扫码/会话失效回归、图片工坊与地图等专用页面深色表现；因本地无鉴权后端，走查使用 mock 数据，未与线上基线做同尺寸前后对比。
- 回退：本次仅改 `admin-web/` 样式与结构；如需回退可整体 revert 该提交，导航分组键变更由 `parseExpandedGroupKeys` 的旧键回退兜底，列偏好版本 3 对旧用户只丢弃 `thumbnail` 键，无数据迁移。

## 2026-11-13 11:20 +0800 PC 管理端按 Airbnb 设计指导换肤
- 进度：按用户提供的 Airbnb 设计分析（Rausch #ff385c、近黑墨色、纯白画布、发丝线、克制字重、柔和大圆角、单档阴影）重做管理端视觉层。色板改为「白画布 + 墨色文字 + 发丝线 + 单一 Rausch 品牌色」；主操作、品牌标记、数据图、内联操作链接与开关/进度等主要反馈才使用 Rausch；图标底色、选中描边、悬停底色与焦点框统一改为墨色或浅灰，避免品牌色泛滥。字号收敛为 24/16/14/13/12/11，关键数字 32；圆角改为控件 8、卡片 14、浮层 20、大面积 32、胶囊全圆；阴影统一为一档 `--shadow-tier`，只用于浮层与悬停。Element Plus 通过 `--el-*` 变量与普通选择器改造：输入聚焦为 2px 墨色描边（无光环）、标签/分页/分段筛选改胶囊、分页当前页墨色圆点、标签页改墨色 2px 下划线、表格只留横向发丝线、默认标签改中性计数样式。壳层页头 68px、檐口 24px、品牌标记改 Rausch 方块、当前项改「墨色文字 + 浅灰底 + 墨色左强调条」、全局搜索改胶囊；登录页品牌标记与卡片圆角同步。深色主题按中性灰重映射并补齐 Element 变量；地图水/陆配色加深以恢复对比。
- 品牌色收敛：全站 41 处 `var(--primary)` 引用按用途分流——装饰图标降为 muted/ink，选中态描边与焦点框改 `--ink`/`--line-focus`，软底改 `--bg-surface-strong`，仅保留主操作、品牌标记、数据图、内联链接、开关与上传进度使用 Rausch；相应更新候选/系列卡选中态契约测试。
- 独立评审后的修复（仍在同一提交）：① 补齐 `--el-color-primary-light-1..9` 与深色色阶——原先缺档会让 Element 主按钮 hover 回落到自带蓝 `#79bbff`，红色按钮悬停变蓝；② 按钮、输入、卡片/弹窗/标签圆角等 `:where()` 零特异性规则改为普通选择器，并在组件同选择器上声明 `--el-*-radius`（`:root` 声明会被组件自身变量覆盖，卡片/标签实际仍是 4px）；③ 输入聚焦改 2px 墨色，placeholder 提到 `#6a6a6a`（3.11:1 → 5.4:1）；④ 新增 `--primary-text: #d3203f` 供内联链接/链接按钮使用（Rausch 作 14px 文字仅 3.52:1，白字在 Rausch 主按钮上同为 3.52:1，作为品牌例外记录在 CONTEXT）；⑤ 任务进度条按状态取色（运行墨色/完成绿/失败红），避免“处理中”与“失败”同为红色；⑥ 论坛、密码库、ED2K 链接恢复可辨识的墨色/文本红与下划线；⑦ 任务时间列改 12px 等宽并保持不换行，避免 19 字符时间被截断；⑧ 新增 primary 色阶、选择器特异性、视图品牌色白名单三项审计测试；⑨ 二轮复核修复：默认按钮的普通选择器改为 `.el-button:not([class*='el-button--'])`，避免把 success/warning/danger/info 语义按钮中和成白底（影响“执行清理”“弃刮并转码”等破坏性操作）；⑩ 深色主题补齐 `--rausch-soft/-strong/-disabled` 与四组语义色的 light-3/5/7/8/9 色阶，修复深色下 plain 按钮仍是亮粉/亮米底；⑪ 品牌色白名单审计扩展到 `var(--rausch*)` 与字符串形式令牌，并把仪表盘数据图、遮罩编辑器列入允许用途；论坛与密码库链接默认加下划线，悬停改文本红；⑫ 语义 link 按钮（如“已导入”绿色链接）排除在文本红规则之外，plain 主操作悬停文字回落墨色以保持对比度，并补拍深色视频详情截图 `video-detail-dark-1440.png` 记录深色 plain 按钮表现。
- 设计适配偏差（有意为之且已记录代价）：紧凑密度从 32/36/40/52/12 调整为 36/40/44/56/16（控件/表头/行高/媒体行/内边距），表单控件 36→40；这是为 Airbnb 的松弛感换取首屏约少 1–2 行，若后续觉得过松可只回退 compact 档；页头 68px（指导 80px）；表格行高 44/48；不自托管 Cereal 字体，按指导用 Inter 作替代并保留 PingFang/微软雅黑回退；不引入 Luxe/Plus 子品牌色；成功/警告语义色保留，信息色收敛为中性灰（指导未定义 info，管理端“排队/已上传”用中性色更符合 90% ink 的克制基调）。
- 影响文件：`admin-web/src/assets/theme.css`、`admin-web/src/assets/element-overrides.css`、`admin-web/src/components/Layout.vue`、`admin-web/src/components/base/{SectionCard,MetricStrip,StatCard,StatusIndicator,EmptyState,BulkActionBar,CommandPalette}.vue`、`admin-web/src/views/{Login,Toolbox,TaskMonitor}.vue`；设计合约测试 `admin-web/src/assets/themeTokens.spec.js`、`admin-web/src/components/Layout.spec.js`、`admin-web/src/components/base/precisionOpsComponents.spec.js`、`admin-web/src/views/{precisionOpsAudit,taskMonitorPage}.spec.js`；`CONTEXT.md`、`plan.md`、`docs/design/screenshots/2026-11-13-admin-web-airbnb/*.png`。未纳入既有未跟踪目录 `docs/examples/`。
- 验证：`cd admin-web && npx vitest run` 通过（60 文件 / 838 用例）；`npm run build` 通过。使用本地 mock API + Vite dev + headless Chrome（CDP）走查视频列表、任务监控、仪表盘、视频详情、系统设置、用户、115 云下载、上传中心、图片管理、工具箱、行政区划地图与登录页，覆盖 1440×1000、1920×1080、1024×900、768×900、390×844 与 `data-theme=dark`，截图见 `docs/design/screenshots/2026-11-13-admin-web-airbnb/`。同时修正任务列宽避免时间换行、移动端标题降为 20px、深色分页当前页反色。
- 未验证：真实后端数据下的视觉与交互；图片工坊、密码库、刮削工作台的深色表现；115 云下载扫码/会话失效回归。走查使用 mock 数据，未做改版前后同数据对比图。
- 回退：仅前端样式与少量列宽/类名调整，无接口或数据结构变化；整体 revert 本提交即可，主题令牌保留 `--slate-*`/`--blue-*` 别名指向新色板以免历史引用失效。

## 2026-11-13 17:15 +0800 PC 管理端全页面布局巡检与修复
- 进度：用 mock API + Vite dev + headless Chrome 遍历 27 个管理端路由，在 1440×1000 下逐页截图并跑脚本检查（页面横向溢出、元素越界、文字纵向裁切、严重截断、过窄换行），再补 1024/768 抽查。未发现页面级横向滚动或元素越界；`severeTruncate` 仅命中视频标题与任务错误摘要这两处有意的省略号。真实问题集中在表格列宽与工具条挤压。
- 修复：① actors/collections/image-collections/cloud-downloads/password-vault 五张表在 1440 下横向溢出 88–186px，操作列被裁切，按内容重分配列宽后全部落在 1126px 卡片宽度内；② 图片合集操作列由 200→240，避免"查看图片/编辑"与"删除"折成两行；③ 密码库五个并排按钮改为「显示密码 / 复制▾（复制账号、复制密码）/ 修改 / 删除」并加宽操作列，行高恢复单行；④ 待删除短视频详情操作区改为默认不换行（仅 767px 以下换行），避免"保留/最终删除"被挤到第三行；并修复当列表接口仍返回已不符合待删条件的条目时，`selectIndex → 非待删 → 刷新 → 再选中` 的无限循环与提示风暴（同一 id 只重试一次，手动刷新时清空记录）；⑤ Telegram「采集器」状态胶囊在 grid 子项中被拉伸成整行，StatusIndicator 增加 `justify-self: start`；⑥ 论坛标题两行溢出固定行高，改为单行省略并保留 title 提示；⑦ 通用刮削筛选条中年份/类型输入被百分比宽度挤成几十像素，改为按语义固定宽度并把数字输入左对齐；⑧ 电视剧筛选条因 `min(18rem,100%)` 循环换行，改为固定宽度，卡片文案「0 集可播」改为「可播 0」；⑨ IPTV 上传拖拽框只有 270px 宽且按钮挤在右侧，改为整行拖拽框 + 按钮下一行；⑩ 四个工具箱子页的「返回工具箱」由 primary plain（浅粉）改为中性次级按钮。
- 影响文件：`admin-web/src/views/{ActorManage,CollectionManage,ImageCollectionManage,CloudDownloadList,ToolboxPasswordVault,PendingDeleteShorts,ForumPostList,ScrapePreview,TvSeriesManage,IPTVManage,ToolboxImageWorkbench,ToolboxArchiveImport,ToolboxEd2k,ToolboxOrphanFiles}.vue`、`admin-web/src/components/base/StatusIndicator.vue`、`admin-web/src/views/precisionOpsRollout.spec.js`（列宽契约同步）、`CONTEXT.md`、`plan.md`。
- 验证：`npx vitest run` 通过（60 文件 / 844 用例）；`npm run build` 通过；列宽修正后重跑表格溢出检测为 0 条；1440 全量巡检复跑后除两处有意省略号外无溢出/裁切/过窄换行；1024/768 抽查 tv-series、telegram、images、archive-import 均单列或双列正常。
- 未验证：真实后端数据下的超长标题、多附件论坛行与多按钮组合；深色主题下的本轮布局改动（仅尺寸与排列变化，未逐页复看）。

## 2026-11-14 管理端列表支持选择每页条数

- 进度：共享分页组件新增每页条数选择器，默认提供 10、20、50、100 条；全部后台分页列表在切换条数后重置到第 1 页并重新加载。电视剧列表与图片工坊使用 12、24、48、96 条。
- 影响文件：`admin-web/src/components/AdminTablePagination.vue`、`admin-web/src/components/adminTablePagination.helpers.js`、`admin-web/src/views/*.vue`、`CONTEXT.md`、`plan.md`。
- 验证：`npm test` 与 `npm run build` 通过；等待用户确认后再部署。

## 2026-11-20 修复表格与分页间距

- 进度：为表格下方分页补齐 12px 上间距，覆盖右对齐工具栏、视频列表混合工具栏与图片合集抽屉。
- 影响文件：`admin-web/src/assets/theme.css`、`admin-web/src/views/VideoList.vue`、`admin-web/src/views/ImageCollectionManage.vue`、`CONTEXT.md`、`plan.md`。
- 验证：`npx vitest run` 通过（62 文件 / 866 用例）；`npm run build` 通过；等待用户确认后再部署。

## 2026-11-23 收口单表列表页信息层级

- 进度：移除视频、图片、演员、合集、用户、任务、论坛、云下载、图片合集、密码库等单表列表页 SectionCard 的重复标题与泛说明；总数统一由分页栏显示，图片批量取消选择并入 BulkActionBar。
- 影响文件：`admin-web/src/views/{VideoList,ImageManage,ActorManage,CollectionManage,UserManage,TaskMonitor,ForumPostList,CloudDownloadList,ImageCollectionManage,ToolboxPasswordVault}.vue`、`admin-web/src/views/listPageChrome.spec.js`、`admin-web/src/views/videoListPage.spec.js`、`CONTEXT.md`、`plan.md`。
- 验证：`npx vitest run` 通过（63 文件 / 868 用例）；`npm run build` 通过；等待用户确认后再部署。

## 2026-12-04 10:30 +0800 115 云下载 批量 移入回收站

- 进度: 管理端 115 云下载列表新增多选、BulkActionBar、批量确认弹窗；后端新增 `POST /api/v1/admin/cloud-downloads/batch/cloud-file-delete`，请求 `{task_ids, confirm:true}`，单次最多 50 并去重，逐任务复用 `DeleteCloudFile`，响应 `items` + `summary`；单条失败不阻断其他成功任务，HTTP 200。
- 影响文件: `internal/models/cloud_download_file_deletion.go`、`internal/handlers/admin_cloud_file_deletion.go`、`internal/handlers/router.go`、`internal/handlers/admin_cloud_file_deletion_test.go`、`admin-web/src/api/admin.js`、`admin-web/src/api/admin.spec.js`、`admin-web/src/views/CloudDownloadList.vue`、`admin-web/src/views/cloudDownloadList.spec.js`、`CONTEXT.md`、`plan.md`。
- 验证: `go test ./... -count=1`、`go build ./...`、`go vet ./internal/handlers ./internal/models`、`cd admin-web && npx vitest run`、`npm run build` 通过；`git diff --check`、UTF-8 乱码扫描待提交前复核。
