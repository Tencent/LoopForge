# PostgreSQL 迁移与 seed

PostgreSQL 是一键安装（`./start.sh`、`scripts/install.sh`、`scripts/dev.sh`）的默认数据库；MySQL 仍可选（第一次安装时设 `LOOPFORGE_DATABASE=mysql`）。PostgreSQL 只支持全新安装，不迁移存量数据，也没有 MySQL→PostgreSQL 的转换：已有的 MySQL 安装更新后继续使用 MySQL（见 docs/deployment.md 的 Database 一节）。表、列和普通索引由 gorm 建：`repo.Open` 每次启动都会执行 AutoMigrate 增量 DDL。本目录只放 gorm 建不出来的结构和 seed。和 `migrations/` 上层的 MySQL 脚本一样，这些脚本由运维手动执行或由安装脚本执行，平台启动时不会执行。

```
postgres/
  001_baseline_extensions.sql   # gorm 建不出来的结构：001 的生成列及索引
  036_assistant_steer_on_send.sql      # 上游：可选 DDL，AutoMigrate 也会加（见下表 036）
  036_git_http_credentials.sql         # 上游：按主机的 HTTPS Git 凭据表与回填，升级前手动执行（见下表 036）
  037_retire_plain_git_token.sql       # 上游：清理已迁移的旧 git_token，核对 036 后手动执行（见下表 037）
  038_generic_sop_gates.sql     # 已有安装的内置 SOP 数据修补，手动执行（见下表 038）
  038_generic_sop_host_credentials.sql # 上游：「发起 MR」角色改用 git credential fill，安装脚本自动执行（见下表 038）
  039_platform_git_ssh_hosts.sql       # 上游：可选 DDL，AutoMigrate 也会建（见下表 039）
  039_schedule_execution_legacy_stats.sql # 上游：定时任务历史执行补小时统计，停服后手动执行（见下表 039）
  040_assistant_approval_review_model.sql # 上游：可选 DDL，AutoMigrate 也会加（见下表 040）
  041_builtin_roles_default_executor.sql  # 内置角色改为跟随默认执行器，手动执行（见下表 041）
  042_bagel_builtin_labels.sql  # 体验项目名与内置 SOP 作者标签改为 Bagel，手动执行（见下表 042）
  044_loopool_builtin_labels.sql  # 体验项目名与内置 SOP 作者标签改为 LooPool，手动执行（见下表 044）
  046_preview_environments.sql    # Compose 预览环境表，可选 DDL，AutoMigrate 也会建
  047_compose_preview_host.sql    # 平台预览主机设置表与 runners.preview_host 列，可选 DDL，AutoMigrate 也会建
  048_enterprise_im_channels.sql   # 上游 036：IM Bot 物理列回填，Bot 维护窗口手动执行（见下文「上游 v0.4.3」）
  049_bot_binding_ownership.sql    # 上游 037：企微绑定归属回填，048 之后手动执行
  050_native_sandbox_inline_assets.sql # 上游 041：沙箱内嵌 Dockerfile、local→native、退役旧表；./start.sh pull 自动执行（先备份）
  055_skill_bodies_to_files.sql    # 上游 042：技能正文移入 skill_files，暂停技能写入后手动执行
  057_loop_terminology.sql         # 上游 043：内置模板 SOP→LOOP 文案，安装脚本自动执行
  058_product_delivery_review_rework.sql # 上游 044：产品方案 LOOP 评审打回设计，手动执行
  061_knowledge_connectors.sql     # 上游 main 047：个人知识库连接器表，可选 DDL，AutoMigrate 也会建
  062_knowledge_usage_counts.sql   # 上游 main 048：知识库调用计数表，可选 DDL
  063_knowledge_usage_events.sql   # 上游 main 049：知识库调用明细表与 cited_count 列，可选 DDL（062 之后）
  064_user_disabled.sql            # 上游 main 050：账号停用/启用两列，可选 DDL
  065_api_tokens_sealed_token.sql  # 上游 v0.4.5 051：访问密钥加密密文列，可选 DDL
  066_preview_site_backends.sql    # 上游 v0.4.5 052：多前端仓库预览的站点后端列，可选 DDL
  067_runner_display_name.sql      # 上游 v0.4.5 053：执行机器自定义名称列，可选 DDL
  seed/
    001_public_catalog.sql      # 公共目录，等价于 ../seed/001_public_catalog.sql
    002_welcome_project.sql     # 体验项目，等价于 ../seed/002_welcome_project.sql
  README.md
```

