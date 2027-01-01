# cc · A8 AI 0.7.4 中文预览版

**[下载 Windows 安装程序 Setup.exe](https://github.com/yuni16888/cc/releases/download/v0.7.4-preview/Setup.exe)**　·　[安装版 ZIP](https://github.com/yuni16888/cc/releases/download/v0.7.4-preview/A8-AI-0.7.4-Setup.zip)　·　[便携版 ZIP](https://github.com/yuni16888/cc/releases/download/v0.7.4-preview/A8-AI-0.7.4-Portable.zip)　·　[完整源码](https://github.com/yuni16888/cc/releases/download/v0.7.4-preview/A8-AI-0.7.4-Source.zip)

## DS 同一会话续聊和回显

1. 在电脑选 **DS · DeepSeek Harness**，认证选 **沿用本机助手配置**。使用和桌面端相同的 Windows 用户、DS 数据目录及项目文件夹。已有可用的 DS 中转站配置也可以沿用。单独在 A8 填写密钥或中转站会使用独立会话库，看不到原桌面会话。
2. 先让电脑上的 DS 完成本轮并关闭那条会话。手机私聊机器人，点 **会话 → 电脑会话**，按标题或短 ID 选择。列表按创建时间从新到旧，支持翻页。有的版本或旧会话没有可用标题，可以选中后在 A8 里重命名。
3. 选中后先看 **DS 最近对话**，再直接发消息。DS 会按原 ID 恢复自己的上下文。切去其他会话后，也可从「会话」点之前的条目再点「切换会话」。如果恢复失败，A8 保留原绑定，请先关闭占用它的客户端，再重发消息。
4. 换回电脑前等手机这一轮结束，空闲约 5 秒后 A8 开始保存并释放会话。关闭期间可能还要等几秒。电脑上重新打开原记录即可继续。一次只在一端发消息。需要进程长期运行时，在助手高级设置中关闭 DS 交替使用选项。
5. 仅启用本人 Telegram 私聊时，点 **会话 → 当前会话 → 刷新回显** 可查看电脑最近保存的公开消息。点 **同步电脑 → 开启同步** 后，每 5 秒轮询，有变化时更新同一张卡片，最多 30 分钟。可点「停止同步」。卡片会把内容发送到 Telegram，请勿在会话中输入凭据。

回显最多 4 条公开文字，每条预览约 360 字。DS 自行决定恢复的上下文长度，受模型窗口和压缩影响。回显不会把聊天全文复制给模型。v4 本机文件无法读取时，若有 A8 本地消息，会单独标注来源。原生会话即使不能预览，也可以尝试通过官方接口恢复。

## 安装与限制

- 只适配 DeepSeek Harness。普通 DeepSeek 聊天客户端、个人 ChatGPT 历史不在此范围。同一条会话的写入权由 DS 控制。关闭会话可能需要退出仍在占用它的客户端，禁止手动删锁。暂停或长驻任务需注意默认的 5 秒空闲关闭。
- DS 原生回显只支持默认本地 v4 JSONL 与 Zstd 记录。限制输入 16 MiB、解压后 64 MiB、单行 4 MiB、20 万条事件。旧格式、定制后端、网络目录、未落盘或损坏的文件可能没有预览。压缩摘要、思考、工具结果及附件不在预览范围。历史全文导出仍按 A8 本地记录处理。
- 仅本人单平台私聊允许读取 DS 原生消息。标题依赖官方缓存，可能滞后或只显示短 ID。其他平台及多平台配置保留。没有已知归属的本机会话只应在本人可信的项目中使用。
- 未在用户的 iPhone、官方 DS 图形桌面、真实账号与真实中转站上联调。Windows 发布包未签名。安装前退出旧版托盘并备份 %LOCALAPPDATA%\A8AI，核对校验值。

## 验证记录

已使用真实 DeepSeek Harness 0.4.0-rc.2 进程验证六轮双会话上下文、跨进程恢复与最近四条回显。Telegram 和模型接口使用回环模拟。保留原有 Codex、Claude Code、OpenCode、飞书、微信、QQ 等支持。

[Windows 会话测试、安装、启动、从 0.7.3 升级和卸载](https://github.com/yuni16888/cc/actions/runs/53082713022)

Setup.exe 的 SHA256 为 `07db1a0a75ebac1b85d131fd75fe128e562dbe10fea0760f31a8f111cd727223`。

[在线浏览源码](https://github.com/yuni16888/cc/tree/source-v0.7.4)　·　[中文教程](https://github.com/yuni16888/cc/blob/source-v0.7.4/使用指南.md)　·　[多平台教程](https://github.com/yuni16888/cc/blob/source-v0.7.4/docs/a8-platforms.md)　·　[测试报告](https://github.com/yuni16888/cc/blob/source-v0.7.4/TEST_REPORT.md)　·　[已知问题](https://github.com/yuni16888/cc/blob/source-v0.7.4/KNOWN_ISSUES.md)

[查看发布页](https://github.com/yuni16888/cc/releases/tag/v0.7.4-preview)
