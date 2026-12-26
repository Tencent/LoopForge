# 企业 OIDC 登录路线与外部适配器契约

状态：设计建议，尚未修改登录和账号创建逻辑。本文只确定路线和契约，不包含实现。

关联：#1137（原生 OIDC 登录诉求）、#215（`/api/auth/exchange` 外部适配器契约）。分支 `feature/enterprise-sso`（`1df5111f`）已有一份内置 provider 实现，本文与它不冲突，但建议先选定路线再合并。

## 要解决的问题

自部署实例已经有统一身份中心（Keycloak、企业 OIDC、CAS 等），希望用户用已有账号登录 LoopForge，而不是再发一套本地密码。

现状有两条可走的路，但仓库目前**没有明确选型**，也**没有把 `exchange` 契约写成可依赖的承诺**。两类问题都真实存在：

- 原生 OIDC（#1137）：`internal/auth/client.go` 的 `ExchangeCode` 只能对接内部 RIO/IOA 网关，第三方 OIDC IdP 没有入口。
- 外部适配器（#215）：`/api/auth/exchange` 的请求参数、响应结构、用户 upsert 规则、会话签发边界都没有文档化，第三方适配器各自实现，容易与上游耦合冲突。

本文给出的结论是：**两者可以并存，且共用同一个身份映射层**。先做契约（成本低、不锁死实现），再决定内置 provider 是否值得做。

## 路线对比

| 维度 | A. 内置 OIDC provider | B. 外部适配器契约 |
| --- | --- | --- |
| 落点 | `internal/auth` + `internal/httpapi/auth_oidc.go` | `docs/` 契约 + 独立部署的适配器服务 |
| 仓库改动 | 约 1500–2500 行（后端 + 前端 + 迁移） | 约 200 行（`client.go` 契约收敛 + 文档 + 测试） |
| 谁能用 | 所有自部署实例，开箱即用 | 有能力自建适配器的团队 |
| 与 #215 关系 | 需维护者裁决是否与「不内置具体协议」冲突 | 直接兑现 #215 |
| 与 `feature/enterprise-sso` 关系 | 可复用其 PKCE / nonce / 状态机实现 | 两者共用身份映射与登录态签发 |
| 风险 | 大 PR、方向可能被否 | 小、可控、不锁死后续 |

**建议顺序：先做 B 的契约，把 A 作为契约之上的可选实现。** 理由：契约把 `exchange` 的边界写清楚之后，内置 provider 和外部适配器可以复用同一套用户映射与会话签发，A 的 PR 也能因此变小、更容易合。

如果维护者确认 `feature/enterprise-sso` 是既定路线，那么 B 的价值是让第三方适配器也能对接，而不是取代 A。

## B 路线：外部适配器契约

### 现有机制（已验证可复用）

`internal/auth/client.go` 的 `Config` 全部来自环境变量，没有任何写死的内部地址：

| 环境变量 | 作用 |
| --- | --- |
| `AGENTFLOW_SSO_AUTH_HOST` | 兑换接口的 host，**可指向适配器** |
| `AGENTFLOW_SSO_AUTH_URI` | 兑换接口路径，默认形如 `/api/.../code` |
| `AGENTFLOW_SSO_PAAS_ID` / `AGENTFLOW_SSO_APP_TOKEN` | 签名用的应用身份 |
| `AGENTFLOW_SSO_LOGIN_URL` | 登录页地址，前端从哪里开始登录 |
| `AGENTFLOW_APP_DOMAIN` | 回调后的默认落地域名 |
| `AGENTFLOW_SESSION_SECRET` | **登录态签名密钥**，见下方安全约束 |

登录链路是：

1. 浏览器访问 `loginUrl`，IdP 完成认证后跳回 `/?code=<票据>`。
2. `web/app.js` 检测 URL 里的 `code`，调用 `GET /api/auth/exchange?code=...`。
3. `authExchange` 调 `Client.ExchangeCode`，向 `AGENTFLOW_SSO_AUTH_HOST + AUTH_URI` 发**带 RIO 签名的 GET**，请求形如 `?code=<票据>`。
4. 对方返回 `IOAAuthResponse` JSON；`Ret == 0` 且 `Data != nil` 时，取 `LoginName` / `ChineseName` / `StaffId` / `DeptId` / `DeptName`。
5. 服务端把用户 upsert 进 `users` 表，签发平台自己的 HMAC 会话 Cookie。

也就是说，**适配器只要实现第 3 步的接口，就能接管登录**。不需要改动 LoopForge 的登录页面和前端。

