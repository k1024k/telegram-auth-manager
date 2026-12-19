# Help Tool Service 接口文档（help_tool_service.go）

本文档依据 `core-server/help_tool_service/help_tool_service.go` 整理，逐接口列出请求参数与响应字段。该服务是独立子包（无需 build tag），默认监听 `127.0.0.1:8081`；启动时读取工作目录下的 `service_config.json`，可通过 `help_tool_port` 覆盖端口，缺少时使用默认端口 8081。

```bash
# 进入子包运行 / 编译
cd core-server/help_tool_service
go run .
go build -o help_tool_service.exe .

# 或在仓库根目录
go build -o .bin/help_tool_service.exe ./core-server/help_tool_service
```

服务没有内置 HTTP 身份认证或 TLS。`session`、验证码、2FA 密码、authkey、tdata 及导出的 session 均属于敏感数据，不要将服务直接暴露到公网。

## 调用方式（直连 / 经 td-tools 转发）

- **直连**：`http://127.0.0.1:8081` + 本文档路径。
- **经 td-tools 后端（默认 `8000`）**：路径加前缀 `/api/help-tool`，其中一部分还被简化或改名，常见对应关系：

  | 文档路径（直连 8081） | td-tools 转发路径（8000） |
  | --- | --- |
  | `/api/desktop/qr/login/start`（`status` / `password` / `cancel` 同理） | `/api/help-tool/desktop/qr/start`（`status` / `password` / `cancel`） |
  | `/api/security/2fa/check`（`set` / `verify` / `status` / `reset` / `reset/cancel` / `recovery/*`） | `/api/help-tool/2fa/check`（去掉 `security` 段，其余同理） |
  | `/api/account/passkeys/init`（`register` / `get` / `delete`） | `/api/help-tool/passkeys/init`（`register` / `get` / `delete`） |
  | `/api/account/ttl/get`（`set`） | `/api/help-tool/ttl/get`（`set`） |
  | `/api/account/authorizations/get`（`reset` / `change-settings` / `accept-qr`） | `/api/help-tool/authorizations/get`（其余同理） |
  | `/api/auth/passkey/login/password` | `/api/help-tool/passkey/login/password` |

  - 另有 `POST /api/help-tool/passkey/login`：**不是直连接口的简单转发**，而是转发层用请求里的 passkey 私钥串起 `init → 签名 → finish` 的一键登录封装。
  - 转发层会对部分接口自动补 `tz_offset`；其余同名接口按 `/api/help-tool/<原路径去掉 /api>` 转发。
- **未在 `/api/help-tool` 下转发（必须直连 `8081`）**：
  - `POST /api/tdata/login`
  - `POST /api/tdata/generate`
  - `POST /api/auth/passkey/login/init` / `finish` / `cancel`（`init`/`finish` 被前面的 `/api/help-tool/passkey/login` 封装，单步调用需直连）
- 写脚本时以 `td-tools/server/main.py` 为准；本文档只描述直连 `8081` 的真实入参/返回。

## 接口一览

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/ping` | 健康检查 |
| GET | `/api/clients/online` | 查询所有客户端 |
| GET | `/api/phone/dc` | 按手机号推断 DC（纯本地映射，不联网） |
| GET | `/api/phone/type` | 号码类型（libphonenumber 解析） |
| GET | `/api/client/close` | 关闭客户端 |
| POST | `/api/client/logout` | 登出（auth.logOut，注销授权） |
| POST | `/api/client/proxy` | 中途切换网络出口（代理/直连） |
| POST | `/api/user/self` | 查询当前登录用户 |
| POST | `/api/user/by-phone` | 按手机号查询用户 |
| POST | `/api/contacts` | 获取联系人列表 |
| POST | `/api/contacts/all` | 获取全部联系人（忽略 hash，等价于 /api/contacts 传 0） |
| POST | `/api/groups` | 获取全部群组（普通群 + 超级群） |
| POST | `/api/groups/members` | 读取指定群组成员（普通群 / 超级群，支持过滤与分页） |
| POST | `/api/channels` | 获取全部频道（广播频道） |
| POST | `/api/spambot/send` | 给 @SpamBot 发消息 |
| POST | `/api/spambot/messages` | 读取 @SpamBot 的消息（含消息上的按钮） |
| POST | `/api/spambot/callback` | 点击 bot 消息上的 inline 回调按钮 |
| POST | `/api/client/export/min` | 导出最简 JSON（dc/authkey/appid/apphash/phone） |
| POST | `/api/client/export/tdata` | 从 desktop client 生成 tdata 文件夹 |
| POST | `/api/ios/authkey/login` | iOS authkey 登录 |
| POST | `/api/android/authkey/login` | Android authkey 登录 |
| POST | `/api/desktop/qr/login/start` | 启动桌面二维码登录 |
| POST | `/api/desktop/qr/login/status` | 查询二维码登录状态 |
| POST | `/api/desktop/qr/login/password` | 提交二维码登录 2FA 密码 |
| POST | `/api/desktop/qr/login/cancel` | 取消二维码登录 |
| POST | `/api/tdata/login` | tdata 登录 |
| POST | `/api/tdata/accounts` | 读取 tdata 账号数量/列表 |
| POST | `/api/tdata/authkey/login` | 用 authkey 登录（桌面 AppID/AppHash） |
| POST | `/api/min/authkey/login` | 从最简 JSON（dc/authkey/appid/apphash/phone）登录 |
| POST | `/api/telethon/login` | Telethon session 登录 |
| POST | `/api/platform/resolve` | 按 appId/appHash 反查平台 |
| POST | `/api/telethon/export` | 导出 Telethon session（authkey） |
| POST | `/api/telethon/export/client` | 导出 Telethon session（基于客户端） |
| POST | `/api/telethon/export/client/json` | 导出模块 JSON（基于客户端） |
| POST | `/api/security/2fa/set` | 设置两步验证 |
| POST | `/api/security/2fa/check` | 校验两步验证 |
| POST | `/api/security/2fa/verify` | 校验两步验证密码是否正确（不产生新授权） |
| POST | `/api/security/2fa/status` | 查询账号是否开启两步验证（不需要密码） |
| POST | `/api/security/2fa/reset` | 重置两步验证（7 天冷静期） |
| POST | `/api/security/2fa/reset/cancel` | 取消等待中的重置 |
| POST | `/api/security/2fa/recovery/request` | 忘记密码：发送找回验证码到邮箱 |
| POST | `/api/security/2fa/recovery/check` | 校验找回验证码（不消费） |
| POST | `/api/security/2fa/recovery/complete` | 用验证码重置/清除 2FA |
| POST | `/api/security/2fa/recovery/email` | 读取绑定的找回邮箱（需密码） |
| POST | `/api/security/2fa/recovery/confirm` | 确认新绑定的找回邮箱 |
| POST | `/api/account/ttl/get` | 获取账号 TTL |
| POST | `/api/account/ttl/set` | 设置账号 TTL |
| POST | `/api/account/authorizations/get` | 获取授权列表 |
| POST | `/api/account/authorizations/reset` | 注销授权 |
| POST | `/api/account/authorizations/change-settings` | 修改授权设置 |
| POST | `/api/account/authorizations/accept-qr` | 接受 QR 登录 |
| POST | `/api/account/passkeys/init` | 初始化 Passkey 注册 |
| POST | `/api/account/passkeys/register` | 注册 Passkey |
| POST | `/api/account/passkeys/get` | 获取 Passkey 列表 |
| POST | `/api/account/passkeys/delete` | 删除 Passkey |
| POST | `/api/auth/passkey/login/init` | 初始化 Passkey 登录 |
| POST | `/api/auth/passkey/login/finish` | 完成 Passkey 登录 |
| POST | `/api/auth/passkey/login/password` | Passkey 登录时校验 2FA 密码 |
| POST | `/api/auth/passkey/login/cancel` | 取消 Passkey 登录 |
| POST | `/api/tdata/generate` | 生成 tdata（别名 `/authkey/export-tdata`） |
| POST | `/api/tdata/merge` | 合并多个 authkey 到一个 tdata（返回 zip） |

## 通用约定

- POST 请求使用 JSON，`Content-Type: application/json`；GET 参数放在查询字符串中。
- 业务错误的 HTTP 状态码通常仍为 `200`，由 JSON 的 `status`、`code`、`message` 表示，必须同时检查 `status`。
- 常见业务 `code`：`400` 参数错误、`401` 授权失败、`404` session 不存在、`409` 状态冲突、`500` 内部错误、`502` Telegram 请求失败、`504` 超时。
- Telegram RPC 错误附带 `rpc_code`、`rpc_type`、`rpc_message`、`message`；`FLOOD_WAIT` 额外返回 `retry_after_seconds`；重试上限错误返回 `type: "retry_limit_reached"`、`retries` 和 `message`。

- **RPC 错误统一映射顺序**（`writeHelpToolTelegramRPCError`）：
  1. context 超时/取消 → `504 type:"timeout"` / `408 type:"canceled"`（不带 `session` 字段）
  2. 账号状态类 → `403` + `blocked: true` + `rpc_type`：
     - `account_banned`：`USER_DEACTIVATED_BAN`
     - `account_deleted`：`USER_DEACTIVATED`
     - `account_frozen`：`FROZEN_METHOD_INVALID` / `FROZEN_ACCOUNT`
     - `phone_banned`：`PHONE_NUMBER_BANNED`
  3. 会话失效（`telegram.IsAuthLost` / `auth.IsUnauthorized`）→ `401 type:"authorization_lost"`
  4. 重试上限 → `502 type:"retry_limit_reached"` + `retries`；`tgerr.Error` → `rpc_code` 为原始码，`code` 仅在 `400–499` 时沿用、其余统一 `502`，带 `rpc_type` / `rpc_message` / `message`（空时用 `rpc_type` 兜底），`FLOOD_WAIT` 带 `retry_after_seconds`
  5. **无法识别的其它 RPC / 普通错误**：各接口兜底返回 `code: 502` + 该接口固定文案；登录入口 `writeHelpToolAuthKeyLoginError` 例外——只要能解出 `tgerr` 且 `rpc_type` 非空，会先返回 `401 authkey is not authorized (<RPC_TYPE>)`
- 上下文错误统一处理：`context deadline exceeded` 返回 `status: "error"`、`code: 504`、`type: "timeout"`、`message` 为 `telegram request timeout`；`context canceled` 返回 `status: "error"`、`code: 408`、`type: "canceled"`、`message` 为 `telegram request canceled`。
- 多数接口响应带 `Cache-Control: no-store`。
- 设备相关接口（authkey / tdata / telethon / passkey / QR 登录）可选传 `tz_offset`（秒，默认 `28800`），用于 `initConnection` 的时区参数。
- 登录成功类响应可能带 `futureAuthToken`（Base64 的 `future_auth_token`）：这是 Telegram 下发的后续登录凭证，**只有服务端愿意给的时候才出现**，调用方必须当可选字段处理。它等同一次免验证码登录凭证，不要落日志、不要回显到界面。
- 服务内的 `session` 标识保存在进程内，重启后需重新创建。

### FLOOD_WAIT 与重试

- **服务端不会自动等待或重试**：Telegram 返回 `FLOOD_WAIT_<秒>` / `FLOOD_PREMIUM_WAIT_<秒>` 时，接口立即把错误返回给调用方，不会在后台 sleep 后自动重发。
- 典型响应（HTTP 仍为 200）：

```json
{"status":"error","code":420,"rpc_code":420,"rpc_type":"FLOOD_WAIT_30",
 "rpc_message":"FLOOD_WAIT_30","message":"FLOOD_WAIT_30","retry_after_seconds":30}
