# A8 AI 0.7.5 开发交接

## 0.7.5 当前交接

1. 完成 Codex 和 DS 启动选最近会话、本人私聊手动重选、一键新建、自动切换后离线保护、存储读取失败保护。保留原有手动选取和会话释放。
2. 本地 feature/a8-recent-075，基线 a8-v0.7.4-preview，公开源码分支 source-v0.7.5。产品二进制代码提交 e954fb4c，随后补充实验、测试与文档。
3. 尚未完成 Windows DS 桌面与 Telegram 免退出共用同一进程。已在隔离的真实 DSH Web Host 验证两个订阅者共用同一个 Agent。
4. 桌面占用、文件修改时间、DS 日志与白名单限制见 KNOWN_ISSUES.md。原生写入冲突须保留原 ID，不开分支。
5. 涉及 core/a8_recent*、a8_sessions、engine、session，agent/codex/a8_recent*，agent/acp/a8_dsh*，platform/telegram、cmd/cc-connect/main.go、cmd/a8/index.html、internal/a8 启动配置及验证、testdata/dsh-host、packaging 和文档。公开仓库可用 git diff --stat HEAD^ HEAD 查看。
6. 分层测试结果见 TEST_REPORT.md。安装版与便携版校验及原生安装测试以本次发行页为准。
7. 下一步先在隔离的 Windows 测试机验证桌面插件安装与移除，再实现显式开启、本机授权、同项目会话 ID 校验、轮次归属与去重。验证双端消息顺序、审批、停止、错误回执、断线和旧客户端兼容。不得复制桌面凭据或删除锁。
8. 开发恢复命令如下。依赖见 packaging/README.zh-CN.md。

```sh
git clone --branch source-v0.7.5 https://github.com/yuni16888/cc.git
cd cc
git switch -c feature/dsh-shared-host
go test ./core ./platform/telegram ./agent/acp ./agent/codex -run '^TestA8(Recent|DSHRecent)'
python3 packaging/a8.py test
python3 packaging/a8.py build package
```

## 0.7.4 · 当前交接

1. 已完成 ACP 恢复、同项目列表、标题、最近消息回显、同步卡与跨进程测试。已保留旧助手、平台和认证路径。
2. 本地分支 feature/dsh-handoff-074，基线 a8-v0.7.3-preview，公开快照 source-v0.7.4，Windows x64 中文预览版。
3. 未完成真实设备、多日运行、其他 DS 后端及版本验证。上游锁限制双端同时写入。
4. 需要沿用本机配置和同一项目目录。单独配置的提供商继续隔离。大文件、压缩、刷新与进程后台运行限制见 KNOWN_ISSUES.md。
5. 改动集中在 agent/acp 的 list_sessions、session、a8_dsh_*，core 的 engine、a8_sessions、a8_handoff、a8_mirror，internal/a8 的 runtime、dsh、telegram 与验证用例，cmd/a8/index.html、cmd/cc-connect/main.go、go.mod、go.sum、packaging、项目技能及中文文档。公开分支用 git diff --stat HEAD^ HEAD 查看。
6. 六轮同一上下文、TG 模拟联动、回显安全检查与平台回归见 TEST_REPORT.md。原生 Windows 安装结果见该版发行页。
7. 下次首要任务为真实 Windows DS 和 iPhone 测试。分别建立两条带不同内容的会话，交替恢复，检查独占拒绝后重发、30 分钟过期、压缩后回显及重启后继续。仅记录脱敏结果。
8. 恢复命令如下。编译依赖详见 packaging/README.zh-CN.md。

```sh
git clone --branch source-v0.7.4 https://github.com/yuni16888/cc.git
cd cc
git switch -c feature/next
git diff --stat HEAD^ HEAD
python3 packaging/a8.py test
python3 packaging/a8.py build package
```

## 0.7.3 · 历史交接

