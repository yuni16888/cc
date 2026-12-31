# cc · A8 AI 0.7.2 中文预览版

**[下载 Windows 安装程序 Setup.exe](https://github.com/yuni16888/cc/releases/download/v0.7.2-preview/Setup.exe)**　·　[安装版 ZIP](https://github.com/yuni16888/cc/releases/download/v0.7.2-preview/A8-AI-0.7.2-Setup.zip)　·　[便携版 ZIP](https://github.com/yuni16888/cc/releases/download/v0.7.2-preview/A8-AI-0.7.2-Portable.zip)　·　[完整源码](https://github.com/yuni16888/cc/releases/download/v0.7.2-preview/A8-AI-0.7.2-Source.zip)

## 在手机上使用电脑里已经配置好的助手

适用于 Windows 10 / 11 x64。覆盖安装前退出旧版托盘，备份 `%LOCALAPPDATA%\A8AI`。预览版未签名，请核对来源和 [ZIP 校验值](https://github.com/yuni16888/cc/releases/download/v0.7.2-preview/SHA256SUMS.txt)。

1. **选助手**。默认沿用本机配置。用 CC Switch 配好 Codex 后，选「ChatGPT · Codex」直接下一步。若依赖本地代理，请保持代理运行。手动登录、API Key、中转站和模型都在「高级设置」里。
2. **绑定 Telegram**。在电脑填 Bot Token，获取配对码。私聊机器人发送配对码，回到电脑核对本人数字 ID。
3. **选项目**。先选练习文件夹，确认后保存启动。手机私聊机器人点「开始」，发送「只回复收到，不要使用工具」。电脑需保持开机联网。

只用飞书、微信或 QQ 等平台可跳过 Telegram，在「聊天平台」里配置。也可以多平台同时启用，各自设置授权。

## 哪些助手可以连接

新连接优先寻找本机可调用的助手。Codex、Claude Code、DeepSeek Harness 和 OpenCode 缺少独立组件时可确认安装。如果已安装并能识别 Gemini CLI、GitHub Copilot、Kimi、Qoder、iFlow 或 Antigravity，也可以直接选择。Kimi 默认计划模式。旧连接保留原组件优先级。

检测到程序或配置不代表账号可用。只登录 ChatGPT 等桌面聊天软件不一定具备助手调用权限。A8 不读取聊天窗口。桌面内置组件为实验性功能。

## 验证记录

保留原版 21 个平台类型与 15 个助手适配器。26 个 Go 包回归通过，含缓存。使用真实本机助手、模拟模型接口和模拟 Telegram 检查消息与会话。飞书、微信、QQ 等通过离线配置与权限测试。未使用个人账号、真实中转站或手机联调。

[Windows 安装、启动、0.7.1 覆盖升级及卸载验证](https://github.com/yuni16888/cc/actions/runs/52886267482)

Setup.exe 的 SHA256 为 `b659cb68375d1b8b44b2c90700af0f19483677f4b458247acdca9bfd90737388`。

[在线浏览源码](https://github.com/yuni16888/cc/tree/source-v0.7.2)　·　[中文教程](https://github.com/yuni16888/cc/blob/source-v0.7.2/使用指南.md)　·　[多平台教程](https://github.com/yuni16888/cc/blob/source-v0.7.2/docs/a8-platforms.md)　·　[测试报告](https://github.com/yuni16888/cc/blob/source-v0.7.2/TEST_REPORT.md)　·　[已知问题](https://github.com/yuni16888/cc/blob/source-v0.7.2/KNOWN_ISSUES.md)

[查看发布页](https://github.com/yuni16888/cc/releases/tag/v0.7.2-preview)