## 执行顺序

Compose 安装由 `scripts/install-schema-extensions.sh` 在平台健康之后按下面的顺序执行（安装、`./start.sh pull`、`scripts/dev.sh` 都会调用它，可以重复执行）。自建数据库时手动执行：

1. 用 `AGENTFLOW_DATABASE_DSN=postgres://...` 启动一次平台，等健康检查通过（gorm 建出全部表）。
2. 执行 `001_baseline_extensions.sql`。
3. 依次执行 `seed/001_public_catalog.sql`、`seed/002_welcome_project.sql`。

```bash
for f in 001_baseline_extensions.sql seed/001_public_catalog.sql seed/002_welcome_project.sql; do
  psql "$DSN" -v ON_ERROR_STOP=1 -f "migrations/postgres/$f"
done
```

三个脚本都可以重复执行：DDL 都带 `IF NOT EXISTS`，seed 用 `INSERT ... ON CONFLICT DO NOTHING`，已存在的行（包括运维改过的定义）保持不变。体验项目在 `admin` 账号存在时归它所有，所以先建管理员再执行 `002`，项目就有负责人；之后再执行不会改变已有项目。

## 建库要求

要求 PostgreSQL 12 或更高版本（STORED 生成列）。数据库编码必须是 UTF8（seed 里有中文），collation 和 ctype 固定为 `C.UTF-8`，与 CI 的 PG 测试库一致：

```sql
CREATE DATABASE loopforge
  ENCODING 'UTF8' LC_COLLATE 'C.UTF-8' LC_CTYPE 'C.UTF-8'
  TEMPLATE template0;
```

`TEMPLATE template0` 是必须的：`template1` 的 locale 跟随服务器，不能在建库时改。用官方镜像初始化整个实例时，也可以设 `POSTGRES_INITDB_ARGS=--locale=C.UTF-8`，之后默认建出的库就是这个 collation。`compose.yaml` 的 `postgres` 服务（`postgres:17`）就是这样做的：`POSTGRES_INITDB_ARGS=--encoding=UTF8 --locale=C.UTF-8`。`C.UTF-8` 按字节（码点）排序，结果不受操作系统 locale 版本影响，升级 glibc/ICU 不会导致索引失效；代价是字符串排序与 MySQL 的 `utf8mb4_unicode_ci` 不同（大写字母排在小写前面，中文按码点而不是拼音）。大小写不敏感比较由 `repo.Open` 建的 `lower()` 唯一索引和代码里的 `LOWER()` 负责，不依赖 collation。

检查已有库：`SELECT datcollate, datctype FROM pg_database WHERE datname = current_database();`。glibc 镜像（`postgres:17`）两列都显示 `C.UTF-8`；Alpine 镜像（`postgres:17-alpine`，musl）把同样的请求记成 `datcollate = C`、`datctype = C.UTF-8`，两者都按字节排序，结果相同（`SELECT 'a' < 'B'` 返回 false）。

## 约定

