# A8 AI 0.7.1 中文预览版测试报告

## 本次证据

|测试范围|结果|边界|
|---|---|---|
|Go 回归|26 个包通过，末轮 22 个包使用缓存。另单独无缓存运行 cmd/a8 与 internal/a8 通过|Linux，沿用上游 goolm 和 a8_fulltest 构建标签|
|连接控制台|Playwright 两组脚本通过，包括桌面优先、刷新、明确取消、双版本共存、保存、重新打开、切换助手、认证和权限|真实 Chromium，模拟本机 API|
|手机消息|TestA8TelegramCodex 的已有环境和自定义接口、TestA8TelegramAssistants 的 DS 和 Claude 均通过|真实本机助手进程，Telegram 和模型服务模拟，不代表账号登录成功|
|助手服务|Codex 0.180.0、Claude Code 2.1.358、DeepSeek Harness 0.4.0-rc.2、OpenCode 1.19.6 的本机流式测试通过。升级后 OpenCode 2.7.0 的独立运行模式另通过 Chat Completions 和 Anthropic Messages|真实 Linux 程序和本机模拟服务|
|Windows 程序与组件|x64 交叉编译。Wine 运行控制台测试 34 项通过，2 个归档测试跳过，另在 Linux 使用真实 Windows 归档核对 Codex、Claude Code、Node、OpenCode 解包和校验。Wine 的 OpenCode 2.7.0 版本检查通过|Wine 不是实体 Windows。离线子进程测试首轮使用 0.7 worker|
|桌面应用|模拟商店包返回值、文件布局、签名判定、ASAR 入口和未识别情况通过，Wine 中未安装桌面应用|未使用真实已登录的桌面应用|

安装器和发布附件的后续检查见对应 GitHub Release。未完成真实个人 Windows 10/11、手机 Telegram、付费模型、网络中断及实际商店版桌面组件联调。版本探测成功不能证明用户账号可用。以下为 0.7 的历史结果。

# A8 AI 0.7 中文预览版测试报告

**结论**　可供个人测试，尚未完成正式版验收。基于 CC-Connect v1.5.5，Windows x64 应用对应提交 cfd3b7b9。压缩包源码还含后续文档与验收记录。测试使用临时项目、假凭据和本机流式服务。没有使用个人 Telegram 账号、官方付费模型、真实中转站或实体 Windows 电脑。

## 手机三助手

|项目|真实执行的部分|模拟范围与结果|
|---|---|---|
|DS · DeepSeek Harness 0.4.0-rc.2|Linux Node.js 24.22.3，官方 CLI 的 ACP 初始化、新建、审批、恢复、列出会话、切换模型|模拟 Chat Completions。拒绝 write 后文件不存在。恢复同一 ID 后，模拟服务看到了之前的内容，新请求的模型从 test-m 变为 test-b。|
|GPT · Codex 0.180.0|Linux 官方 App Server 真实会话、工具事件、文件操作、历史与恢复、切换模型和停止。TestA8TurnNativeLocalCLI 收到子线程的创建、运行和完成事件|模拟 Responses。已有环境和自定义配置都跑过，未使用真实 ChatGPT 登录。未实机放开完全访问。|
|CC · Claude Code 2.1.358|Linux 官方 CLI，使用已有环境和自定义配置。批准后临时文件写入，拒绝后不写入。原生历史重载、恢复、模型从 sonnet 切换至 opus、中断后 HTTP 连接关闭|模拟 Anthropic Messages。通过真实命令行验证了两条路径及拒绝场景。未验证个人订阅和组织策略。|
|保留 OpenCode|Linux CLI 运行两个协议的基本请求|Chat Completions、Messages 模拟通过。并未对每项新功能做等价验证。|
|Telegram 六键|真实 Telegram SDK、长轮询处理、消息及回调解析、公共引擎和本机 CLI|模拟 Bot API 和模型接口。检查新建、会话、模型、权限、任务、更多的实际输出，绑定外账号未创建会话。DS 和 CC 在会话启动期间先请求输入指示，任务进行时发送状态，结束后编辑同一条卡片并显示展开入口。|
|切换助手|读取 SDK 真正生成的内联键盘，将回调原样送回，收到目标配置 ID|DS → CC、CC → GPT、GPT → DS 均通过。覆盖到启动器切换通知边界。实际切换时工作进程重启和手机重新收到首页仍需真机检查。|
|控制与恢复|TestA8AssistantSwitch、TestA8Resume 等|拒绝忙碌、过期和重复切换，其他目录不出现在助手选择列表。恢复失败保留绑定并提示。未把原生会话冒充跨助手同步。|

