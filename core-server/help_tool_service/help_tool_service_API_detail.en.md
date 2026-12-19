# Help Tool Service API Reference — Telegram Register Companion Service (help_tool_service.go)

Concise English reference for `core-server/help_tool_service/help_tool_service.go`, the post-login companion to the Telegram register service (authkey / tdata / QR / passkey / Telethon login, contacts, group members, SpamBot, 2FA, exports). The heading tree mirrors the Chinese doc (`help_tool_service_API_detail.md`), which remains canonical for full field tables, examples, and edge cases. This service is an independent package (no build tag) listening on `127.0.0.1:8081` by default; it reads `service_config.json` from the working directory and `help_tool_port` overrides the port.

```bash
# Run / build inside the package
cd core-server/help_tool_service
go run .
go build -o help_tool_service.exe .

# Or from the repository root
go build -o .bin/help_tool_service.exe ./core-server/help_tool_service
```

The service has no built-in HTTP auth or TLS. `session`, verification codes, 2FA passwords, authkeys, tdata, and exported sessions are sensitive; never expose it publicly.

## Calling the Service (Direct / via td-tools)

- **Direct**: `http://127.0.0.1:8081` + paths in this doc.
- **Via td-tools backend (default `8000`)**: prefix with `/api/help-tool`; some paths are shortened or renamed:

  | Doc path (direct 8081) | td-tools path (8000) |
  | --- | --- |
  | `/api/desktop/qr/login/start` (`status` / `password` / `cancel` likewise) | `/api/help-tool/desktop/qr/start` (`status` / `password` / `cancel`) |
  | `/api/security/2fa/check` (`set` / `verify` / `status` / `reset` / `reset/cancel` / `recovery/*`) | `/api/help-tool/2fa/check` (drop the `security` segment, same pattern) |
  | `/api/account/passkeys/init` (`register` / `get` / `delete`) | `/api/help-tool/passkeys/init` (`register` / `get` / `delete`) |
  | `/api/account/ttl/get` (`set`) | `/api/help-tool/ttl/get` (`set`) |
  | `/api/account/authorizations/get` (`reset` / `change-settings` / `accept-qr`) | `/api/help-tool/authorizations/get` (`reset` etc.) |
  | `/api/auth/passkey/login/password` | `/api/help-tool/passkey/login/password` |

  - `POST /api/help-tool/passkey/login` is **not a plain proxy**: it wraps `init → sign → finish` using the passkey private key in the request.
  - The proxy adds `tz_offset` for some endpoints; other paths forward as `/api/help-tool/<path without /api>`.
- **Not forwarded under `/api/help-tool` (call `8081` directly)**:
  - `POST /api/tdata/login`
  - `POST /api/tdata/generate`
  - `POST /api/auth/passkey/login/init` / `finish` / `cancel` (single-step calls; `init`/`finish` are wrapped by `/api/help-tool/passkey/login`).
- Use `td-tools/server/main.py` as the source of truth for proxy behavior; this doc describes direct `8081` behavior.

## Endpoint Overview

| Method | Path | Description |
| --- | --- | --- |
| GET | `/ping` | Health check |
| GET | `/api/clients/online` | List all clients |
| GET | `/api/phone/dc` | Guess DC by phone (local mapping, no network) |
| GET | `/api/phone/type` | Phone number type (libphonenumber) |
| GET | `/api/client/close` | Close a client |
| POST | `/api/client/logout` | Log out (`auth.logOut`, revokes authorization) |
| POST | `/api/client/proxy` | Switch network egress (proxy / direct) |
| POST | `/api/user/self` | Get current user |
| POST | `/api/user/by-phone` | Look up user by phone |
| POST | `/api/contacts` | Get contacts |
| POST | `/api/contacts/all` | Get all contacts (ignores hash, same as hash=0) |
| POST | `/api/groups` | Get all groups (basic + supergroups) |
| POST | `/api/groups/members` | Get members of a group (basic / supergroup, filter + paging) |
| POST | `/api/channels` | Get all broadcast channels |
| POST | `/api/spambot/send` | Message @SpamBot |
| POST | `/api/spambot/messages` | Read @SpamBot messages (including buttons) |
| POST | `/api/spambot/callback` | Click an inline callback button on a bot message |
| POST | `/api/client/export/min` | Export minimal JSON (dc/authkey/appid/apphash/phone) |
| POST | `/api/client/export/tdata` | Generate a tdata folder from a desktop client |
| POST | `/api/ios/authkey/login` | iOS authkey login |
| POST | `/api/android/authkey/login` | Android authkey login |
| POST | `/api/desktop/qr/login/start` | Start desktop QR login |
| POST | `/api/desktop/qr/login/status` | Poll QR login status |
| POST | `/api/desktop/qr/login/password` | Submit QR login 2FA password |
| POST | `/api/desktop/qr/login/cancel` | Cancel QR login |
| POST | `/api/tdata/login` | tdata login |
| POST | `/api/tdata/accounts` | List accounts in a tdata directory |
| POST | `/api/tdata/authkey/login` | Authkey login with Desktop AppID/AppHash |
| POST | `/api/min/authkey/login` | Login from minimal JSON (dc/authkey/appid/apphash/phone) |
| POST | `/api/telethon/login` | Telethon session login |
| POST | `/api/platform/resolve` | Resolve platform from appId/appHash |
| POST | `/api/telethon/export` | Export Telethon session from authkey |
| POST | `/api/telethon/export/client` | Export Telethon session from client |
| POST | `/api/telethon/export/client/json` | Export module JSON from client |
| POST | `/api/security/2fa/set` | Set two-step verification |
| POST | `/api/security/2fa/check` | Verify two-step verification |
| POST | `/api/security/2fa/verify` | Check 2FA password only (no new authorization) |
| POST | `/api/security/2fa/status` | Query whether 2FA is enabled (no password) |
| POST | `/api/security/2fa/reset` | Request 2FA reset (7-day cooldown) |
| POST | `/api/security/2fa/reset/cancel` | Cancel pending reset |
| POST | `/api/security/2fa/recovery/request` | Forgot password: send recovery code to email |
| POST | `/api/security/2fa/recovery/check` | Validate recovery code without consuming it |
| POST | `/api/security/2fa/recovery/complete` | Reset or clear 2FA with recovery code |
| POST | `/api/security/2fa/recovery/email` | Read bound recovery email (needs password) |
| POST | `/api/security/2fa/recovery/confirm` | Confirm newly bound recovery email |
| POST | `/api/account/ttl/get` | Get account TTL |
| POST | `/api/account/ttl/set` | Set account TTL |
| POST | `/api/account/authorizations/get` | List authorizations |
| POST | `/api/account/authorizations/reset` | Revoke an authorization |
| POST | `/api/account/authorizations/change-settings` | Update authorization settings |
| POST | `/api/account/authorizations/accept-qr` | Accept a QR login token |
| POST | `/api/account/passkeys/init` | Initialize passkey registration |
| POST | `/api/account/passkeys/register` | Register a passkey |
| POST | `/api/account/passkeys/get` | List passkeys |
| POST | `/api/account/passkeys/delete` | Delete a passkey |
| POST | `/api/auth/passkey/login/init` | Initialize passkey login |
| POST | `/api/auth/passkey/login/finish` | Finish passkey login |
| POST | `/api/auth/passkey/login/password` | Submit 2FA password during passkey login |
| POST | `/api/auth/passkey/login/cancel` | Cancel passkey login |
| POST | `/api/tdata/generate` | Generate tdata (alias `/authkey/export-tdata`) |
| POST | `/api/tdata/merge` | Merge multiple authkeys into one tdata (zip) |

