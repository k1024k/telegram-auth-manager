# Core Server 接口详细文档（register_service.go）

本文档依据 `core-server/register_service/register_service.go` 当前路由与实现整理，逐接口列出请求参数与响应字段。该服务是独立子包（无需 build tag），默认监听 `127.0.0.1:8080`；启动时读取 `service_config.json`，可通过 `register_port` 覆盖端口，缺少时使用默认端口。

## 调用方式（直连 / 经 td-tools 转发）

- **直连**：`http://127.0.0.1:8080` + 本文档路径（例如 `GET /api/auth/code`）。
- **经 td-tools 后端（默认 `8000`）**：注册相关路由统一加前缀 `/api/register`。
  - `GET /api/auth/code` → `GET /api/register/auth/code`；其余同名接口按 `/api/register/<原路径去掉 /api>` 转发。
  - **创建客户端**：走 `POST /api/register/client/create`，在 JSON body 里加 `platform` 字段（**仅 `ios` / `android`**），由转发层分发到 `/api/client/<platform>/create`；Web 客户端仍用 `POST /api/register/client/web/create`。
  - 转发层会自动按平台补 `tz_offset`；传 `persist: true` 且未给 `sessionPath` 时，自动生成 `server/sessions/<phone>.session`。
  - `GET /api/client/closeAll` 在转发层叫 `GET /api/register/clients/close-all`。
- **未在 `/api/register` 前缀下转发**：大部分 `/api/apns/*`（td-tools 只通过 `POST /api/register/device-token` 封装了取 APNS token 的流程），需要直连 `8080`。
- 转发层可能增删字段或调整超时，写脚本时以 `td-tools/server/main.py` 的转发表为准；本文档只描述直连服务的真实入参/返回。

## 接口一览

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/ping` | 健康检查 |
| POST | `/api/client/ios/create` | 创建 iOS 客户端 |
| POST | `/api/client/android/create` | 创建 Android 客户端 |
| POST | `/api/client/web/create` | 创建 Telegram Web 客户端（api_id 2496） |
| POST | `/api/client/proxy` | 中途切换网络出口（代理/直连） |
| GET | `/api/client/close` | 关闭单个客户端 |
| GET | `/api/client/closeAll` | 关闭全部客户端 |
| GET | `/api/clients/online` | 查询进程内客户端 |
| GET | `/api/phone/dc` | 按手机号推测 DC |
| GET | `/api/user/self` | 查询当前登录用户 |
| GET | `/api/auth/code` | 发送验证码 |
| GET | `/api/auth/code/send` | 提交验证码并登录 |
| GET | `/api/auth/code/resend` | 重发验证码 |
| POST | `/api/auth/recaptcha` | 提交 reCAPTCHA |
| POST | `/api/auth/signup` | 注册新账号 |
| GET | `/api/auth/email/send` | 发送邮箱验证码 |
| GET | `/api/auth/email/code` | 提交邮箱验证码 |
| POST | `/api/security/2fa/set` | 设置两步验证 |
| POST | `/api/security/2fa/recovery/confirm` | 确认找回邮箱（提交邮箱验证码） |
| POST | `/api/security/2fa/check` | 校验两步验证 |
| POST | `/api/session/telethon/export` | 导出 Telethon session + JSON |
| POST | `/api/session/export` | 导出 authkey + session + JSON |
| POST | `/api/session/export/min` | 导出最简 JSON（旧路径，保留兼容） |
| POST | `/api/client/export/min` | 导出最简 JSON（推荐，与 help_tool 命名对齐） |
| POST | `/api/apns/client/json` | 用证书 JSON 创建 APNS |
| POST | `/api/apns/client` | 创建 APNS |
| GET | `/api/apns/push-token` | 获取推送 token |
| GET | `/api/apns/json-cache` | 读取证书 JSON |
| GET | `/api/apns/push` | 读取最近一条推送 |
| GET | `/api/apns/close` | 关闭 APNS |

## 通用约定

- POST 请求使用 JSON，`Content-Type: application/json`；GET 参数放在查询字符串中。
- 除 `GET /ping`、`GET /api/apns/json-cache` 外，响应均为 JSON。多数接口的 HTTP 状态码恒为 `200`，业务结果由 `status`、`code` 和可选 `message` 表示，须同时检查 `status`。
- 常见业务 `code`：`400` 参数错误、`401` 需密码/授权失败、`404` session 不存在、`409` 状态冲突、`500` 内部错误、`502` Telegram 请求失败、`504` 连接或授权超时。
- Telegram RPC 错误可能附带 `rpc_code`、`rpc_type`、`rpc_message`；`FLOOD_WAIT`/`FLOOD_PREMIUM_WAIT` 额外返回 `retry_after_seconds`；重试上限错误返回 `type: "retry_limit_reached"` 与 `retries`。

- **RPC 错误统一映射顺序**（`writeTelegramRPCError` / `tgcommon.WriteTelegramRPCError`）：
  1. 重试上限（`rpc.RetryLimitReachedErr`）→ `code: 502`、`type: "retry_limit_reached"`、`retries`、`message`（原始错误）
  2. `context.DeadlineExceeded` / `Canceled` → `504 type:"timeout"` / `408 type:"canceled"`
  3. `tgerr.Error` → `rpc_code` 为原始错误码；`code` 仅在原始码为 `400–499` 时沿用，其余统一 `502`；带 `rpc_type`、`rpc_message`、`message`（`Message` 为空时用 `rpc_type` 兜底）；`FLOOD_WAIT` 带 `retry_after_seconds`；handler 传了 `session` 时会回显
  4. **无法识别的其它 RPC / 普通错误**：各接口兜底返回 `status: "error"`、`code: 502` + 该接口固定文案（如 `failed to ...`、`Telegram authorization failed`），不会把原始错误堆栈暴露给调用方
- 上下文错误统一处理：`context deadline exceeded` 返回 `status: "error"`、`code: 504`、`type: "timeout"`、`message` 为 `telegram request timeout`；`context canceled` 返回 `status: "error"`、`code: 408`、`type: "canceled"`、`message` 为 `telegram request canceled`。
- 设备相关接口（`/api/client/ios/create`、`/api/client/android/create`）可选传 `tz_offset`（秒，默认 `28800`），用于 `initConnection` 的时区参数。
- `session`、验证码、密码、APNS 证书及 authkey 均为敏感数据，勿暴露公网。
- 登录成功类响应可能带 `futureAuthToken`（Base64 的 `future_auth_token`）：Telegram 下发的后续登录凭证，**只在服务端愿意给时出现**，必须当可选字段处理；等同一次免验证码登录凭证，不要落日志或回显到界面。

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

除 `status`/`code` 外，各接口还会带自己的字段，见每节的「响应字段」与「成功示例」。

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
| 401 | 需要密码 / 授权失败 |
| 404 | session 不存在 |
| 408 | 上下文取消 |
| 409 | 状态冲突 |
| 500 | 内部错误 |
| 502 | Telegram 请求失败 |
| 504 | 超时 |


## 快速开始（手机号 + 验证码）

```bash
BASE=http://127.0.0.1:8080

