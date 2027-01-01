# A8 AI 架构与审计

## 0.7.5 启动选择与手动选择

仅由 A8 启动器对获准配置注册 EnableA8Recent。首次 Telegram 连接通过白名单校验后、开始收取更新前执行回调。适配器只读列出同项目原生会话，核心过滤归属、归档和忙碌记录，按唯一最新时间调用 SwitchToAgentSession。首条消息由原有严格恢复机制处理，不复制历史构造提示。网络重连不重新绑定。手动重选走原会话切换、授权撤销和模型恢复路径。

## 0.7.4 DS 数据路径

核对官方源码 [DeepSeek Harness 0.4.0-rc.2 的 ACP 实现](https://github.com/deepseek-ai/deepseek-harness/blob/dsh-v0.4.0-rc.2/packages/acp/acp/src/index.ts#L241-L357)、[桌面数据目录](https://github.com/deepseek-ai/deepseek-harness/blob/dsh-v0.4.0-rc.2/apps/desktop/src/paths.ts)、[会话关闭与保存](https://github.com/deepseek-ai/deepseek-harness/blob/dsh-v0.4.0-rc.2/packages/acp/acp/src/session.ts#L418-L441) 和 [JSONL 路径与格式](https://github.com/deepseek-ai/deepseek-harness/blob/dsh-v0.4.0-rc.2/packages/session/session-persistence-jsonl/src/format.ts)。另对照 0.4.1-alpha.1。交付继续采用 npm latest 指向的 0.4.0-rc.2。

- 使用同一探测连接按 nextCursor 调用 session/list，校验工作目录、去重、拒绝重复或过多游标。标题取自 v7 session_projcache 的 title 行，缺失时显示短 ID。选择后重新核对会话归属，完整 ID 交给官方恢复。
- 引擎复用闲置计时器，等待审批、运行与排队期间不关闭。DS 按宣告能力执行 session/close，失败时保留会话绑定。处理恢复握手期通知，避免旧消息冒充当前回复。
- core/a8_mirror.go 复用 Codex 的本人验证、定时取消和 Telegram 编辑接口。agent/acp/a8_dsh_snapshot.go 按当前原生项目与线程只读打开单个记录，在有界流上解析 v4 原生事件。只展示用户及模型公开文本，替换范围内的旧消息和压缩摘要不会显示。

## 0.7.3 增量

Windows 发现候选路径后由控制台发放选择标识，保存和启动时复查目标。不会执行快捷方式。手动目录随连接保存。

A8 启动器通过 SetA8CodexHandoff 复用引擎闲置计时器，默认 5 秒，可关闭。先登记旧进程关闭再释放槽位，复用进程时撤销过期计时器。严格恢复路径核对返回的 thread ID。同步卡沿用 Telegram 本人验证与编辑消息接口。每次发送前复查身份、项目当前会话、线程及有效期。只读本地 sessions，限定目录和读取范围，拒绝项目不匹配的记录。

## 0.7.2 本机优先

控制台只发现程序与配置线索。新连接将 NativeFirst 存入本机配置，解析、启动和手动认证保持同一程序路径。已有连接延续原优先级。Envelope.Apply 只提供白名单内的程序和参数，交由原版 CreateAgent 构造。原有 PlatformConfigs 负责各平台独立身份与禁用命令，停用 Telegram 不清除其他通道。

## 0.7.1 桌面发现

控制台读取当前用户的包注册及已知程序目录，向页面仅返回状态。UseDesktop 保存在加密配置中，工作进程只接收本次执行所需的路径。内置组件使用已有认证。OpenCode 2.x 通过 --standalone 隔离服务，DeepSeek 将 Electron 环境变量限定在子进程。

## 部署边界

正式版基线为 CC-Connect v1.5.5，提交 `61a3391dfa21fcdce5f60ab21329e6fcdfab5fdb`。保留 `cmd/cc-connect`、插件注册接口、原生引擎与 CLI 适配器。A8 的启动程序只配置、监管和诊断本机引擎，Telegram 增强操作通过 Bot 私聊完成，其他聊天平台使用其原有交互。

```text
iPhone / Android
    ↕ Telegram Bot API
Windows 电脑
    A8 AI.exe ── 本机启动、配置与监管
        │ 启动时通过标准输入传递本次配置
        ▼
    cc-connect.exe ── Telegram 长轮询及其他已启用的平台
        │ 认证、命令、会话、流式输出、审批和附件
        ├─ Codex CLI app-server（stdio JSON-RPC）
        │     └─ 已有登录或官方及自定义 Responses 接口
        └─ OpenCode run --format json
              └─ 已有登录或官方及自定义 Chat Completions 或 Anthropic Messages 接口
```

`cmd/a8` 中的模型探测可能产生真实请求及费用，仅用于检查中转站。正常聊天通过 `core.CreateAgent` 和 `Agent.StartSession` 交给本机 CLI。项目环境、可发现的 Skills、MCP 和权限由具体 CLI 及操作系统决定，A8 不模拟这些能力。

## 进程与配置

- `internal/a8/runtime.go` 将授权目标映射为上游项目和平台选项。每个配置独立存放桥接数据，同一时刻只有一个配置持有 Bot 轮询。手机只能切换至电脑已授权的组合。切换前检查正在运行的会话，避免同时写入。外部编辑器和其他进程仍需人工协调。
- 同一台电脑上，同一 Windows 用户的 CLI 可以访问该用户已有的原生配置和历史。桥接配置隔离不等同于操作系统用户隔离。同一项目不同供应商恢复同一历史时，新中转站可能收到旧会话内容，请只选择可信服务。
- `cmd/cc-connect/a8.go` 在读取无密钥的启动文件后接收运行时配置。Codex 供应商由 `-c` 指定名称、接口和环境变量名。A8 不调用上游写入 `auth.json` 的自定义供应商流程。OpenCode 使用进程内的 `OPENCODE_CONFIG_CONTENT`。两者都需要在运行时读取当前 API 密钥。不要运行不受信的 CLI、插件或项目脚本。
- `core/a8_management.go` 使用上游管理接口的处理器和认证逻辑，仅开放本机回环地址的项目、会话与近期任务只读查询。管理令牌由启动程序随机生成。关闭启动管道会请求引擎正常退出。

启动器的中文窗口只使用本机回环地址，优先通过 Edge 应用窗口显示。API 同时校验 Host、Origin 与随机令牌。首次绑定需在电脑生成短期配对码，使用 Telegram 私聊回传并在电脑核对数字 ID。配置由当前用户 Windows DPAPI 加密，卸载和清理数据为不同操作。会话及原生 CLI 文件仍由各自存储管理，不要把它们放在公开同步目录。

## 会话生命周期

|场景|真实数据流|不能推断的能力|
|---|---|---|
|手机新建|创建新的桥接记录，首次发送时调用原生 `StartSession`。Codex 使用 `thread/start` 和 `turn/start`，记录真实线程 ID。|空会话尚无原生模型上下文。|
|电脑历史|按工作目录枚举原生会话，选择后绑定已有 ID。支持历史读取的适配器可补入本地空记录。下次发送由 Codex 调用 `thread/resume`。|桥接历史可能不完整，无法保证各版本和供应商都可恢复。|
|电脑已有进程正在运行|本版不接管其他程序持有的 stdio 通道。先在电脑结束一轮，再通过手机恢复。|同一个 ID 不能证明两个进程共享运行中任务。|
|由 A8 发起的任务|同一引擎维护活动 AgentSession，通过公开事件更新任务状态。支持的助手可接收追加输入和取消请求。|中断不回滚已写文件。进程重启后不保证恢复未结束的工具调用、排队消息或审批。|

A8 模式的 Codex 历史枚举跳过上游 `patchSessionSource`，避免为显示会话而重写其他进程产生的 JSONL。非 A8 模式保留既有迁移行为。OpenCode 仅展示目录元数据可验证为当前项目的条目，因此某些旧版本的记录可能不会出现。

若今后实现桌面与手机同时操作，应由一个管理进程独占原生 AgentSession，在本机提供带认证的输入、审批和事件订阅接口。每次输入绑定配置、线程和回合 ID，串行提交，更换操作者前完成审批交接。不要使用读取历史文件来替代实时事件。

## Telegram 交互与安全

`platform/telegram/a8.go` 校验私聊、用户数字 ID、消息发件人与当前 Bot。只有回调数据确实出现在原消息按钮中才受理。引擎通过可选能力接口启用 A8 菜单，非 A8 配置继续走原路径。中文菜单使用已有业务命令、会话管理器和模型接口。任务卡片显示公开工具与权限事件，折叠只改变界面。详细事件保留范围见 `docs/a8-tasks.zh-CN.md`。

默认 Codex 使用 `suggest`，适配器将其映射成只读与按需审批。OpenCode 的非交互命令可能直接拒绝需要询问的动作，请勿据此放开全部权限。Telegram Bot 消息、附件、项目历史和本地日志不享有端到端加密，使用前请检查项目是否允许向 Telegram 和中转站传输。

## 可复现的集成试验

在 Linux 上安装 Go、Codex 和 OpenCode，确认两个 CLI 正在 PATH 中。使用干净的专用测试环境。以下命令显式开启真实 CLI 测试。普通测试默认跳过这两个需要外部程序的用例。

```sh
go test ./agent/codex -run TestA8ReadOnlyCatalog -count=1
A8_TEST_CLI=1 A8_TEST_OPENCODE=1 go test ./internal/a8 -run 'TestA8(CodexLocalStream|OpenCodeLocalStream)' -count=1 -v
```

测试路径见 `internal/a8/integration_test.go`。使用临时项目、临时 CLI 主目录和随机回环端口。测试从启动配置映射进入真实 Agent 适配器。服务端使用固定 SSE 数据模拟模型生成和工具请求，模型名称只用于检查传输，未调用付费模型或真实 Telegram。

- Codex CLI 0.172.0-alpha.2 通过 Responses 试验。第一次请求返回 `exec_command`，本机真实读取固定测试文件。第二次请求包含对应工具结果。关闭并重新启动 App Server 后，第三次请求包含原问题和回答，模型字段也已变更。第四次请求保持打开，验证同一回合追加输入获确认以及关闭会话后上游流断开。会话列表和原生历史读取均通过。
- 该版 Codex 的实测工具清单没有 `update_plan`。进度计划只在适配器确实收到公开计划事件时显示。模拟事件测试无法证明所有模型都提供计划。
- OpenCode 1.19.6 通过 Chat Completions 和 Anthropic Messages 两种本机模拟流式试验。分别校验路径、鉴权头、模型、流式选项、收到的正文和实际会话 ID。未验证 OpenCode 的工具调用、原生交互审批或跨进程恢复。
- 上述程序为 Linux 主机实测。Windows 发行包的运行环境和 CLI 版本可能不同，仍需 Windows 真机验证，接入真实中转站也需单独验收。

## 多平台与认证扩展

`internal/a8/channels.go` 把每套配置内已启用的渠道转换为原版 PlatformConfig。Telegram 可独立关闭，其他渠道可同时启用。受管平台的身份约束由 `core/platform_access.go` 在消息入口、原生命令及导航回调校验。普通 TOML 配置保持原逻辑。其他平台沿用自己的传输和交互，未来可按需实现 core 的可选菜单及任务卡接口。关闭某一渠道会重启当前桥接进程。

`cmd/a8/auth.go` 只执行固定的官方状态和登录命令。已有登录模式不注入供应商密钥。OpenCode 仍有本进程权限约束。官方和自定义配置按进程传入密钥，无需改写现有账号文件。电脑先授权并保存各配置，手机通过选择对应配置控制助手。有关凭据和权限边界见 docs/a8-auth.md、docs/a8-platforms.md。

## 0.6 运行时边界

只在受管启动时通过匿名管道传本地 API 地址、缓存根及项目许可。配置变动会重启桥接，Codex 的有效执行授权只存于内存。core/a8_access.go 判断聊天、项目、会话和助手绑定，在每轮发送前消费单次授权。agent/codex/a8_options.go 读取组织约束，用 thread/settings/update 申请，并核实独立 thread/settings/updated 回执。不能核对放宽或恢复时拒绝继续复用。协作是发送给 Codex 的指令，agent/codex/a8_children.go 消费原生事件。受管启动的每棵 Windows 进程树有独立 Job，管理器退出时回收。

cmd/a8/local.go 管理可选 Telegram 服务。进程仅监听本机，开发者凭据经专用子进程环境传递，桥接不接收 api_hash。platform/telegram/a8_local.go 对 SDK 和富消息使用固定回环端点，下载通过受限目录句柄读取。大文件单独存入项目，不自动作为模型输入。仅单平台受管模式启用 cmd/cc-connect/a8_file.go 的文档回传接口。客户端从项目根打开文件，服务端验证临时授权、项目、会话、大小和并发，接收字节并暂存，交给 Telegram 多段上传，结束删除暂存。此路径避免把整个文件编码为 JSON。其他平台和原版命令沿用上游。

## 0.7 运行链路

管理端 cmd/a8 负责安装、检测和保存配置。现有匿名管道先发送当前配置，其他候选项只包含 ID、名称、目录和助手类型。cmd/cc-connect/a8.go 提取可用模型清单。internal/a8/runtime.go 选择适配器，DS 通过 acp 启动 dsh，GPT 继续用 codex，CC 使用 claudecode。未设置 A8 的配置保留原有路由。

DSH 以 --profile acp 和独立 --patch 启动。ACP 返回的供应商及模型组合由 agent/acp/dsh.go 做映射并校验切换响应。托管 Claude Code 通过 stdio 收发，关闭自动钩子，要求工具按策略申请。控制端登录状态仅由 CLI 可确认的字段产生。DSH 未提供统一的账号登录状态接口，检测环境变量只能作为提示。

会话保护见 core/engine.go 的可选接口 A8RequireResume。受管 DS 和 CC 的已绑定会话无法验证或无法恢复时，不允许将请求重试到新的上下文。多个平台共用助手时关闭个人模型自动恢复。文件访问仍受本机用户权限、各 CLI 的能力和审批规则影响，授权目录不构成操作系统级隔离。