- **seed 必须和 MySQL seed 同步修改。** `internal/repo/pg_migrations_test.go` 的 `TestPostgresSeedMatchesMySQLSeed` 逐行比较两边的表、列和解码后的 JSON，只改一边时测试会失败。这个测试不连数据库，每次 `go test` 都会运行。
- seed 的字符串按 PG 默认的 `standard_conforming_strings` 书写：反斜杠不转义，JSON 里的 `\n`、`\"` 只写一个反斜杠；MySQL 版写成 `\\n`、`\\"`。单引号两边都写成 `''`。
- 以后改动已有数据（MySQL 那边的 `0NN_*.sql` 数据修补）时，PG 版本在本目录新增同序号的 `0NN_*.sql`（第一个是 `038_generic_sop_gates.sql`），和 MySQL 脚本放在同一个提交里。新安装直接用 seed 拿到最新内容，所以 seed 也要同步改。这类脚本会改变已有 SOP 的行为，安装脚本不执行，由 `scripts/manual-migration-hints.sh` 在安装和 `./start.sh pull` 结束时提示。
- `TestPostgresBaselineAndSeed` 在设置 `AGENTFLOW_TEST_PG_DSN` 时运行：在 gorm 建出的 schema 上按上面的顺序执行两遍，检查行数、jsonb 能否接受 payload、生成列取值、索引、体验项目负责人，最后用生产 `Open` 重新打开，确认增量 DDL 能接受这些额外结构。子用例 `payload jsonb` 先把 `run_telemetry`、`run_logs` 的 payload 改成 jsonb 再执行 baseline，确认生成列在 json 和 jsonb 上都能建成。

## MySQL 001–042 在 PG 安装下的结论

判断依据：在 PG 17 上用 gorm 建表后，逐个比对每个脚本创建的表、列和索引名（`information_schema`、`pg_indexes`），并用 grep 确认代码是否还引用相关表。

