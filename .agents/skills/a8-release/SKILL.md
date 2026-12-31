---
name: a8-release
description: 构建 Windows x64 本地发布包并复核 Setup.exe、Portable.zip、源码、许可证和 SHA256。
---

在仓库根目录检查 git status、测试报告、已知问题、版本和依赖锁定。使用 a8-regression 完成回归。在 Go 1.25+、Python 3.10+、NSIS 3.11 amd64-unicode 环境运行 python3 packaging/a8.py build。需要时设置 MAKENSIS 与 NSISDIR。只使用全新的输出子目录，避免混入旧文件。

检查两个程序和安装器 AMD64 文件头。Windows 上执行 cmd/a8 的 DPAPI 往返、离线子进程与关闭测试。兼容层结果须单列。安装卸载与覆盖更新必须用独立测试用户，不能删除实际用户数据。把测试结果与 HANDOFF.md 一并提交。

执行 python3 packaging/a8.py package。核对 git archive HEAD 的源码、便携包内没有令牌或用户文件，独立重算 SHA256。若修正源码或文档，重新构建并打包。只交付本地文件，未获授权禁止发布、推送与上传。

0.6 及之后的预览版须确认版本与上版输出目录分离，tg-cache、第三方组件及开发者凭据不得进包。核对 a8-06.md 和使用指南，检查旧版覆盖安装、卸载与双版本互斥。保留开发者凭据入口的关闭状态，首次启动不得下载或运行可选组件。

0.7 新增 docs/a8-07.md。验证 Windows Node 与 Claude 的真实归档和 npm 依赖锁，避免把缓存、运行时或用户目录加入归档。记录 DS、GPT 和 CC 版本。Windows 安装测试分别核对全新安装和从 0.6 覆盖安装，卸载后确认程序目录状态及用户数据保留规则。兼容层和本机结果单独记录。
