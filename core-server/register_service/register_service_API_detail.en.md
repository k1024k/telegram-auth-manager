# Core Server API Reference — Telegram Register Service (register_service.go)

Concise English reference for the **Telegram register API** implemented in `core-server/register_service/register_service.go`: phone + verification code registration, reCAPTCHA, email codes, two-step verification, Web/Android/iOS client creation, session export, and APNS. The heading tree mirrors the Chinese doc (`register_service_API_detail.md`), which remains the canonical source for complete field tables, long examples, and edge cases. This service is an independent package (no build tag) listening on `127.0.0.1:8080` by default; it reads `service_config.json` from the working directory and `register_port` overrides the port.

## Calling the Service (Direct / via td-tools)

- **Direct**: `http://127.0.0.1:8080` + paths in this doc (e.g. `GET /api/auth/code`).
- **Via td-tools backend (default `8000`)**: registration routes are prefixed with `/api/register`.
  - `GET /api/auth/code` → `GET /api/register/auth/code`; other paths map to `/api/register/<path without /api>`.
  - **Create client**: call `POST /api/register/client/create` with an extra `platform` field (`ios` / `android` only); the proxy dispatches to `/api/client/<platform>/create`. Web clients use `POST /api/register/client/web/create`.
  - The proxy adds `tz_offset` automatically and, when `persist: true` without `sessionPath`, generates `server/sessions/<phone>.session`.
  - `GET /api/client/closeAll` is exposed as `GET /api/register/clients/close-all`.
- **Not forwarded under `/api/register`**: most `/api/apns/*` routes (only `POST /api/register/device-token` wraps the APNS token flow); call port `8080` directly.
- Always treat `td-tools/server/main.py` as the source of truth for proxy behavior; this doc describes the direct service.

## Endpoint Overview

| Method | Path | Description |
| --- | --- | --- |
| GET | `/ping` | Health check |
| POST | `/api/client/ios/create` | Create an iOS client |
| POST | `/api/client/android/create` | Create an Android client |
| POST | `/api/client/web/create` | Create a Telegram Web client (api_id 2496) |
| POST | `/api/client/proxy` | Switch network egress at runtime (proxy / direct) |
| GET | `/api/client/close` | Close one client |
| GET | `/api/client/closeAll` | Close all clients |
| GET | `/api/clients/online` | List in-process clients |
| GET | `/api/phone/dc` | Guess DC by phone number |
| GET | `/api/user/self` | Get the current user |
| GET | `/api/auth/code` | Send verification code |
| GET | `/api/auth/code/send` | Submit verification code and sign in |
| GET | `/api/auth/code/resend` | Resend verification code |
| POST | `/api/auth/recaptcha` | Submit reCAPTCHA token |
| POST | `/api/auth/signup` | Sign up a new account |
| GET | `/api/auth/email/send` | Send email verification code |
| GET | `/api/auth/email/code` | Submit email verification code |
| POST | `/api/security/2fa/set` | Set two-step verification password |
| POST | `/api/security/2fa/recovery/confirm` | Confirm recovery email (submit email code) |
| POST | `/api/security/2fa/check` | Verify two-step verification password |
| POST | `/api/session/telethon/export` | Export Telethon session + JSON |
| POST | `/api/session/export` | Export authkey + Telethon session + JSON |
| POST | `/api/session/export/min` | Export minimal JSON (legacy path) |
| POST | `/api/client/export/min` | Export minimal JSON (recommended) |
| POST | `/api/apns/client/json` | Create APNS client from certificate JSON |
| POST | `/api/apns/client` | Create APNS client (auto-generated certificate) |
| GET | `/api/apns/push-token` | Get push token |
| GET | `/api/apns/json-cache` | Read cached certificate JSON |
| GET | `/api/apns/push` | Read the latest received push |
| GET | `/api/apns/close` | Close APNS client |

## General Conventions

