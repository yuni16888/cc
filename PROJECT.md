# A8 AI

## 0.7.5 中文预览版

基于 CC-Connect v1.5.5。保留多平台与原有认证。新增 Codex 和 DS 启动选最近会话、手动重选和离线消息保护。

## 0.7.4 中文预览版

基于 CC-Connect v1.5.5，保留现有平台、助手和认证路径。新增 DS 官方同 ID 接力、已保存问答回显、主动刷新和限时同步。优先使用桌面端已有配置。

## 0.7.3 中文预览版

基于 CC-Connect v1.5.5，Windows x64。此版本改进自选路径的 DeepSeek Harness 发现，支持同一条本机 Codex 记录在电脑和手机间交替续聊。个人 ChatGPT 记录与 Codex 记录分属不同接口。后续章节列出旧版背景。

**0.7.2 中文预览版**　上游 CC-Connect v1.5.5。默认沿用本机助手的配置。Telegram 仅是快捷向导入口，原有平台与助手注册不变。每次由 Windows 控制台启用一套配置，支持同一项目同时连接多个平台。下文为历史记录。

**0.7.1 中文预览版**　以 Telegram 私聊收发为验收目标。公开仓库 yuni16888/cc。上游基线未变。下文保留 0.7 的历史背景。

**0.7 Windows x64 中文预览版**　同一个 Telegram 私聊机器人可以切换已授权的 DS（DeepSeek Harness）、GPT（Codex）、CC（Claude Code）以及 OpenCode 配置。每次一个活动配置，可同时运行多个平台。上游适配器和原有命令保留。新手从 docs/a8-07.md 开始。

Windows x64 上的多平台、多助手连接工具，重点优化本人 Telegram 私聊，基于 chenhg5/cc-connect 的 v1.5.5 稳定版。当前为 0.7 预览分支。核心交付目标是让 iPhone 或 Android 用户通过私聊操控电脑上的真实助手。手机无需浏览器，电脑端使用本机 Edge 应用窗口或默认浏览器。需要网络和可信的模型服务。

从 HANDOFF.md 开始恢复开发。接口设计在 ARCHITECTURE.md，复用依据在 FEATURE_MATRIX.md。用户安装见 使用指南.md。验收需要同时阅读 ACCEPTANCE.md、KNOWN_ISSUES.md 和 TEST_REPORT.md。二次开发保留原版 README、历史变更说明与插件源码。构建和回归使用 .agents/skills 中的项目技能。

0.6 的界面、权限和文件模式以 docs/a8-06.md 为准。之前的网页模拟保留作设计记录，不能用于判断真机兼容性。
