# 升级与启动检查

升级由发布脚本负责。API、Worker 的 Go 启动路径仍只负责连接和补缺失的表、列、索引。直接启动二进制或重启一个旧容器无法代替部署升级。把下面的检查接在每个实例的启动命令前，避免某个副本漏掉 SQL。

## 官方 Compose

首次安装、常规启动、拉取、源码构建、切换回发行镜像和离线安装共用同一条升级路径。已有安装可先查看影响。

```bash
./start.sh upgrade-plan
./start.sh pull
./start.sh upgrade-check
```

直接运行 `./start.sh`、`./start.sh restart` 或 `./start.sh dev` 也会执行检查和必要的升级。提前保留上一版程序、配置、密钥、数据目录与数据库的一致快照。Compose 只会停止本项目的 platform 服务。若有其他副本共用此库，先在编排系统停止其他写入者。升级目标必须带有 `io.loopforge.sandbox-catalog=inline` 镜像标签并支持 `-credential-action status`。旧镜像和指向其他库的覆盖配置会被拦截。

部署脚本先启动 MySQL，读取数据库状态。已符合要求时无须停机、备份或重复导入。已有库等待变更时，停止本项目 platform，复核选择的脚本，并将仅限当前用户读取的数据库备份写入 `.local/loopforge-before-*.*/loopforge.sql`。空库没有业务数据，跳过备份。执行数据脚本后，脚本通过目标镜像的 `-credential-action status` 打开数据库完成增量结构准备，期间不会启动 API 或定时任务。接着补生成列、导入公开模板并校验，最后才启动服务。

`./start.sh restart` 会先应用并校验待处理的数据迁移。使用已配置的本地镜像重新启动平台，不拉取新镜像。升级失败不会启动写入进程。直接执行 Compose 的启动操作时，独立的 `schema-check` 服务验证库锁、当前发布指纹、未完成记录与旧制品列。它只做读取，首次安装请用启动脚本。原生开发脚本 `scripts/dev.sh` 也调用统一入口，先停止之前启动的开发服务器。

### 通过管理页查看版本

在平台管理中查看版本，或直接访问 `#/updates`。只有兼容的官方 Compose 安装才允许管理员确认升级。开发构建、源码和自定义部署继续沿用各自的发布方式。升级会短暂中断服务，先检查活动任务并安排维护窗口。

后台任务核对当前容器、Compose 配置和发布范围，只从官方仓库读取目标稳定标签。它与 `start.sh` 共用 `.local/compose-upgrade.lock`，执行现有的 `start.sh pull`。网络断开后，重新打开版本页核对任务结果。失败时检查当前检出版本、数据库检查结果和备份再决定重试或还原。不能只回退可执行文件。

直接启动原始 Compose 服务只进行数据库就绪检查。未升级的库会被拦截。正常安装和启动请使用上述受管入口。

## 原生单进程自动升级

Linux 和 macOS 上，若一个平台进程同时承载 API 与任务，并独占该数据库的写入权，可把以下命令设为固定启动命令。部署环境需要 Python 3、mysql、mysqldump 和已导出的 AGENTFLOW_MYSQL_DSN、平台凭据环境变量。首次切换前须停掉旧实例。

```bash
python3 scripts/start-single.py --state-dir /var/lib/loopforge ./bin/agentflow -addr 127.0.0.1:8080
```

每次启动先获取进程锁，检查同一发布包的升级清单。有待升级项时自动备份已有库并升级，失败则不监听端口。升级成功后原进程切换为平台，直到退出才释放锁。目录需跨版本保留并由启动用户独占。备份位于该目录的 backups 下，包含敏感数据，需纳入备份保留和访问控制。该锁只约束同一目录下用此入口启动的进程。存在其他写入者或跨主机部署时请使用下方的统一部署作业。

## 原生部署、外置 MySQL 和多实例

