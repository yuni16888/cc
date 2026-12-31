# A8 AI 智能助手桥接器

**V0.7 中文预览版 · Windows 10 / 11 x64 · Telegram 私聊**

在手机 Telegram 私聊里发送任务，让 Windows 上的本机助手修改项目、运行测试或交付文件。电脑通过长轮询接收消息，无需公网 IP。项目基于 [CC-Connect](https://github.com/chenhg5/cc-connect) v1.5.5，保留上游的多平台和多助手架构。

[快速开始](../快速开始.txt) · [中文使用指南](../使用指南.md) · [同目录切换助手](../docs/a8-07.md) · [认证说明](../docs/a8-auth.md) · [版本变化](../CHANGELOG.md) · [测试报告](../TEST_REPORT.md) · [已知问题](../KNOWN_ISSUES.md)

## 从手机开始使用

1. 在电脑运行 A8 AI 管理中心，选择助手与测试项目。可以复用已有登录、选择官方 API Key 或自定义中转站。
2. 在电脑配对本人 Telegram 数字 ID，先保留助手的默认权限。电脑需保持开机、联网且桥接程序正在运行。
3. 在 Telegram 私聊机器人，点「新建」后发送「请列出这个项目的文件，先不要修改」。点「任务」查看实际进度。

|新建|会话|模型|
|:---:|:---:|:---:|
|权限|任务|更多|

「更多」包含历史、项目、助手、协作、用量和显示设置。Codex 是否调用子助手取决于本机版本和任务。完全访问默认关闭，启用后可以读写项目外文件。大文件模式需额外配置，标准模式不需要开发者凭据。

## 一个项目如何切换助手

在 Windows「助手管理」点原配置旁的「同目录添加助手」，为新配置单独选择助手和认证方式。等任务结束后保存并启动。在手机点「更多 → 切换助手」，连接重启后返回首页核对。相同目录的文件共享，A8 会话、模型选择和审批决定分别管理。

| 助手 | 向导安装版本 | 官方 API Key 或中转站协议 |
| --- | --- | --- |
| GPT · Codex CLI | 0.180.0 | OpenAI Responses |
| DS · DeepSeek Harness | 0.4.0-rc.2 | Chat Completions |
| CC · Claude Code | 2.1.358 | Anthropic Messages |
| OpenCode CLI | 1.19.6 | Chat Completions 或 Anthropic Messages |

DS 通过 ACP 连接开发者预览版，已有模式沿用本机 ACP 配置，仅检查环境变量，无法逐条回放电脑历史。CC 和 DS 使用各自原生审批。OpenCode 非交互运行时可能直接拒绝需批准的操作。逐轮切换执行权限及协作偏好仅对支持该能力、单独启用 Telegram 的本机 Codex 开放。

## 使用边界

- 源码仓库保留构建说明。拿到发布压缩包后，安装版运行 `Setup.exe`，便携版完整解压 `Portable.zip`。升级前退出托盘并备份项目与本机数据，客户端暂不自动更新。
- 官方在线登录、付费模型服务与真实 Windows、iPhone、线上 Telegram 的联合使用仍需验证。功能状态见[验收清单](../ACCEPTANCE.md)和[权限与文件说明](../docs/a8-06.md)。
- 请勿向仓库提交机器人令牌、模型密钥、个人对话或 Telegram 本地缓存。

## 继续开发

[交接文档](../HANDOFF.md) · [项目架构](../ARCHITECTURE.md) · [开发任务](../TASKS.md) · [上游复用清单](../FEATURE_MATRIX.md) · [打包说明](../packaging/README.zh-CN.md)

上游的[原始说明](../README.md)、[中文说明](../README.zh-CN.md)和[开源许可](../LICENSE)均已保留。