# 1. 创建客户端
curl -s -X POST "$BASE/api/client/ios/create" -H 'Content-Type: application/json' -d '{
  "session": "ios-demo",
  "dc": 2,
  "layer": 206,
  "deviceModel": "iPhone 15 Pro",
  "systemVersion": "17.4.1",
  "appVersion": "12.0",
  "systemLangCode": "en-US",
  "langCode": "en",
  "phone": "+12025550143"
}'

# 2. 发送验证码（返回 sent_type 表示实际通道）
curl -s "$BASE/api/auth/code?session=ios-demo&phone=%2B8613800000000"

# 3. 提交验证码（成功直接返回用户信息）
curl -s "$BASE/api/auth/code/send?session=ios-demo&code=12345"
```

- `type: "signup_required"` → 调 `POST /api/auth/signup` 补 `firstName`/`lastName`；
- `type: "password_required"` → 调 `POST /api/security/2fa/check` 传 `password`；
- 成功 → 用同一 `session` 调其它接口，或 `/api/session/export` 导出。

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

---

## 2. Telegram 客户端

### `POST /api/client/ios/create`

创建并连接 iOS 客户端；不保证账号已登录。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| dc | 是 | Int | 正整数，目标数据中心 |
| layer | 是 | Int | 正整数，Telegram API layer |
| deviceToken | 是 | String | 32 字节 APNS token 的十六进制或标准 Base64 |
| logoutTokens | 否 | Array&lt;String&gt; | 登出令牌列表（`auth.logOut` 返回的 `futureAuthToken`），Base64 或 `0x` 开头的十六进制；最多 8 个，用于同一设备重新登录时跳过验证码 |
| appVersion | 是 | String | 非空，应用版本 |
| deviceModel | 是 | String | 非空，设备型号 |
| systemLangCode | 是 | String | 非空，系统语言代码 |
| systemVersion | 是 | String | 非空，系统版本 |
| langCode | 是 | String | 非空，语言代码 |
| session | 否 | String | 客户端标识；为空时服务端生成，带平台前缀（iOS 为 `ios-`、Android 为 `android-`）+ 24 位十六进制 |
| sessionPath | 否 | String | 服务端持久化 session 文件路径；为空时使用内存存储（不影响导出） |
| phone | 否 | String | 手机号，可在发送验证码时提供 |
| proxy | 否 | String | SOCKS5 代理 URL，如 `socks5://127.0.0.1:1080` |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| sessionPath | String | 持久化路径（可能为空） |
| dc | Int | 数据中心 |

同名 `session` 会先关闭并替换旧客户端。主要错误：参数/代理无效、连接失败、45 秒连接超时（`504`）。创建后查询最近 DC 若返回 FLOOD_WAIT，错误响应附带已创建的 `session`。

### `POST /api/client/web/create`

创建 Telegram Web 客户端：`api_id = 2496`，
`api_hash = 8da85b0d5bfe62527e5b244c209159c3`。

请求体与 Android 系列共用，但**几乎全部可省略**，只有 `dc` 必填：

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `dc` | — | **必填** |
| `layer` | `233` | 与当前 schema 对齐 |
| `appVersion` | `2.3 K` | 线上值：`App.version`(`2.3`) + 空格 + 平台后缀(`K`) |
| `deviceModel` | 完整 UA 串 | 线上值：`navigator.userAgent`（Chrome 131 on Windows 10） |
| `systemVersion` | `Win32` | 线上值：`navigator.platform` |
| `systemLangCode` | `en-US` | |
| `langCode` | `en` | |
| `logoutTokens` / `phone` / `sessionPath` / `proxy` | 可选 | 同 Android |
| `deviceToken` | — | **不适用**，Web 端没有 APNS/FCM token，传了也会被忽略 |

**与 Android / AndroidX 的差异**

| 项 | Web |
| --- | --- |
| api_id / api_hash | `2496` / `8da85b0d...` |
| session 前缀 | `web-` |
| `platform` | `web` |
| `langPack` | `webk` |
| initConnection params | 只有 `tz_offset`（无 `device_token` / 包名） |
| `code_settings` | 只带 `logout_tokens`，不声明 firebase / missed_call |

响应同 AndroidX，额外回传 `platform` / `layer` / `appVersion`：

```json
{"status":"success","session":"web-ff7552045b981a835d725a20","dc":1,
 "platform":"web","layer":233,"appVersion":"1.3.2 Z"}
```

`/client/export/min` 返回 `appid: 2496`、对应的 `apphash`。

> 传输层仍然是 TCP（不是浏览器那套 WebSocket）。要模拟浏览器出口，请在网关/代理层处理，这个接口只决定 api_id、设备画像与语言包。

### `POST /api/client/android/create`