- POST endpoints take JSON (`Content-Type: application/json`); GET parameters go in the query string.
- Except for `GET /ping` and `GET /api/apns/json-cache`, responses are JSON. HTTP status is usually `200`; business results are carried by `status`, `code`, and optional `message`. Always check `status`.
- Common business codes: `400` invalid params, `401` password/auth failure, `404` session not found, `409` state conflict, `500` internal error, `502` Telegram request failed, `504` connect/auth timeout.
- Telegram RPC errors may include `rpc_code`, `rpc_type`, `rpc_message`; `FLOOD_WAIT` / `FLOOD_PREMIUM_WAIT` additionally include `retry_after_seconds`; retry-limit errors return `type: "retry_limit_reached"` and `retries`.
- **Unified RPC error mapping** (`writeTelegramRPCError` / `tgcommon.WriteTelegramRPCError`), in order:
  1. Retry limit (`rpc.RetryLimitReachedErr`) → `code: 502`, `type: "retry_limit_reached"`, `retries`, `message` (original error).
  2. `context.DeadlineExceeded` / `Canceled` → `504 type:"timeout"` / `408 type:"canceled"`.
  3. `tgerr.Error` → `rpc_code` keeps the original code; `code` reuses it only for `400–499`, otherwise `502`; includes `rpc_type`, `rpc_message`, `message` (falls back to `rpc_type`); `FLOOD_WAIT` adds `retry_after_seconds`; `session` is echoed when provided.
  4. **Unrecognized RPC / generic errors** → `status: "error"`, `code: 502` plus an endpoint-specific fixed message (e.g. `failed to ...`, `Telegram authorization failed`); raw error details are not exposed.
- Context errors: `context deadline exceeded` → `code: 504`, `type: "timeout"`, `message: "telegram request timeout"`; `context canceled` → `code: 408`, `type: "canceled"`, `message: "telegram request canceled"`.
- Client-create endpoints accept optional `tz_offset` (seconds, default `28800`) for `initConnection`.
- `session`, verification codes, passwords, APNS certificates, and authkeys are sensitive; do not expose this service publicly.
- Successful login responses may include optional `futureAuthToken` (Base64 `future_auth_token`); treat it as optional, never log or display it.

### FLOOD_WAIT and Retries

- **The server never sleeps or retries automatically** on `FLOOD_WAIT_<seconds>` / `FLOOD_PREMIUM_WAIT_<seconds>`; errors are returned immediately.
- Typical response (HTTP still 200):

```json
{"status":"error","code":420,"rpc_code":420,"rpc_type":"FLOOD_WAIT_30",
 "rpc_message":"FLOOD_WAIT_30","message":"FLOOD_WAIT_30","retry_after_seconds":30}
```

  - `code` reuses the original RPC code for `400–499` (FLOOD is usually `420`); other codes map to `502`.
  - `retry_after_seconds` is the floor of the parsed wait time (may be `0`; `code:429` rate limits also carry it).
- **Caller responsibility**: wait `retry_after_seconds` (add 1–2s margin) before retrying; do not fire concurrent duplicate requests or switch `session` to bypass limits (limits are per account/auth key; hammering may escalate to `PEER_FLOOD`).
- Do not confuse `retry_limit_reached` with rate limiting: `{"status":"error","code":502,"type":"retry_limit_reached","retries":<n>}` means no MTProto ACK arrived within `RetryInterval` (default 5s) up to `MaxRetries` (configured to `1`) — a transport issue; retry later (confirm non-idempotent requests first).
- Exception: `POST /api/client/logout` still removes and closes the local session even on `FLOOD_WAIT`/network error; re-login is required.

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

Telegram RPC errors add `rpc_code`, `rpc_type`, `rpc_message`; `FLOOD_WAIT` adds `retry_after_seconds`. Context errors use `code: 504`/`type: "timeout"` or `code: 408`/`type: "canceled"`.

| code | Meaning |
| --- | --- |
| 400 | Invalid parameters |
| 401 | Password required / authorization failed |
| 404 | Session not found |
| 408 | Context canceled |
| 409 | State conflict |
| 500 | Internal error |
| 502 | Telegram request failed |
| 504 | Timeout |

## Quick Start (Phone + Verification Code)