## General Conventions

- POST endpoints use JSON (`Content-Type: application/json`); GET parameters go in the query string.
- Business errors usually keep HTTP `200`; check JSON `status`, `code`, and `message`.
- Common business codes: `400` invalid params, `401` auth failure, `404` session not found, `409` state conflict, `500` internal error, `502` Telegram request failed, `504` timeout.
- Telegram RPC errors include `rpc_code`, `rpc_type`, `rpc_message`, `message`; `FLOOD_WAIT` adds `retry_after_seconds`; retry-limit errors include `type: "retry_limit_reached"` and `retries`.
- **Unified RPC error mapping** (`writeHelpToolTelegramRPCError`), in order:
  1. Context timeout/cancel → `504 type:"timeout"` / `408 type:"canceled"` (no `session` field).
  2. Account state errors → `403` + `blocked: true` + `rpc_type`: `account_banned` (`USER_DEACTIVATED_BAN`), `account_deleted` (`USER_DEACTIVATED`), `account_frozen` (`FROZEN_METHOD_INVALID` / `FROZEN_ACCOUNT`), `phone_banned` (`PHONE_NUMBER_BANNED`).
  3. Auth lost (`telegram.IsAuthLost` / `auth.IsUnauthorized`) → `401 type:"authorization_lost"`.
  4. Retry limit → `502 type:"retry_limit_reached"` + `retries`; `tgerr.Error` → `rpc_code` original, `code` reuses original only for `400–499` else `502`, with `rpc_type`/`rpc_message`/`message` (`rpc_type` fallback), `FLOOD_WAIT` adds `retry_after_seconds`.
  5. **Unrecognized RPC / generic errors** → `code: 502` plus endpoint-specific fixed message; login entry `writeHelpToolAuthKeyLoginError` is the exception: if `tgerr` has non-empty `rpc_type`, returns `401 authkey is not authorized (<RPC_TYPE>)` first.
- Context errors: `context deadline exceeded` → `code: 504`, `type: "timeout"`, `message: "telegram request timeout"`; `context canceled` → `code: 408`, `type: "canceled"`, `message: "telegram request canceled"`.
- Most responses include `Cache-Control: no-store`.
- Device-related login endpoints (authkey / tdata / telethon / passkey / QR) accept optional `tz_offset` (seconds, default `28800`).
- Login success responses may include optional `futureAuthToken` (Base64 `future_auth_token`); treat as optional, never log or display.
- `session` identifiers live in process memory; re-create clients after a restart.

### FLOOD_WAIT and Retries

- **No automatic waiting/retrying**: `FLOOD_WAIT_<seconds>` / `FLOOD_PREMIUM_WAIT_<seconds>` are returned immediately.
- Typical response (HTTP still 200):

```json
{"status":"error","code":420,"rpc_code":420,"rpc_type":"FLOOD_WAIT_30",
 "rpc_message":"FLOOD_WAIT_30","message":"FLOOD_WAIT_30","retry_after_seconds":30}
```

  - `code` reuses original RPC codes for `400–499` (FLOOD usually `420`); others map to `502`.
  - `rpc_type`/`rpc_message` keep the Telegram type (e.g. `FLOOD_WAIT_30`); `retry_after_seconds` is floored (may be `0`; rate-limit `code:429` responses carry it too).
- **Caller responsibility**: wait `retry_after_seconds` (+1–2s) before retrying; do not fire concurrent duplicate requests or switch `session` to bypass limits (per account/auth key; hammering may escalate to `PEER_FLOOD`). Same for `FLOOD_PREMIUM_WAIT`.
- `retry_limit_reached` is transport-level: RPC sent but no MTProto ACK within `RetryInterval` (default 5s) up to `MaxRetries` (configured `1`) — retry later (confirm non-idempotent operations first).
- Exception: `POST /api/client/logout` removes and closes the local session even on `FLOOD_WAIT`/network errors; re-login is required.

## Common Response Templates

**Success**

```json
{
  "status": "success",
  "code": 200
}
```

**Failure**

```json
{
  "status": "error",
  "code": 400,
  "message": "error description"
}
```

RPC errors add `rpc_code`, `rpc_type`, `rpc_message`; `FLOOD_WAIT` adds `retry_after_seconds`. Context errors use `code: 504`/`type:"timeout"` or `code: 408`/`type:"canceled"`.

| code | Meaning |
| --- | --- |
| 400 | Invalid parameters |
| 401 | Authorization failed / wrong password |
| 404 | Session not found |
| 408 | Context canceled |
| 409 | State conflict |
| 500 | Internal error |
| 502 | Telegram request failed |
| 504 | Timeout |

## Quick Start (Authkey Login → Export)

```bash
BASE=http://127.0.0.1:8081

# 1. Authkey login (platform: ios / android / desktop; fields per section)
curl -s -X POST "$BASE/api/ios/authkey/login" -H 'Content-Type: application/json' -d '{
  "session": "ios-demo",
  "authkey": "<512 hex characters>",
  "dc": 2,
  "layer": 206,
  "deviceModel": "iPhone 15 Pro",
  "systemVersion": "17.4.1",
  "appVersion": "12.0",
  "systemLangCode": "en-US",
  "langCode": "en"
}'

# 2. List online clients
curl -s "$BASE/api/clients/online"

# 3. Export minimal JSON (dc/authkey/appid/apphash/phone)
curl -s -X POST "$BASE/api/client/export/min" -H 'Content-Type: application/json' -d '{"session":"ios-demo"}'

# 4. Export Telethon session + JSON
curl -s -X POST "$BASE/api/telethon/export/client/json" -H 'Content-Type: application/json' -d '{"session":"ios-demo"}'
```

