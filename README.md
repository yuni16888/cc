# cc · A8 AI 0.7.1 中文预览版

**[下载 Windows 安装程序 Setup.exe](https://github.com/yuni16888/cc/releases/download/v0.7.1-preview/Setup.exe)**　·　[安装版 ZIP](https://github.com/yuni16888/cc/releases/download/v0.7.1-preview/A8-AI-0.7.1-Setup.zip)　·　[便携版 ZIP](https://github.com/yuni16888/cc/releases/download/v0.7.1-preview/A8-AI-0.7.1-Portable.zip)　·　[完整源码](https://github.com/yuni16888/cc/releases/download/v0.7.1-preview/A8-AI-0.7.1-Source.zip)

## 手机上用 Telegram 聊天

1. 在 Windows 10 / 11 x64 电脑上运行安装程序，选「ChatGPT · Codex」或其他助手，点「下一步」。不需要输入命令。
2. 如果检测到桌面内置组件，向导会优先尝试使用。Windows 拒绝运行时，可取消勾选内置组件再点「下一步」。缺少独立组件时，由你确认后联网下载。
3. 选「使用已有登录账号」，检测认证状态。需要时点「打开官方登录」。在电脑完成账号授权后，按向导绑定本人 Telegram，选择练习目录并保存启动。
4. 电脑保持开机联网。手机私聊机器人点「开始」，发送「你好，只回复收到，不要调用工具」检查响应。

## 本版变化

- 分开显示桌面应用、连接组件与登录状态。识别新版和经典版 ChatGPT、Claude、DeepSeek Harness、OpenCode。ChatGPT 对应 Codex 助手，不同步普通 ChatGPT 窗口中的对话。
- 内置组件复用为实验性功能，安装位置、版本和 Windows 权限会影响可用性。Claude 需使用独立 Claude Code。助手管理页还可核对其他上游命令。
- 独立组件下载目标为 Codex 0.180.0、Claude Code 2.1.358、DeepSeek Harness 0.4.0-rc.2 和 OpenCode 2.7.0。OpenCode 2.x 使用独立进程。旧配置可以继续使用已有安装。
- 升级前备份 `%LOCALAPPDATA%\A8AI`，退出旧版托盘。预览版未签名。请核对下载来源及 [ZIP 校验值](https://github.com/yuni16888/cc/releases/download/v0.7.1-preview/SHA256SUMS.txt)。

## 验证范围

26 个 Go 包回归通过，含缓存。真实本机助手与模拟模型服务测试通过，其中 Codex、Claude Code 和 DeepSeek Harness 另通过模拟 Telegram 收发。尚未在装有桌面应用的个人电脑上使用真实 Telegram、官方账号和付费模型联调。

[在线浏览源码](https://github.com/yuni16888/cc/tree/source-v0.7.1)　·　[中文教程](https://github.com/yuni16888/cc/blob/source-v0.7.1/使用指南.md)　·　[测试报告](https://github.com/yuni16888/cc/blob/source-v0.7.1/TEST_REPORT.md)　·　[已知问题](https://github.com/yuni16888/cc/blob/source-v0.7.1/KNOWN_ISSUES.md)

基于 [CC-Connect v1.5.5](https://github.com/chenhg5/cc-connect)，保留 MIT 许可证。

Setup.exe 的 SHA256 为 `54999478e80a86e8055038169069aa43e6e1d94f9f76119cd541d268623e7f4c`。

[GitHub Windows 安装验证](https://github.com/yuni16888/cc/actions/runs/52883269495)已通过。全新安装、程序后台启动和退出、从 0.7 覆盖升级、安装目录文件逐项校验及卸载均在 Windows 托管运行器完成。另在 Wine 复测了升级、卸载、DPAPI 和新版离线工作进程。未验证个人电脑上的商店版应用和官方登录。

## 版本和源码

[查看 0.7.1 发行页](https://github.com/yuni16888/cc/releases/tag/v0.7.1-preview)　·　[历史版本](https://github.com/yuni16888/cc/releases)

本仓库主页用于下载导航，完整源码在 [source-v0.7.1 分支](https://github.com/yuni16888/cc/tree/source-v0.7.1)。下载源码请用上方的“完整源码”链接。