创建并连接 Android 客户端。请求/响应同 iOS 创建接口，但**不需要 `deviceToken`**（内部生成 Android token）。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| dc | 是 | Int | 正整数，目标数据中心 |
| layer | 是 | Int | 正整数，Telegram API layer |
| appVersion | 是 | String | 非空，应用版本 |
| deviceModel | 是 | String | 非空，设备型号 |
| systemLangCode | 是 | String | 非空，系统语言代码 |
| systemVersion | 是 | String | 非空，系统版本 |
| langCode | 是 | String | 非空，语言代码 |
| logoutTokens | 否 | Array&lt;String&gt; | 登出令牌列表（`auth.logOut` 返回的 `futureAuthToken`），Base64 或 `0x` 开头的十六进制；最多 8 个 |
| session | 否 | String | 客户端标识；为空时服务端生成，带平台前缀（iOS 为 `ios-`、Android 为 `android-`）+ 24 位十六进制 |
| sessionPath | 否 | String | 持久化 session 文件路径；为空时使用内存存储 |
| phone | 否 | String | 手机号 |
| proxy | 否 | String | SOCKS5 代理 URL |

**响应字段（成功）** 同 iOS 创建接口。

**`code_settings` 的平台差异**

发码（`auth.sendCode`）时会按平台构造 `code_settings`，两端都支持 `logoutTokens`：

| 平台 | logout_tokens | allow_firebase | allow_missed_call / allow_app_hash | APNS token |
| --- | --- | --- | --- | --- |
| iOS | ✅ | ✅ | ✅ | ✅ |
| Android | ✅ | ✅ | ❌ | ❌ |

传入无效的 `logoutTokens`（空串、非 Base64、超过 8 个）会在建客户端前直接返回 `400`。

### `POST /api/client/proxy`

中途切换某个会话的网络出口。代理或本地网络中断时不丢失会话，不需要重新登录。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |
| proxy | 是 | String | 新的代理 URL；**空字符串表示切回直连** |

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
| pingError | String | `pingOk=false` 时的原因 |

**语义**

- 拨号时才读取当前出口：切换后新建连接立即走新代理，旧连接断开后由客户端重连时同样走新出口
- `pingOk=false` 不是失败 —— 旧连接已断，ping 必然失败，恢复发生在后台重连
- 原地更新，不影响 auth key、DC 与授权状态，不会新增「已登录设备」
- 会话没有登记网络对象（旧版本创建）时返回 `409 session has no switchable network`

**连接状态与重连上限**

客户端断线后会持续重连（指数退避，最长 5 秒一次），但**总时长上限为 1 分钟**；
超过后会放弃重连并进入 `unavailable` 状态：

- `/clients/online` 每个会话返回 `state` 与 `available`
- `unavailable` 时客户端不再自动恢复，需要重新创建会话（`sessionPath` 落盘的会话可用同一路径重建，auth key 仍在）
- 调 `/client/proxy` 换出口会**重置这个窗口**（状态回到 `connecting`），相当于给一次新的重连机会

### `GET /api/client/close`

关闭并移除 Telegram 客户端（不是账号登出）。

**请求参数（Query）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| phone | String | 该会话记录的手机号 |
| message | String | 结果说明 |

### `GET /api/client/closeAll`

关闭并移除当前进程内的全部 Telegram 客户端。

**请求参数**：无。

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| count | Int | 处理的会话总数 |
| closed | Int | 成功关闭的会话数 |
| clients | Array | 每个会话的结果 |
| message | String | 结果说明 |

`clients` 元素结构：

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| session | String | 客户端标识 |
| phone | String | 手机号（可选） |
| error | String | 关闭失败原因（成功时省略） |

单个会话关闭失败不影响其余会话。

### `GET /api/clients/online`

列出进程内已登记的客户端（不额外查询 Telegram 在线状态）。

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
| platform | String | `ios` / `android` |
| create | Int | 创建时间（Unix 秒） |
| phone | String | 手机号（可能为空） |
| last_action | String | 该会话最近一次执行的认证操作（可能为空） |
| authorized | Boolean | 授权状态标记：走完注册/登录链路即为 `true`（见下方说明） |

**`authorized` 何时为 `true`**

以下任一操作**成功**都会置为 `true`：

- `POST /api/security/2fa/check`（2FA 密码校验通过并登录）
- `POST /auth/signup`（注册成功）
- `GET /auth/code/send`（验证码登录成功，手机号已注册）
- `POST /api/security/2fa/set`（注册时补设 2FA 密码成功）

新一轮认证开始（发码、重发、reCAPTCHA、SignIn、SignUp、2FA 校验/设置）时会先重置为 `false`，
所以失败或半途中断的会话不会残留 `true`。`signup_required` 分支表示还没完成注册，仍为 `false`。

这是进程内的状态标记，不做实时网络校验；与 `last_action` 一样在客户端重建后回到初始状态。

`last_action` 可能的取值：`create`（创建客户端）、`authkey_login`（authkey 登录）、`send_code`、`recaptcha`、`resend_code`、`sign_in`、`sign_up`、`set_2fa`、`check_2fa`、`send_email_code`、`verify_email_code`，分别对应创建客户端、authkey 登录、发送验证码、提交 reCAPTCHA、重发验证码、验证码登录、注册、设置两步验证、校验两步验证、发送邮箱验证码、提交邮箱验证码。

### `GET /api/phone/dc`

根据内置电话区号映射推测数据中心（非账号实际 DC 查询）。

**请求参数（Query）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| phone | 是 | String | 手机号 |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| phone | String | 手机号 |
| dc | Int | 推测的数据中心 |

未匹配到 DC 时返回 `400`。

### `GET /api/user/self`

获取当前登录用户。

**请求参数（Query）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| user | Object | Telegram 返回的用户对象 |

---

## 3. 验证码与登录

以下接口依赖已创建的 Telegram `session`；`phone_code_hash` 保存在服务端 session 中。

### `GET /api/auth/code`

请求验证码，并将 `phone` 写入 session。

**请求参数（Query）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |
| phone | 是 | String | 手机号 |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| phone | String | 手机号 |
| type | String | 验证码类型 |
| phone_code_hash | String | 验证码 hash（普通验证码响应） |
| timeout | Int | 超时时间（秒） |
| sent_type | String | 实际发送类型（可选，取值见下表） |
| next_type | String | 下一次可用类型（可选） |

`sent_type` / `next_type` 取值：

