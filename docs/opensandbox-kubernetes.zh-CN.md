# 在 Kubernetes 上用 OpenSandbox 托管云端 Runner

LoopForge 的 API 实例负责通过 [OpenSandbox Lifecycle API](https://github.com/opensandbox-group/OpenSandbox/blob/main/specs/sandbox-lifecycle.yml) 维持指定数量的 Runner。OpenSandbox Server 在云上 K8s 创建沙箱。沙箱内的 Runner 主动通过 HTTPS / WebSocket 回连 LoopForge，继续使用现有的任务租约、审批、产物和会话路由。LoopForge 无需 kubeconfig，沙箱也无需开放入站端口。

默认使用固定容量，也可按负载增加备用 Runner。一个沙箱可连续服务多个任务，单机并发固定为 1。只让同一信任域的项目共享池。对于需要每个任务独立 Pod、持久工作盘或从零唤醒的场景，暂不采用本配置。

## 私有证书

控制面使用内部 CA 时，可在平台进程设置 `AGENTFLOW_OPENSANDBOX_CA_FILE`，指向只读挂载的 PEM 证书包，最大 1 MiB。配置后仅此连接使用该信任库，仍校验主机名。未配置时使用系统信任库。证书文件无效时启动失败。Runner 到平台是独立的 HTTPS 连接，需在 Runner 镜像或挂载中提供相应的信任链。更新证书后按部署流程滚动重启。

## 部署前准备

1. 依照 [OpenSandbox 部署说明](https://open-sandbox.ai/deployment/) 在专用命名空间部署控制器与 Server，启用 Kubernetes runtime。先验证 API 支持按 metadata 查询、创建、续期和到期自动回收。通过可信 HTTPS 网关暴露带版本号的 API 根路径，使用独立、高熵且至少 32 字节的 API Key。服务器须允许 600 秒的初始超时。
2. 在 Runner 所在命名空间禁用自动挂载 ServiceAccount Token，限制出站到 DNS、LoopForge、批准的模型服务和代码库，禁止访问节点元数据及 OpenSandbox 管理接口。为 CPU、内存、临时盘与 Pod 数设置配额。使用固定镜像摘要及私有仓库拉取凭证，勿将密钥打包进镜像。
3. 选择支持非特权用户命名空间的 Linux 节点和允许 bubblewrap 运行的隔离配置。安装与平台版本匹配的 Runner 和工作流需要的 CLI。先在同一 RuntimeClass、seccomp 和安全策略下运行下方探测。若失败，Runner 会被拒绝注册。请调整受支持的运行时或换用已有合规 Runner，勿挂载宿主 Docker socket、启用特权 Pod 或关闭隔离。
4. 项目工作流与对话选择 Linux 原生沙箱。示例镜像支持脚本，未预装模型 CLI。需要模型时在受控构建中安装指定版本，个人凭据按原有流程配置。自动选择和对话的候选列表会排除受管 Runner 不支持的 Docker 沙箱。绑定受管 Runner 的固定 Docker 流程会在预检或启动时被拦截。为项目配置可见的 Linux 原生沙箱，将 Docker 专用流程绑定到已有的独立 Docker 执行机。

在仓库根目录为目标架构构建，示例如下。

```sh
build_dir=$(mktemp -d)
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o "$build_dir/agentflow-runner" ./cmd/agentflow-runner
docker build --platform linux/amd64 -f deploy/opensandbox/Dockerfile -t registry.example.com/loopforge/runner:v1 "$build_dir"
```

请在计划使用的 Runner 镜像与同一 Pod 安全策略下执行探测。第一条使用与注册和心跳相同的真实隔离命令，不连接平台。第二条可进一步定位挂载错误。

```sh
agentflow-runner -check-sandbox
bwrap --unshare-user --unshare-pid --unshare-ipc --unshare-uts --ro-bind / / --tmpfs /tmp --proc /proc --dev-bind /dev /dev -- /usr/bin/true
```

有些 Kubernetes 节点禁止在容器内挂载新的 procfs，日志可见 `Can’t mount proc`。默认 `AGENTFLOW_BWRAP_PROC=private` 要求独立 procfs。若任务不依赖进程信息，可在平台设置 `AGENTFLOW_OPENSANDBOX_BWRAP_PROC=empty`，由创建请求给新 Runner 传递 `AGENTFLOW_BWRAP_PROC=empty`。已有机器须在 Runner 进程设置后重启。只修改 Pod 模板中的 env 可能被创建请求覆盖，请在实际机器重跑第一条探测。此时保留独立 PID 与用户命名空间，用只读空目录覆盖 `/proc`，不会使用宿主机进程视图。此模式可能影响依赖 `/proc/self/exe`、进程统计或文件描述符路径的 CLI，需逐个验证。未知配置或隔离探测失败会拒绝注册。不要给 Pod 增加特权来解决挂载问题。

## 配置及切换

参考 [API Deployment 补丁](../deploy/opensandbox/loopforge-api.patch.yaml) 替换容器名、域名、服务凭据引用、项目 ID 和镜像。通过已有密钥系统提供 Secret。不要把实际密钥写进 YAML、日志或命令行。所有同库 API 实例使用相同配置。Worker 只配置前三项云端路由变量，无需 OpenSandbox 密钥。不同集群或数据库须使用独立 POOL 名称和专用标签。

- 未设置 AGENTFLOW_OPENSANDBOX_ENDPOINT 时控制器关闭。启用时必须逐项指定项目 ID，不接受通配符 *，并设置 AGENTFLOW_LOCAL_EXECUTION=false。现有个人执行机和显式绑定规则见[云端执行池](cloud-pool.zh-CN.md)。
- 可选的 `AGENTFLOW_OPENSANDBOX_MAX_SIZE` 介于 SIZE 和 32 之间。不填时维持固定容量。若 SIZE 为 1、MAX_SIZE 为 3，第一台在线 Runner 正忙时补到 2 台，两台正忙时补到 3 台。控制器每轮最多请求一台，创建中的实例占用上限。已有任务与其工作区保持绑定，新任务才能使用新增容量。多余空闲实例停止续租，按服务端到期时间退出。已有外部沙箱不会参与扩容或续租。SIZE 设为 0 时始终停止创建。
- 若需额外容量，先确认平台配额和费用。此设置仅调整 OpenSandbox 托管实例的目标数，不增减 Kubernetes 节点。待审批期间如需长期保留工作目录，请启用持久工作区或检查点，并核对保存和恢复行为。
- SIZE 为 0 至 32。初次使用建议 1。CPU 默认 1，支持 500m 等格式。MEMORY 默认 2Gi。TTL 默认 1h，范围 20m 至 24h，表示续租周期上限，健康实例可多次续租。
- 每 30 秒盘点一次，同库 API 通过 MySQL 命名锁串行调整，每轮最多创建一个沙箱。新 Runner 需在 10 分钟内用签名票据注册。服务端固定 ID、标签和并发数，拒绝重复注册。会话每次心跳延长 5 分钟。进程重启后，若同一个 Pod 的状态文件仍存在、服务地址相符且会话未过期，Runner 会恢复原会话。若 Pod 已重建、状态文件丢失或会话过期，必须等待控制器配置新实例。注销会清除凭据并保留已用注册 ID。受管 Runner 只领取明确指向本机的任务。控制面 API Key 与平台共享引导密钥均不下发。
- 续租时检查在线状态和排队、运行中的任务。未注册的沙箱由平台 TTL 兜底回收。会话已过期的实例即使还有队列也不会无限续租，需核对失去工作区的任务。部署时应保留空闲数据库连接供持锁期间的状态查询使用。清单不完整、所有权不符或数据库不可用时中止本轮。控制器不发送删除请求。超过 TTL 的控制面故障会造成工作区丢失，须确保关键产物已持久化。监控 OpenSandbox 日志、Pod 配额、到期余量及 Runner 心跳。

## 上线与回退验收

1. 单个测试项目启用。确认沙箱从 Pending 转为 Running，执行机器界面显示对应 runner-osb- 机器、Linux 原生隔离可用。对照 OpenSandbox metadata 中的 loopforge-runner 与 Runner ID。
2. 执行只读脚本，验证工作目录与产物回传。再测模型 CLI、审批后继续、断线重连、目标仓库访问和项目外路由。观察跨越初始 10 分钟的长任务是否正常续期。
3. 重启一个 API 实例，核对沙箱数量与工作区。另在隔离环境模拟错误凭据、镜像拉取失败、过期和配额耗尽，检查是否告警，以及是否避免回退到控制机。
4. 缩容或升级镜像前，先停止新任务进入，等待所有任务、待审批运行和对话结束，保存未提交工作区。设置 SIZE=0 并保留其他配置，让多余实例自然到期。确认无遗留 Pod 后撤销 ENDPOINT，恢复既有执行池，或换用新镜像再扩容。仅修改 IMAGE 不会驱逐已有 Runner。

## 复用已有的 OpenSandbox 沙箱

外部团队保留沙箱的创建、续租、回收、升级和磁盘管理权。LoopForge 仅通过 [Lifecycle API](https://github.com/opensandbox-group/OpenSandbox/blob/main/specs/sandbox-lifecycle.yml) 读取指定沙箱，再由已安装的 Runner 主动回连。接入过程不会在远端安装软件或执行命令。接入凭证用于证明管理员授权，无法证明 Runner 实际所在的机器。请在专用、可信的沙箱内注入凭证，避免多个业务或不受信任的用户共用。

1. 沙箱所有者在 OpenSandbox 为目标沙箱标记 `loopforge-attach=team-a`。必须处于 `Running`，租期剩余超过 10 分钟或配置为永久运行，并且没有受管标签 `loopforge-pool`、`loopforge-runner`。沿用前文的网络、版本和 Linux 原生隔离要求。
2. API 实例设置下列变量。用 Secret 单独提供 `AGENTFLOW_OPENSANDBOX_API_KEY`。仅接入已有沙箱时授予查询指定 ID 的只读权限，不配置 IMAGE 和 SIZE。Worker 设置前三项。混用托管池时按前文额外配置 IMAGE 和 SIZE，外部沙箱不计入托管池容量。

```sh
AGENTFLOW_LOCAL_EXECUTION=false
AGENTFLOW_CLOUD_RUNNER_LABEL=pool=team-a
AGENTFLOW_CLOUD_RUNNER_PROJECTS=project-123
AGENTFLOW_OPENSANDBOX_ENDPOINT=https://sandbox.example.com/v1
AGENTFLOW_OPENSANDBOX_RUNNER_SERVER=https://loopforge.example.com
AGENTFLOW_OPENSANDBOX_POOL=team-a
AGENTFLOW_OPENSANDBOX_ATTACHED_IDS=sandbox-1,sandbox-2@v2
```

3. 平台管理员登录后在执行资源页选定项目，输入沙箱 ID 并预检。核对项目清单再签发一次性票据。清单中**所有项目**均可调度该池，页面上选择的项目仅用于校验当前范围。每池最多允许 32 个外部 ID，禁止通配符。保持同一数据库的 API 配置一致。
4. 沙箱所有者用安全的临时凭据注入机制提供 `AGENTFLOW_RUNNER_BOOTSTRAP_TOKEN` 和 `AGENTFLOW_SERVER_URL`，前者为 10 分钟内有效的一次性票据，后者为页面给出的回连地址。禁止将票据放入命令行参数、镜像或日志。为每台执行机独立创建仅运行用户可访问的状态目录，然后启动已安装的 Runner。

```sh
agentflow-runner -concurrency=1 -auto-update=false \
  -state /var/lib/loopforge/state.json -workspace /var/lib/loopforge/workspace
```

5. 观察执行资源页的在线状态，在授权项目测试一次原生脚本、对话和产物回传，再确认未授权项目无法调度。服务端强制设置标签、ID 和并发 1，并在注册、心跳、任务领取、连接控制通道、启动对话或准备工作区等关键时点读取沙箱状态。读取失败、暂停、授权标记消失、租期不足都会阻止新工作。已经执行的进程不会被平台自动销毁。
6. 正常重启优先恢复状态文件。状态丢失或会话过期时，先停止旧 Runner，再为该 ID 更新接入代号，例如从 `sandbox-1` 改为 `sandbox-1@v2`，更新所有 API 实例并重新签发。变更授权项目集合、控制面地址或执行池也会改变执行机 ID。撤销前先排空任务、备份工作区并停止旧进程，移除对应 ID。仅接入外部沙箱时，移除最后一个 ID 也应移除 ENDPOINT。保持原先的本地执行限制，直到确认新的执行目标可用。
