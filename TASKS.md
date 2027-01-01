# A8 AI 任务与文件分工

## 0.7.5 任务与执行者

- 已实现。主 Agent 负责公共选取、Telegram 启动和按钮、离线防护与集成。gpt_recent 负责 Codex 读取与独立审查，ds_recent 负责 DS 读取与真实进程验收。
- 模拟测试通过。ds_shared_check 使用真实 DSH Web Host 和两个模拟订阅者验证免退出路径。
- 未完成。桌面插件安装、本人授权、会话归属、双端权限与断网恢复，Windows 桌面及 iPhone 验收。

## 0.7.4 已执行分工

- [x] ds_history 完成官方 ACP 翻页、同项目过滤、标题及 v4 问答只读解析。
- [x] ds_resume 完成恢复和关闭协议、压缩事件处理、独立检查过期选择和监看停止。
- [x] ds_real 完成六轮跨进程上下文验证与回显顺序断言。
- [x] 主 Agent 完成 TG 交互、启动策略、切换保护、界面、真实助手与模拟 Telegram 集成回归、构建流程和中文文档。
- [ ] 用户真实 Windows 桌面、手机、第三方中转站及长期断网恢复联调。

## 0.7.3 分工与结果

- [x] cli_paths 完成 Windows 注册表发现和测试。
- [x] chatgpt_windows 完成开始菜单及桌面快捷方式的本机目标解析和测试。
- [x] sessions 完成项目目录规范化与只读快照，独立审查交接并修复两个并发问题。
- [x] chatgpt_review 核对 DS 安装方式和普通 ChatGPT 接口范围，补充三进程交接测试。
- [x] 主 Agent 完成 DS 进程发现、控制台、会话交接、同步卡、兼容命令过滤和集成回归。
- [ ] Windows 官方桌面软件、真实账号、iPhone 实机和断线长测。
- [ ] 双端同时写入与普通 ChatGPT 续聊均待官方支持。

## 0.7.2

- 已实现　cmd/a8 默认本机连接与三步向导、原生适配器、旧配置兼容、其他平台入口。
- 模拟测试通过　CC Switch 场景、同线程模型切换、平台白名单与命令权限隔离。
- 未完成　个人电脑上的真实助手账号、桌面组件、Telegram 和飞书联合验收。

## 0.7.1

- [x] 四助手检测、独立组件查找和官方安装包校验。
- [x] 验证 Telegram 模拟消息与本机助手收发。
- [ ] 验证真实商店版启动、个人授权、正式模型及手机联调。

状态以 ACCEPTANCE.md 逐项结论为准。里程碑表示代码进入仓库的阶段。V1.0 尚未通过验收。

|阶段|负责人和文件边界|交付与证据|状态|
|---|---|---|---|
|0.1|主负责人和 architecture，ARCHITECTURE、agent/codex、internal/a8/integration_test|上游审计、只读历史、真实 CLI 试验|已实现|
|0.2|telegram，platform/telegram、core/a8_menu、core/a8_models|本人私聊及中文菜单、模型搜索|模拟测试通过|
|0.2|sessions，core/a8_sessions、agent/opencode|会话整理、校验和导出、按会话选模型|模拟测试通过|
|0.3|live，core/a8_tasks、引擎事件、Codex 和 OpenCode 事件|公开计划、卡片、审批、队列、用量|模拟测试通过|
|0.4|windows，packaging/setup、cmd/a8/install 和应用图标|安装器、校验下载和便携版构建|存在限制|
|0.4|主负责人，cmd/a8 管理程序和 internal/a8 启动协议|中文向导、DPAPI、托盘、本机监管|存在限制|
|0.5|qa，cmd/a8/qa_test、internal/a8/telegram_test、注册测试、验收清单|独立验证、发现模型优先级问题并复测|模拟测试通过|
|0.5|live，cmd/a8/auth 系列|官方认证检测、登录保护|模拟测试通过|
|0.5|sessions，cmd/a8/channels.js 及使用指南|平台列表、编辑表单、开关和中文教程|模拟测试通过|
|0.5|主负责人，internal/a8/channels、core/platform_access、cmd/cc-connect、packaging/a8.py|多平台授权、全量编译、合并和交付|已实现|
|1.0|下一轮|Windows、真实账号、手机、断线和长期运行验收|未完成|

## 0.6 升级

|责任|工作|状态|
|---|---|---|
|telegram|平台层收发文件与身份校验|模拟测试通过|
|architecture|Codex 权限核验与原生子助手|存在限制|
|live|六键、授权与执行卡片|已实现|
|主负责人|Windows 许可、可选组件、启动协议、单文件回传、测试发布|存在限制|
|qa、windows|独立源码审查与整改跟踪|已实现|
|sessions|指南、快速开始与适配文档|已实现|

## 未完任务优先级

1. 先在隔离的 Windows 10 和 11 x64 环境验证初装、覆盖安装、卸载、托盘、重启和网络波动。以假项目检查越权、密钥和跨平台隔离。
2. 逐项验收真实账号与中转站。对照助手原生会话 ID、事件和账单。验证 Telegram 两种手机系统、真实文件收发及其他已授权渠道同时运行。
3. 在单一受管助手进程上实现本机输入和手机交接、跨重启任务索引及冲突保护。研究助手公开的暂停与继续能力。不能用旧记录冒充活动会话。
4. 按验收清单补齐项目级预算、成品清单和测试报告发现、账号管理、更新体验、更多助手向导与长期运行检测。

## 0.7 协作记录

|职责|文件范围|进度|
|---|---|---|
|主负责人|cmd/a8 的窗口、认证与工作进程，core/a8_*，internal/a8 的入口与 Telegram 验证，打包及交接|已集成，详见 TEST_REPORT.md|
|architecture|agent/acp、internal/a8/dsh*|已提交 fd9202f3|
|sessions|agent/claudecode、internal/a8/claude*|已提交 c3a052b1|
|windows|cmd/a8/install*|已提交 387fc8d8|
|qa|core/engine.go、core/a8_resume07_test.go|独立审查并修复 cd9d40da|
|telegram|packaging/check_assistants.py|模拟测试通过 3836e5e3|
|live|首页、中文教程、快速开始和认证文档|已提交 06badff8|

仍需在 Windows 10/11 和真实 iPhone 完成全链路、断网及重启验收，后续项目参照 ACCEPTANCE.md，不删除 0.6 未完成项。