```bash
BASE=http://127.0.0.1:8080

# 1. Create a client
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

# 2. Send verification code (returns sent_type)
curl -s "$BASE/api/auth/code?session=ios-demo&phone=%2B8613800000000"

# 3. Submit verification code (returns user info on success)
curl -s "$BASE/api/auth/code/send?session=ios-demo&code=12345"
```

- `type: "signup_required"` → call `POST /api/auth/signup` with `firstName`/`lastName`.
- `type: "password_required"` → call `POST /api/security/2fa/check` with `password`.
- Success → reuse the same `session` or export via `/api/session/export`.

---

## 1. Health Check

### `GET /ping`

Liveness check, no parameters.

**Response**: `{"status":"ok"}` (`status` is always `ok`).

---

## 2. Telegram Clients

### `POST /api/client/ios/create`

Create and connect an iOS client; does not guarantee an authenticated account.

- **Request**: `dc` (int, required), `layer` (int, required), `deviceToken` (string, required; 32-byte APNS token in hex or Base64), `logoutTokens` ([]string, optional; Base64 or `0x` hex, max 8, invalid values rejected with 400 before creation), `appVersion`, `deviceModel`, `systemLangCode`, `systemVersion`, `langCode` (strings, required), `session` (optional; auto-generated with `ios-`/`android-` prefix + 24 hex chars), `sessionPath` (optional; memory storage when empty), `phone` (optional), `proxy` (optional SOCKS5 URL, e.g. `socks5://127.0.0.1:1080`).
- **Response**: `status`, `code`, `session`, `sessionPath`, `dc`.
- **Notes**: Same `session` replaces the old client. Errors: invalid params/proxy, connect failure, 45s connect timeout (`504`). If fetching the nearest DC returns FLOOD_WAIT, the error includes the created `session`.

### `POST /api/client/web/create`

Create a Telegram Web client (`api_id = 2496`, `api_hash = 8da85b0d5bfe62527e5b244c209159c3`). Only `dc` is required; the rest default to the live web values:

| Param | Default | Notes |
| --- | --- | --- |
| `dc` | — | **Required** |
| `layer` | `233` | Matches current schema |
| `appVersion` | `2.3 K` | `App.version` (`2.3`) + space + platform suffix (`K`) |
| `deviceModel` | Chrome UA | Live value: `navigator.userAgent` (Chrome 131 on Windows 10) |
| `systemVersion` | `Win32` | `navigator.platform` |
| `systemLangCode` | `en-US` | |
| `langCode` | `en` | |
| `logoutTokens` / `phone` / `sessionPath` / `proxy` | optional | Same as Android |
| `deviceToken` | — | Not applicable; ignored |

- **Response**: same as AndroidX plus `platform`, `layer`, `appVersion` (example: `{"status":"success","session":"web-ff7552045b981a835d725a20","dc":1,"platform":"web","layer":233,"appVersion":"2.3 K"}`).
- **Differences**: session prefix `web-`, `platform: "web"`, `langPack: "webk"`, initConnection params only carry `tz_offset`, `code_settings` only includes `logout_tokens`.
- `/client/export/min` returns `appid: 2496` with the matching `apphash`. Transport is still TCP, not WebSocket.

### `POST /api/client/android/create`

Create and connect an Android client. Request/response match the iOS endpoint except `deviceToken` is not required (generated internally).

- **Request**: `dc`, `layer`, `appVersion`, `deviceModel`, `systemLangCode`, `systemVersion`, `langCode` (required); `logoutTokens`, `session`, `sessionPath`, `phone`, `proxy` (optional).
- **Response**: same as iOS create.
- **`code_settings` platform differences**: iOS supports `logoutTokens`, `allow_firebase`, `allow_missed_call`/`allow_app_hash`, APNS token; Android supports `logoutTokens` and `allow_firebase` only.

### `POST /api/client/proxy`

Switch the network egress of a session at runtime without losing the session or re-logging in.

