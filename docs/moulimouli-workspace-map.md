# MouliMouli 多仓工作区地图

本仓库（`moulimouli-api`，基于 New API）承担 MouliMouli 产品矩阵的**一体化商业后端、Web 门户与多协议模型网关**。

| 角色 | 本机路径 | Git 远端 | 分支 | 默认端口 |
| --- | --- | --- | --- | --- |
| **一体化后端与门户（本仓）** | `/Users/apple/Desktop/moulimouli-api` | `https://github.com/bimoqingshan/moulimouli-api.git` | `codex/upstream-sync-guide` | `3000` |
| **桌面客户端栈（MouliMouli Desktop）** | `/Users/apple/Desktop/moulimouli-agents` | `open-astravia` 二开 | `moulimouli/dev` | Vite Dev |
| **AIGC 创作工作台（MouliMouli AIGC）** | `/Users/apple/Desktop/moulimouli-canvas` | `git@github.com:bimoqingshan/moulimouli-canvas.git`（`open-ai-canvas` 二开） | `main` | Web `3000` / Backend `8080` |
| *早期 BFF 原型（已归档参考）* | `/Users/apple/Desktop/moulimouli-cloud` | `https://github.com/bimoqingshan/moulimouli-cloud.git` | `main` | — |

## 隔离的 `client_v1_*` 垂直切片

为降低同步上游 New API 的合并冲突，所有面向客户端产品的兼容逻辑集中在以下独立文件中（既有 `model/main.go` 与 `router/main.go` 各自仅 +1 行注册）：

- `model/client_v1_ability.go` — `client_abilities` 能力市场表、管理员 CRUD 与零循环 `NotifyClientV1SubscriptionChanged` 钩子
- `service/client_v1_sse.go` — SSE 事件流推送中心（`subscription:changed` / `announcement:new` / `announcement:closed` / `auth:revoked`）
- `service/client_v1_codes.go` — 单次短时 PKCE 授权码（60s）与 Web 免登 token（120s）、严格回调 URI 白名单与 `next` 路径校验
- `service/client_v1_config.go` — 基于 `model.Option` 的持久化配置服务（模型目录、产品矩阵与桌面端下载、公告）
- `controller/client_v1_common.go` — `/api/v1` 统一信封、错误码（`40105`/`40106`/`40107`）与 JWT 鉴权中间件
- `controller/client_v1_auth.go` — `/api/v1/info`、`/auth/{status,login,register,refresh,logout,password/change,web-handoff}`
- `controller/client_v1_oauth.go` — `/auth/deep-link/authorize`（Web 登录态签发 PKCE 授权码）、`/auth/token`（桌面端换票）、`/auth/web-handoff/consume`（单次免登换 Web Cookie）
- `controller/client_v1_account.go` — `/users/me`、`/subscription/me`（原生订阅 + 钱包余额回退）、`/redeem`（复用 `model.Redeem`）、`/usage/me/series`、`/announcements`、`/events/stream`
- `controller/client_v1_models.go` — `/providers/models.json`（合并精选覆盖与实时定价、分组与订阅门槛）及 `/llm/v1/*` 同进程零跳 JWT→托管 Token 桥接中间件（并自动剥离 `/llm` 前缀以命中标准上游 `/v1/*`）
- `controller/client_v1_abilities.go` — `/abilities/{market,:type/:slug/info,:type/:slug/download}` 与管理员 CRUD（`/admin/abilities`）
- `controller/client_v1_config.go` — 公开 `GET /api/v1/products` 与管理员配置 API（`/admin/client-config/{models,models/preview,pricing-candidates,products}`、`/admin/announcements`）
- `service/client_v1_oidc.go` / `controller/client_v1_oidc.go` — 标准 OIDC Provider（`/.well-known/openid-configuration`、`/.well-known/jwks.json`、`/api/v1/oidc/{authorize,authorize/info,authorize/approve,token,userinfo}`、管理端 `/admin/client-config/oidc`）与前端授权页 `/auth/oidc`
- `model/client_v1_transfer.go` / `service/client_v1_transfer.go` / `controller/client_v1_transfer.go` — 主站 → 子产品单向幂等算力划转（`client_v1_quota_transfers` 原子行锁扣款 + HMAC-SHA256 签名调用 + 4xx 自动退回 + 5xx 幂等重试，`/api/v1/transfers*` 与 `/admin/client-config/transfers`），对接 `moulimouli-canvas` 侧 `POST /api/linghua/internal/credits/grant`
- `router/client-v1-router.go` — 集中路由注册并挂载订阅变更 SSE 钩子
- `router/client_v1_router_test.go` — 全闭环集成测试（PKCE/OWASP、Web Handoff、管理配置、模拟上游 Relay+订阅计费+用量序列、跨仓契约探活）