---

## 1. Health Check

### `GET /ping`

Liveness check, no parameters. Response: `{"status":"ok"}`. Treat **HTTP 200 + `{"status":"ok"}`** as healthy (the old note claiming 404 is obsolete).

---

## 2. Client Queries and Close

### `GET /api/clients/online`

List authorized clients in the current process. No request parameters.

- **Response**: `status`, `code`, `count`, `clients[]` with `session`, `platform` (`ios`/`android`/`desktop`), `login_type` (`authkey`/`qr`/`tdata`), `phone`, `sessionPath`.

### `GET /api/client/close`

Close and remove a client (desktop QR session or authorized client).

- **Query**: `session` (required).
- **Response (authorized client)**: `status`, `code`, `session`, `phone`, `message`.
- **Response (desktop QR session)**: `status`, `code`, `session`, `state: "closed"`, `message` (no `phone`).
- Errors: `400` missing param, `404` not found, `409` logging in/closing, `502` close failed.

### `POST /api/client/proxy`

Switch a session's network egress at runtime without losing the session or re-logging in.

- **Request**: `session` (required), `proxy` (required; new proxy URL, **empty string = direct**).
- **Response**: `status`, `code`, `session`, `previous`, `proxy`, `applied`, `state` (`ready`/`connecting`/`reconnecting`/`unavailable`), `available`, `pingOk`, `pingError`.
- **Semantics**: new connections use the new egress; disconnected connections reconnect through it; `pingOk=false` is expected (old connection is gone); auth key/session state unaffected; `409 session has no switchable network` if the session has no network object.
- **Reconnect limit**: backoff up to 5s interval with a **1-minute total elapsed cap**, then `unavailable`; `/client/proxy` resets the window.

### `POST /api/client/logout`

Log out the current session (`auth.logOut`); the **auth key becomes invalid on Telegram** and the device disappears from logged-in devices. Unlike `/client/close`, server-side authorization is revoked. The client is removed and closed; `session` becomes invalid.

- **Request**: `session` (required).
- **Response**: `status`, `code`, `session`, `phone`, `loggedOut`, optional `futureAuthToken`.
- Note: even if the RPC fails (network error, `FLOOD_WAIT`), the local client is still removed and closed; re-login is required.

### `GET /api/phone/type`

Parse a phone number with `github.com/nyaruka/phonenumbers` (Go port of libphonenumber).

- **Query**: `phone` (required; E.164, e.g. `+8613800138000`).
- **Response**: `valid`, `possible`, `type`, `countryCode`, `region`, `e164`, `national`, `international`.
- `type`: `FIXED_LINE` / `MOBILE` / `FIXED_LINE_OR_MOBILE` / `TOLL_FREE` / `PREMIUM_RATE` / `SHARED_COST` / `VOIP` / `PERSONAL_NUMBER` / `PAGER` / `UAN` / `VOICEMAIL` / `UNKNOWN`. `FIXED_LINE_OR_MOBILE` means the range cannot distinguish landline from mobile (e.g. US/CN) and does not prove a physical SIM.
- Unparseable input returns `400` with the library error as `message`.

### `GET /api/phone/dc`

Infer the Telegram DC from the phone's country code using a **local mapping table** (no network, no client). Useful before login to pick `dc`.

- **Query**: `phone` (required; `+` optional).
- **Response**: `status`, `code`, `phone`, `dc` (`1`/`2`/`4`/`5`).
- Unmatched phone → HTTP 200 `{status:"error", code:400, phone, message:"unable to determine DC for phone"}`; missing phone → `400 phone is required`. Same mapping as register_service.

### `POST /api/spambot/send`