使用发布包内相同版本的 scripts、migrations 和平台二进制。部署机需要 Python 3 和 MySQL 客户端 mysql、mysqldump。由密钥管理系统向升级进程注入与平台相同的 `AGENTFLOW_MYSQL_DSN`，不要在命令行、日志或版本库中写密码。支持 `user:password@tcp(host:3306)/dbname` 与 `user:password@unix(/absolute/mysql.sock)/dbname`。支持常用的 parseTime、charset、loc、timeout、readTimeout 和 writeTimeout 参数。远端连接建议使用 `tls=true`，并将根证书安装到系统信任库，必要时为 MySQL 客户端额外设置 `LOOPFORGE_MYSQL_CA`。无法识别的连接选项会导致检查失败。

先查计划。安排维护窗口，在负载均衡器摘除流量并停止所有 API、Worker 和其他数据库写入者。由同一主库上的一个部署作业运行 apply。指定的目录应有足够的备份空间。

```bash
python3 scripts/upgrade-db.py plan
python3 scripts/upgrade-db.py apply --binary ./bin/agentflow --writers-stopped --backup-dir /var/backups/loopforge
python3 scripts/upgrade-db.py check
```

将最后一条命令设为每个 API 和 Worker 的启动前检查。例如在 systemd 中使用以下配置，工作目录和凭据环境与主程序保持一致。

```ini
[Service]
WorkingDirectory=/opt/loopforge
ExecStartPre=/usr/bin/python3 /opt/loopforge/scripts/upgrade-db.py check
```

plan 只读，列出待执行的完整脚本名。check 通过返回 0，有未完成的发布返回 2，连接、校验、权限、锁和需人工处理的阻断问题返回非零。apply 的 `--writers-stopped` 表示运维已经完成停写，工具无法撤销其他进程的写权限。部署用户需要读取元数据、执行对应 DDL、读写业务库以及备份所需权限。不要使用只读副本、分流代理或不能保持同一数据库会话的连接池。

## 执行边界

[migrations/upgrade.list](../migrations/upgrade.list) 逐项登记当前发布的 SQL。新增文件必须明确归类。未登记的文件会阻断升级，脚本不会按编号或目录批量重放。

|类别|处理方式|
|---|---|
|metadata|057 创建升级历史和已验证发布标记。|
|pre|按旧库条件处理 009 的单一旧字符集、024 的旧驱动、036 的 Git 凭据、041 的旧沙箱、两份 042 的制品列和 Skill 正文。已有 Git 凭据优先，已有 Skill 上传文件优先。041 会移除已转换的旧资产表，必须保留原始备份。|
|columns|001 只为缺失列执行对应 ALTER，并读回生成列和索引。已有不符合预期的列或索引需要人工检查。|
|catalog|发布种子和 016、033、038、043、044 的受限模板更新，成功后跳过。已经编辑的模板保持原值。|
|schema、superseded|目标程序的增量 DDL 或其他已审核步骤覆盖，历史文件仅留作参照。|
|review|涉及凭据、权限、取消任务、历史归类、定时统计或直接覆盖模板的操作单独评审。|

058 是可选的[会话消息格式切换](assistant-storage.zh-CN.md)，普通升级保留原格式。曾启用分行格式的实例需要先还原消息数组并通过校验，才能降级到旧版本。

以下情形需明确处理后再恢复服务。