- **Request**: `session` (string, required), `proxy` (string, required; new proxy URL, **empty string switches back to direct**).
- **Response**: `status`, `code`, `session`, `previous`, `proxy`, `applied`, `state` (`ready`/`connecting`/`reconnecting`/`unavailable`), `available` (bool), `pingOk`, `pingError`.
- **Semantics**: egress is read at dial time, so new connections use the new proxy and background reconnects do too; `pingOk=false` is expected because the old connection is gone; auth key/DC/authorization are unaffected; sessions without a switchable network return `409 session has no switchable network`.
- **Reconnect limit**: exponential backoff (max 5s interval) with a **1-minute total elapsed limit**; after that the session enters `unavailable`. Calling `/client/proxy` resets the window (`connecting`), giving reconnection another chance.

### `GET /api/client/close`

Close and remove a Telegram client (does not log out the account).

- **Query**: `session` (required).
- **Response**: `status`, `code`, `session`, `phone`, `message`.

### `GET /api/client/closeAll`

Close and remove all Telegram clients in the process.

- **Request**: none.
- **Response**: `status`, `code`, `count`, `closed`, `clients[]` (`session`, optional `phone`, optional `error`), `message`. One failure does not stop the rest.

### `GET /api/clients/online`

List clients registered in the process (no extra Telegram query).

- **Request**: none.
- **Response**: `status`, `code`, `count`, `clients[]` with `session`, `platform` (`ios`/`android`/`web`), `create` (Unix seconds), `phone`, `last_action`, `authorized`.
- `authorized` becomes `true` after a successful `2fa/check`, `auth/signup`, `auth/code/send`, or `2fa/set`; it resets to `false` when a new auth round starts. It is an in-process marker, not a live network check, and resets when the client is recreated.
- `last_action` values: `create`, `authkey_login`, `send_code`, `recaptcha`, `resend_code`, `sign_in`, `sign_up`, `set_2fa`, `check_2fa`, `send_email_code`, `verify_email_code`.

### `GET /api/phone/dc`

Guess the data center by built-in country-code mapping (not an account lookup).

- **Query**: `phone` (required).
- **Response**: `status`, `code`, `phone`, `dc`. Unmatched numbers return `400`.

### `GET /api/user/self`

Get the current logged-in user.

- **Query**: `session` (required).
- **Response**: `status`, `code`, `session`, `user` (Telegram user object).

---

## 3. Verification Codes and Login

The endpoints below require an existing Telegram `session`; `phone_code_hash` is stored server-side.

### `GET /api/auth/code`

Request a verification code and store `phone` in the session.

- **Query**: `session` (required), `phone` (required).
- **Response**: `status`, `code`, `session`, `phone`, `type`, `phone_code_hash`, `timeout`, optional `sent_type` and `next_type`.
- `sent_type` / `next_type`: `AppSMS`, `SMS`, `Call`, `FlashCall`, `MissedCall`, `FragmentSMS`, `EmailCode`, `EmailRequired`, `EmailVerifiedLogin`, `PaymentRequired`, `Success`, raw `auth.sentCodeType*`, or `unknown`.
- If reCAPTCHA is required, the response is `status: "error"`, `code: 200` with `action`, `key_id`, `type`, `recaptcha_type`, `recaptcha_key_id`, `message`; call `/api/auth/recaptcha` next.

### `POST /api/auth/recaptcha`

Submit the reCAPTCHA token and request the code.

- **Request** (JSON body; empty fields fall back to query params): `session`, `token` (both required).
- **Response**: same as `/api/auth/code` (`phone`, `type`, `phone_code_hash`, `timeout`, `sent_type`, `next_type`).
- **Account already has 2FA**: `SESSION_PASSWORD_NEEDED` returns `status: "error"`, `code: 401`, `type: "password_required"`, `session`, `phone`, `message` — call `/api/security/2fa/check` instead of retrying as 502 or solving reCAPTCHA again; `last_action` becomes `recaptcha_password_required`.

### `GET /api/auth/code/resend`

Resend the verification code. The session must already have `phone` and `phone_code_hash`.

- **Query**: `session` (required).
- **Response**: same as the normal `/api/auth/code` response.

### `GET /api/auth/code/send`

Despite the path name, this **submits the code and signs in**.