| 脚本 | 内容 | PG 结论 |
|---|---|---|
| 001_run_obs_generated_columns | `run_telemetry.adapter`、`run_logs.level` 生成列和索引 | **需要等价物**：`001_baseline_extensions.sql` 第 1 节 |
| 002_knowledge_base | 知识库两张表 | 不需要，gorm 已建（含 4 个索引） |
| 003_external_workflow_usage | insight 两张表 | 不需要，gorm 已建 |
| 004_notification_bots | Bot 与通知投递表 | 不需要，gorm 已建（含 `idx_notification_due`） |
| 005_notification_sources | 投递来源列 | 不需要，gorm 已建（`source_type` 默认值 `'run'` 一致） |
| 006_notification_waiting_policy | `waiting_policy` 列 | 不需要，gorm 已建（默认值 `'actionable'` 一致） |
| 007_bot_interactions | Bot 会话表、`target_type` 列 | 不需要，gorm 已建（含 `idx_bot_queue`） |
| 007_notification_reports | 报告列 | 不需要，gorm 已建 |
| 008_bot_user_bindings | 绑定表 | 不需要，gorm 已建 |
| 009_bot_interactions_utf8mb4 | MySQL 字符集转换 | 不需要，PG 库编码为 UTF8 |
| 010_project_run_admission | 准入锁表、配额列与索引；历史 run 回填 | 结构由 gorm 建（含 `idx_runs_quota_bucket`）；回填是历史数据，不需要 |
| 011_run_workspace_editor | 编辑者列 | 不需要，gorm 已建 |
| 012_assistant_generations | 生成记录表 | 不需要，gorm 已建 |
| 013_workspace_checkpoints | 检查点表 | 不需要，gorm 已建（blob 为 `bytea`） |
| 014_assistant_group_followups | 群聊跟进表 | 不需要：代码已不引用此表（020 起停用，MySQL 上仅为审计保留） |
| 015_sop_handoff_jobs | 交接任务表、`lease_handoff_id` 列 | 表同 014，代码不再引用；`lease_handoff_id` 列 gorm 已建 |
| 016_mr_delivery_merged_at | `merged_at` 列与索引 | 不需要，gorm 已建 |
| 016_public_optional_repositories | 公共 SOP 提示词数据修补 | 不需要，seed 已是修补后的内容 |
| 017_bot_sop_controls | `sop_handoff_jobs` 新列 | 不需要，同 015 |
| 018_requirement_spaces | 空间相关表、`thread_id` 列 | 不需要，gorm 已建 |
| 018_workspace_restore_status | 恢复状态列 | 不需要，gorm 已建 |
| 019_page_feedback | 页面反馈两张表 | 不需要，gorm 已建 |
| 020_conversation_workspaces | `runs.kind` 列；旧群聊 run 转换与取消 | 列由 gorm 建；其余是历史数据，不需要 |
| 021_assistant_session_sources | `source`、`task_id` 列与索引；回填 | 结构由 gorm 建；回填是历史数据，不需要 |
| 022_auth_integrations | 表 | 不需要，gorm 已建 |
| 023_role_prompt | 公共目录 payload 整体替换 | 不需要，seed 已是替换后的内容 |
| 024_native_sandbox_driver | seatbelt/bwrap 改为 native | 不需要：历史数据；seed 里只有 `local` 和 `docker` |
| 024_platform_codebuddy_key | 表 | 不需要，gorm 已建 |
| 025_agent_cli_credentials | 列 | 不需要，gorm 已建 |
| 026_assistant_session_reads | 列与表 | 不需要，gorm 已建 |
| 027_cli_model_catalog | 列 | 不需要，gorm 已建 |
| 028_git_ssh_credentials | 表 | 不需要，gorm 已建 |
| 029_assistant_diagnostics | 表 | 不需要，gorm 已建 |
| 030_generic_docker_shared | `generic-docker` 标记为 shared | 不需要，seed 已带 `"shared":true` |
| 031_generic_backend_openssh | Dockerfile 加 openssh-client | 不需要，seed 已是 036 之后的内容 |
| 032_assistant_generation_workspace_lease | 租约列 | 不需要，gorm 已建 |
| 033_generic_sop_mr_node | 代码 SOP 增加「发起 MR」节点 | 不需要，seed 已含 MR 节点（`TestPublicCodeSOPsOpenMRBeforeDeliver` 校验 MySQL seed，一致性测试保证 PG seed 相同） |
| 034_schedule_job_executions | 上游：定时任务执行记录表 `schedule_job_executions`、小时统计表 `schedule_job_execution_stats` 及索引 | 不需要，gorm 已建（含 4 个 `idx_schedule_job_executions_*` 索引、`idx_schedule_job_execution_stats_project`、复合主键 `(job_id, bucket_hour)`；`payload` 为 jsonb）。无数据迁移 |
| 035_codebuddy_model_catalog | 上游：`user_configs.codebuddy_models` 列 | 不需要，gorm 已建（`text`）。不改内置目录数据，seed 无需改 |
| 036_generic_backend_pip | Dockerfile 加 python3-pip、python3-venv | 不需要，seed 已含（`TestPublicTestRolesFailWithoutRunningTests` 断言等于 `runtime.IsolatedDockerfile`） |
| 037_generic_test_role_requires_tests | 测试角色新 prompt | 不需要，seed 已含新 prompt |
| 038_generic_sop_gates | 代码 SOP 的独立评审、测试验证加 `rejectTo=implement`、`maxReworks=2`；测试角色加 `.loopforge/verify` 退出码门禁；开发、评审、测试 prompt 与 SOP 描述 | 全新安装不需要，seed 已含（`TestPublicCodeSOPsReworkImplementAndGateTestsOnExitCode`）。**此前用 PG seed 建的安装需要手动执行** `038_generic_sop_gates.sql`：只改仍是出厂原文的字段，可重复执行；`manual-migration-hints.sh` 在独立评审节点仍是出厂原样时提示 |
| 036_assistant_steer_on_send | 上游：`assistant_preferences.steer_on_send` 列 | 可选，gorm 已建（`boolean NOT NULL DEFAULT false`）。`036_assistant_steer_on_send.sql` 为等价 `ADD COLUMN IF NOT EXISTS` |
| 036_git_http_credentials | 上游：`user_git_http_credentials` 表（主键 `(user_id, id)`，`id` 为主机的 SHA-256 十六进制）；把 `user_configs.git_token` 中的个人 GitHub Token 回填为 `github.com` 凭据；`mr_delivery_states.registered_by` 列 | **需要等价物**：`036_git_http_credentials.sql`。表与列和 gorm 定义一致，可在平台启动前或后执行；`SHA2` 换成 `encode(sha256(convert_to(...,'UTF8')),'hex')`，`UTC_TIMESTAMP(3)` 换成 `now()`，`ON DUPLICATE KEY UPDATE id=id` 换成 `ON CONFLICT DO NOTHING`。**升级到读取按主机凭据的版本前执行**，否则旧 Token 不再生效。可重复执行 |
| 037_retire_plain_git_token | 上游：清除已有相同 `github.com` 凭据副本的 `user_configs.git_token`；删除早期的 `expose_to_workspace` 列 | **需要等价物**：`037_retire_plain_git_token.sql`。`UPDATE ... FROM` 代替 `UPDATE ... JOIN`；PG 文本比较本来按字节，不需要 `CAST AS BINARY`；`DROP COLUMN IF EXISTS` 代替 `information_schema` 判断。**核对 036 的回填后再执行**。可重复执行 |
| 038_generic_sop_host_credentials | 上游：内置代码 SOP 的「发起 MR」角色不再读 `$AGENTFLOW_GIT_TOKEN`，改用托管平台 CLI / MCP / `git credential fill` | **需要等价物**：`038_generic_sop_host_credentials.sql`，`jsonb_array_elements ... WITH ORDINALITY` 代替 `JSON_TABLE`。只替换仍是出厂原句的 prompt，可重复执行。PG seed 已是新文本；`scripts/install-schema-extensions.sh` 在安装和 `./start.sh pull` 时执行它（与 MySQL 一致） |
| 039_platform_git_ssh_hosts | 上游：`platform_git_ssh_hosts` 表 | 可选，gorm 已建。`039_platform_git_ssh_hosts.sql` 为等价 `CREATE TABLE IF NOT EXISTS` |
| 039_schedule_execution_legacy_stats | 上游：用最近 30 天仍保留的已结束执行补缺失的小时统计桶，不覆盖已有桶，有部分重叠或带用量的缺失桶时整体拒绝 | **需要等价物**：`039_schedule_execution_legacy_stats.sql`，`DO` 块 `RAISE EXCEPTION` 代替 MySQL 的 CHECK 约束守卫，`date_trunc('hour', ... AT TIME ZONE 'UTC')` 代替 `DATE_FORMAT`。停服并备份后手动执行，可重复执行。fork 0.5.0 起的安装本来就逐条写桶，一般不需要 |
| 040_assistant_approval_review_model | 上游 v0.4.2：`assistant_preferences` 的「帮我批准」审查配置列 `approval_review_mode`、`approval_review_model`、`approval_review_api_json` | 可选，gorm 已建。`040_assistant_approval_review_model.sql` 为等价 `ADD COLUMN IF NOT EXISTS`；MySQL 版按 `information_schema` 判断，两版都可重复执行 |
| 041_builtin_roles_default_executor | 内置 SOP 角色与基线对齐执行员去掉 `executorId: codebuddy`，跟随 `AGENTFLOW_DEFAULT_EXECUTOR` | 全新安装不需要，seed 已不带 executorId。**此前用 PG seed 建的安装需要手动执行** `041_builtin_roles_default_executor.sql`：只去掉仍是 `codebuddy` 的值，可重复执行；`manual-migration-hints.sh` 在内置角色仍写 `codebuddy` 时提示 |
| 042_bagel_builtin_labels | 体验项目名「LoopForge 体验项目」改为「Bagel 体验项目」（`name` 列与 payload），内置 SOP 的 `Workflow.owner` 由 `LoopForge` 改为 `Bagel` | 全新安装不需要，seed 已是 LooPool（见 044）。**此前用 PG seed 建的安装需要手动执行** `042_bagel_builtin_labels.sql`：只改仍是出厂值的字段，可重复执行；`manual-migration-hints.sh` 在仍有出厂旧值时提示 |
| 044_loopool_builtin_labels | 体验项目名「LoopForge 体验项目」或「Bagel 体验项目」改为「LooPool 体验项目」（`name` 列与 payload），内置 SOP 的 `Workflow.owner` 由 `LoopForge` 或 `Bagel` 改为 `LooPool` | 全新安装不需要，seed 已是 LooPool（`web/brand_test.go` 的 `TestSeedLabelsSayLooPool`）。**此前用 PG seed 建的安装需要手动执行** `044_loopool_builtin_labels.sql`：只改仍是出厂值的字段，可重复执行，不必先执行 042；`manual-migration-hints.sh` 在仍有出厂旧值时提示 |

