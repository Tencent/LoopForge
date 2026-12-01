# Compose 预览环境边缘栈（preview-edge）

预览主机上的 Caddy。runner 执行 `preview_deploy` 时把每个预览的路由写到
`$LOOPFORGE_PREVIEW_ROOT/caddy/routes/<envId>.caddy` 并 `caddy reload`；浏览器请求先经
`forward_auth` 交给 runner 内置的 verify 监听校验票据/cookie，再反代到该预览的入口服务。
设计见 `docs/proposals/compose-preview-environments.md`（接入方式见 §9）。

本目录的 `compose.yaml` 与 `Caddyfile` 编进 runner 二进制：以 `--preview-host` 启动的 runner 自己把它们写到
预览根目录并运行，不需要手工拷贝。

## 一条命令接入

前提：一台专用的 Linux 主机，Docker Engine + Compose 插件，当前用户能执行 `docker`；runner 0.14.2 及以上（用旧分支构建、上报 0.12.0 的 runner 需重新安装）；平台控制面能被这台主机访问，
审批人的浏览器能访问它的 8088 端口。

1. 「执行机器」页勾选「作为预览主机」，复制接入命令，在预览主机上执行。命令末尾多出 `--preview-host`：
   ```bash
   (curl -fsSL https://<平台>/runners/install.sh || curl -fsSL http://<平台>/runners/install.sh) | \
     bash -s -- --server <平台> --token <绑定码> --service --preview-host
   ```
   安装脚本检查 Docker 与 Compose，创建 `/srv/lfpreview`（无权限时尝试免密 sudo，失败则提示需要执行的命令），
   并把 `-preview-host` 写进服务的启动参数。
2. runner 启动后自动完成原来的手工步骤：
   - verify 监听绑定在 docker bridge 网关（`docker network inspect bridge` 读到的 Gateway，通常 `172.17.0.1`）`:9001`；
     读不到网关时报错退出；
   - 把边缘栈写到 `/srv/lfpreview/edge/` 并执行 `docker compose -p lf-preview-edge up -d`（幂等：配置没变时不重建，
     Caddyfile 变了会 reload；已有一个不是它启动的 `lf-caddy` 在运行时直接沿用，但它的 `/etc/caddy/routes` 必须挂载
     `<root>/caddy/routes`，否则报错退出）。起不来时报出原因并退出；
   - 心跳上报主机 IP、边缘端口、Caddy 与 verify 状态。
   这时 verify 已经监听，但在被设为预览主机之前对所有请求返回 503，日志里写着「等待管理员设为预览主机」；
   runner 照常接其他任务。
3. 平台管理员在「执行机器」页这台机器的卡片上点「设为预览主机」。访问地址模板默认是
   `http://{id}.<短横线 IP>.sslip.io:8088`，可以直接改。平台生成 32 字节密钥并存库，runner 在下一次心跳（30 秒内）
   经自己的会话取到密钥，verify 开始工作。「轮换密钥」生成新密钥，runner 约 1 分钟内热更新，无需重启。控制面在
   runner 上报新版本之前仍用旧密钥签票据，runner 换上新密钥后 2 分钟内仍接受旧密钥签的 cookie，所以轮换期间预览照常
   打开，已打开的预览在换钥约 2 分钟后才需要从平台重新打开。也就是说，宽限模式下旧密钥最长约「一次心跳 + 2 分钟」仍可用。
   密钥疑似泄露时勾选「密钥疑似泄露，立即失效」（API：`POST .../rotate-secret?immediate=1` 或 `{"immediate":true}`）：
   不保留旧密钥，runner 换上新密钥（最长约一次心跳）后旧票据与旧 cookie 立即失效；在此之前新打开预览会返回 503 提示稍后再试。首次设为预览主机、机器还没取到密钥时（卡片显示「密钥未同步」），
   「打开预览」会提示稍后再试。
   设置了 `LOOPFORGE_PREVIEW_SECRET` 的机器不能在页面上设为预览主机。

控制面若配置了 `AGENTFLOW_COMPOSE_PREVIEW_RUNNER_ID` / `_BASE_URL` / `_SECRET`，以环境变量为准，页面只读。