- **Query**: `session`, `code` (both required).
- **Response**: `status`, `code`, `session`, `authorized`, `type`, `setupPasswordRequired`, optional `futureAuthToken`, and on success `userId`, `phone`, `firstName`, `lastName`, `username`, `user`.
- `type: "signup_required"` means the code passed but the phone is unregistered — call `POST /api/auth/signup` with `firstName`/`lastName` (not an error).
- `code: 401`, `type: "password_required"`, `authorized: false` means 2FA password is needed.
- On success `phone_code_hash` is cleared.

### `POST /api/auth/signup`

Sign up a new account.

- **Request**: `session` (required), `firstName` (required, non-blank), `lastName` (optional).
- **Response**: same as a successful code sign-in; clears `phone_code_hash`.

### `GET /api/auth/email/send`

Request an email verification code.

- **Query**: `session`, `email` (both required).
- **Response**: `status`, `code`, `session`, `email`, `email_pattern`, `length`.

### `GET /api/auth/email/code`

Submit the email verification code.

- **Query**: `session`, `code` (both required).
- **Response**: `status`, `code`, `session`, optional `email`, `type`, `phone_code_hash`, `timeout`, `sent_type`, `next_type`. Paid-code responses may also include `store_product`, `support_email_address`, `support_email_subject`, `premium_days`, `currency`, `amount`.
- RPC errors include `rpc_code`, `rpc_type`, `rpc_message`, `message` (e.g. `EMAIL_NOT_ALLOWED` with `code: 400`).

---

## 4. Two-Factor Authentication

### `POST /api/security/2fa/set`

Set or change the two-step verification password.

- **Request**: `session` (required), `newPassword` (required), optional `oldPassword` (required when 2FA already exists), `hint`, `email` (omitted = keep existing; `""` = clear; address = bind new email, pending until confirmed).
- **Response**: `status`, `code`, `session`, `emailApplied`, optional `emailUnconfirmedPattern`, optional `hasRecovery`.
- Errors: missing old password → `400`; wrong password → `401` or Telegram RPC error.

### `POST /api/security/2fa/recovery/confirm`

Confirm a newly bound recovery email with the code sent by Telegram. Until confirmed the address only appears as `emailUnconfirmedPattern`.

- **Request**: `session`, `code` (both required).
- **Response**: `status`, `code`, `session`, `confirmed`.
- Errors: `400` missing param, `404` session not found, `502` Telegram error.

### `POST /api/security/2fa/check`

Verify the 2FA password and complete authorization.

- **Request**: `session`, `password` (both required).
- **Response**: `status`, `code`, `session`, `authorized`, `type`, `setupPasswordRequired`, optional `futureAuthToken`, and on success `userId`, `phone`, `firstName`, `lastName`, `username`, `user`. Clears `phone_code_hash`.

---

## 5. Telethon Export

### `POST /api/session/telethon/export`

Export a Telethon SQLite session and its companion JSON (Base64).

- **Request**: `session` (required).
- **Response**: `status`, `code`, `sessionBase64`, `jsonBase64`.
- Reads the client's session storage: file when `sessionPath` is set, in-memory `StorageMemory` otherwise. Requires an authorized session. Errors: session missing/unauthorized, session changed during export (`409`), invalid auth key. Sets `Cache-Control: no-store`, `Pragma: no-cache`.

### `POST /api/session/export`

One-shot export of **authkey + Telethon SQLite session + companion JSON** (Base64).

- **Request**: `session` (required).
- **Response**: `status`, `code`, `session`, `dc`, `userId`, `phone`, `authkey` (512 hex chars), `sessionBase64`, `jsonBase64`. Same storage/caching rules and errors as above.

### `POST /api/session/export/min` (Legacy Path)

Use `POST /api/client/export/min` instead; behavior is identical. This path is kept for compatibility.

- **Request**: `session` (required, authorized; memory storage is fine).
- **Response**: `dc`, `authkey`, `appid`, `apphash`, `phone`. `appid`/`apphash` depend on platform: ios → `8` / `7245de8e747a0d6fbe11f7cc14fcc0bb`; android → `4` / `014b35b6184100b085b0d0572f9b5103`.