| 值 | 含义 |
| --- | --- |
| `AppSMS` | Telegram App 内验证码 |
| `SMS` | 短信（`auth.sentCodeTypeSMS` / `auth.codeTypeSMS`） |
| `Call` | 电话 |
| `FlashCall` | Flash Call |
| `MissedCall` | 未接来电 |
| `FragmentSMS` | Fragment 短信 |
| `EmailCode` | 邮箱验证码 |
| `EmailRequired` | 需要先设置邮箱 |
| `EmailVerifiedLogin` | 邮箱已验证登录 |
| `PaymentRequired` | 需要付费 |
| `Success` | 已直接成功 |
| `auth.sentCodeType*` | 未单独映射时返回 TL 类型名 |
| `unknown` | 类型为空 |

如需 reCAPTCHA，返回 `status: "error"`、`code: 200`，并含 `action`、`key_id`、`type`、`recaptcha_type`、`recaptcha_key_id`、`message`；取得 token 后调用 `/api/auth/recaptcha`。

### `POST /api/auth/recaptcha`

提交 reCAPTCHA token 后请求验证码。

**请求参数（JSON body；字段为空时也可从同名查询参数读取）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |
| token | 是 | String | reCAPTCHA 挑战 token |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| phone | String | 手机号 |
| type | String | 验证码类型 |
| phone_code_hash | String | 验证码 hash（可选） |
| timeout | Int | 超时时间（秒，可选） |
| sent_type | String | 实际发送类型（可选，取值见 `/api/auth/code`） |
| next_type | String | 下一次可用类型（可选） |

**特殊情况：账号已有 2FA**

若该手机号已经注册且开启了两步验证，Telegram 会在发码阶段返回
`SESSION_PASSWORD_NEEDED`（401）。此时不再是网关错误，响应为：

```json
{
  "status": "error",
  "code": 401,
  "type": "password_required",
  "session": "abc123",
  "phone": "+12106286157",
  "message": "2FA password is required for this account; POST /api/security/2fa/check"
}
```

调用方应改走 `/api/security/2fa/check` 提交密码，**不要按 502 重试**，也不需要再解一次 reCAPTCHA。
该会话的 `last_action` 会记为 `recaptcha_password_required`。

### `GET /api/auth/code/resend`

重发验证码。session 中须已有 `phone` 与 `phone_code_hash`。

**请求参数（Query）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |

**响应字段（成功）** 同 `/api/auth/code` 的普通验证码响应。

### `GET /api/auth/code/send`

路径名为 `send`，实际用于**提交验证码并登录**。

**请求参数（Query）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |
| code | 是 | String | 验证码 |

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
| userId | Int | 用户 ID（授权成功时） |
| phone | String | 手机号（授权成功时） |
| firstName / lastName / username | String | 用户信息（授权成功时） |
| user | Object | Telegram 用户对象（授权成功时） |

**响应示例（成功）**

```json
{
  "status": "success",
  "code": 200,
  "session": "python-1a2b3c4d",
  "authorized": true,
  "type": "auth.authorization",
  "setupPasswordRequired": false,
  "userId": 1854176501,
  "phone": "+12025550143",
  "firstName": "Test",
  "lastName": "User",
  "username": "testuser",
  "user": {
    "id": 1854176501,
    "phone": "+12025550143",
    "firstName": "Test",
    "lastName": "User",
    "username": "testuser",
    "bot": false,
    "verified": false,
    "premium": false
  }
}
```

**响应示例（需要两步验证）**

```json
{
  "status": "error",
  "code": 401,
  "session": "python-1a2b3c4d",
  "authorized": false,
  "type": "password_required",
  "message": "2FA password is required"
}
```

**响应示例（验证码通过、账号未注册，下一步补姓名）**

```json
{
  "status": "success",
  "code": 200,
  "session": "python-1a2b3c4d",
  "authorized": true,
  "type": "signup_required",
  "message": "phone number is not registered; call /api/auth/signup with firstName/lastName to finish registration"
}
```

登录成功后清除 session 中的 `phone_code_hash`。返回 `type: "signup_required"` 表示验证码已通过、手机号是新账号，只需调用 `POST /api/auth/signup` 传 `firstName`/`lastName` 完成注册，**不是失败**；需要两步验证则返回 `code: 401`、`type: "password_required"`（`authorized: false`）。

### `POST /api/auth/signup`

注册新账号。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |
| firstName | 是 | String | 名；不能全为空白 |
| lastName | 否 | String | 姓 |

**响应字段（成功）** 同验证码登录成功响应，并清除 `phone_code_hash`。

### `GET /api/auth/email/send`

请求邮箱验证码。

**请求参数（Query）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |
| email | 是 | String | 邮箱地址 |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| email | String | 邮箱地址 |
| email_pattern | String | 邮箱匹配模式 |
| length | Int | 验证码长度 |

### `GET /api/auth/email/code`

提交邮箱验证码。

**请求参数（Query）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |
| code | 是 | String | 邮箱验证码 |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| email | String | 邮箱（可选） |
| type | String | 验证码类型（可选） |
| phone_code_hash | String | 新验证码 hash（可选，服务端会更新 session） |
| timeout | Int | 超时时间（秒，可选） |
| sent_type | String | 实际发送类型（可选，取值见 `/api/auth/code`） |
| next_type | String | 下一次可用类型（可选） |

付费验证码响应还可能返回：`store_product`、`support_email_address`、`support_email_subject`、`premium_days`、`currency`、`amount`。

**错误响应（Telegram RPC）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `error` |
| code | Int | 业务错误码；Telegram 返回 `400` 时为 `400`，其余 RPC 错误可能映射为 `502` |
| rpc_code | Int | Telegram RPC 原始错误码 |
| rpc_type | String | Telegram RPC 错误类型，例如 `EMAIL_NOT_ALLOWED` |
| rpc_message | String | Telegram RPC 错误消息 |
| message | String | 同 `rpc_message` |

常见错误 `EMAIL_NOT_ALLOWED`（邮箱验证码不允许提交）示例：