- 发现旧 Bot 配置或无归属绑定时，先设置 `AGENTFLOW_BOT_WORKERS_ENABLED=false`，按 [IM 维护流程](im-channels.md#2-升级维护窗口) 审核 036 和 037。完成归属核验与密钥检查后才开启工作器。
- 已存在按主机管理的凭据表而旧 GitHub 值缺少对应记录时，可能是用户主动删除。按[凭据升级说明](deployment.md#migrating-existing-github-credentials)处理。不会自动恢复已删除的凭据或清空旧字段。
- 发现 `skill_md_path_collision` 或 `body_exceeds_10_mib` 时须保留原件，确认大小写冲突或调整正文。缺少 skill_files 表的早期版本，先检查是否需迁移 Git 凭据。完成 Git 迁移、停写并备份后，用目标二进制的 `-credential-action status` 补表，再重试。
- 021 的历史标题归类会影响保留期，039 的部分统计涉及对账。发现对应数据时报告 REVIEW 供管理员处理，不自动改动会话归属或估算用量。010、020、023、030、037_retire_plain_git_token 也不自动重放。从早期分支跨版本升级时，逐一核对这些历史操作与目标版本说明。

### 兼容历史数据

迁移顺序以 `migrations/upgrade.list` 的阶段和依赖为准。旧库需要内嵌沙箱配方时，先执行 069，清除带引用的 JSON 空值，再由原 041 复制配方。保持原脚本的校验和。升级中若在停止服务后、数据库写入之前备份失败，恢复先前运行的服务。写入开始后保留失败现场，按恢复流程处理。

066 将历史 CodeBuddy 共享密钥补到按执行器区分的表并保留旧记录。067 修正体验项目初始成员的编号类型，保留后来添加的成员。068 校正项目自动队列的配额归属。三项在建表和内置数据之后分别登记，重复升级可独立检查。

## 恢复与审计

每次操作在同一 MySQL 会话持有 `GET_LOCK(SHA2(CONCAT('lf:upgrade:',DATABASE()),256),30)`，可用 `--lock-timeout` 修改等待秒数。禁止客户端断线重连。这个锁保护同一主库上使用升级工具的部署进程，与程序的增量 DDL 锁独立。多主写入、不同主库、旧程序和手工执行的 SQL 不受此锁约束。

```sql
SELECT script, sha256, state, attempts, started_at, applied_at
FROM loopforge_upgrade_history ORDER BY started_at, script;
SELECT manifest_sha256, verified_at FROM loopforge_upgrade_release;
```

完整相对路径区分同号脚本，SHA-256 校验已经执行的文件。禁止改写已发布的 SQL，修订请增加新脚本。SQL 失败、中途断线或进程退出后，未确认完成的记录保持 running 或没有发布标记。MySQL 的部分 DDL 会自动提交。保持停写，解决错误后重跑同一条升级命令。数据脚本会重新检查实际状态，已经提交的变更无需再做，欠缺的步骤才会继续。恢复到旧程序时请保留第一次尝试前的备份，恢复到空库，配套恢复旧版文件、密钥和工作区后再放流量。

## 隔离测试

`python3 scripts/test-install.py` 覆盖启动与模拟 Docker 路径。`bash scripts/test-compose-upgrade-mysql.sh` 在临时数据目录和独立 Unix socket 执行真实 MySQL 迁移，验证并发启动、历史库、备份还原、失败重试、校验冲突和旧数据保护。需使用非 root 账户，并在 PATH 中提供 mysqld、mysql、mysqldump 以及构建依赖。也可用 `LOOPFORGE_UPGRADE_TEST_BINARY` 指向已构建的目标二进制绝对路径。

## 托管 MySQL 的多进程发布

在连接同一主库的 API 与 Worker 全部由一个发布控制器管理时，将以下步骤放在发布流水线。每次发布调用一次。部署机安装 mysql、mysqldump、Python 3。先按上文配置 DSN、可信 CA 和备份目录。使用可写主库，数据库账号需能做逻辑备份、执行发布的 SQL、修改表结构并取得同库命名锁。备份目录应位于持久私有卷，另有独立于单机的保留副本。先在副本演练还原，核对附件对象存储和加密密钥可用。

同机多个 systemd 单元可以直接使用随包控制器。确保所有单元的 ExecStart 已指向本次发布的绝对路径，使用带启动前数据库检查的服务配置，环境变量指向同一主库。LOOPFORGE_UNITS 必须包括全部写入实例和可能启动它们的控制面约束。禁用外部自动重启或伸缩，先在负载均衡器摘流。单元名以 loopforge 开头，以 .service 结尾。

```bash
export LOOPFORGE_UNITS='loopforge-api.service loopforge-worker@1.service loopforge-worker@2.service'
export LOOPFORGE_HEALTH_URL=http://127.0.0.1:8080/api/health
python3 scripts/release-managed.py --binary /opt/loopforge/bin/agentflow \
  --controller ./scripts/managed-systemd.sh --backup-dir /var/backups/loopforge
```

控制器按 preflight、drain、writers、start、ready 的顺序接收阶段名和目标程序绝对路径。跨主机可将 controller 指向已有编排平台的可执行适配器。writers 只向标准输出写一个十进制数字，统计仍在运行、正在启动和有机会自动重启的写入进程。控制器必须在 drain 到 start 之间持续禁止调度写入进程。其他阶段以退出码确认结果。启动及健康检查均成功后才恢复流量。部署脚本不转交平台凭据环境变量给控制器。不可与使用另一入口的升级混用。

发布入口取得同库发布锁，执行预检，等进程退出并复核尚未到期的引擎租约。独立迁移进程取得 SQL 升级锁，在有待处理项时执行备份、迁移与检查。第二次检查通过后复核写入者数量，再启动目标服务。任何一步失败都会停止后续动作。启动阶段失败时要保持流量摘除，核实各服务实际状态。若需回退，停止所有写入者，将备份导入新的空库，运行旧版的检查命令，验证身份、需求、会话、产物和任务数后再切换版本和主库。不要在部分写入之后直接覆盖生产主库。

## 账号停用和浏览器登录

启动时增量补齐 `users.session_version`，默认值为 0。原有签名 Cookie 缺少版本时按 0 处理。停用、重新启用及重置本地密码会更新版本，原浏览器必须重新登录。密码和版本在同一个数据库事务中更新。刷新登录信息不能把旧会话转换为新会话。远程浏览器连接也在定期检查时核对版本。

个人 API 令牌沿用原有策略。停用期间无法使用，重新启用账号后仍在有效期且未撤销的令牌可以继续使用。需要永久终止访问时，应在重新启用前确认原令牌已经撤销，或继续保持停用。升级前已完成的停用及复用操作没有历史版本可追溯。滚动升级期间旧版实例不识别会话版本，身份入口应统一切换。回退到旧版前应使旧签名失效，验证需要重新登录。

## 工作区索引和升级后的结构检查

`upgrade-db.py check` 和 Compose 启动检查会把物理表与
[模型清单](../migrations/runtime-schema.txt) 逐项核对。清单覆盖模型管理的表、列、
主键及索引的列顺序与唯一性。允许历史表和额外列存在。清单不包含业务数据，
不比较每列的类型、排序规则和默认值，也不对历史行做自动修订。

- 缺表、列或索引时，即使升级记录显示成功，检查仍返回待升级。通过原安装入口重启，
  或按上面的多实例步骤停写并运行升级任务。已有库会先备份，随后由增量 DDL 补缺，
  复查通过后才记录本次发布。
- 现有主键或同名索引定义冲突时，工具报告表名和键名并阻止放行。先在副本上核对旧约束
  与现有数据，再审查专门的修复脚本。升级程序不会删除或替换旧键。
- 自行管理 DDL 时检查 `059` 的资源操作记录、`060` 的运行任务与需求分页索引、
  `062` 的会话工作区索引。`061` 是只读核对查询。旧任务的关联列为空时仍可用原 JSON
  查询，后续写入时更新投影。平台启动不会重写全部历史任务。
- 修改 GORM 模型后，运行
  `LOOPFORGE_UPDATE_SCHEMA_DOC=1 go test -run '^TestSchemaOwnership$' ./internal/repo`，
  一并审查清单和归属文档。这个测试只更新说明与元数据，迁移 SQL 由开发者手写。
