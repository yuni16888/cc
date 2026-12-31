# A8 AI 多平台配置参考

本表按 CC-Connect v1.5.5 的插件注册代码、各平台构造函数和消息接收逻辑核对。20 个平台目录对应 21 个 type，飞书和 Lark 共用同一个插件。全量编译保留这些适配器，仍需各平台开通服务和授权。中文常驻键盘、私聊配对和动态任务卡针对 Telegram，其他平台沿用各自的命令、审批和附件能力。

## 怎么使用

1. 在本机控制台点「聊天平台」。只用飞书等平台时可在向导第二步跳过 Telegram。需要更多渠道时，根据平台名称找到下方的 type 和 JSON 示例。每段只含 options，适用于接收平台选项的 JSON 输入框。上游 config.toml 使用 TOML 语法，不能原样粘贴 JSON。
2. 在平台控制台创建本人授权的机器人，启用消息接收和发送权限。把尖括号及示例账号、域名、路径替换为实际值。ID 保持字符串格式。若向导已单独设置本人 ID 或密钥，以向导对应字段为准。
3. allow_from 限制允许操作电脑的身份。请只填本人，不要留空或使用通配符。它在部分平台代表邮箱、成员 ID 或会话 ID，不能跨平台复用。严格限制为私聊时，请同时在平台后台关闭群组或频道入口。部分平台会把群组内本人触发的回复发送给整个群组。
4. 保存前核对项目路径。先从本人账号询问当前目录，再核对电脑日志和机器人回复。切换电脑端配置前等待当前任务结束，避免中断。不要向聊天窗口发送密钥或配置文件。

## 无需向电脑开放入站网络的常用接入方式

### Telegram `telegram`

通过官方 BotFather 创建专用 Bot，使用 Token 长轮询。A8 私聊模式由本机配对向导生成选项，只允许一位已确认的数字 ID。若已有其他程序在使用同一 Bot，先停止该轮询器或解除原 Webhook。

```json
{"token":"<机器人 Token>","allow_from":"<本人 Telegram 数字 ID>","a8":true}
```

### 飞书 `feishu`

在飞书开放平台创建企业自建应用，启用机器人和长连接事件订阅，添加 im.message.receive_v1。填写 App ID、App Secret 及本人在该应用下的 Open ID。也可用 allow_chat 限制群聊。

```json
{"app_id":"<飞书 App ID>","app_secret":"<飞书 App Secret>","allow_from":"<本人 Open ID>"}
```

### Lark 国际版 `lark`

使用 Lark Developer Console 的应用和用户 Open ID，订阅消息接收事件。与飞书一样，默认走 WebSocket。设置 encrypt_key 会改用需要外部回调的 Webhook。

```json
{"app_id":"<Lark App ID>","app_secret":"<Lark App Secret>","allow_from":"<本人 Open ID>"}
```

### 钉钉 `dingtalk`

创建企业内部应用，启用机器人并选择 Stream 模式。allow_from 使用员工 Staff ID。机器人编码与 client_id 不同时另填 robot_code。

```json
{"client_id":"<Client ID>","client_secret":"<Client Secret>","allow_from":"<本人员工 ID>"}
```

### 企业微信智能机器人 `wecom`

在企业微信配置长连接机器人，填写 Bot ID、Secret 和本人企业成员 UserID。mode 必须写 websocket，避免误选文末的回调模式。

```json
{"mode":"websocket","bot_id":"<Bot ID>","bot_secret":"<Bot Secret>","allow_from":"<本人企业 UserID>"}
```

### 个人微信 `weixin`

使用平台授权产生的 iLink 机器人令牌，走长轮询。使用授权接入后提供的微信用户标识，不填昵称。上游另提供微信登录向导，详见 docs/weixin.md。

```json
{"token":"<iLink Bot Bearer Token>","allow_from":"<本人 iLink 用户 ID>"}
```

### QQ 官方机器人 `qqbot`

在 QQ 开放平台创建机器人，填写 App ID 和 App Secret。私聊使用 user_openid，群聊使用 member_openid。正式和沙箱环境的授权范围可能不同。

```json
{"app_id":"<QQ App ID>","app_secret":"<QQ App Secret>","allow_from":"<本人 User OpenID>"}
```

### 腾讯元宝 `yuanbao`

在机器人后台获取应用凭据。将 App Key 和 App Secret 用一个英文冒号连接成 bot_token，白名单填发送者 Open ID。使用 WebSocket 长连接。

```json
{"bot_token":"<App Key>:<App Secret>","allow_from":"<本人 Open ID>"}
```

### WPS 协作 `wps-xiezuo`

在 WPS 开放平台创建应用，开启事件 WebSocket 推送并配置收发消息权限。限制发送者 WPS 用户 ID。

```json
{"app_id":"<WPS 应用 ID>","app_secret":"<WPS 应用密钥>","allow_from":"<本人 WPS 用户 ID>"}
```

### WPS AgentSpace `wps-agentspace`

仅使用本人获准使用的 WPS 应用及登录凭据。allow_from 按会话 ID 过滤，选择只有本人的会话。上游未提供 wps_sid 时会尝试环境变量或交互登录，可能另行写入配置，后台进程不宜依赖交互登录。

```json
{"app_id":"<WPS 应用 ID>","wps_sid":"<本人授权的 WPS SID>","allow_from":"<本人专属会话 ID>"}
```

### 微博私信 `weibo`

开通微博机器人私信能力，使用应用 ID、应用密钥连接 WebSocket。白名单对应私信的 fromUserId。

