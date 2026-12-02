# Compose 预览环境（Preview Environment）

状态：实施中。基于 2026-11 在一台内网预览主机 + merchant-hub 上的 PoC（全部链路已实测通过）。
与 `frontend-preview-delivery-lifecycle.md` 的关系：该文档的静态预览不变；本方案替代其中 Phase 2/3「服务型 / 全栈预览」的单机实现路线：不做 runner 隧道、不推 registry，由一台专用预览主机直接对外服务。

## 1. 目标与非目标

目标：LOOP 在人工验收前，把「需求 × 仓库」的工作分支部署成一套隔离的 `docker compose` 项目，审批人在浏览器里打开真实运行的应用；需求的 MR 合并/关闭或需求结束时自动销毁。

非目标（本期不做）：闲置自动停机（只记录最后访问时间）、HTTPS/正式域名、多台预览主机调度、registry 镜像归档、预览截图。

## 2. 总体结构

```text
浏览器 ──> Caddy (预览主机, :8088) ──forward_auth──> runner 内置 verify 监听
                │
                └─ reverse_proxy lf-<envId>:<port>   (每个预览一个 internal 网络 lf-edge-<envId>，只有 Caddy 同时接入)

控制面 ── runner task: preview_deploy / preview_teardown ──> 预览主机上的 runner
       └─ POST /api/preview-envs/:id/ticket  签发一次性票据 → 跳转 URL
```

- 预览主机 = 一台注册到控制面的普通 runner，控制面用 `AGENTFLOW_COMPOSE_PREVIEW_RUNNER_ID` 指定它。
- 鉴权不回调控制面：控制面与 runner 共享 HMAC 密钥，runner 本地校验票据与 cookie（避免每个静态资源请求都跨网回调）。

## 3. 标识与 URL

- `envId = "pe-" + hex(sha256(issueID + "\x00" + repositoryID))[:10]`：同一需求同一仓库重跑 URL 不变。无 issue 的 run 用 runID 代替 issueID。
- URL：`AGENTFLOW_COMPOSE_PREVIEW_BASE_URL` 模板中的 `{id}` 替换为 envId，例如 `http://{id}.192-0-2-10.sslip.io:8088`（sslip 必须用短横线 IP，点分写法会被误解析）。
- compose 项目名 `lf-<envId>`；Caddy 路由文件 `<root>/caddy/routes/<envId>.caddy`。

## 4. 仓库约定（`.loopforge/preview/compose.yaml`）

参考 merchant-hub MR !18。

- 顶层 `x-loopforge-preview: {service: <入口服务>, port: <容器端口>}`，必填。
- 平台注入 `LF_PREVIEW_ID`、`PREVIEW_ADMIN_PASSWORD` 两个环境变量（compose 插值）。
- 校验拒绝（`docker compose config --format json` 的结果上检查）：`ports`、`privileged`、`cap_add`、`devices`、`container_name`、`userns_mode`、`cgroup_parent`、`network_mode`/`pid`/`ipc`/`uts` 为 host 或 `container:`、非 `volume` 类型挂载、`external` 网络、`external` 或带 `driver_opts` 的卷。任何一项违规都不启动。
- 平台生成覆盖文件（每个服务）：`mem_limit: 2g`、`cpus: 2`、`pids_limit: 512`、`security_opt: [no-new-privileges:true]`；`default` 网络 `internal: true`；只有入口服务额外接入 `lf-edge-<envId>`（external）并带别名 `lf-<envId>`。
- 已知限制：`internal` 网络 = 运行期无出站。需要出站的应用后续再提供 egress 策略。

## 5. 鉴权

共享密钥：控制面 `AGENTFLOW_COMPOSE_PREVIEW_SECRET`，runner `LOOPFORGE_PREVIEW_SECRET`，同值，≥32 字节。