## Windows 与构建

- 在 Linux 上用 Go 1.26.11 交叉编译 Windows amd64，使用 goolm 标签保留平台注册。安装程序由 NSIS 构建。按交付要求命名为 Setup.exe，NSIS 对这个名称提示 Windows 兼容性处理警告 9000。建议在独立目录解压并先核验 SHA256。产物未签名，SmartScreen 可能提示未知发布者。
- 使用真实 Windows Node 和 Claude 下载归档检查摘要、解压及错误归档拒绝。npm 锁含 740 项（包括其他目标及可选依赖）。在 Linux 指定 win32、x64，按锁使用 npm ci --ignore-scripts 完成 666 个目标依赖的安装。没有在原生 Windows 上运行完整联网安装向导。
- Chromium 加载实际管理页，后端 API 模拟。验证原有页面、同目录添加、四助手认证和协议联动、切换后敏感输入清除、保存确认。授权和凭据路由也有独立 Go 测试。
- Windows 测试可执行文件在 Wine 兼容层通过插件注册校验（21 个平台注册名、15 个助手注册名，DS 沿用 ACP）、平台示例、文档发送、DPAPI 往返、模拟中转、用户绑定和离线工作进程等检查。可选 Bot API 组件完成本地启动测试，没有向真实聊天迁移或传输大文件。
- Wine 启动 Windows 版 Claude Code 并连接本机模拟服务，已有环境、中转、写入审批、原生恢复、改模型及中断通过。Windows 版 DS 见下方复测。
- 以隔离测试用户从 0.6 覆盖安装到 0.7、比对文件并卸载通过。覆盖测试使用本轮首个预览构建，之后为慢启动改动重新编译。安装检查不等于真实机器上的自动启动、系统托盘和长时间稳定性验收。

## 问题与复测

1. 首次并发检查在 DSH 锁文件生成前运行，两项锁校验失败。生成锁后通过，实际安装也重新在干净目录完成。
2. 独立审查发现原生会话恢复失败的上游回退和跨中转历史复用问题。DS、CC 的托管恢复保护及地址隔离测试已通过。
3. 模拟用户在一秒内重复点「更多」触发已有的防重复逻辑。复测改为使用屏幕上已有的内联菜单，保留防重复机制。
4. 兼容层直接从 Linux 管道操作 Windows Node 时出现标准流错误。改用 Windows Go 测试进程启动子进程。DS 第一次写入拒绝生效，跨进程复测超过了原来的 150 秒共享时限。正式代码为每次 DS 握手单独设置 120 秒上限，并在等待助手期间启用 Telegram 输入指示。Windows 复测给三个独立进程预留 390 秒总时间。

### Windows 兼容层的 DS 复测

第一次启动在负载较高时用时约 112 秒。测试服务已收到第一次工具请求。拒绝后文件未生成，客户端完成该轮。第二次启动恢复原有会话 ID，下一条请求携带前文并使用 test-b。第三次启动查询历史，列表返回 1 个会话，项目路径与原生会话 ID 一致。TestA8DSHLocalStream 完整复测通过，共计 238.74 秒，其中列表查询约 60.65 秒。该时间包含 Wine 和测试机负载，不能用来估算用户电脑的速度。

## 复测入口

- 项目回归运行 python3 packaging/a8.py test，包级结果见 regression.txt。本轮 26 个包通过，其中部分使用 Go 测试缓存。另行运行带 goolm 标签的全部平台测试，20 个包通过。core 的 A8 竞态检测通过，覆盖范围限于执行过的场景。
- 真实 CLI 的启用命令见 .agents/skills/a8-regression/SKILL.md。模拟服务不使用真实模型，无法对响应质量、第三方兼容性或计费作保证。
- GitHub Actions 为手动触发的私有构建流程，未在远程运行。未测试真机断网与重启恢复、Windows Server、个人账号切换、超大文件端到端和其他平台正式凭据。详细限制见 KNOWN_ISSUES.md。