```json
{"app_id":"<微博应用 ID>","app_secret":"<微博应用密钥>","allow_from":"<本人微博用户 ID>"}
```

### 推推 `tuitui`

开通推推机器人并获取应用 ID 和密钥。示例禁用群组与频道，单聊按本人账号授权。

```json
{"app_id":"<推推应用 ID>","app_secret":"<推推密钥>","allow_from":"<本人账号>","group_policy":"disabled"}
```

### Slack `slack`

启用 Socket Mode，以 Bot Token 授权工作区机器人，以 App-Level Token 建立长连接。订阅私聊消息并授予读取和发送权限，白名单用 Slack 成员 ID。

```json
{"bot_token":"<Bot Token>","app_token":"<App-Level Token>","allow_from":"<本人 Slack 成员 ID>"}
```

### Discord `discord`

在开发者后台创建 Bot 并启用读取消息内容所需的 Message Content Intent。使用 Bot Token，经 Gateway 接入。请使用本人用户数字 ID。

```json
{"token":"<Discord Bot Token>","allow_from":"<本人 Discord 用户 ID>"}
```

### Webex `webex`

使用 Webex Bot Access Token。白名单使用本人登录邮箱。连接通过 WebSocket 建立。

```json
{"token":"<Webex Bot Access Token>","allow_from":"owner@example.com"}
```

### MAX `max`

获取 MAX Bot Token，默认使用长轮询。allow_from 填 MAX 用户数字 ID。配置 webhook_listen 后会另启需要外部投递的 Webhook，应同时配置 webhook_secret。

```json
{"token":"<MAX Bot Token>","allow_from":"<本人 MAX 数字 ID>"}
```

## 依赖额外服务或已有基础设施

### Matrix `matrix`

需要可用的 homeserver 和机器人 access_token。user_id 对应机器人，allow_from 对应本人。示例关闭自动入群和自动验证设备，请先手动让机器人加入目标房间并完成所需设备验证。

```json
{"homeserver":"https://matrix.example.org","access_token":"<机器人访问令牌>","user_id":"@bot:example.org","allow_from":"@owner:example.org","auto_join":false,"auto_verify":false}
```

### Google Chat `googlechat`

需要 Google Cloud Pub/Sub 拉取订阅，授予服务账号订阅读取和 Chat 机器人发送权限。credentials_file 指向本机服务账号 JSON 文件。请单独保护该文件，A8 配置加密不覆盖外部文件。用户标识保留 users/ 前缀。

```json
{"subscription":"projects/PROJECT_ID/subscriptions/SUBSCRIPTION_ID","credentials_file":"C:/A8Secrets/chat.json","allow_from":"users/<本人数字 ID>"}
```

### QQ OneBot `qq`

需要获准使用的本机 OneBot 正向 WebSocket 服务。上游可省略 ws_url 和 token，建议显式使用回环地址及与服务端一致的访问令牌，白名单为本人 QQ 号。

```json
{"ws_url":"ws://127.0.0.1:3001","token":"<本机 OneBot 访问令牌>","allow_from":"<本人 QQ 号>"}
```

### 自建 IM 网关 `cloud_web`

需要兼容 CWIP 的网关。websocket 模式接受 ws_url 或 base_url，long_poll 模式需要 base_url。gateway 模式另需可供网关投递的回调服务。详见 docs/cloud-web.zh-CN.md。白名单填网关事件中的本人 UserID。

```json
{"transport":"websocket","base_url":"https://gateway.example.org","token":"<网关共享令牌>","allow_from":"<本人网关用户 ID>"}
```

## 需要平台能访问回调地址

以下方式需要另外提供平台可访问的安全 HTTPS 回调入口。端口与路径指消息回调服务，切勿公开 A8 的本机管理端。若仅有电脑与手机，请优先使用文首的出站连接方案。

### LINE `line`

在 LINE Developers 启用 Messaging API 和 Webhook，填写 Channel Secret 和 Channel Access Token。将 HTTPS 回调转发到指定的本机端口及路径，白名单填 LINE User ID。

```json
{"channel_secret":"<Channel Secret>","channel_token":"<Channel Access Token>","port":"8080","callback_path":"/callback","allow_from":"<本人 LINE 用户 ID>"}
```

### 企业微信自建应用 `wecom`

自建应用默认使用回调方式。企业 ID、应用 Secret、应用 Agent ID、回调 Token 和 43 字符 EncodingAESKey 均需与企业后台一致。只有使用企业微信自建应用时才选择此段。

```json
{"corp_id":"<企业 ID>","corp_secret":"<应用 Secret>","agent_id":"<应用 Agent ID>","callback_token":"<回调 Token>","callback_aes_key":"<43 字符 EncodingAESKey>","port":"8081","callback_path":"/wecom/callback","allow_from":"<本人企业 UserID>"}
```

## 核对插件是否编入

```sh
go test -tags "goolm a8_fulltest" ./cmd/cc-connect -run 'TestA8FullRegistry|TestA8PlatformExamples' -v
```

测试枚举 21 个平台和 15 个助手注册名，并检查本文 JSON 可以解析、示例包含明确白名单。此项不登录各平台，也不验证真实通信。助手包括 acp、antigravity、claudecode、codex、copilot、cursor、devin、gemini、iflow、kimi、opencode、pi、qoder、reasonix、tmux。各助手仍受可执行程序、平台和登录授权条件限制，例如 tmux 需要相应系统环境。

