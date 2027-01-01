---
name: a8-regression
description: 审计 CC-Connect 更新、验证 Telegram 私聊权限和会话、区分本机 CLI、模拟中转站与真机验收。
---

从仓库根目录读取 PROJECT.md、HANDOFF.md、ACCEPTANCE.md，执行 git status --short。确认目标上游标签为 GitHub 最新非预发布版本，并用 git ls-remote --tags 核对。保留独立基线工作树，比较核心事件、会话存储、平台回调、Agent 启动、权限默认值和配置字段。禁止把未经复核的升级直接覆盖到主分支。

在代码停止改动后运行 python3 packaging/a8.py test，检查报告中每个包的实际结果。单独复跑失败测试并与未修改基线对照。上游变化涉及核心时，必须包括 TestCUJ、TestA8 与原生适配器。若具备独立本机 CLI，按 ARCHITECTURE.md 开启 A8_TEST_CLI、A8_TEST_OPENCODE 和 A8_TEST_TELEGRAM_CLI。使用独立 HOME、假凭据及本地模拟服务，禁止使用真实个人项目做破坏性验证。

将 CLI 版本、是否真实执行、服务端是否模拟、未测环境记录到 TEST_REPORT.md、ACCEPTANCE.md 和 HANDOFF.md。特别核查无凭据、冒用 ID、群聊、过期回调、重连和停止。无法确认的状态保持“存在限制”或“未完成”。

0.6 起同时运行 packaging/check_panel.py、TestA8TurnNativeLocalCLI 和 TestA8TelegramCodex。配合 A8_TEST_COMPONENT 指向校验过的 Windows Bot API 压缩包复测 TestA8Local。Wine 运行测试前确认采用独立的测试用户，使用假凭据和临时目录。不得迁移真实机器人。把系统权限、原生委派、服务端模拟、仅边界未传输的大文件分栏报告。

0.7 新增的真实 CLI 链路需将 A8_TEST_DSH 指向已安装的 @deepseek-ai/dsh/lib/bin.js，将 A8_TEST_CLAUDE 指向官方 claude 可执行文件。将 Node 24、Codex 和 OpenCode 放入 PATH。用专用测试用户，在仓库根目录运行以下命令。检查报告中每个子测试的 PASS 或 SKIP，未设置环境变量时不得按通过统计。

```sh
A8_TEST_CLI=1 A8_TEST_OPENCODE=1 A8_TEST_TELEGRAM_CLI=1 go test -p 1 -v -count=1 ./agent/codex ./internal/a8 -run '^TestA8(TurnNativeLocalCLI|CodexLocalStream|OpenCodeLocalStream|ClaudeLocalStream|DSHLocalStream|TelegramCodex|TelegramAssistants)$'
python3 packaging/check_assistants.py
go test -tags goolm -p 2 ./platform/...
```

监测真实的原生会话标识和测试服务收到的请求，核对跨地址隔离、拒绝后文件状态、任务卡消息标识及用户授权。DSH 首次启动较慢，资源紧张时分开运行编译和集成测试。

0.7.4 及以后，DS 跨端改动须在隔离环境使用真实 DSH 和回环模拟模型。设置 A8_TEST_DSH 指向官方 lib/bin.js，使用 Node 24。执行以下命令，逐项排除 SKIP。验证两条会话只有各自的历史、外部进程释放后能接回、问答回显正确、单卡更新与过期操作拦截。只读检查 DS 原生 v4 公开文本，不读取个人账号或实际聊天文件。

```sh
A8_TEST_TELEGRAM_CLI=1 go test -count=1 -race -p 1 -v ./agent/acp ./core ./internal/a8 -run '^TestA8(DSH|TelegramDSH|Mirror|Handoff)'
```

0.7.5 起，运行 go test -race ./core ./platform/telegram ./agent/acp ./agent/codex -run '^TestA8(Recent|DSHRecent)'，并验证 DSHHandoff 和 TelegramCodexHandoff。确认并列时间、归档、损坏存储、旧按钮、离线消息、重连、静默、新建后首条消息。实验性 Host 双订阅仅在 internal/a8/testdata/dsh-host 运行 python3 run.py，不得计为桌面联调。