```

  - `code`：原始 RPC 码在 `400–499` 时沿用（FLOOD 通常为 `420`），其余才映射为 `502`；
  - `rpc_type` / `rpc_message`：Telegram 原始类型，如 `FLOOD_WAIT_30`、`FLOOD_PREMIUM_WAIT_30`；
  - `retry_after_seconds`：`AsFloodWait` 解析出的等待秒数向下取整，可能为 `0`（`code:429` 的接口限流同样带该字段）。
- **调用方责任**：等待 `retry_after_seconds`（建议多留 1–2 秒余量）后再重试同一请求；等待期内不要并发重发同一账号的同类请求，也不要换 `session` 绕过（限流按账号/auth key 生效，强刷可能升级为 `PEER_FLOOD`）。`FLOOD_PREMIUM_WAIT` 同理。
- 不要把 `retry_limit_reached` 当成限流：`{"status":"error","code":502,"type":"retry_limit_reached","retries":<n>}` 表示 RPC 发出后未在 `RetryInterval`（默认 5 秒）内收到 MTProto ACK，达到客户端 `MaxRetries`（本服务配置为 `1`）的发送重试上限，属于传输层问题，可稍后重试（非幂等请求请先确认是否已生效）。
- 例外：`POST /api/client/logout` 即使底层遇到 `FLOOD_WAIT`/网络错误，本地会话也会被摘除并关闭，需要重新登录。

## 通用响应模板

**成功**

```json
{
  "status": "success",
  "code": 200
}
```

**失败**

```json
{
  "status": "error",
  "code": 400,
  "message": "错误说明"
}
```

Telegram RPC 错误会额外带 `rpc_code`、`rpc_type`、`rpc_message`；`FLOOD_WAIT`/`FLOOD_PREMIUM_WAIT` 还会带 `retry_after_seconds`。上下文错误为 `code: 504`/`type: "timeout"` 或 `code: 408`/`type: "canceled"`。

| code | 含义 |
| --- | --- |
| 400 | 参数错误 |
| 401 | 授权失败 / 密码错误 |
| 404 | session 不存在 |
| 408 | 上下文取消 |
| 409 | 状态冲突 |
| 500 | 内部错误 |
| 502 | Telegram 请求失败 |
| 504 | 超时 |

## 快速开始（authkey 登录 → 导出）

```bash
BASE=http://127.0.0.1:8081

# 1. authkey 登录（平台可选 ios / android / desktop，字段见对应小节）
curl -s -X POST "$BASE/api/ios/authkey/login" -H 'Content-Type: application/json' -d '{
  "session": "ios-demo",
  "authkey": "<512 个十六进制字符>",
  "dc": 2,
  "layer": 206,
  "deviceModel": "iPhone 15 Pro",
  "systemVersion": "17.4.1",
  "appVersion": "12.0",
  "systemLangCode": "en-US",
  "langCode": "en"
}'

# 2. 查看在线客户端
curl -s "$BASE/api/clients/online"

# 3. 导出最简 JSON（dc/authkey/appid/apphash/phone）
curl -s -X POST "$BASE/api/client/export/min" -H 'Content-Type: application/json' -d '{"session":"ios-demo"}'

# 4. 导出 Telethon session + JSON
curl -s -X POST "$BASE/api/telethon/export/client/json" -H 'Content-Type: application/json' -d '{"session":"ios-demo"}'
```

---

## 1. 健康检查

### `GET /ping`

存活检查，无参数。

**响应**

```json
{"status":"ok"}
```

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | 固定为 `ok` |

> 探活以 **HTTP 200 + `{"status":"ok"}`** 为准；旧交接文档里“8081 探活应返回 404”的说法已过时。

---

## 2. 客户端查询与关闭

### `GET /api/clients/online`

列出当前进程内已授权的客户端。

**请求参数**：无。

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| count | Int | 客户端数量 |
| clients | Array | 客户端列表 |

`clients` 元素结构：

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| session | String | 客户端标识 |
| platform | String | `ios` / `android` / `desktop` |
| login_type | String | `authkey` / `qr` / `tdata` |
| phone | String | 手机号（可能为空） |
| sessionPath | String | 持久化路径（可能为空） |

### `GET /api/client/close`

关闭并移除一个客户端（桌面 QR 会话或已授权客户端）。

**请求参数（Query）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |

**响应字段（成功）**

关闭已授权客户端时：

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| phone | String | 手机号（可能为空） |
| message | String | 结果说明 |

关闭桌面 QR 登录会话时（不返回 `phone`）：

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 登录会话标识 |
| state | String | 固定为 `closed` |
| message | String | 结果说明 |

错误：`400` 缺参数、`404` 不存在、`409` 登录中/正在关闭、`502` 关闭失败。

### `POST /api/client/proxy`

中途切换某个会话的网络出口。代理或本地网络中断时不丢失会话，不需要重新登录。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |
| proxy | 是 | String | 新的代理 URL（`socks5://` / `http://` 等）；**传空字符串表示切回直连** |

**响应字段**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| previous | String | 切换前的出口（空 = 直连） |
| proxy | String | 切换后的出口 |
| applied | Boolean | 配置是否已生效 |
| state | String | 连接状态：`ready` / `connecting` / `reconnecting` / `unavailable` |
| available | Boolean | 会话当前是否可用（`false` 表示重连已放弃，需要重建会话） |
| pingOk | Boolean | 切换后立即 ping 是否成功 |
| pingError | String | `pingOk=false` 时的错误原因 |

**语义**

- 拨号时才读取当前出口，所以切换后**新建连接立即走新代理**；已经断开的连接由客户端后台重连，重连时同样会走新出口
- `pingOk=false` 不代表切换失败 —— 旧连接已断，ping 必然失败；客户端会在重连时用新出口
- 切换是原地更新，auth key 与会话状态都不受影响，不会多出一台「已登录设备」
- 会话创建时若没有可用网络对象（旧版本创建的会话），返回 `409 session has no switchable network`

**示例**

```json
// 代理挂掉，切到备用代理
{"session":"android-xxx","proxy":"socks5://127.0.0.1:10808"}
// 恢复直连
{"session":"android-xxx","proxy":""}
```

**连接状态与重连上限**

客户端断线后会持续重连（指数退避，最长 5 秒一次），但**总时长上限为 1 分钟**；
超过后会放弃重连并进入 `unavailable` 状态：

- `/clients/online` 每个会话返回 `state` 与 `available`
- `unavailable` 时客户端不再自动恢复，需要重新创建会话（`sessionPath` 落盘的会话可用同一路径重建，auth key 仍在）
- 调 `/client/proxy` 换出口会**重置这个窗口**（状态回到 `connecting`），相当于给一次新的重连机会

### `POST /api/client/logout`

登出当前会话（`auth.logOut`），**auth key 在 Telegram 侧失效**，该设备会从账号的「已登录设备」
列表里消失。与 `/client/close` 的区别：close 只断开本地客户端，服务端授权仍然有效。

登出后客户端会从内存摘除并关闭，`session` 随之作废。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| phone | String | 手机号（可能为空） |
| loggedOut | Boolean | Telegram 是否确认已登出 |
| futureAuthToken | String | 可选，Base64；`auth.loggedOut` 下发时才有，用于后续登录 |

**示例**

```json
{
  "status": "success",
  "code": 200,
  "session": "abc123",
  "phone": "+12106286157",
  "loggedOut": true
}
```

注意：即使登出请求本身失败（网络错误、`FLOOD_WAIT` 等），本地客户端也会被摘除关闭，
调用方需要重新登录才能继续使用该账号。

错误：`400` 缺参数、`404` session 不存在、`409` 登录中/正在关闭、`502`、`504`。

### `GET /api/phone/type`

基于 `github.com/nyaruka/phonenumbers`（libphonenumber 的 Go 移植）解析号码，返回类型与归属信息。

**请求参数（query string）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| phone | 是 | String | E.164 号码，如 `+8613800138000` |

**响应字段**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| valid | Boolean | 号码是否有效（`IsValidNumber`） |
| possible | Boolean | 长度/前缀是否可能（`IsPossibleNumber`，比 valid 宽松） |
| type | String | 号码类型，见下表 |
| countryCode | Int | 国家码，如 `86` |
| region | String | 归属地区码，如 `CN` |
| e164 / national / international | String | 三种格式化结果 |

**type 取值**

`FIXED_LINE` / `MOBILE` / `FIXED_LINE_OR_MOBILE` / `TOLL_FREE` / `PREMIUM_RATE` /
`SHARED_COST` / `VOIP` / `PERSONAL_NUMBER` / `PAGER` / `UAN` / `VOICEMAIL` / `UNKNOWN`

`FIXED_LINE_OR_MOBILE` 出现在**无法从号段区分固话与手机**的地区（美国、中国等），
这时不能据此判断"是不是实体卡"。

**示例**

```bash
curl "http://127.0.0.1:8081/api/phone/type?phone=%2B447895875754"
```

```json
{"status":"success","code":200,"phone":"+447895875754",
 "valid":true,"possible":true,"type":"MOBILE",
 "countryCode":44,"region":"GB",
 "e164":"+447895875754","national":"07895 875754",
 "international":"+44 7895 875754"}
```

号码无法解析（长度不对、没有 `+` 且无默认区域）返回 `400`，`message` 里是库的原始错误。

### `GET /api/phone/dc`

按手机号的国家码推断该号码归属的 Telegram DC。**纯本地映射表，不联网、不建客户端**，
可用于登录前决定 `dc` 参数（authkey 登录、导出 tdata 等都需要它）。