MySQL 脚本里有些列是 `NOT NULL DEFAULT ''` / `DEFAULT 0`（如 005 的 `source_id`、018 的 `thread_id`、011 的 `workspace_editor_id`），gorm 在 PG 上建成可空、无默认值。MySQL 全新安装同样只执行 001 和 seed（见 `scripts/install-schema-extensions.sh`），这些列在 MySQL 新库上也是 gorm 的定义，所以 PG 不需要补。

## 大小写不敏感的唯一索引

MySQL 的 `utf8mb4_unicode_ci` 让 `uq_users_login`、`uq_business_domains_name` 不区分大小写。PG 上的等价索引 `idx_users_login_name_lower`、`idx_business_domains_name_lower`（`lower(...)` 唯一表达式索引）由 `repo.Open` 在 PG 分支用增量 DDL 自动创建，不放在本目录：正确性不依赖人工执行 SQL，测试走 `OpenTest` 也会建上。

## 已知限制

- 生成列表达式只用 `->`、`->>`，payload 是 json 或 jsonb 都能建成。但生成列会固定 `payload` 列的类型：对已经执行过 baseline 的库改 `run_telemetry.payload` 或 `run_logs.payload` 的类型（例如 `json` 改 `jsonb`），需要先删掉 `adapter`、`level` 列，改完再执行一次 baseline。gorm 的增量 DDL 只加不改，不会自己触发这个问题。
- collation 固定为 `C.UTF-8`（见「建库要求」），字符串排序会和 MySQL 不同。