Message [@SpamBot](https://t.me/spambot) to trigger its account-limit status reply.

- **Request**: `session` (required), `message` (optional; empty/omitted sends `/start`).
- **Response**: `status`, `code`, `botId`, `botUsername`, `text`, `sent`, optional `messageId`.
- Notes: sending creates the dialog if needed; the endpoint does not wait for a reply (call `/api/spambot/messages` after 1–3s); limited accounts may get `FLOOD_WAIT`.

### `POST /api/spambot/messages`

Read recent @SpamBot messages and infer account status.

- **Request**: `session` (required), `limit` (optional, default `20`, max `100`), `offsetId` (optional, `0` first).
- **Response**: `count`, `latestText` (latest message **from the bot**), `spamStatus` (`free`/`limited`/`unknown`, heuristic), `messages[]` (newest first; `id`, `date`, `out`, `text`, optional `buttons[]`, optional `urls[]`).
- `urls[]` also extracts hidden `MessageEntityTextURL` links (e.g. `https://telegram.org/captcha?scope=sbot_frozen&actor=<16 hex>`).
- `buttons[]`: `row`, `col`, `text`, `kind` (`text` reply keyboard / `callback` inline / `url`), optional `data` (base64 callback), `dataText`, `url`, `requiresPassword`.
- Only buttons on the **latest bot message** are valid; reply keyboards (`kind=text`) are session-level and replaced by newer messages.
- `spamStatus` heuristics: `free` matches `no limits are currently applied` / `your account is now free` / `you're free as a bird`; `limited` matches `your account is now limited` / `your account was limited` / `your account was reported` / `i'm very sorry that you`; others → `unknown` (use `latestText` as source of truth).

### `POST /api/spambot/callback`

Click an inline callback button (`kind=callback`) via `messages.getBotCallbackAnswer`.

- **Request**: `session`, `msgId` (required), `data` (optional base64 from `/spambot/messages`) or `dataText` (plain-text shortcut).
- **Response**: `status`, `code`, `msgId`, `answer`, `alert`, optional `url`.

### `POST /api/groups`

Get all groups the account joined: basic groups (`tg.Chat`) and supergroups (`tg.Channel` with `megagroup=true`), aggregated by paging `messages.getDialogs` (up to 500 pages × 100).

- **Request**: `session` (required).
- **Response**: `status`, `code`, `session`, `count`, `groups[]`.
- `groups[]`: `id` (int64), `type` (`group`/`supergroup`), `title`, `username` (empty for basic groups), `creator`, `left`, `deactivated`, `verified`/`scam`/`fake`/`gigagroup` (false for basic groups), `participantsCount`, `date` (Unix seconds).
- Scope is the dialog list only; groups never appearing in dialogs cannot be listed. td-tools path: `POST /api/help-tool/groups`.

### `POST /api/groups/members`

Read members of a group. Basic groups (`group`) use `messages.getFullChat`; supergroups (`supergroup`) use `channels.getParticipants`. Pass `groupId` from `/api/groups`; the service locates the group in dialogs and resolves the supergroup `accessHash` automatically.

- **Request**: `session` (required), `groupId` (int64, required), `filter` (optional, default `recent`), `query` (optional; required for `filter=search`; optional keyword for `banned`/`kicked`/`contacts`; local name/username match for basic groups), `offset` (optional, default `0`), `limit` (optional, default `200`, max `200`).
- **filter values**:
  - `recent` (default): recent/all members — both basic and supergroups.
  - `admins`: creator + admins — basic (local filter) and supergroups.
  - `search`: name/username search (`query` required) — basic (local `firstName`/`lastName`/`username`) and supergroups (`ChannelParticipantsSearch`).
  - `bots`, `contacts`, `banned`, `kicked`: supergroups only; basic groups return `400`.
- **Response**: `status`, `code`, `session`, `groupId`, `type` (`group`/`supergroup`), `filter`, `offset`, `limit`, `count` (`len(members)`), `total` (matching total; supergroup from Telegram `count`, basic after local filtering), `members[]`.
- `members[]`: `userId`, `role` (`owner`/`admin`/`member`/`banned`/`left`); when the user object is present: `firstName`, `lastName`, `username`, `phone`, `bot`, `deleted`, `verified`; optional `inviterId`, `joinedDate`, `rank`, `left`, `promotedBy`, `canEdit`, `self`, `kickedBy`, `viaRequest`.
- **Errors**: `400` missing params / invalid filter / `search` without `query` / broadcast channel target / supergroup-only filter on basic group; `403` blocked account or `ChatParticipantsForbidden` (e.g. no longer a member); `404` session missing or `group not found in dialogs`; `409` logging in/closing; `502` Telegram failure or unexpected response; `504` timeout; FLOOD per general rules.
- td-tools path: `POST /api/help-tool/groups/members`.

### `POST /api/channels`

Get all **broadcast channels** (`tg.Channel` with `broadcast=true`, not supergroups); shares dialog paging with `/api/groups`.

- **Request**: `session` (required).
- **Response**: `status`, `code`, `session`, `count`, `channels[]` (`id`, `type: "channel"`, `title`, `username`, `creator`, `left`, `verified`, `scam`, `fake`, `gigagroup`, `participantsCount`, `date`).
- Errors: `400`, `403`, `404`, `409`, `502`, `504`. td-tools path: `POST /api/help-tool/channels`.

### `POST /api/contacts/all`

Get all contacts (`contacts.getContacts(0)`) without `hash`; identical to `/api/contacts` with `hash=0`.

- **Request**: `session` (required).
- **Response**: same as `/api/contacts`: `status`, `code`, `session`, `notModified`, `count`, `contacts[]`.
- td-tools path: `POST /api/help-tool/contacts/all`.

### `POST /api/contacts`

Get contacts (`contacts.getContacts`); `hash=0` fetches everything.

- **Request**: `session` (required), `hash` (optional int64, `0` first).
- **Response**: `status`, `code`, `session`, `count`, `notModified`, `contacts[]` (`userId`, `mutual`, `firstName`, `lastName`, `username`, `phone`, `bot`, `deleted`, `verified`).
- **Blocked/frozen account errors**: unified `403` + `blocked: true` (applies to all help_tool endpoints via common RPC handling): `account_banned` (`USER_DEACTIVATED_BAN`), `account_deleted` (`USER_DEACTIVATED`), `account_frozen` (`FROZEN_METHOD_INVALID`), `phone_banned` (`PHONE_NUMBER_BANNED`). Revoked sessions (`AUTH_KEY_UNREGISTERED` / `SESSION_REVOKED`) remain `401 authorization_lost`.

### `POST /api/user/by-phone`

Look up a Telegram user by phone (`contacts.resolvePhone`); the number must be registered (not necessarily a contact).

- **Request**: `session`, `phone` (required; normalized to `+<digits>`).
- **Response**: `found`, `phone`, `userId`, `firstName`, `lastName`, `username`, `phoneNumber`, `bot`, `verified`, `premium`, `deleted`, `user` (raw `tg.User`).
- An unregistered number returns `200` + `found:false` (`message: phone is not registered on telegram`), not an error.

### `POST /api/user/self`

Get the signed-in user (`client.Self`).

- **Request**: `session` (required).
- **Response**: `status`, `code`, `session`, `userId`, `phone`, `firstName`, `lastName`, `username`, `user`.
- Errors: `400`, `404`, `401`/`502`/`504`.

### `POST /api/client/export/min`

Export minimal JSON from a logged-in client: `dc`, `authkey`, `appid`, `apphash`, `phone`.

- **Request**: `session` (required).
- **Response**: `{dc, authkey, appid, apphash, phone}`.
- Errors: `400` missing param/no session storage, `404`, `409`, `502`.

### `POST /api/client/export/tdata`

Generate a Telegram Desktop tdata folder from a logged-in **desktop** client (`tdesktop.CreateTData`) and return the zip (Base64).

- **Request**: `session` (required; platform must be `desktop`), `tdataPath` (optional, default `tdata`), `passcode` (optional local password), `format` (optional `modern` default for TDesktop 7.3+ KD2 / `legacy` for < 7.3).
- **Response**: `status`, `code`, `session`, `dc`, `userId`, `tdataPath` (absolute), `format` (`zip`), `size`, `zipBase64`, `zipHex`, `message`.
- Errors: `400` missing/platform not desktop/no storage, `404`, `409`, `502`.

---

## 3. Login

### `POST /api/ios/authkey/login`

Log in an iOS client with an authorized permanent auth key.

- **Request**: `authkey` (512 hex chars), `dc` (positive, supported production DC), `layer` (int), `appVersion`, `deviceModel`, `systemLangCode`, `systemVersion`, `langCode` (required); optional `deviceToken` (32-byte APNS token hex/Base64), `session`, `phone`, `proxy`. `sessionPath` is currently ignored (memory storage).
- **Response**: `status`, `code`, `session`, `dc`, `userId`, `phone`, `firstName`, `lastName`, `username`, `authorized`.
- Errors: `400`, `401` authkey not authorized, `409` session exists/logging in, `502`, `504`.

### `POST /api/android/authkey/login`

Authkey login for Android. Request/response match iOS except `deviceToken` is not needed (generated internally).

### `POST /api/desktop/qr/login/start`

Start desktop QR login.

- **Request**: `session`, `layer`, `appVersion` (required); optional `sessionPath` (absolute path; memory if empty), `dc` (supported production DC if non-zero), `proxy`.
- **Response**: `status`, `code: 202` (HTTP 202 Accepted), `session`, `state: "starting"`.
- Errors: `400` invalid params/`sessionPath`, `409` session exists/logging in/`sessionPath` busy.

### `POST /api/desktop/qr/login/status`

Poll QR login status.

- **Request**: `session` (required).
- **Response**: `status`, `code`, `session`, `state` (`starting`/`awaiting_scan`/`awaiting_2fa`/`authorized`/`failed`/`stopped`/`closing`), `authorized`, `phone` (after auth), `qrUrl` and `expiresAt` (when `awaiting_scan`), optional `futureAuthToken` (when authorized and provided), `message` (on failure), optional `rpc_type`.
- Errors: `400`, `404`, `409`.

### `POST /api/desktop/qr/login/password`

Submit the 2FA password while `state=awaiting_2fa`.

- **Request**: `session`, `password` (required).
- **Response**: `status`, `code`, `session`, `state: "authorized"`, `authorized: true`, `phone`.
- Errors: `400`, `404`, `409` not awaiting 2FA, `502`.

### `POST /api/desktop/qr/login/cancel`

Cancel desktop QR login.

- **Request**: `session` (required).
- **Response**: `status`, `code`, `session`, `state: "closed"`, `message`.
- Errors: `400`, `404`, `409` closing.

### `POST /api/tdata/login`

Load and log in from a Desktop tdata directory.

- **Request**: optional `session` (auto `desktop-tdata-<hex>`), `tdataPath` (fallback `path`, then `tdata`), `path` (alias), `passcode`, `proxy`, `appVersion` (default `5.15.4`), `layer` (default `206`), `accountIdx` (default first), `sessionPath`, `appId` + `appHash` (override AppID/AppHash when both provided).
- **Response**: `status`, `code`, `session`, `dc`, `userId`, `phone`, `firstName`, `lastName`, `username`, `authorized`.
- **Tip**: defaults (`appVersion=5.15.4`, `layer=206`) often yield `Telegram authorization failed` even with a valid authkey; explicitly pass `appVersion: "7.4.4"` and `layer: 233` (see `config_tdata.json`). Not proxied by td-tools; call `8081` directly.
- Errors: `400` invalid/missing account/unsupported DC, `401` authkey rejected, `409`, `502`, `504`.

### `POST /api/tdata/accounts`

Parse a tdata directory and list contained accounts without logging in.

- **Request**: optional `tdataPath` (fallback `path`, then `tdata`), `path` (alias), `passcode` (array of strings tried in order; empty = no passcode).
- **Response**: `status`, `code`, `tdataPath`, `count`, `accounts[]` (`idx`, `userId`, `dc`, `authkey` hex).
- Errors: `400` missing/unreadable/no accounts; wrong passcode (`msg_key mismatch`) → `tdata passcode is incorrect or required`.

### `POST /api/tdata/authkey/login`

Login with authkey using Desktop (tdesktop) AppID/AppHash (`2040` / `b18441a1ff607e10a989891a5462e627`) and desktop device info.

- **Request**: `authkey` (512 hex), `dc` (required); optional `layer` (default `233` = `tg.Layer`), `session`, `phone`, `appVersion` (default `5.15.4`), `proxy`.
- **Tip**: `layer` defaults to `233`, but `appVersion` still defaults to `5.15.4`; explicitly pass `appVersion: "7.4.4"` in practice.
- **Response**: `status`, `code`, `session`, `dc`, `userId`, `phone`, `firstName`, `lastName`, `username`, `authorized`.
- Errors: `400`, `401`, `409`, `502`, `504`.

### `POST /api/min/authkey/login`

Login directly from "minimal JSON" (`/api/client/export/min` output: `dc`, `authkey`, `appid`, `apphash`, `phone`) plus device info. Platform is derived from `appid` (`8`=ios, `4`=android, `2040`=desktop).

- **Request**: `dc`, `authkey` (512 hex), `appid`, `apphash`, `appVersion` (required); optional `phone`, `deviceModel`, `systemVersion`, `deviceToken`, `systemLangCode` (default `en-US`), `langCode` (default `en`), `session`, `layer` (default `206`, **low** — pass `233` to match schema), `proxy`.
- **Response**: `status`, `code`, `session`, `dc`, `userId`, `phone`, `firstName`, `lastName`, `username`, `authorized`.
- Errors: `400`, `401`, `409`, `502`, `504`.

### `POST /api/platform/resolve`

Resolve platform from `appId`/`appHash` (for imports before login).

- **Request**: `appId` and/or `appHash` (at least one).
- **Response**: `status`, `code`, `platform` (`ios`/`android`/`desktop`).
- Built-in credentials: iOS `8` / `7245de8e747a0d6fbe11f7cc14fcc0bb`, Android `4` / `014b35b6184100b085b0d0572f9b5103`, Desktop `2040` / `b18441a1ff607e10a989891a5462e627`. Mismatch or both empty → `400 unknown appId/appHash`.

### `POST /api/telethon/login`

Log in with an existing Telethon session: Base64 of the SQLite `.session` file (`sessionBase64`) or a `StringSession` (`sessionString`).

- **Request**: `platform` (`ios`/`android`/`desktop`), `appVersion`, `layer` (required); `sessionBase64` or `sessionString` (one of them), optional `session`, `proxy`, `phone`, `appId` + `appHash` (override when both), `device`/`deviceModel`, `systemVersion`, `systemLangCode`, `langCode`.
- **Response**: `status`, `code`, `session`, `dc`, `platform`, `userId`, `phone`, `firstName`, `lastName`, `username`, `authorized`.
- **Device fields**: `device`/`deviceModel`/`systemVersion`/`systemLangCode`/`langCode` are accepted without error, but the Telethon session carries its own original device identity; reliably applied fields are `appId`/`appHash` only.
- Errors: `400`, `401` session rejected, `409` duplicate login (same `session` or same Telethon authkey already logged in), `502`, `504`.

---

## 4. Two-Factor Authentication

### `POST /api/security/2fa/set`

Set or change the 2FA password.

- **Request**: `session`, `newPassword` (required); optional `oldPassword` (required if 2FA exists), `hint`, `email` (omitted = keep, `""` = clear, address = bind new email pending confirmation).
- **Response**: `status`, `code`, `session`, `emailApplied` (`false` means email untouched).
- Errors: `400`, `401`, `502`, `504`.

### `POST /api/security/2fa/check`

Verify the 2FA password.

- **Request**: `session`, `password` (required).
- **Response**: `status`, `code`, `session`, `authorized`, `type`, `setupPasswordRequired`, optional `futureAuthToken`.
- Errors: `400`, `401`, `502`.

### `POST /api/security/2fa/verify`

Check only whether the 2FA password is correct, **without creating a new authorization** (unlike `/check`, which completes login and may add an authorization record). Uses `account.getPasswordSettings` SRP proof. Wrong password still returns HTTP 200 with `correct: false`.

- **Request**: `session`, `password` (required).
- **Response**: `status`, `code`, `session`, `hasPassword`, `correct`, `hint`, `hasRecoveryEmail` (when password correct), `message` (only when `hasPassword=false`: `two-factor password is not set`).
- Errors: `400`, `404`, `429` (FLOOD_WAIT), `502`, `504`.

### `POST /api/security/2fa/status`

Check whether 2FA is enabled using `account.getPassword` only — **no password required** (ignored if sent), no SRP, no new authorization; safe to poll.

- **Request**: `session` (required).
- **Response**: `status`, `code`, `session`, `hasPassword` (flag set and SRP params present), `hint`, `hasRecovery`, `hasSecureValues`, `emailUnconfirmedPattern`, `pendingResetDate` (Unix seconds, `0` = none).
- Errors: `404`, `502`, `504`.

### `POST /api/security/2fa/reset`

Request a 2FA password reset. **Telegram imposes a 7-day cooldown**: the first call starts the countdown; call again after `until_date` to actually clear the password.

- **Request**: `session` (required).
- **Response outcomes**:

| Case | status | code | result | Notes |
| --- | --- | --- | --- | --- |
| First request accepted | `pending` | `202` | `requested_wait` | 7-day countdown; call again after `until_date` |
| Called during cooldown | `error` | `429` | `failed_wait` | Cannot re-request; retry after `retry_date` |
| Called after cooldown | `success` | `200` | `ok` | Password cleared; account has no 2FA |

- **Fields**: `status`, `code`, `result`, `now`, `reset_completed` (`ok`), `until_date` / `wait_seconds` / `password_reset_pending` / `can_cancel` (`requested_wait`), `retry_date` / `retry_after_seconds` (`failed_wait`), `message`.
- **Do not poll this endpoint**: once the cooldown ends, calling it deletes the password. Use `/security/2fa/status` (`pendingResetDate`) or store `until_date` locally.
- Errors: `400`, `502`, `504`.

### `POST /api/security/2fa/reset/cancel`

Cancel a pending 2FA password reset (`account.declinePasswordReset`).

- **Request**: `session` (required).
- **Response**: `status`, `code`, `session`, `canceled` (`false` = nothing pending), `message` (`pending password reset canceled` / `no pending password reset to cancel`).
- Note: repeated request/cancel cycles can trigger Telegram cooldowns (`failed_wait` + `retry_date`); do not loop.
- Errors: `400`, `502`, `504`.

### `POST /api/security/2fa/recovery/request`

Forgot-password flow step 1: Telegram sends a recovery code to the bound **recovery email** and returns the masked pattern (e.g. `a***@g***.com`). Requires `hasRecovery=true` from `/security/2fa/status`; otherwise Telegram returns `PASSWORD_RECOVERY_NA` (400). Unlike `reset`, this takes effect immediately but requires mailbox access.

- **Request**: `session` (required).
- **Response**: `status`, `code`, `session`, `emailPattern`, `message`.
- Errors: `400` / `PASSWORD_RECOVERY_NA`, `420`/`429` FLOOD_WAIT with `retry_after_seconds`, `502`, `504`.

### `POST /api/security/2fa/recovery/check`

Validate the email recovery code **without clearing the password or consuming the code**; safe for early user feedback.

- **Request**: `session`, `code` (required).
- **Response**: `status`, `code`, `session`, `valid`.
- Errors: `400` missing `code` / `CODE_INVALID`, `502`, `504`.

### `POST /api/security/2fa/recovery/complete`

Actually reset the 2FA password with the recovery code — **immediate effect**; code is then invalidated. With `newPassword`: sets it (optionally with `hint`). Without `newPassword`: clears 2FA entirely.

- **Request**: `session`, `code` (required); optional `newPassword`, `hint` (only when setting a password), `email` (new recovery email, only with `newPassword`; `""` clears, address binds new).
- **Response**: `status`, `code`, `session`, `reset_completed`, `hasPassword`, `type`, `setupPasswordRequired`, optional `futureAuthToken`.
- Errors: `400` missing `code` / `CODE_INVALID`, `502`, `504`.
- **Flow**: `2fa/status` (check `hasRecovery`) → `recovery/request` → `recovery/check` (optional) → `recovery/complete`.

### `POST /api/security/2fa/recovery/email`

Read the currently bound recovery email (stored in `account.passwordSettings`; requires SRP proof via `password`).

- **Request**: `session`, `password` (required).
- **Response**: `status`, `code`, `session`, `hasPassword`, `hasRecovery`, `email`, `emailUnconfirmedPattern`, `message` (only when `hasPassword=false`).
- Errors: `400`, `401`, `404`, `502`, `504`.
- **After clearing 2FA**: the email is attached to the password record; clearing the password makes `hasRecovery=false` and `recovery/request` returns `PASSWORD_RECOVERY_NA`. Bind explicitly with `email` when setting a new password (`/2fa/set` or `complete`) to restore it.

### `POST /api/security/2fa/recovery/confirm`

Confirm a newly bound recovery email (`account.confirmPasswordEmail`). Before confirmation: `emailUnconfirmedPattern` set, `email` empty; after: `hasRecovery=true`, `email` filled, pattern cleared.

- **Request**: `session`, `code` (required).
- **Response**: `status`, `code`, `session`, `confirmed` (`false` means not applied; usually re-bind needed).
- Errors: `400` missing code / `CODE_INVALID` / `EMAIL_HASH_EXPIRED`, `404`, `502`, `504`.

---

## 5. Account Security Settings

### `POST /api/account/ttl/get`

Get the account self-destruct TTL.

- **Request**: `session` (required).
- **Response**: `status`, `code`, `session`, `days`.

### `POST /api/account/ttl/set`

Set the account self-destruct TTL.

- **Request**: `session`, `days` (required positive int within signed 32-bit range).
- **Response**: `status`, `code`, `session`, `days`.
- Errors: `400`, `502`.

### `POST /api/account/authorizations/get`

List login authorizations for the account.

- **Request**: `session` (required).
- **Response**: `status`, `code`, `session`, `authorizationTtlDays`, `authorizations[]` (`hash` decimal string, `current`, `officialApp`, `passwordPending`, `encryptedRequestsDisabled`, `callRequestsDisabled`, `unconfirmed`, `deviceModel`, `platform`, `systemVersion`, `apiId`, `appName`, `appVersion`, `dateCreated`, `dateActive`, `ip`, `country`, `region`).

### `POST /api/account/authorizations/reset`

Revoke a specific authorization.

- **Request**: `session`, `hash` (required decimal signed 64-bit string).
- **Response**: `status`, `code`, `session`, `hash`, `revoked`.
- Errors: `400`, `502` (`revoked: false` if Telegram didn't confirm).

### `POST /api/account/authorizations/change-settings`

Change settings of a specific authorization.

- **Request**: `session`, `hash` (required); at least one of `confirmed`, `encryptedRequestsDisabled`, `callRequestsDisabled`.
- **Response**: `status`, `code`, `session`, `hash`, `updated`.
- Errors: `400`, `502`.

### `POST /api/account/authorizations/accept-qr`

Accept a QR login token exported by another device (e.g. desktop `tg://login?...`) using an authorized session.

- **Request**: `session` (authorized), `token` (required; `tg://login` URL or base64url token).
- **Response**: `status`, `code`, `session`, `accepted`, `hash`, `deviceModel`, `platform`, `appName`, `appVersion`, `dateCreated`.
- Errors: `400` invalid token, `502`, `504`.

---

## 6. Passkeys

### `POST /api/account/passkeys/init`

Initialize passkey registration and return WebAuthn registration options.

- **Request**: `session` (required).
- **Response**: `status`, `code`, `session`, `options` (includes `publicKey`).
- Errors: `400`, `502`, `504`.

### `POST /api/account/passkeys/register`

Submit passkey registration credentials.

- **Request**: `session` (required), `credential.id`, `credential.rawId`, `credential.response.clientDataJSON` (base64url JSON), `credential.response.attestationObject` (base64url non-empty).
- **Response**: `status`, `code`, `session`, `passkey`.
- Errors: `400`, `502`, `504`.

### `POST /api/account/passkeys/get`

List passkeys.

- **Request**: `session` (required).
- **Response**: `status`, `code`, `session`, `passkeys[]` (`id`, `name`, `date` Unix seconds, optional `softwareEmojiId`, optional `lastUsageDate`).

### `POST /api/account/passkeys/delete`

Delete a passkey.

- **Request**: `session`, `id` (required).
- **Response**: `status`, `code`, `session`, `id`, `deleted`.
- Errors: `400`, `502` (`deleted: false` if not confirmed).

### Passkey Login

Log in with a passkey on an unauthorized connection: init returns WebAuthn assertion options → authenticator creates assertion → finish submits it.

> `auth.initPasskeyLogin` must run on an unauthorized connection; `auth.finishPasskeyLogin` must reach the user's native DC (`user_handle` is `<dc>:<user>`). If it differs from the init DC, re-init with the right `dc` or pass `fromDcId`/`fromAuthKeyId` to finish.

#### `POST /api/auth/passkey/login/init`

- **Request**: `platform` (`ios`/`android`/`desktop`), `appVersion`, `layer` (required); optional `session` (auto `passkey-<hex>`), `dc` (default `2`; **strongly recommended explicitly** — derive from passkey `user.id` base64url `<dc>:<user>`, e.g. `MTo4NjM1MDE1MDc0` → `1:8635015074` → DC 1, or `/api/phone/dc`), `proxy`, `deviceModel` (defaults `iPhone 15 Pro` / `Samsung Galaxy S23`), `systemVersion` (defaults `17.4.1` / `Android 14`), `deviceToken`, `systemLangCode` (default `en-US`), `langCode` (default `en`).
- **Response**: `status`, `code`, `session`, `dc`, `options` (WebAuthn assertion options with `publicKey.challenge`, `user.id`, etc.).
- Why explicit `dc`: `auth.initPasskeyLogin` must run on the account's DC; wrong DC fails or is very slow; finish's `user_handle` also carries `<dc>:<user>`. Priority: explicit `dc` > decode from `passkey.user.id` > `/api/phone/dc`.

#### `POST /api/auth/passkey/login/finish`

- **Request**: `session` (required), `credential.id`, `credential.rawId`, `credential.response.clientDataJSON`, `credential.response.authenticatorData`, `credential.response.signature`, `credential.response.userHandle` (`<dc>:<user>`, base64url-decoded); optional `fromDcId`, `fromAuthKeyId` when the user DC differs from init DC.
- **Response**: `status`, `code`, `session`, `dc`, `platform`, `userId`, `phone`, `firstName`, `lastName`, `username`, `authorized`.
- On success the `session` appears in `/api/clients/online` and can be used for other authenticated endpoints.
- If Telegram returns `SESSION_PASSWORD_NEEDED`: `status: "error"`, `code: 401`, `type: "password_required"`, `session`, `message`; the login session is kept — call `/api/auth/passkey/login/password` with the 2FA password.

#### `POST /api/auth/passkey/login/password`

Verify the 2FA password on a passkey login session (`auth.checkPassword`) after `finishPasskeyLogin` when 2FA is still required.

- **Request**: `session` (passkey login session from init), `password` (required).
- **Response**: `status`, `code`, `session`, `dc`, `platform`, `userId`, `phone`, `firstName`, `lastName`, `username`, `authorized`, optional `futureAuthToken`.
- On success the session moves from passkey logins into `/api/clients/online`. Errors: `400`, `401`, `404`, `502`, `504`.

#### `POST /api/auth/passkey/login/cancel`

- **Request**: `session` (login session ID, required).
- **Response**: `status`, `code`, `session`, `message`.

---

## 7. Telethon Export

### `POST /api/telethon/export`

Export a Telethon SQLite session and companion JSON (Base64) directly from a permanent authkey; no logged-in client required.

- **Request**: `authkey` (512 hex), `dc` (required), `templatePath` (required absolute path to an existing server-side JSON template).
- **Response**: `status`, `code`, `sessionBase64`, `jsonBase64`. Sets `Cache-Control: no-store`, `Pragma: no-cache`.
- Errors: `400`, `500`.

### `POST /api/telethon/export/client`

Export Telethon SQLite session only (no JSON) from a logged-in client using its authkey and DC. Use `/api/telethon/export/client/json` when JSON is needed.

- **Request**: `session` (required).
- **Response**: `status`, `code`, `session`, `sessionBase64`. No-store headers.
- Errors: `400`, `404`, `409`, `502`, `500`.

### `POST /api/telethon/export/client/json`

Generate "module JSON" (JSON only, no SQLite session) from a logged-in client, using its phone, name, AppID/AppHash, platform/device info (`SDK` = login `systemVersion`, `AppVersion` = login `appVersion`, device config fields, device params `TzOffset`/`PerfCat`/`PackageID`/`Installer`).

- **Request**: `session` (required).
- **Response**: `status`, `code`, `session`, `json` (object), `jsonBase64`. The JSON includes `SessionFile`, `Phone`, `AppID`, `AppHash`, `SDK`, `AppVersion`, `Device`, `DeviceModel`, `LangPack`, `SystemLangPack`, `FirstName`, `LastName`, `RegisterTime`, `LastCheckTime`, `DeviceToken`, `LangCode`, `TzOffset`, `PerfCat`, `Avatar`, `PackageID`, `Installer`, `SystemLangCode`, `Email`, `EmailID`, `TwoFA`, `Password`, `Secret`, `authkey`.
- Errors: `400`, `404`, `409`, `502`, `500`.

---

## 8. TData Export and Generation

The following routes are equivalent and share `apiHelpToolExportTData`:

- `POST /api/tdata/generate`
- `POST /api/authkey/export-tdata`

### `POST /api/tdata/generate`

Generate a tdata directory from an authkey and return a zip (Base64).

- **Request**: `dc` (supported production DC), `authkey` (256-byte hex or Base64) required; optional `userId` (`0` = resolve automatically via Telegram), `tdataPath` (default `tdata`), `passcode`, `proxy`, `format` (`modern` default for TDesktop 7.3+ KD2 / `legacy` for < 7.3).
- **Response**: `status`, `code`, `dc`, `userId`, `tdataPath`, `zipBase64`, `message`.
- Errors: `400`, `500`.

### `POST /api/tdata/merge`

Merge multiple authkeys into **one tdata** (multi-account) and return a zip.

- **Request**: `accounts` (array, at least 1) with `accounts[].dc`, `accounts[].userId`, `accounts[].authkey` (256-byte hex); optional `passcode`, `format` (`modern`/`legacy`).
- **Response**: `status`, `code`, `count`, `format` (`zip`), `size`, `zipBase64`, `zipHex`.
- Errors: `400`, `500`.

---

## Appendix: Response Template Quick Reference

Success fields list JSON keys (omitting the common `status`/`code` wrapper); common errors are business `code` values.

| Endpoint | Success fields | Common errors |
| --- | --- | --- |
| `GET /ping` | `{"status":"ok"}` | — |
| `GET /api/clients/online` | `{status,code,count,clients[]}` | — |
| `GET /api/client/close` | `{status,code,session,phone,message}` | 400, 404, 409, 502 |
| `POST /api/client/proxy` | `{status,code,session,previous,proxy,applied,pingOk}` | 400, 404, 409 |
| `POST /api/user/self` | `{status,code,session,userId,phone,firstName,lastName,username,user}` | 400, 404, 409, 502 |
| `POST /api/user/by-phone` | `{status,code,session,phone,found,userId,firstName,lastName,username,bot,verified,premium,deleted}` | 400, 403, 404, 409, 502 |
| `POST /api/contacts` | `{status,code,session,count,notModified,contacts[]}` | 400, 403, 404, 409, 502 |
| `POST /api/contacts/all` | same as `/api/contacts` | 400, 403, 404, 409, 502 |
| `POST /api/groups` | `{status,code,session,count,groups[]}` | 400, 403, 404, 409, 502, 504 |
| `POST /api/groups/members` | `{status,code,session,groupId,type,filter,offset,limit,count,total,members[]}` | 400, 403, 404, 409, 502, 504 |
| `POST /api/channels` | `{status,code,session,count,channels[]}` | 400, 403, 404, 409, 502, 504 |
| `POST /api/spambot/send` | `{status,code,session,botId,botUsername,text,sent,messageId?}` | 400, 403, 404, 409, 502 |
| `POST /api/spambot/messages` | `{status,code,session,botId,count,latestText,spamStatus,messages[]}` | 400, 403, 404, 409, 502 |
| `GET /api/phone/type` | `{status,code,phone,valid,possible,type,countryCode,region,e164,national,international}` | 400 |
| `POST /api/client/export/min` | `{dc,authkey,appid,apphash,phone}` | 400, 404, 409, 502 |
| `POST /api/client/export/tdata` | `{status,code,session,dc,userId,tdataPath,format,size,zipBase64,zipHex,message}` | 400, 404, 409, 502 |
| `POST /api/ios/authkey/login` | `{status,code,session,dc,userId,phone,firstName,lastName,username,authorized}` | 400, 401, 409, 502, 504 |
| `POST /api/android/authkey/login` | same as above | 400, 401, 409, 502, 504 |
| `POST /api/desktop/qr/login/start` | `{status,code,session,state}` | 400, 409, 504 |
| `POST /api/desktop/qr/login/status` | `{status,code,session,state,authorized,phone,qrUrl,expiresAt,message,rpc_type}` | 400, 404, 409 |
| `POST /api/desktop/qr/login/password` | `{status,code,session,state,authorized,phone}` | 400, 404, 409, 502 |
| `POST /api/desktop/qr/login/cancel` | `{status,code,session,message}` | 400, 404, 409 |
| `POST /api/tdata/login` | `{status,code,session,dc,userId,phone,firstName,lastName,username,authorized}` | 400, 404, 409, 502, 504 |
| `POST /api/tdata/accounts` | `{status,code,session,tdataPath,count,accounts}` | 400, 404, 409, 502 |
| `POST /api/tdata/authkey/login` | same as authkey login | 400, 401, 409, 502, 504 |
| `POST /api/min/authkey/login` | same as authkey login | 400, 401, 409, 502, 504 |
| `POST /api/telethon/login` | same as authkey login | 400, 401, 409, 502, 504 |
| `POST /api/telethon/export` | `{status,code,sessionBase64,jsonBase64}` | 400, 500 |
| `POST /api/telethon/export/client` | `{status,code,sessionBase64}` | 400, 404, 409, 502 |
| `POST /api/telethon/export/client/json` | `{status,code,session,json,jsonBase64}` | 400, 404, 409, 502 |
| `POST /api/security/2fa/set` | `{status,code,session,authorized,type,setupPasswordRequired}` | 400, 401, 502, 504 |
| `POST /api/security/2fa/check` | same as above | 400, 401, 502 |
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
| `POST /api/auth/passkey/login/password` | same as above | 400, 401, 404, 502, 504 |
| `POST /api/auth/passkey/login/cancel` | `{status,code,session,message}` | 400, 404 |
| `POST /api/tdata/generate` (alias `/authkey/export-tdata`) | `{status,code,dc,userId,tdataPath,zipBase64,message}` | 400, 500 |
| `POST /api/tdata/merge` | `{status,code,count,format,size,zipBase64,zipHex}` | 400, 500 |