### 适配器需要实现的接口

```
GET {AUTH_HOST}{AUTH_URI}?code=<票据>
```

请求会带 RIO 签名头（`GenerateRIOHeaders`：`SHA256(timestamp + appToken + nonce + timestamp)` 取大写十六进制）。适配器必须校验该签名，否则任何人都能伪造登录。

响应：

```json
{
  "Ret": 0,
  "ErrCode": 0,
  "ErrMsg": "",
  "Data": {
    "LoginName": "zhangsan",
    "ChineseName": "张三",
    "StaffId": 10001,
    "DeptId": 7,
    "DeptName": "研发部"
  }
}
```

约定：

- `Ret != 0` 或 `Data == nil` 一律视为失败，**服务端会静默降级为 guest**，不会报错给前端。适配器必须自己保证失败可观测（日志、指标、返回明确的 `ErrMsg`）。
- `LoginName` 是平台侧的稳定身份键。**它必须来自 IdP 的不可变标识（`sub` 或企业工号），不能来自显示名或邮箱**，否则改名或改邮箱会生成重复账号。
- 适配器负责把 OIDC 的 `sub` 映射为 `LoginName`，并持久化映射；LoopForge 不感知 OIDC 细节。
- `StaffId` / `DeptId` / `DeptName` 为可选展示字段，当前不参与授权判断。

### 适配器自己的 OIDC 流程（建议放在适配器里）

适配器承担完整、标准的 OIDC authorization-code + PKCE 流程：

1. 保护一个 `/login` 入口：生成 `state` + `nonce` + `code_verifier`，绑定浏览器 Cookie，跳转 IdP。
2. `/callback` 校验 `state`，用 `code` 换 token，验证 ID token 的签名 / `iss` / `aud` / `nonce`，取 `sub`。
3. 用 `sub` 查或建适配器自己的身份表，签发一张**一次性短期票据**。
4. 重定向到 `{APP_DOMAIN}/?code=<票据>`。
5. `/exchange` 接口校验 RIO 签名、票据一次性消费、票据未过期，返回上面的 JSON。

这样职责切得很干净：**OIDC 的所有安全细节留在适配器，LoopForge 只接受一个已认证的身份名。**

### 必须写进契约的安全约束

1. **`AGENTFLOW_SESSION_SECRET` 必须显式设置。** 未设置时 `NewClient` 会用 `AppToken` 作为会话签名密钥；适配器如果同时持有 `AppToken`（它必须持有才能通过 RIO 签名校验），就等于持有会话签名能力，可以伪造任意用户。这两个值必须是不同的随机串。
2. **票据一次性、短 TTL。** 建议 ≤ 60 秒，服务端消费即作废。
3. **`ReturnPath` / `return_url` 只允许同源**（上游已有 PR #76 的先例，沿用同样的校验）。
4. **适配器不持有 `AGENTFLOW_SESSION_SECRET`。** 它只做身份兑换，不做会话签发。
5. **`LoginName` 唯一且不可改名**，改名要作为独立运维操作处理，不能映射成新用户。
6. **失败不得静默放行**：当前 `ExchangeCode` 的任何错误都降级为 guest，并且**当 `AGENTFLOW_AUTH_REQUIRED` 未设置时 `authRequired()` 返回 false**，guest 仍可继续使用。部署方必须确认 `AGENTFLOW_AUTH_REQUIRED=true`，否则适配器故障等价于鉴权失效。

### B 路线在本仓库内需要做的改动

1. **文档化契约**：把上面的请求签名、响应结构、用户 upsert 规则、失败语义写进 `docs/deployment.md` 或独立的 `docs/auth-adapter-contract.md`，并声明版本兼容承诺（#215 验收标准第 1 条）。
2. **收紧失败语义**：现在 `ExchangeCode` 把「SSO 未配置 / 网络失败 / 非 200 / JSON 解析失败 / `Ret != 0`」全部降级为 guest，且只在日志里留痕。建议区分「未配置」与「配置了但调用失败」，后者在 `AGENTFLOW_AUTH_REQUIRED=true` 时应明确返回错误，而不是发一个 guest 会话。
3. **明确密钥职责**：在文档中强制 `AGENTFLOW_SESSION_SECRET != AGENTFLOW_SSO_APP_TOKEN`；可选地在启动时检测相等并给出告警。
4. **补契约测试**：把「请求带签名头」「`Ret != 0` 返回 guest」「`LoginName` 为空时的行为」「非 200」「超时」用测试钉住，避免后续重构无意中破坏契约。

