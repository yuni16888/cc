# A8 AI 0.7.5 中文预览版测试报告

## 0.7.5 最近会话与新建

|验证范围|结果与环境|
|---|---|
|同项目、归属、归档、并列、空记录、损坏存储、取消、新建后首条消息、手动重选|Linux Go 单元与定向竞态测试通过。使用模拟助手和 Telegram。静默与重连测试覆盖首次钩子，离线测试覆盖消息边界。|
|DS 原生会话|真实 DeepSeek Harness 0.4.0-rc.2 进程，模拟模型和聊天入口。先开 A 再建 B，分别继续。电脑进程更新 A，桥接原本停在 B，启动选回 A。六轮测试检查最后请求仅含 A 的三轮历史，无 B。|
|Codex|真实 Codex 与独立本机进程，使用模拟 Telegram、回环 Responses。核对电脑回合后最近记录 ID、同 ID 续聊与同步卡。两条不同线程的排序使用样本文件，自动切换由核心模拟测试覆盖。|
|手机按钮与原交互|TestA8TelegramDSHSwitch、TestA8TelegramCodexHandoff、TestA8TelegramCodex 通过。覆盖本人私聊、新建、最近入口范围、模型、权限、任务折叠与历史回显的相关分支。|
|免退出实验|真实 DSH Web Host、两个模拟订阅者、回环模拟模型。两个提问均接收，第二问在第一轮流式阶段排队。两个订阅者各见两次完整回复与两个回合结束，第二问含首问首答，同一 Agent。脚本在 internal/a8/testdata/dsh-host。没有集成进 Windows 产品。|
|Windows x64|交叉编译通过。Wine 下启动选取定向测试通过，符号链接测试因兼容层未生成链接跳过，该项 Linux 通过。原生 Windows 安装与升级结果以发行页 Actions 记录为准。|
|未验证|本人真实 Telegram、iPhone、DS 与 Codex 桌面 GUI、真实登录和模型提供商、Windows Server、长时离线恢复。|

本地回归执行 python3 packaging/a8.py test 及 go test -p 2 -tags goolm ./platform/...。通过只表示测试覆盖的分支，不代表所有外部平台实机可用。

## 0.7.4 DS 会话验收

