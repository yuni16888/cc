# DS 同进程双端会话实验

本目录仅供隔离测试，未加入 Windows 程序。请勿把测试插件安装到日常使用的 DS 中。它会在测试结束时退出临时进程。

在安装了 Node 24 和官方 DSH 0.4.0-rc.2 的 Linux 测试环境，将 A8_TEST_DSH 设为官方 DSH 的 lib/bin.js 绝对路径，在本目录运行 `python3 run.py`。脚本以临时 HOME 和 DSH_HOME 加载 Web profile，仅连接回环模拟模型。测试通过的最后一行应为 `status 0 2`。

两个订阅者在同一插件中调用 [sessionController](https://github.com/deepseek-ai/deepseek-harness/blob/dsh-v0.4.0-rc.2/packages/api/session-controller/README.zh.md)。第一个提问收到流式结果时，第二个提问排队。验证两个订阅者都看到完整回复和两个轮次结束，第二轮模型请求保留首问、首答和新问题，原 Agent 对象不变。

此处只验证官方 Host 能力。Windows 安装、真实界面与 Telegram、授权范围、事件归属、审批、取消与断线重连仍需另行集成与测试。
