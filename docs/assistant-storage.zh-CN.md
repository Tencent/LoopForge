# 会话消息存储与升级

## 如何选择存储格式

新安装和正常升级默认使用 `AGENTFLOW_ASSISTANT_STORAGE=dual`。应用通过已有的启动 DDL 创建缺失的消息表。历史会话可以直接打开，下一次完整保存会把消息同步到分行表。普通升级保留旧正文，不需要管理员为可用性执行一次全库回填。

确认所有实例、后台任务和离线报表都支持分行读取后，可以在新安装或灰度实例设置 `AGENTFLOW_ASSISTANT_STORAGE=rows`。该开关仅决定新会话的格式。每个会话沿用已保存的格式，改回 dual 只能让后续新会话兼容旧程序。**使用过 rows 的数据库在降级前必须完成下方回退步骤。** 不要让旧版本读写 rows 会话。

| 位置 | 内容与用途 |
| --- | --- |
| `assistant_sessions` | 所有者、项目、标题、时间和会话元数据。dual 同时保留消息数组和已同步条数 `_messageRowsV1`。rows 仅在元数据中记录消息数 `_messageRowsV2`。 |
| `assistant_messages` | 主键为 `(session_id, position)`，位置从 0 开始。每行保存一条消息的 JSON 字节及 SHA-256。分支有自己的会话 ID。 |
| `assistant_activity_chunks` | 大段执行记录沿用分块存储。消息行保留预览和引用。 |

## 读写与校验

- 对外 API 不变。客户端不能选择内部存储格式。读取前检查会话 ID 和所有者，共享权限沿用项目和会话访问检查。列表只取元数据，搜索重新核对所有者与项目。搜索、用量分析、附件引用、执行记录、安装提示、编辑和分支都支持两种格式并存。
- 保存时锁住会话，检查所有权，在同一事务写入元数据、执行记录和消息。普通编辑比较摘要，只重写新增和变更的消息，并删除截断的尾部。每批最多 100 条、约 1 MiB，单条超大消息单独写。删除会话时在同一事务清理分行和相关记录。
- rows 下生成请求和回复追加前逐条核对既有消息。MySQL 校验正文摘要，通常只把位置和摘要传回应用。历史 SQL 回填可能改变 JSON 键顺序或空白。只对摘要不同的位置分批解码复核，每批最多 100 条。验证通过仅写新增消息。修改标题不读取消息。
- 最近消息在同一次可重复读事务内取得元数据和位置窗口。按位置升序校验条数、序号和 SHA-256。dual 缺行可回读完整 JSON。rows 额外探测尾部至多一条，避免元数据低报消息总数。新旧标记并存、分行标记为 null、同时存在消息数组、所请求的行缺失或检查失败时停止读取。编辑和截断也要验证旧行的摘要。此时先停写、核查备份，禁止用空数据覆盖。
- 发送、提交回复和记录被中断的回复先锁定会话，再锁定生成记录。已有生成任务时拒绝重复发送，查询只读取所有者、标识和状态。校验会话关联需求及历史内容后才能接受新请求。
- 原始旧版会话按 JSON 路径读取，MySQL 超过 100 条的显式历史读取保留完整解码。旧程序改写媒体时可能只推进列时间，时间校验会阻止读取失效的 dual 消息副本。

## 历史库切换与回退

需要 MySQL 8+、Python 3、mysql 和 mysqldump。先通过[正式升级](upgrade-runtime.zh-CN.md)完成基本表升级。原生部署安全注入 `AGENTFLOW_MYSQL_DSN`。使用内置 Compose 数据库时每条命令增加 `--compose`，保留 mysql 服务。不要直接执行 058 SQL 文件，工具按操作选取对应片段。

1. 在独立副本演练并确认备份可还原。为每次写操作预留一份全库备份空间。确认 MySQL 的 `max_allowed_packet` 足够容纳最长会话重组后的 JSON。
2. 暂停新请求，等待活跃生成结束，停止所有平台写入进程，确认没有旧版读者。工具持有数据库升级锁并拒绝仍有 running 生成的库。`--writers-stopped` 声明已停写，无法代替实际停写。
3. 停写后可用一条命令完成切换。工具分页检查元数据和已有 rows 数据，备份一次全库，按会话在同一事务内补齐失效或缺失的 dual 副本、校验、转为 rows 并复核。有效副本保留原始字节。最后全库复查，核对会话和消息总数。该操作不随应用启动执行，旧版读者无法识别仅分行的会话。