- 票据 ticket：`b64url(envId "|" expUnix "|" nonce16B) "." b64url(HMAC-SHA256(secret, "ticket|" + payload))`，有效期 120 秒，一次性（verifier 记 nonce 至过期）。
- Cookie `lf_pv`：`b64url(envId "|" expUnix) "." b64url(HMAC-SHA256(secret, "cookie|" + payload))`，8 小时，`Path=/; HttpOnly; SameSite=Lax`，host-only（不同预览子域互不通用）。
- verify（runner 监听 `LOOPFORGE_PREVIEW_AUTH_ADDR`，空则不启动；Caddy 调用 `GET /verify?env=<envId>`，带 `X-Forwarded-Uri`）：
  1. cookie 有效且 envId 匹配 → 200，记录最后访问时间；
  2. 否则 `X-Forwarded-Uri` 里有 `__lf=<ticket>` 且票据有效、envId 匹配、未用过 → 302 到去掉 `__lf` 的 URI + Set-Cookie；
  3. 其余 → 401。
- 签发：`POST /api/preview-envs/:id/ticket`，要求调用者对该环境所属项目有读权限，返回 `{url}`（`<baseUrl>/?__lf=<ticket>`）。
- 应用自身登录（如 merchant-hub）在网关之后，互不影响。管理员密码由控制面为每个环境随机生成，随部署注入，对有读权限的用户可见。
  `ponytail:` 密码明文存库，仅限 sandbox 预览环境；接入凭据加密存储后再迁移。

## 6. Runner 动作

域常量：`RunnerTaskActionPreviewDeploy = "preview_deploy"`、`RunnerTaskActionPreviewTeardown = "preview_teardown"`，新增 `RunnerVersionComposePreview`（下一个 runner 版本），旧 runner 被调度时给出可读的升级提示。

`RunnerTask.Preview *RunnerPreviewSpec`：`EnvID`、`ComposeFile`（相对仓库根，默认 `.loopforge/preview/compose.yaml`）、`Host`（URL 的 host，不含端口）、`Env map[string]string`（注入的插值变量）、`Ref`（分支）、`SHA`。仓库与 git 凭据复用 `Invocation.Repositories` / `GitHTTPUserID` / `GitSSHUserID`，与 `align_baseline` 相同。

runner 配置：`LOOPFORGE_PREVIEW_ROOT`（默认 `/srv/lfpreview`）、`LOOPFORGE_PREVIEW_CADDY`（Caddy 容器名，默认 `lf-caddy`）、`LOOPFORGE_PREVIEW_AUTH_ADDR`、`LOOPFORGE_PREVIEW_SECRET`、`LOOPFORGE_PREVIEW_AUTH_UPSTREAM`（写进 Caddy 路由的 verify 地址，默认 `host.docker.internal:9001`）。

preview_deploy：
1. 同一 envId 已是 ready 且 SHA 相同 → 直接成功（no-op）。
2. 用下发的凭据把仓库检出到 `<root>/previews/<envId>/src` 的指定 SHA（浅克隆或 fetch 该 SHA）。
3. 校验（§4）→ 写覆盖文件 → 确保 `lf-edge-<envId>`（`--internal`，标签 `lf.preview=<envId>`）存在且 Caddy 已接入。
4. `docker compose -p lf-<envId> -f <compose> -f <override> up -d --build --remove-orphans --wait --wait-timeout 600`，`DOCKER_BUILDKIT=1`。
5. 写 Caddy 路由并 `caddy reload`；路由内容：`http://<host> { forward_auth <authUpstream> { uri /verify?env=<envId> } reverse_proxy lf-<envId>:<port> }`。
6. 结果 JSON 写入 `Result`：`{status, sha, seconds, logsTail}`；失败时 `Error` 带校验错误或 compose 输出末尾，并附 `docker compose logs --tail 80`。

preview_teardown：`down -v --remove-orphans --rmi local`、删路由并 reload、断开并删除 edge 网络、删目录；结果报告按标签统计的残留容器/卷/网络数（应为 0）。幂等：环境不存在也算成功。

预览主机一次性安装的 Caddy 边缘栈放在 `deploy/preview-edge/`（compose + Caddyfile + README），Caddy 需 `extra_hosts: host.docker.internal:host-gateway`，`admin localhost:2019`，`auto_https off`，未知 Host 返回 404。

## 7. 控制面

