# 诊断工作区磁盘占用与回收私有 Git 缓存

在平台服务或 Runner 所在的主机或容器内，使用与该进程相同的系统账号、临时目录挂载和工作区根路径。各台执行机器独立统计。工具依赖 Git，可在仓库根目录构建。

## 先确认空间花在哪里

```sh
go build -o loopforge-cache ./cmd/loopforge-cache
ROOT=/path/to/workspaces
./loopforge-cache -workspace-root "$ROOT" -report -top 5
./loopforge-cache -workspace-root "$ROOT" -report -top 0 -json
```

`-report` 仅读取工作区目录项和文件元数据，另行检查私有 Git 缓存的标记、布局和仓库配置。它不读取工作区文件内容，不创建缓存目录，不接受 `-apply`。大目录扫描有 I/O 成本，建议在低峰时段按需使用。默认列出每个根下占用最大的 10 个一级路径，`-top 0` 隐藏路径排名。JSON 仍含候选仓库 ID，报告应留在运维系统内。

| JSON 字段 | 含义和处置 |
| --- | --- |
| `workspaces.byKind.git` | 工作区自己的 Git 对象和元数据。核对仓库选择范围，确认流程是否需要完整历史或跨分支合并。 |
| `workspaces.byKind.dependencies` | node_modules、虚拟环境和常见依赖缓存。检查安装步骤和依赖缓存复用。 |
| `workspaces.byKind.build` | dist、build、target 等常见产物路径。通过项目的制品归档或工作区生命周期管理。 |
| `workspaces.byKind.other` | 其他文件，可能包括未提交代码。所有分类都只用于诊断。 |
| `gitCache.byKind` | 本机私有裸缓存、暂存目录与锁文件等。活跃、未标记或归属不明的缓存可能占用空间，但不会自动入选。 |
| `selected`、`candidates` | 满足闲置时间、管理标记和锁检查的整库候选。指定目标后仅包含达到目标所需的部分。预览默认不删除。 |
| `complete`、`shortfallBytes` | 发生错误或取消时应检查进程退出码和已完成的项目。符合条件的镜像总量小于目标时显示缺口。 |

统计按常见目录名归类，优先外层目录。没有匹配文件的类别省略。只统计普通文件，各根内的硬链接按同一 inode 计一次，跳过符号链接、特殊文件、不同设备的子目录和并发消失的条目，计入 `skippedEntries`。扫描期间目录可能变化。`logicalBytes` 是文件长度，`allocatedBytes` 按文件系统分配的块估算。写时复制、快照、打开的文件和目录元数据都会影响最终可用空间的变化。Docker 镜像层、其他挂载点及外部对象存储不在统计范围内。

## 只回收所需的空闲镜像

下面以 1 GiB 为目标。第一条命令预览，第二条有删除操作，仅当确认可以重新从远端拉取后使用。

```sh
./loopforge-cache -workspace-root "$ROOT" -idle 720h -target-bytes 1073741824 -json
./loopforge-cache -workspace-root "$ROOT" -idle 720h -target-bytes 1073741824 -apply
```

每次执行都重新扫描，按最早使用时间排序，在检出锁内复核，累计预估分配字节达到目标即停止。以完整镜像为单位，可能超过目标一个镜像的大小。候选不足时返回缺口，保留正在使用、闲置不足、非自管、硬链接或布局异常的镜像。默认闲置 30 天，最短 24 小时。省略 `-target-bytes` 时维持原有全量合格候选行为。先预览再执行期间若有新的检出，实际列表可能变化。

命令不会删除用户工作区、工作分支、依赖目录、暂存目录或镜像层。日常后台回收继续沿用原有的闲置策略，目标参数仅作用于当前命令。若候选空间远小于需求，应根据只读报告检查运行和会话的保留周期。