---

## 6. APNS

Optional `proxy` in APNS requests is a JSON object `{host, port, user, password}` (not a proxy URL string like Telegram endpoints).

### `POST /api/apns/client/json`

Create and connect an APNS client from certificate JSON.

- **Request**: `session` (required), `json` (required; certificate JSON object or a string containing that JSON, with Base64 `cert` and `key`), optional `proxy` object.
- **Response**: `status`, `code`, `session`. Same `session` replaces the old client.
- **Certificate JSON template**:

```json
{
  "cert": "LS0tLS1CRUdJTiBDRVJUSUZJQ0FURS0tLS0t...（Base64 of PEM certificate）",
  "key": "LS0tLS1CRUdJTiBSU0EgUFJJVkFURSBLRVktLS0tLQ...（Base64 of PEM private key）"
}
```

- `cert`: standard Base64 of the PEM certificate (`-----BEGIN CERTIFICATE-----`…); raw Base64 DER is also accepted. Extra data after a PEM block yields `证书包含多余数据`.
- `key`: standard Base64 of a **PKCS#1** RSA private key PEM (`-----BEGIN RSA PRIVATE KEY-----`…); PKCS#8 (`BEGIN PRIVATE KEY`) is not supported.
- Only `cert` and `key` are read; other fields are ignored. `json` may be the object itself or a stringified JSON object.
- After `POST /api/apns/client` auto-generates a certificate, `GET /api/apns/json-cache` returns the same structure to reuse here.
- Business `code` comes from APNS client error codes: `1` parse/connect/empty-param failure, `2` failed to obtain server address, `6` TLS handshake failure.

### `POST /api/apns/client`

Create and connect an APNS client with an auto-generated certificate (no certificate JSON).

- **Request**: `session` (required), optional `proxy` object.
- **Response**: same as `/api/apns/client/json`.

### `GET /api/apns/push-token`

Get the push token for the APNS client.

- **Query**: `session` (required), `appName` (optional; not validated).
- **Response**: `status`, `code`, `token` (standard Base64). `404` if session missing; `502` on failure.

### `GET /api/apns/json-cache`

Return the cached certificate JSON as raw JSON (not wrapped in `status`/`code`).

- **Query**: `session` (required).
- **Response**: `Content-Type: application/json; charset=utf-8` with the cached JSON (contains the private key — sensitive). If absent, HTTP 200 with `{"status":404,"code":404,"message":"APNS JSON cache not found"}`.

### `GET /api/apns/push`

Read the latest push received by the APNS client (to verify payload handling).

- **Query**: `session` (required).
- **Response**: `status`, `code`, `session`, `received`; when received: `receivedAt` (RFC3339), `valid`, `payload` (raw JSON string), `push` (parsed `NotificationPayload`, when `valid=true`), `error` (when `valid=false`; resolution failure). `404` if session missing; `received=false` when nothing has arrived yet.
- `push` example:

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

Close and remove the APNS client. Session is removed before closing.

- **Query**: `session` (required).
- **Response**: `status`, `code`, `session`, `message`. `404` if session missing.

---

## 7. APNS Validity Test (Python Script)

The Chinese doc (§7) contains the full ready-to-run Python script. It is language-neutral; copy the code block from `register_service_API_detail.md` into `apns_push_test.py`. Workflow:

1. `POST /api/apns/client` (auto-generated certificate) or `POST /api/apns/client/json` (reuse certificate JSON).
2. `GET /api/apns/push-token?session=...&appName=me.fin.bark`, decode Base64 to a 64-char hex token.
3. `POST https://api.day.app/register` with the hex token to get a Bark `device_key` (or set `BARK_DEVICE_KEY`).
4. Send a notification via Bark `POST /push`.
5. Poll `GET /api/apns/push?session=...` until `received: true` with a parsed `push`.

Environment variables: `REGISTER_BASE_URL` (default `http://127.0.0.1:8080`), `BARK_BASE_URL` (default `https://api.day.app`), `BARK_PROXY`, `BARK_DEVICE_KEY`, `APNS_CERT_JSON` (empty = auto-generate; set e.g. `cert.json` to reuse). Requires `pip install requests`.