- 配置：「执行机器」页设为预览主机（§9），或 `AGENTFLOW_COMPOSE_PREVIEW_RUNNER_ID`、`AGENTFLOW_COMPOSE_PREVIEW_BASE_URL`、`AGENTFLOW_COMPOSE_PREVIEW_SECRET`（任一设置时以环境变量为准）。缺任一项则功能关闭，compose 预览节点直接失败并说明缺什么。
- 数据：`PreviewsRepo` 新增 `preview_environments` 表：`id`(envId)、`project_id`、`issue_id`、`repository_id`、`runner_id`、`last_run_id`、`branch`、`sha`、`status`(deploying/ready/failed/destroying/destroyed)、`url`、`admin_password`、`last_error`、`deployed_at`、`destroyed_at`、`created_at`、`updated_at`。按仓库约定补 `migrations/NNN_*.sql`。
- LOOP 接入：`PreviewContract.Kind` 新增 `compose`（可选 `composeFile`）。启用后，复用现有合成预览节点的插入位置，节点执行改为：对 run 绑定的每个含 compose 文件的仓库，确保工作分支当前提交已推到远端，然后派发 `preview_deploy` 并等待；全部成功 → 节点成功并把 URL 写入节点输出；任一失败 → 节点失败（可重试）。仓库里没有 compose 文件 → 跳过该仓库并在日志说明。
- 销毁触发：需求 MR 合并或关闭（`tracker/mr_delivery_sync.go` 观察到状态变化时）、需求转为 done/cancelled/closed、手动 `DELETE /api/preview-envs/:id`。销毁走 `preview_teardown`，成功后标记 destroyed。
- API（写进 OpenAPI，handler 新建 `previewEnvHandlers`）：`GET /api/runs/:id/preview-envs`、`GET /api/issues/:id/preview-envs`、`POST /api/preview-envs/:id/ticket`、`DELETE /api/preview-envs/:id`。
- Studio：run 详情与需求详情里显示预览环境卡片（状态、SHA、管理员账号密码、「打开预览」按钮 → ticket → 新标签页打开）。

## 8. 实测数据（PoC）

merchant-hub：冷构建约 7 分钟，改前端后约 3.5 分钟，无改动重部署约 30 秒，同 SHA no-op 即时；空闲内存约 9 MB/容器。老内核（3.10）上 alpine + pnpm 11 的 SQLite 写入被默认 seccomp 拒绝，仓库 Dockerfile 需用 glibc 基础镜像。

## 9. 预览主机接入（--preview-host）

目标：接入一台预览主机只需三步——「执行机器」页勾选「作为预览主机」复制接入命令、在主机上执行、在列表里点「设为预览主机」。§6 的手工方式（自己起 Caddy、手配 AUTH_ADDR 与密钥）保留为附录（`deploy/preview-edge/README.md`）。

runner（`--preview-host` 或 `LOOPFORGE_PREVIEW_HOST=1`；安装脚本 `--preview-host` 把 `-preview-host` 写进服务启动参数，`LOOPFORGE_PREVIEW_*` 写进服务环境）：

1. 默认值：`ROOT=/srv/lfpreview`；`AUTH_ADDR=<docker bridge 网关>:<AUTH_UPSTREAM 的端口，默认 9001>`，网关取 `docker network inspect bridge` 的 IPv4 Gateway，读不到则报错退出；`AUTH_UPSTREAM=host.docker.internal:9001`；`LOOPFORGE_PREVIEW_EDGE_PORT` 默认 8088。显式设置的变量都优先。
2. 边缘栈：`deploy/preview-edge/{compose.yaml,Caddyfile}` 经 `go:embed` 编进 runner，启动时原地写到 `<root>/edge/`，执行 `docker compose -p lf-preview-edge -f <root>/edge/compose.yaml up -d`（带 `LOOPFORGE_PREVIEW_ROOT`、`LF_PREVIEW_EDGE_PORT`）。compose 对未变化的配置不重建；Caddyfile 变化时 `caddy reload`；已有一个不是由它启动（compose working_dir 不同）的 `lf-caddy` 在运行时直接沿用。之后 `lf-caddy` 仍未运行则带 `docker logs` 报错退出。
3. 密钥：未设置 `LOOPFORGE_PREVIEW_SECRET` 时 verify 照常绑定（端口冲突仍在启动时失败），在拿到密钥前对所有请求返回 503；心跳响应的 `previewConfigVersion` 变化时调用 `GET /runners/self/preview-config`（runner 会话鉴权）取密钥并原子替换，版本为 0 时丢弃密钥。被调度到 `preview_deploy` 而尚未拿到密钥时先强制拉取一次，仍没有则任务失败并说明。显式设置的密钥不拉取、不轮换。
4. 心跳 `previewHost`：`hostIp`（主出口 IPv4）、`edgePort`、`caddyRunning`、`verify`（listening/waiting）、`configVersion`、`error`；控制面存入 `runners.preview_host`（JSON），runner 不再上报时清空。