```json
{
  "status": "error",
  "code": 400,
  "rpc_code": 400,
  "rpc_type": "EMAIL_NOT_ALLOWED",
  "rpc_message": "EMAIL_NOT_ALLOWED",
  "message": "EMAIL_NOT_ALLOWED"
}
```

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
| email | 否 | String | 找回邮箱。不传=保持原邮箱不动；传 `""`=清除找回邮箱；传邮箱=绑定新邮箱（会收到验证邮件，验证前处于待确认状态） |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| emailApplied | Boolean | 本次是否提交了 `email` 字段（`false` 表示邮箱未被改动） |
| emailUnconfirmedPattern | String | 绑新邮箱后返回的脱敏地址（如 `g***1@bankours.com`）；邮箱待确认时才有 |
| hasRecovery | Boolean | 账号是否已有可用的找回邮箱（含刚绑定但未确认的情况） |

缺少旧密码返回 `400`；密码错误可能返回 `401` 或 Telegram RPC 错误。

### `POST /api/security/2fa/recovery/confirm`

确认新绑定的找回邮箱：`set` 时传了 `email`，Telegram 会往该地址发一封带验证码的邮件，
提交该验证码后邮箱才真正生效（在此之前只会以 `emailUnconfirmedPattern` 的形式出现）。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识 |
| code | 是 | String | 邮箱里收到的验证码 |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | 客户端标识 |
| confirmed | Boolean | 是否确认成功 |

错误：`400` 缺参、`404` session 不存在、`502` Telegram 返回错误（码错误/过期会走 RPC 错误映射）。

### `POST /api/security/2fa/check`

校验两步验证密码并完成授权。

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
| userId | Int | 用户 ID（授权成功时） |
| phone | String | 手机号（授权成功时） |
| firstName / lastName / username | String | 用户信息（授权成功时） |
| user | Object | Telegram 用户对象（授权成功时） |

**响应示例（成功）**

```json
{
  "status": "success",
  "code": 200,
  "session": "python-1a2b3c4d",
  "authorized": true,
  "type": "auth.authorization",
  "setupPasswordRequired": false,
  "userId": 1854176501,
  "phone": "+12025550143",
  "firstName": "Test",
  "lastName": "User",
  "username": "testuser",
  "user": {
    "id": 1854176501,
    "phone": "+12025550143",
    "firstName": "Test",
    "lastName": "User",
    "username": "testuser"
  }
}
```

成功后清除 session 中的验证码 hash。

---

## 5. Telethon 导出

### `POST /api/session/telethon/export`

导出 Telethon SQLite session 及其配套 JSON（Base64）。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明              |
| --- | --- | --- |-----------------|
| session | 是 | String | 客户端标识 |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| sessionBase64 | String | Telethon SQLite session 的标准 Base64 |
| jsonBase64 | String | 配套 JSON 的标准 Base64（由客户端信息构建） |

响应包含 `Cache-Control: no-store`、`Pragma: no-cache`。导出读取的是客户端的会话存储：传了 `sessionPath` 读文件，没传则读内存（`StorageMemory`），两种情况都能导出，只要求 session 已授权。主要错误：session 不存在/未授权、导出期间 session 变化（`409`）、auth key 无效。

### `POST /api/session/export`

一次性导出 **authkey + Telethon SQLite session + 配套 JSON**（Base64）。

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
| dc | Int | 数据中心 |
| userId | Int | 用户 ID |
| phone | String | 手机号 |
| authkey | String | 256 字节 authkey（512 个十六进制字符） |
| sessionBase64 | String | Telethon SQLite session 的标准 Base64 |
| jsonBase64 | String | 配套 JSON 的标准 Base64（由客户端信息构建） |

响应包含 `Cache-Control: no-store`、`Pragma: no-cache`。错误与 `/api/session/telethon/export` 相同。

### `POST /api/session/export/min`（旧路径）

推荐用 `POST /api/client/export/min`，两者行为完全一致。本路径为兼容旧调用方保留，新代码不要再用。

轻量级导出，只返回 `dc`、`authkey`、`appid`、`apphash`、`phone`；不生成 session/json，也不调用 `Self`。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | 客户端标识（须已授权；`sessionPath` 可为空，此时从内存存储读取） |

**响应**

```json
{
  "dc": 2,
  "authkey": "0123...（512 个十六进制字符）",
  "appid": 8,
  "apphash": "7245de8e747a0d6fbe11f7cc14fcc0bb",
  "phone": "+1..."
}
```

`appid`/`apphash` 由客户端 `platform` 决定：ios → `8` / `7245de8e747a0d6fbe11f7cc14fcc0bb`，android → `4` / `014b35b6184100b085b0d0572f9b5103`。

错误：`400` 无可用存储 / platform 不支持、`404` session 不存在、`502` 读取 session 失败。

---

## 6. APNS

APNS 请求中的可选 `proxy` 为 JSON 对象，字段为 `host`、`port`、`user`、`password`（与 Telegram 接口的代理 URL 字符串不同）。

### `POST /api/apns/client/json`

用证书 JSON 创建并连接 APNS 客户端。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | APNS 客户端标识 |
| json | 是 | JSON | 证书 JSON 对象或包含该 JSON 的字符串（含 Base64 的 `cert`、`key`） |
| proxy | 否 | Object | `{host, port, user, password}` |

**证书 `json` 模板**

`json` 对应的证书对象只有 `cert`、`key` 两个字段，值都是「先 PEM、再标准 Base64」：

```json
{
  "cert": "LS0tLS1CRUdJTiBDRVJUSUZJQ0FURS0tLS0tCk1JSUN...（Base64 的 PEM 证书）",
  "key": "LS0tLS1CRUdJTiBSU0EgUFJJVkFURSBLRVktLS0tLQpNSUlD...（Base64 的 PEM 私钥）"
}
```

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| cert | String | 标准 Base64 编码的 PEM 证书（解码后为 `-----BEGIN CERTIFICATE-----`…`-----END CERTIFICATE-----`）；也兼容直接 Base64 的 DER 证书。带 PEM 包装且后面还有多余数据会报 `证书包含多余数据` |
| key | String | 标准 Base64 编码的 **PKCS#1** RSA 私钥 PEM（`-----BEGIN RSA PRIVATE KEY-----`…）；也兼容去掉 PEM 头的 Base64 DER。**不支持 PKCS#8**（`-----BEGIN PRIVATE KEY-----`） |