```sh
python3 scripts/assistant-transcripts.py cutover --writers-stopped --backup-dir /var/backups/loopforge
```

需要分开演练时，也可以使用下面的分步操作。每次写操作单独备份。已有 rows 会话只校验，backfill 不会重建或删除其正文。

```sh
python3 scripts/assistant-transcripts.py backfill --writers-stopped --backup-dir /var/backups/loopforge
python3 scripts/assistant-transcripts.py check
python3 scripts/assistant-transcripts.py promote --writers-stopped --backup-dir /var/backups/loopforge
python3 scripts/assistant-transcripts.py check
```

4. 比较前后会话数和消息总数，确认最后一次 check 输出 dual 为 0。设置新会话格式为 rows，启动支持该格式的服务。
5. 如需退回旧程序，再次停写并把新会话格式改回 dual。运行下列命令，确认 rows 为 0、消息总数不变后再降级。rollback 按位置恢复数组，包括转换后新增的消息。保留消息行、执行分块和备份。

```sh
python3 scripts/assistant-transcripts.py rollback --writers-stopped --backup-dir /var/backups/loopforge
python3 scripts/assistant-transcripts.py check
```

检查按会话主键分页，每个会话一个事务。校验所有者、格式、行数、位置范围、内容摘要、dual 原数组与分行内容的一致性。发现无主行、缺失正文、校验失败或回退时重组被截断会终止。已经提交的会话保留当前格式。保持停写，修正问题后可以重新执行。若 dual 数组完整而副本失效，backfill 可以按旧数组重建。rows 缺失源数据时需要先从经过验证的备份恢复。工具不自动删除孤立行。

## 回归方法

```sh
python3 scripts/test-assistant-transcripts.py
go test -p 1 -parallel 1 -count=1 -run '^TestAssistant(Transcript|Message)' -bench '^BenchmarkAssistantTranscriptTail$' -benchtime=5x ./internal/repo
```

Python 测试自建仅本地 Unix socket 可访问的临时 MySQL，需要以非 root 用户运行。Go 测试默认使用内存 SQLite，可设置 `AGENTFLOW_QUERY_TEST_MYSQL_DSN` 指向可丢弃的独立测试库。两类测试都不能指向业务库。

本机隔离 MySQL 9.6 中用 1,000 条约 4 KiB 的消息读取末尾 30 条，5 次平均耗时从 dual 的 3.15 ms 降到 rows 的 1.26 ms。`assistant_sessions.payload` 长度由 4,225,883 字节降至 424 字节，另有独立消息行。该数字只衡量会话头字段，不能推算全库磁盘收益、模型延迟或高负载吞吐量。全历史导出和部分编辑仍会读取完整会话。追加时需要对既有消息逐条计算摘要，开销随消息量增长。

## 并发验证

仅在可丢弃的 MySQL 测试库设置 `AGENTFLOW_QUERY_TEST_MYSQL_DSN`，测试进程会创建和删除自己的会话。另一个环境变量指定压测时长。

```sh
GOMAXPROCS=2 LOOPFORGE_TEST_TRANSCRIPT_LOAD=120s go test -p 1 -parallel 1 -count=1 -v -run '^TestAssistantTranscriptMySQLSoak$' -timeout 4m ./internal/repo
GOMAXPROCS=2 go test -p 1 -run '^$' -bench '^BenchmarkAssistantBusyAdmission$' -benchmem -benchtime=4x ./internal/repo
```

混合测试从 1,000 条约 2 KiB 消息开始。六个并发任务分别执行一组写入、三组最近 30 条读取、一组修改标题和一组列表及越权检查。写入包含发送、重复请求拦截、保存回复和完成生成，每十轮模拟一次回复中断。每组按固定间隔短暂休眠，最后逐条核对内容和角色。日志分别给出各组的操作数和延迟分位数。测试覆盖单机存储层，不包含 HTTP、浏览器、模型调用、生产数据库规模或跨节点故障。

迁移回归自建临时 MySQL，覆盖活跃任务阻止切换、第二页数据损坏拦截、混合格式 108 个会话、备份导入独立空库、重复切换、切换后追加以及降级后的 110 条消息核对。

本机隔离 MySQL 9.6 上，用 1,000 条每条约 4 KiB 的历史重复提交生成中的会话，四次平均拒绝耗时从 dual 的 353.03 ms 降至 0.58 ms，rows 从 10.45 ms 降至 0.28 ms。单次分配从约 192 MB 和 6.2 MB 分别降至约 11 KB。样本只测量已有生成时的拒绝路径，不能推算首次回复等待时间。
