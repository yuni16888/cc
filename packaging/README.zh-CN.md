# A8 AI 安装包维护说明

## 使用与卸载

安装版写入当前用户的 `%LOCALAPPDATA%\Programs\A8 AI`。桌面和开始菜单都能打开管理界面。便携版解压到一个单独目录后双击 `A8 AI.exe`，请保留旁边的 `cc-connect.exe`。两种版本共用 `%LOCALAPPDATA%\A8AI` 中的数据，同一用户请只运行一份。建议在首次安装前退出其他版本。

安装、覆盖更新和卸载时会请求正在运行的同用户实例退出。操作前请等待任务完成，以免中断工作。安装版可通过 Windows“设置 → 应用”卸载。卸载会去除程序、快捷方式和 A8AI 登录启动项，保留用户数据及已下载的助手。若不再使用，请先备份所需数据和聊天记录，再按需清理本机数据目录。不会删除工作项目、系统中原有的其他助手、它们的原生历史或 Telegram 云端聊天。

安装器没有捆绑开发工具链。助手安装功能从 registry.npmjs.org 下载已锁定的 Windows x64 包，先核对内置 SHA-512 值，再解包到本机用户数据下的 agents 子目录。当前固定版本为 Codex 0.180.0 和 OpenCode 1.19.6。Codex 下载约 166 MiB，OpenCode 约 77 MiB，建议预留 2 GiB 可用空间。支持已在 PATH 或程序目录中的原生 codex.exe 与 opencode.exe，仅有 npm 的 .cmd 脚本时建议使用向导安装。密钥不要放在安装目录或脚本中。

## 重新生成安装程序

1. 用含 amd64-unicode 组件的 NSIS 3.11 和 Python 3 构建。准备空白输出目录及其 Portable 子目录，放入已构建的 A8 AI.exe、cc-connect.exe、许可证和文档。检查未包含本机配置或日志。
2. 在仓库根目录运行 `python3 packaging/setup.py /绝对路径/输出目录`，如未安装到 PATH，可用 MAKENSIS 指定 makensis 路径，用 NSISDIR 指定 NSIS 数据目录。
3. 脚本按 Portable 文件树写出卸载清单，生成 x64 Setup.exe。运行前应核验发布校验和。NSIS 3.11 对通用文件名 Setup.exe 提示 9000 警告，Windows 可能应用安装兼容性处理。应从干净目录启动，避免与不受信文件混放。
4. 修改助手版本时同步检查 npm 公布的 dist.integrity、档案中的文件布局和许可条款，再更新 install.go。设置 A8_TEST_ARCHIVES 为存有两个 npm 原包的目录，运行 `go test ./cmd/a8 -run TestA8Native -v`。测试覆盖异常路径拒绝、错误摘要拒绝和原包解压查找，不会在 Linux 上执行 Windows 二进制。

图标源码在 icon.sh，可使用 ImageMagick 和 DejaVu Sans Bold 重新生成。

## 0.7 三助手适配

使用单独的 A8_OUT 路径，避免覆盖上一版产物。构建命令与上版一致。额外回归与 CLI 环境变量见 .agents/skills/a8-regression/SKILL.md。DSH 的依赖清单位于 cmd/a8/install_dsh_lock.go，生成命令写在文件开头。升级时同时核对版本、Node SHA256、依赖锁和 ACP 的真实开发者预览协议。用户首次安装所需网络和凭据见 docs/a8-07.md。请勿提交个人登录、令牌或运行时文件。