字段说明：

- 只读取 `cert`、`key` 两个字段，其它字段会被忽略；对象内不要写注释或尾随逗号。
- 编码顺序是 `PEM 文本 → Base64`（即把 PEM 文件整体 Base64），不是直接对 DER 做 Base64；`cert` 两种写法都兼容，`key` 建议严格用 PEM→Base64。
- `json` 可以直接传上面的**对象**，也可以传这个对象序列化后的**字符串**（服务端会先解一层字符串再做 JSON 校验）。
- `POST /api/apns/client`（不传证书、由服务端自动生成证书）之后，可用 `GET /api/apns/json-cache` 读出同结构的 JSON，原样回传给本接口复用。
- `cert` 与 `key` 必须成对，不匹配会在建连时 TLS 握手失败。
- 业务错误 `code` 来自 APNS 客户端内部错误码而非 HTTP 状态：`1` 证书解析失败/连接失败/参数为空，`2` 获取服务器地址失败，`6` TLS 握手失败。

**请求示例**

```bash
# 证书对象直接放在 json 字段里
curl -s -X POST http://127.0.0.1:8080/api/apns/client/json \
  -H 'Content-Type: application/json' \
  -d '{
    "session": "apns-demo",
    "json": {
      "cert": "LS0tLS1CRUdJTiBDRVJUSUZJQ0FURS0tLS0t...",
      "key": "LS0tLS1CRUdJTiBSU0EgUFJJVkFURSBLRVktLS0tLQ..."
    },
    "proxy": {"host": "127.0.0.1", "port": 1080, "user": "", "password": ""}
  }'

# 也可以把整个证书 JSON 作为字符串传（把文件内容转义后塞进 json 字段）
# {"session":"apns-demo","json":"{\"cert\":\"...\",\"key\":\"...\"}"}
```

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | APNS 客户端标识 |

同名 session 会替换旧客户端。

### `POST /api/apns/client`

创建并连接 APNS 客户端（无证书 JSON）。

**请求参数（JSON body）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | APNS 客户端标识 |
| proxy | 否 | Object | `{host, port, user, password}` |

**响应字段（成功）** 同 `/api/apns/client/json`。

### `GET /api/apns/push-token`

获取应用推送 token。

**请求参数（Query）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | APNS 客户端标识 |
| appName | 否 | String | 应用名称（处理器未校验是否为空） |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| token | String | 推送 token（标准 Base64） |

session 不存在返回 `404`，获取 token 失败返回 `502`。

### `GET /api/apns/json-cache`

返回缓存的证书 JSON（原始 JSON，不包装 `status`/`code`）。

**请求参数（Query）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | APNS 客户端标识 |

**响应**：成功直接返回缓存 JSON，`Content-Type: application/json; charset=utf-8`（含证书私钥，属敏感凭据）。不存在时返回 HTTP 200、JSON `{"status":404,"code":404,"message":"APNS JSON cache not found"}`（`status`/`code` 为数字 `404`）。

### `GET /api/apns/push`

读取 APNS 客户端最近收到的一条推送，用于验证推送 payload 是否有效。

**请求参数（Query）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | APNS 客户端标识 |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | APNS 客户端标识 |
| received | Boolean | 是否已收到推送 |
| receivedAt | String | 收到时间（RFC3339，`received=true` 时出现） |
| valid | Boolean | payload 是否解析成功（`received=true` 时出现） |
| payload | String | 原始推送 payload（JSON 字符串，`received=true` 时出现） |
| push | Object | 解析后的 `NotificationPayload`（`valid=true` 时出现） |
| error | String | 解析失败原因（`valid=false` 时出现） |

session 不存在返回 `404`；尚未收到推送时仅返回 `received=false`。

`push` 字段示例：

```json
{
  "aps": { "content-available": 1 },
  "push_event_id": "...",
  "push_server_timestamp": "...",
  "push_id": "...",
  "regcode": "...",
  "c": 1,
  "id": "..."
}
```

### `GET /api/apns/close`

关闭并移除 APNS 客户端。

**请求参数（Query）**

| 参数名 | 必选 | 类型 | 说明 |
| --- | --- | --- | --- |
| session | 是 | String | APNS 客户端标识 |

**响应字段（成功）**

| 字段名 | 类型 | 说明 |
| --- | --- | --- |
| status | String | `success` |
| code | Int | `200` |
| session | String | APNS 客户端标识 |
| message | String | 结果说明 |

session 不存在返回 `404`；关闭前会先移除 session。

---

## 7. APNS 有效性测试（Python 脚本）

脚本走完整链路验证 APNS 证书与推送通道是否可用：

1. `POST /api/apns/client`（自动生成证书）或 `POST /api/apns/client/json`（复用已有证书 JSON）创建 APNS 客户端；
2. `GET /api/apns/push-token?session=...&appName=me.fin.bark` 取推送 token（Base64，转成 64 位十六进制）；
3. 把十六进制 token 提交给 Bark 的 `POST /register` 换取 `device_key`（也可直接用环境变量 `BARK_DEVICE_KEY`）；
4. 调 Bark 的 `POST /push` 发一条通知；
5. 轮询 `GET /api/apns/push?session=...`，看到 `received: true` 且 `push` 能解析即说明 APNS 有效。

依赖：`pip install requests`。保存为 `apns_push_test.py` 运行即可：

```bash
python apns_push_test.py
# 常用环境变量：
#   REGISTER_BASE_URL=http://127.0.0.1:8080
#   BARK_BASE_URL=https://api.day.app   BARK_PROXY=http://127.0.0.1:7890
#   BARK_DEVICE_KEY=...                 # 已有 Bark device_key 可跳过 /register
#   APNS_CERT_JSON=cert.json            # 指定则复用证书 JSON，不指定则走 /api/apns/client 自动生成
```