另外在 `model/subscription.go` 的订阅变更事务完成后（订单支付完成、管理员绑定、余额购买、失效、删除、按套餐重置）增加 `NotifyClientV1SubscriptionChanged` 调用以实时推送 SSE。

## 扩展新产品、授权页与管理控制台

- 顶部导航「产品」下拉菜单与移动端菜单由 `GET /api/v1/products` 动态驱动（`web/src/features/products/api.ts`，失败自动回落 `PRODUCT_CATALOG`），默认包含 **MouliMouli 桌面端**（`/products/desktop`）与 **MouliMouli AIGC**（`/products/aigc`，规划中）。
- 公开产品页面：`/products`（产品总览页）、`/products/desktop`（桌面端下载、版本号、登录态引导、已同步模型预览、端点复制）与 `/products/aigc`（MouliMouli AIGC 创作工作台介绍与规划页，支持在后台配置 `externalUrl` 后一键跳转）。
- 桌面端登录与免登路由：`/auth/deep-link`（OAuth PKCE 授权确认页）与 `/auth/handoff`（免登跳 `/wallet`）。
- 管理员控制台：`/client-management`（侧边栏「Admin → 客户端管理」），含 4 个 Tab：桌面模型下发、产品与下载、托管能力市场、公告管理。

## 品牌与二开规约

- **用户可见品牌名**：统一使用 `MouliMouli`、`MouliMouli Desktop`、`MouliMouli AIGC`、`MouliMouli Cloud`（默认 provider key：`moulimouli-cloud`）、`MouliMouli Computer Use`、桌面宠物 `Mouli`；禁止在面向用户的页面、产品目录或管理界面文案中新增 `Astravia`、`MaoMao` 或上游工作台原名。
- **客户端协议兼容保留**：`service/client_v1_codes.go` 的 `ValidateClientV1RedirectURI` 必须继续允许 `astravia://oauth/callback` 与回环地址（桌面端保留 `astravia://` URL Scheme 以兼容上游）。
- **低冲突隔离规则**：面向客户端的新逻辑一律收敛在 `client_v1_*` 文件中；不随意改动上游核心表结构或既有路由语义；业务 Go 代码统一使用 `common.Marshal` / `common.Unmarshal` / `common.UnmarshalJsonStr` / `common.DecodeJson`（禁止直接调用 `encoding/json`）。
- **前端多语言同步**：新增任何 `web/` 用户可见文案键，必须同步写入 `en`、`zh`、`zh-TW`、`fr`、`ru`、`ja`、`vi` 全部 7 个语言文件。
- **统一多模态对外协议**：非文本大模型（图片、视频、音频、音乐）对外协议与新供应商接入 SOP 见 [`docs/unified-media-protocol.md`](unified-media-protocol.md)，供应商适配插件统一收敛在 `plugins/suppliers/<key>/plugin.js`。

## 跨仓契约验收

```bash
bun /Users/apple/Desktop/moulimouli-agents/scripts/verify-bff-contract.mjs \
  --server http://127.0.0.1:3000/api/v1 \
  --username <用户名> --password <密码>
```
