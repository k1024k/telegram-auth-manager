# Telegram Auth Manager

[English](README.md) | **简体中文**

基于 [gotd/td](https://github.com/gotd/td) 的 Telegram 账号认证与运维服务集合：提供两个独立的 Go HTTP 服务，覆盖发码注册、多端登录、两步验证、会话导出，以及登录后的联系人/群组/SpamBot/Passkey/授权设备管理与 tdata 处理。

> 本仓库包含 gotd 的完整代码（含少量 fork 修复）与业务层 `core-server/`。gotd 原始说明见 [README.gotd.md](README.gotd.md)；原始代码基于 MIT 协议，详见 [LICENSE](LICENSE)。

## 功能概览

### `register_service`（默认 `:8080`）

注册与登录链路：

- 创建 iOS / Android / Web（`api_id 2496`）客户端，支持指定 DC、layer、设备参数
- 发送验证码、提交验证码、重发、提交 reCAPTCHA、注册新账号
- 邮箱验证码、`auth.sentCodePaymentRequired` 付费判定透出
- 设置/校验两步验证、确认找回邮箱
- 导出 authkey / SQLite session / 最简 JSON（支持内存会话，不强制落盘）
- 运行时切换网络出口（代理 ↔ 直连）

### `help_tool_service`（默认 `:8081`）

登录后的账号操作：

- 登录方式：iOS / Android authkey、最简 JSON、tdata、Desktop QR、Passkey、Telethon session
- 账号信息：self、按手机号查用户、联系人（列表/全量）、号码类型/DC 推断
- 群组与频道：`/api/groups`、`/api/channels`、`/api/groups/members`（普通群 / 超级群成员，支持 `recent/admins/search/bots/contacts/banned/kicked` 过滤与分页）
- SpamBot：发消息、读消息与按钮、点击 inline 回调
- 两步验证：设置/校验/重置/找回、Passkey/授权设备/账号 TTL 管理
- 导出：最简 JSON、tdata 生成/合并、Telethon session
- 运行时切换代理，查询连接状态与可用性

### 公共包 `core-server/internal/tgcommon`

- 可热切换的 SOCKS5 网络出口（`Network` / `NetworkRegistry`）
- 连接状态机（`ready` / `connecting` / `reconnecting` / `unavailable`）与 1 分钟重连上限
- 手机号国家码 → Telegram DC 映射（203 条）
- 统一的 RPC / context / 重试上限 / FLOOD_WAIT 错误响应

### 对 gotd 的修改

- `telegram/connect.go`、`telegram/client.go`：`AUTH_KEY_DUPLICATED` 区分登录阶段（快速失败）与已就绪会话重连（有限重试，5 次预算）
- `telegram/options.go`、`telegram/internal/manager/create.go`：`invokeWithLayer` 的 layer 不允许高于当前 schema（`tg.Layer`），高于时自动回落，避免服务器按更新层返回导致 `messages.getDialogs` 等解码失败
- `session/tdesktop/`：modern 格式 tdata 写入 `key_datas`（带 KD2 trailer），读取优先官方文件名，裸 `key_data` 仅兼容旧产物
- `_schema/` 与 `tg/`：同步到 layer 233，包含 `auth.sentCodePaymentRequired#d7cef980` 及 legacy 别名（自定义别名放在 `_schema/legacy.tl`，重新下载 schema 不会丢失）

## 目录结构

```
.
├── telegram/  session/  mtproto/  tg/     # gotd 库与生成代码
├── _schema/                                # TL schema 源文件
└── core-server/
    ├── register_service/       # 注册服务（main + 测试 + 接口文档）
    ├── help_tool_service/      # 工具服务（main + 测试 + 接口文档）
    ├── internal/tgcommon/      # 两服务共用逻辑
    └── telethonsession/        # Telethon session 读写辅助
```

## 环境

- Go 1.25+
- 可选：SOCKS5 代理（用于访问 Telegram）；服务本身无需其他运行时依赖

## 构建

```bash
# 在仓库根目录
go build -o .bin/register_service.exe ./core-server/register_service
go build -o .bin/help_tool_service.exe ./core-server/help_tool_service
```

Linux / macOS 将 `.exe` 后缀去掉即可。

## 运行

服务会读取**工作目录**下的 `service_config.json`（可选），因此建议从 `core-server/` 启动：

```bash
cd core-server

# 前台 / 后台运行示例
../.bin/register_service.exe   >> register_service.out.log 2>&1
../.bin/help_tool_service.exe  >> help_tool_service.out.log 2>&1
```

健康检查：`GET /ping` 返回 `{"status":"ok"}`（HTTP 200）。

### `service_config.json`（可选）

```json
{
  "register_port": 8080,
  "help_tool_port": 8081
}
```

未配置时使用默认端口 `8080` / `8081`。

## 发布构建（GitHub Release）

产物统一命名：`telegram-auth-manager_<version>_layer<tl_layer>_<os>_<arch>.<ext>`

| 产物 | 示例 |
| --- | --- |
| Linux amd64 | `telegram-auth-manager_1.0.0_layer233_linux_amd64.tar.gz` |
| Linux arm64 | `telegram-auth-manager_1.0.0_layer233_linux_arm64.tar.gz` |
| Windows amd64 | `telegram-auth-manager_1.0.0_layer233_windows_amd64.zip` |
| 校验和（SHA-256） | `telegram-auth-manager_1.0.0_layer233_checksums.txt` |
| Release Notes | `release-notes_1.0.0_layer233.md` |

```bash
# 版本号不带 v；TL layer 自动从 tg/tl_registry_gen.go 的 const Layer 读取
./scripts/build-release.sh 1.0.0

# 可选：自定义目标平台 / 输出目录
TARGETS="linux/amd64 windows/amd64" DIST=dist ./scripts/build-release.sh 1.0.0
```

- 每个归档包含 `register_service` / `help_tool_service`（Windows 下带 `.exe`）、`BUILD_INFO.txt`（版本、TL layer、os/arch、Go 版本、构建时间）、`README.md`、`README.zh-CN.md`、`LICENSE`。
- 建议 Release tag：`v1.0.0-layer233`；标题：`v1.0.0 — TL Layer 233`。更新 schema 后 layer 后缀自动变化（如 `v1.1.0-layer237`）。
- 默认目标：`linux/amd64 linux/arm64 windows/amd64`（`CGO_ENABLED=0` 静态二进制）；产物输出到 `dist/`。

## 接口文档

中文（完整参考）：

- [`core-server/register_service/register_service_API_detail.md`](core-server/register_service/register_service_API_detail.md)
- [`core-server/help_tool_service/help_tool_service_API_detail.md`](core-server/help_tool_service/help_tool_service_API_detail.md)

English（concise reference，标题层级与中文版一致）：

- [`core-server/register_service/register_service_API_detail.en.md`](core-server/register_service/register_service_API_detail.en.md)
- [`core-server/help_tool_service/help_tool_service_API_detail.en.md`](core-server/help_tool_service/help_tool_service_API_detail.en.md)

文档包含参数表、响应字段、错误映射（含 `FLOOD_WAIT` 重试约定）以及直连 / 经转发层的路径差异。

## 测试

```bash
# 在仓库根目录
go test ./core-server/register_service ./core-server/help_tool_service ./core-server/internal/tgcommon
```

## 行为约定

- 业务错误的 HTTP 状态码通常仍为 `200`，需检查 JSON 中的 `status` / `code`
- 连接状态：`ready` / `connecting` / `reconnecting` / `unavailable`；断线重连总时长上限 1 分钟，超时后不再自动恢复
- `POST /api/client/proxy` 可原地切换会话网络出口，不影响 auth key 与已登录设备
- Telegram `FLOOD_WAIT` 不会被服务端自动等待重试，直接返回 `retry_after_seconds`，由调用方等待后重试
- 未识别的 RPC 统一兜底为 `code: 502` + 接口固定文案

## 安全与合规

- 服务本身**没有内置鉴权或 TLS**，默认仅监听 `127.0.0.1`，请勿直接暴露公网
- `session`、验证码、2FA 密码、authkey、tdata、passkey 私钥均属敏感数据，不要写入日志或提交进仓库
- 请遵守 Telegram 服务条款及所在地区法律法规，仅用于你拥有或获授权管理的账号

## License

[MIT](LICENSE) — 原始 gotd 代码版权归 Aleksandr Razumov 及贡献者所有；本仓库的修改同样以 MIT 协议发布。

## 使用场景

- 通过 HTTP API 自动化 Telegram 注册（手机号 → 验证码 → 注册/登录）
- Telegram 注册 + 2FA 设置、找回邮箱绑定与账号安全管理
- 多端 Telegram 登录（iOS / Android / Web 画像）及 session / tdata 导出
- 自有或授权账号的联系人、群成员、频道与 SpamBot 检查

## 关键词

telegram register · telegram registration · telegram signup API · telegram login · telegram account manager · MTProto · gotd · Golang

## 社区

- Telegram 频道：[https://t.me/telehubbbb](https://t.me/telehubbbb)
- GitHub 项目地址：[https://github.com/k1024k/telegram-auth-manager-dashboard](https://github.com/k1024k/telegram-auth-manager-dashboard)