**请求参数（Query）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| phone | 是 | String | 手机号，带不带 `+` 都可以 |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| phone | String | 入参手机号 |
| dc | Int | 推断出的 DC（1/2/4/5） |

**示例**

```json
{"status":"success","code":200,"phone":"+12106286157","dc":1}
```

推断不出时返回 HTTP `200` + `{status:"error", code:400, phone, message:"unable to determine DC for phone"}`；
缺 `phone` 时同样 `400`，message 为 `phone is required`。

与 register_service 的 `GET /api/phone/dc` 行为一致（同一份国家码映射表）。

### `POST /api/spambot/send`

给 [@SpamBot](https://t.me/spambot) 发消息，用来触发它返回账号的限制状态。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |
| message | 否 | String | 要发送的文本；**不传或空字符串默认发送 `/start`** |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status / code | String / Int | `success` / `200` |
| botId / botUsername | Int64 / String | @SpamBot 的 ID 与用户名 |
| text | String | 实际发送的内容 |
| sent | Boolean | 是否发送成功（`false` 只会在 RPC 报错时出现，此时返回错误） |
| messageId | Int | 发出的消息 ID（从 updates 里取，取不到则无该字段） |

**说明**

- @SpamBot 需要先存在对话才能读历史，但**直接发消息即可创建对话**
- 发完不会等待回复，建议 1~3 秒后再调 `/api/spambot/messages`
- 该账号被限制时，向 bot 发消息本身也可能返回 `FLOOD_WAIT`，走通用错误映射

### `POST /api/spambot/messages`

读取与 @SpamBot 的最近消息，并给出状态推断。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |
| limit | 否 | Int | 条数，默认 `20`，上限 `100` |
| offsetId | 否 | Int | 从该消息 ID 往前翻页，首次传 `0` |

**响应字段**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| count | Int | 返回的消息条数 |
| latestText | String | 最新一条 **bot 发出**的消息文本 |
| spamStatus | String | 依据 `latestText` 的启发式推断：`free` / `limited` / `unknown` |
| messages | Array | 消息列表，见下（按新到旧） |
| messages[].buttons | Array | 该消息上的按钮，见下；没有键盘时字段不存在 |
| messages[].urls | Array<String> | 该消息里的链接（正文正则 + 实体，含 `MessageEntityTextURL` 隐藏链接）；没有则字段不存在 |

`messages[]` 每项：`id` / `date`（Unix 秒）/ `out`（是否自己发出）/ `text` / `buttons`（可选）。

`urls[]` 说明：@SpamBot 的人机验证链接就是这样下发的 ——
消息正文只有 "Please verify you are a human."，真正的链接藏在
`MessageEntityTextURL` 实体里，形如
`https://telegram.org/captcha?scope=sbot_frozen&actor=<16 位 hex>`。
`scope` 为 `sbot_spam` / `sbot_frozen`，`actor` 是账号维度的标识。

`buttons[]` 每项：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| row / col | Int | 在第几行第几列 |
| text | String | 按钮文字 |
| kind | String | `text` = 回复键盘（点一下等于把 `text` 发出去）；`callback` = inline 回调；`url` = 链接 |
| data | String | 仅 `callback`：回调数据（base64） |
| dataText | String | 仅 `callback`/`text`：回调数据或按钮文字的纯文本形式 |
| url | String | 仅 `url` |
| requiresPassword | Bool | 仅 `callback`：需要 2FA 才能点 |

> **只有最新一条 bot 消息上的按钮有效**。回复键盘（`kind=text`）是**会话级**的：
> 后续消息把键盘顶掉之后，再发旧按钮的文字，bot 只会回
> "Please use buttons to communicate with me."。前端要按「最新一条 incoming 消息」判断。

### `POST /api/spambot/callback`

点击 bot 消息上的 inline 回调按钮（`kind=callback` 的那些），走 `messages.getBotCallbackAnswer`。

**请求参数**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |
| msgId | 是 | Int | 按钮所在消息的 `id` |
| data | 否 | String | `/spambot/messages` 返回的 base64 数据 |
| dataText | 否 | String | `data` 的纯文本快捷方式（与 `data` 二选一） |

**响应字段**

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| status / code | String / Int | `success` / `200` |
| msgId | Int | 回显请求里的消息 ID |
| answer | String | bot 返回的提示文本（toast） |
| alert | Bool | `true` 表示客户端应弹窗而不是 toast |
| url | String | 需要打开的链接（若有） |


**spamStatus 的判定依据**

| 值 | 命中文本特征 |
| --- | --- |
| `free` | `no limits are currently applied`、`your account is now free`、`you're free as a bird` |
| `limited` | `your account is now limited`、`your account was limited`、`your account was reported`、`i'm very sorry that you` |
| `unknown` | 其它 |

**这是启发式**：Telegram 的措辞会变，`unknown` 时应以 `latestText` 原文为准，不要当成「正常」。

### `POST /api/groups`

获取账号加入的全部群组：普通群（`tg.Chat`）和超级群（`tg.Channel` 且 `megagroup=true`），通过分页调用 `messages.getDialogs` 汇总（最多 500 页 × 100 条）。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status / code | String / Int | `success` / `200` |
| session | String | 客户端标识 |
| count | Int | 群组数量（普通群 + 超级群） |
| groups | Array | 群组数组，见下 |

`groups[]` 每项：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| id | Int64 | 群组 ID |
| type | String | `group`（普通群）/ `supergroup`（超级群） |
| title | String | 群名称 |
| username | String | 公开用户名（普通群为空） |
| creator | Boolean | 当前账号是否为创建者 |
| left | Boolean | 是否已退出 |
| deactivated | Boolean | 是否已停用/升级（仅普通群可能为 true） |
| verified / scam / fake / gigagroup | Boolean | 频道属性（普通群恒为 false） |
| participantsCount | Int | 成员数 |
| date | Int | Unix 时间戳 |

> 统计范围只包含**会话列表**中的群组（不含已归档文件夹过滤，`getDialogs` 默认返回全部会话）；若账号从未打开过的会话不在列表则无法获取。td-tools 转发路径：`POST /api/help-tool/groups`。

### `POST /api/groups/members`

读取指定群组的成员列表。普通群（`group`）走 `messages.getFullChat`，超级群（`supergroup`）走 `channels.getParticipants`。`groupId` 直接使用 `/api/groups` 返回的 `groups[].id`，服务端会在会话列表中定位群组并自动解析超级群所需的 `accessHash`。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |
| groupId | 是 | Int64 | 群组 ID（`/api/groups` 的 `groups[].id`） |
| filter | 否 | String | 成员过滤，默认 `recent`，取值见下表 |
| query | 否 | String | `filter=search` 时必填；`banned`/`kicked`/`contacts` 可选关键字；普通群用于本地匹配姓名/用户名 |
| offset | 否 | Int | 偏移，默认 `0`；超级群传给 Telegram，普通群本地切片 |
| limit | 否 | Int | 每页数量，默认 `200`，最大 `200` |

**filter 取值**

| 值 | 说明 | 普通群 | 超级群 |
| --- | --- | --- | --- |
| `recent`（默认） | 最近成员 / 全部成员 | ✅ | ✅ |
| `admins` | 创建者 + 管理员 | ✅（本地过滤） | ✅ |
| `search` | 按名字/用户名搜索（`query` 必填） | ✅（本地匹配 firstName/lastName/username） | ✅ `ChannelParticipantsSearch` |
| `bots` | 机器人 | ❌ 返回 400 | ✅ |
| `contacts` | 联系人中的成员 | ❌ 返回 400 | ✅ |
| `banned` | 被限制成员 | ❌ 返回 400 | ✅ |
| `kicked` | 被踢出成员 | ❌ 返回 400 | ✅ |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status / code | String / Int | `success` / `200` |
| session | String | 客户端标识 |
| groupId | Int64 | 群组 ID |
| type | String | `group`（普通群）/ `supergroup`（超级群） |
| filter | String | 实际生效的过滤器 |
| offset / limit | Int | 回显分页参数 |
| count | Int | 本次返回的成员数（`len(members)`） |
| total | Int | 匹配过滤器的成员总数（超级群来自 Telegram `count`，普通群为过滤后总数） |
| members | Array | 成员数组，见下 |

`members[]` 每项：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| userId | Int64 | 用户 ID |
| role | String | `owner`（创建者）/ `admin`（管理员）/ `member`（普通成员）/ `banned`（被限制）/ `left`（已退出） |
| firstName / lastName | String | 姓名（用户对象存在时返回） |
| username | String | 用户名（用户对象存在时返回） |
| phone | String | 手机号（用户对象存在时返回） |
| bot / deleted / verified | Boolean | 机器人 / 已注销 / 已认证（用户对象存在时返回） |
| inviterId | Int64 | 邀请/添加人 ID（部分成员类型才有） |
| joinedDate | Int | 加入时间（Unix 秒，部分成员类型才有） |
| rank | String | 成员标签/头衔（若有） |
| left | Boolean | `banned`/`left` 成员是否已离开 |
| promotedBy | Int64 | 超级群管理员提权人 ID（仅 `admin`） |
| canEdit / self | Boolean | 是否可编辑管理员 / 是否当前账号（仅 `admin`） |
| kickedBy | Int64 | 被踢出/限制的操作人（仅 `banned`） |
| viaRequest | Boolean | 是否通过申请加入（`ChannelParticipantSelf` 且满足条件时） |

**请求示例**

```json
{"session": "web-abc123", "groupId": 1234567890, "filter": "search", "query": "alice", "offset": 0, "limit": 100}
```

**错误**

- `400` 缺 `session`/`groupId`、`filter` 不支持、`filter=search` 未传 `query`、目标 ID 对应的是广播频道而非群组、普通群使用了仅超级群支持的 `filter`。
- `403` 账号状态异常；或普通群成员列表不可见（`ChatParticipantsForbidden`，如当前账号已不在群内）。
- `404` session 不存在，或该群组不在账号会话列表中（`group not found in dialogs`）。
- `409` 登录中/正在关闭；`502` Telegram 请求失败或响应类型异常；`504` 超时；FLOOD 等 RPC 错误按通用约定返回。

td-tools 转发路径：`POST /api/help-tool/groups/members`。

### `POST /api/channels`

获取账号加入的全部**广播频道**（`tg.Channel` 且 `broadcast=true`、非超级群），与 `/api/groups` 共用一次分页拉取逻辑。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status / code | String / Int | `success` / `200` |
| session | String | 客户端标识 |
| count | Int | 频道数量 |
| channels | Array | 频道数组，见下 |

`channels[]` 每项：`id` / `type`（固定 `channel`）/ `title` / `username` / `creator` / `left` / `verified` / `scam` / `fake` / `gigagroup` / `participantsCount` / `date`，含义同 `/api/groups`。

错误：`400` 缺参/JSON 非法、`403` 账号封禁/冻结、`404` session 不存在、`409` 登录中/正在关闭、`502` Telegram 请求失败、`504` 超时。td-tools 转发路径：`POST /api/help-tool/channels`。

### `POST /api/contacts/all`

全量获取当前账号的联系人（`contacts.getContacts(0)`），**不需要传 `hash`**，等价于调用 `/api/contacts` 并把 `hash` 设为 `0`，响应结构完全相同。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |

**响应字段**

与 `POST /api/contacts` 一致：`status / code / session / notModified / count / contacts[]`（每项含 `userId`、`mutual`、`firstName`、`lastName`、`username`、`phone`、`bot`、`deleted`、`verified`）。

> 与 `/api/contacts` 的区别：`/api/contacts` 接受 `hash` 用于增量缓存（Telegram 认为未变化时返回 `notModified:true` + 空数组）；本接口强制传 `hash=0`，始终返回完整列表。td-tools 转发路径：`POST /api/help-tool/contacts/all`。

### `POST /api/contacts`

获取账号的联系人列表（`contacts.getContacts`）。`hash` 传 `0` 表示全量拉取。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |
| hash | 否 | Int64 | 增量校验用的 hash，首次传 `0` |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| count | Int | 联系人数量 |
| notModified | Boolean | `true` 表示 Telegram 认为无变化（未返回列表） |
| contacts | Array | 联系人数组，见下 |

`contacts[]` 每项：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| userId | Int64 | 用户 ID |
| mutual | Boolean | 是否双向联系人 |
| firstName / lastName | String | 姓名 |
| username | String | 用户名 |
| phone | String | 手机号 |
| bot | Boolean | 是否机器人 |
| deleted | Boolean | 账号是否已注销 |
| verified | Boolean | 是否认证 |

**账号状态错误**

封号/冻结类错误统一返回 `403`，并带 `blocked: true`：

| type | 触发错误 | 含义 |
| --- | --- | --- |
| `account_banned` | `USER_DEACTIVATED_BAN` | 账号被封禁 |
| `account_deleted` | `USER_DEACTIVATED` | 账号被注销 / 停用（不是封禁） |
| `account_frozen` | `FROZEN_METHOD_INVALID` | 账号处于冻结状态，禁止调用该方法 |
| `phone_banned` | `PHONE_NUMBER_BANNED` | 号码被封禁 |

这套映射加在通用 RPC 错误处理里，**所有 help_tool 接口都会生效**，不只是 `/api/contacts`。
会话被吊销（`AUTH_KEY_UNREGISTERED` / `SESSION_REVOKED`）仍走原有的 `401 authorization_lost`。

### `POST /api/user/by-phone`

通过手机号查 Telegram 用户（`contacts.resolvePhone`）。号码不需要是好友，但必须是已注册的号。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |
| phone | 是 | String | 手机号，可带空格/横线/括号，服务端规整为 `+<digits>` |

**响应字段**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| found | Boolean | 是否找到用户 |
| phone | String | 规整后的号码 |
| userId | Int64 | 用户 ID |
| firstName / lastName | String | 姓名 |
| username | String | 用户名（可能为空） |
| phoneNumber | String | Telegram 返回的号码（可能为空） |
| bot / verified / premium / deleted | Boolean | 账号属性 |
| user | Object | 原始 `tg.User` |

**号码未注册时**返回 `200` + `found:false`（`message: phone is not registered on telegram`），不是错误。

**示例**

```json
{"session":"android-...","phone":"+86 138-0013-8000"}
```

```json
{"status":"success","code":200,"session":"android-...",
 "phone":"+8613800138000","found":true,
 "userId":123456789,"firstName":"A","lastName":"B",
 "username":"ab","bot":false,"verified":false,"premium":false,"deleted":false}
```

### `POST /api/user/self`

查询当前客户端登录的用户信息（对应 Telegram `client.Self`）。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| userId | Int | 用户 ID |
| phone | String | 手机号 |
| firstName / lastName / username | String | 用户信息 |
| user | Object | Telegram 返回的完整用户对象 |

错误：`400` 缺参数、`404` session 不存在/登录中、`401`/`502`/`504`。

### `POST /api/client/export/min`

根据已登录客户端导出最简 JSON，仅包含 `dc`、`authkey`、`appid`、`apphash`、`phone`。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |

**响应（成功）**

```json
{
  "dc": 2,
  "authkey": "<hex>",
  "appid": 8,
  "apphash": "7245de8e…",
  "phone": "+1…"
}
```

错误：`400` 缺参数/客户端无 session 存储、`404` session 不存在、`409` 登录中/正在关闭、`502` 读取持久化 session 失败。

### `POST /api/client/export/tdata`

从已登录的 **desktop** 客户端生成 Telegram Desktop tdata 文件夹（`tdesktop.CreateTData`），并返回 tdata 的 zip（Base64）。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识，`platform` 必须是 `desktop` |
| tdataPath | 否 | String | tdata 输出目录，默认 `tdata` |
| passcode | 否 | String | tdata 本地密码（可选） |
| format | 否 | String | `modern`（默认，TDesktop 7.3+ KD2）/ `legacy`（< 7.3） |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| dc | Int | 数据中心 |
| userId | Int | 用户 ID |
| tdataPath | String | tdata 目录的绝对路径 |
| format | String | 压缩包格式，固定为 `zip` |
| size | Int | 压缩包字节数 |
| zipBase64 | String | tdata 的 zip（Base64） |
| zipHex | String | tdata 的 zip（十六进制） |
| message | String | 结果说明 |

错误：`400` 缺参数/platform 非 desktop/无 session 存储、`404` session 不存在、`409` 登录中/正在关闭、`502` 读取 session 或 telegram 请求失败。

---

## 3. 登录

### `POST /api/ios/authkey/login`

使用已授权的永久 auth key 登录 iOS 客户端。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| authkey | 是 | String | 256 字节授权密钥，512 个十六进制字符 |
| dc | 是 | Int | 正整数，必须是受支持的生产 DC |
| layer | 是 | Int | 正整数，Telegram API layer |
| deviceToken | 否 | String | 32 字节 APNS token 的十六进制或标准 Base64；可为空 |
| appVersion | 是 | String | 非空，应用版本 |
| deviceModel | 是 | String | 非空，设备型号 |
| systemLangCode | 是 | String | 非空，系统语言代码 |
| systemVersion | 是 | String | 非空，系统版本 |
| langCode | 是 | String | 非空，语言代码 |
| session | 否 | String | 客户端标识；为空时自动生成 |
| phone | 否 | String | 手机号；为空时使用登录用户的手机号 |
| proxy | 否 | String | SOCKS5 代理 URL，如 `socks5://127.0.0.1:1080` |

`sessionPath` 字段当前被忽略（使用内存存储）。

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| dc | Int | 数据中心 |
| userId | Int | 用户 ID |
| phone | String | 手机号 |
| firstName / lastName / username | String | 用户信息 |
| authorized | Boolean | `true` |

错误：`400` 参数/代理无效、`401` authkey 未授权、`409` session 已存在或登录中、`502` 授权失败、`504` 超时。

### `POST /api/android/authkey/login`

使用 auth key 登录 Android 客户端。请求/响应同 iOS authkey 登录，但**不需要 `deviceToken`**（内部生成）。

**请求参数（JSON body）**：同 iOS authkey 登录，去掉 `deviceToken`。

**响应字段（成功）**：同 iOS authkey 登录。

### `POST /api/desktop/qr/login/start`

启动桌面二维码登录。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 登录会话标识 |
| sessionPath | 否 | String | 持久化文件绝对路径；为空时使用内存存储 |
| layer | 是 | Int | 正整数，Telegram API layer |
| appVersion | 是 | String | 非空，应用版本 |
| dc | 否 | Int | 目标 DC；非 0 时必须是受支持的生产 DC |
| proxy | 否 | String | SOCKS5 代理 URL |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `202`（HTTP 202 Accepted） |
| session | String | 登录会话标识 |
| state | String | 固定为 `starting` |

错误：`400` 参数无效或 `sessionPath` 非法（仅当提供时）、`409` 会话已存在/登录中、`sessionPath` 被占用（仅当提供时）。

### `POST /api/desktop/qr/login/status`

查询二维码登录状态。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 登录会话标识 |

**响应字段**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success`，失败时为 `error` |
| code | Int | `200`，失败时为错误码 |
| session | String | 登录会话标识 |
| state | String | `starting` / `awaiting_scan` / `awaiting_2fa` / `authorized` / `failed` / `stopped` / `closing` |
| authorized | Boolean | 是否已授权 |
| phone | String | 登录用户的手机号（授权成功后出现） |
| qrUrl | String | 二维码登录 URL（`awaiting_scan` 时出现） |
| expiresAt | Int | 二维码过期时间（Unix 秒，`awaiting_scan` 时出现） |
| futureAuthToken | String | 可选，Base64；`state=authorized` 且 Telegram 下发 token 时出现 |
| message | String | 失败原因（失败时出现） |
| rpc_type | String | Telegram RPC 错误类型（失败时可能出现） |

错误：`400` 缺参数、`404` 会话不存在、`409` 正在关闭。

### `POST /api/desktop/qr/login/password`

为 `awaiting_2fa` 状态的桌面登录提交两步验证密码。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 登录会话标识 |
| password | 是 | String | 两步验证密码 |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 登录会话标识 |
| state | String | 固定为 `authorized` |
| authorized | Boolean | `true` |
| phone | String | 登录用户的手机号 |

错误：`400` 缺参数、`404` 会话不存在、`409` 不在等待 2FA 状态、`502` 授权失败。

### `POST /api/desktop/qr/login/cancel`

取消桌面二维码登录。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 登录会话标识 |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 登录会话标识 |
| state | String | 固定为 `closed` |
| message | String | 结果说明 |

错误：`400` 缺参数、`404` 不存在、`409` 正在关闭。

### `POST /api/tdata/login`

从 Desktop tdata 目录加载并登录。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 否 | String | 客户端标识；为空时生成 `desktop-tdata-<hex>` |
| tdataPath | 否 | String | tdata 目录路径；为空时取 `path`，再为空则 `tdata` |
| path | 否 | String | `tdataPath` 的别名（兼容） |
| passcode | 否 | String | tdata 加密口令 |
| proxy | 否 | String | SOCKS5 代理 URL |
| appVersion | 否 | String | 应用版本；默认 `5.15.4` |
| layer | 否 | Int | Telegram API layer；默认 `206` |
| accountIdx | 否 | Int | 选择 tdata 中的账号索引；默认第一个 |
| sessionPath | 否 | String | 持久化文件绝对路径 |
| appId | 否 | Int | 覆盖 App ID（与 `appHash` 均提供时生效） |
| appHash | 否 | String | 覆盖 App Hash |

> **版本参数建议**：默认值（`appVersion=5.15.4` / `layer=206`）实测常返回 `Telegram authorization failed`，看起来像 authkey 失效；请**显式传 `appVersion: "7.4.4"`、`layer: 233`**（与 `config_tdata.json` 一致）。本接口未在 td-tools 转发，需直连 `8081`。

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| dc | Int | 数据中心 |
| userId | Int | 用户 ID |
| phone | String | 手机号 |
| firstName / lastName / username | String | 用户信息 |
| authorized | Boolean | `true` |

错误：`400` tdata 不存在/非目录/无账号/解析失败/DC 不支持、`409` 会话已存在/登录中、`401` tdata authkey 未被接受、`502`、`504`。

### `POST /api/tdata/accounts`

读取 tdata 目录并解析其中包含的账号数量与列表（不登录）。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| tdataPath | 否 | String | tdata 目录路径；为空时取 `path`，再为空则 `tdata` |
| path | 否 | String | `tdataPath` 的别名（兼容） |
| passcode | 否 | Array | tdata 加密口令数组，按顺序逐个尝试；为空时按无口令读取 |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| tdataPath | String | 实际读取的 tdata 目录 |
| count | Int | 账号数量 |
| accounts | Array | 账号列表 |

`accounts` 元素结构：

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| idx | Int | tdata 内部账号索引 |
| userId | Int | 用户 ID |
| dc | Int | 主数据中心 |
| authkey | String | 该账号的授权密钥（十六进制，256 字节） |

错误：`400` 目录不存在/非目录/读取失败/无账号；口令错误（`msg_key mismatch`）返回 `tdata passcode is incorrect or required`。

### `POST /api/tdata/authkey/login`

用 authkey 直接登录，但使用桌面（tdesktop）的 AppID/AppHash（`2040` / `b18441a1ff607e10a989891a5462e627`）和桌面设备信息。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| authkey | 是 | String | 256 字节授权密钥，512 个十六进制字符 |
| dc | 是 | Int | 正整数，必须是受支持的生产 DC |
| layer | 否 | Int | Telegram API layer；默认 `233`（= 当前 schema `tg.Layer`；旧默认 206 偏低） |
| session | 否 | String | 客户端标识；为空时自动生成 |
| phone | 否 | String | 手机号；为空时使用登录用户手机号 |
| appVersion | 否 | String | 应用版本；默认 `5.15.4` |
| proxy | 否 | String | SOCKS5 代理 URL |

> `layer` 省略时已默认 `233`；`appVersion` 默认仍为 `5.15.4`，实测容易登录失败，建议显式传 `appVersion: "7.4.4"`。

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| dc | Int | 数据中心 |
| userId | Int | 用户 ID |
| phone | String | 手机号 |
| firstName / lastName / username | String | 用户信息 |
| authorized | Boolean | `true` |

错误：`400` 参数/authkey/代理无效、`401` authkey 未授权、`409` session 已存在或登录中、`502` 授权失败、`504` 超时。

### `POST /api/min/authkey/login`

用「最简 JSON」（`/api/client/export/min` 的输出：`dc`、`authkey`、`appid`、`apphash`、`phone`）加设备信息直接登录。平台由 `appid` 决定（`8`=ios、`4`=android、`2040`=desktop）。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| dc | 是 | Int | 正整数，必须是受支持的生产 DC |
| authkey | 是 | String | 256 字节授权密钥，512 个十六进制字符 |
| appid | 是 | Int | `8` / `4` / `2040` |
| apphash | 是 | String | 对应 appid 的 AppHash |
| appVersion | 是 | String | 应用版本 |
| phone | 否 | String | 手机号；为空时使用登录用户手机号 |
| deviceModel | 否 | String | 设备型号 |
| systemVersion | 否 | String | 系统版本 |
| deviceToken | 否 | String | iOS APNS token（32 字节 hex/Base64） |
| systemLangCode | 否 | String | 系统语言，默认 `en-US` |
| langCode | 否 | String | 客户端语言，默认 `en` |
| session | 否 | String | 客户端标识；为空时自动生成 |
| layer | 否 | Int | Telegram API layer；默认 `206`（**偏低**，建议显式传 `233` 与当前 schema 对齐） |
| proxy | 否 | String | SOCKS5 代理 URL |

> 当前 schema 层为 `233`；传 206 时服务端可能按旧客户端返回或拒绝部分新字段。

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| dc | Int | 数据中心 |
| userId | Int | 用户 ID |
| phone | String | 手机号 |
| firstName / lastName / username | String | 用户信息 |
| authorized | Boolean | `true` |

错误：`400` 参数/authkey/appid 无效、`401` authkey 未授权、`409` session 已存在或登录中、`502` 授权失败、`504` 超时。

### `POST /api/platform/resolve`

根据 `appId` / `appHash` 反查所属平台，供导入 Telethon session、tdata 等场景在登录前确定 `platform`。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| appId | 否 | Int | App ID；与 `appHash` 至少提供一个 |
| appHash | 否 | String | App Hash；与 `appId` 至少提供一个 |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| platform | String | `ios` / `android` / `desktop` |

**示例**

```json
{"status":"success","code":200,"platform":"ios"}
```

只传其中一项时按已提供项匹配；两项都传但互相矛盾，或都为空，返回
`{status:"error", code:400, message:"unknown appId/appHash"}`。

内置凭据：iOS `8` / `7245de8e747a0d6fbe11f7cc14fcc0bb`、Android `4` / `014b35b6184100b085b0d0572f9b5103`、
Desktop `2040` / `b18441a1ff607e10a989891a5462e627`。

### `POST /api/telethon/login`

用现有的 Telethon session 登录。传入 Telethon SQLite `.session` 文件内容的 Base64（`sessionBase64`）或 Telethon `StringSession` 字符串（`sessionString`）。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| platform | 是 | String | `ios` / `android` / `desktop`，决定 AppID/AppHash 与设备信息 |
| appVersion | 是 | String | 应用版本 |
| layer | 是 | Int | 正整数，Telegram API layer |
| sessionBase64 | 否 | String | Telethon SQLite `.session` 文件内容的 Base64；与 `sessionString` 二选一 |
| sessionString | 否 | String | Telethon StringSession；与 `sessionBase64` 二选一 |
| session | 否 | String | 客户端标识；为空时自动生成 |
| proxy | 否 | String | SOCKS5 代理 URL |
| phone | 否 | String | 手机号；为空时使用登录用户手机号 |
| appId | 否 | Int | 覆盖 App ID（与 `appHash` 均提供时生效） |
| appHash | 否 | String | 覆盖 App Hash |
| device / deviceModel | 否 | String | 覆盖设备型号；`device` 仅在 `deviceModel` 为空时兜底。不传用平台默认（iOS `iPhone XR`、Android `Android`、桌面取 tdesktop 模板） |
| systemVersion | 否 | String | 覆盖系统版本；不传用平台默认（iOS `15.3.1`、Android `Android 14`） |
| systemLangCode | 否 | String | 覆盖系统语言代码，默认 `en-US` |
| langCode | 否 | String | 覆盖客户端语言代码，默认 `en` |

> **设备字段生效范围**：`device` / `deviceModel` / `systemVersion` / `systemLangCode` / `langCode` 会被接受且不报错，但 Telethon session 自带原始设备身份，真正确定生效的只有 `appId` / `appHash`；其余字段可能被上游忽略，不要依赖它们改变已登录设备画像。

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| dc | Int | 数据中心 |
| platform | String | `ios` / `android` / `desktop` |
| userId | Int | 用户 ID |
| phone | String | 手机号 |
| firstName / lastName / username | String | 用户信息 |
| authorized | Boolean | `true` |

错误：`400` 参数/sessionBase64/sessionString/代理无效、`401` session 未被 Telegram 接受、`409` 重复登录（同一 `session` 已存在/登录中/正在关闭，或该 Telethon authkey 已在另一个 `session` 登录）、`502` 授权失败、`504` 超时。

---

## 4. 两步验证

### `POST /api/security/2fa/set`

设置/修改两步验证密码。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |
| newPassword | 是 | String | 新密码 |
| oldPassword | 否 | String | 旧密码（账号已有两步验证时必填） |
| hint | 否 | String | 密码提示 |
| email | 否 | String | 找回邮箱。不传=保持原邮箱不动；传 `""`=清除找回邮箱；传邮箱=绑定新邮箱（Telegram 会发验证邮件，验证前只出现在 `emailUnconfirmedPattern`） |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| emailApplied | Boolean | 本次是否提交了 `email` 字段；`false` 表示邮箱未被改动 |

错误：`400` 缺 `newPassword`/`oldPassword`、`401` 密码错误、`502`、`504`。

### `POST /api/security/2fa/check`

校验两步验证密码。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |
| password | 是 | String | 两步验证密码 |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| authorized | Boolean | `true` |
| type | String | 授权类型 |
| setupPasswordRequired | Boolean | 是否需要设置两步验证密码 |
| futureAuthToken | String | 可选，Base64；Telegram 下发 `future_auth_token` 时才有 |

错误：`400` 缺参数、`401` 密码错误、`502`。

### `POST /api/security/2fa/verify`

只校验两步验证密码是否正确，**不产生新的登录授权**（与 `/security/2fa/check` 的区别：
check 会真的完成一次登录，可能新增一条授权记录；verify 走 `account.getPasswordSettings`，
仅用 SRP 证明做验证，密码错误不会写入任何登录态）。密码错误同样返回 HTTP `200`，
用 `correct: false` 表达。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |
| password | 是 | String | 待校验的两步验证密码 |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| hasPassword | Boolean | 账号是否设置了两步验证密码；为 `false` 时 `correct` 恒为 `false` |
| correct | Boolean | 密码是否正确 |
| hint | String | 账号的密码提示（账号设置过才会有，密码错误时也会返回） |
| hasRecoveryEmail | Boolean | 密码正确时返回，是否有找回邮箱 |
| message | String | 仅在 `hasPassword=false` 时出现：`two-factor password is not set` |

**示例**

```json
{
  "status": "success",
  "code": 200,
  "session": "abc123",
  "hasPassword": true,
  "correct": true,
  "hint": "生日",
  "hasRecoveryEmail": true
}
```

错误：`400` 缺 `password`、`404` session 不存在、`429` 尝试过多触发限制（`FLOOD_WAIT`）、`502`、`504`。

### `POST /api/security/2fa/status`

判断账号是否开启了两步验证。只调用 `account.getPassword` 读账号密码状态，**不需要密码**
（传了也忽略），不做 SRP 校验、不建授权，可安全轮询。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| hasPassword | Boolean | 是否开启两步验证（`has_password` 置位且已下发 SRP 参数才算 `true`） |
| hint | String | 密码提示，未设置时为空串 |
| hasRecovery | Boolean | 是否配置了找回方式（找回邮箱） |
| hasSecureValues | Boolean | 是否启用了 Telegram Passport |
| emailUnconfirmedPattern | String | 找回邮箱待验证时的掩码 pattern，无则空串 |
| pendingResetDate | Int | 待生效的密码重置日期（Unix 秒），`0` 表示当前没有待生效的重置 |

**示例**

```json
{
  "status": "success",
  "code": 200,
  "session": "abc123",
  "hasPassword": true,
  "hint": "生日",
  "hasRecovery": true,
  "hasSecureValues": false,
  "emailUnconfirmedPattern": "",
  "pendingResetDate": 0
}
```

未开启两步验证时：`hasPassword=false`、`hint=""`、`hasRecovery=false`。
若正在 7 天冷静期内，`pendingResetDate` 为重置生效日期（Unix 秒），用它可以算倒计时、
也能判断该不该给「取消重置」按钮，**不需要也不应该去调 `reset` 试**。

错误：`404` session 不存在、`502`、`504`。

### `POST /api/security/2fa/reset`

申请重置两步验证密码。**Telegram 有 7 天冷静期**：申请当天不会立即生效，
需要等到 `until_date`（申请时间 + 7 天）之后再次调用本接口，才会真正把密码清掉。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |

**三种返回**

| 场景 | status | code | result | 说明 |
| --- | --- | --- | --- | --- |
| 首次申请成功 | `pending` | `202` | `requested_wait` | 7 天倒计时开始，等 `until_date` 后再调一次 |
| 冷静期内再次调用 | `error` | `429` | `failed_wait` | 不能重复申请，等 `retry_date` 后重试 |
| 冷静期已过，再次调用 | `success` | `200` | `ok` | 密码被清除，账号恢复无 2FA 状态 |

**响应字段**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` / `pending` / `error` |
| code | Int | `200` / `202` / `429` |
| result | String | `ok` / `requested_wait` / `failed_wait` |
| now | Int | 服务端当前时间（Unix 秒），前端算倒计时用，避免本地时钟偏差 |
| reset_completed | Boolean | `result=ok` 时为 `true` |
| until_date | Int | `requested_wait`：可以再次调用完成重置的时间（Unix 秒） |
| wait_seconds | Int | `requested_wait`：距离 `until_date` 的剩余秒数 |
| password_reset_pending | Boolean | `requested_wait` 时为 `true`，表示有一件待生效的重置 |
| can_cancel | Boolean | `requested_wait` 时为 `true`，可调 `/security/2fa/reset/cancel` 撤销 |
| retry_date | Int | `failed_wait`：允许重新申请的时间（Unix 秒） |
| retry_after_seconds | Int | `failed_wait`：距离 `retry_date` 的剩余秒数 |
| message | String | 结果说明 |

**⚠️ 不要用本接口当状态查询轮询**：冷静期一过，再调一次就是「真的把密码删掉」，
不是查询。想知道当前有没有待生效的重置，调 `/security/2fa/status` 读 `pendingResetDate`
（只读、可安全轮询），或把 `requested_wait` 的 `until_date` 存下来本地倒计时。

**示例（首次申请）**

```json
{
  "status": "pending",
  "code": 202,
  "result": "requested_wait",
  "now": 1796337600,
  "until_date": 1796942400,
  "wait_seconds": 604800,
  "password_reset_pending": true,
  "can_cancel": true,
  "message": "password reset was requested; wait until until_date before proceeding"
}
```

错误：`400` 缺参数、`502`、`504`。

### `POST /api/security/2fa/reset/cancel`

取消等待中的 2FA 密码重置（`account.declinePasswordReset`）。调用成功后 Telegram 侧
7 天倒计时消失，官方客户端与网页上的「将于某日重置密码」提示也不再出现，
账号回到正常的「有 2FA 密码」状态。适用于用户点了重置又反悔、或批量工具误触的场景。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| canceled | Boolean | `true` 撤销成功；`false` 表示当前没有待取消的重置 |
| message | String | `pending password reset canceled` / `no pending password reset to cancel` |

**示例**

```json
{
  "status": "success",
  "code": 200,
  "session": "abc123",
  "canceled": true,
  "message": "pending password reset canceled"
}
```

注意：撤销本身没有代价，但「申请 → 撤销」反复操作会触发 Telegram 的冷静期
（再申请会返回 `failed_wait` + `retry_date`），不要循环调用。

错误：`400` 缺参数、`502`、`504`。

### `POST /api/security/2fa/recovery/request`

「忘记密码」通道第一步：让 Telegram 把找回验证码发到账号绑定的**找回邮箱**，
返回该邮箱的掩码 pattern（如 `a***@g***.com`），前端可据此提示用户去哪个邮箱收信。

前提：账号设置过找回邮箱，即 `/security/2fa/status` 的 `hasRecovery=true`；
否则 Telegram 返回 `PASSWORD_RECOVERY_NA`（400）。

与 `reset` 的区别：`reset` 走 7 天冷静期，本通道走邮箱验证码、**立即生效**，
但需要能登录该邮箱。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| emailPattern | String | 接收验证码的邮箱掩码 pattern |
| message | String | `recovery code sent to the account recovery email` |

**示例**

```json
{
  "status": "success",
  "code": 200,
  "session": "abc123",
  "emailPattern": "a***@g***.com",
  "message": "recovery code sent to the account recovery email"
}
```

错误：`400` 缺参数 / `PASSWORD_RECOVERY_NA`、`420` 或 `429` 请求过频（`FLOOD_WAIT`，带 `retry_after_seconds`）、`502`、`504`。

### `POST /api/security/2fa/recovery/check`

只校验邮箱验证码是否有效，**不清密码、不消费验证码**，可安全地先给用户一个「验证码对不对」的反馈。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |
| code | 是 | String | 邮箱收到的找回验证码 |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| valid | Boolean | 验证码是否有效 |

错误：`400` 缺 `code` / `CODE_INVALID`、`502`、`504`。

### `POST /api/security/2fa/recovery/complete`

用找回验证码真正重置 2FA 密码，**立即生效**，验证码随后作废。

- 传 `newPassword`：把 2FA 密码改成它（可同时带 `hint`）
- 不传 `newPassword`：直接清除 2FA，账号变回无密码状态

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |
| code | 是 | String | 邮箱收到的找回验证码 |
| newPassword | 否 | String | 新密码；留空表示清除 2FA |
| hint | 否 | String | 新密码提示，仅设置新密码时生效 |
| email | 否 | String | 新的找回邮箱，仅在传了 `newPassword` 时生效；传 `""` 清除、传邮箱绑定新的（老邮箱已失效时靠这个重新绑定） |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| reset_completed | Boolean | `true` |
| hasPassword | Boolean | 重置后是否仍有 2FA（取决于是否传了 `newPassword`） |
| type | String | 返回的授权类型 |
| setupPasswordRequired | Boolean | 是否需要补设密码 |
| futureAuthToken | String | 可选，Base64；Telegram 下发 `future_auth_token` 时才有 |

**示例**

```json
{
  "status": "success",
  "code": 200,
  "session": "abc123",
  "reset_completed": true,
  "hasPassword": true,
  "type": "auth.authorization",
  "setupPasswordRequired": false
}
```

错误：`400` 缺 `code` / `CODE_INVALID`、`502`、`504`。

**完整流程**

```
POST /api/security/2fa/status            → hasRecovery 是否为 true
POST /api/security/2fa/recovery/request  → emailPattern，去该邮箱收码
POST /api/security/2fa/recovery/check    → valid（可选，先验码）
POST /api/security/2fa/recovery/complete → 改密码或清 2FA
```

### `POST /api/security/2fa/recovery/email`

读取当前绑定的找回邮箱。邮箱保存在密码记录的 `account.passwordSettings` 里，
必须带密码做 SRP 证明才拿得到，所以需要传 `password`。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |
| password | 是 | String | 当前两步验证密码（用于 SRP 证明） |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| hasPassword | Boolean | 是否开启两步验证；`false` 时邮箱字段为空 |
| hasRecovery | Boolean | 是否有找回邮箱 |
| email | String | 已确认的找回邮箱，未绑定时为空串 |
| emailUnconfirmedPattern | String | 新绑定但还没验证的邮箱掩码 pattern |
| message | String | 仅在 `hasPassword=false` 时出现 |

**示例**

```json
{
  "status": "success",
  "code": 200,
  "session": "abc123",
  "hasPassword": true,
  "hasRecovery": true,
  "email": "me@example.com",
  "emailUnconfirmedPattern": ""
}
```

错误：`400` 缺 `password`、`401` 密码错误、`404` session 不存在、`502`、`504`。

**关于“清掉 2FA 后邮箱还在不在”**

邮箱挂在密码记录上，密码被清掉（`recovery/complete` 不传 `newPassword`，或 `reset` 冷静期结束）后，
`status` 的 `hasRecovery` 会掉成 `false`、`recovery/request` 直接报 `PASSWORD_RECOVERY_NA`，
**从接口层面等于没了**。要恢复，只能重新设置密码并显式带 `email` 重新绑定（`/2fa/set`
或本节的 `complete` 传 `email`）；不带 `email` 时 Telegram 会保留服务器上的旧邮箱记录，
但不做保证，建议显式绑定。

### `POST /api/security/2fa/recovery/confirm`

确认新绑定的找回邮箱（`account.confirmPasswordEmail`）。给 `/2fa/set` 或 `/recovery/complete`
传 `email` 后，Telegram 会往新邮箱发一封带验证码的邮件，**验证通过邮箱才真正生效**：

- 确认前：`emailUnconfirmedPattern` 有值，`email` 为空
- 确认后：`hasRecovery` 变 `true`、`email` 有值、`emailUnconfirmedPattern` 清空

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |
| code | 是 | String | 新邮箱收到的验证码 |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| confirmed | Boolean | 是否确认成功（Telegram 返回 `false` 表示未生效，通常需要重新绑定） |

**示例**

```json
{
  "status": "success",
  "code": 200,
  "session": "abc123",
  "confirmed": true
}
```

错误：`400` 缺 `code` / `CODE_INVALID`（码不对）/ `EMAIL_HASH_EXPIRED`（邮件过期，重新绑定后重试）、
`404` session 不存在、`502`、`504`。

---

## 5. 账号安全设置

### `POST /api/account/ttl/get`

获取账号自毁 TTL。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| days | Int | TTL 天数 |

### `POST /api/account/ttl/set`

设置账号自毁 TTL。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |
| days | 是 | Int | 正整数，且不超过 32 位有符号整数上限 |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| days | Int | 设置后的天数 |

错误：`400` 缺参数/取值非法、`502`。

### `POST /api/account/authorizations/get`

获取当前账号的登录授权列表。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| authorizationTtlDays | Int | 授权 TTL 天数 |
| authorizations | Array | 授权列表 |

`authorizations` 元素结构：

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| hash | String | 授权 hash（十进制字符串） |
| current | Boolean | 是否当前会话 |
| officialApp | Boolean | 是否官方客户端 |
| passwordPending | Boolean | 是否待两步验证 |
| encryptedRequestsDisabled / callRequestsDisabled | Boolean | 加密请求/通话是否禁用 |
| unconfirmed | Boolean | 是否未确认 |
| deviceModel / platform / systemVersion | String | 设备信息 |
| apiId | Int | API ID |
| appName / appVersion | String | 应用信息 |
| dateCreated / dateActive | Int | 创建/活跃时间（Unix 秒） |
| ip / country / region | String | 登录来源 |

### `POST /api/account/authorizations/reset`

注销指定授权。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |
| hash | 是 | String | 授权 hash 的有符号 64 位十进制字符串 |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| hash | String | 授权 hash |
| revoked | Boolean | `true` |

错误：`400` 缺参数/hash 非法、`502`（Telegram 未确认注销时 `revoked: false`）。

### `POST /api/account/authorizations/change-settings`

修改指定授权的设置。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |
| hash | 是 | String | 授权 hash 的有符号 64 位十进制字符串 |
| confirmed | 否 | Boolean | 是否确认 |
| encryptedRequestsDisabled | 否 | Boolean | 是否禁用加密请求 |
| callRequestsDisabled | 否 | Boolean | 是否禁用通话 |

`confirmed`、`encryptedRequestsDisabled`、`callRequestsDisabled` 至少提供一个。

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| hash | String | 授权 hash |
| updated | Boolean | `true` |

错误：`400` 缺参数/未提供设置项、`502`。

### `POST /api/account/authorizations/accept-qr`

用已授权会话接受另一个设备导出的 QR 登录 token（如桌面 QR 流程生成的 `tg://login?...`），相当于该会话扫码确认。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 已授权的客户端标识 |
| token | 是 | String | `tg://login` URL 或 base64url 登录 token |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| accepted | Boolean | `true` |
| hash | String | 新授权 hash（十进制字符串） |
| deviceModel / platform / appName / appVersion | String | 被授权设备信息 |
| dateCreated | Int | 创建时间（Unix 秒） |

错误：`400` token 非法、`502`、`504`。

---

## 6. Passkeys

### `POST /api/account/passkeys/init`

初始化 Passkey 注册，返回 WebAuthn 注册选项。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| options | Object | Telegram 返回的注册选项（含 `publicKey`） |

错误：`400`、`502`、`504`。

### `POST /api/account/passkeys/register`

提交 Passkey 注册凭据。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |
| credential.id | 是 | String | 凭据 ID |
| credential.rawId | 是 | String | 凭据 rawId |
| credential.response.clientDataJSON | 是 | String | base64url 编码的 JSON |
| credential.response.attestationObject | 是 | String | base64url 编码的非空数据 |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| passkey | Object | 见 `passkeys/get` 的元素结构 |

错误：`400` id/rawId/编码非法、`502`、`504`。

### `POST /api/account/passkeys/get`

获取 Passkey 列表。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| passkeys | Array | Passkey 列表 |

`passkeys` 元素结构：

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| id | String | Passkey ID |
| name | String | 名称 |
| date | Int | 创建时间（Unix 秒） |
| softwareEmojiId | String | 软件 emoji ID（可选） |
| lastUsageDate | Int | 最近使用时间（Unix 秒，可选） |

### `POST /api/account/passkeys/delete`

删除指定 Passkey。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |
| id | 是 | String | Passkey ID |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| id | String | Passkey ID |
| deleted | Boolean | `true` |

错误：`400` 缺参数、`502`（Telegram 未确认删除时 `deleted: false`）。

### Passkey 登录

用 Passkey 登录（未授权连接），流程为：init 拿 WebAuthn assertion options → 用 authenticator 生成 assertion → finish 提交。

> `auth.initPasskeyLogin` 必须在未授权连接上调用；`auth.finishPasskeyLogin` 需要发到用户 native DC（`user_handle` 格式为 `<dc>:<user>`），如果与 init 的 DC 不同，需重新 `init` 指定 `dc`，或在 `finish` 里传 `fromDcId`/`fromAuthKeyId`。

#### `POST /api/auth/passkey/login/init`

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| platform | 是 | String | `ios` / `android` / `desktop`，决定 AppID/AppHash 与设备信息 |
| appVersion | 是 | String | 应用版本 |
| layer | 是 | Int | 正整数，Telegram API layer |
| session | 否 | String | 登录会话标识；为空时生成 `passkey-<hex>` |
| dc | 否 | Int | 连接的 DC；默认 `2`。**强烈建议显式传入**：默认 2 只对 DC 2 账号有效；DC 可从 passkey 的 `user.id` 解码（base64url 的 `<dc>:<user>`，如 `MTo4NjM1MDE1MDc0` → `1:8635015074` → DC 1），或用 `/api/phone/dc` 推断 |
| proxy | 否 | String | SOCKS5 代理 URL |
| deviceModel | 否 | String | 设备型号；默认 `iPhone 15 Pro` / `Samsung Galaxy S23` |
| systemVersion | 否 | String | 系统版本；默认 `17.4.1` / `Android 14` |
| deviceToken | 否 | String | iOS APNS token（32 字节 hex/Base64） |
| systemLangCode | 否 | String | 系统语言；默认 `en-US` |
| langCode | 否 | String | 客户端语言；默认 `en` |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 登录会话标识 |
| dc | Int | 连接的 DC |
| options | Object | WebAuthn assertion options（含 `publicKey.challenge`、`user.id` 等） |


> **为什么必须显式传 `dc`**：`auth.initPasskeyLogin` 要在账号所在 DC 上发起，传错 DC 会找不到凭据或极慢；`finish` 的 `user_handle` 里也带着 `<dc>:<user>`。建议优先级：显式 `dc` > 从 `passkey.user.id` 解码 > `/api/phone/dc`。

#### `POST /api/auth/passkey/login/finish`

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 登录会话标识 |
| credential.id | 是 | String | 凭据 ID（base64url） |
| credential.rawId | 是 | String | 凭据 rawId（base64url） |
| credential.response.clientDataJSON | 是 | String | base64url 编码的 clientDataJSON |
| credential.response.authenticatorData | 是 | String | base64url 编码的 authenticatorData |
| credential.response.signature | 是 | String | base64url 编码的签名 |
| credential.response.userHandle | 是 | String | base64url 解码后的 userHandle（`<dc>:<user>`） |
| fromDcId | 否 | Int | 若用户 DC 与 init 的 DC 不同，填 init 的 DC |
| fromAuthKeyId | 否 | Int | 若用户 DC 不同，填 init 连接的永久 authkey ID |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| dc | Int | 数据中心 |
| platform | String | `ios` / `android` / `desktop` |
| userId | Int | 用户 ID |
| phone | String | 手机号 |
| firstName / lastName / username | String | 用户信息 |
| authorized | Boolean | `true` |

成功后该 `session` 会进入 `/api/clients/online`，可继续调用其它需要已登录客户端的接口。

如果 Telegram 返回 `SESSION_PASSWORD_NEEDED`，接口返回 `status: "error"`、`code: 401`、`type: "password_required"`、`session` 和 `message`，并**保留该登录会话**；此时调用 `POST /api/auth/passkey/login/password` 提交 2FA 密码即可完成登录。

#### `POST /api/auth/passkey/login/password`

在 Passkey 登录的 init 会话上校验 2FA 密码（调用 `auth.checkPassword`）。用于 `finishPasskeyLogin` 之后仍需要两步验证密码的情况。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | Passkey 登录会话标识（init 返回） |
| password | 是 | String | 两步验证密码 |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| dc | Int | 数据中心 |
| platform | String | `ios` / `android` / `desktop` |
| userId | Int | 用户 ID |
| phone | String | 手机号 |
| firstName / lastName / username | String | 用户信息 |
| authorized | Boolean | `true` |
| futureAuthToken | String | 可选，Base64；Telegram 下发 `future_auth_token` 时才有 |

成功后该 `session` 会从 `helpToolPasskeyLogins` 移入 `/api/clients/online`。错误：`400` 缺参数、`401` 密码错误、`404` 登录会话不存在、`502`/`504`。

#### `POST /api/auth/passkey/login/cancel`

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 登录会话标识 |

成功返回 `status`、`code`、`session`、`message`。

---

## 7. Telethon 导出

### `POST /api/telethon/export`

由永久 authkey 直接导出 Telethon SQLite session 及配套 JSON（Base64），不需要已登录客户端。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| authkey | 是 | String | 256 字节授权密钥，512 个十六进制字符 |
| dc | 是 | Int | 正整数，必须是受支持的生产 DC |
| templatePath | 是 | String | 服务端现有 JSON 模板的绝对路径 |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| sessionBase64 | String | Telethon SQLite session 的标准 Base64 |
| jsonBase64 | String | 配套 JSON 的标准 Base64 |

响应带 `Cache-Control: no-store`、`Pragma: no-cache`。错误：`400` 参数/模板路径/DC 非法、`500` 导出失败。

### `POST /api/telethon/export/client`

基于已登录客户端导出 Telethon SQLite session（仅 session，不含 JSON），使用该客户端自身的 authkey 和 DC。需要 JSON 时使用 `/api/telethon/export/client/json`。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| sessionBase64 | String | Telethon SQLite session 的标准 Base64 |

响应带 `Cache-Control: no-store`、`Pragma: no-cache`。错误：`400` 缺参数或客户端无 session 存储、`404` session 不存在、`409` 登录中/正在关闭、`502` 读取持久化 session 失败、`500` 导出失败。

### `POST /api/telethon/export/client/json`

基于已登录客户端生成「模块 JSON」（仅 JSON，不含 SQLite session），字段来源于客户端信息（手机号、姓名、AppID/AppHash、平台设备等）。其中 `SDK` 取自该客户端登录时的 `systemVersion`，`AppVersion` 取自登录时的 `appVersion`，`Device`/`DeviceModel`/`LangPack`/`SystemLangCode`/`LangCode` 等取自登录设备配置，`TzOffset`/`PerfCat`/`PackageID`/`Installer` 取自设备参数。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| json | Object | 模块 JSON 对象 |
| jsonBase64 | String | 模块 JSON 的标准 Base64 |

`json` 结构：

```json
{
  "SessionFile": "5359520896",
  "Phone": "5359520896",
  "AppID": 8,
  "AppHash": "7245de8e747a0d6fbe11f7cc14fcc0bb",
  "SDK": "16.1",
  "AppVersion": "12.0 (31336) ",
  "Device": "iPhone XR",
  "DeviceModel": "iPhone XR",
  "LangPack": "ios",
  "SystemLangPack": "ios",
  "FirstName": "Tyshawn",
  "LastName": "Schiller",
  "RegisterTime": 1761981636,
  "LastCheckTime": 1761981636,
  "DeviceToken": "",
  "LangCode": "en",
  "TzOffset": -25200,
  "PerfCat": 0,
  "Avatar": "img/default.png",
  "PackageID": "ph.telegra.Telegraph",
  "Installer": "unknown",
  "SystemLangCode": "en-US",
  "Email": "",
  "EmailID": "",
  "TwoFA": "",
  "Password": "",
  "Secret": "",
  "authkey": "…"
}
```

错误：`400` 缺参数/客户端无 session 存储、`404` session 不存在、`409` 登录中/正在关闭、`502` 读取 session 或查询用户失败、`500` 生成 JSON 失败。

---

## 8. TData 导出与生成

以下路由等价，均调用 `apiHelpToolExportTData`：

- `POST /api/tdata/generate`
- `POST /api/authkey/export-tdata`

### `POST /api/tdata/generate`

由 authkey 生成 tdata 目录并返回 zip（Base64）。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| dc | 是 | Int | 正整数，必须是受支持的生产 DC |
| authkey | 是 | String | 256 字节密钥，十六进制或 Base64 |
| userId | 否 | Int | 用户 ID；为 `0` 时用 authkey 连接 Telegram 自动解析 |
| tdataPath | 否 | String | 输出目录；默认 `tdata` |
| passcode | 否 | String | tdata 加密口令 |
| proxy | 否 | String | SOCKS5 代理 URL |
| format | 否 | String | `modern`（默认，TDesktop 7.3+ KD2）/ `legacy`（< 7.3） |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| dc | Int | 数据中心 |
| userId | Int | 用户 ID |
| tdataPath | String | tdata 目录的绝对路径 |
| zipBase64 | String | 生成 tdata 的 zip 的标准 Base64 |
| message | String | 结果说明 |

错误：`400` 参数/DC/authkey 非法、`500` 生成失败。

### `POST /api/tdata/merge`

把多个 authkey 合并到**同一个 tdata**（多账号），返回 zip。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| accounts | 是 | Array | 账号数组，至少 1 个 |
| accounts[].dc | 是 | Int | 该账号的主 DC |
| accounts[].userId | 是 | Int | 用户 ID |
| accounts[].authkey | 是 | String | 256 字节 authkey（hex） |
| passcode | 否 | String | tdata 本地密码 |
| format | 否 | String | `modern`（默认，TDesktop 7.3+ KD2）/ `legacy`（< 7.3） |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| count | Int | 账号数量 |
| format | String | `zip` |
| size | Int | zip 字节数 |
| zipBase64 | String | zip（Base64） |
| zipHex | String | zip（十六进制） |

错误：`400` 参数/authkey 非法、`500` 生成 tdata 失败。

---

## 附录：各接口响应模板速查

`成功字段` 用 `{...}` 表示 JSON 键（省略 `status`/`code` 的通用包装）；`常见错误` 为业务 `code`，完整错误结构见「通用响应模板」。

| 接口 | 成功字段 | 常见错误 |
| --- | --- | --- |
| `GET /ping` | `{"status":"ok"}` | — |
| `GET /api/clients/online` | `{status,code,count,clients[]}` | — |
| `GET /api/client/close` | `{status,code,session,phone,message}` | 400, 404, 409, 502 |
| `POST /api/client/proxy` | `{status,code,session,previous,proxy,applied,pingOk}` | 400, 404, 409 |
| `POST /api/user/self` | `{status,code,session,userId,phone,firstName,lastName,username,user}` | 400, 404, 409, 502 |
| `POST /api/user/by-phone` | `{status,code,session,phone,found,userId,firstName,lastName,username,bot,verified,premium,deleted}` | 400, 403, 404, 409, 502 |
| `POST /api/contacts` | `{status,code,session,count,notModified,contacts[]}` | 400, 403, 404, 409, 502 |
| `POST /api/contacts/all` | 同 `/api/contacts`（`{status,code,session,count,notModified,contacts[]}`） | 400, 403, 404, 409, 502 |
| `POST /api/groups` | `{status,code,session,count,groups[]}` | 400, 403, 404, 409, 502, 504 |
| `POST /api/groups/members` | `{status,code,session,groupId,type,filter,offset,limit,count,total,members[]}` | 400, 403, 404, 409, 502, 504 |
| `POST /api/channels` | `{status,code,session,count,channels[]}` | 400, 403, 404, 409, 502, 504 |
| `POST /api/spambot/send` | `{status,code,session,botId,botUsername,text,sent,messageId?}` | 400, 403, 404, 409, 502 |
| `POST /api/spambot/messages` | `{status,code,session,botId,count,latestText,spamStatus,messages[]}` | 400, 403, 404, 409, 502 |
| `GET /api/phone/type` | `{status,code,phone,valid,possible,type,countryCode,region,e164,national,international}` | 400 |
| `POST /api/client/export/min` | `{dc,authkey,appid,apphash,phone}` | 400, 404, 409, 502 |
| `POST /api/client/export/tdata` | `{status,code,session,dc,userId,tdataPath,format,size,zipBase64,zipHex,message}` | 400, 404, 409, 502 |
| `POST /api/ios/authkey/login` | `{status,code,session,dc,userId,phone,firstName,lastName,username,authorized}` | 400, 401, 409, 502, 504 |
| `POST /api/android/authkey/login` | 同上 | 400, 401, 409, 502, 504 |
| `POST /api/desktop/qr/login/start` | `{status,code,session,state}` | 400, 409, 504 |
| `POST /api/desktop/qr/login/status` | `{status,code,session,state,authorized,phone,qrUrl,expiresAt,message,rpc_type}` | 400, 404, 409 |
| `POST /api/desktop/qr/login/password` | `{status,code,session,state,authorized,phone}` | 400, 404, 409, 502 |
| `POST /api/desktop/qr/login/cancel` | `{status,code,session,message}` | 400, 404, 409 |
| `POST /api/tdata/login` | `{status,code,session,dc,userId,phone,firstName,lastName,username,authorized}` | 400, 404, 409, 502, 504 |
| `POST /api/tdata/accounts` | `{status,code,session,tdataPath,count,accounts}` | 400, 404, 409, 502 |
| `POST /api/tdata/authkey/login` | 同 authkey 登录 | 400, 401, 409, 502, 504 |
| `POST /api/min/authkey/login` | 同 authkey 登录 | 400, 401, 409, 502, 504 |
| `POST /api/telethon/login` | 同 authkey 登录 | 400, 401, 409, 502, 504 |
| `POST /api/telethon/export` | `{status,code,sessionBase64,jsonBase64}` | 400, 500 |
| `POST /api/telethon/export/client` | `{status,code,sessionBase64}` | 400, 404, 409, 502 |
| `POST /api/telethon/export/client/json` | `{status,code,session,json,jsonBase64}` | 400, 404, 409, 502 |
| `POST /api/security/2fa/set` | `{status,code,session,authorized,type,setupPasswordRequired}` | 400, 401, 502, 504 |
| `POST /api/security/2fa/check` | 同上 | 400, 401, 502 |
| `POST /api/security/2fa/reset` | `{status,code,result,reset_completed,until_date,wait_seconds,retry_date,retry_after_seconds,message}` | 400, 502, 504 |
| `POST /api/account/ttl/get` | `{status,code,session,days}` | 400, 404, 502 |
| `POST /api/account/ttl/set` | `{status,code,session,days}` | 400, 502 |
| `POST /api/account/authorizations/get` | `{status,code,session,authorizationTtlDays,authorizations[]}` | 400, 404, 502 |
| `POST /api/account/authorizations/reset` | `{status,code,session,hash,revoked}` | 400, 502 |
| `POST /api/account/authorizations/change-settings` | `{status,code,session,hash,updated}` | 400, 502 |
| `POST /api/account/authorizations/accept-qr` | `{status,code,session,accepted,hash,deviceModel,platform,appName,appVersion,dateCreated}` | 400, 502, 504 |
| `POST /api/account/passkeys/init` | `{status,code,session,options}` | 400, 502, 504 |
| `POST /api/account/passkeys/register` | `{status,code,session,passkey}` | 400, 502, 504 |
| `POST /api/account/passkeys/get` | `{status,code,session,passkeys[]}` | 400, 502, 504 |
| `POST /api/account/passkeys/delete` | `{status,code,session,id,deleted}` | 400, 502, 504 |
| `POST /api/auth/passkey/login/init` | `{status,code,session,dc,options}` | 400, 409, 502, 504 |
| `POST /api/auth/passkey/login/finish` | `{status,code,session,dc,platform,userId,phone,firstName,lastName,username,authorized}` | 400, 401, 404, 502, 504 |
| `POST /api/auth/passkey/login/password` | 同上 | 400, 401, 404, 502, 504 |
| `POST /api/auth/passkey/login/cancel` | `{status,code,session,message}` | 400, 404 |
| `POST /api/tdata/generate`（别名 `/authkey/export-tdata`） | `{status,code,dc,userId,tdataPath,zipBase64,message}` | 400, 500 |
| `POST /api/tdata/merge` | `{status,code,count,format,size,zipBase64,zipHex}` | 400, 500 |