1. 已完成 DS 动态定位、原生线程交替续聊与只读卡片、交接并发保护和已知归属过滤。
2. 本地 fix/dsh-discovery-073 基于 a8-v0.7.2-preview。公开快照 source-v0.7.3 保留上游 v1.5.5。上版安装程序可作回退，先备份数据。
3. 未完成个人设备端到端、多日运行、两端同时写入及普通 ChatGPT 历史访问。
4. 桌面进程可能继续持锁，发言前先关闭对端会话。休眠释放可能停止进程内后台任务。电脑历史无已知所有者时需按信任范围分开项目。详见 KNOWN_ISSUES.md。
5. 修改集中在 cmd/a8 的 dsh_*、bundled_dsh*、panel、bridge、desktop_apps、index，agent/codex 的 a8_history*、a8_handoff、appserver_session、list，core 的 engine、a8_sessions、a8_handoff、a8_mirror，cmd/cc-connect/main.go、internal/a8、packaging 与文档。用 git diff --stat HEAD^ HEAD 查看公开快照完整清单。
6. 回归、平台测试、模拟界面与真实进程接力详见 TEST_REPORT.md。原生 Windows 结果从发行页核实。
7. 下一步用非默认目录安装的官方 DS 检测与对话。验证 Windows 和 iPhone 同一线程三轮，逐次核对线程与原卡片，并测试强制断线、桌面持续持锁、旧卡片点击和 30 分钟过期。普通 ChatGPT 仅跟踪官方公开的个人会话授权范围，禁止读取其他客户端的登录材料。
8. 恢复开发前按 packaging/README.zh-CN.md 安装构建依赖。

```sh
git clone --branch source-v0.7.3 https://github.com/yuni16888/cc.git
cd cc
git switch -c feature/next
git diff --stat HEAD^ HEAD
python3 packaging/a8.py test
python3 packaging/a8.py build package
```

## 0.7.2 · 历史交接

1. **已完成**　优先本机助手、可跳过官方登录、三步向导、可跳过 Telegram、多平台权限回归及版本打包脚本。
2. **版本**　基于上游 v1.5.5，本地 feature/native-072，发布快照 source-v0.7.2。旧版 0.7.1 保留用于回退。原始上游仓库不作发布目标。
3. **未完成**　真实手机及各厂商账号、桌面内置组件、完整长期运行验收。
4. **问题**　看到配置不保证可调用。旧配置保持组件选择；高级设置与本机快捷方式的检测范围不同。具体见 KNOWN_ISSUES.md。
5. **文件**　cmd/a8 的 index、panel、discovery、native_agents、native_status、auth、bridge、worker、install 与测试，internal/a8 的 runtime、native 和测试，packaging/a8.py、check_assistants.py 与中文文档。用 `git diff --stat HEAD^ HEAD` 检查公开快照，私有开发分支用 `git diff --stat a8-v0.7.1-preview HEAD`。
6. **测试**　26 个 Go 包回归、20 个平台包、全注册、前端模拟和 CC Switch 场景通过。详见 TEST_REPORT.md 和发布页的 Windows 记录。
7. **下一步**　同一 Windows 用户用已配置助手向本人手机返回一条消息，核对 CC Switch 默认模型和切换后新会话。再用飞书测试独立白名单，最后断网恢复。只记录脱敏结果。
8. **恢复命令**　公开仓库执行下列命令，构建需按 packaging/README.zh-CN.md 安装依赖。不要把本机个人配置打入包中。

```sh
git clone -b source-v0.7.2 https://github.com/yuni16888/cc.git
cd cc
git switch -c feature/next
python3 packaging/check_assistants.py
python3 packaging/check_panel.py
python3 packaging/a8.py test build package
```

## 0.7.1 · 历史交接

本地 fix/chatgpt-detection-071，从 a8-v0.7-preview 继续。Windows 控制台、路径、内置组件、配置隔离和测试变更见 cmd/a8、internal/a8、packaging。公开源码分支从 0.7 快照继续，不含其他私有提交。先读本次 TEST_REPORT.md 与 KNOWN_ISSUES.md。
下一步在可用的真实 Windows 商店应用上逐项确认桌面包检测、内置组件 --version、官方授权、私聊实际回复与锁屏恢复。版本失败时保持原权限并测试独立组件。
恢复命令为 `git status -sb`、`go test -count=1 ./cmd/a8 ./internal/a8`、`python packaging/check_assistants.py`、`python packaging/a8.py test build package`。构建前安装项目列出的 Go、Python、NSIS 与网页依赖。下文是 0.7 发布前的历史记录。

## 0.7 发布前版本

私有 Windows x64 中文预览版。基线是 chenhg5/cc-connect v1.5.5，提交 61a3391dfa21fcdce5f60ab21329e6fcdfab5fdb。开发分支 release/a8-0.7，上版恢复点 a8-before-07。应用二进制版本 v1.5.5-a8.0.7，来自 cfd3b7b9。归档源码还包括后续测试报告与文档。未上传 GitHub，未对外发布。