## 上游 v0.4.3（迁移 048–060）

上游 v0.4.3 自带的 13 个 MySQL 脚本与 fork 的 036–047 同号不同名，合并时按上游顺序重编号到 fork 序列之后（上游号 → 本仓库号）：036→048、037→049、041 native_sandbox→050、041 project_join_requests→051、042 issue_images→052、042 project_credentials→053、042 run_artifacts_mediumtext→054、042 skill_bodies→055、043 asset_evolution→056、043 loop_terminology→057、044→058、045→059、046→060。以后同步上游时，上游新增的脚本继续接在当时 fork 的最大号之后。

| 脚本 | 内容 | PG 结论 |
|---|---|---|
| 048_enterprise_im_channels | Bot 配置物理列（渠道、接收槽位等）从 JSON 回填 | **需要等价物**：本目录 048，Bot 维护窗口手动执行；`manual-migration-hints.sh` 在有 `config_version = 0` 的配置时提示 |
| 049_bot_binding_ownership | 企微绑定归属回填，列出需人工确认的绑定 | **需要等价物**：本目录 049，048 之后执行 |
| 050_native_sandbox_inline_assets | 沙箱内嵌 Dockerfile、local→native、删除 dockerfiles/environments | **需要等价物**：本目录 050。`./start.sh pull` 在目标镜像带 `io.loopforge.sandbox-catalog=inline` 且库里还有旧表时，停平台、`pg_dump` 备份后执行。fork 额外把原始行保存在 `sandboxes_pre050`、`dockerfiles_pre050`、`environments_pre050`；fork 还把出厂 `local` 以外的 local 沙箱改成带 generic-docker Dockerfile 的 docker 沙箱（0.9.0 Compose 用 `AGENTFLOW_LOCAL_SANDBOX=docker` 跑 local，平台镜像没有 bwrap）。原生安装（或改由执行机运行）需要 native 的，升级后在沙箱页手动切换。升级前跑完或取消仍用 local 沙箱快照的运行中/等待中 run，升级后它们不能重试 |
| 051_project_join_requests | 加入申请表 | 不需要，gorm 已建 |
| 052_issue_images | 需求图片表（mediumblob） | 不需要，gorm 已建（PG 方言把 mediumblob 映射为 bytea） |
| 053_project_credentials | 项目凭据表 | 不需要，gorm 已建 |
| 054_run_artifacts_content_mediumtext | MySQL TEXT→MEDIUMTEXT | 不需要，PG text 不限长度 |
| 055_skill_bodies_to_files | 技能正文移入 skill_files | **需要等价物**：本目录 055，暂停技能写入后手动执行；hints 在仍有内嵌正文时提示 |
| 056_asset_evolution | 进化中心表 | 不需要，gorm 已建 |
| 057_loop_terminology | 内置模板与体验项目的 LOOP 文案 | **需要等价物**：本目录 057，安装脚本与 `./start.sh pull` 自动回放；新安装 seed 已带 |
| 058_product_delivery_review_rework | 产品方案 LOOP 评审打回 | **需要等价物**：本目录 058，手动执行（seed 未带，与上游一致） |
| 059_evolution_asset_queue | 进化队列表、提案 revision 列 | 不需要，gorm 已建 |
| 060_evolution_sop_policies | 按 LOOP 的进化策略表 | 不需要，gorm 已建 |

