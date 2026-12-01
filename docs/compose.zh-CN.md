# Docker Compose 部署与升级

## 首次部署

在目标版本的完整仓库目录中运行以下命令。`compose.yaml`、`scripts/` 和 `migrations/` 应来自同一版本。下文的自动初始化适用于含 `catalog-init` 的 Compose 配置。原始 v0.4.3 标签需要在平台健康后补跑文末的脚本。

```bash
bash scripts/configure.sh
docker compose --profile platform up -d --wait
docker compose --profile platform ps -a
```

`configure.sh` 生成含随机密码与加密密钥的 `.env`。默认端口为 8090，可在首次启动前修改 `AGENTFLOW_HTTP_PORT`。省略 `--profile platform` 时仅启动 MySQL。使用 rootless Docker 时，将 `LOOPFORGE_DOCKER_SOCKET` 设为该 Docker 上下文的 Unix socket 路径，也可以让 `./start.sh` 自动识别。

`artifact-migration`、`platform-schema` 和 `catalog-init` 应依次以状态码 0 退出，随后 `platform` 显示健康。在浏览器打开 `http://localhost:8090` 注册首位管理员。工作流列表应显示 4 个内置交付模板，另有体验项目及「平台验收 · 脚本与审批」流程。

## 原地升级

1. 在原安装目录操作，保留原 `.env`、Compose 项目名、MySQL 卷和 `LOOPFORGE_DATA_DIR`。停止共享数据库的其他 API 和 worker。备份 `.env` 和应用数据，并在 MySQL 运行时执行下面的数据库备份。
2. 确认备份成功后，切换到目标发布标签，查看该版本的发布说明。如果 `.env` 指定了 `LOOPFORGE_IMAGE`，同步更新为与该标签匹配的镜像。所需 SQL 见[手工迁移清单](deployment.md#which-migrations-an-upgrade-needs)。
3. 执行 `./start.sh pull`。从 0.4.2 等旧沙箱格式升级时，该命令会检查目标镜像、备份数据库并在新版启动前执行迁移 041。已使用内联 Dockerfile 格式的安装也可以直接使用下方 Compose 命令。

在原安装目录运行以下备份命令。

```bash
docker compose --profile platform stop platform
backup_dir=$(mktemp -d "$HOME/loopforge-backup.XXXXXX")
(umask 077 && docker compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" exec mysqldump --single-transaction --quick --hex-blob --no-tablespaces --set-gtid-purged=OFF -u loopforge loopforge' > "$backup_dir/loopforge.sql")
```

已完成目标版本所需手工迁移的安装，可在切换版本后执行以下命令。

```bash
bash scripts/configure.sh
docker compose --profile platform pull platform mysql
docker compose --profile platform up -d --wait
docker compose --profile platform ps -a
```

如果启动提示存在旧沙箱表，按提示使用 `./start.sh pull`。跨数据迁移回退时，先恢复升级前的数据库、应用数据和配置，再启动原版本。

## 已有安装缺少模板或运行详情报 1054

- 使用已发布的 **0.4.3** 直接部署时，等平台健康后，在与镜像匹配的仓库目录运行 `bash scripts/install-schema-extensions.sh`。它会向当前卷补齐模板、默认沙箱、体验项目，以及 `run_telemetry.adapter` 和 `run_logs.level`。刷新工作流列表，或重新打开原运行的详情页。
- 包含本文的 Compose 配置会自动执行这一步。初始化失败时，用 `docker compose --profile platform logs catalog-init` 查看失败的 SQL 文件。基础建表和旧沙箱迁移的日志分别在 `platform-schema` 和 `artifact-migration`。修复原因后重新执行 `up -d --wait`。
- 如果只剩某个自定义流程报 `sandbox profile not found`，在流程设置中核对其沙箱 ID 与数据库中保留的自定义配置。内置默认沙箱 ID 为 `generic-docker`。

上述恢复操作使用原数据卷。`docker compose down -v` 会删除数据库卷。