验证：`curl -s -o /dev/null -w '%{http_code}\n' -H 'Host: nope' http://127.0.0.1:8088/` 返回 404 表示 Caddy 正常。

## runner 环境变量

都可省略；设置后覆盖 `--preview-host` 推导的默认值。接入时在命令前设置（如 `LOOPFORGE_PREVIEW_EDGE_PORT=80`），
安装脚本会把它们写进服务环境。

```bash
LOOPFORGE_PREVIEW_HOST=1                              # 等同 --preview-host
LOOPFORGE_PREVIEW_ROOT=/srv/lfpreview                 # 预览目录、Caddy 路由与边缘栈文件的根
LOOPFORGE_PREVIEW_EDGE_PORT=8088                      # 边缘 Caddy 对外端口
LOOPFORGE_PREVIEW_AUTH_ADDR=172.17.0.1:9001           # verify 监听地址，默认 docker bridge 网关:9001
LOOPFORGE_PREVIEW_AUTH_UPSTREAM=host.docker.internal:9001   # 写进路由的 verify 地址，端口也用于上面的默认值
LOOPFORGE_PREVIEW_CADDY=lf-caddy                      # Caddy 容器名；自管边缘栈固定为 lf-caddy
LOOPFORGE_PREVIEW_SECRET=<≥32 字节>                   # 显式设置时不再从平台拉取，也不会被轮换
```

## 安全边界

- verify 监听绑在 docker0 网关地址，不要绑 `0.0.0.0`：它只该被本机的 Caddy 容器访问。若主机防火墙默认拒绝 INPUT，
  放行来自 Docker 网段到该端口的流量。`host.docker.internal:host-gateway` 解析到 docker0 网关，Caddy 在自己的
  compose 网络里也能经主机路由访问它。
- 密钥只经两条路径离开控制面：数据库，以及被设为预览主机的 runner 用自己的会话调用的
  `GET /runners/self/preview-config`。其他接口只返回「是否已设置」，日志不记录。
- 每个预览有自己的 `internal` 网络 `lf-edge-<envId>`，只有 Caddy 同时接入，预览之间互不可达；
  仓库自带的所有网络也被覆盖为 `internal`，运行期没有出站（构建期仍可联网）。
- runner 按白名单校验 `docker compose config --no-normalize` 的结果，未列出的键一律拒绝并点名：
  - 顶层：`name`、`services`、`networks`、`volumes`、`x-*`（不支持 configs/secrets/models）；
  - 服务：`image`、`build`、`command`、`entrypoint`、`environment`、`env_file`、`expose`、`depends_on`、
    `volumes`（仅本文件声明的 named volume）、`networks`（仅本文件声明的网络，只允许 `aliases`）、`healthcheck`、
    `restart`、`working_dir`、`user`、`labels`、`init`、`stop_signal`、`stop_grace_period`、`tty`、`stdin_open`、`read_only`、`x-*`；
  - build：`context`、`dockerfile`、`args`、`target`、`additional_contexts`（仅仓库内路径）、`labels`；
  - 顶层网络只允许 `labels`、`internal`；顶层卷只允许 `labels`（禁止 `name`/`external`/`driver`/`driver_opts`）；
  - `env_file`、构建上下文、Dockerfile 必须在仓库内（解析符号链接）。
- compose 进程只拿到 `PATH`/`HOME`/`DOCKER_*` 等 docker CLI 必需变量和平台注入的
  `LF_PREVIEW_ID`、`PREVIEW_ADMIN_PASSWORD`，runner 自己的令牌与密钥不会进入 `${VAR}` 插值。
- runner 能调用 Docker 即等同主机 root：预览主机应专用，不要与生产或个人开发机混用。
- 同一预览主机上所有预览构建共享 BuildKit 缓存，恶意仓库理论上可以投毒缓存、影响其他仓库的构建：预览主机只应构建受信仓库。
- 镜像自带 `VOLUME`（如 postgres）生成的匿名卷不带 compose 或 `lf.preview` 标签：runner 部署时记下卷名，teardown 在 `down -v`
  之后按名删除，并计入残留统计。
- 入口是 HTTP（本期不做 HTTPS）。cookie 为 host-only，不同预览子域互不通用。

