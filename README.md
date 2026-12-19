# Telegram Auth Manager

**English** | [简体中文](README.zh-CN.md)

A **Telegram register** and account authentication/operations service suite based on [gotd/td](https://github.com/gotd/td). It provides two independent Go HTTP services for Telegram register (phone + verification code), multi-client login, two-step verification, session export, and post-login management of contacts, groups, SpamBot, passkeys, authorized devices, and tdata.

> This repository includes the full gotd codebase (with a few fork fixes) plus the business layer under `core-server/`. For the original gotd documentation see [README.gotd.md](README.gotd.md); the original code is MIT-licensed, see [LICENSE](LICENSE).

## Feature Overview

### `register_service` (default `:8080`)

Telegram register and login flow:

- Create iOS / Android / Web (`api_id 2496`) clients with configurable DC, layer, and device parameters
- Telegram register with phone + verification code: send, submit, and resend codes; submit reCAPTCHA; sign up new accounts
- Email verification codes; expose `auth.sentCodePaymentRequired` payment requirement
- Set/verify two-step verification; confirm recovery email
- Export authkey / SQLite session / minimal JSON (supports in-memory sessions without forced disk persistence)
- Switch network egress at runtime (proxy ↔ direct)

### `help_tool_service` (default `:8081`)

Post-login account operations for accounts created through the Telegram register flow:

- Login methods: iOS / Android authkey, minimal JSON, tdata, Desktop QR, Passkey, Telethon session
- Account info: self, lookup user by phone, contacts (list/all), phone type / DC inference
- Groups and channels: `/api/groups`, `/api/channels`, `/api/groups/members` (basic group / supergroup members, with `recent/admins/search/bots/contacts/banned/kicked` filters and paging)
- SpamBot: send messages, read messages and buttons, click inline callbacks
- Two-step verification: set/verify/reset/recover; Passkey / authorized devices / account TTL management
- Export: minimal JSON, tdata generation/merge, Telethon session
- Switch proxy at runtime and query connection state and availability

### Shared package `core-server/internal/tgcommon`

- Hot-switchable SOCKS5 network egress (`Network` / `NetworkRegistry`)
- Connection state machine (`ready` / `connecting` / `reconnecting` / `unavailable`) with a 1-minute reconnect limit
- Phone country code → Telegram DC mapping (203 entries)
- Unified RPC / context / retry-limit / FLOOD_WAIT error responses

### Modifications to gotd

- `telegram/connect.go`, `telegram/client.go`: `AUTH_KEY_DUPLICATED` distinguishes the login phase (fail fast) from reconnecting an already-ready session (bounded retry, budget of 5)
- `telegram/options.go`, `telegram/internal/manager/create.go`: the layer sent via `invokeWithLayer` may not be newer than the current schema (`tg.Layer`); newer values fall back automatically, preventing newer server-side constructors from breaking decoders such as `messages.getDialogs`
- `session/tdesktop/`: modern tdata writes `key_datas` (with KD2 trailer); reading prefers the official filename, bare `key_data` is legacy-compatible only
- `_schema/` and `tg/`: synced to layer 233, including `auth.sentCodePaymentRequired#d7cef980` and its legacy alias (custom aliases live in `_schema/legacy.tl`, so re-downloading the schema does not lose them)

## Directory Structure

```
.
├── telegram/  session/  mtproto/  tg/     # gotd library and generated code
├── _schema/                                # TL schema sources
└── core-server/
    ├── register_service/       # Registration service (main + tests + API docs)
    ├── help_tool_service/      # Tool service (main + tests + API docs)
    ├── internal/tgcommon/      # Shared logic for both services
    └── telethonsession/        # Telethon session read/write helpers
```

## Requirements

- Go 1.25+
- Optional: SOCKS5 proxy (for reaching Telegram); the services themselves have no other runtime dependencies

## Build

```bash
# From the repository root
go build -o .bin/register_service.exe ./core-server/register_service
go build -o .bin/help_tool_service.exe ./core-server/help_tool_service
```

On Linux / macOS, omit the `.exe` suffix.

## Run

The services read an optional `service_config.json` from the **working directory**, so starting from `core-server/` is recommended:

```bash
cd core-server

# Foreground / background examples
../.bin/register_service.exe   >> register_service.out.log 2>&1
../.bin/help_tool_service.exe  >> help_tool_service.out.log 2>&1
```

Health check: `GET /ping` returns `{"status":"ok"}` (HTTP 200).

### `service_config.json` (optional)

```json
{
  "register_port": 8080,
  "help_tool_port": 8081
}
```

Defaults are `8080` / `8081` when not configured.

## Release Build (GitHub Release)

Standard asset naming: `telegram-auth-manager_<version>_layer<tl_layer>_<os>_<arch>.<ext>`

| Artifact | Example |
| --- | --- |
| Linux amd64 | `telegram-auth-manager_1.0.0_layer233_linux_amd64.tar.gz` |
| Linux arm64 | `telegram-auth-manager_1.0.0_layer233_linux_arm64.tar.gz` |
| Windows amd64 | `telegram-auth-manager_1.0.0_layer233_windows_amd64.zip` |
| Checksums (SHA-256) | `telegram-auth-manager_1.0.0_layer233_checksums.txt` |
| Release notes | `release-notes_1.0.0_layer233.md` |

```bash
# Version argument without leading "v"; TL layer is read from tg/tl_registry_gen.go (const Layer)
./scripts/build-release.sh 1.0.0

# Optional: custom targets / output dir
TARGETS="linux/amd64 windows/amd64" DIST=dist ./scripts/build-release.sh 1.0.0
```

- Each archive contains `register_service` / `help_tool_service` (`.exe` on Windows), `BUILD_INFO.txt` (version, TL layer, os/arch, Go version, build time), `README.md`, `README.zh-CN.md`, and `LICENSE`.
- Suggested release tag: `v1.0.0-layer233`; release title: `v1.0.0 — TL Layer 233`. The layer suffix changes automatically after a schema update (e.g. `v1.1.0-layer237`).
- Default targets: `linux/amd64 linux/arm64 windows/amd64` (static binaries, `CGO_ENABLED=0`); output goes to `dist/`.

## API Documentation

Chinese (full reference):

- [`core-server/register_service/register_service_API_detail.md`](core-server/register_service/register_service_API_detail.md)
- [`core-server/help_tool_service/help_tool_service_API_detail.md`](core-server/help_tool_service/help_tool_service_API_detail.md)

English (concise reference, heading hierarchy matches the Chinese docs):

- [`core-server/register_service/register_service_API_detail.en.md`](core-server/register_service/register_service_API_detail.en.md)
- [`core-server/help_tool_service/help_tool_service_API_detail.en.md`](core-server/help_tool_service/help_tool_service_API_detail.en.md)

The docs cover parameter tables, response fields, error mapping (including `FLOOD_WAIT` retry conventions), and direct vs. forwarded path differences.

## Tests

```bash
# From the repository root
go test ./core-server/register_service ./core-server/help_tool_service ./core-server/internal/tgcommon
```

## Behavior Conventions

- Business errors usually keep HTTP status `200`; check JSON `status` / `code`
- Connection states: `ready` / `connecting` / `reconnecting` / `unavailable`; total reconnect time is capped at 1 minute, after which the session does not recover automatically
- `POST /api/client/proxy` switches a session's network egress in place without affecting the auth key or logged-in devices
- Telegram `FLOOD_WAIT` is not awaited/retried automatically; the response includes `retry_after_seconds` and the caller should wait and retry
- Unrecognized RPC errors fall back to `code: 502` with a fixed endpoint-specific message

## Security and Compliance

- The services have **no built-in authentication or TLS** and listen on `127.0.0.1` by default; do not expose them directly to the public internet
- `session`, verification codes, 2FA passwords, authkeys, tdata, and passkey private keys are sensitive; never log them or commit them to the repository
- Comply with Telegram Terms of Service and local laws; use only with accounts you own or are authorized to manage

## License

[MIT](LICENSE) — original gotd code is copyright Aleksandr Razumov and contributors; modifications in this repository are released under the MIT license as well.

## Use Cases

- Telegram register automation via HTTP API (phone number → verification code → sign up / sign in)
- Telegram register + 2FA setup, recovery email binding, and account security management
- Multi-platform Telegram login (iOS / Android / Web profiles) and session / tdata export
- Contact, group member, channel, and SpamBot inspection for accounts you own or are authorized to manage

## Keywords

telegram register · telegram registration · telegram signup API · telegram login · telegram account manager · MTProto · gotd · Golang

## Community

- Telegram channel: [https://t.me/telehubbbb](https://t.me/telehubbbb)
- GitHub repository: [https://github.com/k1024k/telegram-auth-manager-dashboard](https://github.com/k1024k/telegram-auth-manager-dashboard)