## 已完成

- Windows 首次向导支持 DS、GPT、CC 和 OpenCode，复用原有加密、私聊绑定及多平台体系。支持按需下载固定版本。DS 官方客户端使用通用 ACP 注册入口。
- 手机使用新建、会话、模型、权限、任务、更多。更多 → 切换助手只列出当前目录已保存、可用且启用 Telegram 的其他配置。在 Windows「助手管理」可同目录添加助手。
- DS 和 CC 托管模式按服务地址区分原生数据目录，恢复失败不静默替换上下文。手机切换检查回调身份、运行状态和当前进程随机标识。已验证真实 CLI 和模拟 Telegram 服务的组合。
- 用户说明在 快速开始.txt、使用指南.md、docs/a8-07.md。验收和问题详见 TEST_REPORT.md、ACCEPTANCE.md、KNOWN_ISSUES.md。

## 修改文件

完整清单见 CHANGED_FILES.txt。分工和各自提交见 TASKS.md，版本决策见 DECISIONS.md。

|范围|维护入口|
|---|---|
|管理程序与安装|cmd/a8/index.html、panel.go、auth.go、worker.go、install*.go、probe.go|
|配置与适配器|internal/a8/runtime.go、dsh.go、claude.go、cmd/cc-connect/a8.go、agent/acp、agent/claudecode|
|工作进程与界面|core/engine.go、core/a8_profiles.go、a8_access_menu.go、a8_models.go、a8_menu.go、a8_sessions.go、a8_tasks.go|
|验证与发布|internal/a8/*test.go、core/a8_*test.go、packaging/check_assistants.py、packaging/a8.py、.github/workflows/a8-windows.yml|

## 测试结果与问题

Linux 真实 DSH、Codex、Claude Code 和 OpenCode 对接本机模拟模型。三助手六键与真实客户端库的回调选择验证到启动器通知边界。真实 iPhone 私聊、真实账号和付费接口均未接入。Wine 模拟 Windows 上查验了启动器、插件注册集合、离线工作进程、DPAPI、安装与卸载。具体复测结果以 TEST_REPORT.md 为准。DS 的依赖较多，启动耗时明显，Windows 兼容层首次跨进程测试超出旧的总时限，调整后整组 238.74 秒通过。CC 项目设置、自动钩子和审批行为受托管策略约束。外部活动会话不能接管，DS 的 ACP 也不能逐条回放电脑记录。

## 下一步

1. 在 Windows 10/11 的普通用户测试机上，备份已有数据，分别验证新装与覆盖安装，检测助手、首次下载、登录和权限。不要使用个人常用工程做破坏性测试。
2. 本机输入专属测试机器人的令牌并完成本人绑定。三套配置选择同一个临时 Git 目录，分别验证主页、写文件审批、拒绝、模型切换、恢复、停止、启动器重启后回到正确配置。另用未绑定账号检验拒绝。
3. 检查 DSH 原生版本更新后握手、模型目录和历史接口是否变化。先与固定版本对照测试，再更新 npm 依赖锁。验证官方 API 和用户所需中转站，记录实际计费边界，不提交凭据。
4. 依次补齐网络重连、开机重启、超大文件、跨平台长期运行及其他遗留项，依据 ACCEPTANCE.md 决定能否升到正式版。

## 恢复命令

有 Git 历史时先查看工作树。源码 ZIP 为快照，若在独立目录继续开发，先初始化本地 Git 并提交快照。构建需要 Go、Python、NSIS 和 Web 构建工具，普通安装用户无需这些工具。

```sh
git status -sb
git log -12 --oneline
git diff --stat a8-before-07..HEAD
go test -p 2 -run '^TestA8' ./agent/acp ./agent/claudecode ./core ./internal/a8 ./cmd/a8
python3 packaging/check_panel.py
python3 packaging/check_assistants.py
export A8_OUT="$PWD/dist/a8-07-recheck"
python3 packaging/a8.py test build package
cd "$A8_OUT"
sha256sum -c Release.sha256
sha256sum -c SHA256SUMS.txt
```

按 .agents/skills/a8-regression/SKILL.md 另跑真实 CLI。Windows 可在私有仓库手动触发 a8-windows.yml，本轮没有远程触发。未配置 CLI 时，跳过的测试不能作为真实通过证据。回退 0.6 前先在 0.7 选回 Codex 或 OpenCode，退出托盘并备份本机数据。