核对官方源码 [DeepSeek Harness 0.4.0-rc.2 的 ACP 实现](https://github.com/deepseek-ai/deepseek-harness/blob/dsh-v0.4.0-rc.2/packages/acp/acp/src/index.ts#L241-L357)、[桌面数据目录](https://github.com/deepseek-ai/deepseek-harness/blob/dsh-v0.4.0-rc.2/apps/desktop/src/paths.ts)、[会话关闭与保存](https://github.com/deepseek-ai/deepseek-harness/blob/dsh-v0.4.0-rc.2/packages/acp/acp/src/session.ts#L418-L441) 和 [JSONL 路径与格式](https://github.com/deepseek-ai/deepseek-harness/blob/dsh-v0.4.0-rc.2/packages/session/session-persistence-jsonl/src/format.ts)。另对照 0.4.1-alpha.1。交付继续采用 npm latest 指向的 0.4.0-rc.2。

|测试|执行与边界|
|---|---|
|真实进程|Node 24.22.3、DSH 0.4.0-rc.2，隔离的本机临时项目。独立 headless 建 A，A8 ACP 建 B，再依次从 ACP 恢复 A、B，从独立进程恢复 A，最后回 ACP 恢复 A。校验每次原始 ID、模型请求中先前问答逐条出现一次、无其他会话内容、最后两轮四条回显及完成状态。模型为模拟服务。|
|手机按钮混合测试|真实 CC-Connect 引擎、Telegram 适配器及 DSH 进程，模拟 Bot API 和模型。手机 A → 独立进程继续 A → 原卡片刷新 → 停止同步 → 手机 B → 电脑会话选回 A → 刷新回显 → 继续 A。核对手机请求、卡片标识、会话和原生上下文。|
|边界与并发|真实 DS 三条记录强制每页 1 条，排除其他目录。单测覆盖游标重复、握手回放、无效 ID、恢复失败、关闭、旧按钮、身份限制、跨项目、标题缓存、明文和压缩记录、替换范围、工具与思考过滤。核心切换及同步、ACP 与跨进程用例运行竞态检测。|
|原版回归|26 个 Go 包通过，含缓存。另对 20 个平台包禁用测试缓存。浏览器模拟验证控制台、DS 目录及交替开关。|
|兼容层|Linux 编译 Windows x64，隔离 Wine 执行控制台 54 项通过、3 项跳过。另 9 项 DS 专项通过。Wine 曾报告符号链接创建成功却无实际文件，修正测试使其单列跳过，增加普通目录拒绝测试。Linux 实测符号链接拦截。|
|原生 Windows|发布前运行 DS 专项、自定义目录与进程发现、安装、启动、从 0.7.3 升级及卸载。见[Windows 运行记录](https://github.com/yuni16888/cc/actions?query=branch%3Apublish-074)。该任务不调用用户电脑上的桌面应用。|
|未验证|真实 DS Windows 图形桌面、真实 Telegram/iPhone、真实中转站和模型、Windows Server、长期断网、所有第三方平台线上账号。|

复测见 .agents/skills/a8-regression/SKILL.md。原始运行记录不随安装程序分发，防止混入环境路径与账号资料。

## 0.7.3 验证范围

|层次|结果和边界|
|---|---|
|本机真实进程|Linux 下真实 Codex 0.180.0 执行 TG 发起、独立进程 resume、回到 TG 三轮。核对线程号、前两轮消息、原卡片 ID、停止同步及模型请求。中间的电脑端是独立 CLI 进程，未操作用户的桌面图形界面。|
|混合测试|本机 Claude Code、DeepSeek Harness、OpenCode、Codex 使用回环模拟模型服务。Telegram Bot API 用模拟服务，未向真实账号发送消息。未验证个人中转站和模型真实生成质量。|
|界面模拟|浏览器自动化验证助手检测、普通 ChatGPT 范围提示、自选 DS 目录、取消、保存与修改。Windows 控制台接口由测试数据提供。|
|Go 回归|常规回归 26 个包通过，包含缓存。另对 platform/... 的 20 个包禁用缓存运行。定向 -race 包括计时器争用、绑定身份、卡片更新、三进程交接、同项目读取。兼容命令归属过滤有独立单测。|
|Windows x64|交叉编译两个 EXE。隔离 Wine 中用临时注册表、快捷方式和临时进程验证发现逻辑。临时注册表仅在 Wine 运行。测试包跳过 Unix shell 专用用例和两项缺少外部归档的安装测试。|
|原生 Windows|发布工作流在 Windows 执行发现用例、全新安装、启动、从 0.7.2 升级和卸载。以[对应运行记录](https://github.com/yuni16888/cc/actions/workflows/publish-073.yml?query=branch%3Apublish-073)为准。|
|未验证|Windows 官方 DS、Codex 桌面 UI、iPhone、真实 Bot、真实模型接口、长时断网与 Server。不声明普通 ChatGPT 历史访问或同线程并发写入。|

复测使用 `python3 packaging/a8.py test`、`go test -tags goolm -count=1 -p 2 ./platform/...` 和 `go test -race ./core ./agent/codex -run 'TestA8(Handoff|Mirror|CodexSnapshot|SessionMenuPrivacy)'`。在已安装对应 Codex 且 PATH 可用的隔离 Linux 环境，按 internal/a8/native_telegram_test.go 准备测试环境，用 `A8_TEST_TELEGRAM_CLI=1 go test -race -count=1 -v ./internal/a8 -run '^TestA8TelegramCodexHandoff$'`。跳过不计入通过。

## 0.7.2 测试范围

|层级|结果与复验方法|
|---|---|
|Linux 本机回归|通过。`python3 packaging/a8.py test` 输出 26 个成功包，含 Go 缓存。另运行 `go test -count=1 -tags goolm ./platform/...`，20 个平台包通过。|
|完整注册|通过。启用 goolm 和 a8_fulltest 的 TestA8FullRegistry、TestA8PlatformExamples 实测 15 个助手与 21 个聊天平台类型，含飞书和 Lark。|
|多平台离线|通过。NativeFirst 生成配置、真实构造助手和各平台、引擎授权检查、禁用 Telegram、不允许任意身份和多平台完全访问。平台消息模拟，未连接线上平台。|
|界面模拟|通过。`python3 packaging/check_assistants.py` 与 `python3 packaging/check_panel.py` 运行真实 Chromium，模拟本机 API。覆盖默认跳过登录、返回、切换助手、切换高级认证、按接入方式显示组件、桌面版、Gemini、TelegramOff 与安全开关。|
|CC Switch 场景|通过。TestA8TelegramCCSwitch 在临时目录模拟写入 Codex 配置和假凭据，真实 Codex 0.180.0 App Server 读取，A8 未填 Base、Key、Model。模拟 Telegram 与 Responses，经模型切换在同一线程验证第二次回复，两个配置文件逐字节未改。另通过竞态检测。没有运行 CC Switch 客户端。|
|本机助手|通过。Linux 使用真实 Codex、Claude Code、DeepSeek Harness 与 OpenCode，模型接口为本地模拟，覆盖流式、工具与模型切换。Codex、CC、DS 另接模拟 Telegram。|
|额外六个入口|通过离线构造、权限默认值及固定参数检查。Gemini、Qoder、iFlow、Copilot 的 npm 路径使用测试文件。没有逐个实机运行全部助手。|
|Windows x64|交叉编译。Wine 运行桌面端测试 46 项通过（含 DPAPI 与离线工作进程），跳过 Linux 专用登录夹具和两项可选组件归档测试。最后一次组件状态展示调整另经前端和 Linux 测试，重新编译控制台。Wine 测试和原生 Windows 安装验证分开，发布后原生安装、启动、覆盖升级及卸载的实际结果见 GitHub Release 所列 Windows 工作流。|

未覆盖真实手机、正式模型额度、个人电脑的桌面登录、所有 Windows 版本及持续断网恢复。下文仅为历史记录。

## 0.7.1 历史证据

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