以上四项均不引入新表、不新增迁移，符合 AGENTS.md「代码不做迁移」的约定。

## A 路线：内置 OIDC provider

`feature/enterprise-sso` 已经实现了大部分内容，安全设计是达标的：PKCE S256、`nonce`、真实 ID token 校验（签名 / `iss` / `aud` / `nonce`）、`state` 与浏览器 Cookie 双绑定且一次性消费、`__Host-` cookie、同源 `return_url` 归一化、issuer 端点强制 HTTPS。

若维护者选择 A，落地前必须先解决：

1. **身份关联没有写入口**。分支只有 `UserByOIDCIdentity` 的读路径，全仓没有任何写入 `oidc_identities` 的代码，未知身份会跳到 `oidc_error=unlinked`，而没有任何界面或接口能建立关联。在实际部署里，**唯一能登录的前提是管理员手工往数据库 `INSERT`**。必须补：`/api/auth/oidc/link` 与 `/api/auth/oidc/unlink`，以及个人配置里「绑定企业账号」的入口。
2. **迁移编号冲突**。分支使用 `033_oidc_login.sql`，而 main 的 `033` 已被 `033_generic_sop_mr_node.sql` 占用，当前 main 已到 `049`。需重编号；迁移规范在 `AGENTS.md` 中明确要求按序号递增。
3. **落后 main 205 个提交**，`compose.yaml`、`go.mod`、`go.sum`、`server.go`、`models.go` 和 4 个前端文件均需 rebase。
4. **`go.mod` 需新增 `golang.org/x/oauth2` 与 `github.com/coreos/go-oidc/v3`**，main 上目前都没有。
5. **claim 映射与角色同步的范围需明确**。#1137 提到可配置 claim 映射与可选的组→管理员映射；分支有意不做（只允许管理员预先关联账号，身份继承该账号的角色）。这个差异应在 `docs/deployment.md` 里写清楚，避免运维以为 SSO 会自动建号。

如果 A 落地，**它可以复用 B 的身份映射层**：把 OIDC 身份解析结果写成同一个「外部身份 → 平台用户」映射，A 与 B 共用登录态签发和未关联处理。

## 无论选哪条路线都要守住的原则

| 原则 | 说明 |
| --- | --- |
| 身份键稳定 | 用 IdP 的不可变标识（`sub` / 工号），不用显示名、邮箱、登录名 |
| 不自动建号 | 未绑定身份不能自动加入实例；绑定必须管理员或本人显式操作 |
| 不静默合并 | 同名或同邮箱都不能作为自动关联依据 |
| 本地密码保留 | 作为 break-glass；解除最后一种登录方式前要求设置替代方式 |
| 会话密钥独立 | `AGENTFLOW_SESSION_SECRET` 与会话/适配器密钥分离，不与 `AppToken` 复用 |
| 失败可观测 | 认证失败不能静默降级为 guest 而无人知晓 |

## 界面安排

- 登录页：配置了外部登录时显示对应入口；未配置时保留密码入口，明确说明管理员尚未启用。
- 个人配置：分别显示「企业账号已绑定」与「本地密码可用」，说明解绑影响。
- 未关联身份：显示明确指引「请联系管理员关联账号」，而不是泛化的登录失败。

## 验收重点

- 适配器/IdP 不可用时，`AGENTFLOW_AUTH_REQUIRED=true` 的实例拒绝匿名访问，而不是发放 guest 会话。
- 同一身份重复登录仍是同一平台用户；IdP 侧改名不产生新账号。
- 重放同一票据、篡改 `state`、错误 `Host`、过期 ID token 均有确定结果。
- 未关联身份给出明确提示，且不存在「管理员只能手工改数据库」的路径。
- 关闭注册时未知身份不能自动加入实例。
- 契约测试覆盖签名头、`Ret != 0`、空 `LoginName`、非 200、超时。

## 需要维护者裁决的问题

1. 内置 OIDC provider（`feature/enterprise-sso`）是否仍是既定路线，还是由 #215 的外部适配器契约取代？
2. 若是内置路线，是否接受「先合入 `exchange` 契约收敛（B 的 1–4 项），再在契约之上迭代 provider」的推进顺序？
3. `feature/enterprise-sso` 是否希望由外部贡献者接手补齐身份关联与 rebase？

我们可以在选定路线后提供对应实现与真实 Keycloak 验收，但不希望与已存在的 `feature/enterprise-sso` 重复投入。