```python
#!/usr/bin/env python3
"""APNS 有效性测试：创建 APNS 客户端 -> 取 push token -> Bark 注册 -> 发推送 -> 读服务端收到的推送。"""
import base64
import json
import os
import time
import urllib.error
import urllib.parse
import urllib.request
import uuid
from pathlib import Path

import requests

BASE_URL = os.environ.get("REGISTER_BASE_URL", "http://127.0.0.1:8080").rstrip("/")
BARK_BASE_URL = os.environ.get("BARK_BASE_URL", "https://api.day.app").rstrip("/")
BARK_PROXY = os.environ.get("BARK_PROXY", "")
BARK_DEVICE_KEY = os.environ.get("BARK_DEVICE_KEY", "")
CERT_JSON_PATH = os.environ.get("APNS_CERT_JSON", "")  # 留空则自动生成证书
APNS_SESSION = f"python-apns-{uuid.uuid4().hex[:8]}"
APP_NAME = "me.fin.bark"


def load_certificate_json(path):
    try:
        data = json.loads(Path(path).read_text(encoding="utf-8"))
    except OSError as error:
        raise RuntimeError(f"cannot read certificate JSON: {error}") from error
    except json.JSONDecodeError as error:
        raise RuntimeError(f"invalid certificate JSON: {error}") from error
    if not isinstance(data, dict) or not data.get("cert") or not data.get("key"):
        raise RuntimeError("certificate JSON must contain non-empty cert and key fields")
    return data


def request_json(method, url, payload=None, timeout=60, proxy="", retries=3):
    body = None
    headers = {"Accept": "application/json"}
    if payload is not None:
        body = json.dumps(payload).encode("utf-8")
        headers["Content-Type"] = "application/json"

    request = urllib.request.Request(url, data=body, headers=headers, method=method)
    opener = urllib.request.build_opener()
    if proxy:
        opener = urllib.request.build_opener(
            urllib.request.ProxyHandler({"http": proxy, "https": proxy})
        )
    last_error = None
    for attempt in range(retries):
        try:
            with opener.open(request, timeout=timeout) as response:
                return response.status, response.read()
        except urllib.error.HTTPError as error:
            return error.code, error.read()
        except (urllib.error.URLError, OSError) as error:
            last_error = error
            time.sleep(1 + attempt)
    raise RuntimeError(f"request failed after {retries} attempts: {last_error}") from last_error


def endpoint(base_url, path, query=None):
    url = f"{base_url.rstrip('/')}{path}"
    if query:
        url += "?" + urllib.parse.urlencode(query)
    return url


def response_json(status, raw, endpoint):
    try:
        body = json.loads(raw.decode("utf-8"))
    except (UnicodeDecodeError, json.JSONDecodeError) as error:
        raise RuntimeError(f"{endpoint} returned invalid JSON: {error}") from error
    if not isinstance(body, dict):
        raise RuntimeError(f"{endpoint} returned a non-object response")
    if status < 200 or status >= 300:
        raise RuntimeError(f"{endpoint} failed: {body.get('message', body)}")
    return body


def get_device_token(base_url, session, app_name, certificate_json=None, proxy=None, timeout=60):
    if certificate_json is None:
        # 自动生成证书并建连
        payload = {"session": session}
        if proxy:
            payload["proxy"] = proxy
        status, raw = request_json("POST", endpoint(base_url, "/api/apns/client"), payload, timeout)
        response_json(status, raw, "POST /api/apns/client")
    else:
        # 复用已有证书 JSON 建连
        payload = {"session": session, "json": certificate_json}
        if proxy:
            payload["proxy"] = proxy
        status, raw = request_json(
            "POST", endpoint(base_url, "/api/apns/client/json"), payload, timeout
        )
        response_json(status, raw, "POST /api/apns/client/json")

    status, raw = request_json(
        "GET",
        endpoint(base_url, "/api/apns/push-token", {"session": session, "appName": app_name}),
        timeout=timeout,
    )
    body = response_json(status, raw, "GET /api/apns/push-token")
    device_token = body.get("token")
    if not device_token:
        raise RuntimeError("APNS response did not contain token")
    return device_token


def register_device(base_url, device_token, proxy="", timeout=60):
    """调用 Bark 服务器的 /register 端点，用十六进制 device_token 换取 device_key。"""
    status, raw = request_json(
        "POST",
        endpoint(base_url, "/register"),
        {"device_token": device_token},
        timeout=timeout,
        proxy=proxy,
    )
    body = response_json(status, raw, "POST /register")
    data = body.get("data") or {}
    device_key = data.get("key") or data.get("device_key")
    if not device_key:
        raise RuntimeError("Registration response did not contain a device_key")
    return device_key


def send_bark_push(
    body: str,
    title: str = "",
    level: str = "active",  # active | timeSensitive | passive | critical
    badge: int = None,
    sound: str = None,
    icon: str = None,
    group: str = None,
    url: str = None,
    is_archive: bool = False,
    device_key: str = "",
):
    """使用 Bark REST API 发送推送。"""
    payload = {"device_key": device_key, "body": body}
    if title:
        payload["title"] = title
    if level:
        payload["level"] = level
    if badge is not None:
        payload["badge"] = badge
    if sound:
        payload["sound"] = sound
    if icon:
        payload["icon"] = icon
    if group:
        payload["group"] = group
    if url:
        payload["url"] = url
    if is_archive:
        payload["isArchive"] = "1"

    try:
        response = requests.post(
            url=f"{BARK_BASE_URL}/push",
            headers={"Content-Type": "application/json; charset=utf-8"},
            data=json.dumps(payload, ensure_ascii=False),
            timeout=15,
            proxies={"http": BARK_PROXY, "https": BARK_PROXY} if BARK_PROXY else None,
        )
        print(f"HTTP 状态码: {response.status_code}")
        print(f"响应内容: {response.text}")
        return response.json()
    except requests.exceptions.RequestException as error:
        print(f"请求失败: {error}")
        return None


def wait_for_push(base_url, session, timeout=60, interval=1.0):
    """轮询 /api/apns/push，直到收到推送并输出内容。"""
    deadline = time.time() + timeout
    attempt = 0
    while time.time() < deadline:
        attempt += 1
        status, raw = request_json(
            "GET", endpoint(base_url, "/api/apns/push", {"session": session}), timeout=15
        )
        body = response_json(status, raw, "GET /api/apns/push")
        if body.get("received"):
            print(f"\n收到推送（第 {attempt} 次轮询）")
            print("receivedAt:", body.get("receivedAt"))
            print("valid:", body.get("valid"))
            payload = body.get("payload")
            if payload:
                print("raw payload:", payload)
                try:
                    print(json.dumps(json.loads(payload), ensure_ascii=False, indent=2))
                except json.JSONDecodeError:
                    pass
            push = body.get("push")
            if push:
                print("parsed push:")
                print(json.dumps(push, ensure_ascii=False, indent=2))
            if body.get("error"):
                print("error:", body["error"])
            return body
        time.sleep(interval)
    raise RuntimeError(f"no APNS push received within {timeout}s")


def main():
    certificate_json = load_certificate_json(CERT_JSON_PATH) if CERT_JSON_PATH else None
    device_token = get_device_token(
        BASE_URL, APNS_SESSION, APP_NAME, certificate_json, timeout=60
    )
    print("device_token:", device_token)

    hex_token = base64.b64decode(device_token).hex()
    print("转换后的十六进制 Token:", hex_token)

    if BARK_DEVICE_KEY:
        device_key = BARK_DEVICE_KEY
        print("使用预置 DEVICE_KEY:", device_key)
    else:
        device_key = register_device(BARK_BASE_URL, hex_token, BARK_PROXY)
        print("DEVICE_KEY:", device_key)

    send_bark_push(
        body="服务器 CPU 使用率超过 90%，请及时处理。",
        title="系统告警",
        level="timeSensitive",
        badge=1,
        sound="alarm",
        group="监控",
        device_key=device_key,
    )

    # 读取服务端通过 APNS 收到的推送内容
    wait_for_push(BASE_URL, APNS_SESSION, timeout=60)


if __name__ == "__main__":
    main()
```

