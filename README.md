# cc · A8 AI 0.7.3 中文预览版

**[下载 Windows 安装程序 Setup.exe](https://github.com/yuni16888/cc/releases/download/v0.7.3-preview/Setup.exe)**　·　[安装版 ZIP](https://github.com/yuni16888/cc/releases/download/v0.7.3-preview/A8-AI-0.7.3-Setup.zip)　·　[便携版 ZIP](https://github.com/yuni16888/cc/releases/download/v0.7.3-preview/A8-AI-0.7.3-Portable.zip)　·　[完整源码](https://github.com/yuni16888/cc/releases/download/v0.7.3-preview/A8-AI-0.7.3-Source.zip)

## DS 和 Codex 的新用法

**DeepSeek Harness** 不用先启动。选择「DS · DeepSeek Harness」后，A8 会查安装记录、快捷方式、PATH 和正在运行的程序。没有找到时，点「选择 DS 安装目录」，选直接包含 `DeepSeek Harness.exe` 的文件夹。保存后会记住。普通 DeepSeek 聊天客户端与 Harness 功能不同。发现桌面程序仍需验证内置组件、签名和版本。

**Codex 同一条会话** 支持交替发言。等 TG 回复完成并空闲约 5 秒，在电脑原会话点「重试」。电脑回合结束后，先关闭该会话再从 TG 接着聊。恢复失败会保留原会话，不自动创建分支。需要保持后台进程时可在「高级设置」取消交替使用选项。

**手机查看电脑进度** 在仅绑定本人 Telegram 的 Codex 项目中，点「会话 → 当前会话 → 同步电脑 → 开启同步」。30 分钟内每 5 秒检查本机公开记录，有更新时编辑同一张卡片，最多展示最近 4 条消息。可随时停止。仅支持已绑定的原生 Codex 会话，不同步普通 ChatGPT 云聊天，不支持两个客户端同时写入。共享内容会经过 Telegram。

**日常问答与历史记录**　连接能用 GPT 的 Codex 后，可以直接在 TG 问「请把这段话改得礼貌些，只用文字回答」。这条问答保存在 Codex 会话里，仍按你的助手权限运行。普通 ChatGPT 个人聊天列表不能导入或续聊。[CC-Connect 原版说明](https://github.com/chenhg5/cc-connect/blob/v1.5.5/docs/usage.zh-CN.md#L134-L152)介绍了调用内置 Codex 的方式。[OpenAI 授权范围](https://developers.openai.com/siwc/token-sharing-open-source/)明确不包含个人对话。

## 在手机上使用电脑里已经配置好的助手

适用于 Windows 10 / 11 x64。覆盖安装前退出旧版托盘，备份 `%LOCALAPPDATA%\A8AI`。预览版未签名，请核对来源和 [ZIP 校验值](https://github.com/yuni16888/cc/releases/download/v0.7.3-preview/SHA256SUMS.txt)。

1. **选助手**。默认沿用本机配置。用 CC Switch 配好 Codex 后，选「Codex · 开发助手」直接下一步。若依赖本地代理，请保持代理运行。手动登录、API Key、中转站和模型都在「高级设置」里。
2. **绑定 Telegram**。在电脑填 Bot Token，获取配对码。私聊机器人发送配对码，回到电脑核对本人数字 ID。
3. **选项目**。先选练习文件夹，确认后保存启动。手机私聊机器人点「开始」，发送「只回复收到，不要使用工具」。电脑需保持开机联网。

只用飞书、微信或 QQ 等平台可跳过 Telegram，在「聊天平台」里配置。也可以多平台同时启用，各自设置授权。

## 哪些助手可以连接

新连接优先寻找本机可调用的助手。Codex、Claude Code、DeepSeek Harness 和 OpenCode 缺少独立组件时可确认安装。如果已安装并能识别 Gemini CLI、GitHub Copilot、Kimi、Qoder、iFlow 或 Antigravity，也可以直接选择。Kimi 默认计划模式。旧连接保留原组件优先级。

检测到程序或配置不代表账号可用。只登录 ChatGPT 等桌面聊天软件不一定具备助手调用权限。A8 不读取聊天窗口。桌面内置组件为实验性功能。

## 验证记录

保留原版 21 个平台类型与 15 个助手适配器。26 个 Go 包回归通过，含缓存。使用真实本机助手、模拟模型接口和模拟 Telegram 检查消息与会话。飞书、微信、QQ 等通过离线配置与权限测试。新增 Windows 程序定位、同一线程恢复、同步卡片和路径过滤测试。未使用个人账号、真实中转站、安装了官方 DS 或 Codex 的个人电脑与手机联调。

[Windows 安装、启动、0.7.2 覆盖升级及卸载验证](https://github.com/yuni16888/cc/actions/runs/53080818059)

Setup.exe 的 SHA256 为 `c973d37f0cbab3cef2c5ec2df7d84e043047c009f95b877a9ea34ec2d06a21bd`。

[在线浏览源码](https://github.com/yuni16888/cc/tree/source-v0.7.3)　·　[中文教程](https://github.com/yuni16888/cc/blob/source-v0.7.3/使用指南.md)　·　[多平台教程](https://github.com/yuni16888/cc/blob/source-v0.7.3/docs/a8-platforms.md)　·　[测试报告](https://github.com/yuni16888/cc/blob/source-v0.7.3/TEST_REPORT.md)　·　[已知问题](https://github.com/yuni16888/cc/blob/source-v0.7.3/KNOWN_ISSUES.md)

[查看发布页](https://github.com/yuni16888/cc/releases/tag/v0.7.3-preview)