Pass criteria: token obtained and Bark registration succeeds (APNS connection/certificate/token valid); polling returns `received: true` and `valid: true` (push channel works). On connect failures inspect business `code` (`1`/`2`/`6`) and `message`. If Bark succeeds but no push arrives, check `appName` (`me.fin.bark`), Bark account login, and notification permissions.

---

## Appendix: Response Template Quick Reference

Success fields list JSON keys (omitting the common `status`/`code` wrapper); common errors are business `code` values.

| Endpoint | Success fields | Common errors |
| --- | --- | --- |
| `GET /ping` | `{"status":"ok"}` | — |
| `POST /api/client/ios/create` | `{status,code,session,sessionPath,dc}` | 400, 502, 504 |
| `POST /api/client/android/create` | same as above | 400, 502, 504 |
| `POST /api/client/web/create` | same as above (session prefix `web-`) | 400, 502, 504 |
| `POST /api/client/proxy` | `{status,code,session,previous,proxy,applied,pingOk}` | 400, 404, 409 |
| `GET /api/client/close` | `{status,code,session,phone,message}` | 400, 404, 409, 502 |
| `GET /api/client/closeAll` | `{status,code,count,closed,clients[],message}` | — |
| `GET /api/clients/online` | `{status,code,count,clients[]}` | — |
| `GET /api/phone/dc` | `{status,code,phone,dc}` | 400 |
| `GET /api/user/self` | `{status,code,session,userId,phone,firstName,lastName,username,user}` | 400, 404, 409, 502 |
| `GET /api/auth/code` | `{status,code,session,phone,type,phone_code_hash,timeout,sent_type,next_type}` | 400, 404, 502, 504 |
| `POST /api/auth/recaptcha` | same as above | 400, 404, 502, 504 |
| `GET /api/auth/code/resend` | same as above | 400, 404, 502, 504 |
| `GET /api/auth/code/send` | `{status,code,session,authorized,type,setupPasswordRequired,userId,phone,firstName,lastName,username,user,futureAuthToken?}` | 400, 401, 409, 502, 504 |
| `POST /api/auth/signup` | same as `/auth/code/send` (`futureAuthToken?`) | 400, 404, 502, 504 |
| `GET /api/auth/email/send` | `{status,code,session,email,email_pattern,length}` | 400, 404, 502, 504 |
| `GET /api/auth/email/code` | `{status,code,session,email,type,phone_code_hash,timeout,sent_type,next_type,...}` | 400, 404, 502, 504 |
| `POST /api/security/2fa/set` | `{status,code,session,emailApplied,emailUnconfirmedPattern?,hasRecovery?}` | 400, 401, 502, 504 |
| `POST /api/security/2fa/recovery/confirm` | `{status,code,session,confirmed}` | 400, 404, 502 |
| `POST /api/security/2fa/check` | `{status,code,session,authorized,type,setupPasswordRequired,userId,phone,firstName,lastName,username,user,futureAuthToken?}` | 400, 401, 502, 504 |
| `POST /api/session/telethon/export` | `{status,code,sessionBase64,jsonBase64}` | 400, 404, 409, 502 |
| `POST /api/session/export` | `{status,code,session,dc,userId,phone,authkey,sessionBase64,jsonBase64}` | 400, 404, 409, 502 |
| `POST /api/session/export/min` | `{dc,authkey,appid,apphash,phone}` (legacy) | 400, 404, 502 |
| `POST /api/client/export/min` | same as above (recommended) | 400, 404, 502 |
| `POST /api/apns/client/json` | `{status,code,session}` | 400, 502 |
| `POST /api/apns/client` | `{status,code,session}` | 400, 502 |
| `GET /api/apns/push-token` | `{status,code,token}` | 404, 502 |
| `GET /api/apns/json-cache` | raw certificate JSON | 404 |
| `GET /api/apns/push` | `{status,code,session,received,receivedAt,valid,payload,push,error}` | 404 |
| `GET /api/apns/close` | `{status,code,session,message}` | 404 |
