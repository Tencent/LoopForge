# 大附件、预览包与运行产物的对象存储

平台默认保留原来的磁盘和数据库存储。升级增加对象定位字段、校验摘要与回收记录，保留已有正文。运维可以选择私有桶或专用目录。

## 哪些数据会迁走

| 范围 | 启用后的写入 | 保留的定位信息 |
| --- | --- | --- |
| 个人对话、项目对话和空间附件，含回复文件和分支副本 | 达到阈值的文件写入选定的存储 | 原目录内的 JSON 元数据，含所有者路径、项目、摘要和对象代号 |
| 静态预览包 | 原预览服务写入的 tar.zst 包按阈值存入对象存储 | MySQL 的 `preview_blobs`，原 SHA-256 寻址不变 |
| 运行归档 | 工作区归档、Runner 上传和未交付变更调用 `SaveArtifactBlob` 时按阈值处理 | MySQL 的 `run_artifact_blobs` |
| 流式工作区检查点 | 按每一块的大小判断，达到阈值的块写入对象存储 | MySQL 的 `run_workspace_checkpoint_chunks` 保留归档代号、顺序、摘要和对象代号，仍能读取旧的内联块 |

直接在运行事务内生成的正文仍按原规则落库。已分块的内容可以通过下面的单件迁移命令处理，事务期间不等待外部服务。需求原始附件、工作区的活动副本、CLI 缓存和 Git 目录保持原有存储。多实例部署仍需共享助手元数据卷。

## 使用专用目录

为单机部署配置 `AGENTFLOW_OBJECT_DIR` 指向专用持久卷上的绝对路径，禁止使用根目录。此配置与 `AGENTFLOW_S3_ENDPOINT` 互斥。多副本必须能从相同路径访问同一份数据。不要把可公开访问的目录或工作区本身作为存储目录。容器部署还需显式挂载这个卷并传入环境变量。

`AGENTFLOW_OBJECT_MIN_BYTES` 的默认值为 1048576。默认按阈值写入，`AGENTFLOW_OBJECT_MODE=drain` 时停止新增外置对象，读取仍依赖原路径。流式检查点发布新归档后才回收旧代。变更存储配置前，确认历史检查点不再使用旧对象，或保留原路径和内容。数据库和对象必须配套备份与还原。将对象移到本机同一块磁盘只能减轻数据库负担。

## 先配置测试桶

1. 创建专用私有桶或前缀。为平台提供该前缀内的读取、写入、删除权限。平台不会创建桶或遍历桶内其他对象。保留桶的版本策略与数据库备份，确保可同时恢复元数据与对象。
2. 在仓库外建立只有平台账户可读的凭据文件，JSON 字段为 `accessKey`、`secretKey` 以及可选的 `sessionToken`。临时凭据由部署方轮换。不要把文件放进工作区，也不要分发到 Runner。进程直接启动时用 `AGENTFLOW_S3_CREDENTIALS_FILE` 指向该文件。也支持同名前缀下的 `ACCESS_KEY`、`SECRET_KEY`、`SESSION_TOKEN` 环境变量，文件优先。
3. 使用带本版本代码的镜像。先按平台原有升级流程完成数据库升级，再叠加 `deploy/compose.objectstore.yaml`。Compose 通过 `LOOPFORGE_S3_SECRET_FILE` 指定宿主机的凭据文件绝对路径。所有平台副本和执行归档的服务进程必须使用一致的端点、桶和前缀。

| 环境变量 | 取值 |
| --- | --- |
| `AGENTFLOW_S3_ENDPOINT` | HTTPS 服务地址，不包含桶、路径、查询参数或用户信息。明文仅用于回环 IP 测试 |
| `AGENTFLOW_S3_REGION` | 签名区域 |
| `AGENTFLOW_S3_BUCKET` | 私有桶名称 |
| `AGENTFLOW_S3_PREFIX` | 默认 `loopforge`，建议每个环境分开 |
| `AGENTFLOW_S3_STYLE` | 默认 `path`。虚拟主机形式用 `dns` |
| `AGENTFLOW_S3_MIN_BYTES` | 默认 1048576 字节。原有各类文件大小限制仍生效 |
| `AGENTFLOW_S3_MODE` | `write` 开启新上传，`drain` 停止新上传，允许读取、还原及回收 |

S3 兼容接口使用签名 V4。腾讯 COS 可选虚拟主机形式，服务地址填区域端点，桶字段填含 APPID 的完整桶名，区域字段填对应地域。请在目标私有桶用合成文件核验读写和删除。仓库测试在回环服务验证 S3 路径模式和 COS 风格虚拟主机模式的上传、读取、损坏检测与删除，并核对签名作用域及临时凭据头。云服务的实际验签、区域策略、权限和网络仍需在目标测试桶验证。

本地源码镜像验证可以使用下列命令，省略 `compose.dev.yaml` 时应显式选中包含本功能的已发布镜像。每次更新服务时保留同一组覆盖文件。