控制面：

- 存储：`PreviewsRepo` 的 `compose_preview_hosts` 单行表（id `default`）：`runner_id`、`base_url`、`secret`、`version`（只增不减）、`updated_by`。迁移 `migrations/047_compose_preview_host.sql` 与 PostgreSQL 版，AutoMigrate 也会建。
- 读取：`Engine.ComposePreview()` 是唯一入口。任一 `AGENTFLOW_COMPOSE_PREVIEW_*` 设置时以环境变量为准（版本取密钥的 HMAC 摘要，跨实例一致且不泄露密钥），否则读库。都没有时节点失败，提示「在执行机器页把一台以 --preview-host 接入的执行机器设为预览主机」。
- API（平台管理员写，登录用户读）：`GET /api/preview-host`（不含密钥，只返回 `secretSet`）、`PUT /api/runners/{id}/preview-host`（`baseUrl` 可选，默认同一台机器的现值，否则由上报的 hostIp/edgePort 生成 `http://{id}.<短横线 IP>.sslip.io:<port>`；换一台机器时用 crypto/rand 生成新的 32 字节密钥）、`DELETE /api/runners/{id}/preview-host`、`POST /api/runners/{id}/preview-host/rotate-secret`。runner 版本低于 0.14.2 拒绝；环境变量生效时写接口返回 409。每次变更版本加一。密钥只出现在 `/runners/self/preview-config` 对当前预览主机的响应里。
- Studio：接入命令区「作为预览主机」勾选追加 `--preview-host`；以 `--preview-host` 接入或当前为预览主机的机器卡片显示边缘状态与访问地址模板，平台管理员可「设为预览主机」「取消预览主机」「轮换密钥」并就地修改模板。
- 换主机：部署 claim（`ClaimPreviewEnvironmentDeploy`）拒绝 `runner_id` 不同且未 destroyed 的记录（`ErrPreviewEnvOnOtherRunner`）；引擎的共用 claim 先向记录里的旧 runner 同步派发 `preview_teardown`，成功后再在新主机 claim。旧 runner 离线、未注册或销毁失败时部署失败，提示「旧预览主机 X 上的环境尚未清理」，不改写 `runner_id`。
- 清理任务不再要求已设置预览主机：teardown 一律派发到记录里的 `runner_id`，取消预览主机后已结束需求的环境照常回收。
- 显式密钥：心跳 `secretSource=explicit` 的 runner 不能设为预览主机（409）。卡片在上报的 `configVersion` 落后时显示「密钥未同步」。
- 轮换宽限（`previewenv.RotationGrace` = 2 分钟）：轮换时旧密钥存入 `compose_preview_hosts.previous_secret`/`previous_until`，宽限期后由清理循环清空。签票据时若主机上报的 `configVersion` 落后，宽限期内用旧密钥签，否则返回 503「预览主机正在同步新密钥，请约 1 分钟后再试」（首次设置时）。runner 换上新密钥后立即补发一次心跳，并在宽限期内同时接受旧密钥签的 cookie；票据只认新密钥。宽限模式下旧密钥最长约「一次心跳 + 2 分钟」仍可用。
- 立即轮换（`POST .../rotate-secret?immediate=1` 或 body `{"immediate":true}`，页面「密钥疑似泄露，立即失效」）：不保留旧密钥；`/runners/self/preview-config` 返回 `grace:false`，runner 换钥时不给旧 cookie 宽限。runner 同步前（最长约一次心跳）签票据返回 503。
- runner 沿用非自管 `lf-caddy` 时校验其 `/etc/caddy/routes` 挂载源等于 `<root>/caddy/routes`，不一致报错退出。
- 平台管理员在执行机器页也能看到并管理他人绑定的预览主机（其余控件只读）；非管理员看不到边缘错误文本。
