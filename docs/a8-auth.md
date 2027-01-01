# 在 Windows 上为助手选择认证方式

## 0.7.5 启动时选择会话的授权范围

A8 单独填写的 Codex 密钥和中转站可能共用本机历史，保留手选以免自动把其他供应商的上下文带过去。DS 托管配置在各自的隔离会话库中自动选择。已在本机助手配置的供应商仍由该助手管理。相同 Windows 用户尚未标明归属的本机聊天，限本人可信项目使用。

## 0.7.4 DS 会话库

在电脑选 **DS · DeepSeek Harness**，认证选 **沿用本机助手配置**。使用和桌面端相同的 Windows 用户、DS 数据目录及项目文件夹。已有可用的 DS 中转站配置也可以沿用。单独在 A8 填写密钥或中转站会使用独立会话库，看不到原桌面会话。

## 0.7.3 账号和聊天记录的区别

**日常问答与历史记录**　连接能用 GPT 的 Codex 后，可以直接在 TG 问「请把这段话改得礼貌些，只用文字回答」。这条问答保存在 Codex 会话里，仍按你的助手权限运行。普通 ChatGPT 个人聊天列表不能导入或续聊。[CC-Connect 原版说明](https://github.com/chenhg5/cc-connect/blob/v1.5.5/docs/usage.zh-CN.md#L134-L152)介绍了调用内置 Codex 的方式。[OpenAI 授权范围](https://developers.openai.com/siwc/token-sharing-open-source/)明确不包含个人对话。

## 0.7.2 默认接入

新连接优先使用当前 Windows 用户的助手。CC Switch 等工具已为助手配置好供应商时，保持模型留空即可继续配对。只有需要官方账号时才手动发起登录。配置文件存在不代表账号、套餐或接口已验证。新版保留旧连接记录的组件选择。

## 桌面组件

内置组件只使用助手本机认证。需要手动填 API 地址或密钥时，请在第一步取消内置组件选项。A8 检测的是组件报告的登录状态，不能确认浏览器或桌面窗口中登录的是同一账号。Claude 桌面应用仍需额外的 Claude Code。DeepSeek Harness 检查 ACP 入口和环境变量，无法代替正式请求。

在电脑向导先选助手，需要时再展开「高级设置」。切换助手、协议或认证方式后请重新核对地址、密钥与模型。**不要把密码、授权链接、验证码、Cookie、Bot Token 或 API Key 发给机器人。**

## 沿用本机助手配置

用平常开发时的 Windows 用户运行 A8 AI。模型 ID 可留空，先沿用助手默认值。按下表在本机检测。只有助手明确反馈未登录或未列出凭据时，A8 才会为支持的助手打开官方登录窗口。已有凭据、检测超时或结果不明确时不会自动覆盖、注销或重置。换账号请在官方助手中操作。

| 助手 | 检测内容 | 如何继续 |
| --- | --- | --- |
| GPT · Codex | `codex login status`，区分 ChatGPT 登录和 API Key | 需要登录时点「打开官方登录」，按 `codex login` 提示在电脑完成。 |
| CC · Claude Code | `claude auth status --json`，确认是否已登录或存在 API 凭据 | 明确未登录时可从电脑启动 `claude auth login`。已有模式沿用用户级配置，A8 对本轮工具权限另有限制。 |
| DS · DeepSeek Harness | 「检查环境变量」只判断当前进程能否看到 `DEEPSEEK_API_KEY` | A8 不提供 DS 网页登录。沿用本机 ACP 配置时，助手已存凭据可能优先于环境变量。未发现变量也可能有可用凭据。不熟悉 ACP 时建议选「使用官方 API Key」。 |
| OpenCode | `opencode auth list` 列出供应商凭据，也可能列出环境变量 | 点「打开官方登录」后在 `opencode auth login` 中选供应商。手填模型请用「供应商/模型」。 |

登录命令在单独的 Windows 窗口执行，手机不能发起登录。完成后再点「检测认证状态」，随后从手机发一条只读任务。检测到凭据不代表指定模型、额度、工具或订阅可用。官方账号订阅和 API 计费请分别向服务商确认。

OpenCode 已有模式保留进程变量 `OPENCODE_CONFIG_CONTENT` 中的 JSON 配置。A8 只为子进程合并权限限制，禁止访问外部目录，对编辑、命令及网络请求保留拒绝或改为询问。复杂规则可能按拒绝处理。无法解析的内联配置会阻止启动。带注释的 JSONC 请改用官方配置文件或纯 JSON。

## 使用官方 API Key 或自定义中转站

官方方式自动填入服务地址。中转方式请使用受信任服务商提供的接口根地址，远程必须使用 HTTPS。本机回环地址可使用 HTTP。不要把密钥、查询参数或具体请求路径（如 `/responses`、`/messages`、`/chat/completions`）放进地址。

| 助手 | 支持的协议 | 官方根地址 |
| --- | --- | --- |
| GPT · Codex | OpenAI Responses | `https://api.openai.com/v1` |
| DS · DeepSeek Harness | Chat Completions | `https://api.deepseek.com` |
| CC · Claude Code | Anthropic Messages | `https://api.anthropic.com/v1` |
| OpenCode | Chat Completions 或 Anthropic Messages | 按协议分别选择 OpenAI 或 Anthropic 的官方地址 |

- 兼容中转站可以直接使用对应密钥，不要求在手机或电脑登录 ChatGPT。请先核对服务商是否允许该助手、流式输出和工具调用。CC 的中转根地址建议以 `/v1` 结尾。只有 OpenAI 风格聊天接口的地址不能直接用于 CC 或 Codex。
- 填入服务商给出的准确模型 ID。无法获取模型列表时可手动填写。DS 官方模式用助手自己的模型目录，DS 中转模式每行一个模型 ID。其他助手可用「模型ID=中文别名」。OpenCode 的密钥模式无需手填 `a8/` 前缀。
- 点「测试流式回答」与「测试工具调用」。请求可能计费。通过后还要保存并启动，再从手机验证真实项目读写与审批。测试不会验证所有模型、服务商扩展和本机工具。
- DS 和 CC 托管密钥使用各自的独立数据目录。切换凭据来源后，看到的原生历史可能不同。CC 会限制设置来源并禁用钩子，原来在本机启用的扩展行为可能不同。

A8 保存的连接配置受当前 Windows 用户的 DPAPI 保护。助手自行保存的凭据、历史、项目文件及导出内容不在这项保护范围内。不要共享用户配置目录。官方在线授权和实际计费服务仍需使用本人账号验证。

## 官方参考

[Codex 认证](https://developers.openai.com/codex/auth) · [DeepSeek API](https://api-docs.deepseek.com/zh-cn/) · [Claude Code 认证](https://code.claude.com/docs/en/authentication) · [OpenCode 供应商](https://opencode.ai/docs/cli/providers/)