### 050 回滚

`./start.sh pull` 在执行 050 前把整库导出到 `.local/loopforge-before-050.<stamp>/loopforge.sql`（纯 SQL）。回滚到旧沙箱格式的版本时：切回该版本、保持平台停止，删库重建后导入（PG 与 MySQL 的具体命令见 `docs/deployment.md`「Migrating existing sandboxes to inline assets」）。`sandboxes_pre050`、`dockerfiles_pre050`、`environments_pre050` 只供查看原始行，不是回滚手段；确认升级无误后删除。

## 上游 main 88de4c63（迁移 061–064）

上游 v0.4.3 之后到 main 88de4c63 新增 4 个脚本，同步时接在 fork 当时最大号 060 之后（上游号 → 本仓库号）：047_knowledge_connectors→061、048_knowledge_usage_counts→062、049_knowledge_usage_events→063、050_user_disabled→064。上游这一段没有改动任何已有迁移。四个都是增量 DDL，平台启动时 AutoMigrate 会在两种数据库上建出同样的表、列和索引；MySQL 版与本目录的 PG 版都可重复执行，供外部数据库预建或运维核对，安装脚本不执行。`TestPostgresUpstreamMainDDLMigrations` 在 AutoMigrate 之后把 PG 版各执行两遍。

| 脚本 | 内容 | PG 结论 |
|---|---|---|
| 061_knowledge_connectors | 个人只读知识库连接器（`config_json` JSON、`secret_enc` 加密凭据） | 可选：本目录 061（jsonb、boolean、timestamptz） |
| 062_knowledge_usage_counts | 连接器与文档调用计数（复合主键） | 可选：本目录 062 |
| 063_knowledge_usage_events | `cited_count` 列 + 调用明细表（自增主键、4 个索引） | 可选：本目录 063（BIGSERIAL、`ADD COLUMN IF NOT EXISTS`） |
| 064_user_disabled | `users.disabled_at`、`users.disabled_by` | 可选：本目录 064 |

## 上游 v0.4.5（迁移 065–067）

上游 main 88de4c63 之后到 v0.4.5（0c98b64a）新增 3 个脚本，同步时接在 fork 当时最大号 064 之后（上游号 → 本仓库号）：051_api_tokens_sealed_token→065、052_preview_site_backends→066、053_runner_display_name→067。上游这一段没有改动任何已有迁移；`seed/001_public_catalog.sql` 的 generic-docker 沙箱 Dockerfile 加了 `gh`，本目录的 PG seed 同步加上。三个都是增量 DDL，平台启动时 AutoMigrate 会在两种数据库上建出同样的列；MySQL 版与本目录的 PG 版都可重复执行，安装脚本不执行。`TestPostgresUpstreamMainDDLMigrations` 同样把它们各执行两遍。

| 脚本 | 内容 | PG 结论 |
|---|---|---|
| 065_api_tokens_sealed_token | `api_tokens.sealed_token` TEXT | 可选：本目录 065 |
| 066_preview_site_backends | `run_previews.site_backends` LONGTEXT | 可选：本目录 066（TEXT） |
| 067_runner_display_name | `runners.display_name` VARCHAR(120) | 可选：本目录 067 |
