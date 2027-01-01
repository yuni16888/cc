# cc · A8 AI 0.7.5 中文预览版

**[下载 Windows 安装程序 Setup.exe](https://github.com/yuni16888/cc/releases/download/v0.7.5-preview/Setup.exe)**　·　[安装版 ZIP](https://github.com/yuni16888/cc/releases/download/v0.7.5-preview/A8-AI-0.7.5-Setup.zip)　·　[便携版 ZIP](https://github.com/yuni16888/cc/releases/download/v0.7.5-preview/A8-AI-0.7.5-Portable.zip)　·　[完整源码](https://github.com/yuni16888/cc/releases/download/v0.7.5-preview/A8-AI-0.7.5-Source.zip)

## 启动后直接接着聊

1. 在 A8 选 **GPT · Codex** 或 **DS · DeepSeek Harness**，选 **沿用本机助手配置** 和电脑相同的项目文件夹。只启用本人 Telegram 私聊。已在助手里配置好的中转站可以继续使用。
2. 启动 A8 连接或切换到这个助手后，等机器人提示 **已选最近会话**。直接发消息会尝试恢复这条会话的原生上下文。启动只选中记录，不会替你提问、占用会话或推送对话正文。没有可用历史时可直接开始。静默启动不发送欢迎消息。
3. 想另聊，点底部 **💬 新建**。要重新找最近保存的记录，点 **📂 会话 → 最近会话**。要指定旧聊天，点 **会话 → 电脑会话**（DS）或 **会话 → 电脑历史**（Codex）。手选后不会随每条消息或 Telegram 网络重连跳转。再启动 A8 连接会重新判断。
4. 最近按本机记录最后写入时间判断，和电脑窗口当前显示的聊天可能不同。可在 **会话 → 当前会话** 核对。电脑仍独占时可以查看已保存的回显，但要等电脑释放会话才能继续发言。DS 若持续占用，请在系统托盘退出 DS。A8 无需退出。
5. 同一时间有多条最新记录、记录不可核验时保留原选择，请手选。自动换到另一条会话后，旧按钮和启动前的离线消息会被拦截，请核对后重发。

- 仅限本人 Telegram 单平台主私聊。飞书、微信、QQ 和多平台同时运行仍沿用既有手动会话逻辑。普通 ChatGPT 个人聊天与普通 DeepSeek 聊天不在范围内。
- A8 单独填写的 Codex 密钥和中转站可能共用本机历史，保留手选以免自动把其他供应商的上下文带过去。DS 托管配置在各自的隔离会话库中自动选择。已在本机助手配置的供应商仍由该助手管理。相同 Windows 用户尚未标明归属的本机聊天，限本人可信项目使用。
- 文件复制、恢复和后台写入可能影响顺序。DS 仅支持可核实的 v4 日志，超过 4096 条或记录头异常需手选。DS 冷启动可能等待较长时间。Codex 沿用本地扫描和损坏记录跳过规则。欢迎提醒关闭时离线保护依赖电脑时间，临界同秒发出的消息可能需重发。
- 本版未提供免退出共享桌面写入。DS 官方 Host 双订阅只在隔离测试中验证。电脑切走窗口或按 X 不保证释放。真实 iPhone、Windows 桌面助手、个人账号与公网模型尚未联调。安装包未签名，请退出旧版 A8 托盘并备份 %LOCALAPPDATA%\A8AI 后再更新。

## 验证范围

真实 DS 与 Codex 进程使用测试项目和模拟模型。DS 六轮测试验证从 B 自动选回电脑刚更新的 A，未混入 B。Codex 检查原生线程标识及电脑更新后的记录。Telegram 使用模拟服务。免退出实验仅验证 DS Web Host 双订阅。

[Windows 原生测试、安装、启动、从 0.7.4 升级和卸载](https://github.com/yuni16888/cc/actions/runs/53084918366)

Setup.exe 的 SHA256 为 `ee3f26233cd3ff55e92eb3a61a6660e711334e787316667bba9be694b72fd762`。

[在线浏览源码](https://github.com/yuni16888/cc/tree/source-v0.7.5)　·　[中文教程](https://github.com/yuni16888/cc/blob/source-v0.7.5/使用指南.md)　·　[多平台教程](https://github.com/yuni16888/cc/blob/source-v0.7.5/docs/a8-platforms.md)　·　[测试报告](https://github.com/yuni16888/cc/blob/source-v0.7.5/TEST_REPORT.md)　·　[已知问题](https://github.com/yuni16888/cc/blob/source-v0.7.5/KNOWN_ISSUES.md)

[查看发布页](https://github.com/yuni16888/cc/releases/tag/v0.7.5-preview)