```sh
docker compose -f compose.yaml -f compose.dev.yaml -f deploy/compose.objectstore.yaml --profile platform config --quiet
docker compose -f compose.yaml -f compose.dev.yaml -f deploy/compose.objectstore.yaml --profile platform up -d platform
```

## 迁移一件，校验一件

工具随平台镜像安装在 `/app/bin/loopforge-objects`，也可用 `go build -o ./loopforge-objects ./cmd/loopforge-objects` 构建。请在受信任的维护环境运行。附件需要 `AGENTFLOW_ASSISTANT_SESSION_DIR` 的绝对路径和原始元数据卷，数据库命令使用当前部署的 `AGENTFLOW_MYSQL_DSN`，工具不会执行 DDL。维护期间暂停被处理文件的写入和清理，附件操作只使用一个维护进程。

先备份，选择明确获准的单件 ID。迁移和还原默认只预演，传入 `-apply` 才修改。验证命令会实际读取远端对象并校验长度和 SHA-256。

```sh
./loopforge-objects -scope attachment -owner "$OWNER_ID" -id "$ATTACHMENT_ID"
./loopforge-objects -scope attachment -owner "$OWNER_ID" -id "$ATTACHMENT_ID" -apply
./loopforge-objects -scope attachment -owner "$OWNER_ID" -id "$ATTACHMENT_ID" -action verify

./loopforge-objects -scope preview -id "$PREVIEW_SHA256" -apply
./loopforge-objects -scope preview -id "$PREVIEW_SHA256" -action verify

./loopforge-objects -scope artifact -run "$RUN_ID" -id "$BLOB_ID" -apply
./loopforge-objects -scope artifact -run "$RUN_ID" -id "$BLOB_ID" -action verify
```

附件 ID 对应 `<owner>/attachments/<id>.json`。预览使用 `preview_blobs.sha256`。运行产物使用 `run_artifact_blobs.run_id` 和 `id`。上传后会回读并校验，再切换定位信息，最后移除旧文件或清理 SQL 正文和分块。数据库释放的是逻辑占用，物理表空间回收由数据库管理。附件下载会先写入临时文件并完成校验，保留原鉴权、Range 和缩略图处理。临时目录需按并发下载量预留磁盘空间。

## 回收和退回本地

会话删除沿用原引用检查，仍被其他会话或房间使用的附件不清理。对象删除失败时保留排队标记。数据库删除和还原在同一事务内写入 `object_gc`。未完成的预览和运行产物上传保留 24 小时的回收记录。平台启动和定期清理时重试，每批最多 100 件，不扫描桶。预演统计当前队列中最早到期的条目。若队列还包含其他桶或前缀的记录，实际清理会处理当前目标可回收的条目，同时保留旧目标记录、返回未完成错误。即使已清理数量大于零，也需要核对旧目标并在对应配置下单独回收。

```sh
./loopforge-objects -scope gc
./loopforge-objects -scope gc -apply
```

回退时先切换到 `drain`，将上面的迁移命令改为 `-action restore -apply`。附件会校验内容后写回本地。远端删除失败可重试该条还原命令。每次删除之前都会重新检查本地文件类型、长度和 SHA-256。若本地副本已丢失或损坏，会保留远端对象和回收标记，需先在原路径恢复正确的文件。对旧版中断且未留摘要的记录，会回读远端核对并补存摘要。预览和运行产物会在事务内恢复原 SQL 内容，先确认数据库单包大小及空闲容量足够。完成全部还原和排队回收后，核实两个表的 `object_token` 均为空、附件元数据内无 `objectToken` 或 `retiredObjectToken`，再移除覆盖配置或回退旧二进制。直接更换桶、前缀或端点会令旧对象暂时无法读取。

附件迁移过程中若主机在上传成功和写入元数据之间断电，桶内可能遗留无引用副本。平台不会自动删除无法确认归属的对象，运维可按独立前缀和桶审计记录复核。

## 在接入前验证桶

在与 API 相同的网络和密钥挂载下执行。预检仅检查本地配置。显式写入测试只使用当前前缀下的随机 `probes/` 键，不连接业务库或读取已有对象。

```sh
loopforge-objects -scope probe
loopforge-objects -scope probe -apply
```

第二条命令上传 64 KiB 随机内容、完整回读、校验长度和 SHA-256，最后请求删除该临时对象。写入或校验失败也会尝试清理，删除失败返回错误。排空模式拒绝探测写入。开启版本控制的桶可能保留历史版本，应为探测前缀设置过期策略。验证成功后再按上述方式试迁一个非敏感附件并恢复，确认目标前缀的实际权限。

接入腾讯云 COS 时，使用其 [S3 兼容接口](https://cloud.tencent.com/document/faq/436/50743)，配置地区对应的服务域名，例如 `https://cos.ap-guangzhou.myqcloud.com`，桶名包含 APPID 后缀，签名区域示例为 `ap-guangzhou`，选择 `AGENTFLOW_S3_STYLE=dns`。端点不重复填写桶名。按实际区域、内网解析和签名策略验证。请勿使用公开读写桶。