结果判断：

- `GET /api/apns/push-token` 返回 `token` 且能成功换取 Bark `device_key`：APNS 建连、证书与 push token 均有效；
- 发送后轮询到 `received: true`、`valid: true`：APNS 推送通道有效；
- 卡在建连阶段：查看 `POST /api/apns/client(/json)` 的业务 `code`（`1` 解析/连接失败、`2` 地址失败、`6` TLS 握手失败）与 `message`；
- 收不到推送但 Bark 返回成功：检查 `appName` 是否为 `me.fin.bark`、Bark App 是否已登录同一账号、系统通知权限。

---

## 附录：各接口响应模板速查

`成功字段` 用 `{...}` 表示 JSON 键（省略 `status`/`code` 的通用包装）；`常见错误` 为业务 `code`，完整错误结构见「通用响应模板」。

| 接口 | 成功字段 | 常见错误 |
| --- | --- | --- |
| `GET /ping` | `{"status":"ok"}` | — |
| `POST /api/client/ios/create` | `{status,code,session,sessionPath,dc}` | 400, 502, 504 |
| `POST /api/client/android/create` | 同上 | 400, 502, 504 |
| `POST /api/client/web/create` | 同上（session 前缀 `web-`） | 400, 502, 504 |
| `POST /api/client/proxy` | `{status,code,session,previous,proxy,applied,pingOk}` | 400, 404, 409 |
| `GET /api/client/close` | `{status,code,session,phone,message}` | 400, 404, 409, 502 |
| `GET /api/client/closeAll` | `{status,code,count,closed,clients[],message}` | — |
| `GET /api/clients/online` | `{status,code,count,clients[]}` | — |
| `GET /api/phone/dc` | `{status,code,phone,dc}` | 400 |
| `GET /api/user/self` | `{status,code,session,userId,phone,firstName,lastName,username,user}` | 400, 404, 409, 502 |
| `GET /api/auth/code` | `{status,code,session,phone,type,phone_code_hash,timeout,sent_type,next_type}` | 400, 404, 502, 504 |
| `POST /api/auth/recaptcha` | 同上 | 400, 404, 502, 504 |
| `GET /api/auth/code/resend` | 同上 | 400, 404, 502, 504 |
| `GET /api/auth/code/send` | `{status,code,session,authorized,type,setupPasswordRequired,userId,phone,firstName,lastName,username,user,futureAuthToken?}` | 400, 401, 409, 502, 504 |
| `POST /api/auth/signup` | 同 `/auth/code/send`（含 `futureAuthToken?`） | 400, 404, 502, 504 |
| `GET /api/auth/email/send` | `{status,code,session,email,email_pattern}` | 400, 404, 502, 504 |
| `GET /api/auth/email/code` | `{status,code,session,email,type,phone_code_hash,timeout,sent_type,next_type,...}` | 400, 404, 502, 504 |
| `POST /api/security/2fa/set` | `{status,code,session,emailApplied,emailUnconfirmedPattern?,hasRecovery?}` | 400, 401, 502, 504 |
| `POST /api/security/2fa/recovery/confirm` | `{status,code,session,confirmed}` | 400, 404, 502 |
| `POST /api/security/2fa/check` | `{status,code,session,authorized,type,setupPasswordRequired,userId,phone,firstName,lastName,username,user,futureAuthToken?}` | 400, 401, 502, 504 |
| `POST /api/session/telethon/export` | `{status,code,sessionBase64,jsonBase64}` | 400, 404, 409, 502 |
| `POST /api/session/export` | `{status,code,session,dc,userId,phone,authkey,sessionBase64,jsonBase64}` | 400, 404, 409, 502 |
| `POST /api/session/export/min` | `{dc,authkey,appid,apphash,phone}`（旧路径） | 400, 404, 502 |
| `POST /api/client/export/min` | 同上（推荐） | 400, 404, 502 |
| `POST /api/apns/client/json` | `{status,code,session}` | 400, 502 |
| `POST /api/apns/client` | `{status,code,session}` | 400, 502 |
| `GET /api/apns/push-token` | `{status,code,token}` | 404, 502 |
| `GET /api/apns/json-cache` | 原始证书 JSON | 404 |
| `GET /api/apns/push` | `{status,code,session,received,receivedAt,valid,payload,push,error}` | 404 |
| `GET /api/apns/close` | `{status,code,session,message}` | 404 |