## 已知坑

- 老内核（如 CentOS 7 / 3.10）上 alpine/musl 镜像可能整体受默认 seccomp 影响（实测 `nginx:alpine` 起不来，
  报 `pwrite(... ) Operation not permitted`；node alpine 镜像里 SQLite 写入失败）。预览镜像优先用 Debian/glibc
  基础镜像（如 `node:22-bookworm-slim`、`nginx:stable`）。
- 预览主机必须能访问 git 托管：直连，或在 runner 环境里设 `https_proxy`/`http_proxy`（git 会沿用；SSH 远程需另配
  `ProxyCommand`）。镜像源也要可用：dockerd 配置的 `registry-mirrors` 返回 403/超时时，BuildKit 解析基础镜像会
  直接失败（普通 `docker pull` 会回落到 docker.io，构建不会），需修正镜像源或预先 `docker pull` 基础镜像。
- 同一台机器上只能有一个 runner 占用 verify 端口。旧 runner 未退出时新 runner 会因端口被占用而退出；用 systemd
  托管时配 `Restart=on-failure`、`TimeoutStopSec=60`（超时后 SIGKILL），确认旧进程退出后再启动新的。
- 主机 IP 取主出口 IPv4；多网卡或走 VPN 的主机可能取错，在页面上改访问地址模板即可。
- Docker Desktop（macOS）的 bridge 网关不是本机地址，需显式设置 `LOOPFORGE_PREVIEW_AUTH_ADDR`（如 `0.0.0.0:9001`），
  仅用于本地试验。
- `internal` 网络下应用运行期不能访问外网（第三方 API、对象存储等），需要的话等后续 egress 策略。
- 构建镜像由 runner 的覆盖文件打上 `lf.preview=<envId>` 与 `com.docker.compose.project=lf-<envId>` 标签，
  teardown 按标签删除（含自定义 tag），残留计入 `leftover.images`；被拉取的基础镜像不删。
- 改了 `LOOPFORGE_PREVIEW_AUTH_UPSTREAM` 后，已有路由要重新部署才会更新。
- 换预览主机后，同一需求再部署会先在记录里的旧主机上销毁原环境，再部署到新主机；旧主机离线或销毁失败时部署失败并说明，记录仍指向旧主机。
- 取消预览主机后，清理任务照常运行，按环境记录的 `runner_id` 回到原机器销毁已结束需求的环境。

## 附录：手工安装（不用 --preview-host）

适合需要自己管理 Caddy 的场景。runner 不带 `--preview-host` 时完全按下面的变量工作，不拉取密钥、不管理边缘栈。

```bash
sudo mkdir -p /srv/lfpreview/caddy/routes          # 与 LOOPFORGE_PREVIEW_ROOT 一致
sudo chown -R "$(id -u)" /srv/lfpreview             # runner 用户要能写 routes 与 previews
cd deploy/preview-edge
docker compose up -d                                # 默认对外 8088，LF_PREVIEW_EDGE_PORT=80 可改
curl -s -o /dev/null -w '%{http_code}\n' -H 'Host: nope' http://127.0.0.1:8088/   # 404 = 正常
```

`LOOPFORGE_PREVIEW_ROOT` 不是默认值时，启动边缘栈也要带上同一个变量。runner 环境（`.env` 或 systemd）需要
`LOOPFORGE_PREVIEW_AUTH_ADDR`（docker0 网关，`ip -4 addr show docker0`，通常 `172.17.0.1:9001`）和
`LOOPFORGE_PREVIEW_SECRET`（`openssl rand -hex 32`）。设置了 `LOOPFORGE_PREVIEW_AUTH_ADDR` 时，密钥不足 32 字节或
地址绑定失败都视为配置错误，runner 以非零码退出。

控制面配置 `AGENTFLOW_COMPOSE_PREVIEW_RUNNER_ID`（这台 runner 的 ID）、
`AGENTFLOW_COMPOSE_PREVIEW_BASE_URL`（如 `http://{id}.192-0-2-10.sslip.io:8088`，sslip 用短横线 IP）
和同一个密钥；环境变量优先于「执行机器」页的设置。
